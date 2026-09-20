package rpa

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	sharedrpa "trace-browser/shared/rpa"
)

type SQLiteDAO struct {
	db *sql.DB
}

const (
	designerRunHistoryInlineJSONLimit = 1 << 20
	designerRunHistoryDetailJSONLimit = 32 << 20
)

func NewSQLiteDAO(db *sql.DB) *SQLiteDAO {
	return &SQLiteDAO{db: db}
}

func (d *SQLiteDAO) ListWorkflows() ([]Workflow, error) {
	rows, err := d.db.Query(`
		SELECT workflow_id, name, remark, definition_json, created_at, updated_at, revision
		FROM rpa_workflows
		ORDER BY updated_at DESC, created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("查询 RPA 工作流列表失败: %w", err)
	}
	defer rows.Close()

	workflows := []Workflow{}
	for rows.Next() {
		workflow, err := scanWorkflow(rows)
		if err != nil {
			return nil, err
		}
		workflows = append(workflows, *workflow)
	}
	return workflows, rows.Err()
}

func (d *SQLiteDAO) GetWorkflow(workflowID string) (*Workflow, error) {
	workflowID = strings.TrimSpace(workflowID)
	row := d.db.QueryRow(`
		SELECT workflow_id, name, remark, definition_json, created_at, updated_at, revision
		FROM rpa_workflows
		WHERE workflow_id = ?`, workflowID)
	workflow, err := scanWorkflow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("RPA 工作流不存在: %s", workflowID)
	}
	if err != nil {
		return nil, fmt.Errorf("查询 RPA 工作流失败: %w", err)
	}
	return workflow, nil
}

func (d *SQLiteDAO) CreateWorkflow(input WorkflowInput) (*Workflow, error) {
	normalized, err := normalizeWorkflowInput(input)
	if err != nil {
		return nil, err
	}

	now := time.Now().Format(time.RFC3339)
	workflowID := "rpa-workflow-" + uuid.NewString()
	_, err = d.db.Exec(`
		INSERT INTO rpa_workflows
			(workflow_id, name, remark, definition_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		workflowID,
		normalized.Name,
		normalized.Remark,
		normalized.DefinitionJSON,
		now,
		now,
	)
	if err != nil {
		return nil, fmt.Errorf("创建 RPA 工作流失败: %w", err)
	}
	return d.GetWorkflow(workflowID)
}

func (d *SQLiteDAO) UpdateWorkflow(workflowID string, input WorkflowInput) (*Workflow, error) {
	return d.UpdateWorkflowCAS(workflowID, input, nil)
}

// UpdateWorkflowCAS 乐观并发更新：expectedRevision 非 nil 时要求当前版本号一致，
// 不一致返回保存冲突错误；nil 时退化为后写覆盖。
func (d *SQLiteDAO) UpdateWorkflowCAS(workflowID string, input WorkflowInput, expectedRevision *int64) (*Workflow, error) {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	if _, err := d.GetWorkflow(workflowID); err != nil {
		return nil, err
	}
	normalized, err := normalizeWorkflowInput(input)
	if err != nil {
		return nil, err
	}
	expected := int64(-1)
	if expectedRevision != nil {
		expected = *expectedRevision
	}
	result, err := d.db.Exec(`
		UPDATE rpa_workflows
		SET name = ?, remark = ?, definition_json = ?, updated_at = ?, revision = revision + 1
		WHERE workflow_id = ? AND (? < 0 OR revision = ?)`,
		normalized.Name,
		normalized.Remark,
		normalized.DefinitionJSON,
		time.Now().Format(time.RFC3339),
		workflowID,
		expected, expected,
	)
	if err != nil {
		return nil, fmt.Errorf("更新 RPA 工作流失败: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		current, getErr := d.GetWorkflow(workflowID)
		if getErr != nil {
			return nil, fmt.Errorf("RPA 工作流不存在: %s", workflowID)
		}
		return nil, fmt.Errorf("保存冲突：工作流已被其他会话修改（当前版本 %d，本地版本 %d），请刷新后重试", current.Revision, expected)
	}
	return d.GetWorkflow(workflowID)
}

func (d *SQLiteDAO) DeleteWorkflow(workflowID string) error {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	var taskCount int
	if err := d.db.QueryRow(`SELECT COUNT(1) FROM rpa_tasks WHERE workflow_id = ?`, workflowID).Scan(&taskCount); err != nil {
		return fmt.Errorf("检查 RPA 工作流引用失败: %w", err)
	}
	if taskCount > 0 {
		return fmt.Errorf("RPA 工作流已被任务引用，无法删除: %s", workflowID)
	}
	result, err := d.db.Exec(`DELETE FROM rpa_workflows WHERE workflow_id = ?`, workflowID)
	if err != nil {
		return fmt.Errorf("删除 RPA 工作流失败: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("RPA 工作流不存在: %s", workflowID)
	}
	return nil
}

func (d *SQLiteDAO) ListTasks() ([]Task, error) {
	rows, err := d.db.Query(`
		SELECT task_id, task_name, workflow_id, remark, task_type, start_time,
		       status, enabled, instance_run_mode, interval_value, interval_unit,
		       created_at, updated_at, last_run_at, run_count, config_json
		FROM rpa_tasks
		ORDER BY updated_at DESC, created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("查询 RPA 任务列表失败: %w", err)
	}
	defer rows.Close()

	tasks := []Task{}
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, *task)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := d.loadTaskProfileIDs(tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}

func (d *SQLiteDAO) GetTask(taskID string) (*Task, error) {
	taskID = strings.TrimSpace(taskID)
	row := d.db.QueryRow(`
		SELECT task_id, task_name, workflow_id, remark, task_type, start_time,
		       status, enabled, instance_run_mode, interval_value, interval_unit,
		       created_at, updated_at, last_run_at, run_count, config_json
		FROM rpa_tasks
		WHERE task_id = ?`, taskID)
	task, err := scanTask(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("RPA 任务不存在: %s", taskID)
	}
	if err != nil {
		return nil, fmt.Errorf("查询 RPA 任务失败: %w", err)
	}
	task.ProfileIDs, err = d.listTaskProfileIDs(task.TaskID)
	if err != nil {
		return nil, err
	}
	return task, nil
}

func (d *SQLiteDAO) CreateTask(input TaskInput) (*Task, error) {
	normalized, err := d.normalizeTaskInput(input)
	if err != nil {
		return nil, err
	}

	now := time.Now().Format(time.RFC3339)
	taskID := "rpa-task-" + uuid.NewString()
	tx, err := d.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("开启 RPA 任务事务失败: %w", err)
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
		INSERT INTO rpa_tasks
			(task_id, task_name, workflow_id, remark, task_type, start_time,
			 status, enabled, instance_run_mode, interval_value, interval_unit,
			 created_at, updated_at, last_run_at, run_count, config_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		taskID,
		normalized.TaskName,
		normalized.WorkflowID,
		normalized.Remark,
		normalized.TaskType,
		normalized.StartTime,
		TaskStatusPending,
		1,
		normalized.InstanceRunMode,
		normalized.IntervalValue,
		normalized.IntervalUnit,
		now,
		now,
		"",
		0,
		normalized.ConfigJSON,
	)
	if err != nil {
		return nil, fmt.Errorf("创建 RPA 任务失败: %w", err)
	}
	if err := validateTaskTemplateReference(tx, normalized.ConfigJSON); err != nil {
		return nil, err
	}
	if err := replaceTaskInstances(tx, taskID, normalized.ProfileIDs, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交 RPA 任务事务失败: %w", err)
	}
	return d.GetTask(taskID)
}

func (d *SQLiteDAO) UpdateTask(taskID string, input TaskInput) (*Task, error) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, fmt.Errorf("RPA 任务 ID 不能为空")
	}
	if _, err := d.GetTask(taskID); err != nil {
		return nil, err
	}
	normalized, err := d.normalizeTaskInput(input)
	if err != nil {
		return nil, err
	}

	now := time.Now().Format(time.RFC3339)
	tx, err := d.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("开启 RPA 任务事务失败: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.Exec(`
		UPDATE rpa_tasks
		SET task_name = ?,
		    workflow_id = ?,
		    remark = ?,
		    task_type = ?,
		    start_time = ?,
		    instance_run_mode = ?,
		    interval_value = ?,
		    interval_unit = ?,
		    config_json = ?,
		    updated_at = ?
		WHERE task_id = ?`,
		normalized.TaskName,
		normalized.WorkflowID,
		normalized.Remark,
		normalized.TaskType,
		normalized.StartTime,
		normalized.InstanceRunMode,
		normalized.IntervalValue,
		normalized.IntervalUnit,
		normalized.ConfigJSON,
		now,
		taskID,
	)
	if err != nil {
		return nil, fmt.Errorf("更新 RPA 任务失败: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return nil, fmt.Errorf("RPA 任务不存在: %s", taskID)
	}
	if err := validateTaskTemplateReference(tx, normalized.ConfigJSON); err != nil {
		return nil, err
	}
	if err := replaceTaskInstances(tx, taskID, normalized.ProfileIDs, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交 RPA 任务事务失败: %w", err)
	}
	return d.GetTask(taskID)
}

func (d *SQLiteDAO) DeleteTask(taskID string) error {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return fmt.Errorf("RPA 任务 ID 不能为空")
	}
	result, err := d.db.Exec(`DELETE FROM rpa_tasks WHERE task_id = ?`, taskID)
	if err != nil {
		return fmt.Errorf("删除 RPA 任务失败: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("RPA 任务不存在: %s", taskID)
	}
	return nil
}

func (d *SQLiteDAO) SetTaskEnabled(taskID string, enabled bool) (*Task, error) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, fmt.Errorf("RPA 任务 ID 不能为空")
	}
	enabledValue := 0
	if enabled {
		enabledValue = 1
	}
	result, err := d.db.Exec(
		`UPDATE rpa_tasks SET enabled = ?, updated_at = ? WHERE task_id = ?`,
		enabledValue,
		time.Now().Format(time.RFC3339),
		taskID,
	)
	if err != nil {
		return nil, fmt.Errorf("更新 RPA 任务启用状态失败: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return nil, fmt.Errorf("RPA 任务不存在: %s", taskID)
	}
	return d.GetTask(taskID)
}

func (d *SQLiteDAO) SaveDesignerRun(input DesignerRunInput) (*DesignerRunRecord, error) {
	normalized, err := normalizeDesignerRunInput(input)
	if err != nil {
		return nil, err
	}
	tx, err := d.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("开启 Designer 运行记录事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`
		INSERT INTO rpa_designer_runs
			(run_id, workflow_id, run_mode, start_node_id, profile_id, target_url,
			 status, started_at, ended_at, duration_ms, error, result_json, storage_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(run_id) DO UPDATE SET
			workflow_id = excluded.workflow_id,
			run_mode = excluded.run_mode,
			start_node_id = excluded.start_node_id,
			profile_id = excluded.profile_id,
			target_url = excluded.target_url,
			status = excluded.status,
			started_at = excluded.started_at,
			ended_at = excluded.ended_at,
			duration_ms = excluded.duration_ms,
			error = excluded.error,
			result_json = excluded.result_json,
			storage_json = excluded.storage_json`,
		normalized.RunID,
		normalized.WorkflowID,
		normalized.RunMode,
		normalized.StartNodeID,
		normalized.ProfileID,
		normalized.TargetURL,
		normalized.Status,
		normalized.StartedAt,
		normalized.EndedAt,
		normalized.DurationMs,
		normalized.Error,
		normalized.ResultJSON,
		normalized.StorageJSON,
		normalized.StartedAt,
	); err != nil {
		return nil, fmt.Errorf("保存 Designer 运行记录失败: %w", err)
	}

	if normalized.WorkflowID != "" {
		updatedAt := normalized.EndedAt
		if strings.TrimSpace(updatedAt) == "" {
			updatedAt = normalized.StartedAt
		}
		if _, err := tx.Exec(`
			INSERT INTO rpa_designer_storage
				(workflow_id, storage_json, updated_run_id, updated_at)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(workflow_id) DO UPDATE SET
				storage_json = excluded.storage_json,
				updated_run_id = excluded.updated_run_id,
				updated_at = excluded.updated_at`,
			normalized.WorkflowID,
			normalized.StorageJSON,
			normalized.RunID,
			updatedAt,
		); err != nil {
			return nil, fmt.Errorf("保存 Designer 存储快照失败: %w", err)
		}
		if err := saveDesignerStorageVersionWithExecutor(tx, DesignerStorageInput{
			WorkflowID:   normalized.WorkflowID,
			StorageJSON:  normalized.StorageJSON,
			UpdatedRunID: normalized.RunID,
			UpdatedAt:    updatedAt,
			Source:       "run",
		}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交 Designer 运行记录事务失败: %w", err)
	}

	return d.GetDesignerRun(normalized.RunID)
}

func (d *SQLiteDAO) SaveDesignerStorageSnapshot(input DesignerStorageInput) (*DesignerStorageSnapshot, error) {
	normalized, err := normalizeDesignerStorageInput(input)
	if err != nil {
		return nil, err
	}
	tx, err := d.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("开启 Designer 存储快照事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`
		INSERT INTO rpa_designer_storage
			(workflow_id, storage_json, updated_run_id, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(workflow_id) DO UPDATE SET
			storage_json = excluded.storage_json,
			updated_run_id = excluded.updated_run_id,
			updated_at = excluded.updated_at`,
		normalized.WorkflowID,
		normalized.StorageJSON,
		normalized.UpdatedRunID,
		normalized.UpdatedAt,
	); err != nil {
		return nil, fmt.Errorf("保存 Designer 存储快照失败: %w", err)
	}
	if err := saveDesignerStorageVersionWithExecutor(tx, normalized); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交 Designer 存储快照事务失败: %w", err)
	}
	return d.GetDesignerStorageSnapshot(normalized.WorkflowID)
}

func (d *SQLiteDAO) ListDesignerStorageVersions(workflowID string, limit int) ([]DesignerStorageVersionRecord, error) {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := d.db.Query(`
		SELECT version_id, workflow_id, source, source_id, storage_json, created_at
		FROM rpa_designer_storage_versions
		WHERE workflow_id = ?
		ORDER BY created_at DESC
		LIMIT ?`, workflowID, limit)
	if err != nil {
		return nil, fmt.Errorf("查询 Designer 存储版本失败: %w", err)
	}
	defer rows.Close()

	versions := []DesignerStorageVersionRecord{}
	for rows.Next() {
		version, err := scanDesignerStorageVersion(rows)
		if err != nil {
			return nil, err
		}
		versions = append(versions, *version)
	}
	return versions, rows.Err()
}

func (d *SQLiteDAO) RestoreDesignerStorageVersion(workflowID string, versionID string) (*DesignerStorageSnapshot, error) {
	workflowID = strings.TrimSpace(workflowID)
	versionID = strings.TrimSpace(versionID)
	if workflowID == "" {
		return nil, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	if versionID == "" {
		return nil, fmt.Errorf("Designer 存储版本 ID 不能为空")
	}
	row := d.db.QueryRow(`
		SELECT version_id, workflow_id, source, source_id, storage_json, created_at
		FROM rpa_designer_storage_versions
		WHERE workflow_id = ? AND version_id = ?`, workflowID, versionID)
	version, err := scanDesignerStorageVersion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("Designer 存储版本不存在: %s", versionID)
	}
	if err != nil {
		return nil, fmt.Errorf("查询 Designer 存储版本失败: %w", err)
	}
	return d.SaveDesignerStorageSnapshot(DesignerStorageInput{
		WorkflowID:   workflowID,
		StorageJSON:  version.StorageJSON,
		UpdatedRunID: "restore-" + version.VersionID,
		UpdatedAt:    time.Now().Format(time.RFC3339Nano),
		Source:       "restore",
	})
}

func (d *SQLiteDAO) PruneDesignerStorageVersions(workflowID string, keep int) (int64, error) {
	return d.PruneDesignerStorageVersionsFiltered(DesignerStorageVersionPruneFilter{WorkflowID: workflowID, Keep: keep})
}

func (d *SQLiteDAO) PruneDesignerStorageVersionsFiltered(filter DesignerStorageVersionPruneFilter) (int64, error) {
	workflowID := strings.TrimSpace(filter.WorkflowID)
	if workflowID == "" {
		return 0, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	source := normalizeDesignerStorageVersionSource(filter.Source)
	before := strings.TrimSpace(filter.Before)
	if source != "" || before != "" {
		query := `DELETE FROM rpa_designer_storage_versions WHERE workflow_id = ?`
		args := []interface{}{workflowID}
		if source != "" {
			query += ` AND source = ?`
			args = append(args, source)
		}
		if before != "" {
			query += ` AND created_at < ?`
			args = append(args, before)
		}
		result, err := d.db.Exec(query, args...)
		if err != nil {
			return 0, fmt.Errorf("按条件清理 Designer 存储版本失败: %w", err)
		}
		affected, _ := result.RowsAffected()
		return affected, nil
	}
	keep := filter.Keep
	if keep == 0 {
		result, err := d.db.Exec(`DELETE FROM rpa_designer_storage_versions WHERE workflow_id = ?`, workflowID)
		if err != nil {
			return 0, fmt.Errorf("清空 Designer 存储版本失败: %w", err)
		}
		affected, _ := result.RowsAffected()
		return affected, nil
	}
	if keep < 0 {
		keep = 20
	}
	if keep > 200 {
		keep = 200
	}
	result, err := d.db.Exec(`
		DELETE FROM rpa_designer_storage_versions
		WHERE workflow_id = ?
		  AND version_id NOT IN (
		    SELECT version_id
		    FROM rpa_designer_storage_versions
		    WHERE workflow_id = ?
		    ORDER BY created_at DESC
		    LIMIT ?
		  )`, workflowID, workflowID, keep)
	if err != nil {
		return 0, fmt.Errorf("清理 Designer 存储版本失败: %w", err)
	}
	affected, _ := result.RowsAffected()
	return affected, nil
}

func (d *SQLiteDAO) ListDesignerRuns(workflowID string, limit int) ([]DesignerRunRecord, error) {
	return d.ListDesignerRunsFiltered(DesignerRunListFilter{WorkflowID: workflowID, Limit: limit})
}

func (d *SQLiteDAO) ListDesignerRunsFiltered(filter DesignerRunListFilter) ([]DesignerRunRecord, error) {
	workflowID := strings.TrimSpace(filter.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	limit := filter.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	status := normalizeDesignerRunHistoryStatus(filter.Status)
	keyword := strings.TrimSpace(filter.Keyword)
	before := strings.TrimSpace(filter.Before)
	query := `
		SELECT run_id, workflow_id, run_mode, start_node_id, profile_id, target_url,
		       status, started_at, ended_at, duration_ms, error,
		       CASE
		         WHEN length(result_json) <= ? THEN result_json
		         ELSE '{"steps":[],"oversized":true}'
		       END AS result_json,
		       '{}' AS storage_json,
		       created_at
		FROM rpa_designer_runs
		WHERE workflow_id = ?`
	args := []interface{}{designerRunHistoryInlineJSONLimit, workflowID}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	if keyword != "" {
		like := "%" + strings.ToLower(keyword) + "%"
		query += ` AND (
			lower(run_id) LIKE ?
			OR lower(run_mode) LIKE ?
			OR lower(start_node_id) LIKE ?
			OR lower(profile_id) LIKE ?
			OR lower(target_url) LIKE ?
			OR lower(status) LIKE ?
			OR lower(error) LIKE ?
		)`
		args = append(args, like, like, like, like, like, like, like)
	}
	if before != "" {
		query += ` AND created_at < ?`
		args = append(args, before)
	}
	query += `
		ORDER BY created_at DESC, started_at DESC
		LIMIT ?`
	args = append(args, limit)
	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询 Designer 运行历史失败: %w", err)
	}
	defer rows.Close()

	runs := []DesignerRunRecord{}
	for rows.Next() {
		run, err := scanDesignerRun(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, *run)
	}
	return runs, rows.Err()
}

func (d *SQLiteDAO) PruneDesignerRuns(workflowID string, keep int) (int64, error) {
	return d.PruneDesignerRunsFiltered(DesignerRunPruneFilter{WorkflowID: workflowID, Keep: keep})
}

func (d *SQLiteDAO) PruneDesignerRunsFiltered(filter DesignerRunPruneFilter) (int64, error) {
	workflowID := strings.TrimSpace(filter.WorkflowID)
	if workflowID == "" {
		return 0, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	status := normalizeDesignerRunHistoryStatus(filter.Status)
	before := strings.TrimSpace(filter.Before)
	keyword := strings.TrimSpace(filter.Keyword)
	if status != "" || before != "" || keyword != "" {
		query := `DELETE FROM rpa_designer_runs WHERE workflow_id = ?`
		args := []interface{}{workflowID}
		if status != "" {
			query += ` AND status = ?`
			args = append(args, status)
		}
		if before != "" {
			query += ` AND created_at < ?`
			args = append(args, before)
		}
		if keyword != "" {
			like := "%" + strings.ToLower(keyword) + "%"
			query += ` AND (
				lower(run_id) LIKE ?
				OR lower(run_mode) LIKE ?
				OR lower(start_node_id) LIKE ?
				OR lower(profile_id) LIKE ?
				OR lower(target_url) LIKE ?
				OR lower(status) LIKE ?
				OR lower(error) LIKE ?
				OR lower(result_json) LIKE ?
			)`
			args = append(args, like, like, like, like, like, like, like, like)
		}
		result, err := d.db.Exec(query, args...)
		if err != nil {
			return 0, fmt.Errorf("按条件清理 Designer 运行历史失败: %w", err)
		}
		affected, _ := result.RowsAffected()
		return affected, nil
	}
	keep := filter.Keep
	if keep == 0 {
		result, err := d.db.Exec(`DELETE FROM rpa_designer_runs WHERE workflow_id = ?`, workflowID)
		if err != nil {
			return 0, fmt.Errorf("清空 Designer 运行历史失败: %w", err)
		}
		affected, _ := result.RowsAffected()
		return affected, nil
	}
	if keep < 0 {
		keep = 50
	}
	if keep > 500 {
		keep = 500
	}
	result, err := d.db.Exec(`
		DELETE FROM rpa_designer_runs
		WHERE workflow_id = ?
		  AND run_id NOT IN (
		    SELECT run_id
		    FROM rpa_designer_runs
		    WHERE workflow_id = ?
		    ORDER BY created_at DESC, started_at DESC
		    LIMIT ?
		  )`, workflowID, workflowID, keep)
	if err != nil {
		return 0, fmt.Errorf("清理 Designer 运行历史失败: %w", err)
	}
	affected, _ := result.RowsAffected()
	return affected, nil
}

func (d *SQLiteDAO) GetDesignerRun(runID string) (*DesignerRunRecord, error) {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return nil, fmt.Errorf("Designer 运行 ID 不能为空")
	}
	row := d.db.QueryRow(`
		SELECT run_id, workflow_id, run_mode, start_node_id, profile_id, target_url,
		       status, started_at, ended_at, duration_ms, error, result_json, storage_json, created_at
		FROM rpa_designer_runs
		WHERE run_id = ?`, runID)
	run, err := scanDesignerRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("Designer 运行记录不存在: %s", runID)
	}
	if err != nil {
		return nil, fmt.Errorf("查询 Designer 运行记录失败: %w", err)
	}
	return run, nil
}

func (d *SQLiteDAO) GetDesignerRunCompact(runID string, maxResultBytes int) (*DesignerRunRecord, bool, error) {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return nil, false, fmt.Errorf("Designer 运行 ID 不能为空")
	}
	if maxResultBytes <= 0 {
		maxResultBytes = designerRunHistoryDetailJSONLimit
	}
	row := d.db.QueryRow(`
		SELECT run_id, workflow_id, run_mode, start_node_id, profile_id, target_url,
		       status, started_at, ended_at, duration_ms, error,
		       CASE
		         WHEN length(result_json) <= ? THEN result_json
		         ELSE ''
		       END AS result_json,
		       CASE
		         WHEN length(storage_json) <= ? THEN storage_json
		         ELSE '{}'
		       END AS storage_json,
		       created_at,
		       length(result_json)
		FROM rpa_designer_runs
		WHERE run_id = ?`, maxResultBytes, maxResultBytes, runID)
	var run DesignerRunRecord
	var resultSize int
	err := row.Scan(
		&run.RunID,
		&run.WorkflowID,
		&run.RunMode,
		&run.StartNodeID,
		&run.ProfileID,
		&run.TargetURL,
		&run.Status,
		&run.StartedAt,
		&run.EndedAt,
		&run.DurationMs,
		&run.Error,
		&run.ResultJSON,
		&run.StorageJSON,
		&run.CreatedAt,
		&resultSize,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, fmt.Errorf("Designer 运行记录不存在: %s", runID)
	}
	if err != nil {
		return nil, false, fmt.Errorf("查询 Designer 运行记录失败: %w", err)
	}
	if resultSize > maxResultBytes {
		run.ResultJSON = designerRunOversizedResultJSON(run, resultSize, maxResultBytes)
		return &run, true, nil
	}
	return &run, false, nil
}

func designerRunOversizedResultJSON(run DesignerRunRecord, resultSize int, maxResultBytes int) string {
	message := fmt.Sprintf("运行日志过大，已返回摘要以避免界面无响应；原始 result_json 约 %.2f MB，当前安全读取上限 %.2f MB。可以使用日志清理删除该历史记录。",
		float64(resultSize)/(1024*1024),
		float64(maxResultBytes)/(1024*1024),
	)
	result := map[string]interface{}{
		"runId":       run.RunID,
		"workflowId":  run.WorkflowID,
		"status":      run.Status,
		"runMode":     run.RunMode,
		"startNodeId": run.StartNodeID,
		"profileId":   run.ProfileID,
		"targetUrl":   run.TargetURL,
		"startedAt":   run.StartedAt,
		"endedAt":     run.EndedAt,
		"durationMs":  run.DurationMs,
		"error":       firstNonEmptyDesignerRunString(run.Error, message),
		"steps": []map[string]interface{}{
			{
				"stepId":     run.RunID + "-oversized-summary",
				"nodeId":     "history-summary",
				"nodeType":   "history-summary",
				"nodeLabel":  "日志摘要",
				"status":     "failed",
				"startedAt":  run.StartedAt,
				"endedAt":    run.EndedAt,
				"durationMs": run.DurationMs,
				"error":      message,
				"output": map[string]interface{}{
					"resultSizeBytes": resultSize,
					"maxReadBytes":    maxResultBytes,
				},
			},
		},
		"variables": map[string]interface{}{},
	}
	payload, err := json.Marshal(result)
	if err != nil {
		return `{"status":"failed","steps":[]}`
	}
	return string(payload)
}

func firstNonEmptyDesignerRunString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func (d *SQLiteDAO) GetDesignerStorageSnapshot(workflowID string) (*DesignerStorageSnapshot, error) {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	row := d.db.QueryRow(`
		SELECT workflow_id, storage_json, updated_run_id, updated_at
		FROM rpa_designer_storage
		WHERE workflow_id = ?`, workflowID)
	var snapshot DesignerStorageSnapshot
	if err := row.Scan(&snapshot.WorkflowID, &snapshot.StorageJSON, &snapshot.UpdatedRunID, &snapshot.UpdatedAt); errors.Is(err, sql.ErrNoRows) {
		return &DesignerStorageSnapshot{WorkflowID: workflowID, StorageJSON: "{}"}, nil
	} else if err != nil {
		return nil, fmt.Errorf("查询 Designer 存储快照失败: %w", err)
	}
	return &snapshot, nil
}

func (d *SQLiteDAO) GetDesignerSettings(workflowID string) (*DesignerSettingsRecord, error) {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	row := d.db.QueryRow(`
		SELECT workflow_id, settings_json, updated_at
		FROM rpa_designer_settings
		WHERE workflow_id = ?`, workflowID)
	var record DesignerSettingsRecord
	if err := row.Scan(&record.WorkflowID, &record.SettingsJSON, &record.UpdatedAt); errors.Is(err, sql.ErrNoRows) {
		return &DesignerSettingsRecord{WorkflowID: workflowID, SettingsJSON: "{}"}, nil
	} else if err != nil {
		return nil, fmt.Errorf("查询 Designer 设置失败: %w", err)
	}
	return &record, nil
}

func (d *SQLiteDAO) SaveDesignerSettings(input DesignerSettingsInput) (*DesignerSettingsRecord, error) {
	normalized, err := normalizeDesignerSettingsInput(input)
	if err != nil {
		return nil, err
	}
	_, err = d.db.Exec(`
		INSERT INTO rpa_designer_settings (workflow_id, settings_json, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(workflow_id) DO UPDATE SET
			settings_json = excluded.settings_json,
			updated_at = excluded.updated_at`,
		normalized.WorkflowID,
		normalized.SettingsJSON,
		normalized.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("保存 Designer 设置失败: %w", err)
	}
	return d.GetDesignerSettings(normalized.WorkflowID)
}

func (d *SQLiteDAO) ListDesignerPackages(workflowID string) ([]DesignerPackageRecord, error) {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	rows, err := d.db.Query(`
		SELECT package_id, workflow_id, name, description, package_type, definition_json, created_at, updated_at
		FROM rpa_designer_packages
		WHERE workflow_id = ?
		ORDER BY updated_at DESC, created_at DESC`, workflowID)
	if err != nil {
		return nil, fmt.Errorf("查询 Designer 包失败: %w", err)
	}
	defer rows.Close()

	packages := []DesignerPackageRecord{}
	for rows.Next() {
		pkg, err := scanDesignerPackage(rows)
		if err != nil {
			return nil, err
		}
		packages = append(packages, *pkg)
	}
	return packages, rows.Err()
}

func (d *SQLiteDAO) SaveDesignerPackage(input DesignerPackageInput) (*DesignerPackageRecord, error) {
	normalized, err := normalizeDesignerPackageInput(input)
	if err != nil {
		return nil, err
	}
	now := time.Now().Format(time.RFC3339Nano)
	if strings.TrimSpace(normalized.PackageID) == "" {
		normalized.PackageID = fmt.Sprintf("designer-package-%d", time.Now().UnixNano())
		_, err = d.db.Exec(`
			INSERT INTO rpa_designer_packages
				(package_id, workflow_id, name, description, package_type, definition_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			normalized.PackageID,
			normalized.WorkflowID,
			normalized.Name,
			normalized.Description,
			normalized.PackageType,
			normalized.DefinitionJSON,
			now,
			now,
		)
	} else {
		_, err = d.db.Exec(`
			INSERT INTO rpa_designer_packages
				(package_id, workflow_id, name, description, package_type, definition_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(package_id) DO UPDATE SET
				workflow_id = excluded.workflow_id,
				name = excluded.name,
				description = excluded.description,
				package_type = excluded.package_type,
				definition_json = excluded.definition_json,
				updated_at = excluded.updated_at`,
			normalized.PackageID,
			normalized.WorkflowID,
			normalized.Name,
			normalized.Description,
			normalized.PackageType,
			normalized.DefinitionJSON,
			now,
			now,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("保存 Designer 包失败: %w", err)
	}
	return d.GetDesignerPackage(normalized.PackageID)
}

func (d *SQLiteDAO) GetDesignerPackage(packageID string) (*DesignerPackageRecord, error) {
	packageID = strings.TrimSpace(packageID)
	if packageID == "" {
		return nil, fmt.Errorf("Designer 包 ID 不能为空")
	}
	row := d.db.QueryRow(`
		SELECT package_id, workflow_id, name, description, package_type, definition_json, created_at, updated_at
		FROM rpa_designer_packages
		WHERE package_id = ?`, packageID)
	pkg, err := scanDesignerPackage(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("Designer 包不存在: %s", packageID)
	}
	if err != nil {
		return nil, fmt.Errorf("查询 Designer 包失败: %w", err)
	}
	return pkg, nil
}

func (d *SQLiteDAO) CopyDesignerPackage(packageID string) (*DesignerPackageRecord, error) {
	source, err := d.GetDesignerPackage(packageID)
	if err != nil {
		return nil, err
	}
	return d.SaveDesignerPackage(DesignerPackageInput{
		WorkflowID:     source.WorkflowID,
		Name:           source.Name + " 副本",
		Description:    source.Description,
		PackageType:    source.PackageType,
		DefinitionJSON: source.DefinitionJSON,
	})
}

func (d *SQLiteDAO) DeleteDesignerPackage(packageID string) error {
	packageID = strings.TrimSpace(packageID)
	if packageID == "" {
		return fmt.Errorf("Designer 包 ID 不能为空")
	}
	result, err := d.db.Exec(`DELETE FROM rpa_designer_packages WHERE package_id = ?`, packageID)
	if err != nil {
		return fmt.Errorf("删除 Designer 包失败: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("Designer 包不存在: %s", packageID)
	}
	return nil
}

func (d *SQLiteDAO) ListDesignerPlans(workflowID string) ([]DesignerPlanRecord, error) {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	rows, err := d.db.Query(`
		SELECT plan_id, workflow_id, name, description, plan_status, trigger_type, trigger_json, created_at, updated_at
		FROM rpa_designer_plans
		WHERE workflow_id = ?
		ORDER BY updated_at DESC, created_at DESC`, workflowID)
	if err != nil {
		return nil, fmt.Errorf("查询 Designer 计划失败: %w", err)
	}
	defer rows.Close()

	plans := []DesignerPlanRecord{}
	for rows.Next() {
		plan, err := scanDesignerPlan(rows)
		if err != nil {
			return nil, err
		}
		plans = append(plans, *plan)
	}
	return plans, rows.Err()
}

func (d *SQLiteDAO) ListReadyDesignerPlans() ([]DesignerPlanRecord, error) {
	rows, err := d.db.Query(`
		SELECT plan_id, workflow_id, name, description, plan_status, trigger_type, trigger_json, created_at, updated_at
		FROM rpa_designer_plans
		WHERE plan_status = 'ready'
		ORDER BY updated_at DESC, created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("查询可调度 Designer 计划失败: %w", err)
	}
	defer rows.Close()

	plans := []DesignerPlanRecord{}
	for rows.Next() {
		plan, err := scanDesignerPlan(rows)
		if err != nil {
			return nil, err
		}
		plans = append(plans, *plan)
	}
	return plans, rows.Err()
}

func (d *SQLiteDAO) SaveDesignerPlan(input DesignerPlanInput) (*DesignerPlanRecord, error) {
	normalized, err := normalizeDesignerPlanInput(input)
	if err != nil {
		return nil, err
	}
	now := time.Now().Format(time.RFC3339Nano)
	if strings.TrimSpace(normalized.PlanID) == "" {
		normalized.PlanID = "designer-plan-" + uuid.NewString()
		_, err = d.db.Exec(`
			INSERT INTO rpa_designer_plans
				(plan_id, workflow_id, name, description, plan_status, trigger_type, trigger_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			normalized.PlanID,
			normalized.WorkflowID,
			normalized.Name,
			normalized.Description,
			normalized.PlanStatus,
			normalized.TriggerType,
			normalized.TriggerJSON,
			now,
			now,
		)
	} else {
		_, err = d.db.Exec(`
			INSERT INTO rpa_designer_plans
				(plan_id, workflow_id, name, description, plan_status, trigger_type, trigger_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(plan_id) DO UPDATE SET
				workflow_id = excluded.workflow_id,
				name = excluded.name,
				description = excluded.description,
				plan_status = excluded.plan_status,
				trigger_type = excluded.trigger_type,
				trigger_json = excluded.trigger_json,
				updated_at = excluded.updated_at`,
			normalized.PlanID,
			normalized.WorkflowID,
			normalized.Name,
			normalized.Description,
			normalized.PlanStatus,
			normalized.TriggerType,
			normalized.TriggerJSON,
			now,
			now,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("保存 Designer 计划失败: %w", err)
	}
	return d.GetDesignerPlan(normalized.PlanID)
}

func (d *SQLiteDAO) GetDesignerPlan(planID string) (*DesignerPlanRecord, error) {
	planID = strings.TrimSpace(planID)
	if planID == "" {
		return nil, fmt.Errorf("Designer 计划 ID 不能为空")
	}
	row := d.db.QueryRow(`
		SELECT plan_id, workflow_id, name, description, plan_status, trigger_type, trigger_json, created_at, updated_at
		FROM rpa_designer_plans
		WHERE plan_id = ?`, planID)
	plan, err := scanDesignerPlan(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("Designer 计划不存在: %s", planID)
	}
	if err != nil {
		return nil, fmt.Errorf("查询 Designer 计划失败: %w", err)
	}
	return plan, nil
}

func (d *SQLiteDAO) CopyDesignerPlan(planID string) (*DesignerPlanRecord, error) {
	source, err := d.GetDesignerPlan(planID)
	if err != nil {
		return nil, err
	}
	return d.SaveDesignerPlan(DesignerPlanInput{
		WorkflowID:  source.WorkflowID,
		Name:        source.Name + " 副本",
		Description: source.Description,
		PlanStatus:  source.PlanStatus,
		TriggerType: source.TriggerType,
		TriggerJSON: source.TriggerJSON,
	})
}

func (d *SQLiteDAO) DeleteDesignerPlan(planID string) error {
	planID = strings.TrimSpace(planID)
	if planID == "" {
		return fmt.Errorf("Designer 计划 ID 不能为空")
	}
	result, err := d.db.Exec(`DELETE FROM rpa_designer_plans WHERE plan_id = ?`, planID)
	if err != nil {
		return fmt.Errorf("删除 Designer 计划失败: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("Designer 计划不存在: %s", planID)
	}
	return nil
}

func (d *SQLiteDAO) ListDesignerWorkflowVersions(workflowID string, limit int) ([]DesignerWorkflowVersionRecord, error) {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := d.db.Query(`
		SELECT version_id, workflow_id, version_no, name, remark, status, definition_json, source_version_id, created_at
		FROM rpa_designer_workflow_versions
		WHERE workflow_id = ?
		ORDER BY version_no DESC, created_at DESC
		LIMIT ?`, workflowID, limit)
	if err != nil {
		return nil, fmt.Errorf("查询 Designer 工作流版本失败: %w", err)
	}
	defer rows.Close()

	versions := []DesignerWorkflowVersionRecord{}
	for rows.Next() {
		version, err := scanDesignerWorkflowVersion(rows)
		if err != nil {
			return nil, err
		}
		versions = append(versions, *version)
	}
	return versions, rows.Err()
}

func (d *SQLiteDAO) SaveDesignerWorkflowVersion(input DesignerWorkflowVersionInput) (*DesignerWorkflowVersionRecord, error) {
	normalized, err := normalizeDesignerWorkflowVersionInput(input)
	if err != nil {
		return nil, err
	}
	if _, err := d.GetWorkflow(normalized.WorkflowID); err != nil {
		return nil, err
	}

	tx, err := d.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("开启 Designer 工作流版本事务失败: %w", err)
	}
	defer tx.Rollback()

	versionNo := 1
	if err := tx.QueryRow(
		`SELECT COALESCE(MAX(version_no), 0) + 1 FROM rpa_designer_workflow_versions WHERE workflow_id = ?`,
		normalized.WorkflowID,
	).Scan(&versionNo); err != nil {
		return nil, fmt.Errorf("计算 Designer 工作流版本号失败: %w", err)
	}

	now := time.Now().Format(time.RFC3339Nano)
	versionID := "designer-workflow-version-" + uuid.NewString()
	name := strings.TrimSpace(normalized.Name)
	if name == "" {
		name = fmt.Sprintf("%s v%d", designerWorkflowVersionStatusText(normalized.Status), versionNo)
	}

	_, err = tx.Exec(`
		INSERT INTO rpa_designer_workflow_versions
			(version_id, workflow_id, version_no, name, remark, status, definition_json, source_version_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		versionID,
		normalized.WorkflowID,
		versionNo,
		name,
		normalized.Remark,
		normalized.Status,
		normalized.DefinitionJSON,
		normalized.SourceVersionID,
		now,
	)
	if err != nil {
		return nil, fmt.Errorf("保存 Designer 工作流版本失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交 Designer 工作流版本事务失败: %w", err)
	}
	return d.GetDesignerWorkflowVersion(versionID)
}

func (d *SQLiteDAO) GetDesignerWorkflowVersion(versionID string) (*DesignerWorkflowVersionRecord, error) {
	versionID = strings.TrimSpace(versionID)
	if versionID == "" {
		return nil, fmt.Errorf("Designer 工作流版本 ID 不能为空")
	}
	row := d.db.QueryRow(`
		SELECT version_id, workflow_id, version_no, name, remark, status, definition_json, source_version_id, created_at
		FROM rpa_designer_workflow_versions
		WHERE version_id = ?`, versionID)
	version, err := scanDesignerWorkflowVersion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("Designer 工作流版本不存在: %s", versionID)
	}
	if err != nil {
		return nil, fmt.Errorf("查询 Designer 工作流版本失败: %w", err)
	}
	return version, nil
}

func (d *SQLiteDAO) DeleteDesignerWorkflowVersion(versionID string) error {
	versionID = strings.TrimSpace(versionID)
	if versionID == "" {
		return fmt.Errorf("Designer 工作流版本 ID 不能为空")
	}
	result, err := d.db.Exec(`DELETE FROM rpa_designer_workflow_versions WHERE version_id = ?`, versionID)
	if err != nil {
		return fmt.Errorf("删除 Designer 工作流版本失败: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("Designer 工作流版本不存在: %s", versionID)
	}
	return nil
}

func (d *SQLiteDAO) RestoreDesignerWorkflowVersion(workflowID string, versionID string) (*Workflow, *DesignerWorkflowVersionRecord, error) {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return nil, nil, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	version, err := d.GetDesignerWorkflowVersion(versionID)
	if err != nil {
		return nil, nil, err
	}
	if version.WorkflowID != workflowID {
		return nil, nil, fmt.Errorf("Designer 工作流版本不属于当前工作流")
	}
	current, err := d.GetWorkflow(workflowID)
	if err != nil {
		return nil, nil, err
	}
	normalizedWorkflow, err := normalizeWorkflowInput(WorkflowInput{
		Name:           current.Name,
		Remark:         current.Remark,
		DefinitionJSON: version.DefinitionJSON,
	})
	if err != nil {
		return nil, nil, err
	}
	normalizedVersion, err := normalizeDesignerWorkflowVersionInput(DesignerWorkflowVersionInput{
		WorkflowID:      workflowID,
		Name:            "回滚自 " + version.Name,
		Remark:          current.Remark,
		Status:          DesignerWorkflowVersionStatusRestored,
		DefinitionJSON:  version.DefinitionJSON,
		SourceVersionID: version.VersionID,
	})
	if err != nil {
		return nil, nil, err
	}
	tx, err := d.db.Begin()
	if err != nil {
		return nil, nil, fmt.Errorf("开启 Designer 工作流恢复事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.Exec(`
		UPDATE rpa_workflows
		SET name = ?, remark = ?, definition_json = ?, updated_at = ?, revision = revision + 1
		WHERE workflow_id = ? AND revision = ?`,
		normalizedWorkflow.Name, normalizedWorkflow.Remark, normalizedWorkflow.DefinitionJSON,
		time.Now().Format(time.RFC3339), workflowID, current.Revision)
	if err != nil {
		return nil, nil, fmt.Errorf("恢复 RPA 工作流失败: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected != 1 {
		return nil, nil, fmt.Errorf("恢复冲突：工作流已被其他会话修改")
	}
	versionNo := 1
	if err := tx.QueryRow(`SELECT COALESCE(MAX(version_no), 0) + 1 FROM rpa_designer_workflow_versions WHERE workflow_id = ?`, workflowID).Scan(&versionNo); err != nil {
		return nil, nil, fmt.Errorf("计算 Designer 恢复版本号失败: %w", err)
	}
	restoredID := "designer-workflow-version-" + uuid.NewString()
	createdAt := time.Now().Format(time.RFC3339Nano)
	if _, err := tx.Exec(`
		INSERT INTO rpa_designer_workflow_versions
			(version_id, workflow_id, version_no, name, remark, status, definition_json, source_version_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		restoredID, workflowID, versionNo, normalizedVersion.Name, normalizedVersion.Remark,
		normalizedVersion.Status, normalizedVersion.DefinitionJSON, normalizedVersion.SourceVersionID, createdAt); err != nil {
		return nil, nil, fmt.Errorf("保存 Designer 恢复版本失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("提交 Designer 工作流恢复事务失败: %w", err)
	}
	workflow, err := d.GetWorkflow(workflowID)
	if err != nil {
		return nil, nil, err
	}
	restored, err := d.GetDesignerWorkflowVersion(restoredID)
	if err != nil {
		return nil, nil, err
	}
	return workflow, restored, nil
}

func (d *SQLiteDAO) ListRunsByTask(taskID string, limit int) ([]Run, error) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, fmt.Errorf("RPA 任务 ID 不能为空")
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := d.db.Query(`
		SELECT run_id, task_id, task_name, workflow_id, trigger_type, instance_run_mode,
		       status, started_at, ended_at, duration_ms, error, created_at, instance_template_id
		FROM rpa_runs
		WHERE task_id = ?
		ORDER BY created_at DESC, started_at DESC
		LIMIT ?`, taskID, limit)
	if err != nil {
		return nil, fmt.Errorf("查询 RPA 运行记录失败: %w", err)
	}
	defer rows.Close()

	runs := []Run{}
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, *run)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := d.loadRunInstancesByTask(taskID, runs); err != nil {
		return nil, err
	}
	return runs, nil
}

func (d *SQLiteDAO) GetRun(runID string) (*Run, error) {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return nil, fmt.Errorf("RPA 运行记录 ID 不能为空")
	}
	row := d.db.QueryRow(`
		SELECT run_id, task_id, task_name, workflow_id, trigger_type, instance_run_mode,
		       status, started_at, ended_at, duration_ms, error, created_at, instance_template_id
		FROM rpa_runs
		WHERE run_id = ?`, runID)
	run, err := scanRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("RPA 运行记录不存在: %s", runID)
	}
	if err != nil {
		return nil, fmt.Errorf("查询 RPA 运行记录失败: %w", err)
	}
	run.Instances, err = d.listRunInstances(run.RunID)
	if err != nil {
		return nil, err
	}
	return run, nil
}

func (d *SQLiteDAO) CreateTaskRun(task Task, triggerType string) (*Run, error) {
	task.TaskID = strings.TrimSpace(task.TaskID)
	if task.TaskID == "" {
		return nil, fmt.Errorf("RPA 任务 ID 不能为空")
	}
	if !task.Enabled {
		return nil, fmt.Errorf("RPA 任务已禁用，请启用后再运行")
	}
	templateIDs, err := TaskInstanceTemplateIDs(task.ConfigJSON)
	if err != nil {
		return nil, err
	}
	legacyTemplateID := ""
	if len(templateIDs) > 0 {
		if len(task.ProfileIDs) == 0 {
			task.ProfileIDs = make([]string, len(templateIDs))
		}
		if len(task.ProfileIDs) != len(templateIDs) {
			return nil, fmt.Errorf("实例模板与运行实例数量不一致")
		}
		if len(templateIDs) == 1 {
			legacyTemplateID = templateIDs[0]
		}
	} else if len(task.ProfileIDs) == 0 {
		return nil, fmt.Errorf("RPA 任务未绑定实例，无法运行")
	}
	triggerType = normalizeRunTrigger(triggerType)

	now := time.Now()
	startedAt := now.Format(time.RFC3339Nano)
	runID := "rpa-run-" + uuid.NewString()

	tx, err := d.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("开启 RPA 运行记录事务失败: %w", err)
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
		INSERT INTO rpa_runs
			(run_id, task_id, task_name, workflow_id, trigger_type, instance_run_mode,
			 status, started_at, ended_at, duration_ms, error, created_at, instance_template_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		runID,
		task.TaskID,
		task.TaskName,
		task.WorkflowID,
		triggerType,
		task.InstanceRunMode,
		RunStatusRunning,
		startedAt,
		"",
		0,
		"",
		startedAt,
		legacyTemplateID,
	)
	if err != nil {
		return nil, fmt.Errorf("创建 RPA 运行记录失败: %w", err)
	}

	for index, profileID := range task.ProfileIDs {
		templateID := ""
		if len(templateIDs) > 0 {
			templateID = templateIDs[index]
		}
		if _, err := tx.Exec(`
			INSERT INTO rpa_run_instances
				(run_instance_id, run_id, profile_id, sort_order, status, started_at, ended_at,
				 duration_ms, error, created_at, designer_run_id, designer_status, designer_step_count, retry_count, instance_template_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			"rpa-run-instance-"+uuid.NewString(),
			runID,
			profileID,
			index,
			RunStatusRunning,
			"",
			"",
			0,
			"",
			startedAt,
			"",
			"",
			0,
			0,
			templateID,
		); err != nil {
			return nil, fmt.Errorf("创建 RPA 实例运行记录失败: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交 RPA 运行记录事务失败: %w", err)
	}
	return d.GetRun(runID)
}

func (d *SQLiteDAO) CompleteRunInstance(runInstanceID string, status string, startedAt time.Time, endedAt time.Time, runError string) error {
	return d.CompleteRunInstanceWithResult(runInstanceID, status, startedAt, endedAt, runError, WorkflowExecutionResult{})
}

func (d *SQLiteDAO) CompleteRunInstanceWithResult(runInstanceID string, status string, startedAt time.Time, endedAt time.Time, runError string, execution WorkflowExecutionResult) error {
	runInstanceID = strings.TrimSpace(runInstanceID)
	if runInstanceID == "" {
		return fmt.Errorf("RPA 实例运行记录 ID 不能为空")
	}
	status = normalizeInstanceExecutionStatus(status)
	if startedAt.IsZero() {
		startedAt = endedAt
	}
	if endedAt.IsZero() {
		endedAt = time.Now()
	}
	durationMs := int64(0)
	if !startedAt.IsZero() && !endedAt.Before(startedAt) {
		durationMs = endedAt.Sub(startedAt).Milliseconds()
	}
	result, err := d.db.Exec(`
		UPDATE rpa_run_instances
		SET status = ?,
		    started_at = ?,
		    ended_at = ?,
		    duration_ms = ?,
		    error = ?,
		    designer_run_id = ?,
		    designer_status = ?,
		    designer_step_count = ?,
		    retry_count = ?
		WHERE run_instance_id = ?`,
		status,
		formatRunTimestamp(startedAt),
		formatRunTimestamp(endedAt),
		durationMs,
		strings.TrimSpace(runError),
		strings.TrimSpace(execution.DesignerRunID),
		strings.TrimSpace(execution.DesignerStatus),
		execution.DesignerStepCount,
		execution.RetryCount,
		runInstanceID,
	)
	if err != nil {
		return fmt.Errorf("更新 RPA 实例运行记录失败: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("RPA 实例运行记录不存在: %s", runInstanceID)
	}
	return nil
}

func (d *SQLiteDAO) GetSchedulerPolicy() (SchedulerPolicy, error) {
	row := d.db.QueryRow(`
		SELECT max_concurrent_tasks, max_concurrent_plans, max_retry_count,
		       retry_backoff_seconds, missed_window_grace_seconds,
		       compensate_missed_windows, updated_at
		FROM rpa_scheduler_policy
		WHERE policy_id = 'global'`)
	policy, err := scanSchedulerPolicy(row)
	if errors.Is(err, sql.ErrNoRows) {
		return d.SaveSchedulerPolicy(SchedulerPolicyInput{})
	}
	if err != nil {
		return SchedulerPolicy{}, fmt.Errorf("查询 RPA 调度策略失败: %w", err)
	}
	return policy, nil
}

func (d *SQLiteDAO) SaveSchedulerPolicy(input SchedulerPolicyInput) (SchedulerPolicy, error) {
	normalized := normalizeSchedulerPolicyInput(input)
	now := time.Now().Format(time.RFC3339Nano)
	if _, err := d.db.Exec(`
		INSERT INTO rpa_scheduler_policy
			(policy_id, max_concurrent_tasks, max_concurrent_plans, max_retry_count,
			 retry_backoff_seconds, missed_window_grace_seconds, compensate_missed_windows, updated_at)
		VALUES ('global', ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(policy_id) DO UPDATE SET
			max_concurrent_tasks = excluded.max_concurrent_tasks,
			max_concurrent_plans = excluded.max_concurrent_plans,
			max_retry_count = excluded.max_retry_count,
			retry_backoff_seconds = excluded.retry_backoff_seconds,
			missed_window_grace_seconds = excluded.missed_window_grace_seconds,
			compensate_missed_windows = excluded.compensate_missed_windows,
			updated_at = excluded.updated_at`,
		normalized.MaxConcurrentTasks,
		normalized.MaxConcurrentPlans,
		normalized.MaxRetryCount,
		normalized.RetryBackoffSeconds,
		normalized.MissedWindowGraceSeconds,
		boolToInt(normalized.CompensateMissedWindows),
		now,
	); err != nil {
		return SchedulerPolicy{}, fmt.Errorf("保存 RPA 调度策略失败: %w", err)
	}
	return d.GetSchedulerPolicy()
}

func (d *SQLiteDAO) GetSchedulerState(targetType string, targetID string) (*SchedulerState, error) {
	targetType = normalizeSchedulerTargetType(targetType)
	targetID = strings.TrimSpace(targetID)
	if targetID == "" {
		return nil, fmt.Errorf("调度目标 ID 不能为空")
	}
	row := d.db.QueryRow(`
		SELECT target_type, target_id, next_run_at, running, last_started_at,
		       last_finished_at, last_error, last_error_at, retry_count,
		       last_run_id, last_schedule_key, updated_at
		FROM rpa_scheduler_states
		WHERE target_type = ? AND target_id = ?`, targetType, targetID)
	state, err := scanSchedulerState(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查询 RPA 调度状态失败: %w", err)
	}
	return state, nil
}

func (d *SQLiteDAO) ListSchedulerStates() ([]SchedulerState, error) {
	rows, err := d.db.Query(`
		SELECT target_type, target_id, next_run_at, running, last_started_at,
		       last_finished_at, last_error, last_error_at, retry_count,
		       last_run_id, last_schedule_key, updated_at
		FROM rpa_scheduler_states
		ORDER BY updated_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("查询 RPA 调度状态列表失败: %w", err)
	}
	defer rows.Close()

	states := []SchedulerState{}
	for rows.Next() {
		state, err := scanSchedulerState(rows)
		if err != nil {
			return nil, err
		}
		states = append(states, *state)
	}
	return states, rows.Err()
}

func (d *SQLiteDAO) SaveSchedulerState(input SchedulerStateInput) (*SchedulerState, error) {
	normalized, err := normalizeSchedulerStateInput(input)
	if err != nil {
		return nil, err
	}
	now := time.Now().Format(time.RFC3339Nano)
	if _, err := d.db.Exec(`
		INSERT INTO rpa_scheduler_states
			(target_type, target_id, next_run_at, running, last_started_at,
			 last_finished_at, last_error, last_error_at, retry_count,
			 last_run_id, last_schedule_key, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(target_type, target_id) DO UPDATE SET
			next_run_at = excluded.next_run_at,
			running = excluded.running,
			last_started_at = excluded.last_started_at,
			last_finished_at = excluded.last_finished_at,
			last_error = excluded.last_error,
			last_error_at = excluded.last_error_at,
			retry_count = excluded.retry_count,
			last_run_id = excluded.last_run_id,
			last_schedule_key = excluded.last_schedule_key,
			updated_at = excluded.updated_at`,
		normalized.TargetType,
		normalized.TargetID,
		normalized.NextRunAt,
		boolToInt(normalized.Running),
		normalized.LastStartedAt,
		normalized.LastFinishedAt,
		normalized.LastError,
		normalized.LastErrorAt,
		normalized.RetryCount,
		normalized.LastRunID,
		normalized.LastScheduleKey,
		now,
	); err != nil {
		return nil, fmt.Errorf("保存 RPA 调度状态失败: %w", err)
	}
	return d.GetSchedulerState(normalized.TargetType, normalized.TargetID)
}

func (d *SQLiteDAO) DeleteSchedulerState(targetType string, targetID string) error {
	targetType = normalizeSchedulerTargetType(targetType)
	targetID = strings.TrimSpace(targetID)
	if targetID == "" {
		return fmt.Errorf("调度目标 ID 不能为空")
	}
	if _, err := d.db.Exec(`DELETE FROM rpa_scheduler_states WHERE target_type = ? AND target_id = ?`, targetType, targetID); err != nil {
		return fmt.Errorf("删除 RPA 调度状态失败: %w", err)
	}
	return nil
}

func (d *SQLiteDAO) CompleteTaskRun(runID string, status string, runError string) (*Run, error) {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return nil, fmt.Errorf("RPA 运行记录 ID 不能为空")
	}
	run, err := d.GetRun(runID)
	if err != nil {
		return nil, err
	}
	status = normalizeRunStatus(status)
	if status == RunStatusRunning {
		status = RunStatusFailed
	}
	taskStatus := TaskStatusFailed
	if status == RunStatusSuccess {
		taskStatus = TaskStatusSuccess
	}
	endedAt := time.Now()
	durationMs := durationSinceRunStart(run.StartedAt, endedAt)
	endedAtText := endedAt.Format(time.RFC3339)

	tx, err := d.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("开启 RPA 运行完成事务失败: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.Exec(`
		UPDATE rpa_runs
		SET status = ?, ended_at = ?, duration_ms = ?, error = ?
		WHERE run_id = ?`,
		status,
		endedAtText,
		durationMs,
		strings.TrimSpace(runError),
		runID,
	)
	if err != nil {
		return nil, fmt.Errorf("更新 RPA 运行记录失败: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return nil, fmt.Errorf("RPA 运行记录不存在: %s", runID)
	}

	_, err = tx.Exec(`
		UPDATE rpa_tasks
		SET status = ?, last_run_at = ?, run_count = run_count + 1, updated_at = ?
		WHERE task_id = ?`,
		taskStatus,
		endedAtText,
		endedAtText,
		run.TaskID,
	)
	if err != nil {
		return nil, fmt.Errorf("更新 RPA 任务运行状态失败: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交 RPA 运行完成事务失败: %w", err)
	}
	return d.GetRun(runID)
}

func (d *SQLiteDAO) RecordTaskRunFailure(taskID string, triggerType string, runError string) (*RunTaskResult, error) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, fmt.Errorf("RPA 任务 ID 不能为空")
	}
	task, err := d.GetTask(taskID)
	if err != nil {
		return nil, err
	}
	if !task.Enabled {
		return nil, fmt.Errorf("RPA 任务已禁用，请启用后再运行")
	}
	if len(task.ProfileIDs) == 0 {
		return nil, fmt.Errorf("RPA 任务未绑定实例，无法运行")
	}
	triggerType = normalizeRunTrigger(triggerType)
	runError = strings.TrimSpace(runError)
	if runError == "" {
		runError = "工作流执行器尚未接入，已记录本次运行尝试"
	}

	run, err := d.CreateTaskRun(*task, triggerType)
	if err != nil {
		return nil, err
	}
	for _, instance := range run.Instances {
		now := time.Now()
		if err := d.CompleteRunInstance(instance.RunInstanceID, RunStatusFailed, now, now, runError); err != nil {
			return nil, err
		}
	}
	completedRun, err := d.CompleteTaskRun(run.RunID, RunStatusFailed, runError)
	if err != nil {
		return nil, err
	}

	updatedTask, err := d.GetTask(task.TaskID)
	if err != nil {
		return nil, err
	}
	return &RunTaskResult{Task: *updatedTask, Run: *completedRun}, nil
}

func (d *SQLiteDAO) normalizeTaskInput(input TaskInput) (TaskInput, error) {
	taskName := strings.TrimSpace(input.TaskName)
	if taskName == "" {
		return TaskInput{}, fmt.Errorf("RPA 任务名称不能为空")
	}
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return TaskInput{}, fmt.Errorf("工作流 ID 不能为空")
	}
	if _, err := d.GetWorkflow(workflowID); err != nil {
		return TaskInput{}, err
	}

	taskType := normalizeTaskType(input.TaskType)
	startTime := strings.TrimSpace(input.StartTime)
	if taskType == TaskTypeImmediate {
		startTime = ""
	} else if startTime == "" {
		return TaskInput{}, fmt.Errorf("定时任务和循环任务必须设置开始时间")
	} else if _, err := time.Parse(time.RFC3339Nano, startTime); err != nil {
		return TaskInput{}, fmt.Errorf("开始时间格式无效: %w", err)
	}

	profileIDs := normalizeProfileIDs(input.ProfileIDs)
	templateIDs, err := TaskInstanceTemplateIDs(input.ConfigJSON)
	if err != nil {
		return TaskInput{}, err
	}
	if len(templateIDs) > 0 {
		if len(profileIDs) > 0 {
			return TaskInput{}, fmt.Errorf("已有实例和实例模板不能同时绑定")
		}
		for _, templateID := range templateIDs {
			if _, err := d.GetInstanceTemplate(templateID); err != nil {
				return TaskInput{}, err
			}
		}
	} else if len(profileIDs) == 0 {
		return TaskInput{}, fmt.Errorf("RPA 任务至少需要绑定一个实例或实例模板")
	}

	intervalValue := input.IntervalValue
	if taskType == TaskTypeLoop && intervalValue <= 0 {
		return TaskInput{}, fmt.Errorf("循环间隔必须大于 0")
	}
	if intervalValue <= 0 {
		intervalValue = 10
	}
	intervalUnit := normalizeIntervalUnit(input.IntervalUnit)

	runMode := normalizeInstanceRunMode(input.InstanceRunMode)
	if len(profileIDs)+len(templateIDs) <= 1 {
		runMode = InstanceRunModeSequential
	}
	configJSON := strings.TrimSpace(input.ConfigJSON)
	if configJSON != "" && !json.Valid([]byte(configJSON)) {
		return TaskInput{}, fmt.Errorf("RPA 任务配置 JSON 无效")
	}

	return TaskInput{
		TaskName:        taskName,
		WorkflowID:      workflowID,
		Remark:          strings.TrimSpace(input.Remark),
		TaskType:        taskType,
		StartTime:       startTime,
		ProfileIDs:      profileIDs,
		InstanceRunMode: runMode,
		IntervalValue:   intervalValue,
		IntervalUnit:    intervalUnit,
		ConfigJSON:      configJSON,
	}, nil
}

func normalizeWorkflowInput(input WorkflowInput) (WorkflowInput, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return WorkflowInput{}, fmt.Errorf("工作流名称不能为空")
	}
	definitionJSON := strings.TrimSpace(input.DefinitionJSON)
	if definitionJSON == "" {
		return WorkflowInput{}, fmt.Errorf("工作流定义不能为空")
	}
	definition, err := sharedrpa.ParseDefinitionJSON([]byte(definitionJSON), sharedrpa.DefaultLimits())
	if err != nil {
		return WorkflowInput{}, fmt.Errorf("工作流定义不符合严格 v1 契约: %w", err)
	}
	encoded, err := json.Marshal(definition)
	if err != nil {
		return WorkflowInput{}, fmt.Errorf("规范化工作流定义失败: %w", err)
	}
	return WorkflowInput{
		Name:           name,
		Remark:         strings.TrimSpace(input.Remark),
		DefinitionJSON: string(encoded),
	}, nil
}

func normalizeDesignerRunInput(input DesignerRunInput) (DesignerRunInput, error) {
	runID := strings.TrimSpace(input.RunID)
	if runID == "" {
		return DesignerRunInput{}, fmt.Errorf("Designer 运行 ID 不能为空")
	}
	resultJSON := strings.TrimSpace(input.ResultJSON)
	if resultJSON == "" {
		resultJSON = "{}"
	}
	if !json.Valid([]byte(resultJSON)) {
		return DesignerRunInput{}, fmt.Errorf("Designer 运行结果 JSON 无效")
	}
	storageJSON := strings.TrimSpace(input.StorageJSON)
	if storageJSON == "" {
		storageJSON = "{}"
	}
	if !json.Valid([]byte(storageJSON)) {
		return DesignerRunInput{}, fmt.Errorf("Designer 存储快照 JSON 无效")
	}
	startedAt := strings.TrimSpace(input.StartedAt)
	if startedAt == "" {
		startedAt = time.Now().Format(time.RFC3339Nano)
	}
	runMode := strings.TrimSpace(input.RunMode)
	if runMode == "" {
		runMode = "workflow"
	}
	status := normalizeDesignerRunStatus(input.Status)
	return DesignerRunInput{
		RunID:       runID,
		WorkflowID:  strings.TrimSpace(input.WorkflowID),
		RunMode:     runMode,
		StartNodeID: strings.TrimSpace(input.StartNodeID),
		ProfileID:   strings.TrimSpace(input.ProfileID),
		TargetURL:   strings.TrimSpace(input.TargetURL),
		Status:      status,
		StartedAt:   startedAt,
		EndedAt:     strings.TrimSpace(input.EndedAt),
		DurationMs:  input.DurationMs,
		Error:       strings.TrimSpace(input.Error),
		ResultJSON:  resultJSON,
		StorageJSON: storageJSON,
	}, nil
}

func normalizeDesignerStorageInput(input DesignerStorageInput) (DesignerStorageInput, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return DesignerStorageInput{}, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	storageJSON := strings.TrimSpace(input.StorageJSON)
	if storageJSON == "" {
		storageJSON = "{}"
	}
	if !json.Valid([]byte(storageJSON)) {
		return DesignerStorageInput{}, fmt.Errorf("Designer 存储快照 JSON 无效")
	}
	updatedRunID := strings.TrimSpace(input.UpdatedRunID)
	if updatedRunID == "" {
		updatedRunID = fmt.Sprintf("manual-%d", time.Now().UnixNano())
	}
	updatedAt := strings.TrimSpace(input.UpdatedAt)
	if updatedAt == "" {
		updatedAt = time.Now().Format(time.RFC3339Nano)
	}
	source := strings.TrimSpace(input.Source)
	switch source {
	case "run", "manual", "restore", "import":
	default:
		source = "manual"
	}
	return DesignerStorageInput{
		WorkflowID:   workflowID,
		StorageJSON:  storageJSON,
		UpdatedRunID: updatedRunID,
		UpdatedAt:    updatedAt,
		Source:       source,
	}, nil
}

func normalizeDesignerSettingsInput(input DesignerSettingsInput) (DesignerSettingsInput, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return DesignerSettingsInput{}, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	settingsJSON := strings.TrimSpace(input.SettingsJSON)
	if settingsJSON == "" {
		settingsJSON = "{}"
	}
	if !json.Valid([]byte(settingsJSON)) {
		return DesignerSettingsInput{}, fmt.Errorf("Designer 设置 JSON 无效")
	}
	updatedAt := strings.TrimSpace(input.UpdatedAt)
	if updatedAt == "" {
		updatedAt = time.Now().Format(time.RFC3339Nano)
	}
	return DesignerSettingsInput{
		WorkflowID:   workflowID,
		SettingsJSON: settingsJSON,
		UpdatedAt:    updatedAt,
	}, nil
}

func normalizeDesignerPackageInput(input DesignerPackageInput) (DesignerPackageInput, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return DesignerPackageInput{}, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return DesignerPackageInput{}, fmt.Errorf("Designer 包名称不能为空")
	}
	definitionJSON := strings.TrimSpace(input.DefinitionJSON)
	if definitionJSON == "" {
		return DesignerPackageInput{}, fmt.Errorf("Designer 包 definition 不能为空")
	}
	definition, err := sharedrpa.ParseDefinitionJSON([]byte(definitionJSON), sharedrpa.DefaultLimits())
	if err != nil {
		definition, err = sharedrpa.ParseDefinitionJSONWithPackageMetadata([]byte(definitionJSON), sharedrpa.DefaultLimits())
	}
	if err != nil {
		return DesignerPackageInput{}, fmt.Errorf("Designer 包 definition 不符合严格 v1 契约: %w", err)
	}
	encoded, err := json.Marshal(definition)
	if err != nil {
		return DesignerPackageInput{}, fmt.Errorf("规范化 Designer 包 definition 失败: %w", err)
	}
	packageType := strings.TrimSpace(input.PackageType)
	switch packageType {
	case "workflow-fragment", "blocks-group", "block-package":
	default:
		packageType = "workflow-fragment"
	}
	return DesignerPackageInput{
		PackageID:      strings.TrimSpace(input.PackageID),
		WorkflowID:     workflowID,
		Name:           name,
		Description:    strings.TrimSpace(input.Description),
		PackageType:    packageType,
		DefinitionJSON: string(encoded),
	}, nil
}

func normalizeDesignerPlanInput(input DesignerPlanInput) (DesignerPlanInput, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return DesignerPlanInput{}, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return DesignerPlanInput{}, fmt.Errorf("Designer 计划名称不能为空")
	}
	triggerJSON := strings.TrimSpace(input.TriggerJSON)
	if triggerJSON == "" {
		triggerJSON = "{}"
	}
	if !json.Valid([]byte(triggerJSON)) {
		return DesignerPlanInput{}, fmt.Errorf("Designer 计划 trigger JSON 无效")
	}
	planStatus := strings.TrimSpace(input.PlanStatus)
	switch planStatus {
	case "draft", "ready", "disabled":
	default:
		planStatus = "draft"
	}
	triggerType := strings.TrimSpace(input.TriggerType)
	switch triggerType {
	case "interval", "cron-job", "date", "specific-day":
	default:
		triggerType = "interval"
	}
	return DesignerPlanInput{
		PlanID:      strings.TrimSpace(input.PlanID),
		WorkflowID:  workflowID,
		Name:        name,
		Description: strings.TrimSpace(input.Description),
		PlanStatus:  planStatus,
		TriggerType: triggerType,
		TriggerJSON: triggerJSON,
	}, nil
}

func normalizeDesignerWorkflowVersionInput(input DesignerWorkflowVersionInput) (DesignerWorkflowVersionInput, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return DesignerWorkflowVersionInput{}, fmt.Errorf("RPA 工作流 ID 不能为空")
	}
	definitionJSON := strings.TrimSpace(input.DefinitionJSON)
	if definitionJSON == "" {
		return DesignerWorkflowVersionInput{}, fmt.Errorf("Designer 工作流版本 definition 不能为空")
	}
	definition, err := sharedrpa.ParseDefinitionJSON([]byte(definitionJSON), sharedrpa.DefaultLimits())
	if err != nil {
		return DesignerWorkflowVersionInput{}, fmt.Errorf("Designer 工作流版本 definition 不符合严格 v1 契约: %w", err)
	}
	encoded, err := json.Marshal(definition)
	if err != nil {
		return DesignerWorkflowVersionInput{}, fmt.Errorf("规范化 Designer 工作流版本 definition 失败: %w", err)
	}
	return DesignerWorkflowVersionInput{
		WorkflowID:      workflowID,
		Name:            strings.TrimSpace(input.Name),
		Remark:          strings.TrimSpace(input.Remark),
		Status:          normalizeDesignerWorkflowVersionStatus(input.Status),
		DefinitionJSON:  string(encoded),
		SourceVersionID: strings.TrimSpace(input.SourceVersionID),
	}, nil
}

type rpaSQLExecutor interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func saveDesignerStorageVersionWithExecutor(executor rpaSQLExecutor, input DesignerStorageInput) error {
	normalized, err := normalizeDesignerStorageInput(input)
	if err != nil {
		return err
	}
	versionID := "storage-version-" + uuid.NewString()
	if _, err := executor.Exec(`
		INSERT INTO rpa_designer_storage_versions
			(version_id, workflow_id, source, source_id, storage_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		versionID,
		normalized.WorkflowID,
		normalized.Source,
		normalized.UpdatedRunID,
		normalized.StorageJSON,
		normalized.UpdatedAt,
	); err != nil {
		return fmt.Errorf("保存 Designer 存储版本失败: %w", err)
	}
	return nil
}

func normalizeDesignerRunStatus(value string) string {
	switch strings.TrimSpace(value) {
	case RunStatusSuccess:
		return RunStatusSuccess
	case RunStatusFailed:
		return RunStatusFailed
	case RunStatusCancelled:
		return RunStatusCancelled
	case "paused":
		return "paused"
	default:
		return RunStatusRunning
	}
}

func normalizeDesignerWorkflowVersionStatus(value string) string {
	switch strings.TrimSpace(value) {
	case DesignerWorkflowVersionStatusPublished:
		return DesignerWorkflowVersionStatusPublished
	case DesignerWorkflowVersionStatusRestored:
		return DesignerWorkflowVersionStatusRestored
	default:
		return DesignerWorkflowVersionStatusDraft
	}
}

func designerWorkflowVersionStatusText(status string) string {
	switch normalizeDesignerWorkflowVersionStatus(status) {
	case DesignerWorkflowVersionStatusPublished:
		return "发布版本"
	case DesignerWorkflowVersionStatusRestored:
		return "回滚版本"
	default:
		return "草稿版本"
	}
}

func normalizeDesignerRunHistoryStatus(value string) string {
	switch strings.TrimSpace(value) {
	case RunStatusSuccess:
		return RunStatusSuccess
	case RunStatusFailed:
		return RunStatusFailed
	case RunStatusCancelled:
		return RunStatusCancelled
	case RunStatusRunning:
		return RunStatusRunning
	case "paused":
		return "paused"
	default:
		return ""
	}
}

func normalizeDesignerStorageVersionSource(value string) string {
	switch strings.TrimSpace(value) {
	case "run", "manual", "restore", "import":
		return strings.TrimSpace(value)
	default:
		return ""
	}
}

func normalizeTaskType(value string) string {
	switch strings.TrimSpace(value) {
	case TaskTypeScheduled:
		return TaskTypeScheduled
	case TaskTypeLoop:
		return TaskTypeLoop
	default:
		return TaskTypeImmediate
	}
}

func normalizeTaskStatus(value string) string {
	switch strings.TrimSpace(value) {
	case TaskStatusSuccess:
		return TaskStatusSuccess
	case TaskStatusFailed:
		return TaskStatusFailed
	default:
		return TaskStatusPending
	}
}

func normalizeRunStatus(value string) string {
	switch strings.TrimSpace(value) {
	case RunStatusSuccess:
		return RunStatusSuccess
	case RunStatusFailed:
		return RunStatusFailed
	case RunStatusPartialFailed:
		return RunStatusPartialFailed
	case RunStatusCancelled:
		return RunStatusCancelled
	default:
		return RunStatusRunning
	}
}

func normalizeRunTrigger(value string) string {
	switch strings.TrimSpace(value) {
	case RunTriggerScheduled:
		return RunTriggerScheduled
	case RunTriggerLoop:
		return RunTriggerLoop
	case RunTriggerRetry:
		return RunTriggerRetry
	default:
		return RunTriggerManual
	}
}

func normalizeInstanceRunMode(value string) string {
	if strings.TrimSpace(value) == InstanceRunModeParallel {
		return InstanceRunModeParallel
	}
	return InstanceRunModeSequential
}

func normalizeIntervalUnit(value string) string {
	switch strings.TrimSpace(value) {
	case IntervalUnitHour:
		return IntervalUnitHour
	case IntervalUnitDay:
		return IntervalUnitDay
	default:
		return IntervalUnitMinute
	}
}

func normalizeProfileIDs(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		profileID := strings.TrimSpace(value)
		if profileID == "" {
			continue
		}
		if _, ok := seen[profileID]; ok {
			continue
		}
		seen[profileID] = struct{}{}
		out = append(out, profileID)
	}
	return out
}

func formatRunTimestamp(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format(time.RFC3339)
}

func durationSinceRunStart(startedAt string, endedAt time.Time) int64 {
	startedAt = strings.TrimSpace(startedAt)
	if startedAt == "" || endedAt.IsZero() {
		return 0
	}
	start, err := time.Parse(time.RFC3339Nano, startedAt)
	if err != nil {
		return 0
	}
	if endedAt.Before(start) {
		return 0
	}
	return endedAt.Sub(start).Milliseconds()
}

func normalizeSchedulerPolicyInput(input SchedulerPolicyInput) SchedulerPolicyInput {
	policy := normalizeSchedulerPolicy(SchedulerPolicy{
		MaxConcurrentTasks:       input.MaxConcurrentTasks,
		MaxConcurrentPlans:       input.MaxConcurrentPlans,
		MaxRetryCount:            input.MaxRetryCount,
		RetryBackoffSeconds:      input.RetryBackoffSeconds,
		MissedWindowGraceSeconds: input.MissedWindowGraceSeconds,
		CompensateMissedWindows:  input.CompensateMissedWindows,
	})
	return SchedulerPolicyInput{
		MaxConcurrentTasks:       policy.MaxConcurrentTasks,
		MaxConcurrentPlans:       policy.MaxConcurrentPlans,
		MaxRetryCount:            policy.MaxRetryCount,
		RetryBackoffSeconds:      policy.RetryBackoffSeconds,
		MissedWindowGraceSeconds: policy.MissedWindowGraceSeconds,
		CompensateMissedWindows:  policy.CompensateMissedWindows,
	}
}

func normalizeSchedulerPolicy(input SchedulerPolicy) SchedulerPolicy {
	if input.MaxConcurrentTasks <= 0 {
		input.MaxConcurrentTasks = 2
	}
	if input.MaxConcurrentTasks > 20 {
		input.MaxConcurrentTasks = 20
	}
	if input.MaxConcurrentPlans <= 0 {
		input.MaxConcurrentPlans = 2
	}
	if input.MaxConcurrentPlans > 20 {
		input.MaxConcurrentPlans = 20
	}
	if input.MaxRetryCount < 0 {
		input.MaxRetryCount = 0
	}
	if input.MaxRetryCount > 10 {
		input.MaxRetryCount = 10
	}
	if input.RetryBackoffSeconds <= 0 {
		input.RetryBackoffSeconds = 30
	}
	if input.RetryBackoffSeconds > 24*60*60 {
		input.RetryBackoffSeconds = 24 * 60 * 60
	}
	if input.MissedWindowGraceSeconds < 0 {
		input.MissedWindowGraceSeconds = 0
	}
	if input.MissedWindowGraceSeconds == 0 {
		input.MissedWindowGraceSeconds = 300
	}
	if input.MissedWindowGraceSeconds > 30*24*60*60 {
		input.MissedWindowGraceSeconds = 30 * 24 * 60 * 60
	}
	return input
}

func normalizeSchedulerStateInput(input SchedulerStateInput) (SchedulerStateInput, error) {
	targetType := normalizeSchedulerTargetType(input.TargetType)
	targetID := strings.TrimSpace(input.TargetID)
	if targetID == "" {
		return SchedulerStateInput{}, fmt.Errorf("调度目标 ID 不能为空")
	}
	retryCount := input.RetryCount
	if retryCount < 0 {
		retryCount = 0
	}
	return SchedulerStateInput{
		TargetType:      targetType,
		TargetID:        targetID,
		NextRunAt:       strings.TrimSpace(input.NextRunAt),
		Running:         input.Running,
		LastStartedAt:   strings.TrimSpace(input.LastStartedAt),
		LastFinishedAt:  strings.TrimSpace(input.LastFinishedAt),
		LastError:       strings.TrimSpace(input.LastError),
		LastErrorAt:     strings.TrimSpace(input.LastErrorAt),
		RetryCount:      retryCount,
		LastRunID:       strings.TrimSpace(input.LastRunID),
		LastScheduleKey: strings.TrimSpace(input.LastScheduleKey),
	}, nil
}

func normalizeSchedulerTargetType(value string) string {
	switch strings.TrimSpace(value) {
	case SchedulerTargetDesignerPlan:
		return SchedulerTargetDesignerPlan
	default:
		return SchedulerTargetRpaTask
	}
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func replaceTaskInstances(tx *sql.Tx, taskID string, profileIDs []string, createdAt string) error {
	if _, err := tx.Exec(`DELETE FROM rpa_task_instances WHERE task_id = ?`, taskID); err != nil {
		return fmt.Errorf("清理 RPA 任务绑定实例失败: %w", err)
	}
	for index, profileID := range profileIDs {
		if _, err := tx.Exec(`
			INSERT INTO rpa_task_instances (task_id, profile_id, sort_order, created_at)
			VALUES (?, ?, ?, ?)`,
			taskID,
			profileID,
			index,
			createdAt,
		); err != nil {
			return fmt.Errorf("保存 RPA 任务绑定实例失败: %w", err)
		}
	}
	return nil
}

func (d *SQLiteDAO) loadTaskProfileIDs(tasks []Task) error {
	if len(tasks) == 0 {
		return nil
	}
	byID := make(map[string]*Task, len(tasks))
	for i := range tasks {
		tasks[i].ProfileIDs = []string{}
		byID[tasks[i].TaskID] = &tasks[i]
	}
	rows, err := d.db.Query(`
		SELECT task_id, profile_id
		FROM rpa_task_instances
		ORDER BY task_id ASC, sort_order ASC, id ASC`)
	if err != nil {
		return fmt.Errorf("查询 RPA 任务绑定实例失败: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var taskID string
		var profileID string
		if err := rows.Scan(&taskID, &profileID); err != nil {
			return err
		}
		if task := byID[taskID]; task != nil {
			task.ProfileIDs = append(task.ProfileIDs, profileID)
		}
	}
	return rows.Err()
}

func (d *SQLiteDAO) listTaskProfileIDs(taskID string) ([]string, error) {
	rows, err := d.db.Query(`
		SELECT profile_id
		FROM rpa_task_instances
		WHERE task_id = ?
		ORDER BY sort_order ASC, id ASC`, taskID)
	if err != nil {
		return nil, fmt.Errorf("查询 RPA 任务绑定实例失败: %w", err)
	}
	defer rows.Close()

	profileIDs := []string{}
	for rows.Next() {
		var profileID string
		if err := rows.Scan(&profileID); err != nil {
			return nil, err
		}
		profileIDs = append(profileIDs, profileID)
	}
	return profileIDs, rows.Err()
}

func (d *SQLiteDAO) loadRunInstancesByTask(taskID string, runs []Run) error {
	if len(runs) == 0 {
		return nil
	}
	byID := make(map[string]*Run, len(runs))
	for i := range runs {
		runs[i].Instances = []RunInstance{}
		byID[runs[i].RunID] = &runs[i]
	}
	rows, err := d.db.Query(`
		SELECT i.run_instance_id, i.run_id, i.profile_id, i.sort_order,
		       i.status, i.started_at, i.ended_at, i.duration_ms, i.error, i.created_at,
		       i.designer_run_id, i.designer_status, i.designer_step_count, i.retry_count, i.instance_template_id
		FROM rpa_run_instances i
		INNER JOIN rpa_runs r ON r.run_id = i.run_id
		WHERE r.task_id = ?
		ORDER BY r.created_at DESC, i.sort_order ASC`, taskID)
	if err != nil {
		return fmt.Errorf("查询 RPA 实例运行记录失败: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		instance, err := scanRunInstance(rows)
		if err != nil {
			return err
		}
		if run := byID[instance.RunID]; run != nil {
			run.Instances = append(run.Instances, *instance)
		}
	}
	return rows.Err()
}

func (d *SQLiteDAO) listRunInstances(runID string) ([]RunInstance, error) {
	rows, err := d.db.Query(`
		SELECT run_instance_id, run_id, profile_id, sort_order,
		       status, started_at, ended_at, duration_ms, error, created_at,
		       designer_run_id, designer_status, designer_step_count, retry_count, instance_template_id
		FROM rpa_run_instances
		WHERE run_id = ?
		ORDER BY sort_order ASC`, runID)
	if err != nil {
		return nil, fmt.Errorf("查询 RPA 实例运行记录失败: %w", err)
	}
	defer rows.Close()

	instances := []RunInstance{}
	for rows.Next() {
		instance, err := scanRunInstance(rows)
		if err != nil {
			return nil, err
		}
		instances = append(instances, *instance)
	}
	return instances, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanWorkflow(s scanner) (*Workflow, error) {
	var workflow Workflow
	err := s.Scan(
		&workflow.WorkflowID,
		&workflow.Name,
		&workflow.Remark,
		&workflow.DefinitionJSON,
		&workflow.CreatedAt,
		&workflow.UpdatedAt,
		&workflow.Revision,
	)
	if err != nil {
		return nil, err
	}
	return &workflow, nil
}

func scanTask(s scanner) (*Task, error) {
	var task Task
	var enabled int
	err := s.Scan(
		&task.TaskID,
		&task.TaskName,
		&task.WorkflowID,
		&task.Remark,
		&task.TaskType,
		&task.StartTime,
		&task.Status,
		&enabled,
		&task.InstanceRunMode,
		&task.IntervalValue,
		&task.IntervalUnit,
		&task.CreatedAt,
		&task.UpdatedAt,
		&task.LastRunAt,
		&task.RunCount,
		&task.ConfigJSON,
	)
	if err != nil {
		return nil, err
	}
	task.Enabled = enabled == 1
	task.TaskType = normalizeTaskType(task.TaskType)
	task.Status = normalizeTaskStatus(task.Status)
	task.InstanceRunMode = normalizeInstanceRunMode(task.InstanceRunMode)
	task.IntervalUnit = normalizeIntervalUnit(task.IntervalUnit)
	if task.IntervalValue <= 0 {
		task.IntervalValue = 10
	}
	if task.ProfileIDs == nil {
		task.ProfileIDs = []string{}
	}
	return &task, nil
}

func scanRun(s scanner) (*Run, error) {
	var run Run
	err := s.Scan(
		&run.RunID,
		&run.TaskID,
		&run.TaskName,
		&run.WorkflowID,
		&run.TriggerType,
		&run.InstanceRunMode,
		&run.Status,
		&run.StartedAt,
		&run.EndedAt,
		&run.DurationMs,
		&run.Error,
		&run.CreatedAt,
		&run.InstanceTemplateID,
	)
	if err != nil {
		return nil, err
	}
	run.TriggerType = normalizeRunTrigger(run.TriggerType)
	run.InstanceRunMode = normalizeInstanceRunMode(run.InstanceRunMode)
	run.Status = normalizeRunStatus(run.Status)
	if run.Instances == nil {
		run.Instances = []RunInstance{}
	}
	return &run, nil
}

func scanDesignerRun(s scanner) (*DesignerRunRecord, error) {
	var run DesignerRunRecord
	err := s.Scan(
		&run.RunID,
		&run.WorkflowID,
		&run.RunMode,
		&run.StartNodeID,
		&run.ProfileID,
		&run.TargetURL,
		&run.Status,
		&run.StartedAt,
		&run.EndedAt,
		&run.DurationMs,
		&run.Error,
		&run.ResultJSON,
		&run.StorageJSON,
		&run.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &run, nil
}

func scanDesignerStorageVersion(s scanner) (*DesignerStorageVersionRecord, error) {
	var version DesignerStorageVersionRecord
	err := s.Scan(
		&version.VersionID,
		&version.WorkflowID,
		&version.Source,
		&version.SourceID,
		&version.StorageJSON,
		&version.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &version, nil
}

func scanDesignerPackage(s scanner) (*DesignerPackageRecord, error) {
	var pkg DesignerPackageRecord
	err := s.Scan(
		&pkg.PackageID,
		&pkg.WorkflowID,
		&pkg.Name,
		&pkg.Description,
		&pkg.PackageType,
		&pkg.DefinitionJSON,
		&pkg.CreatedAt,
		&pkg.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &pkg, nil
}

func scanDesignerPlan(s scanner) (*DesignerPlanRecord, error) {
	var plan DesignerPlanRecord
	err := s.Scan(
		&plan.PlanID,
		&plan.WorkflowID,
		&plan.Name,
		&plan.Description,
		&plan.PlanStatus,
		&plan.TriggerType,
		&plan.TriggerJSON,
		&plan.CreatedAt,
		&plan.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &plan, nil
}

func scanDesignerWorkflowVersion(s scanner) (*DesignerWorkflowVersionRecord, error) {
	var version DesignerWorkflowVersionRecord
	err := s.Scan(
		&version.VersionID,
		&version.WorkflowID,
		&version.VersionNo,
		&version.Name,
		&version.Remark,
		&version.Status,
		&version.DefinitionJSON,
		&version.SourceVersionID,
		&version.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	version.Status = normalizeDesignerWorkflowVersionStatus(version.Status)
	return &version, nil
}

func scanRunInstance(s scanner) (*RunInstance, error) {
	var instance RunInstance
	err := s.Scan(
		&instance.RunInstanceID,
		&instance.RunID,
		&instance.ProfileID,
		&instance.SortOrder,
		&instance.Status,
		&instance.StartedAt,
		&instance.EndedAt,
		&instance.DurationMs,
		&instance.Error,
		&instance.CreatedAt,
		&instance.DesignerRunID,
		&instance.DesignerStatus,
		&instance.DesignerStepCount,
		&instance.RetryCount,
		&instance.InstanceTemplateID,
	)
	if err != nil {
		return nil, err
	}
	instance.Status = normalizeRunStatus(instance.Status)
	return &instance, nil
}

func scanSchedulerPolicy(s scanner) (SchedulerPolicy, error) {
	var policy SchedulerPolicy
	var compensate int
	err := s.Scan(
		&policy.MaxConcurrentTasks,
		&policy.MaxConcurrentPlans,
		&policy.MaxRetryCount,
		&policy.RetryBackoffSeconds,
		&policy.MissedWindowGraceSeconds,
		&compensate,
		&policy.UpdatedAt,
	)
	if err != nil {
		return SchedulerPolicy{}, err
	}
	policy.CompensateMissedWindows = compensate != 0
	return normalizeSchedulerPolicy(policy), nil
}

func scanSchedulerState(s scanner) (*SchedulerState, error) {
	var state SchedulerState
	var running int
	err := s.Scan(
		&state.TargetType,
		&state.TargetID,
		&state.NextRunAt,
		&running,
		&state.LastStartedAt,
		&state.LastFinishedAt,
		&state.LastError,
		&state.LastErrorAt,
		&state.RetryCount,
		&state.LastRunID,
		&state.LastScheduleKey,
		&state.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	state.TargetType = normalizeSchedulerTargetType(state.TargetType)
	state.Running = running != 0
	if state.RetryCount < 0 {
		state.RetryCount = 0
	}
	return &state, nil
}

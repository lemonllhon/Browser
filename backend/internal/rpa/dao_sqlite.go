package rpa

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type SQLiteDAO struct {
	db *sql.DB
}

func NewSQLiteDAO(db *sql.DB) *SQLiteDAO {
	return &SQLiteDAO{db: db}
}

func (d *SQLiteDAO) ListWorkflows() ([]Workflow, error) {
	rows, err := d.db.Query(`
		SELECT workflow_id, name, remark, definition_json, created_at, updated_at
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
		SELECT workflow_id, name, remark, definition_json, created_at, updated_at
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
	result, err := d.db.Exec(`
		UPDATE rpa_workflows
		SET name = ?, remark = ?, definition_json = ?, updated_at = ?
		WHERE workflow_id = ?`,
		normalized.Name,
		normalized.Remark,
		normalized.DefinitionJSON,
		time.Now().Format(time.RFC3339),
		workflowID,
	)
	if err != nil {
		return nil, fmt.Errorf("更新 RPA 工作流失败: %w", err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return nil, fmt.Errorf("RPA 工作流不存在: %s", workflowID)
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
		       created_at, updated_at, last_run_at, run_count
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
		       created_at, updated_at, last_run_at, run_count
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
			 created_at, updated_at, last_run_at, run_count)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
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
	)
	if err != nil {
		return nil, fmt.Errorf("创建 RPA 任务失败: %w", err)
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
		       status, started_at, ended_at, duration_ms, error, created_at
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
		       status, started_at, ended_at, duration_ms, error, created_at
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
	if len(task.ProfileIDs) == 0 {
		return nil, fmt.Errorf("RPA 任务未绑定实例，无法运行")
	}
	triggerType = normalizeRunTrigger(triggerType)

	now := time.Now()
	startedAt := now.Format(time.RFC3339)
	runID := "rpa-run-" + uuid.NewString()

	tx, err := d.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("开启 RPA 运行记录事务失败: %w", err)
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
		INSERT INTO rpa_runs
			(run_id, task_id, task_name, workflow_id, trigger_type, instance_run_mode,
			 status, started_at, ended_at, duration_ms, error, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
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
	)
	if err != nil {
		return nil, fmt.Errorf("创建 RPA 运行记录失败: %w", err)
	}

	for index, profileID := range task.ProfileIDs {
		if _, err := tx.Exec(`
			INSERT INTO rpa_run_instances
				(run_instance_id, run_id, profile_id, sort_order, status, started_at, ended_at, duration_ms, error, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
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
		SET status = ?, started_at = ?, ended_at = ?, duration_ms = ?, error = ?
		WHERE run_instance_id = ?`,
		status,
		formatRunTimestamp(startedAt),
		formatRunTimestamp(endedAt),
		durationMs,
		strings.TrimSpace(runError),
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
	if len(profileIDs) == 0 {
		return TaskInput{}, fmt.Errorf("RPA 任务至少需要绑定一个实例")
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
	if len(profileIDs) <= 1 {
		runMode = InstanceRunModeSequential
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
	}, nil
}

func normalizeWorkflowInput(input WorkflowInput) (WorkflowInput, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return WorkflowInput{}, fmt.Errorf("工作流名称不能为空")
	}
	definitionJSON := strings.TrimSpace(input.DefinitionJSON)
	if definitionJSON == "" {
		definitionJSON = "{}"
	}
	if !json.Valid([]byte(definitionJSON)) {
		return WorkflowInput{}, fmt.Errorf("工作流定义 JSON 无效")
	}
	return WorkflowInput{
		Name:           name,
		Remark:         strings.TrimSpace(input.Remark),
		DefinitionJSON: definitionJSON,
	}, nil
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
		       i.status, i.started_at, i.ended_at, i.duration_ms, i.error, i.created_at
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
		       status, started_at, ended_at, duration_ms, error, created_at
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
	)
	if err != nil {
		return nil, err
	}
	instance.Status = normalizeRunStatus(instance.Status)
	return &instance, nil
}

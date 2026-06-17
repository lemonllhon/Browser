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

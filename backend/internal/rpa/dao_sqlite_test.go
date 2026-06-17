package rpa

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ant-chrome/backend/internal/database"
)

func TestSQLiteDAOTaskCRUD(t *testing.T) {
	db, err := database.NewDB(filepath.Join(t.TempDir(), "rpa-test.db"))
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	dao := NewSQLiteDAO(db.GetConn())
	workflows, err := dao.ListWorkflows()
	if err != nil {
		t.Fatalf("list workflows: %v", err)
	}
	if len(workflows) != 0 {
		t.Fatalf("expected no seeded workflows, got %d", len(workflows))
	}
	tasks, err := dao.ListTasks()
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	if len(tasks) != 0 {
		t.Fatalf("expected no seeded tasks, got %d", len(tasks))
	}

	workflow, err := dao.CreateWorkflow(WorkflowInput{
		Name:           "订单状态检查",
		Remark:         "真实持久化工作流目录项",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	if workflow.WorkflowID == "" {
		t.Fatalf("expected generated workflow id")
	}

	startTime := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	task, err := dao.CreateTask(TaskInput{
		TaskName:        "每日订单状态检查",
		WorkflowID:      workflow.WorkflowID,
		Remark:          "测试任务",
		TaskType:        TaskTypeLoop,
		StartTime:       startTime,
		ProfileIDs:      []string{"profile-b", "profile-a", "profile-b"},
		InstanceRunMode: InstanceRunModeParallel,
		IntervalValue:   15,
		IntervalUnit:    IntervalUnitMinute,
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if task.TaskID == "" {
		t.Fatalf("expected generated task id")
	}
	if got, want := task.ProfileIDs, []string{"profile-b", "profile-a"}; !sameStrings(got, want) {
		t.Fatalf("profile ids = %#v, want %#v", got, want)
	}
	if !task.Enabled || task.Status != TaskStatusPending {
		t.Fatalf("unexpected task state: enabled=%v status=%s", task.Enabled, task.Status)
	}

	updated, err := dao.UpdateTask(task.TaskID, TaskInput{
		TaskName:        "每日订单状态复查",
		WorkflowID:      workflow.WorkflowID,
		TaskType:        TaskTypeScheduled,
		StartTime:       startTime,
		ProfileIDs:      []string{"profile-a"},
		InstanceRunMode: InstanceRunModeParallel,
		IntervalValue:   0,
		IntervalUnit:    IntervalUnitHour,
	})
	if err != nil {
		t.Fatalf("update task: %v", err)
	}
	if updated.TaskName != "每日订单状态复查" {
		t.Fatalf("task name = %s", updated.TaskName)
	}
	if got, want := updated.ProfileIDs, []string{"profile-a"}; !sameStrings(got, want) {
		t.Fatalf("updated profile ids = %#v, want %#v", got, want)
	}
	if updated.InstanceRunMode != InstanceRunModeSequential {
		t.Fatalf("single profile should force sequential mode, got %s", updated.InstanceRunMode)
	}
	if updated.IntervalValue != 10 {
		t.Fatalf("non-loop interval default = %d, want 10", updated.IntervalValue)
	}

	disabled, err := dao.SetTaskEnabled(task.TaskID, false)
	if err != nil {
		t.Fatalf("disable task: %v", err)
	}
	if disabled.Enabled {
		t.Fatalf("task should be disabled")
	}

	enabled, err := dao.SetTaskEnabled(task.TaskID, true)
	if err != nil {
		t.Fatalf("enable task: %v", err)
	}
	result, err := dao.RecordTaskRunFailure(enabled.TaskID, RunTriggerManual, "runner not ready")
	if err != nil {
		t.Fatalf("record run failure: %v", err)
	}
	if result.Task.Status != TaskStatusFailed || result.Task.RunCount != 1 {
		t.Fatalf("updated task state = status %s run count %d", result.Task.Status, result.Task.RunCount)
	}
	if result.Run.Status != RunStatusFailed || result.Run.Error != "runner not ready" {
		t.Fatalf("run state = status %s error %q", result.Run.Status, result.Run.Error)
	}
	if got, want := len(result.Run.Instances), 1; got != want {
		t.Fatalf("run instance count = %d, want %d", got, want)
	}
	if result.Run.Instances[0].ProfileID != "profile-a" || result.Run.Instances[0].Status != RunStatusFailed {
		t.Fatalf("unexpected run instance: %#v", result.Run.Instances[0])
	}
	runs, err := dao.ListRunsByTask(enabled.TaskID, 20)
	if err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs) != 1 || len(runs[0].Instances) != 1 {
		t.Fatalf("runs = %#v", runs)
	}

	if err := dao.DeleteTask(task.TaskID); err != nil {
		t.Fatalf("delete task: %v", err)
	}
	tasks, err = dao.ListTasks()
	if err != nil {
		t.Fatalf("list tasks after delete: %v", err)
	}
	if len(tasks) != 0 {
		t.Fatalf("expected no tasks after delete, got %d", len(tasks))
	}
}

func TestSQLiteDAOWorkflowUpdateDelete(t *testing.T) {
	dao := newTestRpaDAO(t)
	workflow, err := dao.CreateWorkflow(WorkflowInput{
		Name:           "商品价格采集",
		Remark:         "初始备注",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	updated, err := dao.UpdateWorkflow(workflow.WorkflowID, WorkflowInput{
		Name:           "商品价格采集 V2",
		Remark:         "更新画布定义",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[{"id":"start"}],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("update workflow: %v", err)
	}
	if updated.Name != "商品价格采集 V2" || updated.Remark != "更新画布定义" {
		t.Fatalf("unexpected workflow metadata: %#v", updated)
	}
	if !strings.Contains(updated.DefinitionJSON, `"id":"start"`) {
		t.Fatalf("definition json not updated: %s", updated.DefinitionJSON)
	}

	task, err := dao.CreateTask(TaskInput{
		TaskName:   "引用工作流的任务",
		WorkflowID: workflow.WorkflowID,
		TaskType:   TaskTypeImmediate,
		ProfileIDs: []string{"profile-a"},
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := dao.DeleteWorkflow(workflow.WorkflowID); err == nil || !strings.Contains(err.Error(), "已被任务引用") {
		t.Fatalf("expected referenced workflow delete error, got %v", err)
	}
	if err := dao.DeleteTask(task.TaskID); err != nil {
		t.Fatalf("delete task: %v", err)
	}
	if err := dao.DeleteWorkflow(workflow.WorkflowID); err != nil {
		t.Fatalf("delete workflow: %v", err)
	}
	workflows, err := dao.ListWorkflows()
	if err != nil {
		t.Fatalf("list workflows: %v", err)
	}
	if len(workflows) != 0 {
		t.Fatalf("expected no workflows after delete, got %d", len(workflows))
	}
}

func TestTaskRunnerSequentialAggregatesInstanceResults(t *testing.T) {
	dao := newTestRpaDAO(t)
	workflow, err := dao.CreateWorkflow(WorkflowInput{
		Name:           "顺序执行测试",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	task, err := dao.CreateTask(TaskInput{
		TaskName:        "顺序任务",
		WorkflowID:      workflow.WorkflowID,
		TaskType:        TaskTypeImmediate,
		ProfileIDs:      []string{"profile-a", "profile-b"},
		InstanceRunMode: InstanceRunModeSequential,
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	executor := &recordingWorkflowExecutor{
		results: map[string]WorkflowExecutionResult{
			"profile-a": {Status: RunStatusSuccess},
			"profile-b": {Status: RunStatusFailed, Error: "profile-b failed"},
		},
	}
	result, err := NewTaskRunner(dao, executor).RunTask(context.Background(), task.TaskID, RunTriggerManual)
	if err != nil {
		t.Fatalf("run task: %v", err)
	}
	if got, want := executor.order, []string{"profile-a", "profile-b"}; !sameStrings(got, want) {
		t.Fatalf("execution order = %#v, want %#v", got, want)
	}
	if result.Run.Status != RunStatusPartialFailed {
		t.Fatalf("run status = %s, want %s", result.Run.Status, RunStatusPartialFailed)
	}
	if result.Task.Status != TaskStatusFailed || result.Task.RunCount != 1 {
		t.Fatalf("task status/count = %s/%d", result.Task.Status, result.Task.RunCount)
	}
	if got, want := len(result.Run.Instances), 2; got != want {
		t.Fatalf("run instances = %d, want %d", got, want)
	}
	if result.Run.Instances[0].Status != RunStatusSuccess || result.Run.Instances[1].Status != RunStatusFailed {
		t.Fatalf("unexpected instance statuses: %#v", result.Run.Instances)
	}
}

func TestTaskRunnerParallelRunsInstancesConcurrently(t *testing.T) {
	dao := newTestRpaDAO(t)
	workflow, err := dao.CreateWorkflow(WorkflowInput{
		Name:           "并发执行测试",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	task, err := dao.CreateTask(TaskInput{
		TaskName:        "并发任务",
		WorkflowID:      workflow.WorkflowID,
		TaskType:        TaskTypeImmediate,
		ProfileIDs:      []string{"profile-a", "profile-b", "profile-c"},
		InstanceRunMode: InstanceRunModeParallel,
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	executor := &recordingWorkflowExecutor{delay: 40 * time.Millisecond}
	result, err := NewTaskRunner(dao, executor).RunTask(context.Background(), task.TaskID, RunTriggerManual)
	if err != nil {
		t.Fatalf("run task: %v", err)
	}
	if executor.maxActive < 2 {
		t.Fatalf("expected concurrent execution, max active = %d", executor.maxActive)
	}
	if result.Run.Status != RunStatusSuccess || result.Task.Status != TaskStatusSuccess {
		t.Fatalf("unexpected success state: run=%s task=%s", result.Run.Status, result.Task.Status)
	}
	if got, want := len(result.Run.Instances), 3; got != want {
		t.Fatalf("run instances = %d, want %d", got, want)
	}
}

func newTestRpaDAO(t *testing.T) *SQLiteDAO {
	t.Helper()
	db, err := database.NewDB(filepath.Join(t.TempDir(), "rpa-test.db"))
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	if err := db.Migrate(); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return NewSQLiteDAO(db.GetConn())
}

type recordingWorkflowExecutor struct {
	mu        sync.Mutex
	results   map[string]WorkflowExecutionResult
	order     []string
	active    int
	maxActive int
	delay     time.Duration
}

func (e *recordingWorkflowExecutor) ExecuteInstance(ctx context.Context, input WorkflowExecutionInput) WorkflowExecutionResult {
	e.mu.Lock()
	e.active++
	if e.active > e.maxActive {
		e.maxActive = e.active
	}
	e.order = append(e.order, input.Instance.ProfileID)
	e.mu.Unlock()

	if e.delay > 0 {
		timer := time.NewTimer(e.delay)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}

	e.mu.Lock()
	e.active--
	result, ok := e.results[input.Instance.ProfileID]
	e.mu.Unlock()
	if ok {
		return result
	}
	if err := ctx.Err(); err != nil {
		return WorkflowExecutionResult{Status: RunStatusCancelled, Error: err.Error()}
	}
	return WorkflowExecutionResult{Status: RunStatusSuccess}
}

func sameStrings(left []string, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

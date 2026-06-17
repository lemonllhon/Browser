package rpa

import (
	"path/filepath"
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

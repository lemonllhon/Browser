package rpa

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func newTemplateTask(t *testing.T, dao *SQLiteDAO) (*InstanceTemplate, *Task) {
	t.Helper()
	template, err := dao.SaveInstanceTemplate("", InstanceTemplateInput{Name: "购物环境", Profile: json.RawMessage(`{"profileName":"购物"}`)})
	if err != nil {
		t.Fatal(err)
	}
	workflow, err := dao.CreateWorkflow(WorkflowInput{Name: "test", DefinitionJSON: testWorkflowDefinitionJSON()})
	if err != nil {
		t.Fatal(err)
	}
	task, err := dao.CreateTask(TaskInput{TaskName: "模板任务", WorkflowID: workflow.WorkflowID, ConfigJSON: fmt.Sprintf(`{"instanceTemplateId":%q,"aiTakeoverOnFailure":false}`, template.TemplateID)})
	if err != nil {
		t.Fatal(err)
	}
	return template, task
}

func TestInstanceTemplateCRUDAndTaskBinding(t *testing.T) {
	dao := newTestRpaDAO(t)
	template, task := newTemplateTask(t, dao)
	if len(task.ProfileIDs) != 0 {
		t.Fatalf("template task must not persist concrete profiles: %+v", task)
	}
	reloaded, err := dao.GetTask(task.TaskID)
	if err != nil || reloaded.ConfigJSON != task.ConfigJSON {
		t.Fatalf("reload: %+v %v", reloaded, err)
	}
	updated, err := dao.SaveInstanceTemplate(template.TemplateID, InstanceTemplateInput{Name: "已修改", Remark: "备注", Profile: json.RawMessage(`{"profileName":"新前缀"}`)})
	if err != nil || updated.CreatedAt != template.CreatedAt {
		t.Fatalf("update: %+v %v", updated, err)
	}
	items, err := dao.ListInstanceTemplates()
	if err != nil || len(items) != 1 || items[0].Name != "已修改" {
		t.Fatalf("list: %+v %v", items, err)
	}
	if err := dao.DeleteInstanceTemplate(template.TemplateID); err == nil || !strings.Contains(err.Error(), "引用") {
		t.Fatalf("expected reference protection: %v", err)
	}
	if _, err := dao.SetTaskEnabled(task.TaskID, false); err != nil {
		t.Fatal(err)
	}
	if err := dao.DeleteInstanceTemplate(template.TemplateID); err == nil {
		t.Fatal("disabled tasks still reference template")
	}
	if _, err := dao.UpdateTask(task.TaskID, TaskInput{TaskName: task.TaskName, WorkflowID: task.WorkflowID, ProfileIDs: []string{"existing"}, ConfigJSON: `{"aiTakeoverOnFailure":false}`}); err != nil {
		t.Fatal(err)
	}
	if err := dao.DeleteInstanceTemplate(template.TemplateID); err != nil {
		t.Fatal(err)
	}
	if _, err := dao.GetInstanceTemplate(template.TemplateID); err == nil {
		t.Fatal("deleted template still exists")
	}
}

func TestInstanceTemplateTaskValidation(t *testing.T) {
	dao := newTestRpaDAO(t)
	_, task := newTemplateTask(t, dao)
	cases := []TaskInput{
		{TaskName: "both", WorkflowID: task.WorkflowID, ProfileIDs: []string{"existing"}, ConfigJSON: task.ConfigJSON},
		{TaskName: "missing", WorkflowID: task.WorkflowID, ConfigJSON: `{"instanceTemplateId":"missing"}`},
		{TaskName: "invalid type", WorkflowID: task.WorkflowID, ConfigJSON: `{"instanceTemplateId":42}`},
		{TaskName: "null", WorkflowID: task.WorkflowID, ConfigJSON: `{"instanceTemplateId":null}`},
		{TaskName: "blank", WorkflowID: task.WorkflowID, ConfigJSON: `{"instanceTemplateId":" "}`},
		{TaskName: "none", WorkflowID: task.WorkflowID, ConfigJSON: `{}`},
	}
	for _, input := range cases {
		if _, err := dao.CreateTask(input); err == nil {
			t.Errorf("accepted invalid task: %+v", input)
		}
	}
	for _, input := range []InstanceTemplateInput{{Name: "", Profile: json.RawMessage(`{}`)}, {Name: "test", Profile: json.RawMessage(`null`)}, {Name: "test", Profile: json.RawMessage(`[]`)}} {
		if _, err := dao.SaveInstanceTemplate("", input); err == nil {
			t.Errorf("accepted invalid template: %+v", input)
		}
	}
}

type templateTestExecutor struct {
	dao           *SQLiteDAO
	createCount   int
	executeCount  int
	createError   error
	failExecution bool
}

func (e *templateTestExecutor) PrepareTemplateInstance(ctx context.Context, input WorkflowExecutionInput) (string, error) {
	e.createCount++
	if e.createError != nil {
		return "", e.createError
	}
	return fmt.Sprintf("created-profile-%d", e.createCount), nil
}
func (e *templateTestExecutor) ExecuteInstance(ctx context.Context, input WorkflowExecutionInput) WorkflowExecutionResult {
	e.executeCount++
	stored, err := e.dao.GetRun(input.Run.RunID)
	if err != nil || len(stored.Instances) != 1 || stored.Instances[0].ProfileID != input.Instance.ProfileID || input.Instance.ProfileID == "" {
		return WorkflowExecutionResult{Status: RunStatusFailed, Error: "profile was not bound before execution"}
	}
	if len(input.Task.ProfileIDs) != 1 || input.Task.ProfileIDs[0] != input.Instance.ProfileID || input.Run.Instances[0].ProfileID != input.Instance.ProfileID {
		return WorkflowExecutionResult{Status: RunStatusFailed, Error: "executor received stale profile binding"}
	}
	if e.failExecution {
		return WorkflowExecutionResult{Status: RunStatusFailed, Error: "workflow failure"}
	}
	return WorkflowExecutionResult{Status: RunStatusSuccess}
}

func TestTemplateTaskCreatesPerRunAndReusesRetry(t *testing.T) {
	dao := newTestRpaDAO(t)
	template, task := newTemplateTask(t, dao)
	executor := &templateTestExecutor{dao: dao, failExecution: true}
	runner := NewTaskRunner(dao, executor)
	first, err := runner.RunTask(context.Background(), task.TaskID, RunTriggerManual)
	if err != nil || first.Run.Status != RunStatusFailed || first.Run.Error != "workflow failure" {
		t.Fatalf("first: %+v %v", first, err)
	}
	if first.Run.InstanceTemplateID != template.TemplateID {
		t.Fatal("template provenance not persisted")
	}
	executor.failExecution = false
	retry, err := runner.RunTask(context.Background(), task.TaskID, RunTriggerRetry)
	if err != nil || retry.Run.Status != RunStatusSuccess {
		t.Fatalf("retry: %+v %v", retry, err)
	}
	if executor.createCount != 1 || retry.Run.Instances[0].ProfileID != first.Run.Instances[0].ProfileID {
		t.Fatal("retry created another instance")
	}
	next, err := runner.RunTask(context.Background(), task.TaskID, RunTriggerLoop)
	if err != nil || next.Run.Status != RunStatusSuccess {
		t.Fatalf("loop: %+v %v", next, err)
	}
	if executor.createCount != 2 || next.Run.Instances[0].ProfileID == first.Run.Instances[0].ProfileID {
		t.Fatal("next loop did not create an independent instance")
	}
	if len(next.Task.ProfileIDs) != 0 {
		t.Fatal("generated profile replaced template binding")
	}
	if next.Task.RunCount != 3 {
		t.Fatalf("run count: %d", next.Task.RunCount)
	}
}

func TestTemplateCreationFailureIsRecordedAndRetryCanCreate(t *testing.T) {
	dao := newTestRpaDAO(t)
	_, task := newTemplateTask(t, dao)
	executor := &templateTestExecutor{dao: dao, createError: fmt.Errorf("实例数量已达上限")}
	runner := NewTaskRunner(dao, executor)
	failed, err := runner.RunTask(context.Background(), task.TaskID, RunTriggerScheduled)
	if err != nil || failed.Run.Status != RunStatusFailed || !strings.Contains(failed.Run.Error, "实例数量已达上限") {
		t.Fatalf("failed: %+v %v", failed, err)
	}
	if executor.executeCount != 0 || failed.Run.Instances[0].ProfileID != "" {
		t.Fatal("workflow ran despite failed creation")
	}
	executor.createError = nil
	retry, err := runner.RunTask(context.Background(), task.TaskID, RunTriggerRetry)
	if err != nil || retry.Run.Status != RunStatusSuccess || executor.executeCount != 1 {
		t.Fatalf("retry: %+v %v", retry, err)
	}
	_, err = dao.SetTaskEnabled(task.TaskID, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runner.RunTask(context.Background(), task.TaskID, RunTriggerManual); err == nil {
		t.Fatal("ran disabled task")
	}
	if executor.createCount != 2 {
		t.Fatal("disabled task created a profile")
	}
}

func TestTemplateRetryDoesNotReuseAnotherTemplateProfile(t *testing.T) {
	dao := newTestRpaDAO(t)
	_, task := newTemplateTask(t, dao)
	executor := &templateTestExecutor{dao: dao, failExecution: true}
	runner := NewTaskRunner(dao, executor)
	if _, err := runner.RunTask(context.Background(), task.TaskID, RunTriggerManual); err != nil {
		t.Fatal(err)
	}
	other, err := dao.SaveInstanceTemplate("", InstanceTemplateInput{Name: "other", Profile: json.RawMessage(`{"profileName":"other"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dao.UpdateTask(task.TaskID, TaskInput{TaskName: task.TaskName, WorkflowID: task.WorkflowID, ConfigJSON: fmt.Sprintf(`{"instanceTemplateId":%q}`, other.TemplateID)}); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.RunTask(context.Background(), task.TaskID, RunTriggerRetry); err != nil {
		t.Fatal(err)
	}
	if executor.createCount != 2 {
		t.Fatal("new template reused old template's instance")
	}
}

func TestTaskInstanceTemplateIDsCompatibilityAndValidation(t *testing.T) {
	for _, test := range []struct {
		config   string
		expected string
	}{
		{`{"instanceTemplateId":"old"}`, "old"},
		{`{"instanceTemplateIds":["b","a","b"]}`, "b,a"},
		{`{"instanceTemplateIds":[]}`, ""},
	} {
		ids, err := TaskInstanceTemplateIDs(test.config)
		if err != nil || strings.Join(ids, ",") != test.expected {
			t.Fatalf("%s: %v %v", test.config, ids, err)
		}
	}
	for _, config := range []string{`{"instanceTemplateIds":null}`, `{"instanceTemplateIds":"one"}`, `{"instanceTemplateIds":["a",3]}`, `{"instanceTemplateIds":["a",""]}`, `{"instanceTemplateIds":[" a"]}`, `{"instanceTemplateIds":["a"],"instanceTemplateId":"b"}`} {
		if _, err := TaskInstanceTemplateIDs(config); err == nil {
			t.Errorf("accepted invalid binding: %s", config)
		}
	}
}

func newMultiTemplateTask(t *testing.T, dao *SQLiteDAO, mode string) ([]string, *Task) {
	t.Helper()
	first, task := newTemplateTask(t, dao)
	second, err := dao.SaveInstanceTemplate("", InstanceTemplateInput{Name: "second", Profile: json.RawMessage(`{"profileName":"second"}`)})
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{first.TemplateID, second.TemplateID}
	task = updateMultiTemplateTask(t, dao, task, ids, mode)
	return ids, task
}
func updateMultiTemplateTask(t *testing.T, dao *SQLiteDAO, task *Task, ids []string, mode string) *Task {
	t.Helper()
	config, err := json.Marshal(map[string]any{"instanceTemplateIds": ids, "custom": 1})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := dao.UpdateTask(task.TaskID, TaskInput{TaskName: task.TaskName, WorkflowID: task.WorkflowID, InstanceRunMode: mode, ConfigJSON: string(config)})
	if err != nil {
		t.Fatal(err)
	}
	return updated
}

type multiTemplateExecutor struct {
	mu          sync.Mutex
	created     map[string]int
	executed    []string
	failCreate  string
	failExecute string
	started     chan string
	release     chan struct{}
}

func (e *multiTemplateExecutor) PrepareTemplateInstance(_ context.Context, input WorkflowExecutionInput) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	id := input.Instance.InstanceTemplateID
	if id == "" {
		return "", fmt.Errorf("missing template provenance")
	}
	if e.created == nil {
		e.created = map[string]int{}
	}
	e.created[id]++
	if e.failCreate == id {
		return "", fmt.Errorf("cannot create %s", id)
	}
	return fmt.Sprintf("%s-profile-%d", id, e.created[id]), nil
}
func (e *multiTemplateExecutor) ExecuteInstance(ctx context.Context, input WorkflowExecutionInput) WorkflowExecutionResult {
	id := input.Instance.InstanceTemplateID
	e.mu.Lock()
	e.executed = append(e.executed, id)
	fail := e.failExecute == id
	e.mu.Unlock()
	if input.Instance.ProfileID == "" || !strings.HasPrefix(input.Instance.ProfileID, id+"-profile-") {
		return WorkflowExecutionResult{Status: RunStatusFailed, Error: "wrong template profile binding"}
	}
	if input.Run.Instances[input.Instance.SortOrder].ProfileID != input.Instance.ProfileID {
		return WorkflowExecutionResult{Status: RunStatusFailed, Error: "stale execution snapshot"}
	}
	if e.started != nil {
		e.started <- id
		select {
		case <-e.release:
		case <-ctx.Done():
			return WorkflowExecutionResult{Status: RunStatusCancelled, Error: ctx.Err().Error()}
		}
	}
	if fail {
		return WorkflowExecutionResult{Status: RunStatusFailed, Error: "workflow failure"}
	}
	return WorkflowExecutionResult{Status: RunStatusSuccess}
}

func TestMultiTemplateTaskPersistsBindingsAndProtectsEveryReference(t *testing.T) {
	dao := newTestRpaDAO(t)
	ids, task := newMultiTemplateTask(t, dao, InstanceRunModeParallel)
	if task.InstanceRunMode != InstanceRunModeParallel || len(task.ProfileIDs) != 0 {
		t.Fatalf("wrong task binding: %+v", task)
	}
	for _, id := range ids {
		if err := dao.DeleteInstanceTemplate(id); err == nil {
			t.Fatalf("deleted referenced template %s", id)
		}
	}
	input := TaskInput{TaskName: task.TaskName, WorkflowID: task.WorkflowID, InstanceRunMode: InstanceRunModeParallel, ConfigJSON: fmt.Sprintf(`{"instanceTemplateIds":[%q,"missing"]}`, ids[0])}
	if _, err := dao.CreateTask(input); err == nil {
		t.Fatal("accepted missing second template")
	}
	input.ConfigJSON = task.ConfigJSON
	input.ProfileIDs = []string{"existing"}
	if _, err := dao.CreateTask(input); err == nil {
		t.Fatal("accepted both template and existing profile bindings")
	}
}

func TestMultiTemplateSequentialFailureAndRetry(t *testing.T) {
	dao := newTestRpaDAO(t)
	ids, task := newMultiTemplateTask(t, dao, InstanceRunModeSequential)
	executor := &multiTemplateExecutor{failExecute: ids[0]}
	runner := NewTaskRunner(dao, executor)
	failed, err := runner.RunTask(context.Background(), task.TaskID, RunTriggerManual)
	if err != nil {
		t.Fatal(err)
	}
	if failed.Run.Status != RunStatusFailed || len(failed.Run.Instances) != 2 {
		t.Fatalf("failed: %+v", failed.Run)
	}
	if failed.Run.Instances[1].Status != RunStatusCancelled || failed.Run.Instances[1].InstanceTemplateID != ids[1] || failed.Run.Instances[1].ProfileID != "" {
		t.Fatalf("sequential cancellation lost binding: %+v", failed.Run.Instances)
	}
	if executor.created[ids[0]] != 1 || executor.created[ids[1]] != 0 {
		t.Fatal("created a profile for a skipped sequential step")
	}
	executor.failExecute = ""
	retried, err := runner.RunTask(context.Background(), task.TaskID, RunTriggerRetry)
	if err != nil || retried.Run.Status != RunStatusSuccess {
		t.Fatalf("retry: %+v %v", retried, err)
	}
	if retried.Run.Instances[0].ProfileID != failed.Run.Instances[0].ProfileID || executor.created[ids[0]] != 1 || executor.created[ids[1]] != 1 {
		t.Fatal("retry did not reuse and create the correct instances")
	}
	if strings.Join(executor.executed, ",") != strings.Join([]string{ids[0], ids[0], ids[1]}, ",") {
		t.Fatalf("wrong order: %v", executor.executed)
	}
	next, err := runner.RunTask(context.Background(), task.TaskID, RunTriggerLoop)
	if err != nil || next.Run.Status != RunStatusSuccess {
		t.Fatalf("loop: %+v %v", next, err)
	}
	for index, id := range ids {
		if executor.created[id] != 2 || next.Run.Instances[index].ProfileID == retried.Run.Instances[index].ProfileID {
			t.Fatal("new loop reused old instances")
		}
	}
}

func TestMultiTemplateParallelRunsActuallyOverlap(t *testing.T) {
	dao := newTestRpaDAO(t)
	ids, task := newMultiTemplateTask(t, dao, InstanceRunModeParallel)
	executor := &multiTemplateExecutor{started: make(chan string, 2), release: make(chan struct{})}
	runner := NewTaskRunner(dao, executor)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result := make(chan *RunTaskResult, 1)
	errs := make(chan error, 1)
	go func() { run, err := runner.RunTask(ctx, task.TaskID, RunTriggerManual); result <- run; errs <- err }()
	started := map[string]bool{}
	for range ids {
		select {
		case id := <-executor.started:
			started[id] = true
		case <-ctx.Done():
			t.Fatal("parallel instances did not overlap")
		}
	}
	close(executor.release)
	run := <-result
	if err := <-errs; err != nil {
		t.Fatal(err)
	}
	if len(started) != 2 || run.Run.Status != RunStatusSuccess {
		t.Fatalf("parallel execution: %+v", run.Run)
	}
	for _, instance := range run.Run.Instances {
		if executor.created[instance.InstanceTemplateID] != 1 || instance.ProfileID == "" {
			t.Fatalf("missing instance: %+v", instance)
		}
	}
}

func TestMultiTemplateRetryMatchesTemplatesAfterReorderingAndPartialCreation(t *testing.T) {
	dao := newTestRpaDAO(t)
	ids, task := newMultiTemplateTask(t, dao, InstanceRunModeParallel)
	executor := &multiTemplateExecutor{failCreate: ids[0]}
	runner := NewTaskRunner(dao, executor)
	first, err := runner.RunTask(context.Background(), task.TaskID, RunTriggerManual)
	if err != nil || first.Run.Status != RunStatusPartialFailed {
		t.Fatalf("partial creation: %+v %v", first, err)
	}
	task = updateMultiTemplateTask(t, dao, task, []string{ids[1], ids[0]}, InstanceRunModeParallel)
	executor.failCreate = ""
	retry, err := runner.RunTask(context.Background(), task.TaskID, RunTriggerRetry)
	if err != nil || retry.Run.Status != RunStatusSuccess {
		t.Fatalf("retry: %+v %v", retry, err)
	}
	if retry.Run.Instances[0].InstanceTemplateID != ids[1] || retry.Run.Instances[0].ProfileID != first.Run.Instances[1].ProfileID {
		t.Fatal("retry bound the wrong instance after reordering")
	}
	if executor.created[ids[0]] != 2 || executor.created[ids[1]] != 1 {
		t.Fatalf("unexpected creations: %v", executor.created)
	}
	if len(retry.Task.ProfileIDs) != 0 {
		t.Fatal("template task was converted into fixed instances")
	}
}

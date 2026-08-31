package rpa

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

const defaultTaskRunnerParallelLimit = 6

type WorkflowExecutionInput struct {
	Task     Task
	Workflow Workflow
	Run      Run
	Instance RunInstance
}

type WorkflowExecutionResult struct {
	Status            string
	Error             string
	DesignerRunID     string
	DesignerStatus    string
	DesignerStepCount int
	RetryCount        int
}

type WorkflowExecutor interface {
	ExecuteInstance(ctx context.Context, input WorkflowExecutionInput) WorkflowExecutionResult
}

type UnsupportedWorkflowExecutor struct{}

func (UnsupportedWorkflowExecutor) ExecuteInstance(ctx context.Context, input WorkflowExecutionInput) WorkflowExecutionResult {
	if err := ctx.Err(); err != nil {
		return WorkflowExecutionResult{
			Status: RunStatusCancelled,
			Error:  err.Error(),
		}
	}
	return WorkflowExecutionResult{
		Status: RunStatusFailed,
		Error:  "工作流执行器尚未接入，已创建真实运行记录",
	}
}

type TaskRunner struct {
	dao           *SQLiteDAO
	executor      WorkflowExecutor
	parallelLimit int
}

func NewTaskRunner(dao *SQLiteDAO, executor WorkflowExecutor) *TaskRunner {
	if executor == nil {
		executor = UnsupportedWorkflowExecutor{}
	}
	return &TaskRunner{
		dao:           dao,
		executor:      executor,
		parallelLimit: defaultTaskRunnerParallelLimit,
	}
}

func (r *TaskRunner) RunTask(ctx context.Context, taskID string, triggerType string) (*RunTaskResult, error) {
	if r == nil || r.dao == nil {
		return nil, fmt.Errorf("RPA Runner 尚未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, fmt.Errorf("RPA 任务 ID 不能为空")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	task, err := r.dao.GetTask(taskID)
	if err != nil {
		return nil, err
	}
	if !task.Enabled {
		return nil, fmt.Errorf("RPA 任务已禁用，请启用后再运行")
	}
	if len(task.ProfileIDs) == 0 {
		return nil, fmt.Errorf("RPA 任务未绑定实例，无法运行")
	}
	workflow, err := r.dao.GetWorkflow(task.WorkflowID)
	if err != nil {
		return nil, err
	}

	run, err := r.dao.CreateTaskRun(*task, triggerType)
	if err != nil {
		return nil, err
	}

	outcomes := r.executeRunInstances(ctx, *task, *workflow, *run)
	status, runError := aggregateInstanceOutcomes(outcomes)
	completedRun, err := r.dao.CompleteTaskRun(run.RunID, status, runError)
	if err != nil {
		return nil, err
	}
	updatedTask, err := r.dao.GetTask(task.TaskID)
	if err != nil {
		return nil, err
	}
	return &RunTaskResult{Task: *updatedTask, Run: *completedRun}, nil
}

func (r *TaskRunner) executeRunInstances(ctx context.Context, task Task, workflow Workflow, run Run) []instanceRunOutcome {
	outcomes := make([]instanceRunOutcome, len(run.Instances))
	if len(run.Instances) == 0 {
		return outcomes
	}
	if task.InstanceRunMode != InstanceRunModeParallel || len(run.Instances) == 1 {
		for index, instance := range run.Instances {
			outcomes[index] = r.executeRunInstance(ctx, task, workflow, run, instance)
			if outcomes[index].Status == RunStatusSuccess {
				continue
			}
			for remaining := index + 1; remaining < len(run.Instances); remaining++ {
				outcomes[remaining] = r.cancelSequentialRunInstance(run.Instances[remaining])
			}
			break
		}
		return outcomes
	}

	parallelLimit := r.parallelLimit
	if parallelLimit <= 0 {
		parallelLimit = defaultTaskRunnerParallelLimit
	}
	if parallelLimit > len(run.Instances) {
		parallelLimit = len(run.Instances)
	}

	jobs := make(chan int)
	var wg sync.WaitGroup
	for worker := 0; worker < parallelLimit; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				instance := run.Instances[index]
				outcomes[index] = r.executeRunInstance(ctx, task, workflow, run, instance)
			}
		}()
	}
	for index := range run.Instances {
		jobs <- index
	}
	close(jobs)
	wg.Wait()
	return outcomes
}

func (r *TaskRunner) cancelSequentialRunInstance(instance RunInstance) instanceRunOutcome {
	now := time.Now()
	runError := "sequential predecessor failed"
	outcome := instanceRunOutcome{
		RunInstanceID: instance.RunInstanceID,
		ProfileID:     instance.ProfileID,
		SortOrder:     instance.SortOrder,
		Status:        RunStatusCancelled,
		Error:         runError,
	}
	if err := r.dao.CompleteRunInstanceWithResult(instance.RunInstanceID, RunStatusCancelled, now, now, runError, WorkflowExecutionResult{Status: RunStatusCancelled, Error: runError}); err != nil {
		outcome.Status = RunStatusFailed
		outcome.Error = fmt.Sprintf("保存实例运行结果失败: %v", err)
		outcome.StoreError = err
	}
	return outcome
}

func (r *TaskRunner) executeRunInstance(ctx context.Context, task Task, workflow Workflow, run Run, instance RunInstance) instanceRunOutcome {
	startedAt := time.Now()
	result := WorkflowExecutionResult{}
	if err := ctx.Err(); err != nil {
		result = WorkflowExecutionResult{Status: RunStatusCancelled, Error: err.Error()}
	} else {
		result = r.executor.ExecuteInstance(ctx, WorkflowExecutionInput{
			Task:     task,
			Workflow: workflow,
			Run:      run,
			Instance: instance,
		})
	}
	endedAt := time.Now()
	status := normalizeInstanceExecutionStatus(result.Status)
	runError := strings.TrimSpace(result.Error)
	if status == RunStatusFailed && runError == "" {
		runError = "工作流执行失败"
	}
	if status == RunStatusCancelled && runError == "" {
		runError = "运行已取消"
	}

	outcome := instanceRunOutcome{
		RunInstanceID: instance.RunInstanceID,
		ProfileID:     instance.ProfileID,
		SortOrder:     instance.SortOrder,
		Status:        status,
		Error:         runError,
	}
	result.Status = status
	result.Error = runError
	if err := r.dao.CompleteRunInstanceWithResult(instance.RunInstanceID, status, startedAt, endedAt, runError, result); err != nil {
		outcome.Status = RunStatusFailed
		outcome.Error = fmt.Sprintf("保存实例运行结果失败: %v", err)
		outcome.StoreError = err
	}
	return outcome
}

type instanceRunOutcome struct {
	RunInstanceID string
	ProfileID     string
	SortOrder     int
	Status        string
	Error         string
	StoreError    error
}

func normalizeInstanceExecutionStatus(status string) string {
	switch normalizeRunStatus(status) {
	case RunStatusSuccess:
		return RunStatusSuccess
	case RunStatusCancelled:
		return RunStatusCancelled
	default:
		return RunStatusFailed
	}
}

func aggregateInstanceOutcomes(outcomes []instanceRunOutcome) (string, string) {
	if len(outcomes) == 0 {
		return RunStatusFailed, "RPA 任务没有可执行实例"
	}
	successCount := 0
	cancelledCount := 0
	failedCount := 0
	for _, outcome := range outcomes {
		switch outcome.Status {
		case RunStatusSuccess:
			successCount++
		case RunStatusCancelled:
			cancelledCount++
		default:
			failedCount++
		}
	}

	status := RunStatusFailed
	switch {
	case successCount == len(outcomes):
		status = RunStatusSuccess
	case cancelledCount == len(outcomes):
		status = RunStatusCancelled
	case successCount > 0 && (failedCount > 0 || cancelledCount > 0):
		status = RunStatusPartialFailed
	default:
		status = RunStatusFailed
	}
	return status, aggregateRunError(status, outcomes)
}

func aggregateRunError(status string, outcomes []instanceRunOutcome) string {
	if status == RunStatusSuccess {
		return ""
	}
	errors := make([]string, 0, 3)
	seen := map[string]struct{}{}
	failedCount := 0
	for _, outcome := range outcomes {
		if outcome.Status == RunStatusSuccess {
			continue
		}
		failedCount++
		text := strings.TrimSpace(outcome.Error)
		if text == "" {
			continue
		}
		if _, ok := seen[text]; ok {
			continue
		}
		seen[text] = struct{}{}
		if len(errors) < 3 {
			errors = append(errors, text)
		}
	}
	if len(errors) == 0 {
		if status == RunStatusCancelled {
			return "运行已取消"
		}
		return "工作流执行失败"
	}
	if len(errors) == 1 {
		return errors[0]
	}
	return fmt.Sprintf("%d 个实例未成功：%s", failedCount, strings.Join(errors, "；"))
}

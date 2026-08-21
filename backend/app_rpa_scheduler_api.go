package backend

import (
	"trace-browser/backend/internal/rpa"
	"fmt"
	"strings"
	"time"
)

type RpaSchedulerPolicyInput struct {
	MaxConcurrentTasks       int  `json:"maxConcurrentTasks"`
	MaxConcurrentPlans       int  `json:"maxConcurrentPlans"`
	MaxRetryCount            int  `json:"maxRetryCount"`
	RetryBackoffSeconds      int  `json:"retryBackoffSeconds"`
	MissedWindowGraceSeconds int  `json:"missedWindowGraceSeconds"`
	CompensateMissedWindows  bool `json:"compensateMissedWindows"`
}

type RpaSchedulerPolicyView struct {
	MaxConcurrentTasks       int    `json:"maxConcurrentTasks"`
	MaxConcurrentPlans       int    `json:"maxConcurrentPlans"`
	MaxRetryCount            int    `json:"maxRetryCount"`
	RetryBackoffSeconds      int    `json:"retryBackoffSeconds"`
	MissedWindowGraceSeconds int    `json:"missedWindowGraceSeconds"`
	CompensateMissedWindows  bool   `json:"compensateMissedWindows"`
	UpdatedAt                string `json:"updatedAt"`
}

type RpaSchedulerTargetView struct {
	TargetType      string `json:"targetType"`
	TargetID        string `json:"targetId"`
	NextRunAt       string `json:"nextRunAt"`
	Running         bool   `json:"running"`
	LastStartedAt   string `json:"lastStartedAt"`
	LastFinishedAt  string `json:"lastFinishedAt"`
	LastError       string `json:"lastError"`
	LastErrorAt     string `json:"lastErrorAt"`
	RetryCount      int    `json:"retryCount"`
	LastRunID       string `json:"lastRunId"`
	LastScheduleKey string `json:"lastScheduleKey"`
	UpdatedAt       string `json:"updatedAt"`
}

type RpaSchedulerSnapshot struct {
	Policy RpaSchedulerPolicyView   `json:"policy"`
	States []RpaSchedulerTargetView `json:"states"`
}

func (a *App) RpaSchedulerSnapshot() (*RpaSchedulerSnapshot, error) {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	policy, err := dao.GetSchedulerPolicy()
	if err != nil {
		return nil, err
	}
	stateRecords, err := dao.ListSchedulerStates()
	if err != nil {
		return nil, err
	}

	byKey := map[string]rpa.SchedulerState{}
	for _, state := range stateRecords {
		byKey[schedulerStateKey(state.TargetType, state.TargetID)] = state
	}
	now := time.Now()
	for _, task := range mustListRpaTasksForSchedulerSnapshot(dao) {
		state := byKey[schedulerStateKey(rpa.SchedulerTargetRpaTask, task.TaskID)]
		if nextRun, _, ok := nextRunForRpaTask(task, now); ok && strings.TrimSpace(state.NextRunAt) == "" {
			state.TargetType = rpa.SchedulerTargetRpaTask
			state.TargetID = task.TaskID
			state.NextRunAt = nextRun.Format(time.RFC3339Nano)
			byKey[schedulerStateKey(state.TargetType, state.TargetID)] = state
		}
	}
	for _, plan := range mustListReadyDesignerPlansForSchedulerSnapshot(dao) {
		state := byKey[schedulerStateKey(rpa.SchedulerTargetDesignerPlan, plan.PlanID)]
		if nextRun, ok := designerPlanInitialNextRun(plan, now); ok && strings.TrimSpace(state.NextRunAt) == "" {
			state.TargetType = rpa.SchedulerTargetDesignerPlan
			state.TargetID = plan.PlanID
			state.NextRunAt = nextRun.Format(time.RFC3339Nano)
			byKey[schedulerStateKey(state.TargetType, state.TargetID)] = state
		}
	}

	runningTasks, runningPlans := a.rpaSchedulerRunningMaps()
	views := make([]RpaSchedulerTargetView, 0, len(byKey))
	for _, state := range byKey {
		if state.TargetType == rpa.SchedulerTargetRpaTask && runningTasks[state.TargetID] {
			state.Running = true
		}
		if state.TargetType == rpa.SchedulerTargetDesignerPlan && runningPlans[state.TargetID] {
			state.Running = true
		}
		views = append(views, rpaSchedulerStateToView(state))
	}

	return &RpaSchedulerSnapshot{
		Policy: rpaSchedulerPolicyToView(policy),
		States: views,
	}, nil
}

func (a *App) RpaSchedulerPolicySave(input RpaSchedulerPolicyInput) (*RpaSchedulerSnapshot, error) {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	if _, err := dao.SaveSchedulerPolicy(rpa.SchedulerPolicyInput{
		MaxConcurrentTasks:       input.MaxConcurrentTasks,
		MaxConcurrentPlans:       input.MaxConcurrentPlans,
		MaxRetryCount:            input.MaxRetryCount,
		RetryBackoffSeconds:      input.RetryBackoffSeconds,
		MissedWindowGraceSeconds: input.MissedWindowGraceSeconds,
		CompensateMissedWindows:  input.CompensateMissedWindows,
	}); err != nil {
		return nil, err
	}
	a.refreshRpaSchedulerSoon()
	return a.RpaSchedulerSnapshot()
}

func (a *App) rpaSchedulerRunningMaps() (map[string]bool, map[string]bool) {
	taskRunning := map[string]bool{}
	planRunning := map[string]bool{}
	if a == nil || a.rpaScheduler == nil {
		return taskRunning, planRunning
	}
	a.rpaScheduler.mu.Lock()
	defer a.rpaScheduler.mu.Unlock()
	for id, running := range a.rpaScheduler.taskRunning {
		taskRunning[id] = running
	}
	for id, running := range a.rpaScheduler.planRunning {
		planRunning[id] = running
	}
	return taskRunning, planRunning
}

func rpaSchedulerPolicyToView(policy rpa.SchedulerPolicy) RpaSchedulerPolicyView {
	return RpaSchedulerPolicyView{
		MaxConcurrentTasks:       policy.MaxConcurrentTasks,
		MaxConcurrentPlans:       policy.MaxConcurrentPlans,
		MaxRetryCount:            policy.MaxRetryCount,
		RetryBackoffSeconds:      policy.RetryBackoffSeconds,
		MissedWindowGraceSeconds: policy.MissedWindowGraceSeconds,
		CompensateMissedWindows:  policy.CompensateMissedWindows,
		UpdatedAt:                policy.UpdatedAt,
	}
}

func rpaSchedulerStateToView(state rpa.SchedulerState) RpaSchedulerTargetView {
	return RpaSchedulerTargetView{
		TargetType:      state.TargetType,
		TargetID:        state.TargetID,
		NextRunAt:       state.NextRunAt,
		Running:         state.Running,
		LastStartedAt:   state.LastStartedAt,
		LastFinishedAt:  state.LastFinishedAt,
		LastError:       state.LastError,
		LastErrorAt:     state.LastErrorAt,
		RetryCount:      state.RetryCount,
		LastRunID:       state.LastRunID,
		LastScheduleKey: state.LastScheduleKey,
		UpdatedAt:       state.UpdatedAt,
	}
}

func schedulerStateKey(targetType string, targetID string) string {
	return fmt.Sprintf("%s:%s", strings.TrimSpace(targetType), strings.TrimSpace(targetID))
}

func mustListRpaTasksForSchedulerSnapshot(dao *rpa.SQLiteDAO) []rpa.Task {
	tasks, err := dao.ListTasks()
	if err != nil {
		return []rpa.Task{}
	}
	return tasks
}

func mustListReadyDesignerPlansForSchedulerSnapshot(dao *rpa.SQLiteDAO) []rpa.DesignerPlanRecord {
	plans, err := dao.ListReadyDesignerPlans()
	if err != nil {
		return []rpa.DesignerPlanRecord{}
	}
	return plans
}

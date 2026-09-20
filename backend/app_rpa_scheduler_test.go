package backend

import (
	"context"
	"testing"
	"time"
	"trace-browser/backend/internal/rpa"
)

func TestNextRunForRpaTask(t *testing.T) {
	now := time.Date(2026, 6, 20, 9, 0, 0, 0, time.UTC)
	scheduled := rpa.Task{
		TaskID:    "task-scheduled",
		Enabled:   true,
		TaskType:  rpa.TaskTypeScheduled,
		StartTime: now.Add(-time.Minute).Format(time.RFC3339Nano),
	}
	next, trigger, ok := nextRunForRpaTask(scheduled, now)
	if !ok || !next.Equal(now.Add(-time.Minute)) || trigger != rpa.RunTriggerScheduled {
		t.Fatalf("scheduled next=%s trigger=%s ok=%v", next, trigger, ok)
	}
	scheduled.LastRunAt = now.Format(time.RFC3339Nano)
	if _, _, ok := nextRunForRpaTask(scheduled, now); ok {
		t.Fatalf("scheduled task with last run after start should not run again")
	}
	scheduled.StartTime = now.Add(time.Hour).Format(time.RFC3339Nano)
	next, trigger, ok = nextRunForRpaTask(scheduled, now)
	if !ok || !next.Equal(now.Add(time.Hour)) || trigger != rpa.RunTriggerScheduled {
		t.Fatalf("rescheduled task next=%s trigger=%s ok=%v", next, trigger, ok)
	}

	loop := rpa.Task{
		TaskID:        "task-loop",
		Enabled:       true,
		TaskType:      rpa.TaskTypeLoop,
		StartTime:     now.Add(-time.Hour).Format(time.RFC3339Nano),
		LastRunAt:     now.Add(-15 * time.Minute).Format(time.RFC3339Nano),
		IntervalValue: 30,
		IntervalUnit:  rpa.IntervalUnitMinute,
	}
	next, trigger, ok = nextRunForRpaTask(loop, now)
	if !ok || !next.Equal(now.Add(15*time.Minute)) || trigger != rpa.RunTriggerLoop {
		t.Fatalf("loop next=%s trigger=%s ok=%v", next, trigger, ok)
	}
}

func TestDesignerPlanNextRunCalculations(t *testing.T) {
	location := time.FixedZone("test", 8*60*60)
	now := time.Date(2026, 6, 20, 8, 0, 0, 0, location)

	intervalPlan := rpa.DesignerPlanRecord{
		PlanID:      "plan-interval",
		PlanStatus:  "ready",
		TriggerType: "interval",
		TriggerJSON: `{"interval":60,"delay":5}`,
	}
	next, ok := designerPlanInitialNextRun(intervalPlan, now)
	if !ok || !next.Equal(now.Add(5*time.Second)) {
		t.Fatalf("interval initial next=%s ok=%v", next, ok)
	}
	next, ok = designerPlanNextRunAfterTrigger(intervalPlan, now)
	if !ok || !next.Equal(now.Add(60*time.Second)) {
		t.Fatalf("interval after-trigger next=%s ok=%v", next, ok)
	}

	datePlan := rpa.DesignerPlanRecord{
		PlanID:      "plan-date",
		PlanStatus:  "ready",
		TriggerType: "date",
		TriggerJSON: `{"date":"2026-06-20","time":"09:30"}`,
	}
	next, ok = designerPlanInitialNextRun(datePlan, now)
	wantDate := time.Date(2026, 6, 20, 9, 30, 0, 0, location)
	if !ok || !next.Equal(wantDate) {
		t.Fatalf("date next=%s ok=%v want=%s", next, ok, wantDate)
	}

	weekdayPlan := rpa.DesignerPlanRecord{
		PlanID:      "plan-weekday",
		PlanStatus:  "ready",
		TriggerType: "specific-day",
		TriggerJSON: `{"days":[6],"time":"08:30"}`,
	}
	next, ok = designerPlanInitialNextRun(weekdayPlan, now)
	wantWeekday := time.Date(2026, 6, 20, 8, 30, 0, 0, location)
	if !ok || !next.Equal(wantWeekday) {
		t.Fatalf("weekday next=%s ok=%v want=%s", next, ok, wantWeekday)
	}

	cronPlan := rpa.DesignerPlanRecord{
		PlanID:      "plan-cron",
		PlanStatus:  "ready",
		TriggerType: "cron-job",
		TriggerJSON: `{"expression":"15 9 * * 1-5"}`,
	}
	cronNow := time.Date(2026, 6, 22, 9, 0, 0, 0, location)
	next, ok = designerPlanInitialNextRun(cronPlan, cronNow)
	wantCron := time.Date(2026, 6, 22, 9, 15, 0, 0, location)
	if !ok || !next.Equal(wantCron) {
		t.Fatalf("cron next=%s ok=%v want=%s", next, ok, wantCron)
	}
}

func TestRpaSchedulerRetryStateOverridesTaskSchedule(t *testing.T) {
	now := time.Date(2026, 6, 20, 9, 0, 0, 0, time.UTC)
	scheduler := newRpaScheduler(nil)
	retryAt := now.Add(15 * time.Second)
	task := rpa.Task{
		TaskID:        "task-loop",
		Enabled:       true,
		TaskType:      rpa.TaskTypeLoop,
		StartTime:     now.Add(-time.Hour).Format(time.RFC3339Nano),
		LastRunAt:     now.Add(-time.Minute).Format(time.RFC3339Nano),
		IntervalValue: 10,
		IntervalUnit:  rpa.IntervalUnitMinute,
	}
	state := &rpa.SchedulerState{
		TargetType:      rpa.SchedulerTargetRpaTask,
		TargetID:        task.TaskID,
		NextRunAt:       retryAt.Format(time.RFC3339Nano),
		RetryCount:      1,
		LastScheduleKey: "retry-key",
	}
	next, trigger, key, ok := scheduler.nextRpaTaskRunWithState(task, state, defaultRpaSchedulerPolicy(), now)
	if !ok || !next.Equal(retryAt) || trigger != rpa.RunTriggerRetry || key != "retry-key" {
		t.Fatalf("retry next=%s trigger=%s key=%s ok=%v", next, trigger, key, ok)
	}
}

func TestRpaSchedulerMissedWindowAndConcurrencyPolicy(t *testing.T) {
	now := time.Date(2026, 6, 20, 9, 0, 0, 0, time.UTC)
	scheduler := newRpaScheduler(nil)
	policy := defaultRpaSchedulerPolicy()
	policy.CompensateMissedWindows = false
	policy.MissedWindowGraceSeconds = 60
	if !scheduler.rpaScheduleMissed(now.Add(-2*time.Minute), now, policy) {
		t.Fatalf("expected window older than grace to be missed")
	}
	if scheduler.rpaScheduleMissed(now.Add(-30*time.Second), now, policy) {
		t.Fatalf("expected window inside grace to be runnable")
	}
	policy.CompensateMissedWindows = true
	if scheduler.rpaScheduleMissed(now.Add(-2*time.Minute), now, policy) {
		t.Fatalf("compensation should keep missed window runnable")
	}

	limit := defaultRpaSchedulerPolicy()
	limit.MaxConcurrentTasks = 1
	if !scheduler.markTaskRunning("task-a", limit) {
		t.Fatalf("first task should acquire scheduler slot")
	}
	if scheduler.markTaskRunning("task-b", limit) {
		t.Fatalf("second task should be blocked by max concurrency")
	}
	scheduler.markTaskDone("task-a")
	if !scheduler.markTaskRunning("task-b", limit) {
		t.Fatalf("slot should be reusable after task done")
	}
}

func TestRpaSchedulerRejectsAdmissionAfterStop(t *testing.T) {
	scheduler := newRpaScheduler(nil)
	scheduler.Stop()
	policy := defaultRpaSchedulerPolicy()
	if scheduler.markTaskRunning("task", policy) {
		t.Fatal("stopped scheduler admitted a task")
	}
	if scheduler.markPlanRunning("plan", policy) {
		t.Fatal("stopped scheduler admitted a plan")
	}
}

func TestRpaSchedulerStopCancelsAndWaitsForWorkers(t *testing.T) {
	scheduler := newRpaScheduler(nil)
	scheduler.Start()
	started := make(chan struct{})
	finished := make(chan struct{})
	if !scheduler.launchWorker(func() {
		close(started)
		<-scheduler.ctx.Done()
		close(finished)
	}) {
		t.Fatal("worker was not launched")
	}
	<-started
	done := make(chan struct{})
	go func() {
		scheduler.Stop()
		close(done)
	}()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("worker did not observe scheduler cancellation")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("scheduler stop did not wait for worker completion")
	}
}

func TestSchedulerTaskRetryAllowedRejectsCancelledInstances(t *testing.T) {
	result := &rpa.RunTaskResult{Run: rpa.Run{Status: rpa.RunStatusPartialFailed, Instances: []rpa.RunInstance{
		{Status: rpa.RunStatusSuccess},
		{Status: rpa.RunStatusCancelled},
	}}}
	if schedulerTaskRetryAllowed(result, nil) {
		t.Fatal("partial result containing cancellation must not be retried")
	}
	if schedulerTaskRetryAllowed(nil, context.Canceled) {
		t.Fatal("context cancellation must not be retried")
	}
}

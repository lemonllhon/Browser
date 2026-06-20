package backend

import (
	"ant-chrome/backend/internal/rpa"
	"testing"
	"time"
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

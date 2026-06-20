package backend

import (
	"ant-chrome/backend/internal/logger"
	"ant-chrome/backend/internal/rpa"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	rpaSchedulerDefaultSleep = 30 * time.Second
	rpaSchedulerMinSleep     = 500 * time.Millisecond
)

type rpaScheduler struct {
	app *App

	wake chan struct{}
	stop chan struct{}
	done chan struct{}

	startOnce sync.Once
	stopOnce  sync.Once

	mu          sync.Mutex
	taskRunning map[string]bool
	planRunning map[string]bool
	planStates  map[string]rpaDesignerPlanScheduleState
	now         func() time.Time
}

type rpaDesignerPlanScheduleState struct {
	Signature string
	NextRun   time.Time
}

func newRpaScheduler(app *App) *rpaScheduler {
	return &rpaScheduler{
		app:         app,
		wake:        make(chan struct{}, 1),
		stop:        make(chan struct{}),
		done:        make(chan struct{}),
		taskRunning: make(map[string]bool),
		planRunning: make(map[string]bool),
		planStates:  make(map[string]rpaDesignerPlanScheduleState),
		now:         time.Now,
	}
}

func (s *rpaScheduler) Start() {
	if s == nil {
		return
	}
	s.startOnce.Do(func() {
		go s.loop()
	})
}

func (s *rpaScheduler) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		close(s.stop)
	})
	select {
	case <-s.done:
	case <-time.After(2 * time.Second):
	}
}

func (s *rpaScheduler) Wake() {
	if s == nil {
		return
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *rpaScheduler) loop() {
	defer close(s.done)
	for {
		delay := s.scan()
		if delay <= 0 || delay > rpaSchedulerDefaultSleep {
			delay = rpaSchedulerDefaultSleep
		}
		if delay < rpaSchedulerMinSleep {
			delay = rpaSchedulerMinSleep
		}
		timer := time.NewTimer(delay)
		select {
		case <-timer.C:
		case <-s.wake:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		case <-s.stop:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return
		}
	}
}

func (s *rpaScheduler) scan() time.Duration {
	if s == nil || s.app == nil {
		return rpaSchedulerDefaultSleep
	}
	dao, err := s.app.ensureRpaDAO()
	if err != nil {
		logger.New("RPA Scheduler").Error("RPA 调度器获取 DAO 失败", logger.F("error", err.Error()))
		return rpaSchedulerDefaultSleep
	}

	now := s.nowTime()
	nextAt := time.Time{}
	if tasks, err := dao.ListTasks(); err == nil {
		nextAt = earlierNonZero(nextAt, s.scanRpaTasks(tasks, now))
	} else {
		logger.New("RPA Scheduler").Error("扫描 RPA 任务失败", logger.F("error", err.Error()))
	}
	if plans, err := dao.ListReadyDesignerPlans(); err == nil {
		nextAt = earlierNonZero(nextAt, s.scanDesignerPlans(plans, now))
	} else {
		logger.New("RPA Scheduler").Error("扫描 Designer 计划失败", logger.F("error", err.Error()))
	}
	if nextAt.IsZero() {
		return rpaSchedulerDefaultSleep
	}
	return nextAt.Sub(now)
}

func (s *rpaScheduler) scanRpaTasks(tasks []rpa.Task, now time.Time) time.Time {
	nextAt := time.Time{}
	for _, task := range tasks {
		nextRun, triggerType, ok := nextRunForRpaTask(task, now)
		if !ok {
			continue
		}
		if !nextRun.After(now) {
			if s.markTaskRunning(task.TaskID) {
				go s.runRpaTask(task.TaskID, triggerType)
			}
			nextAt = earlierNonZero(nextAt, now.Add(time.Second))
			continue
		}
		nextAt = earlierNonZero(nextAt, nextRun)
	}
	return nextAt
}

func (s *rpaScheduler) scanDesignerPlans(plans []rpa.DesignerPlanRecord, now time.Time) time.Time {
	nextAt := time.Time{}
	seen := make(map[string]bool, len(plans))
	for _, plan := range plans {
		seen[plan.PlanID] = true
		nextRun, ok := s.nextDesignerPlanRun(plan, now)
		if !ok {
			continue
		}
		if !nextRun.After(now) {
			if s.markPlanRunning(plan.PlanID) {
				fixedDelay := designerPlanFixedDelay(plan)
				if fixedDelay {
					s.clearDesignerPlanNext(plan.PlanID)
				} else {
					s.advanceDesignerPlan(plan, now)
				}
				go s.runDesignerPlan(plan, fixedDelay)
			}
			nextAt = earlierNonZero(nextAt, now.Add(time.Second))
			continue
		}
		nextAt = earlierNonZero(nextAt, nextRun)
	}
	s.pruneDesignerPlanStates(seen)
	return nextAt
}

func (s *rpaScheduler) runRpaTask(taskID string, triggerType string) {
	defer func() {
		s.markTaskDone(taskID)
		s.Wake()
	}()
	if s == nil || s.app == nil {
		return
	}
	ctx := context.Background()
	if s.app != nil && s.app.ctx != nil {
		ctx = s.app.ctx
	}
	if _, err := s.app.rpaTaskRunWithTrigger(ctx, taskID, triggerType); err != nil {
		logger.New("RPA Scheduler").Error("RPA 任务调度执行失败",
			logger.F("task_id", taskID),
			logger.F("trigger_type", triggerType),
			logger.F("error", err.Error()),
		)
	}
}

func (s *rpaScheduler) runDesignerPlan(plan rpa.DesignerPlanRecord, fixedDelay bool) {
	defer func() {
		if fixedDelay {
			s.advanceDesignerPlan(plan, s.nowTime())
		}
		s.markPlanDone(plan.PlanID)
		s.Wake()
	}()
	if s.app == nil {
		return
	}
	dao, err := s.app.ensureRpaDAO()
	if err != nil {
		logger.New("RPA Scheduler").Error("Designer 计划执行获取 DAO 失败",
			logger.F("plan_id", plan.PlanID),
			logger.F("error", err.Error()),
		)
		return
	}
	workflow, err := dao.GetWorkflow(plan.WorkflowID)
	if err != nil {
		logger.New("RPA Scheduler").Error("Designer 计划读取工作流失败",
			logger.F("plan_id", plan.PlanID),
			logger.F("workflow_id", plan.WorkflowID),
			logger.F("error", err.Error()),
		)
		return
	}
	trigger := designerPlanTriggerMap(plan)
	runID := rpaDesignerPlanRunID(plan.PlanID, s.nowTime())
	profileID := strings.TrimSpace(firstNonEmpty(
		stringFromAny(trigger["profileId"]),
		stringFromAny(trigger["defaultProfileId"]),
		stringFromAny(trigger["instanceId"]),
	))
	targetURL := strings.TrimSpace(firstNonEmpty(
		stringFromAny(trigger["targetUrl"]),
		stringFromAny(trigger["url"]),
		rpaWorkflowRunTargetURL(workflow.DefinitionJSON),
	))
	startNodeID := strings.TrimSpace(firstNonEmpty(
		stringFromAny(trigger["startNodeId"]),
		stringFromAny(trigger["startBlockId"]),
	))
	ctx := context.Background()
	if s.app.ctx != nil {
		ctx = s.app.ctx
	}
	result, err := s.app.RpaDesignerRun(ctx, RpaDesignerRunInput{
		ProfileID:      profileID,
		WorkflowID:     workflow.WorkflowID,
		TargetURL:      targetURL,
		DefinitionJSON: workflow.DefinitionJSON,
		StartNodeID:    startNodeID,
		RunMode:        "designer-plan",
		RunID:          runID,
	})
	if err != nil {
		s.app.recordDesignerSchedulerFailure(workflow.WorkflowID, runID, "designer-plan", startNodeID, profileID, targetURL, err)
		logger.New("RPA Scheduler").Error("Designer 计划执行失败",
			logger.F("plan_id", plan.PlanID),
			logger.F("workflow_id", workflow.WorkflowID),
			logger.F("run_id", runID),
			logger.F("error", err.Error()),
		)
		return
	}
	if result != nil && result.Status != rpa.RunStatusSuccess {
		logger.New("RPA Scheduler").Error("Designer 计划运行未成功",
			logger.F("plan_id", plan.PlanID),
			logger.F("workflow_id", workflow.WorkflowID),
			logger.F("run_id", result.RunID),
			logger.F("status", result.Status),
			logger.F("error", result.Error),
		)
	}
}

func (s *rpaScheduler) nowTime() time.Time {
	if s != nil && s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *rpaScheduler) markTaskRunning(taskID string) bool {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.taskRunning[taskID] {
		return false
	}
	s.taskRunning[taskID] = true
	return true
}

func (s *rpaScheduler) markTaskDone(taskID string) {
	s.mu.Lock()
	delete(s.taskRunning, strings.TrimSpace(taskID))
	s.mu.Unlock()
}

func (s *rpaScheduler) markPlanRunning(planID string) bool {
	planID = strings.TrimSpace(planID)
	if planID == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.planRunning[planID] {
		return false
	}
	s.planRunning[planID] = true
	return true
}

func (s *rpaScheduler) markPlanDone(planID string) {
	s.mu.Lock()
	delete(s.planRunning, strings.TrimSpace(planID))
	s.mu.Unlock()
}

func (s *rpaScheduler) nextDesignerPlanRun(plan rpa.DesignerPlanRecord, now time.Time) (time.Time, bool) {
	planID := strings.TrimSpace(plan.PlanID)
	if planID == "" {
		return time.Time{}, false
	}
	signature := designerPlanSignature(plan)
	s.mu.Lock()
	state, exists := s.planStates[planID]
	if exists && state.Signature == signature && !state.NextRun.IsZero() {
		next := state.NextRun
		s.mu.Unlock()
		return next, true
	}
	if s.planRunning[planID] {
		s.mu.Unlock()
		return time.Time{}, false
	}
	s.mu.Unlock()

	next, ok := designerPlanInitialNextRun(plan, now)
	s.mu.Lock()
	defer s.mu.Unlock()
	if ok {
		s.planStates[planID] = rpaDesignerPlanScheduleState{Signature: signature, NextRun: next}
	} else {
		delete(s.planStates, planID)
	}
	return next, ok
}

func (s *rpaScheduler) advanceDesignerPlan(plan rpa.DesignerPlanRecord, from time.Time) {
	planID := strings.TrimSpace(plan.PlanID)
	if planID == "" {
		return
	}
	next, ok := designerPlanNextRunAfterTrigger(plan, from)
	s.mu.Lock()
	defer s.mu.Unlock()
	if ok {
		s.planStates[planID] = rpaDesignerPlanScheduleState{
			Signature: designerPlanSignature(plan),
			NextRun:   next,
		}
	} else {
		delete(s.planStates, planID)
	}
}

func (s *rpaScheduler) clearDesignerPlanNext(planID string) {
	s.mu.Lock()
	delete(s.planStates, strings.TrimSpace(planID))
	s.mu.Unlock()
}

func (s *rpaScheduler) pruneDesignerPlanStates(seen map[string]bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for planID := range s.planStates {
		if !seen[planID] {
			delete(s.planStates, planID)
		}
	}
}

func nextRunForRpaTask(task rpa.Task, now time.Time) (time.Time, string, bool) {
	if !task.Enabled {
		return time.Time{}, "", false
	}
	switch task.TaskType {
	case rpa.TaskTypeScheduled:
		startAt, ok := parseRpaSchedulerTime(task.StartTime)
		if !ok {
			return time.Time{}, "", false
		}
		if lastRunAt, lastOK := parseRpaSchedulerTime(task.LastRunAt); lastOK && !startAt.After(lastRunAt) {
			return time.Time{}, "", false
		}
		return startAt, rpa.RunTriggerScheduled, true
	case rpa.TaskTypeLoop:
		startAt, ok := parseRpaSchedulerTime(task.StartTime)
		if !ok {
			return time.Time{}, "", false
		}
		if lastRunAt, lastOK := parseRpaSchedulerTime(task.LastRunAt); lastOK {
			return lastRunAt.Add(rpaTaskIntervalDuration(task)), rpa.RunTriggerLoop, true
		}
		return startAt, rpa.RunTriggerLoop, true
	default:
		return time.Time{}, "", false
	}
}

func rpaTaskIntervalDuration(task rpa.Task) time.Duration {
	value := task.IntervalValue
	if value <= 0 {
		value = 10
	}
	switch task.IntervalUnit {
	case rpa.IntervalUnitDay:
		return time.Duration(value) * 24 * time.Hour
	case rpa.IntervalUnitHour:
		return time.Duration(value) * time.Hour
	default:
		return time.Duration(value) * time.Minute
	}
}

func parseRpaSchedulerTime(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
	layouts := []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04"}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, true
		}
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func designerPlanInitialNextRun(plan rpa.DesignerPlanRecord, now time.Time) (time.Time, bool) {
	trigger := designerPlanTriggerMap(plan)
	switch strings.TrimSpace(plan.TriggerType) {
	case "date":
		next, ok := designerPlanDateTime(trigger, now.Location())
		if !ok || !next.After(now) {
			return time.Time{}, false
		}
		return next, true
	case "specific-day":
		return designerPlanNextWeekday(trigger, now)
	case "cron-job":
		return designerPlanNextCron(trigger, now)
	default:
		delay := designerPlanTriggerInt(trigger, "delay", "delaySeconds", 0)
		interval := designerPlanTriggerInt(trigger, "interval", "intervalSeconds", 60)
		if interval <= 0 {
			interval = 60
		}
		seconds := interval
		if delay > 0 {
			seconds = delay
		}
		return now.Add(time.Duration(seconds) * time.Second), true
	}
}

func designerPlanNextRunAfterTrigger(plan rpa.DesignerPlanRecord, from time.Time) (time.Time, bool) {
	trigger := designerPlanTriggerMap(plan)
	switch strings.TrimSpace(plan.TriggerType) {
	case "date":
		return time.Time{}, false
	case "specific-day":
		return designerPlanNextWeekday(trigger, from.Add(time.Second))
	case "cron-job":
		return designerPlanNextCron(trigger, from.Add(time.Second))
	default:
		interval := designerPlanTriggerInt(trigger, "interval", "intervalSeconds", 60)
		if interval <= 0 {
			interval = 60
		}
		return from.Add(time.Duration(interval) * time.Second), true
	}
}

func designerPlanFixedDelay(plan rpa.DesignerPlanRecord) bool {
	if strings.TrimSpace(plan.TriggerType) != "interval" {
		return false
	}
	return boolFromAny(designerPlanTriggerMap(plan)["fixedDelay"])
}

func designerPlanTriggerMap(plan rpa.DesignerPlanRecord) map[string]interface{} {
	trigger := map[string]interface{}{}
	if strings.TrimSpace(plan.TriggerJSON) != "" {
		_ = json.Unmarshal([]byte(plan.TriggerJSON), &trigger)
	}
	return trigger
}

func designerPlanSignature(plan rpa.DesignerPlanRecord) string {
	return strings.Join([]string{
		strings.TrimSpace(plan.UpdatedAt),
		strings.TrimSpace(plan.PlanStatus),
		strings.TrimSpace(plan.TriggerType),
		strings.TrimSpace(plan.TriggerJSON),
	}, "|")
}

func designerPlanTriggerInt(trigger map[string]interface{}, key string, fallbackKey string, fallback int) int {
	if trigger == nil {
		return fallback
	}
	if value, ok := trigger[key]; ok {
		return intFromAnyWithDefault(value, fallback)
	}
	if fallbackKey != "" {
		if value, ok := trigger[fallbackKey]; ok {
			return intFromAnyWithDefault(value, fallback)
		}
	}
	return fallback
}

func designerPlanDateTime(trigger map[string]interface{}, location *time.Location) (time.Time, bool) {
	dateText := strings.TrimSpace(stringFromAny(trigger["date"]))
	if dateText == "" {
		return time.Time{}, false
	}
	timeText := strings.TrimSpace(stringFromAny(trigger["time"]))
	if timeText == "" {
		timeText = "00:00"
	}
	hour, minute := parseDesignerPlanClock(timeText)
	parts := strings.Split(dateText, "-")
	if len(parts) != 3 {
		return time.Time{}, false
	}
	year, errYear := strconv.Atoi(parts[0])
	month, errMonth := strconv.Atoi(parts[1])
	day, errDay := strconv.Atoi(parts[2])
	if errYear != nil || errMonth != nil || errDay != nil {
		return time.Time{}, false
	}
	if location == nil {
		location = time.Local
	}
	candidate := time.Date(year, time.Month(month), day, hour, minute, 0, 0, location)
	if candidate.Year() != year || int(candidate.Month()) != month || candidate.Day() != day {
		return time.Time{}, false
	}
	return candidate, true
}

func designerPlanNextWeekday(trigger map[string]interface{}, now time.Time) (time.Time, bool) {
	days := designerPlanWeekdayValues(trigger["days"])
	if len(days) == 0 {
		return time.Time{}, false
	}
	timeText := strings.TrimSpace(stringFromAny(trigger["time"]))
	if timeText == "" {
		timeText = "00:00"
	}
	hour, minute := parseDesignerPlanClock(timeText)
	for offset := 0; offset <= 7; offset++ {
		candidate := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location()).AddDate(0, 0, offset)
		if candidate.After(now) && intInSlice(days, int(candidate.Weekday())) {
			return candidate, true
		}
	}
	return time.Time{}, false
}

func designerPlanWeekdayValues(value interface{}) []int {
	out := []int{}
	seen := map[int]bool{}
	for _, item := range anySliceFromAny(value) {
		day := -1
		if mapped := anyMapFromAny(item); len(mapped) > 0 {
			day = intFromAnyWithDefault(firstNonEmptyString(mapped["id"], mapped["day"], mapped["value"]), -1)
		} else {
			day = intFromAnyWithDefault(item, -1)
		}
		if day == 7 {
			day = 0
		}
		if day < 0 || day > 6 || seen[day] {
			continue
		}
		seen[day] = true
		out = append(out, day)
	}
	sort.Ints(out)
	return out
}

func parseDesignerPlanClock(value string) (int, int) {
	parts := strings.Split(strings.TrimSpace(value), ":")
	hour := 0
	minute := 0
	if len(parts) > 0 {
		if parsed, err := strconv.Atoi(parts[0]); err == nil {
			hour = clampInt(parsed, 0, 23)
		}
	}
	if len(parts) > 1 {
		if parsed, err := strconv.Atoi(parts[1]); err == nil {
			minute = clampInt(parsed, 0, 59)
		}
	}
	return hour, minute
}

func designerPlanNextCron(trigger map[string]interface{}, now time.Time) (time.Time, bool) {
	expression := strings.TrimSpace(stringFromAny(trigger["expression"]))
	if expression == "" {
		return time.Time{}, false
	}
	parts := strings.Fields(expression)
	if len(parts) == 6 {
		parts = parts[1:]
	}
	if len(parts) != 5 {
		return time.Time{}, false
	}
	minutes, ok := parseDesignerCronField(parts[0], 0, 59, false)
	if !ok {
		return time.Time{}, false
	}
	hours, ok := parseDesignerCronField(parts[1], 0, 23, false)
	if !ok {
		return time.Time{}, false
	}
	daysOfMonth, ok := parseDesignerCronField(parts[2], 1, 31, false)
	if !ok {
		return time.Time{}, false
	}
	months, ok := parseDesignerCronField(parts[3], 1, 12, false)
	if !ok {
		return time.Time{}, false
	}
	weekdays, ok := parseDesignerCronField(parts[4], 0, 7, true)
	if !ok {
		return time.Time{}, false
	}

	candidate := now.Truncate(time.Minute).Add(time.Minute)
	for index := 0; index < 366*24*60; index++ {
		weekday := int(candidate.Weekday())
		if intInSlice(minutes, candidate.Minute()) &&
			intInSlice(hours, candidate.Hour()) &&
			intInSlice(daysOfMonth, candidate.Day()) &&
			intInSlice(months, int(candidate.Month())) &&
			intInSlice(weekdays, weekday) {
			return candidate, true
		}
		candidate = candidate.Add(time.Minute)
	}
	return time.Time{}, false
}

func parseDesignerCronField(value string, min int, max int, sundayAlias bool) ([]int, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, false
	}
	out := map[int]bool{}
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, false
		}
		rangePart := part
		step := 1
		if strings.Contains(part, "/") {
			items := strings.Split(part, "/")
			if len(items) != 2 {
				return nil, false
			}
			rangePart = strings.TrimSpace(items[0])
			parsedStep, err := strconv.Atoi(strings.TrimSpace(items[1]))
			if err != nil || parsedStep <= 0 {
				return nil, false
			}
			step = parsedStep
		}
		start, end, ok := cronRange(rangePart, min, max)
		if !ok {
			return nil, false
		}
		for item := start; item <= end; item += step {
			value := item
			if sundayAlias && value == 7 {
				value = 0
			}
			if value < min || value > max || (sundayAlias && value > 6) {
				return nil, false
			}
			out[value] = true
		}
	}
	values := make([]int, 0, len(out))
	for value := range out {
		values = append(values, value)
	}
	sort.Ints(values)
	return values, len(values) > 0
}

func cronRange(value string, min int, max int) (int, int, bool) {
	if value == "*" {
		return min, max, true
	}
	if strings.Contains(value, "-") {
		items := strings.Split(value, "-")
		if len(items) != 2 {
			return 0, 0, false
		}
		start, errStart := strconv.Atoi(strings.TrimSpace(items[0]))
		end, errEnd := strconv.Atoi(strings.TrimSpace(items[1]))
		if errStart != nil || errEnd != nil || start < min || end > max || start > end {
			return 0, 0, false
		}
		return start, end, true
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < min || parsed > max {
		return 0, 0, false
	}
	return parsed, parsed, true
}

func intInSlice(values []int, target int) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func earlierNonZero(current time.Time, candidate time.Time) time.Time {
	if candidate.IsZero() {
		return current
	}
	if current.IsZero() || candidate.Before(current) {
		return candidate
	}
	return current
}

func rpaDesignerPlanRunID(planID string, now time.Time) string {
	suffix := strings.NewReplacer(" ", "-", ":", "-", ".", "-").Replace(strings.TrimSpace(planID))
	if suffix == "" {
		suffix = "unknown"
	}
	return fmt.Sprintf("designer-plan-%s-%d", suffix, now.UnixNano())
}

func rpaWorkflowRunTargetURL(definitionJSON string) string {
	raw := map[string]interface{}{}
	if json.Unmarshal([]byte(strings.TrimSpace(definitionJSON)), &raw) != nil {
		return ""
	}
	settings := anyMapFromAny(raw["settings"])
	return strings.TrimSpace(firstNonEmpty(
		stringFromAny(settings["targetUrl"]),
		stringFromAny(settings["runTargetUrl"]),
		stringFromAny(settings["startUrl"]),
		stringFromAny(raw["targetUrl"]),
	))
}

func (a *App) recordDesignerSchedulerFailure(workflowID string, runID string, runMode string, startNodeID string, profileID string, targetURL string, err error) {
	if a == nil || err == nil {
		return
	}
	dao, daoErr := a.ensureRpaDAO()
	if daoErr != nil {
		return
	}
	runID = strings.TrimSpace(runID)
	if runID == "" {
		runID = fmt.Sprintf("designer-scheduler-failed-%d", time.Now().UnixNano())
	}
	if _, existingErr := dao.GetDesignerRun(runID); existingErr == nil {
		return
	}
	now := time.Now().Format(time.RFC3339Nano)
	result := &RpaDesignerRunResult{
		RunID:      runID,
		WorkflowID: workflowID,
		Status:     rpa.RunStatusFailed,
		RunMode:    runMode,
		StartNode:  startNodeID,
		ProfileID:  profileID,
		TargetURL:  normalizeRpaDesignerURL(targetURL),
		StartedAt:  now,
		EndedAt:    now,
		Error:      err.Error(),
		Steps:      []RpaDesignerStepLog{},
		Variables:  map[string]interface{}{},
	}
	a.persistRpaDesignerRunResult(result)
}

func (a *App) refreshRpaSchedulerSoon() {
	if a == nil || a.rpaScheduler == nil {
		return
	}
	a.rpaScheduler.Wake()
}

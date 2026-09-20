package backend

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"trace-browser/backend/internal/rpa"
)

const (
	designerPlanGoldenSHA256 = "185cee2efee9df57df048e3080d575df6b1d43cba4a65f986fddf768656530f5"
	rpaTaskGoldenSHA256      = "d1508427e194a1d6c8fea2e93c9ac8b5f901da268cc7818e40fdd8440ba7e9a5"
)

type rpaAuthorizationGolden struct {
	SchemaVersion int `json:"schemaVersion"`
	Fixture       string
	Scenarios     []rpaAuthorizationGoldenScenario
}

type rpaAuthorizationGoldenScenario struct {
	Name            string
	Trigger         string
	RunMode         string
	InstanceRunMode string
	Status          string
	RunStatus       string
	Events          []string
	History         rpaAuthorizationGoldenHistory
	Instances       []rpaAuthorizationGoldenInstance
}

type rpaAuthorizationGoldenHistory struct {
	Status    string
	StepCount int
	ErrorCode string
}

type rpaAuthorizationGoldenInstance struct {
	SortOrder         int
	Status            string
	DesignerStatus    string
	DesignerStepCount int
	ErrorCode         string
}

func TestRpaDesignerPlanGoldenBaseline(t *testing.T) {
	assertRpaAuthorizationGoldenHash(t, "designer-plan-golden.json", designerPlanGoldenSHA256)
	golden := readRpaAuthorizationGolden(t, "designer-plan-golden.json")
	if golden.SchemaVersion != 1 || golden.Fixture != "designer-plan-baseline" {
		t.Fatalf("unexpected Designer plan golden header: %#v", golden)
	}
	wantNames := []string{"immediate-success", "scheduled-error"}
	if got := rpaAuthorizationScenarioNames(golden); !reflect.DeepEqual(got, wantNames) {
		t.Fatalf("Designer plan scenarios = %v; want %v", got, wantNames)
	}
	for _, scenario := range golden.Scenarios {
		if scenario.RunMode != "designer-plan" || len(scenario.Events) < 3 || scenario.Events[0] != "started" {
			t.Fatalf("invalid Designer plan baseline scenario: %#v", scenario)
		}
		if scenario.History.Status != scenario.Status || scenario.History.StepCount != 1 {
			t.Fatalf("Designer plan history drifted from run result: %#v", scenario)
		}
	}
}

func TestRpaTaskGoldenBaseline(t *testing.T) {
	assertRpaAuthorizationGoldenHash(t, "rpa-task-golden.json", rpaTaskGoldenSHA256)
	golden := readRpaAuthorizationGolden(t, "rpa-task-golden.json")
	if golden.SchemaVersion != 1 || golden.Fixture != "rpa-task-baseline" {
		t.Fatalf("unexpected RPA task golden header: %#v", golden)
	}
	wantNames := []string{"sequential-success", "sequential-error", "parallel-success", "parallel-error"}
	if got := rpaAuthorizationScenarioNames(golden); !reflect.DeepEqual(got, wantNames) {
		t.Fatalf("RPA task scenarios = %v; want %v", got, wantNames)
	}
	for _, scenario := range golden.Scenarios {
		if len(scenario.Instances) != 2 || len(scenario.Events) < 3 || scenario.Events[0] != "started" {
			t.Fatalf("invalid RPA task baseline scenario: %#v", scenario)
		}
		for index, instance := range scenario.Instances {
			if instance.SortOrder != index {
				t.Fatalf("instance order drifted in %s: %#v", scenario.Name, scenario.Instances)
			}
		}
	}
}

func TestRpaDesignerPlanGoldenExecution(t *testing.T) {
	golden := readRpaAuthorizationGolden(t, "designer-plan-golden.json")
	actual := make([]rpaAuthorizationGoldenScenario, 0, len(golden.Scenarios))
	for _, scenario := range golden.Scenarios {
		actual = append(actual, executeRpaDesignerPlanGoldenScenario(t, scenario))
	}
	if !reflect.DeepEqual(actual, golden.Scenarios) {
		t.Fatalf("Designer plan execution drifted\ngot:  %#v\nwant: %#v", actual, golden.Scenarios)
	}
}

func TestRpaTaskGoldenExecution(t *testing.T) {
	golden := readRpaAuthorizationGolden(t, "rpa-task-golden.json")
	actual := make([]rpaAuthorizationGoldenScenario, 0, len(golden.Scenarios))
	for _, scenario := range golden.Scenarios {
		actual = append(actual, executeRpaTaskGoldenScenario(t, scenario))
	}
	if !reflect.DeepEqual(actual, golden.Scenarios) {
		t.Fatalf("RPA task execution drifted\ngot:  %#v\nwant: %#v", actual, golden.Scenarios)
	}
}

func TestGoldenRegenerationDisabled(t *testing.T) {
	for _, name := range []string{"TRACE_RPA_UPDATE_GOLDENS", "UPDATE_GOLDENS", "REGENERATE_GOLDENS"} {
		if os.Getenv(name) != "" {
			t.Fatalf("%s must not regenerate frozen Plan 4 compatibility goldens", name)
		}
	}
}

func readRpaAuthorizationGolden(t *testing.T, name string) rpaAuthorizationGolden {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "rpa-authorization", name))
	if err != nil {
		t.Fatal(err)
	}
	var golden rpaAuthorizationGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	return golden
}

func rpaAuthorizationScenarioNames(golden rpaAuthorizationGolden) []string {
	names := make([]string, 0, len(golden.Scenarios))
	for _, scenario := range golden.Scenarios {
		names = append(names, scenario.Name)
	}
	return names
}

func assertRpaAuthorizationGoldenHash(t *testing.T, name, want string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "rpa-authorization", name))
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != want {
		t.Fatalf("frozen golden %s hash = %s; want %s", name, got, want)
	}
}

func executeRpaDesignerPlanGoldenScenario(t *testing.T, expected rpaAuthorizationGoldenScenario) rpaAuthorizationGoldenScenario {
	t.Helper()
	app, dao, workflowID := newRpaAuthorizationTestApp(t, goldenWorkflowJSON())
	effects := newRpaGoldenEffects()
	if expected.Status == rpa.RunStatusFailed {
		effects.failedProfiles["profile"] = true
	}
	app.rpaDesignerRunEffects = effects.hooks()
	plan := rpa.DesignerPlanRecord{
		PlanID: "golden-" + expected.Name, WorkflowID: workflowID, Name: expected.Name,
		PlanStatus: "ready", TriggerType: "interval", TriggerJSON: `{"profileId":"profile","targetUrl":"https://example.com/page","interval":60}`,
	}
	scheduler := newRpaScheduler(app)
	scheduler.now = func() time.Time { return time.Date(2026, 8, 31, 12, 0, 0, 0, time.UTC) }
	policy := defaultRpaSchedulerPolicy()
	if !scheduler.markPlanRunning(plan.PlanID, policy) {
		t.Fatal("failed to acquire plan scheduler slot")
	}
	scheduler.saveSchedulerStarted(dao, rpa.SchedulerTargetDesignerPlan, plan.PlanID, scheduler.nowTime(), expected.Trigger)
	scheduler.runDesignerPlan(plan, false, policy, expected.Trigger == "manual")
	state, err := dao.GetSchedulerState(rpa.SchedulerTargetDesignerPlan, plan.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	history, err := dao.GetDesignerRun(state.LastRunID)
	if err != nil {
		t.Fatal(err)
	}
	var result RpaDesignerRunResult
	if err := json.Unmarshal([]byte(history.ResultJSON), &result); err != nil {
		t.Fatal(err)
	}
	return rpaAuthorizationGoldenScenario{
		Name: expected.Name, Trigger: expected.Trigger, RunMode: history.RunMode, Status: result.Status,
		Events:  effects.normalizedEvents(map[string]bool{result.RunID: true}, result.Status),
		History: rpaAuthorizationGoldenHistory{Status: history.Status, StepCount: len(result.Steps), ErrorCode: normalizedDesignerErrorCode(result.Status, result.Error)},
	}
}

func executeRpaTaskGoldenScenario(t *testing.T, expected rpaAuthorizationGoldenScenario) rpaAuthorizationGoldenScenario {
	t.Helper()
	app, dao, workflowID := newRpaAuthorizationTestApp(t, goldenWorkflowJSON())
	effects := newRpaGoldenEffects()
	switch expected.Name {
	case "sequential-error":
		effects.failedProfiles["profile-0"] = true
	case "parallel-error":
		effects.failedProfiles["profile-1"] = true
	}
	app.rpaDesignerRunEffects = effects.hooks()
	task, err := dao.CreateTask(rpa.TaskInput{
		TaskName: expected.Name, WorkflowID: workflowID, TaskType: rpa.TaskTypeImmediate,
		ProfileIDs: []string{"profile-0", "profile-1"}, InstanceRunMode: expected.InstanceRunMode,
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := app.rpaTaskRunWithTrigger(context.Background(), task.TaskID, rpa.RunTriggerManual)
	if err != nil {
		t.Fatal(err)
	}
	runIDs := map[string]bool{}
	instances := make([]rpaAuthorizationGoldenInstance, 0, len(result.Run.Instances))
	for _, instance := range result.Run.Instances {
		if instance.DesignerRunID != "" {
			runIDs[instance.DesignerRunID] = true
		}
		instances = append(instances, rpaAuthorizationGoldenInstance{
			SortOrder: instance.SortOrder, Status: instance.Status, DesignerStatus: instance.DesignerStatus,
			DesignerStepCount: instance.DesignerStepCount, ErrorCode: normalizedTaskInstanceErrorCode(instance),
		})
	}
	sort.Slice(instances, func(i, j int) bool { return instances[i].SortOrder < instances[j].SortOrder })
	return rpaAuthorizationGoldenScenario{
		Name: expected.Name, InstanceRunMode: result.Run.InstanceRunMode, RunStatus: result.Run.Status,
		Events: effects.normalizedEvents(runIDs, result.Run.Status), Instances: instances,
	}
}

type rpaGoldenEffects struct {
	mu             sync.Mutex
	failedProfiles map[string]bool
	events         []RpaDesignerRunEvent
}

func newRpaGoldenEffects() *rpaGoldenEffects {
	return &rpaGoldenEffects{failedProfiles: map[string]bool{}, events: []RpaDesignerRunEvent{}}
}

func (e *rpaGoldenEffects) hooks() *rpaDesignerRunEffects {
	session := func(profileID string) rpaDesignerTargetSession {
		return rpaDesignerTargetSession{
			ProfileID: profileID, DebugPort: 9222,
			Target: windowSyncTarget{Id: "target-" + profileID, Type: "page", Url: "https://example.com/page"},
		}
	}
	return &rpaDesignerRunEffects{
		resolveSession: func(profileID string) (rpaDesignerTargetSession, error) { return session(profileID), nil },
		startSession: func(input RpaDesignerSessionStartInput) (*RpaDesignerSessionInfo, error) {
			current := session(input.ProfileID)
			return rpaDesignerSessionInfo(current), nil
		},
		ensureInjectable: func(current rpaDesignerTargetSession) (rpaDesignerTargetSession, error) { return current, nil },
		executeNode: func(_ context.Context, current *rpaDesignerTargetSession, _ rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			if current != nil && e.failedProfiles[current.ProfileID] {
				return nil, fmt.Errorf("designer_node_failed")
			}
			return map[string]interface{}{"ok": true}, nil
		},
		emitRunEvent: func(event RpaDesignerRunEvent) {
			e.mu.Lock()
			e.events = append(e.events, event)
			e.mu.Unlock()
		},
	}
}

func (e *rpaGoldenEffects) normalizedEvents(runIDs map[string]bool, status string) []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	seen := map[string]bool{}
	for _, event := range e.events {
		if runIDs[event.RunID] {
			seen[event.EventType] = true
		}
	}
	finalEvent := "failed"
	if status == rpa.RunStatusSuccess {
		finalEvent = "completed"
	}
	result := []string{}
	for _, eventType := range []string{"started", "step", finalEvent} {
		if seen[eventType] {
			result = append(result, eventType)
		}
	}
	return result
}

func normalizedDesignerErrorCode(status, runError string) string {
	if status == rpa.RunStatusFailed && strings.Contains(runError, "designer_node_failed") {
		return "designer_node_failed"
	}
	return ""
}

func normalizedTaskInstanceErrorCode(instance rpa.RunInstance) string {
	if instance.Status == rpa.RunStatusCancelled && strings.Contains(instance.Error, "sequential predecessor failed") {
		return "sequential_predecessor_failed"
	}
	if instance.Status == rpa.RunStatusFailed && strings.Contains(instance.Error, "designer_node_failed") {
		return "designer_node_failed"
	}
	return ""
}

func goldenWorkflowJSON() string {
	return `{"schemaVersion":1,"nodes":[{"id":"node","type":"note","label":"Note","x":0,"y":0,"config":{}}],"edges":[],"variables":{},"settings":{"targetUrl":"https://example.com/page"}}`
}

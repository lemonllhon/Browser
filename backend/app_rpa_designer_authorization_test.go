package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"trace-browser/backend/internal/database"
	"trace-browser/backend/internal/rpa"
	"trace-browser/backend/internal/rpa/authorization"
)

func TestRpaDesignerNoBrowserSideEffect(t *testing.T) {
	app, dao, workflowID := newRpaAuthorizationTestApp(t, notificationWorkflowJSON())
	effects := newRpaAuthorizationEffects()
	app.rpaDesignerRunEffects = effects.hooks()
	clock := &appAuthorizationClock{now: time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)}
	app.rpaTrialPermits = authorization.NewTrialPermitService(authorization.WithPermitClock(clock), authorization.WithPermitIDSource(&appAuthorizationIDs{}))

	missing := rpaAuthorizationRunInput(workflowID, "missing-run")
	assertRpaRunAuthorizationError(t, app, missing, authorization.CodeRiskApprovalRequired)
	effects.assertNoSideEffects(t, "missing permit")

	revoked := rpaAuthorizationRunInput(workflowID, "revoked-run")
	revokedPreflight, err := app.RpaDesignerRunPreflight(context.Background(), revoked)
	if err != nil {
		t.Fatal(err)
	}
	revokedPermit, err := app.RpaDesignerTrialPermitIssue(context.Background(), revokedPreflight.PreflightID)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.RpaDesignerTrialPermitRevoke(revokedPermit.PermitID); err != nil {
		t.Fatal(err)
	}
	revoked.TrialPermitID = revokedPermit.PermitID
	assertRpaRunAuthorizationError(t, app, revoked, authorization.CodeTrialPermitRevoked)
	effects.assertNoSideEffects(t, "revoked permit")

	consumed := rpaAuthorizationRunInput(workflowID, "consumed-run")
	consumedPreflight, err := app.RpaDesignerRunPreflight(context.Background(), consumed)
	if err != nil {
		t.Fatal(err)
	}
	consumedPermit, err := app.RpaDesignerTrialPermitIssue(context.Background(), consumedPreflight.PreflightID)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := app.prepareRpaDesignerAuthorization(context.Background(), consumed, authorization.RunOriginInteractive)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.rpaTrialPermits.Consume(consumedPermit.PermitID, prepared.snapshot, prepared.assessment); err != nil {
		t.Fatal(err)
	}
	consumed.TrialPermitID = consumedPermit.PermitID
	assertRpaRunAuthorizationError(t, app, consumed, authorization.CodeTrialPermitConsumed)
	effects.assertNoSideEffects(t, "consumed permit")

	mismatchApproved := rpaAuthorizationRunInput(workflowID, "approved-run")
	mismatchPreflight, err := app.RpaDesignerRunPreflight(context.Background(), mismatchApproved)
	if err != nil {
		t.Fatal(err)
	}
	mismatchPermit, err := app.RpaDesignerTrialPermitIssue(context.Background(), mismatchPreflight.PreflightID)
	if err != nil {
		t.Fatal(err)
	}
	mismatch := rpaAuthorizationRunInput(workflowID, "different-run")
	mismatch.TrialPermitID = mismatchPermit.PermitID
	assertRpaRunAuthorizationError(t, app, mismatch, authorization.CodeTrialPermitMismatch)
	effects.assertNoSideEffects(t, "mismatched permit")

	expired := rpaAuthorizationRunInput(workflowID, "expired-run")
	expiredPreflight, err := app.RpaDesignerRunPreflight(context.Background(), expired)
	if err != nil {
		t.Fatal(err)
	}
	expiredPermit, err := app.RpaDesignerTrialPermitIssue(context.Background(), expiredPreflight.PreflightID)
	if err != nil {
		t.Fatal(err)
	}
	clock.Add(authorization.TrialPermitTTL)
	expired.TrialPermitID = expiredPermit.PermitID
	assertRpaRunAuthorizationError(t, app, expired, authorization.CodeTrialPermitExpired)
	effects.assertNoSideEffects(t, "expired permit")

	for _, runID := range []string{"missing-run", "revoked-run", "consumed-run", "different-run", "expired-run"} {
		rpaDesignerActiveRuns.mu.Lock()
		_, registered := rpaDesignerActiveRuns.cancels[runID]
		rpaDesignerActiveRuns.mu.Unlock()
		if registered {
			t.Fatalf("unauthorized run %s registered cancellation", runID)
		}
	}
	runs, listErr := dao.ListDesignerRunsFiltered(rpa.DesignerRunListFilter{WorkflowID: workflowID, Limit: 20})
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(runs) != 0 {
		t.Fatalf("unauthorized run wrote history: %#v", runs)
	}
}

func TestRpaDesignerOriginRiskAuthorizationMatrix(t *testing.T) {
	app := &App{}
	for _, test := range []struct {
		name     string
		origin   authorization.RunOrigin
		risk     authorization.RiskLevel
		wantCode string
	}{
		{name: "interactive-low", origin: authorization.RunOriginInteractive, risk: authorization.RiskLow},
		{name: "interactive-medium", origin: authorization.RunOriginInteractive, risk: authorization.RiskMedium},
		{name: "interactive-high", origin: authorization.RunOriginInteractive, risk: authorization.RiskHigh, wantCode: authorization.CodeRiskApprovalRequired},
		{name: "interactive-prohibited", origin: authorization.RunOriginInteractive, risk: authorization.RiskProhibited, wantCode: authorization.CodePolicyProhibited},
		{name: "plan-low", origin: authorization.RunOriginDesignerPlan, risk: authorization.RiskLow},
		{name: "plan-medium", origin: authorization.RunOriginDesignerPlan, risk: authorization.RiskMedium},
		{name: "plan-high", origin: authorization.RunOriginDesignerPlan, risk: authorization.RiskHigh, wantCode: authorization.CodeRiskApprovalRequired},
		{name: "plan-prohibited", origin: authorization.RunOriginDesignerPlan, risk: authorization.RiskProhibited, wantCode: authorization.CodePolicyProhibited},
		{name: "task-low", origin: authorization.RunOriginRPATask, risk: authorization.RiskLow},
		{name: "task-medium", origin: authorization.RunOriginRPATask, risk: authorization.RiskMedium},
		{name: "task-high", origin: authorization.RunOriginRPATask, risk: authorization.RiskHigh, wantCode: authorization.CodeRiskApprovalRequired},
		{name: "task-prohibited", origin: authorization.RunOriginRPATask, risk: authorization.RiskProhibited, wantCode: authorization.CodePolicyProhibited},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := app.authorizeRpaDesignerPreparedRun("", test.origin, rpaPreparedAuthorization{assessment: authorization.RiskAssessment{Level: test.risk}})
			if test.wantCode == "" {
				if err != nil {
					t.Fatalf("authorization error = %v", err)
				}
				return
			}
			var authErr *authorization.Error
			if !errors.As(err, &authErr) || authErr.Code != test.wantCode {
				t.Fatalf("authorization error = %v; want %s", err, test.wantCode)
			}
		})
	}
}

func TestRpaDesignerPlanTaskElevatedRiskHaveNoBrowserSideEffects(t *testing.T) {
	for _, test := range []struct {
		name       string
		definition string
		wantCode   string
	}{
		{name: "high", definition: notificationWorkflowJSON(), wantCode: authorization.CodeRiskApprovalRequired},
		{name: "prohibited", definition: prohibitedSecurityControlWorkflowJSON(), wantCode: authorization.CodePolicyProhibited},
	} {
		for _, origin := range []authorization.RunOrigin{authorization.RunOriginDesignerPlan, authorization.RunOriginRPATask} {
			t.Run(origin.String()+"/"+test.name, func(t *testing.T) {
				app, dao, workflowID := newRpaAuthorizationTestApp(t, test.definition)
				effects := newRpaAuthorizationEffects()
				app.rpaDesignerRunEffects = effects.hooks()
				input := rpaAuthorizationRunInputForDefinition(workflowID, origin.String()+"-"+test.name, test.definition)

				var err error
				if origin == authorization.RunOriginDesignerPlan {
					_, err = app.rpaDesignerRunPlan(context.Background(), input)
				} else {
					_, err = app.rpaDesignerRunTask(context.Background(), input)
				}
				var authErr *authorization.Error
				if !errors.As(err, &authErr) || authErr.Code != test.wantCode {
					t.Fatalf("run error = %v; want %s", err, test.wantCode)
				}
				effects.assertNoSideEffects(t, origin.String()+" "+test.name+" rejection")
				runs, listErr := dao.ListDesignerRunsFiltered(rpa.DesignerRunListFilter{WorkflowID: workflowID, Limit: 20})
				if listErr != nil {
					t.Fatal(listErr)
				}
				if len(runs) != 0 {
					t.Fatalf("unauthorized run wrote history: %#v", runs)
				}
			})
		}
	}
}

func TestRpaDesignerDependenciesFrozenForEveryOrigin(t *testing.T) {
	dependency := authorization.DependencySnapshot{
		Key: "package:package", Kind: "package", ID: "package", WorkflowID: "workflow", Name: "frozen",
	}
	for _, origin := range []authorization.RunOrigin{authorization.RunOriginInteractive, authorization.RunOriginDesignerPlan, authorization.RunOriginRPATask} {
		t.Run(origin.String(), func(t *testing.T) {
			frozen := rpaDesignerRunDependencies(origin, map[string]authorization.DependencySnapshot{dependency.Key: dependency})
			if frozen[dependency.Key].Name != "frozen" {
				t.Fatalf("dependency was not frozen: %#v", frozen)
			}
			if empty := rpaDesignerRunDependencies(origin, map[string]authorization.DependencySnapshot{}); empty == nil {
				t.Fatal("empty frozen dependency authority is nil")
			}
		})
	}
}

func TestRpaDesignerPreflightPinsLiveTargetAndRejectsPostStartSwap(t *testing.T) {
	app, dao, workflowID := newRpaAuthorizationTestApp(t, notificationWorkflowJSON())
	effects := newRpaAuthorizationEffects()
	app.rpaDesignerRunEffects = effects.hooks()
	input := rpaAuthorizationRunInput(workflowID, "target-pinned-run")
	input.TargetURL = "https://attacker.invalid/redirect"

	preflight, err := app.RpaDesignerRunPreflight(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if preflight.TargetID != effects.session.Target.Id || preflight.TargetOrigin != "https://example.com" {
		t.Fatalf("preflight trusted client target: %#v", preflight)
	}
	pinned, err := app.rpaTrialPermits.SnapshotForIssue(preflight.PreflightID)
	if err != nil {
		t.Fatal(err)
	}
	if pinned.TargetURL != effects.session.Target.Url || pinned.TargetURL == input.TargetURL {
		t.Fatalf("pinned target URL = %q; live=%q client=%q", pinned.TargetURL, effects.session.Target.Url, input.TargetURL)
	}
	permit, err := app.RpaDesignerTrialPermitIssue(context.Background(), preflight.PreflightID)
	if err != nil {
		t.Fatal(err)
	}
	input.TrialPermitID = permit.PermitID
	effects.swapTargetOnStart = true
	_, err = app.RpaDesignerRun(context.Background(), input)
	var authErr *authorization.Error
	if !errors.As(err, &authErr) || authErr.Code != authorization.CodeTrialPermitMismatch {
		t.Fatalf("post-start target swap error = %v", err)
	}
	effects.mu.Lock()
	if effects.sessionStarts != 1 || effects.events != 0 || effects.profileResets != 0 || effects.nodeExecutions != 0 {
		effects.mu.Unlock()
		t.Fatalf("target swap effects: starts=%d events=%d resets=%d nodes=%d", effects.sessionStarts, effects.events, effects.profileResets, effects.nodeExecutions)
	}
	effects.mu.Unlock()
	runs, listErr := dao.ListDesignerRunsFiltered(rpa.DesignerRunListFilter{WorkflowID: workflowID, Limit: 20})
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(runs) != 0 {
		t.Fatalf("target swap wrote history: %#v", runs)
	}
}

func TestRpaDesignerPreflightRequiresConnectedTarget(t *testing.T) {
	app, _, workflowID := newRpaAuthorizationTestApp(t, notificationWorkflowJSON())
	effects := newRpaAuthorizationEffects()
	hooks := effects.hooks()
	hooks.resolveSession = func(string) (rpaDesignerTargetSession, error) {
		return rpaDesignerTargetSession{}, errors.New("profile is stopped")
	}
	app.rpaDesignerRunEffects = hooks

	_, err := app.RpaDesignerRunPreflight(context.Background(), rpaAuthorizationRunInput(workflowID, "target-unavailable-run"))
	var authErr *authorization.Error
	if !errors.As(err, &authErr) || authErr.Code != authorization.CodeInvalidRunRequest || authErr.Message != "请先在 Designer 点击“连接页面”启动实例并打开目标页面，然后重试" {
		t.Fatalf("disconnected target error = %#v", err)
	}

	resume := rpaAuthorizationRunInput(workflowID, "resume-target-unavailable-run")
	resume.RunMode = "from-node"
	resume.StartNodeID = "notify"
	resume.ResumeContextJSON = `{"currentNodeId":"notify","variables":{},"lastOutput":{},"lastOk":true,"stepIndex":1}`
	_, err = app.RpaDesignerRunPreflight(context.Background(), resume)
	if !errors.As(err, &authErr) || authErr.Code != authorization.CodeBindingStale || authErr.Message != "暂停运行绑定的页面已不可用，请执行完整重跑" {
		t.Fatalf("disconnected resume target error = %#v", err)
	}

	repair := rpaAuthorizationRunInput(workflowID, "repair-target-unavailable-run")
	repair.RunMode = "from-node"
	repair.StartNodeID = "notify"
	repair.RepairCheckpointID = "checkpoint"
	repair.RepairCheckpointDigest = "checkpoint-digest"
	repair.RepairStateDigest = "state-digest"
	_, err = app.RpaDesignerRunPreflight(context.Background(), repair)
	if !errors.As(err, &authErr) || authErr.Code != authorization.CodeRepairCheckpointStale || authErr.Message != "修复断点绑定的页面已不可用，请执行完整重跑" {
		t.Fatalf("disconnected repair target error = %#v", err)
	}
	effects.assertNoSideEffects(t, "disconnected target")
}

func TestRpaDesignerRiskUsesFrozenSnapshot(t *testing.T) {
	definition, err := parseRpaDesignerWorkflowDefinition(`{"schemaVersion":1,"nodes":[{"id":"delay","type":"delay","config":{"time":1}}],"edges":[],"variables":{},"settings":{}}`)
	if err != nil {
		t.Fatal(err)
	}
	runCtx := &rpaDesignerRunContext{WorkflowID: "workflow", FrozenDependencies: map[string]rpaDesignerFrozenDependency{
		"package:package": {Kind: "package", ID: "package", WorkflowID: "workflow", Name: "frozen", Definition: definition},
	}}
	resolved, meta, err := (&App{}).rpaDesignerResolveBlocksGroupDefinition(map[string]any{"packageId": "package"}, runCtx)
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved.Nodes) != 1 || meta["packageName"] != "frozen" {
		t.Fatalf("frozen package resolution = %#v %#v", resolved, meta)
	}
}

func TestRpaDesignerPermitVerifyBindingsBeforeConsume(t *testing.T) {
	definition := `{"schemaVersion":1,"nodes":[{"id":"click","type":"event-click","config":{"selector":"#buy","selectorBindings":{"/config/selector":{"schemaVersion":1}}}}],"edges":[],"variables":{},"settings":{}}`
	app, _, workflowID := newRpaAuthorizationTestApp(t, definition)
	_, err := app.RpaDesignerRunPreflight(context.Background(), RpaDesignerRunInput{
		ProfileID: "profile", WorkflowID: workflowID, TargetURL: "https://example.com",
		DefinitionJSON: definition, RunMode: "workflow", RunID: "binding-run",
	})
	if err == nil {
		t.Fatal("invalid binding reached permit preflight")
	}
}

func TestRpaDesignerRunOriginSpoofRejected(t *testing.T) {
	app := NewApp(t.TempDir())
	_, err := app.RpaDesignerRun(context.Background(), RpaDesignerRunInput{RunMode: "rpa-task"})
	var authErr *authorization.Error
	if !errors.As(err, &authErr) || authErr.Code != authorization.CodeInvalidRunRequest {
		t.Fatalf("internal-mode spoof error = %v", err)
	}
}

func TestRpaDesignerPlainRunDoesNotEnableAssistantDOMFreshness(t *testing.T) {
	if rpaDesignerRunUsesAssistantDOMFreshness(authorization.RunOriginInteractive, "") {
		t.Fatal("plain interactive run enabled Assistant DOM freshness")
	}
	if !rpaDesignerRunUsesAssistantDOMFreshness(authorization.RunOriginInteractive, "repair-checkpoint") {
		t.Fatal("AI repair resume did not enable DOM freshness")
	}
}

func TestRpaDesignerPlanTaskGoldenCompatibility(t *testing.T) {
	for _, name := range []string{"designer-plan-golden.json", "rpa-task-golden.json"} {
		golden := readRpaAuthorizationGolden(t, name)
		if golden.SchemaVersion != 1 || len(golden.Scenarios) == 0 {
			t.Fatalf("compatibility golden %s is empty", name)
		}
	}
}

func newRpaAuthorizationTestApp(t *testing.T, definitionJSON string) (*App, *rpa.SQLiteDAO, string) {
	t.Helper()
	db, err := database.NewDB(filepath.Join(t.TempDir(), "authorization.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(); err != nil {
		db.Close()
		t.Fatal(err)
	}
	dao := rpa.NewSQLiteDAO(db.GetConn())
	workflow, err := dao.CreateWorkflow(rpa.WorkflowInput{Name: "authorization", DefinitionJSON: definitionJSON})
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	app := NewApp(t.TempDir())
	app.rpaDAO = dao
	app.rpaAssistant = newRpaAssistantRuntime(app)
	app.rpaDesignerRunEffects = newRpaAuthorizationEffects().hooks()
	t.Cleanup(func() {
		app.rpaTrialPermits.Shutdown()
		_ = db.Close()
	})
	return app, dao, workflow.WorkflowID
}

type rpaAuthorizationEffects struct {
	mu                sync.Mutex
	session           rpaDesignerTargetSession
	swapTargetOnStart bool
	events            int
	profileResets     int
	sessionStarts     int
	nodeExecutions    int
}

func newRpaAuthorizationEffects() *rpaAuthorizationEffects {
	return &rpaAuthorizationEffects{session: rpaDesignerTargetSession{
		ProfileID: "profile",
		DebugPort: 9222,
		Target: windowSyncTarget{
			Id: "live-target", Type: "page", Url: "https://example.com/page",
		},
	}}
}

func (e *rpaAuthorizationEffects) hooks() *rpaDesignerRunEffects {
	return &rpaDesignerRunEffects{
		resolveSession: func(profileID string) (rpaDesignerTargetSession, error) {
			e.mu.Lock()
			defer e.mu.Unlock()
			session := e.session
			session.ProfileID = profileID
			return session, nil
		},
		startSession: func(input RpaDesignerSessionStartInput) (*RpaDesignerSessionInfo, error) {
			e.mu.Lock()
			defer e.mu.Unlock()
			e.sessionStarts++
			if e.swapTargetOnStart {
				e.session.Target.Id = "replacement-target"
				e.session.Target.Url = "https://example.com/replacement"
			}
			return &RpaDesignerSessionInfo{ProfileID: input.ProfileID, TargetID: e.session.Target.Id, TargetURL: e.session.Target.Url}, nil
		},
		ensureInjectable: func(session rpaDesignerTargetSession) (rpaDesignerTargetSession, error) { return session, nil },
		clearProfileData: func(string) (map[string]interface{}, error) {
			e.mu.Lock()
			e.profileResets++
			e.mu.Unlock()
			return map[string]interface{}{"ok": true}, nil
		},
		executeNode: func(context.Context, *rpaDesignerTargetSession, rpaDesignerWorkflowNode, *rpaDesignerRunContext) (map[string]interface{}, error) {
			e.mu.Lock()
			e.nodeExecutions++
			e.mu.Unlock()
			return map[string]interface{}{"ok": true}, nil
		},
		emitRunEvent: func(RpaDesignerRunEvent) {
			e.mu.Lock()
			e.events++
			e.mu.Unlock()
		},
	}
}

func (e *rpaAuthorizationEffects) assertNoSideEffects(t *testing.T, operation string) {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.events != 0 || e.profileResets != 0 || e.sessionStarts != 0 || e.nodeExecutions != 0 {
		t.Fatalf("%s caused side effects: events=%d resets=%d starts=%d nodes=%d", operation, e.events, e.profileResets, e.sessionStarts, e.nodeExecutions)
	}
}

func notificationWorkflowJSON() string {
	definition := map[string]any{
		"schemaVersion": 1,
		"nodes":         []any{map[string]any{"id": "notify", "type": "notification", "label": "Notify", "config": map[string]any{"title": "Title", "message": "Message"}}},
		"edges":         []any{}, "variables": map[string]string{}, "settings": map[string]string{},
	}
	data, _ := json.Marshal(definition)
	return string(data)
}

type appAuthorizationClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *appAuthorizationClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *appAuthorizationClock) Add(duration time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(duration)
	c.mu.Unlock()
}

type appAuthorizationIDs struct {
	mu   sync.Mutex
	next int
}

func (g *appAuthorizationIDs) NewID(prefix string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.next++
	return fmt.Sprintf("%s%d", prefix, g.next), nil
}

func prohibitedSecurityControlWorkflowJSON() string {
	definition := map[string]any{
		"schemaVersion": 1,
		"nodes":         []any{map[string]any{"id": "captcha", "type": "event-click", "label": "Captcha", "config": map[string]any{"selector": "#captcha"}}},
		"edges":         []any{}, "variables": map[string]string{}, "settings": map[string]string{},
	}
	data, _ := json.Marshal(definition)
	return string(data)
}

func rpaAuthorizationRunInputForDefinition(workflowID, runID, definitionJSON string) RpaDesignerRunInput {
	return RpaDesignerRunInput{
		ProfileID: "profile", WorkflowID: workflowID, TargetURL: "https://example.com",
		DefinitionJSON: definitionJSON, RunMode: "workflow", RunID: runID,
	}
}

func rpaAuthorizationRunInput(workflowID, runID string) RpaDesignerRunInput {
	return rpaAuthorizationRunInputForDefinition(workflowID, runID, notificationWorkflowJSON())
}

func assertRpaRunAuthorizationError(t *testing.T, app *App, input RpaDesignerRunInput, code string) {
	t.Helper()
	_, err := app.RpaDesignerRun(context.Background(), input)
	var authErr *authorization.Error
	if !errors.As(err, &authErr) || authErr.Code != code {
		t.Fatalf("run %s error = %v; want %s", input.RunID, err, code)
	}
}

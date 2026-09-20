package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"trace-browser/backend/internal/rpa"
	"trace-browser/backend/internal/rpa/authorization"
	"trace-browser/backend/internal/rpaassistant/grounding"
	sharedrpa "trace-browser/shared/rpa"
)

type rpaRestartBindingCollector struct {
	url   string
	calls int
}

func (c *rpaRestartBindingCollector) Collect(_ context.Context, req grounding.CaptureRequest) (grounding.CollectedPage, error) {
	c.calls++
	return grounding.CollectedPage{ProfileID: req.ProfileID, TargetID: req.TargetID, URL: c.url}, nil
}

func (c *rpaRestartBindingCollector) ResolveUserPick(_ context.Context, _ grounding.ResolveUserPickRequest) (grounding.CollectedElement, error) {
	return grounding.CollectedElement{Tag: "button", Role: "button", Name: "Submit"}, nil
}

func TestRpaDesignerRestartAfterTerminationDefersBindings(t *testing.T) {
	for _, status := range []string{"failed", "cancelled"} {
		for _, start := range []string{"delay", "first", "last"} {
			t.Run(status+"/"+start, func(t *testing.T) {
				definition := strictAuthorizationScopeDefinition(sharedrpa.WorkflowDefinition{
					SchemaVersion: 1,
					Nodes: []sharedrpa.WorkflowNode{
						{ID: "delay", Type: "delay", Config: map[string]any{"time": 1}},
						staleSignupClick("first"), staleSignupClick("last"),
					},
					Edges:     []sharedrpa.WorkflowEdge{{Source: "delay", Target: "first"}, {Source: "first", Target: "last"}},
					Variables: map[string]string{}, Settings: map[string]string{},
				})
				encoded, err := json.Marshal(definition)
				if err != nil {
					t.Fatal(err)
				}
				app, _, workflowID := newRpaAuthorizationTestApp(t, string(encoded))
				effects := newRpaAuthorizationEffects()
				effects.session.Target.Url = "https://github.com/signup"
				collector := &rpaRestartBindingCollector{url: effects.session.Target.Url}
				service := grounding.NewService(collector)
				t.Cleanup(service.Shutdown)
				app.rpaAssistant.grounding = service
				hooks := effects.hooks()
				hooks.executeNode = func(ctx context.Context, session *rpaDesignerTargetSession, _ rpaDesignerWorkflowNode, run *rpaDesignerRunContext) (map[string]interface{}, error) {
					// A run can navigate before it fails or the user stops it.
					effects.session.Target.Url = "https://github.com/account_verifications"
					session.Target.Url = effects.session.Target.Url
					collector.url = effects.session.Target.Url
					if status == "cancelled" {
						if err := app.RpaDesignerRunCancel(RpaDesignerRunCancelInput{RunID: run.RunID}); err != nil {
							return nil, err
						}
						return nil, ctx.Err()
					}
					return nil, errors.New("simulated node failure after navigation")
				}
				app.rpaDesignerRunEffects = hooks
				input := RpaDesignerRunInput{ProfileID: "profile", WorkflowID: workflowID, DefinitionJSON: string(encoded), RunMode: "workflow", RunID: "terminated-run"}
				previous, err := app.RpaDesignerRun(context.Background(), input)
				if err != nil || previous.Status != status {
					t.Fatalf("initial run did not terminate as expected: result=%+v error=%v", previous, err)
				}
				var executed []string
				hooks.executeNode = func(_ context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
					executed = append(executed, node.ID)
					return map[string]interface{}{"ok": true}, nil
				}
				input.RunID, input.RunMode, input.StartNodeID = "restart-run", "from-node", start
				collector.calls = 0
				preflight, err := app.RpaDesignerRunPreflight(context.Background(), input)
				if err != nil {
					t.Fatalf("restart blocked by selectors from another page: %v", err)
				}
				snapshot, err := app.rpaTrialPermits.SnapshotForIssue(preflight.PreflightID)
				if err != nil {
					t.Fatal(err)
				}
				frozenJSON, _ := json.Marshal(snapshot.Definition)
				if string(frozenJSON) != string(encoded) {
					t.Fatal("restart changed the saved selectors or workflow")
				}
				if snapshot.BindingVerification.CheckedBindingCount != map[string]int{"delay": 2, "first": 2, "last": 1}[start] {
					t.Fatalf("binding contracts were not checked in the selected scope: %+v", snapshot.BindingVerification)
				}
				for _, binding := range snapshot.BindingVerification.Results {
					if binding.Status != "deferred" {
						t.Fatalf("binding was prematurely matched: %+v", binding)
					}
				}
				permit, err := app.RpaDesignerTrialPermitIssue(context.Background(), preflight.PreflightID)
				if err != nil {
					t.Fatal(err)
				}
				if collector.calls != 0 {
					t.Fatalf("restart preflight/permit collected the DOM %d times", collector.calls)
				}
				input.TrialPermitID = permit.PermitID
				result, err := app.RpaDesignerRun(context.Background(), input)
				if err != nil || result.Status != "success" {
					t.Fatalf("restart failed: result=%+v error=%v", result, err)
				}
				want := map[string][]string{"delay": {"delay", "first", "last"}, "first": {"first", "last"}, "last": {"last"}}[start]
				if !reflect.DeepEqual(executed, want) {
					t.Fatalf("executed %v, want %v", executed, want)
				}
				if result.RunID != input.RunID || result.StartNode != start {
					t.Fatalf("restart used old run state: %+v", result)
				}
			})
		}
	}
}

func TestRpaDesignerNestedRunDefersDOMButChecksBindingContracts(t *testing.T) {
	for _, invalid := range []bool{false, true} {
		t.Run(fmt.Sprintf("invalid=%t", invalid), func(t *testing.T) {
			click := staleSignupClick("child-click")
			if invalid {
				click.Config["selector"] = "#edited-selector"
			}
			child := strictAuthorizationScopeDefinition(sharedrpa.WorkflowDefinition{
				SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{click}, Edges: []sharedrpa.WorkflowEdge{},
				Variables: map[string]string{}, Settings: map[string]string{},
			})
			childJSON, err := json.Marshal(child)
			if err != nil {
				t.Fatal(err)
			}
			app, dao, workflowID := newRpaAuthorizationTestApp(t, notificationWorkflowJSON())
			stored, err := dao.CreateWorkflow(rpa.WorkflowInput{Name: "child", DefinitionJSON: string(childJSON)})
			if err != nil {
				t.Fatal(err)
			}
			root := strictAuthorizationScopeDefinition(sharedrpa.WorkflowDefinition{
				SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{{ID: "call", Type: "execute-workflow", Config: map[string]any{"workflowId": stored.WorkflowID}}},
				Edges: []sharedrpa.WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{},
			})
			rootJSON, err := json.Marshal(root)
			if err != nil {
				t.Fatal(err)
			}
			collector := &rpaAuthorizationScopeCollector{}
			service := grounding.NewService(collector)
			t.Cleanup(service.Shutdown)
			app.rpaAssistant.grounding = service
			effects := newRpaAuthorizationEffects()
			hooks := effects.hooks()
			var executed []string
			hooks.executeNode = func(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, run *rpaDesignerRunContext) (map[string]interface{}, error) {
				executed = append(executed, node.ID)
				if node.Type == "execute-workflow" {
					return app.rpaDesignerRunExecuteWorkflow(ctx, session, node.Config, run)
				}
				return map[string]interface{}{"ok": true}, nil
			}
			app.rpaDesignerRunEffects = hooks
			input := RpaDesignerRunInput{ProfileID: "profile", WorkflowID: workflowID, DefinitionJSON: string(rootJSON), RunMode: "from-node", StartNodeID: "call", RunID: "nested-restart"}
			preflight, err := app.RpaDesignerRunPreflight(context.Background(), input)
			if invalid {
				var authErr *authorization.Error
				if !errors.As(err, &authErr) || authErr.Code != authorization.CodeBindingStale {
					t.Fatalf("invalid child binding was accepted: %v", err)
				}
				effects.assertNoSideEffects(t, "invalid nested binding")
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			snapshot, err := app.rpaTrialPermits.SnapshotForIssue(preflight.PreflightID)
			if err != nil {
				t.Fatal(err)
			}
			verification := snapshot.BindingVerification
			if len(snapshot.Dependencies) != 1 || verification.CheckedBindingCount != 1 || len(verification.Results) != 1 || verification.Results[0].Status != "deferred" || verification.Results[0].OwnerID != stored.WorkflowID {
				t.Fatalf("nested contract missing from snapshot: %+v", snapshot)
			}
			permit, err := app.RpaDesignerTrialPermitIssue(context.Background(), preflight.PreflightID)
			if err != nil {
				t.Fatal(err)
			}
			if collector.calls != 0 {
				t.Fatalf("nested preflight/permit collected the DOM %d times", collector.calls)
			}
			input.TrialPermitID = permit.PermitID
			result, err := app.RpaDesignerRun(context.Background(), input)
			if err != nil || result.Status != "success" {
				t.Fatalf("nested restart failed: %+v, %v", result, err)
			}
			if !reflect.DeepEqual(executed, []string{"call", "child-click"}) {
				t.Fatalf("nested run did not execute the child: %v", executed)
			}
		})
	}
}

func TestRpaDesignerDeferredBindingReportsRuntimeSelectorFailure(t *testing.T) {
	definition := strictAuthorizationScopeDefinition(sharedrpa.WorkflowDefinition{
		SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{staleSignupClick("missing")}, Edges: []sharedrpa.WorkflowEdge{},
		Variables: map[string]string{}, Settings: map[string]string{},
	})
	encoded, err := json.Marshal(definition)
	if err != nil {
		t.Fatal(err)
	}
	app, _, workflowID := newRpaAuthorizationTestApp(t, string(encoded))
	// A contract-only run needs no live grounding collector.
	service := grounding.NewService(nil)
	t.Cleanup(service.Shutdown)
	app.rpaAssistant.grounding = service
	effects := newRpaAuthorizationEffects()
	hooks := effects.hooks()
	const selectorError = "找不到元素: #signup-submit"
	hooks.executeNode = func(context.Context, *rpaDesignerTargetSession, rpaDesignerWorkflowNode, *rpaDesignerRunContext) (map[string]interface{}, error) {
		return nil, errors.New(selectorError)
	}
	app.rpaDesignerRunEffects = hooks
	result, err := app.RpaDesignerRun(context.Background(), RpaDesignerRunInput{
		ProfileID: "profile", WorkflowID: workflowID, DefinitionJSON: string(encoded), RunMode: "single-node", StartNodeID: "missing", RunID: "runtime-missing-selector",
	})
	if err != nil {
		t.Fatalf("selector failure was raised before the node executed: %v", err)
	}
	if result.Status != "failed" || len(result.Steps) != 1 || result.Steps[0].NodeID != "missing" || result.Steps[0].Status != "failed" || result.Steps[0].Error != selectorError {
		t.Fatalf("runtime selector failure was lost: %+v", result)
	}
}

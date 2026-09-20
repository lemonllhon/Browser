package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"trace-browser/backend/internal/rpa/authorization"
	"trace-browser/backend/internal/rpaassistant/grounding"
	sharedrpa "trace-browser/shared/rpa"
)

type rpaAuthorizationScopeCollector struct{ calls int }

func (c *rpaAuthorizationScopeCollector) Collect(_ context.Context, req grounding.CaptureRequest) (grounding.CollectedPage, error) {
	c.calls++
	return grounding.CollectedPage{ProfileID: req.ProfileID, TargetID: req.TargetID, URL: "https://github.com/account_verifications", Elements: []grounding.CollectedElement{}}, nil
}

func staleSignupClick(id string) sharedrpa.WorkflowNode {
	return sharedrpa.WorkflowNode{ID: id, Type: "event-click", Label: id, Config: map[string]any{
		"selector": "#signup-submit", "findBy": "cssSelector",
		"selectorBindings": map[string]any{"/config/selector": map[string]any{
			"schemaVersion": grounding.SchemaVersion, "matchingVersion": grounding.MatchingVersion,
			"source": "user-pick", "pagePattern": "https://github.com/signup",
			"selected": map[string]any{"kind": "cssSelector", "selector": "#signup-submit"},
		}},
	}}
}

func strictAuthorizationScopeDefinition(definition sharedrpa.WorkflowDefinition) sharedrpa.WorkflowDefinition {
	for index := range definition.Nodes {
		if definition.Nodes[index].Label == "" {
			definition.Nodes[index].Label = definition.Nodes[index].ID
		}
		if definition.Nodes[index].Config == nil {
			definition.Nodes[index].Config = map[string]any{}
		}
	}
	for index := range definition.Edges {
		definition.Edges[index].ID = fmt.Sprintf("edge-%d", index+1)
		definition.Edges[index].EdgeType = "normal"
		definition.Edges[index].PathStrategy = "bezier"
	}
	return definition
}

func TestRpaDesignerEmailRunIgnoresBindingsOutsideExecutionScope(t *testing.T) {
	for _, mode := range []string{"single-node", "from-node"} {
		t.Run(mode, func(t *testing.T) {
			disabled := staleSignupClick("disabled")
			disabled.Config["disableBlock"] = true
			definition := sharedrpa.WorkflowDefinition{SchemaVersion: 1,
				Nodes: []sharedrpa.WorkflowNode{
					{ID: "trigger", Type: "trigger", Config: map[string]any{}}, staleSignupClick("signup"),
					{ID: "email", Type: "email", Config: map[string]any{"mode": "receive-code", "provider": "lemon-mail"}},
					disabled, staleSignupClick("disconnected"),
				},
				Edges:     []sharedrpa.WorkflowEdge{{Source: "trigger", Target: "signup"}, {Source: "signup", Target: "email"}, {Source: "email", Target: "disabled"}},
				Variables: map[string]string{}, Settings: map[string]string{},
			}
			definition = strictAuthorizationScopeDefinition(definition)
			encoded, _ := json.Marshal(definition)
			app, _, workflowID := newRpaAuthorizationTestApp(t, string(encoded))
			collector := &rpaAuthorizationScopeCollector{}
			service := grounding.NewService(collector)
			t.Cleanup(service.Shutdown)
			app.rpaAssistant.grounding = service
			input := RpaDesignerRunInput{ProfileID: "profile", WorkflowID: workflowID, DefinitionJSON: string(encoded), RunMode: mode, StartNodeID: "email", RunID: "email-scope"}
			preflight, err := app.RpaDesignerRunPreflight(context.Background(), input)
			if err != nil {
				t.Fatalf("email was blocked by unrelated signup bindings: %v", err)
			}
			frozen, err := app.rpaTrialPermits.SnapshotForIssue(preflight.PreflightID)
			if err != nil {
				t.Fatal(err)
			}
			frozenJSON, _ := json.Marshal(frozen.Definition)
			if string(frozenJSON) != string(encoded) {
				t.Fatal("scoping verification modified the frozen workflow or removed persisted bindings")
			}
			if frozen.BindingVerification.CheckedBindingCount != 0 || len(frozen.BindingVerification.Results) != 0 {
				t.Fatalf("email run checked unrelated DOM bindings: %+v", frozen.BindingVerification)
			}
			permit, err := app.RpaDesignerTrialPermitIssue(context.Background(), preflight.PreflightID)
			if err != nil {
				t.Fatal(err)
			}
			if collector.calls != 0 {
				t.Fatalf("email preflight/permit collected unrelated page bindings %d times", collector.calls)
			}
			input.TrialPermitID = permit.PermitID
			result, err := app.RpaDesignerRun(context.Background(), input)
			if err != nil || result.Status != "success" {
				t.Fatalf("scoped email run failed: %v, %+v", err, result)
			}
		})
	}
}

func TestRpaDesignerDependencyBindingVerificationUsesReachableScope(t *testing.T) {
	for _, repair := range []bool{false, true} {
		for _, activeClick := range []bool{false, true} {
			t.Run(fmt.Sprintf("repair=%t/active=%t", repair, activeClick), func(t *testing.T) {
				collector := &rpaAuthorizationScopeCollector{}
				service := grounding.NewService(collector)
				t.Cleanup(service.Shutdown)
				nodes := []string{"email"}
				if activeClick {
					nodes = append(nodes, "click")
				}
				snapshot := authorization.RunStartSnapshot{ProfileID: "profile", TargetID: "live-target",
					Dependencies: map[string]authorization.DependencySnapshot{"workflow:child": {
						Definition: sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{
							{ID: "email", Type: "email", Config: map[string]any{"mode": "receive-code"}}, staleSignupClick("click"),
						}},
						Reachable: authorization.ReachableRiskProjection{OwnerID: "child", StartNodeID: "email", NodeIDs: nodes},
						CallPaths: []string{"root/call"},
					}},
				}
				if repair {
					snapshot.RepairCheckpointID = "repair-checkpoint"
				}
				verification, err := verifyDependencyBindings(context.Background(), service, snapshot, grounding.BindingVerification{Fresh: true})
				if repair && activeClick {
					var authErr *authorization.Error
					if !errors.As(err, &authErr) || authErr.Code != authorization.CodeBindingStale || collector.calls != 1 {
						t.Fatalf("repair resume did not check reachable child binding: %v", err)
					}
				} else if err != nil || !verification.Fresh || collector.calls != 0 {
					t.Fatalf("child DOM binding blocked the run: %v, %+v", err, verification)
				} else if activeClick && (verification.CheckedBindingCount != 1 || len(verification.Results) != 1 || verification.Results[0].Status != "deferred") {
					t.Fatalf("child binding contract was not checked: %+v", verification)
				}
			})
		}
	}
}

func TestRpaDesignerScopedRunsStillVerifyReachableBindingContracts(t *testing.T) {
	invalid := staleSignupClick("click")
	invalid.Config["selector"] = "#changed-without-updating-binding"
	definition := sharedrpa.WorkflowDefinition{SchemaVersion: 1,
		Nodes: []sharedrpa.WorkflowNode{{ID: "email", Type: "email", Config: map[string]any{"mode": "receive-code"}}, invalid},
		Edges: []sharedrpa.WorkflowEdge{{Source: "email", Target: "click"}}, Variables: map[string]string{}, Settings: map[string]string{},
	}
	definition = strictAuthorizationScopeDefinition(definition)
	encoded, _ := json.Marshal(definition)
	for _, tc := range []struct {
		mode, start string
		stale       bool
	}{
		{"single-node", "email", false}, {"single-node", "click", true}, {"from-node", "email", true}, {"workflow", "", true},
	} {
		t.Run(tc.mode+"/"+tc.start, func(t *testing.T) {
			app, _, workflowID := newRpaAuthorizationTestApp(t, string(encoded))
			collector := &rpaAuthorizationScopeCollector{}
			service := grounding.NewService(collector)
			t.Cleanup(service.Shutdown)
			app.rpaAssistant.grounding = service
			_, err := app.RpaDesignerRunPreflight(context.Background(), RpaDesignerRunInput{ProfileID: "profile", WorkflowID: workflowID, DefinitionJSON: string(encoded), RunMode: tc.mode, StartNodeID: tc.start, RunID: "scoped-binding"})
			var authErr *authorization.Error
			if tc.stale {
				if !errors.As(err, &authErr) || authErr.Code != authorization.CodeBindingStale || collector.calls != 0 {
					t.Fatalf("reachable invalid binding contract was not checked: calls=%d, error=%v", collector.calls, err)
				}
			} else if err != nil || collector.calls != 0 {
				t.Fatalf("single email checked a downstream binding: calls=%d, error=%v", collector.calls, err)
			}
		})
	}
}

package authorization

import (
	"context"
	"testing"

	"trace-browser/backend/internal/rpaassistant/grounding"
	sharedrpa "trace-browser/shared/rpa"
)

func TestRiskPolicyAllCatalogNodes(t *testing.T) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	policy := NewCatalogRiskPolicy(catalog)
	for _, catalogNode := range catalog.Nodes {
		definition := riskTestDefinition(sharedrpa.WorkflowNode{ID: "node", Type: catalogNode.Type, Config: cloneMap(catalogNode.DefaultConfig)})
		_, err := policy.Assess(context.Background(), RiskInput{
			Definition: definition, CatalogHash: sharedrpa.CatalogHash(),
			RootReachable: ReachableRiskProjection{OwnerID: "workflow", CallPath: "root", StartNodeID: "node", NodeIDs: []string{"node"}},
			Dependencies:  map[string]DependencySnapshot{}, Settings: map[string]any{},
		})
		if err != nil {
			t.Fatalf("catalog node %s: %v", catalogNode.Type, err)
		}
	}
	if len(catalog.Nodes) != 62 {
		t.Fatalf("catalog node count = %d", len(catalog.Nodes))
	}
}

func TestRiskPolicySevenAuthorizationNodesAreHigh(t *testing.T) {
	policy, err := DefaultRiskPolicy()
	if err != nil {
		t.Fatal(err)
	}
	for _, nodeType := range []string{
		"email", "cookie", "reset-browser-data", "javascript-code", "create-element", "blocks-group", "block-package",
	} {
		t.Run(nodeType, func(t *testing.T) {
			assessment := assessRiskTest(t, policy, sharedrpa.WorkflowNode{ID: "node", Type: nodeType, Config: map[string]any{}}, nil)
			if assessment.Level != RiskHigh {
				t.Fatalf("%s risk = %s; want high", nodeType, assessment.Level)
			}
		})
	}
}

func TestRiskPolicySecurityControlSemanticsRequireConfirmationForEveryOrigin(t *testing.T) {
	// Turnstile/验证码宿主点击是产品功能（用户手动放置与 AI 生成运行权利一致）：
	// 语义命中 security-control 时统一定为高风险需确认，不做无条件禁止；
	// 凭据窃取/远程脚本等真正禁止项在 patch 校验层拦截。
	policy, err := DefaultRiskPolicy()
	if err != nil {
		t.Fatal(err)
	}
	for _, origin := range []string{"interactive", "designer-plan", "rpa-task"} {
		for _, semantic := range []string{"captcha", "turnstile", "security-control"} {
			t.Run(origin+"/"+semantic, func(t *testing.T) {
				assessment := assessRiskTest(t, policy, sharedrpa.WorkflowNode{ID: "click", Type: "event-click", Config: map[string]any{"selector": "#target"}}, []grounding.BindingResult{{
					NodeID: "click", ConfigPath: "/config/selector", BindingRole: "click-target", Status: "valid", Semantic: semantic,
				}})
				if assessment.Level != RiskHigh {
					t.Fatalf("%s %s risk = %s; want high", origin, semantic, assessment.Level)
				}
				if assessment.Level == RiskProhibited {
					t.Fatalf("%s %s must not be prohibited at run time", origin, semantic)
				}
			})
		}
	}
}

func TestRiskPolicyConfigSensitive(t *testing.T) {
	policy, _ := DefaultRiskPolicy()
	assessment := assessRiskTest(t, policy, sharedrpa.WorkflowNode{ID: "close", Type: "close-tab", Config: map[string]any{"closeType": "instance"}}, nil)
	if assessment.Level != RiskHigh || assessment.Findings[0].Effect != "instance-close" {
		t.Fatalf("close instance risk = %#v", assessment)
	}
}

func TestRiskPolicyRendersEffectFieldsFromFrozenValues(t *testing.T) {
	policy, _ := DefaultRiskPolicy()
	node := sharedrpa.WorkflowNode{ID: "close", Type: "close-tab", Config: map[string]any{"closeType": "{{mode}}"}}
	assessment := assessRiskTestWithValues(t, policy, node, nil, map[string]any{"mode": "instance"})
	if assessment.Level != RiskHigh || assessment.Findings[0].Effect != "instance-close" {
		t.Fatalf("templated close instance risk = %#v", assessment)
	}
}

func TestRiskPolicyUnresolvedEffectTemplateIsHigh(t *testing.T) {
	policy, _ := DefaultRiskPolicy()
	node := sharedrpa.WorkflowNode{ID: "close", Type: "close-tab", Config: map[string]any{"closeType": "{{missingMode}}"}}
	assessment := assessRiskTestWithValues(t, policy, node, nil, map[string]any{})
	if assessment.Level != RiskHigh {
		t.Fatalf("unresolved templated close risk = %#v", assessment)
	}
}

func TestRiskPolicyMultiAction(t *testing.T) {
	policy, _ := DefaultRiskPolicy()
	node := sharedrpa.WorkflowNode{ID: "forms", Type: "forms", Config: map[string]any{"formFields": []any{map[string]any{"selector": "#name", "type": "text-field"}, map[string]any{"selector": "#submit", "type": "button"}}}}
	assessment := assessRiskTest(t, policy, node, []grounding.BindingResult{
		{NodeID: "forms", ConfigPath: "/config/formFields/0/selector", BindingRole: "form-control", Status: "valid", Semantic: "textbox"},
		{NodeID: "forms", ConfigPath: "/config/formFields/1/selector", BindingRole: "form-control", Status: "valid", Semantic: "submit"},
	})
	if len(assessment.ActionIDs) != 2 || assessment.ActionIDs[0] == assessment.ActionIDs[1] || assessment.Level != RiskHigh {
		t.Fatalf("multi-action risk = %#v", assessment)
	}
}

func TestRiskPolicyConservative(t *testing.T) {
	policy, _ := DefaultRiskPolicy()
	node := sharedrpa.WorkflowNode{ID: "click", Type: "event-click", Config: map[string]any{"selector": "#challenge"}}
	assessment := assessRiskTest(t, policy, node, []grounding.BindingResult{{NodeID: "click", ConfigPath: "/config/selector", BindingRole: "click-target", Status: "valid", Semantic: "security-control"}})
	if assessment.Level != RiskHigh {
		t.Fatalf("security-control risk = %s; want high (confirmable, not prohibited)", assessment.Level)
	}
}

func TestRiskPolicyRecursiveDependency(t *testing.T) {
	policy, _ := DefaultRiskPolicy()
	root := riskTestDefinition(sharedrpa.WorkflowNode{ID: "delay", Type: "delay", Config: map[string]any{}})
	child := riskTestDefinition(sharedrpa.WorkflowNode{ID: "notify", Type: "notification", Config: map[string]any{}})
	assessment, err := policy.Assess(context.Background(), RiskInput{
		Definition: root, CatalogHash: sharedrpa.CatalogHash(),
		RootReachable: ReachableRiskProjection{OwnerID: "root", CallPath: "root", StartNodeID: "delay", NodeIDs: []string{"delay"}},
		Dependencies: map[string]DependencySnapshot{"workflow:child": {
			Key: "workflow:child", Kind: "workflow", ID: "child", WorkflowID: "child", Definition: child,
			CallPaths: []string{"root/call"}, Reachable: ReachableRiskProjection{OwnerID: "child", StartNodeID: "notify", NodeIDs: []string{"notify"}},
		}}, Settings: map[string]any{},
	})
	if err != nil || assessment.Level != RiskHigh {
		t.Fatalf("recursive risk = %#v, %v", assessment, err)
	}
}

func TestRiskPolicyNamespacedActionIDs(t *testing.T) {
	policy, _ := DefaultRiskPolicy()
	node := sharedrpa.WorkflowNode{ID: "same", Type: "notification", Config: map[string]any{}}
	root := riskTestDefinition(node)
	assessment, err := policy.Assess(context.Background(), RiskInput{
		Definition: root, CatalogHash: sharedrpa.CatalogHash(),
		RootReachable: ReachableRiskProjection{OwnerID: "root", CallPath: "root", StartNodeID: "same", NodeIDs: []string{"same"}},
		Dependencies: map[string]DependencySnapshot{"workflow:child": {
			Key: "workflow:child", Kind: "workflow", ID: "child", WorkflowID: "child", Definition: root,
			CallPaths: []string{"root/call"}, Reachable: ReachableRiskProjection{OwnerID: "child", StartNodeID: "same", NodeIDs: []string{"same"}},
		}}, Settings: map[string]any{},
	})
	if err != nil || len(assessment.ActionIDs) != 2 || assessment.ActionIDs[0] == assessment.ActionIDs[1] {
		t.Fatalf("namespaced action IDs = %#v, %v", assessment.ActionIDs, err)
	}
}

func assessRiskTest(t *testing.T, policy RiskPolicy, node sharedrpa.WorkflowNode, bindings []grounding.BindingResult) RiskAssessment {
	return assessRiskTestWithValues(t, policy, node, bindings, nil)
}

func assessRiskTestWithValues(t *testing.T, policy RiskPolicy, node sharedrpa.WorkflowNode, bindings []grounding.BindingResult, values map[string]any) RiskAssessment {
	t.Helper()
	assessment, err := policy.Assess(context.Background(), RiskInput{
		Definition: riskTestDefinition(node), CatalogHash: sharedrpa.CatalogHash(),
		RootReachable: ReachableRiskProjection{OwnerID: "workflow", CallPath: "root", StartNodeID: node.ID, NodeIDs: []string{node.ID}},
		Dependencies:  map[string]DependencySnapshot{}, BindingVerification: grounding.BindingVerification{Fresh: true, Results: bindings}, InitialValues: values, Settings: map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	return assessment
}

func riskTestDefinition(node sharedrpa.WorkflowNode) sharedrpa.WorkflowDefinition {
	return sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{node}, Edges: []sharedrpa.WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{}}
}

func TestRiskPolicySMSMutationsAreHigh(t *testing.T) {
	policy, err := DefaultRiskPolicy()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"acquire-number", "resend-code", "finish", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			assessment := assessRiskTest(t, policy, sharedrpa.WorkflowNode{ID: "sms", Type: "sms-verification", Config: map[string]any{"mode": mode}}, nil)
			if assessment.Level != RiskHigh {
				t.Fatalf("SMS mutation risk = %s", assessment.Level)
			}
		})
	}
}

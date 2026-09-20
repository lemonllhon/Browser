package backend

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"trace-browser/backend/internal/rpaassistant/grounding"
	sharedrpa "trace-browser/shared/rpa"
)

// 回归测试：Agent 工具名映射到的节点类型必须是 Runner 注册表中真实存在的类型。
// 此前的缺陷是工具名 click/wait/scroll/navigate 直接当作节点类型去注册表查找，
// 这些类型并不存在，工具执行一律报"没有注册的 Runner"。
func TestRpaDesignerAgentToolNodeTypeMapsToRegisteredRunnerTypes(t *testing.T) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	catalogTypes := map[string]bool{}
	for _, node := range catalog.Nodes {
		catalogTypes[node.Type] = true
	}
	registry := defaultRpaDesignerRunnerRegistry()

	cases := []struct {
		tool     string
		wantType string
	}{
		{tool: "click", wantType: "event-click"},
		{tool: "wait", wantType: "delay"},
		{tool: "scroll", wantType: "element-scroll"},
		{tool: "navigate", wantType: "new-tab"},
		{tool: "forms", wantType: "forms"},
		{tool: "get-text", wantType: "get-text"},
	}
	for _, testCase := range cases {
		nodeType, config := rpaDesignerAgentToolNodeType(testCase.tool, nil)
		if nodeType != testCase.wantType {
			t.Fatalf("tool %q mapped to %q; want %q", testCase.tool, nodeType, testCase.wantType)
		}
		if !catalogTypes[nodeType] {
			t.Fatalf("tool %q mapped to node type %q which is absent from the catalog", testCase.tool, nodeType)
		}
		if _, registered := registry.lookup(nodeType); !registered {
			t.Fatalf("tool %q mapped to node type %q which has no registered Runner handler", testCase.tool, nodeType)
		}
		if len(config) == 0 {
			t.Fatalf("tool %q must produce a non-empty default config", testCase.tool)
		}
	}
}

// 参数适配检查：模型给出的参数要落到目标节点的合法字段上。
func TestRpaDesignerAgentToolNodeTypeAdaptsParams(t *testing.T) {
	_, navigateConfig := rpaDesignerAgentToolNodeType("navigate", map[string]any{"url": "https://example.com"})
	if navigateConfig["url"] != "https://example.com" || navigateConfig["updatePrevTab"] != true {
		t.Fatalf("navigate config = %+v", navigateConfig)
	}

	_, clickConfig := rpaDesignerAgentToolNodeType("click", map[string]any{"selector": "#submit"})
	if clickConfig["selector"] != "#submit" || clickConfig["waitForSelector"] != true {
		t.Fatalf("click config = %+v", clickConfig)
	}

	_, waitConfig := rpaDesignerAgentToolNodeType("wait", map[string]any{"ms": float64(2500)})
	if waitConfig["time"] != "2500" {
		t.Fatalf("wait config = %+v", waitConfig)
	}

	_, formsConfig := rpaDesignerAgentToolNodeType("forms", map[string]any{"selector": "#email", "value": "a@b.c"})
	fields, ok := formsConfig["formFields"].([]any)
	if !ok || len(fields) != 1 {
		t.Fatalf("forms config missing adapted formFields: %+v", formsConfig)
	}

	_, scrollConfig := rpaDesignerAgentToolNodeType("scroll", map[string]any{"selector": ".list"})
	if scrollConfig["scrollTarget"] != "element" || scrollConfig["selector"] != ".list" {
		t.Fatalf("scroll config = %+v", scrollConfig)
	}
}

func TestAIAgentGroundingAdmitsOnlyLatestElementReferences(t *testing.T) {
	state := newAIAgentGroundingState()
	page := grounding.UntrustedPageContext(grounding.PageContextSnapshot{Elements: []grounding.ElementRecord{{
		ElementRef: "element-1", Tag: "button", Role: "button", Name: "Continue",
		SelectorCandidates: []grounding.SelectorCandidate{{Kind: "cssSelector", Selector: "#continue", Score: 1}},
	}}})
	state.update(grounding.SnapshotSummary{URL: "https://example.test/path"}, page)
	params, err := state.groundedToolParams("click", map[string]any{"elementRef": "element-1"})
	if err != nil {
		t.Fatal(err)
	}
	if params["selector"] != "#continue" || params["findBy"] != "cssSelector" || params["elementRef"] != nil {
		t.Fatalf("grounded params = %#v", params)
	}
	if _, err := state.groundedToolParams("click", map[string]any{"selector": "#unseen", "findBy": "cssSelector"}); err == nil {
		t.Fatal("selector absent from the latest grounding snapshot was admitted")
	}
	if !state.admitsNavigation("https://example.test/next") || state.admitsNavigation("https://other.test/") {
		t.Fatal("navigation origin boundary was not enforced")
	}
	safe, err := json.Marshal(state.safeElements(page))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(safe), "#continue") || !strings.Contains(string(safe), "element-1") {
		t.Fatalf("provider element projection leaked selectors or lost refs: %s", safe)
	}
}

func TestAIAgentToolRiskGateRejectsHighRiskFormsAction(t *testing.T) {
	state := newAIAgentGroundingState()
	state.update(grounding.SnapshotSummary{URL: "https://example.test/"}, grounding.UntrustedPageContext(grounding.PageContextSnapshot{}))
	runner := &aiAgentToolRunner{
		runCtx:    &rpaDesignerRunContext{WorkflowID: "workflow", Variables: map[string]any{}, Settings: map[string]any{}},
		grounding: state,
	}
	err := runner.authorizeToolNode(context.Background(), rpaDesignerWorkflowNode{
		ID: "agent-tool", Type: "forms", Label: "Submit",
		Config: map[string]any{"formFields": []any{map[string]any{"selector": "#submit", "type": "submit"}}},
	})
	if err == nil || !strings.Contains(err.Error(), "high-risk") {
		t.Fatalf("high-risk Agent tool action was not rejected: %v", err)
	}
}

func TestAIAgentFailureRoutesAndControlAreScoped(t *testing.T) {
	edges := []rpaDesignerWorkflowEdge{
		{Target: "normal", EdgeType: "normal"},
		{Target: "failed", EdgeType: "failure"},
		{Target: "human", EdgeType: "needs-user"},
		{Target: "fallback", EdgeType: "fallback"},
	}
	if edge, ok := rpaDesignerFailureRouteEdge(edges, map[string]any{"agentRoute": "failure"}); !ok || edge.Target != "failed" {
		t.Fatalf("failure route = %#v, %v", edge, ok)
	}
	if edge, ok := rpaDesignerFailureRouteEdge(edges, map[string]any{"agentRoute": "needs-user"}); !ok || edge.Target != "human" {
		t.Fatalf("needs-user route = %#v, %v", edge, ok)
	}
	if edge, ok := rpaDesignerFailureRouteEdge(edges, map[string]any{}); !ok || edge.Target != "fallback" {
		t.Fatalf("fallback route = %#v, %v", edge, ok)
	}

	control := &rpaDesignerAgentControl{workflowID: "workflow-a"}
	rpaDesignerRegisterAgentControl("run", "node", control)
	t.Cleanup(func() { rpaDesignerUnregisterAgentControl("run", "node") })
	app := &App{}
	if _, err := app.RpaDesignerAIAgentControl(RpaDesignerAIAgentControlInput{
		RunID: "run", WorkflowID: "workflow-b", NodeID: "node", Action: "pause",
	}); err == nil || control.isPaused() {
		t.Fatalf("cross-workflow control was accepted: %v", err)
	}
	if _, err := app.RpaDesignerAIAgentControl(RpaDesignerAIAgentControlInput{
		RunID: "run", WorkflowID: "workflow-a", NodeID: "node", Action: "pause",
	}); err != nil || !control.isPaused() {
		t.Fatalf("scoped control failed: %v", err)
	}
}

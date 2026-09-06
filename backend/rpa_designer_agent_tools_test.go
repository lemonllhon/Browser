package backend

import (
	"testing"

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

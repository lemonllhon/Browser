package backend

import (
	"context"
	"reflect"
	"strings"
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

func TestRpaDesignerRunnerRegistry(t *testing.T) {
	registry := newRpaDesignerRunnerRegistry()
	handler := func(*App, context.Context, *rpaDesignerTargetSession, rpaDesignerWorkflowNode, *rpaDesignerRunContext) (map[string]interface{}, error) {
		return map[string]interface{}{"ok": true}, nil
	}
	if err := registry.register(rpaDesignerRunnerRegistration{NodeType: "delay", HandlerID: "delay", Handler: handler}); err != nil {
		t.Fatal(err)
	}
	if registration, ok := registry.lookup(" delay "); !ok || registration.HandlerID != "delay" {
		t.Fatalf("registry lookup mismatch: %+v %v", registration, ok)
	}
	if err := registry.register(rpaDesignerRunnerRegistration{NodeType: "delay", HandlerID: "delay", Handler: handler}); err == nil {
		t.Fatal("duplicate registry entry was accepted")
	}
	_, err := registry.execute(&App{}, context.Background(), &rpaDesignerTargetSession{}, rpaDesignerWorkflowNode{Type: "unknown"}, &rpaDesignerRunContext{})
	if err == nil || !strings.Contains(err.Error(), "Designer Runner 暂未实现节点类型: unknown") {
		t.Fatalf("unknown handler error changed: %v", err)
	}
}

func TestRunnerRegistryGeneral16(t *testing.T) {
	registry := newRpaDesignerRunnerRegistry()
	registerRpaDesignerGeneralHandlers(registry)
	assertRegistryMatchesCatalogGroup(t, registry, "通用", 16)
}

func TestRunnerRegistryAI1(t *testing.T) {
	registry := newRpaDesignerRunnerRegistry()
	registerRpaDesignerAIHandlers(registry)
	assertRegistryMatchesCatalogGroup(t, registry, "AI", 1)
}

func TestRunnerRegistryBrowser15(t *testing.T) {
	registry := newRpaDesignerRunnerRegistry()
	registerRpaDesignerBrowserHandlers(registry)
	assertRegistryMatchesCatalogGroup(t, registry, "浏览器", 15)
}

func TestRunnerRegistryWeb14(t *testing.T) {
	registry := newRpaDesignerRunnerRegistry()
	registerRpaDesignerWebHandlers(registry)
	assertRegistryMatchesCatalogGroup(t, registry, "Web 点击互动", 14)
}

func TestRunnerRegistryControlAndData16(t *testing.T) {
	registry := newRpaDesignerRunnerRegistry()
	registerRpaDesignerControlAndDataHandlers(registry)
	assertRegistryMatchesCatalogGroups(t, registry, []string{"控制流", "数据"}, 16)
}

func TestRunnerSharedHandlerAliases(t *testing.T) {
	aliases := [][3]string{
		{"blocks-group", "block-package", "blocksGroup"},
		{"event-click", "link", "click"},
	}
	for _, alias := range aliases {
		left, leftOK := defaultRpaDesignerRunnerRegistry().lookup(alias[0])
		right, rightOK := defaultRpaDesignerRunnerRegistry().lookup(alias[1])
		if !leftOK || !rightOK || left.ImplementationID != alias[2] || right.ImplementationID != alias[2] {
			t.Fatalf("shared handler alias mismatch: %v %+v %+v", alias, left, right)
		}
		if reflect.ValueOf(left.Handler).Pointer() != reflect.ValueOf(right.Handler).Pointer() {
			t.Fatalf("shared aliases use different handler functions: %v", alias)
		}
	}
	app := &App{}
	session := &rpaDesignerTargetSession{}
	runCtx := &rpaDesignerRunContext{Variables: map[string]interface{}{}, LastOutput: map[string]interface{}{}, Settings: map[string]interface{}{}}
	groupOutput, groupErr := defaultRpaDesignerRunnerRegistry().execute(app, context.Background(), session, rpaDesignerWorkflowNode{Type: "blocks-group", Config: map[string]any{}}, runCtx)
	packageOutput, packageErr := defaultRpaDesignerRunnerRegistry().execute(app, context.Background(), session, rpaDesignerWorkflowNode{Type: "block-package", Config: map[string]any{}}, runCtx)
	if !reflect.DeepEqual(groupOutput, packageOutput) || fmtError(groupErr) != fmtError(packageErr) {
		t.Fatalf("blocks shared dispatch differs: %+v/%v vs %+v/%v", groupOutput, groupErr, packageOutput, packageErr)
	}
	clickOutput, clickErr := defaultRpaDesignerRunnerRegistry().execute(app, context.Background(), session, rpaDesignerWorkflowNode{Type: "event-click", Config: map[string]any{}}, runCtx)
	linkOutput, linkErr := defaultRpaDesignerRunnerRegistry().execute(app, context.Background(), session, rpaDesignerWorkflowNode{Type: "link", Config: map[string]any{}}, runCtx)
	if !reflect.DeepEqual(clickOutput, linkOutput) || fmtError(clickErr) != fmtError(linkErr) {
		t.Fatalf("click shared dispatch differs: %+v/%v vs %+v/%v", clickOutput, clickErr, linkOutput, linkErr)
	}
}

func TestRpaDesignerRegistryPreprocessing(t *testing.T) {
	registry := newRpaDesignerRunnerRegistry()
	capture := func(_ *App, _ context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
		return node.Config, nil
	}
	mustRegisterRpaDesignerHandlers(registry,
		rpaDesignerRunnerRegistration{NodeType: "delay", HandlerID: "delay", Handler: capture},
		rpaDesignerRunnerRegistration{NodeType: "email", HandlerID: "email", Handler: capture},
	)
	runCtx := &rpaDesignerRunContext{Variables: map[string]interface{}{"name": "Alice"}, LastOutput: map[string]interface{}{}, Settings: map[string]interface{}{}}
	normal, err := registry.execute(&App{}, context.Background(), &rpaDesignerTargetSession{}, rpaDesignerWorkflowNode{Type: "delay", Config: map[string]any{"value": "Hello {{variables.name}}"}}, runCtx)
	if err != nil || normal["value"] != "Hello Alice" {
		t.Fatalf("normal preprocessing changed: %+v %v", normal, err)
	}
	emailInput := map[string]any{"value": "Hello {{variables.name}}", "nested": map[string]any{"enabled": true}}
	email, err := registry.execute(&App{}, context.Background(), &rpaDesignerTargetSession{}, rpaDesignerWorkflowNode{Type: "email", Config: emailInput}, runCtx)
	if err != nil || email["value"] != "Hello {{variables.name}}" {
		t.Fatalf("email preprocessing changed: %+v %v", email, err)
	}
	email["value"] = "changed"
	if emailInput["value"] != "Hello {{variables.name}}" {
		t.Fatal("email preprocessing did not preserve top-level clone behavior")
	}
}

func TestRpaDesignerRunnerCatalogConformance(t *testing.T) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(defaultRpaDesignerRunnerRegistry().entries) != 62 || len(catalog.Nodes) != 62 {
		t.Fatalf("registry/catalog size mismatch: %d/%d", len(defaultRpaDesignerRunnerRegistry().entries), len(catalog.Nodes))
	}
	for _, node := range catalog.Nodes {
		registration, ok := defaultRpaDesignerRunnerRegistry().lookup(node.Type)
		if !ok || registration.HandlerID != node.RunnerHandler || registration.Handler == nil {
			t.Fatalf("catalog runner mismatch for %q: %+v", node.Type, registration)
		}
	}
}

func TestRpaDesignerDispatchCompatibility(t *testing.T) {
	app := &App{}
	session := &rpaDesignerTargetSession{}
	runCtx := &rpaDesignerRunContext{Variables: map[string]interface{}{}, LastOutput: map[string]interface{}{}, Settings: map[string]interface{}{}}
	trigger, err := app.executeRpaDesignerNode(context.Background(), session, rpaDesignerWorkflowNode{Type: "trigger", Config: map[string]any{}}, runCtx)
	if err != nil || trigger["message"] != "手动试运行触发" {
		t.Fatalf("ordinary dispatch changed: output=%+v err=%v", trigger, err)
	}
	repeat, err := app.executeRpaDesignerNode(context.Background(), session, rpaDesignerWorkflowNode{ID: "repeat", Type: "repeat-task", Config: map[string]any{"repeatFor": 0}}, runCtx)
	if err != nil || repeat["branch"] != "false" || repeat["conditionMet"] != false {
		t.Fatalf("control-flow dispatch changed: output=%+v err=%v", repeat, err)
	}
	if registration, ok := defaultRpaDesignerRunnerRegistry().lookup("javascript-code"); !ok || registration.HandlerID != "javascriptCode" {
		t.Fatalf("prohibited-for-AI runtime handler missing: %+v", registration)
	}
	_, err = app.executeRpaDesignerNode(context.Background(), session, rpaDesignerWorkflowNode{Type: "unknown"}, runCtx)
	if err == nil || !strings.Contains(err.Error(), "Designer Runner 暂未实现节点类型: unknown") {
		t.Fatalf("unknown dispatch changed: %v", err)
	}
}

func assertRegistryMatchesCatalogGroup(t *testing.T, registry *rpaDesignerRunnerRegistry, group string, expectedCount int) {
	t.Helper()
	assertRegistryMatchesCatalogGroups(t, registry, []string{group}, expectedCount)
}

func assertRegistryMatchesCatalogGroups(t *testing.T, registry *rpaDesignerRunnerRegistry, groups []string, expectedCount int) {
	t.Helper()
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{}
	for _, node := range catalog.Nodes {
		if rpaDesignerStringSliceContains(groups, node.Group) {
			expected[node.Type] = node.RunnerHandler
		}
	}
	if len(expected) != expectedCount {
		t.Fatalf("catalog groups %v count = %d; want %d", groups, len(expected), expectedCount)
	}
	if len(registry.entries) != expectedCount {
		t.Fatalf("registry groups %v count = %d; want %d", groups, len(registry.entries), expectedCount)
	}
	for nodeType, handlerID := range expected {
		registration, ok := registry.lookup(nodeType)
		if !ok || registration.HandlerID != handlerID || registration.Handler == nil {
			t.Fatalf("registry mismatch for %q: %+v", nodeType, registration)
		}
	}
}

func rpaDesignerStringSliceContains(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func fmtError(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

package backend

import (
	"strings"
	"testing"

	"trace-browser/backend/internal/browser"
)

func TestRpaDesignerClassifyFailure(t *testing.T) {
	cases := []struct {
		nodeType string
		message  string
		want     string
	}{
		{"click", "找不到元素: #submit-button", "element-not-found"},
		{"click", "selector timeout waiting for .item", "element-not-found"},
		{"get-text", "等待元素超时 (30000ms)", "element-not-found"},
		{"forms", "operation timed out after 10s", "timeout"},
		{"navigate", "net::ERR_CONNECTION_REFUSED", "navigation"},
		{"email", "邮件接收失败：未找到验证码邮件", "email"},
		{"cookie", "unknown error", "other"},
	}
	for _, testCase := range cases {
		if got := rpaDesignerClassifyFailure(testCase.nodeType, testCase.message); got != testCase.want {
			t.Fatalf("rpaDesignerClassifyFailure(%q, %q) = %q; want %q", testCase.nodeType, testCase.message, got, testCase.want)
		}
	}
}

func TestRpaDesignerResolveTakeoverSettingsDefaultOff(t *testing.T) {
	resolved := rpaDesignerResolveTakeoverSettings(map[string]any{})
	if resolved.Enabled {
		t.Fatal("takeover must default to disabled")
	}
	if resolved.MaxSteps != rpaDesignerTakeoverDefaultMaxSteps || resolved.TimeoutMS != rpaDesignerTakeoverDefaultTimeoutMS {
		t.Fatalf("unexpected defaults: %+v", resolved)
	}
}

func TestRpaDesignerResolveTakeoverSettingsClamps(t *testing.T) {
	resolved := rpaDesignerResolveTakeoverSettings(map[string]any{
		"aiTakeoverOnFailure": true, "aiTakeoverMaxSteps": 99, "aiTakeoverTimeoutMs": 999999,
	})
	if !resolved.Enabled {
		t.Fatal("takeover should be enabled")
	}
	if resolved.MaxSteps != rpaDesignerTakeoverMaxStepsCap {
		t.Fatalf("max steps = %d; want clamped to %d", resolved.MaxSteps, rpaDesignerTakeoverMaxStepsCap)
	}
	if resolved.TimeoutMS != rpaDesignerTakeoverMaxTimeoutMS {
		t.Fatalf("timeout = %d; want clamped to %d", resolved.TimeoutMS, rpaDesignerTakeoverMaxTimeoutMS)
	}
}

func TestRpaDesignerTakeoverToolsForNode(t *testing.T) {
	if tools := rpaDesignerTakeoverToolsForNode("click"); len(tools) == 0 || tools[0] != "click" {
		t.Fatalf("click takeover tools = %v", tools)
	}
	if tools := rpaDesignerTakeoverToolsForNode("navigate"); len(tools) == 0 || tools[0] != "navigate" {
		t.Fatalf("navigate takeover tools = %v", tools)
	}
	for _, nodeType := range []string{"cookie", "javascript-code", "unknown-node"} {
		if tools := rpaDesignerTakeoverToolsForNode(nodeType); len(tools) != 0 {
			t.Fatalf("node %q must fall back to analysis, got tools %v", nodeType, tools)
		}
	}
}

func TestRpaDesignerHighRiskTakeoverTypes(t *testing.T) {
	for _, nodeType := range []string{"email", "cookie", "reset-browser-data", "javascript-code", "create-element", "blocks-group", "block-package", "ai-agent"} {
		if !rpaDesignerHighRiskTakeoverTypes[nodeType] {
			t.Fatalf("node %q must be high-risk takeover type", nodeType)
		}
	}
	for _, nodeType := range []string{"click", "forms", "navigate", "wait", "get-text"} {
		if rpaDesignerHighRiskTakeoverTypes[nodeType] {
			t.Fatalf("node %q must not be high-risk takeover type", nodeType)
		}
	}
}

func TestRpaDesignerSanitizeTakeoverConfig(t *testing.T) {
	config := map[string]any{
		"selector":     "#login",
		"findBy":       "css",
		"timeout":      5000,
		"retry":        true,
		"value":        "secret-value",
		"jsonCode":     "[{\"name\":\"x\"}]",
		"code":         "return document.cookie",
		"adminAuth":    "Basic xxx",
		"refreshToken": "token",
		"userPassword": "pw",
		"empty":        "",
		"long":         strings.Repeat("a", 300),
		"nested":       map[string]any{"hidden": true},
	}
	projected := rpaDesignerSanitizeTakeoverConfig(config)
	if projected["selector"] != "#login" || projected["findBy"] != "css" {
		t.Fatalf("safe fields missing: %+v", projected)
	}
	for _, sensitive := range []string{"value", "jsonCode", "code", "adminAuth", "refreshToken", "userPassword", "nested", "empty"} {
		if _, ok := projected[sensitive]; ok {
			t.Fatalf("sensitive/unsupported key %q must be dropped", sensitive)
		}
	}
	if text, _ := projected["long"].(string); len(text) != 200 {
		t.Fatalf("long value must be truncated to 200, got %d", len(text))
	}
}

func TestRpaDesignerBuildFailureBundleContextDirection(t *testing.T) {
	app := &App{}
	nodesByID := map[string]rpaDesignerWorkflowNode{
		"nav":    {ID: "nav", Type: "navigate", Label: "打开列表页", Config: map[string]any{"url": "https://example.com/list"}},
		"click":  {ID: "click", Type: "click", Label: "点击第一条", Config: map[string]any{"selector": "#list .item", "value": "leak"}},
		"detail": {ID: "detail", Type: "get-text", Label: "读取详情", Config: map[string]any{"selector": ".title"}},
	}
	incoming := map[string][]rpaDesignerWorkflowEdge{
		"click": {{ID: "e1", Source: "nav", Target: "click"}},
	}
	outgoing := map[string][]rpaDesignerWorkflowEdge{
		"click": {{ID: "e2", Source: "click", Target: "detail"}},
	}
	bundle := app.rpaDesignerBuildFailureBundle(nil, nil, "run-1", "wf-1", 2, nodesByID["click"], incoming, outgoing, nodesByID, "找不到元素: #list .item", nil)
	if bundle.Classification != "element-not-found" {
		t.Fatalf("classification = %q", bundle.Classification)
	}
	if len(bundle.Upstream) != 1 || bundle.Upstream[0].ID != "nav" {
		t.Fatalf("upstream = %+v; want [nav]", bundle.Upstream)
	}
	if len(bundle.Downstream) != 1 || bundle.Downstream[0].ID != "detail" {
		t.Fatalf("downstream = %+v; want [detail]", bundle.Downstream)
	}
	if bundle.FailedNode.Config["value"] == "leak" {
		t.Fatal("failed node config must be sanitized")
	}
	if bundle.Error != "找不到元素: #list .item" {
		t.Fatalf("error = %q", bundle.Error)
	}
}

func TestRpaDesignerTakeoverObjectiveBansSensitiveActions(t *testing.T) {
	bundle := &rpaDesignerFailureBundle{
		FailedNode:     rpaDesignerFailureNodeContext{ID: "n1", Type: "click", Label: "点击提交"},
		Classification: "element-not-found",
		Error:          "element not found",
		Downstream:     []rpaDesignerFailureNodeContext{{ID: "n2", Type: "get-text", Label: "读取结果"}},
	}
	objective := rpaDesignerTakeoverObjective(bundle)
	if !strings.Contains(objective, "点击提交") || !strings.Contains(objective, "读取结果") {
		t.Fatalf("objective missing node names: %s", objective)
	}
	if !strings.Contains(objective, "不要尝试登录") {
		t.Fatalf("objective must ban sensitive actions: %s", objective)
	}
}

func TestRpaDesignerTakeoverAnalysisPromptContainsContext(t *testing.T) {
	bundle := &rpaDesignerFailureBundle{
		WorkflowID: "wf-1", Classification: "element-not-found", Error: "element not found",
		FailedNode: rpaDesignerFailureNodeContext{ID: "n1", Type: "click"},
	}
	prompt := rpaDesignerTakeoverAnalysisPrompt(bundle)
	for _, needle := range []string{"element-not-found", "element not found", "rootCauseHypothesis", "suggestedFix", "验证码"} {
		if !strings.Contains(prompt, needle) {
			t.Fatalf("prompt missing %q", needle)
		}
	}
}

func TestRpaDesignerApplyRunSettingsOverride(t *testing.T) {
	settings := map[string]any{"aiTakeoverOnFailure": false, "runnerTimeoutMs": 600000}
	override := `{"aiTakeoverOnFailure":true,"runnerTimeoutMs":999999}`
	rpaDesignerApplyRunSettingsOverride(settings, override)
	if !boolFromAny(settings["aiTakeoverOnFailure"]) {
		t.Fatal("whitelisted override key must apply")
	}
	if intFromAnyWithDefault(settings["runnerTimeoutMs"], 0) != 600000 {
		t.Fatalf("non-whitelisted key must not apply: %+v", settings)
	}
}

func TestRpaDesignerTakeoverOverrideJSONFromMap(t *testing.T) {
	source := map[string]any{"aiTakeoverOnFailure": true, "profileId": "p1", "url": "https://x"}
	extracted := rpaDesignerTakeoverOverrideJSONFromMap(source)
	if extracted == "" || !strings.Contains(extracted, "aiTakeoverOnFailure") || strings.Contains(extracted, "profileId") {
		t.Fatalf("extracted = %q", extracted)
	}
	if rpaDesignerTakeoverOverrideJSONFromMap(map[string]any{"profileId": "p1"}) != "" {
		t.Fatal("no allowed keys must yield empty override")
	}
}

// stub ProfileDAO：仅记录 Upsert，供指纹重置测试使用。
type recordingProfileDAO struct {
	upserts []string
}

func (d *recordingProfileDAO) List() ([]*browser.Profile, error)        { return nil, nil }
func (d *recordingProfileDAO) GetById(string) (*browser.Profile, error) { return nil, nil }
func (d *recordingProfileDAO) Upsert(profile *browser.Profile) error {
	if profile != nil {
		d.upserts = append(d.upserts, profile.ProfileId)
	}
	return nil
}
func (d *recordingProfileDAO) Delete(string) error { return nil }

// 入口重置节点预检：清空用户数据 + 重置指纹（新 seed、同意图、内存与 DAO 同步）。
func TestRotateStoppedProfileFingerprintSeed(t *testing.T) {
	oldSeed, err := browser.NewFingerprintRootSeed()
	if err != nil {
		t.Fatal(err)
	}
	intent := browser.NormalizeFingerprintIntent(browser.FingerprintIntent{RequestedPlatform: "windows", RequestedProfileMode: "auto"})
	profile := &browser.Profile{
		ProfileId:           "profile-rotate-1",
		ProfileName:         "轮换测试",
		FingerprintRootSeed: oldSeed,
		FingerprintIntent:   intent.Projection(oldSeed),
	}
	dao := &recordingProfileDAO{}
	app := &App{browserMgr: &browser.Manager{
		Profiles:   map[string]*browser.Profile{profile.ProfileId: profile},
		ProfileDAO: dao,
	}}

	if err := app.rotateStoppedProfileFingerprintSeed(profile.ProfileId); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if profile.FingerprintRootSeed == oldSeed {
		t.Fatal("root seed must change after rotation")
	}
	if profile.FingerprintIntent.SeedDigest == "" || profile.FingerprintIntent.SeedDigest == intent.Projection(oldSeed).SeedDigest {
		t.Fatal("seed digest must reflect the new seed")
	}
	if len(dao.upserts) != 1 || dao.upserts[0] != profile.ProfileId {
		t.Fatalf("dao upserts = %v", dao.upserts)
	}
	if len(profile.FingerprintLegacySnapshot) != 0 {
		t.Fatalf("legacy snapshot must be cleared: %v", profile.FingerprintLegacySnapshot)
	}

	// 运行中的实例禁止重置。
	profile.Running = true
	if err := app.rotateStoppedProfileFingerprintSeed(profile.ProfileId); err == nil {
		t.Fatal("rotating a running profile must be rejected")
	}
}

// rpaDesignerReachableFromStart：BFS 判断入口重置节点是否从起始节点可达。
func TestRpaDesignerReachableFromStart(t *testing.T) {
	nodesByID := map[string]rpaDesignerWorkflowNode{
		"trigger": {ID: "trigger", Type: "trigger"},
		"reset":   {ID: "reset", Type: "reset-browser-data"},
		"email":   {ID: "email", Type: "email"},
	}
	outgoing := map[string][]rpaDesignerWorkflowEdge{
		"trigger": {{ID: "e1", Source: "trigger", Target: "reset"}, {ID: "e2", Source: "trigger", Target: "email"}},
		"reset":   {{ID: "e3", Source: "reset", Target: "email"}},
	}
	definition := rpaDesignerWorkflowDefinition{
		Nodes: []rpaDesignerWorkflowNode{nodesByID["trigger"], nodesByID["reset"], nodesByID["email"]},
		Edges: append(append([]rpaDesignerWorkflowEdge{}, outgoing["trigger"]...), outgoing["reset"]...),
	}
	if !rpaDesignerReachableFromStart(definition, nodesByID, outgoing, "trigger", "reset") {
		t.Fatal("reset must be reachable from trigger")
	}
	if !rpaDesignerReachableFromStart(definition, nodesByID, outgoing, "reset", "reset") {
		t.Fatal("start node equals target: reachable")
	}
	if rpaDesignerReachableFromStart(definition, nodesByID, outgoing, "email", "reset") {
		t.Fatal("reset must not be reachable from email (downstream)")
	}
}

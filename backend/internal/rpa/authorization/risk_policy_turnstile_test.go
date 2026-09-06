package authorization

import (
	"testing"

	"trace-browser/backend/internal/rpaassistant/grounding"
	sharedrpa "trace-browser/shared/rpa"
)

// 用户真实工作流「节点注册」导出片段：两个通过元素选择器手动放置的
// Cloudflare Turnstile 宿主点击节点（官方 coordinate-click 捕获模式）。
// 这些节点必须可以运行：风险评估最多到 high（触发运行前确认），不得 prohibited。
func TestRiskPolicyUserPlacedTurnstileHostClickRunsAfterConfirmation(t *testing.T) {
	policy, err := DefaultRiskPolicy()
	if err != nil {
		t.Fatal(err)
	}
	turnstileSelector := `div:has(> input[name="cf-turnstile-response"])`
	for _, nodeID := range []string{"turnstile-register", "turnstile-login"} {
		assessment := assessRiskTest(t, policy, sharedrpa.WorkflowNode{
			ID: nodeID, Type: "event-click",
			Config: map[string]any{
				"selector":  turnstileSelector,
				"findBy":    "cssSelector",
				"clickMode": "single",
				"selectorAction": map[string]any{
					"targetKind": "cloudflare-turnstile-host", "actionHint": "coordinate-click",
				},
			},
		}, []grounding.BindingResult{{
			NodeID: nodeID, ConfigPath: "/config/selector", BindingRole: "click-target", Status: "valid", Semantic: "security-control",
		}})
		if assessment.Level == RiskProhibited {
			t.Fatalf("%s: user-placed turnstile host click must not be prohibited: %#v", nodeID, assessment.Findings)
		}
		if assessment.Level != RiskHigh {
			t.Fatalf("%s: turnstile host click should be high (confirmable), got %s", nodeID, assessment.Level)
		}
	}
}

// selectorSemantic 的字符串分类保持不变（含 turnstile 的选择器仍标记 security-control 语义），
// 但语义只影响风险等级，不再导致无条件禁止。
func TestRiskPolicySelectorSemanticStillClassifiesSecurityControls(t *testing.T) {
	if semantic := selectorSemantic(map[string]any{"selector": `div:has(> input[name="cf-turnstile-response"])`}); semantic != "security-control" {
		t.Fatalf("turnstile selector semantic = %q; want security-control", semantic)
	}
	if semantic := selectorSemantic(map[string]any{"selector": "#submit"}); semantic != "submit" {
		t.Fatalf("submit selector semantic = %q", semantic)
	}
	if semantic := selectorSemantic(map[string]any{"selector": "#buy-now"}); semantic != "purchase" {
		t.Fatalf("purchase selector semantic = %q", semantic)
	}
}

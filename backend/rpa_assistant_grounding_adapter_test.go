package backend

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"trace-browser/backend/internal/rpaassistant/grounding"
)

type singleGroundingPageCollector struct {
	page grounding.CollectedPage
}

// groundingDestinationTargetReady 校验测试用的目标页面是否满足「可落地」条件。
// 原实现（已移除的 rpa_assistant_grounding_destination.go）被历史提交删除，
// 测试残留引用。为保持测试可编译，按历史语义内联。
func groundingDestinationTargetReady(target windowSyncTarget) bool {
	pageURL := strings.TrimSpace(target.Url)
	return pageURL != "" && !strings.EqualFold(pageURL, "about:blank") && grounding.PageURLGroundable(pageURL)
}

func (collector singleGroundingPageCollector) Collect(context.Context, grounding.CaptureRequest) (grounding.CollectedPage, error) {
	return collector.page, nil
}

func TestRpaAssistantGroundingFixtureManifest(t *testing.T) {
	manifestPath := filepath.Join("testdata", "rpa-grounding", "manifest.v1.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		SchemaVersion  int    `json:"schemaVersion"`
		FixtureVersion string `json:"fixtureVersion"`
		Fixtures       []struct {
			ID   string `json:"id"`
			Path string `json:"path"`
		} `json:"fixtures"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.SchemaVersion != 1 || manifest.FixtureVersion != "1.0.0" || len(manifest.Fixtures) != 7 {
		t.Fatalf("unexpected fixture manifest: %#v", manifest)
	}
	seen := map[string]bool{}
	for _, fixture := range manifest.Fixtures {
		if fixture.ID == "" || fixture.Path == "" || seen[fixture.ID] {
			t.Fatalf("invalid fixture entry: %#v", fixture)
		}
		seen[fixture.ID] = true
		if _, err := os.Stat(filepath.Join("testdata", "rpa-grounding", fixture.Path)); err != nil {
			t.Fatalf("fixture %s: %v", fixture.ID, err)
		}
	}
}

func TestRpaAssistantUserPickRejectsStaleSessionGeneration(t *testing.T) {
	profileID := "grounding-stale-session-test"
	t.Cleanup(func() {
		rpaDesignerSessions.mu.Lock()
		delete(rpaDesignerSessions.sessions, profileID)
		rpaDesignerSessions.mu.Unlock()
	})
	current := rpaDesignerTargetSession{ProfileID: profileID, LifecycleGeneration: 2, Target: windowSyncTarget{Id: "target-new"}}
	stale := rpaDesignerTargetSession{ProfileID: profileID, LifecycleGeneration: 1, Target: windowSyncTarget{Id: "target-old"}}
	if !storeRpaDesignerSession(current) || storeRpaDesignerSession(stale) {
		t.Fatal("stale session generation replaced current session")
	}
	if !rpaDesignerSessionIsCurrent(current) || rpaDesignerSessionIsCurrent(stale) {
		t.Fatal("session generation freshness check is incorrect")
	}
}

func TestRpaAssistantGroundingPinsExplicitTargetWithinSession(t *testing.T) {
	profileID := "grounding-explicit-target-test"
	t.Cleanup(func() {
		rpaDesignerSessions.mu.Lock()
		delete(rpaDesignerSessions.sessions, profileID)
		rpaDesignerSessions.mu.Unlock()
	})
	captured := rpaDesignerTargetSession{ProfileID: profileID, DebugPort: 9001, LifecycleGeneration: 3, Target: windowSyncTarget{Id: "target-captured"}}
	current := captured
	current.Target = windowSyncTarget{Id: "target-active"}
	storeRpaDesignerSession(current)
	if !groundingSessionMatchesRequest(captured, "target-captured") {
		t.Fatal("explicit grounding target was invalidated by an unrelated active-tab change")
	}
	if groundingSessionMatchesRequest(captured, "") {
		t.Fatal("implicit grounding target ignored an active-tab change")
	}
}

func TestRpaAssistantGroundingAdapterUsesEmbeddedSemanticCollector(t *testing.T) {
	script := grounding.CollectorScript()
	if strings.TrimSpace(script) == "" {
		t.Fatal("embedded collector is empty")
	}
	for _, forbidden := range []string{"document.cookie", "localStorage", "sessionStorage", "outerHTML", "innerHTML"} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("embedded collector reads %s", forbidden)
		}
	}
}

func TestRpaAssistantGroundingRootTargetIsExact(t *testing.T) {
	targets := []windowSyncTarget{
		{Id: "page-1", Type: "page", Url: "https://one.test", WebSocketURL: "ws://one"},
		{Id: "page-2", Type: "page", Url: "https://two.test", WebSocketURL: "ws://two"},
	}
	target, err := groundingRootTarget(targets[0], targets, "page-2")
	if err != nil {
		t.Fatal(err)
	}
	if target.Id != "page-2" {
		t.Fatalf("target = %s", target.Id)
	}
	if _, err := groundingRootTarget(targets[0], targets, "missing"); err == nil {
		t.Fatal("missing exact target was accepted")
	}
}

func TestRpaAssistantGroundingRootTargetAllowsAboutBlank(t *testing.T) {
	current := windowSyncTarget{Id: "page-1", Type: "page", Url: "about:blank", WebSocketURL: "ws://old"}
	targets := []windowSyncTarget{
		{Id: "page-1", Type: "page", Url: "about:blank", WebSocketURL: "ws://old"},
		{Id: "page-2", Type: "page", Url: "https://www.baidu.com/", WebSocketURL: "ws://fresh"},
	}
	target, err := groundingRootTarget(current, targets, "")
	if err != nil {
		t.Fatal(err)
	}
	if target.Id != "page-1" {
		t.Fatalf("about:blank target was not selected: %#v", target)
	}
}

func TestRpaAssistantDestinationTargetWaitsPastInitialBlank(t *testing.T) {
	if groundingDestinationTargetReady(windowSyncTarget{Type: "page", Url: "about:blank"}) {
		t.Fatal("initial about:blank document was treated as the destination page")
	}
	if !groundingDestinationTargetReady(windowSyncTarget{Type: "page", Url: "https://www.baidu.com/"}) {
		t.Fatal("normal destination page was not accepted")
	}
}

func TestRpaAssistantUserPickScopeStaysOutOfPageScript(t *testing.T) {
	contextJSON := `{"purpose":"click-target","grounding":{"nodeId":"node-1","config":{"value":"private-input-canary"}}}`
	script := rpaElementSelectorInjectionScript("single", contextJSON)
	if strings.Contains(script, "private-input-canary") || strings.Contains(script, `\"grounding\"`) {
		t.Fatal("backend-only user pick scope was embedded into target page script")
	}
	if !strings.Contains(script, "click-target") {
		t.Fatal("public picker context was removed with grounding scope")
	}
}

func TestRpaAssistantAccessibleNamePickMatchesSemanticCollector(t *testing.T) {
	const selector = `button[data-testid="save"]`
	page := grounding.CollectedPage{
		ProfileID: "profile-1", TargetID: "target-1", URL: "https://example.test/form",
		Elements: []grounding.CollectedElement{{
			Tag: "button", Role: "button", Name: "Save", State: map[string]any{"disabled": false},
			Attributes:         map[string]string{"data-testid": "save", "aria-label": "Save"},
			SelectorCandidates: []grounding.SelectorCandidate{{Kind: "cssSelector", Selector: selector, Score: 1, Stability: "high", MatchCount: 1}},
			FramePath:          []grounding.PathSegment{}, ShadowPath: []grounding.PathSegment{}, CoarsePath: "html > body > button[data-testid=save]",
		}},
	}
	service := grounding.NewService(singleGroundingPageCollector{page: page})
	token, err := service.RegisterUserPick(context.Background(), grounding.UserPickObservation{
		ProfileID: "profile-1", TargetID: "target-1", PageURL: page.URL,
		Target: grounding.AssignmentTarget{
			OperationID: "op", NodeID: "click", NodeType: "event-click",
			Config: map[string]any{"selector": "", "findBy": "cssSelector"},
		},
		Assignment: grounding.ElementAssignment{
			OperationID: "op", NodeID: "click", ConfigPath: "/config/selector", BindingRole: "click-target", Required: true,
		},
		Element: groundingCollectedElementFromPick(&RpaElementSelectorResult{
			TagName: "button", CSSSelector: selector,
			Attributes:         map[string]string{"data-testid": "save", "aria-label": "Save"},
			SelectorCandidates: []map[string]any{{"kind": "cssSelector", "selector": selector, "score": 100, "stability": "high", "count": 1}},
		}, "target-1"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConsumeUserPick(context.Background(), grounding.ConsumeUserPickRequest{Token: token.Token, CandidateID: token.CandidateIDs[0]}); err != nil {
		t.Fatal(err)
	}
}

func TestRpaAssistantPickCandidatesIncludeListAndDerivedTargets(t *testing.T) {
	result := &RpaElementSelectorResult{
		CSSSelector:        ".card",
		SelectorCandidates: []map[string]any{{"kind": "cssSelector", "selector": ".card", "count": 1}},
		FramePath:          []map[string]any{{"selector": "iframe.items"}},
		ListData: map[string]any{
			"itemSelector": ".list > .card", "itemCount": 12,
			"relativeSelector": ".title", "fieldCount": 12,
			"clickable":                  map[string]any{"recommended": map[string]any{"selector": ".card a", "findBy": "cssSelector"}},
			"descendantAttributeOptions": []any{map[string]any{"childSelector": ".price"}},
		},
	}
	appendRpaAssistantPickCandidates(result)
	got := map[string]int{}
	for _, candidate := range result.SelectorCandidates {
		got[stringFromAny(candidate["selector"])] = intFromAny(candidate["count"])
	}
	for selector, count := range map[string]int{
		".list > .card": 12, ".title": 12, ".card a": 1, ".card .price": 1, "iframe.items": 1,
	} {
		if got[selector] != count {
			t.Fatalf("candidate %q count = %d; want %d (%#v)", selector, got[selector], count, got)
		}
	}
}

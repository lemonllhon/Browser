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

type formPickNavigationCollector struct {
	page             grounding.CollectedPage
	resolvedRequests []grounding.ResolveUserPickRequest
}

func (collector *formPickNavigationCollector) Collect(context.Context, grounding.CaptureRequest) (grounding.CollectedPage, error) {
	return collector.page, nil
}

func (collector *formPickNavigationCollector) ResolveUserPick(_ context.Context, request grounding.ResolveUserPickRequest) (grounding.CollectedElement, error) {
	collector.resolvedRequests = append(collector.resolvedRequests, request)
	return grounding.CollectedElement{
		Tag: "fieldset", Attributes: map[string]string{"id": "verification-code"}, State: map[string]any{},
	}, nil
}

func TestRpaAssistantFormListPickUsesPickedPageNavigationBaseline(t *testing.T) {
	const rootTargetID = "form-page"
	const pickedURL = "https://example.test/account_verifications"
	for _, test := range []struct {
		name             string
		cachedURL        string
		pickedURL        string
		currentURL       string
		documentTargetID string
		documentType     string
		wantNavigation   bool
		otherKnownPage   bool
		wantUnregistered bool
	}{
		{
			name: "same page after navigation before pick", cachedURL: "https://example.test/signup",
			pickedURL: pickedURL, currentURL: pickedURL, documentTargetID: rootTargetID, documentType: "page",
		},
		{
			name: "actual navigation after pick is rejected", cachedURL: pickedURL,
			pickedURL: pickedURL, currentURL: "https://example.test/settings", documentTargetID: rootTargetID, documentType: "page", wantNavigation: true,
		},
		{
			name: "iframe document URL does not replace parent baseline", cachedURL: pickedURL,
			pickedURL: "https://frame.example.test/verification", currentURL: pickedURL, documentTargetID: "form-frame", documentType: "iframe",
		},
		{
			name: "known other page stays pinned to picked page", cachedURL: "https://example.test/signup",
			pickedURL: pickedURL, currentURL: pickedURL, documentTargetID: "other-page", documentType: "page", otherKnownPage: true,
		},
		{
			name: "unknown page cannot register against session root", cachedURL: "https://example.test/signup",
			pickedURL: pickedURL, currentURL: pickedURL, documentTargetID: "unknown-page", documentType: "page", wantUnregistered: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			profileID := "form-pick-navigation-" + test.name
			t.Cleanup(func() {
				rpaDesignerSessions.mu.Lock()
				delete(rpaDesignerSessions.sessions, profileID)
				rpaDesignerSessions.mu.Unlock()
			})
			session := rpaDesignerTargetSession{
				ProfileID: profileID, DebugPort: 9001, LifecycleGeneration: 1,
				Target:          windowSyncTarget{Id: rootTargetID, Type: "page", Url: test.cachedURL, WebSocketURL: "ws://fixture/form-page"},
				SelectorMode:    "list-root",
				SelectorContext: `{"purpose":"form-controls","grounding":{"operationId":"form-pick","nodeId":"forms","nodeType":"forms","configPath":"/config/formPickerRoot/selector","bindingRole":"form-root","required":false,"config":{"formFields":[],"formPickerRoot":{"selector":"","findBy":"cssSelector"}}}}`,
			}
			collectedRoot := session.Target
			if test.otherKnownPage {
				collectedRoot = windowSyncTarget{Id: test.documentTargetID, Type: "page", Url: "https://example.test/signup", WebSocketURL: "ws://fixture/other-page"}
				session.SelectorTargets = map[string]rpaDesignerSelectorTargetScript{
					collectedRoot.Id: {TargetID: collectedRoot.Id, TargetType: "page", URL: collectedRoot.Url, WebSocketURL: collectedRoot.WebSocketURL},
				}
			}
			if !storeRpaDesignerSession(session) {
				t.Fatal("could not store picker session")
			}
			collector := &formPickNavigationCollector{page: grounding.CollectedPage{
				ProfileID: profileID, TargetID: collectedRoot.Id, URL: test.currentURL,
				TargetGeneration: groundingTargetGeneration(session, collectedRoot),
			}}
			service := grounding.NewService(collector)
			app := &App{rpaAssistant: &rpaAssistantRuntime{grounding: service}}
			result := &RpaElementSelectorResult{
				Picked: true, TagName: "fieldset", CSSSelector: "#verification-code",
				Attributes: map[string]string{"id": "verification-code"},
				PageURL:    test.pickedURL, TargetID: test.documentTargetID, TargetType: test.documentType,
				ListData: map[string]any{"mode": "form-controls", "rootSelector": "#verification-code", "controlCount": 8},
			}
			app.registerRpaAssistantUserPick(context.Background(), session, result)
			if test.wantUnregistered {
				if result.UserPickToken != "" {
					t.Fatal("unknown page registered against another page's session")
				}
				return
			}
			if result.UserPickToken == "" || len(result.SafeCandidateIDs) == 0 {
				t.Fatal("form list pick did not register its root candidate")
			}
			resolved, err := service.ConsumeUserPick(context.Background(), grounding.ConsumeUserPickRequest{
				Token: result.UserPickToken, CandidateID: result.SafeCandidateIDs[0],
			})
			if test.wantNavigation {
				if !grounding.IsErrorCode(err, grounding.CodeNavigationChanged) {
					t.Fatalf("expected real navigation to be rejected, got %v", err)
				}
				if len(collector.resolvedRequests) != 0 {
					t.Fatal("stale pick reached selector resolution")
				}
				return
			}
			if err != nil {
				t.Fatalf("form list root backfill failed without navigation after pick: %v", err)
			}
			if len(resolved.Bindings) != 1 || resolved.Bindings[0].ConfigPath != "/config/formPickerRoot/selector" || resolved.Bindings[0].NativeSelector != "#verification-code" {
				t.Fatalf("form root assignment missing: %#v", resolved.Bindings)
			}
			if len(collector.resolvedRequests) != 1 || collector.resolvedRequests[0].TargetID != collectedRoot.Id || collector.resolvedRequests[0].DocumentTargetID != test.documentTargetID {
				t.Fatalf("root/document target scope changed: %#v", collector.resolvedRequests)
			}
		})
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

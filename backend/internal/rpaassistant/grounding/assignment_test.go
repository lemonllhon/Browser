package grounding

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

type coordinateResolverCollector struct {
	*queuedCollector
}

func (collector *coordinateResolverCollector) ResolveHostCoordinate(_ context.Context, req ResolveHostCoordinateRequest) (CollectedElement, error) {
	return CollectedElement{
		Tag: "div", Role: "button", Name: "Verification", Attributes: map[string]string{"data-testid": "challenge-host"},
		State: map[string]any{}, CoarsePath: req.Strategy.HostSelector,
	}, nil
}

type userPickResolverCollector struct {
	*queuedCollector
	resolved CollectedElement
}

func (collector *userPickResolverCollector) ResolveUserPick(_ context.Context, req ResolveUserPickRequest) (CollectedElement, error) {
	resolved := collector.resolved
	resolved.CoarsePath = req.Candidate.Selector
	return resolved, nil
}

func TestResolveAssignmentsAtomicNativeAndBinding(t *testing.T) {
	page := samplePage("Buy private.user@example.test", "[data-testid='buy-button']")
	collector := &queuedCollector{pages: []CollectedPage{page, page}}
	service := newTestService(t, collector)
	summary, err := service.Capture(context.Background(), CaptureRequest{ProfileID: "profile-1", TargetID: "target-1"})
	if err != nil {
		t.Fatal(err)
	}
	contextValue, err := service.ContextForProvider(context.Background(), summary.SnapshotID, ContextRequest{})
	if err != nil {
		t.Fatal(err)
	}
	ref := contextValue.Elements[0].ElementRef
	inputConfig := map[string]any{"selector": ".legacy", "findBy": "cssSelector", "selectorBindings": map[string]any{"/config/legacy": map[string]any{"keep": true}}}
	resolved, err := service.ResolveAssignments(context.Background(), ResolveAssignmentsRequest{
		SnapshotID:  summary.SnapshotID,
		Targets:     []AssignmentTarget{{OperationID: "op-1", ClientRef: "click", NodeType: "event-click", Config: inputConfig}},
		Assignments: []ElementAssignment{{OperationID: "op-1", ClientRef: "click", ConfigPath: "/config/selector", BindingRole: "click-target", ElementRef: ref, Required: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	config := resolved.Targets[0].Config
	if config["selector"] != "[data-testid='buy-button']" || config["findBy"] != "cssSelector" {
		t.Fatalf("native selector not resolved: %#v", config)
	}
	bindings, ok := config["selectorBindings"].(map[string]any)
	if !ok || bindings["/config/selector"] == nil || bindings["/config/legacy"] == nil {
		t.Fatalf("selector bindings were not merged by native path: %#v", config["selectorBindings"])
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{ref, summary.SnapshotID, "private.user@example.test", "boundingRect", "elementRef"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("persisted config leaked %q: %s", forbidden, encoded)
		}
	}
	if inputConfig["selector"] != ".legacy" {
		t.Fatal("input config was mutated")
	}
}

func TestResolveAssignmentsNoPartialMutation(t *testing.T) {
	page := samplePage("Buy", "[data-testid='buy-button']")
	service := newTestService(t, &queuedCollector{pages: []CollectedPage{page, page}})
	summary, err := service.Capture(context.Background(), CaptureRequest{ProfileID: "profile-1", TargetID: "target-1"})
	if err != nil {
		t.Fatal(err)
	}
	contextValue, err := service.ContextForProvider(context.Background(), summary.SnapshotID, ContextRequest{})
	if err != nil {
		t.Fatal(err)
	}
	input := map[string]any{"selector": ".legacy", "findBy": "cssSelector"}
	_, err = service.ResolveAssignments(context.Background(), ResolveAssignmentsRequest{
		SnapshotID: summary.SnapshotID,
		Targets:    []AssignmentTarget{{OperationID: "op", NodeID: "node", NodeType: "event-click", Config: input}},
		Assignments: []ElementAssignment{
			{OperationID: "op", NodeID: "node", ConfigPath: "/config/selector", BindingRole: "click-target", ElementRef: contextValue.Elements[0].ElementRef, Required: true},
			{OperationID: "op", NodeID: "node", ConfigPath: "/config/custom", BindingRole: "click-target", ElementRef: contextValue.Elements[0].ElementRef},
		},
	})
	if !IsErrorCode(err, CodeCatalogMismatch) {
		t.Fatalf("invalid path error = %v", err)
	}
	if input["selector"] != ".legacy" || len(input) != 2 {
		t.Fatalf("failed assignment mutated input: %#v", input)
	}
}

func TestResolveAssignmentsNestedMultipleSelectors(t *testing.T) {
	page := samplePage("Primary", "[data-testid='primary']")
	page.Elements[0].Attributes = map[string]string{"data-testid": "primary"}
	page.Elements[0].CoarsePath = "main > button:nth-of-type(1)"
	page.Elements = append(page.Elements, CollectedElement{
		Tag: "button", Role: "button", Name: "Secondary",
		State: map[string]any{}, Attributes: map[string]string{"data-testid": "secondary"},
		SelectorCandidates: []SelectorCandidate{{Kind: "cssSelector", Selector: "[data-testid='secondary']", Score: 1, Stability: "high", MatchCount: 1}},
		FramePath:          []PathSegment{}, ShadowPath: []PathSegment{}, CoarsePath: "main > button:nth-of-type(2)",
		SelectorAction: map[string]any{"actionHint": "click"},
	})
	service := newTestService(t, &queuedCollector{pages: []CollectedPage{page, page}})
	summary, err := service.Capture(context.Background(), CaptureRequest{ProfileID: "profile-1", TargetID: "target-1"})
	if err != nil {
		t.Fatal(err)
	}
	contextValue, err := service.ContextForProvider(context.Background(), summary.SnapshotID, ContextRequest{})
	if err != nil {
		t.Fatal(err)
	}
	refs := map[string]string{}
	for _, element := range contextValue.Elements {
		refs[element.Name] = element.ElementRef
	}
	resolved, err := service.ResolveAssignments(context.Background(), ResolveAssignmentsRequest{
		SnapshotID: summary.SnapshotID,
		Targets: []AssignmentTarget{{
			OperationID: "op", ClientRef: "click", NodeType: "event-click",
			Config: map[string]any{
				"selector": "", "findBy": "cssSelector",
				"multiClicks": []any{map[string]any{"selector": "", "findBy": "cssSelector"}},
			},
		}},
		Assignments: []ElementAssignment{
			{OperationID: "op", ClientRef: "click", ConfigPath: "/config/selector", BindingRole: "click-target", ElementRef: refs["Primary"], Required: true},
			{OperationID: "op", ClientRef: "click", ConfigPath: "/config/multiClicks/0/selector", BindingRole: "ordered-click-target", ElementRef: refs["Secondary"]},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	config := resolved.Targets[0].Config
	steps, _ := config["multiClicks"].([]any)
	step, _ := steps[0].(map[string]any)
	if config["selector"] != "[data-testid='primary']" || step["selector"] != "[data-testid='secondary']" {
		t.Fatalf("nested native selectors = %#v", config)
	}
	bindings, _ := config["selectorBindings"].(map[string]any)
	if len(bindings) != 2 || bindings["/config/multiClicks/0/selector"] == nil {
		t.Fatalf("nested bindings = %#v", bindings)
	}
}

func TestSelectorBindingPersistenceUsesNativePathKey(t *testing.T) {
	binding := SelectorBinding{
		SchemaVersion: 1, Source: "ai-element-ref", PagePattern: "https://example.test/{dynamic}",
		Selected:  SelectorCandidate{Kind: "cssSelector", Selector: "#buy", Score: 1, Stability: "high"},
		Fallbacks: []SelectorCandidate{}, FramePath: []PathSegment{}, ShadowPath: []PathSegment{},
		MatchingVersion: 1, Fingerprint: SelectorFingerprint{
			Tag: "button", Role: "button", NameHash: strings.Repeat("a", 64),
			StableAttributesHash: strings.Repeat("b", 64), CoarsePathHash: strings.Repeat("c", 64),
		},
	}
	config := map[string]any{}
	if err := setBindingAtPath(config, "/config/selectorBindings", "/config/formFields/0/selector", binding); err != nil {
		t.Fatal(err)
	}
	bindings, _ := config["selectorBindings"].(map[string]any)
	if len(bindings) != 1 || bindings["/config/formFields/0/selector"] == nil {
		t.Fatalf("binding key mismatch: %#v", bindings)
	}
}

func TestUserPickTokenIsIdempotentForSameCandidate(t *testing.T) {
	page := samplePage("Buy", "[data-testid='buy-button']")
	service := newTestService(t, &queuedCollector{pages: []CollectedPage{page, page}})
	token, err := service.RegisterUserPick(context.Background(), UserPickObservation{
		ProfileID: "profile-1", TargetID: "target-1", PageURL: page.URL,
		Target: AssignmentTarget{
			OperationID: "op", NodeID: "click", NodeType: "event-click",
			Config: map[string]any{"selector": ".legacy", "findBy": "cssSelector"},
		},
		Assignment: ElementAssignment{
			OperationID: "op", NodeID: "click", ConfigPath: "/config/selector",
			BindingRole: "click-target", Required: true,
		},
		Element: page.Elements[0],
	})
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := service.ConsumeUserPick(context.Background(), ConsumeUserPickRequest{Token: token.Token})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Bindings[0].Binding.Source != "user-pick" {
		t.Fatalf("binding source = %q", resolved.Bindings[0].Binding.Source)
	}
	if _, err := service.ConsumeUserPick(context.Background(), ConsumeUserPickRequest{Token: token.Token}); err != nil {
		t.Fatalf("idempotent retry = %v", err)
	}
}

func TestFailedUserPickCanRetrySameToken(t *testing.T) {
	page := samplePage("Buy", "[data-testid='buy-button']")
	service := newTestService(t, &queuedCollector{pages: []CollectedPage{page}})
	token, err := service.RegisterUserPick(context.Background(), UserPickObservation{
		ProfileID: "profile-1", TargetID: "target-1", PageURL: page.URL,
		Target:     AssignmentTarget{OperationID: "op", NodeID: "click", NodeType: "event-click", Config: map[string]any{"selector": "", "findBy": "cssSelector"}},
		Assignment: ElementAssignment{OperationID: "op", NodeID: "click", ConfigPath: "/config/selector", BindingRole: "click-target", Required: true},
		Element:    page.Elements[0],
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConsumeUserPick(context.Background(), ConsumeUserPickRequest{Token: token.Token, CandidateID: "not-scoped"}); err == nil {
		t.Fatal("invalid candidate unexpectedly succeeded")
	}
	if _, err := service.ConsumeUserPick(context.Background(), ConsumeUserPickRequest{Token: token.Token, CandidateID: token.CandidateIDs[0]}); err != nil {
		t.Fatalf("retry after failed resolution = %v", err)
	}
}

func TestUserPickDirectResolverAllowsArbitraryAndListSelectors(t *testing.T) {
	page := samplePage("Other semantic element", "[data-testid='other']")
	page.TargetGeneration = "generation-1"
	collector := &userPickResolverCollector{
		queuedCollector: &queuedCollector{pages: []CollectedPage{page, page}},
		resolved:        CollectedElement{Tag: "div", Name: "card", Attributes: map[string]string{"class": "card"}, State: map[string]any{}},
	}
	service := newTestService(t, collector)
	token, err := service.RegisterUserPick(context.Background(), UserPickObservation{
		ProfileID: "profile-1", TargetID: "target-1", TargetGeneration: "generation-1", PageURL: page.URL,
		Target:     AssignmentTarget{OperationID: "op", NodeID: "loop", NodeType: "loop-elements", Config: map[string]any{"selector": "", "findBy": "cssSelector"}},
		Assignment: ElementAssignment{OperationID: "op", NodeID: "loop", ConfigPath: "/config/selector", BindingRole: "loop-elements-source", Required: true},
		Element: CollectedElement{
			Tag: "div", Name: "card", State: map[string]any{}, Attributes: map[string]string{"class": "card"},
			SelectorCandidates: []SelectorCandidate{{Kind: "cssSelector", Selector: ".card", Score: 1, Stability: "high", MatchCount: 12}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := service.ConsumeUserPick(context.Background(), ConsumeUserPickRequest{Token: token.Token, CandidateID: token.CandidateIDs[0]})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Bindings[0].NativeSelector != ".card" || resolved.Bindings[0].Binding.Source != "user-pick" {
		t.Fatalf("manual list selector was not resolved: %#v", resolved.Bindings)
	}
	verification, err := service.VerifyBindings(context.Background(), VerifyBindingsRequest{
		ProfileID: "profile-1", TargetID: "target-1",
		Definition: sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{{
			ID: "loop", Type: "loop-elements", Config: resolved.Targets[0].Config,
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !verification.Fresh || verification.CheckedBindingCount != 1 || verification.Results[0].Score != 1 {
		t.Fatalf("manual list selector preflight = %#v", verification)
	}
}

func TestUserPickCoordinateHostUsesBackendResolverAndSanitizer(t *testing.T) {
	page := samplePage("Verification", "[data-testid='challenge-host']")
	page.TargetGeneration = "generation-1"
	collector := &coordinateResolverCollector{queuedCollector: &queuedCollector{pages: []CollectedPage{page}}}
	service := newTestService(t, collector)
	token, err := service.RegisterUserPick(context.Background(), UserPickObservation{
		ProfileID: "profile-1", TargetID: "target-1", TargetGeneration: "generation-1", PageURL: page.URL,
		Target:     AssignmentTarget{OperationID: "op", NodeID: "click", NodeType: "event-click", Config: map[string]any{"selector": ".legacy", "findBy": "cssSelector"}},
		Assignment: ElementAssignment{OperationID: "op", NodeID: "click", ConfigPath: "/config/selector", BindingRole: "click-target", Required: true},
		Element:    page.Elements[0],
		HostCoordinate: &HostCoordinateStrategy{
			HostSelector: "[data-testid='challenge-host']", LocatorStrategy: "dynamic-host", TargetKind: "closed-content-host",
			ClickPoint: &CoordinatePoint{X: 30, Y: 40}, DynamicHost: true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := service.ConsumeUserPick(context.Background(), ConsumeUserPickRequest{Token: token.Token})
	if err != nil {
		t.Fatal(err)
	}
	patch := resolved.Bindings[0].NativeConfigPatch
	action, _ := patch["selectorAction"].(map[string]any)
	if action["actionHint"] != "coordinate-click" || action["hostSelector"] != "[data-testid='challenge-host']" {
		t.Fatalf("coordinate action was not backend-resolved: %#v", action)
	}
	if patch["__framePathOverride"] != true || patch["__shadowPathOverride"] != true {
		t.Fatalf("backend boundary clears missing: %#v", patch)
	}
}

func TestVerifyBindingsPreservesLegacySelectors(t *testing.T) {
	page := samplePage("Buy", "[data-testid='buy-button']")
	service := newTestService(t, &queuedCollector{pages: []CollectedPage{page}})
	verification, err := service.VerifyBindings(context.Background(), VerifyBindingsRequest{
		ProfileID: "profile-1", TargetID: "target-1",
		Definition: sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{{
			ID: "click", Type: "event-click", Config: map[string]any{"selector": ".legacy", "findBy": "cssSelector"},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !verification.Fresh || verification.LegacySelectorCount != 1 || verification.CheckedBindingCount != 0 {
		t.Fatalf("legacy verification = %#v", verification)
	}
}

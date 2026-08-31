package grounding

import (
	"testing"
)

func TestMatchV1ExactWeights(t *testing.T) {
	policy := DefaultPolicy()
	candidate := ElementRecord{
		ElementRef: "candidate", TargetID: "target", Tag: "button", Role: "link", NameHash: hashString("buy"),
		Attributes: map[string]string{"data-testid": "buy"}, CoarsePath: "main > button", CoarsePathHash: hashString("main > button"),
		FramePath: []PathSegment{}, SelectorCandidates: []SelectorCandidate{{Kind: "cssSelector", Selector: "[data-testid='buy']", Stability: "high", MatchCount: 1}},
	}
	expected := MatchExpectation{
		TargetID: "target", Selected: candidate.SelectorCandidates[0], FramePath: []PathSegment{},
		Fingerprint: SelectorFingerprint{
			Tag: "button", Role: "button", NameHash: hashString("buy"),
			StableAttributesHash: stableAttributesHash(candidate.Attributes, policy), CoarsePathHash: candidate.CoarsePathHash,
		},
	}
	match, err := MatchV1(expected, []ElementRecord{candidate}, policy)
	if err != nil {
		t.Fatal(err)
	}
	if match.Score != 0.925 {
		t.Fatalf("score = %v, want 0.925", match.Score)
	}
}

func TestAmbiguityFailsClosed(t *testing.T) {
	policy := DefaultPolicy()
	base := ElementRecord{
		TargetID: "target", Tag: "button", Role: "button", NameHash: hashString("continue"),
		Attributes: map[string]string{"data-testid": "continue"}, CoarsePath: "main > button", CoarsePathHash: hashString("main > button"),
		FramePath: []PathSegment{}, SelectorCandidates: []SelectorCandidate{{Kind: "cssSelector", Selector: "button", Stability: "high", MatchCount: 1}},
	}
	expected := expectationFromElement(base, policy)
	first := cloneElement(base)
	first.ElementRef = "first"
	second := cloneElement(base)
	second.ElementRef = "second"
	if _, err := MatchV1(expected, []ElementRecord{first, second}, policy); !IsErrorCode(err, CodeElementAmbiguous) {
		t.Fatalf("ambiguous match did not fail closed: %v", err)
	}
}

func TestShadowPathMismatchFailsImmediately(t *testing.T) {
	policy := DefaultPolicy()
	candidate := ElementRecord{
		ElementRef: "candidate", TargetID: "target", Tag: "button", Role: "button", NameHash: hashString("buy"),
		Attributes: map[string]string{"data-testid": "buy"}, CoarsePath: "checkout-widget > button", CoarsePathHash: hashString("checkout-widget > button"),
		FramePath: []PathSegment{}, ShadowPath: []PathSegment{{"hostSelector": "checkout-widget", "mode": "open"}},
		SelectorCandidates: []SelectorCandidate{{Kind: "cssSelector", Selector: "button", Stability: "high", MatchCount: 1}},
	}
	expected := expectationFromElement(candidate, policy)
	expected.ShadowPath = []PathSegment{{"hostSelector": "other-widget", "mode": "open"}}
	if _, err := MatchV1(expected, []ElementRecord{candidate}, policy); !IsErrorCode(err, CodeBoundaryUnresolved) {
		t.Fatalf("shadow boundary mismatch did not fail closed: %v", err)
	}
}

func TestMaterialChangeThreshold(t *testing.T) {
	policy := DefaultPolicy()
	previous := PageContextSnapshot{TargetID: "target", CanonicalURL: "https://example.test/", FrameTree: []PathSegment{}}
	current := previous
	for index := 0; index < 10; index++ {
		element := ElementRecord{TargetID: "target", Tag: "button", Role: "button", NameHash: hashString(string(rune('a' + index))), CoarsePathHash: hashString(string(rune('a' + index))), FramePath: []PathSegment{}}
		previous.Elements = append(previous.Elements, element)
		if index < 7 {
			current.Elements = append(current.Elements, element)
		}
	}
	if result := MaterialChange(previous, current, nil, policy); result.Material || result.ChangeRatio != 0.3 {
		t.Fatalf("30 percent change should remain fresh: %#v", result)
	}
	current.Elements = current.Elements[:6]
	if result := MaterialChange(previous, current, nil, policy); !result.Material || result.ChangeRatio != 0.4 {
		t.Fatalf("40 percent change should be material: %#v", result)
	}
}

func TestDOMSignatureExcludesDynamicValues(t *testing.T) {
	policy := DefaultPolicy()
	left := PageContextSnapshot{TargetID: "target", CanonicalURL: "https://example.test/", FrameTree: []PathSegment{}, Elements: []ElementRecord{{
		TargetID: "target", Tag: "button", Role: "button", NameHash: hashString("buy"), CoarsePath: "main > button", Attributes: map[string]string{"id": "dynamic-123456789"}, FramePath: []PathSegment{},
	}}}
	right := cloneSnapshot(left)
	right.Elements[0].Attributes["id"] = "dynamic-987654321"
	if DOMSignature(left, policy) != DOMSignature(right, policy) {
		t.Fatal("dynamic ID changed DOM signature")
	}
}

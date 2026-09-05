package grounding

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestRedactionNestedCanaries(t *testing.T) {
	canaries := []string{"private.user@example.test", "+1 (415) 555-0199", "token_abcdEFGH12345678", `C:\\Users\\Private\\secret.txt`}
	value := map[string]any{
		"label":  strings.Join(canaries, " "),
		"nested": []any{map[string]any{"password": "never", "text": canaries[0]}},
	}
	redacted, count := RedactValue(value, DefaultPolicy(), nil)
	if count == 0 {
		t.Fatal("expected redactions")
	}
	encoded, err := json.Marshal(redacted)
	if err != nil {
		t.Fatal(err)
	}
	for _, canary := range canaries {
		if strings.Contains(string(encoded), canary) {
			t.Fatalf("redaction leaked %q", canary)
		}
	}
}

func TestContextLimit(t *testing.T) {
	elements := make([]ElementRecord, 512)
	for index := range elements {
		elements[index] = ElementRecord{
			ElementRef: "element-" + strings.Repeat("x", 80), Tag: "button", Role: "button",
			Name: strings.Repeat("long page text ", 40), NameHash: strings.Repeat("a", 64),
			State: map[string]any{}, Attributes: map[string]string{}, SelectorCandidates: []SelectorCandidate{},
			FramePath: []PathSegment{}, ShadowPath: []PathSegment{},
		}
	}
	snapshot := PageContextSnapshot{
		SchemaVersion: 1, Kind: ContextKind, SnapshotID: "snapshot", ProfileID: "profile", TargetID: "target",
		URL: "https://example.test/", Title: "Example", CapturedAt: time.Now(), DOMSignature: strings.Repeat("a", 64),
		Elements: elements, TextSummary: strings.Repeat("visible ", 10000), Classification: "public",
		UnresolvedCapabilities: []string{},
	}
	if err := enforceContextLimit(&snapshot, DefaultContextLimit); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) > DefaultContextLimit || snapshot.Redaction.SerializedBytes != len(encoded) {
		t.Fatalf("serialized context = %d, summary = %d", len(encoded), snapshot.Redaction.SerializedBytes)
	}
}

func TestSnapshotURLUsesRedactedPagePattern(t *testing.T) {
	snapshot := PageContextSnapshot{
		SchemaVersion: 1,
		Kind:          ContextKind,
		SnapshotID:    "snapshot",
		ProfileID:     "profile",
		TargetID:      "target",
		URL:           "https://example.test/users/alice-smith/orders/12345?token=secret#fragment",
		Title:         "Orders",
		CapturedAt:    time.Now(),
		DOMSignature:  strings.Repeat("a", 64),
		Elements:      []ElementRecord{},
		TextSummary:   "",
		Classification: "public",
	}
	redacted := redactSnapshot(snapshot, DefaultPolicy(), []string{"alice-smith"})
	if redacted.URL != "https://example.test/users/{dynamic}/orders/{dynamic}" {
		t.Fatalf("redacted URL = %q", redacted.URL)
	}
	if strings.Contains(redacted.URL, "alice-smith") || strings.Contains(redacted.URL, "12345") || strings.Contains(redacted.URL, "token") {
		t.Fatalf("redacted URL leaked sensitive path: %q", redacted.URL)
	}
}

func TestContextPolicyURLAndPattern(t *testing.T) {
	if canonical, err := canonicalPageURL("about:blank"); err != nil || canonical != "about:blank" {
		t.Fatalf("about:blank canonical URL = %q, %v", canonical, err)
	}
	canonical, err := canonicalPageURL("https://example.test/account/123?token=secret#fragment")
	if err != nil {
		t.Fatal(err)
	}
	if canonical != "https://example.test/account/123" {
		t.Fatalf("canonical URL = %q", canonical)
	}
	pattern, err := pagePattern(canonical, nil)
	if err != nil {
		t.Fatal(err)
	}
	if pattern != "https://example.test/account/{dynamic}" {
		t.Fatalf("page pattern = %q", pattern)
	}
	if _, err := canonicalPageURL("https://user:pass@example.test/"); !IsErrorCode(err, CodeSelectorPrivacy) {
		t.Fatalf("embedded credentials accepted: %v", err)
	}
}

func TestSelectorPrivacy(t *testing.T) {
	unsafe := []SelectorCandidate{
		{Kind: "cssSelector", Selector: `a[href='/order?id=secret']`, Stability: "high"},
		{Kind: "xpath", Selector: `//button[normalize-space(text())='private.user@example.test']`, Stability: "high"},
		{Kind: "cssSelector", Selector: `[value='one-time-code-123456']`, Stability: "high"},
	}
	for _, candidate := range unsafe {
		if err := validateSelectorCandidate(candidate, DefaultPolicy()); !IsErrorCode(err, CodeSelectorPrivacy) {
			t.Fatalf("unsafe selector accepted: %#v, err=%v", candidate, err)
		}
	}
}

package grounding

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestUntrustedEnvelope(t *testing.T) {
	service := newTestService(t, &queuedCollector{pages: []CollectedPage{samplePage("Buy", "[data-testid='buy-button']")}})
	summary, err := service.Capture(context.Background(), CaptureRequest{ProfileID: "profile-1", TargetID: "target-1"})
	if err != nil {
		t.Fatal(err)
	}
	pageContext, err := service.ContextForProvider(context.Background(), summary.SnapshotID, ContextRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if pageContext.Kind != ContextKind || pageContext.SchemaVersion != SchemaVersion {
		t.Fatalf("unexpected envelope: %#v", pageContext)
	}
	encoded, err := json.Marshal(pageContext)
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) > DefaultContextLimit {
		t.Fatalf("context bytes = %d", len(encoded))
	}
}

func TestCollectorAssetExcludesForbiddenReads(t *testing.T) {
	script := CollectorScript()
	for _, forbidden := range []string{".value", ".textContent", "document.cookie", "localStorage", "sessionStorage", "outerHTML", "innerHTML", "closed-or-inaccessible-shadow:", "inaccessible-cross-origin-frame:"} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("collector contains forbidden read %q", forbidden)
		}
	}
	for _, required := range []string{"shadowRoot", "contentDocument", "unresolvedCapabilities", "selectorCandidates", "semanticNonInteractive", "visibleDescendantText"} {
		if !strings.Contains(script, required) {
			t.Fatalf("collector lacks %q", required)
		}
	}
}

func TestContextForProviderRejectsChangedTargetGeneration(t *testing.T) {
	previous := samplePage("Buy", "[data-testid='buy-button']")
	previous.TargetGeneration = "generation-1"
	current := previous
	current.TargetGeneration = "generation-2"
	service := newTestService(t, &queuedCollector{pages: []CollectedPage{previous, current}})
	summary, err := service.Capture(context.Background(), CaptureRequest{ProfileID: "profile-1", TargetID: "target-1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ContextForProvider(context.Background(), summary.SnapshotID, ContextRequest{}); !IsErrorCode(err, CodeTargetChanged) {
		t.Fatalf("changed target generation reached provider context: %v", err)
	}
}

func TestCaptureDestinationUsesTheSnapshotItJustCaptured(t *testing.T) {
	first := samplePage("Search", "#kw")
	first.URL = "https://www.baidu.com/"
	second := samplePage("Late loading content", "#late")
	second.URL = first.URL
	service := newTestService(t, &queuedCollector{pages: []CollectedPage{first, second}})
	captured, err := service.CaptureDestination(context.Background(), DestinationRequest{ProfileID: "profile-1", URL: first.URL})
	if err != nil {
		t.Fatal(err)
	}
	if captured.Page.URL != first.URL || captured.Page.Elements[0].Name != "Search" {
		t.Fatalf("destination context did not use captured snapshot: %#v", captured.Page)
	}
}

func TestCaptureDestinationWaitsForStablePageContext(t *testing.T) {
	transitioning := samplePage("Loading", "#loading")
	transitioning.URL = ""
	ready := samplePage("Search", "#kw")
	ready.URL = "https://www.baidu.com/"
	service := newTestService(t, &queuedCollector{pages: []CollectedPage{transitioning, ready}})

	captured, err := service.CaptureDestination(context.Background(), DestinationRequest{ProfileID: "profile-1", URL: ready.URL})
	if err != nil {
		t.Fatal(err)
	}
	if captured.Page.URL != ready.URL || captured.Page.Elements[0].Name != "Search" {
		t.Fatalf("destination context did not wait for the stable page: %#v", captured.Page)
	}
}

func TestCollectorCapabilitiesAreCategorical(t *testing.T) {
	page := samplePage("Buy", "[data-testid='buy-button']")
	page.UnresolvedCapabilities = []string{
		"closed-or-inaccessible-shadow:checkout-widget#private-id",
		"closed-or-inaccessible-shadow",
		"inaccessible-cross-origin-frame:iframe[name=private]",
		"inaccessible-oopif",
	}
	service := newTestService(t, &queuedCollector{pages: []CollectedPage{page}})
	summary, err := service.Capture(context.Background(), CaptureRequest{ProfileID: "profile-1", TargetID: "target-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(summary.UnresolvedCapabilities, ","); got != "closed-or-inaccessible-shadow,inaccessible-oopif" {
		t.Fatalf("uncategorical capabilities survived: %q", got)
	}
}

//go:build cdp_integration

package backend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"trace-browser/backend/internal/rpaassistant/grounding"
)

func TestRpaAssistantGroundingFixtures(t *testing.T) {
	debugPort, err := strconv.Atoi(strings.TrimSpace(os.Getenv("TRACE_RPA_GROUNDING_DEBUG_PORT")))
	if err != nil || debugPort <= 0 {
		t.Skip("TRACE_RPA_GROUNDING_DEBUG_PORT is not configured")
	}
	fixtureRoot := filepath.Join("testdata", "rpa-grounding")
	manifestData, err := os.ReadFile(filepath.Join(fixtureRoot, "manifest.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Fixtures []struct {
			ID                             string   `json:"id"`
			Path                           string   `json:"path"`
			ExpectedElements               []string `json:"expectedElements"`
			ExpectedUnresolvedCapabilities []string `json:"expectedUnresolvedCapabilities"`
			ForbiddenCanaries              []string `json:"forbiddenCanaries"`
		} `json:"fixtures"`
	}
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.FileServer(http.Dir(fixtureRoot)))
	defer server.Close()
	collector := &rpaAssistantGroundingCollector{app: &App{}}
	service := grounding.NewService(collector)
	defer service.Shutdown()
	t.Run("destination-navigation", func(t *testing.T) {
		source, err := createWindowSyncTarget(debugPort, "about:blank")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = closeWindowSyncTarget(debugPort, source.Id) }()
		profileID := "grounding-destination-navigation"
		storeRpaDesignerSession(rpaDesignerTargetSession{ProfileID: profileID, DebugPort: debugPort, Target: source, TargetURL: source.Url})
		defer func() {
			rpaDesignerSessions.mu.Lock()
			delete(rpaDesignerSessions.sessions, profileID)
			rpaDesignerSessions.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		destinationURL := server.URL + "/" + manifest.Fixtures[0].Path
		captured, err := service.CaptureDestination(ctx, grounding.DestinationRequest{ProfileID: profileID, URL: destinationURL})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = service.ReleaseDestination(context.Background(), captured.Lease) }()
		if captured.Snapshot.URL == "about:blank" || !strings.HasPrefix(captured.Snapshot.URL, server.URL) {
			t.Fatalf("destination snapshot URL = %q", captured.Snapshot.URL)
		}
	})
	for _, fixture := range manifest.Fixtures {
		fixture := fixture
		t.Run(fixture.ID, func(t *testing.T) {
			target, err := createWindowSyncTarget(debugPort, server.URL+"/"+fixture.Path)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = closeWindowSyncTarget(debugPort, target.Id) }()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := rpaDesignerWaitForTargetPageInteractive(ctx, debugPort, target, 5000); err != nil {
				t.Fatal(err)
			}
			if _, err := rpaDesignerEvaluateValueOnTarget(debugPort, target, `(() => {
  globalThis.__traceGroundingEffects = 0;
  for (const name of ["click", "input", "change", "submit"]) {
    document.addEventListener(name, () => { globalThis.__traceGroundingEffects += 1; }, true);
  }
  return 0;
})()`, false); err != nil {
				t.Fatal(err)
			}
			profileID := "grounding-fixture-" + fixture.ID
			storeRpaDesignerSession(rpaDesignerTargetSession{ProfileID: profileID, DebugPort: debugPort, Target: target, TargetURL: target.Url})
			defer func() {
				rpaDesignerSessions.mu.Lock()
				delete(rpaDesignerSessions.sessions, profileID)
				rpaDesignerSessions.mu.Unlock()
			}()
			summary, err := service.Capture(ctx, grounding.CaptureRequest{ProfileID: profileID, TargetID: target.Id})
			if err != nil {
				t.Fatal(err)
			}
			page, err := service.ContextForProvider(ctx, summary.SnapshotID, grounding.ContextRequest{})
			if err != nil {
				t.Fatal(err)
			}
			observed := map[string]bool{}
			for _, element := range page.Elements {
				for key, value := range element.Attributes {
					if strings.HasPrefix(key, "data-") {
						observed[value] = true
					}
				}
			}
			for _, expected := range fixture.ExpectedElements {
				if !observed[expected] {
					t.Errorf("expected element %q was not collected", expected)
				}
			}
			for _, expected := range fixture.ExpectedUnresolvedCapabilities {
				if !containsCapabilityPrefix(page.UnresolvedCapabilities, expected) {
					t.Errorf("expected unresolved capability %q in %#v", expected, page.UnresolvedCapabilities)
				}
			}
			encoded, err := json.Marshal(page)
			if err != nil {
				t.Fatal(err)
			}
			for _, canary := range fixture.ForbiddenCanaries {
				if strings.Contains(string(encoded), canary) {
					t.Errorf("collector output contains privacy canary %q", canary)
				}
			}
			effects, err := rpaDesignerEvaluateValueOnTarget(debugPort, target, `globalThis.__traceGroundingEffects || 0`, false)
			if err != nil {
				t.Fatal(err)
			}
			if intFromAny(effects) != 0 {
				t.Errorf("collector triggered %v page effects", effects)
			}
		})
	}
}

func containsCapabilityPrefix(values []string, expected string) bool {
	for _, value := range values {
		if strings.HasPrefix(value, expected) {
			return true
		}
	}
	return false
}

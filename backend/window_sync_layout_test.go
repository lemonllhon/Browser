package backend

import (
	"reflect"
	"testing"
)

func TestNormalizeWindowSyncLayoutSettings(t *testing.T) {
	settings := normalizeWindowSyncLayoutSettings(WindowSyncLayoutSettings{
		Mode:   "unknown",
		Scope:  "all-screen",
		Width:  -1,
		Height: 0,
		GapX:   -5,
		GapY:   12,
		PerRow: 0,
	})

	if settings.Mode != "grid" {
		t.Fatalf("expected invalid mode to fall back to grid, got %q", settings.Mode)
	}
	if settings.Scope != windowSyncLayoutScopeAllScreens {
		t.Fatalf("expected all-screen scope to normalize to %q, got %q", windowSyncLayoutScopeAllScreens, settings.Scope)
	}
	if settings.Width != 1500 || settings.Height != 500 || settings.PerRow != 2 {
		t.Fatalf("expected default dimensions/per-row, got %#v", settings)
	}
	if settings.GapX != 0 || settings.GapY != 12 {
		t.Fatalf("expected negative gap to clamp and positive gap to preserve, got %#v", settings)
	}
}

func TestOrderedWindowSyncWindowsPutsMasterFirst(t *testing.T) {
	state := &WindowSyncState{
		MasterProfileId: "p2",
		Windows: []WindowSyncCandidate{
			{ProfileId: "p1"},
			{ProfileId: "p2"},
			{ProfileId: "p3"},
		},
	}

	got := orderedWindowSyncWindows(state)
	want := []WindowSyncCandidate{{ProfileId: "p2"}, {ProfileId: "p1"}, {ProfileId: "p3"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("expected master-first order %#v, got %#v", want, got)
	}
	if state.Windows[0].ProfileId != "p1" {
		t.Fatalf("expected source state order to remain unchanged, got %#v", state.Windows)
	}
}

func TestCalculateWindowSyncLayoutRectsCustomMode(t *testing.T) {
	settings := WindowSyncLayoutSettings{Mode: "custom", Width: 400, Height: 300, GapX: 10, GapY: 20, PerRow: 2}
	windows := []WindowSyncCandidate{{ProfileId: "p1"}, {ProfileId: "p2"}, {ProfileId: "p3"}}
	area := workAreaRect{Left: 100, Top: 200, Width: 1200, Height: 800}

	rects := calculateWindowSyncLayoutRects(settings, windows, area)
	want := map[string]workAreaRect{
		"p1": {Left: 100, Top: 200, Width: 400, Height: 300},
		"p2": {Left: 510, Top: 200, Width: 400, Height: 300},
		"p3": {Left: 100, Top: 520, Width: 400, Height: 300},
	}
	if !reflect.DeepEqual(rects, want) {
		t.Fatalf("expected custom layout rects %#v, got %#v", want, rects)
	}
}

func TestWindowSyncBoundsWithinTolerance(t *testing.T) {
	expected := workAreaRect{Left: 100, Top: 200, Width: 800, Height: 600}
	within := workAreaRect{Left: 106, Top: 194, Width: 808, Height: 592}
	if !windowSyncBoundsWithinTolerance(within, expected) {
		t.Fatalf("expected bounds within tolerance")
	}

	outsidePosition := workAreaRect{Left: 107, Top: 200, Width: 800, Height: 600}
	if windowSyncBoundsWithinTolerance(outsidePosition, expected) {
		t.Fatalf("expected position outside tolerance")
	}

	outsideSize := workAreaRect{Left: 100, Top: 200, Width: 809, Height: 600}
	if windowSyncBoundsWithinTolerance(outsideSize, expected) {
		t.Fatalf("expected size outside tolerance")
	}
}

func TestWindowSyncBoundsPayload(t *testing.T) {
	got := windowSyncBoundsPayload(workAreaRect{Left: 12, Top: 34, Width: 800, Height: 600})
	want := map[string]any{
		"windowState": "normal",
		"left":        12,
		"top":         34,
		"width":       800,
		"height":      600,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("expected bounds payload %#v, got %#v", want, got)
	}
}

func TestWindowSyncProfileBoundsTargetFromCandidateRequiresReadyWindow(t *testing.T) {
	rect := workAreaRect{Left: 12, Top: 34, Width: 800, Height: 600}
	_, err := windowSyncProfileBoundsTargetFromCandidate(WindowSyncCandidate{
		ProfileId:  "p1",
		Running:    true,
		DebugReady: false,
		DebugPort:  9222,
	}, rect)
	if err == nil {
		t.Fatalf("expected not-ready candidate to be rejected")
	}

	target, err := windowSyncProfileBoundsTargetFromCandidate(WindowSyncCandidate{
		ProfileId:   "p1",
		ProfileName: "Profile 1",
		Running:     true,
		DebugReady:  true,
		DebugPort:   9222,
		Pid:         123,
		Master:      true,
	}, rect)
	if err != nil {
		t.Fatalf("expected ready candidate to become target: %v", err)
	}
	if target.ProfileId != "p1" || target.ProfileName != "Profile 1" || target.DebugPort != 9222 || target.Pid != 123 || !target.Master || target.Rect != rect {
		t.Fatalf("unexpected target: %#v", target)
	}
}

func TestCalculateWindowSyncLayoutRectsAcrossAreasKeepsWindowsInsideScreens(t *testing.T) {
	settings := WindowSyncLayoutSettings{Mode: "grid", Scope: windowSyncLayoutScopeAllScreens}
	windows := []WindowSyncCandidate{
		{ProfileId: "p1"},
		{ProfileId: "p2"},
		{ProfileId: "p3"},
		{ProfileId: "p4"},
	}
	areas := []workAreaRect{
		{Left: 1920, Top: 0, Width: 1920, Height: 1040},
		{Left: 0, Top: 0, Width: 1920, Height: 1040},
	}

	rects := calculateWindowSyncLayoutRectsAcrossAreas(settings, windows, areas)
	for _, profileId := range []string{"p1", "p2"} {
		assertRectInsideArea(t, rects[profileId], areas[1])
	}
	for _, profileId := range []string{"p3", "p4"} {
		assertRectInsideArea(t, rects[profileId], areas[0])
	}
}

func TestCalculateWindowSyncLayoutRectsConstrainsCustomModeToArea(t *testing.T) {
	settings := WindowSyncLayoutSettings{Mode: "custom", Width: 1500, Height: 500, GapX: 10, GapY: 10, PerRow: 2}
	windows := []WindowSyncCandidate{{ProfileId: "p1"}, {ProfileId: "p2"}}
	area := workAreaRect{Left: 100, Top: 200, Width: 1200, Height: 700}

	rects := calculateWindowSyncLayoutRects(settings, windows, area)
	assertRectInsideArea(t, rects["p1"], area)
	assertRectInsideArea(t, rects["p2"], area)
}

func assertRectInsideArea(t *testing.T, rect workAreaRect, area workAreaRect) {
	t.Helper()
	if rect.Left < area.Left || rect.Top < area.Top ||
		rect.Left+rect.Width > area.Left+area.Width ||
		rect.Top+rect.Height > area.Top+area.Height {
		t.Fatalf("expected rect %#v inside area %#v", rect, area)
	}
}

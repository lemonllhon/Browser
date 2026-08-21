package backend

import (
	"context"
	"reflect"
	"testing"

	"trace-browser/backend/internal/platform"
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

func TestWindowSyncLayoutWorkAreaUsesAppScreenBeforeToolbarOpens(t *testing.T) {
	app := NewApp(t.TempDir())
	app.SetWindowSyncToolbarAdapter(noopWindowSyncToolbarAdapter{})
	appArea := workAreaRect{Left: 100, Top: 200, Width: 1280, Height: 720}
	app.useRuntime(workAreaRuntime{area: appArea})
	app.ctx = context.Background()

	got := app.windowSyncLayoutWorkArea(defaultWindowSyncLayoutSettings())
	if got != appArea {
		t.Fatalf("expected app work area before toolbar opens, got %#v", got)
	}
}

func TestWindowSyncLayoutWorkAreaPrefersMovedToolbarScreen(t *testing.T) {
	app := NewApp(t.TempDir())
	appArea := workAreaRect{Left: 100, Top: 200, Width: 1280, Height: 720}
	toolbarArea := workAreaRect{Left: 1920, Top: 0, Width: 1600, Height: 900}
	app.useRuntime(workAreaRuntime{area: appArea})
	app.ctx = context.Background()
	app.SetWindowSyncToolbarAdapter(areaWindowSyncToolbarAdapter{area: toolbarArea})

	got := app.windowSyncLayoutWorkArea(WindowSyncLayoutSettings{Mode: "grid", Scope: windowSyncLayoutScopeToolbarScreen})
	if got != toolbarArea {
		t.Fatalf("expected toolbar work area for current-screen layout, got %#v", got)
	}

	got = app.windowSyncLayoutWorkArea(defaultWindowSyncLayoutSettings())
	if got != toolbarArea {
		t.Fatalf("expected open toolbar area to drive active layout, got %#v", got)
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

func TestCalculateWindowSyncLayoutRectsUsesEqualQuadrantsForFourWindows(t *testing.T) {
	settings := WindowSyncLayoutSettings{Mode: "grid"}
	windows := []WindowSyncCandidate{{ProfileId: "p1"}, {ProfileId: "p2"}, {ProfileId: "p3"}, {ProfileId: "p4"}}
	area := workAreaRect{Left: 0, Top: 0, Width: 1920, Height: 1040}

	rects := calculateWindowSyncLayoutRects(settings, windows, area)
	assertRectsInsideArea(t, rects, area)
	assertRectsDoNotOverlap(t, rects)
	if rects["p1"].Width != rects["p4"].Width || rects["p1"].Height != rects["p4"].Height {
		t.Fatalf("expected equal quadrant sizes, got %#v", rects)
	}
	if rects["p1"].Width >= area.Width || rects["p1"].Height >= area.Height {
		t.Fatalf("expected window size to be calculated from screen quadrants, got %#v in %#v", rects["p1"], area)
	}
}

func TestCalculateWindowSyncLayoutRectsUsesFiveEqualNonOverlappingSlots(t *testing.T) {
	settings := WindowSyncLayoutSettings{Mode: "grid"}
	windows := []WindowSyncCandidate{{ProfileId: "p1"}, {ProfileId: "p2"}, {ProfileId: "p3"}, {ProfileId: "p4"}, {ProfileId: "p5"}}
	area := workAreaRect{Left: 0, Top: 0, Width: 1920, Height: 1040}

	rects := calculateWindowSyncLayoutRects(settings, windows, area)
	assertRectsInsideArea(t, rects, area)
	assertRectsDoNotOverlap(t, rects)
	first := rects["p1"]
	for _, profileId := range []string{"p2", "p3", "p4", "p5"} {
		if rects[profileId].Width != first.Width || rects[profileId].Height != first.Height {
			t.Fatalf("expected all five slots to use equal sizes, got %#v", rects)
		}
	}
	if rects["p5"].Left <= rects["p1"].Left || rects["p5"].Top <= rects["p1"].Top {
		t.Fatalf("expected fifth window to use a center slot, got %#v", rects["p5"])
	}
}

func TestCalculateWindowSyncLayoutRectsSplitsSixWindowsByScreenArea(t *testing.T) {
	settings := WindowSyncLayoutSettings{Mode: "grid"}
	windows := []WindowSyncCandidate{
		{ProfileId: "p1"},
		{ProfileId: "p2"},
		{ProfileId: "p3"},
		{ProfileId: "p4"},
		{ProfileId: "p5"},
		{ProfileId: "p6"},
	}
	area := workAreaRect{Left: 0, Top: 0, Width: 1920, Height: 1040}

	rects := calculateWindowSyncLayoutRects(settings, windows, area)
	assertRectsInsideArea(t, rects, area)
	assertRectsDoNotOverlap(t, rects)
	first := rects["p1"]
	for _, profileId := range []string{"p2", "p3", "p4", "p5", "p6"} {
		if rects[profileId].Width != first.Width || rects[profileId].Height != first.Height {
			t.Fatalf("expected six windows to use equal calculated slot sizes, got %#v", rects)
		}
	}
	if first.Width >= area.Width/2 || first.Height >= area.Height {
		t.Fatalf("expected six-window layout to shrink each browser window, got %#v in %#v", first, area)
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

func assertRectsInsideArea(t *testing.T, rects map[string]workAreaRect, area workAreaRect) {
	t.Helper()
	for profileId, rect := range rects {
		t.Run(profileId, func(t *testing.T) {
			assertRectInsideArea(t, rect, area)
		})
	}
}

func assertRectsDoNotOverlap(t *testing.T, rects map[string]workAreaRect) {
	t.Helper()
	keys := make([]string, 0, len(rects))
	for key := range rects {
		keys = append(keys, key)
	}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if rectsOverlap(rects[keys[i]], rects[keys[j]]) {
				t.Fatalf("expected rects not to overlap: %s=%#v %s=%#v", keys[i], rects[keys[i]], keys[j], rects[keys[j]])
			}
		}
	}
}

func rectsOverlap(a workAreaRect, b workAreaRect) bool {
	return a.Left < b.Left+b.Width &&
		a.Left+a.Width > b.Left &&
		a.Top < b.Top+b.Height &&
		a.Top+a.Height > b.Top
}

func assertRectInsideArea(t *testing.T, rect workAreaRect, area workAreaRect) {
	t.Helper()
	if rect.Left < area.Left || rect.Top < area.Top ||
		rect.Left+rect.Width > area.Left+area.Width ||
		rect.Top+rect.Height > area.Top+area.Height {
		t.Fatalf("expected rect %#v inside area %#v", rect, area)
	}
}

type workAreaRuntime struct {
	platform.Runtime
	area workAreaRect
}

func (r workAreaRuntime) GetWindowWorkArea(ctx context.Context) (int, int, int, int, bool) {
	return r.area.Left, r.area.Top, r.area.Width, r.area.Height, true
}

type areaWindowSyncToolbarAdapter struct {
	noopWindowSyncToolbarAdapter
	area workAreaRect
}

func (a areaWindowSyncToolbarAdapter) WorkArea() (int, int, int, int, bool) {
	return a.area.Left, a.area.Top, a.area.Width, a.area.Height, true
}

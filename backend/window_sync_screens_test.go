package backend

import (
	"errors"
	"fmt"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
	"trace-browser/backend/internal/platform"
)

func mixedDPISyncRuntime(t *testing.T) (*platform.Wails3Runtime, []*application.Screen) {
	t.Helper()
	screens := make([]*application.Screen, 0)
	for index, monitor := range []struct {
		bounds application.Rect
		scale  float32
	}{
		{application.Rect{X: 0, Y: 0, Width: 3840, Height: 2160}, 2},
		{application.Rect{X: -1920, Y: 0, Width: 1920, Height: 1080}, 1.25},
		{application.Rect{X: 3840, Y: -400, Width: 1920, Height: 1200}, 1},
	} {
		b := monitor.bounds
		work := b
		work.Height -= int(40 * monitor.scale)
		screens = append(screens, &application.Screen{
			ID: fmt.Sprint(index), X: b.X, Y: b.Y, IsPrimary: index == 0, ScaleFactor: monitor.scale,
			Size: application.Size{Width: b.Width, Height: b.Height}, Bounds: b, PhysicalBounds: b,
			WorkArea: work, PhysicalWorkArea: work,
		})
	}
	manager := &application.ScreenManager{}
	if err := manager.LayoutScreens(screens); err != nil {
		t.Fatal(err)
	}
	return platform.NewWails3Runtime(&application.App{Screen: manager}, nil), screens
}

func TestWindowSyncMixedDPIUsesWailsGeometryForEveryScope(t *testing.T) {
	runtime, screens := mixedDPISyncRuntime(t)
	app := &App{}
	app.useRuntime(runtime)
	windows := []WindowSyncCandidate{{ProfileId: "master"}, {ProfileId: "follower"}}
	for _, screen := range screens {
		area := screen.WorkArea
		logical := workAreaRect{area.X, area.Y, area.Width, area.Height}
		physical := screen.PhysicalWorkArea
		physicalArea := workAreaRect{physical.X, physical.Y, physical.Width, physical.Height}
		app.SetWindowSyncToolbarAdapter(areaWindowSyncToolbarAdapter{area: logical})
		got := app.calculateWindowSyncLayoutRectsForSettings(WindowSyncLayoutSettings{Mode: "grid", Scope: "toolbar-screen"}, windows)
		for _, rect := range got {
			assertRectInsideArea(t, rect, logical)
			converted, ok := app.windowSyncPhysicalRect(rect)
			if !ok {
				t.Fatal("Wails physical conversion unavailable")
			}
			assertRectInsideArea(t, converted, physicalArea)
			if roundtrip := app.windowSyncLogicalRect(converted); !windowSyncBoundsWithinTolerance(roundtrip, rect) {
				t.Fatalf("DPI conversion moved the slot: got %v want %v", roundtrip, rect)
			}
		}
		// A whole work area must round-trip without multiplying its desktop origin.
		converted, ok := app.windowSyncPhysicalRect(logical)
		if !ok || !windowSyncBoundsWithinTolerance(converted, physicalArea) {
			t.Fatalf("screen %s work area conversion: %v, want %v", screen.ID, converted, physicalArea)
		}
	}
	windows = append(windows, WindowSyncCandidate{ProfileId: "third"})
	got := app.calculateWindowSyncLayoutRectsForSettings(WindowSyncLayoutSettings{Mode: "grid", Scope: "all-screens"}, windows)
	used := make(map[workAreaRect]bool)
	for _, rect := range got {
		converted, ok := app.windowSyncPhysicalRect(rect)
		if !ok {
			t.Fatal("missing conversion")
		}
		used[converted] = true
	}
	for _, screen := range screens {
		area := screen.PhysicalWorkArea
		if !used[workAreaRect{area.X, area.Y, area.Width, area.Height}] {
			t.Fatalf("all-screens missed physical work area %v; placements: %v", area, used)
		}
	}
}

func TestWindowSyncBoundsVerificationCorrectsDPIMoveAndRejectsFailure(t *testing.T) {
	expected := workAreaRect{Left: -1500, Top: 100, Width: 800, Height: 600}
	for _, tc := range []struct {
		name                   string
		readError, alwaysWrong bool
		wantError              bool
	}{
		{"DPI resize corrected", false, false, false},
		{"native move ignored", false, true, true},
		{"window disappeared", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sets := 0
			err := applyAndVerifyWindowSyncBounds(expected, func() error { sets++; return nil }, func() (workAreaRect, error) {
				if tc.readError {
					return workAreaRect{}, errors.New("window gone")
				}
				if sets == 1 || tc.alwaysWrong {
					return workAreaRect{Width: 1000, Height: 700}, nil
				}
				return expected, nil
			}, 0)
			if (err != nil) != tc.wantError || sets != 2 {
				t.Fatalf("sets=%d, err=%v", sets, err)
			}
		})
	}
}

func TestWindowSyncCDPRestoresBeforeSettingBounds(t *testing.T) {
	port, _, commands := syncRegressionCDP(t, nil)
	app := &App{}
	if err := app.setWindowSyncProfileBoundsByCDP(port, 7, workAreaRect{Width: 800, Height: 600}); err != nil {
		t.Fatal(err)
	}
	first := syncRegressionCommand(t, commands)["params"].(map[string]any)["bounds"].(map[string]any)
	if len(first) != 1 || first["windowState"] != "normal" {
		t.Fatalf("restore must precede resize: %v", first)
	}
	second := syncRegressionCommand(t, commands)["params"].(map[string]any)["bounds"].(map[string]any)
	if second["width"] != float64(800) {
		t.Fatalf("missing resize: %v", second)
	}
}

type centerOnlySyncToolbar struct {
	noopWindowSyncToolbarAdapter
	x, y int
}

func (c centerOnlySyncToolbar) CenterPoint() (int, int, bool) { return c.x, c.y, true }

func TestWindowSyncToolbarLogicalCenterSelectsCorrectMixedDPIScreen(t *testing.T) {
	runtime, screens := mixedDPISyncRuntime(t)
	app := &App{}
	app.useRuntime(runtime)
	for _, screen := range screens {
		area := screen.WorkArea
		app.SetWindowSyncToolbarAdapter(centerOnlySyncToolbar{x: area.X + area.Width/2, y: area.Y + area.Height/2})
		got := app.windowSyncLayoutWorkArea(WindowSyncLayoutSettings{Scope: "toolbar-screen"})
		if got != (workAreaRect{area.X, area.Y, area.Width, area.Height}) {
			t.Fatalf("toolbar on screen %s selected wrong area: %v", screen.ID, got)
		}
	}
}

func TestWindowSyncFailedLayoutDoesNotPublishRequestedScopeAsApplied(t *testing.T) {
	app := &App{windowSyncState: testWindowSyncState([]string{"master", "follower"}, "master")}
	app.windowSyncState.Windows[0].DebugPort = 0
	app.windowSyncState.Windows[1].DebugPort = 0
	before := app.windowSyncState.Layout
	_, err := app.WindowSyncApplyLayout(WindowSyncLayoutSettings{Mode: "grid", Scope: "all-screens"})
	if err == nil {
		t.Fatal("expected unavailable browsers to reject layout")
	}
	if app.windowSyncState.Layout != before {
		t.Fatalf("failed layout was published: %v", app.windowSyncState.Layout)
	}
}

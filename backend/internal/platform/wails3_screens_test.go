package platform

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func desktopScreenFixture(id string, bounds, work WindowRect, scale float64) *application.Screen {
	physical := func(r WindowRect) application.Rect {
		return application.Rect{X: int(float64(r.Left) * scale), Y: int(float64(r.Top) * scale), Width: int(float64(r.Width) * scale), Height: int(float64(r.Height) * scale)}
	}
	logical := func(r WindowRect) application.Rect {
		return application.Rect{X: r.Left, Y: r.Top, Width: r.Width, Height: r.Height}
	}
	return &application.Screen{ID: id, ScaleFactor: float32(scale), Bounds: logical(bounds), WorkArea: logical(work), PhysicalBounds: physical(bounds), PhysicalWorkArea: physical(work)}
}

func TestWailsScreenDesktopCoordinatesAcrossPlatforms(t *testing.T) {
	for _, tc := range []struct {
		name         string
		bounds, work WindowRect
		scale        float64
	}{
		{"retina-primary", WindowRect{0, 0, 1512, 982}, WindowRect{0, 25, 1512, 877}, 2},
		{"left-display", WindowRect{-1920, 120, 1920, 1080}, WindowRect{-1872, 120, 1872, 1080}, 1},
		{"upper-display", WindowRect{100, -1080, 1920, 1080}, WindowRect{100, -1055, 1920, 1055}, 2},
		{"mixed-scale-right", WindowRect{1920, 0, 1280, 800}, WindowRect{1920, 32, 1280, 720}, 2},
		{"fractional-scale-left", WindowRect{-1919, -101, 1919, 1081}, WindowRect{-1919, -69, 1919, 1049}, 1.25},
	} {
		t.Run(tc.name, func(t *testing.T) {
			screen := desktopScreenFixture(tc.name, tc.bounds, tc.work, tc.scale)
			// Device-pixel rounding at fractional scales must not alter the
			// logical monitor origins or panel-excluding work area.
			bounds, area := wailsDesktopRects(screen)
			if bounds != tc.bounds || area != tc.work {
				t.Fatalf("bounds=%v area=%v", bounds, area)
			}
		})
	}
	if bounds, area := wailsDesktopRects(nil); bounds != (WindowRect{}) || area != (WindowRect{}) {
		t.Fatalf("nil screen returned geometry: %v %v", bounds, area)
	}
}

func TestWailsCurrentScreenUsesNativeMonitorAndRealWorkArea(t *testing.T) {
	primary := desktopScreenFixture("0", WindowRect{0, 0, 1920, 1080}, WindowRect{0, 0, 1920, 1040}, 1)
	want := WindowRect{1920, 32, 1280, 720}
	second := desktopScreenFixture("1", WindowRect{1920, 0, 1280, 800}, want, 2)
	// GTK returns the window ID, which can collide with a different monitor ID.
	rawGTK := &application.Screen{ID: "0", Bounds: application.Rect{X: 1920, Width: 1280, Height: 800}, WorkArea: application.Rect{X: 1920, Width: 1280, Height: 800}}
	area, ok := wailsWindowWorkArea([]*application.Screen{primary, second}, rawGTK, WindowRect{}, "linux")
	if !ok || area != want {
		t.Fatalf("GTK chose wrong display/panel area: %v", area)
	}
	// Cocoa's per-window screen uses logical coordinates, including Retina displays.
	rawMac := desktopScreenFixture("1", WindowRect{1920, 0, 1280, 800}, want, 2)
	area, ok = wailsWindowWorkArea([]*application.Screen{primary, second}, rawMac, WindowRect{}, "darwin")
	if !ok || area != want {
		t.Fatalf("Cocoa retained device pixel dimensions: %v", area)
	}
	area, ok = wailsWindowWorkArea([]*application.Screen{primary, second}, nil, WindowRect{2000, 100, 500, 400}, "darwin")
	if !ok || area != want {
		t.Fatalf("fallback did not find actual window display: %v", area)
	}
	if _, ok = wailsWindowWorkArea(nil, nil, WindowRect{}, "linux"); ok {
		t.Fatal("invented a monitor")
	}
	rawGTK.ScaleFactor = 2
	rawGTK.PhysicalBounds, rawGTK.PhysicalWorkArea = rawGTK.Bounds, rawGTK.WorkArea
	if _, ok = wailsWindowWorkArea(nil, rawGTK, WindowRect{}, "linux"); ok {
		t.Fatal("accepted GTK's uncached full monitor as a work area")
	}
}

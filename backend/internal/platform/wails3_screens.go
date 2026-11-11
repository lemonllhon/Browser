package platform

import (
	"math"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Wails 3.1 reports Bounds and WorkArea in desktop DIP coordinates on every
// platform, including native Cocoa/GDK monitor origins on mixed-DPI desktops.
// Physical* rectangles are device pixels and must not be rescaled here.
func wailsDesktopRects(screen *application.Screen) (WindowRect, WindowRect) {
	if screen == nil {
		return WindowRect{}, WindowRect{}
	}
	convert := func(rect application.Rect) WindowRect { return WindowRect{rect.X, rect.Y, rect.Width, rect.Height} }
	return convert(screen.Bounds), convert(screen.WorkArea)
}

func WailsWindowWorkArea(app *application.App, window application.Window) (WindowRect, bool) {
	if window == nil {
		return WindowRect{}, false
	}
	current, _ := window.GetScreen()
	var screens []*application.Screen
	if app != nil && app.Screen != nil {
		screens = app.Screen.GetAll()
	}
	x, y := window.Position()
	w, h := window.Size()
	return wailsWindowWorkArea(screens, current, WindowRect{x, y, w, h}, runtime.GOOS)
}

func wailsWindowWorkArea(screens []*application.Screen, current *application.Screen, window WindowRect, goos string) (WindowRect, bool) {
	for _, screen := range screens {
		if screen == nil || current == nil {
			continue
		}
		bounds, area := wailsDesktopRects(screen)
		// Linux GetScreen uses the window ID as screen ID and returns monitor
		// geometry, not the panel-excluding work area. Match native geometry.
		match := goos != "linux" && current.ID != "" && current.ID == screen.ID
		if goos == "linux" {
			raw := current.Bounds
			match = bounds == (WindowRect{raw.X, raw.Y, raw.Width, raw.Height})
		}
		if match && area.Width > 0 && area.Height > 0 {
			return area, true
		}
	}
	if len(screens) > 0 {
		return wailsWorkAreaForRect(screens, window)
	}
	// GTK's per-window screen has neither reliable Physical* scaling nor a
	// panel-excluding work area. Wait for the cached monitor list instead.
	if goos == "linux" {
		return WindowRect{}, false
	}
	_, area := wailsDesktopRects(current)
	return area, area.Width > 0 && area.Height > 0
}

func WailsWorkAreaForRect(app *application.App, rect WindowRect) (WindowRect, bool) {
	if app == nil || app.Screen == nil {
		return WindowRect{}, false
	}
	return wailsWorkAreaForRect(app.Screen.GetAll(), rect)
}

func wailsWorkAreaForRect(screens []*application.Screen, rect WindowRect) (WindowRect, bool) {
	var best WindowRect
	bestOverlap, bestDistance := -1, math.Inf(1)
	for _, screen := range screens {
		bounds, area := wailsDesktopRects(screen)
		if area.Width <= 0 || area.Height <= 0 {
			continue
		}
		overlap := max(0, min(rect.Left+rect.Width, bounds.Left+bounds.Width)-max(rect.Left, bounds.Left)) * max(0, min(rect.Top+rect.Height, bounds.Top+bounds.Height)-max(rect.Top, bounds.Top))
		x, y := rect.Left+rect.Width/2, rect.Top+rect.Height/2
		dx := float64(max(bounds.Left-x, max(0, x-bounds.Left-bounds.Width)))
		dy := float64(max(bounds.Top-y, max(0, y-bounds.Top-bounds.Height)))
		distance := dx*dx + dy*dy
		if overlap > bestOverlap || (overlap == bestOverlap && distance < bestDistance) {
			best, bestOverlap, bestDistance = area, overlap, distance
		}
	}
	return best, bestOverlap >= 0
}

package backend

import "trace-browser/backend/internal/platform"

func (a *App) windowSyncAllWorkAreas() []workAreaRect {
	if geometry, ok := a.appRuntime().(platform.ScreenGeometry); ok {
		areas := make([]workAreaRect, 0)
		for _, area := range geometry.GetScreenWorkAreas() {
			areas = append(areas, workAreaRect(area))
		}
		// An empty Wails screen list is unavailable, not a fictitious 1280x800 monitor.
		return normalizedWindowSyncWorkAreas(areas)
	}
	return allWorkAreas()
}

func (a *App) windowSyncLogicalRect(rect workAreaRect) workAreaRect {
	if geometry, ok := a.appRuntime().(platform.ScreenGeometry); ok {
		if converted, ok := geometry.WindowRectToLogical(platform.WindowRect(rect)); ok {
			return workAreaRect(converted)
		}
	}
	return rect
}

func (a *App) windowSyncPhysicalRect(rect workAreaRect) (workAreaRect, bool) {
	if geometry, ok := a.appRuntime().(platform.ScreenGeometry); ok {
		converted, valid := geometry.WindowRectToPhysical(platform.WindowRect(rect))
		return workAreaRect(converted), valid
	}
	return workAreaRect{}, false
}

// The point from a Wails window is logical; never pass it to MonitorFromPoint,
// which consumes physical coordinates on Windows.
func (a *App) windowSyncWorkAreaForLogicalPoint(x, y int) workAreaRect {
	areas := a.windowSyncAllWorkAreas()
	best, distance := workAreaRect{}, int64(-1)
	for _, area := range areas {
		dx := int64(maxInt(area.Left-x, maxInt(0, x-area.Left-area.Width)))
		dy := int64(maxInt(area.Top-y, maxInt(0, y-area.Top-area.Height)))
		d := dx*dx + dy*dy
		if distance < 0 || d < distance {
			best, distance = area, d
		}
	}
	if distance >= 0 {
		return best
	}
	return workAreaRect{}
}

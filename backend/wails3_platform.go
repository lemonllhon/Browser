package backend

import (
	"trace-browser/backend/internal/platform"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type Wails3RuntimeHandle struct {
	runtime *platform.Wails3Runtime
}

func WailsWindowWorkArea(app *application.App, window application.Window) (int, int, int, int, bool) {
	area, ok := platform.WailsWindowWorkArea(app, window)
	return area.Left, area.Top, area.Width, area.Height, ok
}

func WailsWorkAreaForRect(app *application.App, x, y, width, height int) (int, int, int, int, bool) {
	area, ok := platform.WailsWorkAreaForRect(app, platform.WindowRect{Left: x, Top: y, Width: width, Height: height})
	return area.Left, area.Top, area.Width, area.Height, ok
}

func ConfigureWails3Runtime(app *App, wailsApp *application.App, window application.Window) *Wails3RuntimeHandle {
	runtime := platform.NewWails3Runtime(wailsApp, window)
	if app != nil {
		app.useRuntime(runtime)
	}
	return &Wails3RuntimeHandle{runtime: runtime}
}

func (h *Wails3RuntimeHandle) SetWindow(window application.Window) {
	if h == nil || h.runtime == nil {
		return
	}
	h.runtime.SetWindow(window)
}

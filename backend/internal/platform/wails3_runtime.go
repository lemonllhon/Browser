package platform

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Wails3Runtime adapts the Wails3 application/window APIs to the project platform boundary.
type Wails3Runtime struct {
	mu     sync.RWMutex
	app    *application.App
	window application.Window
}

func NewWails3Runtime(app *application.App, window application.Window) *Wails3Runtime {
	return &Wails3Runtime{
		app:    app,
		window: window,
	}
}

func (r *Wails3Runtime) SetWindow(window application.Window) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.window = window
	r.mu.Unlock()
}

func (r *Wails3Runtime) LogFatal(ctx context.Context, message string) {
	if r != nil && r.app != nil {
		r.app.Logger.Error(message)
		r.app.Quit()
		return
	}
	log.Fatal(message)
}

func (r *Wails3Runtime) EmitEvent(ctx context.Context, eventName string, optionalData ...any) {
	if r == nil || r.app == nil {
		return
	}
	r.app.Event.Emit(eventName, optionalData...)
}

func (r *Wails3Runtime) Quit(ctx context.Context) {
	if r == nil || r.app == nil {
		return
	}
	r.app.Quit()
}

// CloseWindowAndWait closes the main window and waits until it is destroyed.
// See the Runtime interface comment for why this is required before Quit.
func (r *Wails3Runtime) CloseWindowAndWait(ctx context.Context) {
	window := r.currentWindow()
	if window == nil {
		return
	}
	window.Close()
	const closeWaitTimeout = 3 * time.Second
	deadline := time.Now().Add(closeWaitTimeout)
	for time.Now().Before(deadline) {
		if !window.IsVisible() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	log.Println("[Wails3] 主窗口关闭等待超时，继续退出流程")
}

func (r *Wails3Runtime) OpenExternalURL(ctx context.Context, url string) {
	if r == nil || r.app == nil {
		return
	}
	_ = r.app.Browser.OpenURL(url)
}

func (r *Wails3Runtime) OpenFileDialog(ctx context.Context, options OpenDialogOptions) (string, error) {
	if r == nil || r.app == nil {
		return "", errors.New("wails3 application is not initialized")
	}
	return r.app.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		CanChooseFiles:                  true,
		CanChooseDirectories:            false,
		CanCreateDirectories:            options.CanCreateDirectories,
		ShowHiddenFiles:                 options.ShowHiddenFiles,
		ResolvesAliases:                 options.ResolvesAliases,
		TreatsFilePackagesAsDirectories: options.TreatPackagesAsDirectories,
		Filters:                         wails3FileFilters(options.Filters),
		Window:                          r.currentWindow(),
		Title:                           options.Title,
		Directory:                       options.DefaultDirectory,
	}).PromptForSingleSelection()
}

func (r *Wails3Runtime) OpenDirectoryDialog(ctx context.Context, options OpenDialogOptions) (string, error) {
	if r == nil || r.app == nil {
		return "", errors.New("wails3 application is not initialized")
	}
	return r.app.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		CanChooseFiles:                  false,
		CanChooseDirectories:            true,
		CanCreateDirectories:            options.CanCreateDirectories,
		ShowHiddenFiles:                 options.ShowHiddenFiles,
		ResolvesAliases:                 options.ResolvesAliases,
		TreatsFilePackagesAsDirectories: options.TreatPackagesAsDirectories,
		Filters:                         wails3FileFilters(options.Filters),
		Window:                          r.currentWindow(),
		Title:                           options.Title,
		Directory:                       options.DefaultDirectory,
	}).PromptForSingleSelection()
}

func (r *Wails3Runtime) SaveFileDialog(ctx context.Context, options SaveDialogOptions) (string, error) {
	if r == nil || r.app == nil {
		return "", errors.New("wails3 application is not initialized")
	}
	return r.app.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		CanCreateDirectories:            options.CanCreateDirectories,
		ShowHiddenFiles:                 options.ShowHiddenFiles,
		TreatsFilePackagesAsDirectories: options.TreatPackagesAsDirectories,
		Title:                           options.Title,
		Directory:                       options.DefaultDirectory,
		Filename:                        options.DefaultFilename,
		Filters:                         wails3FileFilters(options.Filters),
		Window:                          r.currentWindow(),
	}).PromptForSingleSelection()
}

func (r *Wails3Runtime) IsWindowNormal(ctx context.Context) bool {
	window := r.currentWindow()
	if window == nil {
		return false
	}
	return !window.IsMinimised() && !window.IsMaximised() && !window.IsFullscreen()
}

func (r *Wails3Runtime) IsWindowMaximised(ctx context.Context) bool {
	window := r.currentWindow()
	if window == nil {
		return false
	}
	return window.IsMaximised()
}

func (r *Wails3Runtime) IsWindowMinimised(ctx context.Context) bool {
	window := r.currentWindow()
	if window == nil {
		return false
	}
	return window.IsMinimised()
}

func (r *Wails3Runtime) GetWindowSize(ctx context.Context) (int, int) {
	window := r.currentWindow()
	if window == nil {
		return 0, 0
	}
	return window.Size()
}

func (r *Wails3Runtime) GetWindowPosition(ctx context.Context) (int, int) {
	window := r.currentWindow()
	if window == nil {
		return 0, 0
	}
	return window.Position()
}

func (r *Wails3Runtime) GetWindowWorkArea(ctx context.Context) (int, int, int, int, bool) {
	window := r.currentWindow()
	if window == nil {
		return 0, 0, 0, 0, false
	}
	screen, err := window.GetScreen()
	if err != nil || screen == nil || screen.WorkArea.Width <= 0 || screen.WorkArea.Height <= 0 {
		return 0, 0, 0, 0, false
	}
	area := screen.WorkArea
	return area.X, area.Y, area.Width, area.Height, true
}

func (r *Wails3Runtime) GetScreenWorkAreas() []WindowRect {
	if r == nil || r.app == nil || r.app.Screen == nil {
		return nil
	}
	areas := make([]WindowRect, 0)
	for _, screen := range r.app.Screen.GetAll() {
		if screen != nil && screen.WorkArea.Width > 0 && screen.WorkArea.Height > 0 {
			area := screen.WorkArea
			areas = append(areas, WindowRect{area.X, area.Y, area.Width, area.Height})
		}
	}
	return areas
}

func (r *Wails3Runtime) WindowRectToPhysical(rect WindowRect) (WindowRect, bool) {
	if r == nil || r.app == nil || r.app.Screen == nil || len(r.app.Screen.GetAll()) == 0 {
		return WindowRect{}, false
	}
	area := r.app.Screen.DipToPhysicalRect(application.Rect{X: rect.Left, Y: rect.Top, Width: rect.Width, Height: rect.Height})
	return WindowRect{area.X, area.Y, area.Width, area.Height}, true
}

func (r *Wails3Runtime) WindowRectToLogical(rect WindowRect) (WindowRect, bool) {
	if r == nil || r.app == nil || r.app.Screen == nil || len(r.app.Screen.GetAll()) == 0 {
		return WindowRect{}, false
	}
	area := r.app.Screen.PhysicalToDipRect(application.Rect{X: rect.Left, Y: rect.Top, Width: rect.Width, Height: rect.Height})
	return WindowRect{area.X, area.Y, area.Width, area.Height}, true
}

func (r *Wails3Runtime) HideWindow(ctx context.Context) {
	window := r.currentWindow()
	if window != nil {
		window.Hide()
	}
}

func (r *Wails3Runtime) MinimiseWindow(ctx context.Context) {
	window := r.currentWindow()
	if window != nil {
		window.Minimise()
	}
}

func (r *Wails3Runtime) currentWindow() application.Window {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.window
}

func wails3FileFilters(filters []FileFilter) []application.FileFilter {
	if len(filters) == 0 {
		return nil
	}
	out := make([]application.FileFilter, 0, len(filters))
	for _, filter := range filters {
		out = append(out, application.FileFilter{
			DisplayName: filter.DisplayName,
			Pattern:     filter.Pattern,
		})
	}
	return out
}

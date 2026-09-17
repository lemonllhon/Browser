package platform

import "context"

// WindowRect uses desktop coordinates. ScreenGeometry keeps Wails logical
// coordinates separate from the physical pixels required by native Windows APIs.
type WindowRect struct {
	Left, Top, Width, Height int
}

type ScreenGeometry interface {
	GetScreenWorkAreas() []WindowRect
	WindowRectToPhysical(WindowRect) (WindowRect, bool)
	WindowRectToLogical(WindowRect) (WindowRect, bool)
}

// FileFilter defines a selectable file type in open/save dialogs.
type FileFilter struct {
	DisplayName string
	Pattern     string
}

// OpenDialogOptions contains the common options used by file and directory open dialogs.
type OpenDialogOptions struct {
	DefaultDirectory           string
	DefaultFilename            string
	Title                      string
	Filters                    []FileFilter
	ShowHiddenFiles            bool
	CanCreateDirectories       bool
	ResolvesAliases            bool
	TreatPackagesAsDirectories bool
}

// SaveDialogOptions contains the options used by save dialogs.
type SaveDialogOptions struct {
	DefaultDirectory           string
	DefaultFilename            string
	Title                      string
	Filters                    []FileFilter
	ShowHiddenFiles            bool
	CanCreateDirectories       bool
	TreatPackagesAsDirectories bool
}

// Runtime is the narrow platform boundary used by business services.
type Runtime interface {
	LogFatal(ctx context.Context, message string)
	EmitEvent(ctx context.Context, eventName string, optionalData ...any)
	Quit(ctx context.Context)
	// CloseWindowAndWait closes the main window and waits until it is fully
	// destroyed. Wails3's App.Quit cleanup closes windows asynchronously and
	// detaches the window registry before those events are processed, which
	// leaves the window alive and produces a "Window #N not found" message
	// storm that can stall the process exit. Closing and waiting first makes
	// the cleanup path a no-op for an already-destroyed window.
	CloseWindowAndWait(ctx context.Context)
	OpenExternalURL(ctx context.Context, url string)
	OpenFileDialog(ctx context.Context, options OpenDialogOptions) (string, error)
	OpenDirectoryDialog(ctx context.Context, options OpenDialogOptions) (string, error)
	SaveFileDialog(ctx context.Context, options SaveDialogOptions) (string, error)
	IsWindowNormal(ctx context.Context) bool
	IsWindowMaximised(ctx context.Context) bool
	IsWindowMinimised(ctx context.Context) bool
	GetWindowSize(ctx context.Context) (int, int)
	GetWindowPosition(ctx context.Context) (int, int)
	GetWindowWorkArea(ctx context.Context) (left int, top int, width int, height int, ok bool)
	HideWindow(ctx context.Context)
	MinimiseWindow(ctx context.Context)
}

var defaultRuntime Runtime

func DefaultRuntime() Runtime {
	if defaultRuntime == nil {
		return noopRuntime{}
	}
	return defaultRuntime
}

func SetDefaultRuntime(runtime Runtime) {
	if runtime != nil {
		defaultRuntime = runtime
	}
}

type noopRuntime struct{}

func (noopRuntime) LogFatal(ctx context.Context, message string) {}

func (noopRuntime) EmitEvent(ctx context.Context, eventName string, optionalData ...any) {}

func (noopRuntime) Quit(ctx context.Context) {}

func (noopRuntime) CloseWindowAndWait(ctx context.Context) {}

func (noopRuntime) OpenExternalURL(ctx context.Context, url string) {}

func (noopRuntime) OpenFileDialog(ctx context.Context, options OpenDialogOptions) (string, error) {
	return "", nil
}

func (noopRuntime) OpenDirectoryDialog(ctx context.Context, options OpenDialogOptions) (string, error) {
	return "", nil
}

func (noopRuntime) SaveFileDialog(ctx context.Context, options SaveDialogOptions) (string, error) {
	return "", nil
}

func (noopRuntime) IsWindowNormal(ctx context.Context) bool {
	return false
}

func (noopRuntime) IsWindowMaximised(ctx context.Context) bool {
	return false
}

func (noopRuntime) IsWindowMinimised(ctx context.Context) bool {
	return false
}

func (noopRuntime) GetWindowSize(ctx context.Context) (int, int) {
	return 0, 0
}

func (noopRuntime) GetWindowPosition(ctx context.Context) (int, int) {
	return 0, 0
}

func (noopRuntime) GetWindowWorkArea(ctx context.Context) (int, int, int, int, bool) {
	return 0, 0, 0, 0, false
}

func (noopRuntime) HideWindow(ctx context.Context) {}

func (noopRuntime) MinimiseWindow(ctx context.Context) {}

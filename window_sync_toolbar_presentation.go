package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"trace-browser/backend"
)

// A toolbar is constructed hidden on every platform. The React paint handshake
// is the only path that reveals it; navigation completion is too early.
func windowSyncToolbarWindowOptions(cfg backend.WindowSyncToolbarConfig, width, height int, script string) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Name:             wails3WindowSyncToolbarName,
		Zoom:             1,
		Title:            "窗口同步",
		Hidden:           true,
		Width:            width,
		Height:           height,
		MinWidth:         300,
		MinHeight:        cfg.Height,
		MaxWidth:         wails3WindowSyncToolbarExpandedWidth,
		MaxHeight:        wails3WindowSyncToolbarExpandedHeight,
		DisableResize:    true,
		Frameless:        true,
		AlwaysOnTop:      true,
		BackgroundType:   application.BackgroundTypeTransparent,
		BackgroundColour: application.NewRGBA(245, 247, 250, 0),
		InitialPosition:  application.WindowXY,
		X:                cfg.X,
		Y:                cfg.Y,
		URL:              "/?toolbar=1",
		JS:               script,
		Mac: application.MacWindow{
			Backdrop:      application.MacBackdropTransparent,
			DisableShadow: true,
		},
		Windows: application.WindowsWindow{
			DisableFramelessWindowDecorations: true,
			HiddenOnTaskbar:                   true,
			// DirectComposition alpha; layered HWNDs flatten WebView edges to white.
			ExStyle: 0x00200000 | 0x00010000 | 0x00000080 | 0x00000008,
		},
		MinimiseButtonState:   application.ButtonHidden,
		MaximiseButtonState:   application.ButtonHidden,
		CloseButtonState:      application.ButtonHidden,
		FullscreenButtonState: application.ButtonHidden,
	}
}

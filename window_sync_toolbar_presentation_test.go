package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"testing"
	"trace-browser/backend"
)

func TestWindowSyncToolbarStartsHiddenWithCompositedEdges(t *testing.T) {
	options := windowSyncToolbarWindowOptions(backend.WindowSyncToolbarConfig{Width: 300, Height: 44, X: 100, Y: 80}, 300, 44, "config")
	if !options.Hidden || !options.Frameless || options.BackgroundType != application.BackgroundTypeTransparent || options.BackgroundColour.Alpha != 0 {
		t.Fatal("toolbar can flash a frame or opaque canvas before frontend paint")
	}
	if options.Windows.ExStyle&0x00080000 != 0 || options.Windows.ExStyle&0x00200000 == 0 {
		t.Fatal("layered HWND replaces fractional WebView alpha with a jagged binary edge")
	}
	if options.Mac.Backdrop != application.MacBackdropTransparent {
		t.Fatal("macOS WebView canvas must also be transparent")
	}
}

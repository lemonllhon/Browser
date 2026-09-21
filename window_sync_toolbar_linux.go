//go:build linux && cgo && !android && !server

package main

/*
#cgo !gtk3 pkg-config: gtk4
#cgo gtk3 pkg-config: gtk+-3.0
#cgo LDFLAGS: -lm
#include "window_sync_toolbar_linux.h"
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

func updateWindowSyncToolbarClip(window application.Window, bounds func() (int, int)) error {
	return application.InvokeSyncWithError(func() error {
		width, height := bounds()
		handle := window.NativeWindow()
		if handle != nil && width > 0 && height > 0 {
			C.trace_sync_toolbar_clip((*C.GtkWindow)(handle), C.int(width), C.int(height))
		}
		return nil
	})
}

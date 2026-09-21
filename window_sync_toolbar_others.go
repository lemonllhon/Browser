//go:build !windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// macOS/Linux use their transparent compositor; no HWND region is needed.
func updateWindowSyncToolbarClip(_ application.Window, _ func() (int, int)) error { return nil }

//go:build !windows && !darwin && !linux

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// Reserved for targets outside the supported desktop platforms.
func updateWindowSyncToolbarClip(_ application.Window, _ func() (int, int)) error { return nil }

//go:build windows

package main

import (
	"fmt"
	"math"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

var (
	toolbarUser32             = windows.NewLazySystemDLL("user32.dll")
	toolbarGDI32              = windows.NewLazySystemDLL("gdi32.dll")
	toolbarGetClientRect      = toolbarUser32.NewProc("GetClientRect")
	toolbarGetDPI             = toolbarUser32.NewProc("GetDpiForWindow")
	toolbarSetWindowRgn       = toolbarUser32.NewProc("SetWindowRgn")
	toolbarCreateRoundRectRgn = toolbarGDI32.NewProc("CreateRoundRectRgn")
	toolbarGetWindowRgn       = toolbarUser32.NewProc("GetWindowRgn")
	toolbarEqualRgn           = toolbarGDI32.NewProc("EqualRgn")
	toolbarDeleteObject       = toolbarGDI32.NewProc("DeleteObject")
)

type toolbarNativeRect struct{ Left, Top, Right, Bottom int32 }

// A CSS border-radius does not shape the layered Windows HWND. Clip the native
// host as well, including its hit-test area, using the currently painted bounds.
func updateWindowSyncToolbarClip(window application.Window, bounds func() (int, int)) error {
	return application.InvokeSyncWithError(func() error {
		width, height := bounds()
		hwnd := uintptr(window.NativeWindow())
		if hwnd == 0 || width <= 0 || height <= 0 {
			return nil
		}
		var rect toolbarNativeRect
		if ok, _, err := toolbarGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); ok == 0 {
			return fmt.Errorf("read toolbar client bounds: %w", err)
		}
		dpi, _, _ := toolbarGetDPI.Call(hwnd)
		scale := float64(dpi) / 96
		if scale <= 0 {
			scale = 1
		}
		physicalWidth := min(int(rect.Right-rect.Left), int(math.Round(float64(width)*scale)))
		physicalHeight := min(int(rect.Bottom-rect.Top), int(math.Round(float64(height)*scale)))
		// The toolbar fixes WebView zoom at 1; match its 22 CSS-pixel corners
		// at the current monitor DPI without touching a not-yet-ready controller.
		diameter := min(physicalWidth, physicalHeight, int(math.Round(44*scale)))
		return setWindowSyncToolbarRegion(hwnd, physicalWidth, physicalHeight, diameter)
	})
}

func setWindowSyncToolbarRegion(hwnd uintptr, width, height, diameter int) error {
	if width <= 0 || height <= 0 {
		return nil
	}
	region, _, err := toolbarCreateRoundRectRgn.Call(0, 0, uintptr(width+1), uintptr(height+1), uintptr(diameter), uintptr(diameter))
	if region == 0 {
		return fmt.Errorf("create toolbar region: %w", err)
	}
	// Avoid a redundant SetWindowRgn and the window-position notifications it emits.
	current, _, _ := toolbarCreateRoundRectRgn.Call(0, 0, 1, 1, 0, 0)
	if current != 0 {
		kind, _, _ := toolbarGetWindowRgn.Call(hwnd, current)
		equal, _, _ := toolbarEqualRgn.Call(current, region)
		toolbarDeleteObject.Call(current)
		if kind != 0 && equal != 0 {
			toolbarDeleteObject.Call(region)
			return nil
		}
	}
	if ok, _, err := toolbarSetWindowRgn.Call(hwnd, region, 1); ok == 0 {
		toolbarDeleteObject.Call(region)
		return fmt.Errorf("set toolbar region: %w", err)
	}
	// On success Windows owns the region and releases it when replaced/destroyed.
	return nil
}

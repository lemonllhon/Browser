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
	toolbarGetWindowLong      = toolbarUser32.NewProc("GetWindowLongW")
	toolbarSetWindowLong      = toolbarUser32.NewProc("SetWindowLongW")
	toolbarSetWindowPos       = toolbarUser32.NewProc("SetWindowPos")
	toolbarGetDPI             = toolbarUser32.NewProc("GetDpiForWindow")
	toolbarSetWindowRgn       = toolbarUser32.NewProc("SetWindowRgn")
	toolbarCreateRoundRectRgn = toolbarGDI32.NewProc("CreateRoundRectRgn")
	toolbarGetWindowRgn       = toolbarUser32.NewProc("GetWindowRgn")
	toolbarEqualRgn           = toolbarGDI32.NewProc("EqualRgn")
	toolbarDeleteObject       = toolbarGDI32.NewProc("DeleteObject")
)

type toolbarNativeRect struct{ Left, Top, Right, Bottom int32 }

// WebView supplies the antialiased alpha edge through DirectComposition. The
// native region is only a loose hit-test/animation guard, outside that edge.
func updateWindowSyncToolbarClip(window application.Window, bounds func() (int, int)) error {
	return application.InvokeSyncWithError(func() error {
		width, height := bounds()
		hwnd := uintptr(window.NativeWindow())
		if hwnd == 0 || width <= 0 || height <= 0 {
			return nil
		}
		if err := prepareWindowSyncToolbarComposition(hwnd); err != nil {
			return err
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

// Wails creates an OVERLAPPEDWINDOW first, even for a frameless webview. Remove
// its caption while hidden without SetFrameless(), which also sets WS_VISIBLE.
func prepareWindowSyncToolbarComposition(hwnd uintptr) error {
	const (
		gwlStyle   = ^uintptr(15)
		gwlExStyle = ^uintptr(19)
	)
	oldStyle, _, _ := toolbarGetWindowLong.Call(hwnd, gwlStyle)
	oldEx, _, _ := toolbarGetWindowLong.Call(hwnd, gwlExStyle)
	style := (uint32(oldStyle) &^ uint32(0x00C00000|0x00040000|0x00080000|0x00030000)) | 0x80000000
	exStyle := (uint32(oldEx) &^ uint32(0x00080000|0x00000020)) | 0x00200000
	if style == uint32(oldStyle) && exStyle == uint32(oldEx) {
		return nil
	}
	toolbarSetWindowLong.Call(hwnd, gwlStyle, uintptr(style))
	toolbarSetWindowLong.Call(hwnd, gwlExStyle, uintptr(exStyle))
	if ok, _, err := toolbarSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, 0x0037); ok == 0 {
		return fmt.Errorf("prepare toolbar alpha composition: %w", err)
	}
	return nil
}

func setWindowSyncToolbarRegion(hwnd uintptr, width, height, diameter int) error {
	if width <= 0 || height <= 0 {
		return nil
	}
	// Retain a 2-physical-pixel band beyond the CSS curve. Cutting at the curve
	// itself discards fractional-alpha pixels and produces visible stair steps.
	guardDiameter := max(0, diameter-4)
	region, _, err := toolbarCreateRoundRectRgn.Call(0, 0, uintptr(width+1), uintptr(height+1), uintptr(guardDiameter), uintptr(guardDiameter))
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

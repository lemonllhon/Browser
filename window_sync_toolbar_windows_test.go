//go:build windows

package main

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowSyncToolbarNativeRegion(t *testing.T) {
	// A real but hidden HWND checks the Windows clipping/hit-test geometry;
	// browser screenshots alone cannot detect an opaque WebView host rectangle.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := windows.UTF16PtrFromString("STATIC")
	createWindow := toolbarUser32.NewProc("CreateWindowExW")
	destroyWindow := toolbarUser32.NewProc("DestroyWindow")
	setWindowPos := toolbarUser32.NewProc("SetWindowPos")
	pointInRegion := toolbarGDI32.NewProc("PtInRegion")
	getRegionBox := toolbarGDI32.NewProc("GetRgnBox")
	const wsPopup = 0x80000000
	hwnd, _, err := createWindow.Call(0x00200000, uintptr(unsafe.Pointer(class)), 0, wsPopup, 0, 0, 1760, 880, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatalf("create hidden native toolbar: %v", err)
	}
	defer destroyWindow.Call(hwnd)
	if err := prepareWindowSyncToolbarComposition(hwnd); err != nil {
		t.Fatal(err)
	}
	style, _, _ := toolbarGetWindowLong.Call(hwnd, ^uintptr(15))
	ex, _, _ := toolbarGetWindowLong.Call(hwnd, ^uintptr(19))
	if uint32(style)&0x10000000 != 0 {
		t.Fatal("native preparation made hidden toolbar visible")
	}
	if uint32(style)&0x00C00000 != 0 || uint32(ex)&0x00080000 != 0 || uint32(ex)&0x00200000 == 0 {
		t.Fatalf("wrong native styles: %x / %x", style, ex)
	}
	for _, tc := range []struct {
		name                    string
		width, height, diameter int
	}{
		{"capsule 100 percent", 300, 44, 44},
		{"capsule 150 percent", 450, 66, 66},
		{"capsule 200 percent", 600, 88, 88},
		{"expanded tools", 880, 44, 44},
		{"expanded panel", 880, 440, 44},
		{"panel 150 percent", 1320, 660, 66},
		{"mid animation", 533, 217, 44},
		{"collapsed again", 300, 44, 44},
	} {
		t.Log(tc.name)
		func() {
			// Keep the host larger than the painted capsule, like the animation does.
			setWindowPos.Call(hwnd, 0, 0, 0, 1760, 880, 0x0014)
			if err := setWindowSyncToolbarRegion(hwnd, tc.width, tc.height, tc.diameter); err != nil {
				t.Fatal(err)
			}
			// Exercise the redundant-region guard too.
			if err := setWindowSyncToolbarRegion(hwnd, tc.width, tc.height, tc.diameter); err != nil {
				t.Fatal(err)
			}
			region, _, _ := toolbarCreateRoundRectRgn.Call(0, 0, 1, 1, 0, 0)
			defer toolbarDeleteObject.Call(region)
			if kind, _, err := toolbarGetWindowRgn.Call(hwnd, region); kind == 0 {
				t.Fatalf("read applied HWND region: %v", err)
			}
			var box toolbarNativeRect
			getRegionBox.Call(region, uintptr(unsafe.Pointer(&box)))
			if box.Right != int32(tc.width) || box.Bottom != int32(tc.height) {
				t.Fatalf("wrong region bounds: %+v", box)
			}
			for _, p := range [][2]int{{0, 0}, {tc.width - 1, 0}, {0, tc.height - 1}, {tc.width - 1, tc.height - 1}, {tc.width + 10, tc.height / 2}, {tc.width / 2, tc.height + 10}} {
				if inside, _, _ := pointInRegion.Call(region, uintptr(p[0]), uintptr(p[1])); inside != 0 {
					t.Errorf("outside point %v remains opaque/clickable", p)
				}
			}
			for _, p := range [][2]int{{tc.width / 2, 0}, {0, tc.height / 2}, {tc.width - 1, tc.height / 2}, {tc.width / 2, tc.height - 1}, {tc.width / 2, tc.height / 2}} {
				if inside, _, _ := pointInRegion.Call(region, uintptr(p[0]), uintptr(p[1])); inside == 0 {
					t.Errorf("content point %v clipped", p)
				}
			}
		}()
	}
}

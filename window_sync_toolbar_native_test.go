//go:build (darwin || linux) && cgo && window_sync_native_test && !ios && !android && !server

package main

import "testing"

func TestWindowSyncToolbarNativeClipGeometry(t *testing.T) {
	for _, size := range [][2]int{{300, 44}, {880, 44}, {880, 440}, {533, 217}, {300, 44}} {
		w, h := float64(size[0]), float64(size[1])
		for _, p := range [][2]float64{{0.5, 0.5}, {w - 0.5, 0.5}, {0.5, h - 0.5}, {w - 0.5, h - 0.5}, {w + 10, h / 2}, {w / 2, h + 10}} {
			if windowSyncToolbarNativeContains(size[0], size[1], p[0], p[1]) {
				t.Errorf("%v: outside point %v remains in native mask", size, p)
			}
		}
		for _, p := range [][2]float64{{w / 2, 0.5}, {0.5, h / 2}, {w - 0.5, h / 2}, {w / 2, h - 0.5}, {w / 2, h / 2}} {
			if !windowSyncToolbarNativeContains(size[0], size[1], p[0], p[1]) {
				t.Errorf("%v: content point %v clipped", size, p)
			}
		}
	}
}

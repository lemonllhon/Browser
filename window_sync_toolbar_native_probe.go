//go:build (darwin || linux) && cgo && window_sync_native_test && !ios && !android && !server

package main

/*
#cgo darwin LDFLAGS: -framework CoreGraphics
#cgo linux pkg-config: cairo
#cgo linux LDFLAGS: -lm
#include "window_sync_toolbar_geometry.h"

// Use the same native path/region constructors as the production masks.
// This probe is compiled only by the platform-test build tag.
static int trace_sync_toolbar_contains(int width, int height, double x, double y) {
#ifdef __APPLE__
    CGPathRef path = trace_sync_toolbar_path(0, 0, width, height);
    int contains = CGPathContainsPoint(path, NULL, CGPointMake(x, y), false);
    CGPathRelease(path);
    return contains;
#else
    cairo_region_t *region = trace_sync_toolbar_region(width, height);
    int contains = cairo_region_contains_point(region, (int)floor(x), (int)floor(y));
    cairo_region_destroy(region);
    return contains;
#endif
}
*/
import "C"

func windowSyncToolbarNativeContains(width, height int, x, y float64) bool {
	return C.trace_sync_toolbar_contains(C.int(width), C.int(height), C.double(x), C.double(y)) != 0
}

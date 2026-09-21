//go:build darwin && !ios && !server

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework QuartzCore
#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#include "window_sync_toolbar_geometry.h"

static void traceSyncToolbarClip(void *handle, double width, double height) {
    NSWindow *window = (NSWindow *)handle;
    NSView *view = window.contentView;
    if (!view) return;
    window.opaque = NO;
    window.backgroundColor = NSColor.clearColor;
    window.hasShadow = NO;
    view.wantsLayer = YES;
    CALayer *layer = view.layer;
    CGRect bounds = layer.bounds;
    width = MIN(width, bounds.size.width);
    height = MIN(height, bounds.size.height);
    if (width <= 0 || height <= 0) return;

    // CSS coordinates start at the top left; an unflipped AppKit layer starts
    // at the bottom left. All values are points; Retina scaling is automatic.
    CGFloat y = layer.geometryFlipped ? CGRectGetMinY(bounds) : CGRectGetMaxY(bounds) - height;
    CGPathRef path = trace_sync_toolbar_path(CGRectGetMinX(bounds), y, width, height);
    [CATransaction begin];
    [CATransaction setDisableActions:YES];
    CAShapeLayer *mask = [layer.mask isKindOfClass:CAShapeLayer.class] ? (CAShapeLayer *)layer.mask : [CAShapeLayer layer];
    mask.frame = bounds;
    mask.contentsScale = window.backingScaleFactor;
    mask.path = path;
    layer.mask = mask;
    [CATransaction commit];
    CGPathRelease(path);
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

func updateWindowSyncToolbarClip(window application.Window, bounds func() (int, int)) error {
	return application.InvokeSyncWithError(func() error {
		width, height := bounds()
		handle := window.NativeWindow()
		if handle != nil && width > 0 && height > 0 {
			C.traceSyncToolbarClip(handle, C.double(width), C.double(height))
		}
		return nil
	})
}

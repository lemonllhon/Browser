#ifndef TRACE_WINDOW_SYNC_TOOLBAR_GEOMETRY_H
#define TRACE_WINDOW_SYNC_TOOLBAR_GEOMETRY_H

#ifdef __APPLE__
#include <CoreGraphics/CoreGraphics.h>
#include <math.h>

static CGPathRef trace_sync_toolbar_path(double x, double y, double width, double height) {
    double radius = fmin(22.0, fmin(width, height) / 2.0);
    return CGPathCreateWithRoundedRect(CGRectMake(x, y, width, height), radius, radius, NULL);
}
#else
#include <cairo.h>
#include <math.h>

// Logical coordinates; GTK/GDK apply monitor scaling for X11 and Wayland.
static cairo_region_t *trace_sync_toolbar_region(int width, int height) {
    cairo_region_t *region = cairo_region_create();
    double radius = fmin(22.0, fmin(width, height) / 2.0);
    for (int y = 0; y < height; y++) {
        double edge = fmin(y + 0.5, height - y - 0.5);
        int inset = 0;
        if (edge < radius) {
            double dy = radius - edge;
            inset = (int)ceil(radius - sqrt(fmax(0.0, radius * radius - dy * dy)) - 0.5);
        }
        cairo_rectangle_int_t row = {inset, y, (int)fmax(0, width - 2 * inset), 1};
        cairo_region_union_rectangle(region, &row);
    }
    return region;
}
#endif
#endif

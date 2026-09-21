#ifndef TRACE_WINDOW_SYNC_TOOLBAR_LINUX_H
#define TRACE_WINDOW_SYNC_TOOLBAR_LINUX_H

#include <gtk/gtk.h>
#include <math.h>

#include "window_sync_toolbar_geometry.h"

#if GTK_MAJOR_VERSION >= 4

typedef struct { GtkWidget parent; GtkWidget *child; int width, height; } TraceSyncClipBin;
typedef struct { GtkWidgetClass parent_class; } TraceSyncClipBinClass;
G_DEFINE_TYPE(TraceSyncClipBin, trace_sync_clip_bin, GTK_TYPE_WIDGET)

static void trace_sync_clip_snapshot(GtkWidget *widget, GtkSnapshot *snapshot) {
    TraceSyncClipBin *bin = (TraceSyncClipBin *)widget;
    float width = MIN(bin->width, gtk_widget_get_width(widget));
    float height = MIN(bin->height, gtk_widget_get_height(widget));
    if (!bin->child || width <= 0 || height <= 0) return;
    graphene_rect_t rect = GRAPHENE_RECT_INIT(0, 0, width, height);
    GskRoundedRect rounded;
    gsk_rounded_rect_init_from_rect(&rounded, &rect, MIN(22, MIN(width, height) / 2));
    gtk_snapshot_push_rounded_clip(snapshot, &rounded);
    gtk_widget_snapshot_child(widget, bin->child, snapshot);
    gtk_snapshot_pop(snapshot);
}

static void trace_sync_clip_dispose(GObject *object) {
    TraceSyncClipBin *bin = (TraceSyncClipBin *)object;
    if (bin->child) { gtk_widget_unparent(bin->child); bin->child = NULL; }
    G_OBJECT_CLASS(trace_sync_clip_bin_parent_class)->dispose(object);
}

static void trace_sync_clip_bin_class_init(TraceSyncClipBinClass *klass) {
    GTK_WIDGET_CLASS(klass)->snapshot = trace_sync_clip_snapshot;
    gtk_widget_class_set_layout_manager_type(GTK_WIDGET_CLASS(klass), GTK_TYPE_BIN_LAYOUT);
    G_OBJECT_CLASS(klass)->dispose = trace_sync_clip_dispose;
}

static void trace_sync_clip_bin_init(TraceSyncClipBin *bin) {
    gtk_widget_set_overflow(GTK_WIDGET(bin), GTK_OVERFLOW_HIDDEN);
}

// Install one scoped stylesheet per display, not one retained provider per frame.
static void trace_sync_toolbar_style(GtkWidget *window) {
    gtk_widget_add_css_class(window, "trace-window-sync-toolbar");
    GdkDisplay *display = gtk_widget_get_display(window);
    if (g_object_get_data(G_OBJECT(display), "trace-sync-toolbar-style")) return;
    GtkCssProvider *provider = gtk_css_provider_new();
    gtk_css_provider_load_from_data(provider,
        "window.trace-window-sync-toolbar { background-color: transparent; box-shadow: none; border: none; padding: 0; }", -1);
    gtk_style_context_add_provider_for_display(display, GTK_STYLE_PROVIDER(provider), GTK_STYLE_PROVIDER_PRIORITY_USER);
    g_object_set_data(G_OBJECT(display), "trace-sync-toolbar-style", GINT_TO_POINTER(1));
    g_object_unref(provider);
}

static TraceSyncClipBin *trace_sync_toolbar_wrap(GtkWindow *window) {
    GtkWidget *child = gtk_window_get_child(window);
    if (!child) return NULL;
    g_object_ref(child);
    gtk_window_set_child(window, NULL);
    TraceSyncClipBin *bin = g_object_new(trace_sync_clip_bin_get_type(), NULL);
    bin->child = child;
    gtk_widget_set_parent(child, GTK_WIDGET(bin));
    gtk_window_set_child(window, GTK_WIDGET(bin));
    g_object_unref(child);
    return bin;
}

#else

typedef struct { GtkBin parent; int width, height; } TraceSyncClipBin;
typedef struct { GtkBinClass parent_class; } TraceSyncClipBinClass;
G_DEFINE_TYPE(TraceSyncClipBin, trace_sync_clip_bin, GTK_TYPE_BIN)

static gboolean trace_sync_clip_draw(GtkWidget *widget, cairo_t *cr) {
    TraceSyncClipBin *bin = (TraceSyncClipBin *)widget;
    double width = MIN(bin->width, gtk_widget_get_allocated_width(widget));
    double height = MIN(bin->height, gtk_widget_get_allocated_height(widget));
    if (width <= 0 || height <= 0) return FALSE;
    double r = MIN(22, MIN(width, height) / 2);
    const double pi = 3.14159265358979323846;
    cairo_save(cr);
    cairo_new_sub_path(cr);
    cairo_arc(cr, width-r, r, r, -pi/2, 0);
    cairo_arc(cr, width-r, height-r, r, 0, pi/2);
    cairo_arc(cr, r, height-r, r, pi/2, pi);
    cairo_arc(cr, r, r, r, pi, 3*pi/2);
    cairo_close_path(cr);
    cairo_clip(cr);
    gboolean result = GTK_WIDGET_CLASS(trace_sync_clip_bin_parent_class)->draw(widget, cr);
    cairo_restore(cr);
    return result;
}

static void trace_sync_clip_bin_class_init(TraceSyncClipBinClass *klass) {
    GTK_WIDGET_CLASS(klass)->draw = trace_sync_clip_draw;
}

static void trace_sync_clip_bin_init(TraceSyncClipBin *bin) {
    gtk_widget_set_has_window(GTK_WIDGET(bin), FALSE);
}

static void trace_sync_toolbar_style(GtkWidget *window) {
    GtkStyleContext *context = gtk_widget_get_style_context(window);
    gtk_style_context_add_class(context, "trace-window-sync-toolbar");
    GtkCssProvider *provider = gtk_css_provider_new();
    gtk_css_provider_load_from_data(provider,
        ".trace-window-sync-toolbar { background-color: transparent; background-image: none; box-shadow: none; border: none; padding: 0; }", -1, NULL);
    gtk_style_context_add_provider(context, GTK_STYLE_PROVIDER(provider), GTK_STYLE_PROVIDER_PRIORITY_USER);
    g_object_unref(provider);
}

static TraceSyncClipBin *trace_sync_toolbar_wrap(GtkWindow *window) {
    GtkWidget *child = gtk_bin_get_child(GTK_BIN(window));
    if (!child) return NULL;
    g_object_ref(child);
    gtk_container_remove(GTK_CONTAINER(window), child);
    TraceSyncClipBin *bin = g_object_new(trace_sync_clip_bin_get_type(), NULL);
    gtk_container_add(GTK_CONTAINER(bin), child);
    gtk_container_add(GTK_CONTAINER(window), GTK_WIDGET(bin));
    gtk_widget_show(GTK_WIDGET(bin));
    g_object_unref(child);
    return bin;
}

#endif

static void trace_sync_toolbar_clip(GtkWindow *window, int width, int height) {
    if (!GTK_IS_WINDOW(window) || width <= 0 || height <= 0) return;
    TraceSyncClipBin *bin = g_object_get_data(G_OBJECT(window), "trace-sync-clip-bin");
    if (!bin) {
        bin = trace_sync_toolbar_wrap(window);
        if (!bin) return;
        g_object_set_data(G_OBJECT(window), "trace-sync-clip-bin", bin);
        trace_sync_toolbar_style(GTK_WIDGET(window));
    }
    bin->width = width;
    bin->height = height;
    gtk_widget_queue_draw(GTK_WIDGET(bin));
    cairo_region_t *region = trace_sync_toolbar_region(width, height);
#if GTK_MAJOR_VERSION >= 4
    GdkSurface *surface = gtk_native_get_surface(GTK_NATIVE(window));
    if (surface) gdk_surface_set_input_region(surface, region);
#else
    GdkWindow *surface = gtk_widget_get_window(GTK_WIDGET(window));
    if (surface) {
        // GTK3/X11 needs a native visual shape too; Wayland renders the clipped
        // alpha surface and uses the same input region through GDK.
        // Cairo draws the antialiased edge; this region only controls input.
        // A visual GDK region would quantize the edge back into whole pixels.
        gdk_window_shape_combine_region(surface, NULL, 0, 0);
        gdk_window_input_shape_combine_region(surface, region, 0, 0);
    }
#endif
    cairo_region_destroy(region);
}

#endif

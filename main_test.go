package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortableSingleInstanceIDUsesDirectory(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "A")
	b := filepath.Join(root, "B")
	if appSingleInstanceID(a, false) != appSingleInstanceID(b, false) {
		t.Fatal("regular starts should share the original application ID")
	}
	if appSingleInstanceID(a, true) == appSingleInstanceID(b, true) {
		t.Fatal("separate portable directories should have separate IDs")
	}
	if appSingleInstanceID(a, true) != appSingleInstanceID(a+string(filepath.Separator), true) {
		t.Fatal("the same directory should have a stable ID")
	}
	if appSingleInstanceID(a, true) == appSingleInstanceID(a, false) {
		t.Fatal("portable starts must not wake the regular application")
	}
}

func TestWindowSyncToolbarBounds(t *testing.T) {
	for _, tc := range []struct {
		name                          string
		x, y, w, h, left, top, aw, ah int
		want                          [4]int
	}{
		{"stable anchor", 100, 100, 900, 480, 0, 0, 1920, 1080, [4]int{100, 100, 900, 480}},
		{"negative monitor", -500, 700, 900, 480, -1920, 0, 1920, 1080, [4]int{-900, 600, 900, 480}},
		{"small work area", 100, 100, 900, 480, 0, 0, 800, 400, [4]int{0, 0, 800, 400}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x, y, w, h := windowSyncToolbarBounds(tc.x, tc.y, tc.w, tc.h, tc.left, tc.top, tc.aw, tc.ah)
			if got := [4]int{x, y, w, h}; got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSinglePageAssetHandlerFallsBackForClientRoutes(t *testing.T) {
	handler := newSinglePageAssetHandler(assets)

	for _, path := range []string{"/settings", "/browser/list", "/browser/rpa/designer/demo"} {
		t.Run(path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "http://wails.localhost"+path, nil)

			handler.ServeHTTP(recorder, request)

			if recorder.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d", recorder.Code)
			}
			if contentType := recorder.Header().Get("Content-Type"); !strings.Contains(contentType, "text/html") {
				t.Fatalf("expected HTML content type, got %q", contentType)
			}
			if body := recorder.Body.String(); !strings.Contains(body, `id="root"`) {
				t.Fatalf("expected index.html body, got %q", body)
			}
		})
	}
}

func TestNativeOptionalScriptMiddlewareSkipsCustomScriptProbe(t *testing.T) {
	// The framework's native custom.js route returns 404 before Assets.Handler.
	// Testing the bundled file handler alone misses this startup request.
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("optional script reached the framework's native 404 handler")
		http.NotFound(w, r)
	})
	handler := nativeOptionalScriptMiddleware(next)
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		t.Run(method, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(method, "http://wails.localhost/wails/custom.js", nil)
			handler.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusNoContent {
				t.Fatalf("expected 204, got %d", recorder.Code)
			}
			if strings.Contains(recorder.Header().Get("Content-Type"), "javascript") {
				t.Fatal("optional-script probe must not cause a JavaScript load")
			}
			if recorder.Body.Len() != 0 {
				t.Fatal("optional-script probe must return no content")
			}
		})
	}
}

func TestNativeOptionalScriptMiddlewarePreservesOtherRoutes(t *testing.T) {
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/wails/runtime.js"},
		{http.MethodGet, "/wails/transport.js"},
		{http.MethodGet, "/wails/missing.js"},
		{http.MethodGet, "/assets/missing.js"},
		{http.MethodGet, "/browser/rpa/designer/demo"},
		{http.MethodPost, "/wails/custom.js"},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			called := false
			handler := nativeOptionalScriptMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				if r.Method != tc.method || r.URL.Path != tc.path {
					t.Fatalf("request changed: %s %s", r.Method, r.URL.Path)
				}
				http.NotFound(w, r)
			}))
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(tc.method, "http://wails.localhost"+tc.path, nil))
			if !called || recorder.Code != http.StatusNotFound {
				t.Fatalf("other routes must retain their original response, called=%v status=%d", called, recorder.Code)
			}
		})
	}
}

func TestSinglePageAssetHandlerKeepsStaticAssetRequests(t *testing.T) {
	handler := newSinglePageAssetHandler(assets)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "http://wails.localhost/favicon.png", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); strings.Contains(contentType, "text/html") {
		t.Fatalf("expected static asset content type, got %q", contentType)
	}
}

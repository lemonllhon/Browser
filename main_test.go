package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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

func TestSinglePageAssetHandlerLeavesWailsCustomScriptToBundledRuntime(t *testing.T) {
	handler := newSinglePageAssetHandler(assets)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "http://wails.localhost/wails/custom.js", nil)

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); strings.Contains(contentType, "javascript") {
		t.Fatalf("expected optional custom script to stay absent, got content type %q", contentType)
	}
	if body := recorder.Body.String(); body != "" {
		t.Fatalf("expected bundled runtime to leave custom script absent, got %q", body)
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

package proxy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetchProxyHealthJSONAcceptsAuthoritativeWorkerResult(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Trace-Health-Check") != "1" {
			http.Error(w, "missing Trace health header", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"source":"trace-cloudflare","ip":"203.0.113.8","country":"US","asn":64500}`))
	}))
	defer server.Close()

	result, err := fetchProxyHealthJSON(server.Client(), server.URL, "test worker")
	if err != nil {
		t.Fatalf("fetch worker health: %v", err)
	}
	if result["ip"] != "203.0.113.8" || result["source"] != "trace-cloudflare" {
		t.Fatalf("unexpected worker result: %#v", result)
	}
}

func TestFetchProxyHealthJSONRejectsMissingExitIP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	_, err := fetchProxyHealthJSON(server.Client(), server.URL, "test worker")
	if err == nil || !strings.Contains(err.Error(), "缺少出口 IP") {
		t.Fatalf("expected missing exit IP error, got %v", err)
	}
}

func TestFetchProxyHealthJSONKeepsServiceFailureDistinct(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	_, err := fetchProxyHealthJSON(server.Client(), server.URL, "test worker")
	if err == nil || !strings.Contains(err.Error(), "HTTP 503") {
		t.Fatalf("expected service HTTP error, got %v", err)
	}
}

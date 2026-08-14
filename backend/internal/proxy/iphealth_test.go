package proxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProxyHealthRequestTimeoutAdaptsToHighLatency(t *testing.T) {
	if got := proxyHealthRequestTimeoutForLatency(0); got != 8*time.Second {
		t.Fatalf("unknown latency timeout = %s", got)
	}
	if got := proxyHealthRequestTimeoutForLatency(3000); got != 13*time.Second {
		t.Fatalf("3000ms latency timeout = %s", got)
	}
	if got := proxyHealthRequestTimeoutForLatency(5000); got != 19*time.Second {
		t.Fatalf("5000ms latency timeout = %s", got)
	}
	if got := proxyHealthRequestTimeoutForLatency(9000); got != 25*time.Second {
		t.Fatalf("timeout cap = %s", got)
	}
	if got := proxyHealthClientTimeout(19 * time.Second); got != 22*time.Second {
		t.Fatalf("health client timeout = %s", got)
	}
}

type ippureRoundTripFunc func(*http.Request) (*http.Response, error)

func (fn ippureRoundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return fn(request)
}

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

func TestFetchProxyHealthWithFallbackAcceptsIndependentHTTPSExit(t *testing.T) {
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Fatal("test server does not support hijacking")
		}
		conn, _, err := hj.Hijack()
		if err != nil {
			t.Fatalf("hijack primary connection: %v", err)
		}
		_ = conn.Close()
	}))
	defer primary.Close()
	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Trace-Health-Check") != "fallback" {
			http.Error(w, "missing fallback header", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte("ip=2001:db8::8\nloc=GB\ncolo=LHR\nhttp=http/2\ntls=TLSv1.3\n"))
	}))
	defer fallback.Close()

	result, err := fetchProxyHealthWithFallback(fallback.Client(), primary.URL, fallback.URL)
	if err != nil {
		t.Fatalf("fallback health check: %v", err)
	}
	if result["source"] != "cloudflare-trace-fallback" || result["ip"] != "2001:db8::8" || result["ipVersion"] != "IPv6" {
		t.Fatalf("unexpected fallback result: %#v", result)
	}
	if result["countryCode"] != "GB" || result["degraded"] != true || !strings.Contains(stringValue(result["primaryError"]), "EOF") {
		t.Fatalf("fallback metadata not retained: %#v", result)
	}
}

func TestFetchProxyHealthWithFallbackRequiresBothTargetsToFail(t *testing.T) {
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "primary unavailable", http.StatusServiceUnavailable)
	}))
	defer primary.Close()
	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "fallback unavailable", http.StatusBadGateway)
	}))
	defer fallback.Close()

	_, err := fetchProxyHealthWithFallback(primary.Client(), primary.URL, fallback.URL)
	if err == nil || !strings.Contains(err.Error(), "HTTP 503") || !strings.Contains(err.Error(), "HTTP 502") {
		t.Fatalf("expected combined primary and fallback error, got %v", err)
	}
}

func TestFetchProxyHealthWithFallbacksAcceptsDegradedHTTPExit(t *testing.T) {
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "primary unavailable", http.StatusServiceUnavailable)
	}))
	defer primary.Close()
	httpsFallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "tls path unavailable", http.StatusBadGateway)
	}))
	defer httpsFallback.Close()
	httpFallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Trace-Health-Check") != "fallback" {
			http.Error(w, "missing fallback header", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte("ip=198.51.100.19\nloc=SG\ncolo=SIN\nhttp=http/1.1\n"))
	}))
	defer httpFallback.Close()

	result, err := fetchProxyHealthWithFallbacksContext(
		context.Background(), httpFallback.Client(), primary.URL, httpsFallback.URL, httpFallback.URL,
	)
	if err != nil {
		t.Fatalf("degraded HTTP health check: %v", err)
	}
	if result["source"] != "cloudflare-trace-http-fallback" || result["ip"] != "198.51.100.19" {
		t.Fatalf("unexpected HTTP fallback result: %#v", result)
	}
	if result["httpsVerified"] != false || result["transportSecurity"] != "http-fallback" || result["degraded"] != true {
		t.Fatalf("HTTP fallback must remain visibly degraded: %#v", result)
	}
	if !strings.Contains(stringValue(result["primaryError"]), "HTTP 503") || !strings.Contains(stringValue(result["httpsFallbackError"]), "HTTP 502") {
		t.Fatalf("fallback errors were not retained: %#v", result)
	}
}

func TestFetchCloudflareTraceRejectsInvalidExitIP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("loc=US\ncolo=LAX\n"))
	}))
	defer server.Close()

	_, err := fetchCloudflareTrace(server.Client(), server.URL)
	if err == nil || !strings.Contains(err.Error(), "有效出口 IP") {
		t.Fatalf("expected invalid exit IP error, got %v", err)
	}
}

func TestFetchIPPureRetriesTransientEOFOnce(t *testing.T) {
	attempts := 0
	client := &http.Client{Transport: ippureRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		attempts++
		if attempts == 1 {
			return nil, io.EOF
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"ip":"203.0.113.27","fraudScore":8}`)),
			Request:    request,
		}, nil
	})}

	result, status, usedAttempts, err := fetchIPPureJSONWithClientContext(context.Background(), client, "https://ippure.test/v1/info")
	if err != nil {
		t.Fatalf("transient IPPure EOF should recover: %v", err)
	}
	if attempts != 2 || usedAttempts != 2 || status != http.StatusOK || result["ip"] != "203.0.113.27" {
		t.Fatalf("unexpected retry result: calls=%d attempts=%d status=%d result=%#v", attempts, usedAttempts, status, result)
	}
}

func TestConfigureIPPureHTTPClientRestoresProviderTransport(t *testing.T) {
	transport := newProxyHTTPTransport(20)
	client := &http.Client{Transport: transport}
	configureIPPureHTTPClient(client)
	if transport.DisableKeepAlives {
		t.Fatal("IPPure transport must allow its stable HTTP/2 connection")
	}
	if !transport.ForceAttemptHTTP2 {
		t.Fatal("IPPure transport must restore HTTP/2 negotiation")
	}
	if transport.MaxIdleConnsPerHost != 2 {
		t.Fatalf("MaxIdleConnsPerHost = %d, want 2", transport.MaxIdleConnsPerHost)
	}
}

package proxy

import (
	"net/http"
	"testing"
	"time"
)

func TestBuildProxyHTTPClientDirectDoesNotInheritEnvironmentProxy(t *testing.T) {
	client, err := buildProxyHTTPClient("direct://", "direct", nil, nil, nil, nil, 5*time.Second)
	if err != nil {
		t.Fatalf("build direct client: %v", err)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport type = %T, want *http.Transport", client.Transport)
	}
	if transport.Proxy != nil {
		t.Fatal("direct client must not inherit an environment proxy")
	}
	if transport.ResponseHeaderTimeout != 5*time.Second {
		t.Fatalf("response header timeout = %s, want 5s", transport.ResponseHeaderTimeout)
	}
	if !transport.DisableKeepAlives {
		t.Fatal("probe transport must use a fresh connection for every request")
	}
	if transport.ForceAttemptHTTP2 {
		t.Fatal("probe transport must not force HTTP/2 through unstable proxy bridges")
	}
}

package proxy

import (
	"trace-browser/backend/internal/config"
	"fmt"
	"net"
	"net/url"
	"strings"
	"testing"
)

// requireSingBoxEmbeddedQuic skips the test when the embedded sing-box build
// cannot create QUIC outbounds (hysteria2/tuic). Those protocols are the only
// node formats the sing-box manager accepts, so without the with_quic build
// tag every embedded node config fails to construct.
func requireSingBoxEmbeddedQuic(t *testing.T) {
	t.Helper()
	if !singBoxEmbeddedSupportsQuic(t) {
		t.Skip("embedded sing-box requires the with_quic build tag (hysteria2/tuic not registered)")
	}
}

func newTestSingBoxManager(t *testing.T) *SingBoxManager {
	t.Helper()
	root := t.TempDir()
	cfg := &config.Config{Browser: config.BrowserConfig{
		UserDataRoot: root,
	}}
	manager := NewSingBoxManager(cfg, root)
	t.Cleanup(manager.StopAll)
	return manager
}

func socksURLHost(t *testing.T, socksURL string) string {
	t.Helper()
	u, err := url.Parse(socksURL)
	if err != nil {
		t.Fatalf("invalid socks URL %q: %v", socksURL, err)
	}
	return u.Host
}

// dialBridgePort only verifies the local listener exists; the hysteria2 node
// target is intentionally unreachable, so CONNECT would fail during the
// outbound dial. Listener presence is the lifecycle contract under test.
func dialBridgePort(t *testing.T, socksURL string) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", socksURLHost(t, socksURL), engineStopTimeout)
	if err != nil {
		t.Fatalf("bridge listener not reachable: %v", err)
	}
	_ = conn.Close()
}

func TestSingBoxManagerEmbeddedEnsureBridgeStartsInbound(t *testing.T) {
	requireSingBoxEmbeddedQuic(t)
	manager := newTestSingBoxManager(t)

	socksURL, err := manager.EnsureBridge("hy2://pw@example.com:443?sni=example.com", nil, "")
	if err != nil {
		t.Fatalf("EnsureBridge failed: %v", err)
	}
	if !strings.HasPrefix(socksURL, "socks5://127.0.0.1:") {
		t.Fatalf("unexpected bridge URL: %s", socksURL)
	}
	dialBridgePort(t, socksURL)
}

func TestSingBoxManagerEmbeddedProxyIdBackedConfig(t *testing.T) {
	requireSingBoxEmbeddedQuic(t)
	proxies := []config.BrowserProxy{{
		ProxyId:     "sb-1",
		ProxyConfig: "hy2://pw@example.com:443?sni=example.com",
	}}
	manager := newTestSingBoxManager(t)
	socksURL, err := manager.EnsureBridge("", proxies, "sb-1")
	if err != nil {
		t.Fatalf("EnsureBridge by proxy id failed: %v", err)
	}
	dialBridgePort(t, socksURL)
}

func TestSingBoxManagerEmbeddedAcquireReusesInstance(t *testing.T) {
	requireSingBoxEmbeddedQuic(t)
	manager := newTestSingBoxManager(t)

	url1, key1, err := manager.AcquireBridge("hy2://pw@example.com:443?sni=example.com", nil, "")
	if err != nil {
		t.Fatalf("first AcquireBridge failed: %v", err)
	}
	url2, key2, err := manager.AcquireBridge("hy2://pw@example.com:443?sni=example.com", nil, "")
	if err != nil {
		t.Fatalf("second AcquireBridge failed: %v", err)
	}
	if key1 != key2 {
		t.Fatalf("same NodeKey must produce the same pool key, got %q vs %q", key1, key2)
	}
	if url1 != url2 {
		t.Fatalf("same NodeKey must reuse the same listener, got %q vs %q", url1, url2)
	}

	manager.ReleaseBridge(key1)
	url3, key3, err := manager.AcquireBridge("hy2://pw@example.com:443?sni=example.com", nil, "")
	if err != nil {
		t.Fatalf("re-acquire after one release failed: %v", err)
	}
	if key3 != key1 || url3 != url1 {
		t.Fatalf("long-lived reference must keep the instance alive, got %q vs %q", url3, url1)
	}

	manager.ReleaseBridge(key2)
	manager.ReleaseBridge(key3)
	manager.StopAll()
	probe, err := net.Listen("tcp", socksURLHost(t, url1))
	if err != nil {
		t.Fatalf("listener must be reclaimed after StopAll: %v", err)
	}
	probe.Close()
}

func TestSingBoxManagerEmbeddedChainedBridge(t *testing.T) {
	requireSingBoxEmbeddedQuic(t)
	front := startTestSocks5Server(t)
	manager := newTestSingBoxManager(t)

	socksURL, err := manager.EnsureChainedBridge("hy2://pw@example.com:443?sni=example.com", nil, "", "socks5://"+front.addr)
	if err != nil {
		t.Fatalf("EnsureChainedBridge failed: %v", err)
	}
	dialBridgePort(t, socksURL)
}

func TestSingBoxManagerEmbeddedHTTPFrontRejectsUDPNode(t *testing.T) {
	manager := newTestSingBoxManager(t)
	_, err := manager.EnsureChainedBridge("hy2://pw@example.com:443", nil, "", "http://127.0.0.1:8080")
	if err == nil {
		t.Fatalf("HTTP front proxy with UDP node must be rejected")
	}
	if !strings.Contains(err.Error(), "不支持需要 UDP") {
		t.Fatalf("unexpected rejection reason: %v", err)
	}
}

func TestSingBoxManagerEmbeddedProbeBridgeReleasesImmediately(t *testing.T) {
	requireSingBoxEmbeddedQuic(t)
	manager := newTestSingBoxManager(t)

	socksURL, release, err := manager.EnsureProbeBridge("hy2://pw@example.com:443?sni=example.com", nil, "")
	if err != nil {
		t.Fatalf("EnsureProbeBridge failed: %v", err)
	}
	addr := socksURLHost(t, socksURL)
	dialBridgePort(t, socksURL)
	release()

	probe, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("probe bridge must release its listener immediately: %v", err)
	}
	probe.Close()
}

func TestSingBoxManagerEmbeddedStopAllStopsEngines(t *testing.T) {
	requireSingBoxEmbeddedQuic(t)
	manager := newTestSingBoxManager(t)

	socksURL, _, err := manager.AcquireBridge("hy2://pw@example.com:443?sni=example.com", nil, "")
	if err != nil {
		t.Fatalf("AcquireBridge failed: %v", err)
	}
	addr := socksURLHost(t, socksURL)
	manager.StopAll()

	probe, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("StopAll must stop engines and free ports: %v", err)
	}
	probe.Close()
}

// TestSingBoxManagerEmbeddedStopAllStopsEngines tests that StopAll stops
// engines and frees their listener ports.
// with_quic tag enabled (hysteria2/tuic/wireguard outbound constructors
// registered in include.Context).
func singBoxEmbeddedSupportsQuic(t *testing.T) bool {
	t.Helper()
	reservation, err := reserveAvailablePort()
	if err != nil {
		t.Fatalf("reserve port failed: %v", err)
	}
	defer reservation.Close()
	spec := &EngineSpec{
		Kind:       EngineKindSingBox,
		NodeKey:    "quic-probe",
		Config:     "hy2://pw@example.com:443",
		ListenHost: "127.0.0.1",
		ListenPort: reservation.Port,
	}
	outbound, err := BuildSingBoxOutbound("hy2://pw@example.com:443")
	if err != nil {
		return false
	}
	engine, err := newSingBoxEmbeddedEngine(spec, outbound, nil, nil)
	if err != nil {
		return false
	}
	_ = engine
	return true
}

func TestBuildSingBoxOutboundAllProtocols(t *testing.T) {
	cases := []struct {
		name     string
		node     string
		wantType string
	}{
		{"hy2-uri", "hy2://pw@example.com:443?sni=example.com", "hysteria2"},
		{"hysteria2-uri", "hysteria2://pw@example.com:443?insecure=1", "hysteria2"},
		{"tuic-uri", "tuic://uuid-here:pw@example.com:443?sni=example.com", "tuic"},
		{"anytls-uri", "anytls://pw@example.com:8443?sni=example.com", "anytls"},
		{"hy2-yaml", "type: hysteria2\nname: n1\nserver: example.com\nport: 443\npassword: x\nsni: example.com", "hysteria2"},
		{"tuic-yaml", "type: tuic\nname: n1\nserver: example.com\nport: 443\nuuid: u-1\npassword: x\nsni: example.com", "tuic"},
		{"anytls-yaml", "type: anytls\nname: n1\nserver: example.com\nport: 443\npassword: x\nsni: example.com", "anytls"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outbound, err := BuildSingBoxOutbound(tc.node)
			if err != nil {
				t.Fatalf("BuildSingBoxOutbound failed: %v", err)
			}
			if got := fmt.Sprint(outbound["type"]); got != tc.wantType {
				t.Fatalf("type = %q, want %q", got, tc.wantType)
			}
		})
	}
}

func TestBuildSingBoxStandardOutboundSchemes(t *testing.T) {
	socks, err := buildSingBoxStandardOutbound("socks5://127.0.0.1:1234", "chain-front")
	if err != nil {
		t.Fatalf("socks5 front failed: %v", err)
	}
	if socks["type"] != "socks" {
		t.Fatalf("expected socks type, got %v", socks["type"])
	}
	httpFront, err := buildSingBoxStandardOutbound("http://user:pw@127.0.0.1:3128", "chain-front")
	if err != nil {
		t.Fatalf("http front failed: %v", err)
	}
	if httpFront["type"] != "http" || httpFront["username"] != "user" || httpFront["password"] != "pw" {
		t.Fatalf("unexpected http outbound: %v", httpFront)
	}
	if _, err := buildSingBoxStandardOutbound("vmess://bad", "chain-front"); err == nil {
		t.Fatalf("unsupported front scheme must be rejected")
	}
}

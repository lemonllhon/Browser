package proxy

import (
	"trace-browser/backend/internal/config"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/url"
	"strings"
	"testing"
)

func newTestXrayManager(t *testing.T) *XrayManager {
	t.Helper()
	root := t.TempDir()
	cfg := &config.Config{Browser: config.BrowserConfig{
		UserDataRoot: root,
	}}
	manager := NewXrayManager(cfg, root)
	t.Cleanup(manager.StopAll)
	return manager
}

// testVmessNode renders a v2rayN-style vmess:// URI pointing at an
// unreachable address. The outbound is lazy: the engine starts fine and only
// the listener is exercised.
func testVmessNode() string {
	payload, err := json.Marshal(map[string]interface{}{
		"add": "127.0.0.1",
		"port": "9",
		"id":   "00000000-0000-0000-0000-000000000000",
		"net":  "tcp",
		"type": "none",
	})
	if err != nil {
		panic(err)
	}
	return "vmess://" + base64.StdEncoding.EncodeToString(payload)
}

func dialXrayBridgePort(t *testing.T, socksURL string) {
	t.Helper()
	u, err := url.Parse(socksURL)
	if err != nil {
		t.Fatalf("invalid socks URL %q: %v", socksURL, err)
	}
	conn, err := net.DialTimeout("tcp", u.Host, engineStopTimeout)
	if err != nil {
		t.Fatalf("bridge listener not reachable: %v", err)
	}
	_ = conn.Close()
}

func TestXrayManagerEmbeddedEnsureBridgeStartsInbound(t *testing.T) {
	manager := newTestXrayManager(t)

	socksURL, err := manager.EnsureBridge(testVmessNode(), nil, "")
	if err != nil {
		t.Fatalf("EnsureBridge failed: %v", err)
	}
	if !strings.HasPrefix(socksURL, "socks5://127.0.0.1:") {
		t.Fatalf("unexpected bridge URL: %s", socksURL)
	}
	dialXrayBridgePort(t, socksURL)
}

func TestXrayManagerEmbeddedProxyIdBackedConfig(t *testing.T) {
	proxies := []config.BrowserProxy{{
		ProxyId:     "xr-1",
		ProxyConfig: testVmessNode(),
	}}
	manager := newTestXrayManager(t)
	socksURL, err := manager.EnsureBridge("", proxies, "xr-1")
	if err != nil {
		t.Fatalf("EnsureBridge by proxy id failed: %v", err)
	}
	dialXrayBridgePort(t, socksURL)
}

func TestXrayManagerEmbeddedAcquireReusesInstance(t *testing.T) {
	manager := newTestXrayManager(t)

	url1, key1, err := manager.AcquireBridge(testVmessNode(), nil, "")
	if err != nil {
		t.Fatalf("first AcquireBridge failed: %v", err)
	}
	url2, key2, err := manager.AcquireBridge(testVmessNode(), nil, "")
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
	url3, key3, err := manager.AcquireBridge(testVmessNode(), nil, "")
	if err != nil {
		t.Fatalf("re-acquire after one release failed: %v", err)
	}
	if key3 != key1 || url3 != url1 {
		t.Fatalf("long-lived reference must keep the instance alive, got %q vs %q", url3, url1)
	}

	manager.ReleaseBridge(key2)
	manager.ReleaseBridge(key3)
	manager.StopAll()
	u, _ := url.Parse(url1)
	probe, err := net.Listen("tcp", u.Host)
	if err != nil {
		t.Fatalf("listener must be reclaimed after StopAll: %v", err)
	}
	probe.Close()
}

func TestXrayManagerEmbeddedChainedBridge(t *testing.T) {
	front := startTestSocks5Server(t)
	manager := newTestXrayManager(t)

	socksURL, _, err := manager.AcquireChainedBridge(testVmessNode(), nil, "", "socks5://"+front.addr)
	if err != nil {
		t.Fatalf("AcquireChainedBridge failed: %v", err)
	}
	dialXrayBridgePort(t, socksURL)
}

func TestXrayManagerEmbeddedChainedBridgeWithHTTPFront(t *testing.T) {
	// Unlike sing-box, xray final nodes are TCP-based, so an HTTP/HTTPS
	// front proxy is a valid chain hop.
	manager := newTestXrayManager(t)

	socksURL, _, err := manager.AcquireChainedBridge(testVmessNode(), nil, "", "http://user:pw@127.0.0.1:3128")
	if err != nil {
		t.Fatalf("AcquireChainedBridge with HTTP front failed: %v", err)
	}
	dialXrayBridgePort(t, socksURL)
}

func TestXrayManagerEmbeddedProbeBridgeReleasesImmediately(t *testing.T) {
	manager := newTestXrayManager(t)

	socksURL, release, err := manager.EnsureProbeBridge(testVmessNode(), nil, "")
	if err != nil {
		t.Fatalf("EnsureProbeBridge failed: %v", err)
	}
	u, _ := url.Parse(socksURL)
	dialXrayBridgePort(t, socksURL)
	release()

	probe, err := net.Listen("tcp", u.Host)
	if err != nil {
		t.Fatalf("probe bridge must release its listener immediately: %v", err)
	}
	probe.Close()
}

func TestXrayManagerEmbeddedStopAllStopsEngines(t *testing.T) {
	manager := newTestXrayManager(t)

	socksURL, _, err := manager.AcquireBridge(testVmessNode(), nil, "")
	if err != nil {
		t.Fatalf("AcquireBridge failed: %v", err)
	}
	u, _ := url.Parse(socksURL)
	manager.StopAll()

	probe, err := net.Listen("tcp", u.Host)
	if err != nil {
		t.Fatalf("StopAll must stop engines and free ports: %v", err)
	}
	probe.Close()
}

func TestXrayManagerEmbeddedAllProtocolNodesStart(t *testing.T) {
	// Protocol matrix smoke test: every xray protocol the manager routes to
	// the bridge must construct and start an embedded engine without the
	// external binary (完成条件：不再要求 XrayBinaryPath).
	manager := newTestXrayManager(t)

	vless := "vless://00000000-0000-0000-0000-000000000000@127.0.0.1:9?type=tcp&security=none#t"
	trojan := "trojan://pw@127.0.0.1:9?sni=example.com#t"
	ss := "ss://" + base64.StdEncoding.EncodeToString([]byte("aes-128-gcm:pw")) + "@127.0.0.1:9#t"

	for name, node := range map[string]string{
		"vmess":  testVmessNode(),
		"vless":  vless,
		"trojan": trojan,
		"ss":     ss,
	} {
		t.Run(name, func(t *testing.T) {
			socksURL, err := manager.EnsureBridge(node, nil, "")
			if err != nil {
				t.Fatalf("%s node failed to start: %v", name, err)
			}
			dialXrayBridgePort(t, socksURL)
		})
	}
}

func TestXrayManagerEmbeddedParseFailureSurfaces(t *testing.T) {
	// A malformed node fails at ParseProxyNode, before any backend is
	// selected, and must surface the parse error directly. The embedded ->
	// process fallback itself is exercised by the sing-box manager tests:
	// both managers share the same buildEngine fallback structure.
	manager := newTestXrayManager(t)
	_, err := manager.EnsureBridge("vmess://" + base64.StdEncoding.EncodeToString([]byte(`{"add":"127.0.0.1","port":"9"`)), nil, "")
	if err == nil {
		t.Fatalf("malformed vmess node must be rejected")
	}
	if !strings.Contains(err.Error(), "vmess 配置解析失败") {
		t.Fatalf("expected parse error, got: %v", err)
	}
}
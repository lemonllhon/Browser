package proxy

import (
	"ant-chrome/backend/internal/config"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBuildClashBridgeConfigSingleTrojanNode(t *testing.T) {
	cfg, err := buildClashBridgeConfig(`proxies:
  - name: test-trojan
    type: trojan
    server: example.com
    port: 443
    password: secret
    skip-cert-verify: true
    alpn:
      - h2
      - http/1.1
`, "", 23001, `dns:
  enable: true
  nameserver:
    - 1.1.1.1
  fallback:
    - https://dns.google/dns-query
  fallback-filter:
    geoip: true
    geoip-code: CN
    geosite:
      - gfw
`)
	if err != nil {
		t.Fatalf("buildClashBridgeConfig returned error: %v", err)
	}
	if cfg["mixed-port"] != 23001 {
		t.Fatalf("unexpected mixed-port: %#v", cfg["mixed-port"])
	}
	if cfg["mode"] != "rule" {
		t.Fatalf("unexpected mode: %#v", cfg["mode"])
	}
	proxies, ok := cfg["proxies"].([]interface{})
	if !ok || len(proxies) != 1 {
		t.Fatalf("expected one proxy, got %#v", cfg["proxies"])
	}
	node, ok := proxies[0].(map[string]interface{})
	if !ok {
		t.Fatalf("proxy was not a map: %#v", proxies[0])
	}
	if node["name"] != "test-trojan" || node["type"] != "trojan" {
		t.Fatalf("unexpected proxy node: %#v", node)
	}
	dns, ok := cfg["dns"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected dns config to be preserved")
	}
	filter, ok := dns["fallback-filter"].(map[string]interface{})
	if !ok || filter["geoip"] != false {
		t.Fatalf("expected bridge DNS to disable per-node GeoIP downloads, got %#v", dns)
	}
	if _, exists := filter["geoip-code"]; exists {
		t.Fatalf("expected bridge DNS to remove geoip-code, got %#v", filter)
	}
	if _, exists := filter["geosite"]; exists {
		t.Fatalf("expected bridge DNS to remove geosite fallback rules, got %#v", filter)
	}
	if _, exists := dns["listen"]; exists {
		t.Fatalf("bridge DNS must not bind the imported fixed DNS listen port: %#v", dns["listen"])
	}
}

func TestBuildClashBridgeConfigSanitizesImportedDNSPolicies(t *testing.T) {
	cfg, err := buildClashBridgeConfig(`proxies:
  - name: imported
    type: trojan
    server: example.com
    port: 443
    password: secret
dns:
  enable: true
  nameserver:
    - 1.1.1.1
  fallback:
    - https://dns.google/dns-query
  fallback-filter:
    geoip: true
  nameserver-policy:
    geosite:cn: 223.5.5.5
    rule-set:private: 223.5.5.5
    +.example.com: 1.1.1.1
  fake-ip-filter:
    - geosite:private
    - rule-set:lan
    - '*.example.com'
`, "", 23004, "")
	if err != nil {
		t.Fatalf("build imported Mihomo config failed: %v", err)
	}
	dns := cfg["dns"].(map[string]interface{})
	filter := dns["fallback-filter"].(map[string]interface{})
	if filter["geoip"] != false {
		t.Fatalf("expected imported DNS GeoIP filter to be disabled: %#v", filter)
	}
	policy := dns["nameserver-policy"].(map[string]interface{})
	if len(policy) != 1 || policy["+.example.com"] != "1.1.1.1" {
		t.Fatalf("expected only ordinary domain policy to remain: %#v", policy)
	}
	fakeIPFilters := dns["fake-ip-filter"].([]interface{})
	if len(fakeIPFilters) != 1 || fakeIPFilters[0] != "*.example.com" {
		t.Fatalf("expected geodata-backed fake IP filters to be removed: %#v", fakeIPFilters)
	}
	if cfg["geo-auto-update"] != false {
		t.Fatalf("expected bridge geodata auto update to be disabled")
	}
}

func TestBuildClashBridgeConfigAddsDefaultProxyName(t *testing.T) {
	cfg, err := buildClashBridgeConfig(`type: trojan
server: example.com
port: 443
password: secret
`, "", 23002, "")
	if err != nil {
		t.Fatalf("buildClashBridgeConfig returned error: %v", err)
	}
	proxies := cfg["proxies"].([]interface{})
	node := proxies[0].(map[string]interface{})
	if node["name"] != "TRACE-PROXY" {
		t.Fatalf("expected default proxy name, got %#v", node["name"])
	}
	groups := cfg["proxy-groups"].([]interface{})
	group := groups[0].(map[string]interface{})
	names := group["proxies"].([]interface{})
	if len(names) != 1 || names[0] != "TRACE-PROXY" {
		t.Fatalf("expected proxy group to point at default proxy name, got %#v", names)
	}
}

func TestBuildClashBridgeConfigChainsFixedExitThroughFront(t *testing.T) {
	cfg, err := buildClashBridgeConfig(`type: trojan
name: final-exit
server: exit.example.com
port: 443
password: secret
`, "socks5://front:pass@127.0.0.1:1080", 23003, "")
	if err != nil {
		t.Fatalf("build chained Mihomo config failed: %v", err)
	}
	proxies := cfg["proxies"].([]interface{})
	if len(proxies) != 2 {
		t.Fatalf("expected front and final nodes, got %#v", proxies)
	}
	front := proxies[0].(map[string]interface{})
	exit := proxies[1].(map[string]interface{})
	if front["name"] != "TRACE-FRONT" || front["type"] != "socks5" {
		t.Fatalf("unexpected front node: %#v", front)
	}
	if exit["name"] != "TRACE-EXIT" || exit["dialer-proxy"] != "TRACE-FRONT" {
		t.Fatalf("final node was not chained: %#v", exit)
	}
}

func TestStandardChainOutboundBuilders(t *testing.T) {
	xrayOutbound, err := buildXrayStandardOutbound("https://user:pass@front.example.com:8443", "chain-front")
	if err != nil || xrayOutbound["protocol"] != "http" || xrayOutbound["tag"] != "chain-front" {
		t.Fatalf("unexpected Xray standard outbound: %#v, err=%v", xrayOutbound, err)
	}
	if _, ok := xrayOutbound["streamSettings"]; !ok {
		t.Fatalf("HTTPS front did not enable Xray TLS: %#v", xrayOutbound)
	}

	singBoxOutbound, err := buildSingBoxStandardOutbound("socks5://127.0.0.1:1080", "chain-front")
	if err != nil || singBoxOutbound["type"] != "socks" || singBoxOutbound["tag"] != "chain-front" {
		t.Fatalf("unexpected sing-box standard outbound: %#v, err=%v", singBoxOutbound, err)
	}
}

func TestValidateProxyConfigAcceptsClashHysteria2ViaMihomo(t *testing.T) {
	ok, msg := ValidateProxyConfig(`proxies:
  - name: hy2
    type: hysteria2
    server: example.com
    port: 8443
    password: secret
`, nil, "")
	if !ok {
		t.Fatalf("expected Clash hysteria2 YAML to validate through mihomo, msg=%s", msg)
	}
}

func TestRequiresClashBridgeResolvesProxyID(t *testing.T) {
	proxies := []config.BrowserProxy{
		{
			ProxyId: "p1",
			ProxyConfig: `proxies:
  - name: test
    type: trojan
    server: example.com
    port: 443
    password: secret
`,
		},
	}
	if !RequiresClashBridge("", proxies, "p1") {
		t.Fatalf("expected proxyId-backed Clash YAML to require mihomo bridge")
	}
}

func TestMihomoVersionTextDetection(t *testing.T) {
	if !isMihomoVersionText("Mihomo Meta v1.19.27 windows amd64") {
		t.Fatalf("expected Mihomo version text to be accepted")
	}
	if !isMihomoVersionText("Clash.Meta v1.18.0 linux amd64") {
		t.Fatalf("expected Clash.Meta version text to be accepted")
	}
	if isMihomoVersionText("Clash v1.18.0 windows amd64") {
		t.Fatalf("plain Clash must not be accepted as mihomo-compatible")
	}
}

func TestMihomoBridgeStartsWithoutDownloadingPerNodeGeoIP(t *testing.T) {
	binaryPath := strings.TrimSpace(os.Getenv("TRACE_TEST_MIHOMO_BINARY"))
	if binaryPath == "" {
		t.Skip("set TRACE_TEST_MIHOMO_BINARY to run the Mihomo integration test")
	}
	if _, err := os.Stat(binaryPath); err != nil {
		t.Fatalf("Mihomo test binary is unavailable: %v", err)
	}

	root := t.TempDir()
	cfg := &config.Config{Browser: config.BrowserConfig{
		UserDataRoot:    root,
		ClashBinaryPath: binaryPath,
	}}
	manager := NewClashBridgeManager(cfg, root)
	defer manager.StopAll()

	proxies := []config.BrowserProxy{{
		ProxyId: "mihomo-no-geodata",
		ProxyConfig: `type: socks5
name: local-unreachable
server: 127.0.0.1
port: 9
`,
		DnsServers: `dns:
  enable: true
  nameserver:
    - 1.1.1.1
  fallback:
    - https://dns.google/dns-query
  fallback-filter:
    geoip: true
    geoip-code: CN
`,
	}}
	startedAt := time.Now()
	socksURL, err := manager.EnsureBridge("", proxies, proxies[0].ProxyId)
	if err != nil {
		t.Fatalf("sanitized Mihomo bridge did not start: %v", err)
	}
	if !strings.HasPrefix(socksURL, "socks5://127.0.0.1:") {
		t.Fatalf("unexpected Mihomo bridge URL: %s", socksURL)
	}
	if elapsed := time.Since(startedAt); elapsed >= 10*time.Second {
		t.Fatalf("Mihomo bridge still reached the old startup timeout: %s", elapsed)
	}

	geoIPFiles, err := filepath.Glob(filepath.Join(root, "_mihomo", "*", "geoip.metadb"))
	if err != nil {
		t.Fatalf("inspect Mihomo geodata files: %v", err)
	}
	if len(geoIPFiles) != 0 {
		t.Fatalf("bridge unexpectedly created per-node GeoIP files: %v", geoIPFiles)
	}
}

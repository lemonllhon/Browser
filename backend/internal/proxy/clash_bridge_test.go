package proxy

import (
	"trace-browser/backend/internal/config"
	"testing"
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
	if dns["enhanced-mode"] != "redir-host" {
		t.Fatalf("expected probe bridge DNS to use redir-host, got %#v", dns)
	}
	if _, exists := dns["fallback"]; exists {
		t.Fatalf("probe bridge must not inherit fallback DNS, got %#v", dns)
	}
	if _, exists := dns["fallback-filter"]; exists {
		t.Fatalf("probe bridge must not inherit fallback-filter, got %#v", dns)
	}
	if _, exists := dns["fake-ip-range"]; exists {
		t.Fatalf("probe bridge must not inherit fake-ip-range, got %#v", dns)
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
  enhanced-mode: fake-ip
  listen: 127.0.0.1:5335
  fake-ip-range: 198.18.0.1/16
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
	if dns["enhanced-mode"] != "redir-host" {
		t.Fatalf("expected imported fake-ip mode to be disabled: %#v", dns)
	}
	if _, exists := dns["nameserver-policy"]; exists {
		t.Fatalf("expected imported DNS policies to be removed: %#v", dns)
	}
	if _, exists := dns["fake-ip-filter"]; exists {
		t.Fatalf("expected imported fake-ip filters to be removed: %#v", dns)
	}
	if _, exists := dns["fallback"]; exists {
		t.Fatalf("expected imported fallback DNS to be removed: %#v", dns)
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

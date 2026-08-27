package proxy

import (
	"strings"
	"testing"
	"trace-browser/backend/internal/config"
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

func TestIsClashNativeProtocolUsesParsedYAMLStructure(t *testing.T) {
	if IsClashNativeProtocol("ordinary text mentioning type: trojan") {
		t.Fatal("plain text must not be classified as Clash YAML")
	}
	if IsClashNativeProtocol("notes: this is not a proxy") {
		t.Fatal("unrelated YAML must not be classified as a Clash node")
	}
	if !IsClashNativeProtocol("type: trojan\nserver: example.com\nport: 443\npassword: secret") {
		t.Fatal("single Clash node must be detected")
	}
	if !IsClashNativeProtocol("type: trojan\nserver: example.com\nport: 443\npassword: secret\ndns: https://dns.example/dns-query") {
		t.Fatal("URL-valued YAML field must not suppress Clash detection")
	}
	if !IsClashNativeProtocol(`{"type":"trojan","server":"example.com","port":443,"password":"secret","dns":"https://dns.example/dns-query"}`) {
		t.Fatal("single-line JSON with URL field must be parsed structurally")
	}
}

func TestValidateClashNativeConfigRejectsMultipleNodes(t *testing.T) {
	err := ValidateClashNativeConfig(`proxies:
  - {name: one, type: socks5, server: 127.0.0.1, port: 1080}
  - {name: two, type: socks5, server: 127.0.0.1, port: 1081}
`)
	if err == nil || !strings.Contains(err.Error(), "包含 2 个节点") {
		t.Fatalf("expected explicit multi-node rejection, got %v", err)
	}
}

func TestValidateClashNativeConfigRejectsMultipleTopLevelArrayNodes(t *testing.T) {
	src := `- {name: one, type: socks5, server: 127.0.0.1, port: 1080}
- {name: two, type: socks5, server: 127.0.0.1, port: 1081}
`
	if !RequiresClashBridge(src, nil, "") {
		t.Fatal("multi-node top-level array must reach Mihomo validation path")
	}
	err := ValidateClashNativeConfig(src)
	if err == nil || !strings.Contains(err.Error(), "包含 2 个节点") {
		t.Fatalf("expected top-level multi-node rejection, got %v", err)
	}
}

func TestParseClashBridgeNodePreservesHTTPSProxyTLS(t *testing.T) {
	node, _, err := parseClashBridgeNode("name: secure\ntype: https\nserver: proxy.example\nport: 443")
	if err != nil {
		t.Fatalf("parse HTTPS node failed: %v", err)
	}
	if node["type"] != "http" || node["tls"] != true {
		t.Fatalf("HTTPS node was not normalized to TLS HTTP: %#v", node)
	}
}

func TestMihomoNodeRequiresPacketDialerIncludesConditionalQUIC(t *testing.T) {
	if !mihomoNodeRequiresPacketDialer(map[string]interface{}{"type": "masque"}) {
		t.Fatal("MASQUE must require packet dialer for chaining")
	}
	if mihomoNodeRequiresPacketDialer(map[string]interface{}{"type": "masque", "network": "h2"}) {
		t.Fatal("MASQUE h2 must use TCP dialer")
	}
	if mihomoNodeRequiresPacketDialer(map[string]interface{}{"type": "openvpn", "proto": "tcp-client"}) {
		t.Fatal("OpenVPN TCP must use TCP dialer")
	}
	if !mihomoNodeRequiresPacketDialer(map[string]interface{}{"type": "openvpn", "proto": "udp"}) {
		t.Fatal("OpenVPN UDP must require packet dialer")
	}
	if mihomoNodeRequiresPacketDialer(map[string]interface{}{"type": "trusttunnel"}) {
		t.Fatal("TCP TrustTunnel must not require packet dialer")
	}
	if !mihomoNodeRequiresPacketDialer(map[string]interface{}{"type": "trusttunnel", "quic": true}) {
		t.Fatal("QUIC TrustTunnel must require packet dialer")
	}
}

func TestValidateClashNativeConfigUsesMihomoAdapter(t *testing.T) {
	tests := []struct {
		name string
		yaml string
	}{
		{
			name: "vless-xhttp",
			yaml: `name: xhttp
type: vless
server: example.com
port: 443
uuid: 00000000-0000-0000-0000-000000000001
network: xhttp
tls: true
xhttp-opts:
  path: /transport
`,
		},
		{
			name: "snell-v5",
			yaml: `name: snell
type: snell
server: example.com
port: 443
psk: secret
version: 5
`,
		},
		{
			name: "gost-relay",
			yaml: `name: relay
type: gost-relay
server: example.com
port: 443
tls: true
`,
		},
		{
			name: "trusttunnel",
			yaml: `name: trust
type: trusttunnel
server: example.com
port: 443
username: user
password: pass
`,
		},
		{
			name: "openvpn",
			yaml: `name: openvpn
type: openvpn
server: example.com
port: 1194
proto: udp
username: user
password: pass
ca: |
  -----BEGIN CERTIFICATE-----
  AA==
  -----END CERTIFICATE-----
`,
		},
		{
			name: "shadowquic",
			yaml: `name: shadowquic
type: shadowquic
server: example.com
port: 443
username: user
password: pass
sni: example.com
`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := ValidateClashNativeConfig(test.yaml); err != nil {
				t.Fatalf("expected Mihomo v1.19.30 adapter to construct node: %v", err)
			}
		})
	}
}

func TestValidateClashNativeConfigRejectsUnknownMihomoType(t *testing.T) {
	err := ValidateClashNativeConfig("name: unknown\ntype: future-protocol\nserver: example.com\nport: 443")
	if err == nil || !strings.Contains(err.Error(), "不支持节点类型") {
		t.Fatalf("expected unsupported protocol error, got %v", err)
	}
}

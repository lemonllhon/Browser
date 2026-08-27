package proxy

import "testing"

func TestParseMihomoNameServerSupportsBracketedIPv6(t *testing.T) {
	dot, err := parseMihomoNameServer("tls://[2001:db8::1]")
	if err != nil {
		t.Fatalf("parse IPv6 DoT failed: %v", err)
	}
	if dot.Net != "tls" || dot.Addr != "[2001:db8::1]:853" {
		t.Fatalf("unexpected IPv6 DoT nameserver: %#v", dot)
	}

	doh, err := parseMihomoNameServer("https://[2001:db8::1]/dns-query")
	if err != nil {
		t.Fatalf("parse IPv6 DoH failed: %v", err)
	}
	if doh.Net != "https" || doh.Addr != "https://[2001:db8::1]:443/dns-query" {
		t.Fatalf("unexpected IPv6 DoH nameserver: %#v", doh)
	}
}

func TestMihomoDNSServerValuesIgnoreRuntimePolicies(t *testing.T) {
	servers := mihomoDNSServerValues(`dns:
  proxy-server-nameserver: [1.1.1.1]
  nameserver: [https://dns.example/dns-query]
  fallback: [8.8.8.8]
  nameserver-policy:
    +.example.com: 9.9.9.9
  enhanced-mode: fake-ip
`, nil)
	if len(servers) != 2 || servers[0] != "1.1.1.1" || servers[1] != "https://dns.example/dns-query" {
		t.Fatalf("unexpected sanitized DNS servers: %#v", servers)
	}
}

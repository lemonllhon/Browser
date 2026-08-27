package proxy

import (
	"strings"
	"testing"
)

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

func TestParseMihomoNameServerSupportsFragmentParameters(t *testing.T) {
	nameserver, err := parseMihomoNameServer("https://223.6.6.6/dns-query#h3=true&skip-cert-verify=true")
	if err != nil {
		t.Fatalf("parse DoH parameters failed: %v", err)
	}
	if nameserver.Net != "https" || nameserver.Addr != "https://223.6.6.6:443/dns-query" {
		t.Fatalf("unexpected DoH nameserver: %#v", nameserver)
	}
	if nameserver.Params["h3"] != "true" || nameserver.Params["skip-cert-verify"] != "true" {
		t.Fatalf("DoH fragment parameters were not preserved: %#v", nameserver.Params)
	}
}

func TestParseMihomoNameServerRejectsProxySelectionFragment(t *testing.T) {
	_, err := parseMihomoNameServer("https://dns.example/dns-query#proxy-name")
	if err == nil || !strings.Contains(err.Error(), "代理选择片段") {
		t.Fatalf("expected proxy selection fragment rejection, got %v", err)
	}
}

func TestNewMihomoResolverDialerAcceptsDoHH3Parameter(t *testing.T) {
	dialer, reset, err := newMihomoResolverDialer("https://223.6.6.6/dns-query#h3=true", nil)
	if err != nil {
		t.Fatalf("construct resolver dialer with h3 parameter failed: %v", err)
	}
	if dialer == nil {
		t.Fatal("expected resolver-aware dialer")
	}
	reset()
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

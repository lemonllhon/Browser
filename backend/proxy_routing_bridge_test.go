package backend

import "testing"

func TestProxyRouteDomainMatches(t *testing.T) {
	tests := []struct {
		pattern string
		host    string
		want    bool
	}{
		{pattern: "example.com", host: "example.com", want: true},
		{pattern: "*.example.com", host: "www.example.com", want: true},
		{pattern: ".example.com", host: "api.example.com", want: true},
		{pattern: "example.com", host: "other-example.com", want: false},
		{pattern: "*", host: "any.example", want: true},
	}
	for _, item := range tests {
		if got := proxyRouteDomainMatches(item.pattern, item.host); got != item.want {
			t.Fatalf("proxyRouteDomainMatches(%q, %q) = %v, want %v", item.pattern, item.host, got, item.want)
		}
	}
}

func TestSelectProxyRouteRulePrefersLongestEnabledPattern(t *testing.T) {
	rules := []BrowserProxyRouteRule{
		{RuleId: "catch-all", Pattern: "*.example.com", TargetType: proxyRouteTargetCountry, Country: "US", Enabled: true},
		{RuleId: "specific", Pattern: "login.example.com", TargetType: proxyRouteTargetProxyID, ProxyId: "proxy-1", Enabled: true},
		{RuleId: "disabled", Pattern: "login.example.com", TargetType: proxyRouteTargetDirect, Enabled: false},
	}
	rule := selectProxyRouteRule(rules, "https://login.example.com:443/path")
	if rule == nil || rule.RuleId != "specific" {
		t.Fatalf("selected rule = %#v, want specific rule", rule)
	}
}

package backend

import (
	"ant-chrome/backend/internal/config"
	"encoding/json"
	"testing"
)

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

func TestProxyRouteCountryValuesSupportMultipleSelections(t *testing.T) {
	got := normalizeProxyRouteCountryValues("us, CA; US\nJP")
	want := []string{"US", "CA", "JP"}
	if len(got) != len(want) {
		t.Fatalf("normalized countries = %#v, want %#v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("normalized countries = %#v, want %#v", got, want)
		}
	}

	rule, err := normalizeProxyRouteRule(config.BrowserProxyRouteRule{
		RuleId:     "rule-1",
		Pattern:    "example.com",
		TargetType: proxyRouteTargetCountry,
		Country:    "US, CA",
		Enabled:    true,
	}, 0)
	if err != nil {
		t.Fatalf("normalizeProxyRouteRule failed: %v", err)
	}
	if rule.Country != "US, CA" {
		t.Fatalf("normalized rule country = %q, want %q", rule.Country, "US, CA")
	}

	route, err := normalizeProxyRoute(config.BrowserProxyRoute{
		RouteId:                "route-1",
		RouteName:              "默认节点路由",
		DefaultTargetType:      proxyRouteTargetProxyID,
		DefaultProxyId:         "proxy-1",
		DefaultFallbackCountry: "us, California",
	})
	if err != nil {
		t.Fatalf("normalizeProxyRoute failed: %v", err)
	}
	if route.DefaultFallbackCountry != "US, CALIFORNIA" {
		t.Fatalf("normalized default fallback country = %q, want %q", route.DefaultFallbackCountry, "US, CALIFORNIA")
	}

	route, err = normalizeProxyRoute(config.BrowserProxyRoute{
		RouteId:                "route-2",
		RouteName:              "国家路由",
		DefaultTargetType:      proxyRouteTargetCountry,
		DefaultCountry:         "US",
		DefaultFallbackCountry: "JP",
	})
	if err != nil {
		t.Fatalf("normalizeProxyRoute country target failed: %v", err)
	}
	if route.DefaultFallbackCountry != "" {
		t.Fatalf("country target should clear default fallback country, got %q", route.DefaultFallbackCountry)
	}
}

func TestProxyRouteLocationMatchesHealthCountryAndRegion(t *testing.T) {
	health := ProxyIPHealthResult{
		ProxyId: "proxy-1",
		Ok:      true,
		Country: "United States",
		Region:  "California",
		RawData: map[string]interface{}{"countryCode": "US"},
	}
	payload, err := json.Marshal(health)
	if err != nil {
		t.Fatalf("marshal health result failed: %v", err)
	}
	item := BrowserProxy{ProxyId: "proxy-1", LastIPHealthJSON: string(payload)}
	if !proxyHealthLocationMatches(item, []string{"JP", "US / California"}) {
		t.Fatal("expected combined country/region to match")
	}
	if !proxyHealthLocationMatches(item, []string{"California"}) {
		t.Fatal("expected region to match")
	}
	if proxyHealthLocationMatches(item, []string{"JP"}) {
		t.Fatal("unexpected match for unrelated country")
	}
}

package backend

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"
	"trace-browser/backend/internal/config"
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

func TestProxyRoutePatternMatchesMultipleDomainsAndRequestPaths(t *testing.T) {
	tests := []struct {
		pattern string
		target  string
		want    bool
	}{
		{pattern: "ip138.com, ipip.net", target: "https://ipip.net/", want: true},
		{pattern: "api.openai.com/v1/*, chat.example.com", target: "https://api.openai.com/v1/chat/completions", want: true},
		{pattern: "api.openai.com/v1/*", target: "https://api.openai.com/other", want: false},
		{pattern: "/api/chat/*", target: "https://example.com/api/chat/completions", want: true},
		{pattern: "*.example.com", target: "https://example.com/path", want: true},
		{pattern: "*.example.com", target: "https://other-example.com/path", want: false},
	}
	for _, item := range tests {
		if got := proxyRoutePatternMatches(item.pattern, item.target); got != item.want {
			t.Fatalf("proxyRoutePatternMatches(%q, %q) = %v, want %v", item.pattern, item.target, got, item.want)
		}
	}
}

func TestProxyRouteConnectTargetSupportsAllHTTPAuthorityForms(t *testing.T) {
	tests := []struct {
		name string
		req  *http.Request
		want string
	}{
		{
			name: "request host",
			req:  &http.Request{Host: "ippure.com:443"},
			want: "ippure.com:443",
		},
		{
			name: "url host",
			req:  &http.Request{URL: &url.URL{Host: "ippure.com:443"}},
			want: "ippure.com:443",
		},
		{
			name: "opaque authority",
			req:  &http.Request{URL: &url.URL{Opaque: "ippure.com:443"}},
			want: "ippure.com:443",
		},
		{
			name: "authority wins over host header",
			req:  &http.Request{Host: "127.0.0.1:19001", URL: &url.URL{Opaque: "ippure.com:443"}},
			want: "ippure.com:443",
		},
	}
	for _, item := range tests {
		t.Run(item.name, func(t *testing.T) {
			if got := proxyRouteConnectTarget(item.req); got != item.want {
				t.Fatalf("proxyRouteConnectTarget() = %q, want %q", got, item.want)
			}
			host := proxyRouteHost(item.want)
			if host != "ippure.com" {
				t.Fatalf("proxyRouteHost(%q) = %q, want ippure.com", item.want, host)
			}
			if !proxyRoutePatternMatches("*.ippure.com", host) {
				t.Fatalf("expected *.ippure.com to match %q", host)
			}
		})
	}
}

func TestNormalizeProxyRouteRuleSupportsMultipleAddressPatterns(t *testing.T) {
	rule, err := normalizeProxyRouteRule(config.BrowserProxyRouteRule{
		RuleId:     "rule-addresses",
		Pattern:    " API.OpenAI.com/v1/*, *.example.com ; /api/chat/* ",
		TargetType: proxyRouteTargetDirect,
		ProxyIds:   []string{"proxy-2", "proxy-1", "proxy-2"},
		Enabled:    true,
	}, 0)
	if err != nil {
		t.Fatalf("normalizeProxyRouteRule failed: %v", err)
	}
	if rule.Pattern != "api.openai.com/v1/*, *.example.com, /api/chat/*" {
		t.Fatalf("normalized pattern = %q", rule.Pattern)
	}
	if len(rule.ProxyIds) != 0 {
		t.Fatalf("direct rule should clear proxy ids, got %#v", rule.ProxyIds)
	}

	rule, err = normalizeProxyRouteRule(config.BrowserProxyRouteRule{
		RuleId:     "rule-proxies",
		Pattern:    "example.com",
		TargetType: proxyRouteTargetProxyID,
		ProxyId:    "proxy-old",
		ProxyIds:   []string{"proxy-2", "proxy-1", "proxy-2"},
		Enabled:    true,
	}, 0)
	if err != nil {
		t.Fatalf("normalize multi-proxy rule failed: %v", err)
	}
	if rule.ProxyId != "proxy-2" || len(rule.ProxyIds) != 2 || rule.ProxyIds[1] != "proxy-1" {
		t.Fatalf("normalized proxy ids = %#v (proxyId=%q)", rule.ProxyIds, rule.ProxyId)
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

func TestNormalizeProxyRouteChainKeepsFixedExitAndClearsSplitRules(t *testing.T) {
	route, err := normalizeProxyRoute(config.BrowserProxyRoute{
		RouteId:           "chain-1",
		RouteName:         "海外前置到英国出口",
		Mode:              proxyRouteModeChain,
		DefaultTargetType: proxyRouteTargetCountry,
		DefaultCountry:    "JP",
		Chain: config.BrowserProxyRouteChain{
			FrontTargetType: proxyRouteTargetProxyID,
			FrontProxyIds:   []string{"front-2", "front-1", "front-2"},
			FinalProxyId:    "exit-uk",
		},
		Rules: []config.BrowserProxyRouteRule{{Pattern: "*.example.com", TargetType: proxyRouteTargetDirect, Enabled: true}},
	})
	if err != nil {
		t.Fatalf("normalizeProxyRoute chain failed: %v", err)
	}
	if route.Mode != proxyRouteModeChain || route.Chain.FinalProxyId != "exit-uk" {
		t.Fatalf("unexpected normalized chain: %#v", route)
	}
	if len(route.Chain.FrontProxyIds) != 2 || route.Chain.FrontProxyIds[1] != "front-1" {
		t.Fatalf("unexpected front proxy ids: %#v", route.Chain.FrontProxyIds)
	}
	if route.DefaultTargetType != proxyRouteTargetDirect || len(route.Rules) != 0 {
		t.Fatalf("chain route retained split configuration: %#v", route)
	}

	_, err = normalizeProxyRoute(config.BrowserProxyRoute{
		RouteName: "invalid chain",
		Mode:      proxyRouteModeChain,
		Chain: config.BrowserProxyRouteChain{
			FrontTargetType: proxyRouteTargetProxyID,
			FrontProxyIds:   []string{"same-node"},
			FinalProxyId:    "same-node",
		},
	})
	if err == nil {
		t.Fatal("expected identical front and final nodes to be rejected")
	}
}

func TestNormalizeProxyRouteHybridKeepsFrontAndSplitRules(t *testing.T) {
	route, err := normalizeProxyRoute(config.BrowserProxyRoute{
		RouteId:           "hybrid-1",
		RouteName:         "海外前置与网站分流",
		Mode:              proxyRouteModeHybrid,
		DefaultTargetType: proxyRouteTargetCountry,
		DefaultCountry:    "JP",
		Chain: config.BrowserProxyRouteChain{
			FrontTargetType: proxyRouteTargetProxyID,
			FrontProxyIds:   []string{"front-2", "front-1", "front-2"},
			FinalProxyId:    "legacy-exit",
		},
		Rules: []config.BrowserProxyRouteRule{{Pattern: "*.example.com", TargetType: proxyRouteTargetCountry, Country: "GB", Enabled: true}},
	})
	if err != nil {
		t.Fatalf("normalizeProxyRoute hybrid failed: %v", err)
	}
	if route.Mode != proxyRouteModeHybrid || route.Chain.FinalProxyId != "" {
		t.Fatalf("unexpected normalized hybrid route: %#v", route)
	}
	if len(route.Chain.FrontProxyIds) != 2 || route.Chain.FrontProxyIds[1] != "front-1" {
		t.Fatalf("unexpected hybrid front proxy ids: %#v", route.Chain.FrontProxyIds)
	}
	if route.DefaultTargetType != proxyRouteTargetCountry || route.DefaultCountry != "JP" || len(route.Rules) != 1 || route.Rules[0].Country != "GB" {
		t.Fatalf("hybrid route lost split configuration: %#v", route)
	}
}

func TestSelectChainedRouteKeepsFailedDirectCheckExitAndRotatesOnlyFronts(t *testing.T) {
	bridge := &proxyRoutingBridge{}
	route := BrowserProxyRoute{
		Mode: proxyRouteModeChain,
		Chain: config.BrowserProxyRouteChain{
			FrontTargetType: proxyRouteTargetProxyID,
			FrontProxyIds:   []string{"front-failed", "front-ok"},
			FinalProxyId:    "fixed-exit",
		},
	}
	proxies := []BrowserProxy{
		{ProxyId: "front-failed", ProxyName: "Front failed", ProxyConfig: "socks5://127.0.0.1:1001", LastTestedAt: time.Now().Format(time.RFC3339), LastTestOk: false},
		{ProxyId: "front-ok", ProxyName: "Front OK", ProxyConfig: "socks5://127.0.0.1:1002", LastTestedAt: "2026-08-04T00:00:00Z", LastTestOk: true},
		// A wall-in-wall final node may fail its direct probe. Chain selection
		// must still keep it fixed and validate it through the selected front.
		{ProxyId: "fixed-exit", ProxyName: "Fixed exit", ProxyConfig: "http://exit.example.com:8080", LastTestedAt: time.Now().Format(time.RFC3339), LastTestOk: false},
	}
	selection, err := bridge.selectChainedRoute(route, proxies)
	if err != nil {
		t.Fatalf("selectChainedRoute failed: %v", err)
	}
	if selection.primary.ProxyId != "fixed-exit" {
		t.Fatalf("fixed final exit changed: %#v", selection.primary)
	}
	if len(selection.candidates) != 1 || selection.candidates[0].front.ProxyId != "front-ok" || selection.candidates[0].exit.ProxyId != "fixed-exit" || !selection.candidates[0].chained {
		t.Fatalf("unexpected front candidates: %#v", selection.candidates)
	}
}

func TestBuildHybridRouteSelectionKeepsFinalPriorityAcrossFrontFailover(t *testing.T) {
	selection := proxyRouteSelection{
		targetType: proxyRouteTargetProxyID,
		primary:    BrowserProxy{ProxyId: "exit-primary"},
		candidates: proxyRouteExitCandidates([]BrowserProxy{{ProxyId: "exit-primary"}, {ProxyId: "exit-fallback"}}),
	}
	selection = buildHybridRouteSelection(selection, []BrowserProxy{{ProxyId: "front-a"}, {ProxyId: "front-b"}})

	want := [][2]string{
		{"exit-primary", "front-a"},
		{"exit-primary", "front-b"},
		{"exit-fallback", "front-a"},
		{"exit-fallback", "front-b"},
	}
	if selection.targetType != proxyRouteModeHybrid || len(selection.candidates) != len(want) {
		t.Fatalf("unexpected hybrid selection: %#v", selection)
	}
	for index, candidate := range selection.candidates {
		if candidate.exit.ProxyId != want[index][0] || candidate.front.ProxyId != want[index][1] || !candidate.chained {
			t.Fatalf("hybrid candidate %d = %#v, want exit=%s front=%s", index, candidate, want[index][0], want[index][1])
		}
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

func TestReadProxyRouteTLSRecordKeepsTLSAndNonTLSPayloadsDistinct(t *testing.T) {
	conn, peer := net.Pipe()
	defer conn.Close()
	defer peer.Close()

	tlsPayload := []byte{0x16, 0x03, 0x03, 0x00, 0x03, 0x01, 0x02, 0x03}
	got, looksLikeTLS, err := readProxyRouteTLSRecord(conn, bytes.NewReader(tlsPayload))
	if err != nil || !looksLikeTLS || !bytes.Equal(got, tlsPayload) {
		t.Fatalf("TLS record = %#v, looksLikeTLS=%v, err=%v", got, looksLikeTLS, err)
	}

	nonTLSPayload := []byte("GET / HTTP/1.1\r\n\r\n")
	reader := bytes.NewReader(nonTLSPayload)
	got, looksLikeTLS, err = readProxyRouteTLSRecord(conn, reader)
	remainder := make([]byte, reader.Len())
	_, _ = reader.Read(remainder)
	got = append(got, remainder...)
	if err != nil || looksLikeTLS || !bytes.Equal(got, nonTLSPayload) {
		t.Fatalf("non-TLS payload = %#v, looksLikeTLS=%v, err=%v", got, looksLikeTLS, err)
	}
}

func TestReadProxyRouteTLSRecordLeavesEarlyApplicationDataUnread(t *testing.T) {
	conn, peer := net.Pipe()
	defer conn.Close()
	defer peer.Close()
	hello := []byte{0x16, 0x03, 0x03, 0x00, 0x03, 0x01, 0x02, 0x03}
	early := []byte{0x17, 0x03, 0x03, 0x00, 0x01, 0x42}
	reader := bytes.NewReader(append(append([]byte{}, hello...), early...))
	got, tls, err := readProxyRouteTLSRecord(conn, reader)
	if err != nil || !tls || !bytes.Equal(got, hello) || reader.Len() != len(early) {
		t.Fatalf("early application data consumed by replayable handshake: %x %d %v", got, reader.Len(), err)
	}
}

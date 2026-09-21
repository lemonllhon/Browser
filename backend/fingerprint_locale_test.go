package backend

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/config"
)

func localeTestProxy(id, country, timezone string) BrowserProxy {
	health := ProxyIPHealthResult{Ok: true, Country: country, RawData: map[string]interface{}{"timezone": timezone}}
	payload, _ := json.Marshal(health)
	return BrowserProxy{ProxyId: id, ProxyName: "misleading node name", ProxyConfig: "http://" + id + ".example:8080", LastTestOk: true, LastIPHealthJSON: string(payload)}
}

func localeTestProfile(locale browser.FingerprintLocaleIntent) *BrowserProfile {
	return &BrowserProfile{
		ProfileId: "locale-profile", ProxyId: "jp",
		FingerprintRootSeed: strings.Repeat("ab", 32),
		FingerprintIntent: browser.FingerprintIntentProjection{FingerprintIntent: browser.FingerprintIntent{
			ContractVersion: 2, RequestedPlatform: "windows", RequestedProfileMode: "auto", LocaleIntent: locale,
		}},
	}
}

func TestProfileLaunchFingerprintIntentUsesHealthLocale(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	tests := []struct {
		name   string
		health string
		want   browser.FingerprintLocaleIntent
	}{
		{"country maps to language and timezone", `{"ok":true,"country":"Japan"}`, browser.FingerprintLocaleIntent{Region: "JP", Lang: "ja-JP", Timezone: "Asia/Tokyo"}},
		{"exact timezone wins", `{"ok":true,"country":"United States","rawData":{"timezone":"America/Los_Angeles"}}`, browser.FingerprintLocaleIntent{Region: "US", Lang: "en-US", Timezone: "America/Los_Angeles"}},
		{"country code and nested timezone", `{"ok":true,"country":"Poland","rawData":{"countryCode":"PL","location":{"timezone":"Europe/Warsaw"}}}`, browser.FingerprintLocaleIntent{Region: "PL", Lang: "pl-PL", Timezone: "Europe/Warsaw"}},
		{"retained country after failed health lookup", `{"ok":false,"country":"JP"}`, browser.FingerprintLocaleIntent{Region: "JP", Lang: "ja-JP", Timezone: "Asia/Tokyo"}},
		{"unknown country clears stale locale", `{"ok":true,"country":"unknown"}`, browser.FingerprintLocaleIntent{}},
		{"missing health clears stale locale", "", browser.FingerprintLocaleIntent{}},
		{"invalid health clears stale locale", "invalid", browser.FingerprintLocaleIntent{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			profile := localeTestProfile(browser.FingerprintLocaleIntent{Lang: "zh-CN", Timezone: "Asia/Shanghai"})
			before := profile.FingerprintIntent
			intent := app.profileLaunchFingerprintIntent(profile, []BrowserProxy{{ProxyId: "jp", ProxyName: "US fake label", LastIPHealthJSON: test.health}})
			if intent.LocaleIntent != test.want {
				t.Fatalf("locale = %+v, want %+v", intent.LocaleIntent, test.want)
			}
			args, err := browser.FinalizeFingerprintCLI(intent, profile.FingerprintRootSeed)
			if err != nil {
				t.Fatal(err)
			}
			if launchArgValue(args, "--lang") != test.want.Lang || launchArgValue(args, "--timezone") != test.want.Timezone {
				t.Fatalf("unexpected locale arguments: %v", args)
			}
			if !reflect.DeepEqual(profile.FingerprintIntent, before) {
				t.Fatal("launch resolved locale was persisted into automatic intent")
			}
		})
	}
}

func TestProfileLaunchFingerprintIntentPreservesManualRegion(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profile := localeTestProfile(browser.FingerprintLocaleIntent{Region: "GB", Lang: "en-GB", Timezone: "Europe/London"})
	intent := app.profileLaunchFingerprintIntent(profile, []BrowserProxy{localeTestProxy("jp", "JP", "Asia/Tokyo")})
	if !reflect.DeepEqual(intent, profile.FingerprintIntent.FingerprintIntent) {
		t.Fatalf("manual locale changed: %+v", intent)
	}
}

func TestProfileLaunchFingerprintIntentFollowsSelectedPoolExit(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	proxies := []BrowserProxy{localeTestProxy("jp", "JP", "Asia/Tokyo"), localeTestProxy("us", "US", "America/Los_Angeles")}
	profile := localeTestProfile(browser.FingerprintLocaleIntent{})
	profile.AutoProxySwitchEnabled = true
	profile.AutoProxySwitchLastProxyId = "us"
	intent := app.profileLaunchFingerprintIntent(profile, proxies)
	if intent.LocaleIntent.Lang != "en-US" || intent.LocaleIntent.Timezone != "America/Los_Angeles" {
		t.Fatalf("used fixed node instead of selected pool exit: %+v", intent.LocaleIntent)
	}
	app.switchBridgeRefs[profile.ProfileId] = &switchingProxyBridge{hasCurrent: true, current: proxies[0]}
	intent = app.profileLaunchFingerprintIntent(profile, proxies)
	if intent.LocaleIntent.Lang != "ja-JP" {
		t.Fatalf("active pool node must override old selection: %+v", intent.LocaleIntent)
	}
	if profile.FingerprintIntent.LocaleIntent.Region != "" {
		t.Fatal("automatic region was pinned")
	}
}

func TestProfileLaunchFingerprintIntentMatchesDirectProxyConfig(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	proxy := localeTestProxy("jp", "JP", "Asia/Tokyo")
	profile := localeTestProfile(browser.FingerprintLocaleIntent{})
	profile.ProxyId = ""
	profile.ProxyConfig = proxy.ProxyConfig
	if got := app.profileLaunchFingerprintIntent(profile, []BrowserProxy{proxy}); got.LocaleIntent.Lang != "ja-JP" {
		t.Fatalf("direct config did not reuse its node health: %+v", got.LocaleIntent)
	}
	profile.ProxyConfig = ""
	if got := app.profileLaunchFingerprintIntent(profile, []BrowserProxy{proxy}); got.LocaleIntent != (browser.FingerprintLocaleIntent{}) {
		t.Fatalf("no selected node must not borrow another node's locale: %+v", got.LocaleIntent)
	}
}

func TestProfileLaunchFingerprintIntentFollowsRouteExit(t *testing.T) {
	tests := []struct {
		name  string
		route BrowserProxyRoute
		want  string
	}{
		{"fixed default", BrowserProxyRoute{DefaultTargetType: proxyRouteTargetProxyID, DefaultProxyId: "jp"}, "ja-JP"},
		{"country default", BrowserProxyRoute{DefaultTargetType: proxyRouteTargetCountry, DefaultCountry: "US"}, "en-US"},
		{"missing default fallback", BrowserProxyRoute{DefaultTargetType: proxyRouteTargetProxyID, DefaultProxyId: "missing", DefaultFallbackCountry: "US"}, "en-US"},
		{"chain final exit", BrowserProxyRoute{Mode: proxyRouteModeChain, Chain: config.BrowserProxyRouteChain{FrontTargetType: proxyRouteTargetProxyID, FrontProxyIds: []string{"jp"}, FinalProxyId: "us"}}, "en-US"},
		{"hybrid final exit", BrowserProxyRoute{Mode: proxyRouteModeHybrid, DefaultTargetType: proxyRouteTargetProxyID, DefaultProxyId: "us", Chain: config.BrowserProxyRouteChain{FrontTargetType: proxyRouteTargetProxyID, FrontProxyIds: []string{"jp"}}}, "en-US"},
		{"direct default", BrowserProxyRoute{DefaultTargetType: proxyRouteTargetDirect}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app := newRuntimeStateTestApp(t.TempDir())
			test.route.RouteId, test.route.Enabled = "route", true
			app.config.Browser.ProxyRoutes = []BrowserProxyRoute{test.route}
			profile := localeTestProfile(browser.FingerprintLocaleIntent{})
			profile.ProxyRouteID = "route"
			intent := app.profileLaunchFingerprintIntent(profile, []BrowserProxy{localeTestProxy("jp", "JP", "Asia/Tokyo"), localeTestProxy("us", "US", "America/Los_Angeles")})
			if intent.LocaleIntent.Lang != test.want {
				t.Fatalf("route locale = %+v, want lang %q", intent.LocaleIntent, test.want)
			}
		})
	}
}

func TestProfileLaunchFingerprintIntentUsesRememberedRouteExit(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	route := BrowserProxyRoute{RouteId: "route", Enabled: true, DefaultTargetType: proxyRouteTargetCountry, DefaultCountry: "US"}
	app.config.Browser.ProxyRoutes = []BrowserProxyRoute{route}
	profile := localeTestProfile(browser.FingerprintLocaleIntent{})
	profile.ProxyRouteID = "route"
	proxies := []BrowserProxy{localeTestProxy("east", "US", "America/New_York"), localeTestProxy("west", "US", "America/Los_Angeles")}
	bridge := newProxyRoutingBridge(app, profile, route)
	app.proxyRouteBridgeRefs[profile.ProfileId] = bridge
	app.availabilityService().rememberPath(bridge.failureScope(""), proxyPathKey(proxyRouteCandidate{exit: proxies[1]}))
	intent := app.profileLaunchFingerprintIntent(profile, proxies)
	if intent.LocaleIntent.Timezone != "America/Los_Angeles" {
		t.Fatalf("locale ignored remembered route exit: %+v", intent.LocaleIntent)
	}
}

func TestSanitizeManagedLaunchArgsProtectsLocale(t *testing.T) {
	got, removed := sanitizeManagedLaunchArgs([]string{"--incognito", "--lang=zh-CN", "--timezone", "Asia/Shanghai", "--accept-lang", "zh-CN,zh", "--LANG=en-US", "--disable-sync"})
	if !reflect.DeepEqual(got, []string{"--incognito", "--disable-sync"}) {
		t.Fatalf("locale overrides remain: %v", got)
	}
	if !reflect.DeepEqual(removed, []string{"--lang", "--timezone", "--accept-lang"}) {
		t.Fatalf("unexpected removed flags: %v", removed)
	}
}

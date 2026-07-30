package backend

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestChooseProxyLaunchFailoverPrefersSameCountry(t *testing.T) {
	failed := BrowserProxy{
		ProxyId:          "failed-us",
		ProxyName:        "US Failed",
		ProxyConfig:      "http://127.0.0.1:18080",
		LastTestedAt:     time.Now().Format(time.RFC3339),
		LastTestOk:       false,
		LastIPHealthJSON: testProxyHealthJSON(true, "US"),
	}
	proxies := []BrowserProxy{
		failed,
		{ProxyId: "jp-fast", ProxyName: "JP Fast", ProxyConfig: "http://127.0.0.1:18081", LastTestOk: true, LastLatencyMs: 10, LastIPHealthJSON: testProxyHealthJSON(true, "JP")},
		{ProxyId: "us-ok", ProxyName: "US OK", ProxyConfig: "http://127.0.0.1:18082", LastTestOk: true, LastLatencyMs: 300, LastIPHealthJSON: testProxyHealthJSON(true, "United States")},
	}

	got, ok := chooseProxyLaunchFailover(failed, proxies)
	if !ok {
		t.Fatal("expected fallback proxy")
	}
	if got.ProxyId != "us-ok" {
		t.Fatalf("expected same-country fallback, got %s", got.ProxyId)
	}
}

func TestChooseProxyLaunchFailoverUsesLastKnownCountryOnFailedHealth(t *testing.T) {
	failed := BrowserProxy{
		ProxyId:          "failed-us",
		ProxyName:        "US Failed",
		ProxyConfig:      "http://127.0.0.1:18080",
		LastIPHealthJSON: testProxyHealthJSON(false, "US"),
	}
	proxies := []BrowserProxy{
		failed,
		{ProxyId: "jp-ok", ProxyName: "JP OK", ProxyConfig: "http://127.0.0.1:18081", LastTestOk: true, LastIPHealthJSON: testProxyHealthJSON(true, "JP")},
		{ProxyId: "us-ok", ProxyName: "US OK", ProxyConfig: "http://127.0.0.1:18082", LastTestOk: true, LastIPHealthJSON: testProxyHealthJSON(true, "US")},
	}

	got, ok := chooseProxyLaunchFailover(failed, proxies)
	if !ok {
		t.Fatal("expected fallback proxy")
	}
	if got.ProxyId != "us-ok" {
		t.Fatalf("expected same-country fallback from last known failed health, got %s", got.ProxyId)
	}
}

func TestPrepareProfileProxyForLaunchKeepsSpecifiedProxy(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "profile-fixed-proxy"
	cached := &BrowserProfile{
		ProfileId:   profileID,
		ProfileName: "Fixed Proxy",
		ProxyId:     "failed-us",
		ProxyConfig: "http://127.0.0.1:18080",
	}
	app.browserMgr.Profiles[profileID] = cached
	profileDAO := &profileDAOListStub{profiles: []*BrowserProfile{cached}}
	app.browserMgr.ProfileDAO = profileDAO

	proxies := []BrowserProxy{
		{ProxyId: "failed-us", ProxyName: "US Failed", ProxyConfig: "http://127.0.0.1:18080", LastTestedAt: time.Now().Format(time.RFC3339), LastTestOk: false, LastIPHealthJSON: testProxyHealthJSON(true, "US")},
		{ProxyId: "us-ok", ProxyName: "US OK", ProxyConfig: "http://127.0.0.1:18082", LastTestOk: true, LastLatencyMs: 120, LastIPHealthJSON: testProxyHealthJSON(true, "US")},
		{ProxyId: "jp-ok", ProxyName: "JP OK", ProxyConfig: "http://127.0.0.1:18083", LastTestOk: true, LastLatencyMs: 10, LastIPHealthJSON: testProxyHealthJSON(true, "JP")},
	}
	startSnapshot := *cached

	app.prepareProfileProxyForLaunch(&startSnapshot, proxies)

	if startSnapshot.ProxyId != "failed-us" {
		t.Fatalf("expected start snapshot to keep specified proxy, got %s", startSnapshot.ProxyId)
	}
	if cached.ProxyId != "failed-us" {
		t.Fatalf("expected cached profile to keep specified proxy, got %s", cached.ProxyId)
	}
	persisted, err := profileDAO.GetById(profileID)
	if err != nil {
		t.Fatalf("expected persisted profile: %v", err)
	}
	if persisted.ProxyId != "failed-us" {
		t.Fatalf("expected persisted profile to keep specified proxy, got %s", persisted.ProxyId)
	}
}

func TestChooseSwitchProxyCandidatesAvoidsFailedAndKeepsCountry(t *testing.T) {
	current := BrowserProxy{
		ProxyId:          "failed-us",
		ProxyConfig:      "http://127.0.0.1:18080",
		LastTestedAt:     time.Now().Format(time.RFC3339),
		LastTestOk:       false,
		LastIPHealthJSON: testProxyHealthJSON(true, "US"),
	}
	candidates := []BrowserProxy{
		{ProxyId: "jp-ok", ProxyConfig: "http://127.0.0.1:18081", LastTestOk: true, LastIPHealthJSON: testProxyHealthJSON(true, "JP")},
		{ProxyId: "us-ok", ProxyConfig: "http://127.0.0.1:18082", LastTestOk: true, LastIPHealthJSON: testProxyHealthJSON(true, "US")},
		{ProxyId: "us-bad", ProxyConfig: "http://127.0.0.1:18083", LastTestedAt: time.Now().Format(time.RFC3339), LastTestOk: false, LastIPHealthJSON: testProxyHealthJSON(true, "US")},
	}

	got := chooseSwitchProxyCandidates(candidates, current, true)
	if len(got) != 1 || got[0].ProxyId != "us-ok" {
		t.Fatalf("expected only healthy same-country candidate, got %#v", got)
	}
}

func TestStartProfileSwitchBridgePersistsInitialProxy(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "profile-switch-initial"
	profile := &BrowserProfile{
		ProfileId:                    profileID,
		ProfileName:                  "Switch Initial",
		AutoProxySwitchEnabled:       true,
		AutoProxySwitchMode:          "manual",
		AutoProxySwitchIntervalM:     5,
		AutoProxySwitchRotateByGroup: false,
	}
	app.browserMgr.Profiles[profileID] = profile
	profileDAO := &profileDAOListStub{profiles: []*BrowserProfile{profile}}
	app.browserMgr.ProfileDAO = profileDAO
	app.browserMgr.ProxyDAO = &proxyDAOListStub{proxies: []BrowserProxy{
		{ProxyId: "p1", ProxyName: "Proxy 1", ProxyConfig: "http://127.0.0.1:18080", LastTestOk: true},
	}}

	proxyURL, err := app.startProfileSwitchBridge(profile)
	if err != nil {
		t.Fatalf("startProfileSwitchBridge returned error: %v", err)
	}
	defer app.releaseProfileSwitchBridge(profileID)
	if !strings.HasPrefix(proxyURL, "http://127.0.0.1:") {
		t.Fatalf("unexpected switch proxy url: %s", proxyURL)
	}
	if profile.AutoProxySwitchLastProxyId != "p1" {
		t.Fatalf("expected profile snapshot last proxy p1, got %q", profile.AutoProxySwitchLastProxyId)
	}
	persisted, err := profileDAO.GetById(profileID)
	if err != nil {
		t.Fatalf("expected persisted profile: %v", err)
	}
	if persisted.AutoProxySwitchLastProxyId != "p1" {
		t.Fatalf("expected persisted last proxy p1, got %q", persisted.AutoProxySwitchLastProxyId)
	}
}

func TestStartProfileSwitchBridgeReusesLastHealthyProxy(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "profile-switch-reuse"
	profile := &BrowserProfile{
		ProfileId:                    profileID,
		ProfileName:                  "Switch Reuse",
		AutoProxySwitchEnabled:       true,
		AutoProxySwitchMode:          "manual",
		AutoProxySwitchIntervalM:     5,
		AutoProxySwitchLastProxyId:   "p1",
		AutoProxySwitchRotateByGroup: false,
	}
	app.browserMgr.Profiles[profileID] = profile
	profileDAO := &profileDAOListStub{profiles: []*BrowserProfile{profile}}
	app.browserMgr.ProfileDAO = profileDAO
	app.browserMgr.ProxyDAO = &proxyDAOListStub{proxies: []BrowserProxy{
		{ProxyId: "p1", ProxyName: "Proxy 1", ProxyConfig: "http://127.0.0.1:18080", LastTestOk: true, LastIPHealthJSON: testProxyHealthJSON(true, "US")},
		{ProxyId: "p2", ProxyName: "Proxy 2", ProxyConfig: "http://127.0.0.1:18081", LastTestOk: true, LastIPHealthJSON: testProxyHealthJSON(true, "US")},
	}}

	proxyURL, err := app.startProfileSwitchBridge(profile)
	if err != nil {
		t.Fatalf("startProfileSwitchBridge returned error: %v", err)
	}
	defer app.releaseProfileSwitchBridge(profileID)
	if !strings.HasPrefix(proxyURL, "http://127.0.0.1:") {
		t.Fatalf("unexpected switch proxy url: %s", proxyURL)
	}
	if profile.AutoProxySwitchLastProxyId != "p1" {
		t.Fatalf("expected profile snapshot to reuse p1, got %q", profile.AutoProxySwitchLastProxyId)
	}
	persisted, err := profileDAO.GetById(profileID)
	if err != nil {
		t.Fatalf("expected persisted profile: %v", err)
	}
	if persisted.AutoProxySwitchLastProxyId != "p1" {
		t.Fatalf("expected persisted proxy p1, got %q", persisted.AutoProxySwitchLastProxyId)
	}
}

func TestStartProfileSwitchBridgeFallsBackFromFailedLastProxyByCountry(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "profile-switch-fallback"
	profile := &BrowserProfile{
		ProfileId:                    profileID,
		ProfileName:                  "Switch Fallback",
		AutoProxySwitchEnabled:       true,
		AutoProxySwitchMode:          "manual",
		AutoProxySwitchIntervalM:     5,
		AutoProxySwitchLastProxyId:   "failed-us",
		AutoProxySwitchRotateByGroup: false,
	}
	app.browserMgr.Profiles[profileID] = profile
	profileDAO := &profileDAOListStub{profiles: []*BrowserProfile{profile}}
	app.browserMgr.ProfileDAO = profileDAO
	app.browserMgr.ProxyDAO = &proxyDAOListStub{proxies: []BrowserProxy{
		{ProxyId: "failed-us", ProxyName: "US Failed", ProxyConfig: "http://127.0.0.1:18080", LastTestedAt: time.Now().Format(time.RFC3339), LastTestOk: false, LastIPHealthJSON: testProxyHealthJSON(true, "US")},
		{ProxyId: "us-ok", ProxyName: "US OK", ProxyConfig: "http://127.0.0.1:18081", LastTestOk: true, LastIPHealthJSON: testProxyHealthJSON(true, "US")},
		{ProxyId: "jp-ok", ProxyName: "JP OK", ProxyConfig: "http://127.0.0.1:18082", LastTestOk: true, LastIPHealthJSON: testProxyHealthJSON(true, "JP")},
	}}

	proxyURL, err := app.startProfileSwitchBridge(profile)
	if err != nil {
		t.Fatalf("startProfileSwitchBridge returned error: %v", err)
	}
	defer app.releaseProfileSwitchBridge(profileID)
	if !strings.HasPrefix(proxyURL, "http://127.0.0.1:") {
		t.Fatalf("unexpected switch proxy url: %s", proxyURL)
	}
	if profile.AutoProxySwitchLastProxyId != "us-ok" {
		t.Fatalf("expected same-country fallback us-ok, got %q", profile.AutoProxySwitchLastProxyId)
	}
	persisted, err := profileDAO.GetById(profileID)
	if err != nil {
		t.Fatalf("expected persisted profile: %v", err)
	}
	if persisted.AutoProxySwitchLastProxyId != "us-ok" {
		t.Fatalf("expected persisted proxy us-ok, got %q", persisted.AutoProxySwitchLastProxyId)
	}
}

func TestStartProfileSwitchBridgeRotateByGroupDoesNotReuseLastProxy(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "profile-switch-rotate-group"
	profile := &BrowserProfile{
		ProfileId:                    profileID,
		ProfileName:                  "Switch Rotate Group",
		AutoProxySwitchEnabled:       true,
		AutoProxySwitchMode:          "manual",
		AutoProxySwitchIntervalM:     5,
		AutoProxySwitchLastProxyId:   "p1",
		AutoProxySwitchRotateByGroup: true,
	}
	app.browserMgr.Profiles[profileID] = profile
	profileDAO := &profileDAOListStub{profiles: []*BrowserProfile{profile}}
	app.browserMgr.ProfileDAO = profileDAO
	app.browserMgr.ProxyDAO = &proxyDAOListStub{proxies: []BrowserProxy{
		{ProxyId: "p1", ProxyName: "Proxy 1", ProxyConfig: "http://127.0.0.1:18080", GroupName: "A", LastTestOk: true},
		{ProxyId: "p2", ProxyName: "Proxy 2", ProxyConfig: "http://127.0.0.1:18081", GroupName: "B", LastTestOk: true},
	}}

	proxyURL, err := app.startProfileSwitchBridge(profile)
	if err != nil {
		t.Fatalf("startProfileSwitchBridge returned error: %v", err)
	}
	defer app.releaseProfileSwitchBridge(profileID)
	if !strings.HasPrefix(proxyURL, "http://127.0.0.1:") {
		t.Fatalf("unexpected switch proxy url: %s", proxyURL)
	}
	if profile.AutoProxySwitchLastProxyId != "p2" {
		t.Fatalf("expected rotate-by-group startup to select p2, got %q", profile.AutoProxySwitchLastProxyId)
	}
	persisted, err := profileDAO.GetById(profileID)
	if err != nil {
		t.Fatalf("expected persisted profile: %v", err)
	}
	if persisted.AutoProxySwitchLastProxyId != "p2" {
		t.Fatalf("expected persisted proxy p2, got %q", persisted.AutoProxySwitchLastProxyId)
	}
}

func TestApplyAutoLocaleFingerprintArgsUsesProxyCountry(t *testing.T) {
	got := applyAutoLocaleFingerprintArgs([]string{"--fingerprint=123"}, "United States")
	if !containsLaunchArg(got, "--lang=en-US") {
		t.Fatalf("expected US lang to be injected, got %v", got)
	}
	if launchArgValue(got, "--timezone") != "" {
		t.Fatalf("country-only hint must not invent a timezone, got %v", got)
	}
}

func TestApplyAutoLocaleFingerprintArgsUsesExtendedCountryCode(t *testing.T) {
	got := applyAutoLocaleFingerprintArgs([]string{"--fingerprint=123"}, "PL")
	if !containsLaunchArg(got, "--fingerprint-region=PL") || !containsLaunchArg(got, "--lang=pl-PL") {
		t.Fatalf("expected PL locale to be injected from extended preset map, got %v", got)
	}
	if launchArgValue(got, "--timezone") != "" {
		t.Fatalf("country-only hint must not invent a timezone, got %v", got)
	}
}

func TestProxyHealthCountryCodeUsesRawCountryCode(t *testing.T) {
	result := ProxyIPHealthResult{
		Ok:      true,
		Country: "Poland",
		RawData: map[string]interface{}{
			"countryCode": "PL",
		},
	}
	payload, _ := json.Marshal(result)
	got := proxyHealthCountryCode(BrowserProxy{ProxyId: "pl", LastIPHealthJSON: string(payload)})
	if got != "PL" {
		t.Fatalf("expected raw countryCode to normalize to PL, got %q", got)
	}
}

func TestApplyAutoLocaleFingerprintArgsPreservesManualLocale(t *testing.T) {
	args := []string{"--fingerprint=123", "--lang=ja-JP", "--timezone=Asia/Tokyo"}
	got := applyAutoLocaleFingerprintArgs(args, "")
	if len(got) != len(args) {
		t.Fatalf("manual locale should not add args, got %v", got)
	}
	if !containsLaunchArg(got, "--lang=ja-JP") || !containsLaunchArg(got, "--timezone=Asia/Tokyo") {
		t.Fatalf("manual locale should be preserved, got %v", got)
	}
}

func TestApplyAutoLocaleFingerprintArgsOverridesTimezoneFromProxyIP(t *testing.T) {
	args := []string{"--fingerprint=123", "--lang=zh-CN", "--timezone=Asia/Shanghai"}
	got := applyAutoLocaleFingerprintArgs(args, "US", "America/Los_Angeles")
	if launchArgValue(got, "--timezone") != "America/Los_Angeles" {
		t.Fatalf("expected proxy IP timezone to override manual timezone, got %v", got)
	}
	if countLaunchArgs(got, "--timezone") != 1 {
		t.Fatalf("expected exactly one timezone argument, got %v", got)
	}
}

func TestApplyAutoLocaleFingerprintArgsKeepsTimezoneWhenProxyTimezoneMissing(t *testing.T) {
	args := []string{"--fingerprint=123", "--timezone=Asia/Tokyo"}
	got := applyAutoLocaleFingerprintArgs(args, "US")
	if launchArgValue(got, "--timezone") != "Asia/Tokyo" {
		t.Fatalf("expected existing timezone to remain unchanged, got %v", got)
	}
}

func TestApplyAutoLocaleFingerprintArgsDoesNotRandomizeWithoutLocaleHints(t *testing.T) {
	args := []string{"--fingerprint=123"}
	got := applyAutoLocaleFingerprintArgs(args, "")
	if len(got) != len(args) {
		t.Fatalf("expected locale args to remain absent without hints, got %v", got)
	}
}

func TestProxyHealthTimezoneUsesRawTimezone(t *testing.T) {
	result := ProxyIPHealthResult{
		Ok:      true,
		Country: "United States",
		RawData: map[string]interface{}{
			"timezone": "America/Los_Angeles",
		},
	}
	payload, _ := json.Marshal(result)
	got := proxyHealthTimezone(BrowserProxy{ProxyId: "us", LastIPHealthJSON: string(payload)})
	if got != "America/Los_Angeles" {
		t.Fatalf("expected raw IP timezone, got %q", got)
	}
}

func TestProxyHealthTimezoneDoesNotGuessFromCountry(t *testing.T) {
	result := ProxyIPHealthResult{Ok: true, Country: "PL"}
	payload, _ := json.Marshal(result)
	got := proxyHealthTimezone(BrowserProxy{ProxyId: "pl", LastIPHealthJSON: string(payload)})
	if got != "" {
		t.Fatalf("country-only health must not provide an exact timezone, got %q", got)
	}
}

func TestPreserveProxyHealthLocationOnFailedProbe(t *testing.T) {
	previous := ProxyIPHealthResult{
		ProxyId: "proxy-1",
		Ok:      true,
		Country: "United States",
		Region:  "California",
		City:    "San Jose",
		RawData: map[string]interface{}{"countryCode": "US"},
	}
	payload, _ := json.Marshal(previous)
	result := ProxyIPHealthResult{ProxyId: "proxy-1", Ok: false, Error: "timeout", RawData: map[string]interface{}{}}
	preserveProxyHealthLocation(&result, []BrowserProxy{{ProxyId: "proxy-1", LastIPHealthJSON: string(payload)}})

	if result.Country != "United States" || result.Region != "California" || result.City != "San Jose" {
		t.Fatalf("failed probe should retain previous location, got %#v", result)
	}
	if got := proxyHealthResultCountryCode(result); got != "US" {
		t.Fatalf("failed probe should retain previous country code, got %q", got)
	}
}

func countLaunchArgs(args []string, key string) int {
	count := 0
	for _, arg := range args {
		trimmed := strings.TrimSpace(arg)
		if trimmed == key || strings.HasPrefix(trimmed, key+"=") {
			count++
		}
	}
	return count
}

func testProxyHealthJSON(ok bool, country string) string {
	result := ProxyIPHealthResult{
		ProxyId:   "test",
		Ok:        ok,
		Source:    "ippure",
		Country:   country,
		UpdatedAt: time.Now().Format(time.RFC3339),
	}
	payload, _ := json.Marshal(result)
	return string(payload)
}

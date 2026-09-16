package backend

import (
	"encoding/json"
	"fmt"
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

func TestPrepareProfileProxyForLaunchKeepsFreshHealthySpecifiedProxy(t *testing.T) {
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
		testFreshHealthyProxy("failed-us", "US Healthy", "http://127.0.0.1:18080", ""),
		{ProxyId: "us-ok", ProxyName: "US OK", ProxyConfig: "http://127.0.0.1:18082", LastTestOk: true, LastLatencyMs: 120, LastIPHealthJSON: testProxyHealthJSON(true, "US")},
		{ProxyId: "jp-ok", ProxyName: "JP OK", ProxyConfig: "http://127.0.0.1:18083", LastTestOk: true, LastLatencyMs: 10, LastIPHealthJSON: testProxyHealthJSON(true, "JP")},
	}
	startSnapshot := *cached

	if err := app.prepareProfileProxyForLaunch(&startSnapshot, proxies); err != nil {
		t.Fatalf("fresh healthy proxy was rejected: %v", err)
	}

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

func TestPrepareProfileProxyForLaunchTimesOutWithExplicitHint(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	// 已到期的启动预算必须在创建快速验证任务之前返回。
	profileID := "profile-timeout-proxy"
	cached := &BrowserProfile{
		ProfileId:   profileID,
		ProfileName: "Timeout Proxy",
		ProxyId:     "stale",
		ProxyConfig: "http://127.0.0.1:18080",
	}
	app.browserMgr.Profiles[profileID] = cached
	app.browserMgr.ProfileDAO = &profileDAOListStub{profiles: []*BrowserProfile{cached}}

	proxies := []BrowserProxy{
		{ProxyId: "stale", ProxyName: "Stale", ProxyConfig: "http://127.0.0.1:18080"},
	}

	// 负预算让调用侧立即得到 DeadlineExceeded。
	startSnapshot := *cached
	err := app.prepareProfileProxyForLaunchWithTimeout(&startSnapshot, proxies, -1*time.Millisecond)
	if err == nil {
		t.Fatal("expected timeout error for stale proxy with already-expired timeout")
	}
	if !strings.Contains(err.Error(), "快速连接验证超时") {
		t.Fatalf("expected explicit timeout hint, got %v", err)
	}
	if startSnapshot.ProxyId != "stale" {
		t.Fatalf("failed startup must keep specified proxy, got %q", startSnapshot.ProxyId)
	}
}

func TestPrepareProfileProxyForLaunchStaleHealthStillFails(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "profile-stale-fails"
	cached := &BrowserProfile{
		ProfileId:   profileID,
		ProfileName: "Stale Fails",
		ProxyId:     "dead",
		ProxyConfig: "http://127.0.0.1:18080",
	}
	app.browserMgr.Profiles[profileID] = cached
	app.browserMgr.ProfileDAO = &profileDAOListStub{profiles: []*BrowserProfile{cached}}

	proxies := []BrowserProxy{
		{
			ProxyId: "dead", ProxyName: "Dead", ProxyConfig: "http://127.0.0.1:18080",
			LastTestedAt: time.Now().Format(time.RFC3339), LastTestOk: false,
			LastIPHealthJSON: testProxyHealthJSON(false, "US"),
		},
	}

	startSnapshot := *cached
	err := app.prepareProfileProxyForLaunchWithTimeout(&startSnapshot, proxies, 2*time.Second)
	if err == nil {
		t.Fatal("expected failure for confirmed-failed proxy")
	}
	if !strings.Contains(err.Error(), "快速连接验证未通过") {
		t.Fatalf("expected stale-health failure hint, got %v", err)
	}
	if startSnapshot.ProxyId != "dead" {
		t.Fatalf("failed startup must keep specified proxy, got %q", startSnapshot.ProxyId)
	}
}

func TestPrepareProfileProxyForLaunchKeepsMissingBindingWhenChecksSkipped(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	app.config.Browser.SkipProfileProxyLaunchHealthCheck = true
	profile := &BrowserProfile{ProxyId: "deleted", ProxyConfig: "http://localhost:8080"}
	err := app.prepareProfileProxyForLaunch(profile, nil)
	if err == nil || !strings.Contains(err.Error(), "节点已不存在") || profile.ProxyId != "deleted" {
		t.Fatalf("skipping health checks must not bypass missing dependency: %#v, %v", profile, err)
	}
}

func TestPrepareProfileProxyForLaunchSkipsViaConfigSwitch(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	app.config.Browser.SkipProfileProxyLaunchHealthCheck = true
	profileID := "profile-skip-check"
	cached := &BrowserProfile{
		ProfileId:   profileID,
		ProfileName: "Skip Check",
		ProxyId:     "dead",
		ProxyConfig: "http://127.0.0.1:18080",
	}
	app.browserMgr.Profiles[profileID] = cached
	app.browserMgr.ProfileDAO = &profileDAOListStub{profiles: []*BrowserProfile{cached}}

	proxies := []BrowserProxy{
		{
			ProxyId: "dead", ProxyName: "Dead", ProxyConfig: "http://127.0.0.1:18080",
			LastTestedAt: time.Now().Format(time.RFC3339), LastTestOk: false,
			LastIPHealthJSON: testProxyHealthJSON(false, "US"),
		},
	}

	if err := app.prepareProfileProxyForLaunch(cached, proxies); err != nil {
		t.Fatalf("config skip switch must bypass health check: %v", err)
	}
}

func TestLastHealthyProxyCandidatesAllowsStaleOkOnly(t *testing.T) {
	proxies := []BrowserProxy{
		{ProxyId: "fresh", ProxyName: "Fresh", ProxyConfig: "http://127.0.0.1:18080", LastTestOk: true, LastIPHealthJSON: testProxyHealthJSON(true, "US")},
		{ProxyId: "stale-ok", ProxyName: "Stale OK", ProxyConfig: "http://127.0.0.1:18081", LastIPHealthJSON: testProxyHealthJSON(true, "US")},
		{ProxyId: "known-failed", ProxyName: "Known Failed", ProxyConfig: "http://127.0.0.1:18082", LastTestOk: false, LastTestedAt: time.Now().Format(time.RFC3339), LastIPHealthJSON: testProxyHealthJSON(false, "US")},
		{ProxyId: "never-tested", ProxyName: "Never Tested", ProxyConfig: "http://127.0.0.1:18083"},
	}

	got := lastHealthyProxyCandidates(proxies, time.Now())
	if len(got) != 2 {
		t.Fatalf("expected fresh+stale-ok only, got %d: %#v", len(got), got)
	}
	seen := map[string]bool{}
	for _, item := range got {
		seen[item.ProxyId] = true
	}
	if !seen["fresh"] || !seen["stale-ok"] {
		t.Fatalf("expected fresh and stale-ok candidates, got %#v", got)
	}
}

func TestPrepareProfileProxyForLaunchSkipsEmptyProxyID(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profile := &BrowserProfile{
		ProfileId:   "profile-no-proxy",
		ProfileName: "No Proxy",
	}
	proxies := []BrowserProxy{
		testFreshHealthyProxy("p1", "Proxy 1", "http://127.0.0.1:18080", ""),
	}
	if err := app.prepareProfileProxyForLaunch(profile, proxies); err != nil {
		t.Fatalf("empty proxy id must skip health check: %v", err)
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
		{ProxyId: "us-bad", ProxyConfig: "http://127.0.0.1:18083", LastTestedAt: time.Now().Format(time.RFC3339), LastTestOk: false, LastIPHealthJSON: testProxyHealthJSON(false, "US")},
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
		testFreshHealthyProxy("p1", "Proxy 1", "http://127.0.0.1:18080", ""),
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

func TestStartProfileSwitchBridgeManualModeSelectsDifferentProxy(t *testing.T) {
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
	if profile.AutoProxySwitchLastProxyId != "p2" {
		t.Fatalf("expected profile snapshot to avoid previous p1 and select p2, got %q", profile.AutoProxySwitchLastProxyId)
	}
	persisted, err := profileDAO.GetById(profileID)
	if err != nil {
		t.Fatalf("expected persisted profile: %v", err)
	}
	if persisted.AutoProxySwitchLastProxyId != "p2" {
		t.Fatalf("expected persisted proxy p2, got %q", persisted.AutoProxySwitchLastProxyId)
	}
}

func TestStartProfileSwitchBridgeManualFixedModeReusesHealthyLastProxy(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "profile-switch-fixed"
	profile := &BrowserProfile{
		ProfileId:                  profileID,
		ProfileName:                "Switch Fixed",
		AutoProxySwitchEnabled:     true,
		AutoProxySwitchMode:        "manual",
		AutoProxySwitchFixed:       true,
		AutoProxySwitchLastProxyId: "p1",
	}
	app.browserMgr.Profiles[profileID] = profile
	app.browserMgr.ProfileDAO = &profileDAOListStub{profiles: []*BrowserProfile{profile}}
	app.browserMgr.ProxyDAO = &proxyDAOListStub{proxies: []BrowserProxy{
		testFreshHealthyProxy("p1", "Proxy 1", "http://127.0.0.1:18080", ""),
		testFreshHealthyProxy("p2", "Proxy 2", "http://127.0.0.1:18081", ""),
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
		t.Fatalf("fixed mode should reuse healthy p1, got %q", profile.AutoProxySwitchLastProxyId)
	}
}

func TestStartProfileSwitchBridgeManualFixedModeFallsBackFromFailedLastProxy(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "profile-switch-fixed-fallback"
	profile := &BrowserProfile{
		ProfileId:                  profileID,
		ProfileName:                "Switch Fixed Fallback",
		AutoProxySwitchEnabled:     true,
		AutoProxySwitchMode:        "manual",
		AutoProxySwitchFixed:       true,
		AutoProxySwitchLastProxyId: "failed",
	}
	app.browserMgr.Profiles[profileID] = profile
	app.browserMgr.ProfileDAO = &profileDAOListStub{profiles: []*BrowserProfile{profile}}
	app.browserMgr.ProxyDAO = &proxyDAOListStub{proxies: []BrowserProxy{
		{ProxyId: "failed", ProxyName: "Failed", ProxyConfig: "http://127.0.0.1:18080", LastTestedAt: time.Now().Format(time.RFC3339)},
		testFreshHealthyProxy("healthy", "Healthy", "http://127.0.0.1:18081", ""),
	}}

	_, err := app.startProfileSwitchBridge(profile)
	if err != nil {
		t.Fatalf("startProfileSwitchBridge returned error: %v", err)
	}
	defer app.releaseProfileSwitchBridge(profileID)
	if profile.AutoProxySwitchLastProxyId != "healthy" {
		t.Fatalf("fixed mode should fall back from failed node, got %q", profile.AutoProxySwitchLastProxyId)
	}
}

func TestStartProfileSwitchBridgeManualModePrioritizesDifferenceBeforeHealthRanking(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "profile-switch-different-before-health"
	profile := &BrowserProfile{
		ProfileId:                  profileID,
		ProfileName:                "Switch Different Before Health",
		AutoProxySwitchEnabled:     true,
		AutoProxySwitchMode:        "manual",
		AutoProxySwitchLastProxyId: "healthy-last",
	}
	app.browserMgr.Profiles[profileID] = profile
	app.browserMgr.ProfileDAO = &profileDAOListStub{profiles: []*BrowserProfile{profile}}
	app.browserMgr.ProxyDAO = &proxyDAOListStub{proxies: []BrowserProxy{
		testFreshHealthyProxy("healthy-last", "Healthy Last", "http://127.0.0.1:18080", ""),
		testFreshHealthyProxy("healthy-next", "Healthy Next", "http://127.0.0.1:18081", ""),
	}}

	proxyURL, err := app.startProfileSwitchBridge(profile)
	if err != nil {
		t.Fatalf("startProfileSwitchBridge returned error: %v", err)
	}
	defer app.releaseProfileSwitchBridge(profileID)
	if !strings.HasPrefix(proxyURL, "http://127.0.0.1:") {
		t.Fatalf("unexpected switch proxy url: %s", proxyURL)
	}
	if profile.AutoProxySwitchLastProxyId != "healthy-next" {
		t.Fatalf("expected hard exclusion of healthy-last, got %q", profile.AutoProxySwitchLastProxyId)
	}
}

func TestStartProfileSwitchBridgeManualModeRejectsOnlyPreviousProxy(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "profile-switch-no-alternative"
	profile := &BrowserProfile{
		ProfileId:                  profileID,
		ProfileName:                "Switch No Alternative",
		AutoProxySwitchEnabled:     true,
		AutoProxySwitchMode:        "manual",
		AutoProxySwitchLastProxyId: "only",
	}
	app.browserMgr.Profiles[profileID] = profile
	app.browserMgr.ProfileDAO = &profileDAOListStub{profiles: []*BrowserProfile{profile}}
	app.browserMgr.ProxyDAO = &proxyDAOListStub{proxies: []BrowserProxy{
		testFreshHealthyProxy("only", "Only Proxy", "http://127.0.0.1:18080", ""),
	}}

	_, err := app.startProfileSwitchBridge(profile)
	if err == nil || !strings.Contains(err.Error(), "必须与上次节点不同") {
		t.Fatalf("expected explicit no-alternative error, got %v", err)
	}
	if profile.AutoProxySwitchLastProxyId != "only" {
		t.Fatalf("failed startup must keep previous proxy id, got %q", profile.AutoProxySwitchLastProxyId)
	}
}

func TestStartProfileSwitchBridgeManualModeChangesOnEveryLaunch(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "profile-switch-every-launch"
	profile := &BrowserProfile{
		ProfileId:              profileID,
		ProfileName:            "Switch Every Launch",
		AutoProxySwitchEnabled: true,
		AutoProxySwitchMode:    "manual",
	}
	app.browserMgr.Profiles[profileID] = profile
	app.browserMgr.ProfileDAO = &profileDAOListStub{profiles: []*BrowserProfile{profile}}
	app.browserMgr.ProxyDAO = &proxyDAOListStub{proxies: []BrowserProxy{
		testFreshHealthyProxy("p1", "Proxy 1", "http://127.0.0.1:18080", ""),
		testFreshHealthyProxy("p2", "Proxy 2", "http://127.0.0.1:18081", ""),
	}}

	if _, err := app.startProfileSwitchBridge(profile); err != nil {
		t.Fatalf("first startProfileSwitchBridge returned error: %v", err)
	}
	firstProxyID := profile.AutoProxySwitchLastProxyId
	app.releaseProfileSwitchBridge(profileID)
	if firstProxyID == "" {
		t.Fatal("first launch did not persist its selected proxy")
	}

	if _, err := app.startProfileSwitchBridge(profile); err != nil {
		t.Fatalf("second startProfileSwitchBridge returned error: %v", err)
	}
	defer app.releaseProfileSwitchBridge(profileID)
	if profile.AutoProxySwitchLastProxyId == firstProxyID {
		t.Fatalf("second launch reused previous proxy %q", firstProxyID)
	}
}

func TestStartProfileSwitchBridgeManualModeExhaustsCycleBeforeRepeat(t *testing.T) {
	const proxyCount = 100
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "profile-switch-full-cycle"
	profile := &BrowserProfile{
		ProfileId:              profileID,
		ProfileName:            "Switch Full Cycle",
		AutoProxySwitchEnabled: true,
		AutoProxySwitchMode:    "manual",
	}
	app.browserMgr.Profiles[profileID] = profile
	app.browserMgr.ProfileDAO = &profileDAOListStub{profiles: []*BrowserProfile{profile}}
	proxies := make([]BrowserProxy, 0, proxyCount)
	for i := 1; i <= proxyCount; i++ {
		proxies = append(proxies, testFreshHealthyProxy(
			fmt.Sprintf("p%d", i), fmt.Sprintf("Proxy %d", i), fmt.Sprintf("http://127.0.0.1:%d", 18079+i), "",
		))
	}
	app.browserMgr.ProxyDAO = &proxyDAOListStub{proxies: proxies}

	seen := make(map[string]struct{}, len(proxies))
	sequence := make([]string, 0, len(proxies)+1)
	for launch := 0; launch < len(proxies)+1; launch++ {
		if _, err := app.startProfileSwitchBridge(profile); err != nil {
			t.Fatalf("launch %d failed: %v", launch+1, err)
		}
		selected := profile.AutoProxySwitchLastProxyId
		sequence = append(sequence, selected)
		app.releaseProfileSwitchBridge(profileID)
		if launch < len(proxies) {
			if _, repeated := seen[selected]; repeated {
				t.Fatalf("proxy repeated before full cycle completed: sequence=%v", sequence)
			}
			seen[selected] = struct{}{}
		}
	}
	if len(seen) != len(proxies) {
		t.Fatalf("first cycle did not use every proxy: seen=%v sequence=%v", seen, sequence)
	}
	if sequence[len(sequence)-1] == sequence[len(sequence)-2] {
		t.Fatalf("new cycle repeated the previous cycle's final proxy: sequence=%v", sequence)
	}
	if _, known := seen[sequence[len(sequence)-1]]; !known {
		t.Fatalf("new cycle selected unknown proxy: sequence=%v", sequence)
	}
}

func TestStartProfileSwitchBridgeManualGroupModeExhaustsAllGroupsBeforeRepeat(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "profile-switch-group-cycle"
	profile := &BrowserProfile{
		ProfileId:                    profileID,
		ProfileName:                  "Switch Group Cycle",
		AutoProxySwitchEnabled:       true,
		AutoProxySwitchMode:          "manual",
		AutoProxySwitchRotateByGroup: true,
	}
	app.browserMgr.Profiles[profileID] = profile
	app.browserMgr.ProfileDAO = &profileDAOListStub{profiles: []*BrowserProfile{profile}}
	proxies := []BrowserProxy{
		testFreshHealthyProxy("a1", "A1", "http://127.0.0.1:18080", "A"),
		testFreshHealthyProxy("a2", "A2", "http://127.0.0.1:18081", "A"),
		testFreshHealthyProxy("b1", "B1", "http://127.0.0.1:18082", "B"),
		testFreshHealthyProxy("b2", "B2", "http://127.0.0.1:18083", "B"),
	}
	app.browserMgr.ProxyDAO = &proxyDAOListStub{proxies: proxies}
	groups := map[string]string{"a1": "A", "a2": "A", "b1": "B", "b2": "B"}
	seen := make(map[string]struct{}, len(proxies))
	lastGroup := ""
	for launch := 0; launch < len(proxies); launch++ {
		if _, err := app.startProfileSwitchBridge(profile); err != nil {
			t.Fatalf("launch %d failed: %v", launch+1, err)
		}
		selected := profile.AutoProxySwitchLastProxyId
		app.releaseProfileSwitchBridge(profileID)
		if _, repeated := seen[selected]; repeated {
			t.Fatalf("group mode repeated before full cycle: selected=%s seen=%v", selected, seen)
		}
		seen[selected] = struct{}{}
		currentGroup := groups[selected]
		if lastGroup != "" && currentGroup == lastGroup {
			t.Fatalf("group mode did not move to another available group: previous=%s current=%s", lastGroup, currentGroup)
		}
		lastGroup = currentGroup
	}
}

func TestStartProfileSwitchBridgeIntervalModeMayReuseLastHealthyProxy(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "profile-switch-interval-reuse"
	profile := &BrowserProfile{
		ProfileId:                  profileID,
		ProfileName:                "Interval Reuse",
		AutoProxySwitchEnabled:     true,
		AutoProxySwitchMode:        "interval",
		AutoProxySwitchLastProxyId: "p1",
	}
	app.browserMgr.Profiles[profileID] = profile
	app.browserMgr.ProfileDAO = &profileDAOListStub{profiles: []*BrowserProfile{profile}}
	app.browserMgr.ProxyDAO = &proxyDAOListStub{proxies: []BrowserProxy{
		testFreshHealthyProxy("p1", "Proxy 1", "http://127.0.0.1:18080", ""),
		testFreshHealthyProxy("p2", "Proxy 2", "http://127.0.0.1:18081", ""),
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
		t.Fatalf("interval mode should preserve its existing startup behavior, got %q", profile.AutoProxySwitchLastProxyId)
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
		testFreshHealthyProxy("p1", "Proxy 1", "http://127.0.0.1:18080", "A"),
		testFreshHealthyProxy("p2", "Proxy 2", "http://127.0.0.1:18081", "B"),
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

func testFreshHealthyProxy(id, name, proxyConfig, group string) BrowserProxy {
	return BrowserProxy{
		ProxyId: id, ProxyName: name, ProxyConfig: proxyConfig, GroupName: group,
		LastTestOk: true, LastTestedAt: time.Now().Format(time.RFC3339), LastIPHealthJSON: testProxyHealthJSON(true, "US"),
	}
}

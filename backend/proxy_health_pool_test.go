package backend

import (
	"encoding/json"
	"testing"
	"time"

	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/config"
)

func proxyHealthJSONAt(ok bool, updatedAt time.Time) string {
	payload, _ := json.Marshal(ProxyIPHealthResult{ProxyId: "test", Ok: ok, UpdatedAt: updatedAt.Format(time.RFC3339)})
	return string(payload)
}

func TestBrowserProxyHasFreshSuccessfulHealthRequiresRecentSuccess(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name string
		item BrowserProxy
		want bool
	}{
		{name: "fresh", item: BrowserProxy{LastIPHealthJSON: proxyHealthJSONAt(true, now.Add(-time.Minute))}, want: true},
		{name: "failed", item: BrowserProxy{LastIPHealthJSON: proxyHealthJSONAt(false, now.Add(-time.Minute))}},
		{name: "stale", item: BrowserProxy{LastIPHealthJSON: proxyHealthJSONAt(true, now.Add(-66*time.Minute))}},
		{name: "untested", item: BrowserProxy{}},
		{name: "newer target failure wins", item: BrowserProxy{LastProbeMetaJSON: `{"status":"target_failed","updatedAt":"` + now.Format(time.RFC3339) + `"}`, LastIPHealthJSON: proxyHealthJSONAt(true, now.Add(-time.Minute))}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := browserProxyHasFreshSuccessfulHealth(test.item, now); got != test.want {
				t.Fatalf("fresh successful health = %v, want %v", got, test.want)
			}
		})
	}
}

func TestProxyPoolHealthMaxAgeFollowsMaintenanceInterval(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	app.proxyMaintenanceConfigDAO = &countingProxyMaintenanceConfigDAO{config: browser.ProxyMaintenanceConfig{Enabled: true, IntervalM: 120}}
	if got := app.proxyPoolHealthMaxAge(); got != 125*time.Minute {
		t.Fatalf("health max age = %s, want 125m", got)
	}
	now := time.Now()
	item := BrowserProxy{LastIPHealthJSON: proxyHealthJSONAt(true, now.Add(-90*time.Minute))}
	if !browserProxyHasFreshSuccessfulHealth(item, now, app.proxyPoolHealthMaxAge()) {
		t.Fatal("health inside configured maintenance cycle was treated as stale")
	}
	item.LastIPHealthJSON = proxyHealthJSONAt(true, now.Add(-126*time.Minute))
	if browserProxyHasFreshSuccessfulHealth(item, now, app.proxyPoolHealthMaxAge()) {
		t.Fatal("health beyond configured maintenance cycle and grace was treated as fresh")
	}
}

func TestProxyPoolHealthMaxAgeUsesDefaultWhenMaintenanceDisabled(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	app.proxyMaintenanceConfigDAO = &countingProxyMaintenanceConfigDAO{config: browser.ProxyMaintenanceConfig{Enabled: false, IntervalM: 240}}
	if got := app.proxyPoolHealthMaxAge(); got != 65*time.Minute {
		t.Fatalf("disabled maintenance should use the 65m default: got %s", got)
	}
	app.proxyMaintenanceConfigDAO = nil
	if got := app.proxyPoolHealthMaxAge(); got != 65*time.Minute {
		t.Fatalf("missing maintenance config should use 65m default: got %s", got)
	}
}

func TestRemoveConfirmedFailedProxiesEmptyScopeDeletesNothing(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	proxyDAO := &proxyDAOListStub{proxies: []BrowserProxy{{
		ProxyId: "historical", ProxyConfig: "http://127.0.0.1:18080", LastProbeMetaJSON: `{"status":"target_failed"}`,
	}}}
	app.browserMgr.ProxyDAO = proxyDAO
	app.proxyMaintenanceConfigDAO = &countingProxyMaintenanceConfigDAO{config: browser.ProxyMaintenanceConfig{AutoDelete: true, IntervalM: 60}}
	result := app.removeConfirmedFailedProxies(nil, "empty")
	if len(result.Deleted) != 0 || len(proxyDAO.proxies) != 1 {
		t.Fatalf("empty deletion scope removed historical failures: result=%#v proxies=%#v", result, proxyDAO.proxies)
	}
}

func TestConfirmedFailedProxyIDsOnlyUsesCurrentResults(t *testing.T) {
	ids := confirmedFailedProxyIDs([]ProxyProbeExecutionResult{
		{ProxyID: "failed-now", Meta: config.BrowserProxyProbeMeta{Status: ProxyProbeTargetFailed}},
		{ProxyID: "passed-now", Meta: config.BrowserProxyProbeMeta{Status: ProxyProbePassed}},
	})
	if len(ids) != 1 || ids[0] != "failed-now" {
		t.Fatalf("unexpected current failure scope: %#v", ids)
	}
}

func TestRemoveConfirmedFailedProxiesWorksWhenMaintenanceIsDisabled(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	proxyDAO := &proxyDAOListStub{proxies: []BrowserProxy{
		{ProxyId: "failed", ProxyName: "Failed", ProxyConfig: "http://127.0.0.1:18080", LastProbeMetaJSON: `{"status":"target_failed","error":"timeout"}`},
		{ProxyId: "waiting", ProxyName: "Waiting", ProxyConfig: "http://127.0.0.1:18081", LastProbeMetaJSON: `{"status":"front_unavailable"}`},
	}}
	app.browserMgr.ProxyDAO = proxyDAO
	app.proxyMaintenanceConfigDAO = &countingProxyMaintenanceConfigDAO{config: browser.ProxyMaintenanceConfig{Enabled: false, AutoDelete: true, IntervalM: 60}}
	profile := &BrowserProfile{ProfileId: "profile", ProxyId: "failed", ProxyConfig: "http://127.0.0.1:18080", ProxyBindName: "Failed"}
	app.browserMgr.Profiles[profile.ProfileId] = profile
	app.browserMgr.ProfileDAO = &profileDAOListStub{profiles: []*BrowserProfile{profile}}

	result := app.removeConfirmedFailedProxies([]string{"failed", "waiting"}, "manual-button")
	if len(result.Deleted) != 1 || result.Deleted[0] != "failed" {
		t.Fatalf("unexpected deleted proxies: %#v", result)
	}
	if len(proxyDAO.proxies) != 1 || proxyDAO.proxies[0].ProxyId != "waiting" {
		t.Fatalf("non-target failure was deleted: %#v", proxyDAO.proxies)
	}
	updated := app.browserMgr.Profiles[profile.ProfileId]
	if updated == nil || updated.ProxyId != "failed" || updated.ProxyConfig != "http://127.0.0.1:18080" {
		t.Fatalf("deleted fixed binding was cleared, risking a direct launch: %#v", updated)
	}
}

func TestChooseSwitchProxyCandidatesDoesNotFallbackToFailedPool(t *testing.T) {
	now := time.Now()
	candidates := []config.BrowserProxy{
		{ProxyId: "failed", ProxyConfig: "http://127.0.0.1:18080", LastIPHealthJSON: proxyHealthJSONAt(false, now)},
		{ProxyId: "untested", ProxyConfig: "http://127.0.0.1:18081"},
		{ProxyId: "stale", ProxyConfig: "http://127.0.0.1:18082", LastIPHealthJSON: proxyHealthJSONAt(true, now.Add(-66*time.Minute))},
	}
	if got := chooseSwitchProxyCandidates(candidates, config.BrowserProxy{}, false); len(got) != 0 {
		t.Fatalf("failed/untested/stale pool must not be reused: %#v", got)
	}
}

func TestReconcileRunningSwitchBridgeLeavesFailedCurrentNode(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	proxyDAO := &proxyDAOListStub{proxies: []BrowserProxy{
		{ProxyId: "failed", ProxyConfig: "http://127.0.0.1:18080", LastIPHealthJSON: proxyHealthJSONAt(false, time.Now())},
		testFreshHealthyProxy("healthy", "Healthy", "http://127.0.0.1:18081", ""),
	}}
	app.browserMgr.ProxyDAO = proxyDAO
	profile := &BrowserProfile{ProfileId: "profile", AutoProxySwitchEnabled: true, AutoProxySwitchMode: "interval"}
	app.browserMgr.Profiles[profile.ProfileId] = profile
	app.browserMgr.ProfileDAO = &profileDAOListStub{profiles: []*BrowserProfile{profile}}
	bridge := newSwitchingProxyBridge(app, &BrowserProfile{ProfileId: "profile", AutoProxySwitchEnabled: true, AutoProxySwitchMode: "interval"})
	bridge.current = proxyDAO.proxies[0]
	bridge.hasCurrent = true
	app.switchBridgeRefs["profile"] = bridge

	app.reconcileRunningSwitchBridges(nil)
	bridge.mu.RLock()
	current := bridge.current.ProxyId
	bridge.mu.RUnlock()
	if current != "healthy" {
		t.Fatalf("running bridge did not leave failed node: %s", current)
	}
}

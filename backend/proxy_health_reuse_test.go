package backend

import (
	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/database"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func healthyReuseFixture(proxyID string) config.BrowserProxy {
	health, _ := json.Marshal(ProxyIPHealthResult{
		ProxyId: proxyID, Ok: true, IP: "203.0.113.21", Country: "Singapore",
		UpdatedAt: "2026-08-14T03:09:57+08:00",
		RawData: map[string]interface{}{
			"riskSupplement":       map[string]interface{}{"providerCount": float64(2)},
			"riskSupplementStatus": "partial",
		},
	})
	return config.BrowserProxy{
		ProxyId: proxyID, ProxyConfig: "proxies:\n  - name: same-node\n    type: vless",
		DnsServers: "dns:\n  enable: true", SourceURL: "https://example.test/sub",
		ProbePolicyJSON: `{"mode":"inherit"}`, LastIPHealthJSON: string(health),
	}
}

func TestReusableEquivalentHealthFillsSplitResourceRow(t *testing.T) {
	checked := healthyReuseFixture("checked")
	duplicate := healthyReuseFixture("duplicate")
	duplicate.LastIPHealthJSON = ""
	health, ok := reusableEquivalentHealth(duplicate, []config.BrowserProxy{checked, duplicate})
	if !ok || health.ProxyId != "duplicate" || health.IP != "203.0.113.21" {
		t.Fatalf("equivalent split resource did not reuse health: ok=%v health=%#v", ok, health)
	}
}

func TestReusableEquivalentHealthDoesNotCrossInheritedSubscriptionPolicy(t *testing.T) {
	checked := healthyReuseFixture("checked")
	unrelated := healthyReuseFixture("unrelated")
	unrelated.SourceURL = "https://other.example/sub"
	unrelated.LastIPHealthJSON = ""
	if _, ok := reusableEquivalentHealth(unrelated, []config.BrowserProxy{checked, unrelated}); ok {
		t.Fatal("inherited health must not cross unrelated subscription policies")
	}
}

func TestPreserveProxyRiskSupplementReusesEquivalentRow(t *testing.T) {
	checked := healthyReuseFixture("checked")
	duplicate := healthyReuseFixture("duplicate")
	duplicate.LastIPHealthJSON = ""
	result := ProxyIPHealthResult{
		ProxyId: "duplicate", Ok: true, IP: "203.0.113.21",
		RawData: map[string]interface{}{}, Source: "trace-cloudflare",
	}
	preserveProxyRiskSupplement(&result, []BrowserProxy{checked, duplicate})
	if result.RawData["riskSupplementStatus"] != "partial" || result.RawData["riskSupplement"] == nil {
		t.Fatalf("equivalent risk supplement was not retained: %#v", result.RawData)
	}
}

func TestRiskSupplementPendingKeyDeduplicatesEquivalentRows(t *testing.T) {
	first := healthyReuseFixture("first")
	second := healthyReuseFixture("second")
	if got, want := riskSupplementPendingKey(first, "203.0.113.21"), riskSupplementPendingKey(second, "203.0.113.21"); got != want {
		t.Fatalf("equivalent rows must share one supplement queue key")
	}
}

func TestRunSharedIPHealthProbeExecutesEquivalentRequestOnce(t *testing.T) {
	service := &ProxyProbeService{healthActive: make(map[string]*sharedProxyHealthProbe)}
	var calls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	execute := func() ProxyProbeExecutionResult {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		return ProxyProbeExecutionResult{ProxyID: "owner", OK: true, Data: map[string]interface{}{"ip": "203.0.113.21"}}
	}

	const count = 8
	results := make([]ProxyProbeExecutionResult, count)
	var waitSharedReported atomic.Bool
	var wg sync.WaitGroup
	wg.Add(count)
	go func() {
		defer wg.Done()
		results[0] = service.runSharedIPHealthProbe(context.Background(), "same-transport", "proxy-0", "run-0", execute)
	}()
	<-started
	for i := 1; i < count; i++ {
		index := i
		go func() {
			defer wg.Done()
			results[index] = service.runSharedIPHealthProbe(context.Background(), "same-transport", fmt.Sprintf("proxy-%d", index), fmt.Sprintf("run-%d", index), execute, func(stage string) {
				if stage == "wait_shared" {
					waitSharedReported.Store(true)
				}
			})
		}()
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("shared health probe executed %d times, want 1", calls.Load())
	}
	if !waitSharedReported.Load() {
		t.Fatal("shared health probe waiter did not report wait_shared progress")
	}
	for index, result := range results {
		if result.ProxyID != fmt.Sprintf("proxy-%d", index) || result.RunID != fmt.Sprintf("run-%d", index) || !result.OK {
			t.Fatalf("caller %d did not receive its own result ID: %#v", index, result)
		}
	}
}

func TestReconcileEquivalentProxyHealthPersistsBlankDuplicate(t *testing.T) {
	db, err := database.NewDB(filepath.Join(t.TempDir(), "health-reuse.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	dao := browser.NewSQLiteProxyDAO(db.GetConn())
	checked := healthyReuseFixture("checked")
	duplicate := healthyReuseFixture("duplicate")
	duplicate.LastIPHealthJSON = ""
	if err := dao.Upsert(checked); err != nil {
		t.Fatal(err)
	}
	if err := dao.UpdateIPHealthResult(checked.ProxyId, checked.LastIPHealthJSON); err != nil {
		t.Fatal(err)
	}
	if err := dao.Upsert(duplicate); err != nil {
		t.Fatal(err)
	}
	appConfig := &config.Config{}
	app := &App{config: appConfig, browserMgr: &browser.Manager{Config: appConfig, ProxyDAO: dao}}
	proxies, err := dao.List()
	if err != nil {
		t.Fatal(err)
	}
	app.reconcileEquivalentProxyHealth(proxies)
	stored, err := dao.List()
	if err != nil {
		t.Fatal(err)
	}
	item, found := findBrowserProxyByID(stored, "duplicate")
	if !found {
		t.Fatal("duplicate row disappeared")
	}
	health, ok := parseProxyIPHealth(item.LastIPHealthJSON)
	if !ok || !health.Ok || health.ProxyId != "duplicate" || health.IP != "203.0.113.21" {
		t.Fatalf("blank duplicate was not persisted with reusable health: %#v", item.LastIPHealthJSON)
	}
}

package backend

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/database"
	"trace-browser/backend/internal/transport/protoipc"
)

func TestProxyIPHealthProgressCarriesNodeAndRunIdentity(t *testing.T) {
	app := &App{ctx: context.Background()}
	var eventName string
	var payload []byte
	app.setProtoEventSink(func(name string, data []byte) {
		eventName = name
		payload = append([]byte{}, data...)
	})
	app.proxyIPHealthProgressEmitter("proxy:iphealth:result", "proxy-unique", "health-run-unique")("fetch_exit_ip")
	if eventName != "proxy:iphealth:result" {
		t.Fatalf("event name = %q", eventName)
	}
	decoded, err := protoipc.DecodeBrowserProxyIPHealthResult(payload)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.ProxyID != "proxy-unique" || decoded.ProbeRunID != "health-run-unique" || decoded.FailureStage != "fetch_exit_ip" || decoded.Status != "progress" {
		t.Fatalf("progress identity was not preserved: %#v", decoded)
	}
}

func TestStartBrowserProxyCheckIPHealthReturnsExistingRunIdentity(t *testing.T) {
	app := &App{
		proxyProbeService:       &ProxyProbeService{},
		manualProxyHealthActive: map[string]string{"proxy-unique": "active-run"},
	}
	result := app.StartBrowserProxyCheckIPHealth("proxy-unique", "new-run")
	if result.Status != "queued" || result.ProbeRunID != "active-run" {
		t.Fatalf("existing health run was not returned: %#v", result)
	}
}

func healthyProbeFront(id, proxyConfig string, latency int64) config.BrowserProxy {
	return config.BrowserProxy{
		ProxyId: id, ProxyName: id, ProxyConfig: proxyConfig,
		ProbePolicyJSON: `{"mode":"direct"}`, AllowAutoProbeFront: true,
		LastTestOk: true, LastLatencyMs: latency, LastTestedAt: time.Now().Format(time.RFC3339),
	}
}

func TestBrowserProxySourcePolicyDeleteAlsoClearsQuarantine(t *testing.T) {
	root := t.TempDir()
	db, err := database.NewDB(filepath.Join(root, "source-delete.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	policyDAO := browser.NewSQLiteProxySourcePolicyDAO(db.GetConn())
	quarantineDAO := browser.NewSQLiteProxyQuarantineDAO(db.GetConn())
	proxyDAO := browser.NewCachedProxyDAO(browser.NewSQLiteProxyDAO(db.GetConn()))
	cfg := &config.Config{}
	manager := browser.NewManager(cfg, root)
	manager.ProxyDAO = proxyDAO
	for _, item := range []config.BrowserProxy{
		{ProxyId: "source-node-1", ProxyName: "Source 1", ProxyConfig: "http://127.0.0.1:18081", SourceID: "source-delete"},
		{ProxyId: "source-node-2", ProxyName: "Source 2", ProxyConfig: "http://127.0.0.1:18082", SourceID: "source-delete"},
		{ProxyId: "other-node", ProxyName: "Other", ProxyConfig: "http://127.0.0.1:18083", SourceID: "source-keep"},
	} {
		if err := proxyDAO.Upsert(item); err != nil {
			t.Fatal(err)
		}
	}
	if err := policyDAO.Upsert(browser.ProxySourceProbePolicy{SourceID: "source-delete"}); err != nil {
		t.Fatal(err)
	}
	if err := quarantineDAO.Upsert(browser.ProxySourceQuarantine{
		SourceID: "source-delete", NodeKey: "node-1", ProxyName: "Node 1",
	}); err != nil {
		t.Fatal(err)
	}
	app := &App{
		db: db, config: cfg, appRoot: root, browserMgr: manager,
		proxySourcePolicyDAO: policyDAO, proxyQuarantineDAO: quarantineDAO,
	}
	if err := app.BrowserProxySourcePolicyDelete("source-delete"); err != nil {
		t.Fatal(err)
	}
	policies, err := policyDAO.List()
	if err != nil {
		t.Fatal(err)
	}
	quarantine, err := quarantineDAO.List("source-delete")
	if err != nil {
		t.Fatal(err)
	}
	if len(policies) != 0 || len(quarantine) != 0 {
		t.Fatalf("expected source policy and quarantine to be deleted, policies=%#v quarantine=%#v", policies, quarantine)
	}
	proxies, err := proxyDAO.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(proxies) != 1 || proxies[0].ProxyId != "other-node" {
		t.Fatalf("expected only unrelated nodes to remain, got %#v", proxies)
	}
	snapshot, found, err := app.loadBrowserProxySnapshot()
	if err != nil || !found {
		t.Fatalf("deleted source snapshot was not persisted: found=%v err=%v", found, err)
	}
	if len(snapshot) != 1 || snapshot[0].ProxyId != "other-node" {
		t.Fatalf("deleted source remained in durable snapshot: %#v", snapshot)
	}
}

func TestDueProxySourceIDsUsesPersistedMetadataWithoutActiveNodes(t *testing.T) {
	db, err := database.NewDB(filepath.Join(t.TempDir(), "source-meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	dao := browser.NewSQLiteProxySourcePolicyDAO(db.GetConn())
	meta := config.BrowserProxy{
		SourceID: "source-all-quarantined", SourceURL: "https://example.test/sub",
		SourceLastRefreshAt: time.Now().Add(-70 * time.Minute).Format(time.RFC3339),
	}
	if err := dao.Upsert(browser.ProxySourceProbePolicy{
		SourceID: meta.SourceID, ProbePolicyJSON: `{"mode":"chain"}`,
		FetchPolicyJSON: `{"mode":"chain"}`, SourceMetaJSON: proxySourceMetaJSON(meta),
	}); err != nil {
		t.Fatal(err)
	}
	app := &App{proxySourcePolicyDAO: dao}
	ids := app.dueProxySourceIDs(nil, 60, time.Now())
	if len(ids) != 1 || ids[0] != meta.SourceID {
		t.Fatalf("persisted source must remain schedulable after all active nodes are quarantined: %#v", ids)
	}
}

func TestNormalizeProxyProbePolicy(t *testing.T) {
	policy := normalizeProxyProbePolicy(config.BrowserProxyProbePolicy{
		Mode: "CHAIN", FrontTargetType: "proxy_id",
		FrontProxyIds:     []string{" front-1 ", "FRONT-1", "", "front-2"},
		AllowAutoFallback: false,
	}, "direct")
	if policy.Mode != "chain" || !policy.AllowAutoFallback || policy.AutoPoolScope != "all_healthy" {
		t.Fatalf("unexpected normalized policy: %#v", policy)
	}
	if len(policy.FrontProxyIds) != 2 || policy.FrontProxyIds[0] != "front-1" || policy.FrontProxyIds[1] != "front-2" {
		t.Fatalf("front candidates should be trimmed and deduplicated: %#v", policy.FrontProxyIds)
	}
}

func TestIsLocalBrowserProxyOnlyMatchesBuiltInApplicationProxy(t *testing.T) {
	if !isLocalBrowserProxy(BrowserProxy{ProxyId: "__local__", ProxyConfig: "http://127.0.0.1:7890"}) {
		t.Fatal("built-in application proxy should be recognized")
	}
	if isLocalBrowserProxy(BrowserProxy{ProxyId: "user-local", ProxyConfig: "http://127.0.0.1:7890"}) {
		t.Fatal("user-configured local proxy must not be treated as the built-in application proxy")
	}
}

func TestLocalApplicationProxyOnlyAllowsManualSingleProbes(t *testing.T) {
	if !allowLocalApplicationProxyProbe(ProxyProbeIPHealth, "manual") {
		t.Fatal("manual single IP health must be allowed for the application proxy")
	}
	if !allowLocalApplicationProxyProbe(ProxyProbeLatency, "manual") {
		t.Fatal("manual single latency must be allowed for the application proxy")
	}
	for _, test := range []struct {
		kind    ProxyProbeKind
		trigger string
	}{
		{kind: ProxyProbeLatency, trigger: "manual-batch"},
		{kind: ProxyProbeIPHealth, trigger: "manual-batch"},
		{kind: ProxyProbeIPHealth, trigger: "maintenance"},
		{kind: ProxyProbeIPHealth, trigger: "source-refresh-batch"},
	} {
		if allowLocalApplicationProxyProbe(test.kind, test.trigger) {
			t.Fatalf("application proxy unexpectedly allowed kind=%s trigger=%s", test.kind, test.trigger)
		}
	}
}

func TestBatchProbeIDsExcludeLocalApplicationProxy(t *testing.T) {
	got := excludeLocalApplicationProxyFromBatch([]string{"proxy-a", "__LOCAL__", "proxy-b"})
	if len(got) != 2 || got[0] != "proxy-a" || got[1] != "proxy-b" {
		t.Fatalf("unexpected filtered batch IDs: %#v", got)
	}
}

func TestSelectFrontCandidatesExcludesInvalidAndHonorsPreference(t *testing.T) {
	service := NewProxyProbeService(nil)
	target := config.BrowserProxy{ProxyId: "target", ProxyName: "target", ProxyConfig: "tuic://target.example:443"}
	preferred := healthyProbeFront("preferred", "socks5://127.0.0.1:1080", 80)
	auto := healthyProbeFront("auto", "ss://cipher@example:443", 20)
	httpOnly := healthyProbeFront("http-only", "http://127.0.0.1:8080", 5)
	disallowed := healthyProbeFront("disallowed", "socks5://127.0.0.1:1081", 1)
	disallowed.AllowAutoProbeFront = false
	chainDependent := healthyProbeFront("chain-dependent", "socks5://127.0.0.1:1082", 1)
	chainDependent.ProbePolicyJSON = `{"mode":"chain"}`

	policy := config.BrowserProxyProbePolicy{Mode: "chain", FrontTargetType: "proxy_id", FrontProxyIds: []string{"preferred"}}
	candidates, incompatible := service.selectFrontCandidates(target, policy, []config.BrowserProxy{
		target, auto, httpOnly, disallowed, chainDependent, preferred,
	})
	if incompatible {
		t.Fatal("a SOCKS5 candidate is compatible with the UDP target")
	}
	if len(candidates) != 2 {
		t.Fatalf("expected preferred and auto fallback only, got %#v", candidates)
	}
	if candidates[0].Proxy.ProxyId != "preferred" || candidates[0].Selection != "preferred" {
		t.Fatalf("explicit healthy candidate must win: %#v", candidates)
	}
	if candidates[1].Proxy.ProxyId != "auto" || candidates[1].Selection != "auto_fallback" {
		t.Fatalf("compatible automatic fallback must remain available: %#v", candidates)
	}
}

func TestSelectFrontCandidatesReportsUDPIncompatibility(t *testing.T) {
	service := NewProxyProbeService(nil)
	target := config.BrowserProxy{ProxyId: "target", ProxyConfig: "hysteria2://target.example:443"}
	candidates, incompatible := service.selectFrontCandidates(target, defaultProxyProbePolicy("chain"), []config.BrowserProxy{
		healthyProbeFront("http-only", "https://127.0.0.1:8080", 10),
	})
	if len(candidates) != 0 || !incompatible {
		t.Fatalf("HTTP front must be rejected for UDP target: candidates=%#v incompatible=%v", candidates, incompatible)
	}
}

func TestProxyMatchesCountriesUsesLatestHealthyIPLocation(t *testing.T) {
	item := config.BrowserProxy{
		ProxyName:        "front-node",
		LastIPHealthJSON: `{"ok":true,"country":"United States","region":"California","rawData":{"countryCode":"US"}}`,
	}
	for _, target := range []string{"US", "United States", "California", "US / California", "United States / California"} {
		if !proxyMatchesCountries(item, []string{strings.ToLower(target)}) {
			t.Fatalf("healthy IP location should match %q", target)
		}
	}
	item.LastIPHealthJSON = `{"ok":false,"country":"United States","region":"California","rawData":{"countryCode":"US"}}`
	if proxyMatchesCountries(item, []string{"us"}) {
		t.Fatal("failed IP-health result must not remain a preferred country candidate")
	}
}

func TestSplitProxyMaintenanceBatches(t *testing.T) {
	proxies := make([]config.BrowserProxy, 96)
	for i := range proxies {
		proxies[i].ProxyId = fmt.Sprintf("proxy-%03d", i+1)
	}
	batches := splitProxyMaintenanceBatches(proxies)
	want := []int{25, 25, 25, 21}
	if len(batches) != len(want) {
		t.Fatalf("unexpected batch count: got=%d want=%d", len(batches), len(want))
	}
	for i := range want {
		if len(batches[i]) != want[i] {
			t.Fatalf("batch %d size: got=%d want=%d", i, len(batches[i]), want[i])
		}
	}
	if proxyMaintenanceWorkers != 5 {
		t.Fatalf("maintenance worker limit changed: got=%d want=5", proxyMaintenanceWorkers)
	}
}

func TestProxyProbeServiceStopCancelsAdmission(t *testing.T) {
	service := NewProxyProbeService(nil)
	ctx, admitted := service.beginProbe()
	if !admitted || ctx == nil {
		t.Fatal("停止前应允许探测进入")
	}
	service.probeWG.Done()

	service.Stop()
	if ctx.Err() == nil {
		t.Fatal("停止服务应取消正在使用的探测上下文")
	}
	if _, admitted := service.beginProbe(); admitted {
		t.Fatal("停止服务后不应再允许新的探测进入")
	}
}

func TestPriorityProbeGateRunsManualWaiterBeforeBatchWaiter(t *testing.T) {
	var gate priorityProbeGate
	if !gate.acquire(context.Background(), false) {
		t.Fatal("initial gate acquisition failed")
	}

	normalReady := make(chan struct{}, 1)
	priorityReady := make(chan struct{}, 1)
	go func() {
		if gate.acquire(context.Background(), false) {
			normalReady <- struct{}{}
		}
	}()
	waitForProbeWaiters(t, &gate, 0, 1)
	go func() {
		if gate.acquire(context.Background(), true) {
			priorityReady <- struct{}{}
		}
	}()
	waitForProbeWaiters(t, &gate, 1, 1)

	gate.release()
	select {
	case <-priorityReady:
	case <-normalReady:
		t.Fatal("batch waiter ran before manual priority waiter")
	case <-time.After(time.Second):
		t.Fatal("priority waiter was not released")
	}
	gate.release()
	select {
	case <-normalReady:
	case <-time.After(time.Second):
		t.Fatal("normal waiter was not released after priority waiter")
	}
	gate.release()
}

func TestPriorityProbeGateRejectsCancelledContext(t *testing.T) {
	var gate priorityProbeGate
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if gate.acquire(ctx, true) {
		t.Fatal("cancelled probe must not acquire an idle bridge gate")
	}
}

func TestBridgeProbeGateAllowsFiveConcurrentAcquisitions(t *testing.T) {
	gate := priorityProbeGate{limit: maxConcurrentBridgeProbes}
	for index := 0; index < maxConcurrentBridgeProbes; index++ {
		if !gate.acquire(context.Background(), false) {
			t.Fatalf("bridge slot %d acquisition failed", index+1)
		}
	}

	gate.mu.Lock()
	active := gate.active
	gate.mu.Unlock()
	if active != 5 {
		t.Fatalf("expected five active bridge probes, got %d", active)
	}

	sixthReady := make(chan struct{}, 1)
	go func() {
		if gate.acquire(context.Background(), false) {
			sixthReady <- struct{}{}
		}
	}()
	waitForProbeWaiters(t, &gate, 0, 1)
	select {
	case <-sixthReady:
		t.Fatal("sixth bridge probe bypassed the global limit")
	default:
	}

	gate.release()
	select {
	case <-sixthReady:
	case <-time.After(time.Second):
		t.Fatal("queued bridge probe did not receive the released slot")
	}
	for index := 0; index < maxConcurrentBridgeProbes; index++ {
		gate.release()
	}
	gate.mu.Lock()
	active = gate.active
	gate.mu.Unlock()
	if active != 0 {
		t.Fatalf("bridge slots were not fully released: %d", active)
	}
}

func TestPriorityProbeGateQueuedCancellationDoesNotLeakSlot(t *testing.T) {
	gate := priorityProbeGate{limit: 1}
	if !gate.acquire(context.Background(), false) {
		t.Fatal("initial gate acquisition failed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan bool, 1)
	go func() { result <- gate.acquire(ctx, false) }()
	waitForProbeWaiters(t, &gate, 0, 1)
	cancel()
	if acquired := <-result; acquired {
		t.Fatal("cancelled queued waiter acquired a slot")
	}
	gate.release()
	gate.mu.Lock()
	active := gate.active
	normal := len(gate.normal)
	gate.mu.Unlock()
	if active != 0 || normal != 0 {
		t.Fatalf("cancelled waiter leaked gate state: active=%d normal=%d", active, normal)
	}
}

func TestPriorityProbeGateCancellationDuringGrantReturnsTransferredSlot(t *testing.T) {
	gate := priorityProbeGate{limit: 1}
	if !gate.acquire(context.Background(), false) {
		t.Fatal("initial gate acquisition failed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan bool, 1)
	go func() { result <- gate.acquire(ctx, true) }()
	waitForProbeWaiters(t, &gate, 1, 0)

	gate.mu.Lock()
	waiter := gate.priority[0]
	gate.priority = nil
	cancel()
	waiter.granted = true
	close(waiter.ready)
	gate.mu.Unlock()

	if acquired := <-result; acquired {
		t.Fatal("waiter acquired a slot after cancellation during grant")
	}
	gate.mu.Lock()
	active := gate.active
	gate.mu.Unlock()
	if active != 0 {
		t.Fatalf("cancelled granted waiter leaked a transferred slot: %d", active)
	}
}

func TestBridgeProbeGatePrioritizesManualWhenFiveSlotsAreBusy(t *testing.T) {
	gate := priorityProbeGate{limit: maxConcurrentBridgeProbes}
	for index := 0; index < maxConcurrentBridgeProbes; index++ {
		if !gate.acquire(context.Background(), false) {
			t.Fatalf("bridge slot %d acquisition failed", index+1)
		}
	}
	normalReady := make(chan struct{}, 1)
	priorityReady := make(chan struct{}, 1)
	go func() {
		if gate.acquire(context.Background(), false) {
			normalReady <- struct{}{}
		}
	}()
	waitForProbeWaiters(t, &gate, 0, 1)
	go func() {
		if gate.acquire(context.Background(), true) {
			priorityReady <- struct{}{}
		}
	}()
	waitForProbeWaiters(t, &gate, 1, 1)

	gate.release()
	select {
	case <-priorityReady:
	case <-normalReady:
		t.Fatal("batch waiter ran before manual priority waiter at limit five")
	case <-time.After(time.Second):
		t.Fatal("manual priority waiter was not released")
	}
	gate.release()
	select {
	case <-normalReady:
	case <-time.After(time.Second):
		t.Fatal("normal waiter was not released after priority waiter")
	}
	for index := 0; index < maxConcurrentBridgeProbes; index++ {
		gate.release()
	}
	gate.mu.Lock()
	active := gate.active
	gate.mu.Unlock()
	if active != 0 {
		t.Fatalf("bridge slots were not fully released: %d", active)
	}
}

func TestIPHealthRetryDoesNotRepeatBoundedTimeout(t *testing.T) {
	if shouldRetryIPHealthProbe("context deadline exceeded") {
		t.Fatal("a bounded health timeout must not repeat the complete fallback chain")
	}
	if !shouldRetryIPHealthProbe("unexpected EOF") {
		t.Fatal("transient EOF should retain one retry")
	}
}

func TestIPHealthRequestTimeoutStartsAfterWorkerQueue(t *testing.T) {
	// Simulate a node waiting in the 25-item batch before one of the five
	// workers/bridge slots can actually start its request.
	time.Sleep(35 * time.Millisecond)
	startedAt := time.Now()
	data, err := runBoundedProxyIPHealthRequest(context.Background(), 500*time.Millisecond, func(ctx context.Context) (map[string]interface{}, error) {
		select {
		case <-time.After(30 * time.Millisecond):
			return map[string]interface{}{"ok": true}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	if err != nil || data["ok"] != true {
		t.Fatalf("queue time consumed the request deadline: data=%#v err=%v", data, err)
	}
	if elapsed := time.Since(startedAt); elapsed < 25*time.Millisecond {
		t.Fatalf("health request did not execute: elapsed=%s", elapsed)
	}
}

func TestProxyLatencyProgressResultIdentifiesOnlyClaimedWorkerNode(t *testing.T) {
	result := proxyLatencyProgressResult(" proxy-worker-5 ")
	if result.ProxyId != "proxy-worker-5" || result.Status != "progress" || result.LatencyMs != -1 || result.FailureStage != "latency_request" {
		t.Fatalf("unexpected latency progress result: %#v", result)
	}
}

func TestManualBatchDoesNotUseSingleProbePriority(t *testing.T) {
	if !isSingleInteractiveProbe("manual") {
		t.Fatal("manual single probe should use bridge priority")
	}
	if isSingleInteractiveProbe(batchProxyProbeTrigger("manual")) {
		t.Fatal("manual batch must not occupy the single-probe priority queue")
	}
	if got := batchProxyProbeTrigger("source-refresh"); got != "source-refresh-batch" {
		t.Fatalf("all batch callers must be marked for round-managed enrichment, got %q", got)
	}
}

func waitForProbeWaiters(t *testing.T, gate *priorityProbeGate, priority, normal int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		gate.mu.Lock()
		priorityCount := len(gate.priority)
		normalCount := len(gate.normal)
		gate.mu.Unlock()
		if priorityCount == priority && normalCount == normal {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("probe waiters did not reach priority=%d normal=%d", priority, normal)
}

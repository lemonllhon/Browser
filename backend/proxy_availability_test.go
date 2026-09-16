package backend

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/database"
)

func TestQuickAvailabilityVerifiesUntestedProxyAndReusesWithoutIPHealth(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodHead {
			t.Errorf("expected real HTTP HEAD verification, got %s", r.Method)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	app := newRuntimeStateTestApp(t.TempDir())
	defer app.stopProxyAvailability()
	item := BrowserProxy{ProxyId: "new", ProxyConfig: server.URL}
	profile := &BrowserProfile{ProxyId: item.ProxyId}
	for range 2 {
		if err := app.prepareProfileProxyForLaunch(profile, []BrowserProxy{item}); err != nil {
			t.Fatal(err)
		}
	}
	if requests.Load() != 1 {
		t.Fatalf("batch launches repeated verification: %d", requests.Load())
	}
	if item.LastTestedAt != "" || item.LastIPHealthJSON != "" {
		t.Fatal("quick verification changed full health")
	}
}

func TestQuickAvailabilitySharesProbeAcrossCancelledLaunch(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	defer app.stopProxyAvailability()
	s := app.availabilityService()
	started, finish := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	s.probe = func(ctx context.Context, path proxyRouteCandidate, catalog []BrowserProxy) error {
		calls.Add(1)
		close(started)
		select {
		case <-finish:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	path := proxyRouteCandidate{exit: BrowserProxy{ProxyId: "shared", ProxyConfig: "http://localhost:1234"}}
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan error, 1)
	go func() { _, err := s.verify(ctx, path, nil); first <- err }()
	<-started
	cancel()
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled waiter: %v", err)
	}
	second := make(chan error, 1)
	go func() { _, err := s.verify(context.Background(), path, nil); second <- err }()
	close(finish)
	if err := <-second; err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected one shared probe, got %d", calls.Load())
	}
}

func TestQuickAvailabilityOldFailureAndPathIsolation(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	defer app.stopProxyAvailability()
	s := app.availabilityService()
	item := BrowserProxy{ProxyId: "exit", ProxyConfig: "http://user:secret@localhost:1000", LastTestedAt: time.Now().Add(-24 * time.Hour).Format(time.RFC3339), LastTestOk: false}
	var calls int
	s.probe = func(context.Context, proxyRouteCandidate, []BrowserProxy) error { calls++; return nil }
	path := proxyRouteCandidate{exit: item}
	if _, err := s.verify(context.Background(), path, nil); err != nil {
		t.Fatal(err)
	}
	if s.state(path) != "ready" {
		t.Fatal("old failure still blocked recovery")
	}
	changed := path
	changed.exit.DnsServers = "1.1.1.1"
	if s.state(changed) == "ready" {
		t.Fatal("DNS change reused old path")
	}
	changed = path
	changed.exit.ProxyConfig = "http://user:other@localhost:1000"
	if s.state(changed) == "ready" {
		t.Fatal("credential change reused old path")
	}
	chain := path
	chain.chained = true
	chain.front = BrowserProxy{ProxyConfig: "socks5://localhost:2000"}
	if s.state(chain) == "ready" {
		t.Fatal("direct success authorized chain")
	}
	s.record(chain, true)
	chain.front.ProxyConfig = "socks5://localhost:2001"
	if s.state(chain) == "ready" {
		t.Fatal("front change reused chain success")
	}
	if calls != 1 {
		t.Fatal("unexpected probe count")
	}
}

func TestQuickAvailabilityDoesNotTrustChainHealthForDirectLaunch(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	defer app.stopProxyAvailability()
	item := testFreshHealthyProxy("exit", "exit", "http://localhost:1000", "")
	item.LastProbeMetaJSON = `{"status":"passed","probeMode":"chain"}`
	if app.availabilityService().state(proxyRouteCandidate{exit: item}) == "ready" {
		t.Fatal("chain health reused for direct path")
	}
}

func TestQuickAvailabilityPersistsAcrossAppRestart(t *testing.T) {
	db, err := database.NewDB(filepath.Join(t.TempDir(), "availability.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Migrate(); err != nil {
		t.Fatal(err)
	}
	app := newRuntimeStateTestApp(t.TempDir())
	app.db = db
	path := proxyRouteCandidate{exit: BrowserProxy{ProxyId: "a", ProxyConfig: "http://localhost:1234"}}
	app.availabilityService().record(path, true)
	app.stopProxyAvailability()
	reopened := newRuntimeStateTestApp(t.TempDir())
	reopened.db = db
	defer reopened.stopProxyAvailability()
	if reopened.availabilityService().state(path) != "ready" {
		t.Fatal("recent success lost on restart")
	}
}

func TestQuickSwitchFallsBackWithinGroupWithoutPoolHealthChecks(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	defer app.stopProxyAvailability()
	pool := []BrowserProxy{{ProxyId: "last", ProxyConfig: "http://localhost:1", GroupName: "chosen"}, {ProxyId: "backup", ProxyConfig: "http://localhost:2", GroupName: "chosen"}, {ProxyId: "other", ProxyConfig: "http://localhost:3", GroupName: "other"}}
	app.browserMgr.ProxyDAO = &proxyDAOListStub{proxies: pool}
	app.availabilityService().probe = func(_ context.Context, path proxyRouteCandidate, _ []BrowserProxy) error {
		if path.exit.ProxyId == "last" {
			return fmt.Errorf("unavailable")
		}
		if path.exit.ProxyId != "backup" {
			t.Errorf("escaped selected group: %s", path.exit.ProxyId)
		}
		return nil
	}
	b := newSwitchingProxyBridge(app, &BrowserProfile{AutoProxySwitchMode: "manual", AutoProxySwitchFixed: true, AutoProxySwitchGroupName: "chosen", AutoProxySwitchLastProxyId: "last"})
	if err := b.switchNow(); err != nil {
		t.Fatal(err)
	}
	if b.current.ProxyId != "backup" {
		t.Fatalf("selected %s", b.current.ProxyId)
	}
}

func TestQuickSwitchBoundsAttemptsForLargeUnverifiedPool(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	defer app.stopProxyAvailability()
	pool := make([]BrowserProxy, 300)
	for i := range pool {
		pool[i] = BrowserProxy{ProxyId: fmt.Sprint(i), ProxyConfig: fmt.Sprintf("http://localhost:%d", 1000+i)}
	}
	app.browserMgr.ProxyDAO = &proxyDAOListStub{proxies: pool}
	var calls atomic.Int32
	app.availabilityService().probe = func(context.Context, proxyRouteCandidate, []BrowserProxy) error {
		calls.Add(1)
		return fmt.Errorf("offline")
	}
	b := newSwitchingProxyBridge(app, &BrowserProfile{AutoProxySwitchMode: "interval"})
	if err := b.switchNow(); err == nil {
		t.Fatal("expected no usable proxy")
	}
	if calls.Load() != proxyLaunchMaxCandidates {
		t.Fatalf("probed pool instead of limited candidates: %d", calls.Load())
	}
}

func TestQuickProbeReservedSlotKeepsGlobalLimit(t *testing.T) {
	gate := priorityProbeGate{limit: 2, reserved: 1}
	ctx := context.Background()
	if !gate.acquire(ctx, false) {
		t.Fatal("background denied")
	}
	short, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if gate.acquire(short, false) {
		t.Fatal("background consumed reserved slot")
	}
	if !gate.acquire(ctx, true) {
		t.Fatal("startup could not use reserve")
	}
	short2, cancel2 := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel2()
	if gate.acquire(short2, true) {
		t.Fatal("global limit exceeded")
	}
	gate.release()
	gate.release()
}

func TestQuickConnectHonorsDeadlineDuringProxyHandshake(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			defer conn.Close()
			io.Copy(io.Discard, conn)
		}
	}()
	u, _ := url.Parse("http://" + ln.Addr().String())
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	start := time.Now()
	conn, err := dialHTTPProxyConnect(ctx, u, "example.test:443")
	if conn != nil {
		conn.Close()
	}
	if err == nil {
		t.Fatal("unresponsive proxy accepted")
	}
	if time.Since(start) > time.Second {
		t.Fatal("proxy handshake ignored startup deadline")
	}
}

func TestQuickRouteResponseBodyOutlivesSetupBudget(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		time.Sleep(proxyQuickProbeTimeout + 50*time.Millisecond)
		fmt.Fprint(w, "stream survives")
	}))
	defer server.Close()
	app := newRuntimeStateTestApp(t.TempDir())
	b := &proxyRoutingBridge{app: app}
	r, _ := http.NewRequest("GET", server.URL, nil)
	resp, err := b.roundTripHTTP(r, proxyRouteCandidate{exit: BrowserProxy{ProxyConfig: "direct://"}})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || string(body) != "stream survives" {
		t.Fatalf("setup timeout interrupted body: %q %v", body, err)
	}
}

func TestQuickRouteDoesNotRetryUnsafeOrUnreplayableRequests(t *testing.T) {
	for _, method := range []string{"POST", "PATCH", "DELETE"} {
		r, _ := http.NewRequest(method, "http://example.test", nil)
		if shouldRetryProxyRequest(r) {
			t.Fatalf("unsafe retry: %s", method)
		}
	}
	r, _ := http.NewRequest("GET", "http://example.test", io.NopCloser(&emptyReader{}))
	if shouldRetryProxyRequest(r) {
		t.Fatal("streaming GET body replayed")
	}
}

type emptyReader struct{}

func (*emptyReader) Read([]byte) (int, error) { return 0, io.EOF }

func TestQuickSourceReplacementRollsBackOnWriteFailure(t *testing.T) {
	db, err := database.NewDB(filepath.Join(t.TempDir(), "source.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Migrate(); err != nil {
		t.Fatal(err)
	}
	dao := browser.NewSQLiteProxyDAO(db.GetConn())
	old := BrowserProxy{ProxyId: "old", ProxyName: "old", ProxyConfig: "http://localhost:1", SourceID: "source"}
	if err = dao.Upsert(old); err != nil {
		t.Fatal(err)
	}
	_, err = db.GetConn().Exec(`CREATE TRIGGER reject_bad BEFORE INSERT ON browser_proxies WHEN NEW.proxy_id='bad' BEGIN SELECT RAISE(ABORT,'injected failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	items := []BrowserProxy{{ProxyId: "new", SourceID: "source"}, {ProxyId: "bad", SourceID: "source"}}
	if err = dao.ReplaceSource("source", items, browser.ProxySourceProbePolicy{SourceID: "source"}); err == nil {
		t.Fatal("expected transaction failure")
	}
	remaining, err := dao.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 1 || remaining[0].ProxyId != "old" {
		t.Fatalf("partial directory committed: %+v", remaining)
	}
}

func TestQuickSourceRefreshCannotOverwriteEditedPolicy(t *testing.T) {
	entered, resume := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-resume
		fmt.Fprint(w, "proxies:\n  - name: node\n    type: http\n    server: localhost\n    port: 8080\n")
	}))
	defer server.Close()
	db, err := database.NewDB(filepath.Join(t.TempDir(), "source-edit.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Migrate(); err != nil {
		t.Fatal(err)
	}
	app := newRuntimeStateTestApp(t.TempDir())
	app.db = db
	app.browserMgr.ProxyDAO = browser.NewCachedProxyDAO(browser.NewSQLiteProxyDAO(db.GetConn()))
	app.proxySourcePolicyDAO = browser.NewSQLiteProxySourcePolicyDAO(db.GetConn())
	old := BrowserProxy{ProxyId: "old", ProxyName: "node", ProxyConfig: "http://localhost:8080", SourceID: "source", SourceURL: server.URL}
	if err = app.browserMgr.ProxyDAO.Upsert(old); err != nil {
		t.Fatal(err)
	}
	policy := BrowserProxySourcePolicy{SourceID: "source", ProbePolicyJSON: `{"mode":"direct"}`, FetchPolicyJSON: `{"mode":"direct"}`}
	if err = app.proxySourcePolicyDAO.Upsert(policy); err != nil {
		t.Fatal(err)
	}
	result := make(chan proxySourceRefreshResult, 1)
	go func() { result <- app.refreshProxySource("source", []BrowserProxy{old}) }()
	<-entered
	policy.ProbePolicyJSON = `{"mode":"chain","frontTargetType":"auto"}`
	_, saveErr := app.BrowserProxySourcePolicySave(policy)
	close(resume)
	if saveErr != nil {
		t.Fatal(saveErr)
	}
	if refreshed := <-result; refreshed.Success {
		t.Fatal("stale refresh committed over policy edit")
	}
	current, err := app.proxySourcePolicyDAO.Get("source")
	if err != nil || parseProxyProbePolicy(current.ProbePolicyJSON, "direct").Mode != "chain" {
		t.Fatalf("policy edit lost: %+v %v", current, err)
	}
	items, err := app.browserMgr.ProxyDAO.List()
	if err != nil || len(items) != 1 || items[0].ProxyId != "old" {
		t.Fatalf("old directory lost: %+v %v", items, err)
	}
}

func TestQuickManualCycleContinuesWhenRemainingUnusedNodeFails(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	defer app.stopProxyAvailability()
	pool := []BrowserProxy{{ProxyId: "used", ProxyConfig: "http://localhost:1"}, {ProxyId: "current", ProxyConfig: "http://localhost:2"}, {ProxyId: "unused", ProxyConfig: "http://localhost:3"}}
	app.browserMgr.ProxyDAO = &proxyDAOListStub{proxies: pool}
	app.availabilityService().probe = func(_ context.Context, path proxyRouteCandidate, _ []BrowserProxy) error {
		if path.exit.ProxyId == "unused" {
			return fmt.Errorf("offline")
		}
		return nil
	}
	b := newSwitchingProxyBridge(app, &BrowserProfile{AutoProxySwitchMode: "manual", AutoProxySwitchLastProxyId: "current", AutoProxySwitchUsedProxyIds: []string{"used", "current"}})
	if err := b.switchNow(); err != nil {
		t.Fatal(err)
	}
	if b.current.ProxyId != "used" {
		t.Fatalf("failed unused node blocked cycle fallback: %s", b.current.ProxyId)
	}
}

func TestQuickAvailabilityDoesNotReviveSuccessSupersededByFailure(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	defer app.stopProxyAvailability()
	s := app.availabilityService()
	path := proxyRouteCandidate{exit: BrowserProxy{ProxyId: "p", ProxyConfig: "http://localhost:1", LastTestedAt: time.Now().Add(-time.Minute).Format(time.RFC3339), LastTestOk: false}}
	s.observations[proxyPathKey(path)] = proxyAvailabilityObservation{true, time.Now().Add(-2 * time.Minute)}
	var called atomic.Bool
	s.probe = func(context.Context, proxyRouteCandidate, []BrowserProxy) error { called.Store(true); return nil }
	if _, err := s.verify(context.Background(), path, nil); err != nil {
		t.Fatal(err)
	}
	if !called.Load() {
		t.Fatal("older success incorrectly bypassed revalidation")
	}
}

func TestQuickProbePersistenceRejectsOlderObservations(t *testing.T) {
	for _, newerObservation := range []string{"metadata", "latency", "health", "availability"} {
		t.Run(newerObservation, func(t *testing.T) {
			db, err := database.NewDB(filepath.Join(t.TempDir(), "observations.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if err := db.Migrate(); err != nil {
				t.Fatal(err)
			}
			app := newRuntimeStateTestApp(t.TempDir())
			app.db = db
			defer app.stopProxyAvailability()
			dao := browser.NewSQLiteProxyDAO(db.GetConn())
			app.browserMgr.ProxyDAO = dao
			now := time.Now()
			current := BrowserProxy{ProxyId: "node", ProxyConfig: "http://localhost:1"}
			switch newerObservation {
			case "metadata":
				current.LastProbeMetaJSON = mustJSON(config.BrowserProxyProbeMeta{Status: ProxyProbeTargetFailed, ProbeMode: "direct", UpdatedAt: now.Format(time.RFC3339Nano)})
			case "latency":
				current.LastTestedAt = now.Format(time.RFC3339Nano)
			case "health":
				current.LastIPHealthJSON = fmt.Sprintf(`{"ok":false,"updatedAt":%q}`, now.Format(time.RFC3339Nano))
			case "availability":
				app.availabilityService().recordAt(proxyRouteCandidate{exit: current}, false, now)
			}
			if err := dao.Upsert(current); err != nil {
				t.Fatal(err)
			}
			result := ProxyProbeExecutionResult{OK: true, Latency: 1, Meta: config.BrowserProxyProbeMeta{
				Status: ProxyProbePassed, ProbeMode: "direct", UpdatedAt: now.Add(-time.Minute).Format(time.RFC3339Nano),
			}}
			(&ProxyProbeService{app: app}).persistResult(current, ProxyProbeLatency, result, proxyProbeOptions{Persist: true})
			items, err := dao.List()
			if err != nil || len(items) != 1 {
				t.Fatalf("reading node: %#v, %v", items, err)
			}
			if newerObservation != "availability" && (items[0].LastTestOk || items[0].LastProbeMetaJSON != current.LastProbeMetaJSON) {
				t.Fatalf("older maintenance result overwrote newer observation: %#v", items[0])
			}
			if status := app.availabilityService().state(proxyRouteCandidate{exit: items[0]}); status != "cooldown" {
				t.Fatalf("older success incorrectly authorized launch: %s", status)
			}
		})
	}
}

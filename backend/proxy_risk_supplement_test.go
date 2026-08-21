package backend

import (
	"trace-browser/backend/internal/config"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestProxyRiskSupplementDueOnlyWhenCurrentExitLacksSupplement(t *testing.T) {
	if !proxyRiskSupplementDue("", "203.0.113.8") {
		t.Fatal("a node without health data should request risk supplement")
	}

	failed := ProxyIPHealthResult{
		Ok: true, IP: "203.0.113.8",
		RawData: map[string]interface{}{"riskSupplementStatus": "failed"},
	}
	failedJSON, _ := json.Marshal(failed)
	if !proxyRiskSupplementDue(string(failedJSON), "203.0.113.8") {
		t.Fatal("failed supplement should retry on the next health check")
	}

	complete := ProxyIPHealthResult{
		Ok: true, IP: "203.0.113.8",
		RawData: map[string]interface{}{
			"riskSupplementStatus": "passed",
			"riskSupplement":       map[string]interface{}{"fraudScore": float64(12)},
		},
	}
	completeJSON, _ := json.Marshal(complete)
	if proxyRiskSupplementDue(string(completeJSON), "203.0.113.8") {
		t.Fatal("completed supplement must not refresh on a timer")
	}
	if !proxyRiskSupplementDue(string(completeJSON), "198.51.100.9") {
		t.Fatal("a changed exit IP must request a new supplement")
	}
}

func TestManualRiskSupplementIgnoresStoredRetryDelay(t *testing.T) {
	health := ProxyIPHealthResult{
		Ok: true, IP: "203.0.113.18",
		RawData: map[string]interface{}{
			"riskSupplementStatus":      "partial",
			"riskSupplementNextRetryAt": time.Now().Add(10 * time.Minute).Format(time.RFC3339),
		},
	}
	raw, _ := json.Marshal(health)
	target := config.BrowserProxy{ProxyId: "manual", ProxyConfig: "socks5://127.0.0.1:1080", LastIPHealthJSON: string(raw)}
	service := &ProxyProbeService{
		app:         &App{},
		riskQueue:   make(chan proxyRiskSupplementJob, 1),
		riskPending: make(map[string]struct{}),
	}
	result := ProxyProbeExecutionResult{ProxyID: target.ProxyId, OK: true, Data: map[string]interface{}{"ip": health.IP}}

	service.scheduleRiskSupplement(target, result, []config.BrowserProxy{target}, false)
	if len(service.riskQueue) != 0 {
		t.Fatal("background retry must respect riskSupplementNextRetryAt")
	}
	service.scheduleRiskSupplement(target, result, []config.BrowserProxy{target}, true)
	if len(service.riskQueue) != 1 {
		t.Fatal("manual single health check must force a real supplement retry")
	}
}

func TestScheduleStoredRiskSupplementsOnlyQueuesHealthyMissingEntries(t *testing.T) {
	missing := ProxyIPHealthResult{Ok: true, IP: "203.0.113.8", RawData: map[string]interface{}{}}
	complete := ProxyIPHealthResult{
		Ok: true, IP: "198.51.100.9",
		RawData: map[string]interface{}{
			"riskSupplementStatus": "passed",
			"riskSupplement":       map[string]interface{}{"fraudScore": float64(12)},
		},
	}
	missingJSON, _ := json.Marshal(missing)
	completeJSON, _ := json.Marshal(complete)
	service := &ProxyProbeService{
		app:         &App{},
		riskQueue:   make(chan proxyRiskSupplementJob, 4),
		riskPending: make(map[string]struct{}),
	}
	service.scheduleStoredRiskSupplements([]config.BrowserProxy{
		{ProxyId: "missing", LastIPHealthJSON: string(missingJSON)},
		{ProxyId: "complete", LastIPHealthJSON: string(completeJSON)},
		{ProxyId: "failed", LastIPHealthJSON: `{"ok":false}`},
	})
	if len(service.riskQueue) != 1 {
		t.Fatalf("expected one startup supplement, got %d", len(service.riskQueue))
	}
	job := <-service.riskQueue
	if job.ProxyID != "missing" || job.PrimaryIP != "203.0.113.8" {
		t.Fatalf("unexpected startup supplement job: %#v", job)
	}
}

func TestPreviewRiskSupplementUsesPriorityQueueWithoutDelayingHealthResult(t *testing.T) {
	service := &ProxyProbeService{
		app:               &App{},
		riskQueue:         make(chan proxyRiskSupplementJob, 1),
		riskPriorityQueue: make(chan proxyRiskSupplementJob, 1),
		riskPending:       make(map[string]struct{}),
	}
	target := config.BrowserProxy{ProxyId: "preview-1", ProxyName: "preview"}
	result := ProxyProbeExecutionResult{
		ProxyID: target.ProxyId,
		OK:      true,
		Data: map[string]interface{}{
			"ip": "203.0.113.20", "country": "Example", "countryCode": "EX",
		},
		Meta: config.BrowserProxyProbeMeta{ProbeMode: "direct"},
	}

	service.schedulePreviewRiskSupplement(target, result, []config.BrowserProxy{target})
	if len(service.riskQueue) != 0 || len(service.riskPriorityQueue) != 1 {
		t.Fatalf("preview supplement must use the priority queue: normal=%d priority=%d", len(service.riskQueue), len(service.riskPriorityQueue))
	}
	job := <-service.riskPriorityQueue
	if !job.Preview || !job.Priority || job.PreviewHealth.RawData["riskSupplementStatus"] != "pending" {
		t.Fatalf("unexpected preview supplement job: %#v", job)
	}
}

func TestRiskSupplementKeepsAuthoritativeHealthSource(t *testing.T) {
	health := ProxyIPHealthResult{
		Ok: true, IP: "203.0.113.21", Source: "cloudflare-trace-fallback",
		RawData: map[string]interface{}{},
	}
	applyRiskSupplementResult(&health, map[string]interface{}{
		"providers":           map[string]interface{}{},
		"failedProviders":     []interface{}{},
		"successfulProviders": []interface{}{"ippure"},
	}, nil)
	if health.Source != "cloudflare-trace-fallback" {
		t.Fatalf("risk enrichment must not replace the health source: %q", health.Source)
	}
	if health.RawData["riskSupplementSource"] != "risk-aggregate" {
		t.Fatalf("risk source should be stored as metadata: %#v", health.RawData)
	}
}

func TestBatchAndMaintenanceRiskSupplementsAreManagedBySerializedRounds(t *testing.T) {
	for _, trigger := range []string{"manual-batch", "maintenance", "maintenance-delta", "preview", "import-preview"} {
		if !riskSupplementManagedByRound(trigger) {
			t.Fatalf("trigger %q must not enqueue per-node supplementation from the primary probe", trigger)
		}
	}
	for _, trigger := range []string{"manual", "startup", "unknown"} {
		if riskSupplementManagedByRound(trigger) {
			t.Fatalf("trigger %q should retain its direct/background scheduling semantics", trigger)
		}
	}
}

func TestScheduleRiskSupplementRoundDeduplicatesIDsWithoutMarkingAllPending(t *testing.T) {
	service := &ProxyProbeService{
		app:            &App{},
		riskRoundQueue: make(chan proxyRiskSupplementRound, 2),
		riskPending:    make(map[string]struct{}),
	}
	service.scheduleRiskSupplementRound([]string{" proxy-1 ", "PROXY-1", "", "proxy-2"}, "manual")
	if len(service.riskRoundQueue) != 1 {
		t.Fatalf("expected one queued round, got %d", len(service.riskRoundQueue))
	}
	round := <-service.riskRoundQueue
	if len(round.ProxyIDs) != 2 || round.ProxyIDs[0] != "proxy-1" || round.ProxyIDs[1] != "proxy-2" {
		t.Fatalf("unexpected round IDs: %#v", round.ProxyIDs)
	}
	if len(service.riskPending) != 0 {
		t.Fatal("queued rounds must acquire pending keys only when each node starts")
	}
}

func TestMaintenanceRiskRoundStopsWhenGlobalAutoRefreshIsDisabled(t *testing.T) {
	dao := &countingProxyMaintenanceConfigDAO{}
	service := &ProxyProbeService{app: &App{proxyMaintenanceConfigDAO: dao}}
	if service.riskRoundShouldContinue("maintenance") {
		t.Fatal("maintenance enrichment must stop when global auto refresh is disabled")
	}
	dao.setEnabled(true)
	if !service.riskRoundShouldContinue("maintenance") {
		t.Fatal("maintenance enrichment should continue while global auto refresh is enabled")
	}
	if !service.riskRoundShouldContinue("manual") {
		t.Fatal("manual enrichment must not depend on the global auto-refresh switch")
	}
}

func TestPreviewRiskSupplementRoundKeepsOnlySuccessfulMainHealthRows(t *testing.T) {
	service := &ProxyProbeService{app: &App{}, riskRoundQueue: make(chan proxyRiskSupplementRound, 1)}
	proxies := []config.BrowserProxy{{ProxyId: "ok"}, {ProxyId: "failed"}}
	service.schedulePreviewRiskSupplementRound(proxies, []ProxyIPHealthResult{
		{ProxyId: "ok", Ok: true, IP: "203.0.113.9", Source: "trace-cloudflare", ProbeMode: "direct"},
		{ProxyId: "failed", Ok: false, Error: "timeout"},
	}, "import-preview")
	round := <-service.riskRoundQueue
	if len(round.PreviewSeeds) != 1 || round.PreviewSeeds[0].ProxyID != "ok" || round.PreviewSeeds[0].PrimaryIP != "203.0.113.9" {
		t.Fatalf("unexpected preview risk round: %#v", round.PreviewSeeds)
	}
}

func TestRiskSupplementHistorySeedsPreviousValueAndCapsStoredPoints(t *testing.T) {
	health := ProxyIPHealthResult{
		Ok: true, IP: "203.0.113.21", Source: "trace-cloudflare",
		RawData: map[string]interface{}{
			"riskSupplementCheckedAt": "2026-08-13T20:00:00Z",
			"riskSupplementStatus":    "passed",
			"riskSupplement":          map[string]interface{}{"fraudScore": float64(12)},
		},
	}
	applyRiskSupplementResult(&health, map[string]interface{}{
		"fraudScore": float64(27), "failedProviders": []interface{}{},
	}, nil)
	history := riskSupplementHistoryValues(health.RawData["riskSupplementHistory"])
	if len(history) != 2 {
		t.Fatalf("expected previous and current trend points, got %#v", history)
	}
	first, _ := history[0].(map[string]interface{})
	last, _ := history[1].(map[string]interface{})
	if mapInt64(first, "fraudScore") != 12 || mapInt64(last, "fraudScore") != 27 {
		t.Fatalf("unexpected trend scores: %#v", history)
	}
	if health.Source != "trace-cloudflare" {
		t.Fatalf("trend persistence changed authoritative source: %q", health.Source)
	}

	for index := 0; index < maxRiskSupplementHistory+5; index++ {
		point := riskSupplementHistoryPoint("203.0.113.21", time.Date(2026, 8, 14, 0, index, 0, 0, time.UTC).Format(time.RFC3339), "passed", "", map[string]interface{}{"fraudScore": index})
		history = appendRiskSupplementHistoryPoint(history, point)
	}
	storeRiskSupplementHistory(&health, history, map[string]interface{}{"fraudScore": 99}, "passed", "", "2026-08-14T02:00:00Z")
	if got := len(riskSupplementHistoryValues(health.RawData["riskSupplementHistory"])); got != maxRiskSupplementHistory {
		t.Fatalf("risk history must be capped at %d, got %d", maxRiskSupplementHistory, got)
	}
}

func TestRiskSupplementFailureKeepsLastSuccessfulData(t *testing.T) {
	health := ProxyIPHealthResult{
		Ok: true, IP: "203.0.113.24", FraudScore: 15,
		RawData: map[string]interface{}{
			"riskSupplementStatus":    "passed",
			"riskSupplementCheckedAt": "2026-08-14T01:44:21Z",
			"riskSupplement": map[string]interface{}{
				"fraudScore": float64(15),
			},
		},
	}

	failedAttempt := map[string]interface{}{
		"providers": map[string]interface{}{
			"ippure": map[string]interface{}{"status": "failed", "error": "EOF"},
		},
	}
	applyRiskSupplementResult(&health, failedAttempt, fmt.Errorf("所有风险补充源均失败"))

	if health.RawData["riskSupplementStatus"] != "passed" {
		t.Fatalf("last successful status must be retained: %#v", health.RawData)
	}
	if health.RawData["riskSupplementCheckedAt"] != "2026-08-14T01:44:21Z" {
		t.Fatalf("last successful timestamp must be retained: %#v", health.RawData)
	}
	if health.RawData["riskSupplementLastAttemptStatus"] != "failed" || health.RawData["riskSupplementStale"] != true {
		t.Fatalf("failed retry must be recorded without erasing data: %#v", health.RawData)
	}
	if health.RawData["riskSupplementLastAttempt"] == nil {
		t.Fatalf("failed provider details must be retained: %#v", health.RawData)
	}
	if health.FraudScore != 15 {
		t.Fatalf("last successful fraud score must be retained, got %d", health.FraudScore)
	}
	raw, _ := json.Marshal(health)
	if proxyRiskSupplementDue(string(raw), health.IP) {
		t.Fatal("failed retry must respect the retry delay")
	}
	health.RawData["riskSupplementNextRetryAt"] = time.Now().Add(-time.Minute).Format(time.RFC3339)
	raw, _ = json.Marshal(health)
	if !proxyRiskSupplementDue(string(raw), health.IP) {
		t.Fatal("stale successful data must retry after the failed-attempt delay")
	}
}

func TestRiskSupplementFirstFailureStoresProviderDetails(t *testing.T) {
	health := ProxyIPHealthResult{
		Ok: true, IP: "203.0.113.25", RawData: map[string]interface{}{},
	}
	failedAttempt := map[string]interface{}{
		"checkedIP": "203.0.113.25",
		"providers": map[string]interface{}{
			"ippure":  map[string]interface{}{"status": "failed", "error": "EOF"},
			"ipwhois": map[string]interface{}{"status": "failed", "error": "timeout"},
		},
	}

	applyRiskSupplementResult(&health, failedAttempt, fmt.Errorf("所有风险补充源均失败"))

	if health.RawData["riskSupplementStatus"] != "failed" {
		t.Fatalf("unexpected status: %#v", health.RawData)
	}
	if health.RawData["riskSupplement"] == nil || health.RawData["riskSupplementLastAttempt"] == nil {
		t.Fatalf("first failure must retain provider diagnostics: %#v", health.RawData)
	}
}

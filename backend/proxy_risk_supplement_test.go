package backend

import (
	"ant-chrome/backend/internal/config"
	"encoding/json"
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

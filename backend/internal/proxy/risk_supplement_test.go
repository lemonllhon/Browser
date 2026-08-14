package proxy

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAggregateRiskProviderRecordsKeepsIPPureFailureAndIPWhoIsLocation(t *testing.T) {
	result, passed := aggregateRiskProviderRecords("203.0.113.8", []riskProviderRecord{
		{Name: "ipwhois", Status: "passed", Data: map[string]interface{}{
			"country": "United States", "country_code": "US", "region": "California", "city": "Los Angeles",
			"connection": map[string]interface{}{"asn": float64(64500), "org": "Example Org"},
		}},
		{Name: "ippure", Status: "failed", Error: "EOF"},
	})
	if passed != 1 {
		t.Fatalf("passed providers = %d, want 1", passed)
	}
	if _, ok := result["fraudScore"]; ok {
		t.Fatalf("failed IPPure must not expose fraudScore: %#v", result["fraudScore"])
	}
	if got := result["countryCode"]; got != "US" {
		t.Fatalf("countryCode = %#v, want US", got)
	}
	if got := result["asOrganization"]; got != "Example Org" {
		t.Fatalf("asOrganization = %#v, want Example Org", got)
	}
	if got := result["successfulProviders"].([]string); len(got) != 1 || got[0] != "ipwhois" {
		t.Fatalf("successfulProviders = %#v", result["successfulProviders"])
	}
	if got := result["failedProviders"].([]string); len(got) != 1 || got[0] != "ippure" {
		t.Fatalf("failedProviders = %#v", result["failedProviders"])
	}
}

func TestAggregateRiskProviderRecordsKeepsIPPureFields(t *testing.T) {
	result, passed := aggregateRiskProviderRecords("198.51.100.9", []riskProviderRecord{
		{Name: "ipwhois", Status: "passed", Data: map[string]interface{}{
			"country": "United Kingdom", "country_code": "GB", "connection": map[string]interface{}{"asn": float64(64500), "org": "Example Org"},
		}},
		{Name: "ippure", Status: "passed", Data: map[string]interface{}{
			"fraudScore": float64(42), "isResidential": false, "isBroadcast": true, "countryCode": "GB",
		}},
	})
	if passed != 2 || result["fraudScore"] != float64(42) || result["isResidential"] != false || result["isBroadcast"] != true {
		t.Fatalf("IPPure fields were not retained: passed=%d result=%#v", passed, result)
	}
	summary, ok := result["summary"].(map[string]interface{})
	if !ok || summary["typeStatus"] != "single_source" || summary["riskScoreStatus"] != "single_source" {
		t.Fatalf("unexpected provider summary: %#v", result["summary"])
	}
}

func TestAggregateRiskProviderRecordsUsesIPAPITypeWhenIPPureFails(t *testing.T) {
	result, passed := aggregateRiskProviderRecords("203.0.113.18", []riskProviderRecord{
		{Name: "ipwhois", Status: "passed", Data: map[string]interface{}{
			"country": "Singapore", "country_code": "SG",
		}},
		{Name: "ipapiis", Status: "passed", Data: map[string]interface{}{
			"ip": "203.0.113.18", "is_datacenter": true,
		}},
		{Name: "ippure", Status: "failed", Error: "EOF"},
	})
	if passed != 2 {
		t.Fatalf("passed providers = %d, want 2", passed)
	}
	if _, ok := result["fraudScore"]; ok {
		t.Fatalf("IPPure failure must not manufacture a comparable score: %#v", result)
	}
	summary, ok := result["summary"].(map[string]interface{})
	if !ok {
		t.Fatalf("missing provider summary: %#v", result)
	}
	types, ok := summary["typeValues"].(map[string]string)
	if !ok || types["ipapiis"] != "datacenter" || summary["typeStatus"] != "single_source" {
		t.Fatalf("ipapi.is type was not retained: %#v", summary)
	}
}

func TestAggregateRiskProviderRecordsTreatsResidentialAndNonDatacenterAsAgreement(t *testing.T) {
	result, _ := aggregateRiskProviderRecords("198.51.100.17", []riskProviderRecord{
		{Name: "ipapiis", Status: "passed", Data: map[string]interface{}{
			"ip": "198.51.100.17", "is_datacenter": false,
		}},
		{Name: "ippure", Status: "passed", Data: map[string]interface{}{
			"isResidential": true, "fraudScore": float64(10),
		}},
	})
	summary := result["summary"].(map[string]interface{})
	if summary["typeStatus"] != "agreed" {
		t.Fatalf("compatible provider types should agree: %#v", summary)
	}
}

func TestFetchIPAPIIsWithClientUsesSuppliedProxyClientAndValidatesExit(t *testing.T) {
	const exitIP = "203.0.113.21"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("q"); got != exitIP {
			t.Fatalf("q = %q, want %q", got, exitIP)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Fatalf("Accept = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"ip":%q,"is_datacenter":true}`, exitIP)
	}))
	defer server.Close()

	result, err := fetchIPAPIIsWithClientEndpointContext(context.Background(), server.Client(), exitIP, server.URL)
	if err != nil {
		t.Fatalf("fetchIPAPIIsWithClientEndpointContext() error = %v", err)
	}
	if got := result["ip"]; got != exitIP {
		t.Fatalf("result ip = %#v, want %s", got, exitIP)
	}
}

func TestFetchIPAPIIsWithClientRejectsDifferentExit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ip":"198.51.100.88"}`))
	}))
	defer server.Close()

	if _, err := fetchIPAPIIsWithClientEndpointContext(context.Background(), server.Client(), "203.0.113.22", server.URL); err == nil {
		t.Fatal("expected mismatched final exit IP to be rejected")
	}
}

func TestIPAPIAnonymousBudgetIsIsolatedPerFinalExit(t *testing.T) {
	ipAPIProviderState.Lock()
	oldDay := ipAPIProviderState.utcDay
	oldUsed := ipAPIProviderState.used
	ipAPIProviderState.utcDay = time.Now().UTC().Format("2006-01-02")
	ipAPIProviderState.used = map[string]int{
		"203.0.113.31": ipAPIAnonymousDailyBudget,
	}
	ipAPIProviderState.Unlock()
	t.Cleanup(func() {
		ipAPIProviderState.Lock()
		ipAPIProviderState.utcDay = oldDay
		ipAPIProviderState.used = oldUsed
		ipAPIProviderState.Unlock()
	})

	if err := reserveIPAPIRequest("203.0.113.31"); err == nil {
		t.Fatal("expected exhausted exit to be rejected")
	}
	if err := reserveIPAPIRequest("203.0.113.32"); err != nil {
		t.Fatalf("different exit must keep an independent budget: %v", err)
	}
}

func TestIPPureFailureDoesNotBlockNextNode(t *testing.T) {
	if _, err := callIPPureProvider(func() (map[string]interface{}, error) {
		return nil, fmt.Errorf("first exit EOF")
	}); err == nil {
		t.Fatal("expected the first node failure")
	}

	want := map[string]interface{}{"ip": "203.0.113.44"}
	got, err := callIPPureProvider(func() (map[string]interface{}, error) {
		return want, nil
	})
	if err != nil {
		t.Fatalf("a different node must still execute IPPure after a prior failure: %v", err)
	}
	if got["ip"] != want["ip"] {
		t.Fatalf("unexpected IPPure result: %#v", got)
	}
}

func TestFetchProxyRiskSupplementContextUsesAllConfiguredProviderFetchers(t *testing.T) {
	called := map[string]int{}
	result, err := fetchProxyRiskSupplementContext(
		context.Background(),
		"203.0.113.45",
		func() (map[string]interface{}, error) {
			called["ippure"]++
			return nil, fmt.Errorf("IPPure EOF")
		},
		func() (map[string]interface{}, error) {
			called["ipwhois"]++
			return map[string]interface{}{
				"ip": "203.0.113.45", "country": "Example", "country_code": "EX",
			}, nil
		},
		func() (map[string]interface{}, error) {
			called["ipapiis"]++
			return map[string]interface{}{
				"ip": "203.0.113.45", "is_datacenter": false,
			}, nil
		},
	)
	if err != nil {
		t.Fatalf("partial supplement should succeed: %v", err)
	}
	for _, provider := range []string{"ippure", "ipwhois", "ipapiis"} {
		if called[provider] != 1 {
			t.Fatalf("provider %s calls = %d, want 1", provider, called[provider])
		}
	}
	if result["successfulProviderCount"] != 2 {
		t.Fatalf("unexpected aggregate: %#v", result)
	}
}

func TestFetchProxyRiskSupplementContextReturnsProviderErrorsWhenAllFail(t *testing.T) {
	result, err := fetchProxyRiskSupplementContext(
		context.Background(),
		"203.0.113.46",
		func() (map[string]interface{}, error) { return nil, fmt.Errorf("ippure EOF") },
		func() (map[string]interface{}, error) { return nil, fmt.Errorf("ipwhois timeout") },
		func() (map[string]interface{}, error) { return nil, fmt.Errorf("ipapiis 429") },
	)
	if err == nil {
		t.Fatal("expected aggregate failure")
	}
	providers, ok := result["providers"].(map[string]interface{})
	if !ok || len(providers) != 3 {
		t.Fatalf("provider errors must be returned with the failure: %#v", result)
	}
	for _, provider := range []string{"ippure", "ipwhois", "ipapiis"} {
		record, valid := providers[provider].(map[string]interface{})
		if !valid || record["status"] != "failed" || strings.TrimSpace(fmt.Sprint(record["error"])) == "" {
			t.Fatalf("missing %s failure detail: %#v", provider, providers[provider])
		}
	}
}

package proxy

import (
	"strings"
	"testing"
)

func TestAggregateRiskProviderRecordsKeepsPartialSuccess(t *testing.T) {
	result, passed := aggregateRiskProviderRecords("203.0.113.8", []riskProviderRecord{
		{
			Name: "whatismyip", Status: "passed", Data: map[string]interface{}{
				"location": map[string]interface{}{"country": "United States", "countryCode": "US", "city": "Los Angeles"},
				"network":  map[string]interface{}{"isp": "Example ISP", "connectionType": "residential"},
				"security": map[string]interface{}{"score": 0.12, "isProxy": false},
			},
		},
		{Name: "ippure", Status: "failed", Error: "EOF"},
	})
	if passed != 1 {
		t.Fatalf("passed providers = %d, want 1", passed)
	}
	if got := result["fraudScore"]; got != int64(12) {
		t.Fatalf("fraudScore = %#v, want 12", got)
	}
	if got := result["isResidential"]; got != true {
		t.Fatalf("isResidential = %#v, want true", got)
	}
	if got := result["countryCode"]; got != "US" {
		t.Fatalf("countryCode = %#v, want US", got)
	}
	if got := result["successfulProviders"].([]string); len(got) != 1 || got[0] != "whatismyip" {
		t.Fatalf("successfulProviders = %#v", result["successfulProviders"])
	}
	if got := result["failedProviders"].([]string); len(got) != 1 || got[0] != "ippure" {
		t.Fatalf("failedProviders = %#v", result["failedProviders"])
	}
}

func TestAggregateRiskProviderRecordsPrefersIPPureFields(t *testing.T) {
	result, passed := aggregateRiskProviderRecords("198.51.100.9", []riskProviderRecord{
		{Name: "whatismyip", Status: "passed", Data: map[string]interface{}{
			"network":  map[string]interface{}{"connectionType": "residential"},
			"security": map[string]interface{}{"score": 0.02},
		}},
		{Name: "ipwhois", Status: "passed", Data: map[string]interface{}{
			"country": "United Kingdom", "country_code": "GB", "connection": map[string]interface{}{"asn": float64(64500), "org": "Example Org"},
		}},
		{Name: "ippure", Status: "passed", Data: map[string]interface{}{
			"fraudScore": float64(42), "isResidential": false, "isBroadcast": true, "countryCode": "GB",
		}},
	})
	if passed != 3 || result["fraudScore"] != float64(42) || result["isResidential"] != false || result["isBroadcast"] != true {
		t.Fatalf("IPPure fields were not preferred: passed=%d result=%#v", passed, result)
	}
	if !strings.Contains(strings.Join(result["successfulProviders"].([]string), ","), "ippure") {
		t.Fatalf("IPPure success not recorded: %#v", result["successfulProviders"])
	}
}

package proxy

import "testing"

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

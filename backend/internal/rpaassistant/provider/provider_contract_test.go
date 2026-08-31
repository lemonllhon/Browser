package provider

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestProviderContractTypes(t *testing.T) {
	var _ Provider = (*Adapter)(nil)

	providerErr := statusError(ErrorRateLimited, "Provider rate limit was reached.", 429)
	encoded, err := json.Marshal(providerErr)
	if err != nil {
		t.Fatal(err)
	}
	var errorValue map[string]any
	if err := json.Unmarshal(encoded, &errorValue); err != nil {
		t.Fatal(err)
	}
	wantError := map[string]any{
		"schemaVersion": float64(1),
		"code":          string(ErrorRateLimited),
		"message":       "Provider rate limit was reached.",
		"retriable":     true,
	}
	if !reflect.DeepEqual(errorValue, wantError) {
		t.Fatalf("error JSON = %#v", errorValue)
	}
	if !IsAllowlistedUnsupportedCode("model_not_supported") || IsAllowlistedUnsupportedCode("invalid_request") || UnsupportedCodeAllowlistVersion != 1 {
		t.Fatal("unsupported-code allowlist contract changed")
	}

	request := testRequest("https://example.com/v1/responses", ProtocolResponses, StructuredJSONSchema)
	requestJSON, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	if json.Valid(requestJSON) == false || string(requestJSON) == "" {
		t.Fatal("request did not encode")
	}
	var requestValue map[string]any
	if err := json.Unmarshal(requestJSON, &requestValue); err != nil {
		t.Fatal(err)
	}
	if _, exists := requestValue["APIKey"]; exists {
		t.Fatal("API key serialized")
	}
	if _, exists := requestValue["apiKey"]; exists {
		t.Fatal("API key serialized")
	}

	idle, total := effectiveTimeoutPolicy(TimeoutPolicy{Idle: time.Hour, Total: time.Hour})
	if idle != DefaultStreamIdleTimeout || total != DefaultStreamTotalTimeout {
		t.Fatalf("timeouts = %s/%s", idle, total)
	}

	emitter := newOperationEmitter("op-contract", nil)
	if err := emitter.started("model", ProtocolResponses); err != nil {
		t.Fatal(err)
	}
	if err := emitter.textDelta("x"); err != nil {
		t.Fatal(err)
	}
	if err := emitter.completed("stop", StructuredText, ProtocolResponses); err != nil {
		t.Fatal(err)
	}
	if err := emitter.textDelta("late"); CodeOf(err) != ErrorMalformedResponse {
		t.Fatalf("late event code = %q", CodeOf(err))
	}

	request.Tool = &FunctionTool{Name: "other", Parameters: testObjectSchema}
	if _, err := prepareRequest(request); CodeOf(err) != ErrorInvalidRequest {
		t.Fatalf("schema plus tool code = %q", CodeOf(err))
	}
}

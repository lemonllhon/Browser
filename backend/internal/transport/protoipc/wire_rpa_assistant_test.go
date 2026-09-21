package protoipc

import (
	"bytes"
	"reflect"
	"testing"
)

func TestRpaAssistantProviderCodec(t *testing.T) {
	t.Run("settings", func(t *testing.T) {
		original := RpaAssistantProviderSettingsSaveRequest{
			ExpectedRevision:             7,
			ServiceURL:                   "https://provider.example/v1",
			Protocol:                     "responses",
			Model:                        "model-a",
			Endpoints:                    RpaAssistantEndpointSet{ModelsURL: "https://provider.example/v1/models", ResponsesURL: "https://provider.example/v1/responses", ChatCompletionsURL: "https://provider.example/v1/chat/completions", MessagesURL: "https://provider.example/v1/messages"},
			ScreenshotPolicy:             "always",
			ConversationRetentionEnabled: true,
			ConversationRetentionDays:    30,
			RetentionDisableConfirmed:    true,
		}
		decoded, err := DecodeRpaAssistantProviderSettingsSaveRequest(EncodeRpaAssistantProviderSettingsSaveRequest(original))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(decoded, original) {
			t.Fatalf("settings round trip changed: %#v", decoded)
		}
	})

	t.Run("key request", func(t *testing.T) {
		original := RpaAssistantProviderKeyReplaceRequest{ExpectedRevision: 8, Key: []byte("request-secret-canary"), Mode: "persistent"}
		decoded, err := DecodeRpaAssistantProviderKeyReplaceRequest(EncodeRpaAssistantProviderKeyReplaceRequest(original))
		if err != nil {
			t.Fatal(err)
		}
		if decoded.ExpectedRevision != original.ExpectedRevision || decoded.Mode != original.Mode || !bytes.Equal(decoded.Key, original.Key) {
			t.Fatalf("key request round trip changed: %#v", decoded)
		}
		decodedKey := decoded.Key
		decoded.Zero()
		if decoded.Key != nil || !allZero(decodedKey) {
			t.Fatal("decoded key request was not zeroed")
		}
		envelopePayload := EncodeRpaAssistantProviderKeyReplaceRequest(original)
		envelope := Envelope{Payload: envelopePayload}
		envelope.Zero()
		if envelope.Payload != nil || !allZero(envelopePayload) {
			t.Fatal("envelope payload was not zeroed")
		}
	})

	t.Run("operation event", func(t *testing.T) {
		inputTokens := int64(11)
		original := RpaAssistantProviderOperationEvent{
			SchemaVersion: 1,
			RequestID:     "capability-1",
			Sequence:      4,
			OperationKind: "capability_test",
			EventType:     "completed",
			Usage:         &RpaAssistantUsage{InputTokens: &inputTokens},
			Completed:     &RpaAssistantCompletedEvent{FinishReason: "stop", StructuredMode: "json_schema", Protocol: "responses"},
			Capability: &RpaAssistantCapabilityResult{
				SchemaVersion:  1,
				RequestID:      "capability-1",
				Supported:      true,
				Protocol:       "responses",
				StructuredMode: "json_schema",
				Attempts:       []RpaAssistantCapabilityAttempt{{Protocol: "responses", Endpoint: "https://provider.example/v1/responses", StatusCode: 200, Supported: true}},
			},
		}
		decoded, err := DecodeRpaAssistantProviderOperationEvent(EncodeRpaAssistantProviderOperationEvent(original))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(decoded, original) {
			t.Fatalf("event round trip changed: %#v", decoded)
		}
	})
}

func allZero(value []byte) bool {
	for _, item := range value {
		if item != 0 {
			return false
		}
	}
	return true
}

func TestRpaAssistantProviderSecretRedactionCodec(t *testing.T) {
	secret := []byte("stored-key-secret-canary")
	reference := []byte("default-provider/v1/reference-canary")
	payload := EncodeRpaAssistantProviderSnapshot(RpaAssistantProviderSnapshot{
		Revision: 3,
		KeyState: "available",
		KeyMask:  "********",
	})
	if bytes.Contains(payload, secret) || bytes.Contains(payload, reference) {
		t.Fatal("provider snapshot serialized a key or credential reference")
	}
	decoded, err := DecodeRpaAssistantProviderSnapshot(payload)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.KeyMask != "********" || decoded.KeyState != "available" {
		t.Fatalf("redacted key state changed: %#v", decoded)
	}
}

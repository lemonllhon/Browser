package store

import (
	"context"
	"errors"
	"testing"

	"trace-browser/backend/internal/rpaassistant/provider"
)

func TestProviderSettingsRevision(t *testing.T) {
	ctx := context.Background()
	privateStore, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()

	initial, err := privateStore.LoadProviderSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if initial.Revision != 0 || initial.Protocol != provider.ProtocolAutomatic {
		t.Fatalf("initial settings = %#v", initial)
	}
	metadata := testProviderMetadata("model-a", "fingerprint-a")
	saved, err := privateStore.SaveMetadata(ctx, 0, metadata)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Revision != 1 || saved.Model != "model-a" || saved.Endpoints.MessagesURL != metadata.Endpoints.MessagesURL {
		t.Fatalf("saved settings = %#v", saved)
	}
	if _, err := privateStore.SaveMetadata(ctx, 0, metadata); !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("stale save error = %v", err)
	}
}

func TestCapabilityCachePersistence(t *testing.T) {
	ctx := context.Background()
	privateStore, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()

	metadata := testProviderMetadata("model-a", "fingerprint-a")
	if _, err := privateStore.SaveMetadata(ctx, 0, metadata); err != nil {
		t.Fatal(err)
	}
	capability := []byte(`{"schemaVersion":1,"supported":true}`)
	withCapability, err := privateStore.SaveCapability(ctx, 1, capability, metadata.CapabilityFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if string(withCapability.CapabilityJSON) != string(capability) {
		t.Fatal("capability cache was not stored")
	}

	metadata.ScreenshotPolicy = "never"
	policyOnly, err := privateStore.SaveMetadata(ctx, 2, metadata)
	if err != nil {
		t.Fatal(err)
	}
	if len(policyOnly.CapabilityJSON) == 0 {
		t.Fatal("policy-only save invalidated capability")
	}
	metadata.Model = "model-b"
	metadata.CapabilityFingerprint = "fingerprint-b"
	changed, err := privateStore.SaveMetadata(ctx, 3, metadata)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed.CapabilityJSON) != 0 || changed.CapabilityFingerprint != "" {
		t.Fatal("provider change preserved stale capability")
	}
}

func testProviderMetadata(model, fingerprint string) ProviderMetadata {
	return ProviderMetadata{
		ServiceURL: "https://example.com/v1",
		Protocol:   provider.ProtocolResponses,
		Model:      model,
		Endpoints: provider.EndpointSet{
			ModelsURL:          "https://example.com/v1/models",
			ResponsesURL:       "https://example.com/v1/responses",
			ChatCompletionsURL: "https://example.com/v1/chat/completions",
			MessagesURL:        "https://example.com/v1/messages",
		},
		ScreenshotPolicy:             "ask",
		ConversationRetentionEnabled: true,
		ConversationRetentionDays:    30,
		CapabilityFingerprint:        fingerprint,
	}
}

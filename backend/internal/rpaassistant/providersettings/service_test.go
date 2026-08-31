package providersettings

import (
	"context"
	"errors"
	"sync"
	"testing"

	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/store"
)

func TestProviderSettings(t *testing.T) {
	ctx := context.Background()
	privateStore, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	service, err := NewService(ctx, privateStore, newFakeSecretStore(), newFakeSecretStore(), &fakeProvider{})
	if err != nil {
		t.Fatal(err)
	}

	input := configuredMetadata(provider.ProtocolResponses, "model-a")
	input.ServiceURL += "?discard=true#fragment"
	snapshot, err := service.SaveMetadata(ctx, 0, input)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Revision != 1 || snapshot.ServiceURL != "https://example.com/v1" || snapshot.Model != "model-a" {
		t.Fatalf("snapshot = %#v", snapshot)
	}
	if _, err := service.SaveMetadata(ctx, 0, input); !errors.Is(err, store.ErrRevisionConflict) {
		t.Fatalf("stale save error = %v", err)
	}
}

func TestProviderSettingsAcceptsAlwaysScreenshotPolicy(t *testing.T) {
	input := configuredMetadata(provider.ProtocolResponses, "model-a")
	input.ScreenshotPolicy = ScreenshotPolicyAlways
	normalized, _, err := normalizeMetadata(input)
	if err != nil || normalized.ScreenshotPolicy != ScreenshotPolicyAlways {
		t.Fatalf("always policy normalization = %#v, %v", normalized.ScreenshotPolicy, err)
	}
}

func TestProviderSettingsConcurrentSaves(t *testing.T) {
	ctx := context.Background()
	privateStore, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	service, err := NewService(ctx, privateStore, newFakeSecretStore(), newFakeSecretStore(), &fakeProvider{})
	if err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	var wait sync.WaitGroup
	for _, model := range []string{"model-a", "model-b"} {
		wait.Add(1)
		go func(model string) {
			defer wait.Done()
			<-start
			_, err := service.SaveMetadata(ctx, 0, configuredMetadata(provider.ProtocolResponses, model))
			results <- err
		}(model)
	}
	close(start)
	wait.Wait()
	close(results)

	var successes, conflicts int
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, store.ErrRevisionConflict):
			conflicts++
		default:
			t.Fatal(err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("successes/conflicts = %d/%d", successes, conflicts)
	}
}

func TestCapabilityCache(t *testing.T) {
	ctx := context.Background()
	privateStore, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	service, err := NewService(ctx, privateStore, newFakeSecretStore(), newFakeSecretStore(), &fakeProvider{})
	if err != nil {
		t.Fatal(err)
	}

	snapshot, err := service.SaveMetadata(ctx, 0, configuredMetadata(provider.ProtocolAutomatic, "model-a"))
	if err != nil {
		t.Fatal(err)
	}
	capability := provider.CapabilityResult{
		SchemaVersion:  provider.EventSchemaVersion,
		OperationID:    "capability-1",
		Supported:      true,
		Protocol:       provider.ProtocolResponses,
		StructuredMode: provider.StructuredJSONSchema,
	}
	snapshot, err = service.SaveCapability(ctx, snapshot.Revision, capability)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Capability == nil || snapshot.Capability.Protocol != provider.ProtocolResponses {
		t.Fatal("capability cache was not exposed")
	}

	policyOnly := configuredMetadata(provider.ProtocolAutomatic, "model-a")
	policyOnly.ScreenshotPolicy = ScreenshotPolicyNever
	snapshot, err = service.SaveMetadata(ctx, snapshot.Revision, policyOnly)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Capability == nil {
		t.Fatal("policy-only change invalidated capability")
	}
	changed := configuredMetadata(provider.ProtocolAutomatic, "model-b")
	snapshot, err = service.SaveMetadata(ctx, snapshot.Revision, changed)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Capability != nil {
		t.Fatal("model change preserved stale capability")
	}
}

package providersettings

import (
	"context"
	"errors"
	"testing"

	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/store"
)

func TestInferenceServiceCredentialLease(t *testing.T) {
	ctx := context.Background()
	privateStore, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	persistent := newFakeSecretStore()
	adapter := &fakeProvider{}
	service, err := NewService(ctx, privateStore, persistent, newFakeSecretStore(), adapter)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := service.SaveMetadata(ctx, 0, configuredMetadata(provider.ProtocolResponses, "model-a"))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err = service.ReplaceKey(ctx, snapshot.Revision, []byte("lease-secret-canary"), KeyModePersistent)
	if err != nil {
		t.Fatal(err)
	}

	result, err := service.Invoke(ctx, InferenceRequest{
		OperationID:    "invoke-1",
		StructuredMode: provider.StructuredText,
		Messages:       []provider.Message{{Role: provider.RoleUser, Content: "hello"}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "ok" || adapter.invokeKeyDuringCall != "lease-secret-canary" {
		t.Fatalf("invoke result/key = %#v/%q", result, adapter.invokeKeyDuringCall)
	}
	if adapter.invokeRequest.Endpoint != snapshot.Endpoints.ResponsesURL || adapter.invokeRequest.Model != snapshot.Model {
		t.Fatal("provider call did not use settings snapshot")
	}
	assertZeroed(t, adapter.invokeRequest.APIKey)

	capability, err := service.TestCapability(ctx, InferenceCapabilityRequest{
		ExpectedRevision: snapshot.Revision,
		OperationID:      "capability-1",
		StructuredMode:   provider.StructuredJSONSchema,
		Messages:         []provider.Message{{Role: provider.RoleUser, Content: "test"}},
		JSONSchema: &provider.JSONSchemaDefinition{
			Name:   "result",
			Schema: []byte(`{"type":"object"}`),
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !capability.Supported || adapter.capabilityKeyDuringCall != "lease-secret-canary" {
		t.Fatal("capability call did not receive leased credential")
	}
	if adapter.capabilityRequest.Protocol != provider.ProtocolResponses {
		t.Fatalf("capability protocol = %q", adapter.capabilityRequest.Protocol)
	}
	assertZeroed(t, adapter.capabilityRequest.APIKey)

	discovery, err := service.Discover(ctx, DiscoveryInput{ServiceURL: "https://example.com/v1"})
	if err != nil {
		t.Fatal(err)
	}
	if discovery.SelectedModel != snapshot.Model || adapter.discoveryKeyDuringCall != "lease-secret-canary" {
		t.Fatal("discovery call did not receive settings-owned model and credential lease")
	}
	assertZeroed(t, adapter.discoveryRequest.APIKey)
}

func TestInferenceImagePolicy(t *testing.T) {
	for _, test := range []struct {
		policy  ScreenshotPolicy
		wantErr error
	}{
		{policy: ScreenshotPolicyAsk},
		{policy: ScreenshotPolicyAlways},
		{policy: ScreenshotPolicyNever, wantErr: ErrScreenshotDisabled},
	} {
		t.Run(string(test.policy), func(t *testing.T) {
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
			metadata := configuredMetadata(provider.ProtocolResponses, "model-a")
			metadata.ScreenshotPolicy = test.policy
			snapshot, err := service.SaveMetadata(ctx, 0, metadata)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = service.ReplaceKey(ctx, snapshot.Revision, []byte("image-policy-secret"), KeyModePersistent); err != nil {
				t.Fatal(err)
			}
			_, err = service.Invoke(ctx, InferenceRequest{
				OperationID:    "image-policy",
				StructuredMode: provider.StructuredText,
				Messages:       []provider.Message{{Role: provider.RoleUser, Content: "inspect"}},
				Images:         []provider.ImageAttachment{{MIME: "image/png", Bytes: []byte("png")}},
			}, nil)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("policy %q error = %v, want %v", test.policy, err, test.wantErr)
			}
		})
	}
}

func TestCapabilityRevisionConflictPrecedesCredentialLease(t *testing.T) {
	ctx := context.Background()
	privateStore, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	persistent := newFakeSecretStore()
	adapter := &fakeProvider{}
	service, err := NewService(ctx, privateStore, persistent, newFakeSecretStore(), adapter)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := service.SaveMetadata(ctx, 0, configuredMetadata(provider.ProtocolAutomatic, "model-a"))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err = service.ReplaceKey(ctx, snapshot.Revision, []byte("stale-revision-secret-canary"), KeyModePersistent)
	if err != nil {
		t.Fatal(err)
	}
	getCalls := persistent.getCalls
	_, err = service.TestCapability(ctx, InferenceCapabilityRequest{
		ExpectedRevision: snapshot.Revision - 1,
		OperationID:      "stale-capability",
		StructuredMode:   provider.StructuredText,
		Messages:         []provider.Message{{Role: provider.RoleUser, Content: "test"}},
	}, nil)
	if !errors.Is(err, store.ErrRevisionConflict) {
		t.Fatalf("stale capability error = %v", err)
	}
	if persistent.getCalls != getCalls || adapter.capabilityCalls != 0 {
		t.Fatalf("stale capability leased credential or called provider: gets=%d/%d calls=%d", persistent.getCalls, getCalls, adapter.capabilityCalls)
	}
}

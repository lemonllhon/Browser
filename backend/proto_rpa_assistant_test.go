package backend

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/providersettings"
	"trace-browser/backend/internal/transport/protoipc"
)

type fakeRpaAssistantSettingsService struct {
	snapshot      providersettings.ProviderSnapshot
	snapshotErr   error
	replacedKey   []byte
	replacedInput []byte
	purgeErr      error
	capability    provider.CapabilityResult
	capabilityErr error
	discovery     provider.DiscoveryResult
	discoveryErr  error
	onPurge       func()
}

func (s *fakeRpaAssistantSettingsService) Snapshot(context.Context) (providersettings.ProviderSnapshot, error) {
	return s.snapshot, s.snapshotErr
}

func (s *fakeRpaAssistantSettingsService) SaveMetadata(_ context.Context, _ int64, _ providersettings.MetadataInput) (providersettings.ProviderSnapshot, error) {
	return s.snapshot, nil
}

func (s *fakeRpaAssistantSettingsService) ReplaceKey(_ context.Context, _ int64, key []byte, _ providersettings.KeyMode) (providersettings.ProviderSnapshot, error) {
	s.replacedInput = key
	s.replacedKey = append([]byte(nil), key...)
	return s.snapshot, nil
}

func (s *fakeRpaAssistantSettingsService) DeleteKey(context.Context, int64) (providersettings.ProviderSnapshot, error) {
	return s.snapshot, nil
}

func (s *fakeRpaAssistantSettingsService) Discover(context.Context, providersettings.DiscoveryInput) (provider.DiscoveryResult, error) {
	return s.discovery, s.discoveryErr
}

func (s *fakeRpaAssistantSettingsService) TestCapability(_ context.Context, _ providersettings.InferenceCapabilityRequest, emit func(provider.Event) error) (provider.CapabilityResult, error) {
	if emit != nil {
		_ = emit(provider.Event{SchemaVersion: 1, OperationID: s.capability.OperationID, Sequence: 1, Type: provider.EventStarted})
		_ = emit(provider.Event{SchemaVersion: 1, OperationID: s.capability.OperationID, Sequence: 2, Type: provider.EventCompleted})
	}
	return s.capability, s.capabilityErr
}

func (s *fakeRpaAssistantSettingsService) SaveCapability(context.Context, int64, provider.CapabilityResult) (providersettings.ProviderSnapshot, error) {
	return s.snapshot, nil
}

func (s *fakeRpaAssistantSettingsService) PurgeAll(context.Context) error {
	if s.onPurge != nil {
		s.onPurge()
	}
	return s.purgeErr
}

func TestRpaAssistantProviderHandlers(t *testing.T) {
	service := &fakeRpaAssistantSettingsService{snapshot: providersettings.ProviderSnapshot{Revision: 4, KeyState: "available", KeyMask: "********"}}
	runtime := &rpaAssistantRuntime{settings: service, private: &fakeRpaAssistantPrivateStore{path: t.TempDir()}, operations: newRpaAssistantOperationRegistry()}
	runtime.maintenance = &rpaAssistantMaintenanceCoordinator{runtime: runtime}
	runtime.operations.resume()
	app := NewApp(t.TempDir())
	app.rpaAssistant = runtime

	t.Run("sanitized errors", func(t *testing.T) {
		service.snapshotErr = errors.New("raw-provider-secret-canary")
		_, rpcErr := app.handleProtoRpaAssistantProviderSettingsGet(context.Background(), protoipc.Envelope{RequestID: "settings-error"})
		service.snapshotErr = nil
		if rpcErr == nil || rpcErr.Code != "provider_settings_failed" || rpcErr.Details != "" {
			t.Fatalf("unexpected RPC error: %#v", rpcErr)
		}
		if bytes.Contains([]byte(rpcErr.Message), []byte("raw-provider-secret-canary")) {
			t.Fatal("raw backend error reached RPC response")
		}
	})

	t.Run("key response redaction", func(t *testing.T) {
		key := []byte("handler-key-secret-canary")
		requestPayload := protoipc.EncodeRpaAssistantProviderKeyReplaceRequest(protoipc.RpaAssistantProviderKeyReplaceRequest{
			ExpectedRevision: 3,
			Key:              key,
			Mode:             "persistent",
		})
		payload, rpcErr := app.handleProtoRpaAssistantProviderKeyReplace(context.Background(), protoipc.Envelope{
			RequestID: "key-replace",
			Payload:   requestPayload,
		})
		if rpcErr != nil {
			t.Fatal(rpcErr)
		}
		if !bytes.Equal(service.replacedKey, key) {
			t.Fatal("handler did not pass replacement key to settings service")
		}
		if bytes.Contains(payload, key) || bytes.Contains(payload, []byte("default-provider/v1/")) {
			t.Fatal("handler response exposed key or credential reference")
		}
		if bytes.Contains(requestPayload, key) {
			t.Fatal("handler retained plaintext in envelope payload")
		}
		for _, item := range service.replacedInput {
			if item != 0 {
				t.Fatal("handler retained plaintext in decoded request")
			}
		}
	})

	t.Run("dispatcher clears owned envelope copy", func(t *testing.T) {
		key := []byte("dispatcher-key-secret-canary")
		dispatcher := protoipc.NewDispatcher()
		registerProtoRpaAssistantHandlers(app, dispatcher)
		envelope := protoipc.EncodeEnvelope(protoipc.Envelope{
			RequestID:     "key-dispatch",
			Method:        protoipc.MethodRpaAssistantProviderKeyReplace,
			Payload:       protoipc.EncodeRpaAssistantProviderKeyReplaceRequest(protoipc.RpaAssistantProviderKeyReplaceRequest{ExpectedRevision: 4, Key: key, Mode: "persistent"}),
			SchemaVersion: protoipc.SchemaVersion,
		})
		_ = dispatcher.Dispatch(context.Background(), envelope)
		if bytes.Contains(envelope, key) {
			t.Fatal("dispatcher retained plaintext in encoded envelope")
		}
	})
}

func TestRpaAssistantProviderLateEvents(t *testing.T) {
	var events []protoipc.RpaAssistantProviderOperationEvent
	stream := newRpaAssistantCapabilityStream("capability-late", func(event protoipc.RpaAssistantProviderOperationEvent) {
		events = append(events, event)
	})
	if err := stream.accept(provider.Event{SchemaVersion: 1, OperationID: "capability-late", Sequence: 1, Type: provider.EventStarted}); err != nil {
		t.Fatal(err)
	}
	if err := stream.accept(provider.Event{SchemaVersion: 1, OperationID: "capability-late", Sequence: 3, Type: provider.EventCompleted}); err != nil {
		t.Fatal(err)
	}
	_ = stream.accept(provider.Event{SchemaVersion: 1, OperationID: "capability-late", Sequence: 2, Type: provider.EventTextDelta})
	stream.finish(provider.CapabilityResult{SchemaVersion: 1, OperationID: "capability-late", Supported: true, Protocol: provider.ProtocolResponses, StructuredMode: provider.StructuredJSONSchema}, nil)
	_ = stream.accept(provider.Event{SchemaVersion: 1, OperationID: "capability-late", Sequence: 4, Type: provider.EventTextDelta})
	if len(events) != 2 || events[0].Sequence != 1 || events[1].Sequence != 3 || events[1].EventType != "completed" {
		t.Fatalf("late/out-of-order event filtering failed: %#v", events)
	}
}

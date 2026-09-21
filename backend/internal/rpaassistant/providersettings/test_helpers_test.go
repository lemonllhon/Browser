package providersettings

import (
	"context"
	"errors"
	"sync"

	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/secretstore"
)

type fakeSecretStore struct {
	mu         sync.Mutex
	values     map[secretstore.Reference][]byte
	setErr     error
	getErr     error
	deleteErrs int
	getCalls   int
	onSet      func(secretstore.Reference)
}

func newFakeSecretStore() *fakeSecretStore {
	return &fakeSecretStore{values: make(map[secretstore.Reference][]byte)}
}

func (s *fakeSecretStore) Get(reference secretstore.Reference) (secretstore.Secret, secretstore.State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getCalls++
	if s.getErr != nil {
		return nil, secretstore.StateUnavailable, s.getErr
	}
	value, ok := s.values[reference]
	if !ok {
		return nil, secretstore.StateKeyMissingAfterRestart, errors.New("credential missing")
	}
	return append(secretstore.Secret(nil), value...), secretstore.StateAvailable, nil
}

func (s *fakeSecretStore) Set(reference secretstore.Reference, value []byte) (secretstore.State, error) {
	s.mu.Lock()
	if s.setErr != nil {
		err := s.setErr
		s.mu.Unlock()
		return secretstore.StateUnavailable, err
	}
	s.values[reference] = append([]byte(nil), value...)
	hook := s.onSet
	s.mu.Unlock()
	if hook != nil {
		hook(reference)
	}
	return secretstore.StateAvailable, nil
}

func (s *fakeSecretStore) Delete(reference secretstore.Reference) (secretstore.State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deleteErrs > 0 {
		s.deleteErrs--
		return secretstore.StateLocked, errors.New("credential store locked")
	}
	value, ok := s.values[reference]
	if !ok {
		return secretstore.StateKeyMissingAfterRestart, errors.New("credential missing")
	}
	zeroBytes(value)
	delete(s.values, reference)
	return secretstore.StateUnconfigured, nil
}

func (s *fakeSecretStore) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for reference, value := range s.values {
		zeroBytes(value)
		delete(s.values, reference)
	}
}

func (s *fakeSecretStore) Shutdown() {
	s.Clear()
}

func (s *fakeSecretStore) valueCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.values)
}

func (s *fakeSecretStore) removeAll() {
	s.Clear()
}

type fakeProvider struct {
	mu                      sync.Mutex
	invokeRequest           provider.Request
	invokeKeyDuringCall     string
	capabilityRequest       provider.CapabilityRequest
	capabilityKeyDuringCall string
	capabilityCalls         int
	discoveryRequest        provider.DiscoveryRequest
	discoveryKeyDuringCall  string
}

func (p *fakeProvider) Invoke(_ context.Context, req provider.Request, _ func(provider.Event) error) (provider.Result, error) {
	p.mu.Lock()
	p.invokeRequest = req
	p.invokeKeyDuringCall = string(req.APIKey)
	p.mu.Unlock()
	return provider.Result{
		SchemaVersion:  provider.EventSchemaVersion,
		OperationID:    req.OperationID,
		Protocol:       req.Protocol,
		StructuredMode: req.StructuredMode,
		Text:           "ok",
		FinishReason:   "completed",
	}, nil
}

func (p *fakeProvider) TestCapability(_ context.Context, req provider.CapabilityRequest, _ func(provider.Event) error) (provider.CapabilityResult, error) {
	p.mu.Lock()
	p.capabilityRequest = req
	p.capabilityKeyDuringCall = string(req.APIKey)
	p.capabilityCalls++
	p.mu.Unlock()
	protocol := req.Protocol
	if protocol == provider.ProtocolAutomatic {
		protocol = provider.ProtocolResponses
	}
	return provider.CapabilityResult{
		SchemaVersion:  provider.EventSchemaVersion,
		OperationID:    req.OperationID,
		Supported:      true,
		Protocol:       protocol,
		StructuredMode: req.StructuredMode,
	}, nil
}

func (p *fakeProvider) Discover(_ context.Context, req provider.DiscoveryRequest) (provider.DiscoveryResult, error) {
	p.mu.Lock()
	p.discoveryRequest = req
	p.discoveryKeyDuringCall = string(req.APIKey)
	p.mu.Unlock()
	return provider.DiscoveryResult{ServiceURL: req.ServiceURL, SelectedModel: req.CurrentModel}, nil
}

func configuredMetadata(protocol provider.Protocol, model string) MetadataInput {
	return MetadataInput{
		ServiceURL: "https://example.com/v1",
		Protocol:   protocol,
		Model:      model,
		Endpoints: provider.EndpointSet{
			ModelsURL:          "https://example.com/v1/models",
			ResponsesURL:       "https://example.com/v1/responses",
			ChatCompletionsURL: "https://example.com/v1/chat/completions",
			MessagesURL:        "https://example.com/v1/messages",
		},
		ScreenshotPolicy:             ScreenshotPolicyAsk,
		ConversationRetentionEnabled: true,
		ConversationRetentionDays:    30,
	}
}

package providersettings

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/secretstore"
	"trace-browser/backend/internal/rpaassistant/store"
)

const maxModelIDLength = 512

type Service struct {
	private    *store.Store
	persistent secretstore.SecretStore
	memoryOnly secretstore.SecretStore
	provider   provider.Provider
	mutationMu sync.Mutex
}

func NewService(
	ctx context.Context,
	private *store.Store,
	persistent secretstore.SecretStore,
	memoryOnly secretstore.SecretStore,
	adapter provider.Provider,
) (*Service, error) {
	if private == nil || persistent == nil || memoryOnly == nil || adapter == nil {
		return nil, errors.New("rpa assistant provider settings dependencies are required")
	}
	service := &Service{
		private:    private,
		persistent: persistent,
		memoryOnly: memoryOnly,
		provider:   adapter,
	}
	if err := service.Reconcile(ctx); err != nil {
		return nil, err
	}
	return service, nil
}

func (s *Service) Snapshot(ctx context.Context) (ProviderSnapshot, error) {
	settings, err := s.private.LoadProviderSettings(ctx)
	if err != nil {
		return ProviderSnapshot{}, err
	}
	return s.snapshotFromSettings(ctx, settings)
}

func (s *Service) SaveMetadata(ctx context.Context, expectedRevision int64, input MetadataInput) (ProviderSnapshot, error) {
	normalized, fingerprint, err := normalizeMetadata(input)
	if err != nil {
		return ProviderSnapshot{}, err
	}

	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	current, err := s.private.LoadProviderSettings(ctx)
	if err != nil {
		return ProviderSnapshot{}, err
	}
	if current.Revision != expectedRevision {
		return ProviderSnapshot{}, store.ErrRevisionConflict
	}
	metadata := store.ProviderMetadata{
		ServiceURL: normalized.ServiceURL, Protocol: normalized.Protocol, Model: normalized.Model, Endpoints: normalized.Endpoints,
		ScreenshotPolicy: string(normalized.ScreenshotPolicy), ConversationRetentionEnabled: normalized.ConversationRetentionEnabled,
		ConversationRetentionDays: normalized.ConversationRetentionDays, CapabilityFingerprint: fingerprint,
	}
	var settings store.ProviderSettings
	if current.ConversationRetentionEnabled && !normalized.ConversationRetentionEnabled {
		if !normalized.RetentionDisableConfirmed {
			return ProviderSnapshot{}, ErrRetentionConfirmation
		}
		settings, err = store.NewSessionStore(s.private).DisableRetentionAndSaveMetadata(ctx, expectedRevision, metadata)
	} else {
		settings, err = s.private.SaveMetadata(ctx, expectedRevision, metadata)
	}
	if err != nil {
		return ProviderSnapshot{}, err
	}
	return s.snapshotFromSettings(ctx, settings)
}

func (s *Service) SaveCapability(ctx context.Context, expectedRevision int64, result provider.CapabilityResult) (ProviderSnapshot, error) {
	if err := validateCapability(result); err != nil {
		return ProviderSnapshot{}, err
	}
	payload, err := json.Marshal(result)
	if err != nil {
		return ProviderSnapshot{}, fmt.Errorf("encode rpa assistant capability result: %w", err)
	}

	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	current, err := s.private.LoadProviderSettings(ctx)
	if err != nil {
		return ProviderSnapshot{}, err
	}
	if current.Revision != expectedRevision {
		return ProviderSnapshot{}, store.ErrRevisionConflict
	}
	if current.ServiceURL == "" || current.Model == "" {
		return ProviderSnapshot{}, ErrProviderUnconfigured
	}
	if result.Supported {
		if current.Protocol != provider.ProtocolAutomatic && result.Protocol != current.Protocol {
			return ProviderSnapshot{}, ErrCapabilityUnavailable
		}
		if result.Protocol == provider.ProtocolResponses && current.Endpoints.ResponsesURL == "" {
			return ProviderSnapshot{}, ErrCapabilityUnavailable
		}
		if result.Protocol == provider.ProtocolChatCompletions && current.Endpoints.ChatCompletionsURL == "" {
			return ProviderSnapshot{}, ErrCapabilityUnavailable
		}
		if result.Protocol == provider.ProtocolAnthropicMessages && current.Endpoints.MessagesURL == "" {
			return ProviderSnapshot{}, ErrCapabilityUnavailable
		}
	}
	fingerprint, err := settingsFingerprint(current)
	if err != nil {
		return ProviderSnapshot{}, err
	}
	settings, err := s.private.SaveCapability(ctx, expectedRevision, payload, fingerprint)
	if err != nil {
		return ProviderSnapshot{}, err
	}
	return s.snapshotFromSettings(ctx, settings)
}

func (s *Service) snapshotFromSettings(ctx context.Context, settings store.ProviderSettings) (ProviderSnapshot, error) {
	snapshot := ProviderSnapshot{
		Revision:                     settings.Revision,
		ServiceURL:                   settings.ServiceURL,
		Protocol:                     settings.Protocol,
		Model:                        settings.Model,
		Endpoints:                    settings.Endpoints,
		ScreenshotPolicy:             ScreenshotPolicy(settings.ScreenshotPolicy),
		ConversationRetentionEnabled: settings.ConversationRetentionEnabled,
		ConversationRetentionDays:    settings.ConversationRetentionDays,
		KeyState:                     settings.KeyState,
	}
	if settings.CredentialReference != "" {
		snapshot.KeyMask = keyMask
	}
	if len(settings.CapabilityJSON) != 0 {
		fingerprint, err := settingsFingerprint(settings)
		if err != nil {
			return ProviderSnapshot{}, err
		}
		if settings.CapabilityFingerprint == fingerprint {
			var capability provider.CapabilityResult
			if err := json.Unmarshal(settings.CapabilityJSON, &capability); err != nil {
				return ProviderSnapshot{}, errors.New("rpa assistant capability cache is malformed")
			}
			snapshot.Capability = &capability
		}
	}
	pending, err := s.private.PendingSecretOperationCount(ctx)
	if err != nil {
		return ProviderSnapshot{}, err
	}
	snapshot.KeyCleanupPending = pending != 0
	return snapshot, nil
}

func normalizeMetadata(input MetadataInput) (MetadataInput, string, error) {
	input.ServiceURL = strings.TrimSpace(input.ServiceURL)
	input.Model = strings.TrimSpace(input.Model)
	if input.Protocol == "" {
		input.Protocol = provider.ProtocolAutomatic
	}
	if input.ScreenshotPolicy == "" {
		input.ScreenshotPolicy = ScreenshotPolicyAsk
	}
	if !validProtocol(input.Protocol) || !validScreenshotPolicy(input.ScreenshotPolicy) || len(input.Model) > maxModelIDLength {
		return MetadataInput{}, "", ErrInvalidMetadata
	}
	if input.ConversationRetentionEnabled {
		if input.ConversationRetentionDays < 1 || input.ConversationRetentionDays > 3650 {
			return MetadataInput{}, "", ErrInvalidMetadata
		}
	} else {
		input.ConversationRetentionDays = 0
	}

	if input.ServiceURL == "" {
		if input.Model != "" || input.Endpoints != (provider.EndpointSet{}) {
			return MetadataInput{}, "", ErrInvalidMetadata
		}
	} else {
		normalized, err := provider.NormalizeURL(input.ServiceURL)
		if err != nil {
			return MetadataInput{}, "", err
		}
		input.ServiceURL = normalized.ServiceURL
		endpoints, err := normalizeEndpoints(input.ServiceURL, input.Endpoints)
		if err != nil {
			return MetadataInput{}, "", err
		}
		input.Endpoints = endpoints
	}

	fingerprint, err := metadataFingerprint(input)
	if err != nil {
		return MetadataInput{}, "", err
	}
	return input, fingerprint, nil
}

func normalizeEndpoints(serviceURL string, endpoints provider.EndpointSet) (provider.EndpointSet, error) {
	values := []*string{&endpoints.ModelsURL, &endpoints.ResponsesURL, &endpoints.ChatCompletionsURL, &endpoints.MessagesURL}
	for _, value := range values {
		if strings.TrimSpace(*value) == "" {
			*value = ""
			continue
		}
		normalized, err := provider.NormalizeURL(*value)
		if err != nil {
			return provider.EndpointSet{}, err
		}
		sameOrigin, err := provider.ExactOrigin(serviceURL, normalized.ServiceURL)
		if err != nil || !sameOrigin {
			return provider.EndpointSet{}, ErrInvalidMetadata
		}
		*value = normalized.ServiceURL
	}
	return endpoints, nil
}

func validProtocol(protocol provider.Protocol) bool {
	switch protocol {
	case provider.ProtocolAutomatic, provider.ProtocolResponses, provider.ProtocolChatCompletions, provider.ProtocolAnthropicMessages:
		return true
	default:
		return false
	}
}

func validScreenshotPolicy(policy ScreenshotPolicy) bool {
	return policy == ScreenshotPolicyAsk || policy == ScreenshotPolicyAlways || policy == ScreenshotPolicyNever
}

func metadataFingerprint(input MetadataInput) (string, error) {
	value := struct {
		ServiceURL string               `json:"serviceUrl"`
		Protocol   provider.Protocol    `json:"protocol"`
		Model      string               `json:"model"`
		Endpoints  provider.EndpointSet `json:"endpoints"`
	}{
		ServiceURL: input.ServiceURL,
		Protocol:   input.Protocol,
		Model:      input.Model,
		Endpoints:  input.Endpoints,
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("encode rpa assistant settings fingerprint: %w", err)
	}
	hash := sha256.Sum256(payload)
	return hex.EncodeToString(hash[:]), nil
}

func settingsFingerprint(settings store.ProviderSettings) (string, error) {
	return metadataFingerprint(MetadataInput{
		ServiceURL: settings.ServiceURL,
		Protocol:   settings.Protocol,
		Model:      settings.Model,
		Endpoints:  settings.Endpoints,
	})
}

func validateCapability(result provider.CapabilityResult) error {
	if result.SchemaVersion != provider.EventSchemaVersion || result.OperationID == "" || result.StructuredMode == "" {
		return ErrCapabilityUnavailable
	}
	if result.Supported && result.Protocol != provider.ProtocolResponses && result.Protocol != provider.ProtocolChatCompletions && result.Protocol != provider.ProtocolAnthropicMessages {
		return ErrCapabilityUnavailable
	}
	return nil
}

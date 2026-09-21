package providersettings

import (
	"context"
	"encoding/json"
	"errors"

	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/store"
)

var _ InferenceService = (*Service)(nil)

type providerDiscoverer interface {
	Discover(context.Context, provider.DiscoveryRequest) (provider.DiscoveryResult, error)
}

type credentialLease struct {
	key []byte
}

func (l *credentialLease) release() {
	if l == nil {
		return
	}
	zeroBytes(l.key)
	l.key = nil
}

func (s *Service) Invoke(ctx context.Context, req InferenceRequest, emit func(provider.Event) error) (provider.Result, error) {
	settings, lease, err := s.inferenceSettings(ctx, nil)
	if err != nil {
		return provider.Result{}, err
	}
	defer lease.release()
	if len(req.Images) > 0 && settings.ScreenshotPolicy == string(ScreenshotPolicyNever) {
		return provider.Result{}, ErrScreenshotDisabled
	}

	protocol, endpoint, err := invocationTarget(settings)
	if err != nil {
		return provider.Result{}, err
	}
	images := cloneImages(req.Images)
	defer zeroImages(images)
	return s.provider.Invoke(ctx, provider.Request{
		OperationID:     req.OperationID,
		Endpoint:        endpoint,
		Protocol:        protocol,
		Model:           settings.Model,
		StructuredMode:  req.StructuredMode,
		Instructions:    req.Instructions,
		Messages:        req.Messages,
		Images:          images,
		JSONSchema:      req.JSONSchema,
		Tool:            req.Tool,
		MaxOutputTokens: req.MaxOutputTokens,
		Timeout:         req.Timeout,
		APIKey:          lease.key,
	}, emit)
}

func cloneImages(images []provider.ImageAttachment) []provider.ImageAttachment {
	cloned := make([]provider.ImageAttachment, len(images))
	for index, image := range images {
		cloned[index] = provider.ImageAttachment{MIME: image.MIME, Bytes: append([]byte(nil), image.Bytes...)}
	}
	return cloned
}

func zeroImages(images []provider.ImageAttachment) {
	for index := range images {
		zeroBytes(images[index].Bytes)
		images[index].Bytes = nil
	}
}

func (s *Service) TestCapability(ctx context.Context, req InferenceCapabilityRequest, emit func(provider.Event) error) (provider.CapabilityResult, error) {
	settings, lease, err := s.inferenceSettings(ctx, &req.ExpectedRevision)
	if err != nil {
		return provider.CapabilityResult{}, err
	}
	defer lease.release()
	if settings.ServiceURL == "" || settings.Model == "" {
		return provider.CapabilityResult{}, ErrProviderUnconfigured
	}
	return s.provider.TestCapability(ctx, provider.CapabilityRequest{
		OperationID:     req.OperationID,
		Protocol:        settings.Protocol,
		Endpoints:       settings.Endpoints,
		Model:           settings.Model,
		StructuredMode:  req.StructuredMode,
		Instructions:    req.Instructions,
		Messages:        req.Messages,
		JSONSchema:      req.JSONSchema,
		Tool:            req.Tool,
		MaxOutputTokens: req.MaxOutputTokens,
		Timeout:         req.Timeout,
		APIKey:          lease.key,
	}, emit)
}

func (s *Service) Discover(ctx context.Context, input DiscoveryInput) (provider.DiscoveryResult, error) {
	discoverer, ok := s.provider.(providerDiscoverer)
	if !ok {
		return provider.DiscoveryResult{}, errors.New("rpa assistant provider discovery is unavailable")
	}
	settings, err := s.private.LoadProviderSettings(ctx)
	if err != nil {
		return provider.DiscoveryResult{}, err
	}
	request := provider.DiscoveryRequest{
		ServiceURL:        input.ServiceURL,
		CurrentModel:      input.CurrentModel,
		ManualModel:       input.ManualModel,
		EndpointOverrides: input.EndpointOverrides,
	}
	if request.CurrentModel == "" {
		request.CurrentModel = settings.Model
	}
	if settings.CredentialReference == "" {
		return discoverer.Discover(ctx, request)
	}
	secrets, err := s.secretStore(KeyMode(settings.KeyMode))
	if err != nil {
		return provider.DiscoveryResult{}, err
	}
	secret, _, err := secrets.Get(settings.CredentialReference)
	if err != nil {
		zeroBytes(secret)
		return provider.DiscoveryResult{}, err
	}
	request.APIKey = secret
	defer zeroBytes(request.APIKey)
	return discoverer.Discover(ctx, request)
}

func (s *Service) inferenceSettings(ctx context.Context, expectedRevision *int64) (store.ProviderSettings, *credentialLease, error) {
	settings, err := s.private.LoadProviderSettings(ctx)
	if err != nil {
		return store.ProviderSettings{}, nil, err
	}
	if expectedRevision != nil && settings.Revision != *expectedRevision {
		return store.ProviderSettings{}, nil, store.ErrRevisionConflict
	}
	if settings.ServiceURL == "" || settings.Model == "" {
		return store.ProviderSettings{}, nil, ErrProviderUnconfigured
	}
	if settings.CredentialReference == "" {
		return store.ProviderSettings{}, nil, ErrCredentialUnavailable
	}
	secrets, err := s.secretStore(KeyMode(settings.KeyMode))
	if err != nil {
		return store.ProviderSettings{}, nil, err
	}
	secret, _, err := secrets.Get(settings.CredentialReference)
	if err != nil {
		zeroBytes(secret)
		return store.ProviderSettings{}, nil, err
	}
	if len(secret) == 0 {
		zeroBytes(secret)
		return store.ProviderSettings{}, nil, ErrCredentialUnavailable
	}
	return settings, &credentialLease{key: secret}, nil
}

func invocationTarget(settings store.ProviderSettings) (provider.Protocol, string, error) {
	protocol := settings.Protocol
	if protocol == provider.ProtocolAutomatic {
		if len(settings.CapabilityJSON) == 0 {
			return "", "", ErrCapabilityUnavailable
		}
		fingerprint, err := settingsFingerprint(settings)
		if err != nil || settings.CapabilityFingerprint != fingerprint {
			return "", "", ErrCapabilityUnavailable
		}
		var capability provider.CapabilityResult
		if err := json.Unmarshal(settings.CapabilityJSON, &capability); err != nil || !capability.Supported {
			return "", "", ErrCapabilityUnavailable
		}
		protocol = capability.Protocol
	}

	var endpoint string
	switch protocol {
	case provider.ProtocolResponses:
		endpoint = settings.Endpoints.ResponsesURL
	case provider.ProtocolChatCompletions:
		endpoint = settings.Endpoints.ChatCompletionsURL
	case provider.ProtocolAnthropicMessages:
		endpoint = settings.Endpoints.MessagesURL
	default:
		return "", "", ErrCapabilityUnavailable
	}
	if endpoint == "" {
		return "", "", ErrProviderUnconfigured
	}
	return protocol, endpoint, nil
}

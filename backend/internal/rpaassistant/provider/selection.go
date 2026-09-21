package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

const (
	defaultMaxOutputTokens  = 4096
	maxProviderRequestBytes = 12 << 20
	maxProviderMessages     = 256
	maxProviderImages       = 4
	maxProviderImageBytes   = 2 << 20
	maxProviderImagesBytes  = 8 << 20
)

type Adapter struct {
	http *HTTPClient
}

func NewProvider(config HTTPConfig) Provider {
	return NewAdapter(config)
}

func NewAdapter(config HTTPConfig) *Adapter {
	return &Adapter{http: NewHTTPClient(config)}
}

func (a *Adapter) Discover(ctx context.Context, req DiscoveryRequest) (DiscoveryResult, error) {
	return (&Discoverer{http: a.http}).Discover(ctx, req)
}

func (a *Adapter) Invoke(ctx context.Context, req Request, emit func(Event) error) (Result, error) {
	prepared, err := prepareRequest(req)
	if err != nil {
		return Result{}, err
	}
	emitter := newOperationEmitter(prepared.OperationID, emit)
	if err := emitter.started(prepared.Model, prepared.Protocol); err != nil {
		return Result{}, err
	}
	result, err := a.invokeProtocol(ctx, prepared, emitter)
	if err != nil {
		if terminalErr := emitter.terminalError(err); terminalErr != nil {
			return Result{}, terminalErr
		}
		return Result{}, err
	}
	if result.Usage != nil {
		if err := emitter.usage(*result.Usage); err != nil {
			return Result{}, err
		}
	}
	if err := emitter.completed(result.FinishReason, result.StructuredMode, result.Protocol); err != nil {
		return Result{}, err
	}
	return result, nil
}

func (a *Adapter) TestCapability(ctx context.Context, req CapabilityRequest, emit func(Event) error) (CapabilityResult, error) {
	result := CapabilityResult{
		SchemaVersion:  EventSchemaVersion,
		OperationID:    req.OperationID,
		StructuredMode: req.StructuredMode,
	}
	targets, err := capabilityTargets(req)
	if err != nil {
		return result, err
	}
	emitter := newOperationEmitter(req.OperationID, emit)
	if err := emitter.started(req.Model, req.Protocol); err != nil {
		return result, err
	}
	var invokeErr error
	for index, target := range targets {
		prepared, prepareErr := prepareRequest(capabilityProviderRequest(req, target.protocol, target.endpoint))
		if prepareErr != nil {
			return failCapability(result, prepareErr, emitter)
		}
		providerResult, attemptErr := a.invokeProtocol(ctx, prepared, emitter)
		result.Attempts = append(result.Attempts, capabilityAttempt(prepared, attemptErr))
		if attemptErr == nil {
			return completeCapability(result, providerResult, emitter)
		}
		invokeErr = attemptErr
		if req.Protocol != ProtocolAutomatic || index == len(targets)-1 || !isCapabilityFallbackError(attemptErr) {
			return failCapability(result, attemptErr, emitter)
		}
	}
	return failCapability(result, invokeErr, emitter)
}

type capabilityTarget struct {
	protocol Protocol
	endpoint string
}

func capabilityTargets(req CapabilityRequest) ([]capabilityTarget, error) {
	switch req.Protocol {
	case ProtocolAutomatic:
		candidates := []capabilityTarget{
			{protocol: ProtocolResponses, endpoint: req.Endpoints.ResponsesURL},
			{protocol: ProtocolChatCompletions, endpoint: req.Endpoints.ChatCompletionsURL},
			{protocol: ProtocolAnthropicMessages, endpoint: req.Endpoints.MessagesURL},
		}
		targets := candidates[:0]
		for _, candidate := range candidates {
			if strings.TrimSpace(candidate.endpoint) != "" {
				targets = append(targets, candidate)
			}
		}
		if len(targets) == 0 {
			return nil, newError(ErrorInvalidRequest, "Provider endpoint is required.", nil)
		}
		return targets, nil
	case ProtocolResponses:
		return []capabilityTarget{{protocol: ProtocolResponses, endpoint: req.Endpoints.ResponsesURL}}, nil
	case ProtocolChatCompletions:
		return []capabilityTarget{{protocol: ProtocolChatCompletions, endpoint: req.Endpoints.ChatCompletionsURL}}, nil
	case ProtocolAnthropicMessages:
		return []capabilityTarget{{protocol: ProtocolAnthropicMessages, endpoint: req.Endpoints.MessagesURL}}, nil
	default:
		return nil, newError(ErrorInvalidRequest, "Provider protocol is invalid.", nil)
	}
}

func (a *Adapter) invokeProtocol(ctx context.Context, req Request, emitter *operationEmitter) (Result, error) {
	switch req.Protocol {
	case ProtocolResponses:
		return a.invokeResponses(ctx, req, emitter)
	case ProtocolChatCompletions:
		return a.invokeChatCompletions(ctx, req, emitter)
	case ProtocolAnthropicMessages:
		return a.invokeAnthropicMessages(ctx, req, emitter)
	default:
		return Result{}, newError(ErrorInvalidRequest, "Provider protocol is invalid.", nil)
	}
}

func capabilityProviderRequest(req CapabilityRequest, protocol Protocol, endpoint string) Request {
	return Request{
		OperationID:     req.OperationID,
		Endpoint:        endpoint,
		Protocol:        protocol,
		Model:           req.Model,
		StructuredMode:  req.StructuredMode,
		Instructions:    req.Instructions,
		Messages:        req.Messages,
		JSONSchema:      req.JSONSchema,
		Tool:            req.Tool,
		MaxOutputTokens: req.MaxOutputTokens,
		Timeout:         req.Timeout,
		APIKey:          req.APIKey,
	}
}

func capabilityAttempt(req Request, err error) CapabilityAttempt {
	attempt := CapabilityAttempt{Protocol: req.Protocol, Endpoint: req.Endpoint, Supported: err == nil}
	var providerErr *Error
	if errors.As(err, &providerErr) {
		attempt.StatusCode = providerErr.StatusCode
		attempt.ErrorCode = providerErr.Code
		attempt.ProviderCode = providerErr.ProviderCode
	}
	return attempt
}

func completeCapability(result CapabilityResult, providerResult Result, emitter *operationEmitter) (CapabilityResult, error) {
	result.Supported = true
	result.Protocol = providerResult.Protocol
	if providerResult.Usage != nil {
		if err := emitter.usage(*providerResult.Usage); err != nil {
			return result, err
		}
	}
	if err := emitter.completed(providerResult.FinishReason, providerResult.StructuredMode, providerResult.Protocol); err != nil {
		return result, err
	}
	return result, nil
}

func failCapability(result CapabilityResult, err error, emitter *operationEmitter) (CapabilityResult, error) {
	if terminalErr := emitter.terminalError(err); terminalErr != nil {
		return result, terminalErr
	}
	return result, err
}

func isCapabilityFallbackError(err error) bool {
	var providerErr *Error
	return errors.As(err, &providerErr) &&
		(providerErr.Code == ErrorProtocolUnsupported || providerErr.Code == ErrorRequestRejected) &&
		!providerErr.streamBytes
}

func prepareRequest(req Request) (Request, error) {
	if err := validateOperationID(req.OperationID); err != nil {
		return Request{}, err
	}
	normalizedEndpoint, err := parseProviderURL(req.Endpoint)
	if err != nil {
		return Request{}, err
	}
	if normalizedEndpoint.String() != strings.TrimSpace(req.Endpoint) {
		return Request{}, newError(ErrorInvalidRequest, "Provider endpoint must be normalized before invocation.", nil)
	}
	if req.Protocol != ProtocolResponses && req.Protocol != ProtocolChatCompletions && req.Protocol != ProtocolAnthropicMessages {
		return Request{}, newError(ErrorInvalidRequest, "Provider protocol is invalid.", nil)
	}
	req.Model = strings.TrimSpace(req.Model)
	if req.Model == "" || len(req.Model) > maxModelIDBytes {
		return Request{}, newError(ErrorInvalidRequest, "Provider model is invalid.", nil)
	}
	if len(req.Messages) == 0 || len(req.Messages) > maxProviderMessages {
		return Request{}, newError(ErrorInvalidRequest, "Provider messages are invalid.", nil)
	}
	for _, message := range req.Messages {
		if !validMessageRole(message.Role) || message.Content == "" {
			return Request{}, newError(ErrorInvalidRequest, "Provider message is invalid.", nil)
		}
	}
	if len(req.Images) > maxProviderImages || len(req.Images) > 0 && lastUserMessageIndex(req.Messages) < 0 {
		return Request{}, newError(ErrorInvalidRequest, "Provider image attachments are invalid.", nil)
	}
	totalImageBytes := 0
	for index := range req.Images {
		image := &req.Images[index]
		image.MIME = strings.ToLower(strings.TrimSpace(image.MIME))
		totalImageBytes += len(image.Bytes)
		if (image.MIME != "image/png" && image.MIME != "image/jpeg") || len(image.Bytes) == 0 || len(image.Bytes) > maxProviderImageBytes || totalImageBytes > maxProviderImagesBytes {
			return Request{}, newError(ErrorInvalidRequest, "Provider image attachment is invalid.", nil)
		}
	}
	if req.MaxOutputTokens == 0 {
		req.MaxOutputTokens = defaultMaxOutputTokens
	}
	if req.MaxOutputTokens < 1 || req.MaxOutputTokens > MaxProviderOutputTokens {
		return Request{}, newError(ErrorInvalidRequest, "Provider output token limit is invalid.", nil)
	}
	if err := validateStructuredRequest(req); err != nil {
		return Request{}, err
	}
	if strings.ContainsAny(string(req.APIKey), "\r\n") {
		return Request{}, newError(ErrorAuthenticationRejected, "Provider API key is invalid.", nil)
	}
	return req, nil
}

func validateOperationID(operationID string) error {
	if operationID == "" || len(operationID) > 128 || strings.TrimSpace(operationID) != operationID {
		return newError(ErrorInvalidRequest, "Provider operation ID is invalid.", nil)
	}
	for _, char := range operationID {
		if unicode.IsControl(char) {
			return newError(ErrorInvalidRequest, "Provider operation ID is invalid.", nil)
		}
	}
	return nil
}

func validMessageRole(role MessageRole) bool {
	switch role {
	case RoleSystem, RoleDeveloper, RoleUser, RoleAssistant:
		return true
	default:
		return false
	}
}

func validateStructuredRequest(req Request) error {
	switch req.StructuredMode {
	case StructuredText:
		if req.JSONSchema != nil || req.Tool != nil {
			return newError(ErrorInvalidRequest, "Text mode must not include a schema or tool.", nil)
		}
	case StructuredJSONSchema:
		if req.JSONSchema == nil || req.Tool != nil || !validDefinitionName(req.JSONSchema.Name) || !validJSONObject(req.JSONSchema.Schema) {
			return newError(ErrorInvalidRequest, "JSON Schema mode requires one valid schema.", nil)
		}
	case StructuredFunctionTool:
		if req.Tool == nil || req.JSONSchema != nil || !validDefinitionName(req.Tool.Name) || !validJSONObject(req.Tool.Parameters) {
			return newError(ErrorInvalidRequest, "Function tool mode requires one valid tool.", nil)
		}
	default:
		return newError(ErrorInvalidRequest, "Provider structured-output mode is invalid.", nil)
	}
	return nil
}

func validDefinitionName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for _, char := range name {
		if (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') && (char < '0' || char > '9') && char != '_' && char != '-' {
			return false
		}
	}
	return true
}

func validJSONObject(value json.RawMessage) bool {
	decoder := json.NewDecoder(bytes.NewReader(value))
	var object map[string]any
	if decoder.Decode(&object) != nil || object == nil || requireJSONEOF(decoder) != nil {
		return false
	}
	return true
}

func marshalProviderRequest(value any) ([]byte, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return nil, newError(ErrorInvalidRequest, "Provider request could not be encoded.", err)
	}
	if len(payload) > maxProviderRequestBytes {
		return nil, newError(ErrorInvalidRequest, "Provider request exceeds the allowed size.", nil)
	}
	return payload, nil
}

type operationEmitter struct {
	operationID string
	sequence    uint64
	terminal    bool
	emit        func(Event) error
}

func newOperationEmitter(operationID string, emit func(Event) error) *operationEmitter {
	return &operationEmitter{operationID: operationID, emit: emit}
}

func (e *operationEmitter) started(model string, protocol Protocol) error {
	providerName := "openai_compatible"
	if protocol == ProtocolAnthropicMessages {
		providerName = "anthropic_compatible"
	}
	return e.send(Event{Type: EventStarted, Started: &StartedEvent{Provider: providerName, Model: model, Protocol: protocol}})
}

func (e *operationEmitter) textDelta(delta string) error {
	if delta == "" {
		return nil
	}
	return e.send(Event{Type: EventTextDelta, TextDelta: &TextDeltaEvent{Delta: delta}})
}

func (e *operationEmitter) toolArgumentsDelta(toolCallID, delta string) error {
	if delta == "" {
		return nil
	}
	return e.send(Event{Type: EventToolArgumentsDelta, ToolArgumentsDelta: &ToolArgumentsDeltaEvent{ToolCallID: toolCallID, Delta: delta}})
}

func (e *operationEmitter) usage(usage Usage) error {
	return e.send(Event{Type: EventUsage, Usage: &usage})
}

func (e *operationEmitter) completed(finishReason string, mode StructuredMode, protocol Protocol) error {
	return e.send(Event{Type: EventCompleted, Completed: &CompletedEvent{FinishReason: finishReason, StructuredMode: mode, Protocol: protocol}})
}

func (e *operationEmitter) terminalError(err error) error {
	providerErr := providerError(err)
	if providerErr.Code == ErrorCancelled {
		return e.send(Event{Type: EventCancelled, Cancelled: &CancelledEvent{Stage: "provider_operation"}})
	}
	return e.send(Event{Type: EventFailed, Failed: &FailedEvent{Code: providerErr.Code, Message: providerErr.Message, Retriable: providerErr.Retriable}})
}

func (e *operationEmitter) send(event Event) error {
	if e.terminal {
		return newError(ErrorMalformedResponse, "Provider emitted an event after its terminal event.", nil)
	}
	switch event.Type {
	case EventCompleted, EventFailed, EventCancelled:
		e.terminal = true
	}
	e.sequence++
	event.SchemaVersion = EventSchemaVersion
	event.OperationID = e.operationID
	event.Sequence = e.sequence
	if e.emit == nil {
		return nil
	}
	if err := e.emit(event); err != nil {
		return newError(ErrorEventSink, "Provider event consumer rejected an event.", err)
	}
	return nil
}

func providerError(err error) *Error {
	var providerErr *Error
	if errors.As(err, &providerErr) {
		return providerErr
	}
	if errors.Is(err, context.Canceled) {
		return newError(ErrorCancelled, "Provider operation was cancelled.", context.Canceled)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return newError(ErrorProviderTimeout, "Provider operation timed out.", context.DeadlineExceeded)
	}
	return newError(ErrorNetworkFailure, "Provider operation failed.", fmt.Errorf("provider operation: %w", err))
}

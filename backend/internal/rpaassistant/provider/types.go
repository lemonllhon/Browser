package provider

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/netip"
	"time"
)

const (
	DefaultConnectTimeout   = 3 * time.Second
	DefaultRequestTimeout   = 5 * time.Second
	DefaultOperationTimeout = 15 * time.Second
	DefaultModelsBodyLimit  = int64(1 << 20)
	DefaultOpenAPIBodyLimit = int64(2 << 20)
	MaxDiscoveryAttempts    = 6
	// 流式推理超时：大工作流 WorkflowPatch 生成（几十个节点的完整 patch + 元素绑定）
	// 与推理型模型的长思考都需要远超普通请求的时间；空闲超时防止流挂死，
	// 总超时给足生成预算。上限允许调用方为慢速模型配置到 10 分钟。
	DefaultStreamIdleTimeout  = 60 * time.Second
	DefaultStreamTotalTimeout = 300 * time.Second
	MaxStreamIdleTimeout      = 120 * time.Second
	MaxStreamTotalTimeout     = 600 * time.Second
	MaxStreamPayloadBytes     = int64(2 << 20)
	MaxProviderOutputTokens   = 16000

	InsecureTransportWarning = "HTTP provider traffic is unencrypted and is allowed only for loopback or private-network addresses."
)

const EventSchemaVersion = 1

type Provider interface {
	Invoke(ctx context.Context, req Request, emit func(Event) error) (Result, error)
	TestCapability(ctx context.Context, req CapabilityRequest, emit func(Event) error) (CapabilityResult, error)
}

type Protocol string

const (
	ProtocolAutomatic         Protocol = "automatic"
	ProtocolResponses         Protocol = "responses"
	ProtocolChatCompletions   Protocol = "chat_completions"
	ProtocolAnthropicMessages Protocol = "anthropic_messages"
)

type StructuredMode string

const (
	StructuredText         StructuredMode = "text"
	StructuredJSONSchema   StructuredMode = "json_schema"
	StructuredFunctionTool StructuredMode = "function_tool"
)

type MessageRole string

const (
	RoleSystem    MessageRole = "system"
	RoleDeveloper MessageRole = "developer"
	RoleUser      MessageRole = "user"
	RoleAssistant MessageRole = "assistant"
)

type Message struct {
	Role    MessageRole `json:"role"`
	Content string      `json:"content"`
}

type ImageAttachment struct {
	MIME  string `json:"mime"`
	Bytes []byte `json:"-"`
}

type JSONSchemaDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Schema      json.RawMessage `json:"schema"`
	Strict      *bool           `json:"strict,omitempty"`
}

func jsonSchemaStrict(definition *JSONSchemaDefinition) bool {
	return definition == nil || definition.Strict == nil || *definition.Strict
}

type FunctionTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
}

type TimeoutPolicy struct {
	Idle  time.Duration
	Total time.Duration
}

type Request struct {
	OperationID     string                `json:"operationId"`
	Endpoint        string                `json:"endpoint"`
	Protocol        Protocol              `json:"protocol"`
	Model           string                `json:"model"`
	StructuredMode  StructuredMode        `json:"structuredMode"`
	Instructions    string                `json:"instructions,omitempty"`
	Messages        []Message             `json:"messages"`
	Images          []ImageAttachment     `json:"-"`
	JSONSchema      *JSONSchemaDefinition `json:"jsonSchema,omitempty"`
	Tool            *FunctionTool         `json:"tool,omitempty"`
	MaxOutputTokens int                   `json:"maxOutputTokens"`
	Timeout         TimeoutPolicy         `json:"-"`
	APIKey          []byte                `json:"-"`
}

type Usage struct {
	InputTokens  *int64 `json:"inputTokens,omitempty"`
	OutputTokens *int64 `json:"outputTokens,omitempty"`
	TotalTokens  *int64 `json:"totalTokens,omitempty"`
}

type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type Result struct {
	SchemaVersion  int            `json:"schemaVersion"`
	OperationID    string         `json:"operationId"`
	Protocol       Protocol       `json:"protocol"`
	StructuredMode StructuredMode `json:"structuredMode"`
	Text           string         `json:"text,omitempty"`
	ToolCall       *ToolCall      `json:"toolCall,omitempty"`
	Usage          *Usage         `json:"usage,omitempty"`
	FinishReason   string         `json:"finishReason"`
}

type EventType string

const (
	EventStarted            EventType = "started"
	EventTextDelta          EventType = "text_delta"
	EventToolArgumentsDelta EventType = "tool_arguments_delta"
	EventUsage              EventType = "usage"
	EventCompleted          EventType = "completed"
	EventFailed             EventType = "failed"
	EventCancelled          EventType = "cancelled"
)

type StartedEvent struct {
	Provider string   `json:"provider"`
	Model    string   `json:"model"`
	Protocol Protocol `json:"protocol"`
}

type TextDeltaEvent struct {
	Delta string `json:"delta"`
}

type ToolArgumentsDeltaEvent struct {
	ToolCallID string `json:"toolCallId"`
	Delta      string `json:"delta"`
}

type CompletedEvent struct {
	FinishReason   string         `json:"finishReason"`
	StructuredMode StructuredMode `json:"structuredMode"`
	Protocol       Protocol       `json:"protocol"`
}

type FailedEvent struct {
	Code      ErrorCode `json:"code"`
	Message   string    `json:"message"`
	Retriable bool      `json:"retriable"`
}

type CancelledEvent struct {
	Stage string `json:"stage"`
}

type Event struct {
	SchemaVersion      int                      `json:"schemaVersion"`
	OperationID        string                   `json:"operationId"`
	Sequence           uint64                   `json:"sequence"`
	Type               EventType                `json:"type"`
	Started            *StartedEvent            `json:"started,omitempty"`
	TextDelta          *TextDeltaEvent          `json:"textDelta,omitempty"`
	ToolArgumentsDelta *ToolArgumentsDeltaEvent `json:"toolArgumentsDelta,omitempty"`
	Usage              *Usage                   `json:"usage,omitempty"`
	Completed          *CompletedEvent          `json:"completed,omitempty"`
	Failed             *FailedEvent             `json:"failed,omitempty"`
	Cancelled          *CancelledEvent          `json:"cancelled,omitempty"`
}

type CapabilityRequest struct {
	OperationID     string                `json:"operationId"`
	Protocol        Protocol              `json:"protocol"`
	Endpoints       EndpointSet           `json:"endpoints"`
	Model           string                `json:"model"`
	StructuredMode  StructuredMode        `json:"structuredMode"`
	Instructions    string                `json:"instructions,omitempty"`
	Messages        []Message             `json:"messages"`
	JSONSchema      *JSONSchemaDefinition `json:"jsonSchema,omitempty"`
	Tool            *FunctionTool         `json:"tool,omitempty"`
	MaxOutputTokens int                   `json:"maxOutputTokens"`
	Timeout         TimeoutPolicy         `json:"-"`
	APIKey          []byte                `json:"-"`
}

type CapabilityAttempt struct {
	Protocol     Protocol  `json:"protocol"`
	Endpoint     string    `json:"endpoint"`
	StatusCode   int       `json:"statusCode,omitempty"`
	ErrorCode    ErrorCode `json:"errorCode,omitempty"`
	ProviderCode string    `json:"providerCode,omitempty"`
	Supported    bool      `json:"supported"`
}

type CapabilityResult struct {
	SchemaVersion  int                 `json:"schemaVersion"`
	OperationID    string              `json:"operationId"`
	Supported      bool                `json:"supported"`
	Protocol       Protocol            `json:"protocol,omitempty"`
	StructuredMode StructuredMode      `json:"structuredMode"`
	Attempts       []CapabilityAttempt `json:"attempts"`
}

type EndpointKind string

const (
	EndpointRoot              EndpointKind = "root"
	EndpointModels            EndpointKind = "models"
	EndpointResponses         EndpointKind = "responses"
	EndpointChatCompletions   EndpointKind = "chat_completions"
	EndpointAnthropicMessages EndpointKind = "anthropic_messages"
)

type ProbeKind string

const (
	ProbeModels    ProbeKind = "models"
	ProbeOpenAPI   ProbeKind = "openapi"
	ProbeInference ProbeKind = "inference"
)

type NormalizedURL struct {
	ServiceURL     string
	Origin         string
	APIRoot        string
	ExplicitKind   EndpointKind
	ExplicitURL    string
	Insecure       bool
	EffectivePort  string
	NormalizedHost string
}

type EndpointSet struct {
	ModelsURL          string `json:"modelsUrl,omitempty"`
	ResponsesURL       string `json:"responsesUrl,omitempty"`
	ChatCompletionsURL string `json:"chatCompletionsUrl,omitempty"`
	MessagesURL        string `json:"messagesUrl,omitempty"`
}

type Model struct {
	ID        string `json:"id"`
	OwnedBy   string `json:"ownedBy,omitempty"`
	Available bool   `json:"available"`
	Manual    bool   `json:"manual,omitempty"`
}

type ModelList struct {
	Models        []Model `json:"models"`
	SelectedModel string  `json:"selectedModel,omitempty"`
}

type DiscoveryRequest struct {
	ServiceURL        string      `json:"serviceUrl"`
	APIKey            []byte      `json:"-"`
	CurrentModel      string      `json:"currentModel,omitempty"`
	ManualModel       string      `json:"manualModel,omitempty"`
	EndpointOverrides EndpointSet `json:"endpointOverrides,omitempty"`
}

type DiscoveryAttempt struct {
	URL          string    `json:"url"`
	Kind         ProbeKind `json:"kind"`
	StatusCode   int       `json:"statusCode,omitempty"`
	ErrorCode    ErrorCode `json:"errorCode,omitempty"`
	RedirectedTo string    `json:"redirectedTo,omitempty"`
}

type DiscoveryResult struct {
	ServiceURL    string             `json:"serviceUrl"`
	APIRoot       string             `json:"apiRoot"`
	Endpoints     EndpointSet        `json:"endpoints"`
	Models        []Model            `json:"models"`
	SelectedModel string             `json:"selectedModel,omitempty"`
	Attempts      []DiscoveryAttempt `json:"attempts"`
	Warning       string             `json:"warning,omitempty"`
	Partial       bool               `json:"partial,omitempty"`
}

type DiscoveryCandidate struct {
	URL     string
	APIRoot string
	Kind    ProbeKind
}

type EndpointDerivation struct {
	ServiceURL          string
	APIRoot             string
	SuccessfulModelsURL string
	OpenAPI             EndpointSet
	Overrides           EndpointSet
}

type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

type DialContextFunc func(ctx context.Context, network, address string) (net.Conn, error)

type HTTPConfig struct {
	Resolver         Resolver
	DialContext      DialContextFunc
	TLSConfig        *tls.Config
	ConnectTimeout   time.Duration
	RequestTimeout   time.Duration
	OperationTimeout time.Duration
}

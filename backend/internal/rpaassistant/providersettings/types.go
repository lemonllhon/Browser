package providersettings

import (
	"context"
	"errors"

	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/secretstore"
)

type KeyMode string

const (
	KeyModePersistent KeyMode = "persistent"
	KeyModeMemoryOnly KeyMode = "memory_only"
)

type ScreenshotPolicy string

const (
	ScreenshotPolicyAsk    ScreenshotPolicy = "ask"
	ScreenshotPolicyAlways ScreenshotPolicy = "always"
	ScreenshotPolicyNever  ScreenshotPolicy = "never"
)

type MetadataInput struct {
	ServiceURL                   string               `json:"serviceUrl"`
	Protocol                     provider.Protocol    `json:"protocol"`
	Model                        string               `json:"model"`
	Endpoints                    provider.EndpointSet `json:"endpoints"`
	ScreenshotPolicy             ScreenshotPolicy     `json:"screenshotPolicy"`
	ConversationRetentionEnabled bool                 `json:"conversationRetentionEnabled"`
	ConversationRetentionDays    int                  `json:"conversationRetentionDays"`
	RetentionDisableConfirmed    bool                 `json:"retentionDisableConfirmed,omitempty"`
}

type ProviderSnapshot struct {
	Revision                     int64                      `json:"revision"`
	ServiceURL                   string                     `json:"serviceUrl"`
	Protocol                     provider.Protocol          `json:"protocol"`
	Model                        string                     `json:"model"`
	Endpoints                    provider.EndpointSet       `json:"endpoints"`
	ScreenshotPolicy             ScreenshotPolicy           `json:"screenshotPolicy"`
	ConversationRetentionEnabled bool                       `json:"conversationRetentionEnabled"`
	ConversationRetentionDays    int                        `json:"conversationRetentionDays"`
	Capability                   *provider.CapabilityResult `json:"capability,omitempty"`
	KeyState                     secretstore.State          `json:"keyState"`
	KeyMask                      string                     `json:"keyMask,omitempty"`
	KeyCleanupPending            bool                       `json:"keyCleanupPending,omitempty"`
}

type DiscoveryInput struct {
	ServiceURL        string
	CurrentModel      string
	ManualModel       string
	EndpointOverrides provider.EndpointSet
}

type InferenceRequest struct {
	OperationID     string                         `json:"operationId"`
	StructuredMode  provider.StructuredMode        `json:"structuredMode"`
	Instructions    string                         `json:"instructions,omitempty"`
	Messages        []provider.Message             `json:"messages"`
	Images          []provider.ImageAttachment     `json:"-"`
	JSONSchema      *provider.JSONSchemaDefinition `json:"jsonSchema,omitempty"`
	Tool            *provider.FunctionTool         `json:"tool,omitempty"`
	MaxOutputTokens int                            `json:"maxOutputTokens"`
	Timeout         provider.TimeoutPolicy         `json:"-"`
}

type InferenceCapabilityRequest struct {
	ExpectedRevision int64                          `json:"expectedRevision"`
	OperationID      string                         `json:"operationId"`
	StructuredMode   provider.StructuredMode        `json:"structuredMode"`
	Instructions     string                         `json:"instructions,omitempty"`
	Messages         []provider.Message             `json:"messages"`
	JSONSchema       *provider.JSONSchemaDefinition `json:"jsonSchema,omitempty"`
	Tool             *provider.FunctionTool         `json:"tool,omitempty"`
	MaxOutputTokens  int                            `json:"maxOutputTokens"`
	Timeout          provider.TimeoutPolicy         `json:"-"`
}

type InferenceService interface {
	Invoke(ctx context.Context, req InferenceRequest, emit func(provider.Event) error) (provider.Result, error)
	TestCapability(ctx context.Context, req InferenceCapabilityRequest, emit func(provider.Event) error) (provider.CapabilityResult, error)
}

var (
	ErrInvalidMetadata       = errors.New("rpa assistant provider metadata is invalid")
	ErrProviderUnconfigured  = errors.New("rpa assistant provider is unconfigured")
	ErrCredentialUnavailable = errors.New("rpa assistant provider credential is unavailable")
	ErrCapabilityUnavailable = errors.New("rpa assistant provider capability is unavailable")
	ErrScreenshotDisabled    = errors.New("rpa assistant provider screenshots are disabled")
	ErrRetentionConfirmation = errors.New("rpa assistant retention disable confirmation is required")
)

const keyMask = "********"

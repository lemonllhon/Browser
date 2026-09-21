package protoipc

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	MethodRpaAssistantProviderSettingsGet     = "trace.rpaAssistant.ProviderSettingsGet"
	MethodRpaAssistantProviderSettingsSave    = "trace.rpaAssistant.ProviderSettingsSave"
	MethodRpaAssistantProviderKeyReplace      = "trace.rpaAssistant.ProviderKeyReplace"
	MethodRpaAssistantProviderKeyDelete       = "trace.rpaAssistant.ProviderKeyDelete"
	MethodRpaAssistantProviderDiscoveryStart  = "trace.rpaAssistant.ProviderDiscoveryStart"
	MethodRpaAssistantProviderDiscoveryCancel = "trace.rpaAssistant.ProviderDiscoveryCancel"
	MethodRpaAssistantCapabilityTestStart     = "trace.rpaAssistant.CapabilityTestStart"
	MethodRpaAssistantCapabilityTestCancel    = "trace.rpaAssistant.CapabilityTestCancel"
	MethodRpaAssistantPageContextCapture      = "trace.rpaAssistant.PageContextCapture"
	MethodRpaAssistantPageContextRefresh      = "trace.rpaAssistant.PageContextRefresh"
	MethodRpaAssistantPageContextCancel       = "trace.rpaAssistant.PageContextCancel"
	MethodRpaAssistantUserPickConsume         = "trace.rpaAssistant.UserPickConsume"
	EventRpaAssistantProviderOperation        = "rpa-assistant:provider-operation"
)

type RpaAssistantEndpointSet struct {
	ModelsURL          string
	ResponsesURL       string
	ChatCompletionsURL string
	MessagesURL        string
}

type RpaAssistantCapabilityAttempt struct {
	Protocol     string
	Endpoint     string
	StatusCode   int32
	ErrorCode    string
	ProviderCode string
	Supported    bool
}

type RpaAssistantCapabilityResult struct {
	SchemaVersion  int32
	RequestID      string
	Supported      bool
	Protocol       string
	StructuredMode string
	Attempts       []RpaAssistantCapabilityAttempt
}

type RpaAssistantProviderSnapshot struct {
	Revision                     int64
	ServiceURL                   string
	Protocol                     string
	Model                        string
	Endpoints                    RpaAssistantEndpointSet
	ScreenshotPolicy             string
	ConversationRetentionEnabled bool
	ConversationRetentionDays    int32
	Capability                   *RpaAssistantCapabilityResult
	KeyState                     string
	KeyMask                      string
	KeyCleanupPending            bool
}

type RpaAssistantProviderSettingsSaveRequest struct {
	ExpectedRevision             int64
	ServiceURL                   string
	Protocol                     string
	Model                        string
	Endpoints                    RpaAssistantEndpointSet
	ScreenshotPolicy             string
	ConversationRetentionEnabled bool
	ConversationRetentionDays    int32
	RetentionDisableConfirmed    bool
}

type RpaAssistantProviderKeyReplaceRequest struct {
	ExpectedRevision int64
	Key              []byte
	Mode             string
}

func (r *RpaAssistantProviderKeyReplaceRequest) Zero() {
	if r == nil {
		return
	}
	ZeroBytes(r.Key)
	r.Key = nil
}

type RpaAssistantProviderKeyDeleteRequest struct {
	ExpectedRevision int64
}

type RpaAssistantProviderDiscoveryStartRequest struct {
	RequestID         string
	ServiceURL        string
	CurrentModel      string
	ManualModel       string
	EndpointOverrides RpaAssistantEndpointSet
}

type RpaAssistantCapabilityTestStartRequest struct {
	RequestID        string
	ExpectedRevision int64
	StructuredMode   string
}

type RpaAssistantProviderOperationCancelRequest struct {
	RequestID string
}

type RpaAssistantProviderOperationResponse struct {
	RequestID string
	Accepted  bool
}

type RpaAssistantPageContextCaptureRequest struct {
	ProfileID string
	TargetID  string
}

type RpaAssistantPageContextSnapshotRequest struct {
	SnapshotID string
}

type RpaAssistantPageContextSummary struct {
	SnapshotID             string
	ProfileID              string
	TargetID               string
	URL                    string
	Title                  string
	CapturedAt             string
	DOMSignature           string
	ElementCount           int32
	Classification         string
	RedactedCount          int32
	TruncatedCount         int32
	SerializedBytes        int32
	UnresolvedCapabilities []string
	ScreenshotAvailable    bool
	ScreenshotImageSHA256  string
	ScreenshotMIME         string
	ScreenshotWidth        int32
	ScreenshotHeight       int32
	ScreenshotSizeBytes    int32
}

type RpaAssistantPageContextCancelResponse struct {
	SnapshotID string
	Cancelled  bool
}

type RpaAssistantUserPickConsumeRequest struct {
	Token       string
	CandidateID string
}

type RpaAssistantResolvedSelectorPatch struct {
	OperationID      string
	NodeID           string
	ClientRef        string
	NodeType         string
	ConfigPath       string
	NativeConfigJSON string
}

type RpaAssistantDiscoveryModel struct {
	ID        string
	OwnedBy   string
	Available bool
	Manual    bool
}

type RpaAssistantDiscoveryAttempt struct {
	URL          string
	Kind         string
	StatusCode   int32
	ErrorCode    string
	RedirectedTo string
}

type RpaAssistantDiscoveryResult struct {
	ServiceURL    string
	APIRoot       string
	Endpoints     RpaAssistantEndpointSet
	Models        []RpaAssistantDiscoveryModel
	SelectedModel string
	Attempts      []RpaAssistantDiscoveryAttempt
	Warning       string
	Partial       bool
}

type RpaAssistantUsage struct {
	InputTokens  *int64
	OutputTokens *int64
	TotalTokens  *int64
}

type RpaAssistantStartedEvent struct {
	Provider string
	Model    string
	Protocol string
}

type RpaAssistantCompletedEvent struct {
	FinishReason   string
	StructuredMode string
	Protocol       string
}

type RpaAssistantError struct {
	SchemaVersion int32
	Code          string
	Message       string
	Retriable     bool
}

type RpaAssistantProviderOperationEvent struct {
	SchemaVersion      int32
	RequestID          string
	Sequence           uint64
	OperationKind      string
	EventType          string
	Started            *RpaAssistantStartedEvent
	TextDelta          string
	ToolCallID         string
	ToolArgumentsDelta string
	Usage              *RpaAssistantUsage
	Completed          *RpaAssistantCompletedEvent
	Error              *RpaAssistantError
	CancelledStage     string
	Discovery          *RpaAssistantDiscoveryResult
	Capability         *RpaAssistantCapabilityResult
}

func EncodeRpaAssistantProviderSnapshot(message RpaAssistantProviderSnapshot) []byte {
	var out []byte
	out = appendInt64Field(out, 1, message.Revision)
	out = appendStringField(out, 2, message.ServiceURL)
	out = appendStringField(out, 3, message.Protocol)
	out = appendStringField(out, 4, message.Model)
	out = appendBytesField(out, 5, encodeRpaAssistantEndpointSet(message.Endpoints))
	out = appendStringField(out, 6, message.ScreenshotPolicy)
	out = appendBoolField(out, 7, message.ConversationRetentionEnabled)
	out = appendInt32Field(out, 8, message.ConversationRetentionDays)
	if message.Capability != nil {
		out = appendBytesField(out, 9, encodeRpaAssistantCapabilityResult(*message.Capability))
	}
	out = appendStringField(out, 10, message.KeyState)
	out = appendStringField(out, 11, message.KeyMask)
	out = appendBoolField(out, 12, message.KeyCleanupPending)
	return out
}

func DecodeRpaAssistantProviderSnapshot(payload []byte) (RpaAssistantProviderSnapshot, error) {
	var result RpaAssistantProviderSnapshot
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			number, err := consumeVarintValue(wireType, value)
			result.Revision = int64(number)
			return err
		case 2, 3, 4, 6, 10, 11:
			text, err := consumeStringValue(wireType, value)
			switch field {
			case 2:
				result.ServiceURL = text
			case 3:
				result.Protocol = text
			case 4:
				result.Model = text
			case 6:
				result.ScreenshotPolicy = text
			case 10:
				result.KeyState = text
			case 11:
				result.KeyMask = text
			}
			return err
		case 5:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			result.Endpoints, err = decodeRpaAssistantEndpointSet(data)
			return err
		case 7, 12:
			flag, err := consumeBoolValue(wireType, value)
			if field == 7 {
				result.ConversationRetentionEnabled = flag
			} else {
				result.KeyCleanupPending = flag
			}
			return err
		case 8:
			number, err := consumeVarintValue(wireType, value)
			result.ConversationRetentionDays = int32(number)
			return err
		case 9:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			capability, err := decodeRpaAssistantCapabilityResult(data)
			result.Capability = &capability
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaAssistantProviderSnapshot{}, fmt.Errorf("decode rpa assistant provider snapshot: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantProviderSettingsSaveRequest(message RpaAssistantProviderSettingsSaveRequest) []byte {
	var out []byte
	out = appendInt64Field(out, 1, message.ExpectedRevision)
	out = appendStringField(out, 2, message.ServiceURL)
	out = appendStringField(out, 3, message.Protocol)
	out = appendStringField(out, 4, message.Model)
	out = appendBytesField(out, 5, encodeRpaAssistantEndpointSet(message.Endpoints))
	out = appendStringField(out, 6, message.ScreenshotPolicy)
	out = appendBoolField(out, 7, message.ConversationRetentionEnabled)
	out = appendInt32Field(out, 8, message.ConversationRetentionDays)
	out = appendBoolField(out, 9, message.RetentionDisableConfirmed)
	return out
}

func DecodeRpaAssistantProviderSettingsSaveRequest(payload []byte) (RpaAssistantProviderSettingsSaveRequest, error) {
	var result RpaAssistantProviderSettingsSaveRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1, 8:
			number, err := consumeVarintValue(wireType, value)
			if field == 1 {
				result.ExpectedRevision = int64(number)
			} else {
				result.ConversationRetentionDays = int32(number)
			}
			return err
		case 2, 3, 4, 6:
			text, err := consumeStringValue(wireType, value)
			switch field {
			case 2:
				result.ServiceURL = text
			case 3:
				result.Protocol = text
			case 4:
				result.Model = text
			case 6:
				result.ScreenshotPolicy = text
			}
			return err
		case 5:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			result.Endpoints, err = decodeRpaAssistantEndpointSet(data)
			return err
		case 7, 9:
			flag, err := consumeBoolValue(wireType, value)
			if field == 7 {
				result.ConversationRetentionEnabled = flag
			} else {
				result.RetentionDisableConfirmed = flag
			}
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaAssistantProviderSettingsSaveRequest{}, fmt.Errorf("decode rpa assistant provider settings save request: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantProviderKeyReplaceRequest(message RpaAssistantProviderKeyReplaceRequest) []byte {
	var out []byte
	out = appendInt64Field(out, 1, message.ExpectedRevision)
	out = appendBytesField(out, 2, message.Key)
	out = appendStringField(out, 3, message.Mode)
	return out
}

func DecodeRpaAssistantProviderKeyReplaceRequest(payload []byte) (RpaAssistantProviderKeyReplaceRequest, error) {
	var result RpaAssistantProviderKeyReplaceRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			number, err := consumeVarintValue(wireType, value)
			result.ExpectedRevision = int64(number)
			return err
		case 2:
			data, err := consumeBytesValue(wireType, value)
			result.Key = append([]byte(nil), data...)
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.Mode = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		result.Zero()
		return RpaAssistantProviderKeyReplaceRequest{}, fmt.Errorf("decode rpa assistant provider key replace request: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantProviderKeyDeleteRequest(message RpaAssistantProviderKeyDeleteRequest) []byte {
	return appendInt64Field(nil, 1, message.ExpectedRevision)
}

func DecodeRpaAssistantProviderKeyDeleteRequest(payload []byte) (RpaAssistantProviderKeyDeleteRequest, error) {
	var result RpaAssistantProviderKeyDeleteRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field != 1 {
			return nil
		}
		number, err := consumeVarintValue(wireType, value)
		result.ExpectedRevision = int64(number)
		return err
	})
	if err != nil {
		return RpaAssistantProviderKeyDeleteRequest{}, fmt.Errorf("decode rpa assistant provider key delete request: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantProviderDiscoveryStartRequest(message RpaAssistantProviderDiscoveryStartRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.RequestID)
	out = appendStringField(out, 2, message.ServiceURL)
	out = appendStringField(out, 3, message.CurrentModel)
	out = appendStringField(out, 4, message.ManualModel)
	out = appendBytesField(out, 5, encodeRpaAssistantEndpointSet(message.EndpointOverrides))
	return out
}

func DecodeRpaAssistantProviderDiscoveryStartRequest(payload []byte) (RpaAssistantProviderDiscoveryStartRequest, error) {
	var result RpaAssistantProviderDiscoveryStartRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1, 2, 3, 4:
			text, err := consumeStringValue(wireType, value)
			switch field {
			case 1:
				result.RequestID = text
			case 2:
				result.ServiceURL = text
			case 3:
				result.CurrentModel = text
			case 4:
				result.ManualModel = text
			}
			return err
		case 5:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			result.EndpointOverrides, err = decodeRpaAssistantEndpointSet(data)
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaAssistantProviderDiscoveryStartRequest{}, fmt.Errorf("decode rpa assistant provider discovery start request: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantCapabilityTestStartRequest(message RpaAssistantCapabilityTestStartRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.RequestID)
	out = appendInt64Field(out, 2, message.ExpectedRevision)
	out = appendStringField(out, 3, message.StructuredMode)
	return out
}

func DecodeRpaAssistantCapabilityTestStartRequest(payload []byte) (RpaAssistantCapabilityTestStartRequest, error) {
	var result RpaAssistantCapabilityTestStartRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1, 3:
			text, err := consumeStringValue(wireType, value)
			if field == 1 {
				result.RequestID = text
			} else {
				result.StructuredMode = text
			}
			return err
		case 2:
			number, err := consumeVarintValue(wireType, value)
			result.ExpectedRevision = int64(number)
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaAssistantCapabilityTestStartRequest{}, fmt.Errorf("decode rpa assistant capability test start request: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantProviderOperationCancelRequest(message RpaAssistantProviderOperationCancelRequest) []byte {
	return appendStringField(nil, 1, message.RequestID)
}

func DecodeRpaAssistantProviderOperationCancelRequest(payload []byte) (RpaAssistantProviderOperationCancelRequest, error) {
	var result RpaAssistantProviderOperationCancelRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field != 1 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		result.RequestID = text
		return err
	})
	if err != nil {
		return RpaAssistantProviderOperationCancelRequest{}, fmt.Errorf("decode rpa assistant provider operation cancel request: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantProviderOperationResponse(message RpaAssistantProviderOperationResponse) []byte {
	var out []byte
	out = appendStringField(out, 1, message.RequestID)
	out = appendBoolField(out, 2, message.Accepted)
	return out
}

func DecodeRpaAssistantProviderOperationResponse(payload []byte) (RpaAssistantProviderOperationResponse, error) {
	var result RpaAssistantProviderOperationResponse
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.RequestID = text
			return err
		case 2:
			flag, err := consumeBoolValue(wireType, value)
			result.Accepted = flag
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaAssistantProviderOperationResponse{}, fmt.Errorf("decode rpa assistant provider operation response: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantPageContextCaptureRequest(message RpaAssistantPageContextCaptureRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ProfileID)
	out = appendStringField(out, 2, message.TargetID)
	return out
}

func DecodeRpaAssistantPageContextCaptureRequest(payload []byte) (RpaAssistantPageContextCaptureRequest, error) {
	var result RpaAssistantPageContextCaptureRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field != 1 && field != 2 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		if field == 1 {
			result.ProfileID = text
		} else {
			result.TargetID = text
		}
		return err
	})
	if err != nil {
		return RpaAssistantPageContextCaptureRequest{}, fmt.Errorf("decode rpa assistant page context capture request: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantPageContextSnapshotRequest(message RpaAssistantPageContextSnapshotRequest) []byte {
	return appendStringField(nil, 1, message.SnapshotID)
}

func DecodeRpaAssistantPageContextSnapshotRequest(payload []byte) (RpaAssistantPageContextSnapshotRequest, error) {
	var result RpaAssistantPageContextSnapshotRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field != 1 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		result.SnapshotID = text
		return err
	})
	if err != nil {
		return RpaAssistantPageContextSnapshotRequest{}, fmt.Errorf("decode rpa assistant page context snapshot request: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantPageContextSummary(message RpaAssistantPageContextSummary) []byte {
	var out []byte
	out = appendStringField(out, 1, message.SnapshotID)
	out = appendStringField(out, 2, message.ProfileID)
	out = appendStringField(out, 3, message.TargetID)
	out = appendStringField(out, 4, message.URL)
	out = appendStringField(out, 5, message.Title)
	out = appendStringField(out, 6, message.CapturedAt)
	out = appendStringField(out, 7, message.DOMSignature)
	out = appendInt32Field(out, 8, message.ElementCount)
	out = appendStringField(out, 9, message.Classification)
	out = appendInt32Field(out, 10, message.RedactedCount)
	out = appendInt32Field(out, 11, message.TruncatedCount)
	out = appendInt32Field(out, 12, message.SerializedBytes)
	for _, capability := range message.UnresolvedCapabilities {
		out = appendStringField(out, 13, capability)
	}
	out = appendBoolField(out, 14, message.ScreenshotAvailable)
	out = appendStringField(out, 15, message.ScreenshotImageSHA256)
	out = appendStringField(out, 16, message.ScreenshotMIME)
	out = appendInt32Field(out, 17, message.ScreenshotWidth)
	out = appendInt32Field(out, 18, message.ScreenshotHeight)
	out = appendInt32Field(out, 19, message.ScreenshotSizeBytes)
	return out
}

func DecodeRpaAssistantPageContextSummary(payload []byte) (RpaAssistantPageContextSummary, error) {
	var result RpaAssistantPageContextSummary
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field == 8 || field == 10 || field == 11 || field == 12 || field == 14 || field == 17 || field == 18 || field == 19 {
			number, err := consumeVarintValue(wireType, value)
			switch field {
			case 8:
				result.ElementCount = int32(number)
			case 10:
				result.RedactedCount = int32(number)
			case 11:
				result.TruncatedCount = int32(number)
			case 12:
				result.SerializedBytes = int32(number)
			case 14:
				result.ScreenshotAvailable = number != 0
			case 17:
				result.ScreenshotWidth = int32(number)
			case 18:
				result.ScreenshotHeight = int32(number)
			case 19:
				result.ScreenshotSizeBytes = int32(number)
			}
			return err
		}
		if field < 1 || field > 19 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		switch field {
		case 1:
			result.SnapshotID = text
		case 2:
			result.ProfileID = text
		case 3:
			result.TargetID = text
		case 4:
			result.URL = text
		case 5:
			result.Title = text
		case 6:
			result.CapturedAt = text
		case 7:
			result.DOMSignature = text
		case 9:
			result.Classification = text
		case 13:
			result.UnresolvedCapabilities = append(result.UnresolvedCapabilities, text)
		case 15:
			result.ScreenshotImageSHA256 = text
		case 16:
			result.ScreenshotMIME = text
		}
		return err
	})
	if err != nil {
		return RpaAssistantPageContextSummary{}, fmt.Errorf("decode rpa assistant page context summary: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantPageContextCancelResponse(message RpaAssistantPageContextCancelResponse) []byte {
	var out []byte
	out = appendStringField(out, 1, message.SnapshotID)
	out = appendBoolField(out, 2, message.Cancelled)
	return out
}

func DecodeRpaAssistantPageContextCancelResponse(payload []byte) (RpaAssistantPageContextCancelResponse, error) {
	var result RpaAssistantPageContextCancelResponse
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field == 1 {
			text, err := consumeStringValue(wireType, value)
			result.SnapshotID = text
			return err
		}
		if field == 2 {
			flag, err := consumeBoolValue(wireType, value)
			result.Cancelled = flag
			return err
		}
		return nil
	})
	if err != nil {
		return RpaAssistantPageContextCancelResponse{}, fmt.Errorf("decode rpa assistant page context cancel response: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantUserPickConsumeRequest(message RpaAssistantUserPickConsumeRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.Token)
	out = appendStringField(out, 2, message.CandidateID)
	return out
}

func DecodeRpaAssistantUserPickConsumeRequest(payload []byte) (RpaAssistantUserPickConsumeRequest, error) {
	var result RpaAssistantUserPickConsumeRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field != 1 && field != 2 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		if field == 1 {
			result.Token = text
		} else {
			result.CandidateID = text
		}
		return err
	})
	if err != nil {
		return RpaAssistantUserPickConsumeRequest{}, fmt.Errorf("decode rpa assistant user pick consume request: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantResolvedSelectorPatch(message RpaAssistantResolvedSelectorPatch) []byte {
	var out []byte
	out = appendStringField(out, 1, message.OperationID)
	out = appendStringField(out, 2, message.NodeID)
	out = appendStringField(out, 3, message.ClientRef)
	out = appendStringField(out, 4, message.NodeType)
	out = appendStringField(out, 5, message.ConfigPath)
	out = appendStringField(out, 6, message.NativeConfigJSON)
	return out
}

func DecodeRpaAssistantResolvedSelectorPatch(payload []byte) (RpaAssistantResolvedSelectorPatch, error) {
	var result RpaAssistantResolvedSelectorPatch
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field < 1 || field > 6 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		switch field {
		case 1:
			result.OperationID = text
		case 2:
			result.NodeID = text
		case 3:
			result.ClientRef = text
		case 4:
			result.NodeType = text
		case 5:
			result.ConfigPath = text
		case 6:
			result.NativeConfigJSON = text
		}
		return err
	})
	if err != nil {
		return RpaAssistantResolvedSelectorPatch{}, fmt.Errorf("decode rpa assistant resolved selector patch: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantProviderOperationEvent(message RpaAssistantProviderOperationEvent) []byte {
	var out []byte
	out = appendInt32Field(out, 1, message.SchemaVersion)
	out = appendStringField(out, 2, message.RequestID)
	out = appendInt64Field(out, 3, int64(message.Sequence))
	out = appendStringField(out, 4, message.OperationKind)
	out = appendStringField(out, 5, message.EventType)
	if message.Started != nil {
		out = appendBytesField(out, 6, encodeRpaAssistantStartedEvent(*message.Started))
	}
	out = appendStringField(out, 7, message.TextDelta)
	out = appendStringField(out, 8, message.ToolCallID)
	out = appendStringField(out, 9, message.ToolArgumentsDelta)
	if message.Usage != nil {
		out = appendBytesField(out, 10, encodeRpaAssistantUsage(*message.Usage))
	}
	if message.Completed != nil {
		out = appendBytesField(out, 11, encodeRpaAssistantCompletedEvent(*message.Completed))
	}
	if message.Error != nil {
		out = appendBytesField(out, 12, encodeRpaAssistantError(*message.Error))
	}
	out = appendStringField(out, 13, message.CancelledStage)
	if message.Discovery != nil {
		out = appendBytesField(out, 14, encodeRpaAssistantDiscoveryResult(*message.Discovery))
	}
	if message.Capability != nil {
		out = appendBytesField(out, 15, encodeRpaAssistantCapabilityResult(*message.Capability))
	}
	return out
}

func DecodeRpaAssistantProviderOperationEvent(payload []byte) (RpaAssistantProviderOperationEvent, error) {
	var result RpaAssistantProviderOperationEvent
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1, 3:
			number, err := consumeVarintValue(wireType, value)
			if field == 1 {
				result.SchemaVersion = int32(number)
			} else {
				result.Sequence = number
			}
			return err
		case 2, 4, 5, 7, 8, 9, 13:
			text, err := consumeStringValue(wireType, value)
			switch field {
			case 2:
				result.RequestID = text
			case 4:
				result.OperationKind = text
			case 5:
				result.EventType = text
			case 7:
				result.TextDelta = text
			case 8:
				result.ToolCallID = text
			case 9:
				result.ToolArgumentsDelta = text
			case 13:
				result.CancelledStage = text
			}
			return err
		case 6, 10, 11, 12, 14, 15:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			switch field {
			case 6:
				item, err := decodeRpaAssistantStartedEvent(data)
				result.Started = &item
				return err
			case 10:
				item, err := decodeRpaAssistantUsage(data)
				result.Usage = &item
				return err
			case 11:
				item, err := decodeRpaAssistantCompletedEvent(data)
				result.Completed = &item
				return err
			case 12:
				item, err := decodeRpaAssistantError(data)
				result.Error = &item
				return err
			case 14:
				item, err := decodeRpaAssistantDiscoveryResult(data)
				result.Discovery = &item
				return err
			case 15:
				item, err := decodeRpaAssistantCapabilityResult(data)
				result.Capability = &item
				return err
			}
		default:
			return nil
		}
		return nil
	})
	if err != nil {
		return RpaAssistantProviderOperationEvent{}, fmt.Errorf("decode rpa assistant provider operation event: %w", err)
	}
	return result, nil
}

func encodeRpaAssistantEndpointSet(message RpaAssistantEndpointSet) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ModelsURL)
	out = appendStringField(out, 2, message.ResponsesURL)
	out = appendStringField(out, 3, message.ChatCompletionsURL)
	out = appendStringField(out, 4, message.MessagesURL)
	return out
}

func decodeRpaAssistantEndpointSet(payload []byte) (RpaAssistantEndpointSet, error) {
	var result RpaAssistantEndpointSet
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field < 1 || field > 4 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		switch field {
		case 1:
			result.ModelsURL = text
		case 2:
			result.ResponsesURL = text
		case 3:
			result.ChatCompletionsURL = text
		case 4:
			result.MessagesURL = text
		default:
			return nil
		}
		return err
	})
	return result, err
}

func encodeRpaAssistantCapabilityResult(message RpaAssistantCapabilityResult) []byte {
	var out []byte
	out = appendInt32Field(out, 1, message.SchemaVersion)
	out = appendStringField(out, 2, message.RequestID)
	out = appendBoolField(out, 3, message.Supported)
	out = appendStringField(out, 4, message.Protocol)
	out = appendStringField(out, 5, message.StructuredMode)
	for _, attempt := range message.Attempts {
		out = appendBytesField(out, 6, encodeRpaAssistantCapabilityAttempt(attempt))
	}
	return out
}

func decodeRpaAssistantCapabilityResult(payload []byte) (RpaAssistantCapabilityResult, error) {
	var result RpaAssistantCapabilityResult
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			number, err := consumeVarintValue(wireType, value)
			result.SchemaVersion = int32(number)
			return err
		case 2, 4, 5:
			text, err := consumeStringValue(wireType, value)
			if field == 2 {
				result.RequestID = text
			} else if field == 4 {
				result.Protocol = text
			} else {
				result.StructuredMode = text
			}
			return err
		case 3:
			flag, err := consumeBoolValue(wireType, value)
			result.Supported = flag
			return err
		case 6:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			attempt, err := decodeRpaAssistantCapabilityAttempt(data)
			result.Attempts = append(result.Attempts, attempt)
			return err
		default:
			return nil
		}
	})
	return result, err
}

func encodeRpaAssistantCapabilityAttempt(message RpaAssistantCapabilityAttempt) []byte {
	var out []byte
	out = appendStringField(out, 1, message.Protocol)
	out = appendStringField(out, 2, message.Endpoint)
	out = appendInt32Field(out, 3, message.StatusCode)
	out = appendStringField(out, 4, message.ErrorCode)
	out = appendStringField(out, 5, message.ProviderCode)
	out = appendBoolField(out, 6, message.Supported)
	return out
}

func decodeRpaAssistantCapabilityAttempt(payload []byte) (RpaAssistantCapabilityAttempt, error) {
	var result RpaAssistantCapabilityAttempt
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1, 2, 4, 5:
			text, err := consumeStringValue(wireType, value)
			switch field {
			case 1:
				result.Protocol = text
			case 2:
				result.Endpoint = text
			case 4:
				result.ErrorCode = text
			case 5:
				result.ProviderCode = text
			}
			return err
		case 3:
			number, err := consumeVarintValue(wireType, value)
			result.StatusCode = int32(number)
			return err
		case 6:
			flag, err := consumeBoolValue(wireType, value)
			result.Supported = flag
			return err
		default:
			return nil
		}
	})
	return result, err
}

func encodeRpaAssistantDiscoveryResult(message RpaAssistantDiscoveryResult) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ServiceURL)
	out = appendStringField(out, 2, message.APIRoot)
	out = appendBytesField(out, 3, encodeRpaAssistantEndpointSet(message.Endpoints))
	for _, model := range message.Models {
		out = appendBytesField(out, 4, encodeRpaAssistantDiscoveryModel(model))
	}
	out = appendStringField(out, 5, message.SelectedModel)
	for _, attempt := range message.Attempts {
		out = appendBytesField(out, 6, encodeRpaAssistantDiscoveryAttempt(attempt))
	}
	out = appendStringField(out, 7, message.Warning)
	out = appendBoolField(out, 8, message.Partial)
	return out
}

func decodeRpaAssistantDiscoveryResult(payload []byte) (RpaAssistantDiscoveryResult, error) {
	var result RpaAssistantDiscoveryResult
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1, 2, 5, 7:
			text, err := consumeStringValue(wireType, value)
			switch field {
			case 1:
				result.ServiceURL = text
			case 2:
				result.APIRoot = text
			case 5:
				result.SelectedModel = text
			case 7:
				result.Warning = text
			}
			return err
		case 3, 4, 6:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			if field == 3 {
				result.Endpoints, err = decodeRpaAssistantEndpointSet(data)
				return err
			}
			if field == 4 {
				model, err := decodeRpaAssistantDiscoveryModel(data)
				result.Models = append(result.Models, model)
				return err
			}
			attempt, err := decodeRpaAssistantDiscoveryAttempt(data)
			result.Attempts = append(result.Attempts, attempt)
			return err
		case 8:
			flag, err := consumeBoolValue(wireType, value)
			result.Partial = flag
			return err
		default:
			return nil
		}
	})
	return result, err
}

func encodeRpaAssistantDiscoveryModel(message RpaAssistantDiscoveryModel) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ID)
	out = appendStringField(out, 2, message.OwnedBy)
	out = appendBoolField(out, 3, message.Available)
	out = appendBoolField(out, 4, message.Manual)
	return out
}

func decodeRpaAssistantDiscoveryModel(payload []byte) (RpaAssistantDiscoveryModel, error) {
	var result RpaAssistantDiscoveryModel
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1, 2:
			text, err := consumeStringValue(wireType, value)
			if field == 1 {
				result.ID = text
			} else {
				result.OwnedBy = text
			}
			return err
		case 3, 4:
			flag, err := consumeBoolValue(wireType, value)
			if field == 3 {
				result.Available = flag
			} else {
				result.Manual = flag
			}
			return err
		default:
			return nil
		}
	})
	return result, err
}

func encodeRpaAssistantDiscoveryAttempt(message RpaAssistantDiscoveryAttempt) []byte {
	var out []byte
	out = appendStringField(out, 1, message.URL)
	out = appendStringField(out, 2, message.Kind)
	out = appendInt32Field(out, 3, message.StatusCode)
	out = appendStringField(out, 4, message.ErrorCode)
	out = appendStringField(out, 5, message.RedirectedTo)
	return out
}

func decodeRpaAssistantDiscoveryAttempt(payload []byte) (RpaAssistantDiscoveryAttempt, error) {
	var result RpaAssistantDiscoveryAttempt
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field == 3 {
			number, err := consumeVarintValue(wireType, value)
			result.StatusCode = int32(number)
			return err
		}
		if field != 1 && field != 2 && field != 4 && field != 5 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		switch field {
		case 1:
			result.URL = text
		case 2:
			result.Kind = text
		case 4:
			result.ErrorCode = text
		case 5:
			result.RedirectedTo = text
		default:
			return nil
		}
		return err
	})
	return result, err
}

func encodeRpaAssistantStartedEvent(message RpaAssistantStartedEvent) []byte {
	var out []byte
	out = appendStringField(out, 1, message.Provider)
	out = appendStringField(out, 2, message.Model)
	out = appendStringField(out, 3, message.Protocol)
	return out
}

func decodeRpaAssistantStartedEvent(payload []byte) (RpaAssistantStartedEvent, error) {
	var result RpaAssistantStartedEvent
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field < 1 || field > 3 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		if field == 1 {
			result.Provider = text
		} else if field == 2 {
			result.Model = text
		} else if field == 3 {
			result.Protocol = text
		}
		return err
	})
	return result, err
}

func encodeRpaAssistantCompletedEvent(message RpaAssistantCompletedEvent) []byte {
	var out []byte
	out = appendStringField(out, 1, message.FinishReason)
	out = appendStringField(out, 2, message.StructuredMode)
	out = appendStringField(out, 3, message.Protocol)
	return out
}

func decodeRpaAssistantCompletedEvent(payload []byte) (RpaAssistantCompletedEvent, error) {
	var result RpaAssistantCompletedEvent
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field < 1 || field > 3 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		if field == 1 {
			result.FinishReason = text
		} else if field == 2 {
			result.StructuredMode = text
		} else if field == 3 {
			result.Protocol = text
		}
		return err
	})
	return result, err
}

func encodeRpaAssistantUsage(message RpaAssistantUsage) []byte {
	var out []byte
	if message.InputTokens != nil {
		out = appendInt64Field(out, 1, *message.InputTokens)
	}
	if message.OutputTokens != nil {
		out = appendInt64Field(out, 2, *message.OutputTokens)
	}
	if message.TotalTokens != nil {
		out = appendInt64Field(out, 3, *message.TotalTokens)
	}
	return out
}

func decodeRpaAssistantUsage(payload []byte) (RpaAssistantUsage, error) {
	var result RpaAssistantUsage
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field < 1 || field > 3 {
			return nil
		}
		number, err := consumeVarintValue(wireType, value)
		converted := int64(number)
		if field == 1 {
			result.InputTokens = &converted
		} else if field == 2 {
			result.OutputTokens = &converted
		} else if field == 3 {
			result.TotalTokens = &converted
		}
		return err
	})
	return result, err
}

func encodeRpaAssistantError(message RpaAssistantError) []byte {
	var out []byte
	out = appendInt32Field(out, 1, message.SchemaVersion)
	out = appendStringField(out, 2, message.Code)
	out = appendStringField(out, 3, message.Message)
	out = appendBoolField(out, 4, message.Retriable)
	return out
}

func decodeRpaAssistantError(payload []byte) (RpaAssistantError, error) {
	var result RpaAssistantError
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			number, err := consumeVarintValue(wireType, value)
			result.SchemaVersion = int32(number)
			return err
		case 2, 3:
			text, err := consumeStringValue(wireType, value)
			if field == 2 {
				result.Code = text
			} else {
				result.Message = text
			}
			return err
		case 4:
			flag, err := consumeBoolValue(wireType, value)
			result.Retriable = flag
			return err
		default:
			return nil
		}
	})
	return result, err
}

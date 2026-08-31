package protoipc

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	MethodRpaAssistantGenerationStart               = "trace.rpaAssistant.GenerationStart"
	MethodRpaAssistantClarificationSubmit           = "trace.rpaAssistant.ClarificationSubmit"
	MethodRpaAssistantGenerationCancel              = "trace.rpaAssistant.GenerationCancel"
	MethodRpaAssistantPatchValidate                 = "trace.rpaAssistant.PatchValidate"
	MethodRpaAssistantCommitWorkflowPatch           = "trace.rpaAssistant.CommitWorkflowPatch"
	MethodRpaAssistantCommittedResultGet            = "trace.rpaAssistant.CommittedResultGet"
	MethodRpaAssistantAdmissionRevoke               = "trace.rpaAssistant.AdmissionRevoke"
	MethodRpaAssistantSessionClose                  = "trace.rpaAssistant.SessionClose"
	MethodRpaAssistantScreenshotAuthorizationIssue  = "trace.rpaAssistant.ScreenshotAuthorizationIssue"
	MethodRpaAssistantScreenshotAuthorizationRevoke = "trace.rpaAssistant.ScreenshotAuthorizationRevoke"
	EventRpaAssistantGeneration                     = "rpa:assistant:generation-event"
)

type RpaAssistantGenerationStartRequest struct {
	SessionID                 string
	RequestID                 string
	WorkflowID                string
	ProfileID                 string
	TargetID                  string
	SnapshotID                string
	Prompt                    string
	Mode                      string
	SelectedNodeIDs           []string
	BaseDefinitionJSON        string
	BaseDefinitionHash        string
	IncludePage               bool
	IncludeSelectedGraph      bool
	IncludeScreenshot         bool
	ScreenshotAuthorizationID string
	ImageAuthorizationID      string
}

type RpaAssistantClarificationSubmitRequest struct {
	SessionID    string
	RequestID    string
	ForRequestID string
	Round        int32
	AnswersJSON  string
}

type RpaAssistantGenerationCancelRequest struct {
	SessionID string
	RequestID string
}

type RpaAssistantPatchCommitRequest struct {
	AdmissionID           string
	WorkflowID            string
	CurrentDefinitionJSON string
}

type RpaAssistantAdmissionRequest struct {
	AdmissionID string
	Reason      string
}

type RpaAssistantSessionRequest struct {
	SessionID string
}

type RpaAssistantScreenshotAuthorizationRequest struct {
	AuthorizationID string
	RequestID       string
	SnapshotID      string
	ImageSHA256     string
	MIME            string
	Width           int32
	Height          int32
	SizeBytes       int32
}

type RpaAssistantOperationAccepted struct {
	SessionID string
	RequestID string
	Accepted  bool
}

type RpaAssistantJSONResponse struct {
	SchemaVersion int32
	JSON          string
}

type RpaAssistantGenerationEvent struct {
	SchemaVersion int32
	SessionID     string
	RequestID     string
	Sequence      uint64
	EventType     string
	Stage         string
	Terminal      bool
	PayloadJSON   string
}

func EncodeRpaAssistantGenerationStartRequest(message RpaAssistantGenerationStartRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.SessionID)
	out = appendStringField(out, 2, message.RequestID)
	out = appendStringField(out, 3, message.WorkflowID)
	out = appendStringField(out, 4, message.ProfileID)
	out = appendStringField(out, 5, message.TargetID)
	out = appendStringField(out, 6, message.SnapshotID)
	out = appendStringField(out, 7, message.Prompt)
	out = appendStringField(out, 8, message.Mode)
	for _, nodeID := range message.SelectedNodeIDs {
		out = appendStringField(out, 9, nodeID)
	}
	out = appendStringField(out, 10, message.BaseDefinitionJSON)
	out = appendStringField(out, 11, message.BaseDefinitionHash)
	out = appendBoolField(out, 12, message.IncludePage)
	out = appendBoolField(out, 13, message.IncludeSelectedGraph)
	out = appendBoolField(out, 14, message.IncludeScreenshot)
	out = appendStringField(out, 15, message.ScreenshotAuthorizationID)
	out = appendStringField(out, 16, message.ImageAuthorizationID)
	return out
}

func DecodeRpaAssistantGenerationStartRequest(payload []byte) (RpaAssistantGenerationStartRequest, error) {
	var result RpaAssistantGenerationStartRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field == 12 || field == 13 || field == 14 {
			flag, err := consumeBoolValue(wireType, value)
			if field == 12 {
				result.IncludePage = flag
			} else if field == 13 {
				result.IncludeSelectedGraph = flag
			} else {
				result.IncludeScreenshot = flag
			}
			return err
		}
		if field < 1 || field > 16 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		switch field {
		case 1:
			result.SessionID = text
		case 2:
			result.RequestID = text
		case 3:
			result.WorkflowID = text
		case 4:
			result.ProfileID = text
		case 5:
			result.TargetID = text
		case 6:
			result.SnapshotID = text
		case 7:
			result.Prompt = text
		case 8:
			result.Mode = text
		case 9:
			result.SelectedNodeIDs = append(result.SelectedNodeIDs, text)
		case 10:
			result.BaseDefinitionJSON = text
		case 11:
			result.BaseDefinitionHash = text
		case 15:
			result.ScreenshotAuthorizationID = text
		case 16:
			result.ImageAuthorizationID = text
		}
		return err
	})
	if err != nil {
		return RpaAssistantGenerationStartRequest{}, fmt.Errorf("decode rpa assistant generation start request: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantClarificationSubmitRequest(message RpaAssistantClarificationSubmitRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.SessionID)
	out = appendStringField(out, 2, message.RequestID)
	out = appendStringField(out, 3, message.ForRequestID)
	out = appendInt32Field(out, 4, message.Round)
	out = appendStringField(out, 5, message.AnswersJSON)
	return out
}

func DecodeRpaAssistantClarificationSubmitRequest(payload []byte) (RpaAssistantClarificationSubmitRequest, error) {
	var result RpaAssistantClarificationSubmitRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field == 4 {
			number, err := consumeVarintValue(wireType, value)
			result.Round = int32(number)
			return err
		}
		if field < 1 || field > 5 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		if field == 1 {
			result.SessionID = text
		} else if field == 2 {
			result.RequestID = text
		} else if field == 3 {
			result.ForRequestID = text
		} else if field == 5 {
			result.AnswersJSON = text
		}
		return err
	})
	if err != nil {
		return RpaAssistantClarificationSubmitRequest{}, fmt.Errorf("decode rpa assistant clarification request: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantGenerationCancelRequest(message RpaAssistantGenerationCancelRequest) []byte {
	return appendStringField(appendStringField(nil, 1, message.SessionID), 2, message.RequestID)
}

func DecodeRpaAssistantGenerationCancelRequest(payload []byte) (RpaAssistantGenerationCancelRequest, error) {
	var result RpaAssistantGenerationCancelRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field != 1 && field != 2 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		if field == 1 {
			result.SessionID = text
		} else {
			result.RequestID = text
		}
		return err
	})
	return result, err
}

func EncodeRpaAssistantPatchCommitRequest(message RpaAssistantPatchCommitRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.AdmissionID)
	out = appendStringField(out, 2, message.WorkflowID)
	out = appendStringField(out, 3, message.CurrentDefinitionJSON)
	return out
}

func DecodeRpaAssistantPatchCommitRequest(payload []byte) (RpaAssistantPatchCommitRequest, error) {
	var result RpaAssistantPatchCommitRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field < 1 || field > 3 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		if field == 1 {
			result.AdmissionID = text
		} else if field == 2 {
			result.WorkflowID = text
		} else {
			result.CurrentDefinitionJSON = text
		}
		return err
	})
	return result, err
}

func EncodeRpaAssistantAdmissionRequest(message RpaAssistantAdmissionRequest) []byte {
	return appendStringField(appendStringField(nil, 1, message.AdmissionID), 2, message.Reason)
}

func DecodeRpaAssistantAdmissionRequest(payload []byte) (RpaAssistantAdmissionRequest, error) {
	var result RpaAssistantAdmissionRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field != 1 && field != 2 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		if field == 1 {
			result.AdmissionID = text
		} else {
			result.Reason = text
		}
		return err
	})
	return result, err
}

func EncodeRpaAssistantSessionRequest(message RpaAssistantSessionRequest) []byte {
	return appendStringField(nil, 1, message.SessionID)
}

func DecodeRpaAssistantSessionRequest(payload []byte) (RpaAssistantSessionRequest, error) {
	var result RpaAssistantSessionRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field != 1 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		result.SessionID = text
		return err
	})
	return result, err
}

func EncodeRpaAssistantScreenshotAuthorizationRequest(message RpaAssistantScreenshotAuthorizationRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.AuthorizationID)
	out = appendStringField(out, 2, message.RequestID)
	out = appendStringField(out, 3, message.SnapshotID)
	out = appendStringField(out, 4, message.ImageSHA256)
	out = appendStringField(out, 5, message.MIME)
	out = appendInt32Field(out, 6, message.Width)
	out = appendInt32Field(out, 7, message.Height)
	out = appendInt32Field(out, 8, message.SizeBytes)
	return out
}

func DecodeRpaAssistantScreenshotAuthorizationRequest(payload []byte) (RpaAssistantScreenshotAuthorizationRequest, error) {
	var result RpaAssistantScreenshotAuthorizationRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field >= 6 && field <= 8 {
			number, err := consumeVarintValue(wireType, value)
			if field == 6 {
				result.Width = int32(number)
			} else if field == 7 {
				result.Height = int32(number)
			} else {
				result.SizeBytes = int32(number)
			}
			return err
		}
		if field < 1 || field > 5 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		if field == 1 {
			result.AuthorizationID = text
		} else if field == 2 {
			result.RequestID = text
		} else if field == 3 {
			result.SnapshotID = text
		} else if field == 4 {
			result.ImageSHA256 = text
		} else {
			result.MIME = text
		}
		return err
	})
	return result, err
}

func EncodeRpaAssistantOperationAccepted(message RpaAssistantOperationAccepted) []byte {
	var out []byte
	out = appendStringField(out, 1, message.SessionID)
	out = appendStringField(out, 2, message.RequestID)
	out = appendBoolField(out, 3, message.Accepted)
	return out
}

func DecodeRpaAssistantOperationAccepted(payload []byte) (RpaAssistantOperationAccepted, error) {
	var result RpaAssistantOperationAccepted
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field == 3 {
			flag, err := consumeBoolValue(wireType, value)
			result.Accepted = flag
			return err
		}
		if field != 1 && field != 2 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		if field == 1 {
			result.SessionID = text
		} else {
			result.RequestID = text
		}
		return err
	})
	return result, err
}

func EncodeRpaAssistantJSONResponse(message RpaAssistantJSONResponse) []byte {
	return appendStringField(appendInt32Field(nil, 1, message.SchemaVersion), 2, message.JSON)
}

func DecodeRpaAssistantJSONResponse(payload []byte) (RpaAssistantJSONResponse, error) {
	var result RpaAssistantJSONResponse
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field == 1 {
			number, err := consumeVarintValue(wireType, value)
			result.SchemaVersion = int32(number)
			return err
		}
		if field == 2 {
			text, err := consumeStringValue(wireType, value)
			result.JSON = text
			return err
		}
		return nil
	})
	return result, err
}

func EncodeRpaAssistantGenerationEvent(message RpaAssistantGenerationEvent) []byte {
	var out []byte
	out = appendInt32Field(out, 1, message.SchemaVersion)
	out = appendStringField(out, 2, message.SessionID)
	out = appendStringField(out, 3, message.RequestID)
	out = appendInt64Field(out, 4, int64(message.Sequence))
	out = appendStringField(out, 5, message.EventType)
	out = appendStringField(out, 6, message.Stage)
	out = appendBoolField(out, 7, message.Terminal)
	out = appendStringField(out, 8, message.PayloadJSON)
	return out
}

func DecodeRpaAssistantGenerationEvent(payload []byte) (RpaAssistantGenerationEvent, error) {
	var result RpaAssistantGenerationEvent
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field == 1 || field == 4 || field == 7 {
			number, err := consumeVarintValue(wireType, value)
			if field == 1 {
				result.SchemaVersion = int32(number)
			} else if field == 4 {
				result.Sequence = number
			} else {
				result.Terminal = number != 0
			}
			return err
		}
		if field < 2 || field > 8 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		if field == 2 {
			result.SessionID = text
		} else if field == 3 {
			result.RequestID = text
		} else if field == 5 {
			result.EventType = text
		} else if field == 6 {
			result.Stage = text
		} else if field == 8 {
			result.PayloadJSON = text
		}
		return err
	})
	if err != nil {
		return RpaAssistantGenerationEvent{}, fmt.Errorf("decode rpa assistant generation event: %w", err)
	}
	return result, nil
}

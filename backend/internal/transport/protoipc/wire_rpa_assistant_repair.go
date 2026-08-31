package protoipc

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	MethodRpaAssistantRepairPreview       = "trace.rpaAssistant.RepairPreview"
	MethodRpaAssistantRepairStart         = "trace.rpaAssistant.RepairStart"
	MethodRpaAssistantRepairCancel        = "trace.rpaAssistant.RepairCancel"
	MethodRpaAssistantRepairCheckpointGet = "trace.rpaAssistant.RepairCheckpointGet"
	MethodRpaAssistantSessionList         = "trace.rpaAssistant.SessionList"
	MethodRpaAssistantSessionLoad         = "trace.rpaAssistant.SessionLoad"
	MethodRpaAssistantSessionClear        = "trace.rpaAssistant.SessionClear"
	MethodRpaAssistantDowngradePurge      = "trace.rpaAssistant.DowngradePurge"
	EventRpaAssistantRepair               = "rpa:assistant:repair-event"
)

type RpaAssistantRepairPreviewRequest struct {
	SessionID          string
	RequestID          string
	WorkflowID         string
	RunID              string
	StepID             string
	ProfileID          string
	BaseDefinitionJSON string
}

type RpaAssistantRepairStartRequest struct {
	SessionID                 string
	RequestID                 string
	ScopeID                   string
	ScopeDigest               string
	BaseDefinitionJSON        string
	IncludeScreenshot         bool
	ScreenshotAuthorizationID string
	ImageAuthorizationID      string
}

type RpaAssistantRepairCancelRequest struct {
	SessionID string
	RequestID string
}

type RpaAssistantRepairCheckpointRequest struct {
	CheckpointID     string
	CheckpointDigest string
	ProfileID        string
	TargetID         string
}

type RpaAssistantSessionListRequest struct {
	Before string
	Limit  int32
}

type RpaAssistantSessionLoadRequest struct {
	SessionID string
}

type RpaAssistantSessionClearRequest struct {
	Confirmed bool
}

type RpaAssistantDowngradePurgeRequest struct {
	Confirmation string
}

type RpaAssistantRepairEvent struct {
	SchemaVersion int32
	SessionID     string
	RequestID     string
	Sequence      uint64
	EventType     string
	Stage         string
	Terminal      bool
	PayloadJSON   string
}

func EncodeRpaAssistantRepairPreviewRequest(message RpaAssistantRepairPreviewRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.SessionID)
	out = appendStringField(out, 2, message.RequestID)
	out = appendStringField(out, 3, message.WorkflowID)
	out = appendStringField(out, 4, message.RunID)
	out = appendStringField(out, 5, message.StepID)
	out = appendStringField(out, 6, message.ProfileID)
	out = appendStringField(out, 7, message.BaseDefinitionJSON)
	return out
}

func DecodeRpaAssistantRepairPreviewRequest(payload []byte) (RpaAssistantRepairPreviewRequest, error) {
	var result RpaAssistantRepairPreviewRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field < 1 || field > 7 {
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
			result.RunID = text
		case 5:
			result.StepID = text
		case 6:
			result.ProfileID = text
		case 7:
			result.BaseDefinitionJSON = text
		}
		return err
	})
	if err != nil {
		return RpaAssistantRepairPreviewRequest{}, fmt.Errorf("decode repair preview request: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantRepairStartRequest(message RpaAssistantRepairStartRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.SessionID)
	out = appendStringField(out, 2, message.RequestID)
	out = appendStringField(out, 3, message.ScopeID)
	out = appendStringField(out, 4, message.ScopeDigest)
	out = appendStringField(out, 5, message.BaseDefinitionJSON)
	out = appendBoolField(out, 6, message.IncludeScreenshot)
	out = appendStringField(out, 7, message.ScreenshotAuthorizationID)
	out = appendStringField(out, 8, message.ImageAuthorizationID)
	return out
}

func DecodeRpaAssistantRepairStartRequest(payload []byte) (RpaAssistantRepairStartRequest, error) {
	var result RpaAssistantRepairStartRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field == 6 {
			flag, err := consumeBoolValue(wireType, value)
			result.IncludeScreenshot = flag
			return err
		}
		if field < 1 || field > 8 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		switch field {
		case 1:
			result.SessionID = text
		case 2:
			result.RequestID = text
		case 3:
			result.ScopeID = text
		case 4:
			result.ScopeDigest = text
		case 5:
			result.BaseDefinitionJSON = text
		case 7:
			result.ScreenshotAuthorizationID = text
		case 8:
			result.ImageAuthorizationID = text
		}
		return err
	})
	if err != nil {
		return RpaAssistantRepairStartRequest{}, fmt.Errorf("decode repair start request: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantRepairCancelRequest(message RpaAssistantRepairCancelRequest) []byte {
	return appendStringField(appendStringField(nil, 1, message.SessionID), 2, message.RequestID)
}

func DecodeRpaAssistantRepairCancelRequest(payload []byte) (RpaAssistantRepairCancelRequest, error) {
	var result RpaAssistantRepairCancelRequest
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

func EncodeRpaAssistantRepairCheckpointRequest(message RpaAssistantRepairCheckpointRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.CheckpointID)
	out = appendStringField(out, 2, message.CheckpointDigest)
	out = appendStringField(out, 3, message.ProfileID)
	out = appendStringField(out, 4, message.TargetID)
	return out
}

func DecodeRpaAssistantRepairCheckpointRequest(payload []byte) (RpaAssistantRepairCheckpointRequest, error) {
	var result RpaAssistantRepairCheckpointRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field < 1 || field > 4 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		switch field {
		case 1:
			result.CheckpointID = text
		case 2:
			result.CheckpointDigest = text
		case 3:
			result.ProfileID = text
		case 4:
			result.TargetID = text
		}
		return err
	})
	return result, err
}

func EncodeRpaAssistantSessionListRequest(message RpaAssistantSessionListRequest) []byte {
	out := appendStringField(nil, 1, message.Before)
	return appendInt32Field(out, 2, message.Limit)
}

func DecodeRpaAssistantSessionListRequest(payload []byte) (RpaAssistantSessionListRequest, error) {
	var result RpaAssistantSessionListRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.Before = text
			return err
		case 2:
			integer, err := consumeVarintValue(wireType, value)
			result.Limit = int32(integer)
			return err
		default:
			return nil
		}
	})
	return result, err
}

func EncodeRpaAssistantSessionLoadRequest(message RpaAssistantSessionLoadRequest) []byte {
	return appendStringField(nil, 1, message.SessionID)
}

func DecodeRpaAssistantSessionLoadRequest(payload []byte) (RpaAssistantSessionLoadRequest, error) {
	var result RpaAssistantSessionLoadRequest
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

func EncodeRpaAssistantSessionClearRequest(message RpaAssistantSessionClearRequest) []byte {
	return appendBoolField(nil, 1, message.Confirmed)
}

func DecodeRpaAssistantSessionClearRequest(payload []byte) (RpaAssistantSessionClearRequest, error) {
	var result RpaAssistantSessionClearRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field != 1 {
			return nil
		}
		flag, err := consumeBoolValue(wireType, value)
		result.Confirmed = flag
		return err
	})
	return result, err
}

func EncodeRpaAssistantDowngradePurgeRequest(message RpaAssistantDowngradePurgeRequest) []byte {
	return appendStringField(nil, 1, message.Confirmation)
}

func DecodeRpaAssistantDowngradePurgeRequest(payload []byte) (RpaAssistantDowngradePurgeRequest, error) {
	var result RpaAssistantDowngradePurgeRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field != 1 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		result.Confirmation = text
		return err
	})
	return result, err
}

func EncodeRpaAssistantRepairEvent(message RpaAssistantRepairEvent) []byte {
	var out []byte
	out = appendInt32Field(out, 1, message.SchemaVersion)
	out = appendStringField(out, 2, message.SessionID)
	out = appendStringField(out, 3, message.RequestID)
	out = appendUint64Field(out, 4, message.Sequence)
	out = appendStringField(out, 5, message.EventType)
	out = appendStringField(out, 6, message.Stage)
	out = appendBoolField(out, 7, message.Terminal)
	out = appendStringField(out, 8, message.PayloadJSON)
	return out
}

func DecodeRpaAssistantRepairEvent(payload []byte) (RpaAssistantRepairEvent, error) {
	var result RpaAssistantRepairEvent
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1, 4:
			integer, err := consumeVarintValue(wireType, value)
			if field == 1 {
				result.SchemaVersion = int32(integer)
			} else {
				result.Sequence = integer
			}
			return err
		case 7:
			flag, err := consumeBoolValue(wireType, value)
			result.Terminal = flag
			return err
		case 2, 3, 5, 6, 8:
			text, err := consumeStringValue(wireType, value)
			switch field {
			case 2:
				result.SessionID = text
			case 3:
				result.RequestID = text
			case 5:
				result.EventType = text
			case 6:
				result.Stage = text
			case 8:
				result.PayloadJSON = text
			}
			return err
		default:
			return nil
		}
	})
	return result, err
}

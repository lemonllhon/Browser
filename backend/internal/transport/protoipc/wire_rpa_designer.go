package protoipc

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	MethodRpaDesignerWindowOpen        = "trace.rpa.DesignerWindowOpen"
	MethodRpaDesignerSessionStart      = "trace.rpa.DesignerSessionStart"
	MethodRpaDesignerSelectorStart     = "trace.rpa.DesignerSelectorStart"
	MethodRpaDesignerSelectorResultGet = "trace.rpa.DesignerSelectorResultGet"
	MethodRpaDesignerSelectorStop      = "trace.rpa.DesignerSelectorStop"
	MethodRpaDesignerRun               = "trace.rpa.DesignerRun"
	MethodRpaDesignerRunCancel         = "trace.rpa.DesignerRunCancel"
	EventRpaDesignerRun                = "rpa:designer:run-event"
)

type RpaDesignerWindowOpenRequest struct {
	WorkflowID string
}

type RpaDesignerSessionStartRequest struct {
	ProfileID string
	TargetURL string
}

type RpaDesignerProfileRequest struct {
	ProfileID string
}

type RpaDesignerRunRequest struct {
	ProfileID         string
	WorkflowID        string
	TargetURL         string
	DefinitionJSON    string
	StartNodeID       string
	RunMode           string
	RunID             string
	ResumeContextJSON string
}

type RpaDesignerRunResponse struct {
	ResultJSON string
}

type RpaDesignerRunCancelRequest struct {
	RunID string
}

type RpaDesignerRunEvent struct {
	EventJSON string
}

type RpaDesignerSessionInfo struct {
	ProfileID      string
	ProfileName    string
	DebugPort      int32
	TargetID       string
	TargetURL      string
	Title          string
	Connected      bool
	SelectorActive bool
}

type RpaElementSelectorResult struct {
	Picked           bool
	TagName          string
	Text             string
	CSSSelector      string
	XPath            string
	Attributes       map[string]string
	FrameURL         string
	PageURL          string
	PageTitle        string
	BoundingRectJSON string
	CandidatesJSON   string
}

func EncodeRpaDesignerWindowOpenRequest(message RpaDesignerWindowOpenRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	return out
}

func DecodeRpaDesignerWindowOpenRequest(payload []byte) (RpaDesignerWindowOpenRequest, error) {
	var result RpaDesignerWindowOpenRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerWindowOpenRequest{}, fmt.Errorf("decode rpa designer window open request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerSessionStartRequest(message RpaDesignerSessionStartRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ProfileID)
	out = appendStringField(out, 2, message.TargetURL)
	return out
}

func DecodeRpaDesignerSessionStartRequest(payload []byte) (RpaDesignerSessionStartRequest, error) {
	var result RpaDesignerSessionStartRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.ProfileID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.TargetURL = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerSessionStartRequest{}, fmt.Errorf("decode rpa designer session start request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerProfileRequest(message RpaDesignerProfileRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ProfileID)
	return out
}

func DecodeRpaDesignerProfileRequest(payload []byte) (RpaDesignerProfileRequest, error) {
	var result RpaDesignerProfileRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.ProfileID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerProfileRequest{}, fmt.Errorf("decode rpa designer profile request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerRunRequest(message RpaDesignerRunRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ProfileID)
	out = appendStringField(out, 2, message.TargetURL)
	out = appendStringField(out, 3, message.DefinitionJSON)
	out = appendStringField(out, 4, message.StartNodeID)
	out = appendStringField(out, 5, message.RunMode)
	out = appendStringField(out, 6, message.RunID)
	out = appendStringField(out, 7, message.ResumeContextJSON)
	out = appendStringField(out, 8, message.WorkflowID)
	return out
}

func DecodeRpaDesignerRunRequest(payload []byte) (RpaDesignerRunRequest, error) {
	var result RpaDesignerRunRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.ProfileID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.TargetURL = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.DefinitionJSON = text
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.StartNodeID = text
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.RunMode = text
			return err
		case 6:
			text, err := consumeStringValue(wireType, value)
			result.RunID = text
			return err
		case 7:
			text, err := consumeStringValue(wireType, value)
			result.ResumeContextJSON = text
			return err
		case 8:
			text, err := consumeStringValue(wireType, value)
			result.WorkflowID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerRunRequest{}, fmt.Errorf("decode rpa designer run request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerRunResponse(message RpaDesignerRunResponse) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ResultJSON)
	return out
}

func DecodeRpaDesignerRunResponse(payload []byte) (RpaDesignerRunResponse, error) {
	var result RpaDesignerRunResponse
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.ResultJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerRunResponse{}, fmt.Errorf("decode rpa designer run response: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerRunCancelRequest(message RpaDesignerRunCancelRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.RunID)
	return out
}

func DecodeRpaDesignerRunCancelRequest(payload []byte) (RpaDesignerRunCancelRequest, error) {
	var result RpaDesignerRunCancelRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.RunID = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerRunCancelRequest{}, fmt.Errorf("decode rpa designer run cancel request: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerRunEvent(message RpaDesignerRunEvent) []byte {
	var out []byte
	out = appendStringField(out, 1, message.EventJSON)
	return out
}

func DecodeRpaDesignerRunEvent(payload []byte) (RpaDesignerRunEvent, error) {
	var result RpaDesignerRunEvent
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.EventJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerRunEvent{}, fmt.Errorf("decode rpa designer run event: %w", err)
	}
	return result, nil
}

func EncodeRpaDesignerSessionInfo(message RpaDesignerSessionInfo) []byte {
	var out []byte
	out = appendStringField(out, 1, message.ProfileID)
	out = appendStringField(out, 2, message.ProfileName)
	out = appendInt32Field(out, 3, message.DebugPort)
	out = appendStringField(out, 4, message.TargetID)
	out = appendStringField(out, 5, message.TargetURL)
	out = appendStringField(out, 6, message.Title)
	out = appendBoolField(out, 7, message.Connected)
	out = appendBoolField(out, 8, message.SelectorActive)
	return out
}

func DecodeRpaDesignerSessionInfo(payload []byte) (RpaDesignerSessionInfo, error) {
	var result RpaDesignerSessionInfo
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, value)
			result.ProfileID = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.ProfileName = text
			return err
		case 3:
			number, err := consumeVarintValue(wireType, value)
			result.DebugPort = int32(number)
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.TargetID = text
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.TargetURL = text
			return err
		case 6:
			text, err := consumeStringValue(wireType, value)
			result.Title = text
			return err
		case 7:
			value, err := consumeBoolValue(wireType, value)
			result.Connected = value
			return err
		case 8:
			value, err := consumeBoolValue(wireType, value)
			result.SelectorActive = value
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaDesignerSessionInfo{}, fmt.Errorf("decode rpa designer session info: %w", err)
	}
	return result, nil
}

func EncodeRpaElementSelectorResult(message RpaElementSelectorResult) []byte {
	var out []byte
	out = appendBoolField(out, 1, message.Picked)
	out = appendStringField(out, 2, message.TagName)
	out = appendStringField(out, 3, message.Text)
	out = appendStringField(out, 4, message.CSSSelector)
	out = appendStringField(out, 5, message.XPath)
	for key, value := range message.Attributes {
		out = appendBytesField(out, 6, encodeRpaStringMapEntry(key, value))
	}
	out = appendStringField(out, 7, message.FrameURL)
	out = appendStringField(out, 8, message.PageURL)
	out = appendStringField(out, 9, message.PageTitle)
	out = appendStringField(out, 10, message.BoundingRectJSON)
	out = appendStringField(out, 11, message.CandidatesJSON)
	return out
}

func DecodeRpaElementSelectorResult(payload []byte) (RpaElementSelectorResult, error) {
	result := RpaElementSelectorResult{Attributes: map[string]string{}}
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		switch field {
		case 1:
			value, err := consumeBoolValue(wireType, value)
			result.Picked = value
			return err
		case 2:
			text, err := consumeStringValue(wireType, value)
			result.TagName = text
			return err
		case 3:
			text, err := consumeStringValue(wireType, value)
			result.Text = text
			return err
		case 4:
			text, err := consumeStringValue(wireType, value)
			result.CSSSelector = text
			return err
		case 5:
			text, err := consumeStringValue(wireType, value)
			result.XPath = text
			return err
		case 6:
			data, err := consumeBytesValue(wireType, value)
			if err != nil {
				return err
			}
			key, text, err := decodeRpaStringMapEntry(data)
			if err != nil {
				return err
			}
			if key != "" {
				result.Attributes[key] = text
			}
			return nil
		case 7:
			text, err := consumeStringValue(wireType, value)
			result.FrameURL = text
			return err
		case 8:
			text, err := consumeStringValue(wireType, value)
			result.PageURL = text
			return err
		case 9:
			text, err := consumeStringValue(wireType, value)
			result.PageTitle = text
			return err
		case 10:
			text, err := consumeStringValue(wireType, value)
			result.BoundingRectJSON = text
			return err
		case 11:
			text, err := consumeStringValue(wireType, value)
			result.CandidatesJSON = text
			return err
		default:
			return nil
		}
	})
	if err != nil {
		return RpaElementSelectorResult{}, fmt.Errorf("decode rpa element selector result: %w", err)
	}
	return result, nil
}

func encodeRpaStringMapEntry(key string, value string) []byte {
	var out []byte
	out = appendStringField(out, 1, key)
	out = appendStringField(out, 2, value)
	return out
}

func decodeRpaStringMapEntry(payload []byte) (string, string, error) {
	var key string
	var value string
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, data []byte) error {
		switch field {
		case 1:
			text, err := consumeStringValue(wireType, data)
			key = text
			return err
		case 2:
			text, err := consumeStringValue(wireType, data)
			value = text
			return err
		default:
			return nil
		}
	})
	return key, value, err
}

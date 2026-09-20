package protoipc

import (
	"fmt"
	"google.golang.org/protobuf/encoding/protowire"
)

const (
	MethodRpaDesignerSMSQuery          = "trace.rpa.DesignerSMSQuery"
	MethodRpaDesignerSMSCredentialSave = "trace.rpa.DesignerSMSCredentialSave"
)

type RpaDesignerSMSQueryRequest struct {
	WorkflowID, NodeConfigJSON, Action string
	Refresh                            bool
}
type RpaDesignerSMSCredentialSaveRequest struct{ WorkflowID, Provider, Ref, Secret string }

func EncodeRpaDesignerSMSQueryRequest(message RpaDesignerSMSQueryRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendStringField(out, 2, message.NodeConfigJSON)
	out = appendStringField(out, 3, message.Action)
	out = appendBoolField(out, 4, message.Refresh)
	return out
}
func DecodeRpaDesignerSMSQueryRequest(payload []byte) (RpaDesignerSMSQueryRequest, error) {
	var result RpaDesignerSMSQueryRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field == 4 {
			flag, err := consumeBoolValue(wireType, value)
			result.Refresh = flag
			return err
		}
		if field < 1 || field > 3 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		if err != nil {
			return err
		}
		switch field {
		case 1:
			result.WorkflowID = text
		case 2:
			result.NodeConfigJSON = text
		case 3:
			result.Action = text
		}
		return nil
	})
	if err != nil {
		return RpaDesignerSMSQueryRequest{}, fmt.Errorf("decode SMS query request: %w", err)
	}
	return result, nil
}
func EncodeRpaDesignerSMSCredentialSaveRequest(message RpaDesignerSMSCredentialSaveRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.WorkflowID)
	out = appendStringField(out, 2, message.Provider)
	out = appendStringField(out, 3, message.Ref)
	out = appendStringField(out, 4, message.Secret)
	return out
}
func DecodeRpaDesignerSMSCredentialSaveRequest(payload []byte) (RpaDesignerSMSCredentialSaveRequest, error) {
	var result RpaDesignerSMSCredentialSaveRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field < 1 || field > 4 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		if err != nil {
			return err
		}
		switch field {
		case 1:
			result.WorkflowID = text
		case 2:
			result.Provider = text
		case 3:
			result.Ref = text
		case 4:
			result.Secret = text
		}
		return nil
	})
	if err != nil {
		return RpaDesignerSMSCredentialSaveRequest{}, fmt.Errorf("decode SMS credential request: %w", err)
	}
	return result, nil
}

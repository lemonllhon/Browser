package protoipc

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	MethodRpaAssistantAttachmentUpload         = "trace.rpaAssistant.AttachmentUpload"
	MethodRpaAssistantAttachmentList           = "trace.rpaAssistant.AttachmentList"
	MethodRpaAssistantConversationAppend       = "trace.rpaAssistant.ConversationAppend"
	MethodRpaAssistantConversationList         = "trace.rpaAssistant.ConversationList"
	MethodRpaAssistantImageAuthorizationIssue  = "trace.rpaAssistant.ImageAuthorizationIssue"
	MethodRpaAssistantImageAuthorizationRevoke = "trace.rpaAssistant.ImageAuthorizationRevoke"
)

type RpaAssistantAttachmentUploadRequest struct {
	SessionID   string
	WorkflowID  string
	SourceKind  string
	DisplayName string
	MIME        string
	ImageBytes  []byte
}

type RpaAssistantAttachmentRequest struct {
	SessionID    string
	AttachmentID string
	WorkflowID   string
}

type RpaAssistantConversationAppendRequest struct {
	SessionID     string
	Role          string
	RequestKind   string
	Text          string
	AttachmentIDs []string
	WorkflowID    string
}

type RpaAssistantImageAuthorizationRequest struct {
	AuthorizationID   string
	SessionID         string
	RequestID         string
	SnapshotID        string
	AttachmentIDs     []string
	IncludeScreenshot bool
	WorkflowID        string
}

func EncodeRpaAssistantAttachmentUploadRequest(message RpaAssistantAttachmentUploadRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.SessionID)
	out = appendStringField(out, 2, message.WorkflowID)
	out = appendStringField(out, 3, message.SourceKind)
	out = appendStringField(out, 4, message.DisplayName)
	out = appendStringField(out, 5, message.MIME)
	out = appendBytesField(out, 6, message.ImageBytes)
	return out
}

func DecodeRpaAssistantAttachmentUploadRequest(payload []byte) (RpaAssistantAttachmentUploadRequest, error) {
	var result RpaAssistantAttachmentUploadRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field == 6 {
			bytes, err := consumeBytesValue(wireType, value)
			result.ImageBytes = append([]byte(nil), bytes...)
			return err
		}
		if field < 1 || field > 5 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		switch field {
		case 1:
			result.SessionID = text
		case 2:
			result.WorkflowID = text
		case 3:
			result.SourceKind = text
		case 4:
			result.DisplayName = text
		case 5:
			result.MIME = text
		}
		return err
	})
	if err != nil {
		return RpaAssistantAttachmentUploadRequest{}, fmt.Errorf("decode rpa assistant attachment upload: %w", err)
	}
	return result, nil
}

func (m *RpaAssistantAttachmentUploadRequest) Zero() {
	if m == nil {
		return
	}
	ZeroBytes(m.ImageBytes)
	m.ImageBytes = nil
}

func EncodeRpaAssistantAttachmentRequest(message RpaAssistantAttachmentRequest) []byte {
	out := appendStringField(appendStringField(nil, 1, message.SessionID), 2, message.AttachmentID)
	return appendStringField(out, 3, message.WorkflowID)
}

func DecodeRpaAssistantAttachmentRequest(payload []byte) (RpaAssistantAttachmentRequest, error) {
	var result RpaAssistantAttachmentRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field < 1 || field > 3 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		if field == 1 {
			result.SessionID = text
		} else if field == 2 {
			result.AttachmentID = text
		} else {
			result.WorkflowID = text
		}
		return err
	})
	if err != nil {
		return RpaAssistantAttachmentRequest{}, fmt.Errorf("decode rpa assistant attachment request: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantConversationAppendRequest(message RpaAssistantConversationAppendRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.SessionID)
	out = appendStringField(out, 2, message.Role)
	out = appendStringField(out, 3, message.RequestKind)
	out = appendStringField(out, 4, message.Text)
	for _, id := range message.AttachmentIDs {
		out = appendStringField(out, 5, id)
	}
	out = appendStringField(out, 6, message.WorkflowID)
	return out
}

func DecodeRpaAssistantConversationAppendRequest(payload []byte) (RpaAssistantConversationAppendRequest, error) {
	var result RpaAssistantConversationAppendRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field < 1 || field > 6 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		switch field {
		case 1:
			result.SessionID = text
		case 2:
			result.Role = text
		case 3:
			result.RequestKind = text
		case 4:
			result.Text = text
		case 5:
			result.AttachmentIDs = append(result.AttachmentIDs, text)
		case 6:
			result.WorkflowID = text
		}
		return err
	})
	if err != nil {
		return RpaAssistantConversationAppendRequest{}, fmt.Errorf("decode rpa assistant conversation append: %w", err)
	}
	return result, nil
}

func EncodeRpaAssistantImageAuthorizationRequest(message RpaAssistantImageAuthorizationRequest) []byte {
	var out []byte
	out = appendStringField(out, 1, message.AuthorizationID)
	out = appendStringField(out, 2, message.SessionID)
	out = appendStringField(out, 3, message.RequestID)
	out = appendStringField(out, 4, message.SnapshotID)
	for _, id := range message.AttachmentIDs {
		out = appendStringField(out, 5, id)
	}
	out = appendBoolField(out, 6, message.IncludeScreenshot)
	out = appendStringField(out, 7, message.WorkflowID)
	return out
}

func DecodeRpaAssistantImageAuthorizationRequest(payload []byte) (RpaAssistantImageAuthorizationRequest, error) {
	var result RpaAssistantImageAuthorizationRequest
	err := consumeFields(payload, func(field protowire.Number, wireType protowire.Type, value []byte) error {
		if field == 6 {
			flag, err := consumeBoolValue(wireType, value)
			result.IncludeScreenshot = flag
			return err
		}
		if field < 1 || field > 5 && field != 7 {
			return nil
		}
		text, err := consumeStringValue(wireType, value)
		switch field {
		case 1:
			result.AuthorizationID = text
		case 2:
			result.SessionID = text
		case 3:
			result.RequestID = text
		case 4:
			result.SnapshotID = text
		case 5:
			result.AttachmentIDs = append(result.AttachmentIDs, text)
		case 7:
			result.WorkflowID = text
		}
		return err
	})
	if err != nil {
		return RpaAssistantImageAuthorizationRequest{}, fmt.Errorf("decode rpa assistant image authorization: %w", err)
	}
	return result, nil
}

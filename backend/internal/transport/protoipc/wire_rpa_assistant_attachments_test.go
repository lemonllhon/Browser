package protoipc

import (
	"reflect"
	"testing"
)

func TestRpaAssistantAttachmentCodecs(t *testing.T) {
	upload := RpaAssistantAttachmentUploadRequest{SessionID: "session", WorkflowID: "workflow", SourceKind: "paste", DisplayName: "image.png", MIME: "image/png", ImageBytes: []byte("image-bytes")}
	decodedUpload, err := DecodeRpaAssistantAttachmentUploadRequest(EncodeRpaAssistantAttachmentUploadRequest(upload))
	if err != nil || !reflect.DeepEqual(decodedUpload, upload) {
		t.Fatalf("upload round trip = %#v, %v", decodedUpload, err)
	}
	image := decodedUpload.ImageBytes
	decodedUpload.Zero()
	if decodedUpload.ImageBytes != nil || !allZero(image) {
		t.Fatal("upload bytes were not zeroed")
	}

	attachmentRequest := RpaAssistantAttachmentRequest{SessionID: "session", AttachmentID: "attachment", WorkflowID: "workflow"}
	if decoded, err := DecodeRpaAssistantAttachmentRequest(EncodeRpaAssistantAttachmentRequest(attachmentRequest)); err != nil || !reflect.DeepEqual(decoded, attachmentRequest) {
		t.Fatalf("attachment request round trip = %#v, %v", decoded, err)
	}
	message := RpaAssistantConversationAppendRequest{SessionID: "session", WorkflowID: "workflow", Role: "user", RequestKind: "generate", Text: "hello", AttachmentIDs: []string{"a"}}
	if decoded, err := DecodeRpaAssistantConversationAppendRequest(EncodeRpaAssistantConversationAppendRequest(message)); err != nil || !reflect.DeepEqual(decoded, message) {
		t.Fatalf("message round trip = %#v, %v", decoded, err)
	}

	authorization := RpaAssistantImageAuthorizationRequest{AuthorizationID: "grant", SessionID: "session", RequestID: "request", SnapshotID: "snapshot", AttachmentIDs: []string{"a", "b"}, IncludeScreenshot: true, WorkflowID: "workflow"}
	decodedAuthorization, err := DecodeRpaAssistantImageAuthorizationRequest(EncodeRpaAssistantImageAuthorizationRequest(authorization))
	if err != nil || !reflect.DeepEqual(decodedAuthorization, authorization) {
		t.Fatalf("authorization round trip = %#v, %v", decodedAuthorization, err)
	}

}

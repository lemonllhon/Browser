package protoipc

import (
	"reflect"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

func TestRpaAssistantGenerationCodec(t *testing.T) {
	input := RpaAssistantGenerationStartRequest{
		SessionID: "session", RequestID: "request", WorkflowID: "workflow", ProfileID: "profile", TargetID: "target", SnapshotID: "snapshot",
		Prompt: "collect", Mode: "modify", SelectedNodeIDs: []string{"a", "b"}, BaseDefinitionJSON: `{"schemaVersion":1}`,
		BaseDefinitionHash: strings.Repeat("a", 64), IncludePage: true, IncludeSelectedGraph: true, IncludeScreenshot: true,
		ScreenshotAuthorizationID: "authorization",
	}
	payload := EncodeRpaAssistantGenerationStartRequest(input)
	payload = protowire.AppendTag(payload, 99, protowire.BytesType)
	payload = protowire.AppendString(payload, "future")
	decoded, err := DecodeRpaAssistantGenerationStartRequest(payload)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded, input) {
		t.Fatalf("round trip\nwant=%#v\ngot=%#v", input, decoded)
	}
}

func TestRpaAssistantGenerationEventCodec(t *testing.T) {
	input := RpaAssistantGenerationEvent{SchemaVersion: 1, SessionID: "session", RequestID: "request", Sequence: 42, EventType: "admission", Stage: "ready", Terminal: false, PayloadJSON: `{"admissionId":"opaque"}`}
	decoded, err := DecodeRpaAssistantGenerationEvent(EncodeRpaAssistantGenerationEvent(input))
	if err != nil || !reflect.DeepEqual(decoded, input) {
		t.Fatalf("decoded=%#v err=%v", decoded, err)
	}
}

func TestRpaAssistantScreenshotAuthorizationCodec(t *testing.T) {
	input := RpaAssistantScreenshotAuthorizationRequest{RequestID: "request", SnapshotID: "snapshot", ImageSHA256: strings.Repeat("a", 64), MIME: "image/png", Width: 800, Height: 600, SizeBytes: 2048}
	payload := EncodeRpaAssistantScreenshotAuthorizationRequest(input)
	decoded, err := DecodeRpaAssistantScreenshotAuthorizationRequest(payload)
	if err != nil || !reflect.DeepEqual(decoded, input) {
		t.Fatalf("decoded=%#v err=%v", decoded, err)
	}
	if strings.Contains(string(payload), "image-bytes-canary") {
		t.Fatal("screenshot bytes entered authorization wire payload")
	}
}

func TestRpaAssistantCommitRecoveryCodec(t *testing.T) {
	response := RpaAssistantJSONResponse{SchemaVersion: 1, JSON: `{"admissionId":"opaque","definition":{"schemaVersion":1}}`}
	decoded, err := DecodeRpaAssistantJSONResponse(EncodeRpaAssistantJSONResponse(response))
	if err != nil || !reflect.DeepEqual(decoded, response) {
		t.Fatalf("decoded=%#v err=%v", decoded, err)
	}
}

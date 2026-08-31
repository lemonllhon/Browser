package protoipc

import "testing"

func TestRpaAssistantRepairAndSessionCodec(t *testing.T) {
	preview := RpaAssistantRepairPreviewRequest{SessionID: "session", RequestID: "request", WorkflowID: "workflow", RunID: "run", StepID: "step", ProfileID: "profile", BaseDefinitionJSON: "{}"}
	decoded, err := DecodeRpaAssistantRepairPreviewRequest(EncodeRpaAssistantRepairPreviewRequest(preview))
	if err != nil || decoded != preview {
		t.Fatalf("decoded=%+v err=%v", decoded, err)
	}
	start := RpaAssistantRepairStartRequest{SessionID: "session", RequestID: "request", ScopeID: "scope", ScopeDigest: "digest", BaseDefinitionJSON: "{}", IncludeScreenshot: true, ScreenshotAuthorizationID: "image"}
	startDecoded, err := DecodeRpaAssistantRepairStartRequest(EncodeRpaAssistantRepairStartRequest(start))
	if err != nil || startDecoded != start {
		t.Fatalf("decoded=%+v err=%v", startDecoded, err)
	}
	event := RpaAssistantRepairEvent{SchemaVersion: 1, SessionID: "session", RequestID: "request", Sequence: 2, EventType: "completed", Stage: "admission_created", Terminal: true, PayloadJSON: `{"attempt":1}`}
	eventDecoded, err := DecodeRpaAssistantRepairEvent(EncodeRpaAssistantRepairEvent(event))
	if err != nil || eventDecoded != event {
		t.Fatalf("decoded=%+v err=%v", eventDecoded, err)
	}
}

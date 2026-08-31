package protoipc

import (
	"bytes"
	"reflect"
	"testing"
)

func TestRpaAssistantPageContextCodec(t *testing.T) {
	request := RpaAssistantPageContextCaptureRequest{ProfileID: "profile-1", TargetID: "target-1"}
	decodedRequest, err := DecodeRpaAssistantPageContextCaptureRequest(EncodeRpaAssistantPageContextCaptureRequest(request))
	if err != nil || !reflect.DeepEqual(decodedRequest, request) {
		t.Fatalf("capture request round trip = %#v, %v", decodedRequest, err)
	}
	summary := RpaAssistantPageContextSummary{
		SnapshotID: "snapshot_opaque", ProfileID: "profile-1", TargetID: "target-1",
		URL: "https://example.test/path", Title: "Page", CapturedAt: "2026-08-31T00:00:00Z",
		DOMSignature: "signature", ElementCount: 7, Classification: "public",
		RedactedCount: 2, TruncatedCount: 3, SerializedBytes: 4096,
		UnresolvedCapabilities: []string{"closed-shadow-root"},
	}
	payload := EncodeRpaAssistantPageContextSummary(summary)
	if bytes.Contains(payload, []byte("elementRef")) || bytes.Contains(payload, []byte("selectorCandidates")) {
		t.Fatal("page context summary exposed context body fields")
	}
	decodedSummary, err := DecodeRpaAssistantPageContextSummary(payload)
	if err != nil || !reflect.DeepEqual(decodedSummary, summary) {
		t.Fatalf("summary round trip = %#v, %v", decodedSummary, err)
	}
}

func TestRpaAssistantUserPickTokenCodec(t *testing.T) {
	request := RpaAssistantUserPickConsumeRequest{Token: "pick_opaque", CandidateID: "candidate_opaque"}
	decodedRequest, err := DecodeRpaAssistantUserPickConsumeRequest(EncodeRpaAssistantUserPickConsumeRequest(request))
	if err != nil || !reflect.DeepEqual(decodedRequest, request) {
		t.Fatalf("consume request round trip = %#v, %v", decodedRequest, err)
	}
	patch := RpaAssistantResolvedSelectorPatch{
		OperationID: "op-1", NodeID: "node-1", NodeType: "event-click",
		ConfigPath: "/config/selector", NativeConfigJSON: `{"selector":"#buy"}`,
	}
	decodedPatch, err := DecodeRpaAssistantResolvedSelectorPatch(EncodeRpaAssistantResolvedSelectorPatch(patch))
	if err != nil || !reflect.DeepEqual(decodedPatch, patch) {
		t.Fatalf("resolved patch round trip = %#v, %v", decodedPatch, err)
	}
}

func TestRpaDesignerUserPickTokenCodec(t *testing.T) {
	result := RpaElementSelectorResult{
		Picked: true, CSSSelector: "#buy", Attributes: map[string]string{}, UserPickToken: "pick_opaque",
		UserPickExpiresAt: "2026-08-31T00:05:00Z", SafeCandidateIDs: []string{"candidate_1", "candidate_2"},
	}
	decoded, err := DecodeRpaElementSelectorResult(EncodeRpaElementSelectorResult(result))
	if err != nil || !reflect.DeepEqual(decoded, result) {
		t.Fatalf("selector token round trip = %#v, %v", decoded, err)
	}
}

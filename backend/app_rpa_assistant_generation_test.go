package backend

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"trace-browser/backend/internal/rpaassistant"
	"trace-browser/backend/internal/transport/protoipc"
)

func TestRpaAssistantGenerationHandlers(t *testing.T) {
	app := &App{rpaAssistant: &rpaAssistantRuntime{}}
	if _, rpcErr := app.handleProtoRpaAssistantGenerationStart(context.Background(), protoipc.Envelope{Payload: protoipc.EncodeRpaAssistantGenerationStartRequest(protoipc.RpaAssistantGenerationStartRequest{})}); rpcErr == nil || rpcErr.Code != protoipc.ErrorCodeInvalidPayload {
		t.Fatalf("generation invalid payload error=%#v", rpcErr)
	}
	if _, rpcErr := app.handleProtoRpaAssistantClarificationSubmit(context.Background(), protoipc.Envelope{Payload: protoipc.EncodeRpaAssistantClarificationSubmitRequest(protoipc.RpaAssistantClarificationSubmitRequest{})}); rpcErr == nil || rpcErr.Code != protoipc.ErrorCodeInvalidPayload {
		t.Fatalf("clarification invalid payload error=%#v", rpcErr)
	}
}

func TestRpaAssistantScreenshotAuthorizationHandlers(t *testing.T) {
	screenshots := rpaassistant.NewScreenshotAuthorizations()
	image := []byte("backend-owned-image")
	digest := sha256.Sum256(image)
	if _, err := screenshots.RegisterSnapshot(rpaassistant.ScreenshotImage{SnapshotID: "snapshot", ProfileID: "profile", TargetID: "target", ImageSHA256: hex.EncodeToString(digest[:]), MIME: "image/png", Width: 100, Height: 100, ImageBytes: image}); err != nil {
		t.Fatal(err)
	}
	app := &App{rpaAssistant: &rpaAssistantRuntime{screenshots: screenshots}}
	request := protoipc.RpaAssistantScreenshotAuthorizationRequest{
		RequestID: "request", SnapshotID: "snapshot", ImageSHA256: strings.Repeat("a", 64), MIME: "image/jpeg", Width: 1, Height: 1, SizeBytes: 1,
	}
	payload, rpcErr := app.handleProtoRpaAssistantScreenshotAuthorizationIssue(context.Background(), protoipc.Envelope{Payload: protoipc.EncodeRpaAssistantScreenshotAuthorizationRequest(request)})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	response, err := protoipc.DecodeRpaAssistantJSONResponse(payload)
	if err != nil || strings.Contains(response.JSON, "backend-owned-image") || !strings.Contains(response.JSON, hex.EncodeToString(digest[:])) || strings.Contains(response.JSON, strings.Repeat("a", 64)) {
		t.Fatalf("response=%#v err=%v", response, err)
	}
}

func TestCommitWorkflowPatchRejectsInvalidCurrentDefinition(t *testing.T) {
	app := &App{rpaAssistant: &rpaAssistantRuntime{}}
	request := protoipc.RpaAssistantPatchCommitRequest{AdmissionID: "admission", WorkflowID: "workflow", CurrentDefinitionJSON: `{}`}
	if _, rpcErr := app.handleProtoRpaAssistantCommitWorkflowPatch(context.Background(), protoipc.Envelope{Payload: protoipc.EncodeRpaAssistantPatchCommitRequest(request)}); rpcErr == nil || rpcErr.Code != protoipc.ErrorCodeInvalidPayload {
		t.Fatalf("commit invalid payload error=%#v", rpcErr)
	}
}

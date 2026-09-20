package backend

import (
	"context"
	"testing"

	"trace-browser/backend/internal/transport/protoipc"
)

func TestRpaDesignerTrialHandlersRejectMissingIDs(t *testing.T) {
	app := NewApp(t.TempDir())
	_, issueErr := app.handleProtoRpaDesignerTrialPermitIssue(context.Background(), protoipc.Envelope{Payload: protoipc.EncodeRpaDesignerTrialPermitIssueRequest(protoipc.RpaDesignerTrialPermitIssueRequest{})})
	if issueErr == nil || issueErr.Code != protoipc.ErrorCodeInvalidPayload {
		t.Fatalf("missing preflight ID error = %#v", issueErr)
	}
	_, revokeErr := app.handleProtoRpaDesignerTrialPermitRevoke(context.Background(), protoipc.Envelope{Payload: protoipc.EncodeRpaDesignerTrialPermitRevokeRequest(protoipc.RpaDesignerTrialPermitRevokeRequest{})})
	if revokeErr == nil || revokeErr.Code != protoipc.ErrorCodeInvalidPayload {
		t.Fatalf("missing permit ID error = %#v", revokeErr)
	}
}

func TestRpaDesignerInternalModeRejected(t *testing.T) {
	app := NewApp(t.TempDir())
	payload := protoipc.EncodeRpaDesignerRunPreflightRequest(protoipc.RpaDesignerRunPreflightRequest{
		ProfileID: "profile", WorkflowID: "workflow", RunID: "run", RunMode: "designer-plan",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[{"id":"node","type":"delay","label":"node","x":0,"y":0,"config":{}}],"edges":[],"variables":{},"settings":{}}`,
	})
	_, rpcErr := app.handleProtoRpaDesignerRunPreflight(context.Background(), protoipc.Envelope{Payload: payload})
	if rpcErr == nil || rpcErr.Code != "invalid_run_request" {
		t.Fatalf("internal mode error = %#v", rpcErr)
	}
}

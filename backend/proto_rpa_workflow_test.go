package backend

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"trace-browser/backend/internal/database"
	"trace-browser/backend/internal/transport/protoipc"
)

func TestProtoRpaWorkflowRevisionSurvivesSaveAndReload(t *testing.T) {
	db, err := database.NewDB(filepath.Join(t.TempDir(), "workflow-revision.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	app := &App{db: db}
	ctx := context.Background()
	input := protoipc.RpaWorkflowInput{Name: "revision", DefinitionJSON: `{"schemaVersion":1,"nodes":[],"edges":[],"variables":{},"settings":{}}`}
	payload, rpcErr := app.handleProtoRpaWorkflowCreate(ctx, protoipc.Envelope{
		Payload: protoipc.EncodeRpaWorkflowCreateRequest(protoipc.RpaWorkflowCreateRequest{Workflow: input}),
	})
	if rpcErr != nil {
		t.Fatalf("create workflow: %+v", rpcErr)
	}
	created, err := protoipc.DecodeRpaWorkflowResponse(payload)
	if err != nil {
		t.Fatal(err)
	}
	workflow := created.Workflow
	if workflow.WorkflowID == "" || workflow.Revision != 0 {
		t.Fatalf("initial workflow = %+v", workflow)
	}

	// Each save uses the version returned over the actual IPC boundary. Losing
	// the version in a response must not turn the next normal save into a conflict.
	for revision := int64(1); revision <= 3; revision++ {
		input.Remark = fmt.Sprintf("edit %d", revision)
		payload, rpcErr = app.handleProtoRpaWorkflowUpdate(ctx, protoipc.Envelope{
			Payload: protoipc.EncodeRpaWorkflowUpdateRequest(protoipc.RpaWorkflowUpdateRequest{
				WorkflowID: workflow.WorkflowID, Workflow: input,
				ExpectedRevision: workflow.Revision, HasExpectedRevision: true,
			}),
		})
		if rpcErr != nil {
			t.Fatalf("save revision %d: %+v", revision, rpcErr)
		}
		saved, err := protoipc.DecodeRpaWorkflowResponse(payload)
		if err != nil {
			t.Fatal(err)
		}
		workflow = saved.Workflow
		if workflow.Revision != revision {
			t.Fatalf("save returned revision %d; want %d", workflow.Revision, revision)
		}
	}

	payload, rpcErr = app.handleProtoRpaWorkflowList(ctx, protoipc.Envelope{})
	if rpcErr != nil {
		t.Fatalf("reload workflows: %+v", rpcErr)
	}
	listed, err := protoipc.DecodeRpaWorkflowListResponse(payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Workflows) != 1 || listed.Workflows[0].Revision != 3 {
		t.Fatalf("reloaded workflows = %+v", listed.Workflows)
	}

	// A genuinely stale editor must still be rejected and cannot overwrite the
	// persisted workflow. Version propagation must never bypass the CAS check.
	input.Remark = "stale edit"
	_, rpcErr = app.handleProtoRpaWorkflowUpdate(ctx, protoipc.Envelope{
		Payload: protoipc.EncodeRpaWorkflowUpdateRequest(protoipc.RpaWorkflowUpdateRequest{
			WorkflowID: workflow.WorkflowID, Workflow: input,
			ExpectedRevision: 2, HasExpectedRevision: true,
		}),
	})
	if rpcErr == nil || !strings.Contains(rpcErr.Details, "保存冲突") {
		t.Fatalf("stale editor error = %+v; want save conflict", rpcErr)
	}
	persisted, err := app.rpaDAO.GetWorkflow(workflow.WorkflowID)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Revision != 3 || persisted.Remark != "edit 3" {
		t.Fatalf("stale edit changed workflow: %+v", persisted)
	}
}

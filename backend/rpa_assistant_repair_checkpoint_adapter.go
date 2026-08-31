package backend

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"trace-browser/backend/internal/rpa/authorization"
	"trace-browser/backend/internal/rpaassistant/grounding"
	"trace-browser/backend/internal/rpaassistant/repair"
	sharedrpa "trace-browser/shared/rpa"
)

func (a *App) authorizeRpaDesignerRepairResume(ctx context.Context, input RpaDesignerRunInput, prepared rpaPreparedAuthorization) (*RpaDesignerRunResumeContext, error) {
	if a == nil || a.rpaAssistant == nil || a.rpaAssistant.resumeAuth == nil {
		return nil, &authorization.Error{Code: authorization.CodeRepairCheckpointStale, Message: "repair resume authorization is unavailable", Retriable: true}
	}
	claim, err := a.rpaAssistant.resumeAuth.Claim(ctx, input.RepairCheckpointID, input.RepairCheckpointDigest)
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			a.rpaAssistant.resumeAuth.Abort(claim)
		}
	}()
	claim, err = a.rpaAssistant.resumeAuth.BindRun(claim, prepared.snapshot, prepared.assessment, strings.TrimSpace(input.TrialPermitID))
	if err != nil {
		return nil, err
	}
	runStartHash, err := authorization.RunStartHash(prepared.snapshot)
	if err != nil {
		return nil, err
	}
	authorized, err := a.rpaAssistant.resumeAuth.CommitWithPermit(ctx, claim, strings.TrimSpace(input.TrialPermitID), runStartHash)
	if err != nil {
		return nil, err
	}
	committed = true
	encoded, err := json.Marshal(authorized.ResumeState)
	if err != nil {
		return nil, &authorization.Error{Code: authorization.CodeRepairResumeMismatch, Message: "authorized repair resume state could not be decoded", Cause: err}
	}
	var resume RpaDesignerRunResumeContext
	if err := json.Unmarshal(encoded, &resume); err != nil || strings.TrimSpace(resume.CurrentNodeID) == "" {
		return nil, &authorization.Error{Code: authorization.CodeRepairResumeMismatch, Message: "authorized repair resume state is invalid", Cause: err}
	}
	return &resume, nil
}

func (a *App) captureRpaDesignerRepairCheckpoint(ctx context.Context, snapshot authorization.RunStartSnapshot, risk authorization.RiskLevel, node rpaDesignerWorkflowNode, incoming []rpaDesignerWorkflowEdge, nodesByID map[string]rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext, stepIndex int, session rpaDesignerTargetSession) string {
	if a == nil || a.rpaAssistant == nil || a.rpaAssistant.checkpoints == nil || runCtx == nil {
		return ""
	}
	canonicalNode := sharedrpa.WorkflowNode{ID: node.ID, Type: node.Type, Label: node.Label, X: node.X, Y: node.Y, Config: cloneAnyMap(node.Config)}
	nodeHash, err := sharedrpa.NodeHash(canonicalNode)
	if err != nil {
		return ""
	}
	predecessorHashes := map[string]string{}
	for _, edge := range incoming {
		predecessor, ok := nodesByID[edge.Source]
		if !ok {
			continue
		}
		hash, hashErr := sharedrpa.NodeHash(sharedrpa.WorkflowNode{ID: predecessor.ID, Type: predecessor.Type, Label: predecessor.Label, X: predecessor.X, Y: predecessor.Y, Config: cloneAnyMap(predecessor.Config)})
		if hashErr != nil {
			return ""
		}
		predecessorHashes[predecessor.ID] = hash
	}
	runStartHash, err := authorization.RunStartHash(snapshot)
	if err != nil {
		return ""
	}
	groundingService, err := a.rpaAssistantGroundingService()
	if err != nil {
		return ""
	}
	page, err := groundingService.Capture(ctx, grounding.CaptureRequest{ProfileID: snapshot.ProfileID, TargetID: session.Target.Id})
	if err != nil || strings.TrimSpace(page.DOMSignature) == "" {
		return ""
	}
	reserved := map[string]any{}
	for key, value := range runCtx.Variables {
		if strings.HasPrefix(key, "__") {
			reserved[key] = value
		}
	}
	summary, err := a.rpaAssistant.checkpoints.Capture(repair.CheckpointInput{
		RunID: snapshot.RunID, WorkflowID: snapshot.WorkflowID, ExecutionHash: snapshot.ExecutionHash, RunStartHash: runStartHash,
		ProfileID: snapshot.ProfileID, TargetID: session.Target.Id, NodeID: node.ID, NodeHash: nodeHash,
		PredecessorHashes: predecessorHashes, DependencyDigest: snapshot.DependencySnapshotDigest,
		Variables: cloneInterfaceMap(runCtx.Variables), LastOutput: cloneInterfaceMap(runCtx.LastOutput), LastStatus: runCtx.LastOK,
		LoopState: cloneInterfaceMap(reserved), ReservedState: cloneInterfaceMap(reserved), CallStack: append([]string(nil), runCtx.CallStack...),
		PageBindingSignature: page.DOMSignature, RiskLevel: risk, StepIndex: stepIndex, CapturedAt: time.Now().UTC(),
	})
	if err != nil {
		return ""
	}
	return summary.CheckpointID
}

func (a *App) revokeRpaDesignerRepairCheckpoint(checkpointID string) {
	if a != nil && a.rpaAssistant != nil && a.rpaAssistant.checkpoints != nil && strings.TrimSpace(checkpointID) != "" {
		a.rpaAssistant.checkpoints.Revoke(checkpointID)
	}
}

func (a *App) revokeRpaDesignerRepairRun(runID string) {
	if a != nil && a.rpaAssistant != nil && a.rpaAssistant.checkpoints != nil {
		a.rpaAssistant.checkpoints.RevokeRun(runID)
	}
}

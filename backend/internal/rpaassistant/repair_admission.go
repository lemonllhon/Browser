package rpaassistant

import (
	"context"
	"strings"

	"trace-browser/backend/internal/rpa/authorization"
	sharedrpa "trace-browser/shared/rpa"
)

func (o *Orchestrator) AdmitRepair(ctx context.Context, input RepairAdmissionInput) (PatchAdmission, error) {
	if o == nil || input.ValidateBinding == nil {
		return PatchAdmission{}, NewError(CodeInvalidRequest, "Repair admission dependencies are incomplete", false, nil)
	}
	input.SessionID = strings.TrimSpace(input.SessionID)
	input.RequestID = strings.TrimSpace(input.RequestID)
	input.WorkflowID = strings.TrimSpace(input.WorkflowID)
	input.ProfileID = strings.TrimSpace(input.ProfileID)
	input.TargetID = strings.TrimSpace(input.TargetID)
	input.SnapshotID = strings.TrimSpace(input.SnapshotID)
	if input.SessionID == "" || input.RequestID == "" || input.WorkflowID == "" || input.ProfileID == "" || input.TargetID == "" || input.SnapshotID == "" || input.BaseDefinitionHash == "" || input.ScopeID == "" || input.ScopeDigest == "" || input.FailureChainID == "" || input.EvidenceDigest == "" || input.Attempt < 1 || input.Attempt > 2 {
		return PatchAdmission{}, NewError(CodeInvalidRequest, "Repair admission identity is incomplete", false, nil)
	}
	baseHash, err := sharedrpa.DefinitionHash(input.BaseDefinition)
	if err != nil || baseHash != input.BaseDefinitionHash {
		return PatchAdmission{}, NewError(CodeWorkflowStale, "Workflow changed before repair admission", false, err)
	}
	if err := input.ValidateBinding(input.BaseDefinition, input.Patch); err != nil {
		return PatchAdmission{}, err
	}
	snapshot, err := o.context.VerifySnapshot(ctx, input.SnapshotID, input.ProfileID, input.TargetID)
	if err != nil {
		return PatchAdmission{}, contextError(err)
	}
	session := &generationSession{
		request: GenerationRequest{
			SessionID: input.SessionID, RequestID: input.RequestID, WorkflowID: input.WorkflowID,
			ProfileID: input.ProfileID, TargetID: input.TargetID, SnapshotID: input.SnapshotID,
			BaseDefinition: input.BaseDefinition, BaseDefinitionHash: input.BaseDefinitionHash,
		},
		snapshot: snapshot,
	}
	evaluation, resolved, risk, err := o.evaluate(ctx, session, input.Patch)
	if err != nil {
		return PatchAdmission{}, err
	}
	preview := buildPreview(input.BaseDefinition, evaluation, input.Patch, risk)
	if !preview.ApplyEnabled {
		if risk.Level == authorization.RiskProhibited {
			return PatchAdmission{}, NewError(CodePolicyProhibited, "Repair patch contains a prohibited effect", false, nil)
		}
		return PatchAdmission{}, NewError(CodePatchValidation, "Repair patch failed strict validation", false, nil)
	}
	if _, err := o.context.VerifySnapshot(ctx, input.SnapshotID, input.ProfileID, input.TargetID); err != nil {
		return PatchAdmission{}, contextError(err)
	}
	admission := PatchAdmission{
		PatchAdmissionSummary: PatchAdmissionSummary{
			SchemaVersion: SchemaVersion, SessionID: input.SessionID, RequestID: input.RequestID, WorkflowID: input.WorkflowID,
			BaseDefinitionHash: input.BaseDefinitionHash, DefinitionHash: evaluation.DefinitionHash, ExecutionHash: evaluation.ExecutionHash,
			SnapshotID: input.SnapshotID, CatalogHash: o.catalog.Hash(), CatalogVersion: sharedrpa.CatalogVersion,
			PromptVersion: "workflow-repair.v1", ProviderVersion: input.ProviderVersion,
			RepairScopeID: input.ScopeID, RepairScopeDigest: input.ScopeDigest, FailureChainID: input.FailureChainID,
			RepairEvidenceDigest: input.EvidenceDigest, RepairAttempt: input.Attempt, Preview: preview,
		},
		Patch: input.Patch, BaseDefinition: input.BaseDefinition, PreviewDefinition: evaluation.Definition, Bindings: resolved,
		ProfileID: input.ProfileID, TargetID: input.TargetID, SnapshotURL: snapshot.URL,
	}
	revalidate := func(commitCtx context.Context, candidate PatchAdmission, current sharedrpa.WorkflowDefinition) (CommitResult, error) {
		if candidate.RepairScopeID != input.ScopeID || candidate.RepairScopeDigest != input.ScopeDigest || candidate.FailureChainID != input.FailureChainID || candidate.RepairEvidenceDigest != input.EvidenceDigest || candidate.RepairAttempt != input.Attempt {
			return CommitResult{}, NewError(CodeAdmissionRejected, "Repair admission binding changed", false, nil)
		}
		if err := input.ValidateBinding(current, candidate.Patch); err != nil {
			return CommitResult{}, err
		}
		return o.revalidate(commitCtx, candidate, current)
	}
	return o.admissions.Create(AdmissionDraft{PatchAdmission: admission, Revalidate: revalidate})
}

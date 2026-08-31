package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"trace-browser/backend/internal/rpaassistant"
	"trace-browser/backend/internal/rpaassistant/grounding"
	"trace-browser/backend/internal/rpaassistant/repair"
	"trace-browser/backend/internal/rpaassistant/store"
	"trace-browser/backend/internal/transport/protoipc"
	sharedrpa "trace-browser/shared/rpa"
)

func registerProtoRpaAssistantGenerationHandlers(app *App, dispatcher *protoipc.Dispatcher) {
	dispatcher.Register(protoipc.MethodRpaAssistantGenerationStart, app.handleProtoRpaAssistantGenerationStart)
	dispatcher.Register(protoipc.MethodRpaAssistantClarificationSubmit, app.handleProtoRpaAssistantClarificationSubmit)
	dispatcher.Register(protoipc.MethodRpaAssistantGenerationCancel, app.handleProtoRpaAssistantGenerationCancel)
	dispatcher.Register(protoipc.MethodRpaAssistantPatchValidate, app.handleProtoRpaAssistantPatchValidate)
	dispatcher.Register(protoipc.MethodRpaAssistantCommitWorkflowPatch, app.handleProtoRpaAssistantCommitWorkflowPatch)
	dispatcher.Register(protoipc.MethodRpaAssistantCommittedResultGet, app.handleProtoRpaAssistantCommittedResultGet)
	dispatcher.Register(protoipc.MethodRpaAssistantAdmissionRevoke, app.handleProtoRpaAssistantAdmissionRevoke)
	dispatcher.Register(protoipc.MethodRpaAssistantSessionClose, app.handleProtoRpaAssistantSessionClose)
	dispatcher.Register(protoipc.MethodRpaAssistantScreenshotAuthorizationIssue, app.handleProtoRpaAssistantScreenshotAuthorizationIssue)
	dispatcher.Register(protoipc.MethodRpaAssistantScreenshotAuthorizationRevoke, app.handleProtoRpaAssistantScreenshotAuthorizationRevoke)
	dispatcher.Register(protoipc.MethodRpaAssistantAttachmentUpload, app.handleProtoRpaAssistantAttachmentUpload)
	dispatcher.Register(protoipc.MethodRpaAssistantAttachmentList, app.handleProtoRpaAssistantAttachmentList)
	dispatcher.Register(protoipc.MethodRpaAssistantConversationAppend, app.handleProtoRpaAssistantConversationAppend)
	dispatcher.Register(protoipc.MethodRpaAssistantConversationList, app.handleProtoRpaAssistantConversationList)
	dispatcher.Register(protoipc.MethodRpaAssistantImageAuthorizationIssue, app.handleProtoRpaAssistantImageAuthorizationIssue)
	dispatcher.Register(protoipc.MethodRpaAssistantImageAuthorizationRevoke, app.handleProtoRpaAssistantImageAuthorizationRevoke)
}

func (a *App) handleProtoRpaAssistantGenerationStart(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantGenerationStartRequest(request.Payload)
	if err != nil {
		return nil, protoRpaAssistantInvalidPayload("Workflow generation request is invalid.")
	}
	definition, err := sharedrpa.ParseDefinitionJSON([]byte(input.BaseDefinitionJSON), sharedrpa.DefaultLimits())
	if err != nil {
		return nil, protoRpaAssistantInvalidPayload("Workflow generation definition is invalid.")
	}
	if a == nil || a.rpaAssistant == nil {
		return nil, protoRpaAssistantError(newRpaAssistantError("assistant_unavailable", "Workflow assistant is unavailable.", true, nil))
	}
	redactedPrompt, _ := grounding.RedactValue(input.Prompt, grounding.Policy{}, nil)
	redactedPromptText, _ := redactedPrompt.(string)
	a.appendRpaAssistantAudit(store.AssistantEventRecord{
		SessionID: input.SessionID, RequestID: input.RequestID, GlobalSequence: 1, EventType: "request", Stage: "generation_started",
		RedactedUserText: redactedPromptText, WorkflowID: input.WorkflowID, CreatedAt: time.Now().UTC(),
	})
	err = a.rpaAssistant.startGeneration(rpaassistant.GenerationRequest{
		SessionID: input.SessionID, RequestID: input.RequestID, WorkflowID: input.WorkflowID,
		ProfileID: input.ProfileID, TargetID: input.TargetID, SnapshotID: input.SnapshotID,
		Prompt: input.Prompt, Mode: input.Mode, SelectedNodeIDs: input.SelectedNodeIDs,
		BaseDefinition: definition, BaseDefinitionHash: input.BaseDefinitionHash,
		ContextPolicy: rpaassistant.ContextPolicy{
			IncludePage: input.IncludePage, IncludeSelectedGraph: input.IncludeSelectedGraph, IncludeScreenshot: input.IncludeScreenshot,
		},
		ScreenshotAuthorizationID: input.ScreenshotAuthorizationID,
		ImageAuthorizationID:      input.ImageAuthorizationID,
	})
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return protoipc.EncodeRpaAssistantOperationAccepted(protoipc.RpaAssistantOperationAccepted{SessionID: input.SessionID, RequestID: input.RequestID, Accepted: true}), nil
}

func (a *App) handleProtoRpaAssistantClarificationSubmit(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantClarificationSubmitRequest(request.Payload)
	if err != nil || len(input.AnswersJSON) > 64*1024 {
		return nil, protoRpaAssistantInvalidPayload("Clarification request is invalid.")
	}
	var answers []rpaassistant.ClarificationAnswer
	if err := decodeStrictAssistantJSON([]byte(input.AnswersJSON), &answers); err != nil {
		return nil, protoRpaAssistantInvalidPayload("Clarification answers are invalid.")
	}
	if a == nil || a.rpaAssistant == nil {
		return nil, protoRpaAssistantError(newRpaAssistantError("assistant_unavailable", "Workflow assistant is unavailable.", true, nil))
	}
	err = a.rpaAssistant.submitClarification(rpaassistant.ClarificationSubmission{
		SessionID: input.SessionID, RequestID: input.RequestID, ForRequestID: input.ForRequestID,
		Round: int(input.Round), Answers: answers,
	})
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return protoipc.EncodeRpaAssistantOperationAccepted(protoipc.RpaAssistantOperationAccepted{SessionID: input.SessionID, RequestID: input.RequestID, Accepted: true}), nil
}

func (a *App) handleProtoRpaAssistantGenerationCancel(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantGenerationCancelRequest(request.Payload)
	if err != nil || input.SessionID == "" || input.RequestID == "" {
		return nil, protoRpaAssistantInvalidPayload("Generation cancellation request is invalid.")
	}
	service, err := a.rpaAssistant.generationService()
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	accepted := service.Cancel(input.SessionID, input.RequestID)
	return protoipc.EncodeRpaAssistantOperationAccepted(protoipc.RpaAssistantOperationAccepted{SessionID: input.SessionID, RequestID: input.RequestID, Accepted: accepted}), nil
}

func (a *App) handleProtoRpaAssistantPatchValidate(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, definition, service, rpcErr := a.decodePatchCommitRequest(request)
	if rpcErr != nil {
		return nil, rpcErr
	}
	result, err := service.ValidateAdmission(ctx, rpaassistant.CommitRequest{AdmissionID: input.AdmissionID, WorkflowID: input.WorkflowID, CurrentDefinition: definition})
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return encodeAssistantJSONResponse(result)
}

func (a *App) handleProtoRpaAssistantCommitWorkflowPatch(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, definition, service, rpcErr := a.decodePatchCommitRequest(request)
	if rpcErr != nil {
		return nil, rpcErr
	}
	summary, _ := service.AdmissionSummary(input.AdmissionID)
	result, err := service.Commit(ctx, rpaassistant.CommitRequest{AdmissionID: input.AdmissionID, WorkflowID: input.WorkflowID, CurrentDefinition: definition})
	if err != nil {
		a.appendRpaAssistantAdmissionDecision(summary, "commit_rejected", repairCommitReason(err), "")
		if repairService, repairErr := a.rpaAssistant.repairService(); repairErr == nil && repairService.OwnsAdmission(input.AdmissionID) {
			if dispositionErr := repairService.RecordAdmissionDisposition(context.Background(), input.AdmissionID, repair.DispositionCommitRejected, repairCommitReason(err)); dispositionErr != nil {
				return nil, protoRpaAssistantError(dispositionErr)
			}
		}
		return nil, protoRpaAssistantError(err)
	}
	a.appendRpaAssistantAdmissionDecision(summary, "committed", "", result.DefinitionHash)
	if repairService, repairErr := a.rpaAssistant.repairService(); repairErr == nil && repairService.OwnsAdmission(input.AdmissionID) {
		recovery, finalizeErr := repairService.FinalizeCommittedAdmission(ctx, input.AdmissionID, result)
		if finalizeErr != nil {
			return nil, protoRpaAssistantError(finalizeErr)
		}
		result.RepairRecovery = repairRecoveryToAssistant(recovery)
	}
	return encodeAssistantJSONResponse(result)
}

func (a *App) handleProtoRpaAssistantCommittedResultGet(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantAdmissionRequest(request.Payload)
	if err != nil || strings.TrimSpace(input.AdmissionID) == "" {
		return nil, protoRpaAssistantInvalidPayload("Committed result request is invalid.")
	}
	service, err := a.rpaAssistant.generationService()
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	result, err := service.GetCommitted(input.AdmissionID)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	if repairService, repairErr := a.rpaAssistant.repairService(); repairErr == nil {
		if recovery, ok := repairService.CommittedRecovery(input.AdmissionID); ok {
			result.RepairRecovery = repairRecoveryToAssistant(recovery)
		} else if repairService.OwnsAdmission(input.AdmissionID) {
			recovery, finalizeErr := repairService.FinalizeCommittedAdmission(context.Background(), input.AdmissionID, result)
			if finalizeErr != nil {
				return nil, protoRpaAssistantError(finalizeErr)
			}
			result.RepairRecovery = repairRecoveryToAssistant(recovery)
		}
	}
	return encodeAssistantJSONResponse(result)
}

func (a *App) handleProtoRpaAssistantAdmissionRevoke(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantAdmissionRequest(request.Payload)
	if err != nil || strings.TrimSpace(input.AdmissionID) == "" {
		return nil, protoRpaAssistantInvalidPayload("Admission revoke request is invalid.")
	}
	reason := rpaassistant.RevokeReason(strings.TrimSpace(input.Reason))
	if reason == "" {
		reason = rpaassistant.RevokeDiscard
	}
	if !validAdmissionRevokeReason(reason) {
		return nil, protoRpaAssistantInvalidPayload("Admission revoke reason is invalid.")
	}
	service, err := a.rpaAssistant.generationService()
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	summary, _ := service.AdmissionSummary(input.AdmissionID)
	if err := service.RevokeAdmission(input.AdmissionID, reason); err != nil {
		return nil, protoRpaAssistantError(err)
	}
	a.appendRpaAssistantAdmissionDecision(summary, "discarded", string(reason), "")
	if repairService, repairErr := a.rpaAssistant.repairService(); repairErr == nil && repairService.OwnsAdmission(input.AdmissionID) {
		if err := repairService.RecordAdmissionDisposition(context.Background(), input.AdmissionID, repair.DispositionDiscarded, string(reason)); err != nil {
			return nil, protoRpaAssistantError(err)
		}
	}
	return protoipc.EncodeRpaAssistantOperationAccepted(protoipc.RpaAssistantOperationAccepted{Accepted: true}), nil
}

func (a *App) appendRpaAssistantAdmissionDecision(summary rpaassistant.PatchAdmissionSummary, decision, reason, definitionHash string) {
	if summary.SessionID == "" || summary.RequestID == "" {
		return
	}
	sequence := uint64(1<<63 - 2)
	if decision == "committed" {
		sequence++
	}
	a.appendRpaAssistantAudit(store.AssistantEventRecord{
		SessionID: summary.SessionID, RequestID: summary.RequestID, GlobalSequence: sequence,
		EventType: "decision", Stage: decision, Payload: map[string]any{"decision": decision, "reason": reason},
		Decision: decision, WorkflowID: summary.WorkflowID, DefinitionHash: definitionHash, CreatedAt: time.Now().UTC(),
	})
}

func repairRecoveryToAssistant(input repair.PostCommitResult) *rpaassistant.RepairRecovery {
	return &rpaassistant.RepairRecovery{
		DefaultRecovery: input.DefaultRecovery, ResumeSafe: input.ResumeEligibility.Safe,
		ResumeReasons: append([]string(nil), input.ResumeEligibility.Reasons...),
		CheckpointID:  input.CheckpointID, CheckpointDigest: input.CheckpointDigest, StateDigest: input.StateDigest,
	}
}

func repairCommitReason(err error) string {
	var assistantErr *rpaassistant.Error
	if errors.As(err, &assistantErr) {
		return string(assistantErr.Code)
	}
	return "commit_rejected"
}

func (a *App) handleProtoRpaAssistantSessionClose(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantSessionRequest(request.Payload)
	if err != nil || strings.TrimSpace(input.SessionID) == "" {
		return nil, protoRpaAssistantInvalidPayload("Assistant session close request is invalid.")
	}
	service, err := a.rpaAssistant.generationService()
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	service.CloseSession(input.SessionID)
	a.revokeRpaAssistantRepairSession(input.SessionID)
	return protoipc.EncodeRpaAssistantOperationAccepted(protoipc.RpaAssistantOperationAccepted{SessionID: input.SessionID, Accepted: true}), nil
}

func (a *App) handleProtoRpaAssistantScreenshotAuthorizationIssue(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantScreenshotAuthorizationRequest(request.Payload)
	if err != nil || a == nil || a.rpaAssistant == nil || a.rpaAssistant.screenshots == nil {
		return nil, protoRpaAssistantInvalidPayload("Screenshot authorization request is invalid.")
	}
	authorization, err := a.rpaAssistant.screenshots.Issue(input.RequestID, input.SnapshotID)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return encodeAssistantJSONResponse(authorization)
}

func (a *App) handleProtoRpaAssistantScreenshotAuthorizationRevoke(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantScreenshotAuthorizationRequest(request.Payload)
	if err != nil || strings.TrimSpace(input.AuthorizationID) == "" || a == nil || a.rpaAssistant == nil || a.rpaAssistant.screenshots == nil {
		return nil, protoRpaAssistantInvalidPayload("Screenshot authorization revoke request is invalid.")
	}
	accepted := a.rpaAssistant.screenshots.Revoke(input.AuthorizationID)
	return protoipc.EncodeRpaAssistantOperationAccepted(protoipc.RpaAssistantOperationAccepted{RequestID: input.RequestID, Accepted: accepted}), nil
}

func (a *App) decodePatchCommitRequest(request protoipc.Envelope) (protoipc.RpaAssistantPatchCommitRequest, sharedrpa.WorkflowDefinition, *rpaassistant.Orchestrator, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantPatchCommitRequest(request.Payload)
	if err != nil || strings.TrimSpace(input.AdmissionID) == "" || strings.TrimSpace(input.WorkflowID) == "" {
		return protoipc.RpaAssistantPatchCommitRequest{}, sharedrpa.WorkflowDefinition{}, nil, protoRpaAssistantInvalidPayload("Patch commit request is invalid.")
	}
	definition, err := sharedrpa.ParseDefinitionJSON([]byte(input.CurrentDefinitionJSON), sharedrpa.DefaultLimits())
	if err != nil {
		return protoipc.RpaAssistantPatchCommitRequest{}, sharedrpa.WorkflowDefinition{}, nil, protoRpaAssistantInvalidPayload("Current workflow definition is invalid.")
	}
	if a == nil || a.rpaAssistant == nil {
		return protoipc.RpaAssistantPatchCommitRequest{}, sharedrpa.WorkflowDefinition{}, nil, protoRpaAssistantError(newRpaAssistantError("assistant_unavailable", "Workflow assistant is unavailable.", true, nil))
	}
	service, err := a.rpaAssistant.generationService()
	if err != nil {
		return protoipc.RpaAssistantPatchCommitRequest{}, sharedrpa.WorkflowDefinition{}, nil, protoRpaAssistantError(err)
	}
	return input, definition, service, nil
}

func encodeAssistantJSONResponse(value any) ([]byte, *protoipc.RPCError) {
	payload, err := json.Marshal(value)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return protoipc.EncodeRpaAssistantJSONResponse(protoipc.RpaAssistantJSONResponse{SchemaVersion: rpaassistant.SchemaVersion, JSON: string(payload)}), nil
}

func decodeStrictAssistantJSON(raw []byte, value any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("assistant JSON contains a trailing value")
		}
		return err
	}
	return nil
}

func validAdmissionRevokeReason(reason rpaassistant.RevokeReason) bool {
	switch reason {
	case rpaassistant.RevokeDiscard, rpaassistant.RevokeWorkflowClosed, rpaassistant.RevokeSessionClosed, rpaassistant.RevokeProviderChange, rpaassistant.RevokeRequestCancel, rpaassistant.RevokeShutdown:
		return true
	default:
		return false
	}
}

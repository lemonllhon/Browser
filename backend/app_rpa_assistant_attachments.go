package backend

import (
	"context"
	"strings"

	"trace-browser/backend/internal/rpaassistant"
	"trace-browser/backend/internal/rpaassistant/providersettings"
	"trace-browser/backend/internal/rpaassistant/store"
	"trace-browser/backend/internal/transport/protoipc"
)

func (r *rpaAssistantRuntime) attachmentService(ctx context.Context) (*rpaassistant.AttachmentService, error) {
	if r == nil {
		return nil, newRpaAssistantError("assistant_attachments_unavailable", "Assistant attachments are unavailable.", true, nil)
	}
	if err := r.ensureOpen(ctx); err != nil {
		return nil, err
	}
	r.mu.RLock()
	attachments := r.attachments
	r.mu.RUnlock()
	if attachments == nil {
		return nil, newRpaAssistantError("assistant_attachments_unavailable", "Assistant attachments are unavailable.", true, nil)
	}
	return attachments, nil
}

func (a *App) handleProtoRpaAssistantAttachmentUpload(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantAttachmentUploadRequest(request.Payload)
	if err != nil {
		return nil, protoRpaAssistantInvalidPayload("Assistant attachment upload is invalid.")
	}
	defer input.Zero()
	if len(input.ImageBytes) == 0 || len(input.ImageBytes) > store.MaxAttachmentBytes || strings.TrimSpace(input.SessionID) == "" || strings.TrimSpace(input.WorkflowID) == "" {
		return nil, protoRpaAssistantInvalidPayload("Assistant attachment exceeds its request limit.")
	}
	policy, policyErr := a.rpaAssistantImagePolicy(ctx)
	if policyErr != nil {
		return nil, protoRpaAssistantError(policyErr)
	}
	if policy == providersettings.ScreenshotPolicyNever {
		return nil, protoRpaAssistantError(providersettings.ErrScreenshotDisabled)
	}
	service, err := a.rpaAssistant.attachmentService(ctx)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	attachment, err := service.AddImage(ctx, rpaassistant.AttachmentInput{
		SessionID: input.SessionID, WorkflowID: input.WorkflowID, SourceKind: input.SourceKind,
		DisplayName: input.DisplayName, MIME: input.MIME, Bytes: input.ImageBytes,
	})
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return encodeAssistantJSONResponse(attachment)
}

func (a *App) handleProtoRpaAssistantAttachmentList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantAttachmentRequest(request.Payload)
	if err != nil || strings.TrimSpace(input.SessionID) == "" || strings.TrimSpace(input.WorkflowID) == "" {
		return nil, protoRpaAssistantInvalidPayload("Assistant attachment list request is invalid.")
	}
	service, err := a.rpaAssistant.attachmentService(ctx)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	if err := service.ValidateWorkflow(ctx, input.SessionID, input.WorkflowID); err != nil {
		return nil, protoRpaAssistantError(err)
	}
	attachments, err := service.ListAttachments(ctx, input.SessionID)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return encodeAssistantJSONResponse(attachments)
}

func (a *App) handleProtoRpaAssistantConversationAppend(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantConversationAppendRequest(request.Payload)
	if err != nil || strings.TrimSpace(input.SessionID) == "" || strings.TrimSpace(input.WorkflowID) == "" || len(input.Text) == 0 || len(input.Text) > store.MaxSessionTextBytes {
		return nil, protoRpaAssistantInvalidPayload("Assistant conversation message is invalid.")
	}
	if len(input.AttachmentIDs) > 0 {
		policy, policyErr := a.rpaAssistantImagePolicy(ctx)
		if policyErr != nil {
			return nil, protoRpaAssistantError(policyErr)
		}
		if policy == providersettings.ScreenshotPolicyNever {
			return nil, protoRpaAssistantError(providersettings.ErrScreenshotDisabled)
		}
	}
	service, err := a.rpaAssistant.attachmentService(ctx)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	message, err := service.AppendMessage(ctx, rpaassistant.ConversationMessage{
		SessionID: input.SessionID, WorkflowID: input.WorkflowID, Role: input.Role, RequestKind: input.RequestKind, Text: input.Text, AttachmentIDs: input.AttachmentIDs,
	})
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return encodeAssistantJSONResponse(message)
}

func (a *App) handleProtoRpaAssistantConversationList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantAttachmentRequest(request.Payload)
	if err != nil || strings.TrimSpace(input.SessionID) == "" || strings.TrimSpace(input.WorkflowID) == "" {
		return nil, protoRpaAssistantInvalidPayload("Assistant conversation list request is invalid.")
	}
	service, err := a.rpaAssistant.attachmentService(ctx)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	if err := service.ValidateWorkflow(ctx, input.SessionID, input.WorkflowID); err != nil {
		return nil, protoRpaAssistantError(err)
	}
	messages, err := service.ListMessages(ctx, input.SessionID)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return encodeAssistantJSONResponse(messages)
}

func (a *App) handleProtoRpaAssistantImageAuthorizationIssue(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantImageAuthorizationRequest(request.Payload)
	if err != nil || strings.TrimSpace(input.SessionID) == "" || strings.TrimSpace(input.WorkflowID) == "" || strings.TrimSpace(input.RequestID) == "" || a == nil || a.rpaAssistant == nil || a.rpaAssistant.screenshots == nil {
		return nil, protoRpaAssistantInvalidPayload("Image authorization request is invalid.")
	}
	policy, err := a.rpaAssistantImagePolicy(ctx)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	if policy == providersettings.ScreenshotPolicyNever {
		return nil, protoRpaAssistantError(providersettings.ErrScreenshotDisabled)
	}
	includeScreenshot := input.IncludeScreenshot || policy == providersettings.ScreenshotPolicyAlways && strings.TrimSpace(input.SnapshotID) != ""
	snapshotID := ""
	if includeScreenshot {
		snapshotID = input.SnapshotID
	}
	authorization, err := a.rpaAssistant.screenshots.IssueWorkflowImages(ctx, input.RequestID, input.SessionID, input.WorkflowID, snapshotID, input.AttachmentIDs)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return encodeAssistantJSONResponse(authorization)
}

func (a *App) handleProtoRpaAssistantImageAuthorizationRevoke(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantImageAuthorizationRequest(request.Payload)
	if err != nil || strings.TrimSpace(input.AuthorizationID) == "" || a == nil || a.rpaAssistant == nil || a.rpaAssistant.screenshots == nil {
		return nil, protoRpaAssistantInvalidPayload("Image authorization revoke request is invalid.")
	}
	accepted := a.rpaAssistant.screenshots.Revoke(input.AuthorizationID)
	return protoipc.EncodeRpaAssistantOperationAccepted(protoipc.RpaAssistantOperationAccepted{SessionID: input.SessionID, RequestID: input.RequestID, Accepted: accepted}), nil
}

func (a *App) rpaAssistantImagePolicy(ctx context.Context) (providersettings.ScreenshotPolicy, error) {
	if a == nil || a.rpaAssistant == nil {
		return "", newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, nil)
	}
	if err := a.rpaAssistant.ensureOpen(ctx); err != nil {
		return "", err
	}
	service, err := a.rpaAssistant.service()
	if err != nil {
		return "", err
	}
	snapshot, err := service.Snapshot(ctx)
	return snapshot.ScreenshotPolicy, err
}

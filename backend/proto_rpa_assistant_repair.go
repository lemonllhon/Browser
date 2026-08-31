package backend

import (
	"context"
	"strings"
	"time"

	"trace-browser/backend/internal/rpaassistant/store"
	"trace-browser/backend/internal/transport/protoipc"
)

func registerProtoRpaAssistantRepairHandlers(app *App, dispatcher *protoipc.Dispatcher) {
	dispatcher.Register(protoipc.MethodRpaAssistantRepairPreview, app.handleProtoRpaAssistantRepairPreview)
	dispatcher.Register(protoipc.MethodRpaAssistantRepairStart, app.handleProtoRpaAssistantRepairStart)
	dispatcher.Register(protoipc.MethodRpaAssistantRepairCancel, app.handleProtoRpaAssistantRepairCancel)
	dispatcher.Register(protoipc.MethodRpaAssistantRepairCheckpointGet, app.handleProtoRpaAssistantRepairCheckpointGet)
	dispatcher.Register(protoipc.MethodRpaAssistantSessionList, app.handleProtoRpaAssistantSessionList)
	dispatcher.Register(protoipc.MethodRpaAssistantSessionLoad, app.handleProtoRpaAssistantSessionLoad)
	dispatcher.Register(protoipc.MethodRpaAssistantSessionClear, app.handleProtoRpaAssistantSessionClear)
	dispatcher.Register(protoipc.MethodRpaAssistantDowngradePurge, app.handleProtoRpaAssistantDowngradePurge)
}

func (a *App) handleProtoRpaAssistantRepairPreview(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantRepairPreviewRequest(request.Payload)
	if err != nil || strings.TrimSpace(input.SessionID) == "" || strings.TrimSpace(input.RequestID) == "" || strings.TrimSpace(input.WorkflowID) == "" || strings.TrimSpace(input.RunID) == "" || strings.TrimSpace(input.BaseDefinitionJSON) == "" {
		return nil, protoRpaAssistantInvalidPayload("Repair preview request is invalid.")
	}
	preview, err := a.RpaAssistantRepairPreview(ctx, input)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return encodeAssistantJSONResponse(preview)
}

func (a *App) handleProtoRpaAssistantRepairStart(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantRepairStartRequest(request.Payload)
	if err != nil || strings.TrimSpace(input.SessionID) == "" || strings.TrimSpace(input.RequestID) == "" || strings.TrimSpace(input.ScopeID) == "" || strings.TrimSpace(input.ScopeDigest) == "" || strings.TrimSpace(input.BaseDefinitionJSON) == "" {
		return nil, protoRpaAssistantInvalidPayload("Repair start request is invalid.")
	}
	if err := a.RpaAssistantRepairStart(input); err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return protoipc.EncodeRpaAssistantOperationAccepted(protoipc.RpaAssistantOperationAccepted{SessionID: input.SessionID, RequestID: input.RequestID, Accepted: true}), nil
}

func (a *App) handleProtoRpaAssistantRepairCancel(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantRepairCancelRequest(request.Payload)
	if err != nil || strings.TrimSpace(input.SessionID) == "" || strings.TrimSpace(input.RequestID) == "" || a == nil || a.rpaAssistant == nil {
		return nil, protoRpaAssistantInvalidPayload("Repair cancellation request is invalid.")
	}
	accepted := a.rpaAssistant.cancelRepair(input.SessionID, input.RequestID)
	return protoipc.EncodeRpaAssistantOperationAccepted(protoipc.RpaAssistantOperationAccepted{SessionID: input.SessionID, RequestID: input.RequestID, Accepted: accepted}), nil
}

func (a *App) handleProtoRpaAssistantRepairCheckpointGet(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantRepairCheckpointRequest(request.Payload)
	if err != nil || strings.TrimSpace(input.CheckpointID) == "" || strings.TrimSpace(input.CheckpointDigest) == "" || strings.TrimSpace(input.ProfileID) == "" || strings.TrimSpace(input.TargetID) == "" || a == nil || a.rpaAssistant == nil || a.rpaAssistant.checkpoints == nil {
		return nil, protoRpaAssistantInvalidPayload("Repair checkpoint request is invalid.")
	}
	summary, err := a.rpaAssistant.checkpoints.Validate(input.CheckpointID, input.CheckpointDigest, input.ProfileID, input.TargetID, time.Now().UTC())
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return encodeAssistantJSONResponse(summary)
}

func (a *App) handleProtoRpaAssistantSessionList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantSessionListRequest(request.Payload)
	if err != nil {
		return nil, protoRpaAssistantInvalidPayload("Assistant session list request is invalid.")
	}
	var before time.Time
	if strings.TrimSpace(input.Before) != "" {
		before, err = time.Parse(time.RFC3339Nano, input.Before)
		if err != nil {
			return nil, protoRpaAssistantInvalidPayload("Assistant session cursor is invalid.")
		}
	}
	sessions, err := a.rpaAssistant.sessionStore()
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	page, err := sessions.ListSessions(ctx, store.SessionQuery{Before: before, Limit: int(input.Limit)})
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return encodeAssistantJSONResponse(page)
}

func (a *App) handleProtoRpaAssistantSessionLoad(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantSessionLoadRequest(request.Payload)
	if err != nil || strings.TrimSpace(input.SessionID) == "" {
		return nil, protoRpaAssistantInvalidPayload("Assistant session load request is invalid.")
	}
	sessions, err := a.rpaAssistant.sessionStore()
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	session, err := sessions.LoadSession(ctx, input.SessionID)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return encodeAssistantJSONResponse(session)
}

func (a *App) handleProtoRpaAssistantSessionClear(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantSessionClearRequest(request.Payload)
	if err != nil || !input.Confirmed {
		return nil, protoRpaAssistantInvalidPayload("Assistant history clear requires confirmation.")
	}
	sessions, err := a.rpaAssistant.sessionStore()
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	result, err := sessions.ClearSessions(ctx)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	if a.rpaAssistant.attachments != nil {
		a.rpaAssistant.attachments.ClearMemory()
	}
	return encodeAssistantJSONResponse(result)
}

func (a *App) handleProtoRpaAssistantDowngradePurge(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantDowngradePurgeRequest(request.Payload)
	if err != nil || input.Confirmation != store.DowngradePurgeConfirmation || a == nil || a.rpaAssistant == nil || a.rpaAssistant.maintenance == nil {
		return nil, protoRpaAssistantInvalidPayload("Downgrade purge requires exact confirmation.")
	}
	result, err := a.rpaAssistant.maintenance.PurgeForDowngrade(ctx, input.Confirmation)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return encodeAssistantJSONResponse(result)
}

package backend

import (
	"context"
	"encoding/json"

	rpaassistant "trace-browser/backend/internal/rpaassistant"
	"trace-browser/backend/internal/rpaassistant/grounding"
	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/providersettings"
	"trace-browser/backend/internal/transport/protoipc"
)

func registerProtoRpaAssistantHandlers(app *App, dispatcher *protoipc.Dispatcher) {
	if app == nil || dispatcher == nil {
		return
	}
	dispatcher.Register(protoipc.MethodRpaAssistantProviderSettingsGet, app.handleProtoRpaAssistantProviderSettingsGet)
	dispatcher.Register(protoipc.MethodRpaAssistantProviderSettingsSave, app.handleProtoRpaAssistantProviderSettingsSave)
	dispatcher.Register(protoipc.MethodRpaAssistantProviderKeyReplace, app.handleProtoRpaAssistantProviderKeyReplace)
	dispatcher.Register(protoipc.MethodRpaAssistantProviderKeyDelete, app.handleProtoRpaAssistantProviderKeyDelete)
	dispatcher.Register(protoipc.MethodRpaAssistantProviderDiscoveryStart, app.handleProtoRpaAssistantProviderDiscoveryStart)
	dispatcher.Register(protoipc.MethodRpaAssistantProviderDiscoveryCancel, app.handleProtoRpaAssistantProviderDiscoveryCancel)
	dispatcher.Register(protoipc.MethodRpaAssistantCapabilityTestStart, app.handleProtoRpaAssistantCapabilityTestStart)
	dispatcher.Register(protoipc.MethodRpaAssistantCapabilityTestCancel, app.handleProtoRpaAssistantCapabilityTestCancel)
	dispatcher.Register(protoipc.MethodRpaAssistantPageContextCapture, app.handleProtoRpaAssistantPageContextCapture)
	dispatcher.Register(protoipc.MethodRpaAssistantPageContextRefresh, app.handleProtoRpaAssistantPageContextRefresh)
	dispatcher.Register(protoipc.MethodRpaAssistantPageContextCancel, app.handleProtoRpaAssistantPageContextCancel)
	dispatcher.Register(protoipc.MethodRpaAssistantUserPickConsume, app.handleProtoRpaAssistantUserPickConsume)
	registerProtoRpaAssistantGenerationHandlers(app, dispatcher)
	registerProtoRpaAssistantRepairHandlers(app, dispatcher)
}

func (a *App) handleProtoRpaAssistantProviderSettingsGet(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	var snapshot providersettings.ProviderSnapshot
	err := a.rpaAssistant.withService(ctx, request.RequestID, func(operationCtx context.Context, service rpaAssistantSettingsService) error {
		var err error
		snapshot, err = service.Snapshot(operationCtx)
		return err
	})
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return protoipc.EncodeRpaAssistantProviderSnapshot(providerSnapshotToProto(snapshot)), nil
}

func (a *App) handleProtoRpaAssistantProviderSettingsSave(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantProviderSettingsSaveRequest(request.Payload)
	if err != nil {
		return nil, protoRpaAssistantInvalidPayload("Provider settings request is invalid.")
	}
	var snapshot providersettings.ProviderSnapshot
	err = a.rpaAssistant.withService(ctx, request.RequestID, func(operationCtx context.Context, service rpaAssistantSettingsService) error {
		var err error
		snapshot, err = service.SaveMetadata(operationCtx, input.ExpectedRevision, providersettings.MetadataInput{
			ServiceURL:                   input.ServiceURL,
			Protocol:                     provider.Protocol(input.Protocol),
			Model:                        input.Model,
			Endpoints:                    endpointSetFromProto(input.Endpoints),
			ScreenshotPolicy:             providersettings.ScreenshotPolicy(input.ScreenshotPolicy),
			ConversationRetentionEnabled: input.ConversationRetentionEnabled,
			ConversationRetentionDays:    int(input.ConversationRetentionDays),
			RetentionDisableConfirmed:    input.RetentionDisableConfirmed,
		})
		return err
	})
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	a.rpaAssistant.providerChanged()
	return protoipc.EncodeRpaAssistantProviderSnapshot(providerSnapshotToProto(snapshot)), nil
}

func (a *App) handleProtoRpaAssistantProviderKeyReplace(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	defer request.Zero()
	input, err := protoipc.DecodeRpaAssistantProviderKeyReplaceRequest(request.Payload)
	if err != nil {
		return nil, protoRpaAssistantInvalidPayload("Provider key replacement request is invalid.")
	}
	defer input.Zero()
	var snapshot providersettings.ProviderSnapshot
	err = a.rpaAssistant.withService(ctx, request.RequestID, func(operationCtx context.Context, service rpaAssistantSettingsService) error {
		var err error
		snapshot, err = service.ReplaceKey(operationCtx, input.ExpectedRevision, input.Key, providersettings.KeyMode(input.Mode))
		return err
	})
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	a.rpaAssistant.providerChanged()
	return protoipc.EncodeRpaAssistantProviderSnapshot(providerSnapshotToProto(snapshot)), nil
}

func (a *App) handleProtoRpaAssistantProviderKeyDelete(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantProviderKeyDeleteRequest(request.Payload)
	if err != nil {
		return nil, protoRpaAssistantInvalidPayload("Provider key deletion request is invalid.")
	}
	var snapshot providersettings.ProviderSnapshot
	err = a.rpaAssistant.withService(ctx, request.RequestID, func(operationCtx context.Context, service rpaAssistantSettingsService) error {
		var err error
		snapshot, err = service.DeleteKey(operationCtx, input.ExpectedRevision)
		return err
	})
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	a.rpaAssistant.providerChanged()
	return protoipc.EncodeRpaAssistantProviderSnapshot(providerSnapshotToProto(snapshot)), nil
}

func (a *App) handleProtoRpaAssistantProviderDiscoveryStart(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantProviderDiscoveryStartRequest(request.Payload)
	if err != nil {
		return nil, protoRpaAssistantInvalidPayload("Provider discovery request is invalid.")
	}
	if err := a.rpaAssistant.startDiscovery(input); err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return protoipc.EncodeRpaAssistantProviderOperationResponse(protoipc.RpaAssistantProviderOperationResponse{RequestID: input.RequestID, Accepted: true}), nil
}

func (a *App) handleProtoRpaAssistantProviderDiscoveryCancel(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	return a.handleProtoRpaAssistantProviderOperationCancel(request)
}

func (a *App) handleProtoRpaAssistantCapabilityTestStart(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantCapabilityTestStartRequest(request.Payload)
	if err != nil {
		return nil, protoRpaAssistantInvalidPayload("Provider capability request is invalid.")
	}
	if err := a.rpaAssistant.startCapabilityTest(input); err != nil {
		return nil, protoRpaAssistantError(err)
	}
	return protoipc.EncodeRpaAssistantProviderOperationResponse(protoipc.RpaAssistantProviderOperationResponse{RequestID: input.RequestID, Accepted: true}), nil
}

func (a *App) handleProtoRpaAssistantCapabilityTestCancel(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	return a.handleProtoRpaAssistantProviderOperationCancel(request)
}

func (a *App) handleProtoRpaAssistantProviderOperationCancel(request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantProviderOperationCancelRequest(request.Payload)
	if err != nil || input.RequestID == "" {
		return nil, protoRpaAssistantInvalidPayload("Provider cancellation request is invalid.")
	}
	accepted := a.rpaAssistant != nil && a.rpaAssistant.cancel(input.RequestID)
	return protoipc.EncodeRpaAssistantProviderOperationResponse(protoipc.RpaAssistantProviderOperationResponse{RequestID: input.RequestID, Accepted: accepted}), nil
}

func (a *App) handleProtoRpaAssistantPageContextCapture(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantPageContextCaptureRequest(request.Payload)
	if err != nil {
		return nil, protoRpaAssistantInvalidPayload("Page context capture request is invalid.")
	}
	summary, err := a.RpaAssistantPageContextCapture(ctx, grounding.CaptureRequest{ProfileID: input.ProfileID, TargetID: input.TargetID})
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	screenshot, _ := a.captureRpaAssistantScreenshot(ctx, summary)
	return protoipc.EncodeRpaAssistantPageContextSummary(rpaAssistantPageContextSummaryToProto(summary, screenshot)), nil
}

func (a *App) handleProtoRpaAssistantPageContextRefresh(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantPageContextSnapshotRequest(request.Payload)
	if err != nil || input.SnapshotID == "" {
		return nil, protoRpaAssistantInvalidPayload("Page context refresh request is invalid.")
	}
	summary, err := a.RpaAssistantPageContextRefresh(ctx, input.SnapshotID)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	if a != nil && a.rpaAssistant != nil && a.rpaAssistant.screenshots != nil {
		a.rpaAssistant.screenshots.RevokeSnapshot(input.SnapshotID)
	}
	screenshot, _ := a.captureRpaAssistantScreenshot(ctx, summary)
	return protoipc.EncodeRpaAssistantPageContextSummary(rpaAssistantPageContextSummaryToProto(summary, screenshot)), nil
}

func (a *App) handleProtoRpaAssistantPageContextCancel(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantPageContextSnapshotRequest(request.Payload)
	if err != nil || input.SnapshotID == "" {
		return nil, protoRpaAssistantInvalidPayload("Page context cancellation request is invalid.")
	}
	cancelled, err := a.RpaAssistantPageContextCancel(input.SnapshotID)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	if a != nil && a.rpaAssistant != nil && a.rpaAssistant.screenshots != nil {
		a.rpaAssistant.screenshots.RevokeSnapshot(input.SnapshotID)
	}
	return protoipc.EncodeRpaAssistantPageContextCancelResponse(protoipc.RpaAssistantPageContextCancelResponse{SnapshotID: input.SnapshotID, Cancelled: cancelled}), nil
}

func (a *App) handleProtoRpaAssistantUserPickConsume(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaAssistantUserPickConsumeRequest(request.Payload)
	if err != nil || input.Token == "" {
		return nil, protoRpaAssistantInvalidPayload("User pick request is invalid.")
	}
	resolved, err := a.RpaAssistantConsumeUserPick(ctx, grounding.ConsumeUserPickRequest{Token: input.Token, CandidateID: input.CandidateID})
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	if len(resolved.Targets) != 1 || len(resolved.Bindings) != 1 {
		return nil, protoRpaAssistantInvalidPayload("User pick did not resolve exactly one selector assignment.")
	}
	configJSON, err := json.Marshal(resolved.Bindings[0].NativeConfigPatch)
	if err != nil {
		return nil, protoRpaAssistantError(err)
	}
	target, binding := resolved.Targets[0], resolved.Bindings[0]
	return protoipc.EncodeRpaAssistantResolvedSelectorPatch(protoipc.RpaAssistantResolvedSelectorPatch{
		OperationID: target.OperationID, NodeID: target.NodeID, ClientRef: target.ClientRef,
		NodeType: target.NodeType, ConfigPath: binding.ConfigPath, NativeConfigJSON: string(configJSON),
	}), nil
}

func rpaAssistantPageContextSummaryToProto(summary grounding.SnapshotSummary, screenshot rpaassistant.ScreenshotAuthorization) protoipc.RpaAssistantPageContextSummary {
	return protoipc.RpaAssistantPageContextSummary{
		SnapshotID: summary.SnapshotID, ProfileID: summary.ProfileID, TargetID: summary.TargetID,
		URL: summary.URL, Title: summary.Title, CapturedAt: summary.CapturedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
		DOMSignature: summary.DOMSignature, ElementCount: int32(summary.ElementCount), Classification: summary.Classification,
		RedactedCount: int32(summary.Redaction.RedactedCount), TruncatedCount: int32(summary.Redaction.TruncatedCount),
		SerializedBytes: int32(summary.Redaction.SerializedBytes), UnresolvedCapabilities: summary.UnresolvedCapabilities,
		ScreenshotAvailable:   screenshot.SnapshotID == summary.SnapshotID && screenshot.ImageSHA256 != "",
		ScreenshotImageSHA256: screenshot.ImageSHA256, ScreenshotMIME: screenshot.MIME,
		ScreenshotWidth: int32(screenshot.Width), ScreenshotHeight: int32(screenshot.Height), ScreenshotSizeBytes: int32(screenshot.SizeBytes),
	}
}

func protoRpaAssistantInvalidPayload(message string) *protoipc.RPCError {
	return &protoipc.RPCError{Code: protoipc.ErrorCodeInvalidPayload, Message: message}
}

func protoRpaAssistantError(err error) *protoipc.RPCError {
	sanitized := sanitizeRpaAssistantError(err)
	return &protoipc.RPCError{Code: sanitized.code, Message: sanitized.message}
}

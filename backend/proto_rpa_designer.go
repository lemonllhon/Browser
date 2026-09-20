package backend

import (
	"context"
	"encoding/json"
	"trace-browser/backend/internal/transport/protoipc"
)

func registerProtoRpaDesignerHandlers(app *App, dispatcher *protoipc.Dispatcher) {
	if app == nil || dispatcher == nil {
		return
	}
	dispatcher.Register(protoipc.MethodRpaDesignerWindowOpen, app.handleProtoRpaDesignerWindowOpen)
	dispatcher.Register(protoipc.MethodRpaDesignerSessionStart, app.handleProtoRpaDesignerSessionStart)
	dispatcher.Register(protoipc.MethodRpaDesignerSelectorStart, app.handleProtoRpaDesignerSelectorStart)
	dispatcher.Register(protoipc.MethodRpaDesignerSelectorResultGet, app.handleProtoRpaDesignerSelectorResultGet)
	dispatcher.Register(protoipc.MethodRpaDesignerSelectorStop, app.handleProtoRpaDesignerSelectorStop)
	dispatcher.Register(protoipc.MethodRpaDesignerDynamicCapturePreview, app.handleProtoRpaDesignerDynamicCapturePreview)
	dispatcher.Register(protoipc.MethodRpaDesignerTextSplitPreview, app.handleProtoRpaDesignerTextSplitPreview)
	dispatcher.Register(protoipc.MethodRpaDesignerExportDirectoryChoose, app.handleProtoRpaDesignerExportDirectoryChoose)
	dispatcher.Register(protoipc.MethodRpaDesignerRecorderStart, app.handleProtoRpaDesignerRecorderStart)
	dispatcher.Register(protoipc.MethodRpaDesignerRecorderResultGet, app.handleProtoRpaDesignerRecorderResultGet)
	dispatcher.Register(protoipc.MethodRpaDesignerRecorderStop, app.handleProtoRpaDesignerRecorderStop)
	dispatcher.Register(protoipc.MethodRpaDesignerRun, app.handleProtoRpaDesignerRun)
	dispatcher.Register(protoipc.MethodRpaDesignerRunPreflight, app.handleProtoRpaDesignerRunPreflight)
	dispatcher.Register(protoipc.MethodRpaDesignerTrialPermitIssue, app.handleProtoRpaDesignerTrialPermitIssue)
	dispatcher.Register(protoipc.MethodRpaDesignerTrialPermitRevoke, app.handleProtoRpaDesignerTrialPermitRevoke)
	dispatcher.Register(protoipc.MethodRpaDesignerRunCancel, app.handleProtoRpaDesignerRunCancel)
	dispatcher.Register(protoipc.MethodRpaDesignerParameterPromptResolve, app.handleProtoRpaDesignerParameterPromptResolve)
	dispatcher.Register(protoipc.MethodRpaDesignerRunHistoryList, app.handleProtoRpaDesignerRunHistoryList)
	dispatcher.Register(protoipc.MethodRpaDesignerRunHistoryGet, app.handleProtoRpaDesignerRunHistoryGet)
	dispatcher.Register(protoipc.MethodRpaDesignerRunHistoryPrune, app.handleProtoRpaDesignerRunHistoryPrune)
	dispatcher.Register(protoipc.MethodRpaDesignerStorageSnapshotGet, app.handleProtoRpaDesignerStorageSnapshotGet)
	dispatcher.Register(protoipc.MethodRpaDesignerStorageSnapshotSave, app.handleProtoRpaDesignerStorageSnapshotSave)
	dispatcher.Register(protoipc.MethodRpaDesignerStorageVersionList, app.handleProtoRpaDesignerStorageVersionList)
	dispatcher.Register(protoipc.MethodRpaDesignerStorageVersionRestore, app.handleProtoRpaDesignerStorageVersionRestore)
	dispatcher.Register(protoipc.MethodRpaDesignerStorageVersionPrune, app.handleProtoRpaDesignerStorageVersionPrune)
	dispatcher.Register(protoipc.MethodRpaDesignerSettingsGet, app.handleProtoRpaDesignerSettingsGet)
	dispatcher.Register(protoipc.MethodRpaDesignerSettingsSave, app.handleProtoRpaDesignerSettingsSave)
	dispatcher.Register(protoipc.MethodRpaDesignerEmailAccountTest, app.handleProtoRpaDesignerEmailAccountTest)
	dispatcher.Register(protoipc.MethodRpaDesignerEmailServiceTest, app.handleProtoRpaDesignerEmailServiceTest)
	dispatcher.Register(protoipc.MethodRpaDesignerEmailReadiness, app.handleProtoRpaDesignerEmailReadiness)
	dispatcher.Register(protoipc.MethodRpaDesignerSMSQuery, app.handleProtoRpaDesignerSMSQuery)
	dispatcher.Register(protoipc.MethodRpaDesignerSMSCredentialSave, app.handleProtoRpaDesignerSMSCredentialSave)
	dispatcher.Register(protoipc.MethodRpaDesignerPackageList, app.handleProtoRpaDesignerPackageList)
	dispatcher.Register(protoipc.MethodRpaDesignerPackageSave, app.handleProtoRpaDesignerPackageSave)
	dispatcher.Register(protoipc.MethodRpaDesignerPackageCopy, app.handleProtoRpaDesignerPackageCopy)
	dispatcher.Register(protoipc.MethodRpaDesignerPackageDelete, app.handleProtoRpaDesignerPackageDelete)
	dispatcher.Register(protoipc.MethodRpaDesignerPlanList, app.handleProtoRpaDesignerPlanList)
	dispatcher.Register(protoipc.MethodRpaDesignerPlanSave, app.handleProtoRpaDesignerPlanSave)
	dispatcher.Register(protoipc.MethodRpaDesignerPlanCopy, app.handleProtoRpaDesignerPlanCopy)
	dispatcher.Register(protoipc.MethodRpaDesignerPlanDelete, app.handleProtoRpaDesignerPlanDelete)
	dispatcher.Register(protoipc.MethodRpaDesignerPlanRunNow, app.handleProtoRpaDesignerPlanRunNow)
	dispatcher.Register(protoipc.MethodRpaDesignerWorkflowVersionList, app.handleProtoRpaDesignerWorkflowVersionList)
	dispatcher.Register(protoipc.MethodRpaDesignerWorkflowVersionSave, app.handleProtoRpaDesignerWorkflowVersionSave)
	dispatcher.Register(protoipc.MethodRpaDesignerWorkflowVersionRestore, app.handleProtoRpaDesignerWorkflowVersionRestore)
	dispatcher.Register(protoipc.MethodRpaDesignerWorkflowVersionDelete, app.handleProtoRpaDesignerWorkflowVersionDelete)
	dispatcher.Register(protoipc.MethodRpaDesignerAIAgentRunsList, app.handleProtoRpaDesignerAIAgentRunsList)
	dispatcher.Register(protoipc.MethodRpaDesignerAIAgentRunDetail, app.handleProtoRpaDesignerAIAgentRunDetail)
	dispatcher.Register(protoipc.MethodRpaDesignerAIAgentSolidifyTrace, app.handleProtoRpaDesignerAIAgentSolidifyTrace)
	dispatcher.Register(protoipc.MethodRpaDesignerAIAgentControl, app.handleProtoRpaDesignerAIAgentControl)
	dispatcher.Register(protoipc.MethodRpaDesignerAIFailureChainsList, app.handleProtoRpaDesignerAIFailureChainsList)
}

func (a *App) handleProtoRpaDesignerWindowOpen(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerWindowOpenRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerWindowOpenRequest 解码失败", err)
	}
	if err := a.RpaDesignerWindowOpen(RpaDesignerWindowOpenInput{WorkflowID: input.WorkflowID}); err != nil {
		return nil, protoRpaDesignerOperationError("打开 Lemon-like Designer 独立窗口失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func (a *App) handleProtoRpaDesignerSessionStart(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaDesignerSessionStartRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerSessionStartRequest 解码失败", err)
	}
	session, err := a.RpaDesignerSessionStart(RpaDesignerSessionStartInput{
		ProfileID: input.ProfileID,
		TargetURL: input.TargetURL,
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("启动 Lemon-like Designer 专用实例失败", err)
	}
	return protoipc.EncodeRpaDesignerSessionInfo(rpaDesignerSessionInfoToProto(session)), nil
}

func (a *App) handleProtoRpaDesignerSelectorStart(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaDesignerProfileRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerProfileRequest 解码失败", err)
	}
	session, err := a.RpaDesignerSelectorStart(RpaDesignerProfileInput{ProfileID: input.ProfileID, SelectorMode: input.SelectorMode, SelectorContext: input.SelectorContext})
	if err != nil {
		return nil, protoRpaDesignerOperationError("启动元素拾取失败", err)
	}
	return protoipc.EncodeRpaDesignerSessionInfo(rpaDesignerSessionInfoToProto(session)), nil
}

func (a *App) handleProtoRpaDesignerSelectorResultGet(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaDesignerProfileRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerProfileRequest 解码失败", err)
	}
	result, err := a.RpaDesignerSelectorResultGet(RpaDesignerProfileInput{ProfileID: input.ProfileID})
	if err != nil {
		return nil, protoRpaDesignerOperationError("获取元素拾取结果失败", err)
	}
	return protoipc.EncodeRpaElementSelectorResult(rpaElementSelectorResultToProto(result)), nil
}

func (a *App) handleProtoRpaDesignerSelectorStop(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaDesignerProfileRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerProfileRequest 解码失败", err)
	}
	session, err := a.RpaDesignerSelectorStop(RpaDesignerProfileInput{ProfileID: input.ProfileID})
	if err != nil {
		return nil, protoRpaDesignerOperationError("停止元素拾取失败", err)
	}
	return protoipc.EncodeRpaDesignerSessionInfo(rpaDesignerSessionInfoToProto(session)), nil
}

func (a *App) handleProtoRpaDesignerDynamicCapturePreview(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaDesignerProfileRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerProfileRequest 解码失败", err)
	}
	result, err := a.RpaDesignerDynamicCapturePreview(RpaDesignerProfileInput{ProfileID: input.ProfileID, SelectorContext: input.SelectorContext})
	if err != nil {
		return nil, protoRpaDesignerOperationError("扫描动态采集选择器失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerExportDirectoryChoose(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	result, err := a.RpaDesignerExportDirectoryChoose()
	if err != nil {
		return nil, protoRpaDesignerOperationError("选择导出数据文件夹失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerRecorderStart(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaDesignerProfileRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerProfileRequest 解码失败", err)
	}
	session, err := a.RpaDesignerRecorderStart(RpaDesignerProfileInput{ProfileID: input.ProfileID})
	if err != nil {
		return nil, protoRpaDesignerOperationError("启动录制器失败", err)
	}
	return protoipc.EncodeRpaDesignerSessionInfo(rpaDesignerSessionInfoToProto(session)), nil
}

func (a *App) handleProtoRpaDesignerRecorderResultGet(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaDesignerProfileRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerProfileRequest 解码失败", err)
	}
	result, err := a.RpaDesignerRecorderResultGet(RpaDesignerProfileInput{ProfileID: input.ProfileID})
	if err != nil {
		return nil, protoRpaDesignerOperationError("获取录制结果失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerRecorderStop(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaDesignerProfileRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerProfileRequest 解码失败", err)
	}
	result, err := a.RpaDesignerRecorderStop(RpaDesignerProfileInput{ProfileID: input.ProfileID})
	if err != nil {
		return nil, protoRpaDesignerOperationError("停止录制器失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerRun(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaDesignerRunRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerRunRequest 解码失败", err)
	}
	result, err := a.RpaDesignerRun(ctx, rpaDesignerRunInputFromProto(input))
	if err != nil {
		return nil, protoRpaDesignerTrialError("Designer 试运行失败", err)
	}
	resultJSON, err := json.Marshal(result)
	if err != nil {
		return nil, protoRpaDesignerOperationError("Designer 试运行结果编码失败", err)
	}
	return protoipc.EncodeRpaDesignerRunResponse(protoipc.RpaDesignerRunResponse{ResultJSON: string(resultJSON)}), nil
}

func (a *App) handleProtoRpaDesignerRunCancel(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerRunCancelRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerRunCancelRequest 解码失败", err)
	}
	if err := a.RpaDesignerRunCancel(RpaDesignerRunCancelInput{RunID: input.RunID}); err != nil {
		return nil, protoRpaDesignerOperationError("取消 Designer 运行失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func (a *App) handleProtoRpaDesignerParameterPromptResolve(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerParameterPromptResolveRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerParameterPromptResolveRequest 解码失败", err)
	}
	if err := a.RpaDesignerParameterPromptResolve(RpaDesignerParameterPromptResolveInput{
		RunID:      input.RunID,
		PromptID:   input.PromptID,
		ValuesJSON: input.ValuesJSON,
	}); err != nil {
		return nil, protoRpaDesignerOperationError("提交参数输入失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func (a *App) handleProtoRpaDesignerRunHistoryList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerRunHistoryListRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerRunHistoryListRequest 解码失败", err)
	}
	result, err := a.RpaDesignerRunHistoryList(RpaDesignerRunHistoryInput{
		WorkflowID: input.WorkflowID,
		Limit:      int(input.Limit),
		Status:     input.Status,
		Keyword:    input.Keyword,
		Before:     input.Before,
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("查询 Designer 运行历史失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerRunHistoryGet(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerRunHistoryGetRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerRunHistoryGetRequest 解码失败", err)
	}
	result, err := a.RpaDesignerRunHistoryGet(RpaDesignerRunIDInput{RunID: input.RunID})
	if err != nil {
		return nil, protoRpaDesignerOperationError("读取 Designer 运行详情失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerRunHistoryPrune(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerRunHistoryPruneRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerRunHistoryPruneRequest 解码失败", err)
	}
	result, err := a.RpaDesignerRunHistoryPrune(RpaDesignerRunHistoryPruneInput{
		WorkflowID: input.WorkflowID,
		Keep:       int(input.Keep),
		Status:     input.Status,
		Before:     input.Before,
		Keyword:    input.Keyword,
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("清理 Designer 运行历史失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerStorageSnapshotGet(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerStorageSnapshotGetRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerStorageSnapshotGetRequest 解码失败", err)
	}
	result, err := a.RpaDesignerStorageSnapshotGet(RpaDesignerStorageSnapshotInput{WorkflowID: input.WorkflowID})
	if err != nil {
		return nil, protoRpaDesignerOperationError("读取 Designer 存储快照失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerStorageSnapshotSave(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerStorageSnapshotSaveRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerStorageSnapshotSaveRequest 解码失败", err)
	}
	storage := map[string]interface{}{}
	if input.StorageJSON != "" {
		if err := json.Unmarshal([]byte(input.StorageJSON), &storage); err != nil {
			return nil, protoRpaDesignerInvalidPayload("Designer 存储快照 JSON 解析失败", err)
		}
	}
	result, err := a.RpaDesignerStorageSnapshotSave(RpaDesignerStorageSnapshotSaveInput{
		WorkflowID: input.WorkflowID,
		Storage:    storage,
		Source:     input.Source,
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("保存 Designer 存储快照失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerStorageVersionList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerStorageVersionListRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerStorageVersionListRequest 解码失败", err)
	}
	result, err := a.RpaDesignerStorageVersionList(RpaDesignerStorageVersionListInput{
		WorkflowID: input.WorkflowID,
		Limit:      int(input.Limit),
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("查询 Designer 存储版本失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerStorageVersionRestore(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerStorageVersionRestoreRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerStorageVersionRestoreRequest 解码失败", err)
	}
	result, err := a.RpaDesignerStorageVersionRestore(RpaDesignerStorageVersionRestoreInput{
		WorkflowID: input.WorkflowID,
		VersionID:  input.VersionID,
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("回滚 Designer 存储版本失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerStorageVersionPrune(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerStorageVersionPruneRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerStorageVersionPruneRequest 解码失败", err)
	}
	result, err := a.RpaDesignerStorageVersionPrune(RpaDesignerStorageVersionPruneInput{
		WorkflowID: input.WorkflowID,
		Keep:       int(input.Keep),
		Source:     input.Source,
		Before:     input.Before,
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("清理 Designer 存储版本失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerSettingsGet(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerSettingsGetRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerSettingsGetRequest 解码失败", err)
	}
	result, err := a.RpaDesignerSettingsGet(RpaDesignerSettingsInput{WorkflowID: input.WorkflowID})
	if err != nil {
		return nil, protoRpaDesignerOperationError("读取 Designer 设置失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerSettingsSave(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerSettingsSaveRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerSettingsSaveRequest 解码失败", err)
	}
	settings := map[string]interface{}{}
	if input.SettingsJSON != "" {
		if err := json.Unmarshal([]byte(input.SettingsJSON), &settings); err != nil {
			return nil, protoRpaDesignerInvalidPayload("Designer 设置 JSON 解析失败", err)
		}
	}
	result, err := a.RpaDesignerSettingsSave(RpaDesignerSettingsSaveInput{
		WorkflowID: input.WorkflowID,
		Settings:   settings,
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("保存 Designer 设置失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerEmailAccountTest(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerEmailAccountTestRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerEmailAccountTestRequest 解码失败", err)
	}
	account := map[string]interface{}{}
	if input.AccountJSON != "" {
		if err := json.Unmarshal([]byte(input.AccountJSON), &account); err != nil {
			return nil, protoRpaDesignerInvalidPayload("邮箱账号 JSON 解析失败", err)
		}
	}
	result, err := a.RpaDesignerEmailAccountTest(ctx, RpaDesignerEmailAccountTestInput{Account: account})
	if err != nil {
		return nil, protoRpaDesignerOperationError("测试邮箱账号失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerEmailServiceTest(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerEmailServiceTestRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerEmailServiceTestRequest 解码失败", err)
	}
	service := map[string]interface{}{}
	if input.ServiceJSON != "" {
		// 用户配置支持 # 注释（JSONC）；标准 JSON 优先，注释 JSON 兜底。
		if err := json.Unmarshal([]byte(input.ServiceJSON), &service); err != nil {
			if parsed, parseErr := parseRpaDesignerJSONWithHashComments(input.ServiceJSON); parseErr == nil {
				service = parsed
			} else {
				return nil, protoRpaDesignerInvalidPayload("邮箱服务 JSON 解析失败", err)
			}
		}
	}
	result, err := a.RpaDesignerEmailServiceTest(ctx, RpaDesignerEmailServiceTestInput{Service: service})
	if err != nil {
		return nil, protoRpaDesignerOperationError("测试邮箱服务失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerEmailReadiness(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerEmailReadinessRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerEmailReadinessRequest 解码失败", err)
	}
	result, err := a.RpaDesignerEmailReadiness(RpaDesignerEmailReadinessInput{
		WorkflowID:     input.WorkflowID,
		NodeConfigJSON: input.NodeConfigJSON,
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("检查邮箱节点配置就绪状态失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerPackageList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerPackageListRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerPackageListRequest 解码失败", err)
	}
	result, err := a.RpaDesignerPackageList(RpaDesignerPackageListInput{WorkflowID: input.WorkflowID})
	if err != nil {
		return nil, protoRpaDesignerOperationError("查询 Designer 包失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerPackageSave(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerPackageSaveRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerPackageSaveRequest 解码失败", err)
	}
	result, err := a.RpaDesignerPackageSave(RpaDesignerPackageSaveInput{
		PackageID:      input.PackageID,
		WorkflowID:     input.WorkflowID,
		Name:           input.Name,
		Description:    input.Description,
		PackageType:    input.PackageType,
		DefinitionJSON: input.DefinitionJSON,
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("保存 Designer 包失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerPackageCopy(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerPackageIDRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerPackageIDRequest 解码失败", err)
	}
	result, err := a.RpaDesignerPackageCopy(RpaDesignerPackageIDInput{PackageID: input.PackageID})
	if err != nil {
		return nil, protoRpaDesignerOperationError("复制 Designer 包失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerPackageDelete(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerPackageIDRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerPackageIDRequest 解码失败", err)
	}
	if err := a.RpaDesignerPackageDelete(RpaDesignerPackageIDInput{PackageID: input.PackageID}); err != nil {
		return nil, protoRpaDesignerOperationError("删除 Designer 包失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func (a *App) handleProtoRpaDesignerPlanList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerPlanListRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerPlanListRequest 解码失败", err)
	}
	result, err := a.RpaDesignerPlanList(RpaDesignerPlanListInput{WorkflowID: input.WorkflowID})
	if err != nil {
		return nil, protoRpaDesignerOperationError("查询 Designer 计划失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerPlanSave(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerPlanSaveRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerPlanSaveRequest 解码失败", err)
	}
	trigger := map[string]interface{}{}
	if input.TriggerJSON != "" {
		if err := json.Unmarshal([]byte(input.TriggerJSON), &trigger); err != nil {
			return nil, protoRpaDesignerInvalidPayload("Designer 计划 trigger JSON 解析失败", err)
		}
	}
	result, err := a.RpaDesignerPlanSave(RpaDesignerPlanSaveInput{
		PlanID:      input.PlanID,
		WorkflowID:  input.WorkflowID,
		Name:        input.Name,
		Description: input.Description,
		PlanStatus:  input.PlanStatus,
		TriggerType: input.TriggerType,
		Trigger:     trigger,
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("保存 Designer 计划失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerPlanCopy(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerPlanIDRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerPlanIDRequest 解码失败", err)
	}
	result, err := a.RpaDesignerPlanCopy(RpaDesignerPlanIDInput{PlanID: input.PlanID})
	if err != nil {
		return nil, protoRpaDesignerOperationError("复制 Designer 计划失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerPlanDelete(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerPlanIDRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerPlanIDRequest 解码失败", err)
	}
	if err := a.RpaDesignerPlanDelete(RpaDesignerPlanIDInput{PlanID: input.PlanID}); err != nil {
		return nil, protoRpaDesignerOperationError("删除 Designer 计划失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func (a *App) handleProtoRpaDesignerPlanRunNow(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerPlanIDRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerPlanIDRequest 解码失败", err)
	}
	result, err := a.RpaDesignerPlanRunNow(RpaDesignerPlanIDInput{PlanID: input.PlanID})
	if err != nil {
		return nil, protoRpaDesignerOperationError("手动触发 Designer 计划失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerWorkflowVersionList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerWorkflowVersionListRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerWorkflowVersionListRequest 解码失败", err)
	}
	result, err := a.RpaDesignerWorkflowVersionList(RpaDesignerWorkflowVersionListInput{
		WorkflowID: input.WorkflowID,
		Limit:      int(input.Limit),
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("查询 Designer 工作流版本失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerWorkflowVersionSave(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerWorkflowVersionSaveRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerWorkflowVersionSaveRequest 解码失败", err)
	}
	result, err := a.RpaDesignerWorkflowVersionSave(RpaDesignerWorkflowVersionSaveInput{
		WorkflowID:      input.WorkflowID,
		Name:            input.Name,
		Remark:          input.Remark,
		Status:          input.Status,
		DefinitionJSON:  input.DefinitionJSON,
		SourceVersionID: input.SourceVersionID,
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("保存 Designer 工作流版本失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerWorkflowVersionRestore(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerWorkflowVersionRestoreRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerWorkflowVersionRestoreRequest 解码失败", err)
	}
	result, err := a.RpaDesignerWorkflowVersionRestore(RpaDesignerWorkflowVersionRestoreInput{
		WorkflowID: input.WorkflowID,
		VersionID:  input.VersionID,
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("回滚 Designer 工作流版本失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerWorkflowVersionDelete(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerWorkflowVersionIDRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerWorkflowVersionIDRequest 解码失败", err)
	}
	if err := a.RpaDesignerWorkflowVersionDelete(RpaDesignerWorkflowVersionIDInput{VersionID: input.VersionID}); err != nil {
		return nil, protoRpaDesignerOperationError("删除 Designer 工作流版本失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func encodeProtoRpaDesignerJSONResponse(value any) ([]byte, *protoipc.RPCError) {
	resultJSON, err := json.Marshal(value)
	if err != nil {
		return nil, protoRpaDesignerOperationError("Designer JSON 响应编码失败", err)
	}
	return protoipc.EncodeRpaDesignerJSONResponse(protoipc.RpaDesignerJSONResponse{ResultJSON: string(resultJSON)}), nil
}

func rpaDesignerSessionInfoToProto(input *RpaDesignerSessionInfo) protoipc.RpaDesignerSessionInfo {
	if input == nil {
		return protoipc.RpaDesignerSessionInfo{}
	}
	return protoipc.RpaDesignerSessionInfo{
		ProfileID:      input.ProfileID,
		ProfileName:    input.ProfileName,
		DebugPort:      int32(input.DebugPort),
		TargetID:       input.TargetID,
		TargetURL:      input.TargetURL,
		Title:          input.Title,
		Connected:      input.Connected,
		SelectorActive: input.SelectorActive,
		RecorderActive: input.RecorderActive,
	}
}

func rpaElementSelectorResultToProto(input *RpaElementSelectorResult) protoipc.RpaElementSelectorResult {
	if input == nil {
		return protoipc.RpaElementSelectorResult{Attributes: map[string]string{}}
	}
	boundingRectJSON := "{}"
	if data, err := json.Marshal(input.BoundingRect); err == nil {
		boundingRectJSON = string(data)
	}
	candidatesJSON := "[]"
	if data, err := json.Marshal(input.SelectorCandidates); err == nil {
		candidatesJSON = string(data)
	}
	framePathJSON := "[]"
	if data, err := json.Marshal(input.FramePath); err == nil {
		framePathJSON = string(data)
	}
	shadowPathJSON := "[]"
	if data, err := json.Marshal(input.ShadowPath); err == nil {
		shadowPathJSON = string(data)
	}
	selectorActionJSON := "{}"
	if data, err := json.Marshal(input.SelectorAction); err == nil {
		selectorActionJSON = string(data)
	}
	listDataJSON := "{}"
	if data, err := json.Marshal(input.ListData); err == nil {
		listDataJSON = string(data)
	}
	return protoipc.RpaElementSelectorResult{
		Picked:             input.Picked,
		TagName:            input.TagName,
		Text:               input.Text,
		CSSSelector:        input.CSSSelector,
		XPath:              input.XPath,
		Attributes:         input.Attributes,
		FrameURL:           input.FrameURL,
		PageURL:            input.PageURL,
		PageTitle:          input.PageTitle,
		TargetID:           input.TargetID,
		TargetURL:          input.TargetURL,
		TargetTitle:        input.TargetTitle,
		TargetType:         input.TargetType,
		CoordinateSpace:    input.CoordinateSpace,
		BoundingRectJSON:   boundingRectJSON,
		CandidatesJSON:     candidatesJSON,
		FramePathJSON:      framePathJSON,
		ShadowPathJSON:     shadowPathJSON,
		SelectorActionJSON: selectorActionJSON,
		StabilityScore:     int32(input.StabilityScore),
		ListDataJSON:       listDataJSON,
		UserPickToken:      input.UserPickToken,
		UserPickExpiresAt:  input.UserPickExpiresAt,
		SafeCandidateIDs:   input.SafeCandidateIDs,
	}
}

func (a *App) handleProtoRpaDesignerAIAgentRunsList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerAIAgentRunsListRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerAIAgentRunsListRequest 解码失败", err)
	}
	runs, err := a.RpaDesignerAIAgentRunsList(RpaDesignerAIAgentRunsInput{
		WorkflowID: input.WorkflowID,
		Limit:      int(input.Limit),
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("查询 AI Agent 运行记录失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(map[string]any{"runs": runs})
}

func (a *App) handleProtoRpaDesignerAIAgentRunDetail(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerAIAgentRunDetailRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerAIAgentRunDetailRequest 解码失败", err)
	}
	detail, err := a.RpaDesignerAIAgentRunDetail(RpaDesignerAIAgentRunDetailInput{RunID: input.RunID, WorkflowID: input.WorkflowID})
	if err != nil {
		return nil, protoRpaDesignerOperationError("查询 AI Agent 运行明细失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(detail)
}

func (a *App) handleProtoRpaDesignerAIAgentControl(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerAIAgentControlRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerAIAgentControlRequest 解码失败", err)
	}
	result, err := a.RpaDesignerAIAgentControl(RpaDesignerAIAgentControlInput{
		RunID:      input.RunID,
		WorkflowID: input.WorkflowID,
		NodeID:     input.NodeID,
		Action:     input.Action,
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("AI 接管控制失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func (a *App) handleProtoRpaDesignerAIFailureChainsList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerAIFailureChainsListRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerAIFailureChainsListRequest 解码失败", err)
	}
	chains, err := a.RpaDesignerAIFailureChains(RpaDesignerAIAgentRunsInput{
		WorkflowID: input.WorkflowID,
		Limit:      int(input.Limit),
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("查询 AI 失败上下文失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(map[string]any{"chains": chains})
}

func (a *App) handleProtoRpaDesignerAIAgentSolidifyTrace(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerAIAgentSolidifyTraceRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerAIAgentSolidifyTraceRequest 解码失败", err)
	}
	result, err := a.RpaDesignerAIAgentSolidifyTrace(RpaDesignerAIAgentSolidifyInput{
		RunID:       input.RunID,
		WorkflowID:  input.WorkflowID,
		AfterNodeID: input.AfterNodeID,
		X:           input.X,
		Y:           input.Y,
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("固化 AI 轨迹失败", err)
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

func protoRpaDesignerInvalidPayload(message string, err error) *protoipc.RPCError {
	return &protoipc.RPCError{
		Code:    protoipc.ErrorCodeInvalidPayload,
		Message: message,
		Details: err.Error(),
	}
}

func protoRpaDesignerOperationError(message string, err error) *protoipc.RPCError {
	return &protoipc.RPCError{
		Code:    protoipc.ErrorCodeBadRequest,
		Message: message,
		Details: err.Error(),
	}
}

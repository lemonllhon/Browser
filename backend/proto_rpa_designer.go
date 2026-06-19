package backend

import (
	"ant-chrome/backend/internal/transport/protoipc"
	"context"
	"encoding/json"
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
	dispatcher.Register(protoipc.MethodRpaDesignerRun, app.handleProtoRpaDesignerRun)
	dispatcher.Register(protoipc.MethodRpaDesignerRunCancel, app.handleProtoRpaDesignerRunCancel)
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
	session, err := a.RpaDesignerSelectorStart(RpaDesignerProfileInput{ProfileID: input.ProfileID})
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

func (a *App) handleProtoRpaDesignerRun(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaDesignerRunRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerRunRequest 解码失败", err)
	}
	result, err := a.RpaDesignerRun(ctx, RpaDesignerRunInput{
		ProfileID:         input.ProfileID,
		WorkflowID:        input.WorkflowID,
		TargetURL:         input.TargetURL,
		DefinitionJSON:    input.DefinitionJSON,
		StartNodeID:       input.StartNodeID,
		RunMode:           input.RunMode,
		RunID:             input.RunID,
		ResumeContextJSON: input.ResumeContextJSON,
	})
	if err != nil {
		return nil, protoRpaDesignerOperationError("Designer 试运行失败", err)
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
	return protoipc.RpaElementSelectorResult{
		Picked:           input.Picked,
		TagName:          input.TagName,
		Text:             input.Text,
		CSSSelector:      input.CSSSelector,
		XPath:            input.XPath,
		Attributes:       input.Attributes,
		FrameURL:         input.FrameURL,
		PageURL:          input.PageURL,
		PageTitle:        input.PageTitle,
		BoundingRectJSON: boundingRectJSON,
		CandidatesJSON:   candidatesJSON,
	}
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

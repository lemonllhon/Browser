package backend

import (
	"context"
	"encoding/json"
	"strings"
	"trace-browser/backend/internal/logger"
	"trace-browser/backend/internal/transport/protoipc"
)

func registerProtoProfileDragHandlers(a *App, dispatcher *protoipc.Dispatcher) {
	dispatcher.Register("trace.browser.ProfileDragEndpoint", a.handleProtoProfileDragEndpoint)
	dispatcher.Register("trace.browser.ProfileDragOffer", a.handleProtoProfileDragOffer)
	dispatcher.Register("trace.browser.ProfileDragImport", a.handleProtoProfileDragImport)
}

func (a *App) handleProtoProfileDragEndpoint(ctx context.Context, _ protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	port, err := a.profileDragEndpoint()
	if err != nil {
		return nil, protoBrowserOperationError("启动本机实例拖拽失败", err)
	}
	return encodeProfileDragResponse(struct {
		Port int `json:"port"`
	}{Port: port})
}

func (a *App) handleProtoProfileDragOffer(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	var input struct {
		ProfileID string `json:"profileId"`
		Key       string `json:"key"`
	}
	if rpcErr := decodeProfileDragRequest(request.Payload, &input); rpcErr != nil {
		return nil, rpcErr
	}
	if err := a.profileDragTransport.offer(strings.TrimSpace(input.ProfileID), input.Key); err != nil {
		return nil, protoBrowserOperationError("准备实例拖拽失败", err)
	}
	return encodeProfileDragResponse(struct{}{})
}

func (a *App) handleProtoProfileDragImport(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	var input struct {
		Token  string            `json:"token"`
		Target ProfileDragTarget `json:"target"`
	}
	if rpcErr := decodeProfileDragRequest(request.Payload, &input); rpcErr != nil {
		return nil, rpcErr
	}
	result, err := a.receiveDraggedProfile(ctx, input.Token, input.Target)
	if err != nil {
		logger.New("ProfileDrag").Warn("复制实例失败", logger.F("error", err))
		return nil, protoBrowserOperationError("复制实例失败", err)
	}
	return encodeProfileDragResponse(result)
}

func decodeProfileDragRequest(payload []byte, out any) *protoipc.RPCError {
	message, err := protoipc.DecodeCloudSyncJSONMessage(payload)
	if err == nil {
		err = json.Unmarshal([]byte(message.JSON), out)
	}
	if err != nil {
		return &protoipc.RPCError{Code: protoipc.ErrorCodeInvalidPayload, Message: "实例拖拽参数无效", Details: err.Error()}
	}
	return nil
}

func encodeProfileDragResponse(out any) ([]byte, *protoipc.RPCError) {
	payload, err := json.Marshal(out)
	if err != nil {
		return nil, &protoipc.RPCError{Code: protoipc.ErrorCodeInternal, Message: "无法返回实例拖拽结果", Details: err.Error()}
	}
	return protoipc.EncodeCloudSyncJSONMessage(protoipc.CloudSyncJSONMessage{JSON: string(payload)}), nil
}

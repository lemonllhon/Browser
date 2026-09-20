package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"trace-browser/backend/internal/rpa"
	"trace-browser/backend/internal/transport/protoipc"
)

func registerProtoRpaInstanceTemplateHandlers(app *App, dispatcher *protoipc.Dispatcher) {
	for _, method := range []string{protoipc.MethodRpaInstanceTemplateList, protoipc.MethodRpaInstanceTemplateGet, protoipc.MethodRpaInstanceTemplateSave, protoipc.MethodRpaInstanceTemplateDelete, protoipc.MethodRpaInstanceTemplateCreateProfile} {
		dispatcher.Register(method, app.handleProtoRpaInstanceTemplate)
	}
}

func (a *App) handleProtoRpaInstanceTemplate(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoRpaReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, protoRpaOperationError("实例模板不可用", err)
	}
	if request.Method == protoipc.MethodRpaInstanceTemplateList {
		items, err := dao.ListInstanceTemplates()
		if err != nil {
			return nil, protoRpaOperationError("读取实例模板失败", err)
		}
		return encodeProtoRpaJSONResponse(items)
	}
	message, err := protoipc.DecodeRpaInstanceTemplateRequest(request.Payload)
	if err != nil {
		return nil, protoRpaInvalidPayload("实例模板请求无效", err)
	}
	var input struct {
		TemplateID string `json:"templateId"`
		RequestID  string `json:"requestId"`
		rpa.InstanceTemplateInput
	}
	if err := json.Unmarshal([]byte(message.JSON), &input); err != nil {
		return nil, protoRpaInvalidPayload("实例模板请求 JSON 无效", err)
	}
	input.TemplateID = strings.TrimSpace(input.TemplateID)
	if request.Method != protoipc.MethodRpaInstanceTemplateSave && input.TemplateID == "" {
		return nil, protoRpaInvalidPayload("实例模板 ID 不能为空", fmt.Errorf("templateId is required"))
	}
	switch request.Method {
	case protoipc.MethodRpaInstanceTemplateGet:
		item, err := dao.GetInstanceTemplate(input.TemplateID)
		if err != nil {
			return nil, protoRpaOperationError("读取实例模板失败", err)
		}
		return encodeProtoRpaJSONResponse(item)
	case protoipc.MethodRpaInstanceTemplateSave:
		item, err := a.RpaInstanceTemplateSave(input.TemplateID, input.InstanceTemplateInput)
		if err != nil {
			return nil, protoRpaOperationError("保存实例模板失败", err)
		}
		return encodeProtoRpaJSONResponse(item)
	case protoipc.MethodRpaInstanceTemplateDelete:
		if err := dao.DeleteInstanceTemplate(input.TemplateID); err != nil {
			return nil, protoRpaOperationError("删除实例模板失败", err)
		}
		return encodeProtoRpaJSONResponse(true)
	case protoipc.MethodRpaInstanceTemplateCreateProfile:
		item, err := a.createProfileFromRpaTemplate(ctx, input.TemplateID, "", input.RequestID)
		if err != nil {
			return nil, protoRpaOperationError("按模板创建实例失败", err)
		}
		return encodeProtoRpaJSONResponse(item)
	}
	return nil, protoRpaOperationError("未知实例模板操作", fmt.Errorf("%s", request.Method))
}

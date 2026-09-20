package backend

import (
	"context"
	"trace-browser/backend/internal/transport/protoipc"
)

func (a *App) handleProtoRpaDesignerSMSQuery(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerSMSQueryRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("短信查询请求无效", err)
	}
	result, err := a.RpaDesignerSMSQuery(ctx, RpaDesignerSMSQueryInput{WorkflowID: input.WorkflowID, NodeConfigJSON: input.NodeConfigJSON, Action: input.Action, Refresh: input.Refresh})
	if err != nil {
		code := rpaDesignerFailureCode(err)
		if code == "" {
			code = "sms_provider_error"
		}
		return nil, &protoipc.RPCError{Code: code, Message: err.Error()}
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}
func (a *App) handleProtoRpaDesignerSMSCredentialSave(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerSMSCredentialSaveRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("短信凭据请求无效", err)
	}
	result, err := a.RpaDesignerSMSCredentialSave(RpaDesignerSMSCredentialInput{WorkflowID: input.WorkflowID, Provider: input.Provider, Ref: input.Ref, Secret: input.Secret})
	if err != nil {
		return nil, &protoipc.RPCError{Code: "sms_invalid_credentials", Message: err.Error()}
	}
	return encodeProtoRpaDesignerJSONResponse(result)
}

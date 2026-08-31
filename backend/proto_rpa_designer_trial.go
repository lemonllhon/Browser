package backend

import (
	"context"
	"encoding/json"
	"errors"

	"trace-browser/backend/internal/rpa/authorization"
	"trace-browser/backend/internal/transport/protoipc"
)

func (a *App) handleProtoRpaDesignerRunPreflight(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerRunPreflightRequest(request.Payload)
	if err != nil {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerRunPreflightRequest 解码失败", err)
	}
	result, err := a.RpaDesignerRunPreflight(ctx, rpaDesignerRunInputFromProto(protoipc.RpaDesignerRunRequest(input)))
	if err != nil {
		return nil, protoRpaDesignerTrialError("Designer 试运行预检失败", err)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, protoRpaDesignerOperationError("Designer 试运行预检结果编码失败", err)
	}
	return protoipc.EncodeRpaDesignerRunPreflightResponse(protoipc.RpaDesignerRunPreflightResponse{ResultJSON: string(encoded)}), nil
}

func (a *App) handleProtoRpaDesignerTrialPermitIssue(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerTrialPermitIssueRequest(request.Payload)
	if err != nil || input.PreflightID == "" {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerTrialPermitIssueRequest 解码失败", errOrRequired(err, "preflight ID is required"))
	}
	permit, err := a.RpaDesignerTrialPermitIssue(ctx, input.PreflightID)
	if err != nil {
		return nil, protoRpaDesignerTrialError("Designer trial permit 签发失败", err)
	}
	encoded, err := json.Marshal(permit)
	if err != nil {
		return nil, protoRpaDesignerOperationError("Designer trial permit 结果编码失败", err)
	}
	return protoipc.EncodeRpaDesignerTrialPermitIssueResponse(protoipc.RpaDesignerTrialPermitIssueResponse{ResultJSON: string(encoded)}), nil
}

func (a *App) handleProtoRpaDesignerTrialPermitRevoke(_ context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	input, err := protoipc.DecodeRpaDesignerTrialPermitRevokeRequest(request.Payload)
	if err != nil || input.PermitID == "" {
		return nil, protoRpaDesignerInvalidPayload("RpaDesignerTrialPermitRevokeRequest 解码失败", errOrRequired(err, "permit ID is required"))
	}
	if err := a.RpaDesignerTrialPermitRevoke(input.PermitID); err != nil {
		return nil, protoRpaDesignerTrialError("Designer trial permit 撤销失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func rpaDesignerRunInputFromProto(input protoipc.RpaDesignerRunRequest) RpaDesignerRunInput {
	return RpaDesignerRunInput{
		ProfileID: input.ProfileID, WorkflowID: input.WorkflowID, TargetURL: input.TargetURL,
		DefinitionJSON: input.DefinitionJSON, StartNodeID: input.StartNodeID, RunMode: input.RunMode,
		RunID: input.RunID, ResumeContextJSON: input.ResumeContextJSON, TrialPermitID: input.TrialPermitID,
		RepairCheckpointID: input.RepairCheckpointID, RepairCheckpointDigest: input.RepairCheckpointDigest,
		RepairStateDigest: input.RepairStateDigest,
	}
}

func protoRpaDesignerTrialError(fallback string, err error) *protoipc.RPCError {
	var authErr *authorization.Error
	if errors.As(err, &authErr) {
		return &protoipc.RPCError{Code: authErr.Code, Message: authErr.Message}
	}
	return protoRpaDesignerOperationError(fallback, err)
}

func errOrRequired(err error, required string) error {
	if err != nil {
		return err
	}
	return errors.New(required)
}

package backend

import (
	"ant-chrome/backend/internal/rpa"
	"ant-chrome/backend/internal/transport/protoipc"
	"context"
	"strings"
	"time"
)

func registerProtoRpaHandlers(app *App, dispatcher *protoipc.Dispatcher) {
	if app == nil || dispatcher == nil {
		return
	}
	dispatcher.Register(protoipc.MethodRpaWorkflowList, app.handleProtoRpaWorkflowList)
	dispatcher.Register(protoipc.MethodRpaWorkflowCreate, app.handleProtoRpaWorkflowCreate)
	dispatcher.Register(protoipc.MethodRpaTaskList, app.handleProtoRpaTaskList)
	dispatcher.Register(protoipc.MethodRpaTaskCreate, app.handleProtoRpaTaskCreate)
	dispatcher.Register(protoipc.MethodRpaTaskUpdate, app.handleProtoRpaTaskUpdate)
	dispatcher.Register(protoipc.MethodRpaTaskDelete, app.handleProtoRpaTaskDelete)
	dispatcher.Register(protoipc.MethodRpaTaskEnabledSet, app.handleProtoRpaTaskEnabledSet)
}

func (a *App) handleProtoRpaWorkflowList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoRpaReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	workflows, err := a.RpaWorkflowList()
	if err != nil {
		return nil, protoRpaOperationError("获取 RPA 工作流列表失败", err)
	}
	return protoipc.EncodeRpaWorkflowListResponse(protoipc.RpaWorkflowListResponse{
		Workflows: rpaWorkflowsToProto(workflows),
	}), nil
}

func (a *App) handleProtoRpaWorkflowCreate(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoRpaReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaWorkflowCreateRequest(request.Payload)
	if err != nil {
		return nil, protoRpaInvalidPayload("RpaWorkflowCreateRequest 解码失败", err)
	}
	workflow, err := a.RpaWorkflowCreate(rpaWorkflowInputFromProto(input.Workflow))
	if err != nil {
		return nil, protoRpaOperationError("创建 RPA 工作流失败", err)
	}
	return encodeProtoRpaWorkflowResponse(workflow)
}

func (a *App) handleProtoRpaTaskList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoRpaReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	tasks, err := a.RpaTaskList()
	if err != nil {
		return nil, protoRpaOperationError("获取 RPA 任务列表失败", err)
	}
	return protoipc.EncodeRpaTaskListResponse(protoipc.RpaTaskListResponse{
		Tasks: rpaTasksToProto(tasks),
	}), nil
}

func (a *App) handleProtoRpaTaskCreate(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoRpaReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaTaskCreateRequest(request.Payload)
	if err != nil {
		return nil, protoRpaInvalidPayload("RpaTaskCreateRequest 解码失败", err)
	}
	task, err := a.RpaTaskCreate(rpaTaskInputFromProto(input.Task))
	if err != nil {
		return nil, protoRpaOperationError("创建 RPA 任务失败", err)
	}
	return encodeProtoRpaTaskResponse(task)
}

func (a *App) handleProtoRpaTaskUpdate(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoRpaReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaTaskUpdateRequest(request.Payload)
	if err != nil {
		return nil, protoRpaInvalidPayload("RpaTaskUpdateRequest 解码失败", err)
	}
	task, err := a.RpaTaskUpdate(strings.TrimSpace(input.TaskID), rpaTaskInputFromProto(input.Task))
	if err != nil {
		return nil, protoRpaOperationError("更新 RPA 任务失败", err)
	}
	return encodeProtoRpaTaskResponse(task)
}

func (a *App) handleProtoRpaTaskDelete(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoRpaReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaTaskIDRequest(request.Payload)
	if err != nil {
		return nil, protoRpaInvalidPayload("RpaTaskIDRequest 解码失败", err)
	}
	if err := a.RpaTaskDelete(strings.TrimSpace(input.TaskID)); err != nil {
		return nil, protoRpaOperationError("删除 RPA 任务失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
}

func (a *App) handleProtoRpaTaskEnabledSet(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoRpaReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaTaskEnabledSetRequest(request.Payload)
	if err != nil {
		return nil, protoRpaInvalidPayload("RpaTaskEnabledSetRequest 解码失败", err)
	}
	task, err := a.RpaTaskSetEnabled(strings.TrimSpace(input.TaskID), input.Enabled)
	if err != nil {
		return nil, protoRpaOperationError("更新 RPA 任务启用状态失败", err)
	}
	return encodeProtoRpaTaskResponse(task)
}

func (a *App) ensureProtoRpaReady(ctx context.Context) *protoipc.RPCError {
	if err := ctx.Err(); err != nil {
		return &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInternal,
			Message: "请求上下文已取消",
			Details: err.Error(),
		}
	}
	if a != nil {
		if err := a.waitLocalDataReady(ctx, 8*time.Second); err != nil {
			return &protoipc.RPCError{
				Code:    protoipc.ErrorCodeInternal,
				Message: "本地数据仍在初始化，请稍后重试",
				Details: err.Error(),
			}
		}
	}
	if a == nil || a.db == nil {
		return &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInternal,
			Message: "RPA 数据库服务尚未初始化",
		}
	}
	return nil
}

func encodeProtoRpaWorkflowResponse(workflow *rpa.Workflow) ([]byte, *protoipc.RPCError) {
	if workflow == nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInternal,
			Message: "RPA 工作流操作未返回数据",
		}
	}
	return protoipc.EncodeRpaWorkflowResponse(protoipc.RpaWorkflowResponse{
		Workflow: rpaWorkflowToProto(*workflow),
	}), nil
}

func encodeProtoRpaTaskResponse(task *rpa.Task) ([]byte, *protoipc.RPCError) {
	if task == nil {
		return nil, &protoipc.RPCError{
			Code:    protoipc.ErrorCodeInternal,
			Message: "RPA 任务操作未返回数据",
		}
	}
	return protoipc.EncodeRpaTaskResponse(protoipc.RpaTaskResponse{
		Task: rpaTaskToProto(*task),
	}), nil
}

func rpaWorkflowInputFromProto(input protoipc.RpaWorkflowInput) rpa.WorkflowInput {
	return rpa.WorkflowInput{
		Name:           input.Name,
		Remark:         input.Remark,
		DefinitionJSON: input.DefinitionJSON,
	}
}

func rpaTaskInputFromProto(input protoipc.RpaTaskInput) rpa.TaskInput {
	return rpa.TaskInput{
		TaskName:        input.TaskName,
		WorkflowID:      input.WorkflowID,
		Remark:          input.Remark,
		TaskType:        input.TaskType,
		StartTime:       input.StartTime,
		ProfileIDs:      append([]string{}, input.ProfileIDs...),
		InstanceRunMode: input.InstanceRunMode,
		IntervalValue:   int(input.IntervalValue),
		IntervalUnit:    input.IntervalUnit,
	}
}

func rpaWorkflowsToProto(workflows []rpa.Workflow) []protoipc.RpaWorkflow {
	out := make([]protoipc.RpaWorkflow, 0, len(workflows))
	for _, workflow := range workflows {
		out = append(out, rpaWorkflowToProto(workflow))
	}
	return out
}

func rpaTasksToProto(tasks []rpa.Task) []protoipc.RpaTask {
	out := make([]protoipc.RpaTask, 0, len(tasks))
	for _, task := range tasks {
		out = append(out, rpaTaskToProto(task))
	}
	return out
}

func rpaWorkflowToProto(workflow rpa.Workflow) protoipc.RpaWorkflow {
	return protoipc.RpaWorkflow{
		WorkflowID:     workflow.WorkflowID,
		Name:           workflow.Name,
		Remark:         workflow.Remark,
		DefinitionJSON: workflow.DefinitionJSON,
		CreatedAt:      workflow.CreatedAt,
		UpdatedAt:      workflow.UpdatedAt,
	}
}

func rpaTaskToProto(task rpa.Task) protoipc.RpaTask {
	return protoipc.RpaTask{
		TaskID:          task.TaskID,
		TaskName:        task.TaskName,
		WorkflowID:      task.WorkflowID,
		Remark:          task.Remark,
		TaskType:        task.TaskType,
		StartTime:       task.StartTime,
		Status:          task.Status,
		Enabled:         task.Enabled,
		ProfileIDs:      append([]string{}, task.ProfileIDs...),
		InstanceRunMode: task.InstanceRunMode,
		IntervalValue:   int32(task.IntervalValue),
		IntervalUnit:    task.IntervalUnit,
		CreatedAt:       task.CreatedAt,
		UpdatedAt:       task.UpdatedAt,
		LastRunAt:       task.LastRunAt,
		RunCount:        int32(task.RunCount),
	}
}

func protoRpaInvalidPayload(message string, err error) *protoipc.RPCError {
	return &protoipc.RPCError{
		Code:    protoipc.ErrorCodeInvalidPayload,
		Message: message,
		Details: err.Error(),
	}
}

func protoRpaOperationError(message string, err error) *protoipc.RPCError {
	return &protoipc.RPCError{
		Code:    protoipc.ErrorCodeBadRequest,
		Message: message,
		Details: err.Error(),
	}
}

package backend

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"trace-browser/backend/internal/rpa"
	"trace-browser/backend/internal/transport/protoipc"
)

func registerProtoRpaHandlers(app *App, dispatcher *protoipc.Dispatcher) {
	if app == nil || dispatcher == nil {
		return
	}
	registerProtoRpaInstanceTemplateHandlers(app, dispatcher)
	dispatcher.Register(protoipc.MethodRpaWorkflowList, app.handleProtoRpaWorkflowList)
	dispatcher.Register(protoipc.MethodRpaWorkflowCreate, app.handleProtoRpaWorkflowCreate)
	dispatcher.Register(protoipc.MethodRpaWorkflowUpdate, app.handleProtoRpaWorkflowUpdate)
	dispatcher.Register(protoipc.MethodRpaWorkflowDelete, app.handleProtoRpaWorkflowDelete)
	dispatcher.Register(protoipc.MethodRpaTaskList, app.handleProtoRpaTaskList)
	dispatcher.Register(protoipc.MethodRpaTaskCreate, app.handleProtoRpaTaskCreate)
	dispatcher.Register(protoipc.MethodRpaTaskUpdate, app.handleProtoRpaTaskUpdate)
	dispatcher.Register(protoipc.MethodRpaTaskDelete, app.handleProtoRpaTaskDelete)
	dispatcher.Register(protoipc.MethodRpaTaskEnabledSet, app.handleProtoRpaTaskEnabledSet)
	dispatcher.Register(protoipc.MethodRpaTaskRunNow, app.handleProtoRpaTaskRunNow)
	dispatcher.Register(protoipc.MethodRpaRunList, app.handleProtoRpaRunList)
	dispatcher.Register(protoipc.MethodRpaSchedulerGet, app.handleProtoRpaSchedulerGet)
	dispatcher.Register(protoipc.MethodRpaSchedulerSave, app.handleProtoRpaSchedulerSave)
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

func (a *App) handleProtoRpaWorkflowUpdate(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoRpaReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaWorkflowUpdateRequest(request.Payload)
	if err != nil {
		return nil, protoRpaInvalidPayload("RpaWorkflowUpdateRequest 解码失败", err)
	}
	var expectedRevision *int64
	if input.HasExpectedRevision {
		expected := input.ExpectedRevision
		expectedRevision = &expected
	}
	workflow, err := a.RpaWorkflowUpdate(strings.TrimSpace(input.WorkflowID), rpaWorkflowInputFromProto(input.Workflow), expectedRevision)
	if err != nil {
		return nil, protoRpaOperationError("更新 RPA 工作流失败", err)
	}
	return encodeProtoRpaWorkflowResponse(workflow)
}

func (a *App) handleProtoRpaWorkflowDelete(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoRpaReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaWorkflowIDRequest(request.Payload)
	if err != nil {
		return nil, protoRpaInvalidPayload("RpaWorkflowIDRequest 解码失败", err)
	}
	if err := a.RpaWorkflowDelete(strings.TrimSpace(input.WorkflowID)); err != nil {
		return nil, protoRpaOperationError("删除 RPA 工作流失败", err)
	}
	return protoipc.EncodeBrowserActionResponse(protoipc.BrowserActionResponse{OK: true}), nil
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

func (a *App) handleProtoRpaTaskRunNow(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoRpaReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaTaskIDRequest(request.Payload)
	if err != nil {
		return nil, protoRpaInvalidPayload("RpaTaskIDRequest 解码失败", err)
	}
	result, err := a.rpaTaskRunNowWithContext(ctx, strings.TrimSpace(input.TaskID))
	if err != nil {
		return nil, protoRpaOperationError("运行 RPA 任务失败", err)
	}
	return protoipc.EncodeRpaTaskRunNowResponse(protoipc.RpaTaskRunNowResponse{
		Task: rpaTaskToProto(result.Task),
		Run:  rpaRunToProto(result.Run),
	}), nil
}

func (a *App) handleProtoRpaRunList(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoRpaReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaRunListRequest(request.Payload)
	if err != nil {
		return nil, protoRpaInvalidPayload("RpaRunListRequest 解码失败", err)
	}
	runs, err := a.RpaRunList(strings.TrimSpace(input.TaskID), int(input.Limit))
	if err != nil {
		return nil, protoRpaOperationError("获取 RPA 运行记录失败", err)
	}
	return protoipc.EncodeRpaRunListResponse(protoipc.RpaRunListResponse{
		Runs: rpaRunsToProto(runs),
	}), nil
}

func (a *App) handleProtoRpaSchedulerGet(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoRpaReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	snapshot, err := a.RpaSchedulerSnapshot()
	if err != nil {
		return nil, protoRpaOperationError("获取 RPA 调度观测失败", err)
	}
	return encodeProtoRpaJSONResponse(snapshot)
}

func (a *App) handleProtoRpaSchedulerSave(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoRpaReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeRpaSchedulerPolicyRequest(request.Payload)
	if err != nil {
		return nil, protoRpaInvalidPayload("RpaSchedulerPolicyRequest 解码失败", err)
	}
	var policy RpaSchedulerPolicyInput
	if strings.TrimSpace(input.PolicyJSON) != "" {
		if err := json.Unmarshal([]byte(input.PolicyJSON), &policy); err != nil {
			return nil, protoRpaInvalidPayload("RPA 调度策略 JSON 解析失败", err)
		}
	}
	snapshot, err := a.RpaSchedulerPolicySave(policy)
	if err != nil {
		return nil, protoRpaOperationError("保存 RPA 调度策略失败", err)
	}
	return encodeProtoRpaJSONResponse(snapshot)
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
		ConfigJSON:      input.ConfigJSON,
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

func rpaRunsToProto(runs []rpa.Run) []protoipc.RpaRun {
	out := make([]protoipc.RpaRun, 0, len(runs))
	for _, run := range runs {
		out = append(out, rpaRunToProto(run))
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
		Revision:       workflow.Revision,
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
		ConfigJSON:      task.ConfigJSON,
	}
}

func rpaRunToProto(run rpa.Run) protoipc.RpaRun {
	return protoipc.RpaRun{
		RunID:           run.RunID,
		TaskID:          run.TaskID,
		TaskName:        run.TaskName,
		WorkflowID:      run.WorkflowID,
		TriggerType:     run.TriggerType,
		InstanceRunMode: run.InstanceRunMode,
		Status:          run.Status,
		StartedAt:       run.StartedAt,
		EndedAt:         run.EndedAt,
		DurationMs:      run.DurationMs,
		Error:           run.Error,
		CreatedAt:       run.CreatedAt,
		Instances:       rpaRunInstancesToProto(run.Instances),
	}
}

func rpaRunInstancesToProto(instances []rpa.RunInstance) []protoipc.RpaRunInstance {
	out := make([]protoipc.RpaRunInstance, 0, len(instances))
	for _, instance := range instances {
		out = append(out, protoipc.RpaRunInstance{
			InstanceTemplateID: instance.InstanceTemplateID,
			RunInstanceID:      instance.RunInstanceID,
			RunID:              instance.RunID,
			ProfileID:          instance.ProfileID,
			SortOrder:          int32(instance.SortOrder),
			Status:             instance.Status,
			StartedAt:          instance.StartedAt,
			EndedAt:            instance.EndedAt,
			DurationMs:         instance.DurationMs,
			Error:              instance.Error,
			CreatedAt:          instance.CreatedAt,
			DesignerRunID:      instance.DesignerRunID,
			DesignerStatus:     instance.DesignerStatus,
			DesignerStepCount:  int32(instance.DesignerStepCount),
			RetryCount:         int32(instance.RetryCount),
		})
	}
	return out
}

func encodeProtoRpaJSONResponse(value any) ([]byte, *protoipc.RPCError) {
	resultJSON, err := json.Marshal(value)
	if err != nil {
		return nil, protoRpaOperationError("RPA JSON 响应编码失败", err)
	}
	return protoipc.EncodeRpaDesignerJSONResponse(protoipc.RpaDesignerJSONResponse{ResultJSON: string(resultJSON)}), nil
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

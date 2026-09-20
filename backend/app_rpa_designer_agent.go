package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"trace-browser/backend/internal/rpaassistant/agent"
	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/providersettings"
)

// rpaDesignerRunAIAgent 执行 AI 接管节点。
//
// Agent Loop 的每一步都会通过现有 Runner Handler 执行一个受控临时节点，
// 模型只能选择工具注册表中的能力，不能直接调用 Wails、CDP、文件系统或 shell。
// 页面观察复用 grounding collector 的脱敏输出；工具结果在进入下一轮前压缩。
func (app *App) rpaDesignerRunAIAgent(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	config := node.Config
	objective := strings.TrimSpace(stringFromAny(config["objective"]))
	if objective == "" {
		return nil, fmt.Errorf("AI 接管节点缺少目标描述")
	}
	allowedTools := rpaDesignerStringList(config["allowedTools"])
	if len(allowedTools) == 0 {
		allowedTools = []string{"navigate", "click", "forms", "wait", "get-text"}
	}
	maxSteps := intFromAnyWithDefault(config["maxSteps"], 20)
	if maxSteps < 1 {
		maxSteps = 1
	}
	if maxSteps > agent.MaxStepsLimit {
		maxSteps = agent.MaxStepsLimit
	}
	timeoutMS := intFromAnyWithDefault(config["timeoutMs"], 300000)
	if timeoutMS < 10000 {
		timeoutMS = 10000
	}
	if timeoutMS > agent.TimeoutMSLimit {
		timeoutMS = timeoutMSLimit
	}
	contextMode := strings.TrimSpace(stringFromAny(config["contextMode"]))
	if contextMode == "" {
		contextMode = "dom"
	}
	completionCriteria := strings.TrimSpace(stringFromAny(config["completionCriteria"]))
	fallbackMode := strings.TrimSpace(stringFromAny(config["fallbackMode"]))
	if fallbackMode == "" {
		fallbackMode = "fail"
	}
	if fallbackMode != "fail" && fallbackMode != "pause" {
		return nil, fmt.Errorf("AI 接管 fallbackMode 无效: %s", fallbackMode)
	}
	outputVariable := strings.TrimSpace(stringFromAny(config["outputVariableName"]))
	if outputVariable == "" {
		outputVariable = "aiAgentResult"
	}

	if app == nil || app.rpaAssistant == nil || app.rpaAssistant.generation == nil {
		return nil, fmt.Errorf("AI 接管需要先配置 AI 服务")
	}
	inference := rpaAssistantRuntimeInference{runtime: app.rpaAssistant}
	groundingState := newAIAgentGroundingState()
	runner := &aiAgentToolRunner{app: app, session: session, runCtx: runCtx, allowedTools: toolSet(allowedTools), grounding: groundingState}
	pageObserver := &aiAgentPageObserver{app: app, session: session, contextMode: contextMode, grounding: groundingState}

	// 子级控制：cancel/pause/resume 只作用于 Agent 自身，不影响整个工作流运行。
	agentCtx, agentCancel := context.WithCancel(ctx)
	control := &rpaDesignerAgentControl{
		cancel: agentCancel, workflowID: runCtx.WorkflowID,
		profileID: session.ProfileID, targetID: session.Target.Id,
	}
	rpaDesignerRegisterAgentControl(runCtx.RunID, node.ID, control)
	defer func() {
		rpaDesignerUnregisterAgentControl(runCtx.RunID, node.ID)
		agentCancel()
	}()

	loopStartedAt := time.Now()
	loop := agent.NewLoop(agent.LoopOptions{
		Inference:          agentLoopInference{inference: inference},
		Tools:              runner,
		Observer:           pageObserver,
		Objective:          objective,
		CompletionCriteria: completionCriteria,
		MaxSteps:           maxSteps,
		Timeout:            time.Duration(timeoutMS) * time.Millisecond,
		WorkflowID:         runCtx.WorkflowID,
		RunID:              runCtx.RunID,
		NodeID:             node.ID,
		ProfileID:          session.ProfileID,
		TargetID:           session.Target.Id,
		Emit:               app.rpaDesignerAgentProgressEmitter(runCtx.RunID, node.ID, "AI 节点执行中"),
		PauseCheck:         control.isPaused,
	})
	result, err := loop.Run(agentCtx)
	if err != nil {
		return nil, err
	}
	app.recordAIAgentLoopRun("node", runCtx.RunID, runCtx.WorkflowID, node.ID, objective, maxSteps, loopStartedAt, &result)

	output := map[string]interface{}{
		"agentStatus":     result.Status,
		"agentStepCount":  result.StepCount,
		"agentStopReason": result.StopReason,
		"ok":              result.Status == agent.StatusSuccess,
	}
	if result.Summary != "" {
		output["agentSummary"] = result.Summary
	}
	if len(result.Data) > 0 {
		output["agentResult"] = result.Data
	}
	runCtx.Variables[outputVariable] = output
	switch result.Status {
	case agent.StatusSuccess:
		return output, nil
	case agent.StatusNeedsUser, agent.StatusPaused:
		if fallbackMode == "pause" {
			output["agentRoute"] = "needs-user"
			output["agentPauseRequested"] = true
			return output, fmt.Errorf("AI 接管需要人工处理：%s", result.StopReason)
		}
		output["agentRoute"] = "failure"
		return output, fmt.Errorf("AI 接管未完成目标：%s", result.StopReason)
	case agent.StatusFailed, agent.StatusCancelled, agent.StatusBudgetExceeded:
		output["agentRoute"] = "failure"
		return output, fmt.Errorf("AI 接管未完成目标：%s", result.StopReason)
	default:
		output["agentRoute"] = "failure"
		return output, fmt.Errorf("AI 接管返回未知终止状态 %q", result.Status)
	}
}

const timeoutMSLimit = agent.TimeoutMSLimit

func toolSet(list []string) map[string]bool {
	set := make(map[string]bool, len(list))
	for _, item := range list {
		set[strings.TrimSpace(item)] = true
	}
	return set
}

func rpaDesignerStringList(value interface{}) []string {
	switch typed := value.(type) {
	case []interface{}:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
				result = append(result, strings.TrimSpace(text))
			}
		}
		return result
	case []string:
		return typed
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return nil
		}
		var decoded []string
		if err := json.Unmarshal([]byte(text), &decoded); err == nil {
			return decoded
		}
		return []string{text}
	default:
		return nil
	}
}

// agentLoopInference 把 providersettings 推理服务适配到 agent.Inference 接口。
type agentLoopInference struct {
	inference rpaAssistantRuntimeInference
}

func (a agentLoopInference) Invoke(ctx context.Context, request agent.InferenceRequest, emit func(agent.Event) error) (agent.ModelTurn, error) {
	payload, err := json.Marshal(request)
	if err != nil {
		return agent.ModelTurn{}, err
	}
	schema := provider.JSONSchemaDefinition{
		Name:        "ai_agent_turn",
		Description: "One bounded decision for the runtime AI agent node.",
	}
	result, err := a.inference.Invoke(ctx, providersettings.InferenceRequest{
		OperationID:     "ai_agent_loop",
		StructuredMode:  provider.StructuredJSONSchema,
		Instructions:    "返回一个 JSON 对象：action 为 tool 或 finish；tool 时必须填写 tool 和 params；finish 时填写 summary 和可选 data。",
		Messages:        []provider.Message{{Role: "user", Content: string(payload)}},
		JSONSchema:      &schema,
		MaxOutputTokens: 4096,
	}, func(event provider.Event) error {
		if emit == nil {
			return nil
		}
		return emit(agent.Event{Type: "model", Stage: string(event.Type)})
	})
	if err != nil {
		return agent.ModelTurn{}, err
	}
	var turn agent.ModelTurn
	if err := json.Unmarshal([]byte(result.Text), &turn); err != nil {
		return agent.ModelTurn{}, fmt.Errorf("AI Agent 返回的不是有效决策: %w", err)
	}
	return turn, nil
}

// Package agent 实现运行时 AI 接管节点的 observe → decide → tool 循环。
//
// 设计边界：
//   - 模型每轮只返回一个受控 ToolCall 或 Finish，不直接执行任何动作。
//   - 工具执行复用现有 RPA Runner Handler，继承 selector grounding、风险、
//     超时与日志语义；模型没有 Wails、CDP、文件系统或 shell 访问。
//   - 页面观察是脱敏摘要；工具结果在下一轮前压缩，避免上下文膨胀。
//   - 预算（步数/时间）耗尽、重复失败或用户取消都会终止循环并 fail closed。
package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	MaxStepsLimit  = 50
	TimeoutMSLimit = 900000
)

const (
	StatusSuccess        = "success"
	StatusFailed         = "failed"
	StatusPaused         = "paused"
	StatusNeedsUser      = "needs_user"
	StatusBudgetExceeded = "budget_exhausted"
	StatusCancelled      = "cancelled"
)

// InferenceRequest 是发送给模型的受限决策请求。
type InferenceRequest struct {
	Objective          string           `json:"objective"`
	CompletionCriteria string           `json:"completionCriteria,omitempty"`
	Step               int              `json:"step"`
	MaxSteps           int              `json:"maxSteps"`
	PageObservation    map[string]any   `json:"pageObservation,omitempty"`
	ToolResults        []ToolResultTurn `json:"toolResults,omitempty"`
	AvailableTools     []ToolDescriptor `json:"availableTools"`
	LastOutput         map[string]any   `json:"lastOutput,omitempty"`
}

// InferenceMessage 兼容 providersettings 的消息结构。
type InferenceMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ModelTurn 是模型单轮决策。
type ModelTurn struct {
	Action    string         `json:"action"` // "tool" 或 "finish"
	Tool      string         `json:"tool,omitempty"`
	Params    map[string]any `json:"params,omitempty"`
	Rationale string         `json:"rationale,omitempty"`
	Summary   string         `json:"summary,omitempty"`
	Data      map[string]any `json:"data,omitempty"`
}

// ToolDescriptor 描述一个可调用工具。
type ToolDescriptor struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	ParamsJSON  string `json:"paramsSchema,omitempty"`
	Risk        string `json:"risk"`
}

// ToolCall 是模型请求执行的动作。
type ToolCall struct {
	Tool   string         `json:"tool"`
	Params map[string]any `json:"params"`
}

// ToolResultTurn 记录一次工具执行后的脱敏结果。
type ToolResultTurn struct {
	Step     int            `json:"step"`
	Tool     string         `json:"tool"`
	OK       bool           `json:"ok"`
	Summary  string         `json:"summary"`
	Data     map[string]any `json:"data,omitempty"`
	Error    string         `json:"error,omitempty"`
	Duration int            `json:"durationMs"`
	// Params 是模型给出的原始调用参数（脱敏后），用于轨迹固化为普通节点。
	Params map[string]any `json:"params,omitempty"`
}

// Event 是 Agent 循环的脱敏事件。
type Event struct {
	Type  string         `json:"type"`
	Stage string         `json:"stage,omitempty"`
	Data  map[string]any `json:"data,omitempty"`
}

// Result 是 Agent 循环终止时的输出。
type Result struct {
	Status      string
	StepCount   int
	StopReason  string
	Summary     string
	Data        map[string]any
	ToolResults []ToolResultTurn
}

// Observer 提供当前页面和运行状态的脱敏观察。
type Observer interface {
	Observe(ctx context.Context) (map[string]any, error)
}

// Tools 执行一个受控工具调用。
type Tools interface {
	Execute(ctx context.Context, call ToolCall, step int) (ToolResultTurn, error)
	Descriptors(allowed map[string]bool) []ToolDescriptor
}

// Inference 调用模型获取下一步决策。
type Inference interface {
	Invoke(ctx context.Context, request InferenceRequest, emit func(Event) error) (ModelTurn, error)
}

// LoopOptions 配置 Agent 循环。
type LoopOptions struct {
	Inference          Inference
	Tools              Tools
	Observer           Observer
	Objective          string
	CompletionCriteria string
	MaxSteps           int
	Timeout            time.Duration
	WorkflowID         string
	RunID              string
	NodeID             string
	ProfileID          string
	TargetID           string
	// Emit 可选：每步观察/工具执行/工具结果时的脱敏事件回调，用于实时进度展示。
	Emit func(Event)
	// PauseCheck 可选：每步开始前检查；返回 true 时循环挂起等待，直到恢复或 ctx 结束。
	// 暂停期间占用 Timeout 预算。
	PauseCheck func() bool
}

// Loop 是一次有界的自主接管运行。
type Loop struct {
	options LoopOptions
}

func NewLoop(options LoopOptions) *Loop {
	if options.MaxSteps < 1 {
		options.MaxSteps = 1
	}
	if options.MaxSteps > MaxStepsLimit {
		options.MaxSteps = MaxStepsLimit
	}
	if options.Timeout <= 0 {
		options.Timeout = 5 * time.Minute
	}
	return &Loop{options: options}
}

// Run 执行 Agent 循环直到完成或终止。
func (l *Loop) Run(ctx context.Context) (Result, error) {
	if l.options.Inference == nil || l.options.Tools == nil || l.options.Observer == nil {
		return Result{}, errors.New("AI Agent 缺少推理、工具或观察器")
	}
	ctx, cancel := context.WithTimeout(ctx, l.options.Timeout)
	defer cancel()

	result := Result{Status: StatusFailed, StopReason: "incomplete"}
	toolResults := []ToolResultTurn{}
	previousObservation := ""
	consecutiveSameObservation := 0

	for step := 1; step <= l.options.MaxSteps; step++ {
		if err := ctx.Err(); err != nil {
			result.Status = StatusCancelled
			result.StopReason = "cancelled or timeout"
			result.StepCount = step - 1
			result.ToolResults = toolResults
			return result, nil
		}
		// 子级暂停：挂起在步与步之间，恢复后继续；取消或超时仍然生效。
		if l.options.PauseCheck != nil && l.options.PauseCheck() {
			l.emit(Event{Type: "agent_paused", Stage: "pause", Data: map[string]any{"step": step}})
			for l.options.PauseCheck() {
				if err := ctx.Err(); err != nil {
					result.Status = StatusCancelled
					result.StopReason = "cancelled while paused"
					result.StepCount = step - 1
					result.ToolResults = toolResults
					return result, nil
				}
				time.Sleep(200 * time.Millisecond)
			}
		}

		observation, err := l.options.Observer.Observe(ctx)
		if err != nil {
			result.StopReason = fmt.Sprintf("page observation failed: %v", err)
			result.StepCount = step
			result.ToolResults = toolResults
			return result, nil
		}
		// 防循环：页面观察连续无变化则停止。
		observationText := fmt.Sprint(observation["domSignature"])
		if observationText != "" && observationText == previousObservation {
			consecutiveSameObservation++
		} else {
			consecutiveSameObservation = 0
			previousObservation = observationText
		}
		if consecutiveSameObservation >= 3 {
			result.Status = StatusNeedsUser
			result.StopReason = "页面连续三轮没有变化，需要人工接管"
			result.StepCount = step
			result.ToolResults = toolResults
			return result, nil
		}

		allowed := l.options.Tools.Descriptors(nil)
		l.emit(Event{Type: "agent_step", Stage: "observe", Data: map[string]any{
			"step": step, "maxSteps": l.options.MaxSteps, "nodeId": l.options.NodeID,
		}})
		turn, err := l.options.Inference.Invoke(ctx, InferenceRequest{
			Objective:          l.options.Objective,
			CompletionCriteria: l.options.CompletionCriteria,
			Step:               step,
			MaxSteps:           l.options.MaxSteps,
			PageObservation:    observation,
			ToolResults:        recentToolResults(toolResults, 5),
			AvailableTools:     allowed,
		}, nil)
		if err != nil {
			result.StopReason = fmt.Sprintf("model inference failed: %v", err)
			result.StepCount = step
			result.ToolResults = toolResults
			return result, nil
		}

		switch strings.TrimSpace(turn.Action) {
		case "finish":
			result.Status = StatusSuccess
			result.StopReason = turn.Rationale
			result.Summary = turn.Summary
			result.Data = turn.Data
			result.StepCount = step
			result.ToolResults = toolResults
			return result, nil
		case "tool":
			call := ToolCall{Tool: turn.Tool, Params: turn.Params}
			l.emit(Event{Type: "agent_tool", Stage: "execute", Data: map[string]any{
				"step": step, "maxSteps": l.options.MaxSteps, "nodeId": l.options.NodeID,
				"tool": call.Tool, "rationale": turn.Rationale,
			}})
			toolResult, execErr := l.options.Tools.Execute(ctx, call, step)
			if execErr != nil {
				toolResult.Error = execErr.Error()
			}
			if toolResult.Params == nil {
				toolResult.Params = map[string]any{}
			}
			toolResults = append(toolResults, toolResult)
			l.emit(Event{Type: "agent_tool_result", Stage: "done", Data: map[string]any{
				"step": step, "tool": call.Tool, "ok": toolResult.OK,
				"error": toolResult.Error, "durationMs": toolResult.Duration,
			}})
			if execErr != nil && isTerminalToolError(execErr) {
				result.Status = StatusFailed
				result.StopReason = fmt.Sprintf("tool %s failed terminally: %v", call.Tool, execErr)
				result.StepCount = step
				result.ToolResults = toolResults
				return result, nil
			}
		default:
			result.Status = StatusFailed
			result.StopReason = fmt.Sprintf("模型返回未知动作 %q", turn.Action)
			result.StepCount = step
			result.ToolResults = toolResults
			return result, nil
		}
	}

	result.Status = StatusBudgetExceeded
	result.StopReason = fmt.Sprintf("已达最大工具步数 %d", l.options.MaxSteps)
	result.StepCount = l.options.MaxSteps
	result.ToolResults = toolResults
	return result, nil
}

// emit 安全地发出一个脱敏事件；回调缺失或 panic 不影响循环本身。
func (l *Loop) emit(event Event) {
	if l.options.Emit == nil {
		return
	}
	func() {
		defer func() { _ = recover() }()
		l.options.Emit(event)
	}()
}

func recentToolResults(results []ToolResultTurn, count int) []ToolResultTurn {
	if len(results) <= count {
		return results
	}
	return results[len(results)-count:]
}

func isTerminalToolError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, token := range []string{"安全控件", "captcha", "turnstile", "prohibited", "security-control", "unauthorized"} {
		if strings.Contains(message, token) {
			return true
		}
	}
	return false
}

package backend

import (
	"context"
	"fmt"
	"strings"
	"time"

	"trace-browser/backend/internal/rpaassistant/agent"
)

// aiAgentToolRunner 把模型决策映射到现有 RPA Runner Handler。
//
// 每个工具对应一个临时 rpaDesignerWorkflowNode，通过 registry 分发执行，
// 从而继承 selector grounding、风险、超时、日志压缩等已有语义。
// 工具白名单由 AI Agent 节点的 allowedTools 字段控制。
type aiAgentToolRunner struct {
	app          *App
	session      *rpaDesignerTargetSession
	runCtx       *rpaDesignerRunContext
	allowedTools map[string]bool
}

var aiAgentToolRegistry = map[string]agent.ToolDescriptor{
	"navigate": {Name: "navigate", Description: "打开指定 URL 页面", Risk: "medium"},
	"click":    {Name: "click", Description: "按 CSS selector 点击页面元素", Risk: "medium"},
	"forms":    {Name: "forms", Description: "填写表单字段", Risk: "medium"},
	"wait":     {Name: "wait", Description: "等待指定毫秒", Risk: "low"},
	"get-text": {Name: "get-text", Description: "按 CSS selector 读取元素文本", Risk: "low"},
	"scroll":   {Name: "scroll", Description: "滚动页面或元素", Risk: "low"},
}

func (r *aiAgentToolRunner) Descriptors(allowed map[string]bool) []agent.ToolDescriptor {
	result := []agent.ToolDescriptor{}
	for name, descriptor := range aiAgentToolRegistry {
		if r.allowedTools != nil && !r.allowedTools[name] {
			continue
		}
		_ = allowed
		result = append(result, descriptor)
	}
	return result
}

func (r *aiAgentToolRunner) Execute(ctx context.Context, call agent.ToolCall, step int) (agent.ToolResultTurn, error) {
	tool := strings.TrimSpace(call.Tool)
	if r.allowedTools != nil && !r.allowedTools[tool] {
		return agent.ToolResultTurn{Tool: tool}, fmt.Errorf("工具 %q 不在该 Agent 节点的允许列表中", tool)
	}
	if _, known := aiAgentToolRegistry[tool]; !known {
		return agent.ToolResultTurn{Tool: tool}, fmt.Errorf("未知工具 %q", tool)
	}

	node := r.buildToolNode(tool, call.Params, step)
	start := time.Now()
	output, err := r.executeToolNode(ctx, tool, node)
	duration := int(time.Since(start).Milliseconds())

	summary := toolResultSummary(tool, output, err)
	data := map[string]any{}
	for key, value := range output {
		if key == "ok" || key == "message" {
			continue
		}
		data[key] = value
	}
	result := agent.ToolResultTurn{
		Step: step, Tool: tool, OK: err == nil, Summary: summary,
		Data: data, Duration: duration,
	}
	if err != nil {
		result.Error = err.Error()
	}
	return result, err
}

func (r *aiAgentToolRunner) buildToolNode(tool string, params map[string]any, step int) rpaDesignerWorkflowNode {
	if params == nil {
		params = map[string]any{}
	}
	config := map[string]interface{}{}
	for key, value := range params {
		config[key] = value
	}
	return rpaDesignerWorkflowNode{
		ID:     fmt.Sprintf("ai-agent-step-%d", step),
		Type:   tool,
		Label:  fmt.Sprintf("AI Agent %s #%d", tool, step),
		Config: config,
	}
}

func (r *aiAgentToolRunner) executeToolNode(ctx context.Context, tool string, node rpaDesignerWorkflowNode) (map[string]interface{}, error) {
	registration, found := defaultRpaDesignerRunnerRegistry().lookup(tool)
	if !found {
		return nil, fmt.Errorf("工具 %q 没有注册的 Runner", tool)
	}
	return registration.Handler(r.app, ctx, r.session, node, r.runCtx)
}

func toolResultSummary(tool string, output map[string]interface{}, err error) string {
	if err != nil {
		return fmt.Sprintf("%s 失败：%v", tool, err)
	}
	if message, ok := output["message"].(string); ok && message != "" {
		return fmt.Sprintf("%s: %s", tool, message)
	}
	return fmt.Sprintf("%s 完成", tool)
}

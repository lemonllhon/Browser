package backend

import (
	"context"
	"fmt"
	"strings"
	"time"

	"trace-browser/backend/internal/rpa"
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
	"navigate": {Name: "navigate", Description: "在当前标签页打开指定 URL。参数：url（必填）", Risk: "medium"},
	"click":    {Name: "click", Description: "按 CSS selector 点击页面元素。参数：selector（必填）、waitForSelector（可选，默认 true）", Risk: "medium"},
	"forms":    {Name: "forms", Description: "填写表单。参数：formFields 数组，每项 {selector, value}；或单字段 {selector, value}", Risk: "medium"},
	"wait":     {Name: "wait", Description: "等待指定毫秒。参数：ms（数值）", Risk: "low"},
	"get-text": {Name: "get-text", Description: "按 CSS selector 读取元素文本。参数：selector（必填）", Risk: "low"},
	"scroll":   {Name: "scroll", Description: "滚动页面或元素。参数：direction（up/down，可选）、selector（可选，滚动到该元素）", Risk: "low"},
}

// rpaDesignerAgentToolNodeType 把模型工具名与参数适配为真实 Runner 节点类型和配置。
// 工具名是面向模型的稳定契约；实际执行与固化都走这里映射到 Catalog 节点类型。
func rpaDesignerAgentToolNodeType(tool string, params map[string]any) (string, map[string]interface{}) {
	if params == nil {
		params = map[string]any{}
	}
	stringParam := func(keys ...string) string {
		for _, key := range keys {
			if text, ok := params[key].(string); ok && strings.TrimSpace(text) != "" {
				return strings.TrimSpace(text)
			}
		}
		return ""
	}
	numberParam := func(keys ...string) (float64, bool) {
		for _, key := range keys {
			switch typed := params[key].(type) {
			case float64:
				return typed, true
			case int:
				return float64(typed), true
			case string:
				var parsed float64
				if _, err := fmt.Sscanf(strings.TrimSpace(typed), "%f", &parsed); err == nil {
					return parsed, true
				}
			}
		}
		return 0, false
	}
	switch tool {
	case "navigate":
		config := map[string]interface{}{"updatePrevTab": true, "active": "true", "waitTabLoaded": "true", "waitTabLoadedTimeout": "30000"}
		if url := stringParam("url"); url != "" {
			config["url"] = url
		}
		return "new-tab", config
	case "click":
		config := map[string]interface{}{
			"clickMode": "single", "findBy": "cssSelector", "waitForSelector": true, "waitSelectorTimeout": 5000,
		}
		if selector := stringParam("selector"); selector != "" {
			config["selector"] = selector
		}
		if findBy := stringParam("findBy"); findBy != "" {
			config["findBy"] = findBy
		}
		if waitFor, ok := params["waitForSelector"].(bool); ok {
			config["waitForSelector"] = waitFor
		}
		return "event-click", config
	case "forms":
		config := map[string]interface{}{"waitForSelector": true, "waitSelectorTimeout": 5000}
		if rawFields, ok := params["formFields"].([]any); ok && len(rawFields) > 0 {
			config["formFields"] = rawFields
			return "forms", config
		}
		if selector := stringParam("selector"); selector != "" {
			config["formFields"] = []any{map[string]any{
				"id": "ai-form-field-1", "label": "AI 表单字段", "selector": selector,
				"value": stringParam("value", "text"),
			}}
		}
		return "forms", config
	case "wait":
		config := map[string]interface{}{"jitterMs": "0"}
		if ms, ok := numberParam("ms", "durationMs", "time"); ok && ms >= 0 {
			config["time"] = fmt.Sprintf("%.0f", ms)
		} else {
			config["time"] = "1000"
		}
		return "delay", config
	case "get-text":
		config := map[string]interface{}{"captureMode": "text", "findBy": "cssSelector", "waitForSelector": true, "waitSelectorTimeout": 5000}
		if selector := stringParam("selector"); selector != "" {
			config["selector"] = selector
		}
		if findBy := stringParam("findBy"); findBy != "" {
			config["findBy"] = findBy
		}
		return "get-text", config
	case "scroll":
		config := map[string]interface{}{"scrollStrategy": "single", "scrollWait": 300}
		if selector := stringParam("selector"); selector != "" {
			config["scrollTarget"] = "element"
			config["selector"] = selector
			config["findBy"] = "cssSelector"
			config["scrollIntoView"] = true
		} else {
			config["scrollTarget"] = "page"
		}
		if direction := stringParam("direction"); direction == "up" {
			config["direction"] = "up"
		}
		return "element-scroll", config
	default:
		return tool, map[string]interface{}{}
	}
}

func (r *aiAgentToolRunner) buildToolNode(tool string, params map[string]any, step int) rpaDesignerWorkflowNode {
	nodeType, config := rpaDesignerAgentToolNodeType(tool, params)
	return rpaDesignerWorkflowNode{
		ID:     fmt.Sprintf("ai-agent-step-%d", step),
		Type:   nodeType,
		Label:  fmt.Sprintf("AI Agent %s #%d", tool, step),
		Config: config,
	}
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
	// 审计留痕（运行畅通原则：不拦截、只记录），失败静默不影响工具执行。
	r.auditToolCall(tool, node, call.Params, err)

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

func (r *aiAgentToolRunner) executeToolNode(ctx context.Context, tool string, node rpaDesignerWorkflowNode) (map[string]interface{}, error) {
	registration, found := defaultRpaDesignerRunnerRegistry().lookup(tool)
	if !found {
		return nil, fmt.Errorf("工具 %q 没有注册的 Runner", tool)
	}
	return registration.Handler(r.app, ctx, r.session, node, r.runCtx)
}

// auditToolCall 把一次工具调用写入审计表（auto_granted），运行畅通原则下仅留痕不拦截。
func (r *aiAgentToolRunner) auditToolCall(tool string, node rpaDesignerWorkflowNode, params map[string]any, execErr error) {
	if r.app == nil || r.runCtx == nil {
		return
	}
	dao, err := r.app.ensureRpaDAO()
	if err != nil {
		return
	}
	state := "auto_granted"
	if execErr != nil {
		state = "exec_error"
	}
	_ = dao.RecordAIToolApproval(rpa.AIToolApproval{
		ApprovalID: fmt.Sprintf("%s-approval-%s", r.runCtx.RunID, node.ID),
		RunID:      r.runCtx.RunID,
		NodeID:     node.ID,
		Tool:       tool,
		Params:     params,
		State:      state,
	})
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

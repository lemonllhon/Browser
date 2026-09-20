package backend

import (
	"context"
	"fmt"
	"strings"
	"time"

	"trace-browser/backend/internal/rpa"
	"trace-browser/backend/internal/rpa/authorization"
	"trace-browser/backend/internal/rpaassistant/agent"
	"trace-browser/backend/internal/rpaassistant/grounding"
	sharedrpa "trace-browser/shared/rpa"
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
	grounding    *aiAgentGroundingState
}

var aiAgentToolRegistry = map[string]agent.ToolDescriptor{
	"navigate": {Name: "navigate", Description: "在当前标签页打开指定 URL。参数：url（必填）", Risk: "medium"},
	"click":    {Name: "click", Description: "点击页面元素。参数：elementRef（来自当前页面观察，必填）", Risk: "medium"},
	"forms":    {Name: "forms", Description: "填写表单。参数：formFields 数组，每项 {elementRef, value}", Risk: "medium"},
	"wait":     {Name: "wait", Description: "等待指定毫秒。参数：ms（数值）", Risk: "low"},
	"get-text": {Name: "get-text", Description: "读取页面元素文本。参数：elementRef（来自当前页面观察，必填）", Risk: "low"},
	"scroll":   {Name: "scroll", Description: "滚动页面或元素。参数：direction（up/down，可选）、elementRef（可选）", Risk: "low"},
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
	if r.grounding == nil {
		return agent.ToolResultTurn{Tool: tool}, fmt.Errorf("grounding is unavailable for AI tool execution")
	}
	params, err := r.grounding.groundedToolParams(tool, call.Params)
	if err != nil {
		return agent.ToolResultTurn{Tool: tool, Error: rpa.RedactAIAuditText(err.Error())}, err
	}
	if tool == "navigate" && !r.grounding.admitsNavigation(stringFromAny(params["url"])) {
		return agent.ToolResultTurn{Tool: tool}, fmt.Errorf("navigate target must remain on the grounded page origin")
	}

	node := r.buildToolNode(tool, params, step)
	if err := r.authorizeToolNode(ctx, node); err != nil {
		r.auditToolCall(tool, node, params, err)
		return agent.ToolResultTurn{Tool: tool, Error: rpa.RedactAIAuditText(err.Error()), Params: rpa.RedactAIAuditMap(params)}, err
	}
	start := time.Now()
	output, err := r.executeToolNode(ctx, node)
	duration := int(time.Since(start).Milliseconds())
	r.auditToolCall(tool, node, params, err)

	summary := rpa.RedactAIAuditText(toolResultSummary(tool, output, err))
	data := map[string]any{}
	for key, value := range output {
		if key == "ok" || key == "message" {
			continue
		}
		data[key] = value
	}
	data = rpa.RedactAIAuditMap(data)
	result := agent.ToolResultTurn{
		Step: step, Tool: tool, OK: err == nil, Summary: summary,
		Data: data, Duration: duration, Params: rpa.RedactAIAuditMap(params),
	}
	if err != nil {
		result.Error = rpa.RedactAIAuditText(err.Error())
	}
	return result, err
}

func (r *aiAgentToolRunner) executeToolNode(ctx context.Context, node rpaDesignerWorkflowNode) (map[string]interface{}, error) {
	registration, found := defaultRpaDesignerRunnerRegistry().lookup(node.Type)
	if !found {
		return nil, fmt.Errorf("节点类型 %q 没有注册的 Runner", node.Type)
	}
	return registration.Handler(r.app, ctx, r.session, node, r.runCtx)
}

func (r *aiAgentToolRunner) authorizeToolNode(ctx context.Context, node rpaDesignerWorkflowNode) error {
	policy, err := authorization.DefaultRiskPolicy()
	if err != nil {
		return fmt.Errorf("load AI tool risk policy: %w", err)
	}
	definition := sharedrpa.WorkflowDefinition{
		SchemaVersion: sharedrpa.SchemaVersion,
		Nodes: []sharedrpa.WorkflowNode{{
			ID: node.ID, Type: node.Type, Label: node.Label, X: node.X, Y: node.Y, Config: cloneAnyMap(node.Config),
		}},
		Edges: []sharedrpa.WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{},
	}
	assessment, err := policy.Assess(ctx, authorization.RiskInput{
		Definition: definition, CatalogHash: sharedrpa.CatalogHash(),
		RootReachable: authorization.ReachableRiskProjection{
			OwnerID: r.runCtx.WorkflowID, CallPath: "ai-agent", StartNodeID: node.ID,
			NodeIDs: []string{node.ID}, ExecutionMode: "single-node",
		},
		BindingVerification: grounding.BindingVerification{Fresh: true},
		TargetOrigin:        r.grounding.targetOrigin(), InitialValues: r.runCtx.Variables, Settings: r.runCtx.Settings,
	})
	if err != nil {
		return fmt.Errorf("assess AI tool risk: %w", err)
	}
	switch assessment.Level {
	case authorization.RiskLow, authorization.RiskMedium:
		return nil
	case authorization.RiskHigh:
		return fmt.Errorf("high-risk AI tool action requires an explicit static workflow node and authorization")
	default:
		return fmt.Errorf("AI tool action is prohibited by risk policy")
	}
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
		Params:     rpa.RedactAIAuditMap(params),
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

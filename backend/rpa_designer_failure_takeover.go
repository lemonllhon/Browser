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
	sharedrpa "trace-browser/shared/rpa"
)

// 失败接管状态机（设计试运行与 RPA 管理调度共用）：
//
//	node_failed → collect_failure_bundle → classify
//	  ├─ 高风险节点（cookie/reset/javascript/create-element/email/group/package 等）
//	  │    → analyze only（不执行任何页面动作，输出 needs_user 分析）
//	  └─ 低/中风险节点
//	       → agent_page_action（工具限定为失败节点自身能力）→ recovered | needs_user
//
// 接管默认关闭，必须通过运行 settings 的 aiTakeoverOnFailure 显式开启；
// RPA 管理调度的开关与设计器试运行共用同一设置键。

const (
	rpaDesignerTakeoverSettingEnabled   = "aiTakeoverOnFailure"
	rpaDesignerTakeoverSettingMaxSteps  = "aiTakeoverMaxSteps"
	rpaDesignerTakeoverSettingTimeoutMS = "aiTakeoverTimeoutMs"
	rpaDesignerTakeoverDefaultMaxSteps  = 8
	rpaDesignerTakeoverMaxStepsCap      = 15
	rpaDesignerTakeoverDefaultTimeoutMS = 120000
	rpaDesignerTakeoverMaxTimeoutMS     = 300000
	rpaDesignerTakeoverNodeType         = "ai-agent-takeover"
)

// rpaDesignerFailureNodeContext 失败 bundle 中的节点上下文（配置经脱敏投影）。
type rpaDesignerFailureNodeContext struct {
	ID     string         `json:"id"`
	Type   string         `json:"type"`
	Label  string         `json:"label,omitempty"`
	Config map[string]any `json:"config,omitempty"`
}

// rpaDesignerFailureBundle 描述一次节点失败的完整上下文。
type rpaDesignerFailureBundle struct {
	RunID          string                          `json:"runId"`
	WorkflowID     string                          `json:"workflowId"`
	StepIndex      int                             `json:"stepIndex"`
	FailedNode     rpaDesignerFailureNodeContext   `json:"failedNode"`
	Upstream       []rpaDesignerFailureNodeContext `json:"upstream,omitempty"`
	Downstream     []rpaDesignerFailureNodeContext `json:"downstream,omitempty"`
	Page           map[string]any                  `json:"page,omitempty"`
	Classification string                          `json:"classification"`
	Error          string                          `json:"error"`
	RunVariables   map[string]any                  `json:"runVariables,omitempty"`
}

// rpaDesignerTakeoverOutcome 失败接管的结论。
type rpaDesignerTakeoverOutcome struct {
	Recovered bool
	Status    string // success | needs_user | failed | unavailable
	Summary   string
	Steps     int
	Output    map[string]interface{}
}

// rpaDesignerClassifyFailure 依据错误信息与节点类型做确定性分类。
func rpaDesignerClassifyFailure(nodeType, message string) string {
	text := strings.ToLower(message)
	switch {
	case nodeType == "sms-verification":
		return "sms"
	case strings.Contains(nodeType, "email"):
		return "email"
	case containsAny(text, "找不到元素", "元素未找到", "元素", "element not found", "no element", "selector", "选择器", "定位"):
		return "element-not-found"
	case containsAny(text, "超时", "timeout", "timed out"):
		return "timeout"
	case containsAny(text, "导航", "navigation", "net::", "err_", "无法访问", "connection"):
		return "navigation"
	case containsAny(text, "取消", "cancelled", "canceled"):
		return "cancelled"
	default:
		return "other"
	}
}

func containsAny(text string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

// rpaDesignerHighRiskTakeoverTypes 高风险节点失败时只做分析，不自动执行页面动作。
var rpaDesignerHighRiskTakeoverTypes = map[string]bool{
	"sms-verification": true, "email": true, "cookie": true, "reset-browser-data": true,
	"javascript-code": true, "create-element": true,
	"blocks-group": true, "block-package": true, "ai-agent": true,
}

// rpaDesignerTakeoverToolsForNode 把 Agent 工具限定在失败节点自身的能力范围内，
// 接管只允许"重做该节点本来要做的事"，不允许引入新的页面能力。
func rpaDesignerTakeoverToolsForNode(nodeType string) []string {
	switch nodeType {
	case "click":
		return []string{"click", "wait", "scroll", "get-text"}
	case "forms", "form-input", "input-text", "select-dropdown":
		return []string{"forms", "click", "wait", "get-text"}
	case "navigate", "new-tab", "switch-tab":
		return []string{"navigate", "wait", "get-text"}
	case "wait":
		return []string{"wait"}
	case "get-text", "element-attribute", "element-exists":
		return []string{"get-text", "wait", "scroll"}
	case "scroll":
		return []string{"scroll", "wait"}
	default:
		return nil
	}
}

// rpaDesignerTakeoverSettings 从运行 settings 解析接管配置（默认关闭）。
type rpaDesignerTakeoverSettings struct {
	Enabled   bool
	MaxSteps  int
	TimeoutMS int
}

func rpaDesignerResolveTakeoverSettings(settings map[string]any) rpaDesignerTakeoverSettings {
	resolved := rpaDesignerTakeoverSettings{
		Enabled:   boolFromAny(settings[rpaDesignerTakeoverSettingEnabled]),
		MaxSteps:  intFromAnyWithDefault(settings[rpaDesignerTakeoverSettingMaxSteps], rpaDesignerTakeoverDefaultMaxSteps),
		TimeoutMS: intFromAnyWithDefault(settings[rpaDesignerTakeoverSettingTimeoutMS], rpaDesignerTakeoverDefaultTimeoutMS),
	}
	if resolved.MaxSteps < 1 {
		resolved.MaxSteps = 1
	}
	if resolved.MaxSteps > rpaDesignerTakeoverMaxStepsCap {
		resolved.MaxSteps = rpaDesignerTakeoverMaxStepsCap
	}
	if resolved.TimeoutMS < 10000 {
		resolved.TimeoutMS = 10000
	}
	if resolved.TimeoutMS > rpaDesignerTakeoverMaxTimeoutMS {
		resolved.TimeoutMS = rpaDesignerTakeoverMaxTimeoutMS
	}
	return resolved
}

// rpaDesignerSanitizeTakeoverConfig 失败节点配置投影：只保留标量、剔除敏感键、截断长值。
func rpaDesignerSanitizeTakeoverConfig(config map[string]any) map[string]any {
	if len(config) == 0 {
		return nil
	}
	sensitive := map[string]bool{
		"value": true, "jsoncode": true, "usejson": true, "code": true, "html": true,
		"css": true, "javascript": true, "preloadscripts": true, "adminauth": true,
		"customauth": true, "password": true, "refreshtoken": true, "accesstoken": true,
		"clientsecret": true, "apikey": true, "accountemail": true,
	}
	projected := map[string]any{}
	for key, value := range config {
		lower := strings.ToLower(strings.TrimSpace(key))
		if sensitive[lower] || strings.Contains(lower, "password") || strings.Contains(lower, "token") || strings.Contains(lower, "secret") {
			continue
		}
		switch typed := value.(type) {
		case string:
			if len(typed) > 200 {
				typed = typed[:200]
			}
			if strings.TrimSpace(typed) != "" {
				projected[key] = typed
			}
		case bool, int, int32, int64, float32, float64:
			projected[key] = typed
		}
	}
	if len(projected) == 0 {
		return nil
	}
	return projected
}

func rpaDesignerTakeoverNodeContext(node rpaDesignerWorkflowNode) rpaDesignerFailureNodeContext {
	return rpaDesignerFailureNodeContext{
		ID: node.ID, Type: node.Type, Label: node.Label,
		Config: rpaDesignerSanitizeTakeoverConfig(node.Config),
	}
}

// rpaDesignerBuildFailureBundle 收集失败节点、上下游意图、页面观察与变量摘要。
// 变量只传键名与标量摘要，避免把大对象或敏感值送入模型上下文。
func (a *App) rpaDesignerBuildFailureBundle(ctx context.Context, session *rpaDesignerTargetSession, runID, workflowID string, stepIndex int, failedNode rpaDesignerWorkflowNode, incoming, outgoing map[string][]rpaDesignerWorkflowEdge, nodesByID map[string]rpaDesignerWorkflowNode, runError string, runCtx *rpaDesignerRunContext) *rpaDesignerFailureBundle {
	bundle := &rpaDesignerFailureBundle{
		RunID: runID, WorkflowID: workflowID, StepIndex: stepIndex,
		FailedNode: rpaDesignerTakeoverNodeContext(failedNode),
		Error:      runError,
	}
	bundle.Classification = rpaDesignerClassifyFailure(failedNode.Type, runError)

	seen := map[string]bool{failedNode.ID: true}
	appendContexts := func(edges []rpaDesignerWorkflowEdge, neighborOf func(rpaDesignerWorkflowEdge) string, limit int) []rpaDesignerFailureNodeContext {
		contexts := []rpaDesignerFailureNodeContext{}
		for _, edge := range edges {
			if len(contexts) >= limit {
				break
			}
			node, ok := nodesByID[neighborOf(edge)]
			if !ok || seen[node.ID] {
				continue
			}
			seen[node.ID] = true
			contexts = append(contexts, rpaDesignerTakeoverNodeContext(node))
		}
		return contexts
	}
	bundle.Upstream = appendContexts(incoming[failedNode.ID], func(edge rpaDesignerWorkflowEdge) string { return edge.Source }, 3)
	bundle.Downstream = appendContexts(outgoing[failedNode.ID], func(edge rpaDesignerWorkflowEdge) string { return edge.Target }, 3)
	if runCtx != nil {
		bundle.RunVariables = rpaDesignerVariableLogSummary(runCtx.Variables)
	}
	if session != nil {
		observer := &aiAgentPageObserver{app: a, session: session, contextMode: "dom", grounding: newAIAgentGroundingState()}
		if observation, err := observer.Observe(ctx); err == nil && observation != nil {
			bundle.Page = observation
		}
	}
	if runCtx != nil {
		secrets := rpaDesignerSMSLogSecrets(runCtx.Variables)
		bundle.Error = stringFromAny(rpaDesignerSMSRedactValue(bundle.Error, secrets))
		bundle.FailedNode.Config = anyMapFromAny(rpaDesignerSMSRedactValue(bundle.FailedNode.Config, secrets))
		for i := range bundle.Upstream {
			bundle.Upstream[i].Config = anyMapFromAny(rpaDesignerSMSRedactValue(bundle.Upstream[i].Config, secrets))
		}
		for i := range bundle.Downstream {
			bundle.Downstream[i].Config = anyMapFromAny(rpaDesignerSMSRedactValue(bundle.Downstream[i].Config, secrets))
		}
		bundle.Page = anyMapFromAny(rpaDesignerSMSRedactValue(bundle.Page, secrets))
	}
	return bundle
}

// rpaDesignerTakeoverAnalysisPrompt 生成分析/接管共用提示词。
func rpaDesignerTakeoverAnalysisPrompt(bundle *rpaDesignerFailureBundle) string {
	payload, err := json.Marshal(bundle)
	if err != nil {
		payload = []byte("{}")
	}
	return "你是 RPA 工作流的失败接管分析器。工作流中一个节点执行失败，需要你根据上下文分析失败原因并给出结论。\n" +
		"规则：\n" +
		"1. 只分析，不假设有工具可调用；\n" +
		"2. 根据上游节点的意图与下游节点的期望，推断该失败节点原本要完成什么；\n" +
		"3. rootCauseHypothesis 说明最可能的失败原因；suggestedFix 给出针对失败节点的具体修复建议（选择器、等待、超时、配置字段等）；\n" +
		"4. canAutoRecover 表示该失败是否可以通过重试/等待/重新定位在页面上自动恢复；\n" +
		"5. 不得建议访问凭据、手机号、短信正文、验证码或 Cookie 值，也不得建议绕过 CAPTCHA 或安全控件。\n" +
		"6. 短信节点失败时仅分析，禁止自动重新购买号码或修改服务商、国家、服务、运营商和价格后重试。\n" +
		"失败上下文 JSON：\n" + string(payload)
}

var rpaDesignerTakeoverAnalysisSchema = provider.JSONSchemaDefinition{
	Name:        "rpa_failure_takeover_analysis",
	Description: "Structured analysis for a failed RPA workflow node.",
	Schema:      json.RawMessage(`{"type":"object","required":["rootCauseHypothesis","suggestedFix"],"additionalProperties":false,"properties":{"rootCauseHypothesis":{"type":"string","maxLength":600},"suggestedFix":{"type":"string","maxLength":600},"canAutoRecover":{"type":"boolean"},"confidence":{"type":"string","enum":["low","medium","high"]}}}`),
}

// rpaDesignerFailureTakeover 失败接管入口：按节点风险分流到页面接管或纯分析。
func (a *App) rpaDesignerFailureTakeover(ctx context.Context, session *rpaDesignerTargetSession, bundle *rpaDesignerFailureBundle, runCtx *rpaDesignerRunContext, config rpaDesignerTakeoverSettings) rpaDesignerTakeoverOutcome {
	outcome := a.rpaDesignerFailureTakeoverDispatch(ctx, session, bundle, runCtx, config)
	if bundle != nil {
		a.recordAIFailureChain(bundle, outcome)
	}
	return outcome
}

func (a *App) rpaDesignerFailureTakeoverDispatch(ctx context.Context, session *rpaDesignerTargetSession, bundle *rpaDesignerFailureBundle, runCtx *rpaDesignerRunContext, config rpaDesignerTakeoverSettings) rpaDesignerTakeoverOutcome {
	if a == nil || a.rpaAssistant == nil || a.rpaAssistant.generation == nil {
		return rpaDesignerTakeoverOutcome{Status: "unavailable", Summary: "AI 接管不可用：AI 服务未配置"}
	}
	if bundle == nil {
		return rpaDesignerTakeoverOutcome{Status: "failed", Summary: "AI 接管失败：缺少失败上下文"}
	}
	if ctx.Err() != nil {
		return rpaDesignerTakeoverOutcome{Status: "cancelled", Summary: "AI 接管已取消"}
	}
	if rpaDesignerHighRiskTakeoverTypes[bundle.FailedNode.Type] {
		return a.rpaDesignerTakeoverAnalyze(ctx, bundle)
	}
	tools := rpaDesignerTakeoverToolsForNode(bundle.FailedNode.Type)
	if len(tools) == 0 {
		return a.rpaDesignerTakeoverAnalyze(ctx, bundle)
	}
	return a.rpaDesignerTakeoverAct(ctx, session, bundle, runCtx, tools, config)
}

// rpaDesignerTakeoverAnalyze 高风险/未知节点：只产出结构化分析，不执行页面动作。
func (a *App) rpaDesignerTakeoverAnalyze(ctx context.Context, bundle *rpaDesignerFailureBundle) rpaDesignerTakeoverOutcome {
	inference := rpaAssistantRuntimeInference{runtime: a.rpaAssistant}
	result, err := inference.Invoke(ctx, providersettings.InferenceRequest{
		OperationID:     "rpa_takeover_analysis",
		StructuredMode:  provider.StructuredJSONSchema,
		Instructions:    "返回一个 JSON 对象：rootCauseHypothesis、suggestedFix、canAutoRecover、confidence。",
		Messages:        []provider.Message{{Role: "user", Content: rpaDesignerTakeoverAnalysisPrompt(bundle)}},
		JSONSchema:      &rpaDesignerTakeoverAnalysisSchema,
		MaxOutputTokens: 1024,
	}, nil)
	if err != nil {
		return rpaDesignerTakeoverOutcome{Status: "failed", Summary: fmt.Sprintf("AI 接管分析失败：%v", err)}
	}
	var analysis struct {
		RootCause  string `json:"rootCauseHypothesis"`
		Fix        string `json:"suggestedFix"`
		CanAuto    bool   `json:"canAutoRecover"`
		Confidence string `json:"confidence"`
	}
	if err := json.Unmarshal([]byte(result.Text), &analysis); err != nil {
		return rpaDesignerTakeoverOutcome{Status: "failed", Summary: "AI 接管分析返回格式无效"}
	}
	summary := fmt.Sprintf("AI 分析（%s，置信度 %s）：原因 — %s；建议 — %s",
		bundle.Classification, confidenceText(analysis.Confidence), analysis.RootCause, analysis.Fix)
	if analysis.CanAuto {
		summary += "；AI 判断可自动恢复，但该节点为高风险类型，需要用户确认后再重试。"
	}
	return rpaDesignerTakeoverOutcome{
		Status: "needs_user", Recovered: false, Summary: summary,
		Output: map[string]interface{}{"rootCauseHypothesis": analysis.RootCause, "suggestedFix": analysis.Fix, "canAutoRecover": analysis.CanAuto},
	}
}

func confidenceText(value string) string {
	switch strings.TrimSpace(value) {
	case "low", "medium", "high":
		return strings.TrimSpace(value)
	default:
		return "unknown"
	}
}

// rpaDesignerTakeoverAct 低/中风险节点：用受限工具在页面上尝试完成失败节点的意图。
func (a *App) rpaDesignerTakeoverAct(ctx context.Context, session *rpaDesignerTargetSession, bundle *rpaDesignerFailureBundle, runCtx *rpaDesignerRunContext, tools []string, config rpaDesignerTakeoverSettings) rpaDesignerTakeoverOutcome {
	inference := rpaAssistantRuntimeInference{runtime: a.rpaAssistant}
	groundingState := newAIAgentGroundingState()
	runner := &aiAgentToolRunner{app: a, session: session, runCtx: runCtx, allowedTools: toolSet(tools), grounding: groundingState}
	observer := &aiAgentPageObserver{app: a, session: session, contextMode: "dom", grounding: groundingState}
	objective := rpaDesignerTakeoverObjective(bundle)

	// 子级控制：cancel/pause/resume 只作用于接管自身，不影响整个工作流运行。
	agentCtx, agentCancel := context.WithCancel(ctx)
	control := &rpaDesignerAgentControl{
		cancel: agentCancel, workflowID: bundle.WorkflowID,
		profileID: session.ProfileID, targetID: session.Target.Id,
	}
	rpaDesignerRegisterAgentControl(bundle.RunID, bundle.FailedNode.ID, control)
	defer func() {
		rpaDesignerUnregisterAgentControl(bundle.RunID, bundle.FailedNode.ID)
		agentCancel()
	}()

	loopStartedAt := time.Now()
	loop := agent.NewLoop(agent.LoopOptions{
		Inference:          agentLoopInference{inference: inference},
		Tools:              runner,
		Observer:           observer,
		Objective:          objective,
		CompletionCriteria: "失败节点的原始操作已在当前页面成功完成（元素已找到并完成交互/读取）。",
		MaxSteps:           config.MaxSteps,
		Timeout:            time.Duration(config.TimeoutMS) * time.Millisecond,
		WorkflowID:         bundle.WorkflowID,
		RunID:              bundle.RunID,
		NodeID:             bundle.FailedNode.ID,
		ProfileID:          session.ProfileID,
		TargetID:           session.Target.Id,
		Emit:               a.rpaDesignerAgentProgressEmitter(bundle.RunID, bundle.FailedNode.ID, "AI 失败接管中"),
		PauseCheck:         control.isPaused,
	})
	result, err := loop.Run(agentCtx)
	if err != nil {
		return rpaDesignerTakeoverOutcome{Status: "failed", Summary: fmt.Sprintf("AI 页面接管失败：%v", err)}
	}
	a.recordAIAgentLoopRun("takeover", bundle.RunID, bundle.WorkflowID, bundle.FailedNode.ID, objective, config.MaxSteps, loopStartedAt, &result)
	output := map[string]interface{}{
		"aiTakeover":     true,
		"agentStatus":    result.Status,
		"agentStepCount": result.StepCount,
	}
	if result.Summary != "" {
		output["agentSummary"] = result.Summary
	}
	recovered := result.Status == agent.StatusSuccess
	statusText := "未成功"
	switch result.Status {
	case agent.StatusSuccess:
		statusText = "成功"
	case agent.StatusCancelled:
		statusText = "已被用户终止"
	case agent.StatusNeedsUser:
		statusText = "需要人工接管"
	case agent.StatusBudgetExceeded:
		statusText = "步数耗尽"
	}
	summary := fmt.Sprintf("AI 页面接管%s：共 %d 步。%s", statusText, result.StepCount, result.Summary)
	return rpaDesignerTakeoverOutcome{
		Recovered: recovered,
		Status:    map[bool]string{true: "success", false: "needs_user"}[recovered],
		Summary:   summary, Steps: result.StepCount, Output: output,
	}
}

func rpaDesignerTakeoverObjective(bundle *rpaDesignerFailureBundle) string {
	intent := "完成该节点原本要执行的操作"
	if len(bundle.Downstream) > 0 {
		next := bundle.Downstream[0]
		intent = fmt.Sprintf("完成该节点原本要执行的操作，让后续节点「%s」可以继续", nodeDisplayName(next))
	}
	return fmt.Sprintf(
		"工作流节点「%s」（类型 %s）执行失败，分类为 %s，错误：%s。请通过页面工具在当前页面上%s。\n"+
			"不要尝试登录、输入凭据、读取 Cookie、绕过验证码或访问与该节点意图无关的页面。",
		nodeDisplayName(bundle.FailedNode), bundle.FailedNode.Type, bundle.Classification, bundle.Error, intent,
	)
}

func nodeDisplayName(node rpaDesignerFailureNodeContext) string {
	if strings.TrimSpace(node.Label) != "" {
		return node.Label
	}
	return node.Type
}

// rpaDesignerAgentProgressEmitter 把 Agent Loop 的脱敏事件转换成运行实时事件。
// 伪步骤使用固定 stepId，前端按 stepId 原位更新，运行结束后的完整结果会整体覆盖。
func (a *App) rpaDesignerAgentProgressEmitter(runID, nodeID, label string) func(agent.Event) {
	return func(event agent.Event) {
		if a == nil || strings.TrimSpace(runID) == "" {
			return
		}
		data := event.Data
		if data == nil {
			data = map[string]interface{}{}
		}
		data["agentEvent"] = event.Type
		data["agentStage"] = event.Stage
		step := RpaDesignerStepLog{
			StepID:    fmt.Sprintf("agent-progress-%s", nodeID),
			NodeID:    nodeID,
			NodeType:  rpaDesignerTakeoverNodeType,
			NodeLabel: label,
			Status:    "running",
			StartedAt: time.Now().Format(time.RFC3339Nano),
			Output:    data,
		}
		a.emitRpaDesignerRunEvent(RpaDesignerRunEvent{RunID: runID, EventType: "step", Status: "running", Step: &step})
	}
}

// rpaDesignerTakeoverStepLog 把一次接管尝试记录为步骤日志。
func rpaDesignerTakeoverStepLog(bundle *rpaDesignerFailureBundle, outcome rpaDesignerTakeoverOutcome, startedAt time.Time) RpaDesignerStepLog {
	endedAt := time.Now()
	pageURL := ""
	if bundle != nil && bundle.Page != nil {
		pageURL = stringFromAny(bundle.Page["url"])
	}
	output := map[string]interface{}{}
	if outcome.Output != nil {
		output = outcome.Output
	}
	output["classification"] = bundle.Classification
	output["takeoverMode"] = map[bool]string{true: "page-action", false: "analysis"}[outcome.Recovered]
	if strings.TrimSpace(outcome.Summary) != "" {
		output["summary"] = outcome.Summary
	}
	return RpaDesignerStepLog{
		StepID:     fmt.Sprintf("step-%03d-ai-takeover-%s", bundle.StepIndex+1, bundle.FailedNode.ID),
		NodeID:     bundle.FailedNode.ID,
		NodeType:   rpaDesignerTakeoverNodeType,
		NodeLabel:  "AI 失败接管",
		Status:     outcome.Status,
		StartedAt:  startedAt.Format(time.RFC3339Nano),
		EndedAt:    endedAt.Format(time.RFC3339Nano),
		DurationMs: endedAt.Sub(startedAt).Milliseconds(),
		Output:     output,
		PageURL:    pageURL,
	}
}

// rpaDesignerCatalogNodeRisk 查询节点在 Catalog 中的 AI 最低风险等级。
func rpaDesignerCatalogNodeRisk(nodeType string) string {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		return ""
	}
	for _, node := range catalog.Nodes {
		if node.Type == nodeType {
			return node.AI.MinimumRisk
		}
	}
	return ""
}

// rpaDesignerAllowedRunSettingsOverride 计划/任务级允许覆盖的运行设置键。
var rpaDesignerAllowedRunSettingsOverride = map[string]bool{
	"aiTakeoverOnFailure": true,
	"aiTakeoverMaxSteps":  true,
	"aiTakeoverTimeoutMs": true,
}

// rpaDesignerTakeoverOverrideJSONFromMap 从计划 trigger / 任务 config 提取白名单覆盖键并序列化。
func rpaDesignerTakeoverOverrideJSONFromMap(source map[string]any) string {
	if len(source) == 0 {
		return ""
	}
	override := map[string]any{}
	for key := range rpaDesignerAllowedRunSettingsOverride {
		if value, ok := source[key]; ok {
			override[key] = value
		}
	}
	if len(override) == 0 {
		return ""
	}
	encoded, err := json.Marshal(override)
	if err != nil {
		return ""
	}
	return string(encoded)
}

// rpaDesignerApplyRunSettingsOverride 把计划/任务级设置覆盖应用到运行 settings。
// 仅白名单键生效；覆盖发生在授权快照之后，不影响快照 digest 校验。
func rpaDesignerApplyRunSettingsOverride(settings map[string]interface{}, overrideJSON string) {
	if settings == nil || strings.TrimSpace(overrideJSON) == "" {
		return
	}
	decoded := map[string]interface{}{}
	if err := json.Unmarshal([]byte(overrideJSON), &decoded); err != nil {
		return
	}
	for key, value := range decoded {
		if !rpaDesignerAllowedRunSettingsOverride[key] {
			continue
		}
		settings[key] = value
	}
}

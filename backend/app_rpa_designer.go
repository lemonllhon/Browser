package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type RpaDesignerSessionStartInput struct {
	ProfileID string `json:"profileId"`
	TargetURL string `json:"targetUrl"`
}

type RpaDesignerProfileInput struct {
	ProfileID string `json:"profileId"`
}

type RpaDesignerRunInput struct {
	ProfileID      string `json:"profileId"`
	TargetURL      string `json:"targetUrl"`
	DefinitionJSON string `json:"definitionJson"`
	StartNodeID    string `json:"startNodeId"`
	RunMode        string `json:"runMode"`
}

type RpaDesignerWindowOpenInput struct {
	WorkflowID string `json:"workflowId"`
}

type RpaDesignerWindowAdapter interface {
	OpenRpaDesignerWindow(workflowID string) error
}

type RpaDesignerSessionInfo struct {
	ProfileID      string `json:"profileId"`
	ProfileName    string `json:"profileName"`
	DebugPort      int    `json:"debugPort"`
	TargetID       string `json:"targetId"`
	TargetURL      string `json:"targetUrl"`
	Title          string `json:"title"`
	Connected      bool   `json:"connected"`
	SelectorActive bool   `json:"selectorActive"`
}

type RpaElementSelectorResult struct {
	Picked             bool              `json:"picked"`
	TagName            string            `json:"tagName"`
	Text               string            `json:"text"`
	CSSSelector        string            `json:"cssSelector"`
	XPath              string            `json:"xpath"`
	Attributes         map[string]string `json:"attributes"`
	FrameURL           string            `json:"frameUrl"`
	PageURL            string            `json:"pageUrl"`
	PageTitle          string            `json:"pageTitle"`
	BoundingRect       map[string]any    `json:"boundingRect"`
	SelectorCandidates []map[string]any  `json:"selectorCandidates"`
}

type RpaDesignerRunResult struct {
	RunID      string                 `json:"runId"`
	Status     string                 `json:"status"`
	RunMode    string                 `json:"runMode"`
	StartNode  string                 `json:"startNodeId"`
	ProfileID  string                 `json:"profileId"`
	TargetURL  string                 `json:"targetUrl"`
	StartedAt  string                 `json:"startedAt"`
	EndedAt    string                 `json:"endedAt"`
	DurationMs int64                  `json:"durationMs"`
	Error      string                 `json:"error,omitempty"`
	Steps      []RpaDesignerStepLog   `json:"steps"`
	Variables  map[string]interface{} `json:"variables,omitempty"`
}

type RpaDesignerStepLog struct {
	StepID     string                 `json:"stepId"`
	NodeID     string                 `json:"nodeId"`
	NodeType   string                 `json:"nodeType"`
	NodeLabel  string                 `json:"nodeLabel"`
	Status     string                 `json:"status"`
	StartedAt  string                 `json:"startedAt"`
	EndedAt    string                 `json:"endedAt"`
	DurationMs int64                  `json:"durationMs"`
	Input      map[string]interface{} `json:"input,omitempty"`
	Output     map[string]interface{} `json:"output,omitempty"`
	Error      string                 `json:"error,omitempty"`
	PageURL    string                 `json:"pageUrl,omitempty"`
}

type rpaDesignerWorkflowDefinition struct {
	SchemaVersion int                       `json:"schemaVersion"`
	Nodes         []rpaDesignerWorkflowNode `json:"nodes"`
	Edges         []rpaDesignerWorkflowEdge `json:"edges"`
	Variables     map[string]string         `json:"variables"`
	Settings      map[string]string         `json:"settings"`
}

type rpaDesignerWorkflowNode struct {
	ID     string         `json:"id"`
	Type   string         `json:"type"`
	Label  string         `json:"label"`
	Config map[string]any `json:"config"`
}

type rpaDesignerWorkflowEdge struct {
	ID           string `json:"id"`
	Source       string `json:"source"`
	Target       string `json:"target"`
	Label        string `json:"label"`
	Condition    string `json:"condition"`
	EdgeType     string `json:"edgeType"`
	PathStrategy string `json:"pathStrategy"`
	Description  string `json:"description"`
}

type rpaDesignerRunContext struct {
	Variables  map[string]interface{}
	LastOutput map[string]interface{}
	LastOK     bool
}

type rpaDesignerTargetSession struct {
	ProfileID      string
	ProfileName    string
	DebugPort      int
	Target         windowSyncTarget
	TargetURL      string
	SelectorActive bool
}

var rpaDesignerSessions = struct {
	mu       sync.Mutex
	sessions map[string]rpaDesignerTargetSession
}{
	sessions: make(map[string]rpaDesignerTargetSession),
}

func (a *App) SetRpaDesignerWindowAdapter(adapter RpaDesignerWindowAdapter) {
	if a == nil {
		return
	}
	a.rpaDesignerWindowMu.Lock()
	a.rpaDesignerWindowAdapter = adapter
	a.rpaDesignerWindowMu.Unlock()
}

func (a *App) RpaDesignerWindowOpen(input RpaDesignerWindowOpenInput) error {
	if a == nil {
		return fmt.Errorf("应用尚未初始化")
	}
	a.rpaDesignerWindowMu.RLock()
	adapter := a.rpaDesignerWindowAdapter
	a.rpaDesignerWindowMu.RUnlock()
	if adapter == nil {
		return fmt.Errorf("Lemon-like Designer 窗口适配器尚未初始化")
	}
	return adapter.OpenRpaDesignerWindow(input.WorkflowID)
}

func (a *App) RpaDesignerSessionStart(input RpaDesignerSessionStartInput) (*RpaDesignerSessionInfo, error) {
	profileID := strings.TrimSpace(input.ProfileID)
	if profileID == "" {
		return nil, fmt.Errorf("请选择用于 Lemon-like Designer 的专用实例")
	}
	targetURL := normalizeRpaDesignerURL(input.TargetURL)

	if debugPort, err := a.getDebugPort(profileID); err == nil && debugPort > 0 {
		target, targetErr := rpaDesignerReusableTargetForRunningProfile(debugPort, targetURL)
		if targetErr != nil {
			return nil, targetErr
		}
		session := rpaDesignerTargetSession{
			ProfileID:      profileID,
			DebugPort:      debugPort,
			Target:         target,
			TargetURL:      target.Url,
			SelectorActive: false,
		}
		storeRpaDesignerSession(session)
		return rpaDesignerSessionInfo(session), nil
	}

	profile, err := a.BrowserInstanceStartWithParams(profileID, nil, []string{targetURL}, true)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, fmt.Errorf("实例启动失败：未返回实例信息")
	}
	debugPort := profile.DebugPort
	if debugPort <= 0 {
		port, portErr := a.getDebugPort(profileID)
		if portErr != nil {
			return nil, portErr
		}
		debugPort = port
	}

	target, err := rpaDesignerTargetForURL(debugPort, targetURL)
	if err != nil {
		return nil, err
	}

	session := rpaDesignerTargetSession{
		ProfileID:      profileID,
		ProfileName:    profile.ProfileName,
		DebugPort:      debugPort,
		Target:         target,
		TargetURL:      targetURL,
		SelectorActive: false,
	}
	storeRpaDesignerSession(session)
	return rpaDesignerSessionInfo(session), nil
}

func (a *App) RpaDesignerSelectorStart(input RpaDesignerProfileInput) (*RpaDesignerSessionInfo, error) {
	session, err := a.rpaDesignerSessionForProfile(input.ProfileID)
	if err != nil {
		return nil, err
	}
	session, err = a.ensureRpaDesignerInjectableTarget(session)
	if err != nil {
		return nil, err
	}
	if _, err := cdpEvaluateRpaDesignerScript(session.Target.WebSocketURL, rpaElementSelectorInjectionScript()); err != nil {
		invalidatePageWebSocketTargets(session.DebugPort)
		refreshed, refreshErr := a.ensureRpaDesignerInjectableTarget(session)
		if refreshErr != nil {
			return nil, fmt.Errorf("选择器脚本注入失败，且刷新目标页失败：%v；原始错误：%w", refreshErr, err)
		}
		session = refreshed
		if _, retryErr := cdpEvaluateRpaDesignerScript(session.Target.WebSocketURL, rpaElementSelectorInjectionScript()); retryErr != nil {
			return nil, fmt.Errorf("选择器脚本注入失败（target=%s）：%w", session.Target.Url, retryErr)
		}
	}
	session.SelectorActive = true
	storeRpaDesignerSession(session)
	return rpaDesignerSessionInfo(session), nil
}

func (a *App) RpaDesignerSelectorResultGet(input RpaDesignerProfileInput) (*RpaElementSelectorResult, error) {
	session, err := a.rpaDesignerSessionForProfile(input.ProfileID)
	if err != nil {
		return nil, err
	}
	result, err := cdpCallWebSocket(session.Target.WebSocketURL, "Runtime.evaluate", map[string]any{
		"expression":    `window.__lemonRpaSelectorResult || { picked: false }`,
		"awaitPromise":  false,
		"returnByValue": true,
	})
	if err != nil {
		return nil, err
	}
	value, _ := runtimeEvaluateValue(result).(map[string]any)
	selectorResult := rpaElementSelectorResultFromMap(value)
	if selectorResult.Picked {
		session.SelectorActive = false
		storeRpaDesignerSession(session)
	}
	return selectorResult, nil
}

func (a *App) RpaDesignerSelectorStop(input RpaDesignerProfileInput) (*RpaDesignerSessionInfo, error) {
	session, err := a.rpaDesignerSessionForProfile(input.ProfileID)
	if err != nil {
		return nil, err
	}
	_, _ = cdpCallWebSocket(session.Target.WebSocketURL, "Runtime.evaluate", map[string]any{
		"expression":    `window.__lemonRpaSelectorStop && window.__lemonRpaSelectorStop(); true`,
		"awaitPromise":  false,
		"returnByValue": true,
	})
	session.SelectorActive = false
	storeRpaDesignerSession(session)
	return rpaDesignerSessionInfo(session), nil
}

func (a *App) RpaDesignerRun(ctx context.Context, input RpaDesignerRunInput) (*RpaDesignerRunResult, error) {
	if a == nil {
		return nil, fmt.Errorf("应用尚未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	profileID := strings.TrimSpace(input.ProfileID)
	if profileID == "" {
		return nil, fmt.Errorf("请选择用于 Designer 试运行的实例")
	}
	definition, err := parseRpaDesignerWorkflowDefinition(input.DefinitionJSON)
	if err != nil {
		return nil, err
	}
	if len(definition.Nodes) == 0 {
		return nil, fmt.Errorf("当前工作流没有可执行节点")
	}
	runMode := normalizeRpaDesignerRunMode(input.RunMode)
	startNodeID := strings.TrimSpace(input.StartNodeID)

	sessionInfo, err := a.RpaDesignerSessionStart(RpaDesignerSessionStartInput{
		ProfileID: profileID,
		TargetURL: input.TargetURL,
	})
	if err != nil {
		return nil, err
	}
	session, err := a.rpaDesignerSessionForProfile(sessionInfo.ProfileID)
	if err != nil {
		return nil, err
	}
	session, err = a.ensureRpaDesignerInjectableTarget(session)
	if err != nil {
		return nil, err
	}

	startedAt := time.Now()
	result := &RpaDesignerRunResult{
		RunID:     fmt.Sprintf("designer-run-%d", startedAt.UnixNano()),
		Status:    "running",
		RunMode:   runMode,
		ProfileID: profileID,
		TargetURL: session.Target.Url,
		StartedAt: startedAt.Format(time.RFC3339Nano),
		Steps:     []RpaDesignerStepLog{},
		Variables: map[string]interface{}{},
	}
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	for key, value := range definition.Variables {
		runCtx.Variables[key] = value
	}

	nodesByID := make(map[string]rpaDesignerWorkflowNode, len(definition.Nodes))
	outgoing := make(map[string][]rpaDesignerWorkflowEdge)
	for _, node := range definition.Nodes {
		if strings.TrimSpace(node.ID) == "" {
			continue
		}
		node.Type = strings.TrimSpace(node.Type)
		if node.Type == "" {
			node.Type = "unknown"
		}
		if node.Config == nil {
			node.Config = map[string]any{}
		}
		nodesByID[node.ID] = node
	}
	for _, edge := range definition.Edges {
		if strings.TrimSpace(edge.Source) == "" || strings.TrimSpace(edge.Target) == "" {
			continue
		}
		outgoing[edge.Source] = append(outgoing[edge.Source], edge)
	}

	current, err := rpaDesignerResolveStartNode(definition, nodesByID, startNodeID)
	if err != nil {
		return nil, err
	}
	result.StartNode = current.ID
	if strings.TrimSpace(current.ID) == "" {
		return nil, fmt.Errorf("未找到可执行的开始节点")
	}

	status := "success"
	var runError string
	executedSteps := 0
	for stepIndex := 0; stepIndex < 200 && strings.TrimSpace(current.ID) != ""; stepIndex++ {
		executedSteps++
		if err := ctx.Err(); err != nil {
			status = "cancelled"
			runError = err.Error()
			break
		}
		if runMode != "single-node" && stepIndex > 0 && rpaDesignerNodeHasBreakpoint(current) {
			pauseReason := "命中调试断点，已在执行前暂停"
			step := a.rpaDesignerPausedStep(&session, current, runCtx, stepIndex, pauseReason)
			result.Steps = append(result.Steps, step)
			status = "paused"
			runError = pauseReason
			break
		}
		step := a.runRpaDesignerNode(ctx, &session, current, runCtx, stepIndex)
		result.Steps = append(result.Steps, step)
		if step.Output != nil {
			runCtx.LastOutput = step.Output
			runCtx.LastOK = step.Status == "success" || step.Status == "skipped"
			for key, value := range step.Output {
				if strings.HasPrefix(key, "variable:") {
					runCtx.Variables[strings.TrimPrefix(key, "variable:")] = value
				}
			}
		}
		if step.Status == "failed" {
			if runMode != "single-node" {
				if fallback, ok := rpaDesignerFallbackEdge(outgoing[current.ID]); ok {
					current = nodesByID[fallback.Target]
					continue
				}
			}
			status = "failed"
			runError = step.Error
			break
		}
		if runMode == "single-node" {
			break
		}
		nextEdge, ok := a.rpaDesignerNextEdge(ctx, session, outgoing[current.ID], runCtx)
		if !ok {
			break
		}
		nextNode, ok := nodesByID[nextEdge.Target]
		if !ok {
			status = "failed"
			runError = fmt.Sprintf("连线目标节点不存在: %s", nextEdge.Target)
			break
		}
		current = nextNode
	}
	if status == "success" && executedSteps >= 200 && strings.TrimSpace(current.ID) != "" {
		status = "failed"
		runError = "Designer 试运行超过 200 步，可能存在循环或未收敛的分支"
	}
	if status == "running" {
		status = "success"
	}
	endedAt := time.Now()
	result.Status = status
	result.Error = runError
	result.EndedAt = endedAt.Format(time.RFC3339Nano)
	result.DurationMs = endedAt.Sub(startedAt).Milliseconds()
	result.TargetURL = session.Target.Url
	result.Variables = runCtx.Variables
	return result, nil
}

func parseRpaDesignerWorkflowDefinition(raw string) (rpaDesignerWorkflowDefinition, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return rpaDesignerWorkflowDefinition{}, fmt.Errorf("工作流 definition_json 为空")
	}
	var definition rpaDesignerWorkflowDefinition
	if err := json.Unmarshal([]byte(raw), &definition); err != nil {
		return rpaDesignerWorkflowDefinition{}, fmt.Errorf("工作流 definition_json 解析失败: %w", err)
	}
	if definition.Variables == nil {
		definition.Variables = map[string]string{}
	}
	if definition.Settings == nil {
		definition.Settings = map[string]string{}
	}
	for index := range definition.Nodes {
		definition.Nodes[index].ID = strings.TrimSpace(definition.Nodes[index].ID)
		definition.Nodes[index].Type = strings.TrimSpace(definition.Nodes[index].Type)
		definition.Nodes[index].Label = strings.TrimSpace(definition.Nodes[index].Label)
		if definition.Nodes[index].Config == nil {
			definition.Nodes[index].Config = map[string]any{}
		}
	}
	return definition, nil
}

func rpaDesignerStartNode(definition rpaDesignerWorkflowDefinition, nodesByID map[string]rpaDesignerWorkflowNode) rpaDesignerWorkflowNode {
	for _, node := range definition.Nodes {
		if node.Type == "trigger" && strings.TrimSpace(node.ID) != "" {
			return node
		}
	}
	incoming := map[string]bool{}
	for _, edge := range definition.Edges {
		if strings.TrimSpace(edge.Target) != "" {
			incoming[edge.Target] = true
		}
	}
	for _, node := range definition.Nodes {
		if strings.TrimSpace(node.ID) != "" && !incoming[node.ID] {
			return node
		}
	}
	for _, node := range definition.Nodes {
		if _, ok := nodesByID[node.ID]; ok {
			return node
		}
	}
	return rpaDesignerWorkflowNode{}
}

func rpaDesignerResolveStartNode(definition rpaDesignerWorkflowDefinition, nodesByID map[string]rpaDesignerWorkflowNode, startNodeID string) (rpaDesignerWorkflowNode, error) {
	startNodeID = strings.TrimSpace(startNodeID)
	if startNodeID != "" {
		node, ok := nodesByID[startNodeID]
		if !ok {
			return rpaDesignerWorkflowNode{}, fmt.Errorf("指定的起始节点不存在: %s", startNodeID)
		}
		return node, nil
	}
	return rpaDesignerStartNode(definition, nodesByID), nil
}

func normalizeRpaDesignerRunMode(value string) string {
	switch strings.TrimSpace(value) {
	case "single-node":
		return "single-node"
	case "from-node":
		return "from-node"
	default:
		return "workflow"
	}
}

func rpaDesignerNodeHasBreakpoint(node rpaDesignerWorkflowNode) bool {
	return rpaDesignerConfigBool(node.Config, "debugBreakpoint", false)
}

func (a *App) rpaDesignerPausedStep(session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext, index int, reason string) RpaDesignerStepLog {
	startedAt := time.Now()
	pageURL := ""
	if session != nil && strings.TrimSpace(session.Target.WebSocketURL) != "" {
		if value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, `location.href`, false); err == nil {
			pageURL = stringFromAny(value)
		}
	}
	endedAt := time.Now()
	return RpaDesignerStepLog{
		StepID:     fmt.Sprintf("step-%03d-%s", index+1, node.ID),
		NodeID:     node.ID,
		NodeType:   node.Type,
		NodeLabel:  rpaDesignerNodeLabel(node),
		Status:     "paused",
		StartedAt:  startedAt.Format(time.RFC3339Nano),
		EndedAt:    endedAt.Format(time.RFC3339Nano),
		DurationMs: endedAt.Sub(startedAt).Milliseconds(),
		Input: map[string]interface{}{
			"config":    node.Config,
			"variables": runCtx.Variables,
		},
		Output: map[string]interface{}{
			"ok":     true,
			"reason": reason,
		},
		PageURL: pageURL,
	}
}

func (a *App) runRpaDesignerNode(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext, index int) RpaDesignerStepLog {
	startedAt := time.Now()
	status := "success"
	output := map[string]interface{}{}
	var stepErr error

	if rpaDesignerConfigBool(node.Config, "disableBlock", false) {
		status = "skipped"
		output["reason"] = "节点已禁用"
	} else {
		output, stepErr = a.executeRpaDesignerNode(ctx, session, node, runCtx)
		if stepErr != nil {
			status = "failed"
		}
	}
	pageURL := ""
	if session != nil && strings.TrimSpace(session.Target.WebSocketURL) != "" {
		if value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, `location.href`, false); err == nil {
			pageURL = stringFromAny(value)
		}
	}
	endedAt := time.Now()
	step := RpaDesignerStepLog{
		StepID:     fmt.Sprintf("step-%03d-%s", index+1, node.ID),
		NodeID:     node.ID,
		NodeType:   node.Type,
		NodeLabel:  rpaDesignerNodeLabel(node),
		Status:     status,
		StartedAt:  startedAt.Format(time.RFC3339Nano),
		EndedAt:    endedAt.Format(time.RFC3339Nano),
		DurationMs: endedAt.Sub(startedAt).Milliseconds(),
		Input: map[string]interface{}{
			"config":    node.Config,
			"variables": runCtx.Variables,
		},
		Output:  output,
		PageURL: pageURL,
	}
	if stepErr != nil {
		step.Error = stepErr.Error()
	}
	return step
}

func (a *App) executeRpaDesignerNode(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if session == nil {
		return nil, fmt.Errorf("Designer session 未初始化")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch strings.TrimSpace(node.Type) {
	case "trigger":
		return map[string]interface{}{"ok": true, "message": "手动试运行触发"}, nil
	case "note":
		return map[string]interface{}{"ok": true, "message": "注释节点不执行页面操作"}, nil
	case "delay":
		return rpaDesignerRunDelay(ctx, node.Config)
	case "active-tab":
		return a.rpaDesignerRunActiveTab(session)
	case "new-tab":
		return a.rpaDesignerRunNewTab(ctx, session, node.Config)
	case "reload-tab":
		return a.rpaDesignerRunReloadTab(ctx, session)
	case "go-back":
		return a.rpaDesignerRunHistoryStep(ctx, session, -1)
	case "forward-page":
		return a.rpaDesignerRunHistoryStep(ctx, session, 1)
	case "tab-url":
		return rpaDesignerRunTabURL(session, node.Config)
	case "event-click", "link":
		return a.rpaDesignerRunClick(ctx, session, node.Config)
	case "forms":
		return a.rpaDesignerRunForms(ctx, session, node.Config)
	case "get-text":
		return a.rpaDesignerRunGetText(ctx, session, node.Config)
	case "element-exists":
		return a.rpaDesignerRunElementExists(ctx, session, node.Config)
	case "element-scroll":
		return a.rpaDesignerRunElementScroll(ctx, session, node.Config)
	case "webhook":
		return rpaDesignerRunHTTP(ctx, node.Config)
	case "take-screenshot":
		return rpaDesignerRunScreenshot(session, node.Config)
	case "conditions":
		return a.rpaDesignerRunConditions(ctx, session, node.Config, runCtx)
	case "workflow-state":
		return map[string]interface{}{"ok": true, "state": rpaDesignerConfigString(node.Config, "type", rpaDesignerConfigString(node.Config, "action", "stop-current"))}, nil
	default:
		return nil, fmt.Errorf("Designer Runner 暂未实现节点类型: %s", node.Type)
	}
}

func rpaDesignerRunDelay(ctx context.Context, config map[string]any) (map[string]interface{}, error) {
	ms := rpaDesignerConfigInt(config, "time", 500)
	if ms <= 0 {
		ms = 500
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return map[string]interface{}{"ok": true, "delayMs": ms}, nil
	}
}

func (a *App) rpaDesignerRunActiveTab(session *rpaDesignerTargetSession) (map[string]interface{}, error) {
	next, err := a.ensureRpaDesignerInjectableTarget(*session)
	if err != nil {
		return nil, err
	}
	*session = next
	if err := activateWindowSyncTarget(session.DebugPort, session.Target); err != nil {
		return nil, err
	}
	return map[string]interface{}{"ok": true, "targetId": session.Target.Id, "url": session.Target.Url}, nil
}

func (a *App) rpaDesignerRunNewTab(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	rawURL := rpaDesignerConfigString(config, "url", "about:blank")
	targetURL := normalizeRpaDesignerURL(rawURL)
	if targetURL == "about:blank" && strings.TrimSpace(rawURL) == "" {
		targetURL = "about:blank"
	}
	target, err := createWindowSyncTarget(session.DebugPort, targetURL)
	if err != nil {
		return nil, err
	}
	if rpaDesignerConfigBool(config, "active", true) {
		if err := activateWindowSyncTarget(session.DebugPort, target); err != nil {
			return nil, err
		}
	}
	session.Target = target
	session.TargetURL = targetURL
	storeRpaDesignerSession(*session)
	if rpaDesignerConfigBool(config, "waitTabLoaded", false) {
		_ = rpaDesignerWaitForPageReady(ctx, session.Target.WebSocketURL, 15000)
	}
	return map[string]interface{}{"ok": true, "targetId": target.Id, "url": target.Url}, nil
}

func (a *App) rpaDesignerRunReloadTab(ctx context.Context, session *rpaDesignerTargetSession) (map[string]interface{}, error) {
	if _, err := cdpCallWebSocket(session.Target.WebSocketURL, "Page.reload", map[string]any{"ignoreCache": false}); err != nil {
		return nil, err
	}
	_ = rpaDesignerWaitForPageReady(ctx, session.Target.WebSocketURL, 15000)
	return map[string]interface{}{"ok": true, "url": session.Target.Url}, nil
}

func (a *App) rpaDesignerRunHistoryStep(ctx context.Context, session *rpaDesignerTargetSession, delta int) (map[string]interface{}, error) {
	result, err := cdpCallWebSocket(session.Target.WebSocketURL, "Page.getNavigationHistory", nil)
	if err != nil {
		return nil, err
	}
	currentIndex := intFromAny(result["currentIndex"])
	entries, _ := result["entries"].([]any)
	nextIndex := currentIndex + delta
	if nextIndex < 0 || nextIndex >= len(entries) {
		return nil, fmt.Errorf("没有可用的浏览历史")
	}
	entry, _ := entries[nextIndex].(map[string]any)
	entryID := intFromAny(entry["id"])
	if entryID == 0 {
		return nil, fmt.Errorf("浏览历史 entry id 无效")
	}
	if _, err := cdpCallWebSocket(session.Target.WebSocketURL, "Page.navigateToHistoryEntry", map[string]any{"entryId": entryID}); err != nil {
		return nil, err
	}
	_ = rpaDesignerWaitForPageReady(ctx, session.Target.WebSocketURL, 15000)
	return map[string]interface{}{"ok": true, "entryId": entryID, "url": stringFromAny(entry["url"])}, nil
}

func rpaDesignerRunTabURL(session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, `(() => ({ url: location.href, title: document.title || "" }))()`, false)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		output["variable:"+variableName] = output["url"]
	}
	return output, nil
}

func (a *App) rpaDesignerRunClick(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.Target.WebSocketURL, config); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerClickExpression(config), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "点击元素失败"))
	}
	return output, nil
}

func (a *App) rpaDesignerRunForms(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.Target.WebSocketURL, config); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerFormsExpression(config), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "表单操作失败"))
	}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" && output["value"] != nil {
		output["variable:"+variableName] = output["value"]
	}
	delayMS := rpaDesignerConfigInt(config, "delay", 0)
	if delayMS > 0 {
		timer := time.NewTimer(time.Duration(delayMS) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	return output, nil
}

func (a *App) rpaDesignerRunGetText(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.Target.WebSocketURL, config); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerGetTextExpression(config), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "获取文本失败"))
	}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		output["variable:"+variableName] = output["text"]
	}
	return output, nil
}

func (a *App) rpaDesignerRunElementExists(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	tryCount := rpaDesignerConfigInt(config, "tryCount", 1)
	if tryCount <= 0 {
		tryCount = 1
	}
	timeoutMS := rpaDesignerConfigInt(config, "timeout", 500)
	if timeoutMS < 100 {
		timeoutMS = 100
	}
	var exists bool
	var lastErr error
	for attempt := 0; attempt < tryCount; attempt++ {
		exists, lastErr = rpaDesignerSelectorExists(ctx, session.Target.WebSocketURL, config, timeoutMS)
		if exists || lastErr == nil {
			break
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	output := map[string]interface{}{"ok": true, "exists": exists, "conditionMet": exists}
	if !exists && rpaDesignerConfigBool(config, "throwError", false) {
		return output, fmt.Errorf("元素不存在: %s", rpaDesignerConfigString(config, "selector", ""))
	}
	return output, nil
}

func (a *App) rpaDesignerRunElementScroll(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.Target.WebSocketURL, config); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerScrollExpression(config), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "滚动元素失败"))
	}
	return output, nil
}

func rpaDesignerRunHTTP(ctx context.Context, config map[string]any) (map[string]interface{}, error) {
	targetURL := strings.TrimSpace(rpaDesignerConfigString(config, "url", ""))
	if targetURL == "" {
		return nil, fmt.Errorf("HTTP 请求 URL 不能为空")
	}
	method := strings.ToUpper(strings.TrimSpace(rpaDesignerConfigString(config, "method", "GET")))
	if method == "" {
		method = "GET"
	}
	timeoutMS := rpaDesignerConfigInt(config, "timeout", 10000)
	if timeoutMS <= 0 {
		timeoutMS = 10000
	}
	bodyText := rpaDesignerConfigString(config, "body", "")
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bytes.NewBufferString(bodyText))
	if err != nil {
		return nil, err
	}
	for key, value := range rpaDesignerHeadersFromConfig(config["headers"]) {
		req.Header.Set(key, value)
	}
	if req.Header.Get("Content-Type") == "" && bodyText != "" {
		contentType := strings.TrimSpace(rpaDesignerConfigString(config, "contentType", "json"))
		if contentType == "json" {
			req.Header.Set("Content-Type", "application/json")
		} else if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
	}
	client := &http.Client{Timeout: time.Duration(timeoutMS) * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	output := map[string]interface{}{
		"ok":         resp.StatusCode >= 200 && resp.StatusCode < 400,
		"statusCode": resp.StatusCode,
		"status":     resp.Status,
		"body":       string(body),
	}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		output["variable:"+variableName] = string(body)
	}
	if resp.StatusCode >= 400 {
		return output, fmt.Errorf("HTTP 请求失败: %s", resp.Status)
	}
	return output, nil
}

func rpaDesignerRunScreenshot(session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	format := strings.ToLower(strings.TrimSpace(rpaDesignerConfigString(config, "ext", "png")))
	if format == "jpg" {
		format = "jpeg"
	}
	if format != "jpeg" {
		format = "png"
	}
	params := map[string]any{"format": format}
	if format == "jpeg" {
		params["quality"] = rpaDesignerConfigInt(config, "quality", 100)
	}
	result, err := cdpCallWebSocket(session.Target.WebSocketURL, "Page.captureScreenshot", params)
	if err != nil {
		return nil, err
	}
	data := stringFromAny(result["data"])
	output := map[string]interface{}{
		"ok":          true,
		"format":      format,
		"base64Bytes": len(data),
		"preview":     rpaDesignerTruncate(data, 120),
	}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		output["variable:"+variableName] = data
	}
	return output, nil
}

func (a *App) rpaDesignerRunConditions(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	expression := strings.TrimSpace(rpaDesignerConfigString(config, "expression", ""))
	if expression == "" {
		conditions := config["conditions"]
		if list, ok := conditions.([]any); ok && len(list) > 0 {
			return map[string]interface{}{
				"ok":           true,
				"conditionMet": true,
				"warning":      "条件构建器 JSON 暂未完整解释，Phase 5 MVP 默认通过",
			}, nil
		}
		return map[string]interface{}{"ok": true, "conditionMet": true}, nil
	}
	ok, err := a.rpaDesignerEvaluateExpression(ctx, session, expression, runCtx)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{"ok": true, "conditionMet": ok, "expression": expression}, nil
}

func rpaDesignerFallbackEdge(edges []rpaDesignerWorkflowEdge) (rpaDesignerWorkflowEdge, bool) {
	for _, edge := range edges {
		if strings.TrimSpace(edge.EdgeType) == "fallback" {
			return edge, true
		}
	}
	return rpaDesignerWorkflowEdge{}, false
}

func (a *App) rpaDesignerNextEdge(ctx context.Context, session rpaDesignerTargetSession, edges []rpaDesignerWorkflowEdge, runCtx *rpaDesignerRunContext) (rpaDesignerWorkflowEdge, bool) {
	if len(edges) == 0 {
		return rpaDesignerWorkflowEdge{}, false
	}
	branchValue := rpaDesignerBranchValue(runCtx.LastOutput)
	for _, edge := range edges {
		edgeType := strings.TrimSpace(edge.EdgeType)
		if (edgeType == "condition-true" && branchValue) || (edgeType == "condition-false" && !branchValue) {
			return edge, true
		}
	}
	for _, edge := range edges {
		if strings.TrimSpace(edge.Condition) == "" {
			continue
		}
		ok, err := a.rpaDesignerEvaluateExpression(ctx, &session, edge.Condition, runCtx)
		if err == nil && ok {
			return edge, true
		}
	}
	for _, edge := range edges {
		switch strings.TrimSpace(edge.EdgeType) {
		case "", "normal", "success":
			return edge, true
		}
	}
	return edges[0], true
}

func (a *App) rpaDesignerEvaluateExpression(ctx context.Context, session *rpaDesignerTargetSession, expression string, runCtx *rpaDesignerRunContext) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	expression = rpaDesignerReplacePlaceholders(expression, runCtx)
	payload := map[string]any{
		"expression": expression,
		"variables":  runCtx.Variables,
		"last":       runCtx.LastOutput,
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, fmt.Sprintf(`(() => {
  const payload = %s;
  const variables = payload.variables || {};
  const last = payload.last || {};
  const ctx = Object.assign({}, variables, last, { variables, last });
  try {
    return { ok: true, value: Boolean(Function("ctx", "variables", "last", "with(ctx){ return (" + payload.expression + "); }")(ctx, variables, last)) };
  } catch (error) {
    return { ok: false, error: String(error && error.message ? error.message : error) };
  }
})()`, rpaDesignerJSONLiteral(payload)), true)
	if err != nil {
		return false, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return false, fmt.Errorf("%s", rpaDesignerOutputError(output, "条件表达式执行失败"))
	}
	return boolFromAny(output["value"]), nil
}

func rpaDesignerReplacePlaceholders(expression string, runCtx *rpaDesignerRunContext) string {
	if strings.TrimSpace(expression) == "" || runCtx == nil {
		return expression
	}
	pattern := regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.:-]+)\s*\}\}`)
	return pattern.ReplaceAllStringFunc(expression, func(match string) string {
		parts := pattern.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		value, ok := rpaDesignerLookupRunValue(parts[1], runCtx)
		if !ok {
			return "undefined"
		}
		return rpaDesignerJSONLiteral(value)
	})
}

func rpaDesignerLookupRunValue(path string, runCtx *rpaDesignerRunContext) (any, bool) {
	path = strings.TrimSpace(path)
	if path == "" || runCtx == nil {
		return nil, false
	}
	if value, ok := runCtx.LastOutput[path]; ok {
		return value, true
	}
	if value, ok := runCtx.Variables[path]; ok {
		return value, true
	}
	var current any
	if strings.HasPrefix(path, "last.") {
		current = runCtx.LastOutput
		path = strings.TrimPrefix(path, "last.")
	} else if strings.HasPrefix(path, "variables.") {
		current = runCtx.Variables
		path = strings.TrimPrefix(path, "variables.")
	} else {
		current = runCtx.LastOutput
	}
	for _, part := range strings.Split(path, ".") {
		raw, ok := current.(map[string]interface{})
		if !ok {
			if alt, ok := current.(map[string]any); ok {
				raw = alt
			} else {
				return nil, false
			}
		}
		current, ok = raw[part]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func rpaDesignerBranchValue(output map[string]interface{}) bool {
	if output == nil {
		return false
	}
	for _, key := range []string{"conditionMet", "exists", "ok", "value"} {
		if value, ok := output[key]; ok {
			return boolFromAny(value)
		}
	}
	return false
}

func rpaDesignerWaitSelectorIfNeeded(ctx context.Context, wsURL string, config map[string]any) error {
	if !rpaDesignerConfigBool(config, "waitForSelector", false) {
		selector := strings.TrimSpace(rpaDesignerConfigString(config, "selector", ""))
		if selector == "" {
			return nil
		}
		return nil
	}
	timeoutMS := rpaDesignerConfigInt(config, "waitSelectorTimeout", 5000)
	if timeoutMS <= 0 {
		timeoutMS = 5000
	}
	exists, err := rpaDesignerSelectorExists(ctx, wsURL, config, timeoutMS)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("等待元素超时: %s", rpaDesignerConfigString(config, "selector", ""))
	}
	return nil
}

func rpaDesignerSelectorExists(ctx context.Context, wsURL string, config map[string]any, timeoutMS int) (bool, error) {
	selector := strings.TrimSpace(rpaDesignerConfigString(config, "selector", ""))
	if selector == "" {
		return false, nil
	}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		value, err := rpaDesignerEvaluateValue(wsURL, rpaDesignerSelectorExistsExpression(config), false)
		if err == nil && boolFromAny(value) {
			return true, nil
		}
		if time.Now().After(deadline) {
			if err != nil {
				return false, err
			}
			return false, nil
		}
		time.Sleep(120 * time.Millisecond)
	}
}

func rpaDesignerWaitForPageReady(ctx context.Context, wsURL string, timeoutMS int) error {
	if timeoutMS <= 0 {
		timeoutMS = 15000
	}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		value, err := rpaDesignerEvaluateValue(wsURL, `document.readyState === "complete" || document.readyState === "interactive"`, false)
		if err == nil && boolFromAny(value) {
			return nil
		}
		if time.Now().After(deadline) {
			if err != nil {
				return err
			}
			return fmt.Errorf("等待页面加载超时")
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func rpaDesignerEvaluateValue(wsURL string, expression string, awaitPromise bool) (any, error) {
	result, err := cdpCallWebSocket(wsURL, "Runtime.evaluate", map[string]any{
		"expression":    expression,
		"awaitPromise":  awaitPromise,
		"returnByValue": true,
	})
	if err != nil {
		return nil, err
	}
	if details, ok := result["exceptionDetails"]; ok {
		return nil, fmt.Errorf("页面脚本执行异常：%s", rpaDesignerExceptionDetailsText(details))
	}
	return runtimeEvaluateValue(result), nil
}

func rpaDesignerSelectorExistsExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  return !!findOne(cfg);
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerClickExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const el = findOne(cfg);
  if (!el) return { ok: false, error: "未找到元素", selector: cfg.selector || "" };
  try { el.scrollIntoView({ block: "center", inline: "center", behavior: "instant" }); } catch (_) {}
  if (cfg.openInNewTab && el.href) {
    window.open(el.href, "_blank");
  } else {
    el.click();
  }
  return { ok: true, selector: cfg.selector || "", tagName: tagName(el), text: textOf(el), href: el.href || "" };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerFormsExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const el = findOne(cfg);
  if (!el) return { ok: false, error: "未找到表单元素", selector: cfg.selector || "" };
  const tag = tagName(el);
  const type = String(cfg.type || "text-field");
  const wantsValue = Boolean(cfg.getValue);
  if (wantsValue) {
    const value = tag === "input" && /checkbox|radio/i.test(el.type || "") ? Boolean(el.checked) : ("value" in el ? el.value : textOf(el));
    return { ok: true, selector: cfg.selector || "", tagName: tag, value };
  }
  try { el.focus(); } catch (_) {}
  if (type === "checkbox" || type === "radio" || /checkbox|radio/i.test(el.type || "")) {
    el.checked = cfg.selected !== false && cfg.selected !== "false";
  } else if (tag === "select" || type === "select") {
    const desired = String(cfg.value || "");
    const by = String(cfg.selectOptionBy || "value");
    const options = Array.from(el.options || []);
    let option = null;
    if (by === "text") option = options.find(item => String(item.text || "").trim() === desired);
    else if (by === "first") option = options[0];
    else if (by === "last") option = options[options.length - 1];
    else if (by === "position") option = options[Math.max(0, Number(cfg.optionPosition || 1) - 1)];
    else option = options.find(item => String(item.value) === desired);
    if (option) el.value = option.value;
  } else if (el.isContentEditable) {
    el.textContent = String(cfg.value || "");
  } else if ("value" in el) {
    const value = String(cfg.value || "");
    el.value = cfg.clearValue === false || cfg.clearValue === "false" ? String(el.value || "") + value : value;
  } else {
    return { ok: false, error: "目标元素不可输入", selector: cfg.selector || "", tagName: tag };
  }
  dispatchInputEvents(el);
  return { ok: true, selector: cfg.selector || "", tagName: tag, value: "value" in el ? el.value : textOf(el) };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerGetTextExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const multiple = Boolean(cfg.multiple);
  const includeTags = Boolean(cfg.includeTags);
  const elements = multiple ? findAll(cfg) : [findOne(cfg)].filter(Boolean);
  if (elements.length === 0) return { ok: false, error: "未找到元素", selector: cfg.selector || "" };
  const texts = elements.map(el => includeTags ? el.outerHTML : textOf(el, Boolean(cfg.useTextContent)));
  const text = texts.join("\n");
  return { ok: true, selector: cfg.selector || "", count: elements.length, text, texts };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerScrollExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const selector = String(cfg.selector || "");
  const el = selector ? findOne(cfg) : document.scrollingElement || document.documentElement;
  if (!el) return { ok: false, error: "未找到滚动目标", selector };
  if (cfg.scrollIntoView) {
    el.scrollIntoView({ block: "center", inline: "nearest", behavior: cfg.smooth ? "smooth" : "auto" });
  } else if (el === document.scrollingElement || el === document.documentElement || el === document.body) {
    window.scrollBy({ left: Number(cfg.scrollX || 0), top: Number(cfg.scrollY || 0), behavior: cfg.smooth ? "smooth" : "auto" });
  } else {
    el.scrollBy({ left: Number(cfg.scrollX || 0), top: Number(cfg.scrollY || 0), behavior: cfg.smooth ? "smooth" : "auto" });
  }
  return { ok: true, selector, scrollX: Number(cfg.scrollX || 0), scrollY: Number(cfg.scrollY || 0) };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerDOMHelpersScript() string {
	return `
  function tagName(el) {
    return String((el && el.tagName) || "").toLowerCase();
  }
  function textOf(el, useTextContent) {
    if (!el) return "";
    return String((useTextContent ? el.textContent : (el.innerText || el.textContent)) || "").replace(/\s+/g, " ").trim();
  }
  function findOne(cfg) {
    const selector = String((cfg && cfg.selector) || "");
    if (!selector) return null;
    const findBy = String((cfg && cfg.findBy) || "cssSelector");
    try {
      if (findBy === "xpath" || selector.startsWith("/") || selector.startsWith("(")) {
        return document.evaluate(selector, document, null, XPathResult.FIRST_ORDERED_NODE_TYPE, null).singleNodeValue;
      }
      return document.querySelector(selector);
    } catch (error) {
      return null;
    }
  }
  function findAll(cfg) {
    const selector = String((cfg && cfg.selector) || "");
    if (!selector) return [];
    const findBy = String((cfg && cfg.findBy) || "cssSelector");
    try {
      if (findBy === "xpath" || selector.startsWith("/") || selector.startsWith("(")) {
        const snapshot = document.evaluate(selector, document, null, XPathResult.ORDERED_NODE_SNAPSHOT_TYPE, null);
        const out = [];
        for (let index = 0; index < snapshot.snapshotLength; index += 1) out.push(snapshot.snapshotItem(index));
        return out.filter(Boolean);
      }
      return Array.from(document.querySelectorAll(selector));
    } catch (error) {
      return [];
    }
  }
  function dispatchInputEvents(el) {
    el.dispatchEvent(new Event("input", { bubbles: true }));
    el.dispatchEvent(new Event("change", { bubbles: true }));
    el.dispatchEvent(new Event("blur", { bubbles: true }));
  }
`
}

func rpaDesignerNodeLabel(node rpaDesignerWorkflowNode) string {
	if strings.TrimSpace(node.Label) != "" {
		return strings.TrimSpace(node.Label)
	}
	if strings.TrimSpace(node.Type) != "" {
		return strings.TrimSpace(node.Type)
	}
	return strings.TrimSpace(node.ID)
}

func rpaDesignerConfigString(config map[string]any, key string, fallback string) string {
	if config == nil {
		return fallback
	}
	value, ok := config[key]
	if !ok || value == nil {
		return fallback
	}
	switch typed := value.(type) {
	case string:
		if strings.TrimSpace(typed) == "" {
			return fallback
		}
		return typed
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	default:
		return fmt.Sprint(typed)
	}
}

func rpaDesignerConfigInt(config map[string]any, key string, fallback int) int {
	if config == nil {
		return fallback
	}
	value, ok := config[key]
	if !ok || value == nil {
		return fallback
	}
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return fallback
		}
		number, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return fallback
		}
		return int(number)
	default:
		return fallback
	}
}

func rpaDesignerConfigBool(config map[string]any, key string, fallback bool) bool {
	if config == nil {
		return fallback
	}
	value, ok := config[key]
	if !ok || value == nil {
		return fallback
	}
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "true", "1", "yes", "y", "on":
			return true
		case "false", "0", "no", "n", "off":
			return false
		default:
			return fallback
		}
	case float64:
		return typed != 0
	case int:
		return typed != 0
	default:
		return fallback
	}
}

func rpaDesignerMapFromAny(value any) map[string]interface{} {
	if value == nil {
		return map[string]interface{}{"ok": true}
	}
	if raw, ok := value.(map[string]interface{}); ok {
		return raw
	}
	return map[string]interface{}{"ok": true, "value": value}
}

func rpaDesignerOutputOK(output map[string]interface{}) bool {
	if output == nil {
		return true
	}
	if value, ok := output["ok"]; ok {
		return boolFromAny(value)
	}
	return true
}

func rpaDesignerOutputError(output map[string]interface{}, fallback string) string {
	if output == nil {
		return fallback
	}
	if text := strings.TrimSpace(stringFromAny(output["error"])); text != "" {
		return text
	}
	if text := strings.TrimSpace(stringFromAny(output["message"])); text != "" {
		return text
	}
	return fallback
}

func rpaDesignerHeadersFromConfig(value any) map[string]string {
	headers := map[string]string{}
	items, ok := value.([]any)
	if !ok {
		return headers
	}
	for _, item := range items {
		raw, ok := item.(map[string]any)
		if !ok {
			continue
		}
		key := strings.TrimSpace(firstNonEmptyString(raw["name"], raw["key"], raw["header"]))
		val := firstNonEmptyString(raw["value"], raw["val"])
		if key != "" {
			headers[key] = val
		}
	}
	return headers
}

func firstNonEmptyString(values ...any) string {
	for _, value := range values {
		text := strings.TrimSpace(stringFromAny(value))
		if text != "" {
			return text
		}
	}
	return ""
}

func rpaDesignerJSONLiteral(value any) string {
	data, err := json.Marshal(value)
	if err != nil || len(data) == 0 {
		return "null"
	}
	return string(data)
}

func rpaDesignerTruncate(value string, max int) string {
	if max <= 0 || len(value) <= max {
		return value
	}
	return value[:max]
}

func intFromAny(value any) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case string:
		number, _ := strconv.Atoi(strings.TrimSpace(typed))
		return number
	default:
		return 0
	}
}

func (a *App) rpaDesignerSessionForProfile(profileID string) (rpaDesignerTargetSession, error) {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return rpaDesignerTargetSession{}, fmt.Errorf("缺少实例 ID")
	}
	rpaDesignerSessions.mu.Lock()
	session, ok := rpaDesignerSessions.sessions[profileID]
	rpaDesignerSessions.mu.Unlock()
	if ok && session.DebugPort > 0 && strings.TrimSpace(session.Target.WebSocketURL) != "" {
		if canConnectDebugPort(session.DebugPort, 250*time.Millisecond) {
			return session, nil
		}
		rpaDesignerSessions.mu.Lock()
		delete(rpaDesignerSessions.sessions, profileID)
		rpaDesignerSessions.mu.Unlock()
	}

	debugPort, err := a.getDebugPort(profileID)
	if err != nil {
		return rpaDesignerTargetSession{}, err
	}
	target, err := activeWindowSyncTargetForPort(debugPort)
	if err != nil {
		return rpaDesignerTargetSession{}, err
	}
	session = rpaDesignerTargetSession{
		ProfileID: profileID,
		DebugPort: debugPort,
		Target:    target,
		TargetURL: target.Url,
	}
	storeRpaDesignerSession(session)
	return session, nil
}

func storeRpaDesignerSession(session rpaDesignerTargetSession) {
	rpaDesignerSessions.mu.Lock()
	defer rpaDesignerSessions.mu.Unlock()
	rpaDesignerSessions.sessions[session.ProfileID] = session
}

func rpaDesignerSessionInfo(session rpaDesignerTargetSession) *RpaDesignerSessionInfo {
	return &RpaDesignerSessionInfo{
		ProfileID:      session.ProfileID,
		ProfileName:    session.ProfileName,
		DebugPort:      session.DebugPort,
		TargetID:       session.Target.Id,
		TargetURL:      session.Target.Url,
		Title:          session.Target.Title,
		Connected:      session.DebugPort > 0 && strings.TrimSpace(session.Target.WebSocketURL) != "",
		SelectorActive: session.SelectorActive,
	}
}

func rpaDesignerReusableTargetForRunningProfile(debugPort int, targetURL string) (windowSyncTarget, error) {
	if debugPort <= 0 {
		return windowSyncTarget{}, fmt.Errorf("CDP debug port 无效")
	}
	targets, err := pageWebSocketTargets(debugPort)
	if err != nil {
		return windowSyncTarget{}, err
	}
	if rpaDesignerURLInjectable(targetURL) && targetURL != "about:blank" {
		if target := findWindowSyncTargetByURL(targets, targetURL); strings.TrimSpace(target.Id) != "" {
			if err := activateWindowSyncTarget(debugPort, target); err != nil {
				return windowSyncTarget{}, err
			}
			return target, nil
		}
	}
	if active, err := activeWindowSyncTargetForPort(debugPort); err == nil && rpaDesignerTargetInjectable(active) {
		return active, nil
	}
	for _, target := range targets {
		if rpaDesignerTargetInjectable(target) {
			if err := activateWindowSyncTarget(debugPort, target); err != nil {
				return windowSyncTarget{}, err
			}
			return target, nil
		}
	}
	return windowSyncTarget{}, fmt.Errorf("运行中的实例没有可注入页面，请先在实例中打开一个普通网页")
}

func rpaDesignerTargetForURL(debugPort int, targetURL string) (windowSyncTarget, error) {
	var lastErr error
	for attempt := 0; attempt < 6; attempt++ {
		targets, err := pageWebSocketTargets(debugPort)
		if err != nil {
			lastErr = err
		} else {
			if target := findWindowSyncTargetByURL(targets, targetURL); strings.TrimSpace(target.Id) != "" {
				if err := activateWindowSyncTarget(debugPort, target); err != nil {
					return windowSyncTarget{}, err
				}
				return target, nil
			}
		}
		invalidatePageWebSocketTargets(debugPort)
		time.Sleep(150 * time.Millisecond)
	}

	target, err := createWindowSyncTarget(debugPort, targetURL)
	if err != nil {
		if lastErr != nil {
			return windowSyncTarget{}, lastErr
		}
		return windowSyncTarget{}, err
	}
	if err := activateWindowSyncTarget(debugPort, target); err != nil {
		return windowSyncTarget{}, err
	}
	return target, nil
}

func (a *App) ensureRpaDesignerInjectableTarget(session rpaDesignerTargetSession) (rpaDesignerTargetSession, error) {
	if session.DebugPort <= 0 {
		return session, fmt.Errorf("CDP debug port 无效")
	}
	if rpaDesignerTargetInjectable(session.Target) && strings.TrimSpace(session.Target.WebSocketURL) != "" {
		storeRpaDesignerSession(session)
		return session, nil
	}

	targetURL := strings.TrimSpace(session.TargetURL)
	if targetURL == "" || !rpaDesignerURLInjectable(targetURL) {
		targetURL = "about:blank"
	}
	target, err := rpaDesignerTargetForURL(session.DebugPort, targetURL)
	if err != nil {
		return session, err
	}
	if !rpaDesignerTargetInjectable(target) {
		target, err = createWindowSyncTarget(session.DebugPort, "about:blank")
		if err != nil {
			return session, err
		}
		if err := activateWindowSyncTarget(session.DebugPort, target); err != nil {
			return session, err
		}
	}
	session.Target = target
	session.TargetURL = targetURL
	storeRpaDesignerSession(session)
	return session, nil
}

func cdpEvaluateRpaDesignerScript(wsURL string, expression string) (map[string]any, error) {
	result, err := cdpCallWebSocket(wsURL, "Runtime.evaluate", map[string]any{
		"expression":    expression,
		"awaitPromise":  false,
		"returnByValue": true,
	})
	if err != nil {
		return nil, err
	}
	if details, ok := result["exceptionDetails"]; ok {
		return nil, fmt.Errorf("页面脚本执行异常：%s", rpaDesignerExceptionDetailsText(details))
	}
	return result, nil
}

func rpaDesignerExceptionDetailsText(details any) string {
	raw, ok := details.(map[string]any)
	if !ok {
		data, _ := json.Marshal(details)
		return string(data)
	}
	if exception, ok := raw["exception"].(map[string]any); ok {
		if description := strings.TrimSpace(stringFromAny(exception["description"])); description != "" {
			return description
		}
		if text := strings.TrimSpace(stringFromAny(exception["value"])); text != "" {
			return text
		}
	}
	if text := strings.TrimSpace(stringFromAny(raw["text"])); text != "" {
		return text
	}
	data, _ := json.Marshal(raw)
	return string(data)
}

func rpaDesignerTargetInjectable(target windowSyncTarget) bool {
	return strings.TrimSpace(target.Id) != "" &&
		strings.TrimSpace(target.WebSocketURL) != "" &&
		rpaDesignerURLInjectable(target.Url)
}

func rpaDesignerURLInjectable(rawURL string) bool {
	value := strings.TrimSpace(strings.ToLower(rawURL))
	if value == "" {
		return false
	}
	blockedPrefixes := []string{
		"chrome://",
		"edge://",
		"brave://",
		"vivaldi://",
		"opera://",
		"devtools://",
		"chrome-extension://",
		"chrome-search://",
	}
	for _, prefix := range blockedPrefixes {
		if strings.HasPrefix(value, prefix) {
			return false
		}
	}
	return true
}

func normalizeRpaDesignerURL(rawURL string) string {
	value := strings.TrimSpace(rawURL)
	if value == "" {
		return "about:blank"
	}
	if strings.Contains(value, "://") || strings.HasPrefix(value, "about:") {
		return value
	}
	return "https://" + value
}

func runtimeEvaluateValue(result map[string]any) any {
	if result == nil {
		return nil
	}
	remote, ok := result["result"].(map[string]any)
	if !ok {
		return nil
	}
	return remote["value"]
}

func rpaElementSelectorResultFromMap(value map[string]any) *RpaElementSelectorResult {
	if value == nil {
		return &RpaElementSelectorResult{Picked: false}
	}
	return &RpaElementSelectorResult{
		Picked:             boolFromAny(value["picked"]),
		TagName:            stringFromAny(value["tagName"]),
		Text:               stringFromAny(value["text"]),
		CSSSelector:        stringFromAny(value["cssSelector"]),
		XPath:              stringFromAny(value["xpath"]),
		Attributes:         stringMapFromAny(value["attributes"]),
		FrameURL:           stringFromAny(value["frameUrl"]),
		PageURL:            stringFromAny(value["pageUrl"]),
		PageTitle:          stringFromAny(value["pageTitle"]),
		BoundingRect:       anyMapFromAny(value["boundingRect"]),
		SelectorCandidates: anyMapSliceFromAny(value["selectorCandidates"]),
	}
}

func stringFromAny(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}

func boolFromAny(value any) bool {
	if result, ok := value.(bool); ok {
		return result
	}
	return false
}

func stringMapFromAny(value any) map[string]string {
	out := make(map[string]string)
	raw, ok := value.(map[string]any)
	if !ok {
		return out
	}
	for key, val := range raw {
		if text, ok := val.(string); ok {
			out[key] = text
		}
	}
	return out
}

func anyMapFromAny(value any) map[string]any {
	raw, ok := value.(map[string]any)
	if !ok {
		return map[string]any{}
	}
	return raw
}

func anyMapSliceFromAny(value any) []map[string]any {
	raw, ok := value.([]any)
	if !ok {
		return []map[string]any{}
	}
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if mapped, ok := item.(map[string]any); ok {
			out = append(out, mapped)
		}
	}
	return out
}

func rpaElementSelectorInjectionScript() string {
	return `(() => {
  if (window.__lemonRpaSelectorStop) window.__lemonRpaSelectorStop();
  window.__lemonRpaSelectorResult = { picked: false };

  const style = document.createElement('style');
  style.id = '__lemon-rpa-selector-style';
  style.textContent = [
    '#__lemon-rpa-selector-box {',
    'position: fixed;',
    'z-index: 2147483647;',
    'pointer-events: none;',
    'border: 2px solid #22c55e;',
    'background: rgba(34, 197, 94, 0.12);',
    'box-shadow: 0 0 0 99999px rgba(15, 23, 42, 0.16);',
    'border-radius: 4px;',
    'display: none;',
    '}',
    '#__lemon-rpa-selector-tip {',
    'position: fixed;',
    'z-index: 2147483647;',
    'pointer-events: none;',
    'max-width: 420px;',
    'padding: 6px 8px;',
    'border-radius: 6px;',
    'background: #0f172a;',
    'color: #f8fafc;',
    'font: 12px/1.4 -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;',
    'display: none;',
    '}'
  ].join('\n');
  document.documentElement.appendChild(style);

  const box = document.createElement('div');
  box.id = '__lemon-rpa-selector-box';
  const tip = document.createElement('div');
  tip.id = '__lemon-rpa-selector-tip';
  document.documentElement.appendChild(box);
  document.documentElement.appendChild(tip);

  const cssEscape = window.CSS && CSS.escape ? CSS.escape.bind(CSS) : (value) => String(value).replace(/[^a-zA-Z0-9_-]/g, '\\$&');

  function textOf(el) {
    return (el.innerText || el.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 160);
  }

  function nthOfType(el) {
    let index = 1;
    let node = el;
    while ((node = node.previousElementSibling)) {
      if (node.tagName === el.tagName) index += 1;
    }
    return index;
  }

  function cssSelector(el) {
    if (!el || el.nodeType !== 1) return '';
    if (el.id) return '#' + cssEscape(el.id);
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1 && node !== document.documentElement) {
      let part = node.tagName.toLowerCase();
      const stableAttrs = ['data-testid', 'data-test', 'data-cy', 'name', 'aria-label', 'placeholder', 'type'];
      for (const attr of stableAttrs) {
        const value = node.getAttribute(attr);
        if (value) {
          part += '[' + attr + '="' + String(value).replace(/"/g, '\\"') + '"]';
          break;
        }
      }
      if (node.classList && node.classList.length > 0 && !part.includes('[')) {
        part += '.' + Array.from(node.classList).slice(0, 2).map(cssEscape).join('.');
      }
      const parent = node.parentElement;
      if (parent) {
        const same = Array.from(parent.children).filter(child => child.tagName === node.tagName);
        if (same.length > 1) part += ':nth-of-type(' + nthOfType(node) + ')';
      }
      parts.unshift(part);
      const candidate = parts.join(' > ');
      try {
        if (document.querySelectorAll(candidate).length === 1) return candidate;
      } catch (_) {}
      node = parent;
    }
    return parts.join(' > ');
  }

  function xpath(el) {
    if (!el || el.nodeType !== 1) return '';
    if (el.id) return '//*[@id="' + el.id.replace(/"/g, '\\"') + '"]';
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1) {
      parts.unshift(node.tagName.toLowerCase() + '[' + nthOfType(node) + ']');
      node = node.parentElement;
    }
    return '/' + parts.join('/');
  }

  function attributesOf(el) {
    const out = {};
    if (!el || !el.attributes) return out;
    for (const attr of Array.from(el.attributes)) {
      if (['id', 'class', 'name', 'type', 'href', 'src', 'role', 'aria-label', 'placeholder', 'data-testid', 'data-test', 'data-cy'].includes(attr.name)) {
        out[attr.name] = attr.value;
      }
    }
    return out;
  }

  function uniqueValues(values) {
    const seen = new Set();
    return values.filter(value => {
      const text = String(value || '').trim();
      if (!text || seen.has(text)) return false;
      seen.add(text);
      return true;
    });
  }

  function cssSelectorCandidates(el) {
    if (!el || el.nodeType !== 1) return [];
    const tag = el.tagName.toLowerCase();
    const candidates = [];
    if (el.id) candidates.push('#' + cssEscape(el.id));
    for (const attr of ['data-testid', 'data-test', 'data-cy', 'name', 'aria-label', 'placeholder', 'role']) {
      const value = el.getAttribute(attr);
      if (value) {
        const escaped = String(value).replace(/"/g, '\\"');
        candidates.push(tag + '[' + attr + '="' + escaped + '"]');
        candidates.push('[' + attr + '="' + escaped + '"]');
      }
    }
    if (el.classList && el.classList.length > 0) {
      const classes = Array.from(el.classList).slice(0, 3).map(cssEscape);
      if (classes.length > 0) candidates.push(tag + '.' + classes.join('.'));
    }
    candidates.push(cssSelector(el));
    return uniqueValues(candidates);
  }

  function xpathLiteral(value) {
    const text = String(value || '');
    if (!text.includes('"')) return '"' + text + '"';
    if (!text.includes("'")) return "'" + text + "'";
    return 'concat("' + text.replace(/"/g, '", ' + "'" + '"' + "'" + ', "') + '")';
  }

  function xpathCandidates(el) {
    if (!el || el.nodeType !== 1) return [];
    const candidates = [];
    if (el.id) candidates.push('//*[@id=' + xpathLiteral(el.id) + ']');
    for (const attr of ['data-testid', 'data-test', 'data-cy', 'name', 'aria-label', 'placeholder']) {
      const value = el.getAttribute(attr);
      if (value) candidates.push('//' + el.tagName.toLowerCase() + '[@' + attr + '=' + xpathLiteral(value) + ']');
    }
    candidates.push(xpath(el));
    return uniqueValues(candidates);
  }

  function rectPayload(el, index) {
    const rect = el.getBoundingClientRect();
    return {
      index,
      x: rect.x,
      y: rect.y,
      width: rect.width,
      height: rect.height,
      top: rect.top,
      left: rect.left,
      right: rect.right,
      bottom: rect.bottom,
      centerX: rect.left + rect.width / 2,
      centerY: rect.top + rect.height / 2,
      pageX: rect.left + window.scrollX,
      pageY: rect.top + window.scrollY,
      text: textOf(el)
    };
  }

  function cssMatches(selector) {
    try {
      const elements = Array.from(document.querySelectorAll(selector));
      return {
        count: elements.length,
        rects: elements.slice(0, 8).map((item, index) => rectPayload(item, index + 1))
      };
    } catch (_) {
      return { count: 0, rects: [] };
    }
  }

  function xpathMatches(selector) {
    try {
      const snapshot = document.evaluate(selector, document, null, XPathResult.ORDERED_NODE_SNAPSHOT_TYPE, null);
      const rects = [];
      for (let index = 0; index < Math.min(snapshot.snapshotLength, 8); index += 1) {
        const item = snapshot.snapshotItem(index);
        if (item && item.nodeType === 1) rects.push(rectPayload(item, index + 1));
      }
      return { count: snapshot.snapshotLength, rects };
    } catch (_) {
      return { count: 0, rects: [] };
    }
  }

  function selectorCandidates(el) {
    const candidates = [];
    for (const selector of cssSelectorCandidates(el).slice(0, 6)) {
      const matches = cssMatches(selector);
      candidates.push({
        kind: 'cssSelector',
        label: matches.count === 1 ? 'CSS 唯一匹配' : 'CSS 多匹配',
        selector,
        count: matches.count,
        rects: matches.rects
      });
    }
    for (const selector of xpathCandidates(el).slice(0, 4)) {
      const matches = xpathMatches(selector);
      candidates.push({
        kind: 'xpath',
        label: matches.count === 1 ? 'XPath 唯一匹配' : 'XPath 多匹配',
        selector,
        count: matches.count,
        rects: matches.rects
      });
    }
    return candidates.slice(0, 10);
  }

  function moveOverlay(el) {
    if (!el || el === box || el === tip || el === style) return;
    const rect = el.getBoundingClientRect();
    box.style.display = 'block';
    box.style.left = rect.left + 'px';
    box.style.top = rect.top + 'px';
    box.style.width = Math.max(rect.width, 1) + 'px';
    box.style.height = Math.max(rect.height, 1) + 'px';
    tip.style.display = 'block';
    tip.style.left = Math.min(rect.left, window.innerWidth - 430) + 'px';
    tip.style.top = Math.max(8, rect.top - 34) + 'px';
    tip.textContent = el.tagName.toLowerCase() + (el.id ? '#' + el.id : '') + '  ' + textOf(el);
  }

  function onMouseOver(event) {
    moveOverlay(event.target);
  }

  function onClick(event) {
    const el = event.target;
    if (!el || el === box || el === tip || el === style) return;
    event.preventDefault();
    event.stopPropagation();
    const rect = el.getBoundingClientRect();
    window.__lemonRpaSelectorResult = {
      picked: true,
      tagName: el.tagName.toLowerCase(),
      text: textOf(el),
      cssSelector: cssSelector(el),
      xpath: xpath(el),
      attributes: attributesOf(el),
      frameUrl: window.location.href,
      pageUrl: window.location.href,
      pageTitle: document.title || '',
      boundingRect: {
        x: rect.x,
        y: rect.y,
        width: rect.width,
        height: rect.height,
        top: rect.top,
        left: rect.left,
        right: rect.right,
        bottom: rect.bottom,
        centerX: rect.left + rect.width / 2,
        centerY: rect.top + rect.height / 2,
        pageX: rect.left + window.scrollX,
        pageY: rect.top + window.scrollY
      },
      selectorCandidates: selectorCandidates(el)
    };
    window.__lemonRpaSelectorStop();
  }

  window.__lemonRpaSelectorStop = function() {
    document.removeEventListener('mouseover', onMouseOver, true);
    document.removeEventListener('click', onClick, true);
    box.remove();
    tip.remove();
    style.remove();
    window.__lemonRpaSelectorStop = null;
  };

  document.addEventListener('mouseover', onMouseOver, true);
  document.addEventListener('click', onClick, true);
  return true;
})()`
}

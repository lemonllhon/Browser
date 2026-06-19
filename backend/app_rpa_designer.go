package backend

import (
	"ant-chrome/backend/internal/rpa"
	"ant-chrome/backend/internal/transport/protoipc"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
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
	ProfileID         string `json:"profileId"`
	WorkflowID        string `json:"workflowId"`
	TargetURL         string `json:"targetUrl"`
	DefinitionJSON    string `json:"definitionJson"`
	StartNodeID       string `json:"startNodeId"`
	RunMode           string `json:"runMode"`
	RunID             string `json:"runId"`
	ResumeContextJSON string `json:"resumeContextJson"`
}

type RpaDesignerRunCancelInput struct {
	RunID string `json:"runId"`
}

type RpaDesignerRunHistoryInput struct {
	WorkflowID string `json:"workflowId"`
	Limit      int    `json:"limit"`
	Status     string `json:"status"`
	Keyword    string `json:"keyword"`
}

type RpaDesignerRunIDInput struct {
	RunID string `json:"runId"`
}

type RpaDesignerRunHistoryPruneInput struct {
	WorkflowID string `json:"workflowId"`
	Keep       int    `json:"keep"`
	Status     string `json:"status"`
	Before     string `json:"before"`
}

type RpaDesignerStorageSnapshotInput struct {
	WorkflowID string `json:"workflowId"`
}

type RpaDesignerStorageSnapshotSaveInput struct {
	WorkflowID string                 `json:"workflowId"`
	Storage    map[string]interface{} `json:"storage"`
	Source     string                 `json:"source"`
}

type RpaDesignerStorageVersionListInput struct {
	WorkflowID string `json:"workflowId"`
	Limit      int    `json:"limit"`
}

type RpaDesignerStorageVersionRestoreInput struct {
	WorkflowID string `json:"workflowId"`
	VersionID  string `json:"versionId"`
}

type RpaDesignerStorageVersionPruneInput struct {
	WorkflowID string `json:"workflowId"`
	Keep       int    `json:"keep"`
	Source     string `json:"source"`
	Before     string `json:"before"`
}

type RpaDesignerSettingsInput struct {
	WorkflowID string `json:"workflowId"`
}

type RpaDesignerSettingsSaveInput struct {
	WorkflowID string                 `json:"workflowId"`
	Settings   map[string]interface{} `json:"settings"`
}

type RpaDesignerPackageListInput struct {
	WorkflowID string `json:"workflowId"`
}

type RpaDesignerPackageSaveInput struct {
	PackageID      string `json:"packageId"`
	WorkflowID     string `json:"workflowId"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	PackageType    string `json:"packageType"`
	DefinitionJSON string `json:"definitionJson"`
}

type RpaDesignerPackageIDInput struct {
	PackageID string `json:"packageId"`
}

type RpaDesignerPlanListInput struct {
	WorkflowID string `json:"workflowId"`
}

type RpaDesignerPlanSaveInput struct {
	PlanID      string                 `json:"planId"`
	WorkflowID  string                 `json:"workflowId"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	PlanStatus  string                 `json:"planStatus"`
	TriggerType string                 `json:"triggerType"`
	Trigger     map[string]interface{} `json:"trigger"`
}

type RpaDesignerPlanIDInput struct {
	PlanID string `json:"planId"`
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
	RunID        string                       `json:"runId"`
	WorkflowID   string                       `json:"workflowId,omitempty"`
	Status       string                       `json:"status"`
	RunMode      string                       `json:"runMode"`
	StartNode    string                       `json:"startNodeId"`
	ProfileID    string                       `json:"profileId"`
	TargetURL    string                       `json:"targetUrl"`
	StartedAt    string                       `json:"startedAt"`
	EndedAt      string                       `json:"endedAt"`
	DurationMs   int64                        `json:"durationMs"`
	Error        string                       `json:"error,omitempty"`
	Steps        []RpaDesignerStepLog         `json:"steps"`
	Variables    map[string]interface{}       `json:"variables,omitempty"`
	PauseContext *RpaDesignerRunResumeContext `json:"pauseContext,omitempty"`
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

type RpaDesignerRunResumeContext struct {
	CurrentNodeID string                 `json:"currentNodeId"`
	Variables     map[string]interface{} `json:"variables"`
	LastOutput    map[string]interface{} `json:"lastOutput"`
	LastOK        bool                   `json:"lastOk"`
	StepIndex     int                    `json:"stepIndex"`
	Reason        string                 `json:"reason,omitempty"`
	PausedAt      string                 `json:"pausedAt,omitempty"`
}

type RpaDesignerRunEvent struct {
	RunID     string                `json:"runId"`
	EventType string                `json:"eventType"`
	Status    string                `json:"status"`
	Run       *RpaDesignerRunResult `json:"run,omitempty"`
	Step      *RpaDesignerStepLog   `json:"step,omitempty"`
	Error     string                `json:"error,omitempty"`
}

type RpaDesignerRunHistoryItem struct {
	RunID       string `json:"runId"`
	WorkflowID  string `json:"workflowId"`
	RunMode     string `json:"runMode"`
	StartNodeID string `json:"startNodeId"`
	ProfileID   string `json:"profileId"`
	TargetURL   string `json:"targetUrl"`
	Status      string `json:"status"`
	StartedAt   string `json:"startedAt"`
	EndedAt     string `json:"endedAt"`
	DurationMs  int64  `json:"durationMs"`
	Error       string `json:"error,omitempty"`
	StepCount   int    `json:"stepCount"`
	CreatedAt   string `json:"createdAt"`
}

type RpaDesignerRunHistoryListResult struct {
	Runs []RpaDesignerRunHistoryItem `json:"runs"`
}

type RpaDesignerRunHistoryPruneResult struct {
	Deleted int64 `json:"deleted"`
}

type RpaDesignerStorageSnapshotResult struct {
	WorkflowID   string                 `json:"workflowId"`
	Storage      map[string]interface{} `json:"storage"`
	UpdatedRunID string                 `json:"updatedRunId"`
	UpdatedAt    string                 `json:"updatedAt"`
}

type RpaDesignerStorageVersionItem struct {
	VersionID   string `json:"versionId"`
	WorkflowID  string `json:"workflowId"`
	Source      string `json:"source"`
	SourceID    string `json:"sourceId"`
	StorageSize int    `json:"storageSize"`
	CreatedAt   string `json:"createdAt"`
}

type RpaDesignerStorageVersionListResult struct {
	Versions []RpaDesignerStorageVersionItem `json:"versions"`
}

type RpaDesignerStorageVersionPruneResult struct {
	Deleted int64 `json:"deleted"`
}

type RpaDesignerSettingsResult struct {
	WorkflowID string                 `json:"workflowId"`
	Settings   map[string]interface{} `json:"settings"`
	UpdatedAt  string                 `json:"updatedAt"`
}

type RpaDesignerPackageItem struct {
	PackageID      string `json:"packageId"`
	WorkflowID     string `json:"workflowId"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	PackageType    string `json:"packageType"`
	DefinitionJSON string `json:"definitionJson"`
	NodeCount      int    `json:"nodeCount"`
	EdgeCount      int    `json:"edgeCount"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

type RpaDesignerPackageListResult struct {
	Packages []RpaDesignerPackageItem `json:"packages"`
}

type RpaDesignerPlanItem struct {
	PlanID      string                 `json:"planId"`
	WorkflowID  string                 `json:"workflowId"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	PlanStatus  string                 `json:"planStatus"`
	TriggerType string                 `json:"triggerType"`
	Trigger     map[string]interface{} `json:"trigger"`
	TriggerJSON string                 `json:"triggerJson"`
	PreviewText string                 `json:"previewText"`
	CreatedAt   string                 `json:"createdAt"`
	UpdatedAt   string                 `json:"updatedAt"`
}

type RpaDesignerPlanListResult struct {
	Plans []RpaDesignerPlanItem `json:"plans"`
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
	Variables   map[string]interface{}
	LastOutput  map[string]interface{}
	LastOK      bool
	WorkflowID  string
	Settings    map[string]interface{}
	CallStack   []string
	InlineDepth int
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

var rpaDesignerActiveRuns = struct {
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
}{
	cancels: make(map[string]context.CancelFunc),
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

func (a *App) RpaDesignerRunCancel(input RpaDesignerRunCancelInput) error {
	runID := strings.TrimSpace(input.RunID)
	if runID == "" {
		return fmt.Errorf("缺少 Designer 运行 ID")
	}
	rpaDesignerActiveRuns.mu.Lock()
	cancel, ok := rpaDesignerActiveRuns.cancels[runID]
	rpaDesignerActiveRuns.mu.Unlock()
	if !ok || cancel == nil {
		return fmt.Errorf("Designer 运行已结束或不存在: %s", runID)
	}
	cancel()
	a.emitRpaDesignerRunEvent(RpaDesignerRunEvent{
		RunID:     runID,
		EventType: "cancel-requested",
		Status:    "running",
	})
	return nil
}

func (a *App) RpaDesignerRun(ctx context.Context, input RpaDesignerRunInput) (*RpaDesignerRunResult, error) {
	if a == nil {
		return nil, fmt.Errorf("应用尚未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	workflowID := strings.TrimSpace(input.WorkflowID)
	settings := a.rpaDesignerSettingsForWorkflow(workflowID)
	profileID := strings.TrimSpace(input.ProfileID)
	if profileID == "" {
		profileID = strings.TrimSpace(stringFromAny(settings["defaultProfileId"]))
	}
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
	resumeContext, err := parseRpaDesignerResumeContext(input.ResumeContextJSON)
	if err != nil {
		return nil, err
	}
	if resumeContext != nil && startNodeID == "" {
		startNodeID = resumeContext.CurrentNodeID
	}
	startedAt := time.Now()
	runID := strings.TrimSpace(input.RunID)
	if runID == "" {
		runID = fmt.Sprintf("designer-run-%d", startedAt.UnixNano())
	}
	timeoutMs := intFromAnyWithDefault(settings["runnerTimeoutMs"], 120000)
	var cancel context.CancelFunc
	if timeoutMs > 0 {
		ctx, cancel = context.WithTimeout(ctx, time.Duration(timeoutMs)*time.Millisecond)
	} else {
		ctx, cancel = context.WithCancel(ctx)
	}
	rpaDesignerActiveRuns.mu.Lock()
	rpaDesignerActiveRuns.cancels[runID] = cancel
	rpaDesignerActiveRuns.mu.Unlock()
	defer func() {
		rpaDesignerActiveRuns.mu.Lock()
		delete(rpaDesignerActiveRuns.cancels, runID)
		rpaDesignerActiveRuns.mu.Unlock()
		cancel()
	}()

	result := &RpaDesignerRunResult{
		RunID:      runID,
		WorkflowID: workflowID,
		Status:     "running",
		RunMode:    runMode,
		ProfileID:  profileID,
		TargetURL:  normalizeRpaDesignerURL(input.TargetURL),
		StartedAt:  startedAt.Format(time.RFC3339Nano),
		Steps:      []RpaDesignerStepLog{},
		Variables:  map[string]interface{}{},
	}
	a.emitRpaDesignerRunEvent(RpaDesignerRunEvent{
		RunID:     result.RunID,
		EventType: "started",
		Status:    result.Status,
		Run:       result,
	})

	sessionInfo, err := a.RpaDesignerSessionStart(RpaDesignerSessionStartInput{
		ProfileID: profileID,
		TargetURL: input.TargetURL,
	})
	if err != nil {
		a.finishRpaDesignerRunWithError(result, startedAt, "failed", err.Error())
		return nil, err
	}
	session, err := a.rpaDesignerSessionForProfile(sessionInfo.ProfileID)
	if err != nil {
		a.finishRpaDesignerRunWithError(result, startedAt, "failed", err.Error())
		return nil, err
	}
	session, err = a.ensureRpaDesignerInjectableTarget(session)
	if err != nil {
		a.finishRpaDesignerRunWithError(result, startedAt, "failed", err.Error())
		return nil, err
	}

	result.TargetURL = session.Target.Url
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
		WorkflowID: workflowID,
		Settings:   settings,
		CallStack:  rpaDesignerInitialCallStack(workflowID),
	}
	for key, value := range definition.Variables {
		runCtx.Variables[key] = value
	}
	if stringFromAny(settings["variableRestoreMode"]) != "definition-only" {
		if storedVariables, err := a.rpaDesignerInitialStorageVariables(workflowID); err == nil {
			for key, value := range storedVariables {
				runCtx.Variables[key] = value
			}
		}
	}
	if resumeContext != nil {
		for key, value := range resumeContext.Variables {
			runCtx.Variables[key] = value
		}
		runCtx.LastOutput = cloneInterfaceMap(resumeContext.LastOutput)
		runCtx.LastOK = resumeContext.LastOK
	}
	result.Variables = runCtx.Variables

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
		a.finishRpaDesignerRunWithError(result, startedAt, "failed", err.Error())
		return nil, err
	}
	result.StartNode = current.ID
	if strings.TrimSpace(current.ID) == "" {
		err := fmt.Errorf("未找到可执行的开始节点")
		a.finishRpaDesignerRunWithError(result, startedAt, "failed", err.Error())
		return nil, err
	}

	status := "success"
	var runError string
	executedSteps := 0
	initialStepIndex := 0
	skipBreakpointNodeID := ""
	if resumeContext != nil {
		initialStepIndex = resumeContext.StepIndex
		if initialStepIndex < 0 {
			initialStepIndex = 0
		}
		skipBreakpointNodeID = strings.TrimSpace(resumeContext.CurrentNodeID)
	}
	for stepIndex := initialStepIndex; stepIndex < initialStepIndex+200 && strings.TrimSpace(current.ID) != ""; stepIndex++ {
		executedSteps++
		if err := ctx.Err(); err != nil {
			status = "cancelled"
			runError = err.Error()
			break
		}
		if runMode != "single-node" && stepIndex > 0 && rpaDesignerNodeHasBreakpoint(current) {
			if skipBreakpointNodeID == current.ID {
				skipBreakpointNodeID = ""
			} else {
				pauseReason := "命中调试断点，已在执行前暂停"
				pauseContext := rpaDesignerBuildResumeContext(current, runCtx, stepIndex, pauseReason)
				step := a.rpaDesignerPausedStep(&session, current, runCtx, stepIndex, pauseReason, pauseContext)
				result.Steps = append(result.Steps, step)
				result.PauseContext = pauseContext
				a.emitRpaDesignerRunEvent(RpaDesignerRunEvent{
					RunID:     result.RunID,
					EventType: "step",
					Status:    "paused",
					Step:      &step,
				})
				status = "paused"
				runError = pauseReason
				break
			}
		}
		step := a.runRpaDesignerNode(ctx, &session, current, runCtx, stepIndex)
		result.Steps = append(result.Steps, step)
		a.emitRpaDesignerRunEvent(RpaDesignerRunEvent{
			RunID:     result.RunID,
			EventType: "step",
			Status:    step.Status,
			Step:      &step,
		})
		rpaDesignerApplyNodeOutput(runCtx, step.Output, step.Status)
		if step.Status == "cancelled" {
			status = "cancelled"
			runError = step.Error
			break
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
		if rpaDesignerOutputStopsWorkflow(step.Output) {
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
	if status != "paused" {
		result.PauseContext = nil
	}
	a.persistRpaDesignerRunResult(result)
	a.emitRpaDesignerRunEvent(RpaDesignerRunEvent{
		RunID:     result.RunID,
		EventType: rpaDesignerRunFinalEventType(status),
		Status:    result.Status,
		Run:       result,
		Error:     runError,
	})
	return result, nil
}

func (a *App) finishRpaDesignerRunWithError(result *RpaDesignerRunResult, startedAt time.Time, status string, message string) {
	if result == nil {
		return
	}
	endedAt := time.Now()
	result.Status = status
	result.Error = message
	result.EndedAt = endedAt.Format(time.RFC3339Nano)
	result.DurationMs = endedAt.Sub(startedAt).Milliseconds()
	a.persistRpaDesignerRunResult(result)
	a.emitRpaDesignerRunEvent(RpaDesignerRunEvent{
		RunID:     result.RunID,
		EventType: rpaDesignerRunFinalEventType(status),
		Status:    result.Status,
		Run:       result,
		Error:     message,
	})
}

func (a *App) persistRpaDesignerRunResult(result *RpaDesignerRunResult) {
	if a == nil || result == nil || strings.TrimSpace(result.RunID) == "" {
		return
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return
	}
	resultJSON := rpaDesignerMarshalJSON(rpaDesignerSanitizeCredentialValue(result), "{}")
	storageJSON := rpaDesignerMarshalJSON(a.rpaDesignerProtectStorage(result.WorkflowID, rpaDesignerStorageFromVariables(result.Variables)), "{}")
	_, _ = dao.SaveDesignerRun(rpa.DesignerRunInput{
		RunID:       result.RunID,
		WorkflowID:  result.WorkflowID,
		RunMode:     result.RunMode,
		StartNodeID: result.StartNode,
		ProfileID:   result.ProfileID,
		TargetURL:   result.TargetURL,
		Status:      result.Status,
		StartedAt:   result.StartedAt,
		EndedAt:     result.EndedAt,
		DurationMs:  result.DurationMs,
		Error:       result.Error,
		ResultJSON:  resultJSON,
		StorageJSON: storageJSON,
	})
}

func (a *App) RpaDesignerRunHistoryList(input RpaDesignerRunHistoryInput) (*RpaDesignerRunHistoryListResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	records, err := dao.ListDesignerRunsFiltered(rpa.DesignerRunListFilter{
		WorkflowID: workflowID,
		Status:     input.Status,
		Keyword:    input.Keyword,
		Limit:      input.Limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]RpaDesignerRunHistoryItem, 0, len(records))
	for _, record := range records {
		out = append(out, rpaDesignerRunHistoryItemFromRecord(record))
	}
	return &RpaDesignerRunHistoryListResult{Runs: out}, nil
}

func (a *App) RpaDesignerRunHistoryPrune(input RpaDesignerRunHistoryPruneInput) (*RpaDesignerRunHistoryPruneResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	deleted, err := dao.PruneDesignerRunsFiltered(rpa.DesignerRunPruneFilter{
		WorkflowID: workflowID,
		Keep:       input.Keep,
		Status:     input.Status,
		Before:     input.Before,
	})
	if err != nil {
		return nil, err
	}
	return &RpaDesignerRunHistoryPruneResult{Deleted: deleted}, nil
}

func (a *App) RpaDesignerRunHistoryGet(input RpaDesignerRunIDInput) (*RpaDesignerRunResult, error) {
	runID := strings.TrimSpace(input.RunID)
	if runID == "" {
		return nil, fmt.Errorf("Designer 运行 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	record, err := dao.GetDesignerRun(runID)
	if err != nil {
		return nil, err
	}
	var result RpaDesignerRunResult
	if err := json.Unmarshal([]byte(record.ResultJSON), &result); err != nil {
		return nil, fmt.Errorf("Designer 运行结果解析失败: %w", err)
	}
	if strings.TrimSpace(result.RunID) == "" {
		result.RunID = record.RunID
	}
	if strings.TrimSpace(result.WorkflowID) == "" {
		result.WorkflowID = record.WorkflowID
	}
	return &result, nil
}

func (a *App) RpaDesignerStorageSnapshotGet(input RpaDesignerStorageSnapshotInput) (*RpaDesignerStorageSnapshotResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	snapshot, err := dao.GetDesignerStorageSnapshot(workflowID)
	if err != nil {
		return nil, err
	}
	storage := map[string]interface{}{}
	if strings.TrimSpace(snapshot.StorageJSON) != "" {
		_ = json.Unmarshal([]byte(snapshot.StorageJSON), &storage)
	}
	storage = a.rpaDesignerUnprotectStorage(workflowID, storage)
	return &RpaDesignerStorageSnapshotResult{
		WorkflowID:   snapshot.WorkflowID,
		Storage:      storage,
		UpdatedRunID: snapshot.UpdatedRunID,
		UpdatedAt:    snapshot.UpdatedAt,
	}, nil
}

func (a *App) RpaDesignerStorageSnapshotSave(input RpaDesignerStorageSnapshotSaveInput) (*RpaDesignerStorageSnapshotResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	storage := normalizeRpaDesignerStorage(input.Storage)
	storageJSON := rpaDesignerMarshalJSON(a.rpaDesignerProtectStorage(workflowID, storage), "{}")
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	updatedRunID := fmt.Sprintf("manual-%d", time.Now().UnixNano())
	if _, err := dao.SaveDesignerStorageSnapshot(rpa.DesignerStorageInput{
		WorkflowID:   workflowID,
		StorageJSON:  storageJSON,
		UpdatedRunID: updatedRunID,
		UpdatedAt:    time.Now().Format(time.RFC3339Nano),
		Source:       input.Source,
	}); err != nil {
		return nil, err
	}
	return a.RpaDesignerStorageSnapshotGet(RpaDesignerStorageSnapshotInput{WorkflowID: workflowID})
}

func (a *App) RpaDesignerStorageVersionList(input RpaDesignerStorageVersionListInput) (*RpaDesignerStorageVersionListResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	records, err := dao.ListDesignerStorageVersions(workflowID, input.Limit)
	if err != nil {
		return nil, err
	}
	out := make([]RpaDesignerStorageVersionItem, 0, len(records))
	for _, record := range records {
		out = append(out, rpaDesignerStorageVersionItemFromRecord(record))
	}
	return &RpaDesignerStorageVersionListResult{Versions: out}, nil
}

func (a *App) RpaDesignerStorageVersionRestore(input RpaDesignerStorageVersionRestoreInput) (*RpaDesignerStorageSnapshotResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	versionID := strings.TrimSpace(input.VersionID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	if versionID == "" {
		return nil, fmt.Errorf("存储版本 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	if _, err := dao.RestoreDesignerStorageVersion(workflowID, versionID); err != nil {
		return nil, err
	}
	return a.RpaDesignerStorageSnapshotGet(RpaDesignerStorageSnapshotInput{WorkflowID: workflowID})
}

func (a *App) RpaDesignerStorageVersionPrune(input RpaDesignerStorageVersionPruneInput) (*RpaDesignerStorageVersionPruneResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	deleted, err := dao.PruneDesignerStorageVersionsFiltered(rpa.DesignerStorageVersionPruneFilter{
		WorkflowID: workflowID,
		Keep:       input.Keep,
		Source:     input.Source,
		Before:     input.Before,
	})
	if err != nil {
		return nil, err
	}
	return &RpaDesignerStorageVersionPruneResult{Deleted: deleted}, nil
}

func (a *App) RpaDesignerSettingsGet(input RpaDesignerSettingsInput) (*RpaDesignerSettingsResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	record, err := dao.GetDesignerSettings(workflowID)
	if err != nil {
		return nil, err
	}
	settings := map[string]interface{}{}
	if strings.TrimSpace(record.SettingsJSON) != "" {
		_ = json.Unmarshal([]byte(record.SettingsJSON), &settings)
	}
	return &RpaDesignerSettingsResult{
		WorkflowID: record.WorkflowID,
		Settings:   normalizeRpaDesignerSettings(settings),
		UpdatedAt:  record.UpdatedAt,
	}, nil
}

func (a *App) RpaDesignerSettingsSave(input RpaDesignerSettingsSaveInput) (*RpaDesignerSettingsResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	settings := normalizeRpaDesignerSettings(input.Settings)
	settingsJSON := rpaDesignerMarshalJSON(settings, "{}")
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	if _, err := dao.SaveDesignerSettings(rpa.DesignerSettingsInput{
		WorkflowID:   workflowID,
		SettingsJSON: settingsJSON,
		UpdatedAt:    time.Now().Format(time.RFC3339Nano),
	}); err != nil {
		return nil, err
	}
	return a.RpaDesignerSettingsGet(RpaDesignerSettingsInput{WorkflowID: workflowID})
}

func (a *App) RpaDesignerPackageList(input RpaDesignerPackageListInput) (*RpaDesignerPackageListResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	records, err := dao.ListDesignerPackages(workflowID)
	if err != nil {
		return nil, err
	}
	out := make([]RpaDesignerPackageItem, 0, len(records))
	for _, record := range records {
		out = append(out, rpaDesignerPackageItemFromRecord(record))
	}
	return &RpaDesignerPackageListResult{Packages: out}, nil
}

func (a *App) RpaDesignerPackageSave(input RpaDesignerPackageSaveInput) (*RpaDesignerPackageItem, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	record, err := dao.SaveDesignerPackage(rpa.DesignerPackageInput{
		PackageID:      input.PackageID,
		WorkflowID:     workflowID,
		Name:           input.Name,
		Description:    input.Description,
		PackageType:    input.PackageType,
		DefinitionJSON: input.DefinitionJSON,
	})
	if err != nil {
		return nil, err
	}
	item := rpaDesignerPackageItemFromRecord(*record)
	return &item, nil
}

func (a *App) RpaDesignerPackageCopy(input RpaDesignerPackageIDInput) (*RpaDesignerPackageItem, error) {
	packageID := strings.TrimSpace(input.PackageID)
	if packageID == "" {
		return nil, fmt.Errorf("Designer 包 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	record, err := dao.CopyDesignerPackage(packageID)
	if err != nil {
		return nil, err
	}
	item := rpaDesignerPackageItemFromRecord(*record)
	return &item, nil
}

func (a *App) RpaDesignerPackageDelete(input RpaDesignerPackageIDInput) error {
	packageID := strings.TrimSpace(input.PackageID)
	if packageID == "" {
		return fmt.Errorf("Designer 包 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return err
	}
	return dao.DeleteDesignerPackage(packageID)
}

func (a *App) RpaDesignerPlanList(input RpaDesignerPlanListInput) (*RpaDesignerPlanListResult, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	records, err := dao.ListDesignerPlans(workflowID)
	if err != nil {
		return nil, err
	}
	out := make([]RpaDesignerPlanItem, 0, len(records))
	for _, record := range records {
		out = append(out, rpaDesignerPlanItemFromRecord(record))
	}
	return &RpaDesignerPlanListResult{Plans: out}, nil
}

func (a *App) RpaDesignerPlanSave(input RpaDesignerPlanSaveInput) (*RpaDesignerPlanItem, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	triggerJSON := rpaDesignerMarshalJSON(input.Trigger, "{}")
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	record, err := dao.SaveDesignerPlan(rpa.DesignerPlanInput{
		PlanID:      input.PlanID,
		WorkflowID:  workflowID,
		Name:        input.Name,
		Description: input.Description,
		PlanStatus:  input.PlanStatus,
		TriggerType: input.TriggerType,
		TriggerJSON: triggerJSON,
	})
	if err != nil {
		return nil, err
	}
	item := rpaDesignerPlanItemFromRecord(*record)
	return &item, nil
}

func (a *App) RpaDesignerPlanCopy(input RpaDesignerPlanIDInput) (*RpaDesignerPlanItem, error) {
	planID := strings.TrimSpace(input.PlanID)
	if planID == "" {
		return nil, fmt.Errorf("Designer 计划 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	record, err := dao.CopyDesignerPlan(planID)
	if err != nil {
		return nil, err
	}
	item := rpaDesignerPlanItemFromRecord(*record)
	return &item, nil
}

func (a *App) RpaDesignerPlanDelete(input RpaDesignerPlanIDInput) error {
	planID := strings.TrimSpace(input.PlanID)
	if planID == "" {
		return fmt.Errorf("Designer 计划 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return err
	}
	return dao.DeleteDesignerPlan(planID)
}

func (a *App) emitRpaDesignerRunEvent(event RpaDesignerRunEvent) {
	if a == nil || strings.TrimSpace(event.RunID) == "" {
		return
	}
	if strings.TrimSpace(event.Status) == "" && event.Run != nil {
		event.Status = event.Run.Status
	}
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	a.emitProtoEvent(protoipc.EventRpaDesignerRun, protoipc.EncodeRpaDesignerRunEvent(protoipc.RpaDesignerRunEvent{
		EventJSON: string(data),
	}))
}

func rpaDesignerRunFinalEventType(status string) string {
	switch status {
	case "success":
		return "completed"
	case "paused":
		return "paused"
	case "cancelled":
		return "cancelled"
	case "failed":
		return "failed"
	default:
		return "completed"
	}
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

func parseRpaDesignerResumeContext(raw string) (*RpaDesignerRunResumeContext, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var contextValue RpaDesignerRunResumeContext
	if err := json.Unmarshal([]byte(raw), &contextValue); err != nil {
		return nil, fmt.Errorf("恢复上下文解析失败: %w", err)
	}
	contextValue.CurrentNodeID = strings.TrimSpace(contextValue.CurrentNodeID)
	if contextValue.CurrentNodeID == "" {
		return nil, fmt.Errorf("恢复上下文缺少当前节点 ID")
	}
	if contextValue.Variables == nil {
		contextValue.Variables = map[string]interface{}{}
	}
	if contextValue.LastOutput == nil {
		contextValue.LastOutput = map[string]interface{}{}
	}
	return &contextValue, nil
}

func rpaDesignerNodeHasBreakpoint(node rpaDesignerWorkflowNode) bool {
	return rpaDesignerConfigBool(node.Config, "debugBreakpoint", false)
}

func rpaDesignerBuildResumeContext(node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext, stepIndex int, reason string) *RpaDesignerRunResumeContext {
	contextValue := &RpaDesignerRunResumeContext{
		CurrentNodeID: node.ID,
		Variables:     map[string]interface{}{},
		LastOutput:    map[string]interface{}{},
		LastOK:        true,
		StepIndex:     stepIndex,
		Reason:        reason,
		PausedAt:      time.Now().Format(time.RFC3339Nano),
	}
	if runCtx != nil {
		contextValue.Variables = cloneInterfaceMap(runCtx.Variables)
		contextValue.LastOutput = cloneInterfaceMap(runCtx.LastOutput)
		contextValue.LastOK = runCtx.LastOK
	}
	return contextValue
}

func cloneInterfaceMap(input map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	for key, value := range input {
		out[key] = value
	}
	return out
}

func rpaDesignerInitialCallStack(workflowID string) []string {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return []string{}
	}
	return []string{workflowID}
}

func rpaDesignerCopyStringSlice(input []string) []string {
	if len(input) == 0 {
		return []string{}
	}
	out := make([]string, len(input))
	copy(out, input)
	return out
}

func rpaDesignerCallStackContains(stack []string, workflowID string) bool {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return false
	}
	for _, item := range stack {
		if strings.EqualFold(strings.TrimSpace(item), workflowID) {
			return true
		}
	}
	return false
}

func rpaDesignerApplyNodeOutput(runCtx *rpaDesignerRunContext, output map[string]interface{}, status string) {
	if runCtx == nil || output == nil {
		return
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	runCtx.LastOutput = output
	runCtx.LastOK = status == "success" || status == "skipped"
	for key, value := range output {
		if strings.HasPrefix(key, "variable:") {
			name := strings.TrimSpace(strings.TrimPrefix(key, "variable:"))
			if name != "" {
				runCtx.Variables[name] = value
			}
		}
	}
}

func rpaDesignerOutputStopsWorkflow(output map[string]interface{}) bool {
	if output == nil {
		return false
	}
	return boolFromAny(output["stopWorkflow"])
}

func (a *App) rpaDesignerRunInlineDefinition(ctx context.Context, session *rpaDesignerTargetSession, definition rpaDesignerWorkflowDefinition, runCtx *rpaDesignerRunContext, startNodeID string, maxSteps int) ([]RpaDesignerStepLog, error) {
	if maxSteps <= 0 {
		maxSteps = 100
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
	if strings.TrimSpace(current.ID) == "" {
		return nil, fmt.Errorf("未找到可执行的开始节点")
	}
	steps := []RpaDesignerStepLog{}
	for stepIndex := 0; stepIndex < maxSteps && strings.TrimSpace(current.ID) != ""; stepIndex++ {
		if err := ctx.Err(); err != nil {
			return steps, err
		}
		step := a.runRpaDesignerNode(ctx, session, current, runCtx, stepIndex)
		steps = append(steps, step)
		rpaDesignerApplyNodeOutput(runCtx, step.Output, step.Status)
		if step.Status == "cancelled" {
			return steps, fmt.Errorf("%s", step.Error)
		}
		if step.Status == "failed" {
			if fallback, ok := rpaDesignerFallbackEdge(outgoing[current.ID]); ok {
				nextNode, exists := nodesByID[fallback.Target]
				if !exists {
					return steps, fmt.Errorf("连线目标节点不存在: %s", fallback.Target)
				}
				current = nextNode
				continue
			}
			if strings.TrimSpace(step.Error) != "" {
				return steps, fmt.Errorf("%s", step.Error)
			}
			return steps, fmt.Errorf("节点执行失败: %s", current.ID)
		}
		if rpaDesignerOutputStopsWorkflow(step.Output) {
			return steps, nil
		}
		nextEdge, ok := a.rpaDesignerNextEdge(ctx, *session, outgoing[current.ID], runCtx)
		if !ok {
			return steps, nil
		}
		nextNode, exists := nodesByID[nextEdge.Target]
		if !exists {
			return steps, fmt.Errorf("连线目标节点不存在: %s", nextEdge.Target)
		}
		current = nextNode
	}
	if len(steps) >= maxSteps && strings.TrimSpace(current.ID) != "" {
		return steps, fmt.Errorf("Designer 内联执行超过 %d 步，可能存在循环或未收敛分支", maxSteps)
	}
	return steps, nil
}

func rpaDesignerStepSummaries(steps []RpaDesignerStepLog) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(steps))
	for _, step := range steps {
		item := map[string]interface{}{
			"stepId":     step.StepID,
			"nodeId":     step.NodeID,
			"nodeType":   step.NodeType,
			"nodeLabel":  step.NodeLabel,
			"status":     step.Status,
			"durationMs": step.DurationMs,
		}
		if strings.TrimSpace(step.Error) != "" {
			item["error"] = step.Error
		}
		out = append(out, item)
	}
	return out
}

func rpaDesignerRunHistoryItemFromRecord(record rpa.DesignerRunRecord) RpaDesignerRunHistoryItem {
	stepCount := 0
	if strings.TrimSpace(record.ResultJSON) != "" {
		var result RpaDesignerRunResult
		if err := json.Unmarshal([]byte(record.ResultJSON), &result); err == nil {
			stepCount = len(result.Steps)
		}
	}
	return RpaDesignerRunHistoryItem{
		RunID:       record.RunID,
		WorkflowID:  record.WorkflowID,
		RunMode:     record.RunMode,
		StartNodeID: record.StartNodeID,
		ProfileID:   record.ProfileID,
		TargetURL:   record.TargetURL,
		Status:      record.Status,
		StartedAt:   record.StartedAt,
		EndedAt:     record.EndedAt,
		DurationMs:  record.DurationMs,
		Error:       record.Error,
		StepCount:   stepCount,
		CreatedAt:   record.CreatedAt,
	}
}

func rpaDesignerStorageVersionItemFromRecord(record rpa.DesignerStorageVersionRecord) RpaDesignerStorageVersionItem {
	return RpaDesignerStorageVersionItem{
		VersionID:   record.VersionID,
		WorkflowID:  record.WorkflowID,
		Source:      record.Source,
		SourceID:    record.SourceID,
		StorageSize: len(record.StorageJSON),
		CreatedAt:   record.CreatedAt,
	}
}

func rpaDesignerPackageItemFromRecord(record rpa.DesignerPackageRecord) RpaDesignerPackageItem {
	nodeCount := 0
	edgeCount := 0
	if strings.TrimSpace(record.DefinitionJSON) != "" {
		var definition rpaDesignerWorkflowDefinition
		if err := json.Unmarshal([]byte(record.DefinitionJSON), &definition); err == nil {
			nodeCount = len(definition.Nodes)
			edgeCount = len(definition.Edges)
		}
	}
	return RpaDesignerPackageItem{
		PackageID:      record.PackageID,
		WorkflowID:     record.WorkflowID,
		Name:           record.Name,
		Description:    record.Description,
		PackageType:    record.PackageType,
		DefinitionJSON: record.DefinitionJSON,
		NodeCount:      nodeCount,
		EdgeCount:      edgeCount,
		CreatedAt:      record.CreatedAt,
		UpdatedAt:      record.UpdatedAt,
	}
}

func rpaDesignerPlanItemFromRecord(record rpa.DesignerPlanRecord) RpaDesignerPlanItem {
	trigger := map[string]interface{}{}
	if strings.TrimSpace(record.TriggerJSON) != "" {
		_ = json.Unmarshal([]byte(record.TriggerJSON), &trigger)
	}
	return RpaDesignerPlanItem{
		PlanID:      record.PlanID,
		WorkflowID:  record.WorkflowID,
		Name:        record.Name,
		Description: record.Description,
		PlanStatus:  record.PlanStatus,
		TriggerType: record.TriggerType,
		Trigger:     trigger,
		TriggerJSON: record.TriggerJSON,
		PreviewText: rpaDesignerPlanPreviewText(record.TriggerType, trigger),
		CreatedAt:   record.CreatedAt,
		UpdatedAt:   record.UpdatedAt,
	}
}

func rpaDesignerPlanPreviewText(triggerType string, trigger map[string]interface{}) string {
	switch strings.TrimSpace(triggerType) {
	case "cron-job":
		expression := strings.TrimSpace(rpaDesignerConfigString(trigger, "expression", ""))
		if expression == "" {
			return "Cron 表达式未填写"
		}
		return "Cron: " + expression
	case "date":
		date := strings.TrimSpace(rpaDesignerConfigString(trigger, "date", ""))
		timeText := strings.TrimSpace(rpaDesignerConfigString(trigger, "time", "00:00"))
		if date == "" {
			return "指定日期未填写"
		}
		return fmt.Sprintf("%s %s 执行一次", date, timeText)
	case "specific-day":
		timeText := strings.TrimSpace(rpaDesignerConfigString(trigger, "time", "00:00"))
		days := rpaDesignerPlanWeekdayText(anySliceFromAny(trigger["days"]))
		if days == "" {
			days = "未选择星期"
		}
		return fmt.Sprintf("%s %s 执行", days, timeText)
	default:
		interval := rpaDesignerConfigInt(trigger, "interval", rpaDesignerConfigInt(trigger, "intervalSeconds", 60))
		delay := rpaDesignerConfigInt(trigger, "delay", rpaDesignerConfigInt(trigger, "delaySeconds", 0))
		if delay > 0 {
			return fmt.Sprintf("延迟 %d 秒后，每 %d 秒触发一次", delay, interval)
		}
		return fmt.Sprintf("每 %d 秒触发一次", interval)
	}
}

func rpaDesignerPlanWeekdayText(values []interface{}) string {
	if len(values) == 0 {
		return ""
	}
	labels := []string{}
	for _, value := range values {
		day := intFromAnyWithDefault(value, -1)
		switch day {
		case 0:
			labels = append(labels, "周日")
		case 1:
			labels = append(labels, "周一")
		case 2:
			labels = append(labels, "周二")
		case 3:
			labels = append(labels, "周三")
		case 4:
			labels = append(labels, "周四")
		case 5:
			labels = append(labels, "周五")
		case 6:
			labels = append(labels, "周六")
		}
	}
	if len(labels) == 0 {
		return ""
	}
	return strings.Join(labels, "、")
}

func rpaDesignerStorageFromVariables(variables map[string]interface{}) map[string]interface{} {
	if variables == nil {
		variables = map[string]interface{}{}
	}
	userVariables := map[string]interface{}{}
	for key, value := range variables {
		if strings.HasPrefix(key, "__") {
			continue
		}
		userVariables[key] = value
	}
	storage := map[string]interface{}{
		"variables":       userVariables,
		"allVariables":    variables,
		"table":           variables["__table"],
		"loops":           variables["__loops"],
		"workflows":       variables["__workflows"],
		"notifications":   variables["__notifications"],
		"waitConnections": variables["__waitConnections"],
		"globalData":      variables["__globalData"],
		"credentials":     variables["__credentials"],
		"dataColumns":     variables["__dataColumns"],
	}
	return normalizeRpaDesignerStorage(storage)
}

func (a *App) rpaDesignerInitialStorageVariables(workflowID string) (map[string]interface{}, error) {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return map[string]interface{}{}, nil
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	snapshot, err := dao.GetDesignerStorageSnapshot(workflowID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(snapshot.StorageJSON) == "" || strings.TrimSpace(snapshot.StorageJSON) == "{}" {
		return map[string]interface{}{}, nil
	}
	storage := map[string]interface{}{}
	if err := json.Unmarshal([]byte(snapshot.StorageJSON), &storage); err != nil {
		return nil, fmt.Errorf("Designer 存储快照解析失败: %w", err)
	}
	storage = a.rpaDesignerUnprotectStorage(workflowID, storage)
	return rpaDesignerVariablesFromStorage(storage), nil
}

func (a *App) rpaDesignerSettingsForWorkflow(workflowID string) map[string]interface{} {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return normalizeRpaDesignerSettings(nil)
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return normalizeRpaDesignerSettings(nil)
	}
	record, err := dao.GetDesignerSettings(workflowID)
	if err != nil {
		return normalizeRpaDesignerSettings(nil)
	}
	settings := map[string]interface{}{}
	if strings.TrimSpace(record.SettingsJSON) != "" {
		_ = json.Unmarshal([]byte(record.SettingsJSON), &settings)
	}
	return normalizeRpaDesignerSettings(settings)
}

func rpaDesignerVariablesFromStorage(storage map[string]interface{}) map[string]interface{} {
	normalized := normalizeRpaDesignerStorage(storage)
	allVariables := anyMapFromAny(normalized["allVariables"])
	out := map[string]interface{}{}
	for key, value := range allVariables {
		out[key] = value
	}
	return out
}

func normalizeRpaDesignerStorage(storage map[string]interface{}) map[string]interface{} {
	if storage == nil {
		storage = map[string]interface{}{}
	}
	allVariables := anyMapFromAny(storage["allVariables"])
	userVariables := anyMapFromAny(storage["variables"])
	cleanUserVariables := map[string]interface{}{}
	for key, value := range userVariables {
		if strings.TrimSpace(key) == "" || strings.HasPrefix(key, "__") {
			continue
		}
		cleanUserVariables[key] = value
	}
	for key, value := range allVariables {
		if strings.TrimSpace(key) == "" || strings.HasPrefix(key, "__") {
			continue
		}
		if _, exists := cleanUserVariables[key]; !exists {
			cleanUserVariables[key] = value
		}
	}

	table := anySliceFromAny(storage["table"])
	if len(table) == 0 {
		table = anySliceFromAny(allVariables["__table"])
	}
	loops := anyMapFromAny(storage["loops"])
	if len(loops) == 0 {
		loops = anyMapFromAny(allVariables["__loops"])
	}
	workflows := anyMapFromAny(storage["workflows"])
	if len(workflows) == 0 {
		workflows = anyMapFromAny(allVariables["__workflows"])
	}
	notifications := anySliceFromAny(storage["notifications"])
	if len(notifications) == 0 {
		notifications = anySliceFromAny(allVariables["__notifications"])
	}
	waitConnections := anyMapFromAny(storage["waitConnections"])
	if len(waitConnections) == 0 {
		waitConnections = anyMapFromAny(allVariables["__waitConnections"])
	}
	globalData := anyMapFromAny(storage["globalData"])
	if len(globalData) == 0 {
		globalData = anyMapFromAny(allVariables["__globalData"])
	}
	credentials := anyMapFromAny(storage["credentials"])
	if len(credentials) == 0 {
		credentials = anyMapFromAny(allVariables["__credentials"])
	}
	dataColumns := anySliceFromAny(storage["dataColumns"])
	if len(dataColumns) == 0 {
		dataColumns = anySliceFromAny(allVariables["__dataColumns"])
	}

	combinedVariables := map[string]interface{}{}
	for key, value := range allVariables {
		if strings.HasPrefix(key, "__") {
			combinedVariables[key] = value
		}
	}
	for key, value := range cleanUserVariables {
		combinedVariables[key] = value
	}
	combinedVariables["__table"] = table
	combinedVariables["__loops"] = loops
	combinedVariables["__workflows"] = workflows
	combinedVariables["__notifications"] = notifications
	combinedVariables["__waitConnections"] = waitConnections
	combinedVariables["__globalData"] = globalData
	combinedVariables["__credentials"] = credentials
	combinedVariables["__dataColumns"] = dataColumns

	return map[string]interface{}{
		"variables":       cleanUserVariables,
		"allVariables":    combinedVariables,
		"table":           table,
		"loops":           loops,
		"workflows":       workflows,
		"notifications":   notifications,
		"waitConnections": waitConnections,
		"globalData":      globalData,
		"credentials":     credentials,
		"dataColumns":     dataColumns,
	}
}

func normalizeRpaDesignerSettings(settings map[string]interface{}) map[string]interface{} {
	if settings == nil {
		settings = map[string]interface{}{}
	}
	return map[string]interface{}{
		"runnerTimeoutMs":         clampInt(intFromAnyWithDefault(settings["runnerTimeoutMs"], 120000), 5000, 1800000),
		"defaultProfileId":        strings.TrimSpace(stringFromAny(settings["defaultProfileId"])),
		"variableRestoreMode":     enumString(settings["variableRestoreMode"], "saved-storage", []string{"saved-storage", "definition-only"}),
		"screenshotSaveMode":      enumString(settings["screenshotSaveMode"], "step-output", []string{"step-output", "downloads"}),
		"downloadSaveMode":        enumString(settings["downloadSaveMode"], "browser-default", []string{"browser-default", "workflow-downloads"}),
		"exportFormat":            enumString(settings["exportFormat"], "json", []string{"json", "csv", "plain-text"}),
		"importConflictMode":      enumString(settings["importConflictMode"], "uniquify", []string{"uniquify", "overwrite", "skip"}),
		"logRetention":            clampInt(intFromAnyWithDefault(settings["logRetention"], 50), 1, 500),
		"storageVersionRetention": clampInt(intFromAnyWithDefault(settings["storageVersionRetention"], 20), 1, 200),
	}
}

func (a *App) rpaDesignerProtectStorage(workflowID string, storage map[string]interface{}) map[string]interface{} {
	normalized := normalizeRpaDesignerStorage(storage)
	credentials := anyMapFromAny(normalized["credentials"])
	if len(credentials) == 0 {
		return normalized
	}
	plain, err := json.Marshal(credentials)
	if err != nil {
		return normalized
	}
	protectedPayload, err := rpaDesignerEncryptLocalPayload(workflowID, plain)
	if err != nil {
		return normalized
	}
	protected := rpaDesignerDeepCloneMap(normalized)
	keys := rpaDesignerCredentialKeys(credentials)
	protected["credentials"] = map[string]interface{}{}
	protected["protectedCredentials"] = protectedPayload
	protected["credentialMeta"] = map[string]interface{}{
		"protected": true,
		"scheme":    "local-aes-gcm-v1",
		"keys":      keys,
		"count":     len(keys),
	}
	allVariables := anyMapFromAny(protected["allVariables"])
	allVariables["__credentials"] = map[string]interface{}{
		"protected": true,
		"scheme":    "local-aes-gcm-v1",
		"keys":      keys,
		"count":     len(keys),
	}
	protected["allVariables"] = allVariables
	return protected
}

func (a *App) rpaDesignerUnprotectStorage(workflowID string, storage map[string]interface{}) map[string]interface{} {
	if storage == nil {
		return normalizeRpaDesignerStorage(nil)
	}
	protected := anyMapFromAny(storage["protectedCredentials"])
	if len(protected) == 0 {
		return normalizeRpaDesignerStorage(storage)
	}
	plain, err := rpaDesignerDecryptLocalPayload(workflowID, protected)
	if err != nil {
		return normalizeRpaDesignerStorage(storage)
	}
	credentials := map[string]interface{}{}
	if err := json.Unmarshal(plain, &credentials); err != nil {
		return normalizeRpaDesignerStorage(storage)
	}
	unprotected := rpaDesignerDeepCloneMap(storage)
	unprotected["credentials"] = credentials
	allVariables := anyMapFromAny(unprotected["allVariables"])
	allVariables["__credentials"] = credentials
	unprotected["allVariables"] = allVariables
	delete(unprotected, "protectedCredentials")
	return normalizeRpaDesignerStorage(unprotected)
}

func rpaDesignerEncryptLocalPayload(workflowID string, plain []byte) (map[string]interface{}, error) {
	block, err := aes.NewCipher(rpaDesignerLocalCredentialKey(workflowID))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(cryptorand.Reader, nonce); err != nil {
		return nil, err
	}
	ciphertext := gcm.Seal(nil, nonce, plain, nil)
	return map[string]interface{}{
		"version":    1,
		"scheme":     "local-aes-gcm-v1",
		"nonce":      base64.StdEncoding.EncodeToString(nonce),
		"ciphertext": base64.StdEncoding.EncodeToString(ciphertext),
	}, nil
}

func rpaDesignerDecryptLocalPayload(workflowID string, envelope map[string]interface{}) ([]byte, error) {
	if strings.TrimSpace(stringFromAny(envelope["scheme"])) != "local-aes-gcm-v1" {
		return nil, fmt.Errorf("不支持的凭据保护格式")
	}
	nonce, err := base64.StdEncoding.DecodeString(strings.TrimSpace(stringFromAny(envelope["nonce"])))
	if err != nil {
		return nil, err
	}
	ciphertext, err := base64.StdEncoding.DecodeString(strings.TrimSpace(stringFromAny(envelope["ciphertext"])))
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(rpaDesignerLocalCredentialKey(workflowID))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nonce, ciphertext, nil)
}

func rpaDesignerLocalCredentialKey(workflowID string) []byte {
	hostname, _ := os.Hostname()
	configDir, _ := os.UserConfigDir()
	seed := strings.Join([]string{
		"trace-browser-rpa-designer-credentials-v1",
		strings.TrimSpace(hostname),
		strings.TrimSpace(configDir),
		strings.TrimSpace(workflowID),
	}, "|")
	sum := sha256.Sum256([]byte(seed))
	return sum[:]
}

func rpaDesignerCredentialKeys(credentials map[string]interface{}) []string {
	keys := make([]string, 0, len(credentials))
	for key := range credentials {
		if strings.TrimSpace(key) != "" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

func rpaDesignerSanitizeCredentialValue(value interface{}) interface{} {
	data, err := json.Marshal(value)
	if err != nil {
		return value
	}
	var decoded interface{}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return value
	}
	return rpaDesignerSanitizeCredentialDecoded(decoded)
}

func rpaDesignerSanitizeCredentialDecoded(value interface{}) interface{} {
	switch typed := value.(type) {
	case map[string]interface{}:
		out := map[string]interface{}{}
		for key, entry := range typed {
			if key == "credentials" || key == "__credentials" {
				credentialMap := anyMapFromAny(entry)
				out[key] = map[string]interface{}{
					"protected": true,
					"keys":      rpaDesignerCredentialKeys(credentialMap),
					"count":     len(credentialMap),
				}
				continue
			}
			out[key] = rpaDesignerSanitizeCredentialDecoded(entry)
		}
		return out
	case []interface{}:
		out := make([]interface{}, 0, len(typed))
		for _, item := range typed {
			out = append(out, rpaDesignerSanitizeCredentialDecoded(item))
		}
		return out
	default:
		return value
	}
}

func rpaDesignerDeepCloneMap(input map[string]interface{}) map[string]interface{} {
	if input == nil {
		return map[string]interface{}{}
	}
	data, err := json.Marshal(input)
	if err != nil {
		out := map[string]interface{}{}
		for key, value := range input {
			out[key] = value
		}
		return out
	}
	out := map[string]interface{}{}
	if err := json.Unmarshal(data, &out); err != nil {
		return map[string]interface{}{}
	}
	return out
}

func rpaDesignerSettingString(runCtx *rpaDesignerRunContext, key string, fallback string) string {
	if runCtx == nil || runCtx.Settings == nil {
		return fallback
	}
	value := strings.TrimSpace(stringFromAny(runCtx.Settings[key]))
	if value == "" {
		return fallback
	}
	return value
}

func enumString(value any, fallback string, allowed []string) string {
	text := strings.TrimSpace(stringFromAny(value))
	for _, item := range allowed {
		if text == item {
			return text
		}
	}
	return fallback
}

func clampInt(value int, min int, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func intFromAnyWithDefault(value any, fallback int) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int32:
		return int(typed)
	case int64:
		return int(typed)
	case float32:
		return int(typed)
	case float64:
		return int(typed)
	case json.Number:
		if n, err := typed.Int64(); err == nil {
			return int(n)
		}
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(typed)); err == nil {
			return n
		}
	}
	return fallback
}

func anySliceFromAny(value any) []interface{} {
	switch typed := value.(type) {
	case []interface{}:
		out := make([]interface{}, len(typed))
		copy(out, typed)
		return out
	case []map[string]interface{}:
		out := make([]interface{}, 0, len(typed))
		for _, item := range typed {
			out = append(out, item)
		}
		return out
	default:
		return []interface{}{}
	}
}

func (a *App) rpaDesignerPausedStep(session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext, index int, reason string, resumeContext *RpaDesignerRunResumeContext) RpaDesignerStepLog {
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
			"ok":            true,
			"reason":        reason,
			"resumeContext": resumeContext,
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
			if errors.Is(stepErr, context.Canceled) || errors.Is(stepErr, context.DeadlineExceeded) || ctx.Err() != nil {
				status = "cancelled"
			} else {
				status = "failed"
			}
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
	case "execute-workflow":
		return a.rpaDesignerRunExecuteWorkflow(ctx, session, node.Config, runCtx)
	case "export-data":
		return rpaDesignerRunExportData(node.Config, runCtx)
	case "blocks-group", "block-package":
		return a.rpaDesignerRunBlocksGroup(ctx, session, node, runCtx)
	case "clipboard":
		return a.rpaDesignerRunClipboard(ctx, session, node.Config, runCtx)
	case "wait-connections":
		return rpaDesignerRunWaitConnections(ctx, node, runCtx)
	case "notification":
		return rpaDesignerRunNotification(node.Config, runCtx)
	case "parameter-prompt":
		return rpaDesignerRunParameterPrompt(ctx, node.Config, runCtx)
	case "active-tab":
		return a.rpaDesignerRunActiveTab(session)
	case "new-tab":
		return a.rpaDesignerRunNewTab(ctx, session, node.Config)
	case "switch-tab":
		return a.rpaDesignerRunSwitchTab(ctx, session, node.Config)
	case "new-window":
		return a.rpaDesignerRunNewWindow(ctx, session, node.Config)
	case "reload-tab":
		return a.rpaDesignerRunReloadTab(ctx, session)
	case "go-back":
		return a.rpaDesignerRunHistoryStep(ctx, session, -1)
	case "forward-page":
		return a.rpaDesignerRunHistoryStep(ctx, session, 1)
	case "close-tab":
		return a.rpaDesignerRunCloseTab(ctx, session, node.Config)
	case "tab-url":
		return rpaDesignerRunTabURL(session, node.Config)
	case "browser-event":
		return a.rpaDesignerRunBrowserEvent(ctx, session, node.Config)
	case "handle-dialog":
		return a.rpaDesignerRunHandleDialog(ctx, session, node.Config)
	case "handle-download":
		return a.rpaDesignerRunHandleDownload(ctx, session, node.Config, runCtx)
	case "cookie":
		return a.rpaDesignerRunCookie(ctx, session, node.Config)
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
	case "attribute-value":
		return a.rpaDesignerRunAttributeValue(ctx, session, node.Config)
	case "javascript-code":
		return a.rpaDesignerRunJavaScriptCode(ctx, session, node.Config, runCtx)
	case "trigger-event":
		return a.rpaDesignerRunTriggerEvent(ctx, session, node.Config)
	case "switch-to":
		return a.rpaDesignerRunSwitchTo(ctx, session, node.Config, runCtx)
	case "upload-file":
		return a.rpaDesignerRunUploadFile(ctx, session, node.Config)
	case "hover-element":
		return a.rpaDesignerRunHoverElement(ctx, session, node.Config)
	case "save-assets":
		return a.rpaDesignerRunSaveAssets(ctx, session, node.Config, runCtx)
	case "press-key":
		return a.rpaDesignerRunPressKey(ctx, session, node.Config)
	case "create-element":
		return a.rpaDesignerRunCreateElement(ctx, session, node.Config)
	case "webhook":
		return rpaDesignerRunHTTP(ctx, node.Config)
	case "take-screenshot":
		return rpaDesignerRunScreenshot(session, node.Config, runCtx)
	case "conditions":
		return a.rpaDesignerRunConditions(ctx, session, node.Config, runCtx)
	case "repeat-task":
		return a.rpaDesignerRunRepeatTask(ctx, node, runCtx)
	case "while-loop":
		return a.rpaDesignerRunWhileLoop(ctx, session, node.Config, runCtx)
	case "loop-data":
		return a.rpaDesignerRunLoopData(ctx, session, node, runCtx)
	case "loop-elements":
		return a.rpaDesignerRunLoopElements(ctx, session, node, runCtx)
	case "loop-breakpoint":
		return a.rpaDesignerRunLoopBreakpoint(ctx, node.Config, runCtx)
	case "insert-data":
		return rpaDesignerRunInsertData(node.Config, runCtx)
	case "delete-data":
		return rpaDesignerRunDeleteData(node.Config, runCtx)
	case "log-data":
		return rpaDesignerRunLogData(node.Config, runCtx)
	case "slice-variable":
		return rpaDesignerRunSliceVariable(node.Config, runCtx)
	case "increase-variable":
		return rpaDesignerRunIncreaseVariable(node.Config, runCtx)
	case "regex-variable":
		return rpaDesignerRunRegexVariable(node.Config, runCtx)
	case "data-mapping":
		return rpaDesignerRunDataMapping(node.Config, runCtx)
	case "sort-data":
		return rpaDesignerRunSortData(node.Config, runCtx)
	case "workflow-state":
		return rpaDesignerRunWorkflowState(node.Config, runCtx)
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

func (a *App) rpaDesignerRunExecuteWorkflow(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	workflowID := strings.TrimSpace(rpaDesignerConfigString(config, "workflowId", ""))
	if workflowID == "" {
		return nil, fmt.Errorf("执行工作流节点缺少工作流 ID")
	}
	if rpaDesignerCallStackContains(runCtx.CallStack, workflowID) {
		return nil, fmt.Errorf("检测到工作流递归调用，已阻止: %s", workflowID)
	}
	if runCtx.InlineDepth >= 5 {
		return nil, fmt.Errorf("子工作流调用深度超过限制")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	workflow, err := dao.GetWorkflow(workflowID)
	if err != nil {
		return nil, err
	}
	definition, err := parseRpaDesignerWorkflowDefinition(workflow.DefinitionJSON)
	if err != nil {
		return nil, err
	}

	childVariables := map[string]interface{}{}
	for key, value := range definition.Variables {
		childVariables[key] = value
	}
	for key, value := range rpaDesignerChildWorkflowVariables(config, runCtx) {
		childVariables[key] = value
	}
	childCtx := &rpaDesignerRunContext{
		Variables:   childVariables,
		LastOutput:  map[string]interface{}{},
		LastOK:      true,
		WorkflowID:  workflowID,
		Settings:    runCtx.Settings,
		CallStack:   append(rpaDesignerCopyStringSlice(runCtx.CallStack), workflowID),
		InlineDepth: runCtx.InlineDepth + 1,
	}
	steps, err := a.rpaDesignerRunInlineDefinition(ctx, session, definition, childCtx, "", 200)
	executeID := strings.TrimSpace(rpaDesignerConfigString(config, "executeId", ""))
	if executeID == "" {
		executeID = workflowID
	}
	childResult := map[string]interface{}{
		"workflowId": workflow.WorkflowID,
		"name":       workflow.Name,
		"executeId":  executeID,
		"variables":  childCtx.Variables,
		"table":      rpaDesignerRunTable(childCtx),
		"steps":      rpaDesignerStepSummaries(steps),
	}
	workflows := rpaDesignerWorkflowResultMap(runCtx)
	workflows[executeID] = childResult
	runCtx.Variables["__workflows"] = workflows
	output := map[string]interface{}{
		"ok":                   err == nil,
		"workflowId":           workflow.WorkflowID,
		"name":                 workflow.Name,
		"executeId":            executeID,
		"childSteps":           len(steps),
		"workflow":             childResult,
		"variable:__workflows": workflows,
	}
	if err != nil {
		output["error"] = err.Error()
		return output, err
	}
	return output, nil
}

func rpaDesignerRunExportData(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	payload, source, err := rpaDesignerExportPayload(config, runCtx)
	if err != nil {
		return nil, err
	}
	exportType := strings.TrimSpace(rpaDesignerConfigString(config, "type", "json"))
	if exportType == "" {
		exportType = "json"
	}
	text, contentType, ext, err := rpaDesignerFormatExportData(payload, exportType, config)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(rpaDesignerConfigString(config, "name", "unnamed"))
	if name == "" {
		name = "unnamed"
	}
	filename := rpaDesignerSafeFilename(name)
	if !strings.HasSuffix(strings.ToLower(filename), ext) {
		filename += ext
	}
	output := map[string]interface{}{
		"ok":          true,
		"source":      source,
		"type":        exportType,
		"filename":    filename,
		"contentType": contentType,
		"bytes":       len([]byte(text)),
		"data":        text,
		"dataBase64":  base64.StdEncoding.EncodeToString([]byte(text)),
		"saved":       false,
		"message":     "Designer 试运行已生成导出内容；真实落盘策略放到 Phase 6 设置/存储中处理",
	}
	if variableName := strings.TrimSpace(rpaDesignerConfigString(config, "assignVariableName", "")); variableName != "" {
		output["variable:"+variableName] = text
	}
	return output, nil
}

func (a *App) rpaDesignerRunBlocksGroup(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if runCtx.InlineDepth >= 5 {
		return nil, fmt.Errorf("模块组嵌套深度超过限制")
	}
	definition, packageMeta, err := a.rpaDesignerResolveBlocksGroupDefinition(node.Config, runCtx)
	if err != nil {
		return nil, err
	}
	if len(definition.Nodes) == 0 {
		return map[string]interface{}{
			"ok":      true,
			"message": "模块组为空，已透传上一个节点输出",
			"value":   cloneInterfaceMap(runCtx.LastOutput),
		}, nil
	}
	groupCtx := &rpaDesignerRunContext{
		Variables:   runCtx.Variables,
		LastOutput:  cloneInterfaceMap(runCtx.LastOutput),
		LastOK:      runCtx.LastOK,
		WorkflowID:  runCtx.WorkflowID,
		Settings:    runCtx.Settings,
		CallStack:   rpaDesignerCopyStringSlice(runCtx.CallStack),
		InlineDepth: runCtx.InlineDepth + 1,
	}
	steps, err := a.rpaDesignerRunInlineDefinition(ctx, session, definition, groupCtx, "", 100)
	runCtx.LastOutput = groupCtx.LastOutput
	runCtx.LastOK = groupCtx.LastOK
	output := map[string]interface{}{
		"ok":         err == nil,
		"groupSteps": len(steps),
		"steps":      rpaDesignerStepSummaries(steps),
		"value":      cloneInterfaceMap(groupCtx.LastOutput),
	}
	for key, value := range packageMeta {
		output[key] = value
	}
	if err != nil {
		output["error"] = err.Error()
		return output, err
	}
	return output, nil
}

func (a *App) rpaDesignerResolveBlocksGroupDefinition(config map[string]any, runCtx *rpaDesignerRunContext) (rpaDesignerWorkflowDefinition, map[string]interface{}, error) {
	packageID := strings.TrimSpace(firstNonEmptyString(config["packageId"], config["packageID"], config["package"]))
	if packageID == "" {
		return rpaDesignerBlocksGroupDefinition(config), map[string]interface{}{"source": "inline"}, nil
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return rpaDesignerWorkflowDefinition{}, nil, err
	}
	pkg, err := dao.GetDesignerPackage(packageID)
	if err != nil {
		return rpaDesignerWorkflowDefinition{}, nil, fmt.Errorf("读取 Designer 包失败: %w", err)
	}
	workflowID := ""
	if runCtx != nil {
		workflowID = strings.TrimSpace(runCtx.WorkflowID)
	}
	if workflowID != "" && strings.TrimSpace(pkg.WorkflowID) != workflowID {
		return rpaDesignerWorkflowDefinition{}, nil, fmt.Errorf("Designer 包不属于当前工作流: %s", packageID)
	}
	definition, err := parseRpaDesignerWorkflowDefinition(pkg.DefinitionJSON)
	if err != nil {
		return rpaDesignerWorkflowDefinition{}, nil, fmt.Errorf("Designer 包 definition 无效: %w", err)
	}
	return definition, map[string]interface{}{
		"source":      "package",
		"packageId":   pkg.PackageID,
		"packageName": pkg.Name,
		"packageType": pkg.PackageType,
	}, nil
}

func (a *App) rpaDesignerRunClipboard(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	action := strings.TrimSpace(firstNonEmptyString(config["type"], config["action"]))
	if action == "" {
		action = "get"
	}
	switch action {
	case "insert", "set", "copy":
		text := ""
		if rpaDesignerConfigBool(config, "copySelectedText", false) && session != nil && strings.TrimSpace(session.Target.WebSocketURL) != "" {
			if value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, `(() => String(window.getSelection ? window.getSelection().toString() : ""))()`, false); err == nil {
				text = stringFromAny(value)
			}
		}
		if text == "" {
			text = rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(firstNonEmptyString(config["dataToCopy"], config["text"], config["value"]), runCtx))
		}
		rpaDesignerSetRuntimeValue(runCtx, "__clipboard", text)
		if session != nil && strings.TrimSpace(session.Target.WebSocketURL) != "" {
			_, _ = rpaDesignerEvaluateValue(session.Target.WebSocketURL, fmt.Sprintf(`(async () => {
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(%s);
      return true;
    }
  } catch (_) {}
  return false;
})()`, rpaDesignerJSONLiteral(text)), true)
		}
		return map[string]interface{}{"ok": true, "action": "insert", "data": text, "value": text, "variable:__clipboard": text}, nil
	default:
		text := rpaDesignerConditionComparableString(runCtx.Variables["__clipboard"])
		if session != nil && strings.TrimSpace(session.Target.WebSocketURL) != "" {
			if value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, `(async () => {
  try {
    if (navigator.clipboard && navigator.clipboard.readText) return await navigator.clipboard.readText();
  } catch (_) {}
  return "";
})()`, true); err == nil && strings.TrimSpace(stringFromAny(value)) != "" {
				text = stringFromAny(value)
				rpaDesignerSetRuntimeValue(runCtx, "__clipboard", text)
			}
		}
		output := map[string]interface{}{"ok": true, "action": "get", "data": text, "value": text}
		if rpaDesignerConfigBool(config, "assignVariable", false) {
			if variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", "")); variableName != "" {
				output["variable:"+variableName] = text
			}
		}
		if rpaDesignerConfigBool(config, "saveData", false) {
			column := strings.TrimSpace(rpaDesignerConfigString(config, "dataColumn", "clipboard"))
			if column == "" {
				column = "clipboard"
			}
			table := rpaDesignerRunTable(runCtx)
			table = append(table, map[string]interface{}{column: text})
			output["variable:__table"] = table
			output["tableRows"] = len(table)
		}
		return output, nil
	}
}

func rpaDesignerRunWaitConnections(ctx context.Context, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	state := rpaDesignerWaitConnectionState(runCtx)
	nodeID := strings.TrimSpace(node.ID)
	if nodeID == "" {
		nodeID = strings.TrimSpace(rpaDesignerConfigString(node.Config, "id", "wait-connections"))
	}
	state[nodeID] = map[string]interface{}{
		"arrivedAt":    time.Now().Format(time.RFC3339Nano),
		"specificFlow": rpaDesignerConfigBool(node.Config, "specificFlow", false),
		"flowBlockId":  rpaDesignerConfigString(node.Config, "flowBlockId", ""),
	}
	runCtx.Variables["__waitConnections"] = state
	return map[string]interface{}{
		"ok":                          true,
		"nodeId":                      nodeID,
		"timeout":                     rpaDesignerConfigInt(node.Config, "timeout", 10000),
		"designerSingleWorkerBarrier": true,
		"variable:__waitConnections":  state,
		"message":                     "Designer 单线程试运行已记录连接到达；多分支并行等待在真实并发 runner 中完善",
	}, nil
}

func rpaDesignerRunNotification(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	title := rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(rpaDesignerConfigString(config, "title", "通知"), runCtx))
	message := rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(rpaDesignerConfigString(config, "message", ""), runCtx))
	notification := map[string]interface{}{
		"title":     title,
		"message":   message,
		"iconUrl":   rpaDesignerConfigString(config, "iconUrl", ""),
		"imageUrl":  rpaDesignerConfigString(config, "imageUrl", ""),
		"createdAt": time.Now().Format(time.RFC3339Nano),
	}
	items := rpaDesignerNotificationList(runCtx)
	items = append(items, notification)
	runCtx.Variables["__notifications"] = items
	return map[string]interface{}{
		"ok":                       true,
		"notification":             notification,
		"variable:__notifications": items,
		"message":                  "Designer 试运行已记录通知；系统级通知权限和展示放到后续设置中处理",
	}, nil
}

func rpaDesignerRunParameterPrompt(ctx context.Context, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	parameters := rpaDesignerMapList(config["parameters"])
	assigned := map[string]interface{}{}
	for _, parameter := range parameters {
		name := strings.TrimSpace(firstNonEmptyString(parameter["name"], parameter["variableName"], parameter["key"], parameter["id"]))
		if name == "" {
			continue
		}
		rawValue := rpaDesignerRenderConditionTemplate(rpaDesignerFirstConfiguredValue(parameter["defaultValue"], parameter["value"]), runCtx)
		if parsed, err := rpaDesignerTypedConditionValue(rawValue); err == nil {
			rawValue = parsed
		}
		assigned[name] = rawValue
		runCtx.Variables[name] = rawValue
	}
	output := map[string]interface{}{
		"ok":         true,
		"mode":       "default-values",
		"timeout":    rpaDesignerConfigInt(config, "timeout", 60000),
		"parameters": assigned,
		"message":    "Designer 后端试运行暂不弹出参数窗口，已使用参数默认值写入变量",
	}
	for key, value := range assigned {
		output["variable:"+key] = value
	}
	return output, nil
}

func rpaDesignerRunWorkflowState(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	action := strings.TrimSpace(rpaDesignerConfigString(config, "type", rpaDesignerConfigString(config, "action", "stop-current")))
	if action == "" {
		action = "stop-current"
	}
	output := map[string]interface{}{
		"ok":     true,
		"state":  action,
		"action": action,
	}
	switch action {
	case "stop-current":
		output["stopWorkflow"] = true
		if rpaDesignerConfigBool(config, "throwError", false) {
			message := strings.TrimSpace(rpaDesignerConfigString(config, "errorMessage", "Workflow stopped manually"))
			output["ok"] = false
			output["error"] = message
			return output, fmt.Errorf("%s", message)
		}
	case "stop-all":
		if !rpaDesignerConfigBool(config, "exceptCurrent", false) {
			output["stopWorkflow"] = true
		}
		output["message"] = "Designer MVP 仅能影响当前试运行；停止其他运行实例放到真实 runner 阶段"
	case "stop-specific":
		targets := rpaDesignerStringSliceFromAny(config["workflowsToStop"])
		output["workflowsToStop"] = targets
		if rpaDesignerCallStackContains(targets, runCtx.WorkflowID) {
			output["stopWorkflow"] = true
		}
		output["message"] = "Designer MVP 已记录指定停止目标；跨运行状态控制放到真实 runner 阶段"
	default:
		output["message"] = "未知工作流状态动作，已作为普通成功节点处理"
	}
	return output, nil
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

func (a *App) rpaDesignerRunSwitchTab(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	targets, err := pageWebSocketTargets(session.DebugPort)
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("没有可切换的标签页")
	}
	activeIndex, activeTarget := activeWindowSyncTarget(targets)
	target, targetIndex, err := rpaDesignerFindTabTarget(targets, activeIndex, config)
	if err != nil {
		return nil, err
	}
	created := false
	if strings.TrimSpace(target.Id) == "" && rpaDesignerConfigBool(config, "createIfNoMatch", false) {
		rawURL := firstNonEmptyString(config["url"], config["matchPattern"])
		targetURL := normalizeRpaDesignerURL(rawURL)
		target, err = createWindowSyncTarget(session.DebugPort, targetURL)
		if err != nil {
			return nil, err
		}
		created = true
		targets, _ = pageWebSocketTargets(session.DebugPort)
		for index, item := range targets {
			if item.Id == target.Id {
				targetIndex = index
				break
			}
		}
	}
	if strings.TrimSpace(target.Id) == "" {
		return nil, fmt.Errorf("未找到匹配的标签页")
	}
	activate := rpaDesignerConfigBool(config, "activeTab", true)
	if activate {
		if err := activateWindowSyncTarget(session.DebugPort, target); err != nil {
			return nil, err
		}
		session.Target = target
		session.TargetURL = target.Url
		storeRpaDesignerSession(*session)
	}
	return map[string]interface{}{
		"ok":               true,
		"targetId":         target.Id,
		"targetIndex":      targetIndex,
		"url":              target.Url,
		"title":            target.Title,
		"created":          created,
		"active":           activate,
		"previousTargetId": activeTarget.Id,
	}, nil
}

func (a *App) rpaDesignerRunNewWindow(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rawURL := rpaDesignerConfigString(config, "url", "about:blank")
	targetURL := normalizeRpaDesignerURL(rawURL)
	if strings.TrimSpace(rawURL) == "" {
		targetURL = "about:blank"
	}
	params := map[string]any{
		"url":       targetURL,
		"newWindow": true,
	}
	if left := rpaDesignerConfigInt(config, "left", 0); left > 0 {
		params["left"] = left
	}
	if top := rpaDesignerConfigInt(config, "top", 0); top > 0 {
		params["top"] = top
	}
	if width := rpaDesignerConfigInt(config, "width", 0); width > 0 {
		params["width"] = width
	}
	if height := rpaDesignerConfigInt(config, "height", 0); height > 0 {
		params["height"] = height
	}
	windowState := strings.TrimSpace(rpaDesignerConfigString(config, "windowState", "normal"))
	if windowState != "" && windowState != "normal" {
		params["windowState"] = windowState
	}
	var browserContextID string
	if rpaDesignerConfigBool(config, "incognito", false) {
		contextResult, err := cdpBrowserCallResult(session.DebugPort, "Target.createBrowserContext", map[string]any{"disposeOnDetach": false})
		if err != nil {
			return nil, err
		}
		browserContextID = stringFromAny(contextResult["browserContextId"])
		if browserContextID != "" {
			params["browserContextId"] = browserContextID
		}
	}
	created, err := cdpBrowserCallResult(session.DebugPort, "Target.createTarget", params)
	if err != nil {
		return nil, err
	}
	invalidatePageWebSocketTargets(session.DebugPort)
	targetID := stringFromAny(created["targetId"])
	target, err := rpaDesignerTargetByID(session.DebugPort, targetID, targetURL)
	if err != nil {
		return nil, err
	}
	if err := activateWindowSyncTarget(session.DebugPort, target); err != nil {
		return nil, err
	}
	session.Target = target
	session.TargetURL = target.Url
	storeRpaDesignerSession(*session)
	return map[string]interface{}{
		"ok":               true,
		"targetId":         target.Id,
		"url":              target.Url,
		"title":            target.Title,
		"newWindow":        true,
		"windowState":      windowState,
		"incognito":        rpaDesignerConfigBool(config, "incognito", false),
		"browserContextId": browserContextID,
	}, nil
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

func (a *App) rpaDesignerRunCloseTab(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	targets, err := pageWebSocketTargets(session.DebugPort)
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("没有可关闭的标签页或窗口")
	}
	closeType := strings.TrimSpace(rpaDesignerConfigString(config, "closeType", "tab"))
	toClose := []windowSyncTarget{}
	if closeType == "window" && rpaDesignerConfigBool(config, "allWindows", false) {
		toClose = append(toClose, targets...)
	} else if closeType == "window" {
		toClose = append(toClose, session.Target)
	} else if rpaDesignerConfigBool(config, "activeTab", true) {
		toClose = append(toClose, session.Target)
	} else {
		pattern := strings.TrimSpace(rpaDesignerConfigString(config, "url", ""))
		for _, target := range targets {
			if rpaDesignerURLMatchesFilter(target.Url, pattern) {
				toClose = append(toClose, target)
			}
		}
	}
	if len(toClose) == 0 {
		return nil, fmt.Errorf("未找到需要关闭的目标")
	}
	if len(toClose) >= len(targets) {
		if _, err := createWindowSyncTarget(session.DebugPort, "about:blank"); err != nil {
			return nil, err
		}
	}
	closedIDs := make([]string, 0, len(toClose))
	for _, target := range toClose {
		if strings.TrimSpace(target.Id) == "" {
			continue
		}
		if err := closeWindowSyncTarget(session.DebugPort, target.Id); err != nil {
			return nil, err
		}
		closedIDs = append(closedIDs, target.Id)
	}
	next, nextErr := a.ensureRpaDesignerInjectableTarget(*session)
	if nextErr == nil {
		*session = next
	}
	return map[string]interface{}{
		"ok":        true,
		"closeType": closeType,
		"closed":    len(closedIDs),
		"targetIds": closedIDs,
		"nextUrl":   session.Target.Url,
	}, nil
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

func (a *App) rpaDesignerRunBrowserEvent(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	eventName := strings.TrimSpace(rpaDesignerConfigString(config, "eventName", "tab:loaded"))
	timeoutMS := rpaDesignerConfigInt(config, "timeout", 10000)
	if timeoutMS <= 0 {
		timeoutMS = 10000
	}
	startTargets, _ := pageWebSocketTargets(session.DebugPort)
	startIDs := rpaDesignerTargetIDSet(startTargets)
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		switch eventName {
		case "tab:loaded":
			target, err := a.rpaDesignerBrowserEventLoadedTarget(ctx, session, config)
			if err == nil && strings.TrimSpace(target.Id) != "" {
				return map[string]interface{}{"ok": true, "eventName": eventName, "targetId": target.Id, "url": target.Url, "title": target.Title}, nil
			}
		case "tab:create", "window:create":
			targets, err := pageWebSocketTargets(session.DebugPort)
			if err == nil {
				for _, target := range targets {
					if startIDs[target.Id] {
						continue
					}
					filter := strings.TrimSpace(rpaDesignerConfigString(config, "tabUrl", ""))
					if filter != "" && !rpaDesignerURLMatchesFilter(target.Url, filter) && !rpaDesignerTextMatchesFilter(target.Url, filter) {
						continue
					}
					if rpaDesignerConfigBool(config, "setAsActiveTab", true) {
						_ = activateWindowSyncTarget(session.DebugPort, target)
						session.Target = target
						session.TargetURL = target.Url
						storeRpaDesignerSession(*session)
					}
					return map[string]interface{}{"ok": true, "eventName": eventName, "targetId": target.Id, "url": target.Url, "title": target.Title}, nil
				}
			}
		case "tab:close", "window:close":
			targets, err := pageWebSocketTargets(session.DebugPort)
			if err == nil && len(targets) < len(startTargets) {
				return map[string]interface{}{"ok": true, "eventName": eventName, "previousCount": len(startTargets), "currentCount": len(targets)}, nil
			}
			if err == nil {
				currentIDs := rpaDesignerTargetIDSet(targets)
				for id := range startIDs {
					if !currentIDs[id] {
						return map[string]interface{}{"ok": true, "eventName": eventName, "closedTargetId": id}, nil
					}
				}
			}
		default:
			return nil, fmt.Errorf("暂不支持的浏览器事件: %s", eventName)
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("等待浏览器事件超时: %s", eventName)
		}
		if err := rpaDesignerSleep(ctx, 200); err != nil {
			return nil, err
		}
	}
}

func (a *App) rpaDesignerBrowserEventLoadedTarget(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (windowSyncTarget, error) {
	if rpaDesignerConfigBool(config, "activeTabLoaded", true) {
		if err := rpaDesignerWaitForPageReady(ctx, session.Target.WebSocketURL, 250); err != nil {
			return windowSyncTarget{}, err
		}
		return session.Target, nil
	}
	pattern := strings.TrimSpace(rpaDesignerConfigString(config, "tabLoadedUrl", ""))
	targets, err := pageWebSocketTargets(session.DebugPort)
	if err != nil {
		return windowSyncTarget{}, err
	}
	for _, target := range targets {
		if pattern != "" && !rpaDesignerURLMatchesFilter(target.Url, pattern) {
			continue
		}
		if err := rpaDesignerWaitForPageReady(ctx, target.WebSocketURL, 250); err == nil {
			return target, nil
		}
	}
	return windowSyncTarget{}, fmt.Errorf("未找到已加载标签页")
}

func (a *App) rpaDesignerRunHandleDialog(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := cdpCallWebSocket(session.Target.WebSocketURL, "Page.enable", nil); err != nil {
		return nil, err
	}
	script := rpaDesignerHandleDialogExpression(config)
	if _, err := cdpCallWebSocket(session.Target.WebSocketURL, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": script}); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, script, true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "处理对话框失败"))
	}
	output["mode"] = "override-js-dialogs"
	output["message"] = "已在当前页面和后续新文档中注册 JS 对话框处理器"
	return output, nil
}

func (a *App) rpaDesignerRunHandleDownload(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	saveMode := rpaDesignerSettingString(runCtx, "downloadSaveMode", "browser-default")
	if saveMode != "workflow-downloads" {
		return map[string]interface{}{
			"ok":          true,
			"saveMode":    saveMode,
			"waited":      false,
			"saved":       false,
			"message":     "当前设置使用浏览器默认下载策略；如需等待文件、重命名或输出路径，请在 Designer 设置中选择工作流下载目录。",
			"browserMode": "default",
		}, nil
	}
	downloadDir, err := rpaDesignerDownloadDir()
	if err != nil {
		return nil, err
	}
	before := rpaDesignerDownloadSnapshot(downloadDir)
	if _, err := cdpBrowserCallResult(session.DebugPort, "Browser.setDownloadBehavior", map[string]any{
		"behavior":      "allow",
		"downloadPath":  downloadDir,
		"eventsEnabled": true,
	}); err != nil {
		if _, pageErr := cdpCallWebSocket(session.Target.WebSocketURL, "Page.setDownloadBehavior", map[string]any{
			"behavior":     "allow",
			"downloadPath": downloadDir,
		}); pageErr != nil {
			return nil, err
		}
	}
	output := map[string]interface{}{
		"ok":          true,
		"saveMode":    saveMode,
		"downloadDir": downloadDir,
		"waited":      false,
		"saved":       false,
	}
	if !rpaDesignerConfigBool(config, "waitForDownload", true) {
		output["message"] = "已设置下载目录，未等待文件完成"
		return output, nil
	}
	timeoutMS := rpaDesignerConfigInt(config, "timeout", 20000)
	if timeoutMS <= 0 {
		timeoutMS = 20000
	}
	path, err := rpaDesignerWaitDownloadedFile(ctx, downloadDir, before, timeoutMS)
	if err != nil {
		return output, err
	}
	finalPath := path
	if filename := strings.TrimSpace(rpaDesignerConfigString(config, "filename", "")); filename != "" {
		renamed, renameErr := rpaDesignerRenameDownloadedFile(path, filename, rpaDesignerConfigString(config, "onConflict", "uniquify"))
		if renameErr != nil {
			return output, renameErr
		}
		finalPath = renamed
	}
	output["waited"] = true
	output["saved"] = true
	output["filePath"] = finalPath
	output["filename"] = filepath.Base(finalPath)
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		output["variable:"+variableName] = finalPath
	}
	return output, nil
}

func (a *App) rpaDesignerRunCookie(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cookieType := strings.TrimSpace(rpaDesignerConfigString(config, "type", "get"))
	params, err := rpaDesignerCookieParams(session, config)
	if err != nil {
		return nil, err
	}
	switch cookieType {
	case "get":
		return rpaDesignerRunCookieGet(session, config, params)
	case "set":
		result, err := cdpCallWebSocket(session.Target.WebSocketURL, "Network.setCookie", params)
		if err != nil {
			return nil, err
		}
		success := boolFromAny(result["success"])
		if !success {
			return map[string]interface{}{"ok": false, "params": params}, fmt.Errorf("Cookie 设置失败")
		}
		return map[string]interface{}{"ok": true, "action": "set", "params": params}, nil
	case "remove":
		if _, err := cdpCallWebSocket(session.Target.WebSocketURL, "Network.deleteCookies", params); err != nil {
			return nil, err
		}
		return map[string]interface{}{"ok": true, "action": "remove", "params": params}, nil
	default:
		return nil, fmt.Errorf("暂不支持的 Cookie 操作: %s", cookieType)
	}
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

func (a *App) rpaDesignerRunAttributeValue(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.Target.WebSocketURL, config); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerAttributeValueExpression(config), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "属性值操作失败"))
	}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" && output["value"] != nil {
		output["variable:"+variableName] = output["value"]
	}
	return output, nil
}

func (a *App) rpaDesignerRunJavaScriptCode(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	payload := map[string]any{
		"code":      rpaDesignerConfigString(config, "code", ""),
		"context":   rpaDesignerConfigString(config, "context", "website"),
		"variables": map[string]interface{}{},
		"last":      map[string]interface{}{},
	}
	if runCtx != nil {
		payload["variables"] = runCtx.Variables
		payload["last"] = runCtx.LastOutput
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerJavaScriptCodeExpression(payload), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "JavaScript 代码执行失败"))
	}
	for key, val := range rpaDesignerOptionalMapFromAny(output["assignedVariables"]) {
		if strings.TrimSpace(key) != "" {
			output["variable:"+key] = val
		}
	}
	return output, nil
}

func (a *App) rpaDesignerRunTriggerEvent(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.Target.WebSocketURL, config); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerTriggerEventExpression(config), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "触发事件失败"))
	}
	return output, nil
}

func (a *App) rpaDesignerRunSwitchTo(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	windowType := strings.TrimSpace(rpaDesignerConfigString(config, "windowType", "main-window"))
	if windowType == "" || windowType == "main-window" {
		output := map[string]interface{}{
			"ok":                               true,
			"windowType":                       "main-window",
			"message":                          "已切回主页面上下文",
			"variable:__lemonRpaFrameSelector": "",
		}
		return output, nil
	}
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.Target.WebSocketURL, config); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerSwitchToExpression(config), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "切换框架失败"))
	}
	selector := strings.TrimSpace(rpaDesignerConfigString(config, "selector", ""))
	output["variable:__lemonRpaFrameSelector"] = selector
	output["frameAwareRunner"] = false
	output["message"] = "已识别 iframe 并记录上下文；跨 iframe 内部执行将在 frame-aware runner 阶段继续增强"
	if runCtx != nil && runCtx.Variables != nil {
		runCtx.Variables["__lemonRpaFrameSelector"] = selector
	}
	return output, nil
}

func (a *App) rpaDesignerRunUploadFile(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.Target.WebSocketURL, config); err != nil {
		return nil, err
	}
	files, err := rpaDesignerFilePathsFromConfig(config)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("上传文件节点未配置文件路径")
	}
	marker := fmt.Sprintf("lemon-rpa-upload-%d", time.Now().UnixNano())
	markConfig := cloneAnyMap(config)
	markConfig["__uploadMarker"] = marker
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerUploadFileMarkExpression(markConfig), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "上传文件元素定位失败"))
	}
	nodeID, err := rpaDesignerNodeIDForSelector(session.Target.WebSocketURL, fmt.Sprintf(`[data-lemon-rpa-upload="%s"]`, marker))
	if err != nil {
		return nil, err
	}
	if _, err := cdpCallWebSocket(session.Target.WebSocketURL, "DOM.setFileInputFiles", map[string]any{
		"nodeId": nodeID,
		"files":  files,
	}); err != nil {
		return nil, err
	}
	_, _ = rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerUploadFileAfterExpression(marker), true)
	output["ok"] = true
	output["files"] = files
	output["fileCount"] = len(files)
	return output, nil
}

func (a *App) rpaDesignerRunHoverElement(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.Target.WebSocketURL, config); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerHoverElementExpression(config), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "悬停元素失败"))
	}
	return output, nil
}

func (a *App) rpaDesignerRunSaveAssets(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if strings.TrimSpace(rpaDesignerConfigString(config, "type", "element")) != "url" {
		if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.Target.WebSocketURL, config); err != nil {
			return nil, err
		}
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerSaveAssetsExpression(config), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "保存资源定位失败"))
	}
	resourceURL := strings.TrimSpace(stringFromAny(output["url"]))
	if resourceURL == "" {
		return nil, fmt.Errorf("保存资源节点没有解析到资源 URL")
	}
	asset, err := rpaDesignerFetchAsset(ctx, resourceURL)
	if err != nil {
		return nil, err
	}
	for key, val := range asset {
		output[key] = val
	}
	output["saveMode"] = rpaDesignerSettingString(runCtx, "downloadSaveMode", "browser-default")
	if output["saveMode"] == "workflow-downloads" {
		fileName := strings.TrimSpace(rpaDesignerConfigString(config, "filename", ""))
		if fileName == "" {
			fileName = rpaDesignerFilenameFromURL(resourceURL, "asset")
		}
		savedPath, saveErr := rpaDesignerWriteBase64DownloadFile(stringFromAny(asset["dataBase64"]), fileName, stringFromAny(asset["contentType"]), rpaDesignerConfigString(config, "onConflict", "uniquify"))
		if saveErr != nil {
			return output, saveErr
		}
		output["savedToFile"] = true
		output["filePath"] = savedPath
		output["filename"] = filepath.Base(savedPath)
	}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		output["variable:"+variableName] = asset["dataBase64"]
	}
	return output, nil
}

func (a *App) rpaDesignerRunPressKey(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.Target.WebSocketURL, config); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerFocusExpression(config), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "按键目标聚焦失败"))
	}
	sequences := rpaDesignerKeySequencesFromConfig(config)
	if len(sequences) == 0 {
		return nil, fmt.Errorf("按键节点未配置按键")
	}
	pressMS := rpaDesignerConfigInt(config, "pressTime", 0)
	for _, sequence := range sequences {
		stroke, ok := rpaDesignerParseKeySequence(sequence)
		if !ok {
			return nil, fmt.Errorf("无法识别按键: %s", sequence)
		}
		if err := rpaDesignerDispatchKey(ctx, session.Target.WebSocketURL, stroke, pressMS); err != nil {
			return nil, err
		}
	}
	output["ok"] = true
	output["keys"] = sequences
	output["pressTime"] = pressMS
	return output, nil
}

func (a *App) rpaDesignerRunCreateElement(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) (map[string]interface{}, error) {
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.Target.WebSocketURL, config); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerCreateElementExpression(config), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "创建元素失败"))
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

func rpaDesignerRunScreenshot(session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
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
		"saveMode":    rpaDesignerSettingString(runCtx, "screenshotSaveMode", "step-output"),
		"base64Bytes": len(data),
		"preview":     rpaDesignerTruncate(data, 120),
	}
	if output["saveMode"] == "downloads" {
		name := strings.TrimSpace(rpaDesignerConfigString(config, "fileName", ""))
		if name == "" {
			name = fmt.Sprintf("screenshot-%d", time.Now().UnixNano())
		}
		ext := "." + format
		if format == "jpeg" {
			ext = ".jpg"
		}
		if !strings.HasSuffix(strings.ToLower(name), ext) {
			name += ext
		}
		savedPath, saveErr := rpaDesignerWriteBase64DownloadFile(data, name, "image/"+format, rpaDesignerConfigString(config, "onConflict", "uniquify"))
		if saveErr != nil {
			return output, saveErr
		}
		output["savedToFile"] = true
		output["filePath"] = savedPath
		output["filename"] = filepath.Base(savedPath)
		delete(output, "preview")
	} else {
		output["savedToFile"] = false
	}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		output["variable:"+variableName] = data
	}
	return output, nil
}

func (a *App) rpaDesignerRunConditions(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	expression := strings.TrimSpace(rpaDesignerConfigString(config, "expression", ""))
	if expression != "" {
		ok, err := a.rpaDesignerEvaluateExpression(ctx, session, expression, runCtx)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"ok": true, "conditionMet": ok, "expression": expression}, nil
	}

	result, err := a.rpaDesignerEvaluateConditionsWithRetry(ctx, session, config, runCtx)
	if err != nil {
		return nil, err
	}
	output := map[string]interface{}{
		"ok":             true,
		"conditionMet":   result.Match,
		"attempts":       result.Attempts,
		"retryEnabled":   result.RetryEnabled,
		"retryCount":     result.RetryCount,
		"retryTimeoutMs": result.RetryTimeoutMS,
		"details":        result.Details,
	}
	if result.Match {
		output["matchedPathIndex"] = result.PathIndex
		output["matchedPathId"] = result.PathID
		output["matchedPathName"] = result.PathName
	}
	return output, nil
}

func (a *App) rpaDesignerRunWhileLoop(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	result, err := a.rpaDesignerEvaluateConditionGroups(ctx, session, config["conditions"], runCtx)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"ok":           true,
		"conditionMet": result.Match,
		"details":      result.Details,
	}, nil
}

func (a *App) rpaDesignerRunRepeatTask(ctx context.Context, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	limit := rpaDesignerConfigInt(node.Config, "repeatFor", 1)
	if limit < 0 {
		limit = 0
	}
	loopID := strings.TrimSpace(rpaDesignerConfigString(node.Config, "loopId", ""))
	if loopID == "" {
		loopID = "repeat:" + strings.TrimSpace(node.ID)
	}
	state := rpaDesignerLoopState(runCtx, loopID)
	index := intFromAny(state["index"])
	conditionMet := index < limit
	output := map[string]interface{}{
		"ok":           true,
		"loopId":       loopID,
		"index":        index,
		"iteration":    index + 1,
		"repeatFor":    limit,
		"conditionMet": conditionMet,
	}
	if conditionMet {
		state["index"] = index + 1
		rpaDesignerPutLoopState(runCtx, loopID, state)
		output["variable:"+loopID] = index + 1
	} else {
		rpaDesignerClearLoopState(runCtx, loopID)
	}
	return output, nil
}

func (a *App) rpaDesignerRunLoopData(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	loopID := rpaDesignerLoopID(node)
	state := rpaDesignerLoopState(runCtx, loopID)
	items, err := a.rpaDesignerLoopDataItems(ctx, session, node.Config, runCtx)
	if err != nil {
		return nil, err
	}
	items = rpaDesignerApplyLoopBounds(items, node.Config)
	index := intFromAny(state["index"])
	conditionMet := index >= 0 && index < len(items)
	output := map[string]interface{}{
		"ok":           true,
		"loopId":       loopID,
		"index":        index,
		"iteration":    index + 1,
		"count":        len(items),
		"conditionMet": conditionMet,
	}
	if !conditionMet {
		rpaDesignerClearLoopState(runCtx, loopID)
		return output, nil
	}
	item := items[index]
	state["index"] = index + 1
	state["count"] = len(items)
	state["current"] = item
	rpaDesignerPutLoopState(runCtx, loopID, state)
	output["item"] = item
	output["value"] = item
	output["hasNext"] = index+1 < len(items)
	output["variable:"+loopID] = item
	output["variable:"+loopID+"Index"] = index
	return output, nil
}

func (a *App) rpaDesignerRunLoopElements(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.Target.WebSocketURL, node.Config); err != nil {
		return nil, err
	}
	loopID := rpaDesignerLoopID(node)
	state := rpaDesignerLoopState(runCtx, loopID)
	items, err := a.rpaDesignerLoopElementItems(ctx, session, node.Config)
	if err != nil {
		return nil, err
	}
	items = rpaDesignerApplyLoopBounds(items, node.Config)
	index := intFromAny(state["index"])
	conditionMet := index >= 0 && index < len(items)
	output := map[string]interface{}{
		"ok":           true,
		"loopId":       loopID,
		"index":        index,
		"iteration":    index + 1,
		"count":        len(items),
		"conditionMet": conditionMet,
	}
	if !conditionMet {
		rpaDesignerClearLoopState(runCtx, loopID)
		return output, nil
	}
	item := items[index]
	state["index"] = index + 1
	state["count"] = len(items)
	state["current"] = item
	rpaDesignerPutLoopState(runCtx, loopID, state)
	output["element"] = item
	output["value"] = item
	output["hasNext"] = index+1 < len(items)
	output["variable:"+loopID] = item
	output["variable:"+loopID+"Index"] = index
	return output, nil
}

func (a *App) rpaDesignerRunLoopBreakpoint(ctx context.Context, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	loopID := strings.TrimSpace(rpaDesignerConfigString(config, "loopId", ""))
	if loopID == "" {
		loopID = rpaDesignerLastLoopID(runCtx)
	}
	state := rpaDesignerLoopState(runCtx, loopID)
	index := intFromAny(state["index"])
	count := intFromAny(state["count"])
	hasNext := loopID != "" && index < count
	if rpaDesignerConfigBool(config, "clearLoop", false) || !hasNext {
		rpaDesignerClearLoopState(runCtx, loopID)
	}
	return map[string]interface{}{
		"ok":           true,
		"loopId":       loopID,
		"index":        index,
		"count":        count,
		"conditionMet": hasNext,
		"hasNext":      hasNext,
	}, nil
}

func rpaDesignerRunInsertData(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	items := rpaDesignerMapList(config["dataList"])
	output := map[string]interface{}{"ok": true, "inserted": len(items)}
	row := map[string]interface{}{}
	variableNames := []string{}
	for _, item := range items {
		itemType := strings.TrimSpace(stringFromAny(item["type"]))
		name := strings.TrimSpace(firstNonEmptyString(item["name"], item["variableName"], item["columnId"]))
		value, err := rpaDesignerDataInputValue(item, runCtx)
		if err != nil {
			return nil, err
		}
		if itemType == "variable" {
			if name == "" {
				return nil, fmt.Errorf("插入变量数据缺少变量名")
			}
			runCtx.Variables[name] = value
			output["variable:"+name] = value
			variableNames = append(variableNames, name)
			continue
		}
		if name == "" {
			name = fmt.Sprintf("column_%d", len(row)+1)
		}
		row[name] = value
	}
	if len(row) > 0 {
		table := rpaDesignerRunTable(runCtx)
		table = append(table, row)
		rpaDesignerSetRunTable(runCtx, table)
		output["row"] = row
		output["tableRows"] = len(table)
		output["variable:__table"] = table
	}
	output["variables"] = variableNames
	return output, nil
}

func rpaDesignerRunDeleteData(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	items := rpaDesignerMapList(config["deleteList"])
	output := map[string]interface{}{"ok": true, "deleted": len(items)}
	deletedVariables := []string{}
	deletedColumns := []string{}
	for _, item := range items {
		itemType := strings.TrimSpace(stringFromAny(item["type"]))
		if itemType == "variable" {
			name := strings.TrimSpace(firstNonEmptyString(item["variableName"], item["name"]))
			if name != "" {
				delete(runCtx.Variables, name)
				deletedVariables = append(deletedVariables, name)
			}
			continue
		}
		columnID := strings.TrimSpace(firstNonEmptyString(item["columnId"], item["name"]))
		if columnID == "[all]" || columnID == "" {
			rpaDesignerSetRunTable(runCtx, []map[string]interface{}{})
			deletedColumns = append(deletedColumns, "[all]")
			continue
		}
		table := rpaDesignerRunTable(runCtx)
		for index := range table {
			delete(table[index], columnID)
		}
		rpaDesignerSetRunTable(runCtx, table)
		deletedColumns = append(deletedColumns, columnID)
	}
	output["variables"] = deletedVariables
	output["columns"] = deletedColumns
	output["tableRows"] = len(rpaDesignerRunTable(runCtx))
	return output, nil
}

func rpaDesignerRunLogData(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	value := cloneInterfaceMap(runCtx.LastOutput)
	output := map[string]interface{}{"ok": true, "value": value, "lastOutput": value}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		output["variable:"+variableName] = value
	}
	return output, nil
}

func rpaDesignerRunSliceVariable(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	name := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if name == "" {
		return nil, fmt.Errorf("切片变量缺少变量名")
	}
	value := runCtx.Variables[name]
	start := 0
	if rpaDesignerConfigBool(config, "startIdxEnabled", true) {
		start = rpaDesignerConfigInt(config, "startIndex", 0)
	}
	end := -1
	if rpaDesignerConfigBool(config, "endIdxEnabled", false) {
		end = rpaDesignerConfigInt(config, "endIndex", 0)
	}
	result := rpaDesignerSliceValue(value, start, end)
	return map[string]interface{}{"ok": true, "variableName": name, "value": result, "variable:" + name: result}, nil
}

func rpaDesignerRunIncreaseVariable(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	name := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if name == "" {
		return nil, fmt.Errorf("增加变量缺少变量名")
	}
	current := rpaDesignerConditionNumber(runCtx.Variables[name])
	increaseBy := rpaDesignerConditionNumber(config["increaseBy"])
	next := current + increaseBy
	runCtx.Variables[name] = next
	return map[string]interface{}{"ok": true, "variableName": name, "previous": current, "increaseBy": increaseBy, "value": next, "variable:" + name: next}, nil
}

func rpaDesignerRunRegexVariable(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	name := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if name == "" {
		return nil, fmt.Errorf("RegEx 变量缺少变量名")
	}
	expression := strings.TrimSpace(rpaDesignerConfigString(config, "expression", ""))
	if expression == "" {
		return nil, fmt.Errorf("RegEx 表达式不能为空")
	}
	flags := rpaDesignerRegexFlags(config["flag"])
	pattern := expression
	if strings.Contains(flags, "i") {
		pattern = "(?i)" + pattern
	}
	if strings.Contains(flags, "m") {
		pattern = "(?m)" + pattern
	}
	regex, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	source := rpaDesignerConditionComparableString(runCtx.Variables[name])
	method := strings.TrimSpace(rpaDesignerConfigString(config, "method", "match"))
	if method == "replace" {
		replacement := rpaDesignerConditionComparableString(rpaDesignerRenderConditionTemplate(config["replaceVal"], runCtx))
		result := regex.ReplaceAllString(source, replacement)
		runCtx.Variables[name] = result
		return map[string]interface{}{"ok": true, "method": method, "variableName": name, "value": result, "variable:" + name: result}, nil
	}
	matches := regex.FindAllString(source, -1)
	value := ""
	if len(matches) > 0 {
		value = matches[0]
	}
	return map[string]interface{}{"ok": true, "method": method, "variableName": name, "value": value, "matches": matches, "matched": len(matches) > 0}, nil
}

func rpaDesignerRunDataMapping(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	source := rpaDesignerDataSourceValue(config, runCtx)
	mapped := rpaDesignerMapDataValue(source, rpaDesignerMapList(config["sources"]))
	output := map[string]interface{}{"ok": true, "value": mapped}
	rpaDesignerAssignDataOutput(output, config, runCtx, mapped)
	return output, nil
}

func rpaDesignerRunSortData(config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	source := rpaDesignerDataSourceValue(config, runCtx)
	sorted := rpaDesignerSortDataValue(source, config)
	output := map[string]interface{}{"ok": true, "value": sorted}
	rpaDesignerAssignDataOutput(output, config, runCtx, sorted)
	return output, nil
}

func rpaDesignerLoopID(node rpaDesignerWorkflowNode) string {
	loopID := strings.TrimSpace(rpaDesignerConfigString(node.Config, "loopId", ""))
	if loopID == "" {
		loopID = strings.TrimSpace(node.ID)
	}
	if loopID == "" {
		loopID = fmt.Sprintf("loop-%d", time.Now().UnixNano())
	}
	return loopID
}

func rpaDesignerLoopState(runCtx *rpaDesignerRunContext, loopID string) map[string]interface{} {
	loops := rpaDesignerLoopsMap(runCtx)
	if state, ok := loops[loopID].(map[string]interface{}); ok {
		return state
	}
	if state, ok := loops[loopID].(map[string]any); ok {
		out := map[string]interface{}{}
		for key, value := range state {
			out[key] = value
		}
		return out
	}
	return map[string]interface{}{"index": 0}
}

func rpaDesignerPutLoopState(runCtx *rpaDesignerRunContext, loopID string, state map[string]interface{}) {
	if runCtx == nil || strings.TrimSpace(loopID) == "" {
		return
	}
	loops := rpaDesignerLoopsMap(runCtx)
	loops[loopID] = state
	runCtx.Variables["__loops"] = loops
	runCtx.Variables["__lastLoopId"] = loopID
}

func rpaDesignerClearLoopState(runCtx *rpaDesignerRunContext, loopID string) {
	if runCtx == nil || strings.TrimSpace(loopID) == "" {
		return
	}
	loops := rpaDesignerLoopsMap(runCtx)
	delete(loops, loopID)
	runCtx.Variables["__loops"] = loops
}

func rpaDesignerLoopsMap(runCtx *rpaDesignerRunContext) map[string]interface{} {
	if runCtx == nil {
		return map[string]interface{}{}
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	if loops, ok := runCtx.Variables["__loops"].(map[string]interface{}); ok {
		return loops
	}
	if loops, ok := runCtx.Variables["__loops"].(map[string]any); ok {
		out := map[string]interface{}{}
		for key, value := range loops {
			out[key] = value
		}
		runCtx.Variables["__loops"] = out
		return out
	}
	out := map[string]interface{}{}
	runCtx.Variables["__loops"] = out
	return out
}

func rpaDesignerLastLoopID(runCtx *rpaDesignerRunContext) string {
	if runCtx == nil || runCtx.Variables == nil {
		return ""
	}
	return strings.TrimSpace(stringFromAny(runCtx.Variables["__lastLoopId"]))
}

func (a *App) rpaDesignerLoopDataItems(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) ([]interface{}, error) {
	loopThrough := strings.TrimSpace(rpaDesignerConfigString(config, "loopThrough", "data-columns"))
	switch loopThrough {
	case "numbers":
		from := rpaDesignerConfigInt(config, "fromNumber", 1)
		to := rpaDesignerConfigInt(config, "toNumber", 10)
		step := 1
		if from > to {
			step = -1
		}
		out := []interface{}{}
		for value := from; ; value += step {
			out = append(out, value)
			if value == to {
				break
			}
		}
		return out, nil
	case "variable":
		value := runCtx.Variables[strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))]
		return rpaDesignerDataItemsFromValue(value), nil
	case "custom-data":
		value, err := rpaDesignerParseJSONValue(rpaDesignerConfigString(config, "loopData", "[]"))
		if err != nil {
			return nil, err
		}
		return rpaDesignerDataItemsFromValue(value), nil
	case "elements":
		selector := strings.TrimSpace(rpaDesignerConfigString(config, "elementSelector", ""))
		if selector == "" {
			return []interface{}{}, nil
		}
		elementConfig := cloneAnyMap(config)
		elementConfig["selector"] = selector
		if err := rpaDesignerWaitSelectorIfNeeded(ctx, session.Target.WebSocketURL, elementConfig); err != nil {
			return nil, err
		}
		items, err := a.rpaDesignerLoopElementItems(ctx, session, elementConfig)
		if err != nil {
			return nil, err
		}
		out := make([]interface{}, 0, len(items))
		for _, item := range items {
			out = append(out, item)
		}
		return out, nil
	case "data-columns", "table":
		fallthrough
	default:
		table := rpaDesignerRunTable(runCtx)
		out := make([]interface{}, 0, len(table))
		for _, row := range table {
			out = append(out, row)
		}
		return out, nil
	}
}

func (a *App) rpaDesignerLoopElementItems(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any) ([]interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, rpaDesignerLoopElementsExpression(config), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "循环元素获取失败"))
	}
	raw, _ := output["items"].([]any)
	out := make([]interface{}, 0, len(raw))
	for _, item := range raw {
		out = append(out, item)
	}
	return out, nil
}

func rpaDesignerApplyLoopBounds(items []interface{}, config map[string]any) []interface{} {
	out := make([]interface{}, len(items))
	copy(out, items)
	if rpaDesignerConfigBool(config, "reverseLoop", false) {
		for left, right := 0, len(out)-1; left < right; left, right = left+1, right-1 {
			out[left], out[right] = out[right], out[left]
		}
	}
	start := rpaDesignerConfigInt(config, "startIndex", 0)
	if start < 0 {
		start = 0
	}
	if start > len(out) {
		start = len(out)
	}
	out = out[start:]
	maxLoop := rpaDesignerConfigInt(config, "maxLoop", 0)
	if maxLoop > 0 && maxLoop < len(out) {
		out = out[:maxLoop]
	}
	return out
}

func rpaDesignerDataInputValue(item map[string]any, runCtx *rpaDesignerRunContext) (interface{}, error) {
	if rpaDesignerConfigBool(item, "isFile", false) {
		path := strings.TrimSpace(rpaDesignerConfigString(item, "filePath", ""))
		if path == "" {
			return "", nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("读取插入数据文件失败: %w", err)
		}
		switch strings.TrimSpace(rpaDesignerConfigString(item, "action", "default")) {
		case "base64":
			return base64.StdEncoding.EncodeToString(data), nil
		default:
			return string(data), nil
		}
	}
	value := rpaDesignerRenderConditionTemplate(item["value"], runCtx)
	if text, ok := value.(string); ok {
		if parsed, err := rpaDesignerTypedConditionValue(text); err == nil && parsed != text {
			return parsed, nil
		}
		if parsed, err := rpaDesignerParseJSONValue(text); err == nil {
			return parsed, nil
		}
	}
	return value, nil
}

func rpaDesignerParseJSONValue(text string) (interface{}, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil
	}
	if !(strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[")) {
		return text, fmt.Errorf("不是 JSON")
	}
	var parsed interface{}
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		return nil, err
	}
	return parsed, nil
}

func rpaDesignerDataItemsFromValue(value interface{}) []interface{} {
	switch typed := value.(type) {
	case nil:
		return []interface{}{}
	case []interface{}:
		return typed
	case []string:
		out := make([]interface{}, 0, len(typed))
		for _, item := range typed {
			out = append(out, item)
		}
		return out
	case map[string]interface{}:
		out := make([]interface{}, 0, len(typed))
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			out = append(out, map[string]interface{}{"key": key, "value": typed[key]})
		}
		return out
	case string:
		if parsed, err := rpaDesignerParseJSONValue(typed); err == nil {
			return rpaDesignerDataItemsFromValue(parsed)
		}
		lines := regexp.MustCompile(`[\r\n]+`).Split(typed, -1)
		out := []interface{}{}
		for _, line := range lines {
			if strings.TrimSpace(line) != "" {
				out = append(out, line)
			}
		}
		if len(out) == 0 && typed != "" {
			out = append(out, typed)
		}
		return out
	default:
		return []interface{}{typed}
	}
}

func rpaDesignerRunTable(runCtx *rpaDesignerRunContext) []map[string]interface{} {
	if runCtx == nil || runCtx.Variables == nil {
		return []map[string]interface{}{}
	}
	return rpaDesignerTableFromAny(runCtx.Variables["__table"])
}

func rpaDesignerSetRunTable(runCtx *rpaDesignerRunContext, table []map[string]interface{}) {
	if runCtx == nil {
		return
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	runCtx.Variables["__table"] = table
}

func rpaDesignerTableFromAny(value interface{}) []map[string]interface{} {
	raw, ok := value.([]interface{})
	if ok {
		out := make([]map[string]interface{}, 0, len(raw))
		for _, item := range raw {
			if mapped, ok := item.(map[string]interface{}); ok {
				out = append(out, mapped)
			} else if mapped, ok := item.(map[string]any); ok {
				row := map[string]interface{}{}
				for key, val := range mapped {
					row[key] = val
				}
				out = append(out, row)
			}
		}
		return out
	}
	if typed, ok := value.([]map[string]interface{}); ok {
		out := make([]map[string]interface{}, len(typed))
		copy(out, typed)
		return out
	}
	if typed, ok := value.([]map[string]any); ok {
		out := make([]map[string]interface{}, 0, len(typed))
		for _, item := range typed {
			row := map[string]interface{}{}
			for key, val := range item {
				row[key] = val
			}
			out = append(out, row)
		}
		return out
	}
	return []map[string]interface{}{}
}

func rpaDesignerSliceValue(value interface{}, start int, end int) interface{} {
	if start < 0 {
		start = 0
	}
	switch typed := value.(type) {
	case []interface{}:
		if end < 0 || end > len(typed) {
			end = len(typed)
		}
		if start > end {
			start = end
		}
		return typed[start:end]
	default:
		runes := []rune(rpaDesignerConditionComparableString(value))
		if end < 0 || end > len(runes) {
			end = len(runes)
		}
		if start > end {
			start = end
		}
		return string(runes[start:end])
	}
}

func rpaDesignerRegexFlags(value interface{}) string {
	items := rpaDesignerStringSliceFromAny(value)
	seen := map[string]bool{}
	var b strings.Builder
	for _, item := range items {
		for _, ch := range item {
			flag := string(ch)
			if (flag == "i" || flag == "m" || flag == "g") && !seen[flag] {
				seen[flag] = true
				b.WriteString(flag)
			}
		}
	}
	return b.String()
}

func rpaDesignerDataSourceValue(config map[string]any, runCtx *rpaDesignerRunContext) interface{} {
	switch strings.TrimSpace(rpaDesignerConfigString(config, "dataSource", "table")) {
	case "variable":
		return runCtx.Variables[strings.TrimSpace(rpaDesignerConfigString(config, "varSourceName", ""))]
	default:
		return rpaDesignerRunTable(runCtx)
	}
}

func rpaDesignerMapDataValue(source interface{}, mappings []map[string]any) interface{} {
	mapOne := func(item interface{}) interface{} {
		row := rpaDesignerMapFromAny(item)
		if len(mappings) == 0 {
			return row
		}
		out := map[string]interface{}{}
		for _, mapping := range mappings {
			sourceName := strings.TrimSpace(firstNonEmptyString(mapping["name"], mapping["source"], mapping["sourceName"]))
			if sourceName == "" {
				continue
			}
			value := row[sourceName]
			destinations := rpaDesignerMapList(mapping["destinations"])
			if len(destinations) == 0 {
				out[sourceName] = value
				continue
			}
			for _, destination := range destinations {
				destName := strings.TrimSpace(firstNonEmptyString(destination["name"], destination["destination"], destination["destName"]))
				if destName != "" {
					out[destName] = value
				}
			}
		}
		return out
	}
	items := rpaDesignerDataItemsFromValue(source)
	if len(items) == 0 {
		return []interface{}{}
	}
	if len(items) == 1 {
		if _, ok := items[0].(map[string]interface{}); ok {
			return mapOne(items[0])
		}
	}
	out := make([]interface{}, 0, len(items))
	for _, item := range items {
		out = append(out, mapOne(item))
	}
	return out
}

func rpaDesignerAssignDataOutput(output map[string]interface{}, config map[string]any, runCtx *rpaDesignerRunContext, value interface{}) {
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" || rpaDesignerConfigBool(config, "assignVariable", false) {
		if variableName == "" {
			variableName = strings.TrimSpace(rpaDesignerConfigString(config, "varSourceName", ""))
		}
		if variableName != "" {
			runCtx.Variables[variableName] = value
			output["variable:"+variableName] = value
		}
	}
	if strings.TrimSpace(rpaDesignerConfigString(config, "dataSource", "table")) == "table" && !rpaDesignerConfigBool(config, "assignVariable", false) {
		table := rpaDesignerTableFromAny(value)
		rpaDesignerSetRunTable(runCtx, table)
		output["variable:__table"] = table
		output["tableRows"] = len(table)
	}
}

func rpaDesignerChildWorkflowVariables(config map[string]any, runCtx *rpaDesignerRunContext) map[string]interface{} {
	out := map[string]interface{}{}
	if runCtx == nil {
		return out
	}
	if rpaDesignerConfigBool(config, "insertAllVars", false) {
		for key, value := range runCtx.Variables {
			if strings.HasPrefix(key, "__") {
				continue
			}
			out[key] = value
		}
	} else {
		for _, name := range strings.Split(rpaDesignerConfigString(config, "insertVars", ""), ",") {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			if value, ok := runCtx.Variables[name]; ok {
				out[name] = value
			}
		}
	}
	globalData := map[string]interface{}{}
	if rpaDesignerConfigBool(config, "insertAllGlobalData", false) {
		for key, value := range rpaDesignerPlainMapFromAny(runCtx.Variables["__globalData"]) {
			globalData[key] = value
		}
	}
	if raw := strings.TrimSpace(rpaDesignerConfigString(config, "globalData", "")); raw != "" {
		var parsed map[string]interface{}
		if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
			for key, value := range parsed {
				globalData[key] = value
			}
		}
	}
	if len(globalData) > 0 {
		out["__globalData"] = globalData
	}
	return out
}

func rpaDesignerWorkflowResultMap(runCtx *rpaDesignerRunContext) map[string]interface{} {
	if runCtx == nil {
		return map[string]interface{}{}
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	if raw, ok := runCtx.Variables["__workflows"].(map[string]interface{}); ok {
		out := map[string]interface{}{}
		for key, value := range raw {
			out[key] = value
		}
		return out
	}
	if raw, ok := runCtx.Variables["__workflows"].(map[string]any); ok {
		out := map[string]interface{}{}
		for key, value := range raw {
			out[key] = value
		}
		return out
	}
	return map[string]interface{}{}
}

func rpaDesignerExportPayload(config map[string]any, runCtx *rpaDesignerRunContext) (interface{}, string, error) {
	source := strings.TrimSpace(rpaDesignerConfigString(config, "dataToExport", "data-columns"))
	if source == "" {
		source = "data-columns"
	}
	switch source {
	case "data-columns", "table":
		return rpaDesignerRunTable(runCtx), source, nil
	case "variable":
		name := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
		if name == "" {
			return nil, source, fmt.Errorf("导出变量时变量名不能为空")
		}
		if runCtx == nil || runCtx.Variables == nil {
			return nil, source, nil
		}
		return runCtx.Variables[name], source, nil
	case "workflow":
		refKey := strings.TrimSpace(rpaDesignerConfigString(config, "refKey", ""))
		if refKey == "" {
			return rpaDesignerWorkflowResultMap(runCtx), source, nil
		}
		return rpaDesignerWorkflowResultMap(runCtx)[refKey], source, nil
	case "google-sheets":
		return nil, source, fmt.Errorf("Designer Runner 暂未接入 Google Sheets 数据源")
	default:
		return nil, source, fmt.Errorf("暂不支持的导出数据源: %s", source)
	}
}

func rpaDesignerFormatExportData(payload interface{}, exportType string, config map[string]any) (string, string, string, error) {
	switch strings.TrimSpace(exportType) {
	case "", "json":
		data, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return "", "", "", fmt.Errorf("导出 JSON 编码失败: %w", err)
		}
		return string(data), "application/json", ".json", nil
	case "csv":
		text, err := rpaDesignerCSVText(payload, rpaDesignerConfigString(config, "csvDelimiter", ","), rpaDesignerConfigBool(config, "addBOMHeader", true))
		if err != nil {
			return "", "", "", err
		}
		return text, "text/csv", ".csv", nil
	case "plain-text", "text", "txt":
		return rpaDesignerConditionComparableString(payload), "text/plain", ".txt", nil
	default:
		return "", "", "", fmt.Errorf("暂不支持的导出格式: %s", exportType)
	}
}

func rpaDesignerCSVText(payload interface{}, delimiter string, addBOM bool) (string, error) {
	rows := rpaDesignerCSVRows(payload)
	var buffer bytes.Buffer
	if addBOM {
		buffer.Write([]byte{0xEF, 0xBB, 0xBF})
	}
	writer := csv.NewWriter(&buffer)
	if comma := []rune(delimiter); len(comma) > 0 && comma[0] != '\r' && comma[0] != '\n' && comma[0] != '"' {
		writer.Comma = comma[0]
	}
	for _, row := range rows {
		if err := writer.Write(row); err != nil {
			return "", fmt.Errorf("导出 CSV 写入失败: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", fmt.Errorf("导出 CSV 编码失败: %w", err)
	}
	return buffer.String(), nil
}

func rpaDesignerCSVRows(payload interface{}) [][]string {
	items := rpaDesignerDataItemsFromValue(payload)
	if len(items) == 0 {
		return [][]string{{"value"}}
	}
	hasMap := false
	headersSet := map[string]bool{}
	for _, item := range items {
		if row, ok := rpaDesignerPlainMapFromAnyOK(item); ok && len(row) > 0 {
			hasMap = true
			for key := range row {
				headersSet[key] = true
			}
		}
	}
	if !hasMap {
		rows := [][]string{{"value"}}
		for _, item := range items {
			rows = append(rows, []string{rpaDesignerConditionComparableString(item)})
		}
		return rows
	}
	headers := make([]string, 0, len(headersSet))
	for key := range headersSet {
		headers = append(headers, key)
	}
	sort.Strings(headers)
	rows := [][]string{headers}
	for _, item := range items {
		mapped := rpaDesignerPlainMapFromAny(item)
		row := make([]string, 0, len(headers))
		for _, header := range headers {
			row = append(row, rpaDesignerConditionComparableString(mapped[header]))
		}
		rows = append(rows, row)
	}
	return rows
}

func rpaDesignerBlocksGroupDefinition(config map[string]any) rpaDesignerWorkflowDefinition {
	blocks := rpaDesignerMapList(config["blocks"])
	definition := rpaDesignerWorkflowDefinition{
		SchemaVersion: 1,
		Nodes:         []rpaDesignerWorkflowNode{},
		Edges:         []rpaDesignerWorkflowEdge{},
		Variables:     map[string]string{},
		Settings:      map[string]string{},
	}
	for index, block := range blocks {
		nodeID := strings.TrimSpace(firstNonEmptyString(block["itemId"], block["nodeId"]))
		if nodeID == "" {
			nodeID = fmt.Sprintf("group-node-%03d", index+1)
		}
		nodeType := strings.TrimSpace(firstNonEmptyString(block["type"], block["label"], block["id"]))
		if nodeType == "blocks-group-2" {
			nodeType = "blocks-group"
		}
		if nodeType == "" {
			nodeType = "unknown"
		}
		nodeConfig := rpaDesignerOptionalAnyMap(block["data"])
		if len(nodeConfig) == 0 {
			nodeConfig = rpaDesignerOptionalAnyMap(block["config"])
		}
		definition.Nodes = append(definition.Nodes, rpaDesignerWorkflowNode{
			ID:     nodeID,
			Type:   nodeType,
			Label:  nodeType,
			Config: nodeConfig,
		})
		if index > 0 {
			definition.Edges = append(definition.Edges, rpaDesignerWorkflowEdge{
				ID:       fmt.Sprintf("group-edge-%03d", index),
				Source:   definition.Nodes[index-1].ID,
				Target:   nodeID,
				EdgeType: "normal",
			})
		}
	}
	return definition
}

func rpaDesignerSetRuntimeValue(runCtx *rpaDesignerRunContext, key string, value interface{}) {
	if runCtx == nil {
		return
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	runCtx.Variables[key] = value
}

func rpaDesignerWaitConnectionState(runCtx *rpaDesignerRunContext) map[string]interface{} {
	if runCtx == nil {
		return map[string]interface{}{}
	}
	if runCtx.Variables == nil {
		runCtx.Variables = map[string]interface{}{}
	}
	if raw, ok := runCtx.Variables["__waitConnections"].(map[string]interface{}); ok {
		out := map[string]interface{}{}
		for key, value := range raw {
			out[key] = value
		}
		return out
	}
	return map[string]interface{}{}
}

func rpaDesignerNotificationList(runCtx *rpaDesignerRunContext) []interface{} {
	if runCtx == nil || runCtx.Variables == nil {
		return []interface{}{}
	}
	if raw, ok := runCtx.Variables["__notifications"].([]interface{}); ok {
		out := make([]interface{}, len(raw))
		copy(out, raw)
		return out
	}
	return []interface{}{}
}

func rpaDesignerSortDataValue(source interface{}, config map[string]any) interface{} {
	items := rpaDesignerDataItemsFromValue(source)
	properties := rpaDesignerMapList(config["itemProperties"])
	sort.SliceStable(items, func(i, j int) bool {
		if rpaDesignerConfigBool(config, "sortByProperty", false) && len(properties) > 0 {
			left := rpaDesignerMapFromAny(items[i])
			right := rpaDesignerMapFromAny(items[j])
			for _, property := range properties {
				name := strings.TrimSpace(firstNonEmptyString(property["name"], property["property"]))
				if name == "" {
					continue
				}
				cmp := strings.Compare(rpaDesignerConditionComparableString(left[name]), rpaDesignerConditionComparableString(right[name]))
				if cmp == 0 {
					continue
				}
				if strings.TrimSpace(stringFromAny(property["order"])) == "desc" {
					return cmp > 0
				}
				return cmp < 0
			}
			return false
		}
		return strings.Compare(rpaDesignerConditionComparableString(items[i]), rpaDesignerConditionComparableString(items[j])) < 0
	})
	return items
}

type rpaDesignerConditionRunResult struct {
	Match          bool
	PathIndex      int
	PathID         string
	PathName       string
	Attempts       int
	RetryEnabled   bool
	RetryCount     int
	RetryTimeoutMS int
	Details        []map[string]interface{}
}

type rpaDesignerConditionGroupResult struct {
	Match   bool
	Details []map[string]interface{}
}

func (a *App) rpaDesignerEvaluateConditionsWithRetry(ctx context.Context, session *rpaDesignerTargetSession, config map[string]any, runCtx *rpaDesignerRunContext) (rpaDesignerConditionRunResult, error) {
	paths := rpaDesignerConditionPathList(config["conditions"])
	if len(paths) == 0 {
		return rpaDesignerConditionRunResult{}, fmt.Errorf("条件节点没有配置条件")
	}

	retryEnabled := rpaDesignerConfigBool(config, "retryConditions", false)
	retryCount := rpaDesignerConfigInt(config, "retryCount", 10)
	if retryCount < 0 {
		retryCount = 0
	}
	if retryCount > 100 {
		retryCount = 100
	}
	retryTimeoutMS := rpaDesignerConfigInt(config, "retryTimeout", 1000)
	if retryTimeoutMS < 0 {
		retryTimeoutMS = 0
	}
	maxAttempts := 1
	if retryEnabled {
		maxAttempts += retryCount
	}

	result := rpaDesignerConditionRunResult{
		PathIndex:      -1,
		RetryEnabled:   retryEnabled,
		RetryCount:     retryCount,
		RetryTimeoutMS: retryTimeoutMS,
		Details:        []map[string]interface{}{},
	}
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		result.Attempts = attempt
		attemptDetails := make([]map[string]interface{}, 0, len(paths))
		for pathIndex, path := range paths {
			pathResult, err := a.rpaDesignerEvaluateConditionPath(ctx, session, path, runCtx)
			if err != nil {
				return result, err
			}
			detail := map[string]interface{}{
				"attempt": attempt,
				"index":   pathIndex,
				"id":      stringFromAny(path["id"]),
				"name":    stringFromAny(path["name"]),
				"match":   pathResult.Match,
				"details": pathResult.Details,
			}
			attemptDetails = append(attemptDetails, detail)
			if pathResult.Match {
				result.Match = true
				result.PathIndex = pathIndex
				result.PathID = stringFromAny(path["id"])
				result.PathName = stringFromAny(path["name"])
				result.Details = attemptDetails
				return result, nil
			}
		}
		result.Details = attemptDetails
		if attempt < maxAttempts {
			if err := rpaDesignerSleep(ctx, retryTimeoutMS); err != nil {
				return result, err
			}
		}
	}
	return result, nil
}

func (a *App) rpaDesignerEvaluateConditionPath(ctx context.Context, session *rpaDesignerTargetSession, path map[string]any, runCtx *rpaDesignerRunContext) (rpaDesignerConditionGroupResult, error) {
	if _, ok := path["conditions"]; ok {
		return a.rpaDesignerEvaluateConditionGroups(ctx, session, path["conditions"], runCtx)
	}
	ok, detail, err := a.rpaDesignerEvaluateLegacyConditionPath(ctx, session, path, runCtx)
	if err != nil {
		return rpaDesignerConditionGroupResult{}, err
	}
	return rpaDesignerConditionGroupResult{
		Match: ok,
		Details: []map[string]interface{}{
			detail,
		},
	}, nil
}

func (a *App) rpaDesignerEvaluateConditionGroups(ctx context.Context, session *rpaDesignerTargetSession, value any, runCtx *rpaDesignerRunContext) (rpaDesignerConditionGroupResult, error) {
	orGroups := rpaDesignerConditionGroupList(value)
	if len(orGroups) == 0 {
		return rpaDesignerConditionGroupResult{Match: false, Details: []map[string]interface{}{}}, nil
	}
	out := rpaDesignerConditionGroupResult{Details: []map[string]interface{}{}}
	for groupIndex, group := range orGroups {
		andGroups := rpaDesignerConditionGroupList(group["conditions"])
		groupMatch := len(andGroups) > 0
		groupDetails := make([]map[string]interface{}, 0, len(andGroups))
		for andIndex, andGroup := range andGroups {
			items := rpaDesignerConditionItemList(andGroup["items"])
			itemMatch, itemDetails, err := a.rpaDesignerEvaluateConditionItems(ctx, session, items, runCtx)
			if err != nil {
				return out, err
			}
			groupDetails = append(groupDetails, map[string]interface{}{
				"index":   andIndex,
				"id":      stringFromAny(andGroup["id"]),
				"match":   itemMatch,
				"details": itemDetails,
			})
			if !itemMatch {
				groupMatch = false
				break
			}
		}
		out.Details = append(out.Details, map[string]interface{}{
			"index":   groupIndex,
			"id":      stringFromAny(group["id"]),
			"match":   groupMatch,
			"details": groupDetails,
		})
		if groupMatch {
			out.Match = true
			return out, nil
		}
	}
	return out, nil
}

func (a *App) rpaDesignerEvaluateConditionItems(ctx context.Context, session *rpaDesignerTargetSession, items []map[string]any, runCtx *rpaDesignerRunContext) (bool, []map[string]interface{}, error) {
	if len(items) == 0 {
		return false, []map[string]interface{}{}, nil
	}
	conditionResult := true
	var currentValue any
	operator := ""
	details := make([]map[string]interface{}, 0, len(items))
	for index, item := range items {
		if err := ctx.Err(); err != nil {
			return false, details, err
		}
		category := strings.TrimSpace(stringFromAny(item["category"]))
		itemType := strings.TrimSpace(stringFromAny(item["type"]))
		if category == "compare" {
			if !rpaDesignerConditionCompareNeedsValue(itemType) {
				conditionResult = rpaDesignerCompareConditionValues(itemType, currentValue, nil)
				details = append(details, map[string]interface{}{
					"index":    index,
					"category": category,
					"type":     itemType,
					"left":     currentValue,
					"match":    conditionResult,
				})
				return conditionResult, details, nil
			}
			operator = itemType
			details = append(details, map[string]interface{}{
				"index":    index,
				"category": category,
				"type":     itemType,
				"operator": operator,
			})
			continue
		}

		if category == "" {
			category = "value"
		}
		if category != "value" && category != "element" {
			details = append(details, map[string]interface{}{
				"index":    index,
				"category": category,
				"type":     itemType,
				"match":    false,
				"warning":  "未知条件项分类",
			})
			return false, details, nil
		}

		value, err := a.rpaDesignerConditionItemValue(ctx, session, itemType, rpaDesignerMapFromAny(item["data"]), runCtx)
		if err != nil {
			return false, details, err
		}
		itemDetail := map[string]interface{}{
			"index":    index,
			"category": category,
			"type":     itemType,
			"value":    value,
		}
		if !rpaDesignerConditionValueCompareable(itemType) {
			conditionResult = rpaDesignerTruthy(value)
			itemDetail["match"] = conditionResult
		} else if operator != "" {
			conditionResult = rpaDesignerCompareConditionValues(operator, currentValue, value)
			itemDetail["left"] = currentValue
			itemDetail["operator"] = operator
			itemDetail["match"] = conditionResult
			operator = ""
		}
		currentValue = value
		details = append(details, itemDetail)
	}
	return conditionResult, details, nil
}

func (a *App) rpaDesignerEvaluateLegacyConditionPath(ctx context.Context, session *rpaDesignerTargetSession, path map[string]any, runCtx *rpaDesignerRunContext) (bool, map[string]interface{}, error) {
	conditionType := rpaDesignerLegacyConditionType(stringFromAny(path["type"]))
	left := rpaDesignerRenderConditionTemplate(path["compareValue"], runCtx)
	if left == nil {
		left = runCtx.LastOutput
	}
	right := rpaDesignerRenderConditionTemplate(path["value"], runCtx)
	ok := rpaDesignerCompareConditionValues(conditionType, left, right)
	return ok, map[string]interface{}{
		"legacy":   true,
		"id":       stringFromAny(path["id"]),
		"type":     conditionType,
		"left":     left,
		"right":    right,
		"original": path,
		"match":    ok,
	}, nil
}

func (a *App) rpaDesignerConditionItemValue(ctx context.Context, session *rpaDesignerTargetSession, itemType string, data map[string]interface{}, runCtx *rpaDesignerRunContext) (any, error) {
	switch {
	case itemType == "value" || itemType == "":
		return rpaDesignerTypedConditionValue(rpaDesignerRenderConditionTemplate(data["value"], runCtx))
	case itemType == "data#exists":
		return rpaDesignerConditionDataExists(data["dataPath"], runCtx), nil
	case strings.HasPrefix(itemType, "code"):
		return a.rpaDesignerConditionCodeValue(ctx, session, data, runCtx)
	case strings.HasPrefix(itemType, "element"):
		return a.rpaDesignerConditionElementValue(ctx, session, itemType, data)
	default:
		return rpaDesignerRenderConditionTemplate(data["value"], runCtx), nil
	}
}

func (a *App) rpaDesignerConditionCodeValue(ctx context.Context, session *rpaDesignerTargetSession, data map[string]interface{}, runCtx *rpaDesignerRunContext) (any, error) {
	if session == nil || strings.TrimSpace(session.Target.WebSocketURL) == "" {
		return nil, fmt.Errorf("代码条件需要可连接的页面实例")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	code := strings.TrimSpace(stringFromAny(rpaDesignerRenderConditionTemplate(data["code"], runCtx)))
	if code == "" {
		code = "return true;"
	}
	payload := map[string]any{
		"code":      code,
		"variables": runCtx.Variables,
		"last":      runCtx.LastOutput,
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, fmt.Sprintf(`(() => {
  const payload = %s;
  const variables = payload.variables || {};
  const last = payload.last || {};
  const ctx = Object.assign({}, variables, last, { variables, last });
  const source = String(payload.code || "").includes("return") ? String(payload.code || "") : "return (" + String(payload.code || "true") + ");";
  try {
    return { ok: true, value: Function("ctx", "variables", "last", "with(ctx){\n" + source + "\n}")(ctx, variables, last) };
  } catch (error) {
    return { ok: false, error: String(error && error.message ? error.message : error) };
  }
})()`, rpaDesignerJSONLiteral(payload)), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "代码条件执行失败"))
	}
	return output["value"], nil
}

func (a *App) rpaDesignerConditionElementValue(ctx context.Context, session *rpaDesignerTargetSession, itemType string, data map[string]interface{}) (any, error) {
	if session == nil || strings.TrimSpace(session.Target.WebSocketURL) == "" {
		return nil, fmt.Errorf("元素条件需要可连接的页面实例")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	config := map[string]any{}
	for key, value := range data {
		config[key] = value
	}
	if strings.TrimSpace(stringFromAny(config["selector"])) == "" {
		return false, nil
	}
	value, err := rpaDesignerEvaluateValue(session.Target.WebSocketURL, fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const el = findOne(cfg);
  const rect = el ? el.getBoundingClientRect() : null;
  const style = el ? window.getComputedStyle(el) : null;
  const visible = !!(el && style && style.visibility !== "hidden" && style.display !== "none" && Number(style.opacity || 1) !== 0 && rect && rect.width > 0 && rect.height > 0);
  const visibleScreen = !!(visible && rect.bottom >= 0 && rect.right >= 0 && rect.top <= window.innerHeight && rect.left <= window.innerWidth);
  const kind = String(cfg.__conditionType || "");
  if (kind === "element#exists") return { ok: true, value: !!el };
  if (kind === "element#notExists") return { ok: true, value: !el };
  if (kind === "element#visible") return { ok: true, value: visible };
  if (kind === "element#visibleScreen") return { ok: true, value: visibleScreen };
  if (kind === "element#invisible") return { ok: true, value: !visibleScreen };
  if (kind === "element#attribute") return { ok: true, value: el ? String(el.getAttribute(String(cfg.attrName || "")) || "") : "" };
  if (kind === "element#text") return { ok: true, value: el ? textOf(el, Boolean(cfg.useTextContent)) : "" };
  return { ok: true, value: !!el };
})()`, rpaDesignerJSONLiteral(rpaDesignerWithConditionType(config, itemType)), rpaDesignerDOMHelpersScript()), true)
	if err != nil {
		return nil, err
	}
	output := rpaDesignerMapFromAny(value)
	if !rpaDesignerOutputOK(output) {
		return nil, fmt.Errorf("%s", rpaDesignerOutputError(output, "元素条件执行失败"))
	}
	return output["value"], nil
}

func rpaDesignerWithConditionType(config map[string]any, itemType string) map[string]any {
	out := map[string]any{}
	for key, value := range config {
		out[key] = value
	}
	out["__conditionType"] = itemType
	return out
}

func rpaDesignerConditionPathList(value any) []map[string]any {
	return rpaDesignerMapList(value)
}

func rpaDesignerConditionGroupList(value any) []map[string]any {
	return rpaDesignerMapList(value)
}

func rpaDesignerConditionItemList(value any) []map[string]any {
	return rpaDesignerMapList(value)
}

func rpaDesignerMapList(value any) []map[string]any {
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

func rpaDesignerConditionCompareNeedsValue(operator string) bool {
	switch strings.TrimSpace(operator) {
	case "itr", "ifl":
		return false
	default:
		return true
	}
}

func rpaDesignerConditionValueCompareable(itemType string) bool {
	if strings.HasPrefix(strings.TrimSpace(itemType), "code") {
		return false
	}
	switch strings.TrimSpace(itemType) {
	case "code", "data#exists", "element#exists", "element#notExists", "element#visible", "element#visibleScreen", "element#invisible":
		return false
	default:
		return true
	}
}

func rpaDesignerCompareConditionValues(operator string, left any, right any) bool {
	switch strings.TrimSpace(operator) {
	case "eq":
		return rpaDesignerConditionComparableString(left) == rpaDesignerConditionComparableString(right)
	case "eqi":
		return strings.EqualFold(rpaDesignerConditionComparableString(left), rpaDesignerConditionComparableString(right))
	case "nq":
		return rpaDesignerConditionComparableString(left) != rpaDesignerConditionComparableString(right)
	case "gt":
		return rpaDesignerConditionNumber(left) > rpaDesignerConditionNumber(right)
	case "gte":
		return rpaDesignerConditionNumber(left) >= rpaDesignerConditionNumber(right)
	case "lt":
		return rpaDesignerConditionNumber(left) < rpaDesignerConditionNumber(right)
	case "lte":
		return rpaDesignerConditionNumber(left) <= rpaDesignerConditionNumber(right)
	case "cnt":
		return strings.Contains(rpaDesignerConditionComparableString(left), rpaDesignerConditionComparableString(right))
	case "cni":
		return strings.Contains(strings.ToLower(rpaDesignerConditionComparableString(left)), strings.ToLower(rpaDesignerConditionComparableString(right)))
	case "nct":
		return !strings.Contains(rpaDesignerConditionComparableString(left), rpaDesignerConditionComparableString(right))
	case "nci":
		return !strings.Contains(strings.ToLower(rpaDesignerConditionComparableString(left)), strings.ToLower(rpaDesignerConditionComparableString(right)))
	case "stw":
		return strings.HasPrefix(rpaDesignerConditionComparableString(left), rpaDesignerConditionComparableString(right))
	case "enw":
		return strings.HasSuffix(rpaDesignerConditionComparableString(left), rpaDesignerConditionComparableString(right))
	case "rgx":
		regex, err := regexp.Compile(rpaDesignerConditionRegexPattern(right))
		return err == nil && regex.MatchString(rpaDesignerConditionComparableString(left))
	case "itr":
		return rpaDesignerTruthy(left)
	case "ifl":
		return !rpaDesignerTruthy(left)
	default:
		return false
	}
}

func rpaDesignerConditionComparableString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case nil:
		return ""
	default:
		data, err := json.Marshal(typed)
		if err == nil {
			return string(data)
		}
		return fmt.Sprint(typed)
	}
}

func rpaDesignerConditionNumber(value any) float64 {
	switch typed := value.(type) {
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case float64:
		return typed
	case bool:
		if typed {
			return 1
		}
		return 0
	case string:
		number, _ := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return number
	default:
		number, _ := strconv.ParseFloat(rpaDesignerConditionComparableString(value), 64)
		return number
	}
}

func rpaDesignerConditionRegexPattern(value any) string {
	pattern := rpaDesignerConditionComparableString(value)
	if strings.HasPrefix(pattern, "/") {
		last := strings.LastIndex(pattern, "/")
		if last > 0 {
			return pattern[1:last]
		}
	}
	return pattern
}

func rpaDesignerTypedConditionValue(value any) (any, error) {
	text, ok := value.(string)
	if !ok {
		return value, nil
	}
	for _, prefix := range []string{"json::", "string::", "number::", "boolean::"} {
		if !strings.HasPrefix(text, prefix) {
			continue
		}
		raw := strings.TrimPrefix(text, prefix)
		switch prefix {
		case "json::":
			var parsed any
			if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
				return nil, fmt.Errorf("条件值 JSON 解析失败: %w", err)
			}
			return parsed, nil
		case "number::":
			number, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
			if err != nil {
				return nil, fmt.Errorf("条件值数字解析失败: %w", err)
			}
			return number, nil
		case "boolean::":
			return rpaDesignerTruthy(raw), nil
		default:
			return raw, nil
		}
	}
	return text, nil
}

func rpaDesignerConditionDataExists(value any, runCtx *rpaDesignerRunContext) bool {
	path := strings.TrimSpace(stringFromAny(value))
	if path == "" {
		path = strings.TrimSpace(rpaDesignerConditionComparableString(value))
	}
	path = strings.TrimSpace(strings.TrimPrefix(strings.TrimSuffix(strings.TrimPrefix(path, "{{"), "}}"), "."))
	path = strings.TrimSpace(strings.ReplaceAll(path, "@", "."))
	path = strings.TrimPrefix(path, ".")
	if path == "" {
		return false
	}
	_, ok := rpaDesignerLookupRunValue(path, runCtx)
	return ok
}

func rpaDesignerRenderConditionTemplate(value any, runCtx *rpaDesignerRunContext) any {
	text, ok := value.(string)
	if !ok {
		return value
	}
	if strings.TrimSpace(text) == "" {
		return text
	}
	pattern := regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.:@-]+)\s*\}\}`)
	trimmed := strings.TrimSpace(text)
	if match := pattern.FindStringSubmatch(trimmed); len(match) == 2 && match[0] == trimmed {
		if value, ok := rpaDesignerLookupRunValue(strings.ReplaceAll(match[1], "@", "."), runCtx); ok {
			return value
		}
		return ""
	}
	return pattern.ReplaceAllStringFunc(text, func(match string) string {
		parts := pattern.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		value, ok := rpaDesignerLookupRunValue(strings.ReplaceAll(parts[1], "@", "."), runCtx)
		if !ok {
			return ""
		}
		return rpaDesignerConditionComparableString(value)
	})
}

func rpaDesignerTruthy(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case bool:
		return typed
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "", "false", "0", "null", "undefined", "no", "off":
			return false
		default:
			return true
		}
	case int:
		return typed != 0
	case int64:
		return typed != 0
	case float64:
		return typed != 0
	case []any:
		return len(typed) > 0
	case map[string]any:
		return len(typed) > 0
	default:
		return true
	}
}

func rpaDesignerLegacyConditionType(value string) string {
	switch strings.TrimSpace(value) {
	case "==":
		return "eq"
	case "!=":
		return "nq"
	case ">":
		return "gt"
	case ">=":
		return "gte"
	case "<":
		return "lt"
	case "<=":
		return "lte"
	case "()":
		return "cnt"
	case "eq", "eqi", "nq", "gt", "gte", "lt", "lte", "cnt", "cni", "nct", "nci", "stw", "enw", "rgx", "itr", "ifl":
		return strings.TrimSpace(value)
	default:
		return "eq"
	}
}

func rpaDesignerSleep(ctx context.Context, ms int) error {
	if ms <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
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
	matchedPathID := strings.TrimSpace(stringFromAny(runCtx.LastOutput["matchedPathId"]))
	matchedPathName := strings.TrimSpace(stringFromAny(runCtx.LastOutput["matchedPathName"]))
	if branchValue && (matchedPathID != "" || matchedPathName != "") {
		for _, edge := range edges {
			if rpaDesignerEdgeMatchesConditionPath(edge, matchedPathID, matchedPathName) {
				return edge, true
			}
		}
	}
	for _, edge := range edges {
		edgeType := strings.TrimSpace(edge.EdgeType)
		if (edgeType == "condition-true" && branchValue) || ((edgeType == "condition-false" || edgeType == "fallback") && !branchValue) {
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

func rpaDesignerEdgeMatchesConditionPath(edge rpaDesignerWorkflowEdge, pathID string, pathName string) bool {
	for _, value := range []string{edge.Condition, edge.Label, edge.EdgeType, edge.PathStrategy, edge.Description} {
		text := strings.TrimSpace(value)
		if text == "" {
			continue
		}
		if pathID != "" && strings.EqualFold(text, pathID) {
			return true
		}
		if pathName != "" && strings.EqualFold(text, pathName) {
			return true
		}
	}
	return false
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

func rpaDesignerAttributeValueExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const multiple = Boolean(cfg.multiple);
  const elements = multiple ? findAll(cfg) : [findOne(cfg)].filter(Boolean);
  if (elements.length === 0) return { ok: false, error: "未找到元素", selector: cfg.selector || "" };
  const attr = String(cfg.attributeName || "").trim();
  if (!attr) return { ok: false, error: "属性名称不能为空", selector: cfg.selector || "" };
  const propNames = new Set(["value", "checked", "selected", "disabled", "innerText", "textContent", "innerHTML", "href", "src"]);
  const readValue = (el) => {
    if (propNames.has(attr) && attr in el) return el[attr];
    const value = el.getAttribute(attr);
    return value == null && attr in el ? el[attr] : value;
  };
  if (String(cfg.action || "get") === "set") {
    const nextValue = cfg.attributeValue == null ? "" : String(cfg.attributeValue);
    const previous = elements.map(readValue);
    for (const el of elements) {
      if (propNames.has(attr) && attr in el) el[attr] = nextValue;
      else el.setAttribute(attr, nextValue);
      dispatchInputEvents(el);
    }
    return { ok: true, action: "set", selector: cfg.selector || "", attributeName: attr, value: nextValue, previousValue: multiple ? previous : previous[0], count: elements.length };
  }
  const values = elements.map(readValue);
  return { ok: true, action: "get", selector: cfg.selector || "", attributeName: attr, value: multiple ? values : values[0], values, count: elements.length };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerJavaScriptCodeExpression(payload map[string]any) string {
	return fmt.Sprintf(`(async () => {
  const payload = %s;
  const variables = payload.variables || {};
  const last = payload.last || {};
  const assignedVariables = {};
  const nextCalls = [];
  const ctx = Object.assign({}, variables, last, { variables, last, $data: variables, $last: last });
  function automaNextBlock(value) {
    nextCalls.push(value);
    return value;
  }
  function automaSetVariable(name, value) {
    const key = String(name || "").trim();
    if (key) assignedVariables[key] = value;
    return value;
  }
  function automaRefData(keyword, path) {
    const source = keyword === "last" ? last : variables;
    if (!path) return source;
    return String(path).split(".").reduce((current, part) => current == null ? undefined : current[part], source);
  }
  async function automaExecWorkflow() {
    throw new Error("当前 Designer Runner 尚未支持在 JavaScript 节点内调用子工作流");
  }
  try {
    const AsyncFunction = Object.getPrototypeOf(async function(){}).constructor;
    const source = String(payload.code || "");
    const result = await AsyncFunction(
      "ctx",
      "variables",
      "last",
      "$data",
      "$last",
      "automaNextBlock",
      "automaSetVariable",
      "automaRefData",
      "automaExecWorkflow",
      "with (ctx) {\n" + source + "\n}"
    )(ctx, variables, last, variables, last, automaNextBlock, automaSetVariable, automaRefData, automaExecWorkflow);
    return {
      ok: true,
      context: payload.context || "website",
      value: result === undefined && nextCalls.length > 0 ? nextCalls[nextCalls.length - 1] : result,
      nextCalled: nextCalls.length > 0,
      nextPayloads: nextCalls,
      assignedVariables
    };
  } catch (error) {
    return { ok: false, error: String(error && error.message ? error.message : error), assignedVariables };
  }
})()`, rpaDesignerJSONLiteral(payload))
}

func rpaDesignerTriggerEventExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const elements = Boolean(cfg.multiple) ? findAll(cfg) : [findOne(cfg)].filter(Boolean);
  if (elements.length === 0) return { ok: false, error: "未找到元素", selector: cfg.selector || "" };
  const eventName = String(cfg.eventName || cfg.name || "").trim() || "click";
  const eventType = String(cfg.eventType || "").trim();
  const params = Object.assign({ bubbles: true, cancelable: true }, cfg.eventParams || {});
  function makeEvent() {
    const lower = eventName.toLowerCase();
    if (eventType === "mouse-event" || ["click", "dblclick", "mouseup", "mousedown", "mouseenter", "mouseleave", "mouseover", "mouseout", "mousemove"].includes(lower)) return new MouseEvent(eventName, params);
    if (eventType === "keyboard-event" || ["keydown", "keyup", "keypress"].includes(lower)) return new KeyboardEvent(eventName, params);
    if (eventType === "input-event" || lower === "input") return new InputEvent(eventName, params);
    if (eventType === "wheel-event" || lower === "wheel") return new WheelEvent(eventName, params);
    if (eventType === "touch-event" && typeof TouchEvent !== "undefined") return new TouchEvent(eventName, params);
    return new Event(eventName, params);
  }
  for (const el of elements) {
    if (eventName === "focus" && typeof el.focus === "function") el.focus();
    else if (eventName === "blur" && typeof el.blur === "function") el.blur();
    else el.dispatchEvent(makeEvent());
  }
  return { ok: true, selector: cfg.selector || "", eventName, eventType, count: elements.length };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerSwitchToExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const el = findOne(cfg);
  if (!el) return { ok: false, error: "未找到 iframe", selector: cfg.selector || "" };
  const tag = tagName(el);
  if (tag !== "iframe" && tag !== "frame") return { ok: false, error: "目标元素不是 iframe/frame", tagName: tag, selector: cfg.selector || "" };
  const rect = el.getBoundingClientRect();
  let sameOrigin = false;
  let frameTitle = "";
  try {
    sameOrigin = !!el.contentWindow && !!el.contentDocument;
    frameTitle = sameOrigin ? (el.contentDocument.title || "") : "";
  } catch (_) {}
  return {
    ok: true,
    selector: cfg.selector || "",
    windowType: cfg.windowType || "iframe",
    tagName: tag,
    src: el.src || el.getAttribute("src") || "",
    name: el.name || el.getAttribute("name") || "",
    id: el.id || "",
    sameOrigin,
    frameTitle,
    rect: {
      x: rect.x,
      y: rect.y,
      width: rect.width,
      height: rect.height,
      top: rect.top,
      left: rect.left,
      right: rect.right,
      bottom: rect.bottom
    }
  };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerUploadFileMarkExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const el = findOne(cfg);
  if (!el) return { ok: false, error: "未找到上传元素", selector: cfg.selector || "" };
  const tag = tagName(el);
  const input = tag === "input" ? el : el.querySelector && el.querySelector('input[type="file"]');
  if (!input || tagName(input) !== "input" || String(input.type || "").toLowerCase() !== "file") {
    return { ok: false, error: "目标不是 input[type=file]", selector: cfg.selector || "", tagName: tag };
  }
  input.setAttribute("data-lemon-rpa-upload", String(cfg.__uploadMarker || ""));
  try { input.scrollIntoView({ block: "center", inline: "center", behavior: "instant" }); } catch (_) {}
  return { ok: true, selector: cfg.selector || "", multiple: Boolean(input.multiple), accept: input.accept || "", tagName: "input" };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerUploadFileAfterExpression(marker string) string {
	return fmt.Sprintf(`(() => {
  const marker = %s;
  const el = document.querySelector('[data-lemon-rpa-upload="' + marker.replace(/"/g, '\\"') + '"]');
  if (!el) return { ok: false };
  el.dispatchEvent(new Event("input", { bubbles: true }));
  el.dispatchEvent(new Event("change", { bubbles: true }));
  el.removeAttribute("data-lemon-rpa-upload");
  return { ok: true };
})()`, rpaDesignerJSONLiteral(marker))
}

func rpaDesignerHoverElementExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const elements = Boolean(cfg.multiple) ? findAll(cfg) : [findOne(cfg)].filter(Boolean);
  if (elements.length === 0) return { ok: false, error: "未找到元素", selector: cfg.selector || "" };
  const events = ["mouseover", "mouseenter", "mousemove"];
  for (const el of elements) {
    try { el.scrollIntoView({ block: "center", inline: "center", behavior: "instant" }); } catch (_) {}
    const rect = el.getBoundingClientRect();
    for (const eventName of events) {
      el.dispatchEvent(new MouseEvent(eventName, {
        bubbles: true,
        cancelable: true,
        clientX: rect.left + rect.width / 2,
        clientY: rect.top + rect.height / 2
      }));
    }
  }
  return { ok: true, selector: cfg.selector || "", count: elements.length };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerSaveAssetsExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const type = String(cfg.type || "element");
  const resources = [];
  function absolutize(value) {
    const raw = String(value || "").trim();
    if (!raw) return "";
    try { return new URL(raw, location.href).href; } catch (_) { return raw; }
  }
  function resourceFromElement(el, index) {
    const tag = tagName(el);
    const raw = el.currentSrc || el.src || el.href || el.getAttribute("src") || el.getAttribute("href") || el.getAttribute("poster") || "";
    return {
      index,
      tagName: tag,
      url: absolutize(raw),
      text: textOf(el),
      type: el.getAttribute("type") || "",
      alt: el.getAttribute("alt") || ""
    };
  }
  if (type === "url") {
    const url = absolutize(cfg.url || "");
    if (!url) return { ok: false, error: "资源 URL 不能为空" };
    resources.push({ index: 1, tagName: "", url, text: "" });
  } else {
    const elements = Boolean(cfg.multiple) ? findAll(cfg) : [findOne(cfg)].filter(Boolean);
    if (elements.length === 0) return { ok: false, error: "未找到资源元素", selector: cfg.selector || "" };
    elements.forEach((el, index) => resources.push(resourceFromElement(el, index + 1)));
  }
  const first = resources.find(item => item.url);
  if (!first) return { ok: false, error: "元素没有可保存的 src/href/poster 资源" };
  return { ok: true, selector: cfg.selector || "", url: first.url, filename: cfg.filename || "", resources, count: resources.length };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerFocusExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const selector = String(cfg.selector || "").trim();
  const el = selector ? findOne(cfg) : (document.activeElement || document.body || document.documentElement);
  if (!el) return { ok: false, error: "未找到按键目标", selector };
  try { el.scrollIntoView({ block: "center", inline: "center", behavior: "instant" }); } catch (_) {}
  if (typeof el.focus === "function") el.focus();
  return { ok: true, selector, tagName: tagName(el), text: textOf(el) };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerCreateElementExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const target = findOne(cfg) || document.body || document.documentElement;
  if (!target) return { ok: false, error: "未找到创建元素的插入位置", selector: cfg.selector || "" };
  const html = String(cfg.html || "");
  const css = String(cfg.css || "");
  const javascript = String(cfg.javascript || "");
  const preloadScripts = Array.isArray(cfg.preloadScripts) ? cfg.preloadScripts : [];
  let insertedCount = 0;
  if (css) {
    const style = document.createElement("style");
    style.setAttribute("data-lemon-rpa-created", "style");
    style.textContent = css;
    document.head.appendChild(style);
    insertedCount += 1;
  }
  for (const item of preloadScripts) {
    if (!item || !item.src) continue;
    if (item.type === "style") {
      const link = document.createElement("link");
      link.rel = "stylesheet";
      link.href = item.src;
      document.head.appendChild(link);
      insertedCount += 1;
    } else {
      const script = document.createElement("script");
      script.src = item.src;
      script.async = false;
      document.head.appendChild(script);
      insertedCount += 1;
    }
  }
  if (html) {
    const insertAt = String(cfg.insertAt || "after");
    if (insertAt === "before") target.insertAdjacentHTML("afterbegin", html);
    else if (insertAt === "after") target.insertAdjacentHTML("beforeend", html);
    else if (insertAt === "prev-sibling") target.insertAdjacentHTML("beforebegin", html);
    else if (insertAt === "next-sibling") target.insertAdjacentHTML("afterend", html);
    else if (insertAt === "replace") target.outerHTML = html;
    else target.insertAdjacentHTML("beforeend", html);
    insertedCount += 1;
  }
  if (javascript) {
    try {
      Function("target", "config", javascript)(target, cfg);
    } catch (error) {
      return { ok: false, error: String(error && error.message ? error.message : error), selector: cfg.selector || "" };
    }
  }
  return { ok: true, selector: cfg.selector || "", insertAt: cfg.insertAt || "after", insertedCount };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerLoopElementsExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  %s
  const elements = findAll(cfg);
  const cssEscape = window.CSS && CSS.escape ? CSS.escape.bind(CSS) : (value) => String(value).replace(/[^a-zA-Z0-9_-]/g, "\\$&");
  function nthOfType(el) {
    let index = 1;
    let node = el;
    while ((node = node.previousElementSibling)) {
      if (node.tagName === el.tagName) index += 1;
    }
    return index;
  }
  function selectorFor(el) {
    if (!el || el.nodeType !== 1) return "";
    if (el.id) return "#" + cssEscape(el.id);
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1 && node !== document.documentElement) {
      let part = node.tagName.toLowerCase();
      if (node.classList && node.classList.length) part += "." + Array.from(node.classList).slice(0, 2).map(cssEscape).join(".");
      const parent = node.parentElement;
      if (parent) {
        const same = Array.from(parent.children).filter(child => child.tagName === node.tagName);
        if (same.length > 1) part += ":nth-of-type(" + nthOfType(node) + ")";
      }
      parts.unshift(part);
      node = parent;
    }
    return parts.join(" > ");
  }
  const items = elements.map((el, index) => {
    const rect = el.getBoundingClientRect();
    return {
      index,
      tagName: tagName(el),
      text: textOf(el),
      selector: selectorFor(el),
      href: el.href || "",
      src: el.currentSrc || el.src || "",
      rect: {
        x: rect.x,
        y: rect.y,
        width: rect.width,
        height: rect.height,
        top: rect.top,
        left: rect.left,
        right: rect.right,
        bottom: rect.bottom
      }
    };
  });
  return { ok: true, selector: cfg.selector || "", count: items.length, items };
})()`, rpaDesignerJSONLiteral(config), rpaDesignerDOMHelpersScript())
}

func rpaDesignerHandleDialogExpression(config map[string]any) string {
	return fmt.Sprintf(`(() => {
  const cfg = %s;
  const accept = cfg.accept !== false && cfg.accept !== "false";
  const promptText = cfg.promptText == null ? "" : String(cfg.promptText);
  const native = window.__lemonRpaNativeDialogs || {
    alert: window.alert,
    confirm: window.confirm,
    prompt: window.prompt
  };
  window.__lemonRpaNativeDialogs = native;
  window.__lemonRpaDialogLog = Array.isArray(window.__lemonRpaDialogLog) ? window.__lemonRpaDialogLog : [];
  window.alert = function(message) {
    window.__lemonRpaDialogLog.push({ type: "alert", message: String(message || ""), accepted: true, at: new Date().toISOString() });
    return undefined;
  };
  window.confirm = function(message) {
    window.__lemonRpaDialogLog.push({ type: "confirm", message: String(message || ""), accepted: accept, at: new Date().toISOString() });
    return accept;
  };
  window.prompt = function(message, defaultValue) {
    window.__lemonRpaDialogLog.push({ type: "prompt", message: String(message || ""), defaultValue: String(defaultValue || ""), accepted: accept, promptText, at: new Date().toISOString() });
    return accept ? promptText : null;
  };
  return { ok: true, accept, promptText, handled: ["alert", "confirm", "prompt"] };
})()`, rpaDesignerJSONLiteral(config))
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

func cloneAnyMap(input map[string]any) map[string]any {
	out := map[string]any{}
	for key, value := range input {
		out[key] = value
	}
	return out
}

func rpaDesignerFindTabTarget(targets []windowSyncTarget, activeIndex int, config map[string]any) (windowSyncTarget, int, error) {
	if len(targets) == 0 {
		return windowSyncTarget{}, -1, nil
	}
	findBy := strings.TrimSpace(rpaDesignerConfigString(config, "findTabBy", "match-patterns"))
	switch findBy {
	case "next-tab":
		if activeIndex < 0 {
			activeIndex = 0
		}
		index := (activeIndex + 1) % len(targets)
		return targets[index], index, nil
	case "prev-tab":
		if activeIndex < 0 {
			activeIndex = 0
		}
		index := activeIndex - 1
		if index < 0 {
			index = len(targets) - 1
		}
		return targets[index], index, nil
	case "tab-index":
		index := rpaDesignerConfigInt(config, "tabIndex", 0)
		if index < 0 || index >= len(targets) {
			return windowSyncTarget{}, -1, fmt.Errorf("标签页索引超出范围: %d", index)
		}
		return targets[index], index, nil
	case "tab-title":
		filter := strings.TrimSpace(rpaDesignerConfigString(config, "tabTitle", ""))
		if filter == "" {
			return windowSyncTarget{}, -1, nil
		}
		for index, target := range targets {
			if rpaDesignerTextMatchesFilter(target.Title, filter) {
				return target, index, nil
			}
		}
		return windowSyncTarget{}, -1, nil
	default:
		pattern := strings.TrimSpace(firstNonEmptyString(config["matchPattern"], config["url"]))
		if pattern == "" {
			return windowSyncTarget{}, -1, nil
		}
		for index, target := range targets {
			if rpaDesignerURLMatchesFilter(target.Url, pattern) {
				return target, index, nil
			}
		}
		return windowSyncTarget{}, -1, nil
	}
}

func rpaDesignerTargetByID(debugPort int, targetID string, fallbackURL string) (windowSyncTarget, error) {
	targetID = strings.TrimSpace(targetID)
	var lastErr error
	for attempt := 0; attempt < 8; attempt++ {
		targets, err := pageWebSocketTargets(debugPort)
		if err != nil {
			lastErr = err
		} else {
			for _, target := range targets {
				if target.Id == targetID && target.Id != "" {
					return target, nil
				}
			}
			if fallback := findWindowSyncTargetByURL(targets, fallbackURL); strings.TrimSpace(fallback.Id) != "" {
				return fallback, nil
			}
		}
		invalidatePageWebSocketTargets(debugPort)
		time.Sleep(150 * time.Millisecond)
	}
	if lastErr != nil {
		return windowSyncTarget{}, lastErr
	}
	return windowSyncTarget{}, fmt.Errorf("未找到创建的标签页 target: %s", targetID)
}

func rpaDesignerTargetIDSet(targets []windowSyncTarget) map[string]bool {
	out := make(map[string]bool, len(targets))
	for _, target := range targets {
		if strings.TrimSpace(target.Id) != "" {
			out[target.Id] = true
		}
	}
	return out
}

func rpaDesignerURLMatchesFilter(rawURL string, filter string) bool {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return false
	}
	if strings.EqualFold(filter, "<all_urls>") || filter == "*" {
		return true
	}
	for _, part := range regexp.MustCompile(`[\r\n,]+`).Split(filter, -1) {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		if rpaDesignerSingleURLFilterMatch(rawURL, item) {
			return true
		}
	}
	return false
}

func rpaDesignerSingleURLFilterMatch(rawURL string, filter string) bool {
	if strings.EqualFold(filter, "<all_urls>") || filter == "*" {
		return true
	}
	if normalizeWindowSyncTargetURL(rawURL) == normalizeWindowSyncTargetURL(filter) {
		return true
	}
	if strings.Contains(filter, "*") {
		pattern := "^" + strings.ReplaceAll(regexp.QuoteMeta(filter), `\*`, ".*") + "$"
		if matched, err := regexp.MatchString(pattern, rawURL); err == nil && matched {
			return true
		}
	}
	if regex, err := regexp.Compile(filter); err == nil && regex.MatchString(rawURL) {
		return true
	}
	return strings.Contains(strings.ToLower(rawURL), strings.ToLower(filter))
}

func rpaDesignerTextMatchesFilter(value string, filter string) bool {
	value = strings.TrimSpace(value)
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return false
	}
	if strings.Contains(filter, "*") {
		pattern := "^" + strings.ReplaceAll(regexp.QuoteMeta(filter), `\*`, ".*") + "$"
		if matched, err := regexp.MatchString("(?i)"+pattern, value); err == nil && matched {
			return true
		}
	}
	if regex, err := regexp.Compile(filter); err == nil && regex.MatchString(value) {
		return true
	}
	return strings.Contains(strings.ToLower(value), strings.ToLower(filter))
}

func rpaDesignerFilePathsFromConfig(config map[string]any) ([]string, error) {
	rawPaths := rpaDesignerStringSliceFromAny(config["filePaths"])
	if single := strings.TrimSpace(rpaDesignerConfigString(config, "filePath", "")); single != "" {
		rawPaths = append(rawPaths, single)
	}
	out := make([]string, 0, len(rawPaths))
	for _, raw := range rawPaths {
		path := strings.TrimSpace(raw)
		if path == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(path), "http://") || strings.HasPrefix(strings.ToLower(path), "https://") {
			return nil, fmt.Errorf("CDP 文件上传当前只支持本地文件路径: %s", path)
		}
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(absolute)
		if err != nil {
			return nil, fmt.Errorf("上传文件不存在: %s", absolute)
		}
		if info.IsDir() {
			return nil, fmt.Errorf("上传路径不能是目录: %s", absolute)
		}
		out = append(out, absolute)
	}
	return out, nil
}

func rpaDesignerStringSliceFromAny(value any) []string {
	switch typed := value.(type) {
	case []string:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if text := strings.TrimSpace(item); text != "" {
				out = append(out, text)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if text := strings.TrimSpace(fmt.Sprint(item)); text != "" && text != "<nil>" {
				out = append(out, text)
			}
		}
		return out
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return []string{}
		}
		parts := regexp.MustCompile(`[\r\n]+`).Split(text, -1)
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			if item := strings.TrimSpace(part); item != "" {
				out = append(out, item)
			}
		}
		return out
	default:
		return []string{}
	}
}

func rpaDesignerNodeIDForSelector(wsURL string, selector string) (int, error) {
	if strings.TrimSpace(selector) == "" {
		return 0, fmt.Errorf("DOM 查询 selector 不能为空")
	}
	rootResult, err := cdpCallWebSocket(wsURL, "DOM.getDocument", map[string]any{"depth": 1, "pierce": true})
	if err != nil {
		return 0, err
	}
	root, _ := rootResult["root"].(map[string]any)
	rootID := intFromAny(root["nodeId"])
	if rootID == 0 {
		return 0, fmt.Errorf("无法获取页面 DOM 根节点")
	}
	queryResult, err := cdpCallWebSocket(wsURL, "DOM.querySelector", map[string]any{
		"nodeId":   rootID,
		"selector": selector,
	})
	if err != nil {
		return 0, err
	}
	nodeID := intFromAny(queryResult["nodeId"])
	if nodeID == 0 {
		return 0, fmt.Errorf("未找到 DOM 节点: %s", selector)
	}
	return nodeID, nil
}

func rpaDesignerFetchAsset(ctx context.Context, assetURL string) (map[string]interface{}, error) {
	assetURL = strings.TrimSpace(assetURL)
	if assetURL == "" {
		return nil, fmt.Errorf("资源 URL 不能为空")
	}
	if strings.HasPrefix(strings.ToLower(assetURL), "data:") {
		return rpaDesignerDecodeDataURL(assetURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Trace-Browser-RPA/1.0")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("资源下载失败: %s", resp.Status)
	}
	const maxBytes = 8 * 1024 * 1024
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBytes {
		return nil, fmt.Errorf("资源超过当前 Designer Runner 预览限制 8MB")
	}
	encoded := base64.StdEncoding.EncodeToString(body)
	return map[string]interface{}{
		"statusCode":        resp.StatusCode,
		"contentType":       resp.Header.Get("Content-Type"),
		"bytes":             len(body),
		"dataBase64":        encoded,
		"dataBase64Preview": rpaDesignerTruncate(encoded, 160),
		"savedToFile":       false,
	}, nil
}

func rpaDesignerDecodeDataURL(assetURL string) (map[string]interface{}, error) {
	raw := strings.TrimPrefix(assetURL, "data:")
	parts := strings.SplitN(raw, ",", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("Data URL 格式无效")
	}
	meta := parts[0]
	dataPart := parts[1]
	contentType := "text/plain"
	if prefix := strings.Split(meta, ";")[0]; strings.TrimSpace(prefix) != "" {
		contentType = prefix
	}
	var body []byte
	var err error
	if strings.Contains(strings.ToLower(meta), ";base64") {
		body, err = base64.StdEncoding.DecodeString(dataPart)
	} else {
		decoded, decodeErr := url.QueryUnescape(dataPart)
		if decodeErr != nil {
			err = decodeErr
		} else {
			body = []byte(decoded)
		}
	}
	if err != nil {
		return nil, err
	}
	encoded := base64.StdEncoding.EncodeToString(body)
	return map[string]interface{}{
		"statusCode":        200,
		"contentType":       contentType,
		"bytes":             len(body),
		"dataBase64":        encoded,
		"dataBase64Preview": rpaDesignerTruncate(encoded, 160),
		"savedToFile":       false,
	}, nil
}

type rpaDesignerDownloadFileInfo struct {
	Size    int64
	ModTime time.Time
}

func rpaDesignerDownloadDir() (string, error) {
	dir := filepath.Join(os.TempDir(), "Trace-Browser", "RPA-Downloads")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("创建 RPA 下载目录失败: %w", err)
	}
	return dir, nil
}

func rpaDesignerWriteBase64DownloadFile(dataBase64 string, filename string, contentType string, onConflict string) (string, error) {
	body, err := base64.StdEncoding.DecodeString(strings.TrimSpace(dataBase64))
	if err != nil {
		return "", fmt.Errorf("解码文件内容失败: %w", err)
	}
	dir, err := rpaDesignerDownloadDir()
	if err != nil {
		return "", err
	}
	filename = rpaDesignerSafeFilename(filename)
	if filename == "" {
		filename = fmt.Sprintf("rpa-file-%d", time.Now().UnixNano())
	}
	if filepath.Ext(filename) == "" {
		filename += rpaDesignerExtensionFromContentType(contentType, ".bin")
	}
	target := filepath.Join(dir, filename)
	if _, err := os.Stat(target); err == nil {
		switch strings.TrimSpace(onConflict) {
		case "overwrite":
			if err := os.Remove(target); err != nil {
				return "", err
			}
		default:
			target = rpaDesignerUniquePath(target)
		}
	}
	if err := os.WriteFile(target, body, 0644); err != nil {
		return "", err
	}
	return target, nil
}

func rpaDesignerFilenameFromURL(rawURL string, fallback string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err == nil {
		name := rpaDesignerSafeFilename(filepath.Base(parsed.Path))
		if name != "" && name != "." {
			return name
		}
	}
	if strings.TrimSpace(fallback) != "" {
		return fallback
	}
	return fmt.Sprintf("asset-%d", time.Now().UnixNano())
}

func rpaDesignerExtensionFromContentType(contentType string, fallback string) string {
	lower := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	switch lower {
	case "image/png":
		return ".png"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "text/html":
		return ".html"
	case "text/plain":
		return ".txt"
	case "application/json":
		return ".json"
	default:
		if fallback != "" {
			return fallback
		}
		return ".bin"
	}
}

func rpaDesignerDownloadSnapshot(dir string) map[string]rpaDesignerDownloadFileInfo {
	out := map[string]rpaDesignerDownloadFileInfo{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		out[filepath.Join(dir, entry.Name())] = rpaDesignerDownloadFileInfo{
			Size:    info.Size(),
			ModTime: info.ModTime(),
		}
	}
	return out
}

func rpaDesignerWaitDownloadedFile(ctx context.Context, dir string, before map[string]rpaDesignerDownloadFileInfo, timeoutMS int) (string, error) {
	if timeoutMS <= 0 {
		timeoutMS = 20000
	}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		entries, err := os.ReadDir(dir)
		if err == nil {
			var newestPath string
			var newestMod time.Time
			for _, entry := range entries {
				if entry.IsDir() || rpaDesignerDownloadTempName(entry.Name()) {
					continue
				}
				path := filepath.Join(dir, entry.Name())
				info, err := entry.Info()
				if err != nil {
					continue
				}
				previous, existed := before[path]
				changed := !existed || previous.Size != info.Size() || !previous.ModTime.Equal(info.ModTime())
				if changed && info.ModTime().After(newestMod) {
					newestPath = path
					newestMod = info.ModTime()
				}
			}
			if newestPath != "" {
				return newestPath, nil
			}
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("等待下载文件超时")
		}
		if err := rpaDesignerSleep(ctx, 300); err != nil {
			return "", err
		}
	}
}

func rpaDesignerDownloadTempName(name string) bool {
	value := strings.ToLower(strings.TrimSpace(name))
	return strings.HasSuffix(value, ".crdownload") || strings.HasSuffix(value, ".tmp") || strings.HasSuffix(value, ".download")
}

func rpaDesignerRenameDownloadedFile(path string, filename string, onConflict string) (string, error) {
	filename = rpaDesignerSafeFilename(filename)
	if filename == "" {
		return path, nil
	}
	target := filepath.Join(filepath.Dir(path), filename)
	if strings.EqualFold(filepath.Clean(path), filepath.Clean(target)) {
		return path, nil
	}
	if _, err := os.Stat(target); err == nil {
		switch strings.TrimSpace(onConflict) {
		case "overwrite":
			if err := os.Remove(target); err != nil {
				return "", err
			}
		default:
			target = rpaDesignerUniquePath(target)
		}
	}
	if err := os.Rename(path, target); err != nil {
		return "", err
	}
	return target, nil
}

func rpaDesignerSafeFilename(filename string) string {
	filename = strings.TrimSpace(filepath.Base(filename))
	if filename == "." || filename == string(filepath.Separator) {
		return ""
	}
	replacer := strings.NewReplacer("<", "_", ">", "_", ":", "_", `"`, "_", "/", "_", `\`, "_", "|", "_", "?", "_", "*", "_")
	return strings.TrimSpace(replacer.Replace(filename))
}

func rpaDesignerUniquePath(path string) string {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for index := 1; index < 1000; index++ {
		candidate := fmt.Sprintf("%s (%d)%s", base, index, ext)
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
	return fmt.Sprintf("%s-%d%s", base, time.Now().UnixNano(), ext)
}

func rpaDesignerCookieParams(session *rpaDesignerTargetSession, config map[string]any) (map[string]any, error) {
	if rpaDesignerConfigBool(config, "useJson", false) {
		raw := strings.TrimSpace(rpaDesignerConfigString(config, "jsonCode", "{}"))
		if raw == "" {
			raw = "{}"
		}
		var parsed map[string]any
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
			return nil, fmt.Errorf("Cookie JSON 解析失败: %w", err)
		}
		return parsed, nil
	}
	cookieType := strings.TrimSpace(rpaDesignerConfigString(config, "type", "get"))
	params := map[string]any{}
	targetURL := strings.TrimSpace(rpaDesignerConfigString(config, "url", ""))
	if targetURL == "" && session != nil {
		targetURL = session.Target.Url
	}
	if targetURL != "" {
		params["url"] = targetURL
	}
	if name := strings.TrimSpace(rpaDesignerConfigString(config, "name", "")); name != "" {
		params["name"] = name
	}
	if path := strings.TrimSpace(rpaDesignerConfigString(config, "path", "")); path != "" {
		params["path"] = path
	}
	if domain := strings.TrimSpace(rpaDesignerConfigString(config, "domain", "")); domain != "" {
		params["domain"] = domain
	}
	if cookieType == "set" {
		if strings.TrimSpace(stringFromAny(params["name"])) == "" {
			return nil, fmt.Errorf("设置 Cookie 需要填写 name")
		}
		params["value"] = rpaDesignerConfigString(config, "value", "")
		params["secure"] = rpaDesignerConfigBool(config, "secure", false)
		params["httpOnly"] = rpaDesignerConfigBool(config, "httpOnly", false)
		if sameSite := rpaDesignerSameSiteValue(rpaDesignerConfigString(config, "sameSite", "")); sameSite != "" {
			params["sameSite"] = sameSite
		}
		if !rpaDesignerConfigBool(config, "session", false) {
			if expires := rpaDesignerCookieExpires(config); expires > 0 {
				params["expires"] = expires
			}
		}
		if strings.TrimSpace(stringFromAny(params["url"])) == "" && strings.TrimSpace(stringFromAny(params["domain"])) == "" {
			return nil, fmt.Errorf("设置 Cookie 需要填写 url 或 domain")
		}
	}
	if cookieType == "remove" {
		if strings.TrimSpace(stringFromAny(params["name"])) == "" {
			return nil, fmt.Errorf("删除 Cookie 需要填写 name")
		}
		if strings.TrimSpace(stringFromAny(params["url"])) == "" && strings.TrimSpace(stringFromAny(params["domain"])) == "" {
			return nil, fmt.Errorf("删除 Cookie 需要填写 url 或 domain")
		}
	}
	return params, nil
}

func rpaDesignerRunCookieGet(session *rpaDesignerTargetSession, config map[string]any, params map[string]any) (map[string]interface{}, error) {
	getAll := rpaDesignerConfigBool(config, "getAll", false)
	var result map[string]any
	var err error
	if getAll {
		result, err = cdpCallWebSocket(session.Target.WebSocketURL, "Network.getAllCookies", nil)
	} else {
		urlValue := strings.TrimSpace(stringFromAny(params["url"]))
		if urlValue == "" {
			urlValue = session.Target.Url
		}
		result, err = cdpCallWebSocket(session.Target.WebSocketURL, "Network.getCookies", map[string]any{"urls": []string{urlValue}})
	}
	if err != nil {
		return nil, err
	}
	cookies := rpaDesignerCookieList(result["cookies"])
	cookies = rpaDesignerFilterCookies(cookies, params, getAll)
	output := map[string]interface{}{
		"ok":      true,
		"action":  "get",
		"getAll":  getAll,
		"count":   len(cookies),
		"cookies": cookies,
	}
	if !getAll {
		if len(cookies) == 0 {
			output["value"] = ""
		} else {
			output["cookie"] = cookies[0]
			output["value"] = cookies[0]["value"]
		}
	}
	variableName := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", ""))
	if variableName != "" {
		if getAll {
			output["variable:"+variableName] = cookies
		} else {
			output["variable:"+variableName] = output["value"]
		}
	}
	return output, nil
}

func rpaDesignerCookieList(value any) []map[string]interface{} {
	raw, ok := value.([]any)
	if !ok {
		return []map[string]interface{}{}
	}
	out := make([]map[string]interface{}, 0, len(raw))
	for _, item := range raw {
		if mapped, ok := item.(map[string]any); ok {
			next := map[string]interface{}{}
			for key, val := range mapped {
				next[key] = val
			}
			out = append(out, next)
		}
	}
	return out
}

func rpaDesignerFilterCookies(cookies []map[string]interface{}, params map[string]any, allowPartial bool) []map[string]interface{} {
	name := strings.TrimSpace(stringFromAny(params["name"]))
	domain := strings.TrimSpace(stringFromAny(params["domain"]))
	path := strings.TrimSpace(stringFromAny(params["path"]))
	secure, hasSecure := params["secure"].(bool)
	out := make([]map[string]interface{}, 0, len(cookies))
	for _, cookie := range cookies {
		if name != "" && stringFromAny(cookie["name"]) != name {
			continue
		}
		if domain != "" && !strings.Contains(stringFromAny(cookie["domain"]), domain) {
			continue
		}
		if path != "" && stringFromAny(cookie["path"]) != path {
			continue
		}
		if allowPartial && hasSecure && boolFromAny(cookie["secure"]) != secure {
			continue
		}
		out = append(out, cookie)
	}
	return out
}

func rpaDesignerSameSiteValue(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "strict", "no_restriction", "none":
		if strings.EqualFold(strings.TrimSpace(value), "none") || strings.EqualFold(strings.TrimSpace(value), "no_restriction") {
			return "None"
		}
		return "Strict"
	case "lax":
		return "Lax"
	default:
		return ""
	}
}

func rpaDesignerCookieExpires(config map[string]any) float64 {
	value := strings.TrimSpace(rpaDesignerConfigString(config, "expirationDate", ""))
	if value == "" {
		return 0
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0
	}
	return number
}

type rpaDesignerKeyStroke struct {
	Sequence  string
	Key       string
	Code      string
	Text      string
	KeyCode   int
	Modifiers int
}

func rpaDesignerKeySequencesFromConfig(config map[string]any) []string {
	action := strings.TrimSpace(rpaDesignerConfigString(config, "action", "press-key"))
	if action == "multiple-keys" {
		text := strings.TrimSpace(rpaDesignerConfigString(config, "keysToPress", ""))
		if text == "" {
			return []string{}
		}
		parts := regexp.MustCompile(`[\r\n,]+`).Split(text, -1)
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			if item := strings.TrimSpace(part); item != "" {
				out = append(out, item)
			}
		}
		return out
	}
	key := strings.TrimSpace(rpaDesignerConfigString(config, "keys", ""))
	if key == "" {
		return []string{}
	}
	return []string{key}
}

func rpaDesignerParseKeySequence(sequence string) (rpaDesignerKeyStroke, bool) {
	sequence = strings.TrimSpace(sequence)
	if sequence == "" {
		return rpaDesignerKeyStroke{}, false
	}
	parts := strings.Split(sequence, "+")
	modifiers := 0
	keyPart := ""
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		switch strings.ToLower(item) {
		case "ctrl", "control":
			modifiers |= 2
		case "alt", "option":
			modifiers |= 1
		case "meta", "cmd", "command", "win", "windows":
			modifiers |= 4
		case "shift":
			modifiers |= 8
		default:
			keyPart = item
		}
	}
	if keyPart == "" {
		keyPart = strings.TrimSpace(parts[len(parts)-1])
	}
	key, code, text, keyCode, ok := rpaDesignerKeyDefinition(keyPart, modifiers)
	if !ok {
		return rpaDesignerKeyStroke{}, false
	}
	return rpaDesignerKeyStroke{
		Sequence:  sequence,
		Key:       key,
		Code:      code,
		Text:      text,
		KeyCode:   keyCode,
		Modifiers: modifiers,
	}, true
}

func rpaDesignerKeyDefinition(value string, modifiers int) (string, string, string, int, bool) {
	raw := strings.TrimSpace(value)
	if raw == "" {
		return "", "", "", 0, false
	}
	aliases := map[string]string{
		"esc":    "Escape",
		"escape": "Escape",
		"enter":  "Enter",
		"return": "Enter",
		"space":  "Space",
		"del":    "Delete",
		"delete": "Delete",
		"left":   "ArrowLeft",
		"right":  "ArrowRight",
		"up":     "ArrowUp",
		"down":   "ArrowDown",
	}
	if alias, ok := aliases[strings.ToLower(raw)]; ok {
		raw = alias
	}
	special := map[string]struct {
		key     string
		code    string
		text    string
		keyCode int
	}{
		"Enter":      {"Enter", "Enter", "\r", 13},
		"Escape":     {"Escape", "Escape", "", 27},
		"Backspace":  {"Backspace", "Backspace", "", 8},
		"Tab":        {"Tab", "Tab", "\t", 9},
		"Space":      {" ", "Space", " ", 32},
		"Delete":     {"Delete", "Delete", "", 46},
		"ArrowLeft":  {"ArrowLeft", "ArrowLeft", "", 37},
		"ArrowUp":    {"ArrowUp", "ArrowUp", "", 38},
		"ArrowRight": {"ArrowRight", "ArrowRight", "", 39},
		"ArrowDown":  {"ArrowDown", "ArrowDown", "", 40},
		"Home":       {"Home", "Home", "", 36},
		"End":        {"End", "End", "", 35},
		"PageUp":     {"PageUp", "PageUp", "", 33},
		"PageDown":   {"PageDown", "PageDown", "", 34},
	}
	if def, ok := special[raw]; ok {
		text := def.text
		if modifiers&7 != 0 {
			text = ""
		}
		return def.key, def.code, text, def.keyCode, true
	}
	if matched, _ := regexp.MatchString(`^F([1-9]|1[0-2])$`, raw); matched {
		number, _ := strconv.Atoi(strings.TrimPrefix(raw, "F"))
		return raw, raw, "", 111 + number, true
	}
	runes := []rune(raw)
	if len(runes) != 1 {
		return "", "", "", 0, false
	}
	ch := runes[0]
	if ch >= 'a' && ch <= 'z' {
		keyCode := int(ch - 'a' + 'A')
		text := string(ch)
		if modifiers&8 != 0 {
			text = strings.ToUpper(text)
		}
		if modifiers&7 != 0 {
			text = ""
		}
		return string(ch), "Key" + strings.ToUpper(string(ch)), text, keyCode, true
	}
	if ch >= 'A' && ch <= 'Z' {
		keyCode := int(ch)
		text := string(ch)
		if modifiers&7 != 0 {
			text = ""
		}
		return string(ch), "Key" + string(ch), text, keyCode, true
	}
	if ch >= '0' && ch <= '9' {
		keyCode := int(ch)
		text := string(ch)
		if modifiers&7 != 0 {
			text = ""
		}
		return string(ch), "Digit" + string(ch), text, keyCode, true
	}
	if ch >= 32 && ch <= 126 {
		text := string(ch)
		if modifiers&7 != 0 {
			text = ""
		}
		return string(ch), "", text, int(ch), true
	}
	return "", "", "", 0, false
}

func rpaDesignerDispatchKey(ctx context.Context, wsURL string, stroke rpaDesignerKeyStroke, pressMS int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	base := map[string]any{
		"key":                   stroke.Key,
		"code":                  stroke.Code,
		"windowsVirtualKeyCode": stroke.KeyCode,
		"nativeVirtualKeyCode":  stroke.KeyCode,
		"modifiers":             stroke.Modifiers,
	}
	down := cloneAnyMap(base)
	down["type"] = "rawKeyDown"
	if stroke.Text != "" && stroke.Modifiers&7 == 0 {
		down["text"] = stroke.Text
		down["unmodifiedText"] = stroke.Text
	}
	if _, err := cdpCallWebSocket(wsURL, "Input.dispatchKeyEvent", down); err != nil {
		return err
	}
	if pressMS > 0 {
		if err := rpaDesignerSleep(ctx, pressMS); err != nil {
			return err
		}
	}
	if stroke.Text != "" && stroke.Modifiers&7 == 0 {
		charEvent := cloneAnyMap(base)
		charEvent["type"] = "char"
		charEvent["text"] = stroke.Text
		charEvent["unmodifiedText"] = stroke.Text
		if _, err := cdpCallWebSocket(wsURL, "Input.dispatchKeyEvent", charEvent); err != nil {
			return err
		}
	}
	up := cloneAnyMap(base)
	up["type"] = "keyUp"
	_, err := cdpCallWebSocket(wsURL, "Input.dispatchKeyEvent", up)
	return err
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

func rpaDesignerOptionalMapFromAny(value any) map[string]interface{} {
	if raw, ok := value.(map[string]interface{}); ok {
		return raw
	}
	return map[string]interface{}{}
}

func rpaDesignerPlainMapFromAny(value any) map[string]interface{} {
	out, _ := rpaDesignerPlainMapFromAnyOK(value)
	return out
}

func rpaDesignerPlainMapFromAnyOK(value any) (map[string]interface{}, bool) {
	if raw, ok := value.(map[string]interface{}); ok {
		return raw, true
	}
	if raw, ok := value.(map[string]any); ok {
		out := map[string]interface{}{}
		for key, val := range raw {
			out[key] = val
		}
		return out, true
	}
	return map[string]interface{}{}, false
}

func rpaDesignerOptionalAnyMap(value any) map[string]any {
	if raw, ok := value.(map[string]any); ok {
		return raw
	}
	if raw, ok := value.(map[string]interface{}); ok {
		out := map[string]any{}
		for key, val := range raw {
			out[key] = val
		}
		return out
	}
	return map[string]any{}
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

func rpaDesignerFirstConfiguredValue(values ...any) any {
	for _, value := range values {
		if value == nil {
			continue
		}
		if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
			continue
		}
		return value
	}
	return ""
}

func rpaDesignerMarshalJSON(value any, fallback string) string {
	data, err := json.Marshal(value)
	if err != nil || len(data) == 0 {
		return fallback
	}
	return string(data)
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

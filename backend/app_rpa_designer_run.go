package backend

import (
	"context"
	"fmt"
	"strings"
	"time"
	"trace-browser/backend/internal/logger"

	"trace-browser/backend/internal/rpa"
	"trace-browser/backend/internal/rpa/authorization"
	"trace-browser/backend/internal/rpaassistant/grounding"
)

type rpaDesignerFrozenDependency struct {
	Kind        string
	ID          string
	WorkflowID  string
	Name        string
	PackageType string
	Definition  rpaDesignerWorkflowDefinition
}

type rpaDesignerDOMFreshness struct {
	expected string
	capture  func(context.Context) (string, error)
}

func (f *rpaDesignerDOMFreshness) Before(ctx context.Context) error {
	current, err := f.capture(ctx)
	if err != nil {
		return err
	}
	if current != f.expected {
		return rpaDesignerDOMStaleError()
	}
	return nil
}

func (f *rpaDesignerDOMFreshness) After(ctx context.Context) error {
	current, err := f.capture(ctx)
	if err != nil {
		return err
	}
	f.expected = current
	return nil
}

type rpaDesignerRunEffects struct {
	resolveSession   func(profileID string) (rpaDesignerTargetSession, error)
	startSession     func(input RpaDesignerSessionStartInput) (*RpaDesignerSessionInfo, error)
	ensureInjectable func(session rpaDesignerTargetSession) (rpaDesignerTargetSession, error)
	clearProfileData func(profileID string) (map[string]interface{}, error)
	executeNode      func(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error)
	emitRunEvent     func(event RpaDesignerRunEvent)
}

func (a *App) RpaDesignerRunCancel(input RpaDesignerRunCancelInput) error {
	runID := strings.TrimSpace(input.RunID)
	if runID == "" {
		return fmt.Errorf("缺少 Designer 运行 ID")
	}
	rpaDesignerActiveRuns.mu.Lock()
	run, ok := rpaDesignerActiveRuns.runs[runID]
	rpaDesignerActiveRuns.mu.Unlock()
	if !ok || run.Cancel == nil {
		return fmt.Errorf("Designer 运行已结束或不存在: %s", runID)
	}
	run.Cancel()
	a.emitRpaDesignerRunEvent(RpaDesignerRunEvent{RunID: runID, EventType: "cancel-requested", Status: "running"})
	return nil
}

func (a *App) RpaDesignerRun(ctx context.Context, input RpaDesignerRunInput) (*RpaDesignerRunResult, error) {
	return a.rpaDesignerRun(ctx, input, authorization.RunOriginInteractive)
}

func (a *App) rpaDesignerRunPlan(ctx context.Context, input RpaDesignerRunInput) (*RpaDesignerRunResult, error) {
	input.RunMode = string(authorization.InteractiveRunWorkflow)
	return a.rpaDesignerRun(ctx, input, authorization.RunOriginDesignerPlan)
}

func (a *App) rpaDesignerRunTask(ctx context.Context, input RpaDesignerRunInput) (*RpaDesignerRunResult, error) {
	input.RunMode = string(authorization.InteractiveRunWorkflow)
	return a.rpaDesignerRun(ctx, input, authorization.RunOriginRPATask)
}

func (a *App) rpaDesignerRun(ctx context.Context, input RpaDesignerRunInput, origin authorization.RunOrigin) (*RpaDesignerRunResult, error) {
	if a == nil {
		return nil, fmt.Errorf("应用尚未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(input.RunID) == "" {
		input.RunID = fmt.Sprintf("designer-run-%d", time.Now().UnixNano())
	}
	prepared, err := a.prepareRpaDesignerAuthorization(ctx, input, origin)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.RepairCheckpointID) != "" {
		if origin != authorization.RunOriginInteractive {
			return nil, &authorization.Error{Code: authorization.CodeRepairResumeMismatch, Message: "repair resume is interactive-only"}
		}
		resume, authorizeErr := a.authorizeRpaDesignerRepairResume(ctx, input, prepared)
		if authorizeErr != nil {
			return nil, authorizeErr
		}
		prepared.resume = resume
	} else {
		if err := a.authorizeRpaDesignerPreparedRun(input.TrialPermitID, origin, prepared); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	snapshot := prepared.snapshot
	var session rpaDesignerTargetSession
	definition := prepared.definition
	resumeContext := prepared.resume
	workflowID := snapshot.WorkflowID
	profileID := snapshot.ProfileID
	startNodeID := snapshot.StartNodeID
	runMode := string(snapshot.Mode)
	if origin != authorization.RunOriginInteractive {
		runMode = origin.String()
	}
	settings := cloneAnyMap(snapshot.Settings)
	rpaDesignerApplyRunSettingsOverride(settings, input.SettingsOverrideJSON)
	startedAt := time.Now()
	runID := snapshot.RunID
	timeoutMS := intFromAnyWithDefault(settings["runnerTimeoutMs"], 600000)
	var cancel context.CancelFunc
	if timeoutMS > 0 {
		ctx, cancel = context.WithTimeout(ctx, time.Duration(timeoutMS)*time.Millisecond)
	} else {
		ctx, cancel = context.WithCancel(ctx)
	}
	rpaDesignerActiveRuns.mu.Lock()
	rpaDesignerActiveRuns.runs[runID] = rpaDesignerActiveRun{Cancel: cancel, WorkflowID: workflowID}
	rpaDesignerActiveRuns.mu.Unlock()
	defer func() {
		rpaDesignerActiveRuns.mu.Lock()
		delete(rpaDesignerActiveRuns.runs, runID)
		rpaDesignerActiveRuns.mu.Unlock()
		cancel()
	}()

	result := &RpaDesignerRunResult{
		RunID: runID, WorkflowID: workflowID, Status: "running", RunMode: runMode,
		ProfileID: profileID, TargetURL: normalizeRpaDesignerURL(snapshot.TargetURL),
		StartedAt: startedAt.Format(time.RFC3339Nano), Steps: []RpaDesignerStepLog{}, Variables: map[string]interface{}{},
	}

	preflightResetNodeID := ""
	var preflightResetOutput map[string]interface{}
	// 入口重置预检：触发器后第一个节点是 reset-browser-data 时，在浏览器启动前
	// 清空用户数据并重置指纹（这是 reset 唯一可用的执行时机）。
	// workflow 模式与 from-node 模式均生效——from-node 的起始节点能到达 reset 时
	// 同样先重置；single-node 单节点调试不重置；断点恢复不重置（保持现场）。
	if snapshot.Mode != authorization.InteractiveRunSingleNode && resumeContext == nil {
		entryResetNodeID := rpaDesignerEntryResetNodeID(definition)
		if entryResetNodeID != "" && startNodeID != "" && startNodeID != entryResetNodeID {
			// from-node 模式：这里还没构建执行用的索引，临时建一份做可达性判断。
			tempNodesByID := make(map[string]rpaDesignerWorkflowNode, len(definition.Nodes))
			for _, node := range definition.Nodes {
				if strings.TrimSpace(node.ID) != "" {
					tempNodesByID[node.ID] = node
				}
			}
			tempOutgoing := make(map[string][]rpaDesignerWorkflowEdge)
			for _, edge := range definition.Edges {
				if strings.TrimSpace(edge.Source) != "" && strings.TrimSpace(edge.Target) != "" {
					tempOutgoing[edge.Source] = append(tempOutgoing[edge.Source], edge)
				}
			}
			if !rpaDesignerReachableFromStart(definition, tempNodesByID, tempOutgoing, startNodeID, entryResetNodeID) {
				entryResetNodeID = ""
			}
		}
		if entryResetNodeID != "" {
			preflightResetNodeID = entryResetNodeID
			preflightResetOutput, err = a.clearRpaDesignerRunProfileData(profileID)
			if err != nil {
				a.finishRpaDesignerRunWithError(result, startedAt, "failed", err.Error())
				return nil, err
			}
		}
	}

	sessionInfo, startErr := a.startRpaDesignerRunSession(RpaDesignerSessionStartInput{ProfileID: profileID, TargetURL: snapshot.TargetURL})
	if startErr != nil {
		a.finishRpaDesignerRunWithError(result, startedAt, "failed", startErr.Error())
		return nil, startErr
	}
	if sessionInfo == nil {
		err = fmt.Errorf("RPA Designer session start returned no session")
		a.finishRpaDesignerRunWithError(result, startedAt, "failed", err.Error())
		return nil, err
	}
	session, err = a.resolveRpaDesignerRunSession(sessionInfo.ProfileID)
	if err != nil {
		a.finishRpaDesignerRunWithError(result, startedAt, "failed", err.Error())
		return nil, err
	}
	session, err = a.ensureRpaDesignerRunTarget(session)
	if err != nil {
		a.finishRpaDesignerRunWithError(result, startedAt, "failed", err.Error())
		return nil, err
	}
	// 目标身份严格校验仅针对已绑定在线目标的运行（TargetID 非空）。
	// 冷启动（未连接页面，TargetID 为空）由会话启动逻辑按输入 URL 打开新目标。
	if preflightResetNodeID == "" && origin == authorization.RunOriginInteractive && strings.TrimSpace(snapshot.TargetID) != "" && !rpaDesignerTargetIdentityMatches(snapshot.TargetID, snapshot.TargetURL, session) {
		return nil, rpaDesignerTargetMismatchError()
	}
	// 入口重置节点的 URL 校验仅在显式输入了目标 URL 时生效；冷启动未填 URL 时
	// 浏览器落在启动页即可——重置预检已在浏览器启动前完成，工作流会自行导航。
	if preflightResetNodeID != "" && strings.TrimSpace(snapshot.TargetURL) != "" && normalizeRpaDesignerURL(snapshot.TargetURL) != normalizeRpaDesignerURL(session.Target.Url) {
		return nil, rpaDesignerTargetMismatchError()
	}
	// 非交互来源（plan/task）目标身份软校验：目标偏移不阻断调度运行（运行畅通），
	// 但记录告警随运行结果持久化，供管理页展示偏差。
	if origin != authorization.RunOriginInteractive && strings.TrimSpace(snapshot.TargetURL) != "" &&
		normalizeRpaDesignerURL(snapshot.TargetURL) != normalizeRpaDesignerURL(session.Target.Url) {
		warning := fmt.Sprintf("调度目标偏移：配置目标 %s，实际目标 %s", snapshot.TargetURL, session.Target.Url)
		result.Warnings = append(result.Warnings, warning)
		logger.New("RPA Run").Warn("调度运行目标偏移", logger.F("run_id", runID), logger.F("configured", snapshot.TargetURL), logger.F("actual", session.Target.Url))
	}

	result.TargetURL = session.Target.Url
	runCtx := &rpaDesignerRunContext{
		Variables: cloneInterfaceMap(snapshot.InitialVariables), LastOutput: map[string]interface{}{}, LastOK: true,
		RunID: runID, WorkflowID: workflowID, Settings: settings, CallStack: rpaDesignerInitialCallStack(workflowID),
		FrozenDependencies:      rpaDesignerRunDependencies(origin, snapshot.Dependencies),
		EmailWorkflowDefinition: &definition,
		SMSWorkflowDefinition:   &definition,
		PreflightResetNodeID:    preflightResetNodeID, PreflightResetNodeOutput: preflightResetOutput,
	}
	if resumeContext != nil {
		runCtx.Variables = cloneInterfaceMap(resumeContext.Variables)
		runCtx.LastOutput = cloneInterfaceMap(resumeContext.LastOutput)
		runCtx.LastOK = resumeContext.LastOK
		if len(resumeContext.CallStack) > 0 {
			runCtx.CallStack = append([]string(nil), resumeContext.CallStack...)
		}
	}
	result.Variables = runCtx.Variables

	nodesByID := make(map[string]rpaDesignerWorkflowNode, len(definition.Nodes))
	outgoing := make(map[string][]rpaDesignerWorkflowEdge)
	incoming := make(map[string][]rpaDesignerWorkflowEdge)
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
		incoming[edge.Target] = append(incoming[edge.Target], edge)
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
	expectedDOMSignature := strings.TrimSpace(snapshot.BindingVerification.DOMSignature)
	if rpaDesignerRunUsesAssistantDOMFreshness(origin, input.RepairCheckpointID) && expectedDOMSignature != "" {
		currentSignature, signatureErr := a.captureRpaDesignerDOMSignature(ctx, profileID, session.Target.Id)
		if signatureErr != nil {
			return nil, signatureErr
		}
		if preflightResetNodeID != "" {
			expectedDOMSignature = currentSignature
		} else if currentSignature != expectedDOMSignature {
			return nil, rpaDesignerDOMStaleError()
		}
		runCtx.DOMFreshness = &rpaDesignerDOMFreshness{
			expected: expectedDOMSignature,
			capture: func(captureCtx context.Context) (string, error) {
				return a.captureRpaDesignerDOMSignature(captureCtx, profileID, session.Target.Id)
			},
		}
	}
	a.emitRpaDesignerRunEvent(RpaDesignerRunEvent{RunID: result.RunID, EventType: "started", Status: result.Status, Run: result})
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
		if snapshot.Mode != authorization.InteractiveRunSingleNode && stepIndex > 0 && rpaDesignerNodeHasBreakpoint(current) {
			if skipBreakpointNodeID == current.ID {
				skipBreakpointNodeID = ""
			} else {
				pauseReason := "命中调试断点，已在执行前暂停"
				pauseContext := rpaDesignerBuildResumeContext(current, runCtx, stepIndex, pauseReason)
				rawStep := a.rpaDesignerPausedStep(&session, current, runCtx, stepIndex, pauseReason, pauseContext)
				step := rpaDesignerCompactStepLog(rawStep)
				result.Steps = append(result.Steps, step)
				result.PauseContext = pauseContext
				a.emitRpaDesignerRunEvent(RpaDesignerRunEvent{RunID: result.RunID, EventType: "step", Status: "paused", Step: &step})
				status = "paused"
				runError = pauseReason
				break
			}
		}
		executingNode := current
		linkedGetContentNode, hasLinkedGetContentNode := rpaDesignerWorkflowNode{}, false
		if snapshot.Mode != authorization.InteractiveRunSingleNode {
			linkedGetContentNode, hasLinkedGetContentNode = rpaDesignerLinkedGetContentNode(current, outgoing, nodesByID)
		}
		if hasLinkedGetContentNode {
			executingNode = rpaDesignerNodeWithLinkedGetContent(current, linkedGetContentNode)
		}
		if rpaDesignerShouldUnboundContinuousScroll(current, linkedGetContentNode, hasLinkedGetContentNode, outgoing, incoming, nodesByID) {
			executingNode.Config = cloneAnyMap(executingNode.Config)
			executingNode.Config["__unboundedContinuousScroll"] = true
		}
		checkpointID := a.captureRpaDesignerRepairCheckpoint(ctx, snapshot, prepared.assessment.Level, current, incoming[current.ID], nodesByID, runCtx, stepIndex, session)
		rawStep := a.runRpaDesignerNode(ctx, &session, executingNode, runCtx, stepIndex)
		step := rpaDesignerCompactStepLog(rawStep)
		result.Steps = append(result.Steps, step)
		a.emitRpaDesignerRunEvent(RpaDesignerRunEvent{RunID: result.RunID, EventType: "step", Status: step.Status, Step: &step})
		rpaDesignerApplyNodeOutput(runCtx, rawStep.Output, rawStep.Status)
		if rawStep.Status == "cancelled" {
			a.revokeRpaDesignerRepairCheckpoint(checkpointID)
			status = "cancelled"
			runError = rawStep.Error
			break
		}
		if rawStep.Status == "failed" {
			if snapshot.Mode != authorization.InteractiveRunSingleNode {
				if fallback, ok := rpaDesignerFailureRouteEdge(outgoing[current.ID], rawStep.Output); ok {
					a.revokeRpaDesignerRepairCheckpoint(checkpointID)
					current = nodesByID[fallback.Target]
					continue
				}
			}
			if boolFromAny(rawStep.Output["agentPauseRequested"]) {
				a.revokeRpaDesignerRepairCheckpoint(checkpointID)
				pauseReason := firstNonEmptyString(rawStep.Error, "AI 接管需要人工处理")
				result.PauseContext = rpaDesignerBuildResumeContext(current, runCtx, stepIndex, pauseReason)
				status = "paused"
				runError = pauseReason
				break
			}
			takeoverConfig := rpaDesignerResolveTakeoverSettings(settings)
			if takeoverConfig.Enabled {
				takeoverStartedAt := time.Now()
				bundle := a.rpaDesignerBuildFailureBundle(ctx, &session, runID, workflowID, stepIndex, current, incoming, outgoing, nodesByID, rawStep.Error, runCtx)
				takeover := a.rpaDesignerFailureTakeover(ctx, &session, bundle, runCtx, takeoverConfig)
				takeoverStep := rpaDesignerTakeoverStepLog(bundle, takeover, takeoverStartedAt)
				result.Steps = append(result.Steps, takeoverStep)
				a.emitRpaDesignerRunEvent(RpaDesignerRunEvent{RunID: result.RunID, EventType: "step", Status: takeoverStep.Status, Step: &takeoverStep})
				a.revokeRpaDesignerRepairCheckpoint(checkpointID)
				// 把 AI 分析结论回填到失败步骤的输出，前端失败详情直接展示
				// 原因假设与修复建议，一键进入既有 AI 修复流程（静态修复候选闭环）。
				if len(result.Steps) >= 2 {
					if failedStep := &result.Steps[len(result.Steps)-2]; failedStep.StepID == rawStep.StepID {
						if failedStep.Output == nil {
							failedStep.Output = map[string]interface{}{}
						}
						failedStep.Output["aiRepairSuggestion"] = map[string]interface{}{
							"classification": bundle.Classification,
							"rootCause":      takeover.Output["rootCauseHypothesis"],
							"suggestedFix":   takeover.Output["suggestedFix"],
							"canAutoRecover": takeover.Output["canAutoRecover"],
							"takeoverStatus": takeover.Status,
							"summary":        takeover.Summary,
						}
						a.emitRpaDesignerRunEvent(RpaDesignerRunEvent{RunID: result.RunID, EventType: "step", Status: failedStep.Status, Step: failedStep})
					}
				}
				if takeover.Recovered {
					rpaDesignerApplyNodeOutput(runCtx, takeover.Output, "success")
					if snapshot.Mode == authorization.InteractiveRunSingleNode {
						break
					}
					nextEdge, nextOK := a.rpaDesignerNextEdge(ctx, session, outgoing[current.ID], runCtx)
					if nextOK {
						if nextNode, nodeOK := nodesByID[nextEdge.Target]; nodeOK {
							current = nextNode
							continue
						}
					}
					break
				}
				status = "failed"
				runError = strings.TrimSpace(strings.TrimSpace(rawStep.Error) + "；" + takeover.Summary)
				break
			}
			status = "failed"
			runError = rawStep.Error
			break
		}
		a.revokeRpaDesignerRepairCheckpoint(checkpointID)
		if snapshot.Mode == authorization.InteractiveRunSingleNode {
			break
		}
		if rpaDesignerOutputStopsWorkflow(rawStep.Output) {
			break
		}
		nextEdge, ok := a.rpaDesignerNextEdge(ctx, session, outgoing[current.ID], runCtx)
		if !ok {
			break
		}
		if hasLinkedGetContentNode && nextEdge.Target == linkedGetContentNode.ID && rpaDesignerLinkedGetContentCaptured(rawStep.Output, linkedGetContentNode.ID) {
			followingEdge, followingOK := a.rpaDesignerNextEdge(ctx, session, outgoing[linkedGetContentNode.ID], runCtx)
			if !followingOK {
				break
			}
			followingNode, followingExists := nodesByID[followingEdge.Target]
			if !followingExists {
				status = "failed"
				runError = fmt.Sprintf("连线目标节点不存在: %s", followingEdge.Target)
				break
			}
			current = followingNode
			continue
		}
		nextNode, ok := nodesByID[nextEdge.Target]
		if !ok {
			status = "failed"
			runError = fmt.Sprintf("连线目标节点不存在: %s", nextEdge.Target)
			break
		}
		if rpaDesignerControlFlowBlocksNext(current, nextEdge, runCtx) {
			break
		}
		current = nextNode
	}
	if status == "success" && executedSteps >= 200 && strings.TrimSpace(current.ID) != "" {
		status = "failed"
		runError = "Designer 试运行超过 200 步，可能存在循环或未收敛的分支"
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
	if status == "success" || status == "cancelled" {
		a.revokeRpaDesignerRepairRun(result.RunID)
	}
	a.persistRpaDesignerRunResult(result)
	if status != "paused" {
		result.Variables = rpaDesignerVariableLogSummary(runCtx.Variables)
	}
	a.emitRpaDesignerRunEvent(RpaDesignerRunEvent{
		RunID: result.RunID, EventType: rpaDesignerRunFinalEventType(status), Status: result.Status, Run: result, Error: runError,
	})
	return result, nil
}

// authorizeRpaDesignerPreparedRun 运行畅通原则：工作流里的节点（无论用户放置还是
// AI 生成）都可以运行。风险评估只决定交互式运行是否需要一次确认（TrialPermit），
// 不再阻止任何运行：prohibited 语义已在运行时评估中消除，plan/task 调度由用户
// 配置即视为授权，高风险直接运行；交互式运行携带许可票据时校验其有效性。
func (a *App) authorizeRpaDesignerPreparedRun(permitID string, origin authorization.RunOrigin, prepared rpaPreparedAuthorization) error {
	if prepared.assessment.Level != authorization.RiskHigh {
		return nil
	}
	if origin != authorization.RunOriginInteractive || strings.TrimSpace(permitID) == "" || a.rpaTrialPermits == nil {
		return nil
	}
	return a.rpaTrialPermits.Consume(strings.TrimSpace(permitID), prepared.snapshot, prepared.assessment)
}

func (a *App) resolveRpaDesignerRunSession(profileID string) (rpaDesignerTargetSession, error) {
	if a != nil && a.rpaDesignerRunEffects != nil && a.rpaDesignerRunEffects.resolveSession != nil {
		return a.rpaDesignerRunEffects.resolveSession(profileID)
	}
	return a.rpaDesignerSessionForProfile(profileID)
}

func (a *App) startRpaDesignerRunSession(input RpaDesignerSessionStartInput) (*RpaDesignerSessionInfo, error) {
	if a != nil && a.rpaDesignerRunEffects != nil && a.rpaDesignerRunEffects.startSession != nil {
		return a.rpaDesignerRunEffects.startSession(input)
	}
	return a.RpaDesignerSessionStart(input)
}

func (a *App) ensureRpaDesignerRunTarget(session rpaDesignerTargetSession) (rpaDesignerTargetSession, error) {
	if a != nil && a.rpaDesignerRunEffects != nil && a.rpaDesignerRunEffects.ensureInjectable != nil {
		return a.rpaDesignerRunEffects.ensureInjectable(session)
	}
	return a.ensureRpaDesignerInjectableTarget(session)
}

func (a *App) clearRpaDesignerRunProfileData(profileID string) (map[string]interface{}, error) {
	if a != nil && a.rpaDesignerRunEffects != nil && a.rpaDesignerRunEffects.clearProfileData != nil {
		return a.rpaDesignerRunEffects.clearProfileData(profileID)
	}
	return a.rpaDesignerClearProfileDataBeforeBrowser(profileID)
}

func rpaDesignerTargetIdentityMatches(targetID, targetURL string, session rpaDesignerTargetSession) bool {
	return strings.TrimSpace(targetID) != "" && strings.TrimSpace(targetURL) != "" &&
		strings.TrimSpace(targetID) == strings.TrimSpace(session.Target.Id) &&
		strings.TrimSpace(targetURL) == strings.TrimSpace(session.Target.Url)
}

func rpaDesignerTargetMismatchError() error {
	return &authorization.Error{Code: authorization.CodeTrialPermitMismatch, Message: "live RPA target changed after authorization", Retriable: true}
}

func (a *App) captureRpaDesignerDOMSignature(ctx context.Context, profileID, targetID string) (string, error) {
	service, err := a.rpaAssistantGroundingService()
	if err != nil {
		return "", err
	}
	summary, err := service.Capture(ctx, grounding.CaptureRequest{ProfileID: profileID, TargetID: targetID})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(summary.DOMSignature) == "" {
		return "", rpaDesignerDOMStaleError()
	}
	return summary.DOMSignature, nil
}

func rpaDesignerDOMStaleError() error {
	return &authorization.Error{Code: authorization.CodeBindingStale, Message: "page changed after run authorization", Retriable: true}
}

func rpaDesignerRunUsesAssistantDOMFreshness(origin authorization.RunOrigin, repairCheckpointID string) bool {
	return origin == authorization.RunOriginInteractive && strings.TrimSpace(repairCheckpointID) != ""
}

func rpaDesignerRunDependencies(origin authorization.RunOrigin, input map[string]authorization.DependencySnapshot) map[string]rpaDesignerFrozenDependency {
	return rpaDesignerFrozenDependencies(input)
}

func rpaDesignerFrozenDependencies(input map[string]authorization.DependencySnapshot) map[string]rpaDesignerFrozenDependency {
	result := make(map[string]rpaDesignerFrozenDependency, len(input))
	for key, dependency := range input {
		result[key] = rpaDesignerFrozenDependency{
			Kind: dependency.Kind, ID: dependency.ID, WorkflowID: dependency.WorkflowID,
			Name: dependency.Name, PackageType: dependency.PackageType,
			Definition: rpaDesignerWorkflowDefinitionFromCanonical(dependency.Definition),
		}
	}
	return result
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
	a.emitRpaDesignerRunEvent(RpaDesignerRunEvent{RunID: result.RunID, EventType: rpaDesignerRunFinalEventType(status), Status: result.Status, Run: result, Error: message})
}

func (a *App) persistRpaDesignerRunResult(result *RpaDesignerRunResult) {
	if a == nil || result == nil || strings.TrimSpace(result.RunID) == "" {
		return
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return
	}
	resultForLog := rpaDesignerCompactRunResultForLog(result)
	resultJSON := rpaDesignerMarshalJSON(rpaDesignerSanitizeCredentialValue(resultForLog), "{}")
	storageJSON := rpaDesignerMarshalJSON(a.rpaDesignerProtectStorage(result.WorkflowID, rpaDesignerStorageFromVariables(result.Variables)), "{}")
	_, _ = dao.SaveDesignerRun(rpa.DesignerRunInput{
		RunID: result.RunID, WorkflowID: result.WorkflowID, RunMode: result.RunMode, StartNodeID: result.StartNode,
		ProfileID: result.ProfileID, TargetURL: result.TargetURL, Status: result.Status,
		StartedAt: result.StartedAt, EndedAt: result.EndedAt, DurationMs: result.DurationMs,
		Error: result.Error, ResultJSON: resultJSON, StorageJSON: storageJSON,
	})
}

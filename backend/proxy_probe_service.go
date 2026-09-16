package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
	"trace-browser/backend/internal/proxy"
)

type ProxyProbeKind string

const (
	ProxyProbeLatency             ProxyProbeKind = "latency"
	ProxyProbeIPHealth            ProxyProbeKind = "ip_health"
	proxyIPHealthExecutionTimeout                = 40 * time.Second

	ProxyProbePassed           = "passed"
	ProxyProbeTargetFailed     = "target_failed"
	ProxyProbeFrontUnavailable = "front_unavailable"
	ProxyProbeConfigError      = "config_error"
	ProxyProbeUntested         = "untested"
)

type ProxyProbeExecutionResult struct {
	ProxyID string
	RunID   string
	OK      bool
	Latency int64
	Data    map[string]interface{}
	Error   string
	Meta    config.BrowserProxyProbeMeta
}

type proxyProbeOptions struct {
	DefinitionKey string
	RunID         string
	Persist       bool
	CountFailure  bool
	Trigger       string
	Proxies       []config.BrowserProxy
	ShouldPersist func() bool
	Progress      func(stage string)
	// ProbeCtx 可选：由调用方提供的探测上下文及总预算。
	// 非 nil 时 probe 用它派生实际探测 ctx，优先于 service 级 ctx。
	ProbeCtx context.Context
}

func reportProxyProbeProgress(progress func(stage string), stage string) {
	if progress != nil && strings.TrimSpace(stage) != "" {
		progress(stage)
	}
}

type proxyFrontCandidate struct {
	Proxy     config.BrowserProxy
	Selection string
	Score     int64
	Explicit  int
}

type sharedProxyHealthProbe struct {
	done   chan struct{}
	result ProxyProbeExecutionResult
}

type ProxyProbeService struct {
	app               *App
	chainSlots        chan struct{}
	probeCtx          context.Context
	probeCancel       context.CancelFunc
	probeGate         sync.RWMutex
	probeStopped      atomic.Bool
	probeWG           sync.WaitGroup
	mu                sync.Mutex
	activeChain       map[string]int
	frontPenalty      map[string]int64
	riskQueue         chan proxyRiskSupplementJob
	riskPriorityQueue chan proxyRiskSupplementJob
	riskRoundQueue    chan proxyRiskSupplementRound
	riskStop          chan struct{}
	riskDone          chan struct{}
	riskMu            sync.Mutex
	riskPending       map[string]struct{}
	riskStopOnce      sync.Once
	healthMu          sync.Mutex
	healthActive      map[string]*sharedProxyHealthProbe
}

func NewProxyProbeService(app *App) *ProxyProbeService {
	probeCtx, probeCancel := context.WithCancel(context.Background())
	service := &ProxyProbeService{
		app: app, chainSlots: make(chan struct{}, 2), probeCtx: probeCtx, probeCancel: probeCancel,
		activeChain: make(map[string]int), frontPenalty: make(map[string]int64),
		healthActive: make(map[string]*sharedProxyHealthProbe),
	}
	if app != nil {
		service.riskQueue = make(chan proxyRiskSupplementJob, 256)
		// Manual checks and import-preview checks must not wait behind a large
		// startup/background enrichment backlog. IPPure itself remains
		// single-consumer; this queue only gives user-triggered work priority.
		service.riskPriorityQueue = make(chan proxyRiskSupplementJob, 512)
		// Batch/import/maintenance enrichment is represented as complete rounds.
		// A single consumer executes one node at a time and never overlaps rounds.
		service.riskRoundQueue = make(chan proxyRiskSupplementRound, 512)
		service.riskStop = make(chan struct{})
		service.riskDone = make(chan struct{})
		service.riskPending = make(map[string]struct{})
		go service.runRiskSupplementLoop()
		if app.browserMgr != nil && app.config != nil {
			service.scheduleStoredRiskSupplements(app.getLatestProxies())
		}
	}
	return service
}

func (s *ProxyProbeService) Stop() {
	if s == nil {
		return
	}
	s.probeGate.Lock()
	if !s.probeStopped.Swap(true) && s.probeCancel != nil {
		s.probeCancel()
	}
	s.probeGate.Unlock()
	if s.riskStop != nil {
		s.riskStopOnce.Do(func() { close(s.riskStop) })
	}
	if s.riskDone != nil {
		select {
		case <-s.riskDone:
		case <-time.After(3 * time.Second):
			logger.New("ProxyRisk").Warn("退出时等待风险补充任务停止超时，继续关闭应用")
		}
	}
	done := make(chan struct{})
	go func() {
		s.probeWG.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		logger.New("ProxyProbe").Warn("退出时等待代理探测停止超时，继续关闭内核管理器")
	}
}

func (s *ProxyProbeService) beginProbe() (context.Context, bool) {
	if s == nil {
		return nil, false
	}
	s.probeGate.RLock()
	defer s.probeGate.RUnlock()
	if s.probeStopped.Load() {
		return nil, false
	}
	s.probeWG.Add(1)
	if s.probeCtx == nil {
		return context.Background(), true
	}
	return s.probeCtx, true
}

func (s *ProxyProbeService) stoppedResult(proxyID string, kind ProxyProbeKind) ProxyProbeExecutionResult {
	return ProxyProbeExecutionResult{
		ProxyID: proxyID,
		Meta: config.BrowserProxyProbeMeta{
			Status: ProxyProbeUntested, ProbeKind: string(kind), ProbeMode: "shutdown",
			FailureStage: "application_shutdown", UpdatedAt: time.Now().Format(time.RFC3339Nano),
		},
	}
}

func (s *ProxyProbeService) isStopped() bool {
	return s == nil || s.probeStopped.Load()
}

func defaultProxyProbePolicy(mode string) config.BrowserProxyProbePolicy {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "direct"
	}
	return config.BrowserProxyProbePolicy{
		Mode: mode, FrontTargetType: "auto", AllowAutoFallback: true, AutoPoolScope: "all_healthy",
	}
}

func normalizeProxyProbePolicy(policy config.BrowserProxyProbePolicy, fallbackMode string) config.BrowserProxyProbePolicy {
	policy.Mode = strings.ToLower(strings.TrimSpace(policy.Mode))
	switch policy.Mode {
	case "inherit", "direct", "chain":
	default:
		policy.Mode = strings.ToLower(strings.TrimSpace(fallbackMode))
		if policy.Mode == "" {
			policy.Mode = "direct"
		}
	}
	policy.FrontTargetType = strings.ToLower(strings.TrimSpace(policy.FrontTargetType))
	if policy.FrontTargetType != "proxy_id" && policy.FrontTargetType != "country" && policy.FrontTargetType != "auto" {
		policy.FrontTargetType = "auto"
	}
	policy.AllowAutoFallback = true
	if strings.TrimSpace(policy.AutoPoolScope) == "" {
		policy.AutoPoolScope = "all_healthy"
	}
	seen := make(map[string]struct{})
	ids := make([]string, 0, len(policy.FrontProxyIds))
	for _, id := range policy.FrontProxyIds {
		id = strings.TrimSpace(id)
		key := strings.ToLower(id)
		if id == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		ids = append(ids, id)
	}
	policy.FrontProxyIds = ids
	policy.FrontCountry = strings.TrimSpace(policy.FrontCountry)
	return policy
}

func parseProxyProbePolicy(raw, fallbackMode string) config.BrowserProxyProbePolicy {
	policy := defaultProxyProbePolicy(fallbackMode)
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &policy)
	}
	return normalizeProxyProbePolicy(policy, fallbackMode)
}

func (s *ProxyProbeService) effectivePolicy(target config.BrowserProxy, override *config.BrowserProxyProbePolicy) config.BrowserProxyProbePolicy {
	if override != nil {
		return normalizeProxyProbePolicy(*override, "direct")
	}
	policy := parseProxyProbePolicy(target.ProbePolicyJSON, "inherit")
	if policy.Mode != "inherit" {
		return policy
	}
	if s != nil && s.app != nil && s.app.proxySourcePolicyDAO != nil && strings.TrimSpace(target.SourceID) != "" {
		if sourcePolicy, err := s.app.proxySourcePolicyDAO.Get(target.SourceID); err == nil {
			return parseProxyProbePolicy(sourcePolicy.ProbePolicyJSON, "direct")
		}
	}
	return defaultProxyProbePolicy("direct")
}

func (s *ProxyProbeService) Probe(targetProxyID string, kind ProxyProbeKind, override *config.BrowserProxyProbePolicy) ProxyProbeExecutionResult {
	return s.probe(targetProxyID, kind, override, proxyProbeOptions{Persist: true, Trigger: "manual", Proxies: s.app.getLatestProxies()})
}

func (s *ProxyProbeService) ProbePreview(targetProxyID string, kind ProxyProbeKind, override *config.BrowserProxyProbePolicy, proxies []config.BrowserProxy) ProxyProbeExecutionResult {
	return s.probe(targetProxyID, kind, override, proxyProbeOptions{Persist: false, Trigger: "preview", Proxies: proxies})
}

func (s *ProxyProbeService) ProbeMaintenance(targetProxyID string, kind ProxyProbeKind, proxies []config.BrowserProxy) ProxyProbeExecutionResult {
	return s.probe(targetProxyID, kind, nil, proxyProbeOptions{Persist: true, CountFailure: true, Trigger: "maintenance", Proxies: proxies})
}

func findProbeTarget(id string, proxies []config.BrowserProxy) (config.BrowserProxy, bool) {
	for _, item := range proxies {
		if strings.EqualFold(strings.TrimSpace(item.ProxyId), strings.TrimSpace(id)) {
			return item, true
		}
	}
	return config.BrowserProxy{}, false
}

func allowLocalApplicationProxyProbe(kind ProxyProbeKind, trigger string) bool {
	return (kind == ProxyProbeLatency || kind == ProxyProbeIPHealth) && isSingleInteractiveProbe(trigger)
}

func (s *ProxyProbeService) probe(targetProxyID string, kind ProxyProbeKind, override *config.BrowserProxyProbePolicy, options proxyProbeOptions) ProxyProbeExecutionResult {
	runID := strings.TrimSpace(options.RunID)
	if runID == "" {
		runID = newProxyProbeRunID(string(kind))
	}
	ctx, admitted := s.beginProbe()
	if !admitted {
		result := s.stoppedResult(targetProxyID, kind)
		result.RunID = runID
		return result
	}
	if options.ProbeCtx != nil {
		ctx = options.ProbeCtx
	}
	defer s.probeWG.Done()
	reportProxyProbeProgress(options.Progress, "resolve_policy")

	target, ok := findProbeTarget(targetProxyID, options.Proxies)
	if !ok || strings.TrimSpace(target.ProxyConfig) == "" {
		result := s.configError(targetProxyID, kind, "resolve_policy", "未找到代理配置")
		result.RunID = runID
		s.persistResult(target, kind, result, options)
		return result
	}
	if isLocalBrowserProxy(BrowserProxy(target)) && !allowLocalApplicationProxyProbe(kind, options.Trigger) {
		result := ProxyProbeExecutionResult{
			ProxyID: target.ProxyId,
			RunID:   runID,
			Error:   "应用代理仅支持用户手动单节点测延迟或 IP 健康检测，不参与批量或定时检测",
			Meta: config.BrowserProxyProbeMeta{
				Status:       ProxyProbeUntested,
				ProbeKind:    string(kind),
				ProbeMode:    "local",
				FailureStage: "skip_local_proxy",
				Error:        "应用代理仅支持用户手动单节点测延迟或 IP 健康检测，不参与批量或定时检测",
				UpdatedAt:    time.Now().Format(time.RFC3339),
			},
		}
		logger.New("ProxyProbe").Info("统一代理检测跳过内置应用代理",
			logger.F("target_proxy_id", target.ProxyId),
			logger.F("probe_kind", kind),
			logger.F("proxy_config", target.ProxyConfig),
		)
		return result
	}
	policy := s.effectivePolicy(target, override)
	options.DefinitionKey = proxyRuntimeIdentity(target) + "\x00" + target.ProbePolicyJSON + "\x00" + mustJSON(s.effectivePolicy(target, nil))
	log := logger.New("ProxyProbe")
	log.Info("统一代理检测开始",
		logger.F("run_id", runID), logger.F("trigger", options.Trigger),
		logger.F("target_proxy_id", target.ProxyId), logger.F("target_proxy_name", target.ProxyName),
		logger.F("probe_kind", kind), logger.F("probe_mode", policy.Mode),
		logger.F("preferred_front_proxy_ids", strings.Join(policy.FrontProxyIds, ",")),
	)
	execute := func() ProxyProbeExecutionResult {
		if policy.Mode == "chain" {
			return s.probeChain(ctx, target, kind, policy, options.Proxies, runID, options.Trigger, options.Progress)
		}
		if policy.Mode == "direct" {
			return s.probeDirect(ctx, target, kind, options.Proxies, runID, options.Trigger, options.Progress)
		}
		return s.configError(target.ProxyId, kind, "resolve_policy", "检测策略无法解析")
	}
	var result ProxyProbeExecutionResult
	if kind == ProxyProbeIPHealth {
		policyJSON, _ := json.Marshal(policy)
		sharedKey := proxyHealthReuseKey(target) + "\x00effective:" + string(policyJSON)
		result = s.runSharedIPHealthProbe(ctx, sharedKey, target.ProxyId, runID, execute, options.Progress)
	} else {
		result = execute()
	}
	result.RunID = runID
	if ctx.Err() != nil || s.isStopped() {
		stopped := s.stoppedResult(target.ProxyId, kind)
		stopped.RunID = runID
		return stopped
	}
	reportProxyProbeProgress(options.Progress, "persist_result")
	s.persistResult(target, kind, result, options)
	if kind == ProxyProbeIPHealth && result.OK {
		if options.Persist {
			trigger := strings.ToLower(strings.TrimSpace(options.Trigger))
			if !riskSupplementManagedByRound(trigger) {
				s.scheduleRiskSupplement(target, result, options.Proxies, trigger == "manual")
			}
		}
	}
	logFields := []logger.Field{
		logger.F("run_id", runID), logger.F("trigger", options.Trigger),
		logger.F("target_proxy_id", target.ProxyId), logger.F("probe_kind", kind),
		logger.F("probe_mode", result.Meta.ProbeMode), logger.F("front_selection", result.Meta.FrontSelection),
		logger.F("actual_front_proxy_id", result.Meta.ActualFrontProxyId),
		logger.F("attempted_front_proxy_ids", strings.Join(result.Meta.AttemptedFrontProxyIds, ",")),
		logger.F("failure_stage", result.Meta.FailureStage), logger.F("status", result.Meta.Status),
		logger.F("latency_ms", result.Latency), logger.F("error", result.Error),
	}
	if result.OK {
		log.Info("统一代理检测完成", logFields...)
	} else {
		log.Warn("统一代理检测未通过", logFields...)
	}
	return result
}

// runSharedIPHealthProbe prevents identical rows in split subscription
// resources from starting separate kernels and issuing the same health request
// concurrently. Every caller still persists/emits a result under its own ID.
func (s *ProxyProbeService) runSharedIPHealthProbe(
	ctx context.Context,
	key string,
	proxyID string,
	runID string,
	execute func() ProxyProbeExecutionResult,
	progressCallbacks ...func(stage string),
) ProxyProbeExecutionResult {
	var progress func(stage string)
	if len(progressCallbacks) > 0 {
		progress = progressCallbacks[0]
	}
	if execute == nil {
		return ProxyProbeExecutionResult{ProxyID: proxyID, RunID: runID, Error: "IP 健康检测执行器未初始化"}
	}
	if s == nil || strings.TrimSpace(key) == "" {
		return execute()
	}
	s.healthMu.Lock()
	if s.healthActive == nil {
		s.healthActive = make(map[string]*sharedProxyHealthProbe)
	}
	if active, exists := s.healthActive[key]; exists {
		s.healthMu.Unlock()
		reportProxyProbeProgress(progress, "wait_shared")
		select {
		case <-ctx.Done():
			result := s.stoppedResult(proxyID, ProxyProbeIPHealth)
			result.RunID = runID
			return result
		case <-active.done:
			return cloneSharedIPHealthResult(active.result, proxyID, runID)
		}
	}
	active := &sharedProxyHealthProbe{done: make(chan struct{})}
	s.healthActive[key] = active
	s.healthMu.Unlock()

	result := execute()
	active.result = result
	close(active.done)
	s.healthMu.Lock()
	delete(s.healthActive, key)
	s.healthMu.Unlock()
	return cloneSharedIPHealthResult(result, proxyID, runID)
}

func cloneSharedIPHealthResult(result ProxyProbeExecutionResult, proxyID, runID string) ProxyProbeExecutionResult {
	result.ProxyID = proxyID
	result.RunID = runID
	if result.Data != nil {
		if payload, err := json.Marshal(result.Data); err == nil {
			cloned := map[string]interface{}{}
			if json.Unmarshal(payload, &cloned) == nil {
				result.Data = cloned
			}
		}
	}
	result.Meta.PreferredFrontProxyIds = append([]string{}, result.Meta.PreferredFrontProxyIds...)
	result.Meta.AttemptedFrontProxyIds = append([]string{}, result.Meta.AttemptedFrontProxyIds...)
	return result
}

func (s *ProxyProbeService) probeDirect(ctx context.Context, target config.BrowserProxy, kind ProxyProbeKind, proxies []config.BrowserProxy, runID, trigger string, progress func(stage string)) ProxyProbeExecutionResult {
	trace := proxyProbeTrace{RunID: runID, Trigger: trigger, Mode: "direct", Index: 1, Total: 1}
	meta := config.BrowserProxyProbeMeta{ProbeKind: string(kind), ProbeMode: "direct", UpdatedAt: time.Now().Format(time.RFC3339Nano)}
	if kind == ProxyProbeLatency {
		r := runProxySpeedProbeWithRetryTraceContext(ctx, target.ProxyId, proxies, s.app.xrayMgr, s.app.singboxMgr, s.app.clashBridgeMgr, trace)
		meta.LatencyMs = r.LatencyMs
		if r.Ok {
			meta.Status = ProxyProbePassed
			return ProxyProbeExecutionResult{ProxyID: target.ProxyId, OK: true, Latency: r.LatencyMs, Meta: meta}
		}
		meta.Status, meta.FailureStage = classifyDirectProbeFailure(r.Error, "latency_request")
		meta.Error = r.Error
		return ProxyProbeExecutionResult{ProxyID: target.ProxyId, Latency: r.LatencyMs, Error: r.Error, Meta: meta}
	}
	data, err := runProxyIPHealthProbeWithRetryTraceContextProgress(ctx, target.ProxyId, proxies, s.app.xrayMgr, s.app.singboxMgr, s.app.clashBridgeMgr, trace, progress)
	if err == nil {
		meta.Status = ProxyProbePassed
		return ProxyProbeExecutionResult{ProxyID: target.ProxyId, OK: true, Data: data, Meta: meta}
	}
	meta.Status, meta.FailureStage = classifyDirectProbeFailure(err.Error(), "ip_health_request")
	meta.Error = err.Error()
	return ProxyProbeExecutionResult{ProxyID: target.ProxyId, Error: err.Error(), Meta: meta}
}

func classifyDirectProbeFailure(errorText, requestStage string) (string, string) {
	lower := strings.ToLower(strings.TrimSpace(errorText))
	for _, marker := range []string{"配置", "无法解析", "不支持", "管理器未初始化", "循环"} {
		if strings.Contains(lower, strings.ToLower(marker)) {
			return ProxyProbeConfigError, "resolve_policy"
		}
	}
	if strings.Contains(lower, "429") || strings.Contains(lower, "rate limit") {
		return ProxyProbeFrontUnavailable, requestStage
	}
	return ProxyProbeTargetFailed, requestStage
}

func (s *ProxyProbeService) probeChain(ctx context.Context, target config.BrowserProxy, kind ProxyProbeKind, policy config.BrowserProxyProbePolicy, proxies []config.BrowserProxy, runID, trigger string, progress func(stage string)) ProxyProbeExecutionResult {
	meta := config.BrowserProxyProbeMeta{
		ProbeKind: string(kind), ProbeMode: "chain", PreferredFrontProxyIds: append([]string{}, policy.FrontProxyIds...),
		UpdatedAt: time.Now().Format(time.RFC3339Nano),
	}
	reportProxyProbeProgress(progress, "select_front")
	candidates, incompatible := s.selectFrontCandidatesContext(ctx, target, policy, proxies)
	if len(candidates) == 0 {
		meta.Status = ProxyProbeFrontUnavailable
		meta.FailureStage = "select_front"
		if incompatible {
			meta.Status = ProxyProbeConfigError
			meta.Error = "当前最终节点需要 UDP，现有健康 HTTP/HTTPS 前置不兼容；请增加 SOCKS5 或支持 UDP 的前置节点"
		} else {
			meta.Error = "当前没有健康且协议兼容的前置节点，目标节点未判定失效"
		}
		return ProxyProbeExecutionResult{ProxyID: target.ProxyId, Error: meta.Error, Meta: meta}
	}

	endpointFailures := 0
	lastError := ""
	for index, candidate := range candidates {
		if index >= proxyLaunchMaxCandidates {
			break
		}
		if ctx.Err() != nil {
			return s.stoppedResult(target.ProxyId, kind)
		}
		if index >= 2 && endpointFailures >= 2 {
			break
		}
		meta.AttemptedFrontProxyIds = append(meta.AttemptedFrontProxyIds, candidate.Proxy.ProxyId)
		result, stage, err := s.executeChainAttempt(ctx, target, candidate.Proxy, kind, proxies, progress)
		if err == nil {
			meta.Status = ProxyProbePassed
			meta.FrontSelection = candidate.Selection
			meta.ActualFrontProxyId = candidate.Proxy.ProxyId
			meta.ActualFrontProxyName = candidate.Proxy.ProxyName
			meta.LatencyMs = result.Latency
			result.Meta = meta
			result.OK = true
			return result
		}
		lastError = err.Error()
		meta.FailureStage = stage
		if isProbeConfigurationError(lastError) {
			meta.Status = ProxyProbeConfigError
			meta.Error = lastError
			return ProxyProbeExecutionResult{ProxyID: target.ProxyId, Error: lastError, Meta: meta}
		}
		s.penalizeFront(candidate.Proxy.ProxyId)
		logger.New("ProxyProbe").Warn("链式检测候选失败",
			logger.F("run_id", runID), logger.F("trigger", trigger),
			logger.F("target_proxy_id", target.ProxyId), logger.F("actual_front_proxy_id", candidate.Proxy.ProxyId),
			logger.F("candidate_score", candidate.Score), logger.F("attempt", index+1),
			logger.F("failure_stage", stage), logger.F("error", lastError),
		)
		if stage == "latency_request" || stage == "ip_health_request" || stage == "connect_target" {
			endpointFailures++
		}
	}

	meta.Error = lastError
	if endpointFailures > 0 {
		// One compatible front is retried once before declaring a target failure.
		if len(candidates) == 1 && endpointFailures == 1 {
			reportProxyProbeProgress(progress, "retry_request")
			if !waitForProbeContext(ctx, 400*time.Millisecond) {
				return s.stoppedResult(target.ProxyId, kind)
			}
			meta.AttemptedFrontProxyIds = append(meta.AttemptedFrontProxyIds, candidates[0].Proxy.ProxyId)
			result, stage, err := s.executeChainAttempt(ctx, target, candidates[0].Proxy, kind, proxies, progress)
			if err == nil {
				meta.Status = ProxyProbePassed
				meta.FrontSelection = candidates[0].Selection
				meta.ActualFrontProxyId = candidates[0].Proxy.ProxyId
				meta.ActualFrontProxyName = candidates[0].Proxy.ProxyName
				meta.LatencyMs = result.Latency
				result.Meta = meta
				result.OK = true
				return result
			}
			lastError, meta.FailureStage = err.Error(), stage
			endpointFailures++
		}
		if endpointFailures >= 2 && !isProbeEndpointLimitError(lastError) {
			meta.Status = ProxyProbeTargetFailed
			meta.Error = lastError
			return ProxyProbeExecutionResult{ProxyID: target.ProxyId, Error: lastError, Meta: meta}
		}
	}
	meta.Status = ProxyProbeFrontUnavailable
	meta.FailureStage = firstNonEmpty(meta.FailureStage, "prepare_front")
	meta.Error = firstNonEmpty(lastError, "所有健康前置候选均不可用，目标节点未判定失效")
	return ProxyProbeExecutionResult{ProxyID: target.ProxyId, Error: meta.Error, Meta: meta}
}

func (s *ProxyProbeService) executeChainAttempt(ctx context.Context, target, front config.BrowserProxy, kind ProxyProbeKind, proxies []config.BrowserProxy, progress func(stage string)) (ProxyProbeExecutionResult, string, error) {
	reportProxyProbeProgress(progress, "prepare_chain")
	if _, err := s.app.availabilityService().verify(ctx, proxyRouteCandidate{exit: front}, proxies); err != nil {
		return ProxyProbeExecutionResult{}, "prepare_front", err
	}
	if !acquireBridgeProbe(ctx, false) {
		return ProxyProbeExecutionResult{}, "prepare_chain", ctx.Err()
	}
	defer releaseBridgeProbe()
	select {
	case s.chainSlots <- struct{}{}:
	case <-ctx.Done():
		return ProxyProbeExecutionResult{}, "shutdown", ctx.Err()
	}
	s.markActive(front.ProxyId, 1)
	upstream, release, err := NewProxyChainService(s.app).ResolveChainedProxyUpstreamWithProxiesContext(ctx, target, front, proxies)
	s.markActive(front.ProxyId, -1)
	<-s.chainSlots
	if err != nil {
		stage := "prepare_target"
		if strings.Contains(err.Error(), "前置节点") && strings.Contains(err.Error(), "准备失败") {
			stage = "prepare_front"
		}
		return ProxyProbeExecutionResult{}, stage, err
	}
	if ctx.Err() != nil {
		release()
		return ProxyProbeExecutionResult{}, "shutdown", ctx.Err()
	}
	defer release()
	if kind == ProxyProbeLatency {
		r := proxy.DelayTestWithUpstreamContext(ctx, target.ProxyId, upstream, 10*time.Second)
		if !r.Ok {
			return ProxyProbeExecutionResult{ProxyID: target.ProxyId, Latency: r.LatencyMs}, "latency_request", fmt.Errorf("%s", r.Error)
		}
		return ProxyProbeExecutionResult{ProxyID: target.ProxyId, OK: true, Latency: r.LatencyMs}, "", nil
	}
	select {
	case ipHealthProbeSlots <- struct{}{}:
	case <-ctx.Done():
		return ProxyProbeExecutionResult{}, "shutdown", ctx.Err()
	}
	reportProxyProbeProgress(progress, "ip_health_request")
	data, healthErr := runBoundedProxyIPHealthRequest(ctx, proxyIPHealthExecutionTimeout, func(requestCtx context.Context) (map[string]interface{}, error) {
		return proxy.FetchProxyHealthInfoWithUpstreamContext(
			requestCtx, target.ProxyId, upstream, proxy.ProxyHealthRequestTimeoutForLatency(target.LastLatencyMs),
		)
	})
	<-ipHealthProbeSlots
	if healthErr != nil {
		return ProxyProbeExecutionResult{ProxyID: target.ProxyId}, "ip_health_request", healthErr
	}
	return ProxyProbeExecutionResult{ProxyID: target.ProxyId, OK: true, Data: data}, "", nil
}

func isProbeEndpointLimitError(errorText string) bool {
	lower := strings.ToLower(errorText)
	return strings.Contains(lower, "429") || strings.Contains(lower, "rate limit") || strings.Contains(lower, "too many requests")
}

func isProbeConfigurationError(errorText string) bool {
	lower := strings.ToLower(errorText)
	for _, marker := range []string{"管理器未初始化", "循环", "协议不兼容", "无法解析", "不支持", "配置无效"} {
		if strings.Contains(lower, strings.ToLower(marker)) {
			return true
		}
	}
	return false
}

func (s *ProxyProbeService) selectFrontCandidates(target config.BrowserProxy, policy config.BrowserProxyProbePolicy, proxies []config.BrowserProxy) ([]proxyFrontCandidate, bool) {
	return s.selectFrontCandidatesContext(context.Background(), target, policy, proxies)
}

func (s *ProxyProbeService) selectFrontCandidatesContext(ctx context.Context, target config.BrowserProxy, policy config.BrowserProxyProbePolicy, proxies []config.BrowserProxy) ([]proxyFrontCandidate, bool) {
	explicitOrder := make(map[string]int)
	for i, id := range policy.FrontProxyIds {
		explicitOrder[strings.ToLower(strings.TrimSpace(id))] = i
	}
	wantsUDP := proxyTargetRequiresUDP(target.ProxyConfig)
	countries := splitProbeCountries(policy.FrontCountry)
	candidates := make([]proxyFrontCandidate, 0)
	incompatible := false
	for _, item := range proxies {
		if ctx.Err() != nil {
			return nil, false
		}
		id := strings.TrimSpace(item.ProxyId)
		if id == "" || strings.EqualFold(id, target.ProxyId) || isDirectBrowserProxy(item) || !item.AllowAutoProbeFront {
			continue
		}
		if policy.AutoPoolScope == "group" && !strings.EqualFold(strings.TrimSpace(item.GroupName), strings.TrimSpace(target.GroupName)) {
			continue
		}
		candidatePolicy := s.effectivePolicy(item, nil)
		if candidatePolicy.Mode == "chain" {
			continue
		}
		if wantsUDP && !proxyFrontSupportsUDP(item.ProxyConfig) {
			incompatible = true
			continue
		}
		// Rank configured candidates first; verify only a front actually used by
		// a chain. Expired observations are eligible again without a pool-wide scan.
		if isLocalBrowserProxy(item) {
			continue
		}
		if s.app.availabilityService().state(proxyRouteCandidate{exit: item}) == "cooldown" {
			continue
		}

		selection := "auto"
		preferencePenalty := int64(4000000)
		explicit := 1 << 20
		if order, ok := explicitOrder[strings.ToLower(id)]; ok {
			selection, explicit, preferencePenalty = "preferred", order, int64(order)*50000
		} else if proxyMatchesCountries(item, countries) {
			selection, preferencePenalty = "country", 2000000
		} else if len(policy.FrontProxyIds) > 0 || len(countries) > 0 {
			selection = "auto_fallback"
		}
		availabilityPenalty := int64(20000)
		switch s.app.availabilityService().state(proxyRouteCandidate{exit: item}) {
		case "ready":
			availabilityPenalty = 0
		case "history":
			availabilityPenalty = 10000
		}
		score := preferencePenalty + availabilityPenalty + maxInt64(item.LastLatencyMs, 0) + int64(s.activeCount(id))*250 + s.frontFailurePenalty(id)
		candidates = append(candidates, proxyFrontCandidate{Proxy: item, Selection: selection, Score: score, Explicit: explicit})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score < candidates[j].Score
		}
		return strings.ToLower(candidates[i].Proxy.ProxyId) < strings.ToLower(candidates[j].Proxy.ProxyId)
	})
	return candidates, incompatible && len(candidates) == 0
}

func waitForProbeContext(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func proxyFrontRecentlyHealthy(item config.BrowserProxy) bool {
	if !item.LastTestOk || strings.TrimSpace(item.LastTestedAt) == "" {
		return false
	}
	meta := config.BrowserProxyProbeMeta{}
	if json.Unmarshal([]byte(item.LastProbeMetaJSON), &meta) == nil {
		switch meta.Status {
		case ProxyProbeTargetFailed, ProxyProbeConfigError, ProxyProbeFrontUnavailable:
			return false
		}
	}
	testedAt, err := time.Parse(time.RFC3339, item.LastTestedAt)
	return err == nil && time.Since(testedAt) <= 24*time.Hour
}

func splitProbeCountries(value string) []string {
	parts := strings.FieldsFunc(strings.ToLower(value), func(r rune) bool { return r == ',' || r == ';' || r == '，' || r == '、' })
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if value := strings.TrimSpace(part); value != "" {
			result = append(result, value)
		}
	}
	return result
}

func proxyMatchesCountries(item config.BrowserProxy, countries []string) bool {
	if len(countries) == 0 {
		return false
	}
	if _, parsed := parseProxyIPHealth(item.LastIPHealthJSON); parsed {
		return proxyHealthLocationMatches(BrowserProxy(item), countries)
	}
	// Retain the historical name/group fallback only for nodes that have never
	// produced a structured IP-health result. Once checked, failed or changed
	// locations must not continue matching stale free-text hints.
	haystack := strings.ToLower(item.ProxyName + " " + item.GroupName)
	for _, country := range countries {
		if strings.Contains(haystack, country) {
			return true
		}
	}
	return false
}

func proxyTargetRequiresUDP(src string) bool {
	lower := strings.ToLower(src)
	return strings.Contains(lower, "network: udp") || strings.Contains(lower, `"network":"udp"`) ||
		strings.HasPrefix(strings.TrimSpace(lower), "tuic://") || strings.HasPrefix(strings.TrimSpace(lower), "hysteria")
}

func proxyFrontSupportsUDP(src string) bool {
	lower := strings.ToLower(strings.TrimSpace(src))
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return false
	}
	return strings.HasPrefix(lower, "socks5://") || strings.Contains(lower, "udp: true") ||
		strings.HasPrefix(lower, "ss://") || strings.HasPrefix(lower, "vmess://") ||
		strings.HasPrefix(lower, "vless://") || strings.HasPrefix(lower, "trojan://") ||
		strings.HasPrefix(lower, "tuic://") || strings.HasPrefix(lower, "hysteria")
}

func (s *ProxyProbeService) markActive(id string, delta int) {
	s.mu.Lock()
	s.activeChain[id] += delta
	if s.activeChain[id] <= 0 {
		delete(s.activeChain, id)
	}
	s.mu.Unlock()
}

func (s *ProxyProbeService) activeCount(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activeChain[id]
}

func (s *ProxyProbeService) penalizeFront(id string) {
	s.mu.Lock()
	s.frontPenalty[id] += 10000
	s.mu.Unlock()
}

func (s *ProxyProbeService) frontFailurePenalty(id string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.frontPenalty[id]
}

func (s *ProxyProbeService) configError(proxyID string, kind ProxyProbeKind, stage, errorText string) ProxyProbeExecutionResult {
	return ProxyProbeExecutionResult{ProxyID: proxyID, Error: errorText, Meta: config.BrowserProxyProbeMeta{
		Status: ProxyProbeConfigError, ProbeKind: string(kind), ProbeMode: "direct", FailureStage: stage,
		Error: errorText, UpdatedAt: time.Now().Format(time.RFC3339Nano),
	}}
}

func (s *ProxyProbeService) persistResult(target config.BrowserProxy, kind ProxyProbeKind, result ProxyProbeExecutionResult, options proxyProbeOptions) {
	if !options.Persist || s == nil || s.app == nil || s.app.browserMgr == nil || s.app.browserMgr.ProxyDAO == nil || strings.TrimSpace(target.ProxyId) == "" {
		return
	}
	if options.ShouldPersist != nil && !options.ShouldPersist() {
		return
	}
	s.app.proxySourceMutationMu.Lock()
	defer s.app.proxySourceMutationMu.Unlock()
	current, found := findBrowserProxyByID(s.app.getLatestProxies(), target.ProxyId)
	if !found || proxyRuntimeIdentity(current) != proxyRuntimeIdentity(target) || current.ProbePolicyJSON != target.ProbePolicyJSON {
		return
	}
	if options.DefinitionKey != "" && options.DefinitionKey != proxyRuntimeIdentity(current)+"\x00"+current.ProbePolicyJSON+"\x00"+mustJSON(s.effectivePolicy(current, nil)) {
		return
	}
	if result.Meta.ActualFrontProxyId != "" {
		before, existed := findBrowserProxyByID(options.Proxies, result.Meta.ActualFrontProxyId)
		after, exists := findBrowserProxyByID(s.app.getLatestProxies(), result.Meta.ActualFrontProxyId)
		if !existed || !exists || proxyRuntimeIdentity(before) != proxyRuntimeIdentity(after) {
			return
		}
	}
	target = current
	previous := config.BrowserProxyProbeMeta{}
	_ = json.Unmarshal([]byte(target.LastProbeMetaJSON), &previous)
	previousHealth, _ := parseProxyIPHealth(target.LastIPHealthJSON)
	if incomingAt, err := time.Parse(time.RFC3339Nano, result.Meta.UpdatedAt); err == nil {
		for _, raw := range []string{previous.UpdatedAt, target.LastTestedAt, previousHealth.UpdatedAt} {
			if existingAt, err := time.Parse(time.RFC3339Nano, raw); err == nil && incomingAt.Before(existingAt) {
				return
			}
		}
	}
	if result.OK && result.Meta.Status == ProxyProbePassed {
		checkedAt, err := time.Parse(time.RFC3339Nano, result.Meta.UpdatedAt)
		if err != nil {
			checkedAt = time.Now()
		}
		path := proxyRouteCandidate{exit: target}
		if result.Meta.ProbeMode == "chain" {
			front, found := findBrowserProxyByID(options.Proxies, result.Meta.ActualFrontProxyId)
			if found {
				path.front, path.chained = front, true
				s.app.availabilityService().recordAt(path, true, checkedAt)
			}
		} else if result.Meta.ProbeMode == "direct" {
			s.app.availabilityService().recordAt(path, true, checkedAt)
		}
	}
	if result.Meta.Status == ProxyProbePassed {
		result.Meta.ConsecutiveTargetFailures = 0
	} else if result.Meta.Status == ProxyProbeTargetFailed {
		result.Meta.ConsecutiveTargetFailures = previous.ConsecutiveTargetFailures
		if options.CountFailure {
			result.Meta.ConsecutiveTargetFailures++
		}
	} else {
		result.Meta.ConsecutiveTargetFailures = previous.ConsecutiveTargetFailures
	}
	metaJSON, _ := json.Marshal(result.Meta)
	if metaDAO, ok := s.app.browserMgr.ProxyDAO.(interface{ UpdateProbeMeta(string, string) error }); ok {
		_ = metaDAO.UpdateProbeMeta(target.ProxyId, string(metaJSON))
	}
	if result.Meta.Status != ProxyProbePassed && result.Meta.Status != ProxyProbeTargetFailed {
		return
	}
	if kind == ProxyProbeLatency {
		_ = s.app.browserMgr.ProxyDAO.UpdateSpeedResult(target.ProxyId, result.OK, result.Latency, result.Meta.UpdatedAt)
		return
	}
	health := buildProxyIPHealthResult(target.ProxyId, result.Data, errorFromString(result.Error))
	if _, err := time.Parse(time.RFC3339Nano, result.Meta.UpdatedAt); err == nil {
		health.UpdatedAt = result.Meta.UpdatedAt
	}
	preserveProxyHealthLocation(&health, options.Proxies)
	preserveProxyRiskSupplement(&health, options.Proxies)
	s.app.persistEquivalentProxyHealthResult(target, health, options.Proxies, false)
}

func errorFromString(value string) error {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return fmt.Errorf("%s", value)
}

func maxInt64(value, minimum int64) int64 {
	if value < minimum {
		return minimum
	}
	return value
}

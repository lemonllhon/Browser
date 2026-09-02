package backend

import (
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
)

const (
	proxyMaintenanceBatchSize = 25
	proxyMaintenanceWorkers   = 5
)

type ProxyMaintenanceCoordinator struct {
	app             *App
	mu              sync.Mutex
	running         bool
	pending         bool
	scheduleVersion uint64
	nextRunAt       time.Time
	lastCompletedAt time.Time
	stopCh          chan struct{}
	wakeCh          chan struct{}
	stopOnce        sync.Once
	wg              sync.WaitGroup
	stopped         atomic.Bool
}

func NewProxyMaintenanceCoordinator(app *App) *ProxyMaintenanceCoordinator {
	return &ProxyMaintenanceCoordinator{app: app, stopCh: make(chan struct{}), wakeCh: make(chan struct{}, 1)}
}

func (c *ProxyMaintenanceCoordinator) Start() {
	if c == nil || c.app == nil {
		return
	}
	c.resetNextRun()
	c.wg.Add(1)
	go c.loop()
	// 冷启动立即调度一轮维护（仍受全局自动刷新开关约束）：把下一轮维护时间
	// 提前到当前时刻，loop 会立刻触发 runRound，提前铺健康/延迟数据，减少
	// 实例启动时同步补测的等待。关闭时 resetNextRun 已把 nextRunAt 清空，这里无效果。
	c.scheduleImmediateColdStart()
}

// scheduleImmediateColdStart 只在代理目录已就绪且维护开关开启（nextRunAt
// 非零）时把下一轮置为当前时刻。不做额外 DAO 读取，避免改变既有调度计数。
func (c *ProxyMaintenanceCoordinator) scheduleImmediateColdStart() {
	if c == nil || c.app == nil || c.app.browserMgr == nil || c.app.browserMgr.ProxyDAO == nil {
		return
	}
	c.mu.Lock()
	if !c.nextRunAt.IsZero() {
		c.nextRunAt = time.Now()
	}
	c.mu.Unlock()
	c.signalScheduleChange()
}

func (c *ProxyMaintenanceCoordinator) Stop() {
	if c == nil {
		return
	}
	c.stopOnce.Do(func() {
		c.stopped.Store(true)
		close(c.stopCh)
	})

	// A maintenance round may be waiting for a slow proxy request. Do not make
	// application shutdown wait forever for that network operation. The round
	// observes stopped=true between probes and will finish in the background;
	// the application has a final process-tree fallback for anything that does
	// not return within the global shutdown deadline.
	done := make(chan struct{})
	go func() {
		c.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		logger.New("ProxyMaintenance").Warn("退出时等待代理维护停止超时，继续关闭应用")
	}
}

func (c *ProxyMaintenanceCoordinator) Wake() {
	if c == nil || c.app == nil {
		return
	}
	c.resetNextRun()
	c.signalScheduleChange()
}

func (c *ProxyMaintenanceCoordinator) signalScheduleChange() {
	if c == nil {
		return
	}
	select {
	case c.wakeCh <- struct{}{}:
	default:
	}
}

func (c *ProxyMaintenanceCoordinator) RunOnce() bool {
	if c == nil || c.stopped.Load() || !c.maintenanceEnabled() {
		return false
	}
	return c.startRound(time.Now())
}

func (c *ProxyMaintenanceCoordinator) State() map[string]interface{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	return map[string]interface{}{
		"running": c.running, "pending": c.pending,
		"nextRunAt": formatOptionalTime(c.nextRunAt), "lastCompletedAt": formatOptionalTime(c.lastCompletedAt),
	}
}

func formatOptionalTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format(time.RFC3339)
}

func (c *ProxyMaintenanceCoordinator) loop() {
	defer c.wg.Done()
	var timer *time.Timer
	var timerCh <-chan time.Time
	stopTimer := func() {
		if timer == nil {
			return
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timerCh = nil
	}
	resetTimer := func() {
		stopTimer()
		c.mu.Lock()
		nextRunAt, running := c.nextRunAt, c.running
		c.mu.Unlock()
		if running || nextRunAt.IsZero() {
			return
		}
		delay := time.Until(nextRunAt)
		if delay < 0 {
			delay = 0
		}
		if timer == nil {
			timer = time.NewTimer(delay)
		} else {
			timer.Reset(delay)
		}
		timerCh = timer.C
	}
	resetTimer()
	defer stopTimer()
	for {
		select {
		case <-c.stopCh:
			return
		case <-c.wakeCh:
			resetTimer()
		case <-timerCh:
			timerCh = nil
			now := time.Now()
			c.mu.Lock()
			scheduledAt := c.nextRunAt
			due := !scheduledAt.IsZero() && !now.Before(scheduledAt)
			if due && c.running {
				c.pending = true
			}
			c.mu.Unlock()
			if due {
				c.startRound(scheduledAt)
			}
			resetTimer()
		}
	}
}

func (c *ProxyMaintenanceCoordinator) resetNextRun() {
	if c == nil || c.app == nil || c.app.proxyMaintenanceConfigDAO == nil {
		return
	}
	config, err := c.app.proxyMaintenanceConfigDAO.Get()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.scheduleVersion++
	if err != nil || !config.Enabled {
		c.nextRunAt = time.Time{}
		c.pending = false
		return
	}
	c.nextRunAt = time.Now().Add(time.Duration(config.IntervalM) * time.Minute)
}

func (c *ProxyMaintenanceCoordinator) startRound(scheduledAt time.Time) bool {
	if c == nil || c.stopped.Load() {
		return false
	}
	c.mu.Lock()
	if c.stopped.Load() {
		c.mu.Unlock()
		return false
	}
	if c.running {
		c.pending = true
		c.mu.Unlock()
		return false
	}
	c.running = true
	roundScheduleVersion := c.scheduleVersion
	configValue, _ := c.app.proxyMaintenanceConfigDAO.Get()
	c.nextRunAt = scheduledAt.Add(time.Duration(configValue.IntervalM) * time.Minute)
	c.mu.Unlock()
	c.signalScheduleChange()
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		c.runRound(scheduledAt)
		if c.stopped.Load() {
			c.mu.Lock()
			c.running = false
			c.pending = false
			c.nextRunAt = time.Time{}
			c.mu.Unlock()
			return
		}
		config, _ := c.app.proxyMaintenanceConfigDAO.Get()
		completedAt := time.Now()
		c.mu.Lock()
		c.running = false
		c.lastCompletedAt = completedAt
		overdue := !c.nextRunAt.IsZero() && !completedAt.Before(c.nextRunAt)
		scheduleChanged := c.scheduleVersion != roundScheduleVersion
		enabled := config.Enabled
		if scheduleChanged {
			enabled = !c.nextRunAt.IsZero()
		}
		pending := (c.pending || overdue) && enabled
		c.pending = false
		if pending {
			c.nextRunAt = completedAt
		} else if scheduleChanged {
			// 配置变更已经通过 Wake 写入新的 nextRunAt，不要再用旧轮次覆盖。
		} else if enabled {
			c.nextRunAt = completedAt.Add(time.Duration(config.IntervalM) * time.Minute)
		} else {
			c.nextRunAt = time.Time{}
		}
		c.mu.Unlock()
		c.signalScheduleChange()
	}()
	return true
}

func (c *ProxyMaintenanceCoordinator) maintenanceEnabled() bool {
	if c == nil || c.stopped.Load() || c.app == nil || c.app.proxyMaintenanceConfigDAO == nil {
		return false
	}
	config, err := c.app.proxyMaintenanceConfigDAO.Get()
	return err == nil && config.Enabled
}

func (c *ProxyMaintenanceCoordinator) autoDeleteEnabled() bool {
	if c == nil || c.app == nil || c.app.proxyMaintenanceConfigDAO == nil {
		return false
	}
	config, err := c.app.proxyMaintenanceConfigDAO.Get()
	return err == nil && config.Enabled && config.AutoDelete
}

type proxyMaintenanceStats struct {
	Existing         int
	Direct           int
	Chain            int
	FrontUnavailable int
	TargetFailed     int
	DeletedAuto      int
	DeleteFailed     int
	Quarantined      int
	SourceSuccess    int
	SourceFailed     int
	Delta            int
	Cancelled        bool
}

func (c *ProxyMaintenanceCoordinator) runRound(scheduledAt time.Time) {
	configValue, err := c.app.proxyMaintenanceConfigDAO.Get()
	if err != nil || !configValue.Enabled {
		return
	}
	runID := newProxyProbeRunID("maintenance")
	startedAt := time.Now()
	stats := proxyMaintenanceStats{}
	log := logger.New("ProxyMaintenance")
	proxies := c.app.getLatestProxies()
	stats.Existing = len(proxies)
	log.Info("代理池统一维护开始",
		logger.F("maintenance_run_id", runID), logger.F("scheduled_at", scheduledAt.Format(time.RFC3339)),
		logger.F("started_at", startedAt.Format(time.RFC3339)), logger.F("interval_m", configValue.IntervalM),
		logger.F("existing_proxy_count", stats.Existing))

	// B: preflight stale/untested direct candidates before chain targets use the pool.
	for _, item := range proxies {
		if !c.maintenanceEnabled() {
			stats.Cancelled = true
			c.logRoundComplete(log, runID, startedAt, stats)
			return
		}
		if shouldSkipProxyMaintenance(item) || !item.AllowAutoProbeFront || proxyFrontRecentlyHealthy(item) {
			continue
		}
		if c.app.proxyProbeService.effectivePolicy(item, nil).Mode == "chain" {
			continue
		}
		direct := defaultProxyProbePolicy("direct")
		_ = c.app.proxyProbeService.probe(item.ProxyId, ProxyProbeLatency, &direct, proxyProbeOptions{
			Persist: true, Trigger: "maintenance-preflight", Proxies: proxies, ShouldPersist: c.maintenanceEnabled,
		})
	}
	proxies = c.app.getLatestProxies()

	// C and D: complete all old nodes in fixed chunks. No subscription refresh occurs here.
	latencyResults, cancelled := c.runProbePhase(proxies, ProxyProbeLatency, false)
	stats.Cancelled = cancelled
	for _, result := range latencyResults {
		if result.Meta.ProbeMode == "chain" {
			stats.Chain++
		} else {
			stats.Direct++
		}
	}
	if cancelled {
		c.logRoundComplete(log, runID, startedAt, stats)
		return
	}
	healthResults, cancelled := c.runProbePhase(proxies, ProxyProbeIPHealth, false)
	stats.Cancelled = cancelled
	for _, result := range healthResults {
		switch result.Meta.Status {
		case ProxyProbeFrontUnavailable:
			stats.FrontUnavailable++
		case ProxyProbeTargetFailed:
			stats.TargetFailed++
		}
	}
	if cancelled || !c.maintenanceEnabled() {
		stats.Cancelled = true
		c.logRoundComplete(log, runID, startedAt, stats)
		return
	}
	c.persistRoundStatuses(proxies, latencyResults, healthResults)
	stats.FrontUnavailable, stats.TargetFailed = 0, 0
	for _, item := range c.app.getLatestProxies() {
		meta := config.BrowserProxyProbeMeta{}
		if json.Unmarshal([]byte(item.LastProbeMetaJSON), &meta) == nil {
			switch meta.Status {
			case ProxyProbeFrontUnavailable:
				stats.FrontUnavailable++
			case ProxyProbeTargetFailed:
				stats.TargetFailed++
			}
		}
	}
	if !c.maintenanceEnabled() {
		stats.Cancelled = true
		c.logRoundComplete(log, runID, startedAt, stats)
		return
	}

	// E/F: calculate once after both complete phases, then delete/quarantine once.
	//
	// 自动删除与前端“删除确认失效节点”必须使用同一条判定：本轮结构化
	// 检测已经确认目标失效就可以删除。前置不可用、配置错误、未检测和内置
	// 代理不会进入这里。此前这里额外要求连续两轮失败，导致自动删除看起来
	// 已开启但单轮确认失效的节点只能依靠用户手动点击删除。
	if c.autoDeleteEnabled() {
		cleanup := c.app.removeConfirmedFailedProxies(confirmedFailedProxyIDs(healthResults), "maintenance")
		stats.DeletedAuto += len(cleanup.Deleted)
		stats.DeleteFailed += cleanup.DeleteFailed
		stats.Quarantined += cleanup.Quarantined
	}
	if !c.maintenanceEnabled() {
		stats.Cancelled = true
		c.logRoundComplete(log, runID, startedAt, stats)
		return
	}

	// G: refresh each due source exactly once after cleanup.
	latest := c.app.getLatestProxies()
	deltaIDs := make([]string, 0)
	for _, sourceID := range c.app.dueProxySourceIDs(latest, configValue.IntervalM, time.Now()) {
		if !c.maintenanceEnabled() {
			stats.Cancelled = true
			c.logRoundComplete(log, runID, startedAt, stats)
			return
		}
		refresh := c.app.refreshProxySourceWithGuard(sourceID, c.app.getLatestProxies(), c.maintenanceEnabled)
		if refresh.Success {
			stats.SourceSuccess++
			deltaIDs = append(deltaIDs, refresh.ChangedIDs...)
		} else {
			stats.SourceFailed++
		}
	}

	// H: delta-probe only new/changed nodes; first failure never increments delete count.
	deltaIDs = uniqueStrings(deltaIDs)
	stats.Delta = len(deltaIDs)
	if len(deltaIDs) > 0 {
		snapshot := c.app.getLatestProxies()
		deltaResults := make([]ProxyProbeExecutionResult, 0, len(deltaIDs)*2)
		for _, kind := range []ProxyProbeKind{ProxyProbeLatency, ProxyProbeIPHealth} {
			for _, id := range deltaIDs {
				if !c.maintenanceEnabled() {
					stats.Cancelled = true
					c.logRoundComplete(log, runID, startedAt, stats)
					return
				}
				options := proxyProbeOptions{
					Persist: true, Trigger: "maintenance-delta", Proxies: snapshot, ShouldPersist: c.maintenanceEnabled,
				}
				if kind == ProxyProbeIPHealth {
					options.RunID = newProxyProbeRunID("maintenance-delta-health")
					options.Progress = c.app.proxyIPHealthProgressEmitter("proxy:iphealth:result", id, options.RunID)
				}
				deltaResults = append(deltaResults, c.app.proxyProbeService.probe(id, kind, nil, options))
			}
		}
		if c.maintenanceEnabled() {
			healthOnly := make([]ProxyProbeExecutionResult, 0, len(deltaResults))
			for _, result := range deltaResults {
				if result.Meta.ProbeKind == string(ProxyProbeIPHealth) {
					healthOnly = append(healthOnly, result)
				}
			}
			cleanup := c.app.removeConfirmedFailedProxies(confirmedFailedProxyIDs(healthOnly), "maintenance-delta")
			stats.DeletedAuto += len(cleanup.Deleted)
			stats.DeleteFailed += cleanup.DeleteFailed
			stats.Quarantined += cleanup.Quarantined
		}
	}

	// I/J: one authoritative refresh notification after all writes.
	c.app.emitBrowserProxiesUpdated()
	c.app.emitEvent("proxy:maintenance:completed", map[string]interface{}{"runId": runID})
	// Optional risk providers run only after the complete authoritative round,
	// source refresh and delta probes. The queue serializes this entire round;
	// the next scheduled maintenance round cannot overlap its enrichment work.
	if c.app.proxyProbeService != nil {
		latestIDs := make([]string, 0)
		for _, item := range c.app.getLatestProxies() {
			if !shouldSkipProxyMaintenance(item) {
				latestIDs = append(latestIDs, item.ProxyId)
			}
		}
		c.app.proxyProbeService.scheduleRiskSupplementRound(latestIDs, "maintenance")
	}
	c.logRoundComplete(log, runID, startedAt, stats)
}

func (c *ProxyMaintenanceCoordinator) runProbePhase(proxies []config.BrowserProxy, kind ProxyProbeKind, countFailure bool) ([]ProxyProbeExecutionResult, bool) {
	all := make([]ProxyProbeExecutionResult, 0, len(proxies))
	for _, batch := range splitProxyMaintenanceBatches(proxies) {
		if !c.maintenanceEnabled() {
			return all, true
		}
		jobs := make(chan config.BrowserProxy)
		results := make(chan ProxyProbeExecutionResult, len(batch))
		var wg sync.WaitGroup
		workers := proxyMaintenanceWorkers
		if workers > len(batch) {
			workers = len(batch)
		}
		for worker := 0; worker < workers; worker++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for item := range jobs {
					if !c.maintenanceEnabled() {
						continue
					}
					if shouldSkipProxyMaintenance(item) {
						continue
					}
					if kind == ProxyProbeLatency {
						c.app.emitProxyTestResultEvent("proxy:speed:result", proxyLatencyProgressResult(item.ProxyId))
					}
					options := proxyProbeOptions{
						Persist: true, CountFailure: countFailure, Trigger: "maintenance", Proxies: proxies, ShouldPersist: c.maintenanceEnabled,
					}
					if kind == ProxyProbeIPHealth {
						options.RunID = newProxyProbeRunID("maintenance-health")
						options.Progress = c.app.proxyIPHealthProgressEmitter("proxy:iphealth:result", item.ProxyId, options.RunID)
					}
					result := c.app.proxyProbeService.probe(item.ProxyId, kind, nil, options)
					results <- result
					if kind == ProxyProbeLatency {
						c.app.emitProxyTestResultEvent("proxy:speed:result", proxyProbeExecutionToTestResult(result))
					} else {
						c.app.emitProxyIPHealthResultEvent("proxy:iphealth:result", proxyProbeExecutionToIPHealthResult(result, proxies))
					}
				}
			}()
		}
	dispatch:
		for _, item := range batch {
			if !c.maintenanceEnabled() {
				break
			}
			select {
			case <-c.stopCh:
				break dispatch
			case jobs <- item:
			}
		}
		close(jobs)
		wg.Wait()
		close(results)
		for result := range results {
			all = append(all, result)
		}
	}
	return all, !c.maintenanceEnabled()
}

func splitProxyMaintenanceBatches(proxies []config.BrowserProxy) [][]config.BrowserProxy {
	if len(proxies) == 0 {
		return nil
	}
	batches := make([][]config.BrowserProxy, 0, (len(proxies)+proxyMaintenanceBatchSize-1)/proxyMaintenanceBatchSize)
	for start := 0; start < len(proxies); start += proxyMaintenanceBatchSize {
		end := start + proxyMaintenanceBatchSize
		if end > len(proxies) {
			end = len(proxies)
		}
		batches = append(batches, proxies[start:end])
	}
	return batches
}

// persistRoundStatuses combines latency and IP-health conclusions into the
// single deletion status. Either probe can confirm a target failure; waiting
// for a front or a configuration problem never increments the delete counter.
func (c *ProxyMaintenanceCoordinator) persistRoundStatuses(initial []config.BrowserProxy, latencyResults, healthResults []ProxyProbeExecutionResult) {
	if c == nil || c.app == nil || c.app.browserMgr == nil || c.app.browserMgr.ProxyDAO == nil {
		return
	}
	metaDAO, ok := c.app.browserMgr.ProxyDAO.(interface{ UpdateProbeMeta(string, string) error })
	if !ok {
		return
	}
	byID := func(results []ProxyProbeExecutionResult) map[string]ProxyProbeExecutionResult {
		mapped := make(map[string]ProxyProbeExecutionResult, len(results))
		for _, result := range results {
			mapped[result.ProxyID] = result
		}
		return mapped
	}
	latencyByID, healthByID := byID(latencyResults), byID(healthResults)
	for _, item := range initial {
		if !c.maintenanceEnabled() || shouldSkipProxyMaintenance(item) {
			continue
		}
		latency, hasLatency := latencyByID[item.ProxyId]
		health, hasHealth := healthByID[item.ProxyId]
		if !hasLatency && !hasHealth {
			continue
		}
		chosen := latency
		if hasHealth {
			chosen = health
		} else if !hasLatency {
			continue
		}
		previous := config.BrowserProxyProbeMeta{}
		_ = json.Unmarshal([]byte(item.LastProbeMetaJSON), &previous)
		switch chosen.Meta.Status {
		case ProxyProbePassed:
			chosen.Meta.ConsecutiveTargetFailures = 0
		case ProxyProbeTargetFailed:
			chosen.Meta.ConsecutiveTargetFailures = previous.ConsecutiveTargetFailures + 1
		default:
			chosen.Meta.ConsecutiveTargetFailures = previous.ConsecutiveTargetFailures
		}
		chosen.Meta.ProbeKind = "maintenance_round"
		chosen.Meta.UpdatedAt = time.Now().Format(time.RFC3339Nano)
		payload, _ := json.Marshal(chosen.Meta)
		_ = metaDAO.UpdateProbeMeta(item.ProxyId, string(payload))
	}
}

// Built-in direct and local application proxies are runtime facilities, not
// managed pool nodes. In particular, __local__ legitimately refuses 7890 while
// the application proxy is not running and must never accumulate maintenance
// failures or be auto-deleted for that reason.
func shouldSkipProxyMaintenance(item BrowserProxy) bool {
	id := strings.ToLower(strings.TrimSpace(item.ProxyId))
	return id == "__direct__" || id == "__local__" || isDirectBrowserProxy(item)
}

// isConfirmedFailedProxy is the backend counterpart of the frontend cleanup
// list. Keep the automatic and manual cleanup semantics identical: only a
// persisted structured target_failed result is deletable. A missing or stale
// result is deliberately retained so a node cannot be removed merely because
// a batch was cancelled or its health front was unavailable.
func isConfirmedFailedProxy(item BrowserProxy, meta *config.BrowserProxyProbeMeta) bool {
	if meta == nil || shouldSkipProxyMaintenance(item) {
		return false
	}
	if err := json.Unmarshal([]byte(item.LastProbeMetaJSON), meta); err != nil {
		return false
	}
	return meta.Status == ProxyProbeTargetFailed
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{})
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func (c *ProxyMaintenanceCoordinator) logRoundComplete(log *logger.Logger, runID string, startedAt time.Time, stats proxyMaintenanceStats) {
	log.Info("代理池统一维护结束",
		logger.F("maintenance_run_id", runID), logger.F("existing_proxy_count", stats.Existing),
		logger.F("direct_probe_count", stats.Direct), logger.F("chain_probe_count", stats.Chain),
		logger.F("front_unavailable_count", stats.FrontUnavailable), logger.F("target_failed_count", stats.TargetFailed),
		logger.F("deleted_auto_count", stats.DeletedAuto), logger.F("delete_failed_count", stats.DeleteFailed),
		logger.F("quarantined_source_count", stats.Quarantined),
		logger.F("source_refresh_success_count", stats.SourceSuccess), logger.F("source_refresh_failed_count", stats.SourceFailed),
		logger.F("delta_probe_count", stats.Delta), logger.F("cancelled_by_switch", stats.Cancelled),
		logger.F("completed_at", time.Now().Format(time.RFC3339)), logger.F("duration_ms", time.Since(startedAt).Milliseconds()))
}

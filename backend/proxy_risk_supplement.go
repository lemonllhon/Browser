package backend

import (
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
	"trace-browser/backend/internal/proxy"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type proxyRiskSupplementJob struct {
	ProxyID       string
	PrimaryIP     string
	ProbeMode     string
	FrontProxyID  string
	Proxies       []config.BrowserProxy
	PendingKey    string
	Preview       bool
	PreviewHealth ProxyIPHealthResult
	Priority      bool
}

type proxyRiskSupplementPreviewSeed struct {
	ProxyID      string
	PrimaryIP    string
	ProbeMode    string
	FrontProxyID string
	Health       ProxyIPHealthResult
}

type proxyRiskSupplementRound struct {
	ProxyIDs     []string
	PreviewSeeds []proxyRiskSupplementPreviewSeed
	Proxies      []config.BrowserProxy
	Trigger      string
}

const maxRiskSupplementHistory = 30

func (s *ProxyProbeService) scheduleStoredRiskSupplements(proxies []config.BrowserProxy) {
	if s != nil && s.app != nil {
		proxies = s.app.reconcileEquivalentProxyHealth(proxies)
	}
	for _, target := range proxies {
		if shouldSkipProxyMaintenance(target) {
			continue
		}
		health, ok := parseProxyIPHealth(target.LastIPHealthJSON)
		if !ok || !health.Ok || strings.TrimSpace(health.IP) == "" {
			continue
		}
		meta := config.BrowserProxyProbeMeta{}
		_ = json.Unmarshal([]byte(target.LastProbeMetaJSON), &meta)
		s.scheduleRiskSupplement(target, ProxyProbeExecutionResult{
			ProxyID: target.ProxyId,
			OK:      true,
			Data:    map[string]interface{}{"ip": health.IP},
			Meta:    meta,
		}, proxies, false)
	}
}

func (s *ProxyProbeService) scheduleRiskSupplement(target config.BrowserProxy, result ProxyProbeExecutionResult, proxies []config.BrowserProxy, force bool) {
	if s == nil || s.app == nil || s.riskQueue == nil {
		return
	}
	primaryIP := strings.TrimSpace(mapString(result.Data, "ip"))
	if primaryIP == "" || (!force && !proxyRiskSupplementDue(target.LastIPHealthJSON, primaryIP)) {
		return
	}
	key := riskSupplementPendingKey(target, primaryIP)
	if key == "" {
		return
	}
	if !s.tryBeginRiskSupplement(key) {
		return
	}

	job := proxyRiskSupplementJob{
		ProxyID: target.ProxyId, PrimaryIP: primaryIP,
		ProbeMode: result.Meta.ProbeMode, FrontProxyID: result.Meta.ActualFrontProxyId,
		Proxies: append([]config.BrowserProxy{}, proxies...), PendingKey: key,
	}
	s.enqueueRiskSupplement(job, force)
}

// schedulePreviewRiskSupplement enriches a successful temporary import row
// without persisting the temporary preview ID. The authoritative health result
// is returned immediately; IPPure and the other optional providers update the
// same row later through the preview event channel.
func (s *ProxyProbeService) schedulePreviewRiskSupplement(target config.BrowserProxy, result ProxyProbeExecutionResult, proxies []config.BrowserProxy) {
	if s == nil || s.app == nil || s.riskQueue == nil || !result.OK {
		return
	}
	primaryIP := strings.TrimSpace(mapString(result.Data, "ip"))
	if primaryIP == "" {
		return
	}
	health := proxyProbeExecutionToIPHealthResult(result, proxies)
	if health.RawData == nil {
		health.RawData = map[string]interface{}{}
	}
	health.RawData["riskSupplementStatus"] = "pending"
	key := "preview:" + strings.ToLower(strings.TrimSpace(target.ProxyId)) + "\x00ip:" + strings.ToLower(primaryIP)
	if !s.tryBeginRiskSupplement(key) {
		return
	}

	job := proxyRiskSupplementJob{
		ProxyID: target.ProxyId, PrimaryIP: primaryIP,
		ProbeMode: result.Meta.ProbeMode, FrontProxyID: result.Meta.ActualFrontProxyId,
		Proxies: append([]config.BrowserProxy{}, proxies...), PendingKey: key,
		Preview: true, PreviewHealth: health,
	}
	s.enqueueRiskSupplement(job, true)
}

// scheduleRiskSupplementRound registers a complete saved-node enrichment
// round. It deliberately stores only IDs: each node is resolved immediately
// before execution, so a deleted node or changed exit IP cannot receive stale
// enrichment. Rounds are consumed serially and never join the main probe pool.
func (s *ProxyProbeService) scheduleRiskSupplementRound(proxyIDs []string, trigger string) {
	if s == nil || s.app == nil || s.riskRoundQueue == nil || len(proxyIDs) == 0 {
		return
	}
	seen := make(map[string]struct{}, len(proxyIDs))
	ids := make([]string, 0, len(proxyIDs))
	for _, proxyID := range proxyIDs {
		proxyID = strings.TrimSpace(proxyID)
		key := strings.ToLower(proxyID)
		if proxyID == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		ids = append(ids, proxyID)
	}
	if len(ids) == 0 {
		return
	}
	round := proxyRiskSupplementRound{ProxyIDs: ids, Trigger: strings.ToLower(strings.TrimSpace(trigger))}
	select {
	case s.riskRoundQueue <- round:
		logger.New("ProxyRisk").Info("风险补充整轮已进入后台串行队列", logger.F("trigger", round.Trigger), logger.F("count", len(ids)))
	default:
		logger.New("ProxyRisk").Warn("风险补充整轮队列已满，跳过本轮", logger.F("trigger", round.Trigger), logger.F("count", len(ids)))
	}
}

// schedulePreviewRiskSupplementRound applies the same contract to new-node and
// subscription-import previews. The primary batch has already returned; these
// temporary rows are enriched one by one through preview events.
func (s *ProxyProbeService) schedulePreviewRiskSupplementRound(proxies []config.BrowserProxy, results []ProxyIPHealthResult, trigger string) {
	if s == nil || s.app == nil || s.riskRoundQueue == nil || len(results) == 0 {
		return
	}
	seeds := make([]proxyRiskSupplementPreviewSeed, 0, len(results))
	for _, health := range results {
		if !health.Ok || strings.TrimSpace(health.ProxyId) == "" || strings.TrimSpace(health.IP) == "" {
			continue
		}
		seeds = append(seeds, proxyRiskSupplementPreviewSeed{
			ProxyID: health.ProxyId, PrimaryIP: health.IP,
			ProbeMode: health.ProbeMode, FrontProxyID: health.ActualFrontProxyId,
			Health: health,
		})
	}
	if len(seeds) == 0 {
		return
	}
	round := proxyRiskSupplementRound{
		PreviewSeeds: seeds, Proxies: append([]config.BrowserProxy{}, proxies...),
		Trigger: strings.ToLower(strings.TrimSpace(trigger)),
	}
	select {
	case s.riskRoundQueue <- round:
		logger.New("ProxyRisk").Info("导入预览风险补充已进入后台串行队列", logger.F("trigger", round.Trigger), logger.F("count", len(seeds)))
	default:
		logger.New("ProxyRisk").Warn("导入预览风险补充队列已满，跳过本轮", logger.F("trigger", round.Trigger), logger.F("count", len(seeds)))
	}
}

func (s *ProxyProbeService) enqueueRiskSupplement(job proxyRiskSupplementJob, priority bool) {
	job.Priority = priority
	queue := s.riskQueue
	if priority && s.riskPriorityQueue != nil {
		queue = s.riskPriorityQueue
	}
	if queue == nil {
		s.finishRiskSupplement(job.PendingKey)
		return
	}
	select {
	case queue <- job:
		logger.New("ProxyRisk").Info("IPPure 风险补充已排队", logger.F("proxy_id", job.ProxyID), logger.F("ip", job.PrimaryIP), logger.F("priority", priority), logger.F("preview", job.Preview))
	default:
		s.finishRiskSupplement(job.PendingKey)
		logger.New("ProxyRisk").Warn("IPPure 风险补充队列已满，跳过本次补充", logger.F("proxy_id", job.ProxyID), logger.F("priority", priority), logger.F("preview", job.Preview))
	}
}

func proxyRiskSupplementDue(raw, primaryIP string) bool {
	health, ok := parseProxyIPHealth(raw)
	if !ok || !strings.EqualFold(strings.TrimSpace(health.IP), strings.TrimSpace(primaryIP)) {
		return true
	}
	if retryAt := strings.TrimSpace(mapString(health.RawData, "riskSupplementNextRetryAt")); retryAt != "" {
		if parsed, err := time.Parse(time.RFC3339, retryAt); err == nil && time.Now().Before(parsed) {
			return false
		}
	}
	if strings.EqualFold(mapString(health.RawData, "riskSupplementLastAttemptStatus"), "failed") {
		return true
	}
	if !strings.EqualFold(mapString(health.RawData, "riskSupplementStatus"), "passed") {
		return true
	}
	supplement, exists := health.RawData["riskSupplement"]
	if !exists || supplement == nil {
		return true
	}
	if values, valid := supplement.(map[string]interface{}); valid {
		return len(values) == 0
	}
	return false
}

func riskSupplementManagedByRound(trigger string) bool {
	trigger = strings.ToLower(strings.TrimSpace(trigger))
	if strings.HasSuffix(trigger, "-batch") {
		return true
	}
	switch trigger {
	case "manual-batch", "maintenance", "maintenance-delta", "preview", "import-preview":
		return true
	default:
		return false
	}
}

func (s *ProxyProbeService) runRiskSupplementLoop() {
	defer close(s.riskDone)
	for {
		// Always drain user-triggered/manual/preview work first. The second
		// select still listens to both queues so background work proceeds when
		// there is no priority job.
		if s.riskPriorityQueue != nil {
			select {
			case <-s.riskStop:
				return
			case job := <-s.riskPriorityQueue:
				s.runRiskSupplement(job)
				s.finishRiskSupplement(job.PendingKey)
				continue
			default:
			}
		}
		select {
		case <-s.riskStop:
			return
		case job := <-s.riskPriorityQueue:
			s.runRiskSupplement(job)
			s.finishRiskSupplement(job.PendingKey)
		case job := <-s.riskQueue:
			s.runRiskSupplement(job)
			s.finishRiskSupplement(job.PendingKey)
			if len(s.riskQueue) == 0 && s.app != nil {
				// The bounded queue protects memory for very large pools. Refill it
				// after each drained page so nodes beyond the first page are not
				// permanently skipped.
				s.scheduleStoredRiskSupplements(s.app.getLatestProxies())
			}
		case round := <-s.riskRoundQueue:
			s.runRiskSupplementRound(round)
		}
	}
}

func (s *ProxyProbeService) runRiskSupplementRound(round proxyRiskSupplementRound) {
	count := len(round.ProxyIDs)
	if len(round.PreviewSeeds) > 0 {
		count = len(round.PreviewSeeds)
	}
	log := logger.New("ProxyRisk")
	log.Info("风险补充整轮开始", logger.F("trigger", round.Trigger), logger.F("count", count))
	seen := make(map[string]struct{}, count)
	completed := 0
	for index := 0; index < count; index++ {
		if s.riskSupplementStopped() || !s.riskRoundShouldContinue(round.Trigger) {
			log.Info("风险补充整轮已停止", logger.F("trigger", round.Trigger), logger.F("completed", completed), logger.F("count", count))
			return
		}
		// A user-triggered single-node supplement may run between background
		// items, but no background task can enter the main probe concurrency.
		s.runOnePriorityRiskSupplementIfReady()

		job, ok := s.buildRiskSupplementRoundJob(round, index)
		if !ok || job.PendingKey == "" {
			continue
		}
		if _, exists := seen[job.PendingKey]; exists {
			continue
		}
		seen[job.PendingKey] = struct{}{}
		if !s.tryBeginRiskSupplement(job.PendingKey) {
			continue
		}
		s.runRiskSupplement(job)
		s.finishRiskSupplement(job.PendingKey)
		completed++
	}
	log.Info("风险补充整轮完成", logger.F("trigger", round.Trigger), logger.F("completed", completed), logger.F("count", count))
}

func (s *ProxyProbeService) buildRiskSupplementRoundJob(round proxyRiskSupplementRound, index int) (proxyRiskSupplementJob, bool) {
	if len(round.PreviewSeeds) > 0 {
		seed := round.PreviewSeeds[index]
		key := "preview:" + strings.ToLower(strings.TrimSpace(seed.ProxyID)) + "\x00ip:" + strings.ToLower(strings.TrimSpace(seed.PrimaryIP))
		return proxyRiskSupplementJob{
			ProxyID: seed.ProxyID, PrimaryIP: seed.PrimaryIP,
			ProbeMode: seed.ProbeMode, FrontProxyID: seed.FrontProxyID,
			Proxies: round.Proxies, PendingKey: key,
			Preview: true, PreviewHealth: seed.Health,
		}, true
	}
	if s == nil || s.app == nil || index < 0 || index >= len(round.ProxyIDs) {
		return proxyRiskSupplementJob{}, false
	}
	proxies := s.app.getLatestProxies()
	target, found := findBrowserProxyByID(proxies, round.ProxyIDs[index])
	if !found || shouldSkipProxyMaintenance(target) {
		return proxyRiskSupplementJob{}, false
	}
	health, ok := parseProxyIPHealth(target.LastIPHealthJSON)
	if !ok || !health.Ok || strings.TrimSpace(health.IP) == "" {
		return proxyRiskSupplementJob{}, false
	}
	meta := config.BrowserProxyProbeMeta{}
	_ = json.Unmarshal([]byte(target.LastProbeMetaJSON), &meta)
	key := riskSupplementPendingKey(target, health.IP)
	return proxyRiskSupplementJob{
		ProxyID: target.ProxyId, PrimaryIP: health.IP,
		ProbeMode: meta.ProbeMode, FrontProxyID: meta.ActualFrontProxyId,
		Proxies: proxies, PendingKey: key,
	}, true
}

func (s *ProxyProbeService) runOnePriorityRiskSupplementIfReady() bool {
	if s == nil || s.riskPriorityQueue == nil {
		return false
	}
	select {
	case job := <-s.riskPriorityQueue:
		s.runRiskSupplement(job)
		s.finishRiskSupplement(job.PendingKey)
		return true
	default:
		return false
	}
}

func (s *ProxyProbeService) riskRoundShouldContinue(trigger string) bool {
	if !strings.EqualFold(strings.TrimSpace(trigger), "maintenance") {
		return true
	}
	if s == nil || s.app == nil || s.app.proxyMaintenanceConfigDAO == nil {
		return false
	}
	configValue, err := s.app.proxyMaintenanceConfigDAO.Get()
	return err == nil && configValue.Enabled
}

func riskSupplementPendingKey(target config.BrowserProxy, primaryIP string) string {
	key := proxyHealthReuseKey(target)
	if key == "" {
		key = strings.ToLower(strings.TrimSpace(target.ProxyId))
	}
	if key == "" || strings.TrimSpace(primaryIP) == "" {
		return ""
	}
	return key + "\x00ip:" + strings.ToLower(strings.TrimSpace(primaryIP))
}

func (s *ProxyProbeService) finishRiskSupplement(key string) {
	if s == nil || key == "" {
		return
	}
	s.riskMu.Lock()
	delete(s.riskPending, key)
	s.riskMu.Unlock()
}

func (s *ProxyProbeService) tryBeginRiskSupplement(key string) bool {
	if s == nil || key == "" {
		return false
	}
	s.riskMu.Lock()
	defer s.riskMu.Unlock()
	if s.riskPending == nil {
		s.riskPending = make(map[string]struct{})
	}
	if _, exists := s.riskPending[key]; exists {
		return false
	}
	s.riskPending[key] = struct{}{}
	return true
}

func (s *ProxyProbeService) runRiskSupplement(job proxyRiskSupplementJob) {
	startedAt := time.Now()
	data, err := s.fetchRiskSupplement(job)
	if s.riskSupplementStopped() {
		return
	}
	s.persistRiskSupplement(job, data, err)
	fields := []logger.Field{
		logger.F("proxy_id", job.ProxyID), logger.F("ip", job.PrimaryIP),
		logger.F("duration_ms", time.Since(startedAt).Milliseconds()),
	}
	if data != nil {
		fields = append(fields,
			logger.F("successful_providers", data["successfulProviders"]),
			logger.F("failed_providers", data["failedProviders"]),
		)
	}
	if err != nil {
		fields = append(fields, logger.F("error", err.Error()))
		logger.New("ProxyRisk").Warn("风险补充全部失败，不影响节点健康", fields...)
		return
	}
	logger.New("ProxyRisk").Info("风险补充完成", fields...)
}

func (s *ProxyProbeService) riskSupplementStopped() bool {
	if s == nil || s.riskStop == nil {
		return true
	}
	select {
	case <-s.riskStop:
		return true
	default:
		return false
	}
}

func (s *ProxyProbeService) fetchRiskSupplement(job proxyRiskSupplementJob) (map[string]interface{}, error) {
	ctx := s.probeCtx
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	target, ok := findProbeTarget(job.ProxyID, job.Proxies)
	if !ok {
		return nil, fmt.Errorf("补充检测时未找到代理节点")
	}
	if strings.EqualFold(job.ProbeMode, "chain") {
		front, found := findProbeTarget(job.FrontProxyID, job.Proxies)
		if !found {
			return nil, fmt.Errorf("补充检测时未找到已选前置节点")
		}
		upstream, release, err := s.app.proxyChainService.ResolveChainedProxyUpstreamWithProxies(target, front, job.Proxies)
		if err != nil {
			return nil, err
		}
		defer release()
		return proxy.FetchProxyRiskSupplementWithUpstreamContext(ctx, job.ProxyID, job.PrimaryIP, upstream, 20*time.Second)
	}
	if proxyProbeNeedsBridge(job.ProxyID, job.Proxies) {
		// Enrichment is always background work. Queue priority lets a manual or
		// preview supplement run before startup backlog, but it must never jump
		// ahead of a user's primary health/latency probe at the bridge gate.
		if !acquireBridgeProbe(ctx, false) {
			return nil, ctx.Err()
		}
		defer releaseBridgeProbe()
	}
	return proxy.FetchProxyRiskSupplementWithClashContext(ctx, job.ProxyID, job.PrimaryIP, job.Proxies, s.app.xrayMgr, s.app.singboxMgr, s.app.clashBridgeMgr)
}

func (s *ProxyProbeService) persistRiskSupplement(job proxyRiskSupplementJob, data map[string]interface{}, supplementErr error) {
	if job.Preview {
		health := job.PreviewHealth
		applyRiskSupplementResult(&health, data, supplementErr)
		health.RawData["riskSupplementOnlyUpdate"] = true
		s.app.emitProxyIPHealthResultEvent("proxy:preview:iphealth:result", health)
		return
	}
	if s == nil || s.app == nil || s.app.browserMgr == nil || s.app.browserMgr.ProxyDAO == nil {
		return
	}
	latest := s.app.getLatestProxies()
	item, found := findBrowserProxyByID(latest, job.ProxyID)
	if !found {
		return
	}
	health, ok := parseProxyIPHealth(item.LastIPHealthJSON)
	if !ok || !health.Ok || !strings.EqualFold(strings.TrimSpace(health.IP), strings.TrimSpace(job.PrimaryIP)) {
		return
	}
	applyRiskSupplementResult(&health, data, supplementErr)
	if s.app.persistEquivalentProxyHealthResult(item, health, latest, true) == 0 {
		return
	}
	health.RawData["riskSupplementOnlyUpdate"] = true
	s.app.emitProxyIPHealthResultEvent("proxy:iphealth:result", health)
	s.app.emitBrowserProxiesUpdated()
}

func applyRiskSupplementResult(health *ProxyIPHealthResult, data map[string]interface{}, supplementErr error) {
	if health == nil {
		return
	}
	if health.RawData == nil {
		health.RawData = map[string]interface{}{}
	}
	history := seedRiskSupplementHistory(health)
	now := time.Now().Format(time.RFC3339)
	health.RawData["riskSupplementSource"] = "risk-aggregate"
	health.RawData["riskSupplementLastAttemptAt"] = now
	if data != nil {
		health.RawData["riskSupplementLastAttempt"] = data
	} else {
		delete(health.RawData, "riskSupplementLastAttempt")
	}
	if supplementErr != nil {
		previousStatus := strings.ToLower(strings.TrimSpace(mapString(health.RawData, "riskSupplementStatus")))
		_, hasPreviousData := health.RawData["riskSupplement"].(map[string]interface{})
		health.RawData["riskSupplementLastAttemptStatus"] = "failed"
		health.RawData["riskSupplementError"] = supplementErr.Error()
		health.RawData["riskSupplementNextRetryAt"] = time.Now().Add(10 * time.Minute).Format(time.RFC3339)
		if hasPreviousData && (previousStatus == "passed" || previousStatus == "partial") {
			// A transient provider outage must not erase the most recent valid
			// score/type result. Keep it as stale data and record the failed
			// observation in history for the trend/detail view.
			health.RawData["riskSupplementStale"] = true
		} else {
			health.RawData["riskSupplementCheckedAt"] = now
			health.RawData["riskSupplementStatus"] = "failed"
			if data != nil {
				// With no older successful value to protect, expose the failed
				// aggregate itself so the detail view can identify the provider
				// and transport error instead of only showing a generic summary.
				health.RawData["riskSupplement"] = data
			}
		}
		storeRiskSupplementHistory(health, history, data, "failed", supplementErr.Error(), now)
		health.UpdatedAt = now
		return
	}
	status := "passed"
	health.RawData["riskSupplementCheckedAt"] = now
	delete(health.RawData, "riskSupplementError")
	delete(health.RawData, "riskSupplementStale")
	health.RawData["riskSupplement"] = data
	health.RawData["riskSupplementLastAttempt"] = data
	// Only IPPure-compatible aggregate fields may update the legacy top-level
	// values. Location-only providers must not masquerade as an IPPure score.
	if _, exists := data["fraudScore"]; exists {
		health.FraudScore = mapInt64(data, "fraudScore")
	}
	if _, exists := data["isResidential"]; exists {
		health.IsResidential = mapBool(data, "isResidential")
	}
	if _, exists := data["isBroadcast"]; exists {
		health.IsBroadcast = mapBool(data, "isBroadcast")
	}
	if riskSupplementHasFailedProviders(data) {
		status = "partial"
		health.RawData["riskSupplementNextRetryAt"] = time.Now().Add(10 * time.Minute).Format(time.RFC3339)
	} else {
		delete(health.RawData, "riskSupplementNextRetryAt")
	}
	health.RawData["riskSupplementStatus"] = status
	health.RawData["riskSupplementLastAttemptStatus"] = status
	// Keep Source authoritative: it identifies the endpoint that proved the
	// node's connectivity and exit IP. Risk aggregation is enrichment metadata,
	// not another health source and must never make the UI wait for a new source.
	storeRiskSupplementHistory(health, history, data, status, "", now)
	health.UpdatedAt = now
}

func seedRiskSupplementHistory(health *ProxyIPHealthResult) []interface{} {
	if health == nil || health.RawData == nil {
		return []interface{}{}
	}
	history := riskSupplementHistoryValues(health.RawData["riskSupplementHistory"])
	// Seed an older result when upgrading existing records that predate history.
	if previousAt := strings.TrimSpace(mapString(health.RawData, "riskSupplementCheckedAt")); previousAt != "" {
		previousStatus := mapString(health.RawData, "riskSupplementStatus")
		var previousData map[string]interface{}
		if previousStatus == "passed" || previousStatus == "partial" {
			previousData, _ = health.RawData["riskSupplement"].(map[string]interface{})
		}
		history = appendRiskSupplementHistoryPoint(history, riskSupplementHistoryPoint(
			health.IP, previousAt, previousStatus, mapString(health.RawData, "riskSupplementError"), previousData,
		))
	}
	return history
}

func storeRiskSupplementHistory(health *ProxyIPHealthResult, history []interface{}, data map[string]interface{}, status, errorText, checkedAt string) {
	if health == nil || health.RawData == nil {
		return
	}
	history = appendRiskSupplementHistoryPoint(history, riskSupplementHistoryPoint(health.IP, checkedAt, status, errorText, data))
	if len(history) > maxRiskSupplementHistory {
		history = append([]interface{}{}, history[len(history)-maxRiskSupplementHistory:]...)
	}
	health.RawData["riskSupplementHistory"] = history
}

func riskSupplementHistoryValues(value interface{}) []interface{} {
	switch items := value.(type) {
	case []interface{}:
		return append([]interface{}{}, items...)
	case []map[string]interface{}:
		out := make([]interface{}, 0, len(items))
		for _, item := range items {
			out = append(out, item)
		}
		return out
	default:
		return []interface{}{}
	}
}

func riskSupplementHistoryPoint(ip, checkedAt, status, errorText string, data map[string]interface{}) map[string]interface{} {
	point := map[string]interface{}{
		"ip": ip, "checkedAt": checkedAt, "status": firstNonEmpty(status, "unknown"), "source": "risk-aggregate",
	}
	if errorText != "" {
		point["error"] = errorText
	}
	if data != nil {
		for _, key := range []string{"fraudScore", "isResidential", "isBroadcast", "providerCount", "successfulProviderCount"} {
			if value, exists := data[key]; exists {
				point[key] = value
			}
		}
	}
	return point
}

func appendRiskSupplementHistoryPoint(history []interface{}, point map[string]interface{}) []interface{} {
	checkedAt := mapString(point, "checkedAt")
	ip := mapString(point, "ip")
	for _, value := range history {
		existing, ok := value.(map[string]interface{})
		if ok && mapString(existing, "checkedAt") == checkedAt && strings.EqualFold(mapString(existing, "ip"), ip) {
			return history
		}
	}
	return append(history, point)
}

func riskSupplementHasFailedProviders(data map[string]interface{}) bool {
	value, ok := data["failedProviders"]
	if !ok {
		return false
	}
	switch items := value.(type) {
	case []string:
		return len(items) > 0
	case []interface{}:
		return len(items) > 0
	default:
		return false
	}
}

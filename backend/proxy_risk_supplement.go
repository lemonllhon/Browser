package backend

import (
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/logger"
	"ant-chrome/backend/internal/proxy"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type proxyRiskSupplementJob struct {
	ProxyID      string
	PrimaryIP    string
	ProbeMode    string
	FrontProxyID string
	Proxies      []config.BrowserProxy
	PendingKey   string
}

func (s *ProxyProbeService) scheduleStoredRiskSupplements(proxies []config.BrowserProxy) {
	if s != nil && s.app != nil {
		proxies = s.app.reconcileEquivalentProxyHealth(proxies)
	}
	for _, target := range proxies {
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
	s.riskMu.Lock()
	if _, exists := s.riskPending[key]; exists {
		s.riskMu.Unlock()
		return
	}
	s.riskPending[key] = struct{}{}
	s.riskMu.Unlock()

	job := proxyRiskSupplementJob{
		ProxyID: target.ProxyId, PrimaryIP: primaryIP,
		ProbeMode: result.Meta.ProbeMode, FrontProxyID: result.Meta.ActualFrontProxyId,
		Proxies: append([]config.BrowserProxy{}, proxies...), PendingKey: key,
	}
	select {
	case s.riskQueue <- job:
		logger.New("ProxyRisk").Info("IPPure 风险补充已排队", logger.F("proxy_id", target.ProxyId), logger.F("ip", primaryIP), logger.F("forced", force))
	default:
		s.finishRiskSupplement(key)
		logger.New("ProxyRisk").Warn("IPPure 风险补充队列已满，跳过本次补充", logger.F("proxy_id", target.ProxyId))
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

func (s *ProxyProbeService) runRiskSupplementLoop() {
	defer close(s.riskDone)
	for {
		select {
		case <-s.riskStop:
			return
		default:
		}
		select {
		case <-s.riskStop:
			return
		case job := <-s.riskQueue:
			s.runRiskSupplement(job)
			s.finishRiskSupplement(job.PendingKey)
		}
	}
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
	s.riskMu.Lock()
	delete(s.riskPending, key)
	s.riskMu.Unlock()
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
		if !acquireBridgeProbe(ctx) {
			return nil, ctx.Err()
		}
		defer releaseBridgeProbe()
	}
	return proxy.FetchProxyRiskSupplementWithClashContext(ctx, job.ProxyID, job.PrimaryIP, job.Proxies, s.app.xrayMgr, s.app.singboxMgr, s.app.clashBridgeMgr)
}

func (s *ProxyProbeService) persistRiskSupplement(job proxyRiskSupplementJob, data map[string]interface{}, supplementErr error) {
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
	if health.RawData == nil {
		health.RawData = map[string]interface{}{}
	}
	now := time.Now().Format(time.RFC3339)
	health.RawData["riskSupplementCheckedAt"] = now
	if supplementErr != nil {
		health.RawData["riskSupplementStatus"] = "failed"
		health.RawData["riskSupplementError"] = supplementErr.Error()
	} else {
		health.RawData["riskSupplementStatus"] = "passed"
		delete(health.RawData, "riskSupplementError")
		health.RawData["riskSupplement"] = data
		// 只有对应供应商真正返回兼容字段时才更新旧版顶层字段；不能用
		// 其他来源的安全分数或连接类型不能冒充 IPPure 字段。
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
			health.RawData["riskSupplementStatus"] = "partial"
			health.RawData["riskSupplementNextRetryAt"] = time.Now().Add(10 * time.Minute).Format(time.RFC3339)
		} else {
			delete(health.RawData, "riskSupplementNextRetryAt")
		}
		health.Source = "trace-cloudflare+risk-aggregate"
	}
	health.UpdatedAt = now
	if s.app.persistEquivalentProxyHealthResult(item, health, latest, true) == 0 {
		return
	}
	s.app.emitProxyIPHealthResultEvent("proxy:iphealth:result", health)
	s.app.emitBrowserProxiesUpdated()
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

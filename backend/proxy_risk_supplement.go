package backend

import (
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/logger"
	"ant-chrome/backend/internal/proxy"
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
}

func (s *ProxyProbeService) scheduleStoredRiskSupplements(proxies []config.BrowserProxy) {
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
		}, proxies)
	}
}

func (s *ProxyProbeService) scheduleRiskSupplement(target config.BrowserProxy, result ProxyProbeExecutionResult, proxies []config.BrowserProxy) {
	if s == nil || s.app == nil || s.riskQueue == nil {
		return
	}
	primaryIP := strings.TrimSpace(mapString(result.Data, "ip"))
	if primaryIP == "" || !proxyRiskSupplementDue(target.LastIPHealthJSON, primaryIP) {
		return
	}
	key := strings.ToLower(strings.TrimSpace(target.ProxyId))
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
		Proxies: append([]config.BrowserProxy{}, proxies...),
	}
	select {
	case s.riskQueue <- job:
		logger.New("ProxyRisk").Info("IPPure 风险补充已排队", logger.F("proxy_id", target.ProxyId), logger.F("ip", primaryIP))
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
			s.finishRiskSupplement(strings.ToLower(strings.TrimSpace(job.ProxyID)))
		}
	}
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
		return proxy.FetchProxyRiskSupplementWithUpstream(job.ProxyID, job.PrimaryIP, upstream, 20*time.Second)
	}
	if proxyProbeNeedsBridge(job.ProxyID, job.Proxies) {
		bridgeProbeMu.Lock()
		defer bridgeProbeMu.Unlock()
	}
	return proxy.FetchProxyRiskSupplementWithClash(job.ProxyID, job.PrimaryIP, job.Proxies, s.app.xrayMgr, s.app.singboxMgr, s.app.clashBridgeMgr)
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
		health.FraudScore = mapInt64(data, "fraudScore")
		health.IsResidential = mapBool(data, "isResidential")
		health.IsBroadcast = mapBool(data, "isBroadcast")
		health.Source = "trace-cloudflare+risk-aggregate"
	}
	health.UpdatedAt = now
	payload, err := json.Marshal(health)
	if err != nil || s.app.browserMgr.ProxyDAO.UpdateIPHealthResult(job.ProxyID, string(payload)) != nil {
		return
	}
	s.app.emitProxyIPHealthResultEvent("proxy:iphealth:result", health)
	s.app.emitBrowserProxiesUpdated()
}

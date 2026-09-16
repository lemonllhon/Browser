package backend

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
)

const proxyPoolHealthGrace = 5 * time.Minute

type proxyCleanupResult struct {
	Deleted      []string
	DeleteFailed int
	Quarantined  int
}

func browserProxyHasFreshSuccessfulHealth(item BrowserProxy, now time.Time, maxAges ...time.Duration) bool {
	return browserProxyHasFreshHealthObservation(item, now, proxyHealthMaxAge(maxAges), true)
}

func proxyHealthMaxAge(values []time.Duration) time.Duration {
	if len(values) > 0 && values[0] > 0 {
		return values[0]
	}
	return time.Duration(browser.DefaultProxyMaintenanceIntervalM)*time.Minute + proxyPoolHealthGrace
}

func (a *App) proxyPoolHealthMaxAge() time.Duration {
	interval := browser.DefaultProxyMaintenanceIntervalM
	if a != nil && a.proxyMaintenanceConfigDAO != nil {
		if configValue, err := a.proxyMaintenanceConfigDAO.Get(); err == nil && configValue.Enabled && configValue.IntervalM >= browser.MinProxyMaintenanceIntervalM && configValue.IntervalM <= browser.MaxProxyMaintenanceIntervalM {
			interval = configValue.IntervalM
		}
	}
	return time.Duration(interval)*time.Minute + proxyPoolHealthGrace
}

func browserProxyHasFreshHealthObservation(item BrowserProxy, now time.Time, maxAge time.Duration, requireSuccess bool) bool {
	health, ok := parseProxyIPHealth(item.LastIPHealthJSON)
	if !ok || (requireSuccess && !health.Ok) {
		return false
	}
	updatedAt := strings.TrimSpace(health.UpdatedAt)
	if updatedAt == "" {
		return false
	}
	parsed, err := time.Parse(time.RFC3339, updatedAt)
	if err != nil || parsed.After(now) || now.Sub(parsed) > maxAge {
		return false
	}
	if requireSuccess {
		meta := config.BrowserProxyProbeMeta{}
		if json.Unmarshal([]byte(item.LastProbeMetaJSON), &meta) == nil && meta.Status == ProxyProbeTargetFailed {
			if metaTime, metaErr := time.Parse(time.RFC3339, strings.TrimSpace(meta.UpdatedAt)); metaErr == nil && !metaTime.Before(parsed) {
				return false
			}
		}
	}
	return true
}

func (a *App) autoDeleteConfigured() bool {
	if a == nil || a.proxyMaintenanceConfigDAO == nil {
		return false
	}
	configValue, err := a.proxyMaintenanceConfigDAO.Get()
	return err == nil && configValue.AutoDelete
}

func (a *App) removeConfirmedFailedProxies(proxyIDs []string, trigger string) proxyCleanupResult {
	result := proxyCleanupResult{Deleted: []string{}}
	if a == nil || a.browserMgr == nil || a.browserMgr.ProxyDAO == nil || !a.autoDeleteConfigured() {
		return result
	}
	if len(proxyIDs) == 0 {
		return result
	}
	wanted := make(map[string]struct{}, len(proxyIDs))
	for _, id := range proxyIDs {
		if id = strings.ToLower(strings.TrimSpace(id)); id != "" {
			wanted[id] = struct{}{}
		}
	}
	log := logger.New("ProxyHealth")
	for _, item := range a.getLatestProxies() {
		if _, ok := wanted[strings.ToLower(strings.TrimSpace(item.ProxyId))]; !ok {
			continue
		}
		meta := config.BrowserProxyProbeMeta{}
		if !isConfirmedFailedProxy(item, &meta) {
			continue
		}
		if strings.TrimSpace(item.SourceID) != "" && strings.HasPrefix(strings.ToLower(strings.TrimSpace(item.SourceURL)), "http") {
			quarantine := browser.ProxySourceQuarantine{
				SourceID: item.SourceID, NodeKey: browser.ProxyQuarantineNodeKey(item), ProxyName: item.ProxyName,
				ConfigHash: browser.ProxyConfigHash(item.ProxyConfig), Reason: meta.Error,
			}
			if a.proxyQuarantineDAO != nil && a.proxyQuarantineDAO.Upsert(quarantine) == nil {
				result.Quarantined++
			}
		}
		if err := a.browserMgr.ProxyDAO.Delete(item.ProxyId); err != nil {
			result.DeleteFailed++
			log.Error("自动删除确认失效节点失败", logger.F("trigger", trigger), logger.F("proxy_id", item.ProxyId), logger.F("error", err.Error()))
			continue
		}
		result.Deleted = append(result.Deleted, item.ProxyId)
		log.Info("自动删除确认失效节点", logger.F("trigger", trigger), logger.F("proxy_id", item.ProxyId), logger.F("proxy_name", item.ProxyName))
	}
	if len(result.Deleted) > 0 {
		a.afterProxyCatalogChanged(result.Deleted)
	}
	return result
}

func confirmedFailedProxyIDs(results ...[]ProxyProbeExecutionResult) []string {
	ids := make([]string, 0)
	seen := make(map[string]struct{})
	for _, list := range results {
		for _, result := range list {
			if result.Meta.Status != ProxyProbeTargetFailed {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(result.ProxyID))
			if key == "" {
				continue
			}
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			ids = append(ids, result.ProxyID)
		}
	}
	return ids
}

func (a *App) afterProxyCatalogChanged(removedIDs []string) {
	if a == nil {
		return
	}
	a.reconcileProfileProxyBindingsAfterRemoval(removedIDs)
	latest := a.getLatestProxies()
	if err := a.persistBrowserProxySnapshot(latest); err != nil {
		logger.New("ProxyHealth").Error("代理目录变化后同步持久快照失败", logger.F("error", err.Error()))
	}
	a.emitBrowserProxiesUpdated()
	a.reconcileRunningSwitchBridges(removedIDs)
}

func (a *App) reconcileRunningSwitchBridges(removedIDs []string) {
	removed := make(map[string]struct{}, len(removedIDs))
	for _, id := range removedIDs {
		removed[strings.ToLower(strings.TrimSpace(id))] = struct{}{}
	}
	a.bridgeMu.Lock()
	bridges := make([]*switchingProxyBridge, 0, len(a.switchBridgeRefs))
	for _, bridge := range a.switchBridgeRefs {
		bridges = append(bridges, bridge)
	}
	a.bridgeMu.Unlock()
	for _, bridge := range bridges {
		if bridge == nil {
			continue
		}
		bridge.mu.RLock()
		current := bridge.current
		hasCurrent := bridge.hasCurrent
		bridge.mu.RUnlock()
		_, wasRemoved := removed[strings.ToLower(strings.TrimSpace(current.ProxyId))]
		if !wasRemoved && hasCurrent {
			if refreshed, found := findBrowserProxyByID(a.getLatestProxies(), current.ProxyId); found && proxyRuntimeIdentity(current) == proxyRuntimeIdentity(refreshed) && a.availabilityService().state(proxyRouteCandidate{exit: refreshed}) != "cooldown" {
				bridge.mu.Lock()
				bridge.current = config.BrowserProxy(refreshed)
				bridge.mu.Unlock()
				continue
			}
		}
		if !wasRemoved && !hasCurrent {
			continue
		}
		if err := bridge.switchNow(); err != nil {
			logger.New("ProxySwitch").Warn("代理池变化后没有健康替代节点", logger.F("profile_id", bridge.profileID), logger.F("error", err.Error()))
		}
	}
}

func (a *App) probeProxyPoolCandidates(candidates []config.BrowserProxy, catalog []config.BrowserProxy) []ProxyProbeExecutionResult {
	return a.probeProxyPoolCandidatesWithContext(context.Background(), candidates, catalog)
}

func (a *App) probeProxyPoolCandidatesWithContext(ctx context.Context, candidates []config.BrowserProxy, catalog []config.BrowserProxy) []ProxyProbeExecutionResult {
	results := make([]ProxyProbeExecutionResult, len(candidates))
	if a == nil || a.proxyProbeService == nil || len(candidates) == 0 {
		return results
	}
	if len(catalog) == 0 {
		catalog = candidates
	}
	type probeJob struct {
		index int
		proxy config.BrowserProxy
	}
	jobs := make(chan probeJob)
	var wg sync.WaitGroup
	workers := maxBrowserProxyIPHealthConcurrency
	if workers > len(candidates) {
		workers = len(candidates)
	}
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				if ctx.Err() != nil {
					continue
				}
				if browserProxyHasFreshHealthObservation(BrowserProxy(job.proxy), time.Now(), a.proxyPoolHealthMaxAge(), false) {
					continue
				}
				results[job.index] = a.proxyProbeService.probe(job.proxy.ProxyId, ProxyProbeIPHealth, nil, proxyProbeOptions{
					Persist: true, Trigger: "proxy-pool-preflight", Proxies: catalog, ProbeCtx: ctx,
				})
			}
		}()
	}
	for index, item := range candidates {
		select {
		case <-ctx.Done():
			break
		case jobs <- probeJob{index: index, proxy: item}:
		}
	}
	close(jobs)
	wg.Wait()
	return results
}

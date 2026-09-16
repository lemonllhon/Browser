package backend

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/config"
)

type BrowserProxySourcePolicy = browser.ProxySourceProbePolicy
type BrowserProxySourceQuarantine = browser.ProxySourceQuarantine
type BrowserProxyMaintenanceConfig = browser.ProxyMaintenanceConfig

func validateProbePolicyJSON(raw, fallback string) (string, error) {
	if strings.TrimSpace(raw) != "" {
		var submitted struct {
			Mode string `json:"mode"`
		}
		if err := json.Unmarshal([]byte(raw), &submitted); err != nil {
			return "", fmt.Errorf("检测策略 JSON 无效: %w", err)
		}
		if submitted.Mode != "" && submitted.Mode != "inherit" && submitted.Mode != "direct" && submitted.Mode != "chain" {
			return "", fmt.Errorf("检测方式无效")
		}
	}
	policy := parseProxyProbePolicy(raw, fallback)
	if policy.Mode == "inherit" && fallback == "direct" {
		policy.Mode = "direct"
	}
	if policy.Mode != "inherit" && policy.Mode != "direct" && policy.Mode != "chain" {
		return "", fmt.Errorf("检测方式无效")
	}
	data, err := json.Marshal(policy)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (a *App) BrowserProxySourcePolicyList() []BrowserProxySourcePolicy {
	if a == nil || a.proxySourcePolicyDAO == nil {
		return []BrowserProxySourcePolicy{}
	}
	items, err := a.proxySourcePolicyDAO.List()
	if err != nil {
		return []BrowserProxySourcePolicy{}
	}
	return items
}

func (a *App) BrowserProxySourcePolicySave(policy BrowserProxySourcePolicy) (BrowserProxySourcePolicy, error) {
	a.proxySourceMutationMu.Lock()
	defer a.proxySourceMutationMu.Unlock()
	if strings.TrimSpace(policy.SourceID) == "" {
		return policy, fmt.Errorf("资源 ID 不能为空")
	}
	probeJSON, err := validateProbePolicyJSON(policy.ProbePolicyJSON, "direct")
	if err != nil {
		return policy, err
	}
	fetchJSON, err := validateProbePolicyJSON(policy.FetchPolicyJSON, "direct")
	if err != nil {
		return policy, err
	}
	policy.ProbePolicyJSON, policy.FetchPolicyJSON = probeJSON, fetchJSON
	if strings.TrimSpace(policy.SourceMetaJSON) == "" {
		policy.SourceMetaJSON = proxySourceMetaJSONForSource(policy.SourceID, a.getLatestProxies())
	}
	policy.UpdatedAt = time.Now().Format(time.RFC3339Nano)
	if err := a.proxySourcePolicyDAO.Upsert(policy); err != nil {
		return policy, err
	}
	a.emitBrowserProxiesUpdated()
	return policy, nil
}

func (a *App) BrowserProxySourcePolicyDelete(sourceID string) error {
	if a == nil || a.proxySourcePolicyDAO == nil {
		return fmt.Errorf("资源策略服务未初始化")
	}
	sourceID = strings.TrimSpace(sourceID)
	if sourceID == "" {
		return fmt.Errorf("资源 ID 不能为空")
	}

	// Source deletion is a structural operation, not just policy cleanup. Keep
	// it mutually exclusive with the final write phase of subscription refresh
	// so an in-flight refresh cannot recreate nodes after the user deletes it.
	a.proxySourceMutationMu.Lock()
	removedIDs := make([]string, 0)
	deleted := false
	defer func() {
		a.proxySourceMutationMu.Unlock()
		if deleted {
			a.afterProxyCatalogChanged(removedIDs)
		}
	}()

	if a.db != nil && a.browserMgr != nil && a.browserMgr.ProxyDAO != nil {
		for _, item := range a.getLatestProxies() {
			if strings.EqualFold(strings.TrimSpace(item.SourceID), sourceID) {
				removedIDs = append(removedIDs, item.ProxyId)
			}
		}
		tx, err := a.db.GetConn().Begin()
		if err != nil {
			return fmt.Errorf("开始删除订阅事务失败: %w", err)
		}
		rollback := true
		defer func() {
			if rollback {
				_ = tx.Rollback()
			}
		}()

		if _, err := tx.Exec(`DELETE FROM browser_proxies WHERE source_id=?`, sourceID); err != nil {
			return fmt.Errorf("删除订阅关联节点失败: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM browser_proxy_source_probe_policies WHERE source_id=?`, sourceID); err != nil {
			return fmt.Errorf("删除订阅策略失败: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM browser_proxy_source_quarantine WHERE source_id=?`, sourceID); err != nil {
			return fmt.Errorf("删除订阅隔离记录失败: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("提交删除订阅事务失败: %w", err)
		}
		rollback = false

		if cached, ok := a.browserMgr.ProxyDAO.(interface{ InvalidateCache() }); ok {
			cached.InvalidateCache()
		}
		latest, err := a.browserMgr.ProxyDAO.List()
		if err != nil {
			return fmt.Errorf("读取删除后的代理列表失败: %w", err)
		}
		if a.config != nil {
			a.config.Browser.Proxies = append([]BrowserProxy{}, latest...)
		}
		if err := a.persistBrowserProxySnapshot(latest); err != nil {
			return fmt.Errorf("订阅已删除，但持久快照同步失败: %w", err)
		}
		deleted = true
		return nil
	}

	// Reduced test/legacy environments may not have the shared SQLite handle.
	// Keep the previous policy/quarantine cleanup behavior in that case.
	if err := a.proxySourcePolicyDAO.Delete(sourceID); err != nil {
		return err
	}
	if a.proxyQuarantineDAO != nil {
		if err := a.proxyQuarantineDAO.DeleteSource(sourceID); err != nil {
			return fmt.Errorf("删除代理资源隔离记录失败: %w", err)
		}
	}
	a.emitBrowserProxiesUpdated()
	return nil
}

func (a *App) BrowserProxySourceQuarantineList(sourceID string) []BrowserProxySourceQuarantine {
	if a == nil || a.proxyQuarantineDAO == nil {
		return []BrowserProxySourceQuarantine{}
	}
	items, err := a.proxyQuarantineDAO.List(sourceID)
	if err != nil {
		return []BrowserProxySourceQuarantine{}
	}
	return items
}

func (a *App) BrowserProxySourceQuarantineRecover(sourceID, nodeKey string) error {
	if a == nil || a.proxyQuarantineDAO == nil {
		return fmt.Errorf("隔离区服务未初始化")
	}
	return a.proxyQuarantineDAO.Delete(sourceID, nodeKey)
}

func (a *App) BrowserProxySourceQuarantineRetry(sourceID, nodeKey string) error {
	if err := a.BrowserProxySourceQuarantineRecover(sourceID, nodeKey); err != nil {
		return err
	}
	result := a.refreshProxySource(sourceID, a.getLatestProxies())
	if !result.Success {
		return fmt.Errorf("立即重试失败: %s", result.Error)
	}
	a.emitBrowserProxiesUpdated()
	return nil
}

func (a *App) BrowserProxySourceRefresh(sourceID string) error {
	result := a.refreshProxySource(strings.TrimSpace(sourceID), a.getLatestProxies())
	if !result.Success {
		return fmt.Errorf("%s", firstNonEmpty(result.Error, "订阅刷新失败"))
	}
	if len(result.RemovedIDs) == 0 {
		a.emitBrowserProxiesUpdated()
	}
	// A manual subscription refresh may introduce nodes that have never been
	// checked. Run only those changed rows through the authoritative health
	// batch; its optional risk enrichment is queued as a separate serial round.
	if len(result.ChangedIDs) > 0 && a.proxyProbeService != nil {
		changedIDs := append([]string{}, result.ChangedIDs...)
		go a.browserProxyBatchCheckIPHealth(changedIDs, maxBrowserProxyIPHealthConcurrency, "source-refresh")
	}
	return nil
}

func (a *App) BrowserProxyMaintenanceConfigGet() BrowserProxyMaintenanceConfig {
	if a == nil || a.proxyMaintenanceConfigDAO == nil {
		return BrowserProxyMaintenanceConfig{ConfigID: "global", IntervalM: browser.DefaultProxyMaintenanceIntervalM, AutoDelete: true}
	}
	configValue, err := a.proxyMaintenanceConfigDAO.Get()
	if err != nil {
		return BrowserProxyMaintenanceConfig{ConfigID: "global", IntervalM: browser.DefaultProxyMaintenanceIntervalM, AutoDelete: true}
	}
	return configValue
}

func (a *App) BrowserProxyMaintenanceConfigSave(configValue BrowserProxyMaintenanceConfig) (BrowserProxyMaintenanceConfig, error) {
	if a == nil || a.proxyMaintenanceConfigDAO == nil {
		return configValue, fmt.Errorf("维护配置服务未初始化")
	}
	if configValue.IntervalM < browser.MinProxyMaintenanceIntervalM || configValue.IntervalM > browser.MaxProxyMaintenanceIntervalM {
		return configValue, fmt.Errorf("定时间隔必须为 60 至 1440 分钟")
	}
	previous, previousErr := a.proxyMaintenanceConfigDAO.Get()
	configValue.ConfigID, configValue.UpdatedAt = "global", time.Now().Format(time.RFC3339)
	if err := a.proxyMaintenanceConfigDAO.Save(configValue); err != nil {
		return configValue, err
	}
	// 自动删除只影响维护轮次中的清理阶段，不应重置下一次定时维护。
	// 只有开关或间隔改变时才重新编排后端独立定时器。
	if a.proxyMaintenanceCoordinator != nil && (previousErr != nil || previous.Enabled != configValue.Enabled || previous.IntervalM != configValue.IntervalM) {
		a.proxyMaintenanceCoordinator.Wake()
	}
	return configValue, nil
}

func (a *App) BrowserProxyMaintenanceRunOnce() (map[string]interface{}, error) {
	if a == nil || a.proxyMaintenanceCoordinator == nil {
		return nil, fmt.Errorf("维护协调器未初始化")
	}
	if !a.proxyMaintenanceCoordinator.RunOnce() {
		return a.proxyMaintenanceCoordinator.State(), fmt.Errorf("全局自动刷新已关闭或维护任务正在运行")
	}
	return a.proxyMaintenanceCoordinator.State(), nil
}

func (a *App) browserProxySourcePolicy(sourceID string) config.BrowserProxyProbePolicy {
	if a == nil || a.proxySourcePolicyDAO == nil {
		return defaultProxyProbePolicy("direct")
	}
	item, err := a.proxySourcePolicyDAO.Get(sourceID)
	if err == sql.ErrNoRows || err != nil {
		return defaultProxyProbePolicy("direct")
	}
	return parseProxyProbePolicy(item.ProbePolicyJSON, "direct")
}

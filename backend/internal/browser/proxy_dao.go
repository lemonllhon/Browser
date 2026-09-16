package browser

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// ProxyDAO 代理列表持久化接口
type ProxyDAO interface {
	List() ([]Proxy, error)
	ListByGroup(groupName string) ([]Proxy, error)
	ListGroups() ([]string, error)
	Upsert(proxy Proxy) error
	Delete(proxyId string) error
	UpdateSpeedResult(proxyId string, ok bool, latencyMs int64, testedAt string) error
	UpdateIPHealthResult(proxyId string, healthJSON string) error
}

type ProxyProbeMetaDAO interface {
	UpdateProbeMeta(proxyId string, metaJSON string) error
}

// SQLiteProxyDAO 基于 SQLite 的 ProxyDAO 实现
type SQLiteProxyDAO struct {
	db *sql.DB
}

// NewSQLiteProxyDAO 创建 SQLiteProxyDAO
func NewSQLiteProxyDAO(db *sql.DB) *SQLiteProxyDAO {
	return &SQLiteProxyDAO{db: db}
}

// List 查询所有代理，按 sort_order 升序
func (d *SQLiteProxyDAO) List() ([]Proxy, error) {
	rows, err := d.db.Query(`
		SELECT proxy_id, proxy_name, proxy_config, dns_servers, COALESCE(group_name, ''),
		       COALESCE(source_id, ''), COALESCE(source_url, ''), COALESCE(source_display_name, ''), COALESCE(source_name_prefix, ''),
		       COALESCE(source_filter_json, ''), COALESCE(source_auto_refresh, 0),
		       COALESCE(source_refresh_interval_m, 0), COALESCE(source_last_refresh_at, ''),
		       COALESCE(last_latency_ms, -1), COALESCE(last_test_ok, 0), COALESCE(last_tested_at, ''),
		       COALESCE(last_ip_health_json, ''), COALESCE(probe_policy_json, '{"mode":"inherit"}'),
		       COALESCE(last_probe_meta_json, ''), COALESCE(allow_auto_probe_front, 1),
		       sort_order
		FROM browser_proxies ORDER BY sort_order ASC, created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("查询代理列表失败: %w", err)
	}
	defer rows.Close()
	return scanProxies(rows)
}

// ListByGroup 按分组名称查询代理
func (d *SQLiteProxyDAO) ListByGroup(groupName string) ([]Proxy, error) {
	rows, err := d.db.Query(`
		SELECT proxy_id, proxy_name, proxy_config, dns_servers, COALESCE(group_name, ''),
		       COALESCE(source_id, ''), COALESCE(source_url, ''), COALESCE(source_display_name, ''), COALESCE(source_name_prefix, ''),
		       COALESCE(source_filter_json, ''), COALESCE(source_auto_refresh, 0),
		       COALESCE(source_refresh_interval_m, 0), COALESCE(source_last_refresh_at, ''),
		       COALESCE(last_latency_ms, -1), COALESCE(last_test_ok, 0), COALESCE(last_tested_at, ''),
		       COALESCE(last_ip_health_json, ''), COALESCE(probe_policy_json, '{"mode":"inherit"}'),
		       COALESCE(last_probe_meta_json, ''), COALESCE(allow_auto_probe_front, 1),
		       sort_order
		FROM browser_proxies WHERE group_name = ?
		ORDER BY sort_order ASC, created_at ASC`, groupName)
	if err != nil {
		return nil, fmt.Errorf("按分组查询代理失败: %w", err)
	}
	defer rows.Close()
	return scanProxies(rows)
}

// ListGroups 获取所有非空分组名称（去重）
func (d *SQLiteProxyDAO) ListGroups() ([]string, error) {
	rows, err := d.db.Query(`
		SELECT DISTINCT group_name FROM browser_proxies
		WHERE group_name != '' ORDER BY group_name ASC`)
	if err != nil {
		return nil, fmt.Errorf("查询代理分组失败: %w", err)
	}
	defer rows.Close()

	var groups []string
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	return groups, rows.Err()
}

// Upsert 新增或更新代理
func (d *SQLiteProxyDAO) Upsert(proxy Proxy) error {
	return upsertProxy(d.db, proxy)
}

type proxySQLExecutor interface {
	Exec(string, ...any) (sql.Result, error)
}

func upsertProxy(executor proxySQLExecutor, proxy Proxy) error {
	now := time.Now().Format(time.RFC3339)
	autoRefreshInt := 0
	if proxy.SourceAutoRefresh {
		autoRefreshInt = 1
	}
	allowAutoFrontInt := 0
	// Legacy callers do not know this field; an empty policy means an old
	// payload and must preserve the migration's default-allow behavior.
	if strings.TrimSpace(proxy.ProbePolicyJSON) == "" {
		proxy.AllowAutoProbeFront = true
	}
	if proxy.AllowAutoProbeFront {
		allowAutoFrontInt = 1
	}
	lastTestOKInt := 0
	if proxy.LastTestOk {
		lastTestOKInt = 1
	}
	lastLatencyMs := proxy.LastLatencyMs
	if strings.TrimSpace(proxy.LastTestedAt) == "" && !proxy.LastTestOk && lastLatencyMs == 0 {
		lastLatencyMs = -1
	}
	probePolicyJSON := strings.TrimSpace(proxy.ProbePolicyJSON)
	if probePolicyJSON == "" {
		probePolicyJSON = `{"mode":"inherit"}`
	}
	_, err := executor.Exec(`
		INSERT INTO browser_proxies (
		  proxy_id, proxy_name, proxy_config, dns_servers, group_name,
		  source_id, source_url, source_display_name, source_name_prefix, source_filter_json,
		  source_auto_refresh, source_refresh_interval_m, source_last_refresh_at,
		  last_latency_ms, last_test_ok, last_tested_at, last_ip_health_json,
		  probe_policy_json, last_probe_meta_json, allow_auto_probe_front,
		  sort_order, created_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(proxy_id) DO UPDATE SET
		  proxy_name   = excluded.proxy_name,
		  proxy_config = excluded.proxy_config,
		  dns_servers  = excluded.dns_servers,
		  group_name   = excluded.group_name,
		  source_id    = excluded.source_id,
		  source_url   = excluded.source_url,
		  source_display_name = excluded.source_display_name,
		  source_name_prefix = excluded.source_name_prefix,
		  source_filter_json = excluded.source_filter_json,
		  source_auto_refresh = excluded.source_auto_refresh,
		  source_refresh_interval_m = excluded.source_refresh_interval_m,
		  source_last_refresh_at = excluded.source_last_refresh_at,
		  probe_policy_json = CASE
		    WHEN excluded.probe_policy_json = '' THEN browser_proxies.probe_policy_json
		    ELSE excluded.probe_policy_json
		  END,
		  allow_auto_probe_front = excluded.allow_auto_probe_front,
		  last_latency_ms = CASE WHEN browser_proxies.proxy_config != excluded.proxy_config OR browser_proxies.dns_servers != excluded.dns_servers OR browser_proxies.probe_policy_json != excluded.probe_policy_json OR browser_proxies.source_id != excluded.source_id THEN -1 WHEN excluded.last_tested_at != '' THEN excluded.last_latency_ms ELSE browser_proxies.last_latency_ms END,
		  last_test_ok = CASE WHEN browser_proxies.proxy_config != excluded.proxy_config OR browser_proxies.dns_servers != excluded.dns_servers OR browser_proxies.probe_policy_json != excluded.probe_policy_json OR browser_proxies.source_id != excluded.source_id THEN 0 WHEN excluded.last_tested_at != '' THEN excluded.last_test_ok ELSE browser_proxies.last_test_ok END,
		  last_tested_at = CASE WHEN browser_proxies.proxy_config != excluded.proxy_config OR browser_proxies.dns_servers != excluded.dns_servers OR browser_proxies.probe_policy_json != excluded.probe_policy_json OR browser_proxies.source_id != excluded.source_id THEN '' WHEN excluded.last_tested_at != '' THEN excluded.last_tested_at ELSE browser_proxies.last_tested_at END,
		  last_ip_health_json = CASE WHEN browser_proxies.proxy_config != excluded.proxy_config OR browser_proxies.dns_servers != excluded.dns_servers OR browser_proxies.probe_policy_json != excluded.probe_policy_json OR browser_proxies.source_id != excluded.source_id THEN '' WHEN excluded.last_ip_health_json != '' THEN excluded.last_ip_health_json ELSE browser_proxies.last_ip_health_json END,
		  last_probe_meta_json = CASE WHEN browser_proxies.proxy_config != excluded.proxy_config OR browser_proxies.dns_servers != excluded.dns_servers OR browser_proxies.probe_policy_json != excluded.probe_policy_json OR browser_proxies.source_id != excluded.source_id THEN '' WHEN excluded.last_probe_meta_json != '' THEN excluded.last_probe_meta_json ELSE browser_proxies.last_probe_meta_json END,
		  sort_order   = excluded.sort_order`,
		proxy.ProxyId, proxy.ProxyName, proxy.ProxyConfig, proxy.DnsServers, proxy.GroupName,
		proxy.SourceID, proxy.SourceURL, proxy.SourceDisplayName, proxy.SourceNamePrefix, proxy.SourceFilterJSON,
		autoRefreshInt, proxy.SourceRefreshIntervalM, proxy.SourceLastRefreshAt,
		lastLatencyMs, lastTestOKInt, proxy.LastTestedAt, proxy.LastIPHealthJSON,
		probePolicyJSON, proxy.LastProbeMetaJSON, allowAutoFrontInt, proxy.SortOrder, now,
	)
	if err != nil {
		return fmt.Errorf("保存代理失败: %w", err)
	}
	return nil
}

// Delete 删除单个代理
func (d *SQLiteProxyDAO) Delete(proxyId string) error {
	_, err := d.db.Exec(`DELETE FROM browser_proxies WHERE proxy_id = ?`, proxyId)
	if err != nil {
		return fmt.Errorf("删除代理失败: %w", err)
	}
	return nil
}

// UpdateSpeedResult 更新单个代理的测速结果
func (d *SQLiteProxyDAO) UpdateSpeedResult(proxyId string, ok bool, latencyMs int64, testedAt string) error {
	okInt := 0
	if ok {
		okInt = 1
	}
	_, err := d.db.Exec(`
		UPDATE browser_proxies SET last_latency_ms=?, last_test_ok=?, last_tested_at=?
		WHERE proxy_id=?`, latencyMs, okInt, testedAt, proxyId)
	if err != nil {
		return fmt.Errorf("更新测速结果失败: %w", err)
	}
	return nil
}

// UpdateIPHealthResult 更新单个代理的 IP 健康检测结果（JSON 字符串）
func (d *SQLiteProxyDAO) UpdateIPHealthResult(proxyId string, healthJSON string) error {
	_, err := d.db.Exec(`
		UPDATE browser_proxies SET last_ip_health_json=?
		WHERE proxy_id=?`, healthJSON, proxyId)
	if err != nil {
		return fmt.Errorf("更新 IP 健康结果失败: %w", err)
	}
	return nil
}

// UpdateProbeMeta updates only the structured status. Legacy successful
// latency and IP-health values are deliberately managed by their own methods.
func (d *SQLiteProxyDAO) UpdateProbeMeta(proxyId string, metaJSON string) error {
	_, err := d.db.Exec(`UPDATE browser_proxies SET last_probe_meta_json=? WHERE proxy_id=?`, metaJSON, proxyId)
	if err != nil {
		return fmt.Errorf("更新代理结构化检测结果失败: %w", err)
	}
	return nil
}

func scanProxies(rows *sql.Rows) ([]Proxy, error) {
	var list []Proxy
	for rows.Next() {
		var p Proxy
		var okInt int
		var autoRefreshInt int
		var allowAutoFrontInt int
		if err := rows.Scan(
			&p.ProxyId, &p.ProxyName, &p.ProxyConfig, &p.DnsServers, &p.GroupName,
			&p.SourceID, &p.SourceURL, &p.SourceDisplayName, &p.SourceNamePrefix, &p.SourceFilterJSON,
			&autoRefreshInt, &p.SourceRefreshIntervalM, &p.SourceLastRefreshAt,
			&p.LastLatencyMs, &okInt, &p.LastTestedAt, &p.LastIPHealthJSON,
			&p.ProbePolicyJSON, &p.LastProbeMetaJSON, &allowAutoFrontInt, &p.SortOrder,
		); err != nil {
			return nil, fmt.Errorf("读取代理行失败: %w", err)
		}
		p.LastTestOk = okInt == 1
		p.SourceAutoRefresh = autoRefreshInt == 1
		p.AllowAutoProbeFront = allowAutoFrontInt == 1
		list = append(list, p)
	}
	return list, rows.Err()
}

// ReplaceSource commits a complete validated directory and its metadata in one
// transaction. Readers see the previous directory until commit succeeds.
func (d *SQLiteProxyDAO) ReplaceSource(sourceID string, items []Proxy, policy ProxySourceProbePolicy) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, item := range items {
		if item.SourceID != sourceID {
			return fmt.Errorf("资源节点归属不一致")
		}
		if err := upsertProxy(tx, item); err != nil {
			return err
		}
	}
	rows, err := tx.Query(`SELECT proxy_id FROM browser_proxies WHERE source_id=?`, sourceID)
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, item := range items {
		keep[item.ProxyId] = true
	}
	removed := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		if !keep[id] {
			removed = append(removed, id)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range removed {
		if _, err := tx.Exec(`DELETE FROM browser_proxies WHERE proxy_id=?`, id); err != nil {
			return err
		}
	}
	if err := upsertProxySourcePolicy(tx, policy); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateIPHealthResultIfCurrent rejects a result prepared for an older node
// definition or an IP observation already superseded by another probe.
func (d *SQLiteProxyDAO) UpdateIPHealthResultIfCurrent(expected Proxy, payload string) (bool, error) {
	result, err := d.db.Exec(`UPDATE browser_proxies SET last_ip_health_json=? WHERE proxy_id=? AND proxy_config=? AND dns_servers=? AND source_id=? AND probe_policy_json=? AND last_ip_health_json=?`, payload, expected.ProxyId, expected.ProxyConfig, expected.DnsServers, expected.SourceID, expected.ProbePolicyJSON, expected.LastIPHealthJSON)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

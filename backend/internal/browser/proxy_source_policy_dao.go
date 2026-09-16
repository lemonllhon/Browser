package browser

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type ProxySourceProbePolicy struct {
	SourceID        string `json:"sourceId"`
	ProbePolicyJSON string `json:"probePolicyJson"`
	FetchPolicyJSON string `json:"fetchPolicyJson"`
	SourceMetaJSON  string `json:"sourceMetaJson,omitempty"`
	UpdatedAt       string `json:"updatedAt"`
}

type ProxyMaintenanceConfig struct {
	ConfigID   string `json:"configId"`
	Enabled    bool   `json:"enabled"`
	IntervalM  int    `json:"intervalM"`
	AutoDelete bool   `json:"autoDelete"`
	UpdatedAt  string `json:"updatedAt"`
}

const (
	DefaultProxyMaintenanceIntervalM = 60
	MinProxyMaintenanceIntervalM     = 60
	MaxProxyMaintenanceIntervalM     = 24 * 60
)

type ProxySourcePolicyDAO interface {
	List() ([]ProxySourceProbePolicy, error)
	Get(sourceID string) (ProxySourceProbePolicy, error)
	Upsert(policy ProxySourceProbePolicy) error
	Delete(sourceID string) error
}

type ProxyMaintenanceConfigDAO interface {
	Get() (ProxyMaintenanceConfig, error)
	Save(config ProxyMaintenanceConfig) error
}

type SQLiteProxySourcePolicyDAO struct{ db *sql.DB }
type SQLiteProxyMaintenanceConfigDAO struct{ db *sql.DB }

func NewSQLiteProxySourcePolicyDAO(db *sql.DB) *SQLiteProxySourcePolicyDAO {
	return &SQLiteProxySourcePolicyDAO{db: db}
}

func NewSQLiteProxyMaintenanceConfigDAO(db *sql.DB) *SQLiteProxyMaintenanceConfigDAO {
	return &SQLiteProxyMaintenanceConfigDAO{db: db}
}

func (d *SQLiteProxySourcePolicyDAO) List() ([]ProxySourceProbePolicy, error) {
	rows, err := d.db.Query(`SELECT source_id, probe_policy_json, fetch_policy_json, source_meta_json, updated_at
		FROM browser_proxy_source_probe_policies ORDER BY source_id`)
	if err != nil {
		return nil, fmt.Errorf("查询代理资源检测策略失败: %w", err)
	}
	defer rows.Close()
	items := make([]ProxySourceProbePolicy, 0)
	for rows.Next() {
		var item ProxySourceProbePolicy
		if err := rows.Scan(&item.SourceID, &item.ProbePolicyJSON, &item.FetchPolicyJSON, &item.SourceMetaJSON, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (d *SQLiteProxySourcePolicyDAO) Get(sourceID string) (ProxySourceProbePolicy, error) {
	var item ProxySourceProbePolicy
	err := d.db.QueryRow(`SELECT source_id, probe_policy_json, fetch_policy_json, source_meta_json, updated_at
		FROM browser_proxy_source_probe_policies WHERE source_id=?`, strings.TrimSpace(sourceID)).Scan(
		&item.SourceID, &item.ProbePolicyJSON, &item.FetchPolicyJSON, &item.SourceMetaJSON, &item.UpdatedAt,
	)
	if err != nil {
		return ProxySourceProbePolicy{}, err
	}
	return item, nil
}

func (d *SQLiteProxySourcePolicyDAO) Upsert(policy ProxySourceProbePolicy) error {
	return upsertProxySourcePolicy(d.db, policy)
}

func upsertProxySourcePolicy(executor proxySQLExecutor, policy ProxySourceProbePolicy) error {
	sourceID := strings.TrimSpace(policy.SourceID)
	if sourceID == "" {
		return fmt.Errorf("资源 ID 不能为空")
	}
	probeJSON := strings.TrimSpace(policy.ProbePolicyJSON)
	if probeJSON == "" {
		probeJSON = `{"mode":"direct"}`
	}
	fetchJSON := strings.TrimSpace(policy.FetchPolicyJSON)
	if fetchJSON == "" {
		fetchJSON = `{"mode":"direct"}`
	}
	updatedAt := strings.TrimSpace(policy.UpdatedAt)
	if updatedAt == "" {
		updatedAt = time.Now().Format(time.RFC3339)
	}
	_, err := executor.Exec(`INSERT INTO browser_proxy_source_probe_policies
		(source_id, probe_policy_json, fetch_policy_json, source_meta_json, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(source_id) DO UPDATE SET
		probe_policy_json=excluded.probe_policy_json,
		fetch_policy_json=excluded.fetch_policy_json,
		source_meta_json=CASE WHEN excluded.source_meta_json='' THEN browser_proxy_source_probe_policies.source_meta_json ELSE excluded.source_meta_json END,
		updated_at=excluded.updated_at`, sourceID, probeJSON, fetchJSON, strings.TrimSpace(policy.SourceMetaJSON), updatedAt)
	if err != nil {
		return fmt.Errorf("保存代理资源检测策略失败: %w", err)
	}
	return nil
}

func (d *SQLiteProxySourcePolicyDAO) Delete(sourceID string) error {
	_, err := d.db.Exec(`DELETE FROM browser_proxy_source_probe_policies WHERE source_id=?`, strings.TrimSpace(sourceID))
	if err != nil {
		return fmt.Errorf("删除代理资源检测策略失败: %w", err)
	}
	return nil
}

func normalizeMaintenanceConfig(config ProxyMaintenanceConfig) ProxyMaintenanceConfig {
	config.ConfigID = "global"
	if config.IntervalM < MinProxyMaintenanceIntervalM {
		config.IntervalM = MinProxyMaintenanceIntervalM
	}
	if config.IntervalM > MaxProxyMaintenanceIntervalM {
		config.IntervalM = MaxProxyMaintenanceIntervalM
	}
	if strings.TrimSpace(config.UpdatedAt) == "" {
		config.UpdatedAt = time.Now().Format(time.RFC3339)
	}
	return config
}

func (d *SQLiteProxyMaintenanceConfigDAO) Get() (ProxyMaintenanceConfig, error) {
	var config ProxyMaintenanceConfig
	var enabled, autoDelete int
	err := d.db.QueryRow(`SELECT config_id, enabled, interval_m, auto_delete, updated_at
		FROM browser_proxy_maintenance_config WHERE config_id='global'`).Scan(
		&config.ConfigID, &enabled, &config.IntervalM, &autoDelete, &config.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		config = normalizeMaintenanceConfig(ProxyMaintenanceConfig{AutoDelete: true, IntervalM: DefaultProxyMaintenanceIntervalM})
		if saveErr := d.Save(config); saveErr != nil {
			return ProxyMaintenanceConfig{}, saveErr
		}
		return config, nil
	}
	if err != nil {
		return ProxyMaintenanceConfig{}, fmt.Errorf("读取代理维护配置失败: %w", err)
	}
	config.Enabled = enabled == 1
	config.AutoDelete = autoDelete == 1
	return normalizeMaintenanceConfig(config), nil
}

func (d *SQLiteProxyMaintenanceConfigDAO) Save(config ProxyMaintenanceConfig) error {
	config = normalizeMaintenanceConfig(config)
	enabled, autoDelete := 0, 0
	if config.Enabled {
		enabled = 1
	}
	if config.AutoDelete {
		autoDelete = 1
	}
	_, err := d.db.Exec(`INSERT INTO browser_proxy_maintenance_config
		(config_id, enabled, interval_m, auto_delete, updated_at) VALUES ('global', ?, ?, ?, ?)
		ON CONFLICT(config_id) DO UPDATE SET enabled=excluded.enabled,
		interval_m=excluded.interval_m, auto_delete=excluded.auto_delete, updated_at=excluded.updated_at`,
		enabled, config.IntervalM, autoDelete, config.UpdatedAt)
	if err != nil {
		return fmt.Errorf("保存代理维护配置失败: %w", err)
	}
	return nil
}

package browser

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

type ProxySourceQuarantine struct {
	SourceID      string `json:"sourceId"`
	NodeKey       string `json:"nodeKey"`
	ProxyName     string `json:"proxyName"`
	ConfigHash    string `json:"configHash"`
	Reason        string `json:"reason"`
	FirstFailedAt string `json:"firstFailedAt"`
	LastFailedAt  string `json:"lastFailedAt"`
	RetryAfter    string `json:"retryAfter"`
}

type ProxyQuarantineDAO interface {
	List(sourceID string) ([]ProxySourceQuarantine, error)
	Upsert(item ProxySourceQuarantine) error
	Delete(sourceID, nodeKey string) error
	DeleteSource(sourceID string) error
}

type SQLiteProxyQuarantineDAO struct{ db *sql.DB }

func NewSQLiteProxyQuarantineDAO(db *sql.DB) *SQLiteProxyQuarantineDAO {
	return &SQLiteProxyQuarantineDAO{db: db}
}

func ProxyConfigHash(value string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(value)))
	return hex.EncodeToString(sum[:])
}

func ProxyQuarantineNodeKey(proxy Proxy) string {
	identity := strings.ToLower(strings.TrimSpace(proxy.ProxyName)) + "\x00" + ProxyConfigHash(proxy.ProxyConfig)
	sum := sha256.Sum256([]byte(identity))
	return hex.EncodeToString(sum[:])
}

func (d *SQLiteProxyQuarantineDAO) List(sourceID string) ([]ProxySourceQuarantine, error) {
	query := `SELECT source_id, node_key, proxy_name, config_hash, reason,
		first_failed_at, last_failed_at, retry_after FROM browser_proxy_source_quarantine`
	args := []any{}
	if strings.TrimSpace(sourceID) != "" {
		query += ` WHERE source_id=?`
		args = append(args, strings.TrimSpace(sourceID))
	}
	query += ` ORDER BY last_failed_at DESC, source_id, proxy_name`
	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询代理资源隔离记录失败: %w", err)
	}
	defer rows.Close()
	items := make([]ProxySourceQuarantine, 0)
	for rows.Next() {
		var item ProxySourceQuarantine
		if err := rows.Scan(&item.SourceID, &item.NodeKey, &item.ProxyName, &item.ConfigHash, &item.Reason,
			&item.FirstFailedAt, &item.LastFailedAt, &item.RetryAfter); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (d *SQLiteProxyQuarantineDAO) Upsert(item ProxySourceQuarantine) error {
	now := time.Now()
	if strings.TrimSpace(item.FirstFailedAt) == "" {
		item.FirstFailedAt = now.Format(time.RFC3339)
	}
	item.LastFailedAt = now.Format(time.RFC3339)
	if strings.TrimSpace(item.RetryAfter) == "" {
		item.RetryAfter = now.Add(24 * time.Hour).Format(time.RFC3339)
	}
	_, err := d.db.Exec(`INSERT INTO browser_proxy_source_quarantine
		(source_id, node_key, proxy_name, config_hash, reason, first_failed_at, last_failed_at, retry_after)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(source_id, node_key) DO UPDATE SET proxy_name=excluded.proxy_name,
		config_hash=excluded.config_hash, reason=excluded.reason,
		last_failed_at=excluded.last_failed_at, retry_after=excluded.retry_after`,
		item.SourceID, item.NodeKey, item.ProxyName, item.ConfigHash, item.Reason,
		item.FirstFailedAt, item.LastFailedAt, item.RetryAfter)
	if err != nil {
		return fmt.Errorf("保存代理资源隔离记录失败: %w", err)
	}
	return nil
}

func (d *SQLiteProxyQuarantineDAO) Delete(sourceID, nodeKey string) error {
	_, err := d.db.Exec(`DELETE FROM browser_proxy_source_quarantine WHERE source_id=? AND node_key=?`,
		strings.TrimSpace(sourceID), strings.TrimSpace(nodeKey))
	return err
}

func (d *SQLiteProxyQuarantineDAO) DeleteSource(sourceID string) error {
	_, err := d.db.Exec(`DELETE FROM browser_proxy_source_quarantine WHERE source_id=?`, strings.TrimSpace(sourceID))
	return err
}

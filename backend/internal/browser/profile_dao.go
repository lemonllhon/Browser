package browser

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ProfileDAO 实例配置持久化接口
type ProfileDAO interface {
	List() ([]*Profile, error)
	GetById(profileId string) (*Profile, error)
	Upsert(profile *Profile) error
	Delete(profileId string) error
}

type FingerprintMigrationDAO interface {
	CommitFingerprintMigration(profileId string, intent FingerprintIntent, seed string, legacySnapshot []string) error
}

func (d *SQLiteProfileDAO) CommitFingerprintMigration(profileId string, intent FingerprintIntent, seed string, legacySnapshot []string) error {
	intent = NormalizeFingerprintIntent(intent)
	if err := ValidateFingerprintIntent(intent); err != nil {
		return err
	}
	intent.Migration.Status = "current"
	intent.Migration.LegacySnapshotID = profileId + ":legacy-fingerprint-v1"
	intent.Migration.JournalRevision++
	if intent.Migration.JournalRevision < 1 {
		intent.Migration.JournalRevision = 1
	}
	intentJSON, _ := json.Marshal(intent)
	snapshotJSON, _ := json.Marshal(legacySnapshot)
	tx, err := d.db.Begin()
	if err != nil {
		return fmt.Errorf("start fingerprint migration: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.Exec(`UPDATE browser_profiles SET fingerprint_intent_json=?, fingerprint_root_seed=?, fingerprint_legacy_snapshot=?, fingerprint_args='[]', updated_at=? WHERE profile_id=? AND fingerprint_root_seed=''`, string(intentJSON), seed, string(snapshotJSON), time.Now().Format(time.RFC3339), profileId)
	if err != nil {
		return fmt.Errorf("commit fingerprint migration: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil || rows != 1 {
		return fmt.Errorf("fingerprint migration state changed")
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit fingerprint migration transaction: %w", err)
	}
	return nil
}

// SQLiteProfileDAO 基于 SQLite 的 ProfileDAO 实现
type SQLiteProfileDAO struct {
	db *sql.DB
}

// NewSQLiteProfileDAO 创建 SQLiteProfileDAO
func NewSQLiteProfileDAO(db *sql.DB) *SQLiteProfileDAO {
	return &SQLiteProfileDAO{db: db}
}

// List 查询所有实例配置，按创建时间升序
func (d *SQLiteProfileDAO) List() ([]*Profile, error) {
	rows, err := d.db.Query(`
		SELECT profile_id, profile_name, user_data_dir, core_id,
		       fingerprint_args, COALESCE(fingerprint_intent_json, '{}'), COALESCE(fingerprint_root_seed, ''),
		       COALESCE(fingerprint_legacy_snapshot, '[]'), COALESCE(fingerprint_runtime_json, '{}'), proxy_id, proxy_config,
		       COALESCE(proxy_route_id, ''),
		       COALESCE(proxy_bind_source_id, ''), COALESCE(proxy_bind_source_url, ''),
		       COALESCE(proxy_bind_name, ''), COALESCE(proxy_bind_updated_at, ''),
		       COALESCE(auto_proxy_switch_enabled, 0), COALESCE(auto_proxy_switch_group_name, ''),
		       COALESCE(auto_proxy_switch_mode, 'interval'), COALESCE(auto_proxy_switch_interval_m, 0),
		       COALESCE(auto_proxy_switch_rotate_by_group, 0), COALESCE(auto_proxy_switch_fixed, 0), COALESCE(auto_proxy_switch_last_proxy_id, ''),
		       COALESCE(auto_proxy_switch_used_proxy_ids, '[]'),
		       launch_args,
		       tags, keywords, group_id, COALESCE(is_locked, 0), created_at, updated_at
		FROM browser_profiles ORDER BY created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("查询实例列表失败: %w", err)
	}
	defer rows.Close()

	var list []*Profile
	for rows.Next() {
		p, err := scanProfile(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// GetById 根据 profileId 查询单个实例
func (d *SQLiteProfileDAO) GetById(profileId string) (*Profile, error) {
	row := d.db.QueryRow(`
		SELECT profile_id, profile_name, user_data_dir, core_id,
		       fingerprint_args, COALESCE(fingerprint_intent_json, '{}'), COALESCE(fingerprint_root_seed, ''),
		       COALESCE(fingerprint_legacy_snapshot, '[]'), COALESCE(fingerprint_runtime_json, '{}'), proxy_id, proxy_config,
		       COALESCE(proxy_route_id, ''),
		       COALESCE(proxy_bind_source_id, ''), COALESCE(proxy_bind_source_url, ''),
		       COALESCE(proxy_bind_name, ''), COALESCE(proxy_bind_updated_at, ''),
		       COALESCE(auto_proxy_switch_enabled, 0), COALESCE(auto_proxy_switch_group_name, ''),
		       COALESCE(auto_proxy_switch_mode, 'interval'), COALESCE(auto_proxy_switch_interval_m, 0),
		       COALESCE(auto_proxy_switch_rotate_by_group, 0), COALESCE(auto_proxy_switch_fixed, 0), COALESCE(auto_proxy_switch_last_proxy_id, ''),
		       COALESCE(auto_proxy_switch_used_proxy_ids, '[]'),
		       launch_args,
		       tags, keywords, group_id, COALESCE(is_locked, 0), created_at, updated_at
		FROM browser_profiles WHERE profile_id = ?`, profileId)
	p, err := scanProfile(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("实例不存在: %s", profileId)
	}
	return p, err
}

// Upsert 新增或更新实例配置
func (d *SQLiteProfileDAO) Upsert(profile *Profile) error {
	fingerprintArgs, _ := json.Marshal(profile.FingerprintArgs)
	fingerprintIntent, _ := json.Marshal(profile.FingerprintIntent.FingerprintIntent)
	fingerprintLegacySnapshot, _ := json.Marshal(profile.FingerprintLegacySnapshot)
	fingerprintRuntime, _ := json.Marshal(profile.FingerprintRuntime)
	launchArgs, _ := json.Marshal(profile.LaunchArgs)
	tags, _ := json.Marshal(profile.Tags)
	keywords, _ := json.Marshal(profile.Keywords)
	autoSwitchUsedProxyIDs, _ := json.Marshal(profile.AutoProxySwitchUsedProxyIds)
	autoSwitchEnabled := 0
	if profile.AutoProxySwitchEnabled {
		autoSwitchEnabled = 1
	}
	autoSwitchRotateByGroup := 0
	if profile.AutoProxySwitchRotateByGroup && strings.TrimSpace(profile.AutoProxySwitchGroupName) == "" {
		autoSwitchRotateByGroup = 1
	}
	autoSwitchFixed := 0
	if profile.AutoProxySwitchFixed && normalizeAutoProxySwitchMode(profile.AutoProxySwitchMode) == "manual" {
		autoSwitchFixed = 1
	}
	isLocked := 0
	if profile.IsLocked {
		isLocked = 1
	}

	now := time.Now().Format(time.RFC3339)
	if profile.CreatedAt == "" {
		profile.CreatedAt = now
	}
	if profile.UpdatedAt == "" {
		profile.UpdatedAt = now
	}

	_, err := d.db.Exec(`
		INSERT INTO browser_profiles
		  (profile_id, profile_name, user_data_dir, core_id, fingerprint_args, fingerprint_intent_json,
		   fingerprint_root_seed, fingerprint_legacy_snapshot, fingerprint_runtime_json,
		   proxy_id, proxy_config, proxy_route_id, proxy_bind_source_id, proxy_bind_source_url, proxy_bind_name, proxy_bind_updated_at,
		   auto_proxy_switch_enabled, auto_proxy_switch_group_name, auto_proxy_switch_mode,
		   auto_proxy_switch_interval_m, auto_proxy_switch_rotate_by_group, auto_proxy_switch_fixed, auto_proxy_switch_last_proxy_id,
		   auto_proxy_switch_used_proxy_ids,
		   launch_args, tags, keywords, group_id, is_locked, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(profile_id) DO UPDATE SET
		  profile_name     = excluded.profile_name,
		  user_data_dir    = excluded.user_data_dir,
		  core_id          = excluded.core_id,
		  fingerprint_args = excluded.fingerprint_args,
		  fingerprint_intent_json = excluded.fingerprint_intent_json,
		  fingerprint_root_seed = excluded.fingerprint_root_seed,
		  fingerprint_legacy_snapshot = excluded.fingerprint_legacy_snapshot,
		  fingerprint_runtime_json = excluded.fingerprint_runtime_json,
		  proxy_id         = excluded.proxy_id,
		  proxy_config     = excluded.proxy_config,
		  proxy_route_id   = excluded.proxy_route_id,
		  proxy_bind_source_id = excluded.proxy_bind_source_id,
		  proxy_bind_source_url = excluded.proxy_bind_source_url,
		  proxy_bind_name = excluded.proxy_bind_name,
		  proxy_bind_updated_at = excluded.proxy_bind_updated_at,
		  auto_proxy_switch_enabled = excluded.auto_proxy_switch_enabled,
		  auto_proxy_switch_group_name = excluded.auto_proxy_switch_group_name,
		  auto_proxy_switch_mode = excluded.auto_proxy_switch_mode,
		  auto_proxy_switch_interval_m = excluded.auto_proxy_switch_interval_m,
		  auto_proxy_switch_rotate_by_group = excluded.auto_proxy_switch_rotate_by_group,
		  auto_proxy_switch_fixed = excluded.auto_proxy_switch_fixed,
		  auto_proxy_switch_last_proxy_id = excluded.auto_proxy_switch_last_proxy_id,
		  auto_proxy_switch_used_proxy_ids = excluded.auto_proxy_switch_used_proxy_ids,
		  launch_args      = excluded.launch_args,
		  tags             = excluded.tags,
		  keywords         = excluded.keywords,
		  group_id         = excluded.group_id,
		  is_locked        = excluded.is_locked,
		  updated_at       = excluded.updated_at`,
		profile.ProfileId, profile.ProfileName, profile.UserDataDir, profile.CoreId,
		string(fingerprintArgs), string(fingerprintIntent), profile.FingerprintRootSeed, string(fingerprintLegacySnapshot), string(fingerprintRuntime),
		profile.ProxyId, profile.ProxyConfig, profile.ProxyRouteID,
		profile.ProxyBindSourceID, profile.ProxyBindSourceURL, profile.ProxyBindName, profile.ProxyBindUpdatedAt,
		autoSwitchEnabled, profile.AutoProxySwitchGroupName, normalizeAutoProxySwitchMode(profile.AutoProxySwitchMode),
		profile.AutoProxySwitchIntervalM, autoSwitchRotateByGroup, autoSwitchFixed, profile.AutoProxySwitchLastProxyId, string(autoSwitchUsedProxyIDs),
		string(launchArgs), string(tags), string(keywords), profile.GroupId, isLocked,
		profile.CreatedAt, profile.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("保存实例配置失败: %w", err)
	}
	return nil
}

// Delete 删除实例配置
func (d *SQLiteProfileDAO) Delete(profileId string) error {
	_, err := d.db.Exec(`DELETE FROM browser_profiles WHERE profile_id = ?`, profileId)
	if err != nil {
		return fmt.Errorf("删除实例配置失败: %w", err)
	}
	return nil
}

// ListByGroup 按分组筛选实例
// groupId 为空字符串时返回未分组的实例
// includeChildren=true 时同时包含 childGroupIds 中的子分组实例
func (d *SQLiteProfileDAO) ListByGroup(groupId string, includeChildren bool, childGroupIds []string) ([]*Profile, error) {
	var rows *sql.Rows
	var err error

	if includeChildren && len(childGroupIds) > 0 {
		// 构建 IN 子句，包含当前分组和所有子分组
		allIds := append([]string{groupId}, childGroupIds...)
		inClause := ""
		args := make([]interface{}, len(allIds))
		for i, id := range allIds {
			if i > 0 {
				inClause += ","
			}
			inClause += "?"
			args[i] = id
		}
		rows, err = d.db.Query(fmt.Sprintf(`
			SELECT profile_id, profile_name, user_data_dir, core_id,
			       fingerprint_args, COALESCE(fingerprint_intent_json, '{}'), COALESCE(fingerprint_root_seed, ''),
			       COALESCE(fingerprint_legacy_snapshot, '[]'), COALESCE(fingerprint_runtime_json, '{}'), proxy_id, proxy_config,
			       COALESCE(proxy_route_id, ''),
			       COALESCE(proxy_bind_source_id, ''), COALESCE(proxy_bind_source_url, ''),
			       COALESCE(proxy_bind_name, ''), COALESCE(proxy_bind_updated_at, ''),
			       COALESCE(auto_proxy_switch_enabled, 0), COALESCE(auto_proxy_switch_group_name, ''),
			       COALESCE(auto_proxy_switch_mode, 'interval'), COALESCE(auto_proxy_switch_interval_m, 0),
			       COALESCE(auto_proxy_switch_rotate_by_group, 0), COALESCE(auto_proxy_switch_fixed, 0), COALESCE(auto_proxy_switch_last_proxy_id, ''),
			       COALESCE(auto_proxy_switch_used_proxy_ids, '[]'),
			       launch_args,
			       tags, keywords, group_id, COALESCE(is_locked, 0), created_at, updated_at
			FROM browser_profiles WHERE group_id IN (%s) ORDER BY created_at ASC`, inClause), args...)
	} else {
		// 仅查询指定分组
		rows, err = d.db.Query(`
			SELECT profile_id, profile_name, user_data_dir, core_id,
			       fingerprint_args, COALESCE(fingerprint_intent_json, '{}'), COALESCE(fingerprint_root_seed, ''),
			       COALESCE(fingerprint_legacy_snapshot, '[]'), COALESCE(fingerprint_runtime_json, '{}'), proxy_id, proxy_config,
			       COALESCE(proxy_route_id, ''),
			       COALESCE(proxy_bind_source_id, ''), COALESCE(proxy_bind_source_url, ''),
			       COALESCE(proxy_bind_name, ''), COALESCE(proxy_bind_updated_at, ''),
			       COALESCE(auto_proxy_switch_enabled, 0), COALESCE(auto_proxy_switch_group_name, ''),
			       COALESCE(auto_proxy_switch_mode, 'interval'), COALESCE(auto_proxy_switch_interval_m, 0),
			       COALESCE(auto_proxy_switch_rotate_by_group, 0), COALESCE(auto_proxy_switch_fixed, 0), COALESCE(auto_proxy_switch_last_proxy_id, ''),
			       COALESCE(auto_proxy_switch_used_proxy_ids, '[]'),
			       launch_args,
			       tags, keywords, group_id, COALESCE(is_locked, 0), created_at, updated_at
			FROM browser_profiles WHERE group_id = ? ORDER BY created_at ASC`, groupId)
	}

	if err != nil {
		return nil, fmt.Errorf("按分组查询实例失败: %w", err)
	}
	defer rows.Close()

	var list []*Profile
	for rows.Next() {
		p, err := scanProfile(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// MoveToGroup 批量移动实例到分组
func (d *SQLiteProfileDAO) MoveToGroup(profileIds []string, groupId string) error {
	if len(profileIds) == 0 {
		return nil
	}
	inClause := ""
	args := make([]interface{}, len(profileIds)+2)
	args[0] = groupId
	args[1] = time.Now().Format(time.RFC3339)
	for i, id := range profileIds {
		if i > 0 {
			inClause += ","
		}
		inClause += "?"
		args[i+2] = id
	}
	_, err := d.db.Exec(fmt.Sprintf(`UPDATE browser_profiles SET group_id = ?, updated_at = ? WHERE profile_id IN (%s)`, inClause), args...)
	if err != nil {
		return fmt.Errorf("批量移动实例失败: %w", err)
	}
	return nil
}

// scanner 统一扫描接口，兼容 *sql.Row 和 *sql.Rows
type scanner interface {
	Scan(dest ...any) error
}

func scanProfile(s scanner) (*Profile, error) {
	var (
		fingerprintArgsJSON, fingerprintIntentJSON, fingerprintLegacySnapshotJSON, fingerprintRuntimeJSON string
		launchArgsJSON, tagsJSON, keywordsJSON, autoSwitchUsedProxyIDsJSON                                string
		p                                                                                                 Profile
		autoSwitchEnabled, autoSwitchRotateByGroup, autoSwitchFixed, isLocked                             int
	)
	err := s.Scan(
		&p.ProfileId, &p.ProfileName, &p.UserDataDir, &p.CoreId,
		&fingerprintArgsJSON, &fingerprintIntentJSON, &p.FingerprintRootSeed, &fingerprintLegacySnapshotJSON, &fingerprintRuntimeJSON,
		&p.ProxyId, &p.ProxyConfig, &p.ProxyRouteID,
		&p.ProxyBindSourceID, &p.ProxyBindSourceURL, &p.ProxyBindName, &p.ProxyBindUpdatedAt,
		&autoSwitchEnabled, &p.AutoProxySwitchGroupName, &p.AutoProxySwitchMode,
		&p.AutoProxySwitchIntervalM, &autoSwitchRotateByGroup, &autoSwitchFixed, &p.AutoProxySwitchLastProxyId, &autoSwitchUsedProxyIDsJSON,
		&launchArgsJSON, &tagsJSON, &keywordsJSON, &p.GroupId,
		&isLocked, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(fingerprintArgsJSON), &p.FingerprintArgs)
	var fingerprintIntent FingerprintIntent
	_ = json.Unmarshal([]byte(fingerprintIntentJSON), &fingerprintIntent)
	p.FingerprintIntent = fingerprintIntent.Projection(p.FingerprintRootSeed)
	_ = json.Unmarshal([]byte(fingerprintLegacySnapshotJSON), &p.FingerprintLegacySnapshot)
	_ = json.Unmarshal([]byte(fingerprintRuntimeJSON), &p.FingerprintRuntime)
	_ = json.Unmarshal([]byte(launchArgsJSON), &p.LaunchArgs)
	_ = json.Unmarshal([]byte(tagsJSON), &p.Tags)
	_ = json.Unmarshal([]byte(keywordsJSON), &p.Keywords)
	_ = json.Unmarshal([]byte(autoSwitchUsedProxyIDsJSON), &p.AutoProxySwitchUsedProxyIds)
	p.AutoProxySwitchEnabled = autoSwitchEnabled == 1
	p.AutoProxySwitchRotateByGroup = autoSwitchRotateByGroup == 1 && strings.TrimSpace(p.AutoProxySwitchGroupName) == ""
	p.AutoProxySwitchMode = normalizeAutoProxySwitchMode(p.AutoProxySwitchMode)
	p.AutoProxySwitchFixed = autoSwitchFixed == 1 && p.AutoProxySwitchMode == "manual"
	p.IsLocked = isLocked == 1
	if p.FingerprintArgs == nil {
		p.FingerprintArgs = []string{}
	}
	if p.LaunchArgs == nil {
		p.LaunchArgs = []string{}
	}
	if p.Tags == nil {
		p.Tags = []string{}
	}
	if p.Keywords == nil {
		p.Keywords = []string{}
	}
	if p.AutoProxySwitchUsedProxyIds == nil {
		p.AutoProxySwitchUsedProxyIds = []string{}
	}
	return &p, nil
}

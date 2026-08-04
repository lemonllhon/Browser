package browser

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ProxyRouteDAO persists reusable domain-based proxy routing profiles.
type ProxyRouteDAO interface {
	List() ([]ProxyRoute, error)
	GetByID(routeID string) (ProxyRoute, error)
	Upsert(route ProxyRoute) error
	Delete(routeID string) error
}

type SQLiteProxyRouteDAO struct {
	db *sql.DB
}

func NewSQLiteProxyRouteDAO(db *sql.DB) *SQLiteProxyRouteDAO {
	return &SQLiteProxyRouteDAO{db: db}
}

func (d *SQLiteProxyRouteDAO) List() ([]ProxyRoute, error) {
	rows, err := d.db.Query(`
		SELECT route_id, route_name, COALESCE(enabled, 1),
		       COALESCE(mode, 'split'), COALESCE(chain_json, '{}'),
		       COALESCE(default_target_type, 'direct'), COALESCE(default_proxy_id, ''),
		       COALESCE(default_country, ''), COALESCE(default_fallback_country, ''), COALESCE(rules_json, '[]'),
		       created_at, updated_at
		FROM browser_proxy_routes ORDER BY updated_at DESC, created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("查询代理路由失败: %w", err)
	}
	defer rows.Close()
	var routes []ProxyRoute
	for rows.Next() {
		var route ProxyRoute
		var enabled int
		var rulesJSON string
		var chainJSON string
		if err := rows.Scan(
			&route.RouteId, &route.RouteName, &enabled,
			&route.Mode, &chainJSON,
			&route.DefaultTargetType, &route.DefaultProxyId, &route.DefaultCountry, &route.DefaultFallbackCountry,
			&rulesJSON, &route.CreatedAt, &route.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("读取代理路由失败: %w", err)
		}
		route.Enabled = enabled == 1
		route.Chain = decodeProxyRouteChain(chainJSON)
		route.Rules = decodeProxyRouteRules(rulesJSON)
		routes = append(routes, route)
	}
	return routes, rows.Err()
}

func (d *SQLiteProxyRouteDAO) GetByID(routeID string) (ProxyRoute, error) {
	var route ProxyRoute
	var enabled int
	var rulesJSON string
	var chainJSON string
	err := d.db.QueryRow(`
	SELECT route_id, route_name, COALESCE(enabled, 1),
		       COALESCE(mode, 'split'), COALESCE(chain_json, '{}'),
		       COALESCE(default_target_type, 'direct'), COALESCE(default_proxy_id, ''),
		       COALESCE(default_country, ''), COALESCE(default_fallback_country, ''), COALESCE(rules_json, '[]'),
		       created_at, updated_at
		FROM browser_proxy_routes WHERE route_id = ?`, strings.TrimSpace(routeID)).Scan(
		&route.RouteId, &route.RouteName, &enabled,
		&route.Mode, &chainJSON,
		&route.DefaultTargetType, &route.DefaultProxyId, &route.DefaultCountry, &route.DefaultFallbackCountry,
		&rulesJSON, &route.CreatedAt, &route.UpdatedAt,
	)
	if err != nil {
		return ProxyRoute{}, fmt.Errorf("查询代理路由失败: %w", err)
	}
	route.Enabled = enabled == 1
	route.Chain = decodeProxyRouteChain(chainJSON)
	route.Rules = decodeProxyRouteRules(rulesJSON)
	return route, nil
}

func (d *SQLiteProxyRouteDAO) Upsert(route ProxyRoute) error {
	now := time.Now().Format(time.RFC3339)
	if strings.TrimSpace(route.CreatedAt) == "" {
		route.CreatedAt = now
	}
	if strings.TrimSpace(route.UpdatedAt) == "" {
		route.UpdatedAt = now
	}
	rulesJSON, err := json.Marshal(route.Rules)
	if err != nil {
		return fmt.Errorf("编码代理路由规则失败: %w", err)
	}
	chainJSON, err := json.Marshal(route.Chain)
	if err != nil {
		return fmt.Errorf("编码前置链式代理配置失败: %w", err)
	}
	enabled := 0
	if route.Enabled {
		enabled = 1
	}
	_, err = d.db.Exec(`
		INSERT INTO browser_proxy_routes
		  (route_id, route_name, enabled, mode, chain_json, default_target_type, default_proxy_id,
		   default_country, default_fallback_country, rules_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(route_id) DO UPDATE SET
		  route_name = excluded.route_name,
		  enabled = excluded.enabled,
		  mode = excluded.mode,
		  chain_json = excluded.chain_json,
		  default_target_type = excluded.default_target_type,
		  default_proxy_id = excluded.default_proxy_id,
		  default_country = excluded.default_country,
		  default_fallback_country = excluded.default_fallback_country,
		  rules_json = excluded.rules_json,
		  updated_at = excluded.updated_at`,
		strings.TrimSpace(route.RouteId), strings.TrimSpace(route.RouteName), enabled,
		normalizeProxyRouteMode(route.Mode), string(chainJSON),
		normalizeProxyRouteTargetType(route.DefaultTargetType), strings.TrimSpace(route.DefaultProxyId),
		normalizeProxyRouteCountry(route.DefaultCountry), normalizeProxyRouteCountry(route.DefaultFallbackCountry), string(rulesJSON),
		route.CreatedAt, route.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("保存代理路由失败: %w", err)
	}
	return nil
}

func (d *SQLiteProxyRouteDAO) Delete(routeID string) error {
	if _, err := d.db.Exec(`DELETE FROM browser_proxy_routes WHERE route_id = ?`, strings.TrimSpace(routeID)); err != nil {
		return fmt.Errorf("删除代理路由失败: %w", err)
	}
	return nil
}

func decodeProxyRouteRules(raw string) []ProxyRouteRule {
	var rules []ProxyRouteRule
	if err := json.Unmarshal([]byte(raw), &rules); err != nil || rules == nil {
		return []ProxyRouteRule{}
	}
	return rules
}

func decodeProxyRouteChain(raw string) ProxyRouteChain {
	var chain ProxyRouteChain
	if err := json.Unmarshal([]byte(raw), &chain); err != nil {
		return ProxyRouteChain{}
	}
	return chain
}

func normalizeProxyRouteMode(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "chain", "hybrid":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "split"
	}
}

func normalizeProxyRouteTargetType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "proxy_id", "country", "direct":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "direct"
	}
}

func normalizeProxyRouteCountry(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

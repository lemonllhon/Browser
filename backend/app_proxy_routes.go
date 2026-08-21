package backend

import (
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	proxyRouteTargetProxyID = "proxy_id"
	proxyRouteTargetCountry = "country"
	proxyRouteTargetDirect  = "direct"
	proxyRouteModeSplit     = "split"
	proxyRouteModeChain     = "chain"
	proxyRouteModeHybrid    = "hybrid"
)

func normalizeProxyRouteMode(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case proxyRouteModeChain, proxyRouteModeHybrid:
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return proxyRouteModeSplit
	}
}

func normalizeProxyRouteTargetType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case proxyRouteTargetProxyID, proxyRouteTargetCountry, proxyRouteTargetDirect:
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return proxyRouteTargetDirect
	}
}

func normalizeProxyRouteCountry(value string) string {
	value = strings.TrimSpace(value)
	if code := normalizeCountryCode(value); code != "" {
		return code
	}
	return strings.ToUpper(value)
}

func normalizeProxyRouteCountryValues(value string) []string {
	values := make([]string, 0, 2)
	seen := make(map[string]struct{})
	for _, item := range strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	}) {
		country := normalizeProxyRouteCountry(item)
		if country == "" {
			continue
		}
		key := strings.ToUpper(country)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		values = append(values, country)
	}
	return values
}

func joinProxyRouteCountryValues(values []string) string {
	return strings.Join(values, ", ")
}

func splitProxyRoutePatterns(value string) []string {
	patterns := make([]string, 0, 2)
	seen := make(map[string]struct{})
	for _, item := range strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	}) {
		pattern := strings.ToLower(strings.TrimSpace(item))
		if pattern == "" {
			continue
		}
		if _, ok := seen[pattern]; ok {
			continue
		}
		seen[pattern] = struct{}{}
		patterns = append(patterns, pattern)
	}
	return patterns
}

func normalizeProxyRoutePattern(value string) (string, error) {
	pattern := strings.ToLower(strings.TrimSpace(value))
	if pattern == "" {
		return "", fmt.Errorf("域名模式不能为空")
	}
	if strings.ContainsAny(pattern, " \t\r\n") {
		return "", fmt.Errorf("域名模式不能包含空格，请使用逗号分隔多个域名")
	}
	if strings.Contains(pattern, "://") {
		parsed, err := url.Parse(pattern)
		if err != nil || parsed.Hostname() == "" {
			return "", fmt.Errorf("地址模式格式无效")
		}
	}
	return pattern, nil
}

func normalizeProxyRouteProxyIDs(values []string) []string {
	ids := make([]string, 0, len(values))
	seen := make(map[string]struct{})
	for _, value := range values {
		id := strings.TrimSpace(value)
		if id == "" {
			continue
		}
		key := strings.ToLower(id)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

func normalizeProxyRouteRule(rule config.BrowserProxyRouteRule, index int) (config.BrowserProxyRouteRule, error) {
	patterns := splitProxyRoutePatterns(rule.Pattern)
	if len(patterns) == 0 {
		return config.BrowserProxyRouteRule{}, fmt.Errorf("第 %d 条规则的域名模式不能为空", index+1)
	}
	normalizedPatterns := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		normalized, err := normalizeProxyRoutePattern(pattern)
		if err != nil {
			return config.BrowserProxyRouteRule{}, fmt.Errorf("第 %d 条规则的域名模式无效：%w", index+1, err)
		}
		normalizedPatterns = append(normalizedPatterns, normalized)
	}
	rule.Pattern = strings.Join(normalizedPatterns, ", ")
	rule.TargetType = normalizeProxyRouteTargetType(rule.TargetType)
	rule.ProxyId = strings.TrimSpace(rule.ProxyId)
	rule.ProxyIds = normalizeProxyRouteProxyIDs(rule.ProxyIds)
	if len(rule.ProxyIds) == 0 && rule.ProxyId != "" {
		rule.ProxyIds = []string{rule.ProxyId}
	}
	if len(rule.ProxyIds) > 0 {
		rule.ProxyId = rule.ProxyIds[0]
	}
	rule.Country = joinProxyRouteCountryValues(normalizeProxyRouteCountryValues(rule.Country))
	rule.FallbackCountry = joinProxyRouteCountryValues(normalizeProxyRouteCountryValues(rule.FallbackCountry))
	if strings.TrimSpace(rule.RuleId) == "" {
		rule.RuleId = generateUUID()
	}
	switch rule.TargetType {
	case proxyRouteTargetProxyID:
		if rule.ProxyId == "" {
			return config.BrowserProxyRouteRule{}, fmt.Errorf("第 %d 条规则必须选择代理节点", index+1)
		}
	case proxyRouteTargetCountry:
		rule.ProxyId = ""
		rule.ProxyIds = nil
		if rule.Country == "" {
			return config.BrowserProxyRouteRule{}, fmt.Errorf("第 %d 条规则必须选择国家/地区", index+1)
		}
	case proxyRouteTargetDirect:
		rule.ProxyId = ""
		rule.ProxyIds = nil
		rule.Country = ""
		rule.FallbackCountry = ""
	}
	return rule, nil
}

func normalizeProxyRoute(route config.BrowserProxyRoute) (config.BrowserProxyRoute, error) {
	route.RouteId = strings.TrimSpace(route.RouteId)
	if route.RouteId == "" {
		route.RouteId = generateUUID()
	}
	route.RouteName = strings.TrimSpace(route.RouteName)
	if route.RouteName == "" {
		return config.BrowserProxyRoute{}, fmt.Errorf("代理路由名称不能为空")
	}
	route.Mode = normalizeProxyRouteMode(route.Mode)
	if route.Mode == proxyRouteModeChain || route.Mode == proxyRouteModeHybrid {
		route.Chain.FrontTargetType = normalizeProxyRouteTargetType(route.Chain.FrontTargetType)
		route.Chain.FrontProxyIds = normalizeProxyRouteProxyIDs(route.Chain.FrontProxyIds)
		route.Chain.FrontCountry = joinProxyRouteCountryValues(normalizeProxyRouteCountryValues(route.Chain.FrontCountry))
		route.Chain.FinalProxyId = strings.TrimSpace(route.Chain.FinalProxyId)
		if route.Mode == proxyRouteModeChain && route.Chain.FinalProxyId == "" {
			return config.BrowserProxyRoute{}, fmt.Errorf("前置链式代理必须选择最终出口节点")
		}
		switch route.Chain.FrontTargetType {
		case proxyRouteTargetProxyID:
			if len(route.Chain.FrontProxyIds) == 0 {
				return config.BrowserProxyRoute{}, fmt.Errorf("前置链式代理必须选择至少一个前置节点")
			}
			for _, proxyID := range route.Chain.FrontProxyIds {
				if route.Mode == proxyRouteModeChain && strings.EqualFold(proxyID, route.Chain.FinalProxyId) {
					return config.BrowserProxyRoute{}, fmt.Errorf("前置节点不能与最终出口节点相同")
				}
			}
			route.Chain.FrontCountry = ""
		case proxyRouteTargetCountry:
			if route.Chain.FrontCountry == "" {
				return config.BrowserProxyRoute{}, fmt.Errorf("前置链式代理必须选择前置国家/地区")
			}
			route.Chain.FrontProxyIds = nil
		default:
			return config.BrowserProxyRoute{}, fmt.Errorf("前置代理选择方式无效")
		}
		if route.Mode == proxyRouteModeHybrid {
			route.Chain.FinalProxyId = ""
		}
	}
	if route.Mode == proxyRouteModeChain {
		// 链式模式不参与按网站匹配。保留固定最终出口，禁止分流默认值
		// 在异常情况下静默接管连接。
		route.DefaultTargetType = proxyRouteTargetDirect
		route.DefaultProxyId = ""
		route.DefaultCountry = ""
		route.DefaultFallbackCountry = ""
		route.Rules = []config.BrowserProxyRouteRule{}
		now := time.Now().Format(time.RFC3339)
		if strings.TrimSpace(route.CreatedAt) == "" {
			route.CreatedAt = now
		}
		route.UpdatedAt = now
		return route, nil
	}
	if route.Mode == proxyRouteModeSplit {
		route.Chain = config.BrowserProxyRouteChain{}
	}
	route.DefaultTargetType = normalizeProxyRouteTargetType(route.DefaultTargetType)
	route.DefaultProxyId = strings.TrimSpace(route.DefaultProxyId)
	route.DefaultCountry = joinProxyRouteCountryValues(normalizeProxyRouteCountryValues(route.DefaultCountry))
	route.DefaultFallbackCountry = joinProxyRouteCountryValues(normalizeProxyRouteCountryValues(route.DefaultFallbackCountry))
	if route.DefaultTargetType == proxyRouteTargetProxyID && route.DefaultProxyId == "" {
		return config.BrowserProxyRoute{}, fmt.Errorf("默认路由必须选择代理节点")
	}
	if route.DefaultTargetType == proxyRouteTargetCountry && route.DefaultCountry == "" {
		return config.BrowserProxyRoute{}, fmt.Errorf("默认路由必须选择国家/地区")
	}
	if route.DefaultTargetType != proxyRouteTargetProxyID {
		route.DefaultProxyId = ""
	}
	if route.DefaultTargetType != proxyRouteTargetCountry {
		route.DefaultCountry = ""
	}
	if route.DefaultTargetType != proxyRouteTargetProxyID {
		route.DefaultFallbackCountry = ""
	}
	normalizedRules := make([]config.BrowserProxyRouteRule, 0, len(route.Rules))
	for index, rule := range route.Rules {
		normalized, err := normalizeProxyRouteRule(rule, index)
		if err != nil {
			return config.BrowserProxyRoute{}, err
		}
		normalizedRules = append(normalizedRules, normalized)
	}
	route.Rules = normalizedRules
	now := time.Now().Format(time.RFC3339)
	if strings.TrimSpace(route.CreatedAt) == "" {
		route.CreatedAt = now
	}
	route.UpdatedAt = now
	return route, nil
}

func (a *App) BrowserProxyRouteList() []BrowserProxyRoute {
	if a == nil {
		return nil
	}
	if a.proxyRouteDAO != nil {
		if list, err := a.proxyRouteDAO.List(); err == nil {
			if a.config != nil {
				a.config.Browser.ProxyRoutes = append([]BrowserProxyRoute{}, list...)
			}
			return list
		}
	}
	if a.config == nil {
		return nil
	}
	return append([]BrowserProxyRoute{}, a.config.Browser.ProxyRoutes...)
}

func (a *App) BrowserProxyRouteGet(routeID string) (BrowserProxyRoute, bool) {
	routeID = strings.TrimSpace(routeID)
	if routeID == "" {
		return BrowserProxyRoute{}, false
	}
	for _, route := range a.BrowserProxyRouteList() {
		if strings.EqualFold(strings.TrimSpace(route.RouteId), routeID) {
			return route, true
		}
	}
	return BrowserProxyRoute{}, false
}

func (a *App) SaveBrowserProxyRoutes(routes []BrowserProxyRoute) error {
	if a == nil || a.config == nil {
		return fmt.Errorf("应用尚未初始化")
	}
	log := logger.New("ProxyRoute")
	normalized := make([]BrowserProxyRoute, 0, len(routes))
	seenIDs := make(map[string]struct{}, len(routes))
	for _, route := range routes {
		item, err := normalizeProxyRoute(route)
		if err != nil {
			return err
		}
		key := strings.ToLower(strings.TrimSpace(item.RouteId))
		if _, exists := seenIDs[key]; exists {
			return fmt.Errorf("代理路由 ID 重复: %s", item.RouteId)
		}
		seenIDs[key] = struct{}{}
		normalized = append(normalized, item)
	}

	if a.proxyRouteDAO != nil {
		existing, err := a.proxyRouteDAO.List()
		if err != nil {
			return err
		}
		for _, old := range existing {
			if _, ok := seenIDs[strings.ToLower(strings.TrimSpace(old.RouteId))]; ok {
				continue
			}
			if err := a.proxyRouteDAO.Delete(old.RouteId); err != nil {
				return err
			}
		}
		for _, route := range normalized {
			if err := a.proxyRouteDAO.Upsert(route); err != nil {
				return err
			}
		}
	} else {
		a.config.Browser.ProxyRoutes = append([]BrowserProxyRoute{}, normalized...)
		if err := a.config.Save(a.resolveAppPath("config.yaml")); err != nil {
			return err
		}
	}
	a.config.Browser.ProxyRoutes = append([]BrowserProxyRoute{}, normalized...)
	a.reconcileProfileProxyRoutes(seenIDs)
	a.reconcileProxyRouteBridges(normalized)
	log.Info("代理路由配置已保存", logger.F("count", len(normalized)))
	a.emitEvent("browser:proxy-routes:updated")
	a.emitProfileDataUpdated()
	return nil
}

func (a *App) DeleteBrowserProxyRoute(routeID string) error {
	routeID = strings.TrimSpace(routeID)
	if routeID == "" {
		return fmt.Errorf("代理路由 ID 不能为空")
	}
	routes := a.BrowserProxyRouteList()
	found := false
	filtered := make([]BrowserProxyRoute, 0, len(routes))
	for _, route := range routes {
		if strings.EqualFold(strings.TrimSpace(route.RouteId), routeID) {
			found = true
			continue
		}
		filtered = append(filtered, route)
	}
	if !found {
		return fmt.Errorf("代理路由不存在")
	}
	return a.SaveBrowserProxyRoutes(filtered)
}

func (a *App) validateProxyRouteID(routeID string) error {
	routeID = strings.TrimSpace(routeID)
	if routeID == "" {
		return nil
	}
	route, ok := a.BrowserProxyRouteGet(routeID)
	if !ok {
		return fmt.Errorf("代理路由不存在: %s", routeID)
	}
	if !route.Enabled {
		return fmt.Errorf("代理路由已禁用: %s", route.RouteName)
	}
	return nil
}

func (a *App) reconcileProfileProxyRoutes(available map[string]struct{}) {
	if a == nil || a.browserMgr == nil {
		return
	}
	a.browserMgr.Mutex.Lock()
	changed := make([]*BrowserProfile, 0)
	for _, profile := range a.browserMgr.Profiles {
		if profile == nil || strings.TrimSpace(profile.ProxyRouteID) == "" {
			continue
		}
		if _, ok := available[strings.ToLower(strings.TrimSpace(profile.ProxyRouteID))]; ok {
			continue
		}
		profile.ProxyRouteID = ""
		profile.UpdatedAt = time.Now().Format(time.RFC3339)
		changed = append(changed, profile)
	}
	a.browserMgr.Mutex.Unlock()
	for _, profile := range changed {
		if a.browserMgr.ProfileDAO != nil {
			_ = a.browserMgr.ProfileDAO.Upsert(profile)
		} else {
			_ = a.browserMgr.SaveProfiles()
		}
	}
}

func (a *App) reconcileProxyRouteBridges(routes []BrowserProxyRoute) {
	if a == nil {
		return
	}
	active := make(map[string]struct{}, len(routes))
	for _, route := range routes {
		if route.Enabled {
			active[strings.ToLower(strings.TrimSpace(route.RouteId))] = struct{}{}
		}
	}
	a.bridgeMu.Lock()
	stale := make([]*proxyRoutingBridge, 0)
	for profileID, bridge := range a.proxyRouteBridgeRefs {
		if bridge == nil {
			delete(a.proxyRouteBridgeRefs, profileID)
			continue
		}
		if _, ok := active[strings.ToLower(strings.TrimSpace(bridge.routeID))]; ok {
			continue
		}
		delete(a.proxyRouteBridgeRefs, profileID)
		stale = append(stale, bridge)
	}
	a.bridgeMu.Unlock()
	for _, bridge := range stale {
		bridge.stop()
	}
}

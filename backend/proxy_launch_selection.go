package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
)

const proxyIPHealthFreshFor = 30 * time.Minute

// Startup is bounded independently from the background maintenance cycle.
const proxyLaunchProbeTimeout = 5 * time.Second

func (a *App) prepareProfileProxyForLaunch(profile *BrowserProfile, proxies []BrowserProxy) error {
	return a.prepareProfileProxyForLaunchWithTimeout(profile, proxies, proxyLaunchProbeTimeout)
}

func (a *App) prepareProfileProxyForLaunchWithTimeout(profile *BrowserProfile, proxies []BrowserProxy, timeout time.Duration) (err error) {
	profileID := ""
	if profile != nil {
		profileID = profile.ProfileId
	}
	launchLog := logger.New("ProxyLaunch")
	started := time.Now()
	defer func() {
		errorText := ""
		if err != nil {
			errorText = err.Error()
		}
		launchLog.Info("实例启动健康检查完成",
			logger.F("profile_id", profileID), logger.F("mode", "fixed_pool"),
			logger.F("duration_ms", time.Since(started).Milliseconds()),
			logger.F("ok", err == nil), logger.F("error", errorText))
	}()
	// A manually selected proxy is a fixed binding. Startup must not silently
	// replace it with another node; rotation/fallback belongs to auto-switch.
	if a == nil || profile == nil || profile.AutoProxySwitchEnabled || strings.TrimSpace(profile.ProxyRouteID) != "" || strings.TrimSpace(profile.ProxyId) == "" {
		return nil
	}
	item, found := findBrowserProxyByID(proxies, profile.ProxyId)
	if !found {
		return fmt.Errorf("代理池节点已不存在: %s", profile.ProxyId)
	}
	// 运维级开关：代理服务不可探测的临时场景可整体跳过固定节点健康检查。
	if a.config != nil && a.config.Browser.SkipProfileProxyLaunchHealthCheck {
		launchLog.Info("实例启动健康检查被配置跳过",
			logger.F("profile_id", profileID), logger.F("proxy_id", profile.ProxyId))
		return nil
	}
	if isDirectBrowserProxy(item) {
		return nil
	}
	probeCtx, probeCancel := context.WithTimeout(context.Background(), timeout)
	defer probeCancel()
	reused, probeErr := a.availabilityService().verify(probeCtx, proxyRouteCandidate{exit: item}, proxies)
	launchLog.Info("实例代理快速准备", logger.F("proxy_id", item.ProxyId), logger.F("reused", reused))
	if errors.Is(probeErr, context.DeadlineExceeded) {
		return fmt.Errorf("代理池节点 %q 快速连接验证超时，请重试或选择其他节点: %w", profile.ProxyId, probeErr)
	}
	if probeErr != nil {
		return fmt.Errorf("代理池节点 %q 快速连接验证未通过，请重试或选择其他节点: %w", profile.ProxyId, probeErr)
	}
	return nil
}

func (a *App) profileLaunchProxyCountry(profile *BrowserProfile, proxies []BrowserProxy) string {
	item, ok := a.profileLaunchProxy(profile, proxies)
	if !ok {
		return ""
	}
	return proxyHealthCountryCode(item)
}

func (a *App) profileLaunchProxyTimezone(profile *BrowserProfile, proxies []BrowserProxy) string {
	item, ok := a.profileLaunchProxy(profile, proxies)
	if !ok {
		return ""
	}
	return proxyHealthTimezone(item)
}

func (a *App) profileLaunchProxy(profile *BrowserProfile, proxies []BrowserProxy) (BrowserProxy, bool) {
	if profile == nil {
		return BrowserProxy{}, false
	}
	if strings.TrimSpace(profile.ProxyRouteID) != "" {
		route, ok := a.BrowserProxyRouteGet(profile.ProxyRouteID)
		if !ok || !route.Enabled {
			return BrowserProxy{}, false
		}
		a.bridgeMu.Lock()
		bridge := a.proxyRouteBridgeRefs[profile.ProfileId]
		a.bridgeMu.Unlock()
		if bridge == nil {
			bridge = newProxyRoutingBridge(a, profile, route)
		}
		// Share the route's exit selection, including fallback and remembered
		// paths; locale must not come from a separate ranking or the chain front.
		selection, err := bridge.selectRouteWithProxies(route, "", proxies)
		if err != nil {
			return BrowserProxy{}, false
		}
		candidates := bridge.requestCandidates("", selection.candidates)
		if len(candidates) == 0 {
			return BrowserProxy{}, false
		}
		return candidates[0].exit, true
	}
	proxyID := strings.TrimSpace(profile.ProxyId)
	if profile.AutoProxySwitchEnabled {
		proxyID = strings.TrimSpace(profile.AutoProxySwitchLastProxyId)
		if a != nil {
			a.bridgeMu.Lock()
			bridge := a.switchBridgeRefs[profile.ProfileId]
			a.bridgeMu.Unlock()
			if bridge != nil {
				bridge.mu.RLock()
				if bridge.hasCurrent {
					proxyID = bridge.current.ProxyId
				}
				bridge.mu.RUnlock()
			}
		}
	}
	if proxyID != "" {
		return findBrowserProxyByID(proxies, proxyID)
	}
	if !profile.AutoProxySwitchEnabled && strings.TrimSpace(profile.ProxyConfig) != "" {
		for _, item := range proxies {
			if strings.TrimSpace(item.ProxyConfig) == strings.TrimSpace(profile.ProxyConfig) {
				return item, true
			}
		}
	}
	return BrowserProxy{}, false
}

func (a *App) refreshProxyIPHealthIfStale(item BrowserProxy, proxies []BrowserProxy) (BrowserProxy, bool) {
	if a == nil || strings.TrimSpace(item.ProxyId) == "" || isDirectBrowserProxy(item) {
		return item, false
	}
	if hasFreshProxyIPHealth(item, proxyIPHealthFreshFor) {
		return item, false
	}
	data, err := runProxyIPHealthProbeWithRetry(item.ProxyId, proxies, a.xrayMgr, a.singboxMgr, a.clashBridgeMgr)
	result := buildProxyIPHealthResult(item.ProxyId, data, err)
	preserveProxyHealthLocation(&result, proxies)
	preserveProxyRiskSupplement(&result, proxies)
	payload, marshalErr := json.Marshal(result)
	if marshalErr == nil {
		item.LastIPHealthJSON = string(payload)
	}
	changed := a.persistProxyIPHealthResult(result)
	if marshalErr == nil && a.updateProxyIPHealthCache(item.ProxyId, string(payload)) {
		changed = true
	}
	return item, changed
}

func (a *App) updateProxyIPHealthCache(proxyID string, payload string) bool {
	if a == nil || strings.TrimSpace(proxyID) == "" || strings.TrimSpace(payload) == "" {
		return false
	}
	changed := false
	if a.config != nil {
		for i := range a.config.Browser.Proxies {
			if strings.EqualFold(strings.TrimSpace(a.config.Browser.Proxies[i].ProxyId), strings.TrimSpace(proxyID)) {
				if a.config.Browser.Proxies[i].LastIPHealthJSON != payload {
					a.config.Browser.Proxies[i].LastIPHealthJSON = payload
					changed = true
				}
			}
		}
	}
	if a.browserMgr != nil && a.browserMgr.Config != nil {
		for i := range a.browserMgr.Config.Browser.Proxies {
			if strings.EqualFold(strings.TrimSpace(a.browserMgr.Config.Browser.Proxies[i].ProxyId), strings.TrimSpace(proxyID)) {
				if a.browserMgr.Config.Browser.Proxies[i].LastIPHealthJSON != payload {
					a.browserMgr.Config.Browser.Proxies[i].LastIPHealthJSON = payload
					changed = true
				}
			}
		}
	}
	return changed
}

func chooseProxyLaunchFailover(failed BrowserProxy, proxies []BrowserProxy) (BrowserProxy, bool) {
	targetCountry := proxyLastKnownCountryCode(failed)
	candidates := make([]BrowserProxy, 0, len(proxies))
	for _, item := range proxies {
		if strings.EqualFold(strings.TrimSpace(item.ProxyId), strings.TrimSpace(failed.ProxyId)) {
			continue
		}
		if strings.TrimSpace(item.ProxyId) == "" || strings.TrimSpace(item.ProxyConfig) == "" || isDirectBrowserProxy(item) {
			continue
		}
		if !browserProxyHasFreshSuccessfulHealth(item, time.Now()) {
			continue
		}
		candidates = append(candidates, item)
	}
	if len(candidates) == 0 {
		return BrowserProxy{}, false
	}

	if targetCountry != "" {
		sameCountry := make([]BrowserProxy, 0, len(candidates))
		for _, item := range candidates {
			if proxyHealthCountryCode(item) == targetCountry {
				sameCountry = append(sameCountry, item)
			}
		}
		if len(sameCountry) > 0 {
			return bestProxyCandidate(sameCountry), true
		}
	}
	return bestProxyCandidate(candidates), true
}

func chooseSwitchProxyCandidates(candidates []config.BrowserProxy, current config.BrowserProxy, hasCurrent bool, maxAges ...time.Duration) []config.BrowserProxy {
	if len(candidates) == 0 {
		return candidates
	}
	targetCountry := ""
	if hasCurrent && isBrowserProxyKnownFailed(BrowserProxy(current)) {
		targetCountry = proxyLastKnownCountryCode(BrowserProxy(current))
	}

	available := make([]config.BrowserProxy, 0, len(candidates))
	for _, item := range candidates {
		if !browserProxyHasFreshSuccessfulHealth(BrowserProxy(item), time.Now(), proxyHealthMaxAge(maxAges)) {
			continue
		}
		available = append(available, item)
	}
	if len(available) == 0 {
		return nil
	}

	if targetCountry != "" {
		sameCountry := make([]config.BrowserProxy, 0, len(available))
		for _, item := range available {
			if proxyHealthCountryCode(BrowserProxy(item)) == targetCountry {
				sameCountry = append(sameCountry, item)
			}
		}
		if len(sameCountry) > 0 {
			available = sameCountry
		}
	}

	return available
}

func bestProxyCandidate(candidates []BrowserProxy) BrowserProxy {
	best := candidates[0]
	bestScore := proxyLaunchScore(best)
	for _, item := range candidates[1:] {
		score := proxyLaunchScore(item)
		if score < bestScore {
			best = item
			bestScore = score
		}
	}
	return best
}

func proxyLaunchScore(item BrowserProxy) int {
	score := 100
	if browserProxyHasPositiveSignal(item) {
		score -= 50
	}
	if item.LastLatencyMs >= 0 {
		score += int(item.LastLatencyMs / 100)
	}
	return score
}

func browserProxyHasPositiveSignal(item BrowserProxy) bool {
	if item.LastTestOk {
		return true
	}
	health, ok := parseProxyIPHealth(item.LastIPHealthJSON)
	return ok && health.Ok
}

func isBrowserProxyKnownFailed(item BrowserProxy) bool {
	if strings.TrimSpace(item.LastTestedAt) != "" && !item.LastTestOk {
		return true
	}
	if health, ok := parseProxyIPHealth(item.LastIPHealthJSON); ok {
		return !health.Ok
	}
	return false
}

func hasFreshProxyIPHealth(item BrowserProxy, maxAge time.Duration) bool {
	health, ok := parseProxyIPHealth(item.LastIPHealthJSON)
	if !ok {
		return false
	}
	updatedAt := strings.TrimSpace(health.UpdatedAt)
	if updatedAt == "" {
		return true
	}
	parsed, err := time.Parse(time.RFC3339, updatedAt)
	if err != nil {
		return true
	}
	return time.Since(parsed) <= maxAge
}

func parseProxyIPHealth(raw string) (ProxyIPHealthResult, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ProxyIPHealthResult{}, false
	}
	var result ProxyIPHealthResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return ProxyIPHealthResult{}, false
	}
	return result, true
}

func proxyHealthCountryCode(item BrowserProxy) string {
	health, ok := parseProxyIPHealth(item.LastIPHealthJSON)
	if !ok || !health.Ok {
		return ""
	}
	return proxyHealthResultCountryCode(health)
}

func proxyHealthLocationMatches(item BrowserProxy, targets []string) bool {
	if len(targets) == 0 {
		return false
	}
	health, ok := parseProxyIPHealth(item.LastIPHealthJSON)
	if !ok || !health.Ok {
		return false
	}
	normalizeLocationText := func(value string) string {
		return strings.ToUpper(strings.Join(strings.Fields(strings.TrimSpace(value)), " "))
	}
	country := proxyHealthResultCountryCode(health)
	countryName := normalizeLocationText(health.Country)
	region := normalizeLocationText(health.Region)
	locations := make([]string, 0, 6)
	if country != "" {
		locations = append(locations, country)
	}
	if countryName != "" && !strings.EqualFold(countryName, country) {
		locations = append(locations, countryName)
	}
	if region != "" {
		locations = append(locations, region)
	}
	if country != "" && region != "" {
		locations = append(locations, normalizeProxyRouteCountry(country+" / "+region))
	}
	if countryName != "" && region != "" {
		locations = append(locations, normalizeProxyRouteCountry(countryName+" / "+region))
	}
	for _, target := range targets {
		target = normalizeProxyRouteCountry(target)
		for _, location := range locations {
			if strings.EqualFold(target, location) {
				return true
			}
		}
	}
	return false
}

func proxyHealthTimezone(item BrowserProxy) string {
	health, ok := parseProxyIPHealth(item.LastIPHealthJSON)
	if !ok || !health.Ok {
		return ""
	}
	return proxyHealthResultTimezone(health)
}

func proxyHealthResultTimezone(health ProxyIPHealthResult) string {
	for _, key := range []string{
		"timezone",
		"timeZone",
		"time_zone",
		"ianaTimezone",
		"iana_timezone",
		"tz",
	} {
		if timezone := normalizeIPTimezone(mapString(health.RawData, key)); timezone != "" {
			return timezone
		}
	}
	for _, parentKey := range []string{"location", "geo", "geolocation", "locationData"} {
		nested, ok := health.RawData[parentKey].(map[string]interface{})
		if !ok {
			continue
		}
		for _, key := range []string{
			"timezone",
			"timeZone",
			"time_zone",
			"ianaTimezone",
			"iana_timezone",
			"tz",
		} {
			if timezone := normalizeIPTimezone(mapString(nested, key)); timezone != "" {
				return timezone
			}
		}
	}
	return ""
}

func normalizeIPTimezone(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, " \t\r\n") {
		return ""
	}
	if strings.EqualFold(value, "UTC") || strings.Contains(value, "/") {
		return value
	}
	return ""
}

func proxyLastKnownCountryCode(item BrowserProxy) string {
	health, ok := parseProxyIPHealth(item.LastIPHealthJSON)
	if !ok {
		return ""
	}
	return proxyHealthResultCountryCode(health)
}

func proxyHealthResultCountryCode(health ProxyIPHealthResult) string {
	if code := normalizeCountryCode(health.Country); code != "" {
		return code
	}
	for _, key := range []string{
		"countryCode",
		"country_code",
		"countryCode2",
		"country_code2",
		"countryIso",
		"country_iso",
		"countryIsoCode",
		"country_iso_code",
		"isoCode",
		"iso_code",
	} {
		if code := normalizeCountryCode(mapString(health.RawData, key)); code != "" {
			return code
		}
	}
	return ""
}

func findBrowserProxyByID(proxies []BrowserProxy, proxyID string) (BrowserProxy, bool) {
	proxyID = strings.TrimSpace(proxyID)
	if proxyID == "" {
		return BrowserProxy{}, false
	}
	for _, item := range proxies {
		if strings.EqualFold(strings.TrimSpace(item.ProxyId), proxyID) {
			return item, true
		}
	}
	return BrowserProxy{}, false
}

func isDirectBrowserProxy(item BrowserProxy) bool {
	return strings.EqualFold(strings.TrimSpace(item.ProxyId), "__direct__") ||
		strings.EqualFold(strings.TrimSpace(item.ProxyConfig), "direct://")
}

// isLocalBrowserProxy identifies Trace's built-in application proxy. It is a
// local control endpoint rather than a managed pool node: automatic and batch
// probes must skip it. A user may still explicitly run one latency or IP-health
// request against the exit currently exposed by the configured local port.
func isLocalBrowserProxy(item BrowserProxy) bool {
	return strings.EqualFold(strings.TrimSpace(item.ProxyId), "__local__")
}

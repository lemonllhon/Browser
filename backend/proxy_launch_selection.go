package backend

import (
	"ant-chrome/backend/internal/browser"
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/logger"
	"ant-chrome/backend/internal/proxy"
	"encoding/json"
	"strings"
	"time"
)

const launchIPHealthFreshFor = 30 * time.Minute

func (a *App) prepareProfileProxyForLaunch(profile *BrowserProfile, proxies []BrowserProxy) {
	if a == nil || profile == nil || profile.AutoProxySwitchEnabled {
		return
	}
	proxyID := strings.TrimSpace(profile.ProxyId)
	if proxyID == "" {
		return
	}
	current, ok := findBrowserProxyByID(proxies, proxyID)
	if !ok || isDirectBrowserProxy(current) {
		return
	}

	current = a.ensureProxyLaunchIPHealth(current, proxies)
	if !isBrowserProxyKnownFailed(current) {
		return
	}

	replacement, ok := chooseProxyLaunchFailover(current, proxies)
	if !ok {
		return
	}
	if !browser.BindProfileToProxy(profile, replacement, true) {
		return
	}
	profile.UpdatedAt = time.Now().Format(time.RFC3339)
	persistProfile := profile
	if a.browserMgr != nil {
		a.browserMgr.Mutex.Lock()
		if cached, ok := a.browserMgr.Profiles[profile.ProfileId]; ok && cached != nil {
			_ = browser.BindProfileToProxy(cached, replacement, true)
			cached.UpdatedAt = profile.UpdatedAt
			snapshot := *cached
			persistProfile = &snapshot
		}
		a.browserMgr.Mutex.Unlock()
		if a.browserMgr.ProfileDAO != nil {
			_ = a.browserMgr.ProfileDAO.Upsert(persistProfile)
		} else {
			_ = a.browserMgr.SaveProfiles()
		}
	}
	logger.New("Browser").Warn("实例启动前代理节点已降级切换",
		logger.F("profile_id", profile.ProfileId),
		logger.F("failed_proxy_id", current.ProxyId),
		logger.F("fallback_proxy_id", replacement.ProxyId),
		logger.F("country", proxyLastKnownCountryCode(current)),
	)
	a.emitProfileDataUpdated()
}

func (a *App) profileLaunchProxyCountry(profile *BrowserProfile, proxies []BrowserProxy) string {
	if profile == nil {
		return ""
	}
	proxyID := strings.TrimSpace(profile.ProxyId)
	if profile.AutoProxySwitchEnabled && strings.TrimSpace(profile.AutoProxySwitchLastProxyId) != "" {
		proxyID = strings.TrimSpace(profile.AutoProxySwitchLastProxyId)
	}
	if proxyID == "" {
		return ""
	}
	item, ok := findBrowserProxyByID(proxies, proxyID)
	if !ok {
		return ""
	}
	item = a.ensureProxyLaunchIPHealth(item, proxies)
	return proxyHealthCountryCode(item)
}

func (a *App) ensureProxyLaunchIPHealth(item BrowserProxy, proxies []BrowserProxy) BrowserProxy {
	if a == nil || strings.TrimSpace(item.ProxyId) == "" || isDirectBrowserProxy(item) {
		return item
	}
	if hasFreshProxyIPHealth(item, launchIPHealthFreshFor) {
		return item
	}
	previousCountry := proxyLastKnownCountryCode(item)
	data, err := proxy.FetchIPPureInfoWithClash(item.ProxyId, proxies, a.xrayMgr, a.singboxMgr, a.clashBridgeMgr)
	result := buildProxyIPHealthResult(item.ProxyId, data, err)
	if !result.Ok && strings.TrimSpace(result.Country) == "" && previousCountry != "" {
		result.Country = previousCountry
	}
	payload, marshalErr := json.Marshal(result)
	if marshalErr == nil {
		item.LastIPHealthJSON = string(payload)
	}
	changed := a.persistProxyIPHealthResult(result)
	if marshalErr == nil && a.updateProxyIPHealthCache(item.ProxyId, string(payload)) {
		changed = true
	}
	if changed {
		a.emitBrowserProxiesUpdated()
	}
	return item
}

func (a *App) updateProxyIPHealthCache(proxyID string, payload string) bool {
	if a == nil || strings.TrimSpace(proxyID) == "" || strings.TrimSpace(payload) == "" {
		return false
	}
	changed := false
	for i := range a.config.Browser.Proxies {
		if strings.EqualFold(strings.TrimSpace(a.config.Browser.Proxies[i].ProxyId), strings.TrimSpace(proxyID)) {
			if a.config.Browser.Proxies[i].LastIPHealthJSON != payload {
				a.config.Browser.Proxies[i].LastIPHealthJSON = payload
				changed = true
			}
		}
	}
	if a.browserMgr != nil {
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
		if isBrowserProxyKnownFailed(item) {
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

func chooseSwitchProxyCandidates(candidates []config.BrowserProxy, current config.BrowserProxy, hasCurrent bool) []config.BrowserProxy {
	if len(candidates) == 0 {
		return candidates
	}
	targetCountry := ""
	if hasCurrent && isBrowserProxyKnownFailed(BrowserProxy(current)) {
		targetCountry = proxyLastKnownCountryCode(BrowserProxy(current))
	}

	available := make([]config.BrowserProxy, 0, len(candidates))
	for _, item := range candidates {
		if isBrowserProxyKnownFailed(BrowserProxy(item)) {
			continue
		}
		available = append(available, item)
	}
	if len(available) == 0 {
		available = candidates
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

	healthy := make([]config.BrowserProxy, 0, len(available))
	for _, item := range available {
		if browserProxyHasPositiveSignal(BrowserProxy(item)) {
			healthy = append(healthy, item)
		}
	}
	if len(healthy) > 0 {
		return healthy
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

package backend

import (
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
	"encoding/json"
	"strings"
	"time"
)

// proxyHealthReuseKey identifies the actual transport being checked, not the
// resource/category row that happens to contain it. The same subscription URL
// may intentionally be imported more than once for different groups; those
// rows must not start duplicate kernels or show different health values for an
// identical target.
func proxyHealthReuseKey(item config.BrowserProxy) string {
	proxyConfig := strings.TrimSpace(item.ProxyConfig)
	if proxyConfig == "" || strings.EqualFold(proxyConfig, "direct://") || strings.EqualFold(strings.TrimSpace(item.ProxyId), "__local__") {
		return ""
	}
	policy := strings.TrimSpace(item.ProbePolicyJSON)
	if policy == "" {
		policy = `{"mode":"inherit"}`
	}
	// An inherited policy can differ between unrelated subscriptions. Restrict
	// inherited reuse to rows created from the same URL while still allowing a
	// single subscription to be split into multiple saved resources.
	sourceScope := ""
	policyMode := struct {
		Mode string `json:"mode"`
	}{}
	_ = json.Unmarshal([]byte(policy), &policyMode)
	if strings.EqualFold(strings.TrimSpace(policyMode.Mode), "inherit") {
		sourceScope = strings.TrimSpace(item.SourceURL)
	}
	return proxyConfig + "\x00dns:" + strings.TrimSpace(item.DnsServers) + "\x00policy:" + policy + "\x00source:" + sourceScope
}

func cloneProxyHealthForID(health ProxyIPHealthResult, proxyID string) ProxyIPHealthResult {
	health.ProxyId = strings.TrimSpace(proxyID)
	return health
}

func proxyHealthUpdatedAt(health ProxyIPHealthResult) time.Time {
	parsed, _ := time.Parse(time.RFC3339, strings.TrimSpace(health.UpdatedAt))
	return parsed
}

// reusableEquivalentHealth returns the newest successful result for an exact
// equivalent transport. Failed results are never copied: a real failure still
// belongs to the row and probe path that produced it.
func reusableEquivalentHealth(target config.BrowserProxy, proxies []config.BrowserProxy) (ProxyIPHealthResult, bool) {
	key := proxyHealthReuseKey(target)
	if key == "" {
		return ProxyIPHealthResult{}, false
	}
	var best ProxyIPHealthResult
	found := false
	for _, candidate := range proxies {
		if proxyHealthReuseKey(candidate) != key {
			continue
		}
		health, ok := parseProxyIPHealth(candidate.LastIPHealthJSON)
		if !ok || !health.Ok || strings.TrimSpace(health.IP) == "" {
			continue
		}
		if !found || proxyHealthUpdatedAt(health).After(proxyHealthUpdatedAt(best)) {
			best = health
			found = true
		}
	}
	if !found {
		return ProxyIPHealthResult{}, false
	}
	return cloneProxyHealthForID(best, target.ProxyId), true
}

// reconcileEquivalentProxyHealth fills only never-tested/malformed duplicate
// rows. It is safe to run at startup and after resource import and deliberately
// leaves explicit failed results untouched.
func (a *App) reconcileEquivalentProxyHealth(proxies []config.BrowserProxy) []config.BrowserProxy {
	if a == nil || a.browserMgr == nil || a.browserMgr.ProxyDAO == nil {
		return proxies
	}
	updated := append([]config.BrowserProxy{}, proxies...)
	filled := 0
	for index := range updated {
		if strings.TrimSpace(updated[index].LastIPHealthJSON) != "" {
			if _, parsed := parseProxyIPHealth(updated[index].LastIPHealthJSON); parsed {
				continue
			}
		}
		health, ok := reusableEquivalentHealth(updated[index], proxies)
		if !ok {
			continue
		}
		payload, err := json.Marshal(health)
		if err != nil || a.browserMgr.ProxyDAO.UpdateIPHealthResult(updated[index].ProxyId, string(payload)) != nil {
			continue
		}
		updated[index].LastIPHealthJSON = string(payload)
		filled++
	}
	if filled > 0 {
		logger.New("ProxyHealth").Info("复用相同节点的已有 IP 健康结果", logger.F("filled", filled))
	}
	return updated
}

// persistEquivalentProxyHealthResult writes a successful observation to every
// exact duplicate transport. For risk supplements, requireCurrentIP protects a
// peer whose rotating exit has already changed since the shared health probe.
func (a *App) persistEquivalentProxyHealthResult(
	target config.BrowserProxy,
	health ProxyIPHealthResult,
	proxies []config.BrowserProxy,
	requireCurrentIP bool,
) int {
	if a == nil || a.browserMgr == nil || a.browserMgr.ProxyDAO == nil || strings.TrimSpace(target.ProxyId) == "" {
		return 0
	}
	key := proxyHealthReuseKey(target)
	written := 0
	for _, candidate := range proxies {
		isTarget := strings.EqualFold(strings.TrimSpace(candidate.ProxyId), strings.TrimSpace(target.ProxyId))
		if !isTarget && (!health.Ok || key == "" || proxyHealthReuseKey(candidate) != key) {
			continue
		}
		if requireCurrentIP {
			current, ok := parseProxyIPHealth(candidate.LastIPHealthJSON)
			if !ok || !current.Ok || !strings.EqualFold(strings.TrimSpace(current.IP), strings.TrimSpace(health.IP)) {
				continue
			}
		}
		copy := cloneProxyHealthForID(health, candidate.ProxyId)
		payload, err := json.Marshal(copy)
		if err != nil || a.browserMgr.ProxyDAO.UpdateIPHealthResult(candidate.ProxyId, string(payload)) != nil {
			continue
		}
		written++
	}
	// A target absent from an old snapshot must still be persisted.
	if written == 0 && !requireCurrentIP {
		copy := cloneProxyHealthForID(health, target.ProxyId)
		if payload, err := json.Marshal(copy); err == nil && a.browserMgr.ProxyDAO.UpdateIPHealthResult(target.ProxyId, string(payload)) == nil {
			written = 1
		}
	}
	return written
}

func reusableEquivalentRiskHealth(result ProxyIPHealthResult, proxies []config.BrowserProxy) (ProxyIPHealthResult, bool) {
	target, found := findBrowserProxyByID(proxies, result.ProxyId)
	if !found {
		return ProxyIPHealthResult{}, false
	}
	key := proxyHealthReuseKey(config.BrowserProxy(target))
	if key == "" {
		return ProxyIPHealthResult{}, false
	}
	var best ProxyIPHealthResult
	hasBest := false
	for _, candidate := range proxies {
		if proxyHealthReuseKey(candidate) != key {
			continue
		}
		previous, ok := parseProxyIPHealth(candidate.LastIPHealthJSON)
		if !ok || !previous.Ok || !strings.EqualFold(strings.TrimSpace(previous.IP), strings.TrimSpace(result.IP)) || previous.RawData == nil {
			continue
		}
		if _, hasSupplement := previous.RawData["riskSupplement"]; !hasSupplement {
			continue
		}
		if !hasBest || proxyHealthUpdatedAt(previous).After(proxyHealthUpdatedAt(best)) {
			best = previous
			hasBest = true
		}
	}
	return best, hasBest
}

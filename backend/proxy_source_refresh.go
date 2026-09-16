package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"
	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
	"trace-browser/backend/internal/proxy"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

type proxySourceRefreshResult struct {
	SourceID   string
	ChangedIDs []string
	RemovedIDs []string
	Success    bool
	Error      string
}

type proxySourcePersistentMeta struct {
	SourceID               string `json:"sourceId"`
	SourceURL              string `json:"sourceUrl"`
	SourceDisplayName      string `json:"sourceDisplayName,omitempty"`
	SourceNamePrefix       string `json:"sourceNamePrefix,omitempty"`
	SourceFilterJSON       string `json:"sourceFilterJson,omitempty"`
	SourceAutoRefresh      bool   `json:"sourceAutoRefresh"`
	SourceRefreshIntervalM int    `json:"sourceRefreshIntervalM"`
	SourceLastRefreshAt    string `json:"sourceLastRefreshAt,omitempty"`
	GroupName              string `json:"groupName,omitempty"`
	DNSServers             string `json:"dnsServers,omitempty"`
}

func proxySourceMetaFromProxy(item config.BrowserProxy) proxySourcePersistentMeta {
	return proxySourcePersistentMeta{
		SourceID: item.SourceID, SourceURL: item.SourceURL, SourceDisplayName: item.SourceDisplayName, SourceNamePrefix: item.SourceNamePrefix,
		SourceFilterJSON: item.SourceFilterJSON, SourceAutoRefresh: item.SourceAutoRefresh,
		SourceRefreshIntervalM: item.SourceRefreshIntervalM, SourceLastRefreshAt: item.SourceLastRefreshAt,
		GroupName: item.GroupName, DNSServers: item.DnsServers,
	}
}

func (meta proxySourcePersistentMeta) browserProxy() config.BrowserProxy {
	return config.BrowserProxy{
		SourceID: meta.SourceID, SourceURL: meta.SourceURL, SourceDisplayName: meta.SourceDisplayName, SourceNamePrefix: meta.SourceNamePrefix,
		SourceFilterJSON: meta.SourceFilterJSON, SourceAutoRefresh: meta.SourceAutoRefresh,
		SourceRefreshIntervalM: meta.SourceRefreshIntervalM, SourceLastRefreshAt: meta.SourceLastRefreshAt,
		GroupName: meta.GroupName, DnsServers: meta.DNSServers,
	}
}

func proxySourceMetaJSON(item config.BrowserProxy) string {
	data, _ := json.Marshal(proxySourceMetaFromProxy(item))
	return string(data)
}

func proxySourceMetaJSONForSource(sourceID string, proxies []config.BrowserProxy) string {
	for _, item := range proxies {
		if strings.EqualFold(strings.TrimSpace(item.SourceID), strings.TrimSpace(sourceID)) {
			return proxySourceMetaJSON(item)
		}
	}
	return ""
}

func parseProxySourceMeta(raw string) (config.BrowserProxy, bool) {
	var meta proxySourcePersistentMeta
	if json.Unmarshal([]byte(raw), &meta) != nil || strings.TrimSpace(meta.SourceID) == "" || strings.TrimSpace(meta.SourceURL) == "" {
		return config.BrowserProxy{}, false
	}
	return meta.browserProxy(), true
}

func (a *App) fetchProxySourceContent(sourceID, rawURL string, policy config.BrowserProxyProbePolicy, proxies []config.BrowserProxy) (string, string, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", "", fmt.Errorf("订阅 URL 无效")
	}
	ctx, cancel := context.WithTimeout(context.Background(), clashSubscriptionTimeout)
	defer cancel()
	headers := map[string]string{
		"User-Agent":    "clash-verge/2.0 trace-browser/1.0",
		"Accept":        "application/yaml,text/yaml,text/plain,*/*",
		"Cache-Control": "no-cache",
	}
	fetch := func(fetchCtx context.Context, upstream string) (string, error) {
		body, _, fetchErr := proxy.FetchBytesWithUpstreamContext(fetchCtx, parsed.String(), upstream, headers, clashSubscriptionTimeout, maxClashSubscriptionBytes)
		if fetchErr != nil {
			return "", fetchErr
		}
		content, _, normalizeErr := normalizeClashSubscriptionContent(body)
		return content, normalizeErr
	}
	if policy.Mode != "chain" {
		content, fetchErr := fetch(ctx, "")
		return content, "direct", fetchErr
	}
	fakeTarget := config.BrowserProxy{ProxyId: "source:" + sourceID, ProxyName: "source-fetch", ProxyConfig: "http://source.invalid:80", AllowAutoProbeFront: false}
	for _, item := range proxies {
		if item.SourceID == sourceID {
			fakeTarget.GroupName = item.GroupName
			break
		}
	}
	candidates, _ := (&ProxyProbeService{app: a}).selectFrontCandidatesContext(context.Background(), fakeTarget, policy, proxies)
	if len(candidates) == 0 {
		return "", "", fmt.Errorf("没有健康且兼容的订阅拉取前置")
	}
	service := a.availabilityService()
	fetchKey := proxySourceFetchKey(sourceID, rawURL, fakeTarget.GroupName, policy)
	previousFront := service.sourceFront(fetchKey)
	sort.SliceStable(candidates, func(i, j int) bool {
		return proxyPathKey(proxyRouteCandidate{exit: candidates[i].Proxy}) == previousFront && proxyPathKey(proxyRouteCandidate{exit: candidates[j].Proxy}) != previousFront
	})
	var lastErr error
	for index, candidate := range candidates {
		if index >= proxyLaunchMaxCandidates || ctx.Err() != nil {
			break
		}
		attemptCtx, attemptCancel := context.WithTimeout(ctx, 8*time.Second)
		if !acquireBridgeProbe(attemptCtx, false) {
			attemptCancel()
			lastErr = attemptCtx.Err()
			break
		}
		upstream, release, resolveErr := NewProxyChainService(a).ResolveProxyUpstreamWithProxiesContext(attemptCtx, candidate.Proxy, proxies)
		if resolveErr != nil {
			lastErr = resolveErr
			releaseBridgeProbe()
			attemptCancel()
			continue
		}
		content, fetchErr := fetch(attemptCtx, upstream)
		release()
		releaseBridgeProbe()
		attemptCancel()
		if fetchErr == nil {
			service.rememberSourceFront(fetchKey, candidate.Proxy)
			return content, candidate.Proxy.ProxyId, nil
		}
		lastErr = fetchErr
	}
	return "", "", fmt.Errorf("所有订阅拉取路径失败: %w", lastErr)
}

func sourceRefreshNodes(content string) ([]map[string]interface{}, error) {
	var payload interface{}
	if err := yaml.Unmarshal([]byte(content), &payload); err != nil {
		return nil, err
	}
	m := toStringMap(payload)
	if m == nil {
		return nil, fmt.Errorf("订阅结构无效")
	}
	raw, ok := m["proxies"].([]interface{})
	if !ok {
		raw, ok = m["proxy"].([]interface{})
	}
	if !ok || len(raw) == 0 {
		return nil, fmt.Errorf("订阅没有代理节点")
	}
	items := make([]map[string]interface{}, 0, len(raw))
	for _, value := range raw {
		if node := toStringMap(value); node != nil {
			items = append(items, node)
		}
	}
	return items, nil
}

func sourceNodeName(node map[string]interface{}, index int, prefix string) string {
	name := strings.TrimSpace(getMapString(node, "name"))
	if name == "" {
		name = fmt.Sprintf("导入代理 %d", index+1)
	}
	if strings.TrimSpace(prefix) != "" {
		name = strings.TrimSpace(prefix) + "-" + name
	}
	return name
}

func sourceNodeConfig(node map[string]interface{}) (string, error) {
	data, err := yaml.Marshal(node)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

type backendSourceRefreshFilter struct {
	Keyword         string   `json:"keyword"`
	LatencyFilter   string   `json:"latencyFilter"`
	HealthFilter    string   `json:"healthFilter"`
	CountryFilter   string   `json:"countryFilter"`
	RequiresLatency bool     `json:"requiresLatency"`
	RequiresHealth  bool     `json:"requiresIPHealth"`
	IncludedNames   []string `json:"includedProxyNames"`
}

func parseBackendSourceRefreshFilter(raw string) *backendSourceRefreshFilter {
	var filter backendSourceRefreshFilter
	if json.Unmarshal([]byte(raw), &filter) != nil {
		return nil
	}
	filter.Keyword = strings.ToLower(strings.TrimSpace(filter.Keyword))
	filter.LatencyFilter = strings.TrimSpace(filter.LatencyFilter)
	filter.HealthFilter = strings.TrimSpace(filter.HealthFilter)
	filter.CountryFilter = strings.TrimSpace(filter.CountryFilter)
	allowedNames := make([]string, 0, len(filter.IncludedNames))
	seenNames := make(map[string]struct{}, len(filter.IncludedNames))
	for _, name := range filter.IncludedNames {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			continue
		}
		if _, exists := seenNames[name]; exists {
			continue
		}
		seenNames[name] = struct{}{}
		allowedNames = append(allowedNames, name)
	}
	filter.IncludedNames = allowedNames
	if filter.LatencyFilter == "" {
		filter.LatencyFilter = "all"
	}
	if filter.HealthFilter == "" {
		filter.HealthFilter = "all"
	}
	if filter.CountryFilter == "" {
		filter.CountryFilter = "all"
	}
	if filter.Keyword == "" && filter.LatencyFilter == "all" && filter.HealthFilter == "all" && filter.CountryFilter == "all" && len(filter.IncludedNames) == 0 {
		return nil
	}
	return &filter
}

func sourceLatencyMatches(filter string, result *ProxyProbeExecutionResult, item config.BrowserProxy) bool {
	switch filter {
	case "", "all":
		return true
	case "untested":
		return strings.TrimSpace(item.LastTestedAt) == ""
	case "testing":
		return false
	}
	if result == nil {
		return false
	}
	switch filter {
	case "ok":
		return result.OK
	case "fast":
		return result.OK && result.Latency >= 0 && result.Latency < 200
	case "slow":
		return result.OK && result.Latency >= 500
	case "timeout":
		return !result.OK && result.Meta.Status == ProxyProbeTargetFailed
	case "unsupported":
		return !result.OK && result.Meta.Status == ProxyProbeConfigError
	default:
		return true
	}
}

func sourceHealthMatches(filter string, result *ProxyProbeExecutionResult, item config.BrowserProxy) bool {
	switch filter {
	case "", "all":
		return true
	case "untested":
		return strings.TrimSpace(item.LastIPHealthJSON) == ""
	}
	if result == nil {
		return false
	}
	health := buildProxyIPHealthResult(item.ProxyId, result.Data, errorFromString(result.Error))
	switch filter {
	case "ok":
		return health.Ok
	case "failed":
		return !health.Ok
	case "highRisk":
		return health.Ok && (health.FraudScore >= 70 || health.IsBroadcast)
	case "residential":
		return health.Ok && health.IsResidential
	case "datacenter":
		return health.Ok && !health.IsResidential
	default:
		return true
	}
}

func (a *App) filterRefreshedSourceProxies(items []config.BrowserProxy, snapshot []config.BrowserProxy, sourcePolicy config.BrowserProxyProbePolicy, rawFilter string) []config.BrowserProxy {
	filter := parseBackendSourceRefreshFilter(rawFilter)
	if filter == nil {
		return items
	}
	combined := make([]config.BrowserProxy, 0, len(snapshot)+len(items))
	sourceID := ""
	if len(items) > 0 {
		sourceID = items[0].SourceID
	}
	for _, item := range snapshot {
		if !strings.EqualFold(strings.TrimSpace(item.SourceID), strings.TrimSpace(sourceID)) {
			combined = append(combined, item)
		}
	}
	combined = append(combined, items...)
	filtered := make([]config.BrowserProxy, 0, len(items))
	for _, item := range items {
		if len(filter.IncludedNames) > 0 {
			matched := false
			name := strings.ToLower(strings.TrimSpace(item.ProxyName))
			for _, included := range filter.IncludedNames {
				if name == included {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		effectivePolicy := sourcePolicy
		if nodePolicy := parseProxyProbePolicy(item.ProbePolicyJSON, "inherit"); nodePolicy.Mode != "inherit" {
			effectivePolicy = nodePolicy
		}
		needsLatency := filter.RequiresLatency || (filter.LatencyFilter != "all" && filter.LatencyFilter != "untested")
		needsHealth := filter.RequiresHealth || filter.CountryFilter != "all" || (filter.HealthFilter != "all" && filter.HealthFilter != "untested")
		if (needsLatency || needsHealth) && a.proxyProbeService == nil {
			return nil
		}
		var latencyResult, healthResult *ProxyProbeExecutionResult
		if needsLatency {
			result := a.proxyProbeService.ProbePreview(item.ProxyId, ProxyProbeLatency, &effectivePolicy, combined)
			latencyResult = &result
		}
		if needsHealth {
			result := a.proxyProbeService.ProbePreview(item.ProxyId, ProxyProbeIPHealth, &effectivePolicy, combined)
			healthResult = &result
		}
		for _, observed := range []*ProxyProbeExecutionResult{latencyResult, healthResult} {
			if observed != nil && (observed.Meta.Status == ProxyProbeUntested || observed.Meta.Status == ProxyProbeFrontUnavailable) {
				return nil
			}
		}
		if !sourceLatencyMatches(filter.LatencyFilter, latencyResult, item) || !sourceHealthMatches(filter.HealthFilter, healthResult, item) {
			continue
		}
		if filter.CountryFilter != "all" {
			if healthResult == nil || !strings.EqualFold(mapString(healthResult.Data, "country"), filter.CountryFilter) {
				continue
			}
		}
		if filter.Keyword != "" {
			search := strings.ToLower(strings.Join([]string{
				item.ProxyName, item.ProxyConfig, item.GroupName,
				mapString(probeData(healthResult), "ip"), mapString(probeData(healthResult), "country"),
				mapString(probeData(healthResult), "region"), mapString(probeData(healthResult), "city"),
				mapString(probeData(healthResult), "asOrganization"),
			}, " "))
			if !strings.Contains(search, filter.Keyword) {
				continue
			}
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func probeData(result *ProxyProbeExecutionResult) map[string]interface{} {
	if result == nil {
		return nil
	}
	return result.Data
}

func (a *App) refreshProxySource(sourceID string, snapshot []config.BrowserProxy) proxySourceRefreshResult {
	return a.refreshProxySourceWithGuard(sourceID, snapshot, nil)
}

func (a *App) refreshProxySourceWithGuard(sourceID string, snapshot []config.BrowserProxy, shouldContinue func() bool) proxySourceRefreshResult {
	result := proxySourceRefreshResult{SourceID: sourceID}
	guard := func() bool { return shouldContinue == nil || shouldContinue() }
	if !guard() {
		result.Error = "全局自动刷新已关闭"
		return result
	}
	existing := make([]config.BrowserProxy, 0)
	for _, item := range snapshot {
		if strings.EqualFold(strings.TrimSpace(item.SourceID), strings.TrimSpace(sourceID)) {
			existing = append(existing, item)
		}
	}
	probePolicy, fetchPolicy := defaultProxyProbePolicy("direct"), defaultProxyProbePolicy("direct")
	var storedPolicy browser.ProxySourceProbePolicy
	storedPolicyExists := false
	if a.proxySourcePolicyDAO != nil {
		if stored, err := a.proxySourcePolicyDAO.Get(sourceID); err == nil {
			storedPolicy = stored
			storedPolicyExists = true
			probePolicy = parseProxyProbePolicy(stored.ProbePolicyJSON, "direct")
			fetchPolicy = parseProxyProbePolicy(stored.FetchPolicyJSON, "direct")
		}
	}
	var meta config.BrowserProxy
	if len(existing) > 0 {
		meta = existing[0]
	} else if storedMeta, ok := parseProxySourceMeta(storedPolicy.SourceMetaJSON); ok {
		meta = storedMeta
	} else {
		result.Error = "资源已不存在"
		return result
	}
	if strings.TrimSpace(meta.SourceURL) == "" || strings.HasPrefix(strings.ToLower(meta.SourceURL), "manual-") {
		result.Error = "资源没有可刷新的 URL"
		return result
	}
	content, actualFront, err := a.fetchProxySourceContent(sourceID, meta.SourceURL, fetchPolicy, snapshot)
	if err != nil {
		result.Error = err.Error()
		logger.New("ProxyMaintenance").Warn("订阅刷新失败，保留旧节点",
			logger.F("source_id", sourceID), logger.F("error", err.Error()))
		return result
	}
	nodes, err := sourceRefreshNodes(content)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	if len(nodes) == 0 {
		result.Error = "刷新后没有符合筛选的节点，已保留旧节点"
		return result
	}

	exact := make(map[string][]config.BrowserProxy)
	byName := make(map[string][]config.BrowserProxy)
	for _, item := range existing {
		exact[item.ProxyName+"\x00"+item.ProxyConfig] = append(exact[item.ProxyName+"\x00"+item.ProxyConfig], item)
		byName[item.ProxyName] = append(byName[item.ProxyName], item)
	}
	usedIDs := make(map[string]struct{})
	pick := func(name, proxyConfig string) (config.BrowserProxy, bool) {
		key := name + "\x00" + proxyConfig
		for list := exact[key]; len(list) > 0; list = exact[key] {
			item := list[0]
			exact[key] = list[1:]
			if _, used := usedIDs[item.ProxyId]; !used {
				usedIDs[item.ProxyId] = struct{}{}
				return item, true
			}
		}
		for list := byName[name]; len(list) > 0; list = byName[name] {
			item := list[0]
			byName[name] = list[1:]
			if _, used := usedIDs[item.ProxyId]; !used {
				usedIDs[item.ProxyId] = struct{}{}
				return item, true
			}
		}
		return config.BrowserProxy{}, false
	}
	quarantineItems := []browser.ProxySourceQuarantine{}
	if a.proxyQuarantineDAO != nil {
		quarantineItems, _ = a.proxyQuarantineDAO.List(sourceID)
	}
	quarantineByKey := make(map[string]browser.ProxySourceQuarantine)
	for _, item := range quarantineItems {
		quarantineByKey[item.NodeKey] = item
	}
	now := time.Now()
	refreshed := make([]config.BrowserProxy, 0, len(nodes))
	for index, node := range nodes {
		name := sourceNodeName(node, index, meta.SourceNamePrefix)
		proxyConfig, configErr := sourceNodeConfig(node)
		if configErr != nil {
			continue
		}
		candidate := config.BrowserProxy{ProxyName: name, ProxyConfig: proxyConfig}
		nodeKey := browser.ProxyQuarantineNodeKey(candidate)
		if quarantined, ok := quarantineByKey[nodeKey]; ok && strings.EqualFold(quarantined.ConfigHash, browser.ProxyConfigHash(proxyConfig)) {
			retryAt, parseErr := time.Parse(time.RFC3339, quarantined.RetryAfter)
			if parseErr == nil && now.Before(retryAt) {
				continue
			}
			_ = a.proxyQuarantineDAO.Delete(sourceID, nodeKey)
		}
		old, reused := pick(name, proxyConfig)
		changed := !reused || strings.TrimSpace(old.ProxyConfig) != strings.TrimSpace(proxyConfig) || strings.TrimSpace(old.DnsServers) != strings.TrimSpace(meta.DnsServers)
		if !reused {
			old.ProxyId = "proxy-" + uuid.NewString()
			old.ProbePolicyJSON = `{"mode":"inherit"}`
			old.AllowAutoProbeFront = true
		}
		old.ProxyName, old.ProxyConfig = name, proxyConfig
		old.SourceID, old.SourceURL, old.SourceDisplayName = sourceID, meta.SourceURL, meta.SourceDisplayName
		old.SourceNamePrefix, old.SourceFilterJSON = meta.SourceNamePrefix, meta.SourceFilterJSON
		old.SourceAutoRefresh, old.SourceRefreshIntervalM = meta.SourceAutoRefresh, meta.SourceRefreshIntervalM
		old.SourceLastRefreshAt = now.Format(time.RFC3339)
		old.GroupName, old.DnsServers = meta.GroupName, meta.DnsServers
		if strings.TrimSpace(old.ProbePolicyJSON) == "" {
			old.ProbePolicyJSON = `{"mode":"inherit"}`
		}
		if changed {
			old.LastLatencyMs, old.LastTestOk, old.LastTestedAt = -1, false, ""
			old.LastIPHealthJSON, old.LastProbeMetaJSON = "", ""
			result.ChangedIDs = append(result.ChangedIDs, old.ProxyId)
		}
		refreshed = append(refreshed, old)
	}
	refreshed = a.filterRefreshedSourceProxies(refreshed, snapshot, probePolicy, meta.SourceFilterJSON)
	if len(refreshed) == 0 {
		result.Error = "刷新没有得到完整且符合筛选的节点，已保留当前活动节点"
		return result
	}

	// Only the final persistence phase is serialized. Network fetching and
	// parsing stay outside the lock, while deletion is guaranteed to win either
	// before this block (policy no longer exists) or after it (all rows removed).
	a.proxySourceMutationMu.Lock()
	defer func() {
		a.proxySourceMutationMu.Unlock()
		if result.Success && len(result.RemovedIDs) > 0 {
			a.afterProxyCatalogChanged(result.RemovedIDs)
		}
	}()
	if storedPolicyExists && a.proxySourcePolicyDAO != nil {
		if currentPolicy, err := a.proxySourcePolicyDAO.Get(sourceID); err != nil || currentPolicy != storedPolicy {
			result.Error = "订阅已删除或配置已更改，已丢弃本次刷新结果"
			return result
		}
	}
	latestBeforeCommit := a.getLatestProxies()
	if proxySourceDefinition(sourceID, latestBeforeCommit) != proxySourceDefinition(sourceID, snapshot) {
		result.Error = "订阅节点或配置已更改，已丢弃过期刷新结果"
		return result
	}
	// Keep observations completed while the URL was being fetched.
	for i, item := range refreshed {
		if current, ok := findBrowserProxyByID(latestBeforeCommit, item.ProxyId); ok && proxyRuntimeIdentity(current) == proxyRuntimeIdentity(item) {
			refreshed[i].LastLatencyMs, refreshed[i].LastTestOk, refreshed[i].LastTestedAt = current.LastLatencyMs, current.LastTestOk, current.LastTestedAt
			refreshed[i].LastIPHealthJSON, refreshed[i].LastProbeMetaJSON = current.LastIPHealthJSON, current.LastProbeMetaJSON
		}
	}
	seenIDs := make(map[string]struct{}, len(refreshed))
	for _, item := range refreshed {
		seenIDs[item.ProxyId] = struct{}{}
	}
	keptChangedIDs := result.ChangedIDs[:0]
	for _, id := range result.ChangedIDs {
		if _, kept := seenIDs[id]; kept {
			keptChangedIDs = append(keptChangedIDs, id)
		}
	}
	result.ChangedIDs = keptChangedIDs
	if !guard() {
		result.Error = "全局自动刷新已关闭，未写入本次订阅刷新"
		return result
	}
	nextPolicy := browser.ProxySourceProbePolicy{SourceID: sourceID, ProbePolicyJSON: mustJSON(probePolicy), FetchPolicyJSON: mustJSON(fetchPolicy), SourceMetaJSON: proxySourceMetaJSON(refreshed[0])}
	if transactional, ok := a.browserMgr.ProxyDAO.(interface {
		ReplaceSource(string, []config.BrowserProxy, browser.ProxySourceProbePolicy) error
	}); ok {
		if err := transactional.ReplaceSource(sourceID, refreshed, nextPolicy); err != nil {
			result.Error = err.Error()
			return result
		}
	} else {
		// Compatibility for non-SQLite stores used by embedded clients and tests.
		for _, item := range refreshed {
			if err := a.browserMgr.ProxyDAO.Upsert(item); err != nil {
				result.Error = err.Error()
				return result
			}
		}
		for _, item := range existing {
			if _, kept := seenIDs[item.ProxyId]; !kept {
				if err := a.browserMgr.ProxyDAO.Delete(item.ProxyId); err != nil {
					result.Error = err.Error()
					return result
				}
			}
		}
		if a.proxySourcePolicyDAO != nil {
			if err := a.proxySourcePolicyDAO.Upsert(nextPolicy); err != nil {
				result.Error = err.Error()
				return result
			}
		}
	}
	for _, item := range existing {
		if _, kept := seenIDs[item.ProxyId]; !kept {
			result.RemovedIDs = append(result.RemovedIDs, item.ProxyId)
		}
	}

	latest := a.reconcileEquivalentProxyHealth(a.getLatestProxies())
	if err := a.persistBrowserProxySnapshot(latest); err != nil {
		result.Error = fmt.Sprintf("订阅已刷新，但持久快照同步失败: %v", err)
		return result
	}

	result.Success = true
	logger.New("ProxyMaintenance").Info("订阅刷新成功",
		logger.F("source_id", sourceID), logger.F("count", len(refreshed)),
		logger.F("delta_count", len(result.ChangedIDs)), logger.F("actual_front_proxy_id", actualFront))
	return result
}

func mustJSON(value interface{}) string {
	data, _ := json.Marshal(value)
	return string(data)
}

func dueProxySourceIDs(proxies []config.BrowserProxy, intervalM int, now time.Time) []string {
	type sourceState struct{ due bool }
	states := make(map[string]sourceState)
	for _, item := range proxies {
		sourceID := strings.TrimSpace(item.SourceID)
		if sourceID == "" || strings.TrimSpace(item.SourceURL) == "" || strings.HasPrefix(strings.ToLower(item.SourceURL), "manual-") {
			continue
		}
		minutes := intervalM
		if minutes < browser.MinProxyMaintenanceIntervalM {
			minutes = browser.MinProxyMaintenanceIntervalM
		}
		if minutes > browser.MaxProxyMaintenanceIntervalM {
			minutes = browser.MaxProxyMaintenanceIntervalM
		}
		last, err := time.Parse(time.RFC3339, item.SourceLastRefreshAt)
		due := err != nil || now.Sub(last) >= time.Duration(minutes)*time.Minute
		states[sourceID] = sourceState{due: due}
	}
	ids := make([]string, 0)
	for id, state := range states {
		if state.due {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

func (a *App) dueProxySourceIDs(proxies []config.BrowserProxy, intervalM int, now time.Time) []string {
	ids := dueProxySourceIDs(proxies, intervalM, now)
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		seen[id] = struct{}{}
	}
	if a == nil || a.proxySourcePolicyDAO == nil {
		return ids
	}
	policies, err := a.proxySourcePolicyDAO.List()
	if err != nil {
		return ids
	}
	for _, policy := range policies {
		if _, ok := seen[policy.SourceID]; ok {
			continue
		}
		meta, ok := parseProxySourceMeta(policy.SourceMetaJSON)
		if !ok {
			continue
		}
		if due := dueProxySourceIDs([]config.BrowserProxy{meta}, intervalM, now); len(due) > 0 {
			ids = append(ids, policy.SourceID)
		}
	}
	sort.Strings(ids)
	return ids
}

func proxySourceDefinition(sourceID string, catalog []config.BrowserProxy) string {
	items := []config.BrowserProxy{}
	for _, item := range catalog {
		if !strings.EqualFold(item.SourceID, sourceID) {
			continue
		}
		item.LastIPHealthJSON, item.LastProbeMetaJSON, item.LastTestedAt = "", "", ""
		item.LastTestOk, item.LastLatencyMs = false, 0
		item.LaunchStatus, item.LaunchCheckedAt = "", ""
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ProxyId < items[j].ProxyId })
	return mustJSON(items)
}

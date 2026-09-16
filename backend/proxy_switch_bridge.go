package backend

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	xproxy "golang.org/x/net/proxy"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
)

type switchingProxyBridge struct {
	app           *App
	profileID     string
	groupName     string
	mode          string
	interval      time.Duration
	rotateByGroup bool
	fixed         bool
	lastProxyID   string
	proxyURL      string
	controlToken  string

	server   *http.Server
	listener net.Listener

	mu           sync.RWMutex
	switchMu     sync.Mutex
	current      config.BrowserProxy
	hasCurrent   bool
	generation   uint64
	recent       []string
	usedProxyIDs []string
	stopped      chan struct{}
	stopOnce     sync.Once
	rng          *rand.Rand
	activeMu     sync.Mutex
	activeConns  map[net.Conn]uint64
}

func newSwitchingProxyBridge(app *App, profile *BrowserProfile) *switchingProxyBridge {
	intervalM := profile.AutoProxySwitchIntervalM
	if intervalM <= 0 {
		intervalM = 5
	}
	if intervalM > 24*60 {
		intervalM = 24 * 60
	}
	return &switchingProxyBridge{
		app:           app,
		profileID:     strings.TrimSpace(profile.ProfileId),
		groupName:     strings.TrimSpace(profile.AutoProxySwitchGroupName),
		mode:          normalizeProxySwitchMode(profile.AutoProxySwitchMode),
		interval:      time.Duration(intervalM) * time.Minute,
		rotateByGroup: profile.AutoProxySwitchRotateByGroup && strings.TrimSpace(profile.AutoProxySwitchGroupName) == "",
		fixed:         profile.AutoProxySwitchFixed && normalizeProxySwitchMode(profile.AutoProxySwitchMode) == proxySwitchModeManual,
		lastProxyID:   strings.TrimSpace(profile.AutoProxySwitchLastProxyId),
		usedProxyIDs:  normalizeProxyRotationIDs(profile.AutoProxySwitchUsedProxyIds),
		controlToken:  newSwitchProxyControlToken(),
		stopped:       make(chan struct{}),
		rng:           rand.New(rand.NewSource(time.Now().UnixNano())),
		activeConns:   make(map[net.Conn]uint64),
	}
}

func (b *switchingProxyBridge) start() (string, error) {
	if err := b.switchNow(); err != nil {
		return "", err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("启动代理中转端口失败: %w", err)
	}
	b.listener = ln
	b.server = &http.Server{Handler: b}
	go func() {
		if err := b.server.Serve(ln); err != nil && err != http.ErrServerClosed {
			logger.New("ProxySwitch").Error("代理自动切换中转异常退出", logger.F("profile_id", b.profileID), logger.F("error", err.Error()))
		}
	}()
	if b.mode == proxySwitchModeInterval {
		go b.rotationLoop()
	}
	b.proxyURL = "http://" + ln.Addr().String()
	return b.proxyURL, nil
}

func (b *switchingProxyBridge) stop() {
	b.stopOnce.Do(func() {
		close(b.stopped)
		b.closeActiveConnections("代理中转停止")
		if b.server != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = b.server.Shutdown(ctx)
			cancel()
		}
	})
}

func (b *switchingProxyBridge) rotationLoop() {
	ticker := time.NewTicker(b.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if err := b.switchNow(); err != nil {
				logger.New("ProxySwitch").Warn("代理自动切换失败", logger.F("profile_id", b.profileID), logger.F("error", err.Error()))
			}
		case <-b.stopped:
			return
		}
	}
}

func (b *switchingProxyBridge) switchNow() error {
	ctx, cancel := context.WithTimeout(context.Background(), proxyLaunchProbeTimeout)
	defer cancel()
	return b.switchWithContext(ctx)
}
func (b *switchingProxyBridge) switchWithContext(ctx context.Context) error {
	for !b.switchMu.TryLock() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-b.stopped:
			return fmt.Errorf("代理中转已停止")
		case <-time.After(10 * time.Millisecond):
		}
	}
	defer b.switchMu.Unlock()

	switchStarted := time.Now()
	defer func() {
		logger.New("ProxyLaunch").Info("代理池快速连接准备结束",
			logger.F("profile_id", b.profileID), logger.F("group", b.groupName),
			logger.F("duration_ms", time.Since(switchStarted).Milliseconds()))
	}()

	pool := b.poolProxies()
	candidates := pool
	rejected := map[string]bool{}
	var next config.BrowserProxy
	var currentID, currentConfig string
	var cycleUsedProxyIDs []string
	var lastErr error
	ready := false
	for attempt := 0; attempt < proxyLaunchMaxCandidates && ctx.Err() == nil; attempt++ {
		var ok bool
		next, currentID, currentConfig, cycleUsedProxyIDs, ok = b.pickSwitchProxyCandidateExcept(candidates, pool, b.app.proxyPoolHealthMaxAge(), rejected)
		if !ok {
			break
		}
		_, lastErr = b.app.availabilityService().verify(ctx, proxyRouteCandidate{exit: next}, pool)
		if lastErr == nil {
			ready = true
			break
		}
		rejected[strings.ToLower(strings.TrimSpace(next.ProxyId))] = true
	}
	if !ready {
		if ctx.Err() != nil {
			lastErr = ctx.Err()
		}
		if lastErr != nil {
			return fmt.Errorf("代理池快速连接准备失败（最多尝试 %d 个节点）: %w", proxyLaunchMaxCandidates, lastErr)
		}
		if currentID != "" {
			return fmt.Errorf("代理池没有可切换到的其他节点：每次启动或切换都必须与上次节点不同")
		}
		return fmt.Errorf("代理池分组 %q 没有可用候选，请检查配置或稍后重试", b.groupName)
	}

	b.mu.Lock()
	if !b.hasCurrent && b.lastProxyID != "" && currentID == "" {
		currentID = b.lastProxyID
	}
	if b.hasCurrent {
		currentID = b.current.ProxyId
		currentConfig = b.current.ProxyConfig
	}
	b.current = next
	b.hasCurrent = true
	b.lastProxyID = next.ProxyId
	if b.mode == proxySwitchModeManual {
		b.usedProxyIDs = appendProxyRotationID(cycleUsedProxyIDs, next.ProxyId)
	}
	persistedUsedProxyIDs := append([]string{}, b.usedProxyIDs...)
	changed := currentID != "" && (currentID != next.ProxyId || strings.TrimSpace(currentConfig) != strings.TrimSpace(next.ProxyConfig))
	shouldSync := next.ProxyId != "" && (currentID == "" || currentID != next.ProxyId || strings.TrimSpace(currentConfig) != strings.TrimSpace(next.ProxyConfig))
	closeBeforeGeneration := b.generation
	if changed {
		b.generation++
		closeBeforeGeneration = b.generation
	}
	if currentID != "" {
		b.recent = append(b.recent, currentID)
		limit := len(candidates) - 1
		if limit > 20 {
			limit = 20
		}
		if limit < 1 {
			limit = 1
		}
		if len(b.recent) > limit {
			b.recent = b.recent[len(b.recent)-limit:]
		}
	}
	b.mu.Unlock()

	logger.New("ProxySwitch").Info("代理自动切换出口已更新",
		logger.F("profile_id", b.profileID),
		logger.F("proxy_id", next.ProxyId),
		logger.F("proxy_name", next.ProxyName),
		logger.F("group", b.groupName),
		logger.F("mode", b.mode),
		logger.F("cycle_used_count", len(persistedUsedProxyIDs)),
	)
	if changed {
		b.closeConnectionsBefore("代理出口切换", closeBeforeGeneration)
	}
	if shouldSync {
		b.syncCurrentProxyToProfile(next.ProxyId, persistedUsedProxyIDs)
	}
	return nil
}

func (b *switchingProxyBridge) pickSwitchProxyCandidate(candidates []config.BrowserProxy, catalog []config.BrowserProxy, maxAge time.Duration) (config.BrowserProxy, string, string, []string, bool) {
	return b.pickSwitchProxyCandidateExcept(candidates, catalog, maxAge, nil)
}
func (b *switchingProxyBridge) pickSwitchProxyCandidateExcept(candidates []config.BrowserProxy, catalog []config.BrowserProxy, maxAge time.Duration, rejected map[string]bool) (config.BrowserProxy, string, string, []string, bool) {
	if b == nil || len(candidates) == 0 {
		return config.BrowserProxy{}, "", "", nil, false
	}

	b.mu.RLock()
	hasCurrent := b.hasCurrent
	current := b.current
	lastProxyID := b.lastProxyID
	recentItems := append([]string{}, b.recent...)
	usedProxyIDs := append([]string{}, b.usedProxyIDs...)
	b.mu.RUnlock()

	currentID := ""
	currentConfig := ""
	currentForSelection := config.BrowserProxy{}
	hasCurrentForSelection := false
	if hasCurrent {
		currentID = current.ProxyId
		currentConfig = current.ProxyConfig
		currentForSelection = current
		hasCurrentForSelection = true
	} else if lastProxyID != "" {
		for _, item := range catalog {
			if strings.EqualFold(strings.TrimSpace(item.ProxyId), lastProxyID) {
				currentID = item.ProxyId
				currentConfig = item.ProxyConfig
				currentForSelection = item
				hasCurrentForSelection = true
				if b.mode == proxySwitchModeManual && b.fixed && !rejected[strings.ToLower(strings.TrimSpace(item.ProxyId))] && b.app.availabilityService().state(proxyRouteCandidate{exit: item}) != "cooldown" {
					return item, currentID, currentConfig, usedProxyIDs, true
				}
				if b.mode != proxySwitchModeManual && !b.rotateByGroup && !rejected[strings.ToLower(strings.TrimSpace(item.ProxyId))] && b.app.availabilityService().state(proxyRouteCandidate{exit: item}) != "cooldown" {
					return item, currentID, currentConfig, usedProxyIDs, true
				}
				break
			}
		}
	}
	// Keep cycle history against the catalog, but let an unavailable unused
	// node stop blocking a new cycle through the remaining usable nodes.
	remembered := []string{}
	usedSet := proxyRotationIDSet(usedProxyIDs)
	for _, item := range candidates {
		_, wasUsed := usedSet[strings.ToLower(strings.TrimSpace(item.ProxyId))]
		if wasUsed || strings.EqualFold(item.ProxyId, currentID) {
			remembered = appendProxyRotationID(remembered, item.ProxyId)
		}
	}
	rememberedSet := proxyRotationIDSet(remembered)
	usable := make([]config.BrowserProxy, 0, len(candidates))
	hasUnused := false
	for _, item := range candidates {
		key := strings.ToLower(strings.TrimSpace(item.ProxyId))
		if rejected[key] || b.app.availabilityService().state(proxyRouteCandidate{exit: item}) == "cooldown" {
			continue
		}
		usable = append(usable, item)
		if _, used := rememberedSet[key]; !used {
			hasUnused = true
		}
	}
	candidates = usable
	if b.mode == proxySwitchModeManual {
		var ok bool
		candidates, usedProxyIDs, ok = unusedManualCycleCandidates(candidates, usedProxyIDs, currentID)
		if hasUnused {
			usedProxyIDs = remembered
		}
		if !ok {
			return config.BrowserProxy{}, currentID, currentConfig, usedProxyIDs, false
		}
		if b.rotateByGroup && b.groupName == "" {
			candidates = b.pickNextGroupCandidates(candidates, strings.TrimSpace(currentForSelection.GroupName))
		}
	} else {
		if b.rotateByGroup && b.groupName == "" {
			candidates = b.pickNextGroupCandidates(candidates, strings.TrimSpace(currentForSelection.GroupName))
		}
		// 运行中的定时切换不能选回当前节点。
		alternatives := make([]config.BrowserProxy, 0, len(candidates))
		for _, item := range candidates {
			if !strings.EqualFold(strings.TrimSpace(item.ProxyId), strings.TrimSpace(currentID)) {
				alternatives = append(alternatives, item)
			}
		}
		if hasCurrent && len(alternatives) == 0 {
			return config.BrowserProxy{}, currentID, currentConfig, usedProxyIDs, false
		}
		if hasCurrent {
			candidates = alternatives
		}
	}
	// Rotation history is calculated against the complete configured pool,
	// before transient failures or this attempt's exclusions are applied.
	eligible := make([]config.BrowserProxy, 0, len(candidates))
	bestRank := 4
	for _, item := range candidates {
		if rejected[strings.ToLower(strings.TrimSpace(item.ProxyId))] {
			continue
		}
		state := b.app.availabilityService().state(proxyRouteCandidate{exit: item})
		if state == "cooldown" {
			continue
		}
		rank := 2
		if state == "ready" {
			rank = 0
		} else if state == "history" {
			rank = 1
		}
		if rank < bestRank {
			bestRank = rank
			eligible = nil
		}
		if rank == bestRank {
			eligible = append(eligible, item)
		}
	}
	candidates = eligible
	if hasCurrentForSelection && isBrowserProxyKnownFailed(currentForSelection) {
		country := proxyLastKnownCountryCode(currentForSelection)
		sameCountry := make([]config.BrowserProxy, 0)
		for _, item := range candidates {
			if country != "" && proxyLastKnownCountryCode(item) == country {
				sameCountry = append(sameCountry, item)
			}
		}
		if len(sameCountry) > 0 {
			candidates = sameCountry
		}
	}
	if len(candidates) == 0 {
		return config.BrowserProxy{}, currentID, currentConfig, usedProxyIDs, false
	}
	if b.mode == proxySwitchModeManual {
		return candidates[b.rng.Intn(len(candidates))], currentID, currentConfig, usedProxyIDs, true
	}
	filtered := make([]config.BrowserProxy, 0, len(candidates))
	recent := make(map[string]struct{}, len(recentItems)+1)
	if currentID != "" {
		recent[currentID] = struct{}{}
	}
	for _, id := range recentItems {
		recent[id] = struct{}{}
	}
	for _, item := range candidates {
		if _, ok := recent[item.ProxyId]; !ok {
			filtered = append(filtered, item)
		}
	}
	if len(filtered) == 0 && len(candidates) > 1 {
		for _, item := range candidates {
			if item.ProxyId != currentID {
				filtered = append(filtered, item)
			}
		}
	}
	if len(filtered) == 0 {
		filtered = candidates
	}
	return filtered[b.rng.Intn(len(filtered))], currentID, currentConfig, usedProxyIDs, true
}

func unusedManualCycleCandidates(candidates []config.BrowserProxy, usedProxyIDs []string, currentProxyID string) ([]config.BrowserProxy, []string, bool) {
	if len(candidates) == 0 {
		return nil, nil, false
	}

	candidateIDs := make(map[string]struct{}, len(candidates))
	for _, item := range candidates {
		if id := strings.ToLower(strings.TrimSpace(item.ProxyId)); id != "" {
			candidateIDs[id] = struct{}{}
		}
	}
	used := make([]string, 0, len(usedProxyIDs)+1)
	usedSet := make(map[string]struct{}, len(usedProxyIDs)+1)
	for _, id := range normalizeProxyRotationIDs(usedProxyIDs) {
		key := strings.ToLower(id)
		if _, exists := candidateIDs[key]; !exists {
			continue
		}
		if _, duplicate := usedSet[key]; duplicate {
			continue
		}
		usedSet[key] = struct{}{}
		used = append(used, id)
	}
	currentKey := strings.ToLower(strings.TrimSpace(currentProxyID))
	if _, currentInPool := candidateIDs[currentKey]; currentKey != "" && currentInPool {
		if _, alreadyUsed := usedSet[currentKey]; !alreadyUsed {
			usedSet[currentKey] = struct{}{}
			used = append(used, strings.TrimSpace(currentProxyID))
		}
	}

	unused := make([]config.BrowserProxy, 0, len(candidates))
	for _, item := range candidates {
		if _, alreadyUsed := usedSet[strings.ToLower(strings.TrimSpace(item.ProxyId))]; !alreadyUsed {
			unused = append(unused, item)
		}
	}
	if len(unused) > 0 {
		return unused, used, true
	}

	// 所有可用节点都完成过一轮后才清空历史。新一轮首个节点仍避开
	// 上一轮最后节点，防止轮次边界出现连续相同出口。
	unused = unused[:0]
	for _, item := range candidates {
		if currentKey == "" || !strings.EqualFold(strings.TrimSpace(item.ProxyId), strings.TrimSpace(currentProxyID)) {
			unused = append(unused, item)
		}
	}
	if len(unused) == 0 {
		return nil, nil, false
	}
	return unused, []string{}, true
}

func normalizeProxyRotationIDs(ids []string) []string {
	result := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		key := strings.ToLower(id)
		if key == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, id)
	}
	return result
}

func appendProxyRotationID(ids []string, proxyID string) []string {
	return normalizeProxyRotationIDs(append(append([]string{}, ids...), proxyID))
}

func proxyRotationIDSet(ids []string) map[string]struct{} {
	result := make(map[string]struct{}, len(ids))
	for _, id := range normalizeProxyRotationIDs(ids) {
		result[strings.ToLower(id)] = struct{}{}
	}
	return result
}

func sameProxyRotationIDs(left, right []string) bool {
	left = normalizeProxyRotationIDs(left)
	right = normalizeProxyRotationIDs(right)
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if !strings.EqualFold(left[i], right[i]) {
			return false
		}
	}
	return true
}

func (b *switchingProxyBridge) pickNextGroupCandidates(candidates []config.BrowserProxy, currentGroup string) []config.BrowserProxy {
	if b == nil || len(candidates) == 0 {
		return candidates
	}
	grouped := make(map[string][]config.BrowserProxy)
	groups := make([]string, 0)
	for _, item := range candidates {
		group := strings.TrimSpace(item.GroupName)
		if group == "" {
			continue
		}
		if _, ok := grouped[group]; !ok {
			groups = append(groups, group)
		}
		grouped[group] = append(grouped[group], item)
	}
	if len(groups) == 0 {
		return candidates
	}
	availableGroups := groups
	if currentGroup != "" && len(groups) > 1 {
		availableGroups = make([]string, 0, len(groups)-1)
		for _, group := range groups {
			if group != currentGroup {
				availableGroups = append(availableGroups, group)
			}
		}
	}
	if len(availableGroups) == 0 {
		availableGroups = groups
	}
	nextGroup := availableGroups[b.rng.Intn(len(availableGroups))]
	return grouped[nextGroup]
}

func (b *switchingProxyBridge) poolProxies() []config.BrowserProxy {
	proxies := b.app.getLatestProxies()
	items := make([]config.BrowserProxy, 0, len(proxies))
	for _, item := range proxies {
		if strings.TrimSpace(item.ProxyId) == "" || strings.TrimSpace(item.ProxyConfig) == "" {
			continue
		}
		if isLocalBrowserProxy(item) || isDirectBrowserProxy(item) {
			continue
		}
		if b.groupName != "" && item.GroupName != b.groupName {
			continue
		}
		items = append(items, item)
	}
	return items
}

func freshHealthyProxyCandidates(proxies []config.BrowserProxy, now time.Time, maxAge time.Duration) []config.BrowserProxy {
	items := make([]config.BrowserProxy, 0, len(proxies))
	for _, item := range proxies {
		if browserProxyHasFreshSuccessfulHealth(BrowserProxy(item), now, maxAge) {
			items = append(items, item)
		}
	}
	return items
}

// lastHealthyProxyCandidates 在启动健康补测超时降级时使用：筛选「最近一次
// IP 健康通过且未明确标记失败」的节点，不要求新鲜度。它只用于超时降级路径，
// 正常运行仍走 freshHealthyProxyCandidates。
func lastHealthyProxyCandidates(proxies []config.BrowserProxy, now time.Time) []config.BrowserProxy {
	items := make([]config.BrowserProxy, 0, len(proxies))
	for _, item := range proxies {
		if isBrowserProxyKnownFailed(BrowserProxy(item)) {
			continue
		}
		if health, ok := parseProxyIPHealth(item.LastIPHealthJSON); ok && health.Ok {
			items = append(items, item)
		}
	}
	return items
}

func (b *switchingProxyBridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !r.URL.IsAbs() && r.URL.Path == switchProxyControlPath {
		b.handleSwitchProxyControl(w, r)
		return
	}
	if r.Method == http.MethodConnect {
		b.handleConnect(w, r)
		return
	}
	b.handleHTTP(w, r)
}

func (b *switchingProxyBridge) handleSwitchProxyControl(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(switchProxyControlResponse{OK: false, Error: "method not allowed"})
		return
	}
	if strings.TrimSpace(b.controlToken) == "" || r.Header.Get(switchProxyControlTokenHeader) != b.controlToken {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(switchProxyControlResponse{OK: false, Error: "forbidden"})
		return
	}
	if err := b.switchNow(); err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(switchProxyControlResponse{OK: false, Error: err.Error()})
		return
	}
	b.mu.RLock()
	current := b.current
	hasCurrent := b.hasCurrent
	b.mu.RUnlock()
	resp := switchProxyControlResponse{OK: true}
	if hasCurrent {
		resp.ProxyID = current.ProxyId
		resp.ProxyName = current.ProxyName
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func (b *switchingProxyBridge) handleConnect(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	dst, err := b.dialTarget(ctx, r.Host)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		_ = dst.Close()
		http.Error(w, "hijacking not supported", http.StatusInternalServerError)
		return
	}
	client, _, err := hj.Hijack()
	if err != nil {
		_ = dst.Close()
		return
	}
	_, _ = client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
	go tunnel(dst, client)
	go tunnel(client, dst)
}

func (b *switchingProxyBridge) handleHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	setupTimer := time.AfterFunc(proxyLaunchProbeTimeout, cancel)
	defer setupTimer.Stop()
	r = r.Clone(ctx)
	resp, release, err := b.roundTripHTTP(r)
	if err != nil && b.canFailoverOnRequestError() && shouldRetryProxyRequest(r) {
		firstErr := err
		if switchErr := b.switchWithContext(ctx); switchErr == nil {
			if r.Body != nil && r.Body != http.NoBody {
				r.Body, err = r.GetBody()
				if err != nil {
					http.Error(w, err.Error(), http.StatusBadGateway)
					return
				}
			}
			resp, release, err = b.roundTripHTTP(r)
			if err != nil {
				err = fmt.Errorf("%v; 切换后仍失败: %w", firstErr, err)
			}
		}
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	setupTimer.Stop()
	defer release()
	defer resp.Body.Close()
	copyHeader(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (b *switchingProxyBridge) dialTarget(ctx context.Context, target string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, proxyLaunchProbeTimeout)
	defer cancel()
	conn, err := b.dialTargetOnce(ctx, target)
	if err == nil {
		return conn, nil
	}

	firstErr := err
	if !b.canFailoverOnRequestError() {
		return nil, firstErr
	}
	if switchErr := b.switchWithContext(ctx); switchErr != nil {
		return nil, firstErr
	}
	conn, err = b.dialTargetOnce(ctx, target)
	if err != nil {
		return nil, fmt.Errorf("%v; 切换后仍失败: %w", firstErr, err)
	}
	return conn, nil
}

func (b *switchingProxyBridge) dialTargetOnce(ctx context.Context, target string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, proxyQuickProbeTimeout)
	defer cancel()
	upstream, generation, release, err := b.effectiveProxyURLContext(ctx)
	if err != nil {
		return nil, err
	}
	if upstream == "" {
		var d net.Dialer
		conn, err := d.DialContext(ctx, "tcp", target)
		if err != nil {
			release()
			return nil, err
		}
		return b.trackConn(newReleaseOnCloseConn(conn, release), generation), nil
	}
	u, err := url.Parse(upstream)
	if err != nil {
		release()
		return nil, err
	}
	var conn net.Conn
	switch strings.ToLower(u.Scheme) {
	case "socks5":
		conn, err = socksDialContext(u)(ctx, "tcp", target)
	case "http", "https":
		conn, err = dialHTTPProxyConnect(ctx, u, target)
	default:
		release()
		return nil, fmt.Errorf("不支持的中转上游协议: %s", u.Scheme)
	}
	if err != nil {
		release()
		return nil, err
	}
	return b.trackConn(newReleaseOnCloseConn(conn, release), generation), nil
}

func (b *switchingProxyBridge) roundTripHTTP(r *http.Request) (*http.Response, func(), error) {
	ctx, cancel := context.WithCancel(r.Context())
	timer := time.AfterFunc(proxyQuickProbeTimeout, cancel)
	keep := false
	defer func() {
		timer.Stop()
		if !keep {
			cancel()
		}
	}()
	upstream, _, release, err := b.effectiveProxyURLContext(ctx)
	if err != nil {
		return nil, nil, err
	}
	transport := &http.Transport{
		DisableKeepAlives: true,
	}
	if upstream != "" {
		u, err := url.Parse(upstream)
		if err != nil {
			release()
			return nil, nil, err
		}
		switch strings.ToLower(u.Scheme) {
		case "http", "https":
			transport.Proxy = http.ProxyURL(u)
		case "socks5":
			transport.Proxy = nil
			transport.DialContext = socksDialContext(u)
		}
	}
	req := r.Clone(ctx)
	req.RequestURI = ""
	removeHopHeaders(req.Header)
	resp, err := transport.RoundTrip(req)
	if err != nil {
		release()
		return nil, nil, err
	}
	if !timer.Stop() || ctx.Err() != nil {
		resp.Body.Close()
		release()
		return nil, nil, context.DeadlineExceeded
	}
	keep = true
	return resp, func() { cancel(); transport.CloseIdleConnections(); release() }, nil
}

func (b *switchingProxyBridge) effectiveProxyURL() (string, uint64, func(), error) {
	return b.effectiveProxyURLContext(context.Background())
}
func (b *switchingProxyBridge) effectiveProxyURLContext(ctx context.Context) (string, uint64, func(), error) {
	b.mu.RLock()
	current := b.current
	hasCurrent := b.hasCurrent
	generation := b.generation
	b.mu.RUnlock()
	if !hasCurrent {
		if err := b.switchWithContext(ctx); err != nil {
			return "", 0, nil, err
		}
		b.mu.RLock()
		current = b.current
		generation = b.generation
		b.mu.RUnlock()
	}
	proxies := b.app.getLatestProxies()
	upstream, release, err := NewProxyChainService(b.app).ResolveProxyUpstreamWithProxiesContext(ctx, current, proxies)
	if err != nil {
		return "", generation, nil, err
	}
	return upstream, generation, release, nil
}

func (b *switchingProxyBridge) canFailoverOnRequestError() bool {
	return b != nil && b.mode == proxySwitchModeInterval
}

func (b *switchingProxyBridge) syncCurrentProxyToProfile(proxyID string, usedProxyIDs []string) {
	if b == nil || b.app == nil || strings.TrimSpace(proxyID) == "" {
		return
	}
	b.app.updateProfileSwitchRotationState(b.profileID, proxyID, usedProxyIDs)
}

func (b *switchingProxyBridge) trackConn(conn net.Conn, generation uint64) net.Conn {
	if b == nil || conn == nil {
		return conn
	}
	tracked := &trackedSwitchConn{Conn: conn, bridge: b}
	b.activeMu.Lock()
	if b.activeConns == nil {
		b.activeConns = make(map[net.Conn]uint64)
	}
	b.activeConns[tracked] = generation
	b.activeMu.Unlock()
	return tracked
}

func (b *switchingProxyBridge) untrackConn(conn net.Conn) {
	if b == nil || conn == nil {
		return
	}
	b.activeMu.Lock()
	delete(b.activeConns, conn)
	b.activeMu.Unlock()
}

func (b *switchingProxyBridge) closeConnectionsBefore(reason string, generation uint64) {
	if b == nil {
		return
	}
	b.activeMu.Lock()
	conns := make([]net.Conn, 0, len(b.activeConns))
	for conn, connGeneration := range b.activeConns {
		if connGeneration < generation {
			conns = append(conns, conn)
		}
	}
	b.activeMu.Unlock()

	b.closeConnections(reason, conns)
}

func (b *switchingProxyBridge) closeActiveConnections(reason string) {
	if b == nil {
		return
	}
	b.activeMu.Lock()
	conns := make([]net.Conn, 0, len(b.activeConns))
	for conn := range b.activeConns {
		conns = append(conns, conn)
	}
	b.activeMu.Unlock()

	b.closeConnections(reason, conns)
}

func (b *switchingProxyBridge) closeConnections(reason string, conns []net.Conn) {
	if len(conns) == 0 {
		return
	}
	log := logger.New("ProxySwitch")
	log.Info("关闭旧代理连接", logger.F("profile_id", b.profileID), logger.F("reason", reason), logger.F("count", len(conns)))
	for _, conn := range conns {
		_ = conn.Close()
	}
}

type trackedSwitchConn struct {
	net.Conn
	bridge *switchingProxyBridge
	once   sync.Once
}

func (c *trackedSwitchConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() {
		if c.bridge != nil {
			c.bridge.untrackConn(c)
		}
	})
	return err
}

type releaseOnCloseConn struct {
	net.Conn
	release func()
	once    sync.Once
}

func newReleaseOnCloseConn(conn net.Conn, release func()) net.Conn {
	if conn == nil || release == nil {
		return conn
	}
	return &releaseOnCloseConn{Conn: conn, release: release}
}

func (c *releaseOnCloseConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(c.release)
	return err
}

func socksDialContext(u *url.URL) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		var auth *xproxy.Auth
		if u.User != nil {
			auth = &xproxy.Auth{User: u.User.Username()}
			auth.Password, _ = u.User.Password()
		}
		dialer, err := xproxy.SOCKS5(network, u.Host, auth, xproxy.Direct)
		if err != nil {
			return nil, err
		}
		type contextDialer interface {
			DialContext(context.Context, string, string) (net.Conn, error)
		}
		if cd, ok := dialer.(contextDialer); ok {
			return cd.DialContext(ctx, network, address)
		}
		return nil, fmt.Errorf("SOCKS5 拨号器不支持取消")
	}
}

func dialHTTPProxyConnect(ctx context.Context, u *url.URL, target string) (net.Conn, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return nil, err
	}
	// The HTTP CONNECT handshake (including HTTPS proxy TLS) must honor the
	// caller's deadline; DialContext only bounds TCP establishment.
	rawConn := conn
	stopCancel := context.AfterFunc(ctx, func() { _ = rawConn.Close() })
	defer stopCancel()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
		defer conn.SetDeadline(time.Time{})
	}
	if strings.EqualFold(u.Scheme, "https") {
		conn = tls.Client(conn, &tls.Config{ServerName: u.Hostname()})
	}
	req := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Opaque: target},
		Host:   target,
		Header: make(http.Header),
	}
	if u.User != nil {
		pass, _ := u.User.Password()
		req.Header.Set("Proxy-Authorization", "Basic "+basicAuth(u.User.Username(), pass))
	}
	if err := req.Write(conn); err != nil {
		_ = conn.Close()
		return nil, err
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		_ = conn.Close()
		return nil, fmt.Errorf("上游 HTTP 代理 CONNECT 失败: %s", resp.Status)
	}
	return conn, nil
}

func basicAuth(username, password string) string {
	auth := username + ":" + password
	return base64.StdEncoding.EncodeToString([]byte(auth))
}

func tunnel(dst io.WriteCloser, src io.ReadCloser) {
	defer dst.Close()
	defer src.Close()
	_, _ = io.Copy(dst, src)
}

func removeHopHeaders(h http.Header) {
	for _, key := range []string{"Proxy-Connection", "Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade"} {
		h.Del(key)
	}
}

func copyHeader(dst, src http.Header) {
	for k, vv := range src {
		for _, v := range vv {
			dst.Add(k, v)
		}
	}
}

func shouldRetryProxyRequest(r *http.Request) bool {
	if r == nil || (r.Body != nil && r.Body != http.NoBody && r.GetBody == nil) {
		return false
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}

const (
	proxySwitchModeInterval = "interval"
	proxySwitchModeManual   = "manual"
)

func normalizeProxySwitchMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case proxySwitchModeManual:
		return proxySwitchModeManual
	default:
		return proxySwitchModeInterval
	}
}

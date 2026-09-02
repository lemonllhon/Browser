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
	// degradedStartup 标记本次启动因健康补测超时而降级使用「最近一次健康通过节点」。
	degradedStartup bool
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
	b.switchMu.Lock()
	defer b.switchMu.Unlock()

	switchStarted := time.Now()
	defer func() {
		logger.New("ProxyLaunch").Info("代理池切换启动健康准备结束",
			logger.F("profile_id", b.profileID), logger.F("group", b.groupName),
			logger.F("duration_ms", time.Since(switchStarted).Milliseconds()),
			logger.F("degraded", b.degradedStartup))
	}()

	pool := b.poolProxies()
	probeCtx, probeCancel := context.WithTimeout(context.Background(), proxyLaunchProbeTimeout)
	b.app.probeProxyPoolCandidatesWithContext(probeCtx, pool, pool)
	probeCancel()
	pool = b.poolProxies()
	maxAge := b.app.proxyPoolHealthMaxAge()
	candidates := freshHealthyProxyCandidates(pool, time.Now(), maxAge)
	if len(candidates) == 0 && probeCtx.Err() != nil {
		logger.New("ProxyLaunch").Warn("代理池切换启动健康补测超时，降级使用最近一次健康通过节点",
			logger.F("profile_id", b.profileID), logger.F("group", b.groupName))
		candidates = lastHealthyProxyCandidates(pool, time.Now())
		b.degradedStartup = true
	}
	if len(candidates) == 0 {
		return fmt.Errorf("代理池分组 %q 没有在当前维护周期内健康检测成功的代理", b.groupName)
	}

	next, currentID, currentConfig, cycleUsedProxyIDs, ok := b.pickSwitchProxyCandidate(candidates, pool, maxAge)
	if !ok {
		if strings.TrimSpace(currentID) != "" {
			return fmt.Errorf("代理池没有可切换到的其他节点：每次启动或切换都必须与上次节点不同")
		}
		return fmt.Errorf("代理池分组 %q 没有在当前维护周期内健康检测成功的代理", b.groupName)
	}
	next = b.ensureSwitchProxyReady(next, candidates, currentID, cycleUsedProxyIDs)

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
				if b.mode == proxySwitchModeManual && b.fixed && browserProxyHasFreshSuccessfulHealth(BrowserProxy(item), time.Now(), maxAge) {
					return item, currentID, currentConfig, usedProxyIDs, true
				}
				if b.mode != proxySwitchModeManual && !b.rotateByGroup && browserProxyHasFreshSuccessfulHealth(BrowserProxy(item), time.Now(), maxAge) {
					return item, currentID, currentConfig, usedProxyIDs, true
				}
				break
			}
		}
	}
	if b.mode == proxySwitchModeManual {
		var ok bool
		candidates, usedProxyIDs, ok = unusedManualCycleCandidates(candidates, usedProxyIDs, currentID)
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
	candidates = chooseSwitchProxyCandidates(candidates, currentForSelection, hasCurrentForSelection, maxAge)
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

func (b *switchingProxyBridge) ensureSwitchProxyReady(next config.BrowserProxy, candidates []config.BrowserProxy, avoidProxyID string, usedProxyIDs []string) config.BrowserProxy {
	if b == nil || b.app == nil || strings.TrimSpace(next.ProxyId) == "" || isDirectBrowserProxy(BrowserProxy(next)) {
		return next
	}
	if !isBrowserProxyKnownFailed(BrowserProxy(next)) {
		return next
	}

	attempted := map[string]struct{}{strings.TrimSpace(next.ProxyId): {}}
	used := proxyRotationIDSet(usedProxyIDs)
	current := next
	for len(attempted) < len(candidates) {
		remaining := make([]config.BrowserProxy, 0, len(candidates)-len(attempted))
		for _, item := range candidates {
			proxyID := strings.TrimSpace(item.ProxyId)
			if proxyID == "" {
				continue
			}
			if strings.EqualFold(proxyID, strings.TrimSpace(avoidProxyID)) {
				continue
			}
			if _, alreadyUsed := used[strings.ToLower(proxyID)]; alreadyUsed {
				continue
			}
			if _, ok := attempted[proxyID]; ok {
				continue
			}
			if isBrowserProxyKnownFailed(BrowserProxy(item)) {
				continue
			}
			remaining = append(remaining, item)
		}
		if len(remaining) == 0 {
			break
		}
		ordered := chooseSwitchProxyCandidates(remaining, current, true, b.app.proxyPoolHealthMaxAge())
		candidate := ordered[b.rng.Intn(len(ordered))]
		attempted[strings.TrimSpace(candidate.ProxyId)] = struct{}{}
		current = candidate
		if !isBrowserProxyKnownFailed(BrowserProxy(current)) {
			logger.New("ProxySwitch").Warn("代理池节点缓存标记失败，已降级切换候选",
				logger.F("profile_id", b.profileID),
				logger.F("failed_proxy_id", next.ProxyId),
				logger.F("fallback_proxy_id", current.ProxyId),
			)
			return current
		}
	}
	return next
}

func unusedManualCycleCandidates(candidates []config.BrowserProxy, usedProxyIDs []string, currentProxyID string) ([]config.BrowserProxy, []string, bool) {
	if len(candidates) == 0 {
		return nil, nil, false
	}

	// 已明确失败的节点不参与本轮；如果所有节点都被标记失败，则保留原
	// 候选交给现有连接逻辑处理，避免旧缓存状态把整个代理池永久锁死。
	usable := make([]config.BrowserProxy, 0, len(candidates))
	for _, item := range candidates {
		if !isBrowserProxyKnownFailed(BrowserProxy(item)) {
			usable = append(usable, item)
		}
	}
	if len(usable) > 0 {
		candidates = usable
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

func (b *switchingProxyBridge) candidateProxies() []config.BrowserProxy {
	return freshHealthyProxyCandidates(b.poolProxies(), time.Now(), b.app.proxyPoolHealthMaxAge())
}

func (b *switchingProxyBridge) poolProxies() []config.BrowserProxy {
	proxies := b.app.getLatestProxies()
	items := make([]config.BrowserProxy, 0, len(proxies))
	for _, item := range proxies {
		if strings.TrimSpace(item.ProxyId) == "" || strings.TrimSpace(item.ProxyConfig) == "" {
			continue
		}
		if strings.EqualFold(item.ProxyId, "__direct__") || strings.EqualFold(strings.TrimSpace(item.ProxyConfig), "direct://") {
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
	resp, release, err := b.roundTripHTTP(r)
	if err != nil && b.canFailoverOnRequestError() && shouldRetryProxyRequest(r) {
		firstErr := err
		if switchErr := b.switchNow(); switchErr == nil {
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
	defer release()
	defer resp.Body.Close()
	copyHeader(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (b *switchingProxyBridge) dialTarget(ctx context.Context, target string) (net.Conn, error) {
	conn, err := b.dialTargetOnce(ctx, target)
	if err == nil {
		return conn, nil
	}

	firstErr := err
	if !b.canFailoverOnRequestError() {
		return nil, firstErr
	}
	if switchErr := b.switchNow(); switchErr != nil {
		return nil, firstErr
	}
	conn, err = b.dialTargetOnce(ctx, target)
	if err != nil {
		return nil, fmt.Errorf("%v; 切换后仍失败: %w", firstErr, err)
	}
	return conn, nil
}

func (b *switchingProxyBridge) dialTargetOnce(ctx context.Context, target string) (net.Conn, error) {
	upstream, generation, release, err := b.effectiveProxyURL()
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
	upstream, _, release, err := b.effectiveProxyURL()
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
	req := r.Clone(r.Context())
	req.RequestURI = ""
	removeHopHeaders(req.Header)
	resp, err := transport.RoundTrip(req)
	if err != nil {
		release()
		return nil, nil, err
	}
	return resp, release, nil
}

func (b *switchingProxyBridge) effectiveProxyURL() (string, uint64, func(), error) {
	b.mu.RLock()
	current := b.current
	hasCurrent := b.hasCurrent
	generation := b.generation
	b.mu.RUnlock()
	if !hasCurrent {
		if err := b.switchNow(); err != nil {
			return "", 0, nil, err
		}
		b.mu.RLock()
		current = b.current
		generation = b.generation
		b.mu.RUnlock()
	}
	proxies := b.app.getLatestProxies()
	upstream, release, err := b.app.resolveProxyUpstreamWithProxies(current, proxies)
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
		done := make(chan struct{})
		var conn net.Conn
		var dialErr error
		go func() {
			conn, dialErr = dialer.Dial(network, address)
			close(done)
		}()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-done:
			return conn, dialErr
		}
	}
}

func dialHTTPProxyConnect(ctx context.Context, u *url.URL, target string) (net.Conn, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return nil, err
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
	if r == nil {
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

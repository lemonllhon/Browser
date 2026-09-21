package backend

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
)

// proxyRoutingBridge exposes one local HTTP proxy per browser instance. The
// browser has a single proxy endpoint; this bridge makes the per-domain route
// decision before dialing the selected upstream node.
type proxyRoutingBridge struct {
	app       *App
	profileID string
	routeID   string
	route     BrowserProxyRoute

	server    *http.Server
	listener  net.Listener
	stopOnce  sync.Once
	outcomeMu sync.Mutex
	failures  map[string]time.Time
}

type proxyRouteSelection struct {
	targetType string
	primary    BrowserProxy
	candidates []proxyRouteCandidate
}

type proxyRouteCandidate struct {
	exit    BrowserProxy
	front   BrowserProxy
	chained bool
}

func newProxyRoutingBridge(app *App, profile *BrowserProfile, route BrowserProxyRoute) *proxyRoutingBridge {
	profileID := ""
	if profile != nil {
		profileID = strings.TrimSpace(profile.ProfileId)
	}
	return &proxyRoutingBridge{
		app:       app,
		profileID: profileID,
		routeID:   strings.TrimSpace(route.RouteId),
		route:     route,
	}
}

func (b *proxyRoutingBridge) start() (string, error) {
	if b == nil || b.app == nil {
		return "", fmt.Errorf("代理路由中转未初始化")
	}
	route, err := b.currentRoute()
	if err != nil {
		return "", err
	}
	if normalizeProxyRouteMode(route.Mode) != proxyRouteModeSplit || normalizeProxyRouteTargetType(route.DefaultTargetType) != proxyRouteTargetDirect {
		if _, err := b.selectRoute(""); err != nil {
			return "", err
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("启动代理路由中转端口失败: %w", err)
	}
	b.listener = ln
	b.server = &http.Server{Handler: b}
	go func() {
		if err := b.server.Serve(ln); err != nil && err != http.ErrServerClosed {
			logger.New("ProxyRoute").Error("代理路由中转异常退出", logger.F("profile_id", b.profileID), logger.F("error", err.Error()))
		}
	}()
	return "http://" + ln.Addr().String(), nil
}

func (b *proxyRoutingBridge) stop() {
	if b == nil {
		return
	}
	b.stopOnce.Do(func() {
		if b.server == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = b.server.Shutdown(ctx)
		cancel()
	})
}

func (b *proxyRoutingBridge) currentRoute() (BrowserProxyRoute, error) {
	if b == nil || b.app == nil {
		return BrowserProxyRoute{}, fmt.Errorf("代理路由中转未初始化")
	}
	if route, ok := b.app.BrowserProxyRouteGet(b.routeID); ok {
		if !route.Enabled {
			return BrowserProxyRoute{}, fmt.Errorf("代理路由已禁用: %s", route.RouteName)
		}
		return route, nil
	}
	return BrowserProxyRoute{}, fmt.Errorf("代理路由不存在或已禁用: %s", b.routeID)
}

func (b *proxyRoutingBridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		b.handleConnect(w, r)
		return
	}
	b.handleHTTP(w, r)
}

func (b *proxyRoutingBridge) handleConnect(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), proxyLaunchProbeTimeout)
	defer cancel()
	target := proxyRouteConnectTarget(r)
	selection, err := b.selectRoute(proxyRouteHost(target))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	selection.candidates = b.requestCandidates(target, selection.candidates)
	var dst net.Conn
	var lastErr error
	firstCandidateIndex := -1
	for index, candidate := range selection.candidates {
		dst, err = b.dialTarget(ctx, target, candidate)
		if err == nil {
			firstCandidateIndex = index
			break
		}
		lastErr = err
		b.markCandidateFailed(candidate, target, err)
	}
	if dst == nil {
		if lastErr == nil {
			lastErr = fmt.Errorf("没有可用的代理节点")
		}
		http.Error(w, lastErr.Error(), http.StatusBadGateway)
		return
	}

	hj, ok := w.(http.Hijacker)
	if !ok {
		_ = dst.Close()
		http.Error(w, "hijacking not supported", http.StatusInternalServerError)
		return
	}
	client, buffered, err := hj.Hijack()
	if err != nil {
		_ = dst.Close()
		return
	}
	_, _ = client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))

	clientReader := io.Reader(client)
	if buffered != nil && buffered.Reader != nil {
		clientReader = buffered.Reader
	}
	preface, looksLikeTLS, prefaceErr := readProxyRouteTLSRecordContext(ctx, client, clientReader)
	if !looksLikeTLS {
		_ = client.SetDeadline(time.Time{})
		_ = dst.SetDeadline(time.Time{})
		if len(preface) > 0 {
			if _, err := dst.Write(preface); err != nil {
				_ = dst.Close()
				_ = client.Close()
				return
			}
		}
		if prefaceErr != nil && len(preface) == 0 {
			_ = dst.Close()
			_ = client.Close()
			return
		}
		go tunnel(dst, &proxyRouteBufferedReadConn{Conn: client, Reader: clientReader})
		go tunnel(client, dst)
		return
	}

	var serverPreface []byte
	for index := firstCandidateIndex; index < len(selection.candidates); index++ {
		candidate := selection.candidates[index]
		candidateConn := dst
		if index != firstCandidateIndex {
			candidateConn, err = b.dialTarget(ctx, target, candidate)
			if err != nil {
				lastErr = err
				b.markCandidateFailed(candidate, target, err)
				continue
			}
		}
		serverPreface, err = proxyRouteTLSProbeContext(ctx, candidateConn, preface)
		if err == nil {
			dst = candidateConn
			b.markCandidateSucceeded(candidate, target)
			break
		}
		lastErr = err
		_ = candidateConn.Close()
		b.markCandidateFailed(candidate, target, err)
		dst = nil
	}
	if dst == nil {
		_ = client.Close()
		if lastErr == nil {
			lastErr = fmt.Errorf("代理节点在 TLS 握手阶段均不可用")
		}
		return
	}
	if _, err := client.Write(serverPreface); err != nil {
		_ = dst.Close()
		_ = client.Close()
		return
	}
	_ = client.SetDeadline(time.Time{})
	_ = dst.SetDeadline(time.Time{})
	go tunnel(dst, &proxyRouteBufferedReadConn{Conn: client, Reader: clientReader})
	go tunnel(client, dst)
}

func (b *proxyRoutingBridge) handleHTTP(w http.ResponseWriter, r *http.Request) {
	host := strings.TrimSpace(r.Host)
	requestTarget := host
	if r.URL != nil && r.URL.Hostname() != "" {
		host = r.URL.Host
		requestTarget = r.URL.String()
	} else if r.URL != nil && strings.TrimSpace(r.URL.Opaque) != "" {
		// Go stores the authority-form target of CONNECT-like requests in
		// URL.Opaque in a few proxy/client combinations.  Treat it as the
		// destination instead of accidentally using the route default.
		host = r.URL.Opaque
		requestTarget = r.URL.Opaque
	} else if r.URL != nil {
		requestTarget = strings.TrimSpace(host) + r.URL.RequestURI()
	}
	selection, err := b.selectRoute(requestTarget)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	selection.candidates = b.requestCandidates(requestTarget, selection.candidates)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	setupTimer := time.AfterFunc(proxyLaunchProbeTimeout, cancel)
	defer setupTimer.Stop()
	r = r.Clone(ctx)
	var resp *http.Response
	var lastErr error
	for index, candidate := range selection.candidates {
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			break
		}
		if index > 0 {
			if !shouldRetryProxyRequest(r) {
				break
			}
			if r.Body != nil && r.Body != http.NoBody {
				r.Body, err = r.GetBody()
				if err != nil {
					lastErr = err
					break
				}
			}
		}
		resp, err = b.roundTripHTTP(r, candidate)
		if err == nil {
			b.markCandidateSucceeded(candidate, requestTarget)
			break
		}
		lastErr = err
		b.markCandidateFailed(candidate, requestTarget, err)
	}
	if resp == nil {
		if lastErr == nil {
			lastErr = fmt.Errorf("没有可用的代理节点")
		}
		http.Error(w, lastErr.Error(), http.StatusBadGateway)
		return
	}
	setupTimer.Stop()
	defer resp.Body.Close()
	copyHeader(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (b *proxyRoutingBridge) selectRoute(host string) (proxyRouteSelection, error) {
	route, err := b.currentRoute()
	if err != nil {
		return proxyRouteSelection{}, err
	}
	return b.selectRouteWithProxies(route, host, b.app.getLatestProxies())
}

func (b *proxyRoutingBridge) selectRouteWithProxies(route BrowserProxyRoute, host string, proxies []BrowserProxy) (proxyRouteSelection, error) {
	mode := normalizeProxyRouteMode(route.Mode)
	if mode == proxyRouteModeChain {
		return b.selectChainedRoute(route, proxies)
	}
	selection, err := b.selectSplitRoute(route, host, proxies)
	if err != nil || mode != proxyRouteModeHybrid || selection.targetType == proxyRouteTargetDirect {
		return selection, err
	}
	excludeIDs := make([]string, 0, len(selection.candidates))
	for _, candidate := range selection.candidates {
		excludeIDs = append(excludeIDs, candidate.exit.ProxyId)
	}
	fronts, err := b.selectFrontCandidates(route.Chain, proxies, excludeIDs...)
	if err != nil {
		return proxyRouteSelection{}, err
	}
	return buildHybridRouteSelection(selection, fronts), nil
}

func buildHybridRouteSelection(selection proxyRouteSelection, fronts []BrowserProxy) proxyRouteSelection {
	combined := make([]proxyRouteCandidate, 0, len(selection.candidates)*len(fronts))
	// Preserve the route target priority: exhaust all healthy front candidates
	// for the preferred final exit before falling back to another split target.
	for _, finalCandidate := range selection.candidates {
		for _, front := range fronts {
			combined = append(combined, proxyRouteCandidate{exit: finalCandidate.exit, front: front, chained: true})
		}
	}
	selection.targetType = proxyRouteModeHybrid
	selection.candidates = combined
	return selection
}

func (b *proxyRoutingBridge) selectSplitRoute(route BrowserProxyRoute, host string, proxies []BrowserProxy) (proxyRouteSelection, error) {
	targetType := normalizeProxyRouteTargetType(route.DefaultTargetType)
	proxyIDs := normalizeProxyRouteProxyIDs([]string{route.DefaultProxyId})
	country := route.DefaultCountry
	fallbackCountry := ""
	if rule := selectProxyRouteRule(route.Rules, host); rule != nil {
		targetType = normalizeProxyRouteTargetType(rule.TargetType)
		proxyIDs = normalizeProxyRouteProxyIDs(rule.ProxyIds)
		if len(proxyIDs) == 0 && strings.TrimSpace(rule.ProxyId) != "" {
			proxyIDs = []string{strings.TrimSpace(rule.ProxyId)}
		}
		country = rule.Country
		fallbackCountry = rule.FallbackCountry
	} else if targetType == proxyRouteTargetProxyID {
		fallbackCountry = route.DefaultFallbackCountry
	}

	if targetType == proxyRouteTargetDirect {
		direct := BrowserProxy{ProxyId: "__direct__", ProxyName: "直连", ProxyConfig: "direct://"}
		return proxyRouteSelection{
			targetType: targetType,
			primary:    direct,
			candidates: []proxyRouteCandidate{{exit: direct}},
		}, nil
	}

	if targetType == proxyRouteTargetProxyID {
		if len(proxyIDs) == 0 {
			return proxyRouteSelection{}, fmt.Errorf("路由未选择代理节点")
		}
		selected := make([]BrowserProxy, 0, len(proxyIDs))
		missingIDs := make([]string, 0)
		for _, proxyID := range proxyIDs {
			item, ok := findBrowserProxyByID(proxies, proxyID)
			if !ok {
				missingIDs = append(missingIDs, proxyID)
				continue
			}
			selected = append(selected, item)
		}
		if len(selected) == 0 && len(normalizeProxyRouteCountryValues(fallbackCountry)) == 0 {
			return proxyRouteSelection{}, fmt.Errorf("路由绑定的代理节点不存在: %s", strings.Join(missingIDs, ", "))
		}
		if len(normalizeProxyRouteCountryValues(fallbackCountry)) == 0 {
			fallbackCountries := make([]string, 0, len(selected))
			for _, item := range selected {
				if country := proxyLastKnownCountryCode(item); country != "" {
					fallbackCountries = append(fallbackCountries, country)
				}
			}
			fallbackCountry = strings.Join(fallbackCountries, ", ")
		}
		candidates := make([]BrowserProxy, 0, len(selected)+4)
		for _, item := range selected {
			if b.app.availabilityService().state(proxyRouteCandidate{exit: item}) != "cooldown" || normalizeProxyRouteMode(route.Mode) == proxyRouteModeHybrid {
				candidates = append(candidates, item)
			}
		}
		candidates = append(candidates, b.sameCountryCandidates(proxies, fallbackCountry, proxyIDs...)...)
		if len(candidates) == 0 {
			return proxyRouteSelection{}, fmt.Errorf("路由节点已失效，且没有可替换的相同国家/地区节点")
		}
		return proxyRouteSelection{targetType: targetType, primary: candidates[0], candidates: proxyRouteExitCandidates(candidates)}, nil
	}

	if len(normalizeProxyRouteCountryValues(country)) == 0 {
		return proxyRouteSelection{}, fmt.Errorf("路由未配置国家/地区")
	}
	candidates := b.sameCountryCandidates(proxies, country, "")
	if len(candidates) == 0 {
		return proxyRouteSelection{}, fmt.Errorf("没有找到国家/地区 %s 的健康代理节点", country)
	}
	return proxyRouteSelection{targetType: targetType, primary: candidates[0], candidates: proxyRouteExitCandidates(candidates)}, nil
}

func proxyRouteExitCandidates(items []BrowserProxy) []proxyRouteCandidate {
	candidates := make([]proxyRouteCandidate, 0, len(items))
	for _, item := range items {
		candidates = append(candidates, proxyRouteCandidate{exit: item})
	}
	return candidates
}

func (b *proxyRoutingBridge) selectChainedRoute(route BrowserProxyRoute, proxies []BrowserProxy) (proxyRouteSelection, error) {
	finalID := strings.TrimSpace(route.Chain.FinalProxyId)
	finalProxy, ok := findBrowserProxyByID(proxies, finalID)
	if !ok || isDirectBrowserProxy(finalProxy) {
		return proxyRouteSelection{}, fmt.Errorf("前置链式代理的最终出口节点不存在: %s", finalID)
	}

	fronts, err := b.selectFrontCandidates(route.Chain, proxies, finalID)
	if err != nil {
		return proxyRouteSelection{}, err
	}
	candidates := make([]proxyRouteCandidate, 0, len(fronts))
	for _, front := range fronts {
		candidates = append(candidates, proxyRouteCandidate{exit: finalProxy, front: front, chained: true})
	}
	return proxyRouteSelection{
		targetType: proxyRouteModeChain,
		primary:    finalProxy,
		candidates: candidates,
	}, nil
}

func (b *proxyRoutingBridge) selectFrontCandidates(chain config.BrowserProxyRouteChain, proxies []BrowserProxy, excludeIDs ...string) ([]BrowserProxy, error) {
	excluded := make(map[string]struct{}, len(excludeIDs))
	for _, proxyID := range excludeIDs {
		if normalized := strings.ToLower(strings.TrimSpace(proxyID)); normalized != "" {
			excluded[normalized] = struct{}{}
		}
	}
	var fronts []BrowserProxy
	switch normalizeProxyRouteTargetType(chain.FrontTargetType) {
	case proxyRouteTargetProxyID:
		frontIDs := normalizeProxyRouteProxyIDs(chain.FrontProxyIds)
		if len(frontIDs) == 0 {
			return nil, fmt.Errorf("前置代理未选择前置节点")
		}
		missing := make([]string, 0)
		for _, frontID := range frontIDs {
			if _, skip := excluded[strings.ToLower(strings.TrimSpace(frontID))]; skip {
				continue
			}
			front, found := findBrowserProxyByID(proxies, frontID)
			if !found || isDirectBrowserProxy(front) {
				missing = append(missing, frontID)
				continue
			}
			if b.app.availabilityService().state(proxyRouteCandidate{exit: front}) != "cooldown" {
				fronts = append(fronts, front)
			}
		}
		if len(fronts) == 0 {
			if len(missing) > 0 {
				return nil, fmt.Errorf("前置代理不可用：前置节点不存在或已失效（%s）", strings.Join(missing, ", "))
			}
			return nil, fmt.Errorf("前置代理不可用：所选前置节点均已失效")
		}
	case proxyRouteTargetCountry:
		fronts = b.sameCountryCandidates(proxies, chain.FrontCountry, excludeIDs...)
		if len(fronts) == 0 {
			return nil, fmt.Errorf("前置代理不可用：国家/地区 %s 没有健康前置节点", chain.FrontCountry)
		}
	default:
		return nil, fmt.Errorf("前置代理的选择方式无效")
	}
	return fronts, nil
}

func (b *proxyRoutingBridge) sameCountryCandidates(proxies []BrowserProxy, country string, excludeIDs ...string) []BrowserProxy {
	countries := normalizeProxyRouteCountryValues(country)
	if len(countries) == 0 {
		return nil
	}
	excluded := make(map[string]struct{}, len(excludeIDs))
	for _, id := range excludeIDs {
		if normalized := strings.ToLower(strings.TrimSpace(id)); normalized != "" {
			excluded[normalized] = struct{}{}
		}
	}
	items := make([]BrowserProxy, 0)
	for _, item := range proxies {
		if strings.TrimSpace(item.ProxyId) == "" || isDirectBrowserProxy(item) {
			continue
		}
		if _, ok := excluded[strings.ToLower(strings.TrimSpace(item.ProxyId))]; ok {
			continue
		}
		if !proxyHealthLocationMatches(item, countries) {
			continue
		}
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		left := proxyLaunchScore(items[i])
		right := proxyLaunchScore(items[j])
		if left != right {
			return left < right
		}
		return strings.ToLower(items[i].ProxyId) < strings.ToLower(items[j].ProxyId)
	})
	return items
}

func selectProxyRouteRule(rules []BrowserProxyRouteRule, host string) *BrowserProxyRouteRule {
	var selected *BrowserProxyRouteRule
	selectedScore := -1
	for index := range rules {
		rule := &rules[index]
		if !rule.Enabled {
			continue
		}
		patternScore := proxyRoutePatternScore(rule.Pattern, host)
		if patternScore < 0 {
			continue
		}
		score := patternScore*1000 + (len(rules) - index)
		if score > selectedScore {
			selected = rule
			selectedScore = score
		}
	}
	return selected
}

func proxyRouteDomainMatches(pattern string, host string) bool {
	return proxyRoutePatternMatches(pattern, host)
}

func proxyRoutePatternMatches(pattern string, requestTarget string) bool {
	host, path := proxyRouteTargetParts(requestTarget)
	if host == "" && path == "" {
		return false
	}
	for _, item := range splitProxyRoutePatterns(pattern) {
		hostPattern, pathPattern := proxyRoutePatternParts(item)
		if !proxyRouteHostPatternMatches(hostPattern, host) {
			continue
		}
		if pathPattern == "" || proxyRouteGlobMatches(pathPattern, path) {
			return true
		}
	}
	return false
}

func proxyRoutePatternScore(pattern string, requestTarget string) int {
	best := -1
	_, path := proxyRouteTargetParts(requestTarget)
	for _, item := range splitProxyRoutePatterns(pattern) {
		if !proxyRoutePatternMatches(item, requestTarget) {
			continue
		}
		score := len(strings.ReplaceAll(item, "*", ""))
		if _, pathPattern := proxyRoutePatternParts(item); pathPattern != "" && path != "" {
			score += 1000
		}
		if score > best {
			best = score
		}
	}
	return best
}

func proxyRoutePatternParts(pattern string) (string, string) {
	pattern = strings.TrimSuffix(strings.TrimSpace(strings.ToLower(pattern)), ".")
	if pattern == "" {
		return "", ""
	}
	if strings.HasPrefix(pattern, "/") {
		return "*", pattern
	}
	if strings.Contains(pattern, "://") {
		if parsed, err := url.Parse(pattern); err == nil && parsed.Hostname() != "" {
			path := parsed.EscapedPath()
			if path == "" {
				path = ""
			}
			if parsed.RawQuery != "" {
				path += "?" + parsed.RawQuery
			}
			return strings.ToLower(parsed.Hostname()), path
		}
	}
	if index := strings.IndexByte(pattern, '/'); index >= 0 {
		return strings.TrimSuffix(pattern[:index], "."), pattern[index:]
	}
	return strings.TrimSuffix(pattern, "."), ""
}

func proxyRouteTargetParts(value string) (string, string) {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return "", ""
	}
	if strings.HasPrefix(value, "//") {
		value = "https:" + value
	}
	if parsed, err := url.Parse(value); err == nil && parsed.Hostname() != "" {
		path := parsed.EscapedPath()
		if path == "" {
			path = "/"
		}
		if parsed.RawQuery != "" {
			path += "?" + parsed.RawQuery
		}
		return strings.ToLower(parsed.Hostname()), path
	}
	host := value
	path := "/"
	if index := strings.IndexByte(value, '/'); index >= 0 {
		host = value[:index]
		path = value[index:]
	}
	if parsedHost, _, err := net.SplitHostPort(host); err == nil {
		host = parsedHost
	}
	host = strings.Trim(strings.TrimSuffix(host, "."), "[]")
	return host, path
}

func proxyRouteHostPatternMatches(pattern string, host string) bool {
	pattern = strings.TrimSuffix(strings.TrimSpace(strings.ToLower(pattern)), ".")
	host = strings.TrimSuffix(strings.TrimSpace(strings.ToLower(host)), ".")
	if pattern == "" || host == "" {
		return false
	}
	if strings.HasPrefix(pattern, ".") || strings.HasPrefix(pattern, "*.") || strings.HasPrefix(pattern, "**.") {
		base := strings.TrimLeft(pattern, ".*")
		return host == base || strings.HasSuffix(host, "."+base)
	}
	return proxyRouteGlobMatches(pattern, host)
}

func proxyRouteGlobMatches(pattern string, value string) bool {
	pattern = strings.ToLower(pattern)
	value = strings.ToLower(value)
	patternIndex, valueIndex := 0, 0
	starIndex, matchIndex := -1, 0
	for valueIndex < len(value) {
		if patternIndex < len(pattern) && (pattern[patternIndex] == '?' || pattern[patternIndex] == value[valueIndex]) {
			patternIndex++
			valueIndex++
			continue
		}
		if patternIndex < len(pattern) && pattern[patternIndex] == '*' {
			starIndex = patternIndex
			matchIndex = valueIndex
			patternIndex++
			continue
		}
		if starIndex < 0 {
			return false
		}
		patternIndex = starIndex + 1
		matchIndex++
		valueIndex = matchIndex
	}
	for patternIndex < len(pattern) && pattern[patternIndex] == '*' {
		patternIndex++
	}
	return patternIndex == len(pattern)
}

func proxyRouteHost(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return ""
	}
	if parsed, err := url.Parse(value); err == nil && parsed.Hostname() != "" {
		value = parsed.Hostname()
	}
	if host, _, err := net.SplitHostPort(value); err == nil {
		value = host
	}
	value = strings.Trim(value, "[]")
	return strings.TrimSuffix(value, ".")
}

// proxyRouteConnectTarget returns the authority-form destination used for a
// CONNECT tunnel. Chromium normally fills Request.Host, but Go can expose the
// same target through URL.Host or URL.Opaque depending on the request form.
// Prefer the authority-form fields so the browser's destination is not
// confused with the local proxy listener address.
func proxyRouteConnectTarget(r *http.Request) string {
	if r == nil {
		return ""
	}
	for _, candidate := range []string{
		func() string {
			if r.URL == nil {
				return ""
			}
			return strings.TrimSpace(r.URL.Opaque)
		}(),
		func() string {
			if r.URL == nil {
				return ""
			}
			return strings.TrimSpace(r.URL.Host)
		}(),
		strings.TrimSpace(r.Host),
	} {
		if candidate != "" {
			return candidate
		}
	}
	return ""
}

func (b *proxyRoutingBridge) dialTarget(ctx context.Context, target string, candidate proxyRouteCandidate) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, proxyQuickProbeTimeout)
	defer cancel()
	upstream, release, err := b.resolveSelectionUpstreamContext(ctx, candidate)
	if err != nil {
		return nil, err
	}
	if upstream == "" {
		var d net.Dialer
		conn, dialErr := d.DialContext(ctx, "tcp", target)
		if dialErr != nil {
			release()
			return nil, dialErr
		}
		return newReleaseOnCloseConn(conn, release), nil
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
		err = fmt.Errorf("不支持的路由上游协议: %s", u.Scheme)
	}
	if err != nil {
		release()
		return nil, err
	}
	return newReleaseOnCloseConn(conn, release), nil
}

func (b *proxyRoutingBridge) roundTripHTTP(r *http.Request, candidate proxyRouteCandidate) (*http.Response, error) {
	ctx, cancel := context.WithCancel(r.Context())
	timer := time.AfterFunc(proxyQuickProbeTimeout, cancel)
	keep := false
	defer func() {
		timer.Stop()
		if !keep {
			cancel()
		}
	}()
	upstream, release, err := b.resolveSelectionUpstreamContext(ctx, candidate)
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{DisableKeepAlives: true}
	if upstream != "" {
		u, parseErr := url.Parse(upstream)
		if parseErr != nil {
			release()
			return nil, parseErr
		}
		switch strings.ToLower(u.Scheme) {
		case "http", "https":
			transport.Proxy = http.ProxyURL(u)
		case "socks5":
			transport.DialContext = socksDialContext(u)
		default:
			release()
			return nil, fmt.Errorf("不支持的路由上游协议: %s", u.Scheme)
		}
	}
	req := r.Clone(ctx)
	req.RequestURI = ""
	removeHopHeaders(req.Header)
	resp, err := transport.RoundTrip(req)
	if err != nil {
		release()
		return nil, err
	}
	// Keep bridge references alive until the response body is closed. This is
	// important for Clash/Xray bridges which may be stopped as soon as the
	// reference count reaches zero.
	if !timer.Stop() || ctx.Err() != nil {
		_ = resp.Body.Close()
		release()
		return nil, context.DeadlineExceeded
	}
	keep = true
	resp.Body = &releaseReadCloser{ReadCloser: resp.Body, release: func() { cancel(); transport.CloseIdleConnections(); release() }}
	return resp, nil
}

func (b *proxyRoutingBridge) resolveSelectionUpstream(candidate proxyRouteCandidate) (string, func(), error) {
	return b.resolveSelectionUpstreamContext(context.Background(), candidate)
}

func (b *proxyRoutingBridge) resolveSelectionUpstreamContext(ctx context.Context, candidate proxyRouteCandidate) (string, func(), error) {
	if candidate.chained {
		return NewProxyChainService(b.app).ResolveChainedProxyUpstreamWithProxiesContext(ctx, candidate.exit, candidate.front, b.app.getLatestProxies())
	}
	return NewProxyChainService(b.app).ResolveProxyUpstreamWithProxiesContext(ctx, candidate.exit, b.app.getLatestProxies())
}

const (
	proxyRouteTLSProbeTimeout = 5 * time.Second
	proxyRouteTLSRecordHeader = 5
	proxyRouteTLSRecordMax    = 64 * 1024
)

type proxyRouteBufferedReadConn struct {
	net.Conn
	Reader io.Reader
}

func (c *proxyRouteBufferedReadConn) Read(p []byte) (int, error) {
	return c.Reader.Read(p)
}

// readProxyRouteTLSRecord reads the first TLS record without discarding bytes
// that were read together with it. It is used only for HTTPS CONNECT streams;
// non-TLS CONNECT traffic is passed through untouched.
func readProxyRouteTLSRecord(conn net.Conn, reader io.Reader) ([]byte, bool, error) {
	return readProxyRouteTLSRecordContext(context.Background(), conn, reader)
}

func readProxyRouteTLSRecordContext(ctx context.Context, conn net.Conn, reader io.Reader) ([]byte, bool, error) {
	if conn == nil || reader == nil {
		return nil, false, fmt.Errorf("TLS 探测连接无效")
	}
	deadline := time.Now().Add(proxyRouteTLSProbeTimeout)
	if limit, ok := ctx.Deadline(); ok && limit.Before(deadline) {
		deadline = limit
	}
	_ = conn.SetReadDeadline(deadline)
	defer conn.SetReadDeadline(time.Time{})

	// Read exactly one record. Keeping subsequent bytes in the client reader
	// prevents replay of TLS early application data when trying another path.
	first := make([]byte, 1)
	if _, err := io.ReadFull(reader, first); err != nil {
		return first[:0], false, err
	}
	if first[0] != 0x16 {
		return first, false, nil
	}
	header := make([]byte, proxyRouteTLSRecordHeader)
	header[0] = first[0]
	n, err := io.ReadFull(reader, header[1:])
	if err != nil {
		return header[:1+n], false, err
	}
	if header[1] != 0x03 {
		return header, false, nil
	}
	length := int(binary.BigEndian.Uint16(header[3:5]))
	if length <= 0 || length+proxyRouteTLSRecordHeader > proxyRouteTLSRecordMax {
		return header, false, fmt.Errorf("TLS 记录长度无效: %d", length)
	}
	record := make([]byte, proxyRouteTLSRecordHeader+length)
	copy(record, header)
	n, err = io.ReadFull(reader, record[proxyRouteTLSRecordHeader:])
	return record[:proxyRouteTLSRecordHeader+n], err == nil, err
}

func proxyRouteTLSProbe(conn net.Conn, clientPreface []byte) ([]byte, error) {
	return proxyRouteTLSProbeContext(context.Background(), conn, clientPreface)
}

func proxyRouteTLSProbeContext(ctx context.Context, conn net.Conn, clientPreface []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, proxyQuickProbeTimeout)
	defer cancel()
	if conn == nil {
		return nil, fmt.Errorf("TLS 探测连接无效")
	}
	deadline, _ := ctx.Deadline()
	_ = conn.SetWriteDeadline(deadline)
	if _, err := conn.Write(clientPreface); err != nil {
		return nil, fmt.Errorf("转发 TLS 握手失败: %w", err)
	}
	serverPreface, looksLikeTLS, err := readProxyRouteTLSRecordContext(ctx, conn, conn)
	if err != nil {
		return nil, fmt.Errorf("读取上游 TLS 响应失败: %w", err)
	}
	if !looksLikeTLS {
		return nil, fmt.Errorf("上游未返回有效 TLS 响应")
	}
	return serverPreface, nil
}

type releaseReadCloser struct {
	io.ReadCloser
	release func()
	once    sync.Once
}

func (c *releaseReadCloser) Close() error {
	err := c.ReadCloser.Close()
	c.once.Do(c.release)
	return err
}

func (b *proxyRoutingBridge) markCandidateFailed(candidate proxyRouteCandidate, target string, routeErr error) {
	if b == nil || strings.TrimSpace(candidate.exit.ProxyId) == "" || isDirectBrowserProxy(candidate.exit) {
		return
	}
	if !errors.Is(routeErr, context.Canceled) {
		b.outcomeMu.Lock()
		if b.failures == nil {
			b.failures = map[string]time.Time{}
		}
		for key, until := range b.failures {
			if time.Now().After(until) {
				delete(b.failures, key)
			}
		}
		b.failures[b.failureScope(target)+proxyPathKey(candidate)] = time.Now().Add(proxyAvailabilityCooldown)
		b.outcomeMu.Unlock()
	}
	errorText := ""
	if routeErr != nil {
		errorText = routeErr.Error()
	}
	// 路由请求失败可能来自目标网站、TLS 握手、浏览器取消请求或瞬时网络
	// 波动，并不等价于专门的代理测延迟失败。旧逻辑把它持久化为测速失败，
	// 会在关闭全局自动刷新时仍让“删除超时/失败节点”计数跳动，并永久剔除
	// 本来可用的路由节点。这里只记录诊断日志，健康状态仅由显式检测更新。
	logger.New("ProxyRoute").Warn("代理路由候选请求失败",
		logger.F("profile_id", b.profileID),
		logger.F("route_id", b.routeID),
		logger.F("target", target),
		logger.F("proxy_id", candidate.exit.ProxyId),
		logger.F("proxy_name", candidate.exit.ProxyName),
		logger.F("front_proxy_id", candidate.front.ProxyId),
		logger.F("front_proxy_name", candidate.front.ProxyName),
		logger.F("error", errorText),
	)
}

// Scope failures to the current route definition and matched rule. A blocked
// website cannot poison another rule, full-health results or quarantine.
func (b *proxyRoutingBridge) failureScope(target string) string {
	route, _ := b.currentRoute()
	raw, _ := json.Marshal(route)
	rule := selectProxyRouteRule(route.Rules, target)
	scope := "default"
	if rule != nil {
		scope = rule.RuleId + ":" + rule.Pattern
	}
	hash := sha256.Sum256([]byte(string(raw) + "\x00" + scope))
	return "route:" + hex.EncodeToString(hash[:])
}
func (b *proxyRoutingBridge) requestCandidates(target string, candidates []proxyRouteCandidate) []proxyRouteCandidate {
	scope := b.failureScope(target)
	preferred := b.app.availabilityService().sourceFront(scope)
	b.outcomeMu.Lock()
	defer b.outcomeMu.Unlock()
	available := make([]proxyRouteCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if time.Now().Before(b.failures[scope+proxyPathKey(candidate)]) {
			continue
		}
		available = append(available, candidate)
	}
	for index, candidate := range available {
		if proxyPathKey(candidate) != preferred {
			continue
		}
		first := 0
		if candidate.chained {
			// A reused front must not move a fallback exit ahead of the preferred
			// exit in hybrid mode. Exit priority remains the outer ordering.
			first = index
			for first > 0 && available[first-1].exit.ProxyId == candidate.exit.ProxyId {
				first--
			}
		}
		copy(available[first+1:index+1], available[first:index])
		available[first] = candidate
		break
	}
	if len(available) > proxyLaunchMaxCandidates {
		available = available[:proxyLaunchMaxCandidates]
	}
	return available
}
func (b *proxyRoutingBridge) markCandidateSucceeded(candidate proxyRouteCandidate, target string) {
	if isDirectBrowserProxy(candidate.exit) {
		return
	}
	service := b.app.availabilityService()
	if service.state(candidate) != "ready" {
		service.record(candidate, true)
	}
	service.rememberPath(b.failureScope(target), proxyPathKey(candidate))
}

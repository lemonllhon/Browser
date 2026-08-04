package backend

import (
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/logger"
	"ant-chrome/backend/internal/proxy"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// proxyRoutingBridge exposes one local HTTP proxy per browser instance. The
// browser has a single proxy endpoint; this bridge makes the per-domain route
// decision before dialing the selected upstream node.
type proxyRoutingBridge struct {
	app       *App
	profileID string
	routeID   string
	route     BrowserProxyRoute

	server   *http.Server
	listener net.Listener
	stopOnce sync.Once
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
	target := proxyRouteConnectTarget(r)
	selection, err := b.selectRoute(proxyRouteHost(target))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	var dst net.Conn
	var lastErr error
	firstCandidateIndex := -1
	for index, candidate := range selection.candidates {
		dst, err = b.dialTarget(r.Context(), target, candidate)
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
	preface, looksLikeTLS, prefaceErr := readProxyRouteTLSRecord(client, clientReader)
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
			candidateConn, err = b.dialTarget(r.Context(), target, candidate)
			if err != nil {
				lastErr = err
				b.markCandidateFailed(candidate, target, err)
				continue
			}
		}
		serverPreface, err = proxyRouteTLSProbe(candidateConn, preface)
		if err == nil {
			dst = candidateConn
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

	var resp *http.Response
	var lastErr error
	for _, candidate := range selection.candidates {
		resp, err = b.roundTripHTTP(r, candidate)
		if err == nil {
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
	proxies := b.app.getLatestProxies()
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
		if len(selected) == 0 {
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
			if !isBrowserProxyKnownFailed(item) {
				candidates = append(candidates, item)
			}
		}
		candidates = append(candidates, b.sameCountryCandidates(proxies, fallbackCountry, proxyIDs...)...)
		if len(candidates) == 0 {
			return proxyRouteSelection{}, fmt.Errorf("路由节点已失效，且没有可替换的相同国家/地区节点")
		}
		return proxyRouteSelection{targetType: targetType, primary: selected[0], candidates: proxyRouteExitCandidates(candidates)}, nil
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
			if !isBrowserProxyKnownFailed(front) {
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
		if !proxyHealthLocationMatches(item, countries) || isBrowserProxyKnownFailed(item) {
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
	upstream, release, err := b.resolveSelectionUpstream(candidate)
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
	upstream, release, err := b.resolveSelectionUpstream(candidate)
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
	req := r.Clone(r.Context())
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
	resp.Body = &releaseReadCloser{ReadCloser: resp.Body, release: release}
	return resp, nil
}

func (b *proxyRoutingBridge) resolveSelectionUpstream(candidate proxyRouteCandidate) (string, func(), error) {
	if candidate.chained {
		return b.app.resolveChainedProxyUpstream(candidate.exit, candidate.front)
	}
	return b.app.resolveProxyUpstream(candidate.exit)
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
	if conn == nil || reader == nil {
		return nil, false, fmt.Errorf("TLS 探测连接无效")
	}
	_ = conn.SetReadDeadline(time.Now().Add(proxyRouteTLSProbeTimeout))
	defer conn.SetReadDeadline(time.Time{})

	data := make([]byte, 0, proxyRouteTLSRecordHeader+4096)
	chunk := make([]byte, 16*1024)
	for {
		n, err := reader.Read(chunk)
		if n > 0 {
			data = append(data, chunk[:n]...)
			if len(data) >= 1 && data[0] != 0x16 {
				return data, false, err
			}
			if len(data) >= 2 && data[1] != 0x03 {
				return data, false, err
			}
			if len(data) >= proxyRouteTLSRecordHeader {
				recordLength := int(binary.BigEndian.Uint16(data[3:5]))
				totalLength := proxyRouteTLSRecordHeader + recordLength
				if recordLength <= 0 || totalLength > proxyRouteTLSRecordMax {
					return data, false, fmt.Errorf("TLS 记录长度无效: %d", recordLength)
				}
				if len(data) >= totalLength {
					return data, true, nil
				}
			}
		}
		if err != nil {
			return data, false, err
		}
	}
}

func proxyRouteTLSProbe(conn net.Conn, clientPreface []byte) ([]byte, error) {
	if conn == nil {
		return nil, fmt.Errorf("TLS 探测连接无效")
	}
	_ = conn.SetWriteDeadline(time.Now().Add(proxyRouteTLSProbeTimeout))
	if _, err := conn.Write(clientPreface); err != nil {
		return nil, fmt.Errorf("转发 TLS 握手失败: %w", err)
	}
	serverPreface, looksLikeTLS, err := readProxyRouteTLSRecord(conn, conn)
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

// resolveProxyUpstream converts a configured node into a standard local
// upstream URL. Complex Clash/Xray/sing-box nodes reuse the existing bridge
// managers and return a release callback for per-request references.
func (a *App) resolveProxyUpstream(item BrowserProxy) (string, func(), error) {
	noopRelease := func() {}
	src := strings.TrimSpace(item.ProxyConfig)
	if strings.EqualFold(src, "direct://") {
		return "", noopRelease, nil
	}
	proxies := a.getLatestProxies()
	if supported, errorMsg := proxy.ValidateProxyConfig(src, proxies, item.ProxyId); !supported {
		return "", noopRelease, fmt.Errorf("%s", errorMsg)
	}
	if proxy.RequiresClashBridge(src, proxies, item.ProxyId) {
		if a.clashBridgeMgr == nil {
			return "", noopRelease, fmt.Errorf("mihomo 管理器未初始化")
		}
		socksURL, bridgeKey, err := a.clashBridgeMgr.AcquireBridge(src, proxies, item.ProxyId)
		if err != nil {
			return "", noopRelease, err
		}
		return socksURL, func() {
			if bridgeKey != "" {
				a.clashBridgeMgr.ReleaseBridge(bridgeKey)
			}
		}, nil
	}
	if proxy.IsSingBoxProtocol(src) {
		if a.singboxMgr == nil {
			return "", noopRelease, fmt.Errorf("sing-box 管理器未初始化")
		}
		socksURL, err := a.singboxMgr.EnsureBridge(src, proxies, item.ProxyId)
		return socksURL, noopRelease, err
	}
	if proxy.RequiresBridge(src, proxies, item.ProxyId) {
		if a.xrayMgr == nil {
			return "", noopRelease, fmt.Errorf("xray 管理器未初始化")
		}
		socksURL, bridgeKey, err := a.xrayMgr.AcquireBridge(src, proxies, item.ProxyId)
		if err != nil {
			return "", noopRelease, err
		}
		return socksURL, func() {
			if bridgeKey != "" {
				a.xrayMgr.ReleaseBridge(bridgeKey)
			}
		}, nil
	}
	standard, _, err := proxy.ParseProxyNode(src)
	if err != nil {
		return "", noopRelease, err
	}
	if standard == "" {
		return "", noopRelease, fmt.Errorf("代理节点无法转换为标准中转地址")
	}
	return standard, noopRelease, nil
}

// resolveChainedProxyUpstream creates a standard local SOCKS endpoint for the
// fixed final node, while forcing that node's transport through the selected
// front node. Both bridge references remain alive for the request lifetime.
func (a *App) resolveChainedProxyUpstream(final BrowserProxy, front BrowserProxy) (string, func(), error) {
	noopRelease := func() {}
	if strings.TrimSpace(final.ProxyId) == "" || isDirectBrowserProxy(final) {
		return "", noopRelease, fmt.Errorf("前置链式代理的最终出口节点无效")
	}
	if strings.TrimSpace(front.ProxyId) == "" || isDirectBrowserProxy(front) {
		return "", noopRelease, fmt.Errorf("前置链式代理的前置节点无效")
	}
	if strings.EqualFold(final.ProxyId, front.ProxyId) {
		return "", noopRelease, fmt.Errorf("前置节点不能与最终出口节点相同")
	}

	frontUpstream, releaseFront, err := a.resolveProxyUpstream(front)
	if err != nil {
		return "", noopRelease, fmt.Errorf("前置节点「%s」连接准备失败: %w", front.ProxyName, err)
	}
	if strings.TrimSpace(frontUpstream) == "" {
		releaseFront()
		return "", noopRelease, fmt.Errorf("前置节点「%s」不能是直连", front.ProxyName)
	}

	proxies := a.getLatestProxies()
	finalConfig := strings.TrimSpace(final.ProxyConfig)
	var upstream string
	var releaseFinal = noopRelease
	if proxy.RequiresClashBridge(finalConfig, proxies, final.ProxyId) {
		if a.clashBridgeMgr == nil {
			releaseFront()
			return "", noopRelease, fmt.Errorf("mihomo 管理器未初始化")
		}
		var bridgeKey string
		upstream, bridgeKey, err = a.clashBridgeMgr.AcquireChainedBridge(finalConfig, proxies, final.ProxyId, frontUpstream)
		if bridgeKey != "" {
			releaseFinal = func() { a.clashBridgeMgr.ReleaseBridge(bridgeKey) }
		}
	} else if proxy.IsSingBoxProtocol(finalConfig) {
		if a.singboxMgr == nil {
			releaseFront()
			return "", noopRelease, fmt.Errorf("sing-box 管理器未初始化")
		}
		upstream, err = a.singboxMgr.EnsureChainedBridge(finalConfig, proxies, final.ProxyId, frontUpstream)
	} else {
		if a.xrayMgr == nil {
			releaseFront()
			return "", noopRelease, fmt.Errorf("xray 管理器未初始化")
		}
		var bridgeKey string
		upstream, bridgeKey, err = a.xrayMgr.AcquireChainedBridge(finalConfig, proxies, final.ProxyId, frontUpstream)
		if bridgeKey != "" {
			releaseFinal = func() { a.xrayMgr.ReleaseBridge(bridgeKey) }
		}
	}
	if err != nil {
		releaseFinal()
		releaseFront()
		return "", noopRelease, fmt.Errorf("最终出口节点「%s」无法通过前置节点「%s」建立链路: %w", final.ProxyName, front.ProxyName, err)
	}
	var once sync.Once
	return upstream, func() {
		once.Do(func() {
			releaseFinal()
			releaseFront()
		})
	}, nil
}

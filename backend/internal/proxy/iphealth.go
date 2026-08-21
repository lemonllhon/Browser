package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
)

const (
	defaultProxyHealthInfoURL         = "https://browser.lemon.vin/api/proxy-health"
	defaultProxyHealthFallbackURL     = "https://www.cloudflare.com/cdn-cgi/trace"
	defaultProxyHealthHTTPFallbackURL = "http://www.cloudflare.com/cdn-cgi/trace"
	defaultIPPureInfoURL              = "https://my.ippure.com/v1/info"
	proxyHealthPrimaryTimeout         = 4 * time.Second
	proxyHealthHTTPSFallbackTimeout   = 4 * time.Second
	proxyHealthHTTPFallbackTimeout    = 3 * time.Second
	proxyHealthUnknownLatencyTimeout  = 8 * time.Second
	proxyHealthMaximumRequestTimeout  = 25 * time.Second
	proxyHealthClientTimeoutSlack     = 3 * time.Second
)

func proxyHealthRequestTimeoutForLatency(latencyMS int64) time.Duration {
	if latencyMS <= 0 {
		return proxyHealthUnknownLatencyTimeout
	}
	// A complete HTTPS observation needs more than one network round trip:
	// proxy negotiation, TCP, TLS and the HTTP response all contribute. Giving
	// only roughly two RTTs makes otherwise usable 3-5 second nodes fail while
	// a browser can still open pages through them.
	timeout := time.Duration(latencyMS)*3*time.Millisecond + 4*time.Second
	if timeout < proxyHealthUnknownLatencyTimeout {
		return proxyHealthUnknownLatencyTimeout
	}
	if timeout > proxyHealthMaximumRequestTimeout {
		return proxyHealthMaximumRequestTimeout
	}
	return timeout
}

// ProxyHealthRequestTimeoutForLatency exposes the same adaptive request budget
// to chained probes so direct and chained nodes are judged consistently.
func ProxyHealthRequestTimeoutForLatency(latencyMS int64) time.Duration {
	return proxyHealthRequestTimeoutForLatency(latencyMS)
}

func proxyHealthClientTimeout(requestTimeout time.Duration) time.Duration {
	if requestTimeout <= 0 {
		requestTimeout = proxyHealthUnknownLatencyTimeout
	}
	if requestTimeout > proxyHealthMaximumRequestTimeout {
		requestTimeout = proxyHealthMaximumRequestTimeout
	}
	return requestTimeout + proxyHealthClientTimeoutSlack
}

// FetchProxyHealthInfoWithClash uses Trace Browser's own Cloudflare Worker as
// the authoritative connectivity and exit-IP probe. It intentionally does not
// depend on IPPure, so a third-party risk service outage cannot mark a proxy as
// unhealthy.
func FetchProxyHealthInfoWithClash(
	proxyID string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
) (map[string]interface{}, error) {
	return FetchProxyHealthInfoWithClashContext(context.Background(), proxyID, proxies, xrayMgr, singboxMgr, clashMgr)
}

// FetchProxyHealthInfoWithClashContext is the shutdown-aware authoritative
// health probe. It cancels both the Worker request and its Cloudflare fallback
// when the application is exiting.
func FetchProxyHealthInfoWithClashContext(
	ctx context.Context,
	proxyID string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
) (map[string]interface{}, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	log := logger.New("ProxyHealth")
	src := ""
	latencyMS := int64(0)
	for _, item := range proxies {
		if strings.EqualFold(item.ProxyId, proxyID) {
			src = strings.TrimSpace(item.ProxyConfig)
			latencyMS = item.LastLatencyMs
			break
		}
	}
	if src == "" {
		log.Warn("自有健康检测跳过：未找到代理配置", logger.F("proxy_id", proxyID), logger.F("proxy_count", len(proxies)))
		return nil, fmt.Errorf("未找到代理配置")
	}
	log.Info("自有健康检测开始", logger.F("proxy_id", proxyID), logger.F("proxy_type", describeProxySource(src)))

	requestTimeout := proxyHealthRequestTimeoutForLatency(latencyMS)
	client, err := buildProxyHTTPClient(src, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, proxyHealthClientTimeout(requestTimeout))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		log.Error("自有健康检测客户端创建失败", logger.F("proxy_id", proxyID), logger.F("error", err.Error()))
		return nil, err
	}
	defer client.CloseIdleConnections()
	data, err := fetchProxyHealthWithFallbacksContext(
		ctx, client,
		defaultProxyHealthInfoURL,
		defaultProxyHealthFallbackURL,
		defaultProxyHealthHTTPFallbackURL,
		requestTimeout,
	)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		log.Error("自有健康检测请求失败", logger.F("proxy_id", proxyID), logger.F("error", err.Error()))
		return nil, err
	}
	if strings.EqualFold(stringValue(data["source"]), "cloudflare-trace-fallback") {
		log.Warn("自有健康接口异常，独立 HTTPS 出口检测通过",
			logger.F("proxy_id", proxyID), logger.F("ip", stringValue(data["ip"])),
			logger.F("primary_error", stringValue(data["primaryError"])))
	} else if strings.EqualFold(stringValue(data["source"]), "cloudflare-trace-http-fallback") {
		log.Warn("HTTPS 健康端点均异常，HTTP 基础公网与出口 IP 检测通过",
			logger.F("proxy_id", proxyID), logger.F("ip", stringValue(data["ip"])),
			logger.F("primary_error", stringValue(data["primaryError"])),
			logger.F("https_fallback_error", stringValue(data["httpsFallbackError"])))
	}
	log.Info("自有健康检测完成", logger.F("proxy_id", proxyID), logger.F("ip", stringValue(data["ip"])))
	return data, nil
}

// FetchProxyHealthInfoWithUpstream checks the final exit of an already-built
// chained proxy through the same authoritative Worker endpoint.
func FetchProxyHealthInfoWithUpstream(proxyID, upstream string, timeout time.Duration) (map[string]interface{}, error) {
	return FetchProxyHealthInfoWithUpstreamContext(context.Background(), proxyID, upstream, timeout)
}

func FetchProxyHealthInfoWithUpstreamContext(ctx context.Context, proxyID, upstream string, timeout time.Duration) (map[string]interface{}, error) {
	if timeout <= 0 {
		timeout = proxyHealthUnknownLatencyTimeout
	}
	if timeout > proxyHealthMaximumRequestTimeout {
		timeout = proxyHealthMaximumRequestTimeout
	}
	client, err := buildProxyHTTPClient(upstream, proxyID, nil, nil, nil, nil, proxyHealthClientTimeout(timeout))
	if err != nil {
		return nil, err
	}
	defer client.CloseIdleConnections()
	return fetchProxyHealthWithFallbacksContext(
		ctx, client,
		defaultProxyHealthInfoURL,
		defaultProxyHealthFallbackURL,
		defaultProxyHealthHTTPFallbackURL,
		timeout,
	)
}

// fetchProxyHealthWithFallback keeps the first-party Worker authoritative for
// complete metadata, but does not treat a transient Worker/CDN EOF as proof
// that the proxy itself is dead. The fallback is an independent HTTPS request
// made through the exact same proxy client and therefore still verifies TLS,
// public-internet access and the final exit IP.
func fetchProxyHealthWithFallback(client *http.Client, primaryEndpoint, fallbackEndpoint string) (map[string]interface{}, error) {
	return fetchProxyHealthWithFallbackContext(context.Background(), client, primaryEndpoint, fallbackEndpoint)
}

func fetchProxyHealthWithFallbackContext(ctx context.Context, client *http.Client, primaryEndpoint, fallbackEndpoint string) (map[string]interface{}, error) {
	return fetchProxyHealthWithFallbacksContext(ctx, client, primaryEndpoint, fallbackEndpoint, "")
}

// fetchProxyHealthWithFallbacksContext separates authoritative health from
// transport degradation. The HTTP trace is deliberately last: it can prove
// public-network reachability and the final exit IP when a proxy has broken
// HTTPS/TLS support, but the result is explicitly marked as degraded and must
// never be presented as an HTTPS-verified result.
func fetchProxyHealthWithFallbacksContext(ctx context.Context, client *http.Client, primaryEndpoint, httpsFallbackEndpoint, httpFallbackEndpoint string, timeoutOverrides ...time.Duration) (map[string]interface{}, error) {
	requestTimeout := time.Duration(0)
	if len(timeoutOverrides) > 0 {
		requestTimeout = timeoutOverrides[0]
	}
	if requestTimeout > proxyHealthMaximumRequestTimeout {
		requestTimeout = proxyHealthMaximumRequestTimeout
	}
	result, primaryErr := fetchProxyHealthJSONContext(ctx, client, primaryEndpoint, "自有健康检查", requestTimeout)
	if primaryErr == nil {
		result["httpsVerified"] = true
		result["transportSecurity"] = "https"
		return result, nil
	}

	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	fallback, fallbackErr := fetchCloudflareTraceContext(ctx, client, httpsFallbackEndpoint, requestTimeout)
	if fallbackErr == nil {
		fallback["degraded"] = true
		fallback["httpsVerified"] = true
		fallback["transportSecurity"] = "https-fallback"
		fallback["primaryError"] = primaryErr.Error()
		return fallback, nil
	}

	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if strings.TrimSpace(httpFallbackEndpoint) != "" {
		httpFallback, httpFallbackErr := fetchCloudflareTraceContext(ctx, client, httpFallbackEndpoint, requestTimeout)
		if httpFallbackErr == nil {
			httpFallback["source"] = "cloudflare-trace-http-fallback"
			httpFallback["degraded"] = true
			httpFallback["httpsVerified"] = false
			httpFallback["transportSecurity"] = "http-fallback"
			httpFallback["primaryError"] = primaryErr.Error()
			httpFallback["httpsFallbackError"] = fallbackErr.Error()
			return httpFallback, nil
		}
		return nil, fmt.Errorf("自有健康检查失败: %v；独立 HTTPS 出口检查失败: %v；HTTP 基础公网检查失败: %v", primaryErr, fallbackErr, httpFallbackErr)
	}
	return nil, fmt.Errorf("自有健康检查失败: %v；独立 HTTPS 出口检查失败: %v", primaryErr, fallbackErr)
}

func fetchProxyHealthJSON(client *http.Client, endpoint, provider string) (map[string]interface{}, error) {
	return fetchProxyHealthJSONContext(context.Background(), client, endpoint, provider)
}

func fetchProxyHealthJSONContext(parent context.Context, client *http.Client, endpoint, provider string, timeoutOverrides ...time.Duration) (map[string]interface{}, error) {
	if client == nil {
		return nil, fmt.Errorf("创建%s客户端失败: client 为空", provider)
	}
	ctx := parent
	if ctx == nil {
		ctx = context.Background()
	}
	requestTimeout := proxyHealthPrimaryTimeout
	if len(timeoutOverrides) > 0 && timeoutOverrides[0] > requestTimeout {
		requestTimeout = timeoutOverrides[0]
	}
	ctx, cancel := boundedRequestContext(ctx, client, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("创建%s请求失败: %w", provider, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("User-Agent", "Trace-Browser/1.0")
	req.Header.Set("X-Trace-Health-Check", "1")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("调用%s失败: %w", provider, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取%s响应失败: %w", provider, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%s HTTP %d: %s", provider, resp.StatusCode, bodySnippet(body, 180))
	}
	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("%s JSON 解析失败: %w", provider, err)
	}
	if ok, exists := result["ok"]; exists {
		if healthy, valid := ok.(bool); !valid || !healthy {
			return nil, fmt.Errorf("%s返回失败: %s", provider, bodySnippet(body, 180))
		}
	}
	if strings.TrimSpace(stringValue(result["ip"])) == "" {
		return nil, fmt.Errorf("%s响应缺少出口 IP", provider)
	}
	return result, nil
}

func fetchCloudflareTrace(client *http.Client, endpoint string) (map[string]interface{}, error) {
	return fetchCloudflareTraceContext(context.Background(), client, endpoint)
}

func fetchCloudflareTraceContext(parent context.Context, client *http.Client, endpoint string, timeoutOverrides ...time.Duration) (map[string]interface{}, error) {
	if client == nil {
		return nil, fmt.Errorf("创建独立出口检查客户端失败: client 为空")
	}
	ctx := parent
	if ctx == nil {
		ctx = context.Background()
	}
	requestTimeout := proxyHealthHTTPSFallbackTimeout
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(endpoint)), "http://") {
		requestTimeout = proxyHealthHTTPFallbackTimeout
	}
	if len(timeoutOverrides) > 0 && timeoutOverrides[0] > requestTimeout {
		requestTimeout = timeoutOverrides[0]
	}
	ctx, cancel := boundedRequestContext(ctx, client, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("创建独立出口检查请求失败: %w", err)
	}
	req.Header.Set("Accept", "text/plain")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("User-Agent", "Trace-Browser/1.0")
	req.Header.Set("X-Trace-Health-Check", "fallback")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("调用 Cloudflare Trace 失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	if err != nil {
		return nil, fmt.Errorf("读取 Cloudflare Trace 响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Cloudflare Trace HTTP %d: %s", resp.StatusCode, bodySnippet(body, 180))
	}

	trace := make(map[string]string)
	for _, line := range strings.Split(string(body), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok && strings.TrimSpace(key) != "" {
			trace[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	ip := strings.TrimSpace(trace["ip"])
	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return nil, fmt.Errorf("Cloudflare Trace 响应缺少有效出口 IP")
	}
	ipVersion := "IPv6"
	if parsedIP.To4() != nil {
		ipVersion = "IPv4"
	}
	countryCode := strings.ToUpper(strings.TrimSpace(trace["loc"]))
	checkedAt := time.Now().UTC().Format(time.RFC3339Nano)
	return map[string]interface{}{
		"ok":           true,
		"source":       "cloudflare-trace-fallback",
		"ip":           ip,
		"ipVersion":    ipVersion,
		"country":      countryCode,
		"countryCode":  countryCode,
		"colo":         strings.TrimSpace(trace["colo"]),
		"httpProtocol": strings.TrimSpace(trace["http"]),
		"tlsVersion":   strings.TrimSpace(trace["tls"]),
		"checkedAt":    checkedAt,
		"trace":        trace,
	}, nil
}

func boundedRequestContext(parent context.Context, client *http.Client, limit time.Duration) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	if limit <= 0 {
		limit = 6 * time.Second
	}
	if client != nil && client.Timeout > 0 && client.Timeout < limit {
		limit = client.Timeout
	}
	return context.WithTimeout(parent, limit)
}

func stringValue(value interface{}) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

// FetchIPPureRiskInfo only enriches an already healthy node with residential,
// datacenter and risk information. Its result must never decide connectivity.
func FetchIPPureRiskInfo(
	proxyId string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
) (map[string]interface{}, error) {
	return FetchIPPureRiskInfoWithClash(proxyId, proxies, xrayMgr, singboxMgr, nil)
}

func FetchIPPureRiskInfoWithClash(
	proxyId string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
) (map[string]interface{}, error) {
	return FetchIPPureRiskInfoWithClashContext(context.Background(), proxyId, proxies, xrayMgr, singboxMgr, clashMgr)
}

func FetchIPPureRiskInfoWithClashContext(
	ctx context.Context,
	proxyId string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
) (map[string]interface{}, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	log := logger.New("IPPure")
	src := ""
	for _, item := range proxies {
		if strings.EqualFold(item.ProxyId, proxyId) {
			src = strings.TrimSpace(item.ProxyConfig)
			break
		}
	}
	if src == "" {
		log.Warn("IPPure 检测跳过：未找到代理配置", logger.F("proxy_id", proxyId), logger.F("proxy_count", len(proxies)))
		return nil, fmt.Errorf("未找到代理配置")
	}
	log.Info("IPPure 检测开始", logger.F("proxy_id", proxyId), logger.F("proxy_type", describeProxySource(src)), logger.F("request_route", "proxy_node"))

	client, err := buildIPPureHTTPClient(src, proxyId, proxies, xrayMgr, singboxMgr, clashMgr, 20*time.Second)
	if err != nil {
		log.Warn("IPPure 补充请求客户端创建失败，不影响节点健康", logger.F("proxy_id", proxyId), logger.F("error", err.Error()))
		return nil, err
	}
	defer client.CloseIdleConnections()

	result, status, attempts, err := fetchIPPureJSONWithClientContext(ctx, client, defaultIPPureInfoURL)
	if err != nil {
		log.Warn("IPPure 补充请求失败，不影响节点健康", logger.F("proxy_id", proxyId), logger.F("attempts", attempts), logger.F("error", err.Error()))
		return nil, err
	}
	log.Info("IPPure 检测完成", logger.F("proxy_id", proxyId), logger.F("status", status), logger.F("attempts", attempts), logger.F("request_route", "proxy_node"))
	return result, nil
}

// FetchIPPureRiskInfoWithUpstream checks the final exit of an already-established
// complete chain rather than the front proxy alone.
func FetchIPPureRiskInfoWithUpstream(proxyID, upstream string, timeout time.Duration) (map[string]interface{}, error) {
	return FetchIPPureRiskInfoWithUpstreamContext(context.Background(), proxyID, upstream, timeout)
}

func FetchIPPureRiskInfoWithUpstreamContext(ctx context.Context, proxyID, upstream string, timeout time.Duration) (map[string]interface{}, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	log := logger.New("IPPure")
	log.Info("IPPure 检测开始", logger.F("proxy_id", proxyID), logger.F("request_route", "complete_chain"))
	client, err := buildIPPureHTTPClient(upstream, proxyID, nil, nil, nil, nil, timeout)
	if err != nil {
		return nil, err
	}
	defer client.CloseIdleConnections()
	result, status, attempts, err := fetchIPPureJSONWithClientContext(ctx, client, defaultIPPureInfoURL)
	if err != nil {
		return nil, err
	}
	log.Info("IPPure 检测完成", logger.F("proxy_id", proxyID), logger.F("status", status), logger.F("attempts", attempts), logger.F("request_route", "complete_chain"))
	return result, nil
}

func fetchIPPureJSONWithClientContext(ctx context.Context, client *http.Client, endpoint string) (map[string]interface{}, int, int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if client == nil {
		return nil, 0, 0, fmt.Errorf("IPPure HTTP 客户端未配置")
	}
	var lastErr error
	for attempt := 1; attempt <= 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, 0, attempt, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Cache-Control", "no-cache")
		req.Header.Set("User-Agent", "TraceBrowser/1.0")
		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, 0, attempt, ctx.Err()
			}
			lastErr = fmt.Errorf("调用 IPPure 接口失败: %w", err)
			if attempt < 2 && isTransientIPPureError(err) {
				if err := waitIPPureRetry(ctx); err != nil {
					return nil, 0, attempt, err
				}
				continue
			}
			return nil, 0, attempt, lastErr
		}
		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("读取 IPPure 响应失败: %w", readErr)
			if attempt < 2 && isTransientIPPureError(readErr) {
				if err := waitIPPureRetry(ctx); err != nil {
					return nil, resp.StatusCode, attempt, err
				}
				continue
			}
			return nil, resp.StatusCode, attempt, lastErr
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, resp.StatusCode, attempt, fmt.Errorf("IPPure HTTP %d: %s", resp.StatusCode, bodySnippet(body, 180))
		}
		var result map[string]interface{}
		if err := json.Unmarshal(body, &result); err != nil {
			return nil, resp.StatusCode, attempt, fmt.Errorf("IPPure JSON 解析失败: %w", err)
		}
		return result, resp.StatusCode, attempt, nil
	}
	return nil, 0, 2, lastErr
}

func isTransientIPPureError(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		strings.Contains(text, "connection reset") || strings.Contains(text, "connection was aborted") ||
		strings.Contains(text, "wsarecv") || strings.Contains(text, "tls handshake timeout")
}

func waitIPPureRetry(ctx context.Context) error {
	timer := time.NewTimer(250 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func buildIPPureHTTPClient(
	src string,
	proxyId string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
	timeout time.Duration,
) (*http.Client, error) {
	client, err := buildProxyHTTPClient(src, proxyId, proxies, xrayMgr, singboxMgr, clashMgr, timeout)
	if err != nil {
		return nil, err
	}
	configureIPPureHTTPClient(client)
	return client, nil
}

// IPPure worked reliably with HTTP/2 before the generic one-shot probe
// transport was hardened for unrelated health endpoints. Restore those
// provider-specific settings without changing the global probe transport.
func configureIPPureHTTPClient(client *http.Client) {
	if client == nil {
		return
	}
	var transport *http.Transport
	switch value := client.Transport.(type) {
	case *http.Transport:
		transport = value
	case *cleanupRoundTripper:
		transport = value.transport
	}
	if transport == nil {
		return
	}
	transport.DisableKeepAlives = false
	transport.IdleConnTimeout = 30 * time.Second
	transport.MaxIdleConns = 4
	transport.MaxIdleConnsPerHost = 2
	transport.ForceAttemptHTTP2 = true
}

func bodySnippet(body []byte, max int) string {
	s := strings.TrimSpace(string(body))
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func describeProxySource(src string) string {
	lower := strings.ToLower(strings.TrimSpace(src))
	switch {
	case lower == "", lower == "direct://", lower == "__direct__":
		return "direct"
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		return "http"
	case strings.HasPrefix(lower, "socks5://"):
		return "socks5"
	case IsClashNativeProtocol(src):
		return "mihomo"
	case strings.HasPrefix(lower, "hysteria2://"), strings.HasPrefix(lower, "hy2://"):
		return "sing-box"
	default:
		return "xray"
	}
}

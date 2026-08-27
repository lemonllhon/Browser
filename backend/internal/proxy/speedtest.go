package proxy

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/metacubex/mihomo/adapter"
	C "github.com/metacubex/mihomo/constant"
	"gopkg.in/yaml.v3"

	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
)

// ─── Clash 标准测延迟 URL ───
// 使用轻量 HTTP HEAD 请求与 Clash 客户端保持一致

const defaultTestURL = "http://www.gstatic.com/generate_204"

// SpeedTestConfig 测延迟参数
type SpeedTestConfig struct {
	Timeout    time.Duration
	TCPTimeout time.Duration
	URLs       []string
}

var DefaultSpeedTestConfig = SpeedTestConfig{
	Timeout:    10 * time.Second,
	TCPTimeout: 5 * time.Second,
}

// ─── 对外入口 ───

// SpeedTest 使用代理链路执行轻量延迟探测。
// 这里只测一次 HTTP HEAD 往返延迟，不下载页面或文件。
func SpeedTest(
	proxyId string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	cfg *SpeedTestConfig,
) TestResult {
	return SpeedTestWithClash(proxyId, proxies, xrayMgr, singboxMgr, nil, cfg)
}

func SpeedTestWithClash(
	proxyId string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
	cfg *SpeedTestConfig,
) TestResult {
	return SpeedTestWithClashContext(context.Background(), proxyId, proxies, xrayMgr, singboxMgr, clashMgr, cfg)
}

// SpeedTestWithClashContext is the shutdown-aware variant used by the unified
// probe service. The request and any bridge wait can be cancelled when the
// desktop application begins to exit.
func SpeedTestWithClashContext(
	ctx context.Context,
	proxyId string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
	cfg *SpeedTestConfig,
) TestResult {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return TestResult{ProxyId: proxyId, Error: err.Error()}
	}
	log := logger.New("SpeedTest")

	if cfg == nil {
		c := DefaultSpeedTestConfig
		cfg = &c
	}

	// 查找代理配置
	src := ""
	for _, item := range proxies {
		if strings.EqualFold(item.ProxyId, proxyId) {
			src = strings.TrimSpace(item.ProxyConfig)
			break
		}
	}
	if src == "" {
		return TestResult{ProxyId: proxyId, Ok: false, Error: "代理配置为空"}
	}

	if strings.ToLower(src) == "direct://" {
		return TestResult{ProxyId: proxyId, Ok: true, LatencyMs: 0}
	}

	testURL := defaultTestURL
	if len(cfg.URLs) > 0 {
		testURL = cfg.URLs[0]
	}

	if RequiresClashBridge(src, proxies, proxyId) && clashMgr != nil {
		return bridgeDelayTestContext(ctx, proxyId, src, proxies, xrayMgr, singboxMgr, clashMgr, testURL, cfg.Timeout)
	}
	if IsSingBoxProtocol(src) && singboxMgr != nil {
		return bridgeDelayTestContext(ctx, proxyId, src, proxies, xrayMgr, singboxMgr, clashMgr, testURL, cfg.Timeout)
	}
	if RequiresBridge(src, proxies, proxyId) && xrayMgr != nil {
		return bridgeDelayTestContext(ctx, proxyId, src, proxies, xrayMgr, singboxMgr, clashMgr, testURL, cfg.Timeout)
	}

	// 将代理配置转换为 mihomo mapping
	mapping, err := proxyConfigToMapping(src)
	if err != nil {
		log.Warn("延迟探测代理配置解析失败",
			logger.F("proxy_id", proxyId),
			logger.F("error", err.Error()),
		)
		return TestResult{ProxyId: proxyId, Ok: false, Error: fmt.Sprintf("代理配置解析失败: %v", err)}
	}

	// 使用 mihomo adapter.ParseProxy 创建代理实例
	proxyInstance, err := adapter.ParseProxy(mapping)
	if err != nil {
		log.Warn("延迟探测 mihomo 代理创建失败",
			logger.F("proxy_id", proxyId),
			logger.F("error", err.Error()),
			logger.F("type", mapping["type"]),
		)
		return TestResult{ProxyId: proxyId, Ok: false, Error: fmt.Sprintf("代理创建失败: %v", err)}
	}
	defer proxyInstance.Close()

	// 对普通代理也使用同一套一次请求的测延迟口径
	return unifiedDelayTestContext(ctx, proxyId, proxyInstance, testURL, cfg.Timeout)
}

func bridgeDelayTest(
	proxyId string,
	src string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
	testURL string,
	timeout time.Duration,
) TestResult {
	return bridgeDelayTestContext(context.Background(), proxyId, src, proxies, xrayMgr, singboxMgr, clashMgr, testURL, timeout)
}

func bridgeDelayTestContext(
	ctx context.Context,
	proxyId string,
	src string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
	testURL string,
	timeout time.Duration,
) TestResult {
	client, err := buildProxyHTTPClient(src, proxyId, proxies, xrayMgr, singboxMgr, clashMgr, timeout)
	if err != nil {
		return TestResult{ProxyId: proxyId, Ok: false, Error: err.Error()}
	}
	return httpClientDelayTestContext(ctx, proxyId, client, testURL, timeout)
}

func httpClientDelayTest(proxyId string, client *http.Client, testURL string, timeout time.Duration) TestResult {
	return httpClientDelayTestContext(context.Background(), proxyId, client, testURL, timeout)
}

func httpClientDelayTestContext(parent context.Context, proxyId string, client *http.Client, testURL string, timeout time.Duration) TestResult {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	defer client.CloseIdleConnections()

	req, err := http.NewRequestWithContext(ctx, http.MethodHead, testURL, nil)
	if err != nil {
		return TestResult{ProxyId: proxyId, Ok: false, Error: fmt.Sprintf("URL 解析失败: %v", err)}
	}
	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return TestResult{ProxyId: proxyId, Ok: false, LatencyMs: latency, Error: err.Error()}
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return TestResult{ProxyId: proxyId, Ok: false, LatencyMs: latency, Error: fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}
	return TestResult{ProxyId: proxyId, Ok: true, LatencyMs: latency}
}

// DelayTestWithUpstream measures the complete chain exposed by a standard
// HTTP/HTTPS/SOCKS5 upstream. It uses exactly the same one-HEAD-request metric
// as direct single-node and batch probes.
func DelayTestWithUpstream(proxyID, upstream string, timeout time.Duration) TestResult {
	return DelayTestWithUpstreamContext(context.Background(), proxyID, upstream, timeout)
}

func DelayTestWithUpstreamContext(ctx context.Context, proxyID, upstream string, timeout time.Duration) TestResult {
	if timeout <= 0 {
		timeout = DefaultSpeedTestConfig.Timeout
	}
	client, err := buildProxyHTTPClient(upstream, proxyID, nil, nil, nil, nil, timeout)
	if err != nil {
		return TestResult{ProxyId: proxyID, Ok: false, Error: err.Error()}
	}
	return httpClientDelayTestContext(ctx, proxyID, client, defaultTestURL, timeout)
}

// unifiedDelayTest 通过 mihomo 代理适配器执行一次端到端 HTTP HEAD 请求。
// 旧实现会先预热连接，再复用同一条 net.Conn 发送第二个请求。该做法既
// 不能反映一次真实代理请求的延迟，也容易在批量并发时复用到已关闭的连接。
func unifiedDelayTest(proxyId string, px C.Proxy, testURL string, timeout time.Duration) TestResult {
	return unifiedDelayTestContext(context.Background(), proxyId, px, testURL, timeout)
}

func unifiedDelayTestContext(ctx context.Context, proxyId string, px C.Proxy, testURL string, timeout time.Duration) TestResult {
	// 解析目标地址
	addr, err := urlToMeta(testURL)
	if err != nil {
		return TestResult{ProxyId: proxyId, Ok: false, Error: fmt.Sprintf("URL 解析失败: %v", err)}
	}

	// 让 Transport 为这一次请求建立独立连接，避免手工复用 net.Conn。
	transport := &http.Transport{
		DialContext: func(dialCtx context.Context, _, _ string) (net.Conn, error) {
			return px.DialContext(dialCtx, &addr)
		},
		DisableKeepAlives: true,
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	defer client.CloseIdleConnections()

	return httpClientDelayTestContext(ctx, proxyId, client, testURL, timeout)
}

// urlToMeta 将 URL 转换为 mihomo Metadata
func urlToMeta(rawURL string) (C.Metadata, error) {
	var host string
	var portNum uint16
	if strings.HasPrefix(rawURL, "https://") {
		host = rawURL[len("https://"):]
		portNum = 443
	} else if strings.HasPrefix(rawURL, "http://") {
		host = rawURL[len("http://"):]
		portNum = 80
	} else {
		return C.Metadata{}, fmt.Errorf("不支持的 URL scheme")
	}
	// 去掉 path
	if idx := strings.Index(host, "/"); idx >= 0 {
		host = host[:idx]
	}
	// 检查是否有自定义端口
	if h, p, err := net.SplitHostPort(host); err == nil {
		host = h
		fmt.Sscanf(p, "%d", &portNum)
	}

	meta := C.Metadata{
		Host:    host,
		DstPort: portNum,
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		meta.DstIP = addr
	}
	return meta, nil
}

// ─── 代理配置转换为 mihomo mapping ───

func proxyConfigToMapping(src string) (map[string]any, error) {
	src = strings.TrimSpace(src)
	l := strings.ToLower(src)

	// http/https 直连代理
	if strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") {
		return parseStandardProxy(src, "http")
	}
	// socks5 直连代理
	if strings.HasPrefix(l, "socks5://") {
		return parseStandardProxy(src, "socks5")
	}

	// URI 格式（vmess:// vless:// 等）暂不支持直接转 mapping，降级
	if strings.Contains(l, "://") && !strings.Contains(l, "type:") {
		return nil, fmt.Errorf("URI 格式暂不支持: %s", l[:min(30, len(l))])
	}

	// Clash YAML 格式 → 直接解析
	return parseClashYAMLToMapping(src)
}

func parseStandardProxy(src string, proxyType string) (map[string]any, error) {
	rest := src[strings.Index(src, "://")+3:]

	var username, password, hostport string
	if atIdx := strings.LastIndex(rest, "@"); atIdx >= 0 {
		userInfo := rest[:atIdx]
		hostport = rest[atIdx+1:]
		parts := strings.SplitN(userInfo, ":", 2)
		username = parts[0]
		if len(parts) > 1 {
			password = parts[1]
		}
	} else {
		hostport = rest
	}
	hostport = strings.SplitN(hostport, "/", 2)[0]

	host, port := splitHostPort(hostport)
	if host == "" || port == 0 {
		return nil, fmt.Errorf("无法解析地址: %s", src)
	}

	mapping := map[string]any{
		"name":   "speedtest-proxy",
		"type":   proxyType,
		"server": host,
		"port":   port,
	}
	if username != "" {
		mapping["username"] = username
		mapping["password"] = password
	}
	return mapping, nil
}

func parseClashYAMLToMapping(src string) (map[string]any, error) {
	var payload interface{}
	if err := yaml.Unmarshal([]byte(src), &payload); err != nil {
		return nil, fmt.Errorf("YAML 解析失败: %v", err)
	}

	node := pickClashNode(payload)
	if node == nil {
		return nil, fmt.Errorf("无法提取 Clash 节点")
	}

	if _, ok := node["name"]; !ok {
		node["name"] = "speedtest-proxy"
	}

	return node, nil
}

func splitHostPort(hostport string) (string, int) {
	if strings.HasPrefix(hostport, "[") {
		if idx := strings.LastIndex(hostport, "]:"); idx >= 0 {
			host := hostport[1:idx]
			port := 0
			fmt.Sscanf(hostport[idx+2:], "%d", &port)
			return host, port
		}
		return strings.Trim(hostport, "[]"), 0
	}
	idx := strings.LastIndex(hostport, ":")
	if idx < 0 {
		return hostport, 0
	}
	host := hostport[:idx]
	port := 0
	fmt.Sscanf(hostport[idx+1:], "%d", &port)
	return host, port
}

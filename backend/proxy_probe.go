package backend

import (
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/logger"
	"ant-chrome/backend/internal/proxy"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// bridgeProbeMu protects the external bridge engines used by a probe. A
// single-node probe is reliable because it starts/uses one bridge at a time;
// starting several Xray/mihomo/sing-box bridge requests together can exhaust
// local ports/process resources and makes otherwise healthy nodes fail only in
// batch mode. Plain HTTP/SOCKS5 probes remain concurrent.
var bridgeProbeMu sync.Mutex

// 自有 Cloudflare Worker 不执行上游子请求，可按批量 worker 上限并发；
// 桥接型协议仍由 bridgeProbeMu 串行保护本地进程与端口资源。
var ipHealthProbeSlots = make(chan struct{}, 5)

var proxyProbeRunSequence atomic.Uint64

type proxyProbeTrace struct {
	RunID   string
	Trigger string
	Mode    string
	Index   int
	Total   int
}

func newProxyProbeRunID(kind string) string {
	kind = strings.TrimSpace(kind)
	if kind == "" {
		kind = "probe"
	}
	return fmt.Sprintf("%s-%d-%d", kind, time.Now().UnixMilli(), proxyProbeRunSequence.Add(1))
}

func normalizeProxyProbeTrigger(trigger string) string {
	trigger = strings.TrimSpace(trigger)
	if trigger == "" {
		return "unknown"
	}
	return trigger
}

func proxyProbeIdentity(proxyID string, proxies []config.BrowserProxy) (string, string, bool) {
	for _, item := range proxies {
		if !strings.EqualFold(item.ProxyId, proxyID) {
			continue
		}
		src := strings.TrimSpace(item.ProxyConfig)
		return strings.TrimSpace(item.ProxyName), proxySourceTypeForLog(src), proxyProbeNeedsBridge(proxyID, proxies)
	}
	return "", "unknown", false
}

func proxySourceTypeForLog(src string) string {
	lower := strings.ToLower(strings.TrimSpace(src))
	switch {
	case lower == "":
		return "empty"
	case lower == "direct://":
		return "direct"
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		return "http"
	case strings.HasPrefix(lower, "socks5://"):
		return "socks5"
	case strings.HasPrefix(lower, "ss://"):
		return "ss"
	case strings.HasPrefix(lower, "vmess://"):
		return "vmess"
	case strings.HasPrefix(lower, "vless://"):
		return "vless"
	case strings.HasPrefix(lower, "trojan://"):
		return "trojan"
	case strings.HasPrefix(lower, "hysteria2://"), strings.HasPrefix(lower, "hy2://"):
		return "hysteria2"
	case strings.HasPrefix(lower, "tuic://"):
		return "tuic"
	default:
		return "clash-yaml"
	}
}

func proxyProbeLogFields(trace proxyProbeTrace, proxyID string, proxies []config.BrowserProxy, attempt int) []logger.Field {
	proxyName, proxyType, bridge := proxyProbeIdentity(proxyID, proxies)
	return []logger.Field{
		logger.F("run_id", trace.RunID),
		logger.F("trigger", normalizeProxyProbeTrigger(trace.Trigger)),
		logger.F("mode", trace.Mode),
		logger.F("index", trace.Index),
		logger.F("total", trace.Total),
		logger.F("attempt", attempt),
		logger.F("proxy_id", proxyID),
		logger.F("proxy_name", proxyName),
		logger.F("proxy_type", proxyType),
		logger.F("bridge_serialized", bridge),
	}
}

func runProxySpeedProbeAttempt(proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager, trace proxyProbeTrace, attempt int) proxy.TestResult {
	log := logger.New("ProxyProbe")
	fields := proxyProbeLogFields(trace, proxyID, proxies, attempt)
	log.Info("代理测延迟开始", fields...)
	startedAt := time.Now()
	result := runProxySpeedProbe(proxyID, proxies, xrayMgr, singboxMgr, clashMgr)
	fields = append(fields,
		logger.F("ok", result.Ok),
		logger.F("latency_ms", result.LatencyMs),
		logger.F("duration_ms", time.Since(startedAt).Milliseconds()),
		logger.F("error", result.Error),
	)
	if result.Ok {
		log.Info("代理测延迟完成", fields...)
	} else {
		log.Warn("代理测延迟失败", fields...)
	}
	return result
}

func runProxyIPHealthProbeAttempt(proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager, trace proxyProbeTrace, attempt int) (map[string]interface{}, error) {
	log := logger.New("ProxyProbe")
	fields := proxyProbeLogFields(trace, proxyID, proxies, attempt)
	log.Info("代理 IP 健康检测开始", fields...)
	startedAt := time.Now()
	data, err := runProxyIPHealthProbe(proxyID, proxies, xrayMgr, singboxMgr, clashMgr)
	errorText := ""
	if err != nil {
		errorText = err.Error()
	}
	fields = append(fields,
		logger.F("ok", err == nil),
		logger.F("duration_ms", time.Since(startedAt).Milliseconds()),
		logger.F("error", errorText),
	)
	if err == nil {
		log.Info("代理 IP 健康检测完成", fields...)
	} else {
		log.Warn("代理 IP 健康检测失败", fields...)
	}
	return data, err
}

func proxyProbeNeedsBridge(proxyID string, proxies []config.BrowserProxy) bool {
	src := ""
	for _, item := range proxies {
		if strings.EqualFold(item.ProxyId, proxyID) {
			src = strings.TrimSpace(item.ProxyConfig)
			break
		}
	}
	if src == "" {
		return false
	}
	return proxy.RequiresClashBridge(src, nil, "") ||
		proxy.IsSingBoxProtocol(src) ||
		proxy.RequiresBridge(src, nil, "")
}

func runProxySpeedProbe(proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager) proxy.TestResult {
	if proxyProbeNeedsBridge(proxyID, proxies) {
		bridgeProbeMu.Lock()
		defer bridgeProbeMu.Unlock()
	}
	return proxy.SpeedTestWithClash(proxyID, proxies, xrayMgr, singboxMgr, clashMgr, nil)
}

func runProxyIPHealthProbe(proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager) (map[string]interface{}, error) {
	ipHealthProbeSlots <- struct{}{}
	defer func() { <-ipHealthProbeSlots }()
	if proxyProbeNeedsBridge(proxyID, proxies) {
		bridgeProbeMu.Lock()
		defer bridgeProbeMu.Unlock()
	}
	return proxy.FetchProxyHealthInfoWithClash(proxyID, proxies, xrayMgr, singboxMgr, clashMgr)
}

func shouldRetryProxyProbe(errorText string) bool {
	lower := strings.ToLower(strings.TrimSpace(errorText))
	if lower == "" || strings.Contains(lower, "代理配置为空") || strings.Contains(lower, "未找到代理配置") {
		return false
	}
	for _, marker := range []string{
		"timeout", "deadline", "connection", "connect", "dial", "reset", "refused", "eof",
		"桥接", "端口", "429", "502", "503", "504",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func runProxySpeedProbeWithRetry(proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager) proxy.TestResult {
	trace := proxyProbeTrace{RunID: newProxyProbeRunID("speed"), Trigger: "internal", Mode: "single", Index: 1, Total: 1}
	return runProxySpeedProbeWithRetryTrace(proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace)
}

func runProxySpeedProbeWithRetryTrace(proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager, trace proxyProbeTrace) proxy.TestResult {
	result := runProxySpeedProbeAttempt(proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace, 1)
	if result.Ok || !shouldRetryProxyProbe(result.Error) {
		return result
	}
	time.Sleep(300 * time.Millisecond)
	return runProxySpeedProbeAttempt(proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace, 2)
}

func runProxyIPHealthProbeWithRetry(proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager) (map[string]interface{}, error) {
	trace := proxyProbeTrace{RunID: newProxyProbeRunID("health"), Trigger: "internal", Mode: "single", Index: 1, Total: 1}
	return runProxyIPHealthProbeWithRetryTrace(proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace)
}

func runProxyIPHealthProbeWithRetryTrace(proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager, trace proxyProbeTrace) (map[string]interface{}, error) {
	data, err := runProxyIPHealthProbeAttempt(proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace, 1)
	if err == nil || !shouldRetryProxyProbe(err.Error()) {
		return data, err
	}
	time.Sleep(500 * time.Millisecond)
	return runProxyIPHealthProbeAttempt(proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace, 2)
}

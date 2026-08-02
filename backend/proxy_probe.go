package backend

import (
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/proxy"
	"strings"
	"sync"
	"time"
)

// bridgeProbeMu protects the external bridge engines used by a probe. A
// single-node probe is reliable because it starts/uses one bridge at a time;
// starting several Xray/mihomo/sing-box bridge requests together can exhaust
// local ports/process resources and makes otherwise healthy nodes fail only in
// batch mode. Plain HTTP/SOCKS5 probes remain concurrent.
var bridgeProbeMu sync.Mutex

// IPPure 对同一检测端点的请求不适合按测速并发度同时冲击；限制为两个
// 请求槽，避免批量时被端点限流或本机连接资源争用。
var ipHealthProbeSlots = make(chan struct{}, 2)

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
	return proxy.FetchIPPureInfoWithClash(proxyID, proxies, xrayMgr, singboxMgr, clashMgr)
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
	result := runProxySpeedProbe(proxyID, proxies, xrayMgr, singboxMgr, clashMgr)
	if result.Ok || !shouldRetryProxyProbe(result.Error) {
		return result
	}
	time.Sleep(300 * time.Millisecond)
	return runProxySpeedProbe(proxyID, proxies, xrayMgr, singboxMgr, clashMgr)
}

func runProxyIPHealthProbeWithRetry(proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager) (map[string]interface{}, error) {
	data, err := runProxyIPHealthProbe(proxyID, proxies, xrayMgr, singboxMgr, clashMgr)
	if err == nil || !shouldRetryProxyProbe(err.Error()) {
		return data, err
	}
	time.Sleep(500 * time.Millisecond)
	return runProxyIPHealthProbe(proxyID, proxies, xrayMgr, singboxMgr, clashMgr)
}

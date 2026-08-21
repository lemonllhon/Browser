package backend

import (
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
	"trace-browser/backend/internal/proxy"
	"context"
	"errors"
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
var bridgeProbeMu priorityProbeGate

type priorityProbeWaiter struct {
	ready     chan struct{}
	granted   bool
	cancelled bool
}

// priorityProbeGate keeps bridge creation serialized while allowing a user's
// single-node action to jump ahead of queued batch/background work after the
// currently running probe releases the slot.
type priorityProbeGate struct {
	mu       sync.Mutex
	held     bool
	priority []*priorityProbeWaiter
	normal   []*priorityProbeWaiter
}

func (g *priorityProbeGate) acquire(ctx context.Context, priority bool) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return false
	}
	waiter := &priorityProbeWaiter{ready: make(chan struct{})}
	g.mu.Lock()
	if !g.held {
		g.held = true
		g.mu.Unlock()
		return true
	}
	if priority {
		g.priority = append(g.priority, waiter)
	} else {
		g.normal = append(g.normal, waiter)
	}
	g.mu.Unlock()

	select {
	case <-waiter.ready:
		return true
	case <-ctx.Done():
		g.mu.Lock()
		if waiter.granted {
			g.mu.Unlock()
			g.release()
			return false
		}
		waiter.cancelled = true
		g.mu.Unlock()
		return false
	}
}

func (g *priorityProbeGate) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, queue := range []*[]*priorityProbeWaiter{&g.priority, &g.normal} {
		for len(*queue) > 0 {
			waiter := (*queue)[0]
			*queue = (*queue)[1:]
			if waiter.cancelled {
				continue
			}
			waiter.granted = true
			close(waiter.ready)
			return
		}
	}
	g.held = false
}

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
	return runProxySpeedProbeAttemptContext(context.Background(), proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace, attempt)
}

func runProxySpeedProbeAttemptContext(ctx context.Context, proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager, trace proxyProbeTrace, attempt int) proxy.TestResult {
	log := logger.New("ProxyProbe")
	fields := proxyProbeLogFields(trace, proxyID, proxies, attempt)
	log.Info("代理测延迟开始", fields...)
	startedAt := time.Now()
	result := runProxySpeedProbeContextWithPriority(ctx, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, isSingleInteractiveProbe(trace.Trigger))
	if ctx.Err() != nil {
		return result
	}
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
	return runProxyIPHealthProbeAttemptContext(context.Background(), proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace, attempt)
}

func runProxyIPHealthProbeAttemptContext(ctx context.Context, proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager, trace proxyProbeTrace, attempt int) (map[string]interface{}, error) {
	return runProxyIPHealthProbeAttemptContextProgress(ctx, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace, attempt, nil)
}

func runProxyIPHealthProbeAttemptContextProgress(ctx context.Context, proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager, trace proxyProbeTrace, attempt int, progress func(stage string)) (map[string]interface{}, error) {
	log := logger.New("ProxyProbe")
	fields := proxyProbeLogFields(trace, proxyID, proxies, attempt)
	log.Info("代理 IP 健康检测开始", fields...)
	startedAt := time.Now()
	data, err := runProxyIPHealthProbeContextWithPriorityProgress(ctx, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, isSingleInteractiveProbe(trace.Trigger), progress)
	if ctx.Err() != nil {
		return data, ctx.Err()
	}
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
	return runProxySpeedProbeContext(context.Background(), proxyID, proxies, xrayMgr, singboxMgr, clashMgr)
}

func runProxySpeedProbeContext(ctx context.Context, proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager) proxy.TestResult {
	return runProxySpeedProbeContextWithPriority(ctx, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, false)
}

func runProxySpeedProbeContextWithPriority(ctx context.Context, proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager, priority bool) proxy.TestResult {
	if proxyProbeNeedsBridge(proxyID, proxies) {
		if !acquireBridgeProbe(ctx, priority) {
			return proxy.TestResult{ProxyId: proxyID, Error: "代理检测已因应用关闭而取消"}
		}
		defer releaseBridgeProbe()
	}
	return proxy.SpeedTestWithClashContext(ctx, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, nil)
}

func runProxyIPHealthProbe(proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager) (map[string]interface{}, error) {
	return runProxyIPHealthProbeContext(context.Background(), proxyID, proxies, xrayMgr, singboxMgr, clashMgr)
}

func runProxyIPHealthProbeContext(ctx context.Context, proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager) (map[string]interface{}, error) {
	return runProxyIPHealthProbeContextWithPriority(ctx, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, false)
}

func runProxyIPHealthProbeContextWithPriority(ctx context.Context, proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager, priority bool) (map[string]interface{}, error) {
	return runProxyIPHealthProbeContextWithPriorityProgress(ctx, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, priority, nil)
}

func runProxyIPHealthProbeContextWithPriorityProgress(ctx context.Context, proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager, priority bool, progress func(stage string)) (map[string]interface{}, error) {
	// Bridge-backed protocols are already serialized by bridgeProbeMu. They
	// must not occupy all five generic health slots while waiting for that
	// bridge, otherwise a manual single-node check cannot overtake a batch.
	if proxyProbeNeedsBridge(proxyID, proxies) {
		reportProxyProbeProgress(progress, "wait_bridge")
		if !acquireBridgeProbe(ctx, priority) {
			return nil, ctx.Err()
		}
		defer releaseBridgeProbe()
		reportProxyProbeProgress(progress, "ip_health_request")
		return runBoundedProxyIPHealthRequest(ctx, proxyIPHealthExecutionTimeout, func(requestCtx context.Context) (map[string]interface{}, error) {
			return proxy.FetchProxyHealthInfoWithClashContext(requestCtx, proxyID, proxies, xrayMgr, singboxMgr, clashMgr)
		})
	}
	reportProxyProbeProgress(progress, "wait_health_slot")
	select {
	case ipHealthProbeSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-ipHealthProbeSlots }()
	reportProxyProbeProgress(progress, "ip_health_request")
	return runBoundedProxyIPHealthRequest(ctx, proxyIPHealthExecutionTimeout, func(requestCtx context.Context) (map[string]interface{}, error) {
		return proxy.FetchProxyHealthInfoWithClashContext(requestCtx, proxyID, proxies, xrayMgr, singboxMgr, clashMgr)
	})
}

// runBoundedProxyIPHealthRequest starts the request deadline only after the
// worker has acquired its bridge/health slot. Batch queue time must not consume
// a node's own exit-IP request budget; otherwise later nodes fail in a batch
// even though the same node succeeds when checked alone.
func runBoundedProxyIPHealthRequest(parent context.Context, timeout time.Duration, fetch func(context.Context) (map[string]interface{}, error)) (map[string]interface{}, error) {
	requestCtx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	data, err := fetch(requestCtx)
	if errors.Is(requestCtx.Err(), context.DeadlineExceeded) && parent.Err() == nil {
		return data, fmt.Errorf("获取出口 IP 超时（%d 秒）", int(timeout/time.Second))
	}
	return data, err
}

func acquireBridgeProbe(ctx context.Context, priority bool) bool {
	return bridgeProbeMu.acquire(ctx, priority)
}

func releaseBridgeProbe() {
	bridgeProbeMu.release()
}

func isSingleInteractiveProbe(trigger string) bool {
	return strings.EqualFold(strings.TrimSpace(trigger), "manual")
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

func shouldRetryIPHealthProbe(errorText string) bool {
	lower := strings.ToLower(strings.TrimSpace(errorText))
	// A bounded endpoint timeout has already consumed the complete allowance
	// for that endpoint and its fallbacks. Repeating the whole chain only makes
	// a single click feel hung; transient EOF/reset/bridge-start failures still
	// get one retry.
	if strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline") {
		return false
	}
	return shouldRetryProxyProbe(errorText)
}

func runProxySpeedProbeWithRetry(proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager) proxy.TestResult {
	trace := proxyProbeTrace{RunID: newProxyProbeRunID("speed"), Trigger: "internal", Mode: "single", Index: 1, Total: 1}
	return runProxySpeedProbeWithRetryTrace(proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace)
}

func runProxySpeedProbeWithRetryTrace(proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager, trace proxyProbeTrace) proxy.TestResult {
	return runProxySpeedProbeWithRetryTraceContext(context.Background(), proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace)
}

func runProxySpeedProbeWithRetryTraceContext(ctx context.Context, proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager, trace proxyProbeTrace) proxy.TestResult {
	if ctx.Err() != nil {
		return proxy.TestResult{ProxyId: proxyID, Error: ctx.Err().Error()}
	}
	result := runProxySpeedProbeAttemptContext(ctx, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace, 1)
	if result.Ok || !shouldRetryProxyProbe(result.Error) {
		return result
	}
	if !waitForProbeContext(ctx, 300*time.Millisecond) {
		return proxy.TestResult{ProxyId: proxyID, Error: ctx.Err().Error()}
	}
	return runProxySpeedProbeAttemptContext(ctx, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace, 2)
}

func runProxyIPHealthProbeWithRetry(proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager) (map[string]interface{}, error) {
	trace := proxyProbeTrace{RunID: newProxyProbeRunID("health"), Trigger: "internal", Mode: "single", Index: 1, Total: 1}
	return runProxyIPHealthProbeWithRetryTrace(proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace)
}

func runProxyIPHealthProbeWithRetryTrace(proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager, trace proxyProbeTrace) (map[string]interface{}, error) {
	return runProxyIPHealthProbeWithRetryTraceContext(context.Background(), proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace)
}

func runProxyIPHealthProbeWithRetryTraceContext(ctx context.Context, proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager, trace proxyProbeTrace) (map[string]interface{}, error) {
	return runProxyIPHealthProbeWithRetryTraceContextProgress(ctx, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace, nil)
}

func runProxyIPHealthProbeWithRetryTraceContextProgress(ctx context.Context, proxyID string, proxies []config.BrowserProxy, xrayMgr *proxy.XrayManager, singboxMgr *proxy.SingBoxManager, clashMgr *proxy.ClashBridgeManager, trace proxyProbeTrace, progress func(stage string)) (map[string]interface{}, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	data, err := runProxyIPHealthProbeAttemptContextProgress(ctx, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace, 1, progress)
	if err == nil || !shouldRetryIPHealthProbe(err.Error()) {
		return data, err
	}
	if !waitForProbeContext(ctx, 500*time.Millisecond) {
		return nil, ctx.Err()
	}
	reportProxyProbeProgress(progress, "retry_request")
	return runProxyIPHealthProbeAttemptContextProgress(ctx, proxyID, proxies, xrayMgr, singboxMgr, clashMgr, trace, 2, progress)
}

package proxy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"

	"gopkg.in/yaml.v3"
)

const (
	xrayBridgeIdleTTL         = 45 * time.Second
	xrayBridgeCleanupInterval = 15 * time.Second
)

// XrayManager Xray 桥接管理器。协议识别、节点解析、链式配置生成保留在
// 本管理器内；实例生命周期由 EnginePool + embedded 适配器承担，公开方法
// 签名保持不变。
type XrayManager struct {
	Config       *config.Config
	AppRoot      string // 应用根目录，所有相对路径基于此解析
	OnBridgeDied func(key string, err error)
	pool         *EnginePool
}

// NewXrayManager 创建 Xray 管理器
func NewXrayManager(cfg *config.Config, appRoot string) *XrayManager {
	manager := &XrayManager{
		Config:  cfg,
		AppRoot: appRoot,
	}
	manager.pool = newEnginePool(EngineKindXray, enginePoolConfig{
		IdleTTL:         xrayBridgeIdleTTL,
		CleanupInterval: xrayBridgeCleanupInterval,
	}, "Xray")
	manager.pool.SetOnDied(func(key string, err error) {
		if manager.OnBridgeDied != nil {
			manager.OnBridgeDied(key, err)
		}
	})
	manager.pool.StartCleanupLoop()
	return manager
}

// ValidateProxyConfig 验证代理配置是否支持
// 返回: supported bool, errorMsg string
func ValidateProxyConfig(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (bool, string) {
	src := strings.TrimSpace(proxyConfig)
	found := false
	if proxyId != "" {
		for _, item := range proxies {
			if strings.EqualFold(item.ProxyId, proxyId) {
				src = strings.TrimSpace(item.ProxyConfig)
				found = true
				break
			}
		}
		if !found {
			// 兼容模式：如果 profile 内仍保留了可解析的 proxyConfig，则允许回退使用。
			// 这样可兼容历史版本中 proxyId 失效后的启动流程，避免升级后强制手工重绑。
			if src == "" {
				return false, fmt.Sprintf("代理链路不可用：代理池节点已不存在（proxyId=%s）。可能因订阅刷新后节点下线或被删除，请重新选择代理后再启动。", proxyId)
			}
		}
	}
	if src == "" {
		return true, "" // 无代理配置，允许启动
	}
	if strings.EqualFold(src, "direct://") {
		return true, ""
	}
	l := strings.ToLower(src)
	// 标准代理格式，支持
	if strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "socks5://") {
		return true, ""
	}
	// Clash YAML/config nodes are supported natively by mihomo/Clash.Meta.
	if IsClashNativeProtocol(src) {
		if err := ValidateClashNativeConfig(src); err != nil {
			return false, fmt.Sprintf("代理配置解析失败: %v", err)
		}
		return true, ""
	}
	// hysteria2/tuic/anytls 通过 sing-box 支持，先做可解析性校验
	if IsSingBoxProtocol(src) {
		if _, err := BuildSingBoxOutbound(src); err != nil {
			return false, fmt.Sprintf("代理配置解析失败: %v", err)
		}
		return true, ""
	}

	// 其余协议交给统一解析器校验，防止无效字符串被当成代理参数透传给 Chrome
	standardProxy, outbound, err := ParseProxyNode(src)
	if err != nil {
		return false, fmt.Sprintf("代理配置解析失败: %v", err)
	}
	if strings.TrimSpace(standardProxy) == "" && outbound == nil {
		return false, "代理配置无效"
	}
	return true, ""
}

// RequiresBridge 判断是否需要 Xray 桥接
// 注意: Xray 仅支持 vless/vmess/trojan/shadowsocks 等协议
// hysteria2/tuic/anytls 等协议需要使用 sing-box
func RequiresBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) bool {
	src := strings.TrimSpace(proxyConfig)
	if proxyId != "" {
		for _, item := range proxies {
			if strings.EqualFold(item.ProxyId, proxyId) {
				src = strings.TrimSpace(item.ProxyConfig)
				break
			}
		}
	}
	if src == "" {
		return false
	}
	l := strings.ToLower(src)
	// 标准代理格式，不需要桥接
	if strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "socks5://") {
		return false
	}
	// sing-box 协议不触发 Xray 桥接
	if IsSingBoxProtocol(src) {
		return false
	}
	// Xray 支持的协议
	if strings.HasPrefix(l, "vmess://") || strings.HasPrefix(l, "vless://") || strings.HasPrefix(l, "trojan://") || strings.HasPrefix(l, "ss://") {
		return true
	}
	// Clash 格式需要进一步检查类型
	if strings.HasPrefix(l, "clash://") || strings.Contains(l, "type:") || strings.Contains(l, "proxies:") {
		return true
	}
	return false
}

// EnsureBridge 确保 Xray 桥接运行，用于临时请求场景。
func (m *XrayManager) EnsureBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, error) {
	socksURL, _, err := m.ensureBridge(proxyConfig, proxies, proxyId, "", false)
	return socksURL, err
}

// EnsureProbeBridge creates a bridge for a short-lived probe. The returned
// release function must be called after the HTTP client is closed.
func (m *XrayManager) EnsureProbeBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, func(), error) {
	socksURL, key, err := m.ensureBridge(proxyConfig, proxies, proxyId, "", true)
	if err != nil {
		return "", nil, err
	}
	return socksURL, func() { m.ReleaseProbeBridge(key) }, nil
}

// AcquireBridge 获取一个带引用计数的 Xray 桥接，用于浏览器实例等长生命周期场景。
func (m *XrayManager) AcquireBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, string, error) {
	return m.ensureBridge(proxyConfig, proxies, proxyId, "", true)
}

// AcquireChainedBridge starts (or reuses) an Xray bridge whose final outbound
// establishes its own transport through frontUpstream. frontUpstream must be a
// standard HTTP/HTTPS/SOCKS5 URL, usually returned by another bridge manager.
func (m *XrayManager) AcquireChainedBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string) (string, string, error) {
	if strings.TrimSpace(frontUpstream) == "" {
		return "", "", fmt.Errorf("前置代理地址不能为空")
	}
	return m.ensureBridge(proxyConfig, proxies, proxyId, frontUpstream, true)
}

// BeginShutdown closes the admission gate before the application starts
// stopping engines, preventing an in-flight probe from registering a new
// xray after StopAll has taken its snapshot.
func (m *XrayManager) BeginShutdown() {
	m.pool.BeginShutdown()
}

// ReleaseBridge 释放一个已占用的桥接引用；空闲桥接会由后台回收协程延迟清理。
func (m *XrayManager) ReleaseBridge(key string) {
	m.pool.release(key, false)
}

// ReleaseProbeBridge releases one temporary probe reference and stops the
// engine immediately when no long-lived browser reference still uses it.
func (m *XrayManager) ReleaseProbeBridge(key string) {
	m.pool.release(key, true)
}

// StopAll 关闭所有 xray 桥接引擎。
func (m *XrayManager) StopAll() {
	m.pool.StopAll()
}

func (m *XrayManager) ensureBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string, pin bool) (string, string, error) {
	return m.ensureBridgeContext(context.Background(), proxyConfig, proxies, proxyId, frontUpstream, pin)
}

func (m *XrayManager) AcquireBridgeContext(ctx context.Context, proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, string, error) {
	return m.ensureBridgeContext(ctx, proxyConfig, proxies, proxyId, "", true)
}

func (m *XrayManager) AcquireChainedBridgeContext(ctx context.Context, proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string) (string, string, error) {
	if strings.TrimSpace(frontUpstream) == "" {
		return "", "", fmt.Errorf("前置代理地址不能为空")
	}
	return m.ensureBridgeContext(ctx, proxyConfig, proxies, proxyId, frontUpstream, true)
}

func (m *XrayManager) ensureBridgeContext(ctx context.Context, proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string, pin bool) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	log := logger.New("Xray")
	if m.pool.isStopping() {
		return "", "", fmt.Errorf("xray 管理器正在关闭")
	}
	src := strings.TrimSpace(proxyConfig)
	dnsServers := ""
	if proxyId != "" {
		for _, item := range proxies {
			if strings.EqualFold(item.ProxyId, proxyId) {
				src = strings.TrimSpace(item.ProxyConfig)
				dnsServers = item.DnsServers
				break
			}
		}
	}
	if src == "" {
		return "", "", fmt.Errorf("未找到代理节点")
	}
	src = normalizeNodeScheme(src)
	standardProxy, outbound, err := ParseProxyNode(src)
	if err != nil {
		log.Error("节点解析失败", logger.F("error", err))
		return "", "", err
	}
	if standardProxy != "" && strings.TrimSpace(frontUpstream) == "" {
		return standardProxy, "", nil
	}
	var frontOutbound map[string]interface{}
	if strings.TrimSpace(frontUpstream) != "" {
		if standardProxy != "" {
			outbound, err = buildXrayStandardOutbound(standardProxy, "proxy-out")
			if err != nil {
				return "", "", fmt.Errorf("最终出口节点无法用于链式代理: %w", err)
			}
		}
		if outbound == nil {
			return "", "", fmt.Errorf("最终出口节点解析失败")
		}
		frontOutbound, err = buildXrayStandardOutbound(frontUpstream, "chain-front")
		if err != nil {
			return "", "", fmt.Errorf("前置代理无法用于链式代理: %w", err)
		}
		outbound["tag"] = "proxy-out"
		outbound["proxySettings"] = map[string]interface{}{
			"tag":            "chain-front",
			"transportLayer": true,
		}
	}
	if outbound == nil {
		return "", "", fmt.Errorf("节点解析失败")
	}
	key := computeNodeKey(src + "\x00" + dnsServers + "\x00chain:" + strings.TrimSpace(frontUpstream))

	spec := &EngineSpec{
		Kind:          EngineKindXray,
		NodeKey:       key,
		Config:        src,
		DNSServers:    dnsServers,
		FrontUpstream: strings.TrimSpace(frontUpstream),
		ListenHost:    "127.0.0.1",
	}

	socksURL, err := m.pool.acquireContext(ctx, spec, pin, func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		return m.buildEngine(key, outbound, frontOutbound, spec, reservation)
	})
	if err != nil {
		return "", "", err
	}
	return socksURL, key, nil
}

// buildEngine constructs the embedded engine backend for the node.
func (m *XrayManager) buildEngine(key string, outbound map[string]interface{}, frontOutbound map[string]interface{}, spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
	return newXrayEmbeddedEngine(spec, outbound, frontOutbound, reservation)
}

// parseDnsConfig 解析 DNS 配置，支持两种格式：
// 1. Clash dns: YAML 块（含 nameserver/fallback 等字段）
// 2. 逗号分隔的 IP 列表（兼容旧格式）
// 返回 xray dns 配置 map，若无有效配置则返回 nil
//
// 注意：xray dns.servers 只支持纯 IP 或 DoH（https://）地址，
// 不支持 Clash 的 tls:// 格式（DoT），会被自动过滤。
func parseDnsConfig(raw string) map[string]interface{} {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	// 尝试解析 Clash dns: YAML 块
	type clashDns struct {
		Enable     bool     `yaml:"enable"`
		Nameserver []string `yaml:"nameserver"`
		Fallback   []string `yaml:"fallback"`
	}
	type clashDnsWrapper struct {
		Dns clashDns `yaml:"dns"`
	}

	var wrapper clashDnsWrapper
	if err := yaml.Unmarshal([]byte(raw), &wrapper); err == nil && len(wrapper.Dns.Nameserver) > 0 {
		servers := make([]interface{}, 0)
		for _, s := range wrapper.Dns.Nameserver {
			if s = strings.TrimSpace(s); s != "" && isXrayDnsAddr(s) {
				servers = append(servers, s)
			}
		}
		for _, s := range wrapper.Dns.Fallback {
			if s = strings.TrimSpace(s); s != "" && isXrayDnsAddr(s) {
				servers = append(servers, s)
			}
		}
		if len(servers) > 0 {
			return map[string]interface{}{"servers": servers}
		}
	}

	// 兼容旧格式：逗号分隔的 IP 列表
	var result []string
	for _, s := range strings.Split(raw, ",") {
		if s = strings.TrimSpace(s); s != "" && isXrayDnsAddr(s) {
			result = append(result, s)
		}
	}
	if len(result) > 0 {
		servers := make([]interface{}, len(result))
		for i, s := range result {
			servers[i] = s
		}
		return map[string]interface{}{"servers": servers}
	}
	return nil
}

// isXrayDnsAddr 判断 DNS 地址是否为 xray 支持的格式。
// xray 支持：纯 IP（如 8.8.8.8）、IP:port（如 8.8.8.8:53）、
// DoH（https://...）、localhost。
// 不支持：Clash 的 tls:// 格式（DoT）。
func isXrayDnsAddr(s string) bool {
	l := strings.ToLower(s)
	if strings.HasPrefix(l, "tls://") {
		return false
	}
	return true
}

// buildXrayConfigJSON renders the xray JSON configuration for the embedded
// backend (parsed in memory). An empty logFile disables xray logging
// entirely; a non-empty one keeps the legacy per-instance error log file.
func buildXrayConfigJSON(outbound map[string]interface{}, frontOutbound map[string]interface{}, port int, dnsServers string, logFile string) ([]byte, error) {
	outbounds := []interface{}{outbound}
	if frontOutbound != nil {
		outbounds = append(outbounds, frontOutbound)
	}
	outbounds = append(outbounds,
		map[string]interface{}{
			"protocol": "direct",
			"tag":      "direct",
		},
		map[string]interface{}{
			"protocol": "blackhole",
			"tag":      "block",
		},
	)
	logCfg := map[string]interface{}{"loglevel": "none"}
	if strings.TrimSpace(logFile) != "" {
		logCfg = map[string]interface{}{
			"loglevel": "info",
			"error":    logFile,
		}
	}
	cfg := map[string]interface{}{
		"log": logCfg,
		"inbounds": []interface{}{
			map[string]interface{}{
				"tag":      "socks-in",
				"port":     port,
				"listen":   "127.0.0.1",
				"protocol": "socks",
				"settings": map[string]interface{}{
					"udp": true,
				},
				"sniffing": map[string]interface{}{
					"enabled": false,
				},
			},
		},
		"outbounds": outbounds,
		"routing": map[string]interface{}{
			"rules": []interface{}{
				map[string]interface{}{
					"type":        "field",
					"inboundTag":  []string{"socks-in"},
					"outboundTag": "proxy-out",
				},
			},
		},
	}
	if dnsCfg := parseDnsConfig(dnsServers); dnsCfg != nil {
		cfg["dns"] = dnsCfg
	}
	return json.MarshalIndent(cfg, "", "  ")
}

func buildXrayStandardOutbound(rawURL string, tag string) (map[string]interface{}, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("代理地址格式无效")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 {
		return nil, fmt.Errorf("代理地址缺少有效端口")
	}
	server := map[string]interface{}{"address": u.Hostname(), "port": port}
	if u.User != nil {
		username := u.User.Username()
		password, _ := u.User.Password()
		if username != "" || password != "" {
			server["users"] = []interface{}{map[string]interface{}{"user": username, "pass": password}}
		}
	}
	outbound := map[string]interface{}{"tag": tag}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		outbound["protocol"] = "http"
		outbound["settings"] = map[string]interface{}{"servers": []interface{}{server}}
		if strings.EqualFold(u.Scheme, "https") {
			outbound["streamSettings"] = map[string]interface{}{
				"network":  "tcp",
				"security": "tls",
				"tlsSettings": map[string]interface{}{
					"serverName": u.Hostname(),
				},
			}
		}
	case "socks5", "socks":
		outbound["protocol"] = "socks"
		outbound["settings"] = map[string]interface{}{"servers": []interface{}{server}}
	default:
		return nil, fmt.Errorf("不支持的标准代理协议: %s", u.Scheme)
	}
	return outbound, nil
}

func computeNodeKey(src string) string {
	h := sha256.Sum256([]byte(strings.TrimSpace(src)))
	return hex.EncodeToString(h[:])
}

func shortNodeKey(key string) string {
	key = strings.TrimSpace(key)
	if len(key) <= 8 {
		return key
	}
	return key[:8]
}

func normalizeNodeScheme(src string) string {
	return normalizeHysteria2Scheme(src)
}

func waitPortReady(host string, port int, timeout time.Duration) error {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			conn.Close()
			return nil
		}
		lastErr = err
		time.Sleep(100 * time.Millisecond)
	}
	if lastErr != nil {
		return fmt.Errorf("端口 %d 不可用: %w", port, lastErr)
	}
	return fmt.Errorf("端口 %d 不可用", port)
}

type portReservation struct {
	Port       int
	listener   net.Listener
	packetConn net.PacketConn
}

func (r *portReservation) Close() error {
	if r == nil {
		return nil
	}
	var closeErr error
	if r.listener != nil {
		closeErr = errors.Join(closeErr, r.listener.Close())
		r.listener = nil
	}
	if r.packetConn != nil {
		closeErr = errors.Join(closeErr, r.packetConn.Close())
		r.packetConn = nil
	}
	return closeErr
}

func reserveAvailablePort() (*portReservation, error) {
	return reserveAvailablePortWithRetry(10)
}

func reserveAvailablePortWithRetry(maxRetries int) (*portReservation, error) {
	for i := 0; i < maxRetries; i++ {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			continue
		}
		tcpAddr, ok := listener.Addr().(*net.TCPAddr)
		if !ok || tcpAddr.Port == 0 {
			listener.Close()
			continue
		}
		packetConn, err := net.ListenPacket("udp", fmt.Sprintf("127.0.0.1:%d", tcpAddr.Port))
		if err != nil {
			listener.Close()
			continue
		}
		return &portReservation{Port: tcpAddr.Port, listener: listener, packetConn: packetConn}, nil
	}
	return nil, fmt.Errorf("无法保留可用端口，已重试 %d 次", maxRetries)
}

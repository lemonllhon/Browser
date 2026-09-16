package proxy

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
)

const (
	singBoxBridgeIdleTTL         = 45 * time.Second
	singBoxBridgeCleanupInterval = 15 * time.Second
)

// SingBoxManager sing-box 桥接管理器。节点识别与配置生成保留在本管理器
// 内；实例生命周期统一由 EnginePool + embedded 适配器承担，公开方法签名
// 保持不变。
type SingBoxManager struct {
	Config       *config.Config
	AppRoot      string // 应用根目录，所有相对路径基于此解析
	OnBridgeDied func(key string, err error)
	pool         *EnginePool
}

// NewSingBoxManager 创建 sing-box 管理器
func NewSingBoxManager(cfg *config.Config, appRoot string) *SingBoxManager {
	manager := &SingBoxManager{
		Config:  cfg,
		AppRoot: appRoot,
	}
	manager.pool = newEnginePool(EngineKindSingBox, enginePoolConfig{
		IdleTTL:         singBoxBridgeIdleTTL,
		CleanupInterval: singBoxBridgeCleanupInterval,
	}, "SingBox")
	manager.pool.SetOnDied(func(key string, err error) {
		if manager.OnBridgeDied != nil {
			manager.OnBridgeDied(key, err)
		}
	})
	manager.pool.StartCleanupLoop()
	return manager
}

// EnsureBridge 确保 sing-box 桥接运行，返回 socks5://127.0.0.1:port
func (m *SingBoxManager) EnsureBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, error) {
	socksURL, _, err := m.ensureBridge(proxyConfig, proxies, proxyId, "", false)
	return socksURL, err
}

// EnsureProbeBridge creates a bridge for a short-lived probe. The returned
// release function must be called after the HTTP client is closed.
func (m *SingBoxManager) EnsureProbeBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, func(), error) {
	socksURL, key, err := m.ensureBridge(proxyConfig, proxies, proxyId, "", true)
	if err != nil {
		return "", nil, err
	}
	return socksURL, func() { m.ReleaseProbeBridge(key) }, nil
}

// AcquireBridge keeps one reference for a long-lived browser instance or
// routing bridge. The caller must release the key when that owner stops.
func (m *SingBoxManager) AcquireBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, string, error) {
	return m.ensureBridge(proxyConfig, proxies, proxyId, "", true)
}

// EnsureChainedBridge configures the final sing-box outbound to detour through
// a standard front proxy.
func (m *SingBoxManager) EnsureChainedBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string) (string, error) {
	if strings.TrimSpace(frontUpstream) == "" {
		return "", fmt.Errorf("前置代理地址不能为空")
	}
	socksURL, _, err := m.ensureBridge(proxyConfig, proxies, proxyId, frontUpstream, false)
	return socksURL, err
}

// AcquireChainedBridge keeps one reference for a long-lived complete chain.
func (m *SingBoxManager) AcquireChainedBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string) (string, string, error) {
	if strings.TrimSpace(frontUpstream) == "" {
		return "", "", fmt.Errorf("前置代理地址不能为空")
	}
	return m.ensureBridge(proxyConfig, proxies, proxyId, frontUpstream, true)
}

// EnsureChainedProbeBridge is the short-lived equivalent used by health and
// latency checks for a complete front-chain.
func (m *SingBoxManager) EnsureChainedProbeBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string) (string, func(), error) {
	if strings.TrimSpace(frontUpstream) == "" {
		return "", nil, fmt.Errorf("前置代理地址不能为空")
	}
	socksURL, key, err := m.ensureBridge(proxyConfig, proxies, proxyId, frontUpstream, true)
	if err != nil {
		return "", nil, err
	}
	return socksURL, func() { m.ReleaseProbeBridge(key) }, nil
}

// BeginShutdown closes the admission gate before the application starts
// stopping engines, preventing an in-flight probe from registering a new
// sing-box after StopAll has taken its snapshot.
func (m *SingBoxManager) BeginShutdown() {
	m.pool.BeginShutdown()
}

func (m *SingBoxManager) ensureBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string, pin bool) (string, string, error) {
	return m.ensureBridgeContext(context.Background(), proxyConfig, proxies, proxyId, frontUpstream, pin)
}

func (m *SingBoxManager) AcquireBridgeContext(ctx context.Context, proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, string, error) {
	return m.ensureBridgeContext(ctx, proxyConfig, proxies, proxyId, "", true)
}

func (m *SingBoxManager) AcquireChainedBridgeContext(ctx context.Context, proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string) (string, string, error) {
	if strings.TrimSpace(frontUpstream) == "" {
		return "", "", fmt.Errorf("前置代理地址不能为空")
	}
	return m.ensureBridgeContext(ctx, proxyConfig, proxies, proxyId, frontUpstream, true)
}

func (m *SingBoxManager) ensureBridgeContext(ctx context.Context, proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string, pin bool) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	log := logger.New("SingBox")
	if m.pool.isStopping() {
		return "", "", fmt.Errorf("sing-box 管理器正在关闭")
	}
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
		return "", "", fmt.Errorf("未找到代理节点")
	}

	src = normalizeNodeScheme(src)
	outbound, err := BuildSingBoxOutbound(src)
	if err != nil {
		log.Error("节点解析失败", logger.F("error", err))
		return "", "", err
	}
	var frontOutbound map[string]interface{}
	if strings.TrimSpace(frontUpstream) != "" {
		frontOutbound, err = buildSingBoxStandardOutbound(frontUpstream, "chain-front")
		if err != nil {
			return "", "", fmt.Errorf("前置代理无法用于链式代理: %w", err)
		}
		frontType := strings.ToLower(fmt.Sprint(frontOutbound["type"]))
		finalType := strings.ToLower(fmt.Sprint(outbound["type"]))
		if frontType == "http" && (finalType == "hysteria" || finalType == "hysteria2" || finalType == "tuic") {
			return "", "", fmt.Errorf("HTTP/HTTPS 前置代理不支持需要 UDP 的 %s 最终节点，请改用 SOCKS5 前置节点", finalType)
		}
		outbound["detour"] = "chain-front"
	}

	key := computeNodeKey(src + "\x00chain:" + strings.TrimSpace(frontUpstream))
	spec := &EngineSpec{
		Kind:          EngineKindSingBox,
		NodeKey:       key,
		Config:        src,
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
func (m *SingBoxManager) buildEngine(key string, outbound map[string]interface{}, frontOutbound map[string]interface{}, spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
	return newSingBoxEmbeddedEngine(spec, outbound, frontOutbound, reservation)
}

// StopAll 关闭所有 sing-box 桥接引擎
func (m *SingBoxManager) StopAll() {
	m.pool.StopAll()
}

// ReleaseBridge releases one long-lived owner reference. An instance with no
// remaining references is reclaimed by the idle cleanup loop.
func (m *SingBoxManager) ReleaseBridge(key string) {
	m.pool.release(key, false)
}

// ReleaseProbeBridge releases one temporary probe reference and stops the
// engine immediately when no long-lived user still references it.
func (m *SingBoxManager) ReleaseProbeBridge(key string) {
	m.pool.release(key, true)
}

func buildSingBoxStandardOutbound(rawURL string, tag string) (map[string]interface{}, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("代理地址格式无效")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 {
		return nil, fmt.Errorf("代理地址缺少有效端口")
	}
	outbound := map[string]interface{}{
		"tag":         tag,
		"server":      u.Hostname(),
		"server_port": port,
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		outbound["type"] = "http"
		if strings.EqualFold(u.Scheme, "https") {
			outbound["tls"] = map[string]interface{}{"enabled": true, "server_name": u.Hostname()}
		}
	case "socks5", "socks":
		outbound["type"] = "socks"
	default:
		return nil, fmt.Errorf("不支持的标准代理协议: %s", u.Scheme)
	}
	if u.User != nil {
		outbound["username"] = u.User.Username()
		if password, ok := u.User.Password(); ok {
			outbound["password"] = password
		}
	}
	return outbound, nil
}

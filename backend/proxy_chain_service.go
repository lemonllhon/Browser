package backend

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"trace-browser/backend/internal/proxy"
)

// ProxyChainService is the single chain construction implementation shared by
// browser routing, probing and source fetching.
type ProxyChainService struct {
	app *App
}

func NewProxyChainService(app *App) *ProxyChainService { return &ProxyChainService{app: app} }

func (s *ProxyChainService) ResolveProxyUpstream(item BrowserProxy) (string, func(), error) {
	if s == nil || s.app == nil {
		return "", func() {}, fmt.Errorf("代理链路服务未初始化")
	}
	return s.ResolveProxyUpstreamWithProxies(item, s.app.getLatestProxies())
}

// ResolveProxyUpstreamWithProxies resolves a proxy against the caller's
// immutable snapshot. Import previews use this path because their temporary
// nodes do not exist in the database yet.
func (s *ProxyChainService) ResolveProxyUpstreamWithProxies(item BrowserProxy, proxies []BrowserProxy) (string, func(), error) {
	return s.ResolveProxyUpstreamWithProxiesContext(context.Background(), item, proxies)
}

func (s *ProxyChainService) ResolveProxyUpstreamWithProxiesContext(ctx context.Context, item BrowserProxy, proxies []BrowserProxy) (string, func(), error) {
	if err := ctx.Err(); err != nil {
		return "", func() {}, err
	}
	noopRelease := func() {}
	if s == nil || s.app == nil {
		return "", noopRelease, fmt.Errorf("代理链路服务未初始化")
	}
	src := strings.TrimSpace(item.ProxyConfig)
	if strings.EqualFold(src, "direct://") {
		return "", noopRelease, nil
	}
	if supported, errorMsg := proxy.ValidateProxyConfig(src, proxies, item.ProxyId); !supported {
		return "", noopRelease, fmt.Errorf("%s", errorMsg)
	}
	if proxy.RequiresClashBridge(src, proxies, item.ProxyId) {
		if s.app.clashBridgeMgr == nil {
			return "", noopRelease, fmt.Errorf("mihomo 管理器未初始化")
		}
		socksURL, bridgeKey, err := s.app.clashBridgeMgr.AcquireBridgeContext(ctx, src, proxies, item.ProxyId)
		if err != nil {
			return "", noopRelease, err
		}
		return socksURL, func() {
			if bridgeKey != "" {
				s.app.clashBridgeMgr.ReleaseBridge(bridgeKey)
			}
		}, nil
	}
	if proxy.IsSingBoxProtocol(src) {
		if s.app.singboxMgr == nil {
			return "", noopRelease, fmt.Errorf("sing-box 管理器未初始化")
		}
		socksURL, bridgeKey, err := s.app.singboxMgr.AcquireBridgeContext(ctx, src, proxies, item.ProxyId)
		if err != nil {
			return "", noopRelease, err
		}
		return socksURL, func() {
			if bridgeKey != "" {
				s.app.singboxMgr.ReleaseBridge(bridgeKey)
			}
		}, nil
	}
	if proxy.RequiresBridge(src, proxies, item.ProxyId) {
		if s.app.xrayMgr == nil {
			return "", noopRelease, fmt.Errorf("xray 管理器未初始化")
		}
		socksURL, bridgeKey, err := s.app.xrayMgr.AcquireBridgeContext(ctx, src, proxies, item.ProxyId)
		if err != nil {
			return "", noopRelease, err
		}
		return socksURL, func() {
			if bridgeKey != "" {
				s.app.xrayMgr.ReleaseBridge(bridgeKey)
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

func (s *ProxyChainService) ResolveChainedProxyUpstream(final BrowserProxy, front BrowserProxy) (string, func(), error) {
	if s == nil || s.app == nil {
		return "", func() {}, fmt.Errorf("代理链路服务未初始化")
	}
	return s.ResolveChainedProxyUpstreamWithProxies(final, front, s.app.getLatestProxies())
}

// ResolveChainedProxyUpstreamWithProxies builds the complete
// front -> target chain from one stable snapshot so preview, manual, batch and
// maintenance probes all validate and prepare the same node definitions.
func (s *ProxyChainService) ResolveChainedProxyUpstreamWithProxies(final BrowserProxy, front BrowserProxy, proxies []BrowserProxy) (string, func(), error) {
	return s.ResolveChainedProxyUpstreamWithProxiesContext(context.Background(), final, front, proxies)
}

func (s *ProxyChainService) ResolveChainedProxyUpstreamWithProxiesContext(ctx context.Context, final BrowserProxy, front BrowserProxy, proxies []BrowserProxy) (string, func(), error) {
	if err := ctx.Err(); err != nil {
		return "", func() {}, err
	}
	noopRelease := func() {}
	if s == nil || s.app == nil {
		return "", noopRelease, fmt.Errorf("代理链路服务未初始化")
	}
	if strings.TrimSpace(final.ProxyId) == "" || isDirectBrowserProxy(final) {
		return "", noopRelease, fmt.Errorf("前置链式代理的最终出口节点无效")
	}
	if strings.TrimSpace(front.ProxyId) == "" || isDirectBrowserProxy(front) {
		return "", noopRelease, fmt.Errorf("前置链式代理的前置节点无效")
	}
	if strings.EqualFold(final.ProxyId, front.ProxyId) {
		return "", noopRelease, fmt.Errorf("前置节点不能与最终出口节点相同")
	}

	frontUpstream, releaseFront, err := s.ResolveProxyUpstreamWithProxiesContext(ctx, front, proxies)
	if err != nil {
		return "", noopRelease, fmt.Errorf("前置节点「%s」连接准备失败: %w", front.ProxyName, err)
	}
	if strings.TrimSpace(frontUpstream) == "" {
		releaseFront()
		return "", noopRelease, fmt.Errorf("前置节点「%s」不能是直连", front.ProxyName)
	}

	finalConfig := strings.TrimSpace(final.ProxyConfig)
	var upstream string
	releaseFinal := noopRelease
	if proxy.RequiresClashBridge(finalConfig, proxies, final.ProxyId) {
		if s.app.clashBridgeMgr == nil {
			releaseFront()
			return "", noopRelease, fmt.Errorf("mihomo 管理器未初始化")
		}
		var bridgeKey string
		upstream, bridgeKey, err = s.app.clashBridgeMgr.AcquireChainedBridgeContext(ctx, finalConfig, proxies, final.ProxyId, frontUpstream)
		if bridgeKey != "" {
			releaseFinal = func() { s.app.clashBridgeMgr.ReleaseBridge(bridgeKey) }
		}
	} else if proxy.IsSingBoxProtocol(finalConfig) {
		if s.app.singboxMgr == nil {
			releaseFront()
			return "", noopRelease, fmt.Errorf("sing-box 管理器未初始化")
		}
		var bridgeKey string
		upstream, bridgeKey, err = s.app.singboxMgr.AcquireChainedBridgeContext(ctx, finalConfig, proxies, final.ProxyId, frontUpstream)
		if bridgeKey != "" {
			releaseFinal = func() { s.app.singboxMgr.ReleaseBridge(bridgeKey) }
		}
	} else {
		if s.app.xrayMgr == nil {
			releaseFront()
			return "", noopRelease, fmt.Errorf("xray 管理器未初始化")
		}
		var bridgeKey string
		upstream, bridgeKey, err = s.app.xrayMgr.AcquireChainedBridgeContext(ctx, finalConfig, proxies, final.ProxyId, frontUpstream)
		if bridgeKey != "" {
			releaseFinal = func() { s.app.xrayMgr.ReleaseBridge(bridgeKey) }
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

// Compatibility wrappers use a stateless resolver.
func (a *App) resolveProxyUpstream(item BrowserProxy) (string, func(), error) {
	return NewProxyChainService(a).ResolveProxyUpstream(item)
}
func (a *App) resolveProxyUpstreamWithProxies(item BrowserProxy, proxies []BrowserProxy) (string, func(), error) {
	return NewProxyChainService(a).ResolveProxyUpstreamWithProxies(item, proxies)
}
func (a *App) resolveChainedProxyUpstream(final BrowserProxy, front BrowserProxy) (string, func(), error) {
	return NewProxyChainService(a).ResolveChainedProxyUpstream(final, front)
}

package proxy

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"trace-browser/backend/internal/config"

	xproxy "golang.org/x/net/proxy"
)

// FetchBytesWithUpstream fetches a source URL through a resolved standard
// upstream. The caller supplies limits and headers; credentials are never
// logged by this layer.
func FetchBytesWithUpstream(rawURL, upstream string, headers map[string]string, timeout time.Duration, maxBytes int64) ([]byte, int, error) {
	return FetchBytesWithUpstreamContext(context.Background(), rawURL, upstream, headers, timeout, maxBytes)
}

func FetchBytesWithUpstreamContext(parent context.Context, rawURL, upstream string, headers map[string]string, timeout time.Duration, maxBytes int64) ([]byte, int, error) {
	if timeout <= 0 {
		timeout = 25 * time.Second
	}
	client, err := buildProxyHTTPClient(upstream, "source-fetch", nil, nil, nil, nil, timeout)
	if err != nil {
		return nil, 0, err
	}
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, err
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if maxBytes <= 0 {
		maxBytes = 8 * 1024 * 1024
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if int64(len(body)) > maxBytes {
		return nil, resp.StatusCode, fmt.Errorf("响应内容超过限制")
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return body, resp.StatusCode, nil
}

// buildProxyHTTPClient 根据代理配置构建 HTTP 客户端，统一用于测速/健康检测场景。
func buildProxyHTTPClient(
	src string,
	proxyId string,
	proxies []config.BrowserProxy,
	xrayMgr *XrayManager,
	singboxMgr *SingBoxManager,
	clashMgr *ClashBridgeManager,
	timeout time.Duration,
) (*http.Client, error) {
	l := strings.ToLower(strings.TrimSpace(src))
	if l == "" || l == "direct://" || l == "__direct__" {
		// Do not use http.DefaultTransport here. DefaultTransport inherits
		// HTTP_PROXY/HTTPS_PROXY from the process environment, which makes the
		// explicit direct:// mode unexpectedly depend on a local proxy.
		return &http.Client{Transport: newProxyHTTPTransport(timeout), Timeout: timeout}, nil
	}

	if RequiresClashBridge(src, proxies, proxyId) {
		if clashMgr == nil {
			return nil, fmt.Errorf("mihomo 管理器未初始化")
		}
		socks5Addr, release, err := clashMgr.EnsureProbeBridge(src, proxies, proxyId)
		if err != nil {
			return nil, fmt.Errorf("mihomo 桥接启动失败: %w", err)
		}
		client, clientErr := buildSocks5HTTPClient(strings.TrimPrefix(socks5Addr, "socks5://"), timeout, release)
		if clientErr != nil {
			release()
		}
		return client, clientErr
	}

	if IsSingBoxProtocol(src) {
		if singboxMgr == nil {
			return nil, fmt.Errorf("sing-box 管理器未初始化")
		}
		socks5Addr, release, err := singboxMgr.EnsureProbeBridge(src, proxies, proxyId)
		if err != nil {
			return nil, fmt.Errorf("sing-box 桥接启动失败: %w", err)
		}
		client, clientErr := buildSocks5HTTPClient(strings.TrimPrefix(socks5Addr, "socks5://"), timeout, release)
		if clientErr != nil {
			release()
		}
		return client, clientErr
	}

	if RequiresBridge(src, proxies, proxyId) {
		if xrayMgr == nil {
			return nil, fmt.Errorf("xray 管理器未初始化")
		}
		socks5Addr, release, err := xrayMgr.EnsureProbeBridge(src, proxies, proxyId)
		if err != nil {
			return nil, fmt.Errorf("xray 桥接启动失败: %w", err)
		}
		client, clientErr := buildSocks5HTTPClient(strings.TrimPrefix(socks5Addr, "socks5://"), timeout, release)
		if clientErr != nil {
			release()
		}
		return client, clientErr
	}

	if strings.HasPrefix(l, "socks5://") {
		u, err := url.Parse(src)
		if err != nil {
			return nil, fmt.Errorf("SOCKS5 地址解析失败: %w", err)
		}
		var auth *xproxy.Auth
		if u.User != nil {
			pass, _ := u.User.Password()
			auth = &xproxy.Auth{
				User:     u.User.Username(),
				Password: pass,
			}
		}
		dialer, err := xproxy.SOCKS5("tcp", u.Host, auth, xproxy.Direct)
		if err != nil {
			return nil, fmt.Errorf("SOCKS5 dialer 创建失败: %w", err)
		}
		contextDialer, ok := dialer.(xproxy.ContextDialer)
		if !ok {
			return nil, fmt.Errorf("SOCKS5 dialer 不支持 ContextDialer")
		}
		transport := newProxyHTTPTransport(timeout)
		transport.DialContext = contextDialer.DialContext
		return &http.Client{Transport: transport, Timeout: timeout}, nil
	}

	proxyURL, err := url.Parse(src)
	if err != nil {
		return nil, fmt.Errorf("代理地址解析失败: %w", err)
	}
	transport := newProxyHTTPTransport(timeout)
	transport.Proxy = http.ProxyURL(proxyURL)
	return &http.Client{Transport: transport, Timeout: timeout}, nil
}

func newProxyHTTPTransport(timeout time.Duration) *http.Transport {
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	tlsTimeout := timeout
	if tlsTimeout > 20*time.Second {
		tlsTimeout = 20 * time.Second
	}
	return &http.Transport{
		TLSHandshakeTimeout:   tlsTimeout,
		ResponseHeaderTimeout: timeout,
		ExpectContinueTimeout: time.Second,
		// Proxy health and supplement calls are one-shot observations. Reusing
		// a connection that a node or its local bridge half-closed can turn the
		// next independent endpoint into a local EOF/wsarecv. Match the probe
		// pressure contract: every request gets a fresh TCP/TLS connection.
		DisableKeepAlives:   true,
		MaxIdleConns:        0,
		MaxIdleConnsPerHost: 0,
		ForceAttemptHTTP2:   false,
	}
}

func buildSocks5HTTPClient(socks5Host string, timeout time.Duration, cleanup ...func()) (*http.Client, error) {
	dialer, err := xproxy.SOCKS5("tcp", socks5Host, nil, xproxy.Direct)
	if err != nil {
		return nil, fmt.Errorf("SOCKS5 dialer 创建失败: %w", err)
	}
	contextDialer, ok := dialer.(xproxy.ContextDialer)
	if !ok {
		return nil, fmt.Errorf("SOCKS5 dialer 不支持 ContextDialer")
	}
	transport := newProxyHTTPTransport(timeout)
	transport.DialContext = contextDialer.DialContext
	if len(cleanup) > 0 && cleanup[0] != nil {
		return &http.Client{Transport: &cleanupRoundTripper{transport: transport, cleanup: cleanup[0]}, Timeout: timeout}, nil
	}
	return &http.Client{Transport: transport, Timeout: timeout}, nil
}

// cleanupRoundTripper couples the lifetime of a temporary bridge to the HTTP
// client's CloseIdleConnections call. All probe call sites close their client
// with defer, so a failed request also releases its kernel immediately.
type cleanupRoundTripper struct {
	transport *http.Transport
	cleanup   func()
	once      sync.Once
}

func (t *cleanupRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return t.transport.RoundTrip(req)
}

func (t *cleanupRoundTripper) CloseIdleConnections() {
	if t == nil {
		return
	}
	t.transport.CloseIdleConnections()
	t.once.Do(t.cleanup)
}

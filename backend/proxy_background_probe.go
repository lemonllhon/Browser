package backend

import (
	"trace-browser/backend/internal/proxy"
	"strings"
)

func shouldSkipBackgroundProxyProbe(item BrowserProxy) bool {
	src := strings.TrimSpace(item.ProxyConfig)
	if strings.TrimSpace(item.ProxyId) == "" || src == "" || isDirectBrowserProxy(item) {
		return true
	}
	if proxy.RequiresClashBridge(src, nil, "") {
		return true
	}
	if proxy.IsSingBoxProtocol(src) {
		return true
	}
	return proxy.RequiresBridge(src, nil, "")
}

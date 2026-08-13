package proxy

import (
	"strings"

	"ant-chrome/backend/internal/config"
)

// ProxyBridgeEngine describes the protocol-oriented runtime selected for a
// node. The outer serialization format (for example Clash YAML) must not by
// itself force every imported node through Mihomo.
type ProxyBridgeEngine string

const (
	ProxyBridgeNone    ProxyBridgeEngine = "none"
	ProxyBridgeMihomo  ProxyBridgeEngine = "mihomo"
	ProxyBridgeSingBox ProxyBridgeEngine = "sing-box"
	ProxyBridgeXray    ProxyBridgeEngine = "xray"
)

// ResolveProxyBridgeEngine assigns each protocol to the runtime that owns its
// strongest parser/runtime path. Complex Clash configurations remain on
// Mihomo; single imported Clash nodes are dispatched by their actual type.
func ResolveProxyBridgeEngine(proxyConfig string, proxies []config.BrowserProxy, proxyID string) ProxyBridgeEngine {
	src := resolveProxySource(proxyConfig, proxies, proxyID)
	lower := strings.ToLower(strings.TrimSpace(src))
	if lower == "" || lower == "direct://" || lower == "__direct__" ||
		strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "socks5://") {
		return ProxyBridgeNone
	}

	switch proxyScheme(lower) {
	case "hysteria", "hysteria2", "hy2", "tuic", "anytls":
		return ProxyBridgeSingBox
	case "vmess", "vless", "trojan", "ss":
		return ProxyBridgeXray
	}

	if !IsClashNativeProtocol(src) {
		return ProxyBridgeNone
	}
	node, root, err := parseClashBridgeNode(src)
	if err != nil {
		// Keep malformed/unknown Clash-shaped input on the Mihomo validation
		// path so callers receive the existing precise configuration error.
		return ProxyBridgeMihomo
	}
	if isComplexClashRoot(root) {
		return ProxyBridgeMihomo
	}
	switch strings.ToLower(strings.TrimSpace(getMapString(node, "type"))) {
	case "hysteria", "hysteria2", "tuic", "anytls":
		return ProxyBridgeSingBox
	case "vmess", "vless", "trojan", "ss", "shadowsocks":
		return ProxyBridgeXray
	default:
		return ProxyBridgeMihomo
	}
}

func resolveProxySource(proxyConfig string, proxies []config.BrowserProxy, proxyID string) string {
	src := strings.TrimSpace(proxyConfig)
	if proxyID == "" {
		return src
	}
	for _, item := range proxies {
		if strings.EqualFold(item.ProxyId, proxyID) {
			return strings.TrimSpace(item.ProxyConfig)
		}
	}
	return src
}

func proxyScheme(lower string) string {
	if index := strings.Index(lower, "://"); index > 0 {
		return lower[:index]
	}
	return ""
}

func isComplexClashRoot(root map[string]interface{}) bool {
	if root == nil {
		return false
	}
	if _, ok := root["proxy-groups"]; ok {
		return true
	}
	if _, ok := root["rules"]; ok {
		return true
	}
	if raw, ok := root["proxies"]; ok {
		if items, ok := raw.([]interface{}); ok && len(items) > 1 {
			return true
		}
	}
	return false
}

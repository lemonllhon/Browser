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

	"github.com/metacubex/mihomo/adapter"
	"gopkg.in/yaml.v3"
)

const (
	clashBridgeIdleTTL         = 45 * time.Second
	clashBridgeCleanupInterval = 15 * time.Second
)

// ClashBridgeManager mihomo/Clash.Meta 桥接管理器。单节点解析、DNS 清理和
// 链式配置生成保留在本管理器内；实例生命周期由 EnginePool +
// MihomoEmbeddedEngine 承担，公开方法签名保持不变。
type ClashBridgeManager struct {
	Config       *config.Config
	AppRoot      string
	OnBridgeDied func(key string, err error)
	pool         *EnginePool
}

func NewClashBridgeManager(cfg *config.Config, appRoot string) *ClashBridgeManager {
	manager := &ClashBridgeManager{
		Config:  cfg,
		AppRoot: appRoot,
	}
	manager.pool = newEnginePool(EngineKindMihomo, enginePoolConfig{
		IdleTTL:         clashBridgeIdleTTL,
		CleanupInterval: clashBridgeCleanupInterval,
	}, "Mihomo")
	manager.pool.SetOnDied(func(key string, err error) {
		if manager.OnBridgeDied != nil {
			manager.OnBridgeDied(key, err)
		}
	})
	manager.pool.StartCleanupLoop()
	return manager
}

func IsClashNativeProtocol(proxyConfig string) bool {
	src := strings.TrimSpace(proxyConfig)
	if src == "" {
		return false
	}
	if strings.HasPrefix(strings.ToLower(src), "clash://") {
		return true
	}
	payload, err := parseClashPayload(src)
	if err != nil {
		return false
	}
	if root := toStringMap(payload); root != nil {
		if strings.TrimSpace(getMapString(root, "type")) != "" {
			return true
		}
		if node := toStringMap(root["proxy"]); node != nil && strings.TrimSpace(getMapString(node, "type")) != "" {
			return true
		}
		if proxies, ok := root["proxies"].([]interface{}); ok && len(proxies) > 0 {
			return toStringMap(proxies[0]) != nil
		}
	}
	if nodes, ok := payload.([]interface{}); ok && len(nodes) > 0 {
		return strings.TrimSpace(getMapString(toStringMap(nodes[0]), "type")) != ""
	}
	return false
}

func RequiresClashBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) bool {
	src := strings.TrimSpace(proxyConfig)
	if proxyId != "" {
		for _, item := range proxies {
			if strings.EqualFold(item.ProxyId, proxyId) {
				src = strings.TrimSpace(item.ProxyConfig)
				break
			}
		}
	}
	return IsClashNativeProtocol(src)
}

func ValidateClashNativeConfig(proxyConfig string) error {
	node, _, err := parseClashBridgeNode(proxyConfig)
	if err != nil {
		return err
	}
	delete(node, "dialer-proxy")
	proxy, err := adapter.ParseProxy(node)
	if err != nil {
		return fmt.Errorf("Mihomo 节点构造失败: %w", err)
	}
	if err := proxy.Close(); err != nil {
		return fmt.Errorf("Mihomo 节点验证清理失败: %w", err)
	}
	return nil
}

func (m *ClashBridgeManager) EnsureBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, error) {
	socksURL, _, err := m.ensureBridge(proxyConfig, proxies, proxyId, "", false)
	return socksURL, err
}

// EnsureProbeBridge creates a bridge for a short-lived probe. The returned
// release function must be called after the HTTP client is closed; unlike the
// legacy EnsureBridge path it does not leave the instance in the idle cache.
func (m *ClashBridgeManager) EnsureProbeBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, func(), error) {
	socksURL, key, err := m.ensureBridge(proxyConfig, proxies, proxyId, "", true)
	if err != nil {
		return "", nil, err
	}
	return socksURL, func() { m.ReleaseProbeBridge(key) }, nil
}

func (m *ClashBridgeManager) AcquireBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, string, error) {
	return m.ensureBridge(proxyConfig, proxies, proxyId, "", true)
}

// AcquireChainedBridge configures the selected Mihomo node to dial through a
// standard front proxy. The selected node remains the fixed public exit.
func (m *ClashBridgeManager) AcquireChainedBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string) (string, string, error) {
	if strings.TrimSpace(frontUpstream) == "" {
		return "", "", fmt.Errorf("前置代理地址不能为空")
	}
	return m.ensureBridge(proxyConfig, proxies, proxyId, frontUpstream, true)
}

// BeginShutdown closes the admission gate before the application starts
// stopping engines. An in-flight probe can then no longer register a new
// mihomo after StopAll has taken its snapshot.
func (m *ClashBridgeManager) BeginShutdown() {
	m.pool.BeginShutdown()
}

func (m *ClashBridgeManager) ReleaseBridge(key string) {
	m.pool.release(key, false)
}

// ReleaseProbeBridge releases one temporary probe reference and stops the
// engine immediately when no long-lived browser reference still uses it.
func (m *ClashBridgeManager) ReleaseProbeBridge(key string) {
	m.pool.release(key, true)
}

func (m *ClashBridgeManager) StopAll() {
	m.pool.StopAll()
}

func (m *ClashBridgeManager) ensureBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string, pin bool) (string, string, error) {
	return m.ensureBridgeContext(context.Background(), proxyConfig, proxies, proxyId, frontUpstream, pin)
}

func (m *ClashBridgeManager) AcquireBridgeContext(ctx context.Context, proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, string, error) {
	return m.ensureBridgeContext(ctx, proxyConfig, proxies, proxyId, "", true)
}

func (m *ClashBridgeManager) AcquireChainedBridgeContext(ctx context.Context, proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string) (string, string, error) {
	if strings.TrimSpace(frontUpstream) == "" {
		return "", "", fmt.Errorf("前置代理地址不能为空")
	}
	return m.ensureBridgeContext(ctx, proxyConfig, proxies, proxyId, frontUpstream, true)
}

func (m *ClashBridgeManager) ensureBridgeContext(ctx context.Context, proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string, pin bool) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	log := logger.New("Mihomo")
	if m.pool.isStopping() {
		return "", "", fmt.Errorf("mihomo 管理器正在关闭")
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
	if err := ValidateClashNativeConfig(src); err != nil {
		log.Error("mihomo 节点解析失败", logger.F("error", err))
		return "", "", err
	}

	key := computeNodeKey(src + "\x00" + dnsServers + "\x00chain:" + strings.TrimSpace(frontUpstream))
	spec := &EngineSpec{
		Kind:          EngineKindMihomo,
		NodeKey:       key,
		Config:        src,
		DNSServers:    dnsServers,
		FrontUpstream: strings.TrimSpace(frontUpstream),
		ListenHost:    "127.0.0.1",
	}

	socksURL, err := m.pool.acquireContext(ctx, spec, pin, func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		return m.buildEngine(key, src, frontUpstream, dnsServers, spec, reservation)
	})
	if err != nil {
		return "", "", err
	}
	return socksURL, key, nil
}

// buildEngine constructs the embedded engine backend for the node.
func (m *ClashBridgeManager) buildEngine(key string, src string, frontUpstream string, dnsServers string, spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
	return newMihomoEmbeddedEngine(spec, src, frontUpstream, dnsServers, reservation)
}

func buildClashBridgeConfig(src string, frontUpstream string, port int, dnsServers string) (map[string]interface{}, error) {
	node, root, err := parseClashBridgeNode(src)
	if err != nil {
		return nil, err
	}

	proxyName := strings.TrimSpace(getMapString(node, "name"))
	if proxyName == "" {
		proxyName = "TRACE-PROXY"
		node["name"] = proxyName
	}
	proxyNodes := []interface{}{node}
	if strings.TrimSpace(frontUpstream) != "" {
		frontNode, err := buildClashStandardProxyNode(frontUpstream, "TRACE-FRONT")
		if err != nil {
			return nil, fmt.Errorf("前置代理无法用于链式代理: %w", err)
		}
		nodeType := strings.ToLower(strings.TrimSpace(getMapString(node, "type")))
		if mihomoNodeRequiresPacketDialer(node) {
			return nil, fmt.Errorf("前置链式代理暂不支持需要 UDP 的 %s 最终节点", nodeType)
		}
		proxyName = "TRACE-EXIT"
		node["name"] = proxyName
		node["dialer-proxy"] = "TRACE-FRONT"
		proxyNodes = []interface{}{frontNode, node}
	}

	groupName := "TRACE-SELECT"
	cfg := map[string]interface{}{
		"mixed-port":      port,
		"allow-lan":       false,
		"bind-address":    "127.0.0.1",
		"mode":            "rule",
		"log-level":       "info",
		"unified-delay":   true,
		"tcp-concurrent":  true,
		"ipv6":            true,
		"geo-auto-update": false,
		"profile": map[string]interface{}{
			"store-selected": false,
			"store-fake-ip":  false,
		},
		"proxies": proxyNodes,
		"proxy-groups": []interface{}{
			map[string]interface{}{
				"name":    groupName,
				"type":    "select",
				"proxies": []interface{}{proxyName},
			},
		},
		"rules": []interface{}{
			fmt.Sprintf("MATCH,%s", groupName),
		},
	}

	if dns := parseClashDNSConfig(dnsServers); dns != nil {
		if sanitized := sanitizeClashBridgeDNSConfig(dns); sanitized != nil {
			cfg["dns"] = sanitized
		}
	} else if root != nil {
		if dnsRaw, ok := root["dns"]; ok && dnsRaw != nil {
			if sanitized := sanitizeClashBridgeDNSConfig(dnsRaw); sanitized != nil {
				cfg["dns"] = sanitized
			}
		}
	}

	return cfg, nil
}

func buildClashStandardProxyNode(rawURL string, name string) (map[string]interface{}, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("代理地址格式无效")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 {
		return nil, fmt.Errorf("代理地址缺少有效端口")
	}
	node := map[string]interface{}{
		"name":   name,
		"server": u.Hostname(),
		"port":   port,
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		node["type"] = "http"
		if strings.EqualFold(u.Scheme, "https") {
			node["tls"] = true
			node["sni"] = u.Hostname()
		}
	case "socks5", "socks":
		node["type"] = "socks5"
	default:
		return nil, fmt.Errorf("不支持的标准代理协议: %s", u.Scheme)
	}
	if u.User != nil {
		if username := u.User.Username(); username != "" {
			node["username"] = username
		}
		if password, ok := u.User.Password(); ok && password != "" {
			node["password"] = password
		}
	}
	return node, nil
}

func parseClashBridgeNode(src string) (map[string]interface{}, map[string]interface{}, error) {
	payload, err := parseClashPayload(src)
	if err != nil {
		return nil, nil, err
	}

	root := toStringMap(payload)
	if root != nil {
		if proxies, ok := root["proxies"].([]interface{}); ok && len(proxies) > 1 {
			return nil, root, fmt.Errorf("Clash 配置包含 %d 个节点，请先选择或导入单个节点", len(proxies))
		}
	}
	if nodes, ok := payload.([]interface{}); ok && len(nodes) > 1 {
		return nil, nil, fmt.Errorf("Clash 配置包含 %d 个节点，请先选择或导入单个节点", len(nodes))
	}
	node := pickClashNode(payload)
	if node == nil {
		return nil, root, fmt.Errorf("Clash 节点解析失败")
	}
	node = normalizeClashYAMLValue(node).(map[string]interface{})

	originalType := strings.ToLower(strings.TrimSpace(getMapString(node, "type")))
	nodeType := normalizeMihomoProtocol(originalType)
	if nodeType == "" {
		return nil, root, fmt.Errorf("Clash 节点缺少 type 字段")
	}
	capability, supported := mihomoCapabilityFor(nodeType)
	if !supported {
		return nil, root, fmt.Errorf("当前 Mihomo embedded 不支持节点类型: %s", nodeType)
	}
	node["type"] = nodeType
	if originalType == "https" {
		node["tls"] = true
	}
	if capability.requiresServer && getMapString(node, "server") == "" {
		return nil, root, fmt.Errorf("Clash 节点缺少 server 字段")
	}
	if capability.requiresPort && getMapInt(node, "port") == 0 {
		return nil, root, fmt.Errorf("Clash 节点缺少 port 字段")
	}
	return node, root, nil
}

func parseClashPayload(src string) (interface{}, error) {
	data := strings.TrimSpace(src)
	if strings.HasPrefix(strings.ToLower(data), "clash://") {
		raw := data[len("clash://"):]
		raw, _ = urlQueryUnescape(raw)
		decoded, err := decodeBase64String(raw)
		if err != nil {
			return nil, err
		}
		data = string(decoded)
	}
	var payload interface{}
	if err := yaml.Unmarshal([]byte(data), &payload); err != nil {
		return nil, fmt.Errorf("Clash YAML 解析失败: %w", err)
	}
	return normalizeClashYAMLValue(payload), nil
}

func parseClashDNSConfig(raw string) interface{} {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	var payload interface{}
	if err := yaml.Unmarshal([]byte(raw), &payload); err != nil {
		return nil
	}
	payload = normalizeClashYAMLValue(payload)
	if m := toStringMap(payload); m != nil {
		if dnsRaw, ok := m["dns"]; ok && dnsRaw != nil {
			return normalizeClashYAMLValue(dnsRaw)
		}
		return m
	}
	return nil
}

// sanitizeClashBridgeDNSConfig builds a small DNS configuration for a
// short-lived one-node health bridge. A probe bridge must not inherit the
// subscription runtime's fake-ip mode, fallback policies, rule-set matchers,
// or fixed DNS listen address. Those settings belong to the user's long-lived
// routing runtime; when copied into a probe, a proxy server hostname can be
// resolved to a fake address such as 127.127.127.5 and every HTTPS endpoint
// then fails with a local EOF/wsarecv even though the endpoint itself is fine.
func sanitizeClashBridgeDNSConfig(input interface{}) interface{} {
	normalized := normalizeClashYAMLValue(input)
	dns := toStringMap(normalized)
	if dns == nil {
		return nil
	}

	// Keep only resolver addresses that are useful for resolving the proxy
	// server itself. Do not copy fallback DoH, policy maps, fake-ip filters,
	// geodata, or `listen`; each probe owns only one loopback mixed port.
	probeDNS := make(map[string]interface{})
	for _, key := range []string{"default-nameserver", "nameserver", "proxy-server-nameserver"} {
		if value, ok := sanitizeProbeDNSServers(dns[key]); ok {
			probeDNS[key] = value
		}
	}
	if len(probeDNS) == 0 {
		// No imported resolver is also valid: Mihomo will use its normal resolver
		// path. Keeping an empty `dns` object would enable an ambiguous resolver
		// mode on different Mihomo versions, so omit it entirely.
		return nil
	}
	probeDNS["enable"] = true
	probeDNS["enhanced-mode"] = "redir-host"
	probeDNS["use-system-hosts"] = false
	return probeDNS
}

func sanitizeProbeDNSServers(value interface{}) (interface{}, bool) {
	switch items := value.(type) {
	case []interface{}:
		filtered := make([]interface{}, 0, len(items))
		for _, item := range items {
			if strings.TrimSpace(fmt.Sprint(item)) != "" {
				filtered = append(filtered, item)
			}
		}
		return filtered, len(filtered) > 0
	case string:
		return items, strings.TrimSpace(items) != ""
	default:
		return nil, false
	}
}

func normalizeClashYAMLValue(input interface{}) interface{} {
	switch v := input.(type) {
	case map[string]interface{}:
		out := make(map[string]interface{}, len(v))
		for key, value := range v {
			out[key] = normalizeClashYAMLValue(value)
		}
		return out
	case map[interface{}]interface{}:
		out := make(map[string]interface{}, len(v))
		for key, value := range v {
			out[fmt.Sprint(key)] = normalizeClashYAMLValue(value)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(v))
		for i, value := range v {
			out[i] = normalizeClashYAMLValue(value)
		}
		return out
	default:
		return input
	}
}

func urlQueryUnescape(raw string) (string, error) {
	if strings.Contains(raw, "%") {
		if decoded, err := url.QueryUnescape(raw); err == nil {
			return decoded, nil
		}
	}
	return raw, nil
}

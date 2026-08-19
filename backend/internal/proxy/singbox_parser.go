package proxy

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// IsSingBoxProtocol 判断是否为 sing-box 支持的协议（hysteria2/tuic/anytls）
func IsSingBoxProtocol(proxyConfig string) bool {
	l := strings.ToLower(strings.TrimSpace(proxyConfig))
	if strings.HasPrefix(l, "hysteria2://") || strings.HasPrefix(l, "hysteria://") || strings.HasPrefix(l, "hy2://") ||
		strings.HasPrefix(l, "anytls://") || strings.HasPrefix(l, "tuic://") {
		return true
	}
	// Clash YAML 格式
	if strings.Contains(l, "type: hysteria2") || strings.Contains(l, "type:hysteria2") ||
		strings.Contains(l, "type: hysteria") || strings.Contains(l, "type:hysteria") ||
		strings.Contains(l, "type: tuic") || strings.Contains(l, "type:tuic") ||
		strings.Contains(l, "type: anytls") || strings.Contains(l, "type:anytls") {
		return true
	}
	return false
}

// BuildSingBoxOutbound 解析节点配置，返回 sing-box outbound map
func BuildSingBoxOutbound(node string) (map[string]interface{}, error) {
	src := strings.TrimSpace(node)
	l := strings.ToLower(src)

	if strings.HasPrefix(l, "hysteria2://") || strings.HasPrefix(l, "hysteria://") || strings.HasPrefix(l, "hy2://") {
		return parseHysteria2URI(src)
	}
	if strings.HasPrefix(l, "anytls://") {
		return parseAnyTLSURI(src)
	}
	if strings.HasPrefix(l, "tuic://") {
		return parseTuicURI(src)
	}

	// Clash YAML 格式
	if strings.Contains(l, "type:") || strings.Contains(l, "proxies:") {
		return parseClashSingBoxNode(src)
	}

	return nil, fmt.Errorf("不支持的 sing-box 节点格式")
}

// parseHysteria2URI 解析 hysteria2:// URI
// 格式: hysteria2://password@host:port?sni=xxx&insecure=1
func parseHysteria2URI(node string) (map[string]interface{}, error) {
	node = normalizeHysteria2Scheme(node)

	u, err := url.Parse(node)
	if err != nil {
		return nil, fmt.Errorf("hysteria2 URI 解析失败: %v", err)
	}

	host := u.Hostname()
	portStr := u.Port()
	port, _ := strconv.Atoi(portStr)
	q := u.Query()
	password := u.User.Username()
	if password == "" {
		password = firstQuery(q, "auth", "password")
	}

	sni := q.Get("sni")
	if sni == "" {
		sni = q.Get("peer")
	}
	if sni == "" {
		sni = q.Get("servername")
	}
	insecure := isTruthyQuery(q.Get("insecure")) ||
		isTruthyQuery(q.Get("allowInsecure")) ||
		isTruthyQuery(q.Get("skip-cert-verify"))
	obfsPassword := firstQuery(q, "obfs-password", "obfs_password")

	if host == "" || port == 0 {
		return nil, fmt.Errorf("hysteria2 节点信息不完整: host=%s port=%d", host, port)
	}

	out := map[string]interface{}{
		"type":        "hysteria2",
		"tag":         "proxy-out",
		"server":      host,
		"server_port": port,
		"password":    password,
		"tls": map[string]interface{}{
			"enabled":  true,
			"insecure": insecure,
		},
	}

	if sni != "" {
		out["tls"].(map[string]interface{})["server_name"] = sni
	}
	if alpn := splitCSV(q.Get("alpn")); len(alpn) > 0 {
		out["tls"].(map[string]interface{})["alpn"] = alpn
	}

	if obfsPassword != "" {
		out["obfs"] = map[string]interface{}{
			"type":     "salamander",
			"password": obfsPassword,
		}
	}
	if up := firstQuery(q, "up", "upmbps", "up_mbps"); up != "" {
		out["up_mbps"] = parseBandwidthMbps(up)
	}
	if down := firstQuery(q, "down", "downmbps", "down_mbps"); down != "" {
		out["down_mbps"] = parseBandwidthMbps(down)
	}

	return out, nil
}

func normalizeHysteria2Scheme(node string) string {
	s := strings.TrimSpace(node)
	lower := strings.ToLower(s)
	switch {
	case strings.HasPrefix(lower, "hysteria://"):
		return "hysteria2://" + s[len("hysteria://"):]
	case strings.HasPrefix(lower, "hy2://"):
		return "hysteria2://" + s[len("hy2://"):]
	default:
		return s
	}
}

// parseAnyTLSURI 解析 anytls:// URI
// 格式: anytls://password@host:port?sni=xxx&insecure=1
func parseAnyTLSURI(node string) (map[string]interface{}, error) {
	u, err := url.Parse(node)
	if err != nil {
		return nil, fmt.Errorf("anytls URI 解析失败: %v", err)
	}

	host := u.Hostname()
	port, _ := strconv.Atoi(u.Port())
	password := u.User.Username()
	if password == "" {
		if p, ok := u.User.Password(); ok {
			password = p
		}
	}
	q := u.Query()
	sni := firstQuery(q, "sni", "peer", "servername")
	insecure := isTruthyQuery(q.Get("insecure")) ||
		isTruthyQuery(q.Get("allowInsecure")) ||
		isTruthyQuery(q.Get("skip-cert-verify"))

	if host == "" || port == 0 || password == "" {
		return nil, fmt.Errorf("anytls 节点信息不完整: host=%s port=%d password=%t", host, port, password != "")
	}

	out := map[string]interface{}{
		"type":        "anytls",
		"tag":         "proxy-out",
		"server":      host,
		"server_port": port,
		"password":    password,
		"tls": map[string]interface{}{
			"enabled":  true,
			"insecure": insecure,
		},
	}
	if sni != "" {
		out["tls"].(map[string]interface{})["server_name"] = sni
	}
	if alpn := splitCSV(q.Get("alpn")); len(alpn) > 0 {
		out["tls"].(map[string]interface{})["alpn"] = alpn
	}
	putStringField(out, "idle_session_check_interval", q.Get("idle_session_check_interval"))
	putStringField(out, "idle_session_timeout", q.Get("idle_session_timeout"))
	putIntField(out, "min_idle_session", q.Get("min_idle_session"))

	return out, nil
}

// parseTuicURI 解析 tuic:// URI
// 格式: tuic://uuid:password@host:port?sni=xxx&congestion_control=bbr&allow_insecure=1&alpn=h3
func parseTuicURI(node string) (map[string]interface{}, error) {
	u, err := url.Parse(node)
	if err != nil {
		return nil, fmt.Errorf("tuic URI 解析失败: %v", err)
	}

	host := u.Hostname()
	port, _ := strconv.Atoi(u.Port())
	q := u.Query()
	uuid := firstQuery(q, "uuid")
	password := ""
	if u.User != nil {
		uuid = firstNonEmptyString(uuid, u.User.Username())
		password, _ = u.User.Password()
	}
	sni := firstQuery(q, "sni", "peer", "servername")
	insecure := isTruthyQuery(q.Get("insecure")) ||
		isTruthyQuery(q.Get("allowInsecure")) ||
		isTruthyQuery(q.Get("allow_insecure")) ||
		isTruthyQuery(q.Get("skip-cert-verify"))
	congestionControl := firstQuery(q, "congestion_control", "congestion-control")
	if congestionControl == "" {
		congestionControl = "bbr"
	}
	udpRelayMode := firstQuery(q, "udp_relay_mode", "udp-relay-mode")

	if host == "" || port == 0 || uuid == "" {
		return nil, fmt.Errorf("tuic 节点信息不完整: host=%s port=%d uuid=%t", host, port, uuid != "")
	}

	tls := map[string]interface{}{
		"enabled":  true,
		"insecure": insecure,
	}
	if sni != "" {
		tls["server_name"] = sni
	}
	if alpn := splitCSV(q.Get("alpn")); len(alpn) > 0 {
		tls["alpn"] = alpn
	}

	out := map[string]interface{}{
		"type":               "tuic",
		"tag":                "proxy-out",
		"server":             host,
		"server_port":        port,
		"uuid":               uuid,
		"congestion_control": congestionControl,
		"tls":                tls,
	}
	if password != "" {
		out["password"] = password
	}
	if udpRelayMode != "" {
		out["udp_relay_mode"] = udpRelayMode
	}
	return out, nil
}

// parseClashSingBoxNode 解析 Clash YAML 格式的 sing-box 节点
func parseClashSingBoxNode(src string) (map[string]interface{}, error) {
	// 复用已有的 YAML 解析基础设施
	var payload interface{}
	if err := yaml.Unmarshal([]byte(src), &payload); err != nil {
		return nil, fmt.Errorf("YAML 解析失败: %v", err)
	}

	nodeMap := pickClashNode(payload)
	if nodeMap == nil {
		return nil, fmt.Errorf("节点解析失败")
	}

	nodeType := strings.ToLower(getMapString(nodeMap, "type"))
	switch nodeType {
	case "hysteria2", "hysteria":
		return buildSingBoxHysteria2FromClash(nodeMap)
	case "tuic":
		return buildSingBoxTUICFromClash(nodeMap)
	case "anytls":
		return buildSingBoxAnyTLSFromClash(nodeMap)
	default:
		return nil, fmt.Errorf("不支持的 sing-box 节点类型: %s", nodeType)
	}
}

func buildSingBoxHysteria2FromClash(node map[string]interface{}) (map[string]interface{}, error) {
	host := getMapString(node, "server")
	port := getMapInt(node, "port")
	password := getMapString(node, "password")
	sni := getMapString(node, "sni")
	if sni == "" {
		sni = getMapString(node, "servername")
	}
	skipVerify := getMapBool(node, "skip-cert-verify")

	if host == "" || port == 0 {
		return nil, fmt.Errorf("hysteria2 节点信息不完整")
	}

	tls := map[string]interface{}{
		"enabled":  true,
		"insecure": skipVerify,
	}
	if sni != "" {
		tls["server_name"] = sni
	}
	if alpnRaw, ok := node["alpn"]; ok {
		if alpnList := toStringSlice(alpnRaw); len(alpnList) > 0 {
			tls["alpn"] = alpnList
		}
	}

	out := map[string]interface{}{
		"type":        "hysteria2",
		"tag":         "proxy-out",
		"server":      host,
		"server_port": port,
		"password":    password,
		"tls":         tls,
	}

	// 带宽限制（可选）
	if up := getMapString(node, "up"); up != "" {
		out["up_mbps"] = parseBandwidthMbps(up)
	}
	if down := getMapString(node, "down"); down != "" {
		out["down_mbps"] = parseBandwidthMbps(down)
	}

	// obfs
	if obfsPassword := getMapString(node, "obfs-password"); obfsPassword != "" {
		out["obfs"] = map[string]interface{}{
			"type":     "salamander",
			"password": obfsPassword,
		}
	}

	return out, nil
}

func buildSingBoxTUICFromClash(node map[string]interface{}) (map[string]interface{}, error) {
	host := getMapString(node, "server")
	port := getMapInt(node, "port")
	uuid := getMapString(node, "uuid")
	password := getMapString(node, "password")
	sni := getMapString(node, "sni")
	skipVerify := getMapBool(node, "skip-cert-verify")

	if host == "" || port == 0 {
		return nil, fmt.Errorf("tuic 节点信息不完整")
	}

	tls := map[string]interface{}{
		"enabled":  true,
		"insecure": skipVerify,
	}
	if sni != "" {
		tls["server_name"] = sni
	}

	// alpn
	if alpnRaw, ok := node["alpn"]; ok {
		if alpnList := toStringSlice(alpnRaw); len(alpnList) > 0 {
			tls["alpn"] = alpnList
		}
	}

	return map[string]interface{}{
		"type":               "tuic",
		"tag":                "proxy-out",
		"server":             host,
		"server_port":        port,
		"uuid":               uuid,
		"password":           password,
		"congestion_control": "bbr",
		"tls":                tls,
	}, nil
}

func buildSingBoxAnyTLSFromClash(node map[string]interface{}) (map[string]interface{}, error) {
	host := getMapString(node, "server")
	port := getMapInt(node, "port")
	if port == 0 {
		port = getMapInt(node, "server_port")
	}
	password := getMapString(node, "password")
	sni := firstNonEmptyString(getMapString(node, "sni"), getMapString(node, "servername"))
	skipVerify := getMapBool(node, "skip-cert-verify")
	tlsMap := toStringMap(node["tls"])
	if tlsMap != nil {
		sni = firstNonEmptyString(sni, getMapString(tlsMap, "server_name"))
		skipVerify = skipVerify || getMapBool(tlsMap, "insecure")
	}

	if host == "" || port == 0 || password == "" {
		return nil, fmt.Errorf("anytls 节点信息不完整")
	}

	tls := map[string]interface{}{
		"enabled":  true,
		"insecure": skipVerify,
	}
	if sni != "" {
		tls["server_name"] = sni
	}
	if alpnRaw, ok := node["alpn"]; ok {
		if alpnList := toStringSlice(alpnRaw); len(alpnList) > 0 {
			tls["alpn"] = alpnList
		}
	}
	if _, ok := tls["alpn"]; !ok && tlsMap != nil {
		if alpnList := toStringSlice(tlsMap["alpn"]); len(alpnList) > 0 {
			tls["alpn"] = alpnList
		}
	}

	out := map[string]interface{}{
		"type":        "anytls",
		"tag":         "proxy-out",
		"server":      host,
		"server_port": port,
		"password":    password,
		"tls":         tls,
	}
	putStringField(out, "idle_session_check_interval", firstNonEmptyString(
		getMapString(node, "idle-session-check-interval"),
		getMapString(node, "idle_session_check_interval"),
	))
	putStringField(out, "idle_session_timeout", firstNonEmptyString(
		getMapString(node, "idle-session-timeout"),
		getMapString(node, "idle_session_timeout"),
	))
	if minIdleSession := getMapInt(node, "min-idle-session"); minIdleSession > 0 {
		out["min_idle_session"] = minIdleSession
	} else if minIdleSession := getMapInt(node, "min_idle_session"); minIdleSession > 0 {
		out["min_idle_session"] = minIdleSession
	}

	return out, nil
}

// parseBandwidthMbps 解析带宽字符串，返回 Mbps 整数
// 支持: "100 Mbps", "100", "100M"
func parseBandwidthMbps(s string) int {
	s = strings.TrimSpace(s)
	s = strings.ToUpper(s)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.TrimSuffix(s, "BPS")
	s = strings.TrimSuffix(s, "B")
	s = strings.TrimSuffix(s, "M")
	n, _ := strconv.Atoi(s)
	return n
}

// toStringSlice 将 interface{} 转为 []string
func toStringSlice(v interface{}) []string {
	if v == nil {
		return nil
	}
	if arr, ok := v.([]interface{}); ok {
		result := make([]string, 0, len(arr))
		for _, item := range arr {
			if s, ok := item.(string); ok {
				result = append(result, s)
			}
		}
		return result
	}
	if s, ok := v.(string); ok && s != "" {
		return []string{s}
	}
	return nil
}

func firstQuery(q url.Values, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(q.Get(key)); value != "" {
			return value
		}
	}
	return ""
}

func isTruthyQuery(value string) bool {
	text := strings.ToLower(strings.TrimSpace(value))
	return text == "1" || text == "true" || text == "yes"
}

func splitCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		text := strings.TrimSpace(part)
		if text != "" {
			result = append(result, text)
		}
	}
	return result
}

func putStringField(target map[string]interface{}, key string, value string) {
	if text := strings.TrimSpace(value); text != "" {
		target[key] = text
	}
}

func putIntField(target map[string]interface{}, key string, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && n > 0 {
		target[key] = n
	}
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if text := strings.TrimSpace(value); text != "" {
			return text
		}
	}
	return ""
}

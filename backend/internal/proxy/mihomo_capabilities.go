package proxy

import "strings"

type mihomoProtocolCapability struct {
	requiresServer bool
	requiresPort   bool
	udpCapable     bool
}

var mihomoProtocolCapabilities = map[string]mihomoProtocolCapability{
	"anytls":      {requiresServer: true, requiresPort: true, udpCapable: true},
	"direct":      {udpCapable: true},
	"gost-relay":  {requiresServer: true, requiresPort: true, udpCapable: true},
	"http":        {requiresServer: true, requiresPort: true},
	"hysteria":    {requiresServer: true, requiresPort: true, udpCapable: true},
	"hysteria2":   {requiresServer: true, requiresPort: true, udpCapable: true},
	"masque":      {requiresServer: true, requiresPort: true, udpCapable: true},
	"mieru":       {requiresServer: true, requiresPort: true, udpCapable: true},
	"openvpn":     {requiresServer: true, requiresPort: true, udpCapable: true},
	"shadowquic":  {requiresServer: true, requiresPort: true, udpCapable: true},
	"snell":       {requiresServer: true, requiresPort: true, udpCapable: true},
	"socks5":      {requiresServer: true, requiresPort: true, udpCapable: true},
	"ss":          {requiresServer: true, requiresPort: true, udpCapable: true},
	"ssr":         {requiresServer: true, requiresPort: true, udpCapable: true},
	"ssh":         {requiresServer: true, requiresPort: true},
	"sudoku":      {requiresServer: true, requiresPort: true, udpCapable: true},
	"tailscale":   {udpCapable: true},
	"trojan":      {requiresServer: true, requiresPort: true, udpCapable: true},
	"trusttunnel": {requiresServer: true, requiresPort: true, udpCapable: true},
	"tuic":        {requiresServer: true, requiresPort: true, udpCapable: true},
	"vless":       {requiresServer: true, requiresPort: true, udpCapable: true},
	"vmess":       {requiresServer: true, requiresPort: true, udpCapable: true},
	"wireguard":   {requiresServer: true, requiresPort: true, udpCapable: true},
	"zerotier":    {udpCapable: true},
}

func normalizeMihomoProtocol(value string) string {
	protocol := strings.ToLower(strings.TrimSpace(value))
	switch protocol {
	case "https":
		return "http"
	case "shadowsocks":
		return "ss"
	default:
		return protocol
	}
}

func mihomoCapabilityFor(value string) (mihomoProtocolCapability, bool) {
	capability, ok := mihomoProtocolCapabilities[normalizeMihomoProtocol(value)]
	return capability, ok
}

func mihomoNodeRequiresPacketDialer(node map[string]interface{}) bool {
	switch normalizeMihomoProtocol(getMapString(node, "type")) {
	case "hysteria", "hysteria2", "tuic", "wireguard", "shadowquic", "tailscale", "zerotier":
		return true
	case "masque":
		return !strings.EqualFold(strings.TrimSpace(getMapString(node, "network")), "h2")
	case "openvpn":
		return !strings.HasPrefix(strings.ToLower(strings.TrimSpace(getMapString(node, "proto"))), "tcp")
	case "trusttunnel":
		return getMapBool(node, "quic")
	default:
		return false
	}
}

package proxy

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"

	MD "github.com/metacubex/mihomo/component/dialer"
	MR "github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	MDNS "github.com/metacubex/mihomo/dns"
)

type mihomoResolverDialer struct {
	resolver MR.Resolver
}

func (d *mihomoResolverDialer) DialContext(ctx context.Context, network string, address string) (net.Conn, error) {
	return MD.DialContext(ctx, network, address, MD.WithResolver(d.resolver))
}

func (d *mihomoResolverDialer) ListenPacket(ctx context.Context, network string, address string, rAddrPort netip.AddrPort) (net.PacketConn, error) {
	return MD.ListenPacket(ctx, network, address, rAddrPort, MD.WithResolver(d.resolver))
}

func newMihomoResolverDialer(raw string, root map[string]interface{}) (C.Dialer, func(), error) {
	servers := mihomoDNSServerValues(raw, root)
	if len(servers) == 0 {
		return nil, func() {}, nil
	}
	nameservers := make([]MDNS.NameServer, 0, len(servers))
	for _, server := range servers {
		nameserver, err := parseMihomoNameServer(server)
		if err != nil {
			return nil, nil, err
		}
		nameservers = append(nameservers, nameserver)
	}
	resolvers := MDNS.NewResolver(MDNS.Config{
		Main:        nameservers,
		Default:     nameservers,
		ProxyServer: nameservers,
		IPv6:        true,
	})
	resolver := MR.Resolver(resolvers.Resolver)
	return &mihomoResolverDialer{resolver: resolver}, func() {
		resolver.ClearCache()
		resolver.ResetConnection()
	}, nil
}

func mihomoDNSServerValues(raw string, root map[string]interface{}) []string {
	var input interface{}
	if strings.TrimSpace(raw) != "" {
		if parsed := parseClashDNSConfig(raw); parsed != nil {
			input = parsed
		} else {
			input = strings.Split(raw, ",")
		}
	} else if root != nil {
		input = root["dns"]
	}

	dnsConfig := toStringMap(normalizeClashYAMLValue(input))
	values := make([]string, 0, 4)
	if dnsConfig != nil {
		for _, key := range []string{"proxy-server-nameserver", "default-nameserver", "nameserver"} {
			values = append(values, stringValues(dnsConfig[key])...)
		}
	} else {
		values = append(values, stringValues(input)...)
	}

	seen := make(map[string]struct{}, len(values))
	servers := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		servers = append(servers, value)
	}
	return servers
}

func stringValues(value interface{}) []string {
	switch values := value.(type) {
	case string:
		return []string{values}
	case []string:
		return values
	case []interface{}:
		out := make([]string, 0, len(values))
		for _, item := range values {
			if text := strings.TrimSpace(fmt.Sprint(item)); text != "" {
				out = append(out, text)
			}
		}
		return out
	default:
		return nil
	}
}

func parseMihomoNameServer(server string) (MDNS.NameServer, error) {
	server = strings.TrimSpace(server)
	if server == "system" {
		server = "system://"
	} else if !strings.Contains(server, "://") {
		server = "udp://" + server
	}
	u, err := url.Parse(server)
	if err != nil {
		return MDNS.NameServer{}, fmt.Errorf("DNS 地址格式无效 %q: %w", server, err)
	}
	params := map[string]string{}
	for _, fragment := range strings.Split(u.Fragment, "&") {
		if fragment == "" {
			continue
		}
		parts := strings.SplitN(fragment, "=", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
			return MDNS.NameServer{}, fmt.Errorf("DNS 地址不支持代理选择片段: %s", server)
		}
		params[parts[0]] = parts[1]
	}

	nameserver := MDNS.NameServer{Params: params}
	switch strings.ToLower(u.Scheme) {
	case "udp":
		nameserver.Addr, err = hostWithDefaultPort(u.Host, "53")
	case "tcp":
		nameserver.Net = "tcp"
		nameserver.Addr, err = hostWithDefaultPort(u.Host, "53")
	case "tls":
		nameserver.Net = "tls"
		nameserver.Addr, err = hostWithDefaultPort(u.Host, "853")
	case "http", "https":
		nameserver.Net = "https"
		port := "443"
		if strings.EqualFold(u.Scheme, "http") {
			port = "80"
		}
		var host string
		host, err = hostWithDefaultPort(u.Host, port)
		if err == nil {
			nameserver.Addr = (&url.URL{Scheme: u.Scheme, Host: host, Path: u.Path, RawQuery: u.RawQuery, User: u.User}).String()
		}
	case "quic":
		nameserver.Net = "quic"
		nameserver.Addr, err = hostWithDefaultPort(u.Host, "853")
	case "system":
		nameserver.Net = "system"
	default:
		return MDNS.NameServer{}, fmt.Errorf("不支持的 DNS scheme: %s", u.Scheme)
	}
	if err != nil {
		return MDNS.NameServer{}, fmt.Errorf("DNS 地址格式无效 %q: %w", server, err)
	}
	return nameserver, nil
}

func hostWithDefaultPort(host string, defaultPort string) (string, error) {
	if host == "" {
		return "", fmt.Errorf("缺少主机")
	}
	if parsedHost, parsedPort, err := net.SplitHostPort(host); err == nil {
		return net.JoinHostPort(parsedHost, parsedPort), nil
	}
	bareHost := strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if ip, err := netip.ParseAddr(bareHost); err == nil {
		return net.JoinHostPort(ip.String(), defaultPort), nil
	}
	if strings.Contains(host, ":") {
		return "", fmt.Errorf("无效主机或端口: %s", host)
	}
	return net.JoinHostPort(host, defaultPort), nil
}

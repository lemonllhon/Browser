package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/inbound"
	"github.com/metacubex/mihomo/component/nat"
	C "github.com/metacubex/mihomo/constant"
	// Required: the resolver package registers its SystemResolver in init()
	// (dns/system.go). component/dialer's parseAddr falls back to it when no
	// proxy-server host resolver is configured, so importing it is mandatory
	// for outbound dials to resolve server hostnames.
	_ "github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/listener/socks"
)

func init() {
	// The socks listener filters accepted connections through the global LAN
	// allow-filter (adapter/inbound.IsRemoteAddrDisAllowed). With an empty
	// allow-list every connection is dropped, loopback included. The
	// process-mode config defaults lan-allowed-ips to 0.0.0.0/0,::/0; mirror
	// that here. The listener itself is bound to 127.0.0.1, so no other
	// client can reach it.
	inbound.SetAllowedIPs([]netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/0"),
		netip.MustParsePrefix("::/0"),
	})
}

// MihomoEmbeddedEngine runs the mihomo library in-process: a SOCKS5 listener
// on the reserved loopback port, a custom tunnel that dials every TCP
// connection through the parsed outbound proxy (optionally chained to a front
// proxy), and a per-engine nat table.
//
// Known limitation vs. the process-mode bridge (mixed-port): the socks
// listener created here only relays TCP. UDP associate is not established, so
// UDP-based traffic (e.g. QUIC) falls back to TCP in the browser. This is
// acceptable for browser traffic and is a documented stage-5 gate note.
type MihomoEmbeddedEngine struct {
	mu          sync.Mutex
	status      EngineStatus
	lastErr     error
	spec        EngineSpec
	reservation *portReservation
	listener    *socks.Listener
	proxy       C.Proxy
	front       C.Proxy
	stopOnce    sync.Once
}

var _ ProxyEngine = (*MihomoEmbeddedEngine)(nil)

func newMihomoEmbeddedEngine(spec *EngineSpec, src string, frontUpstream string, dnsServers string, reservation *portReservation) (ProxyEngine, error) {
	node, _, err := parseClashBridgeNode(src)
	if err != nil {
		return nil, err
	}
	// Embedded chaining uses WithDialerForAPI, not mihomo's global proxy
	// registry (proxydialer.NewByName), so the dialer-proxy field must be
	// stripped from the node mapping before parsing.
	delete(node, "dialer-proxy")

	opts := make([]adapter.ProxyOption, 0, 1)
	var front C.Proxy
	if strings.TrimSpace(frontUpstream) != "" {
		frontNode, err := buildClashStandardProxyNode(frontUpstream, "TRACE-FRONT")
		if err != nil {
			return nil, fmt.Errorf("前置代理无法用于链式代理: %w", err)
		}
		nodeType := strings.ToLower(strings.TrimSpace(getMapString(node, "type")))
		frontType := strings.ToLower(strings.TrimSpace(getMapString(frontNode, "type")))
		if frontType == "http" && (nodeType == "hysteria" || nodeType == "hysteria2" || nodeType == "tuic" || nodeType == "wireguard") {
			return nil, fmt.Errorf("HTTP/HTTPS 前置代理不支持需要 UDP 的 %s 最终节点，请改用 SOCKS5 前置节点", nodeType)
		}
		front, err = adapter.ParseProxy(frontNode)
		if err != nil {
			return nil, fmt.Errorf("前置代理解析失败: %w", err)
		}
		opts = append(opts, adapter.WithDialerForAPI(&proxyAsDialer{proxy: front}))
	}

	proxy, err := adapter.ParseProxy(node, opts...)
	if err != nil {
		return nil, fmt.Errorf("节点解析失败: %w", err)
	}

	return &MihomoEmbeddedEngine{
		status:      EngineNew,
		spec:        *spec,
		reservation: reservation,
		proxy:       proxy,
		front:       front,
	}, nil
}

func (e *MihomoEmbeddedEngine) Start(ctx context.Context) error {
	e.mu.Lock()
	if e.status == EngineRunning || e.status == EngineStarting {
		e.mu.Unlock()
		return nil
	}
	e.status = EngineStarting
	e.mu.Unlock()

	if e.reservation != nil {
		if err := e.reservation.Close(); err != nil {
			e.setError(fmt.Errorf("端口释放失败: %w", err))
			return e.lastErr
		}
		e.reservation = nil
	}

	listener, err := socks.New(net.JoinHostPort(e.spec.ListenHost, strconv.Itoa(e.spec.ListenPort)), &mihomoBridgeTunnel{proxy: e.proxy})
	if err != nil {
		e.setError(err)
		return err
	}
	e.listener = listener

	e.mu.Lock()
	e.status = EngineRunning
	e.mu.Unlock()
	return nil
}

func (e *MihomoEmbeddedEngine) Stop(ctx context.Context) error {
	var stopErr error
	e.stopOnce.Do(func() {
		e.mu.Lock()
		if e.status == EngineStopped || e.status == EngineError {
			e.mu.Unlock()
			return
		}
		e.status = EngineStopping
		e.mu.Unlock()

		if e.listener != nil {
			if err := e.listener.Close(); err != nil {
				stopErr = err
			}
		}
		if e.proxy != nil {
			_ = e.proxy.Close()
		}
		if e.front != nil {
			_ = e.front.Close()
		}

		e.mu.Lock()
		if stopErr != nil {
			e.status = EngineError
			e.lastErr = stopErr
		} else {
			e.status = EngineStopped
		}
		e.mu.Unlock()
	})
	return stopErr
}

func (e *MihomoEmbeddedEngine) ListenAddr() string {
	return net.JoinHostPort(e.spec.ListenHost, strconv.Itoa(e.spec.ListenPort))
}

func (e *MihomoEmbeddedEngine) Status() EngineStatus {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.status
}

func (e *MihomoEmbeddedEngine) LastError() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.lastErr
}

func (e *MihomoEmbeddedEngine) setError(err error) {
	e.mu.Lock()
	e.status = EngineError
	e.lastErr = err
	e.mu.Unlock()
}

// proxyAsDialer adapts a C.Proxy to the C.Dialer interface used by
// adapter.WithDialerForAPI so one outbound can dial through another. C.Proxy
// does not implement C.Dialer directly (its DialContext takes a metadata).
type proxyAsDialer struct {
	proxy C.Proxy
}

func (d *proxyAsDialer) DialContext(ctx context.Context, network string, address string) (net.Conn, error) {
	host, portStr, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, err
	}
	conn, err := d.proxy.DialContext(ctx, &C.Metadata{
		NetWork: C.TCP,
		Host:    host,
		DstPort: uint16(port),
	})
	if err != nil {
		return nil, err
	}
	return conn, nil
}

func (d *proxyAsDialer) ListenPacket(ctx context.Context, network string, address string, rAddrPort netip.AddrPort) (net.PacketConn, error) {
	return nil, errors.New("UDP chaining through a proxy dialer is not supported")
}

// mihomoBridgeTunnel is the C.Tunnel implementation that forwards accepted
// SOCKS5 TCP connections through the parsed outbound proxy.
type mihomoBridgeTunnel struct {
	proxy C.Proxy
}

func (t *mihomoBridgeTunnel) HandleTCPConn(conn net.Conn, metadata *C.Metadata) {
	defer conn.Close()
	remote, err := t.proxy.DialContext(context.Background(), metadata)
	if err != nil {
		return
	}
	defer remote.Close()
	relayConnections(conn, remote)
}

// HandleUDPPacket drops UDP relay traffic. The socks listener does not
// establish a UDP associate relay (see the engine's known-limitation note).
func (t *mihomoBridgeTunnel) HandleUDPPacket(packet C.UDPPacket, metadata *C.Metadata) {
	packet.Drop()
}

func (t *mihomoBridgeTunnel) NatTable() C.NatTable {
	return nat.New()
}

func relayConnections(a net.Conn, b net.Conn) {
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(b, a)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(a, b)
		done <- struct{}{}
	}()
	<-done
	<-done
}
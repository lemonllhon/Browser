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
// TCP and UDP listeners share the same loopback port. Browser launch policy
// still disables QUIC independently to preserve its proxy leak boundary.
type MihomoEmbeddedEngine struct {
	lifecycleMu     sync.Mutex
	mu              sync.Mutex
	status          EngineStatus
	lastErr         error
	spec            EngineSpec
	reservation     *portReservation
	listener        *socks.Listener
	udpListener     *socks.UDPListener
	proxy           C.Proxy
	front           C.Proxy
	dnsReset        func()
	runCtx          context.Context
	cancel          context.CancelFunc
	activeConns     map[net.Conn]struct{}
	relayWG         sync.WaitGroup
	udpMu           sync.Mutex
	udpAssociations map[string]*mihomoUDPAssociation
	udpWG           sync.WaitGroup
	cleanupDone     chan struct{}
	cleanupErr      error
}

var _ ProxyEngine = (*MihomoEmbeddedEngine)(nil)

func newMihomoEmbeddedEngine(spec *EngineSpec, src string, frontUpstream string, dnsServers string, reservation *portReservation) (ProxyEngine, error) {
	node, root, err := parseClashBridgeNode(src)
	if err != nil {
		return nil, err
	}
	// Embedded chaining uses WithDialerForAPI, not mihomo's global proxy
	// registry (proxydialer.NewByName), so the dialer-proxy field must be
	// stripped from the node mapping before parsing.
	delete(node, "dialer-proxy")

	opts := make([]adapter.ProxyOption, 0, 1)
	dnsDialer, dnsReset, err := newMihomoResolverDialer(dnsServers, root)
	if err != nil {
		return nil, fmt.Errorf("Mihomo DNS 配置无效: %w", err)
	}
	if dnsDialer != nil {
		opts = append(opts, adapter.WithDialerForAPI(dnsDialer))
	}
	var front C.Proxy
	if strings.TrimSpace(frontUpstream) != "" {
		frontNode, err := buildClashStandardProxyNode(frontUpstream, "TRACE-FRONT")
		if err != nil {
			dnsReset()
			return nil, fmt.Errorf("前置代理无法用于链式代理: %w", err)
		}
		nodeType := strings.ToLower(strings.TrimSpace(getMapString(node, "type")))
		if mihomoNodeRequiresPacketDialer(node) {
			dnsReset()
			return nil, fmt.Errorf("前置链式代理暂不支持需要 UDP 的 %s 最终节点", nodeType)
		}
		frontOpts := make([]adapter.ProxyOption, 0, 1)
		if dnsDialer != nil {
			frontOpts = append(frontOpts, adapter.WithDialerForAPI(dnsDialer))
		}
		front, err = adapter.ParseProxy(frontNode, frontOpts...)
		if err != nil {
			dnsReset()
			return nil, fmt.Errorf("前置代理解析失败: %w", err)
		}
		opts = []adapter.ProxyOption{adapter.WithDialerForAPI(&proxyAsDialer{proxy: front})}
	}

	proxy, err := adapter.ParseProxy(node, opts...)
	if err != nil {
		if front != nil {
			_ = front.Close()
		}
		dnsReset()
		return nil, fmt.Errorf("节点解析失败: %w", err)
	}

	return &MihomoEmbeddedEngine{
		status:          EngineNew,
		spec:            *spec,
		reservation:     reservation,
		proxy:           proxy,
		front:           front,
		dnsReset:        dnsReset,
		activeConns:     make(map[net.Conn]struct{}),
		udpAssociations: make(map[string]*mihomoUDPAssociation),
	}, nil
}

func (e *MihomoEmbeddedEngine) Start(ctx context.Context) error {
	e.lifecycleMu.Lock()
	defer e.lifecycleMu.Unlock()

	e.mu.Lock()
	if e.status == EngineRunning || e.status == EngineStarting {
		e.mu.Unlock()
		return nil
	}
	if e.status == EngineStopping || e.status == EngineStopped || e.cleanupDone != nil {
		e.mu.Unlock()
		return fmt.Errorf("mihomo 引擎已停止")
	}
	e.status = EngineStarting
	e.lastErr = nil
	e.runCtx, e.cancel = context.WithCancel(context.Background())
	e.mu.Unlock()

	if e.reservation != nil {
		if err := e.reservation.Close(); err != nil {
			e.setError(fmt.Errorf("端口释放失败: %w", err))
			return e.lastErr
		}
		e.reservation = nil
	}

	listenAddr := net.JoinHostPort(e.spec.ListenHost, strconv.Itoa(e.spec.ListenPort))
	tunnel := &mihomoBridgeTunnel{engine: e}
	listener, err := socks.New(listenAddr, tunnel)
	if err != nil {
		e.setError(err)
		return err
	}
	udpListener, err := socks.NewUDP(listenAddr, tunnel)
	if err != nil {
		_ = listener.Close()
		e.setError(err)
		return err
	}
	e.listener = listener
	e.udpListener = udpListener

	e.mu.Lock()
	e.status = EngineRunning
	e.mu.Unlock()
	return nil
}

func (e *MihomoEmbeddedEngine) Stop(ctx context.Context) error {
	e.lifecycleMu.Lock()
	if ctx == nil {
		ctx = context.Background()
	}

	e.mu.Lock()
	if e.status == EngineStopped {
		e.mu.Unlock()
		e.lifecycleMu.Unlock()
		return nil
	}
	if e.cleanupDone == nil {
		e.status = EngineStopping
		e.cleanupDone = make(chan struct{})
		done := e.cleanupDone
		cancel := e.cancel
		listener := e.listener
		udpListener := e.udpListener
		proxy := e.proxy
		front := e.front
		dnsReset := e.dnsReset
		reservation := e.reservation
		connections := make([]net.Conn, 0, len(e.activeConns))
		for conn := range e.activeConns {
			connections = append(connections, conn)
		}
		e.cancel = nil
		e.runCtx = nil
		e.listener = nil
		e.udpListener = nil
		e.proxy = nil
		e.front = nil
		e.dnsReset = nil
		e.reservation = nil
		e.mu.Unlock()

		if cancel != nil {
			cancel()
		}
		go e.cleanup(listener, udpListener, proxy, front, dnsReset, reservation, connections, done)
	} else {
		e.mu.Unlock()
	}

	e.mu.Lock()
	done := e.cleanupDone
	e.mu.Unlock()
	e.lifecycleMu.Unlock()
	select {
	case <-done:
		e.mu.Lock()
		stopErr := e.cleanupErr
		e.mu.Unlock()
		return stopErr
	case <-ctx.Done():
		e.mu.Lock()
		if e.status != EngineStopped {
			e.status = EngineError
			e.lastErr = ctx.Err()
		}
		e.mu.Unlock()
		return ctx.Err()
	}
}

func (e *MihomoEmbeddedEngine) cleanup(listener *socks.Listener, udpListener *socks.UDPListener, proxy C.Proxy, front C.Proxy, dnsReset func(), reservation *portReservation, connections []net.Conn, done chan struct{}) {
	var stopErr error
	if listener != nil {
		stopErr = errors.Join(stopErr, listener.Close())
	}
	if udpListener != nil {
		stopErr = errors.Join(stopErr, udpListener.Close())
	}
	for _, conn := range connections {
		_ = conn.Close()
	}
	e.closeUDPAssociations()
	closeResults := make(chan error, 2)
	closeCount := 0
	for _, resource := range []C.Proxy{proxy, front} {
		if resource == nil {
			continue
		}
		closeCount++
		go func(resource C.Proxy) {
			closeResults <- resource.Close()
		}(resource)
	}
	e.relayWG.Wait()
	e.udpWG.Wait()
	for index := 0; index < closeCount; index++ {
		stopErr = errors.Join(stopErr, <-closeResults)
	}
	if dnsReset != nil {
		dnsReset()
	}
	if reservation != nil {
		stopErr = errors.Join(stopErr, reservation.Close())
	}

	e.mu.Lock()
	e.cleanupErr = stopErr
	if stopErr != nil {
		e.status = EngineError
		e.lastErr = stopErr
	} else {
		e.status = EngineStopped
		e.lastErr = nil
	}
	e.mu.Unlock()
	close(done)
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
	engine *MihomoEmbeddedEngine
}

func (t *mihomoBridgeTunnel) HandleTCPConn(conn net.Conn, metadata *C.Metadata) {
	if t == nil || t.engine == nil {
		_ = conn.Close()
		return
	}
	proxy, ctx, ok := t.engine.beginRelay(conn)
	if !ok {
		_ = conn.Close()
		return
	}
	defer t.engine.endRelay(conn)
	defer conn.Close()

	remote, err := proxy.DialContext(ctx, metadata)
	if err != nil {
		return
	}
	if !t.engine.trackConn(remote) {
		_ = remote.Close()
		return
	}
	defer t.engine.untrackConn(remote)
	defer remote.Close()
	relayConnections(conn, remote)
}

func (e *MihomoEmbeddedEngine) beginRelay(conn net.Conn) (C.Proxy, context.Context, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.status != EngineRunning || e.proxy == nil || e.runCtx == nil {
		return nil, nil, false
	}
	e.activeConns[conn] = struct{}{}
	e.relayWG.Add(1)
	return e.proxy, e.runCtx, true
}

func (e *MihomoEmbeddedEngine) endRelay(conn net.Conn) {
	e.untrackConn(conn)
	e.relayWG.Done()
}

func (e *MihomoEmbeddedEngine) trackConn(conn net.Conn) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.status != EngineRunning {
		return false
	}
	e.activeConns[conn] = struct{}{}
	return true
}

func (e *MihomoEmbeddedEngine) untrackConn(conn net.Conn) {
	e.mu.Lock()
	delete(e.activeConns, conn)
	e.mu.Unlock()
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
	_ = a.Close()
	_ = b.Close()
	<-done
}

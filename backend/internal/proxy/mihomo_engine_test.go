package proxy

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	msocks5 "github.com/metacubex/mihomo/transport/socks5"
	mdns "github.com/miekg/dns"
)

// testSocks5Server is a minimal SOCKS5 relay server used as the node/front
// target for the embedded engine tests. It accepts no-auth, supports CONNECT
// over IPv4/IPv6/domain and relays bytes.
type testSocks5Server struct {
	listener net.Listener
	addr     string
}

type blockingCloseProxy struct {
	C.Proxy
	started chan struct{}
	release chan struct{}
}

type closeUnblocksDialProxy struct {
	C.Proxy
	dialOnce    sync.Once
	closeOnce   sync.Once
	dialStarted chan struct{}
	closed      chan struct{}
}

func (p *closeUnblocksDialProxy) DialContext(context.Context, *C.Metadata) (C.Conn, error) {
	p.dialOnce.Do(func() { close(p.dialStarted) })
	<-p.closed
	return nil, errors.New("proxy closed")
}

func (p *closeUnblocksDialProxy) Close() error {
	p.closeOnce.Do(func() { close(p.closed) })
	return p.Proxy.Close()
}

func (p *blockingCloseProxy) Close() error {
	close(p.started)
	<-p.release
	return p.Proxy.Close()
}

func startTestSocks5Server(t *testing.T) *testSocks5Server {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("socks5 server listen failed: %v", err)
	}
	s := &testSocks5Server{listener: listener, addr: listener.Addr().String()}
	go s.serve()
	t.Cleanup(func() { _ = listener.Close() })
	return s
}

func (s *testSocks5Server) port() int {
	_, portStr, err := net.SplitHostPort(s.addr)
	if err != nil {
		return 0
	}
	port, _ := strconv.Atoi(portStr)
	return port
}

func (s *testSocks5Server) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		go s.handle(conn)
	}
}

func (s *testSocks5Server) handle(conn net.Conn) {
	defer conn.Close()

	greeting := make([]byte, 2)
	if _, err := io.ReadFull(conn, greeting); err != nil {
		return
	}
	if greeting[0] != 5 {
		return
	}
	methods := make([]byte, int(greeting[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return
	}
	if _, err := conn.Write([]byte{5, 0}); err != nil {
		return
	}

	head := make([]byte, 4)
	if _, err := io.ReadFull(conn, head); err != nil {
		return
	}
	if head[0] != 5 || head[1] != 1 {
		return
	}
	var host string
	switch head[3] {
	case 1:
		ip := make([]byte, 4)
		if _, err := io.ReadFull(conn, ip); err != nil {
			return
		}
		host = net.IP(ip).String()
	case 3:
		length := make([]byte, 1)
		if _, err := io.ReadFull(conn, length); err != nil {
			return
		}
		domain := make([]byte, int(length[0]))
		if _, err := io.ReadFull(conn, domain); err != nil {
			return
		}
		host = string(domain)
	case 4:
		ip := make([]byte, 16)
		if _, err := io.ReadFull(conn, ip); err != nil {
			return
		}
		host = net.IP(ip).String()
	default:
		return
	}
	portBytes := make([]byte, 2)
	if _, err := io.ReadFull(conn, portBytes); err != nil {
		return
	}
	port := binary.BigEndian.Uint16(portBytes)

	remote, err := net.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(int(port))))
	if err != nil {
		_, _ = conn.Write([]byte{5, 1, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	defer remote.Close()
	if _, err := conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return
	}
	relayConnections(conn, remote)
}

// socks5ClientConnect performs the no-auth CONNECT handshake against a SOCKS5
// server and returns the established relay connection.
func socks5ClientConnect(proxyAddr string, targetHostPort string) (net.Conn, error) {
	conn, err := net.Dial("tcp", proxyAddr)
	if err != nil {
		return nil, err
	}
	if _, err := conn.Write([]byte{5, 1, 0}); err != nil {
		conn.Close()
		return nil, err
	}
	reply := make([]byte, 2)
	if _, err := io.ReadFull(conn, reply); err != nil {
		conn.Close()
		return nil, err
	}
	if reply[0] != 5 || reply[1] != 0 {
		conn.Close()
		return nil, fmt.Errorf("socks5 auth failed: %v", reply)
	}

	host, portStr, err := net.SplitHostPort(targetHostPort)
	if err != nil {
		conn.Close()
		return nil, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		conn.Close()
		return nil, err
	}
	request := []byte{5, 1, 0, 3, byte(len(host))}
	request = append(request, host...)
	request = append(request, byte(port>>8), byte(port&0xff))
	if _, err := conn.Write(request); err != nil {
		conn.Close()
		return nil, err
	}

	response := make([]byte, 10)
	if _, err := io.ReadFull(conn, response); err != nil {
		conn.Close()
		return nil, err
	}
	if response[1] != 0 {
		conn.Close()
		return nil, fmt.Errorf("socks5 connect failed: code %d", response[1])
	}
	return conn, nil
}

func socks5ClientUDPAssociate(proxyAddr string) (net.Conn, *net.UDPConn, error) {
	control, err := net.Dial("tcp", proxyAddr)
	if err != nil {
		return nil, nil, err
	}
	if _, err := control.Write([]byte{5, 1, 0}); err != nil {
		control.Close()
		return nil, nil, err
	}
	authReply := make([]byte, 2)
	if _, err := io.ReadFull(control, authReply); err != nil || authReply[1] != 0 {
		control.Close()
		return nil, nil, fmt.Errorf("SOCKS5 UDP auth failed: reply=%v err=%v", authReply, err)
	}
	if _, err := control.Write([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		control.Close()
		return nil, nil, err
	}
	associateReply := make([]byte, 10)
	if _, err := io.ReadFull(control, associateReply); err != nil || associateReply[1] != 0 {
		control.Close()
		return nil, nil, fmt.Errorf("SOCKS5 UDP associate failed: reply=%v err=%v", associateReply, err)
	}
	udpConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		control.Close()
		return nil, nil, err
	}
	return control, udpConn, nil
}

// fetchThroughProxy issues an HTTP GET through an established relay connection.
func fetchThroughProxy(conn net.Conn, targetURL string) (int, string, error) {
	req, err := http.NewRequest(http.MethodGet, targetURL, nil)
	if err != nil {
		return 0, "", err
	}
	if err := req.Write(conn); err != nil {
		return 0, "", err
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, "", err
	}
	return resp.StatusCode, string(body), nil
}

func newTestMihomoEngine(t *testing.T, nodeSrc string, frontUpstream string) *MihomoEmbeddedEngine {
	return newTestMihomoEngineWithDNS(t, nodeSrc, frontUpstream, "")
}

func newTestMihomoEngineWithDNS(t *testing.T, nodeSrc string, frontUpstream string, dnsServers string) *MihomoEmbeddedEngine {
	t.Helper()
	reservation, err := reserveAvailablePort()
	if err != nil {
		t.Fatalf("reserve port failed: %v", err)
	}
	spec := &EngineSpec{
		Kind:          EngineKindMihomo,
		NodeKey:       "test-node",
		Config:        nodeSrc,
		FrontUpstream: frontUpstream,
		ListenHost:    "127.0.0.1",
		ListenPort:    reservation.Port,
	}
	engine, err := newMihomoEmbeddedEngine(spec, nodeSrc, frontUpstream, dnsServers, reservation)
	if err != nil {
		t.Fatalf("newMihomoEmbeddedEngine failed: %v", err)
	}
	t.Cleanup(func() { _ = engine.Stop(context.Background()) })
	if err := engine.Start(context.Background()); err != nil {
		t.Fatalf("engine start failed: %v", err)
	}
	return engine.(*MihomoEmbeddedEngine)
}

func startTestDNSServer(t *testing.T, host string, ip net.IP) (string, <-chan string) {
	t.Helper()
	packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("DNS listen failed: %v", err)
	}
	queries := make(chan string, 8)
	server := &mdns.Server{
		PacketConn: packetConn,
		Handler: mdns.HandlerFunc(func(w mdns.ResponseWriter, request *mdns.Msg) {
			response := new(mdns.Msg)
			response.SetReply(request)
			for _, question := range request.Question {
				select {
				case queries <- question.Name:
				default:
				}
				if question.Qtype == mdns.TypeA && strings.EqualFold(question.Name, host) {
					response.Answer = append(response.Answer, &mdns.A{
						Hdr: mdns.RR_Header{Name: question.Name, Rrtype: mdns.TypeA, Class: mdns.ClassINET, Ttl: 30},
						A:   ip.To4(),
					})
				}
			}
			_ = w.WriteMsg(response)
		}),
	}
	go func() { _ = server.ActivateAndServe() }()
	t.Cleanup(func() { _ = server.Shutdown() })
	return packetConn.LocalAddr().String(), queries
}

func TestMihomoEmbeddedEngineRelaysTraffic(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	}))
	defer target.Close()

	socksNode := startTestSocks5Server(t)
	nodeSrc := fmt.Sprintf("type: socks5\nname: test-node\nserver: 127.0.0.1\nport: %d\n", socksNode.port())
	engine := newTestMihomoEngine(t, nodeSrc, "")

	conn, err := socks5ClientConnect(engine.ListenAddr(), strings.TrimPrefix(target.URL, "http://"))
	if err != nil {
		t.Fatalf("socks5 connect through engine failed: %v", err)
	}
	defer conn.Close()

	status, body, err := fetchThroughProxy(conn, target.URL)
	if err != nil {
		t.Fatalf("HTTP through engine failed: %v", err)
	}
	if status != http.StatusOK || body != "ok" {
		t.Fatalf("unexpected response: status %d body %q", status, body)
	}
}

func TestMihomoEmbeddedEngineUsesPerEngineDNSForProxyServer(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "dns-ok")
	}))
	defer target.Close()

	socksNode := startTestSocks5Server(t)
	dnsAddr, queries := startTestDNSServer(t, "proxy.test.", net.ParseIP("127.0.0.1"))
	nodeSrc := fmt.Sprintf("type: socks5\nname: dns-node\nserver: proxy.test\nport: %d\n", socksNode.port())
	engine := newTestMihomoEngineWithDNS(t, nodeSrc, "", dnsAddr)

	conn, err := socks5ClientConnect(engine.ListenAddr(), strings.TrimPrefix(target.URL, "http://"))
	if err != nil {
		t.Fatalf("connect through custom DNS engine failed: %v", err)
	}
	defer conn.Close()
	status, body, err := fetchThroughProxy(conn, target.URL)
	if err != nil || status != http.StatusOK || body != "dns-ok" {
		t.Fatalf("custom DNS relay failed: status=%d body=%q err=%v", status, body, err)
	}

	select {
	case query := <-queries:
		if !strings.EqualFold(query, "proxy.test.") {
			t.Fatalf("unexpected DNS query: %s", query)
		}
	case <-time.After(time.Second):
		t.Fatal("custom DNS server did not receive proxy hostname query")
	}
}

func TestMihomoEmbeddedEngineAcceptsDoHH3DNSConfig(t *testing.T) {
	engine := newTestMihomoEngineWithDNS(
		t,
		"type: direct\nname: direct-h3-dns\n",
		"",
		"https://223.6.6.6/dns-query#h3=true",
	)
	if engine.Status() != EngineRunning {
		t.Fatalf("expected running engine with DoH h3 DNS, got %s", engine.Status())
	}
}

func TestMihomoEmbeddedEnginesKeepDNSResolversIsolated(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "isolated")
	}))
	defer target.Close()
	socksNode := startTestSocks5Server(t)
	dnsA, queriesA := startTestDNSServer(t, "shared.test.", net.ParseIP("127.0.0.1"))
	dnsB, queriesB := startTestDNSServer(t, "shared.test.", net.ParseIP("127.0.0.1"))
	nodeSrc := fmt.Sprintf("type: socks5\nname: shared\nserver: shared.test\nport: %d\n", socksNode.port())
	engines := []*MihomoEmbeddedEngine{
		newTestMihomoEngineWithDNS(t, nodeSrc, "", dnsA),
		newTestMihomoEngineWithDNS(t, nodeSrc, "", dnsB),
	}
	for index, engine := range engines {
		conn, err := socks5ClientConnect(engine.ListenAddr(), strings.TrimPrefix(target.URL, "http://"))
		if err != nil {
			t.Fatalf("engine %d connect failed: %v", index, err)
		}
		status, body, err := fetchThroughProxy(conn, target.URL)
		conn.Close()
		if err != nil || status != http.StatusOK || body != "isolated" {
			t.Fatalf("engine %d relay failed: status=%d body=%q err=%v", index, status, body, err)
		}
	}
	for index, queries := range []<-chan string{queriesA, queriesB} {
		select {
		case query := <-queries:
			if !strings.EqualFold(query, "shared.test.") {
				t.Fatalf("engine %d used unexpected DNS query: %s", index, query)
			}
		case <-time.After(time.Second):
			t.Fatalf("engine %d did not query its own resolver", index)
		}
	}
}

func TestMihomoEmbeddedEngineRelaysSOCKS5UDPAndStopsCleanly(t *testing.T) {
	target, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatalf("UDP target listen failed: %v", err)
	}
	defer target.Close()
	go func() {
		buffer := make([]byte, 2048)
		for {
			n, remote, readErr := target.ReadFromUDP(buffer)
			if readErr != nil {
				return
			}
			_, _ = target.WriteToUDP(append([]byte("echo:"), buffer[:n]...), remote)
		}
	}()

	engine := newTestMihomoEngine(t, "type: direct\nname: direct-udp\n", "")
	control, udpClient, err := socks5ClientUDPAssociate(engine.ListenAddr())
	if err != nil {
		t.Fatalf("SOCKS5 UDP associate failed: %v", err)
	}
	defer control.Close()
	defer udpClient.Close()

	targetAddr := msocks5.ParseAddrToSocksAddr(target.LocalAddr())
	packet, err := msocks5.EncodeUDPPacket(targetAddr, []byte("payload"))
	if err != nil {
		t.Fatalf("encode UDP packet failed: %v", err)
	}
	engineUDPAddr, err := net.ResolveUDPAddr("udp", engine.ListenAddr())
	if err != nil {
		t.Fatalf("resolve engine UDP address failed: %v", err)
	}
	if _, err := udpClient.WriteToUDP(packet, engineUDPAddr); err != nil {
		t.Fatalf("send UDP packet failed: %v", err)
	}
	_ = udpClient.SetReadDeadline(time.Now().Add(2 * time.Second))
	buffer := make([]byte, 2048)
	n, _, err := udpClient.ReadFromUDP(buffer)
	if err != nil {
		t.Fatalf("read relayed UDP response failed: %v", err)
	}
	responseAddr, payload, err := msocks5.DecodeUDPPacket(buffer[:n])
	if err != nil {
		t.Fatalf("decode relayed UDP response failed: %v", err)
	}
	if string(payload) != "echo:payload" {
		t.Fatalf("unexpected UDP payload: %q", payload)
	}
	if responseAddr.String() != targetAddr.String() {
		t.Fatalf("unexpected UDP response source: got %s want %s", responseAddr.String(), targetAddr.String())
	}
	if engine.udpAssociationCount() != 1 {
		t.Fatalf("expected one UDP association, got %d", engine.udpAssociationCount())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := engine.Stop(ctx); err != nil {
		t.Fatalf("stop UDP engine failed: %v", err)
	}
	if engine.udpAssociationCount() != 0 {
		t.Fatalf("UDP associations remained after stop: %d", engine.udpAssociationCount())
	}
	probe, err := net.ListenUDP("udp", engineUDPAddr)
	if err != nil {
		t.Fatalf("stopped engine UDP port was not released: %v", err)
	}
	probe.Close()
}

func TestMihomoEmbeddedEngineChainedTraffic(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "chained")
	}))
	defer target.Close()

	front := startTestSocks5Server(t)
	nodeSrc := fmt.Sprintf("type: socks5\nname: test-node\nserver: 127.0.0.1\nport: %d\n", front.port())
	engine := newTestMihomoEngine(t, nodeSrc, "socks5://"+front.addr)

	conn, err := socks5ClientConnect(engine.ListenAddr(), strings.TrimPrefix(target.URL, "http://"))
	if err != nil {
		t.Fatalf("socks5 connect through chained engine failed: %v", err)
	}
	defer conn.Close()

	status, body, err := fetchThroughProxy(conn, target.URL)
	if err != nil {
		t.Fatalf("HTTP through chained engine failed: %v", err)
	}
	if status != http.StatusOK || body != "chained" {
		t.Fatalf("unexpected response: status %d body %q", status, body)
	}
}

func TestMihomoEmbeddedEngineFrontUDPGuard(t *testing.T) {
	reservation, err := reserveAvailablePort()
	if err != nil {
		t.Fatalf("reserve port failed: %v", err)
	}
	spec := &EngineSpec{
		Kind:          EngineKindMihomo,
		NodeKey:       "udp-node",
		Config:        "type: hysteria2\nname: h-node\nserver: 127.0.0.1\nport: 443\npassword: x",
		FrontUpstream: "http://127.0.0.1:8080",
		ListenHost:    "127.0.0.1",
	}
	_, err = newMihomoEmbeddedEngine(spec, spec.Config, spec.FrontUpstream, "", reservation)
	if err == nil {
		t.Fatalf("HTTP front proxy with UDP node must be rejected")
	}
	reservation.Close()
}

func TestMihomoEmbeddedEnginesIndependentLifecycle(t *testing.T) {
	targetA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "A")
	}))
	defer targetA.Close()
	targetB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "B")
	}))
	defer targetB.Close()

	frontA := startTestSocks5Server(t)
	frontB := startTestSocks5Server(t)

	nodeA := fmt.Sprintf("type: socks5\nname: node-a\nserver: 127.0.0.1\nport: %d\n", frontA.port())
	nodeB := fmt.Sprintf("type: socks5\nname: node-b\nserver: 127.0.0.1\nport: %d\n", frontB.port())

	engineA := newTestMihomoEngine(t, nodeA, "socks5://"+frontA.addr)
	engineB := newTestMihomoEngine(t, nodeB, "socks5://"+frontB.addr)
	if engineA.ListenAddr() == engineB.ListenAddr() {
		t.Fatalf("independent engines must use different ports")
	}

	connA, err := socks5ClientConnect(engineA.ListenAddr(), strings.TrimPrefix(targetA.URL, "http://"))
	if err != nil {
		t.Fatalf("connect via A failed: %v", err)
	}
	statusA, bodyA, err := fetchThroughProxy(connA, targetA.URL)
	connA.Close()
	if err != nil || statusA != http.StatusOK || bodyA != "A" {
		t.Fatalf("via A: status %d body %q err %v", statusA, bodyA, err)
	}

	connB, err := socks5ClientConnect(engineB.ListenAddr(), strings.TrimPrefix(targetB.URL, "http://"))
	if err != nil {
		t.Fatalf("connect via B failed: %v", err)
	}
	statusB, bodyB, err := fetchThroughProxy(connB, targetB.URL)
	connB.Close()
	if err != nil || statusB != http.StatusOK || bodyB != "B" {
		t.Fatalf("via B: status %d body %q err %v", statusB, bodyB, err)
	}

	// Stopping one engine must not affect the other.
	ctx, cancel := context.WithTimeout(context.Background(), engineStopTimeout)
	err = engineA.Stop(ctx)
	cancel()
	if err != nil {
		t.Fatalf("stop A failed: %v", err)
	}

	// Engine A's port is released and can be rebound.
	probe, err := net.Listen("tcp", engineA.ListenAddr())
	if err != nil {
		t.Fatalf("port of stopped engine A must be free: %v", err)
	}
	probe.Close()

	connB2, err := socks5ClientConnect(engineB.ListenAddr(), strings.TrimPrefix(targetB.URL, "http://"))
	if err != nil {
		t.Fatalf("connect via B after A stopped failed: %v", err)
	}
	defer connB2.Close()
	statusB2, bodyB2, err := fetchThroughProxy(connB2, targetB.URL)
	if err != nil || statusB2 != http.StatusOK || bodyB2 != "B" {
		t.Fatalf("via B after A stopped: status %d body %q err %v", statusB2, bodyB2, err)
	}
}

func TestMihomoEmbeddedEngineStopIdempotent(t *testing.T) {
	engine := newTestMihomoEngine(t, "type: socks5\nname: test-node\nserver: 127.0.0.1\nport: 1\n", "")
	ctx, cancel := context.WithTimeout(context.Background(), engineStopTimeout)
	defer cancel()
	if err := engine.Stop(ctx); err != nil {
		t.Fatalf("first stop failed: %v", err)
	}
	if err := engine.Stop(ctx); err != nil {
		t.Fatalf("second stop must be idempotent: %v", err)
	}
	if engine.Status() != EngineStopped {
		t.Fatalf("expected EngineStopped, got %v", engine.Status())
	}
}

func TestMihomoEmbeddedEngineStartFailureCanBeStopped(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("occupy port failed: %v", err)
	}
	defer occupied.Close()
	port := occupied.Addr().(*net.TCPAddr).Port
	spec := &EngineSpec{
		Kind:       EngineKindMihomo,
		NodeKey:    "start-failure",
		Config:     "type: socks5\nname: test-node\nserver: 127.0.0.1\nport: 1\n",
		ListenHost: "127.0.0.1",
		ListenPort: port,
	}
	engineValue, err := newMihomoEmbeddedEngine(spec, spec.Config, "", "", nil)
	if err != nil {
		t.Fatalf("construct engine failed: %v", err)
	}
	engine := engineValue.(*MihomoEmbeddedEngine)
	if err := engine.Start(context.Background()); err == nil {
		t.Fatal("expected occupied listener port to fail")
	}
	if engine.Status() != EngineError {
		t.Fatalf("expected EngineError after start failure, got %s", engine.Status())
	}
	if err := engine.Stop(context.Background()); err != nil {
		t.Fatalf("stop after start failure failed: %v", err)
	}
	if engine.Status() != EngineStopped {
		t.Fatalf("expected EngineStopped after cleanup, got %s", engine.Status())
	}
}

func TestMihomoEmbeddedEngineStopClosesActiveTCPRelay(t *testing.T) {
	target, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("target listen failed: %v", err)
	}
	defer target.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, acceptErr := target.Accept()
		if acceptErr == nil {
			accepted <- conn
		}
	}()

	socksNode := startTestSocks5Server(t)
	nodeSrc := fmt.Sprintf("type: socks5\nname: test-node\nserver: 127.0.0.1\nport: %d\n", socksNode.port())
	engine := newTestMihomoEngine(t, nodeSrc, "")
	client, err := socks5ClientConnect(engine.ListenAddr(), target.Addr().String())
	if err != nil {
		t.Fatalf("connect active relay failed: %v", err)
	}
	defer client.Close()
	select {
	case targetConn := <-accepted:
		defer targetConn.Close()
	case <-time.After(time.Second):
		t.Fatal("target did not receive relayed connection")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := engine.Stop(ctx); err != nil {
		t.Fatalf("stop active relay failed: %v", err)
	}
	_ = client.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := client.Read(make([]byte, 1)); err == nil {
		t.Fatal("client relay remained open after engine stop")
	}
}

func TestMihomoEmbeddedEngineStopTimeoutBoundsProxyClose(t *testing.T) {
	engine := newTestMihomoEngine(t, "type: direct\nname: direct\n", "")
	blocking := &blockingCloseProxy{
		Proxy:   engine.proxy,
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	engine.mu.Lock()
	engine.proxy = blocking
	engine.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	startedAt := time.Now()
	err := engine.Stop(ctx)
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected bounded stop timeout, got %v", err)
	}
	if elapsed := time.Since(startedAt); elapsed > 500*time.Millisecond {
		t.Fatalf("proxy Close escaped stop timeout: %s", elapsed)
	}
	select {
	case <-blocking.started:
	case <-time.After(time.Second):
		t.Fatal("blocking proxy Close was not invoked")
	}
	if err := engine.Start(context.Background()); err == nil {
		t.Fatal("engine must not restart while asynchronous cleanup is active")
	}
	close(blocking.release)
	if err := engine.Stop(context.Background()); err != nil {
		t.Fatalf("wait for asynchronous cleanup failed: %v", err)
	}
	if engine.Status() != EngineStopped {
		t.Fatalf("expected stopped status after cleanup, got %s", engine.Status())
	}
}

func TestMihomoEmbeddedEngineConcurrentStopHonorsEachContext(t *testing.T) {
	engine := newTestMihomoEngine(t, "type: direct\nname: direct\n", "")
	blocking := &blockingCloseProxy{Proxy: engine.proxy, started: make(chan struct{}), release: make(chan struct{})}
	engine.mu.Lock()
	engine.proxy = blocking
	engine.mu.Unlock()
	firstDone := make(chan error, 1)
	go func() { firstDone <- engine.Stop(context.Background()) }()
	select {
	case <-blocking.started:
	case <-time.After(time.Second):
		t.Fatal("first Stop did not start cleanup")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := engine.Stop(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("concurrent Stop did not honor its context: %v", err)
	}
	close(blocking.release)
	if err := <-firstDone; err != nil {
		t.Fatalf("first Stop failed after release: %v", err)
	}
}

func TestMihomoEmbeddedEngineCloseUnblocksIgnoredDialContext(t *testing.T) {
	engine := newTestMihomoEngine(t, "type: direct\nname: direct\n", "")
	blocking := &closeUnblocksDialProxy{
		Proxy:       engine.proxy,
		dialStarted: make(chan struct{}),
		closed:      make(chan struct{}),
	}
	engine.mu.Lock()
	engine.proxy = blocking
	engine.mu.Unlock()
	connectDone := make(chan error, 1)
	go func() {
		conn, err := socks5ClientConnect(engine.ListenAddr(), "127.0.0.1:80")
		if conn != nil {
			conn.Close()
		}
		connectDone <- err
	}()
	select {
	case <-blocking.dialStarted:
	case <-time.After(time.Second):
		t.Fatal("proxy dial did not start")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := engine.Stop(ctx); err != nil {
		t.Fatalf("proxy Close did not unblock ignored DialContext: %v", err)
	}
	select {
	case <-connectDone:
	case <-time.After(time.Second):
		t.Fatal("SOCKS request remained blocked after proxy Close")
	}
}

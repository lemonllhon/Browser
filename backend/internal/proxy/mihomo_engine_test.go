package proxy

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// testSocks5Server is a minimal SOCKS5 relay server used as the node/front
// target for the embedded engine tests. It accepts no-auth, supports CONNECT
// over IPv4/IPv6/domain and relays bytes.
type testSocks5Server struct {
	listener net.Listener
	addr     string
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
	engine, err := newMihomoEmbeddedEngine(spec, nodeSrc, frontUpstream, "", reservation)
	if err != nil {
		t.Fatalf("newMihomoEmbeddedEngine failed: %v", err)
	}
	t.Cleanup(func() { _ = engine.Stop(context.Background()) })
	if err := engine.Start(context.Background()); err != nil {
		t.Fatalf("engine start failed: %v", err)
	}
	return engine.(*MihomoEmbeddedEngine)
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
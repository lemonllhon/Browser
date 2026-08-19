package proxy

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func xraySocksOutbound(t *testing.T, addr string, tag string) map[string]interface{} {
	t.Helper()
	outbound, err := buildXrayStandardOutbound("socks5://"+addr, tag)
	if err != nil {
		t.Fatalf("buildXrayStandardOutbound failed: %v", err)
	}
	return outbound
}

func newTestXrayEngine(t *testing.T, outbound map[string]interface{}, frontOutbound map[string]interface{}) *XrayEmbeddedEngine {
	t.Helper()
	reservation, err := reserveAvailablePort()
	if err != nil {
		t.Fatalf("reserve port failed: %v", err)
	}
	spec := &EngineSpec{
		Kind:       EngineKindXray,
		NodeKey:    "test-node",
		Config:     "vmess-test",
		ListenHost: "127.0.0.1",
		ListenPort: reservation.Port,
	}
	engine, err := newXrayEmbeddedEngine(spec, outbound, frontOutbound, reservation)
	if err != nil {
		t.Fatalf("newXrayEmbeddedEngine failed: %v", err)
	}
	t.Cleanup(func() { _ = engine.Stop(context.Background()) })
	if err := engine.Start(context.Background()); err != nil {
		t.Fatalf("engine start failed: %v", err)
	}
	return engine.(*XrayEmbeddedEngine)
}

func TestXrayEmbeddedEngineRelaysTraffic(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "xray-ok")
	}))
	defer target.Close()

	socksNode := startTestSocks5Server(t)
	engine := newTestXrayEngine(t, xraySocksOutbound(t, socksNode.addr, "proxy-out"), nil)

	conn, err := socks5ClientConnect(engine.ListenAddr(), strings.TrimPrefix(target.URL, "http://"))
	if err != nil {
		t.Fatalf("socks5 connect through engine failed: %v", err)
	}
	defer conn.Close()
	status, body, err := fetchThroughProxy(conn, target.URL)
	if err != nil {
		t.Fatalf("HTTP through engine failed: %v", err)
	}
	if status != http.StatusOK || body != "xray-ok" {
		t.Fatalf("unexpected response: status %d body %q", status, body)
	}
}

func TestXrayEmbeddedEngineChainedTraffic(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "xray-chained")
	}))
	defer target.Close()

	front := startTestSocks5Server(t)
	outbound := xraySocksOutbound(t, front.addr, "proxy-out")
	outbound["proxySettings"] = map[string]interface{}{
		"tag":            "chain-front",
		"transportLayer": true,
	}
	engine := newTestXrayEngine(t, outbound, xraySocksOutbound(t, front.addr, "chain-front"))

	conn, err := socks5ClientConnect(engine.ListenAddr(), strings.TrimPrefix(target.URL, "http://"))
	if err != nil {
		t.Fatalf("socks5 connect through chained engine failed: %v", err)
	}
	defer conn.Close()
	status, body, err := fetchThroughProxy(conn, target.URL)
	if err != nil {
		t.Fatalf("HTTP through chained engine failed: %v", err)
	}
	if status != http.StatusOK || body != "xray-chained" {
		t.Fatalf("unexpected response: status %d body %q", status, body)
	}
}

func TestXrayEmbeddedEnginesIndependentLifecycle(t *testing.T) {
	targetA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "XA")
	}))
	defer targetA.Close()
	targetB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "XB")
	}))
	defer targetB.Close()

	frontA := startTestSocks5Server(t)
	frontB := startTestSocks5Server(t)

	engineA := newTestXrayEngine(t, xraySocksOutbound(t, frontA.addr, "proxy-out"), nil)
	engineB := newTestXrayEngine(t, xraySocksOutbound(t, frontB.addr, "proxy-out"), nil)
	if engineA.ListenAddr() == engineB.ListenAddr() {
		t.Fatalf("independent engines must use different ports")
	}

	connA, err := socks5ClientConnect(engineA.ListenAddr(), strings.TrimPrefix(targetA.URL, "http://"))
	if err != nil {
		t.Fatalf("connect via A failed: %v", err)
	}
	statusA, bodyA, err := fetchThroughProxy(connA, targetA.URL)
	connA.Close()
	if err != nil || statusA != http.StatusOK || bodyA != "XA" {
		t.Fatalf("via A: status %d body %q err %v", statusA, bodyA, err)
	}

	connB, err := socks5ClientConnect(engineB.ListenAddr(), strings.TrimPrefix(targetB.URL, "http://"))
	if err != nil {
		t.Fatalf("connect via B failed: %v", err)
	}
	statusB, bodyB, err := fetchThroughProxy(connB, targetB.URL)
	connB.Close()
	if err != nil || statusB != http.StatusOK || bodyB != "XB" {
		t.Fatalf("via B: status %d body %q err %v", statusB, bodyB, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), engineStopTimeout)
	err = engineA.Stop(ctx)
	cancel()
	if err != nil {
		t.Fatalf("stop A failed: %v", err)
	}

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
	if err != nil || statusB2 != http.StatusOK || bodyB2 != "XB" {
		t.Fatalf("via B after A stopped: status %d body %q err %v", statusB2, bodyB2, err)
	}
}

func TestXrayEmbeddedEngineStopIdempotent(t *testing.T) {
	engine := newTestXrayEngine(t, xraySocksOutbound(t, "127.0.0.1:1", "proxy-out"), nil)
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

func TestXrayEmbeddedEngineRejectsInvalidProtocol(t *testing.T) {
	reservation, err := reserveAvailablePort()
	if err != nil {
		t.Fatalf("reserve port failed: %v", err)
	}
	defer reservation.Close()
	spec := &EngineSpec{
		Kind:       EngineKindXray,
		NodeKey:    "bad-node",
		Config:     "bogus",
		ListenHost: "127.0.0.1",
		ListenPort: reservation.Port,
	}
	outbound := map[string]interface{}{
		"protocol": "definitely-not-a-protocol",
		"tag":      "proxy-out",
	}
	_, err = newXrayEmbeddedEngine(spec, outbound, nil, reservation)
	if err == nil {
		t.Fatalf("invalid outbound protocol must fail config construction")
	}
}

func TestXrayEmbeddedEngineAcceptsDNSServers(t *testing.T) {
	reservation, err := reserveAvailablePort()
	if err != nil {
		t.Fatalf("reserve port failed: %v", err)
	}
	defer reservation.Close()
	spec := &EngineSpec{
		Kind:       EngineKindXray,
		NodeKey:    "dns-node",
		Config:     "vmess-test",
		DNSServers: "8.8.8.8,1.1.1.1",
		ListenHost: "127.0.0.1",
		ListenPort: reservation.Port,
	}
	socksNode := startTestSocks5Server(t)
	engine, err := newXrayEmbeddedEngine(spec, xraySocksOutbound(t, socksNode.addr, "proxy-out"), nil, reservation)
	if err != nil {
		t.Fatalf("newXrayEmbeddedEngine with dns failed: %v", err)
	}
	t.Cleanup(func() { _ = engine.Stop(context.Background()) })
	if err := engine.Start(context.Background()); err != nil {
		t.Fatalf("engine start with dns failed: %v", err)
	}
}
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

func newTestSingBoxEngine(t *testing.T, outbound map[string]interface{}, frontOutbound map[string]interface{}) *SingBoxEmbeddedEngine {
	t.Helper()
	reservation, err := reserveAvailablePort()
	if err != nil {
		t.Fatalf("reserve port failed: %v", err)
	}
	spec := &EngineSpec{
		Kind:       EngineKindSingBox,
		NodeKey:    "test-node",
		Config:     "socks5-test",
		ListenHost: "127.0.0.1",
		ListenPort: reservation.Port,
	}
	engine, err := newSingBoxEmbeddedEngine(spec, outbound, frontOutbound, reservation)
	if err != nil {
		t.Fatalf("newSingBoxEmbeddedEngine failed: %v", err)
	}
	t.Cleanup(func() { _ = engine.Stop(context.Background()) })
	if err := engine.Start(context.Background()); err != nil {
		t.Fatalf("engine start failed: %v", err)
	}
	return engine.(*SingBoxEmbeddedEngine)
}

func socksOutbound(t *testing.T, addr string, tag string) map[string]interface{} {
	t.Helper()
	outbound, err := buildSingBoxStandardOutbound("socks5://"+addr, tag)
	if err != nil {
		t.Fatalf("buildSingBoxStandardOutbound failed: %v", err)
	}
	return outbound
}

func TestSingBoxEmbeddedEngineRelaysTraffic(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "singbox-ok")
	}))
	defer target.Close()

	socksNode := startTestSocks5Server(t)
	engine := newTestSingBoxEngine(t, socksOutbound(t, socksNode.addr, "proxy-out"), nil)

	conn, err := socks5ClientConnect(engine.ListenAddr(), strings.TrimPrefix(target.URL, "http://"))
	if err != nil {
		t.Fatalf("socks5 connect through engine failed: %v", err)
	}
	defer conn.Close()

	status, body, err := fetchThroughProxy(conn, target.URL)
	if err != nil {
		t.Fatalf("HTTP through engine failed: %v", err)
	}
	if status != http.StatusOK || body != "singbox-ok" {
		t.Fatalf("unexpected response: status %d body %q", status, body)
	}
}

func TestSingBoxEmbeddedEngineChainedTraffic(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "singbox-chained")
	}))
	defer target.Close()

	front := startTestSocks5Server(t)
	outbound := socksOutbound(t, front.addr, "proxy-out")
	frontOutbound := socksOutbound(t, front.addr, "chain-front")
	outbound["detour"] = "chain-front"
	engine := newTestSingBoxEngine(t, outbound, frontOutbound)

	conn, err := socks5ClientConnect(engine.ListenAddr(), strings.TrimPrefix(target.URL, "http://"))
	if err != nil {
		t.Fatalf("socks5 connect through chained engine failed: %v", err)
	}
	defer conn.Close()

	status, body, err := fetchThroughProxy(conn, target.URL)
	if err != nil {
		t.Fatalf("HTTP through chained engine failed: %v", err)
	}
	if status != http.StatusOK || body != "singbox-chained" {
		t.Fatalf("unexpected response: status %d body %q", status, body)
	}
}

func TestSingBoxEmbeddedEnginesIndependentLifecycle(t *testing.T) {
	targetA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "SA")
	}))
	defer targetA.Close()
	targetB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "SB")
	}))
	defer targetB.Close()

	frontA := startTestSocks5Server(t)
	frontB := startTestSocks5Server(t)

	engineA := newTestSingBoxEngine(t, socksOutbound(t, frontA.addr, "proxy-out"), nil)
	engineB := newTestSingBoxEngine(t, socksOutbound(t, frontB.addr, "proxy-out"), nil)
	if engineA.ListenAddr() == engineB.ListenAddr() {
		t.Fatalf("independent engines must use different ports")
	}

	connA, err := socks5ClientConnect(engineA.ListenAddr(), strings.TrimPrefix(targetA.URL, "http://"))
	if err != nil {
		t.Fatalf("connect via A failed: %v", err)
	}
	statusA, bodyA, err := fetchThroughProxy(connA, targetA.URL)
	connA.Close()
	if err != nil || statusA != http.StatusOK || bodyA != "SA" {
		t.Fatalf("via A: status %d body %q err %v", statusA, bodyA, err)
	}

	connB, err := socks5ClientConnect(engineB.ListenAddr(), strings.TrimPrefix(targetB.URL, "http://"))
	if err != nil {
		t.Fatalf("connect via B failed: %v", err)
	}
	statusB, bodyB, err := fetchThroughProxy(connB, targetB.URL)
	connB.Close()
	if err != nil || statusB != http.StatusOK || bodyB != "SB" {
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
	if err != nil || statusB2 != http.StatusOK || bodyB2 != "SB" {
		t.Fatalf("via B after A stopped: status %d body %q err %v", statusB2, bodyB2, err)
	}
}

func TestSingBoxEmbeddedEngineStopIdempotent(t *testing.T) {
	engine := newTestSingBoxEngine(t, socksOutbound(t, "127.0.0.1:1", "proxy-out"), nil)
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

func TestSingBoxEmbeddedEngineRejectsUnknownOutboundType(t *testing.T) {
	reservation, err := reserveAvailablePort()
	if err != nil {
		t.Fatalf("reserve port failed: %v", err)
	}
	defer reservation.Close()
	spec := &EngineSpec{
		Kind:       EngineKindSingBox,
		NodeKey:    "bad-node",
		Config:     "bogus",
		ListenHost: "127.0.0.1",
		ListenPort: reservation.Port,
	}
	outbound := map[string]interface{}{
		"type": "definitely-not-a-protocol",
		"tag":  "proxy-out",
	}
	_, err = newSingBoxEmbeddedEngine(spec, outbound, nil, reservation)
	if err == nil {
		t.Fatalf("unknown outbound type must fail config validation")
	}
}
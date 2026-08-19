package proxy

import (
	"testing"
	"time"
)

func TestEnginePoolRegisterStoresNewInstance(t *testing.T) {
	pool := newEnginePool(EngineKindSingBox, enginePoolConfig{
		IdleTTL:         45 * time.Second,
		CleanupInterval: 15 * time.Second,
	}, "SingBox")
	inst := &EngineInstance{
		ID:         nextEngineInstanceID(),
		NodeKey:    "node-a",
		Kind:       EngineKindSingBox,
		Engine:     &fakeEngine{addr: "127.0.0.1:21001", status: EngineRunning, exitCh: make(chan struct{})},
		ListenAddr: "127.0.0.1:21001",
		Status:     EngineRunning,
	}

	socksURL, reused := pool.register("node-a", inst, false)
	if reused {
		t.Fatalf("expected new instance registration, got reused with %q", socksURL)
	}
	if socksURL != "" {
		t.Fatalf("expected empty socksURL for new instance registration, got %q", socksURL)
	}
	if pool.instances["node-a"] != inst {
		t.Fatalf("instance was not stored in pool")
	}
}

func TestEnginePoolRegisterIgnoresSamePointer(t *testing.T) {
	pool := newEnginePool(EngineKindSingBox, enginePoolConfig{
		IdleTTL:         45 * time.Second,
		CleanupInterval: 15 * time.Second,
	}, "SingBox")
	inst := &EngineInstance{
		ID:         nextEngineInstanceID(),
		NodeKey:    "node-a",
		Kind:       EngineKindSingBox,
		Engine:     &fakeEngine{addr: "127.0.0.1:21001", status: EngineRunning, exitCh: make(chan struct{})},
		ListenAddr: "127.0.0.1:21001",
		Status:     EngineRunning,
	}
	pool.instances["node-a"] = inst

	socksURL, reused := pool.register("node-a", inst, false)
	if reused {
		t.Fatalf("same engine pointer must not be treated as duplicate, got reused with %q", socksURL)
	}
	if socksURL != "" {
		t.Fatalf("expected empty socksURL when registering same pointer, got %q", socksURL)
	}
	if pool.instances["node-a"] != inst {
		t.Fatalf("instance mapping changed unexpectedly")
	}
	if inst.Stopping {
		t.Fatalf("same engine pointer should not be marked as stopping")
	}
}
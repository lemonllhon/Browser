package proxy

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeEngine is a controllable ProxyEngine that binds the reserved port so the
// pool's liveness probes succeed. It mirrors ProcessEngine's reservation
// lifecycle: Start closes the reservation and binds the port; Stop closes the
// listener and the exit channel.
type fakeEngine struct {
	mu          sync.Mutex
	spec        EngineSpec
	reservation *portReservation
	addr        string
	listener    net.Listener
	status      EngineStatus
	lastErr     error
	startErr    error
	stopErr     error
	exitCh      chan struct{}
	exitOnce    sync.Once
	startCalls  int
	stopCalls   int
}

func newFakeEngine(spec *EngineSpec, reservation *portReservation) (*fakeEngine, error) {
	return &fakeEngine{
		spec:        *spec,
		reservation: reservation,
		addr:        fmt.Sprintf("%s:%d", spec.ListenHost, spec.ListenPort),
		status:      EngineNew,
		exitCh:      make(chan struct{}),
	}, nil
}

func (f *fakeEngine) Start(ctx context.Context) error {
	f.mu.Lock()
	f.startCalls++
	if f.startErr != nil {
		err := f.startErr
		f.mu.Unlock()
		return err
	}
	f.status = EngineStarting
	f.mu.Unlock()

	if f.reservation != nil {
		if err := f.reservation.Close(); err != nil {
			f.setError(err)
			return err
		}
		f.reservation = nil
	}
	listener, err := net.Listen("tcp", f.addr)
	if err != nil {
		f.setError(err)
		return err
	}
	f.listener = listener
	f.mu.Lock()
	f.status = EngineRunning
	f.mu.Unlock()
	return nil
}

func (f *fakeEngine) Stop(ctx context.Context) error {
	f.mu.Lock()
	f.stopCalls++
	err := f.stopErr
	f.mu.Unlock()
	if err != nil {
		f.setError(err)
		return err
	}
	if f.listener != nil {
		_ = f.listener.Close()
		f.listener = nil
	}
	f.mu.Lock()
	f.status = EngineStopped
	f.mu.Unlock()
	f.exitOnce.Do(func() { close(f.exitCh) })
	return nil
}

func (f *fakeEngine) ListenAddr() string { return f.addr }

func (f *fakeEngine) Status() EngineStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}

func (f *fakeEngine) LastError() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastErr
}

func (f *fakeEngine) ExitChannel() <-chan struct{} {
	return f.exitCh
}

func (f *fakeEngine) setError(err error) {
	f.mu.Lock()
	f.status = EngineError
	f.lastErr = err
	f.mu.Unlock()
}

func (f *fakeEngine) triggerUnexpectedExit() {
	f.exitOnce.Do(func() {
		f.mu.Lock()
		f.status = EngineError
		f.mu.Unlock()
		close(f.exitCh)
	})
}

func (f *fakeEngine) calls() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.startCalls, f.stopCalls
}

func newTestPool(kind string) *EnginePool {
	return newEnginePool(kind, enginePoolConfig{
		IdleTTL:         45 * time.Second,
		CleanupInterval: 15 * time.Second,
	}, kind)
}

func testSpec(key string) *EngineSpec {
	return &EngineSpec{
		Kind:       EngineKindXray,
		NodeKey:    key,
		Config:     "vmess://" + key,
		ListenHost: "127.0.0.1",
	}
}

func TestEnginePoolAcquireStartsInstance(t *testing.T) {
	pool := newTestPool(EngineKindXray)
	factory := func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		return newFakeEngine(spec, reservation)
	}

	socksURL, err := pool.acquire(testSpec("node-a"), true, factory)
	if err != nil {
		t.Fatalf("acquire failed: %v", err)
	}
	if !strings.HasPrefix(socksURL, "socks5://127.0.0.1:") {
		t.Fatalf("unexpected socks URL: %q", socksURL)
	}
	instances := pool.snapshot()
	if len(instances) != 1 {
		t.Fatalf("expected 1 instance, got %d", len(instances))
	}
	if instances[0].RefCount != 1 {
		t.Fatalf("expected RefCount 1, got %d", instances[0].RefCount)
	}
	if instances[0].Engine.Status() != EngineRunning {
		t.Fatalf("engine not running")
	}
	pool.StopAll()
}

func TestEnginePoolAcquireReusesHealthyInstance(t *testing.T) {
	pool := newTestPool(EngineKindXray)
	factory := func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		return newFakeEngine(spec, reservation)
	}

	first, err := pool.acquire(testSpec("node-a"), true, factory)
	if err != nil {
		t.Fatalf("first acquire failed: %v", err)
	}
	second, err := pool.acquire(testSpec("node-a"), true, factory)
	if err != nil {
		t.Fatalf("second acquire failed: %v", err)
	}
	if first != second {
		t.Fatalf("expected same socks URL on reuse, got %q vs %q", first, second)
	}
	if len(pool.snapshot()) != 1 {
		t.Fatalf("expected 1 instance after reuse")
	}
	instances := pool.snapshot()
	if instances[0].RefCount != 2 {
		t.Fatalf("expected RefCount 2, got %d", instances[0].RefCount)
	}
	pool.StopAll()
}

func TestEnginePoolAcquireDifferentKeysIndependent(t *testing.T) {
	pool := newTestPool(EngineKindMihomo)
	factory := func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		return newFakeEngine(spec, reservation)
	}

	first, err := pool.acquire(testSpec("node-a"), true, factory)
	if err != nil {
		t.Fatalf("acquire node-a failed: %v", err)
	}
	second, err := pool.acquire(testSpec("node-b"), true, factory)
	if err != nil {
		t.Fatalf("acquire node-b failed: %v", err)
	}
	if first == second {
		t.Fatalf("different keys must get different instances")
	}
	if len(pool.snapshot()) != 2 {
		t.Fatalf("expected 2 instances")
	}
	pool.StopAll()
}

func TestEnginePoolConcurrentAcquireSingleInstance(t *testing.T) {
	pool := newTestPool(EngineKindSingBox)
	factory := func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		return newFakeEngine(spec, reservation)
	}

	const workers = 10
	urls := make([]string, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			urls[i], errs[i] = pool.acquire(testSpec("node-a"), true, factory)
		}(i)
	}
	wg.Wait()

	seen := ""
	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("worker %d failed: %v", i, errs[i])
		}
		if seen == "" {
			seen = urls[i]
		} else if urls[i] != seen {
			t.Fatalf("workers got different URLs: %q vs %q", seen, urls[i])
		}
	}
	instances := pool.snapshot()
	if len(instances) != 1 {
		t.Fatalf("expected exactly 1 instance under concurrency, got %d", len(instances))
	}
	if instances[0].RefCount != workers {
		t.Fatalf("expected RefCount %d, got %d", workers, instances[0].RefCount)
	}
	pool.StopAll()
}

func TestEnginePoolReleaseProbeImmediateStop(t *testing.T) {
	pool := newTestPool(EngineKindXray)
	factory := func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		return newFakeEngine(spec, reservation)
	}

	_, err := pool.acquire(testSpec("node-a"), true, factory)
	if err != nil {
		t.Fatalf("acquire failed: %v", err)
	}
	engine := pool.snapshot()[0].Engine
	pool.release("node-a", true)
	if len(pool.snapshot()) != 0 {
		t.Fatalf("probe instance should be removed immediately")
	}
	if engine.Status() != EngineStopped {
		t.Fatalf("probe engine should be stopped immediately, status %v", engine.Status())
	}
}

func TestEnginePoolReleaseKeepsPinnedInstance(t *testing.T) {
	pool := newTestPool(EngineKindXray)
	factory := func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		return newFakeEngine(spec, reservation)
	}

	_, err := pool.acquire(testSpec("node-a"), true, factory)
	if err != nil {
		t.Fatalf("acquire failed: %v", err)
	}
	_, err = pool.acquire(testSpec("node-a"), true, factory)
	if err != nil {
		t.Fatalf("second acquire failed: %v", err)
	}
	engine := pool.snapshot()[0].Engine

	pool.release("node-a", true)
	if len(pool.snapshot()) != 1 {
		t.Fatalf("pinned instance must survive one probe release")
	}
	if engine.Status() != EngineRunning {
		t.Fatalf("pinned engine must stay running")
	}
	pool.release("node-a", true)
	if len(pool.snapshot()) != 0 {
		t.Fatalf("instance should stop after last reference released")
	}
	pool.StopAll()
}

func TestEnginePoolRecycleIdle(t *testing.T) {
	pool := newEnginePool(EngineKindSingBox, enginePoolConfig{
		IdleTTL:         20 * time.Millisecond,
		CleanupInterval: 10 * time.Millisecond,
	}, "SingBox")
	pool.StartCleanupLoop()
	factory := func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		return newFakeEngine(spec, reservation)
	}

	_, err := pool.acquire(testSpec("node-a"), false, factory)
	if err != nil {
		t.Fatalf("acquire failed: %v", err)
	}
	engine := pool.snapshot()[0].Engine

	time.Sleep(80 * time.Millisecond)
	if len(pool.snapshot()) != 0 {
		t.Fatalf("idle instance should be recycled after TTL")
	}
	if engine.Status() != EngineStopped {
		t.Fatalf("idle engine should be stopped, status %v", engine.Status())
	}
	pool.StopAll()
}

func TestEnginePoolStopAllStopsInstances(t *testing.T) {
	pool := newTestPool(EngineKindXray)
	factory := func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		return newFakeEngine(spec, reservation)
	}

	var engines []ProxyEngine
	for _, key := range []string{"node-a", "node-b", "node-c"} {
		if _, err := pool.acquire(testSpec(key), true, factory); err != nil {
			t.Fatalf("acquire %s failed: %v", key, err)
		}
		engines = append(engines, pool.snapshot()[len(pool.snapshot())-1].Engine)
	}

	pool.StopAll()
	if len(pool.snapshot()) != 0 {
		t.Fatalf("instances should be removed after StopAll")
	}
	for i, engine := range engines {
		if engine.Status() != EngineStopped {
			t.Fatalf("engine %d should be stopped, status %v", i, engine.Status())
		}
	}
}

func TestEnginePoolAcquireRejectedAfterBeginShutdown(t *testing.T) {
	pool := newTestPool(EngineKindXray)
	pool.BeginShutdown()
	_, err := pool.acquire(testSpec("node-a"), true, func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		return newFakeEngine(spec, reservation)
	})
	if err == nil {
		t.Fatalf("acquire must fail after BeginShutdown")
	}
}

func TestEnginePoolUnexpectedExitNotifiesOnDied(t *testing.T) {
	pool := newTestPool(EngineKindXray)
	pool.SetOnDied(func(key string, err error) {})
	factory := func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		return newFakeEngine(spec, reservation)
	}

	_, err := pool.acquire(testSpec("node-a"), true, factory)
	if err != nil {
		t.Fatalf("acquire failed: %v", err)
	}
	engine := pool.snapshot()[0].Engine.(*fakeEngine)

	died := make(chan string, 1)
	pool.SetOnDied(func(key string, err error) {
		died <- key
	})

	engine.triggerUnexpectedExit()
	select {
	case key := <-died:
		if key != "node-a" {
			t.Fatalf("expected onDied for node-a, got %q", key)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("onDied was not notified after unexpected exit")
	}
	if len(pool.snapshot()) != 0 {
		t.Fatalf("dead instance should be removed from pool")
	}
	pool.StopAll()
}

func TestEnginePoolUnexpectedExitWhileStoppingNoCallback(t *testing.T) {
	pool := newTestPool(EngineKindXray)
	factory := func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		return newFakeEngine(spec, reservation)
	}

	_, err := pool.acquire(testSpec("node-a"), true, factory)
	if err != nil {
		t.Fatalf("acquire failed: %v", err)
	}
	died := make(chan string, 1)
	pool.SetOnDied(func(key string, err error) {
		died <- key
	})

	pool.release("node-a", true)
	select {
	case key := <-died:
		t.Fatalf("deliberate stop must not notify onDied, got %q", key)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestEnginePoolStartErrorRetries(t *testing.T) {
	pool := newTestPool(EngineKindXray)
	attempts := 0
	factory := func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		attempts++
		engine, err := newFakeEngine(spec, reservation)
		if err != nil {
			return nil, err
		}
		engine.startErr = fmt.Errorf("bind failed")
		return engine, nil
	}

	_, err := pool.acquire(testSpec("node-a"), true, factory)
	if err == nil {
		t.Fatalf("acquire must fail after repeated start errors")
	}
	if attempts != engineLaunchMaxRetries {
		t.Fatalf("expected %d launch attempts, got %d", engineLaunchMaxRetries, attempts)
	}
	if len(pool.snapshot()) != 0 {
		t.Fatalf("no instance should remain after failed launches")
	}
}

func TestEnginePoolFactoryConfigErrorNoRetry(t *testing.T) {
	pool := newTestPool(EngineKindXray)
	calls := 0
	factory := func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		calls++
		reservation.Close()
		return nil, fmt.Errorf("config parse error")
	}

	_, err := pool.acquire(testSpec("node-a"), true, factory)
	if err == nil {
		t.Fatalf("acquire must fail on config error")
	}
	if calls != 1 {
		t.Fatalf("config errors must not retry, got %d calls", calls)
	}
}

func TestEnginePoolReuseSkipsStaleInstance(t *testing.T) {
	pool := newTestPool(EngineKindXray)
	factory := func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		return newFakeEngine(spec, reservation)
	}

	first, err := pool.acquire(testSpec("node-a"), true, factory)
	if err != nil {
		t.Fatalf("acquire failed: %v", err)
	}

	// Simulate the listener dying while the engine is still in the pool.
	inst := pool.snapshot()[0]
	inst.Engine.(*fakeEngine).listener.Close()
	inst.Engine.(*fakeEngine).mu.Lock()
	inst.Engine.(*fakeEngine).listener = nil
	inst.Engine.(*fakeEngine).mu.Unlock()

	second, err := pool.acquire(testSpec("node-a"), true, factory)
	if err != nil {
		t.Fatalf("acquire after stale must start a fresh instance: %v", err)
	}
	if second == first {
		t.Fatalf("stale instance must not be reused")
	}
	if len(pool.snapshot()) != 1 {
		t.Fatalf("expected exactly 1 instance after replacement")
	}
	pool.StopAll()
}

// TestEnginePoolRegisterStopsDuplicateOnRace covers the defensive path in
// register: while the launch lock was held, a competing healthy instance for
// the same key appeared (e.g. a future multi-manager or manual insertion). The
// freshly started duplicate must be stopped and the existing URL returned.
func TestEnginePoolRegisterStopsDuplicateOnRace(t *testing.T) {
	pool := newTestPool(EngineKindXray)
	injected := false
	var duplicate *fakeEngine

	factory := func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error) {
		if !injected {
			injected = true
			res, err := reserveAvailablePort()
			if err != nil {
				t.Fatalf("reserve failed: %v", err)
			}
			competing, err := newFakeEngine(&EngineSpec{
				Kind:       EngineKindXray,
				NodeKey:    spec.NodeKey,
				ListenHost: "127.0.0.1",
				ListenPort: res.Port,
			}, res)
			if err != nil {
				t.Fatalf("competing engine failed: %v", err)
			}
			if err := competing.Start(context.Background()); err != nil {
				t.Fatalf("competing start failed: %v", err)
			}
			pool.mu.Lock()
			pool.instances[spec.NodeKey] = &EngineInstance{
				ID:         nextEngineInstanceID(),
				NodeKey:    spec.NodeKey,
				Kind:       EngineKindXray,
				Engine:     competing,
				ListenAddr: competing.ListenAddr(),
				Status:     EngineRunning,
			}
			pool.mu.Unlock()
		}

		engine, err := newFakeEngine(spec, reservation)
		if err != nil {
			return nil, err
		}
		duplicate = engine
		return engine, nil
	}

	socksURL, err := pool.acquire(testSpec("node-a"), true, factory)
	if err != nil {
		t.Fatalf("acquire failed: %v", err)
	}

	instances := pool.snapshot()
	if len(instances) != 1 {
		t.Fatalf("expected exactly 1 instance after duplicate race, got %d", len(instances))
	}
	if instances[0].Engine == duplicate {
		t.Fatalf("duplicate engine must not survive registration")
	}
	if socksURL != "socks5://"+instances[0].ListenAddr {
		t.Fatalf("expected URL of the winning instance, got %q", socksURL)
	}
	if duplicate.Status() != EngineStopped {
		t.Fatalf("duplicate engine should be stopped, status %v", duplicate.Status())
	}
	pool.StopAll()
}

func TestEnginePoolAcquireContextCancelsWhileWaitingForSameNode(t *testing.T) {
	pool := newEnginePool("test", enginePoolConfig{}, "test")
	lock := pool.launchLockFor("busy")
	lock.Lock()
	defer lock.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := pool.acquireContext(ctx, &EngineSpec{NodeKey: "busy"}, true, func(*EngineSpec, *portReservation) (ProxyEngine, error) {
		t.Fatal("factory called after deadline")
		return nil, nil
	})
	if err != context.DeadlineExceeded {
		t.Fatalf("waiting for launch lock ignored deadline: %v", err)
	}
}

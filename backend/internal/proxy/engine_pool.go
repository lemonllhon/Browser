package proxy

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"trace-browser/backend/internal/logger"
)

// engineStopTimeout bounds every Engine.Stop call made by the pool. Process
// engines additionally honor their own taskkill timeout; this context only
// caps the wait for the process tree to vanish.
const engineStopTimeout = 8 * time.Second

// enginePortReuseProbeTimeout mirrors the legacy per-reuse port liveness check.
const enginePortReuseProbeTimeout = 800 * time.Millisecond

// engineReadyTimeout is the default listener readiness bound for engines that
// do not specify their own.
const engineReadyTimeout = 10 * time.Second

// engineLaunchMaxRetries matches the legacy per-manager retry budget.
const engineLaunchMaxRetries = 3

// engineRetryBackoff is the sleep between failed launch attempts, giving the
// OS time to reclaim the previous port.
const engineRetryBackoff = 200 * time.Millisecond

// EnginePool is the shared instance pool behind XrayManager,
// ClashBridgeManager and SingBoxManager. It owns keyed reuse, per-key launch
// locks, reference counting, idle TTL recycling, the shutdown admission gate
// and concurrent StopAll. Stopping an engine is never executed while holding
// the pool mutex.
type EnginePool struct {
	mu          sync.Mutex
	instances   map[string]*EngineInstance
	launchLocks map[string]*sync.Mutex
	stopCh      chan struct{}
	stopOnce    sync.Once
	stopping    bool

	kind            string
	idleTTL         time.Duration
	cleanupInterval time.Duration
	logName         string
	onDied          func(key string, err error)
}

// newEnginePool builds a pool for one kernel. The caller starts the cleanup
// loop via go pool.cleanupLoop() (or pool.StartCleanupLoop()).
func newEnginePool(kind string, cfg enginePoolConfig, logName string) *EnginePool {
	if cfg.IdleTTL <= 0 {
		cfg.IdleTTL = 45 * time.Second
	}
	if cfg.CleanupInterval <= 0 {
		cfg.CleanupInterval = 15 * time.Second
	}
	return &EnginePool{
		instances:       make(map[string]*EngineInstance),
		launchLocks:     make(map[string]*sync.Mutex),
		stopCh:          make(chan struct{}),
		kind:            kind,
		idleTTL:         cfg.IdleTTL,
		cleanupInterval: cfg.CleanupInterval,
		logName:         logName,
	}
}

// StartCleanupLoop launches the idle recycling loop. It is safe to call more
// than once; only the first loop survives (the stop channel is shared).
func (p *EnginePool) StartCleanupLoop() {
	go p.cleanupLoop()
}

func (p *EnginePool) SetOnDied(fn func(key string, err error)) {
	p.mu.Lock()
	p.onDied = fn
	p.mu.Unlock()
}

// acquire returns socks5://127.0.0.1:<port> for the NodeKey, reusing a healthy
// running instance when possible and starting a new one otherwise. The factory
// must not start the engine; the pool drives Start with retries and cleans up
// partial instances. Config-generation errors returned by the factory abort
// immediately (no retry), matching the legacy behavior.
func (p *EnginePool) acquire(spec *EngineSpec, pin bool, factory func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error)) (string, error) {
	return p.acquireContext(context.Background(), spec, pin, factory)
}
func (p *EnginePool) acquireContext(ctx context.Context, spec *EngineSpec, pin bool, factory func(spec *EngineSpec, reservation *portReservation) (ProxyEngine, error)) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	log := logger.New(p.logName)
	key := strings.TrimSpace(spec.NodeKey)
	if key == "" {
		return "", fmt.Errorf("%s 节点 key 为空", p.logName)
	}
	if p.isStopping() {
		return "", fmt.Errorf("%s 管理器正在关闭", p.logName)
	}
	if spec.ListenHost == "" {
		spec.ListenHost = "127.0.0.1"
	}

	if socksURL, reused := p.tryReuseContext(ctx, key, pin); reused {
		log.Info("复用桥接引擎", logger.F("key", shortNodeKey(key)), logger.F("socks_url", socksURL))
		return socksURL, nil
	}

	launchLock := p.launchLockFor(key)
	for !launchLock.TryLock() {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
	defer launchLock.Unlock()
	if p.isStopping() {
		return "", fmt.Errorf("%s 管理器正在关闭", p.logName)
	}
	if socksURL, reused := p.tryReuseContext(ctx, key, pin); reused {
		log.Info("复用桥接引擎", logger.F("key", shortNodeKey(key)), logger.F("socks_url", socksURL))
		return socksURL, nil
	}

	var lastErr error
	for attempt := 1; attempt <= engineLaunchMaxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		reservation, err := reserveAvailablePort()
		if err != nil {
			log.Error("端口分配失败", logger.F("error", err.Error()), logger.F("attempt", attempt))
			lastErr = err
			continue
		}
		spec.ListenPort = reservation.Port

		engine, err := factory(spec, reservation)
		if err != nil {
			reservation.Close()
			log.Error("引擎构造失败", logger.F("error", err.Error()))
			return "", err
		}
		if err := engine.Start(ctx); err != nil {
			// Best-effort cleanup of a partial engine; the port may already be
			// free or held by a half-dead listener.
			stopCtx, stopCancel := context.WithTimeout(context.Background(), engineStopTimeout)
			_ = engine.Stop(stopCtx)
			stopCancel()
			reservation.Close()
			lastErr = err
			log.Error("引擎启动失败，重试", logger.F("key", shortNodeKey(key)), logger.F("error", err.Error()), logger.F("port", spec.ListenPort), logger.F("attempt", attempt))
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(engineRetryBackoff):
			}
			continue
		}

		if err := ctx.Err(); err != nil {
			stopCtx, cancel := context.WithTimeout(context.Background(), engineStopTimeout)
			defer cancel()
			_ = engine.Stop(stopCtx)
			return "", err
		}
		inst := &EngineInstance{
			ID:         nextEngineInstanceID(),
			NodeKey:    key,
			Kind:       p.kind,
			Engine:     engine,
			ListenAddr: fmt.Sprintf("%s:%d", spec.ListenHost, spec.ListenPort),
			Status:     EngineRunning,
			StartedAt:  time.Now(),
			LastUsedAt: time.Now(),
		}
		log.Info("桥接引擎启动", logger.F("key", shortNodeKey(key)), logger.F("port", spec.ListenPort), logger.F("attempt", attempt))

		if socksURL, reused := p.register(key, inst, pin); reused {
			log.Info("复用已就绪桥接引擎", logger.F("key", shortNodeKey(key)), logger.F("socks_url", socksURL))
			p.stopInstance(inst)
			return socksURL, nil
		}
		if p.isStopping() {
			p.stopInstance(inst)
			return "", fmt.Errorf("%s 管理器正在关闭", p.logName)
		}

		p.watchInstance(key, inst)
		return fmt.Sprintf("socks5://%s", inst.ListenAddr), nil
	}
	return "", fmt.Errorf("%s 启动失败（已重试 %d 次）: %w", p.logName, engineLaunchMaxRetries, lastErr)
}

// tryReuse returns the URL of a healthy running instance for key, or removes
// and stops a stale one. Mirrors the legacy tryReuseBridge behavior.
func (p *EnginePool) tryReuse(key string, pin bool) (string, bool) {
	return p.tryReuseContext(context.Background(), key, pin)
}
func (p *EnginePool) tryReuseContext(ctx context.Context, key string, pin bool) (string, bool) {
	p.mu.Lock()
	inst := p.instances[key]
	p.mu.Unlock()
	if inst == nil {
		return "", false
	}
	// Never hold the pool mutex during a network operation.
	checkCtx, cancel := context.WithTimeout(ctx, enginePortReuseProbeTimeout)
	conn, err := (&net.Dialer{}).DialContext(checkCtx, "tcp", inst.ListenAddr)
	cancel()
	if conn != nil {
		_ = conn.Close()
	}
	if ctx.Err() != nil {
		return "", false
	}
	p.mu.Lock()
	if p.instances[key] != inst {
		p.mu.Unlock()
		return "", false
	}
	if err == nil && instHealthy(inst) && !p.stopping {
		if pin {
			inst.RefCount++
		}
		inst.LastUsedAt = time.Now()
		result := socksURLForInstance(inst)
		p.mu.Unlock()
		return result, true
	}
	inst.Stopping = true
	delete(p.instances, key)
	p.mu.Unlock()
	p.stopInstance(inst)
	return "", false
}

// register inserts a freshly started instance. When another instance for the
// same key became healthy in the meantime, the duplicate is stopped and the
// existing URL is returned. Mirrors the legacy registerBridge behavior.
func (p *EnginePool) register(key string, inst *EngineInstance, pin bool) (string, bool) {
	var duplicate *EngineInstance

	p.mu.Lock()
	if p.stopping {
		p.mu.Unlock()
		return "", false
	}
	if existing, ok := p.instances[key]; ok && existing != nil {
		if existing == inst {
			p.mu.Unlock()
			return "", false
		}

		if instHealthy(existing) && waitPortReady(instanceHost(existing), instancePort(existing), enginePortReuseProbeTimeout) == nil {
			if pin {
				existing.RefCount++
			}
			existing.LastUsedAt = time.Now()
			duplicate = inst
			socksURL := socksURLForInstance(existing)
			p.mu.Unlock()
			if duplicate != nil {
				p.stopInstance(duplicate)
			}
			return socksURL, true
		}

		existing.Stopping = true
		delete(p.instances, key)
		duplicate = existing
	}

	if pin {
		inst.RefCount = 1
	}
	inst.LastUsedAt = time.Now()
	p.instances[key] = inst
	p.mu.Unlock()

	if duplicate != nil {
		p.stopInstance(duplicate)
	}
	return "", false
}

// release decrements one reference. When immediate is true (probe references)
// and no long-lived reference remains, the instance is stopped right away.
func (p *EnginePool) release(key string, immediate bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return
	}

	var stop *EngineInstance
	p.mu.Lock()
	inst, ok := p.instances[key]
	if !ok || inst == nil {
		p.mu.Unlock()
		return
	}
	if inst.RefCount > 0 {
		inst.RefCount--
	}
	inst.LastUsedAt = time.Now()
	if immediate && inst.RefCount == 0 && !inst.Stopping {
		inst.Stopping = true
		delete(p.instances, key)
		stop = inst
	}
	p.mu.Unlock()

	if stop != nil {
		logger.New(p.logName).Info("立即回收临时桥接引擎", logger.F("key", shortNodeKey(key)), logger.F("port", instancePort(stop)))
		p.stopInstance(stop)
	}
}

// BeginShutdown closes the admission gate so an in-flight acquire cannot
// register a new instance after StopAll took its snapshot.
func (p *EnginePool) BeginShutdown() {
	p.mu.Lock()
	p.stopping = true
	p.mu.Unlock()
}

// StopAll stops every instance concurrently and waits for the cleanup loop to
// observe the stop channel.
func (p *EnginePool) StopAll() {
	p.stopOnce.Do(func() { close(p.stopCh) })

	p.mu.Lock()
	instances := make([]*EngineInstance, 0, len(p.instances))
	for key, inst := range p.instances {
		if inst != nil {
			inst.Stopping = true
			instances = append(instances, inst)
		}
		delete(p.instances, key)
	}
	p.mu.Unlock()

	stopInstancesConcurrently(instances, p.stopInstance)
}

func (p *EnginePool) cleanupLoop() {
	ticker := time.NewTicker(p.cleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			p.recycleIdle()
		case <-p.stopCh:
			return
		}
	}
}

// recycleIdle stops instances whose reference count reached zero more than the
// idle TTL ago. Mirrors the legacy recycleIdleBridges behavior.
func (p *EnginePool) recycleIdle() {
	now := time.Now()
	var stale []*EngineInstance

	p.mu.Lock()
	for key, inst := range p.instances {
		if inst == nil {
			delete(p.instances, key)
			continue
		}
		if inst.RefCount > 0 {
			continue
		}
		if inst.Stopping || now.Sub(inst.LastUsedAt) < p.idleTTL {
			continue
		}
		inst.Stopping = true
		stale = append(stale, inst)
		delete(p.instances, key)
	}
	p.mu.Unlock()

	if len(stale) == 0 {
		return
	}

	log := logger.New(p.logName)
	for _, inst := range stale {
		log.Info("回收空闲桥接引擎", logger.F("key", shortNodeKey(inst.NodeKey)), logger.F("port", instancePort(inst)))
		p.stopInstance(inst)
	}
}

// watchInstance subscribes to an engine's unexpected-exit notification and
// forwards it to OnBridgeDied when the instance was still the current one and
// was not being stopped deliberately.
func (p *EnginePool) watchInstance(key string, inst *EngineInstance) {
	notifier, ok := inst.Engine.(EngineExitNotifier)
	if !ok {
		return
	}
	exitCh := notifier.ExitChannel()

	go func() {
		<-exitCh

		p.mu.Lock()
		wasCurrent := false
		if current, ok := p.instances[key]; ok && current == inst {
			delete(p.instances, key)
			wasCurrent = true
		}
		inst.Status = inst.Engine.Status()
		stopping := inst.Stopping
		p.mu.Unlock()

		if wasCurrent && !stopping && p.onDied != nil {
			p.onDied(key, fmt.Errorf("%s 桥接引擎意外退出", p.logName))
		}
	}()
}

// stopInstance stops one engine with a bounded context. The call may take up
// to engineStopTimeout and must never run while holding the pool mutex.
func (p *EnginePool) stopInstance(inst *EngineInstance) {
	if inst == nil || inst.Engine == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), engineStopTimeout)
	defer cancel()
	if err := inst.Engine.Stop(ctx); err != nil {
		logger.New(p.logName).Warn("桥接引擎停止失败", logger.F("key", shortNodeKey(inst.NodeKey)), logger.F("error", err.Error()))
	}
	inst.Status = inst.Engine.Status()
}

// snapshot returns a copy of the current instances for tests and monitoring.
func (p *EnginePool) snapshot() []*EngineInstance {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]*EngineInstance, 0, len(p.instances))
	for _, inst := range p.instances {
		if inst != nil {
			out = append(out, inst)
		}
	}
	return out
}

func (p *EnginePool) isStopping() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stopping
}

func (p *EnginePool) launchLockFor(key string) *sync.Mutex {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.launchLocks == nil {
		p.launchLocks = make(map[string]*sync.Mutex)
	}
	lock, ok := p.launchLocks[key]
	if !ok || lock == nil {
		lock = &sync.Mutex{}
		p.launchLocks[key] = lock
	}
	return lock
}

// instHealthy mirrors the legacy alive check: the instance must be marked
// running, not stopping, and its engine must still report Running.
func instHealthy(inst *EngineInstance) bool {
	if inst == nil || inst.Engine == nil {
		return false
	}
	return inst.Status == EngineRunning && !inst.Stopping && inst.Engine.Status() == EngineRunning
}

func socksURLForInstance(inst *EngineInstance) string {
	return fmt.Sprintf("socks5://%s", inst.ListenAddr)
}

func instanceHost(inst *EngineInstance) string {
	if host, _, err := net.SplitHostPort(inst.ListenAddr); err == nil {
		return host
	}
	return "127.0.0.1"
}

func instancePort(inst *EngineInstance) int {
	_, port, err := net.SplitHostPort(inst.ListenAddr)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		return 0
	}
	return n
}

// stopInstancesConcurrently prevents one stuck engine from making all other
// instances wait for several sequential stop timeouts during shutdown.
func stopInstancesConcurrently(instances []*EngineInstance, stop func(*EngineInstance)) {
	var wg sync.WaitGroup
	for _, inst := range instances {
		if inst == nil {
			continue
		}
		wg.Add(1)
		go func(inst *EngineInstance) {
			defer wg.Done()
			stop(inst)
		}(inst)
	}
	wg.Wait()
}

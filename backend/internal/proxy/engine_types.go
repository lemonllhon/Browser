package proxy

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"
)

// EngineStatus describes the lifecycle state of a proxy engine instance.
// Status transitions follow the plan's state machine:
//
//	New -> Starting --失败--> Error
//	      | listener / engine ready
//	      v
//	      Running
//	      | 引用归零 + TTL / StopAll
//	      v
//	      Stopping --成功--> Stopped
//	                --失败--> Error
type EngineStatus string

const (
	EngineNew      EngineStatus = "new"
	EngineStarting EngineStatus = "starting"
	EngineRunning  EngineStatus = "running"
	EngineStopping EngineStatus = "stopping"
	EngineStopped  EngineStatus = "stopped"
	EngineError    EngineStatus = "error"
)

// EngineKind identifies the proxy core kernel. It is part of the runtime mode
// selection and is never persisted.
const (
	EngineKindXray    = "xray"
	EngineKindSingBox = "singbox"
	EngineKindMihomo  = "mihomo"
)

// EngineSpec carries everything required to construct one engine instance.
// NodeKey is the runtime cache key; ListenPort is assigned by the pool before
// the factory runs.
type EngineSpec struct {
	Kind          string
	NodeKey       string
	Config        string
	DNSServers    string
	FrontUpstream string
	ListenHost    string
	ListenPort    int
}

// ProxyEngine is the runtime boundary between a proxy Manager and a kernel
// backend (external process or in-process library).
//
// Contract:
//   - Start returns only after configuration validation and listener readiness
//     have succeeded.
//   - Stop is idempotent and has a bounded timeout.
//   - ListenAddr must not change after Start succeeds.
//   - No *exec.Cmd, PID or kernel-specific type is exposed.
type ProxyEngine interface {
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	ListenAddr() string
	Status() EngineStatus
}

// ProxyEngineFactory builds a new engine for a spec. Implementations must not
// start the engine; the pool owns the Start/Stop lifecycle and retries.
type ProxyEngineFactory interface {
	New(ctx context.Context, spec EngineSpec) (ProxyEngine, error)
}

// ReloadableEngine is an optional capability. When it is not implemented the
// pool falls back to "new instance -> verify -> switch -> release old".
type ReloadableEngine interface {
	Reload(ctx context.Context, spec EngineSpec) error
}

// EngineExitNotifier is implemented by engines that can detect unexpected
// termination on their own (e.g. an external process dying). The returned
// channel is closed exactly once, when the engine leaves the Running state for
// a reason other than an explicit Stop.
type EngineExitNotifier interface {
	ExitChannel() <-chan struct{}
}

// EngineInstance is the runtime metadata record the pool keeps for one engine.
// It replaces the process-specific fields (Cmd/Pid/Running) of the legacy
// bridge structs with engine state.
type EngineInstance struct {
	ID         string
	NodeKey    string
	Kind       string
	Engine     ProxyEngine
	ListenAddr string
	Status     EngineStatus
	LastError  error
	RefCount   int
	LastUsedAt time.Time
	StartedAt  time.Time
	Stopping   bool
	Generation uint64
}

var engineInstanceIDCounter atomic.Uint64

func nextEngineInstanceID() string {
	// The ID is runtime-unique only. A short sequence suffix keeps logs and
	// test assertions readable.
	return fmt.Sprintf("eng-%d", engineInstanceIDCounter.Add(1))
}

// enginePoolConfig carries the pool tuning values that used to live on each
// manager as package constants (45s idle TTL / 15s cleanup scan).
type enginePoolConfig struct {
	IdleTTL         time.Duration
	CleanupInterval time.Duration
}
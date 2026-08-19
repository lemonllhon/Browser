package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"sync"

	"github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	singjson "github.com/sagernet/sing/common/json"
)

// SingBoxEmbeddedEngine runs the sing-box library in-process: a SOCKS5
// inbound on the reserved loopback port, the parsed node outbound (optionally
// chained to a front outbound via detour) and a route rule pinning the
// inbound to proxy-out.
//
// The config JSON is the same shape the process mode writes to disk, so both
// backends share one configuration generator (buildConfig / buildEngine).
//
// Build-tag note: hysteria2/tuic/wireguard protocols are only registered when
// the with_quic tag is enabled (include/quic.go). Without the tag, a config
// containing such an outbound fails at box.New with an unknown-type error;
// socks/http/direct always work.
type SingBoxEmbeddedEngine struct {
	mu          sync.Mutex
	status      EngineStatus
	lastErr     error
	spec        EngineSpec
	reservation *portReservation
	options     option.Options
	engineCtx   context.Context
	instance    *box.Box
	stopOnce    sync.Once
}

var _ ProxyEngine = (*SingBoxEmbeddedEngine)(nil)

func newSingBoxEmbeddedEngine(spec *EngineSpec, outbound map[string]interface{}, frontOutbound map[string]interface{}, reservation *portReservation) (ProxyEngine, error) {
	outbounds := []interface{}{outbound}
	if frontOutbound != nil {
		outbounds = append(outbounds, frontOutbound)
	}
	outbounds = append(outbounds, map[string]interface{}{
		"type": "direct",
		"tag":  "direct",
	})
	cfg := map[string]interface{}{
		"inbounds": []interface{}{
			map[string]interface{}{
				"type":        "socks",
				"tag":         "socks-in",
				"listen":      "127.0.0.1",
				"listen_port": spec.ListenPort,
			},
		},
		"outbounds": outbounds,
		"route": map[string]interface{}{
			"rules": []interface{}{
				map[string]interface{}{
					"inbound":  []string{"socks-in"},
					"outbound": "proxy-out",
				},
			},
		},
	}

	data, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("sing-box 配置序列化失败: %w", err)
	}
	ctx := include.Context(context.Background())
	options, err := singjson.UnmarshalExtendedContext[option.Options](ctx, data)
	if err != nil {
		return nil, fmt.Errorf("sing-box 配置解析失败: %w", err)
	}

	// Build the instance graph up front: box.New does not bind ports or open
	// outbound connections, but it does fail for protocols missing from the
	// build (e.g. hysteria2/tuic without the with_quic tag, which report
	// ErrQUICNotIncluded). Constructing here lets the manager's embedded
	// branch treat such failures as "adapter unavailable" and fall back to
	// the process backend instead of surfacing a runtime start error.
	instance, err := box.New(box.Options{
		Context: ctx,
		Options: options,
	})
	if err != nil {
		return nil, fmt.Errorf("sing-box 实例创建失败: %w", err)
	}

	return &SingBoxEmbeddedEngine{
		status:      EngineNew,
		spec:        *spec,
		reservation: reservation,
		options:     options,
		engineCtx:   ctx,
		instance:    instance,
	}, nil
}

func (e *SingBoxEmbeddedEngine) Start(ctx context.Context) error {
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

	if err := e.instance.Start(); err != nil {
		e.setError(fmt.Errorf("sing-box 启动失败: %w", err))
		return e.lastErr
	}

	e.mu.Lock()
	e.status = EngineRunning
	e.mu.Unlock()
	return nil
}

func (e *SingBoxEmbeddedEngine) Stop(ctx context.Context) error {
	var stopErr error
	e.stopOnce.Do(func() {
		e.mu.Lock()
		if e.status == EngineStopped || e.status == EngineError {
			e.mu.Unlock()
			return
		}
		e.status = EngineStopping
		instance := e.instance
		e.mu.Unlock()

		if instance != nil {
			if err := instance.Close(); err != nil {
				stopErr = err
			}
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

func (e *SingBoxEmbeddedEngine) ListenAddr() string {
	return net.JoinHostPort(e.spec.ListenHost, strconv.Itoa(e.spec.ListenPort))
}

func (e *SingBoxEmbeddedEngine) Status() EngineStatus {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.status
}

func (e *SingBoxEmbeddedEngine) LastError() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.lastErr
}

func (e *SingBoxEmbeddedEngine) setError(err error) {
	e.mu.Lock()
	e.status = EngineError
	e.lastErr = err
	e.mu.Unlock()
}
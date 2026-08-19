package proxy

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"strconv"
	"sync"

	_ "github.com/xtls/xray-core/main/distro/all" // registers apps, proxies and transports in init()
	"github.com/xtls/xray-core/core"
	"github.com/xtls/xray-core/infra/conf/serial"
)

// XrayEmbeddedEngine runs xray-core in-process: a SOCKS5 inbound on the
// reserved loopback port, the parsed node outbound (optionally chained to a
// front outbound via proxySettings.tag) and a routing rule pinning the
// inbound to proxy-out.
//
// The config JSON is the same shape the process mode writes to disk
// (buildXrayConfigJSON), so both backends share one configuration generator.
// Unlike the sing-box/mihomo embedded engines this adapter supports UDP
// relaying natively (socks inbound sets udp:true), and every xray protocol
// (vmess/vless/trojan/shadowsocks) is compiled in unconditionally: no build
// tags are required.
type XrayEmbeddedEngine struct {
	mu          sync.Mutex
	status      EngineStatus
	lastErr     error
	spec        EngineSpec
	reservation *portReservation
	instance    *core.Instance
	stopOnce    sync.Once
}

var _ ProxyEngine = (*XrayEmbeddedEngine)(nil)

func newXrayEmbeddedEngine(spec *EngineSpec, outbound map[string]interface{}, frontOutbound map[string]interface{}, reservation *portReservation) (ProxyEngine, error) {
	data, err := buildXrayConfigJSON(outbound, frontOutbound, spec.ListenPort, spec.DNSServers, "")
	if err != nil {
		return nil, fmt.Errorf("xray 配置序列化失败: %w", err)
	}
	jsonConfig, err := serial.DecodeJSONConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("xray 配置解析失败: %w", err)
	}
	pbConfig, err := jsonConfig.Build()
	if err != nil {
		return nil, fmt.Errorf("xray 配置构建失败: %w", err)
	}
	instance, err := core.New(pbConfig)
	if err != nil {
		return nil, fmt.Errorf("xray 实例创建失败: %w", err)
	}

	return &XrayEmbeddedEngine{
		status:      EngineNew,
		spec:        *spec,
		reservation: reservation,
		instance:    instance,
	}, nil
}

func (e *XrayEmbeddedEngine) Start(ctx context.Context) error {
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
		e.setError(fmt.Errorf("xray 启动失败: %w", err))
		return e.lastErr
	}

	e.mu.Lock()
	e.status = EngineRunning
	e.mu.Unlock()
	return nil
}

func (e *XrayEmbeddedEngine) Stop(ctx context.Context) error {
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

func (e *XrayEmbeddedEngine) ListenAddr() string {
	return net.JoinHostPort(e.spec.ListenHost, strconv.Itoa(e.spec.ListenPort))
}

func (e *XrayEmbeddedEngine) Status() EngineStatus {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.status
}

func (e *XrayEmbeddedEngine) LastError() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.lastErr
}

func (e *XrayEmbeddedEngine) setError(err error) {
	e.mu.Lock()
	e.status = EngineError
	e.lastErr = err
	e.mu.Unlock()
}

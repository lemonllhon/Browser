package proxy

import (
	"context"
	"sync"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

const mihomoUDPIdleTimeout = 2 * time.Minute
const mihomoUDPMaxAssociations = 256

type mihomoUDPAssociation struct {
	engine    *MihomoEmbeddedEngine
	key       string
	ctx       context.Context
	cancel    context.CancelFunc
	ready     chan struct{}
	readyOnce sync.Once
	closeOnce sync.Once

	mu        sync.Mutex
	conn      C.PacketConn
	err       error
	writeBack C.WriteBack
}

func (t *mihomoBridgeTunnel) HandleUDPPacket(packet C.UDPPacket, metadata *C.Metadata) {
	if packet == nil {
		return
	}
	if t == nil || t.engine == nil || metadata == nil || !metadata.Valid() {
		packet.Drop()
		return
	}
	payload := append([]byte(nil), packet.Data()...)
	writeBack := C.WriteBack(packet)
	localAddr := packet.LocalAddr()
	packet.Drop()
	if localAddr == nil || len(payload) == 0 {
		return
	}

	metadata = metadata.Clone()
	key := localAddr.String()
	go t.engine.forwardUDPPacket(key, payload, writeBack, metadata)
}

func (e *MihomoEmbeddedEngine) forwardUDPPacket(key string, payload []byte, writeBack C.WriteBack, metadata *C.Metadata) {
	association, creator, proxy := e.getOrCreateUDPAssociation(key, writeBack)
	if association == nil {
		return
	}
	if creator {
		association.open(proxy, metadata.Clone().Pure())
	}
	select {
	case <-association.ready:
	case <-association.ctx.Done():
		return
	}

	association.mu.Lock()
	conn := association.conn
	err := association.err
	if writeBack != nil {
		association.writeBack = writeBack
	}
	association.mu.Unlock()
	if err != nil || conn == nil {
		return
	}

	if metadata.UDPAddr() == nil {
		if err := conn.ResolveUDP(association.ctx, metadata); err != nil {
			association.close()
			return
		}
	}
	target := metadata.UDPAddr()
	if target == nil {
		association.close()
		return
	}
	_ = conn.SetReadDeadline(time.Now().Add(mihomoUDPIdleTimeout))
	if _, err := conn.WriteTo(payload, target); err != nil {
		association.close()
	}
}

func (e *MihomoEmbeddedEngine) getOrCreateUDPAssociation(key string, writeBack C.WriteBack) (*mihomoUDPAssociation, bool, C.Proxy) {
	e.mu.Lock()
	if e.status != EngineRunning || e.proxy == nil || e.runCtx == nil || !e.proxy.SupportUDP() {
		e.mu.Unlock()
		return nil, false, nil
	}
	proxy := e.proxy
	runCtx := e.runCtx
	e.udpMu.Lock()
	if association := e.udpAssociations[key]; association != nil {
		e.udpMu.Unlock()
		e.mu.Unlock()
		return association, false, proxy
	}
	if len(e.udpAssociations) >= mihomoUDPMaxAssociations {
		e.udpMu.Unlock()
		e.mu.Unlock()
		return nil, false, nil
	}
	ctx, cancel := context.WithCancel(runCtx)
	association := &mihomoUDPAssociation{
		engine:    e,
		key:       key,
		ctx:       ctx,
		cancel:    cancel,
		ready:     make(chan struct{}),
		writeBack: writeBack,
	}
	e.udpAssociations[key] = association
	e.udpWG.Add(1)
	e.udpMu.Unlock()
	e.mu.Unlock()
	return association, true, proxy
}

func (a *mihomoUDPAssociation) open(proxy C.Proxy, metadata *C.Metadata) {
	conn, err := proxy.ListenPacketContext(a.ctx, metadata)
	if err == nil && a.ctx.Err() != nil {
		_ = conn.Close()
		conn = nil
		err = a.ctx.Err()
	}
	a.mu.Lock()
	a.conn = conn
	a.err = err
	a.mu.Unlock()
	a.readyOnce.Do(func() { close(a.ready) })
	if err != nil {
		a.engine.removeUDPAssociation(a.key, a)
		a.cancel()
		a.engine.udpWG.Done()
		return
	}
	go a.readLoop()
}

func (a *mihomoUDPAssociation) readLoop() {
	defer a.engine.udpWG.Done()
	defer a.engine.removeUDPAssociation(a.key, a)
	defer a.close()

	for {
		a.mu.Lock()
		conn := a.conn
		writeBack := a.writeBack
		a.mu.Unlock()
		if conn == nil || writeBack == nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(mihomoUDPIdleTimeout))
		data, put, from, err := conn.WaitReadFrom()
		if err != nil {
			if put != nil {
				put()
			}
			return
		}
		_, writeErr := writeBack.WriteBack(data, from)
		if put != nil {
			put()
		}
		if writeErr != nil {
			return
		}
	}
}

func (a *mihomoUDPAssociation) close() {
	a.closeOnce.Do(func() {
		a.cancel()
		a.mu.Lock()
		if a.conn != nil {
			_ = a.conn.Close()
		}
		a.mu.Unlock()
	})
}

func (e *MihomoEmbeddedEngine) removeUDPAssociation(key string, association *mihomoUDPAssociation) {
	e.udpMu.Lock()
	if e.udpAssociations[key] == association {
		delete(e.udpAssociations, key)
	}
	e.udpMu.Unlock()
}

func (e *MihomoEmbeddedEngine) closeUDPAssociations() {
	e.udpMu.Lock()
	associations := make([]*mihomoUDPAssociation, 0, len(e.udpAssociations))
	for _, association := range e.udpAssociations {
		associations = append(associations, association)
	}
	e.udpMu.Unlock()
	for _, association := range associations {
		association.close()
	}
}

func (e *MihomoEmbeddedEngine) udpAssociationCount() int {
	e.udpMu.Lock()
	defer e.udpMu.Unlock()
	return len(e.udpAssociations)
}

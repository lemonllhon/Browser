package backend

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	cdpPooledCommandTimeout = 3 * time.Second
	cdpPooledIdleTTL        = 2 * time.Minute
)

type cdpWebSocketClient struct {
	wsURL    string
	mu       sync.Mutex
	conn     *websocket.Conn
	nextID   int
	lastUsed time.Time
}

var cdpWebSocketClients = struct {
	mu      sync.Mutex
	clients map[string]*cdpWebSocketClient
}{
	clients: make(map[string]*cdpWebSocketClient),
}

func cdpCallWebSocket(wsURL string, method string, params map[string]any) (map[string]any, error) {
	return cdpCallWebSocketWithTimeout(wsURL, method, params, cdpPooledCommandTimeout)
}

// Input commands are not idempotent. A lost response must not replay a click,
// key press, or input event that the page may already have handled.
func cdpCallWebSocketOnce(wsURL string, method string, params map[string]any) (map[string]any, error) {
	wsURL = strings.TrimSpace(wsURL)
	if wsURL == "" {
		return nil, fmt.Errorf("WebSocket 调试地址为空")
	}
	client := cdpPooledWebSocketClient(wsURL)
	result, err := client.callWithTimeout(method, params, cdpPooledCommandTimeout)
	if err != nil {
		cdpDropPooledWebSocketClient(wsURL, client)
	}
	return result, err
}

func cdpCallWebSocketWithTimeout(wsURL string, method string, params map[string]any, timeout time.Duration) (map[string]any, error) {
	wsURL = strings.TrimSpace(wsURL)
	if wsURL == "" {
		return nil, fmt.Errorf("WebSocket 调试地址为空")
	}
	if timeout <= 0 {
		timeout = cdpPooledCommandTimeout
	}
	client := cdpPooledWebSocketClient(wsURL)
	result, err := client.callWithTimeout(method, params, timeout)
	if err == nil {
		return result, nil
	}
	if !cdpShouldRetryWebSocketCall(err) {
		cdpDropPooledWebSocketClient(wsURL, client)
		return nil, err
	}
	cdpDropPooledWebSocketClient(wsURL, client)

	client = cdpPooledWebSocketClient(wsURL)
	result, retryErr := client.callWithTimeout(method, params, timeout)
	if retryErr != nil {
		cdpDropPooledWebSocketClient(wsURL, client)
		return nil, retryErr
	}
	return result, nil
}

func cdpShouldRetryWebSocketCall(err error) bool {
	if err == nil {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return false
	}
	return !strings.Contains(strings.ToLower(err.Error()), "i/o timeout")
}

func cdpPooledWebSocketClient(wsURL string) *cdpWebSocketClient {
	cdpWebSocketClients.mu.Lock()
	defer cdpWebSocketClients.mu.Unlock()
	cdpPruneIdleWebSocketClientsLocked(time.Now())
	client := cdpWebSocketClients.clients[wsURL]
	if client == nil {
		client = &cdpWebSocketClient{wsURL: wsURL, nextID: 1, lastUsed: time.Now()}
		cdpWebSocketClients.clients[wsURL] = client
	}
	return client
}

func cdpPruneIdleWebSocketClientsLocked(now time.Time) {
	for wsURL, client := range cdpWebSocketClients.clients {
		if client == nil {
			delete(cdpWebSocketClients.clients, wsURL)
			continue
		}
		// Busy clients cannot be idle. Never wait for their network I/O while
		// holding the pool lock: it would block every other browser window.
		if !client.mu.TryLock() {
			continue
		}
		idle := !client.lastUsed.IsZero() && now.Sub(client.lastUsed) > cdpPooledIdleTTL
		if idle {
			client.closeLocked()
			delete(cdpWebSocketClients.clients, wsURL)
		}
		client.mu.Unlock()
	}
}

func cdpDropPooledWebSocketClient(wsURL string, client *cdpWebSocketClient) {
	if client != nil {
		client.close()
	}
	cdpWebSocketClients.mu.Lock()
	defer cdpWebSocketClients.mu.Unlock()
	if current := cdpWebSocketClients.clients[wsURL]; current == client {
		delete(cdpWebSocketClients.clients, wsURL)
	}
}

func (c *cdpWebSocketClient) call(method string, params map[string]any) (map[string]any, error) {
	return c.callWithTimeout(method, params, cdpPooledCommandTimeout)
}

func (c *cdpWebSocketClient) callWithTimeout(method string, params map[string]any, timeout time.Duration) (map[string]any, error) {
	if timeout <= 0 {
		timeout = cdpPooledCommandTimeout
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	conn, err := c.ensureConnLocked()
	if err != nil {
		return nil, err
	}
	c.lastUsed = time.Now()
	if c.nextID <= 0 {
		c.nextID = 1
	}
	id := c.nextID
	c.nextID++
	_ = conn.SetWriteDeadline(time.Now().Add(cdpPooledCommandTimeout))
	if err := conn.WriteJSON(cdpMessage{Id: id, Method: method, Params: params}); err != nil {
		c.closeLocked()
		return nil, fmt.Errorf("CDP 命令发送失败: %w", err)
	}

	deadline := time.Now().Add(timeout)
	for {
		_ = conn.SetReadDeadline(deadline)
		var resp cdpResponse
		if err := conn.ReadJSON(&resp); err != nil {
			c.closeLocked()
			return nil, fmt.Errorf("CDP 响应读取失败: %w", err)
		}
		if resp.Id != id {
			continue
		}
		if resp.Error != nil {
			return nil, fmt.Errorf("CDP 错误: %s", resp.Error.Message)
		}
		c.lastUsed = time.Now()
		return resp.Result, nil
	}
}

func (c *cdpWebSocketClient) ensureConnLocked() (*websocket.Conn, error) {
	if c.conn != nil {
		return c.conn, nil
	}
	dialer := *websocket.DefaultDialer
	dialer.HandshakeTimeout = cdpPooledCommandTimeout
	conn, _, err := dialer.Dial(c.wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("WebSocket 连接失败: %w", err)
	}
	c.conn = conn
	return conn, nil
}

func (c *cdpWebSocketClient) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closeLocked()
}

func (c *cdpWebSocketClient) closeLocked() {
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
}

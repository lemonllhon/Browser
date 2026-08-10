package proxy

import (
	"ant-chrome/backend/internal/apppath"
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/fsutil"
	"ant-chrome/backend/internal/logger"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	singBoxBridgeIdleTTL         = 45 * time.Second
	singBoxBridgeCleanupInterval = 15 * time.Second
)

// SingBoxBridge sing-box 桥接进程
type SingBoxBridge struct {
	NodeKey    string
	Port       int
	Cmd        *exec.Cmd
	Pid        int
	Running    bool
	Stopping   bool
	LastError  string
	RefCount   int
	LastUsedAt time.Time
}

// SingBoxManager sing-box 桥接管理器
type SingBoxManager struct {
	Config       *config.Config
	AppRoot      string // 应用根目录，所有相对路径基于此解析
	Bridges      map[string]*SingBoxBridge
	launchLocks  map[string]*sync.Mutex
	OnBridgeDied func(key string, err error)
	mu           sync.Mutex
	stopCh       chan struct{}
	stopOnce     sync.Once
	stopping     bool
}

// NewSingBoxManager 创建 sing-box 管理器
func NewSingBoxManager(cfg *config.Config, appRoot string) *SingBoxManager {
	manager := &SingBoxManager{
		Config:      cfg,
		AppRoot:     appRoot,
		Bridges:     make(map[string]*SingBoxBridge),
		launchLocks: make(map[string]*sync.Mutex),
		stopCh:      make(chan struct{}),
	}
	go manager.cleanupLoop()
	return manager
}

// EnsureBridge 确保 sing-box 桥接进程运行，返回 socks5://127.0.0.1:port
func (m *SingBoxManager) EnsureBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, error) {
	socksURL, _, err := m.ensureBridge(proxyConfig, proxies, proxyId, "", false)
	return socksURL, err
}

// EnsureProbeBridge creates a bridge for a short-lived probe. The returned
// release function must be called after the HTTP client is closed.
func (m *SingBoxManager) EnsureProbeBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, func(), error) {
	socksURL, key, err := m.ensureBridge(proxyConfig, proxies, proxyId, "", true)
	if err != nil {
		return "", nil, err
	}
	return socksURL, func() { m.ReleaseProbeBridge(key) }, nil
}

// AcquireBridge keeps one reference for a long-lived browser instance or
// routing bridge. The caller must release the key when that owner stops.
func (m *SingBoxManager) AcquireBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, string, error) {
	return m.ensureBridge(proxyConfig, proxies, proxyId, "", true)
}

// EnsureChainedBridge configures the final sing-box outbound to detour through
// a standard front proxy.
func (m *SingBoxManager) EnsureChainedBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string) (string, error) {
	if strings.TrimSpace(frontUpstream) == "" {
		return "", fmt.Errorf("前置代理地址不能为空")
	}
	socksURL, _, err := m.ensureBridge(proxyConfig, proxies, proxyId, frontUpstream, false)
	return socksURL, err
}

// AcquireChainedBridge keeps one reference for a long-lived complete chain.
func (m *SingBoxManager) AcquireChainedBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string) (string, string, error) {
	if strings.TrimSpace(frontUpstream) == "" {
		return "", "", fmt.Errorf("前置代理地址不能为空")
	}
	return m.ensureBridge(proxyConfig, proxies, proxyId, frontUpstream, true)
}

// EnsureChainedProbeBridge is the short-lived equivalent used by health and
// latency checks for a complete front-chain.
func (m *SingBoxManager) EnsureChainedProbeBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string) (string, func(), error) {
	if strings.TrimSpace(frontUpstream) == "" {
		return "", nil, fmt.Errorf("前置代理地址不能为空")
	}
	socksURL, key, err := m.ensureBridge(proxyConfig, proxies, proxyId, frontUpstream, true)
	if err != nil {
		return "", nil, err
	}
	return socksURL, func() { m.ReleaseProbeBridge(key) }, nil
}

// BeginShutdown closes the admission gate before the application starts
// stopping processes, preventing an in-flight probe from registering a new
// sing-box after StopAll has taken its snapshot.
func (m *SingBoxManager) BeginShutdown() {
	m.mu.Lock()
	m.stopping = true
	m.mu.Unlock()
}

func (m *SingBoxManager) ensureBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string, pin bool) (string, string, error) {
	log := logger.New("SingBox")
	if m.isStopping() {
		return "", "", fmt.Errorf("sing-box 管理器正在关闭")
	}
	src := strings.TrimSpace(proxyConfig)
	if proxyId != "" {
		for _, item := range proxies {
			if strings.EqualFold(item.ProxyId, proxyId) {
				src = strings.TrimSpace(item.ProxyConfig)
				break
			}
		}
	}
	if src == "" {
		return "", "", fmt.Errorf("未找到代理节点")
	}

	src = normalizeNodeScheme(src)
	outbound, err := BuildSingBoxOutbound(src)
	if err != nil {
		log.Error("节点解析失败", logger.F("error", err))
		return "", "", err
	}
	var frontOutbound map[string]interface{}
	if strings.TrimSpace(frontUpstream) != "" {
		frontOutbound, err = buildSingBoxStandardOutbound(frontUpstream, "chain-front")
		if err != nil {
			return "", "", fmt.Errorf("前置代理无法用于链式代理: %w", err)
		}
		frontType := strings.ToLower(fmt.Sprint(frontOutbound["type"]))
		finalType := strings.ToLower(fmt.Sprint(outbound["type"]))
		if frontType == "http" && (finalType == "hysteria" || finalType == "hysteria2" || finalType == "tuic") {
			return "", "", fmt.Errorf("HTTP/HTTPS 前置代理不支持需要 UDP 的 %s 最终节点，请改用 SOCKS5 前置节点", finalType)
		}
		outbound["detour"] = "chain-front"
	}

	key := computeNodeKey(src + "\x00chain:" + strings.TrimSpace(frontUpstream))

	if socksURL, reused := m.tryReuseBridge(key, pin); reused {
		log.Info("复用 sing-box 桥接", logger.F("key", shortNodeKey(key)), logger.F("socks_url", socksURL))
		return socksURL, key, nil
	}

	launchLock := m.launchLockFor(key)
	launchLock.Lock()
	defer launchLock.Unlock()
	if m.isStopping() {
		return "", "", fmt.Errorf("sing-box 管理器正在关闭")
	}

	if socksURL, reused := m.tryReuseBridge(key, pin); reused {
		log.Info("复用 sing-box 桥接", logger.F("key", shortNodeKey(key)), logger.F("socks_url", socksURL))
		return socksURL, key, nil
	}

	binaryPath, err := m.resolveBinary()
	if err != nil {
		log.Error("sing-box 不可用", logger.F("error", err), logger.F("appRoot", m.AppRoot))
		return "", "", err
	}
	log.Debug("sing-box binary", logger.F("path", binaryPath))

	const maxRetries = 3
	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		reservation, err := reserveAvailablePort()
		if err != nil {
			lastErr = err
			continue
		}
		port := reservation.Port

		cfgPath, err := m.buildConfig(key, outbound, frontOutbound, port)
		if err != nil {
			reservation.Close()
			return "", "", fmt.Errorf("sing-box 配置生成失败: %w", err)
		}

		cmd := exec.Command(binaryPath, "run", "-c", cfgPath)
		prepareManagedProcess(cmd)
		hideWindow(cmd)
		cmd.Dir = filepath.Dir(cfgPath)
		stderrPath := filepath.Join(filepath.Dir(cfgPath), "singbox-stderr.log")
		stderrFile, _ := os.Create(stderrPath)
		if stderrFile != nil {
			cmd.Stderr = stderrFile
		}

		if err := reservation.Close(); err != nil {
			if stderrFile != nil {
				stderrFile.Close()
			}
			log.Error("sing-box 端口释放失败", logger.F("error", err), logger.F("port", port), logger.F("attempt", attempt))
			lastErr = err
			continue
		}
		if err := cmd.Start(); err != nil {
			if stderrFile != nil {
				stderrFile.Close()
			}
			log.Error("sing-box 启动失败", logger.F("error", err), logger.F("attempt", attempt))
			lastErr = err
			continue
		}

		bridge := &SingBoxBridge{
			NodeKey:    key,
			Port:       port,
			Cmd:        cmd,
			Pid:        cmd.Process.Pid,
			Running:    true,
			LastUsedAt: time.Now(),
		}
		log.Info("sing-box 启动", logger.F("key", shortNodeKey(key)), logger.F("pid", bridge.Pid), logger.F("port", port))

		if err := waitPortReadyForProcess("127.0.0.1", port, cmd, 10*time.Second); err != nil {
			if stderrFile != nil {
				stderrFile.Close()
			}
			if content, readErr := os.ReadFile(stderrPath); readErr == nil && len(content) > 0 {
				log.Error("sing-box stderr", logger.F("output", string(content)))
			}
			bridge.Stopping = true
			m.stopBridgeProcess(bridge)
			bridge.Running = false
			bridge.Pid = 0
			bridge.LastError = err.Error()
			log.Error("sing-box 端口不可用，重试", logger.F("error", err), logger.F("attempt", attempt))
			lastErr = err
			time.Sleep(200 * time.Millisecond)
			continue
		}

		if stderrFile != nil {
			stderrFile.Close()
		}

		if socksURL, reused := m.registerBridge(key, bridge, pin); reused {
			log.Info("复用已就绪 sing-box 桥接", logger.F("key", shortNodeKey(key)), logger.F("socks_url", socksURL))
			bridge.Stopping = true
			m.stopBridgeProcess(bridge)
			return socksURL, key, nil
		}
		if m.isStopping() {
			bridge.Stopping = true
			m.stopBridgeProcess(bridge)
			return "", "", fmt.Errorf("sing-box 管理器正在关闭")
		}

		go m.watchBridge(bridge, key)
		return fmt.Sprintf("socks5://127.0.0.1:%d", port), key, nil
	}

	return "", "", fmt.Errorf("sing-box 启动失败（已重试 %d 次）: %w", maxRetries, lastErr)
}

func (m *SingBoxManager) launchLockFor(key string) *sync.Mutex {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.launchLocks == nil {
		m.launchLocks = make(map[string]*sync.Mutex)
	}
	lock, ok := m.launchLocks[key]
	if !ok || lock == nil {
		lock = &sync.Mutex{}
		m.launchLocks[key] = lock
	}
	return lock
}

func (m *SingBoxManager) isStopping() bool {
	m.mu.Lock()
	stopping := m.stopping
	m.mu.Unlock()
	return stopping
}

// StopAll 关闭所有 sing-box 桥接进程
func (m *SingBoxManager) StopAll() {
	if m.stopCh != nil {
		m.stopOnce.Do(func() { close(m.stopCh) })
	}
	m.mu.Lock()
	bridges := make([]*SingBoxBridge, 0, len(m.Bridges))
	for key, bridge := range m.Bridges {
		if bridge != nil {
			bridge.Stopping = true
			bridges = append(bridges, bridge)
		}
		delete(m.Bridges, key)
	}
	m.mu.Unlock()

	stopBridgeProcessesConcurrently(bridges, m.stopBridgeProcess)
}

// ReleaseBridge releases one long-lived owner reference. A bridge with no
// remaining references is reclaimed by the idle cleanup loop.
func (m *SingBoxManager) ReleaseBridge(key string) {
	m.releaseBridge(key, false)
}

// ReleaseProbeBridge releases one temporary probe reference and stops the
// process immediately when no long-lived user still references it.
func (m *SingBoxManager) ReleaseProbeBridge(key string) {
	m.releaseBridge(key, true)
}

func (m *SingBoxManager) releaseBridge(key string, immediate bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return
	}

	var stop *SingBoxBridge
	m.mu.Lock()
	bridge, ok := m.Bridges[key]
	if !ok || bridge == nil {
		m.mu.Unlock()
		return
	}
	if bridge.RefCount > 0 {
		bridge.RefCount--
	}
	bridge.LastUsedAt = time.Now()
	if immediate && bridge.RefCount == 0 && !bridge.Stopping {
		bridge.Stopping = true
		delete(m.Bridges, key)
		stop = bridge
	}
	m.mu.Unlock()

	if stop != nil {
		logger.New("SingBox").Info("立即回收临时 sing-box 桥接进程", logger.F("key", shortNodeKey(key)), logger.F("pid", stop.Pid))
		m.stopBridgeProcess(stop)
	}
}

func (m *SingBoxManager) tryReuseBridge(key string, pin bool) (string, bool) {
	var stale *SingBoxBridge

	m.mu.Lock()
	if bridge, ok := m.Bridges[key]; ok && bridge != nil {
		alive := bridge.Running && bridge.Cmd != nil && bridge.Cmd.Process != nil && bridge.Cmd.ProcessState == nil
		if alive && waitPortReady("127.0.0.1", bridge.Port, 800*time.Millisecond) == nil {
			if pin {
				bridge.RefCount++
			}
			bridge.LastUsedAt = time.Now()
			socksURL := fmt.Sprintf("socks5://127.0.0.1:%d", bridge.Port)
			m.mu.Unlock()
			return socksURL, true
		}

		bridge.Stopping = true
		stale = bridge
		delete(m.Bridges, key)
	}
	m.mu.Unlock()

	if stale != nil {
		m.stopBridgeProcess(stale)
	}
	return "", false
}

func (m *SingBoxManager) cleanupLoop() {
	ticker := time.NewTicker(singBoxBridgeCleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			m.recycleIdleBridges()
		case <-m.stopCh:
			return
		}
	}
}

func (m *SingBoxManager) recycleIdleBridges() {
	now := time.Now()
	stale := make([]*SingBoxBridge, 0)

	m.mu.Lock()
	for key, bridge := range m.Bridges {
		if bridge == nil {
			delete(m.Bridges, key)
			continue
		}
		if bridge.RefCount > 0 {
			continue
		}
		if bridge.Stopping || now.Sub(bridge.LastUsedAt) < singBoxBridgeIdleTTL {
			continue
		}
		bridge.Stopping = true
		stale = append(stale, bridge)
		delete(m.Bridges, key)
	}
	m.mu.Unlock()

	if len(stale) == 0 {
		return
	}
	log := logger.New("SingBox")
	for _, bridge := range stale {
		log.Info("回收空闲 sing-box 桥接进程", logger.F("key", shortNodeKey(bridge.NodeKey)), logger.F("pid", bridge.Pid))
		m.stopBridgeProcess(bridge)
	}
}

func (m *SingBoxManager) registerBridge(key string, bridge *SingBoxBridge, pinOption ...bool) (string, bool) {
	pin := len(pinOption) > 0 && pinOption[0]
	var duplicate *SingBoxBridge

	m.mu.Lock()
	if m.stopping {
		m.mu.Unlock()
		return "", false
	}
	if existing, ok := m.Bridges[key]; ok && existing != nil {
		if existing == bridge {
			m.mu.Unlock()
			return "", false
		}

		alive := existing.Running && existing.Cmd != nil && existing.Cmd.Process != nil && existing.Cmd.ProcessState == nil
		if alive && waitPortReady("127.0.0.1", existing.Port, 800*time.Millisecond) == nil {
			if pin {
				existing.RefCount++
			}
			duplicate = bridge
			socksURL := fmt.Sprintf("socks5://127.0.0.1:%d", existing.Port)
			m.mu.Unlock()
			if duplicate != nil {
				duplicate.Stopping = true
				m.stopBridgeProcess(duplicate)
			}
			return socksURL, true
		}

		existing.Stopping = true
		delete(m.Bridges, key)
		duplicate = existing
	}
	if pin {
		bridge.RefCount = 1
	}
	m.Bridges[key] = bridge
	m.mu.Unlock()

	if duplicate != nil {
		m.stopBridgeProcess(duplicate)
	}
	return "", false
}

func (m *SingBoxManager) watchBridge(bridge *SingBoxBridge, key string) {
	if bridge == nil || bridge.Cmd == nil {
		return
	}
	_ = bridge.Cmd.Wait()

	m.mu.Lock()
	if current, ok := m.Bridges[key]; ok && current == bridge {
		delete(m.Bridges, key)
	}
	bridge.Running = false
	stopping := bridge.Stopping
	m.mu.Unlock()

	if !stopping && m.OnBridgeDied != nil {
		m.OnBridgeDied(key, fmt.Errorf("sing-box 桥接进程意外退出"))
	}
}

func (m *SingBoxManager) stopBridgeProcess(bridge *SingBoxBridge) {
	if bridge == nil || bridge.Cmd == nil || bridge.Cmd.Process == nil {
		return
	}
	if err := stopProcessTree(bridge.Cmd); err != nil {
		logger.New("SingBox").Warn("sing-box 桥接进程停止失败", logger.F("pid", bridge.Pid), logger.F("error", err.Error()))
	}
}

func (m *SingBoxManager) resolveBinary() (string, error) {
	configPath := strings.TrimSpace(m.Config.Browser.SingBoxBinaryPath)
	if configPath != "" {
		resolved := resolveEnvPath(configPath, m.AppRoot)
		if resolved != "" {
			if _, err := os.Stat(resolved); err == nil {
				if err := fsutil.EnsureExecutable(resolved); err != nil {
					return "", fmt.Errorf("sing-box 文件不可执行: %s: %w", resolved, err)
				}
				return resolved, nil
			}
		}
	}
	if env := strings.TrimSpace(os.Getenv("SINGBOX_BINARY_PATH")); env != "" {
		if _, err := os.Stat(env); err == nil {
			if err := fsutil.EnsureExecutable(env); err != nil {
				return "", fmt.Errorf("sing-box 文件不可执行: %s: %w", env, err)
			}
			return env, nil
		}
	}

	binaryNames := []string{"sing-box"}
	if goruntime.GOOS == "windows" {
		binaryNames = []string{"sing-box.exe", "sing-box"}
	}
	platformDirs := runtimePlatformDirs()

	searchDirs := make([]string, 0, 4)
	if m.AppRoot != "" {
		for _, platformDir := range platformDirs {
			searchDirs = append(searchDirs, filepath.Join(m.AppRoot, "bin", platformDir))
		}
		searchDirs = append(searchDirs, filepath.Join(m.AppRoot, "bin"))
	}
	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		for _, platformDir := range platformDirs {
			searchDirs = append(searchDirs, filepath.Join(exeDir, "bin", platformDir))
		}
		searchDirs = append(searchDirs, filepath.Join(exeDir, "bin"))
	}

	for _, dir := range searchDirs {
		for _, name := range binaryNames {
			candidate := filepath.Join(dir, name)
			if _, err := os.Stat(candidate); err == nil {
				if err := fsutil.EnsureExecutable(candidate); err != nil {
					return "", fmt.Errorf("sing-box 文件不可执行: %s: %w", candidate, err)
				}
				return candidate, nil
			}
		}
	}

	for _, name := range binaryNames {
		if path, err := exec.LookPath(name); err == nil {
			if err := fsutil.EnsureExecutable(path); err != nil {
				return "", fmt.Errorf("sing-box 文件不可执行: %s: %w", path, err)
			}
			return path, nil
		}
	}

	return "", fmt.Errorf("未找到 sing-box 可执行文件。请将 sing-box 放到 bin/%s/ 或 bin/ 目录，或在配置中设置 SingBoxBinaryPath", platformDirs[0])
}

func (m *SingBoxManager) buildConfig(key string, outbound map[string]interface{}, frontOutbound map[string]interface{}, port int) (string, error) {
	baseDir := m.resolveWorkdir(key)
	if err := os.MkdirAll(baseDir, 0755); err != nil {
		return "", err
	}

	outbounds := []interface{}{outbound}
	if frontOutbound != nil {
		outbounds = append(outbounds, frontOutbound)
	}
	outbounds = append(outbounds, map[string]interface{}{
		"type": "direct",
		"tag":  "direct",
	})
	cfg := map[string]interface{}{
		"log": map[string]interface{}{
			"level":     "info",
			"output":    filepath.Join(baseDir, "singbox.log"),
			"timestamp": true,
		},
		"inbounds": []interface{}{
			map[string]interface{}{
				"type":        "socks",
				"tag":         "socks-in",
				"listen":      "127.0.0.1",
				"listen_port": port,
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

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}

	cfgPath := filepath.Join(baseDir, "singbox-config.json")
	if err := os.WriteFile(cfgPath, data, 0644); err != nil {
		return "", err
	}
	return cfgPath, nil
}

func buildSingBoxStandardOutbound(rawURL string, tag string) (map[string]interface{}, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("代理地址格式无效")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 {
		return nil, fmt.Errorf("代理地址缺少有效端口")
	}
	outbound := map[string]interface{}{
		"tag":         tag,
		"server":      u.Hostname(),
		"server_port": port,
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		outbound["type"] = "http"
		if strings.EqualFold(u.Scheme, "https") {
			outbound["tls"] = map[string]interface{}{"enabled": true, "server_name": u.Hostname()}
		}
	case "socks5", "socks":
		outbound["type"] = "socks"
	default:
		return nil, fmt.Errorf("不支持的标准代理协议: %s", u.Scheme)
	}
	if u.User != nil {
		outbound["username"] = u.User.Username()
		if password, ok := u.User.Password(); ok {
			outbound["password"] = password
		}
	}
	return outbound, nil
}

func (m *SingBoxManager) resolveWorkdir(key string) string {
	root := strings.TrimSpace(m.Config.Browser.UserDataRoot)
	if root == "" {
		root = "data"
	}
	if !filepath.IsAbs(root) {
		root = apppath.Resolve(m.AppRoot, root)
	}
	return filepath.Join(root, "_singbox", key)
}

package proxy

import (
	"ant-chrome/backend/internal/apppath"
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/fsutil"
	"ant-chrome/backend/internal/logger"
	"bytes"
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

	"gopkg.in/yaml.v3"
)

const (
	clashBridgeIdleTTL         = 45 * time.Second
	clashBridgeCleanupInterval = 15 * time.Second
)

type ClashBridge struct {
	NodeKey    string
	Port       int
	Cmd        *exec.Cmd
	Pid        int
	Running    bool
	LastError  string
	RefCount   int
	LastUsedAt time.Time
	Stopping   bool
}

type ClashBridgeManager struct {
	Config       *config.Config
	AppRoot      string
	Bridges      map[string]*ClashBridge
	launchLocks  map[string]*sync.Mutex
	OnBridgeDied func(key string, err error)
	mu           sync.Mutex
	stopCh       chan struct{}
	stopOnce     sync.Once
	stopping     bool
}

func NewClashBridgeManager(cfg *config.Config, appRoot string) *ClashBridgeManager {
	manager := &ClashBridgeManager{
		Config:      cfg,
		AppRoot:     appRoot,
		Bridges:     make(map[string]*ClashBridge),
		launchLocks: make(map[string]*sync.Mutex),
		stopCh:      make(chan struct{}),
	}
	go manager.cleanupLoop()
	return manager
}

func IsClashNativeProtocol(proxyConfig string) bool {
	l := strings.ToLower(strings.TrimSpace(proxyConfig))
	if l == "" {
		return false
	}
	if strings.HasPrefix(l, "clash://") {
		return true
	}
	return strings.Contains(l, "proxies:") || strings.Contains(l, "proxy:") || strings.Contains(l, "type:")
}

func RequiresClashBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) bool {
	src := strings.TrimSpace(proxyConfig)
	if proxyId != "" {
		for _, item := range proxies {
			if strings.EqualFold(item.ProxyId, proxyId) {
				src = strings.TrimSpace(item.ProxyConfig)
				break
			}
		}
	}
	return IsClashNativeProtocol(src)
}

func ValidateClashNativeConfig(proxyConfig string) error {
	_, _, err := parseClashBridgeNode(proxyConfig)
	return err
}

func (m *ClashBridgeManager) EnsureBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, error) {
	socksURL, _, err := m.ensureBridge(proxyConfig, proxies, proxyId, "", false)
	return socksURL, err
}

// EnsureProbeBridge creates a bridge for a short-lived probe. The returned
// release function must be called after the HTTP client is closed; unlike the
// legacy EnsureBridge path it does not leave the process in the idle cache.
func (m *ClashBridgeManager) EnsureProbeBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, func(), error) {
	socksURL, key, err := m.ensureBridge(proxyConfig, proxies, proxyId, "", true)
	if err != nil {
		return "", nil, err
	}
	return socksURL, func() { m.ReleaseProbeBridge(key) }, nil
}

func (m *ClashBridgeManager) AcquireBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string) (string, string, error) {
	return m.ensureBridge(proxyConfig, proxies, proxyId, "", true)
}

// AcquireChainedBridge configures the selected Mihomo node to dial through a
// standard front proxy. The selected node remains the fixed public exit.
func (m *ClashBridgeManager) AcquireChainedBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string) (string, string, error) {
	if strings.TrimSpace(frontUpstream) == "" {
		return "", "", fmt.Errorf("前置代理地址不能为空")
	}
	return m.ensureBridge(proxyConfig, proxies, proxyId, frontUpstream, true)
}

// BeginShutdown closes the admission gate before the application starts
// stopping processes. An in-flight probe can then no longer register a new
// mihomo after StopAll has taken its snapshot.
func (m *ClashBridgeManager) BeginShutdown() {
	m.mu.Lock()
	m.stopping = true
	m.mu.Unlock()
}

func (m *ClashBridgeManager) ReleaseBridge(key string) {
	m.releaseBridge(key, false)
}

// ReleaseProbeBridge releases one temporary probe reference and stops the
// process immediately when no long-lived browser reference still uses it.
func (m *ClashBridgeManager) ReleaseProbeBridge(key string) {
	m.releaseBridge(key, true)
}

func (m *ClashBridgeManager) releaseBridge(key string, immediate bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return
	}

	var stop *ClashBridge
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
		logger.New("Mihomo").Info("立即回收临时 mihomo 桥接进程", logger.F("key", shortNodeKey(key)), logger.F("pid", stop.Pid))
		m.stopBridgeProcess(stop)
	}
}

func (m *ClashBridgeManager) StopAll() {
	m.stopOnce.Do(func() {
		close(m.stopCh)
	})

	m.mu.Lock()
	bridges := make([]*ClashBridge, 0, len(m.Bridges))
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

func (m *ClashBridgeManager) ensureBridge(proxyConfig string, proxies []config.BrowserProxy, proxyId string, frontUpstream string, pin bool) (string, string, error) {
	log := logger.New("Mihomo")
	if m.isStopping() {
		return "", "", fmt.Errorf("mihomo 管理器正在关闭")
	}
	src := strings.TrimSpace(proxyConfig)
	dnsServers := ""
	if proxyId != "" {
		for _, item := range proxies {
			if strings.EqualFold(item.ProxyId, proxyId) {
				src = strings.TrimSpace(item.ProxyConfig)
				dnsServers = item.DnsServers
				break
			}
		}
	}
	if src == "" {
		return "", "", fmt.Errorf("未找到代理节点")
	}
	src = normalizeNodeScheme(src)
	if err := ValidateClashNativeConfig(src); err != nil {
		log.Error("mihomo 节点解析失败", logger.F("error", err))
		return "", "", err
	}

	key := computeNodeKey(src + "\x00" + dnsServers + "\x00chain:" + strings.TrimSpace(frontUpstream))
	if socksURL, reused := m.tryReuseBridge(key, pin); reused {
		log.Info("复用 mihomo 桥接", logger.F("key", shortNodeKey(key)), logger.F("socks_url", socksURL))
		return socksURL, key, nil
	}

	launchLock := m.launchLockFor(key)
	launchLock.Lock()
	defer launchLock.Unlock()
	if m.isStopping() {
		return "", "", fmt.Errorf("mihomo 管理器正在关闭")
	}

	if socksURL, reused := m.tryReuseBridge(key, pin); reused {
		log.Info("复用 mihomo 桥接", logger.F("key", shortNodeKey(key)), logger.F("socks_url", socksURL))
		return socksURL, key, nil
	}

	binaryPath, err := m.resolveBinary()
	if err != nil {
		log.Error("mihomo 不可用", logger.F("error", err))
		return "", "", err
	}

	const maxLaunchRetries = 3
	var lastErr error
	for attempt := 1; attempt <= maxLaunchRetries; attempt++ {
		reservation, err := reserveAvailablePort()
		if err != nil {
			log.Error("mihomo 端口分配失败", logger.F("error", err), logger.F("attempt", attempt))
			lastErr = err
			continue
		}
		port := reservation.Port
		cfgPath, err := m.buildRuntimeConfig(key, src, frontUpstream, port, dnsServers)
		if err != nil {
			reservation.Close()
			log.Error("mihomo 配置生成失败", logger.F("error", err))
			return "", "", err
		}

		cmd := exec.Command(binaryPath, "-f", cfgPath, "-d", filepath.Dir(cfgPath))
		prepareManagedProcess(cmd)
		hideWindow(cmd)
		cmd.Dir = filepath.Dir(cfgPath)
		outputPath := filepath.Join(filepath.Dir(cfgPath), "mihomo-stderr.log")
		outputFile, _ := os.Create(outputPath)
		if outputFile != nil {
			// Mihomo writes startup and configuration diagnostics to stdout on
			// several platforms. Capture both streams so a failed bridge never
			// leaves an empty diagnostic file.
			cmd.Stdout = outputFile
			cmd.Stderr = outputFile
		}

		if err := reservation.Close(); err != nil {
			if outputFile != nil {
				outputFile.Close()
			}
			log.Error("mihomo 端口释放失败", logger.F("error", err), logger.F("port", port), logger.F("attempt", attempt))
			lastErr = err
			continue
		}
		if err := cmd.Start(); err != nil {
			if outputFile != nil {
				outputFile.Close()
			}
			log.Error("mihomo 启动失败", logger.F("error", err), logger.F("attempt", attempt))
			lastErr = err
			continue
		}

		bridge := &ClashBridge{
			NodeKey:    key,
			Port:       port,
			Cmd:        cmd,
			Pid:        cmd.Process.Pid,
			Running:    true,
			LastUsedAt: time.Now(),
		}
		log.Info("mihomo 启动", logger.F("key", shortNodeKey(key)), logger.F("pid", bridge.Pid), logger.F("port", bridge.Port), logger.F("attempt", attempt))
		if err := waitPortReadyForProcess("127.0.0.1", port, cmd, 10*time.Second); err != nil {
			bridge.Stopping = true
			m.stopBridgeProcess(bridge)
			bridge.Running = false
			bridge.Pid = 0
			bridge.LastError = err.Error()
			if outputFile != nil {
				outputFile.Close()
			}
			if content, readErr := os.ReadFile(outputPath); readErr == nil && len(content) > 0 {
				log.Error("mihomo stderr", logger.F("output", string(content)))
			}
			log.Error("mihomo 端口不可用，重试", logger.F("key", shortNodeKey(key)), logger.F("error", err), logger.F("port", port), logger.F("attempt", attempt))
			lastErr = err
			time.Sleep(200 * time.Millisecond)
			continue
		}
		if outputFile != nil {
			outputFile.Close()
		}

		if socksURL, reused := m.registerBridge(key, bridge, pin); reused {
			log.Info("复用已就绪 mihomo 桥接", logger.F("key", shortNodeKey(key)), logger.F("socks_url", socksURL))
			bridge.Stopping = true
			m.stopBridgeProcess(bridge)
			return socksURL, key, nil
		}
		if m.isStopping() {
			bridge.Stopping = true
			m.stopBridgeProcess(bridge)
			return "", "", fmt.Errorf("mihomo 管理器正在关闭")
		}

		go m.watchBridge(bridge, key)
		return fmt.Sprintf("socks5://127.0.0.1:%d", port), key, nil
	}
	return "", "", fmt.Errorf("mihomo 启动失败（已重试 %d 次）: %w", maxLaunchRetries, lastErr)
}

func (m *ClashBridgeManager) launchLockFor(key string) *sync.Mutex {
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

func (m *ClashBridgeManager) isStopping() bool {
	m.mu.Lock()
	stopping := m.stopping
	m.mu.Unlock()
	return stopping
}

func (m *ClashBridgeManager) tryReuseBridge(key string, pin bool) (string, bool) {
	var stale *ClashBridge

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

func (m *ClashBridgeManager) registerBridge(key string, bridge *ClashBridge, pin bool) (string, bool) {
	var duplicate *ClashBridge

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
			existing.LastUsedAt = time.Now()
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
	bridge.LastUsedAt = time.Now()
	m.Bridges[key] = bridge
	m.mu.Unlock()

	if duplicate != nil {
		m.stopBridgeProcess(duplicate)
	}
	return "", false
}

func (m *ClashBridgeManager) watchBridge(bridge *ClashBridge, key string) {
	if bridge == nil || bridge.Cmd == nil {
		return
	}
	_ = bridge.Cmd.Wait()

	m.mu.Lock()
	wasCurrent := false
	if current, ok := m.Bridges[key]; ok && current == bridge {
		delete(m.Bridges, key)
		wasCurrent = true
	}
	bridge.Running = false
	stopping := bridge.Stopping
	m.mu.Unlock()

	if wasCurrent && !stopping && m.OnBridgeDied != nil {
		m.OnBridgeDied(key, fmt.Errorf("mihomo 桥接进程意外退出"))
	}
}

func (m *ClashBridgeManager) cleanupLoop() {
	ticker := time.NewTicker(clashBridgeCleanupInterval)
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

func (m *ClashBridgeManager) recycleIdleBridges() {
	now := time.Now()
	var stale []*ClashBridge

	m.mu.Lock()
	for key, bridge := range m.Bridges {
		if bridge == nil {
			delete(m.Bridges, key)
			continue
		}
		if bridge.RefCount > 0 {
			continue
		}
		if now.Sub(bridge.LastUsedAt) < clashBridgeIdleTTL {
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

	log := logger.New("Mihomo")
	for _, bridge := range stale {
		log.Info("回收空闲 mihomo 桥接进程", logger.F("key", shortNodeKey(bridge.NodeKey)), logger.F("pid", bridge.Pid))
		m.stopBridgeProcess(bridge)
	}
}

func (m *ClashBridgeManager) stopBridgeProcess(bridge *ClashBridge) {
	if bridge == nil || bridge.Cmd == nil || bridge.Cmd.Process == nil {
		return
	}
	if err := stopProcessTree(bridge.Cmd); err != nil {
		logger.New("Mihomo").Warn("mihomo 桥接进程停止失败", logger.F("pid", bridge.Pid), logger.F("error", err.Error()))
	}
}

func (m *ClashBridgeManager) resolveBinary() (string, error) {
	configPath := ""
	if m.Config != nil {
		configPath = strings.TrimSpace(m.Config.Browser.ClashBinaryPath)
	}
	if configPath != "" {
		resolved := resolveEnvPath(configPath, m.AppRoot)
		if resolved != "" {
			if _, err := os.Stat(resolved); err == nil {
				return ensureMihomoBinary(resolved)
			}
		}
	}
	for _, envName := range []string{"MIHOMO_BINARY_PATH", "CLASH_META_BINARY_PATH"} {
		env := strings.TrimSpace(os.Getenv(envName))
		if env == "" {
			continue
		}
		if _, err := os.Stat(env); err == nil {
			return ensureMihomoBinary(env)
		}
	}

	binaryNames := []string{"mihomo", "clash-meta"}
	if goruntime.GOOS == "windows" {
		binaryNames = []string{"mihomo.exe", "clash-meta.exe", "mihomo", "clash-meta"}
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
				return ensureMihomoBinary(candidate)
			}
		}
	}

	for _, name := range binaryNames {
		if path, err := exec.LookPath(name); err == nil {
			return ensureMihomoBinary(path)
		}
	}

	return "", fmt.Errorf("未找到 mihomo/Clash.Meta 可执行文件。请将 mihomo 放到 bin/%s/ 或 bin/ 目录，或在配置中设置 ClashBinaryPath", platformDirs[0])
}

func ensureMihomoBinary(path string) (string, error) {
	if err := fsutil.EnsureExecutable(path); err != nil {
		return "", fmt.Errorf("mihomo 文件不可执行: %s: %w", path, err)
	}
	if err := verifyMihomoCompatibleBinary(path); err != nil {
		return "", err
	}
	return path, nil
}

func verifyMihomoCompatibleBinary(path string) error {
	cmd := exec.Command(path, "-v")
	prepareManagedProcess(cmd)
	hideWindow(cmd)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("mihomo 版本检测启动失败: %s: %w", path, err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	select {
	case err := <-done:
		return validateMihomoVersionOutput(path, strings.TrimSpace(output.String()), err)
	case <-timer.C:
		// Do not let a context timeout kill only the parent and leave a
		// version-check child behind. stopProcessTree uses taskkill /T on
		// Windows and the isolated process group on Linux/macOS.
		_ = stopProcessTree(cmd)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			// The normal shutdown path will scan bundled runtimes again. Never
			// block all future probes behind a broken version command.
		}
		return fmt.Errorf("mihomo 版本检测超时: %s", path)
	}
}

func validateMihomoVersionOutput(path, text string, err error) error {
	if isMihomoVersionText(text) {
		return nil
	}
	if err != nil && text == "" {
		return fmt.Errorf("mihomo 版本检测失败: %s: %w", path, err)
	}
	return fmt.Errorf("不是 mihomo/Clash.Meta 兼容内核: %s: %s", path, binaryVersionSnippet(text))
}

func isMihomoVersionText(text string) bool {
	lower := strings.ToLower(strings.TrimSpace(text))
	return strings.Contains(lower, "mihomo") ||
		strings.Contains(lower, "clash.meta") ||
		strings.Contains(lower, "clash meta")
}

func binaryVersionSnippet(text string) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r", " "))
	text = strings.ReplaceAll(text, "\n", " ")
	if text == "" {
		return "版本输出为空"
	}
	if len(text) > 160 {
		return text[:160] + "..."
	}
	return text
}

func (m *ClashBridgeManager) buildRuntimeConfig(key string, src string, frontUpstream string, port int, dnsServers string) (string, error) {
	baseDir := m.resolveWorkdir(key)
	if err := os.MkdirAll(baseDir, 0755); err != nil {
		return "", err
	}

	cfg, err := buildClashBridgeConfig(src, frontUpstream, port, dnsServers)
	if err != nil {
		return "", err
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return "", err
	}

	cfgPath := filepath.Join(baseDir, "mihomo-config.yaml")
	if err := os.WriteFile(cfgPath, data, 0644); err != nil {
		return "", err
	}
	return cfgPath, nil
}

func (m *ClashBridgeManager) resolveWorkdir(key string) string {
	root := "data"
	if m.Config != nil {
		root = strings.TrimSpace(m.Config.Browser.UserDataRoot)
	}
	if root == "" {
		root = "data"
	}
	if !filepath.IsAbs(root) {
		root = apppath.Resolve(m.AppRoot, root)
	}
	return filepath.Join(root, "_mihomo", key)
}

func buildClashBridgeConfig(src string, frontUpstream string, port int, dnsServers string) (map[string]interface{}, error) {
	node, root, err := parseClashBridgeNode(src)
	if err != nil {
		return nil, err
	}

	proxyName := strings.TrimSpace(getMapString(node, "name"))
	if proxyName == "" {
		proxyName = "TRACE-PROXY"
		node["name"] = proxyName
	}
	proxyNodes := []interface{}{node}
	if strings.TrimSpace(frontUpstream) != "" {
		frontNode, err := buildClashStandardProxyNode(frontUpstream, "TRACE-FRONT")
		if err != nil {
			return nil, fmt.Errorf("前置代理无法用于链式代理: %w", err)
		}
		nodeType := strings.ToLower(strings.TrimSpace(getMapString(node, "type")))
		frontType := strings.ToLower(strings.TrimSpace(getMapString(frontNode, "type")))
		if frontType == "http" && (nodeType == "hysteria" || nodeType == "hysteria2" || nodeType == "tuic" || nodeType == "wireguard") {
			return nil, fmt.Errorf("HTTP/HTTPS 前置代理不支持需要 UDP 的 %s 最终节点，请改用 SOCKS5 前置节点", nodeType)
		}
		proxyName = "TRACE-EXIT"
		node["name"] = proxyName
		node["dialer-proxy"] = "TRACE-FRONT"
		proxyNodes = []interface{}{frontNode, node}
	}

	groupName := "TRACE-SELECT"
	cfg := map[string]interface{}{
		"mixed-port":      port,
		"allow-lan":       false,
		"bind-address":    "127.0.0.1",
		"mode":            "rule",
		"log-level":       "info",
		"unified-delay":   true,
		"tcp-concurrent":  true,
		"ipv6":            true,
		"geo-auto-update": false,
		"profile": map[string]interface{}{
			"store-selected": false,
			"store-fake-ip":  false,
		},
		"proxies": proxyNodes,
		"proxy-groups": []interface{}{
			map[string]interface{}{
				"name":    groupName,
				"type":    "select",
				"proxies": []interface{}{proxyName},
			},
		},
		"rules": []interface{}{
			fmt.Sprintf("MATCH,%s", groupName),
		},
	}

	if dns := parseClashDNSConfig(dnsServers); dns != nil {
		cfg["dns"] = sanitizeClashBridgeDNSConfig(dns)
	} else if root != nil {
		if dnsRaw, ok := root["dns"]; ok && dnsRaw != nil {
			cfg["dns"] = sanitizeClashBridgeDNSConfig(dnsRaw)
		}
	}

	return cfg, nil
}

func buildClashStandardProxyNode(rawURL string, name string) (map[string]interface{}, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("代理地址格式无效")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 {
		return nil, fmt.Errorf("代理地址缺少有效端口")
	}
	node := map[string]interface{}{
		"name":   name,
		"server": u.Hostname(),
		"port":   port,
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		node["type"] = "http"
		if strings.EqualFold(u.Scheme, "https") {
			node["tls"] = true
			node["sni"] = u.Hostname()
		}
	case "socks5", "socks":
		node["type"] = "socks5"
	default:
		return nil, fmt.Errorf("不支持的标准代理协议: %s", u.Scheme)
	}
	if u.User != nil {
		if username := u.User.Username(); username != "" {
			node["username"] = username
		}
		if password, ok := u.User.Password(); ok && password != "" {
			node["password"] = password
		}
	}
	return node, nil
}

func parseClashBridgeNode(src string) (map[string]interface{}, map[string]interface{}, error) {
	data := strings.TrimSpace(src)
	if strings.HasPrefix(strings.ToLower(data), "clash://") {
		raw := data[len("clash://"):]
		raw, _ = urlQueryUnescape(raw)
		decoded, err := decodeBase64String(raw)
		if err != nil {
			return nil, nil, err
		}
		data = string(decoded)
	}

	var payload interface{}
	if err := yaml.Unmarshal([]byte(data), &payload); err != nil {
		return nil, nil, fmt.Errorf("Clash YAML 解析失败: %w", err)
	}
	payload = normalizeClashYAMLValue(payload)

	root := toStringMap(payload)
	node := pickClashNode(payload)
	if node == nil {
		return nil, root, fmt.Errorf("Clash 节点解析失败")
	}
	node = normalizeClashYAMLValue(node).(map[string]interface{})

	nodeType := strings.ToLower(strings.TrimSpace(getMapString(node, "type")))
	if nodeType == "" {
		return nil, root, fmt.Errorf("Clash 节点缺少 type 字段")
	}
	if getMapString(node, "server") == "" && nodeType != "direct" {
		return nil, root, fmt.Errorf("Clash 节点缺少 server 字段")
	}
	if getMapInt(node, "port") == 0 && nodeType != "direct" {
		return nil, root, fmt.Errorf("Clash 节点缺少 port 字段")
	}
	return node, root, nil
}

func parseClashDNSConfig(raw string) interface{} {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	var payload interface{}
	if err := yaml.Unmarshal([]byte(raw), &payload); err != nil {
		return nil
	}
	payload = normalizeClashYAMLValue(payload)
	if m := toStringMap(payload); m != nil {
		if dnsRaw, ok := m["dns"]; ok && dnsRaw != nil {
			return normalizeClashYAMLValue(dnsRaw)
		}
		return m
	}
	return nil
}

// sanitizeClashBridgeDNSConfig keeps the imported DNS endpoints but removes
// geodata-backed matching that is unnecessary for a one-node bridge. Without
// this, every per-node Mihomo home directory downloads its own geoip.metadb
// before opening the local port, making healthy nodes fail the 10-second
// startup check in bulk probes.
func sanitizeClashBridgeDNSConfig(input interface{}) interface{} {
	normalized := normalizeClashYAMLValue(input)
	dns := toStringMap(normalized)
	if dns == nil {
		return normalized
	}

	// A bridge owns only the HTTP/SOCKS listener on its reserved port. The
	// imported DNS `listen` address belongs to the user's long-lived Clash
	// runtime; copying it into every probe makes all bridges compete for one
	// fixed UDP/TCP port (the installed app was repeatedly logging 5335 bind
	// failures while accumulating mihomo processes).
	delete(dns, "listen")

	if fallback, ok := dns["fallback"].([]interface{}); ok && len(fallback) > 0 {
		filter := toStringMap(dns["fallback-filter"])
		if filter == nil {
			filter = make(map[string]interface{})
		}
		filter["geoip"] = false
		delete(filter, "geoip-code")
		delete(filter, "geosite")
		dns["fallback-filter"] = filter
	}

	for _, key := range []string{"nameserver-policy", "proxy-server-nameserver-policy"} {
		policy := toStringMap(dns[key])
		if policy == nil {
			continue
		}
		for matcher := range policy {
			lower := strings.ToLower(strings.TrimSpace(matcher))
			if strings.Contains(lower, "geosite:") || strings.Contains(lower, "geoip:") || strings.Contains(lower, "rule-set:") {
				delete(policy, matcher)
			}
		}
		if len(policy) == 0 {
			delete(dns, key)
		} else {
			dns[key] = policy
		}
	}

	if filters, ok := dns["fake-ip-filter"].([]interface{}); ok {
		filtered := make([]interface{}, 0, len(filters))
		for _, item := range filters {
			lower := strings.ToLower(strings.TrimSpace(fmt.Sprint(item)))
			if strings.HasPrefix(lower, "geosite:") || strings.HasPrefix(lower, "geoip:") || strings.HasPrefix(lower, "rule-set:") {
				continue
			}
			filtered = append(filtered, item)
		}
		dns["fake-ip-filter"] = filtered
	}

	return dns
}

func normalizeClashYAMLValue(input interface{}) interface{} {
	switch v := input.(type) {
	case map[string]interface{}:
		out := make(map[string]interface{}, len(v))
		for key, value := range v {
			out[key] = normalizeClashYAMLValue(value)
		}
		return out
	case map[interface{}]interface{}:
		out := make(map[string]interface{}, len(v))
		for key, value := range v {
			out[fmt.Sprint(key)] = normalizeClashYAMLValue(value)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(v))
		for i, value := range v {
			out[i] = normalizeClashYAMLValue(value)
		}
		return out
	default:
		return input
	}
}

func urlQueryUnescape(raw string) (string, error) {
	if strings.Contains(raw, "%") {
		if decoded, err := url.QueryUnescape(raw); err == nil {
			return decoded, nil
		}
	}
	return raw, nil
}

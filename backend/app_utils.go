package backend

import (
	"trace-browser/backend/internal/apppath"
	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/logger"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	browserProxySnapshotPath       = "data/proxies.yaml"
	legacyBrowserProxySnapshotPath = "proxies.yaml"
	browserProxyStoreMarkerPath    = "data/proxy-store.initialized"
)

// ============================================================================
// 工具函数
// ============================================================================

// resolveAppPath 将相对路径解析为绝对路径（基于 appRoot）。
// 如果传入的已经是绝对路径则直接返回。
func (a *App) resolveAppPath(p string) string {
	return apppath.Resolve(a.appRoot, p)
}

func generateUUID() string {
	return uuid.NewString()
}

func shortKeyPrefix(key string) string {
	key = strings.TrimSpace(key)
	if len(key) <= 8 {
		return key
	}
	return key[:8]
}

func (a *App) profileOperationLock(profileId string) *sync.Mutex {
	profileId = strings.TrimSpace(profileId)
	a.profileOpMu.Lock()
	defer a.profileOpMu.Unlock()

	if a.profileOpLocks == nil {
		a.profileOpLocks = make(map[string]*sync.Mutex)
	}
	lock, ok := a.profileOpLocks[profileId]
	if !ok || lock == nil {
		lock = &sync.Mutex{}
		a.profileOpLocks[profileId] = lock
	}
	return lock
}

type portReservation struct {
	Port     int
	listener net.Listener
}

func (r *portReservation) Close() error {
	if r == nil || r.listener == nil {
		return nil
	}
	err := r.listener.Close()
	r.listener = nil
	return err
}

func reserveAvailablePort() (*portReservation, error) {
	return reserveAvailablePortWithRetry(10)
}

func reserveAvailablePortWithRetry(maxRetries int) (*portReservation, error) {
	for i := 0; i < maxRetries; i++ {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			continue
		}
		tcpAddr, ok := listener.Addr().(*net.TCPAddr)
		if !ok || tcpAddr.Port == 0 {
			listener.Close()
			continue
		}
		return &portReservation{Port: tcpAddr.Port, listener: listener}, nil
	}
	return nil, fmt.Errorf("无法保留可用端口，已重试 %d 次", maxRetries)
}

func nextAvailablePort() (int, error) {
	reservation, err := reserveAvailablePort()
	if err != nil {
		return 0, err
	}
	port := reservation.Port
	return port, reservation.Close()
}

// ============================================================================
// 内核初始化
// ============================================================================

func (a *App) ensureDefaultCores() {
	log := logger.New("Browser")

	// 扫描 chrome/ 目录，无论配置是否已有内核都执行一次，确保新增子目录被发现
	detected := a.scanChromeDir("chrome")
	if a.browserMgr != nil && a.browserMgr.CoreDAO != nil {
		existing, err := a.browserMgr.CoreDAO.List()
		if err != nil {
			log.Error("读取内核表失败", logger.F("error", err.Error()))
			return
		}
		existingByPath := make(map[string]struct{}, len(existing))
		for _, core := range existing {
			existingByPath[core.CorePath] = struct{}{}
		}
		changed := false
		for i, core := range detected {
			if _, ok := existingByPath[core.CorePath]; ok {
				continue
			}
			if len(existing) > 0 || i > 0 {
				core.IsDefault = false
			}
			if err := a.browserMgr.CoreDAO.Upsert(core); err != nil {
				log.Error("自动注册内核失败", logger.F("path", core.CorePath), logger.F("error", err.Error()))
				continue
			}
			existing = append(existing, core)
			existingByPath[core.CorePath] = struct{}{}
			changed = true
			log.Info("发现新内核，已注册", logger.F("path", core.CorePath))
		}
		if changed {
			a.config.Browser.Cores = a.browserMgr.ListCores()
		}
		return
	}

	if len(a.config.Browser.Cores) == 0 {
		// 配置为空：直接用扫描结果，或兜底写一个占位
		if len(detected) > 0 {
			a.config.Browser.Cores = detected
		} else {
			a.config.Browser.Cores = []browser.Core{}
		}
		if err := a.config.Save(a.resolveAppPath("config.yaml")); err != nil {
			log.Error("内核配置初始化失败", logger.F("error", err))
			return
		}
		log.Info("内核配置初始化完成", logger.F("count", len(a.config.Browser.Cores)))
		return
	}

	// 配置已有内核：将扫描到的新目录追加进去（不覆盖已有的）
	changed := false
	for _, newCore := range detected {
		exists := false
		for _, existing := range a.config.Browser.Cores {
			if existing.CorePath == newCore.CorePath {
				exists = true
				break
			}
		}
		if !exists {
			a.config.Browser.Cores = append(a.config.Browser.Cores, newCore)
			log.Info("发现新内核，已注册", logger.F("path", newCore.CorePath))
			changed = true
		}
	}
	if changed {
		if err := a.config.Save(a.resolveAppPath("config.yaml")); err != nil {
			log.Error("新内核注册保存失败", logger.F("error", err))
		}
	}
}

func (a *App) autoDetectCores() {
	log := logger.New("Browser")
	// ensureDefaultCores 已完成扫描注册，这里只做路径有效性日志。
	// SQLite 模式下以内核表为准，避免与 config.yaml 历史条目不一致。
	cores := a.config.Browser.Cores
	if a.browserMgr != nil {
		cores = a.browserMgr.ListCores()
	}
	for _, core := range cores {
		result := a.browserMgr.ValidateCorePath(core.CorePath)
		if result.Valid {
			log.Debug("内核路径有效", logger.F("core_id", core.CoreId), logger.F("path", core.CorePath))
		} else {
			log.Warn("内核路径无效", logger.F("core_id", core.CoreId), logger.F("path", core.CorePath), logger.F("message", result.Message))
		}
	}
}

// scanChromeDir 扫描指定目录，将包含浏览器可执行文件的子文件夹识别为内核。
// 如果目录本身包含可执行文件（旧版单内核结构），则直接返回该目录作为内核。
func (a *App) scanChromeDir(chromeRoot string) []browser.Core {
	log := logger.New("Browser")

	baseDir := a.resolveAppPath(chromeRoot)

	if _, err := os.Stat(baseDir); os.IsNotExist(err) {
		return nil
	}

	// 如果根目录本身就有浏览器可执行文件，视为单内核结构
	if _, _, ok := browser.FindCoreExecutable(baseDir); ok {
		return []browser.Core{
			{
				CoreId:    "default",
				CoreName:  "默认内核",
				CorePath:  chromeRoot,
				IsDefault: true,
			},
		}
	}

	// 扫描子文件夹
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		log.Warn("扫描 chrome 目录失败", logger.F("path", baseDir), logger.F("error", err.Error()))
		return nil
	}

	var cores []browser.Core
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		subPath := filepath.Join(chromeRoot, entry.Name())
		absCoreDir := filepath.Join(baseDir, entry.Name())
		if _, _, ok := browser.FindCoreExecutable(absCoreDir); !ok {
			continue // 没有浏览器可执行文件，跳过
		}
		isDefault := len(cores) == 0
		cores = append(cores, browser.Core{
			CoreId:    fmt.Sprintf("core-%s", entry.Name()),
			CoreName:  fmt.Sprintf("Chrome %s", entry.Name()),
			CorePath:  subPath,
			IsDefault: isDefault,
		})
		log.Debug("发现内核", logger.F("name", entry.Name()), logger.F("path", subPath))
	}
	return cores
}

// ============================================================================
// 代理数据加载
// ============================================================================

func normalizeBuiltinProxyNames(proxies []browser.Proxy) []browser.Proxy {
	for i := range proxies {
		if strings.EqualFold(strings.TrimSpace(proxies[i].ProxyId), "__local__") && strings.TrimSpace(proxies[i].ProxyName) == "本地代理" {
			proxies[i].ProxyName = "应用代理"
		}
	}
	return proxies
}

func defaultBrowserProxies() []browser.Proxy {
	return []browser.Proxy{
		{ProxyId: "__direct__", ProxyName: "直连（不走代理）", ProxyConfig: "direct://"},
		{ProxyId: "__local__", ProxyName: "应用代理", ProxyConfig: "http://127.0.0.1:7890"},
	}
}

func (a *App) browserProxyStoreInitialized() bool {
	if a == nil {
		return false
	}
	_, err := os.Stat(a.resolveAppPath(browserProxyStoreMarkerPath))
	return err == nil
}

// loadBrowserProxySnapshot prefers the data-directory snapshot because the
// installer preserves data/ across upgrades and optional uninstalls. The root
// snapshot remains a compatibility/backup mirror for older releases.
func (a *App) loadBrowserProxySnapshot() ([]browser.Proxy, bool, error) {
	if a == nil {
		return nil, false, nil
	}
	var firstErr error
	for _, relativePath := range []string{browserProxySnapshotPath, legacyBrowserProxySnapshotPath} {
		path := a.resolveAppPath(relativePath)
		if _, err := os.Stat(path); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		items, err := config.LoadProxies(path)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		return items, true, nil
	}
	return nil, false, firstErr
}

// persistBrowserProxySnapshot mirrors SQLite's authoritative structural state
// outside the database. This prevents an empty/recreated database from
// importing deleted subscriptions from legacy config.yaml on a later upgrade.
func (a *App) persistBrowserProxySnapshot(proxies []browser.Proxy) error {
	if a == nil {
		return fmt.Errorf("应用未初始化")
	}
	a.proxySnapshotMu.Lock()
	defer a.proxySnapshotMu.Unlock()

	snapshot := append([]browser.Proxy{}, proxies...)
	if err := config.SaveProxies(a.resolveAppPath(browserProxySnapshotPath), snapshot); err != nil {
		return fmt.Errorf("保存代理持久快照失败: %w", err)
	}
	// Keep the legacy root snapshot current for backups and old-version
	// compatibility. The data snapshot above remains authoritative.
	if err := config.SaveProxies(a.resolveAppPath(legacyBrowserProxySnapshotPath), snapshot); err != nil {
		logger.New("Browser").Warn("同步兼容代理快照失败", logger.F("error", err.Error()))
	}
	markerPath := a.resolveAppPath(browserProxyStoreMarkerPath)
	if err := os.MkdirAll(filepath.Dir(markerPath), 0755); err != nil {
		return fmt.Errorf("创建代理存储标记目录失败: %w", err)
	}
	marker := fmt.Sprintf("initialized_at: %s\nversion: %s\n", time.Now().Format(time.RFC3339), strings.TrimSpace(a.version))
	if err := os.WriteFile(markerPath, []byte(marker), 0644); err != nil {
		return fmt.Errorf("保存代理存储标记失败: %w", err)
	}
	return nil
}

// loadProxies 启动时加载代理数据。
// 优先从 ProxyDAO（SQLite）读取；若 DAO 未注入则降级到升级保留快照，
// 仅在代理存储从未初始化时允许读取 config.yaml 的旧数据。
func (a *App) loadProxies() {
	log := logger.New("Browser")

	builtins := defaultBrowserProxies()

	ensureBuiltins := func(list []browser.Proxy) []browser.Proxy {
		for _, b := range builtins {
			found := false
			for _, p := range list {
				if p.ProxyId == b.ProxyId {
					found = true
					break
				}
			}
			if !found {
				list = append([]browser.Proxy{b}, list...)
			}
		}
		return normalizeBuiltinProxyNames(list)
	}

	// 优先从 SQLite 读取
	if a.browserMgr.ProxyDAO != nil {
		list, err := a.browserMgr.ProxyDAO.List()
		if err != nil {
			log.Error("从数据库读取代理失败", logger.F("error", err.Error()))
		} else if len(list) > 0 {
			a.config.Browser.Proxies = normalizeBuiltinProxyNames(list)
			if err := a.persistBrowserProxySnapshot(a.config.Browser.Proxies); err != nil {
				log.Warn("同步数据库代理持久快照失败", logger.F("error", err.Error()))
			}
			log.Info("代理数据从数据库加载完成", logger.F("count", len(list)))
			return
		}
	}

	// 降级：优先从升级保留的 data/proxies.yaml 加载，再兼容旧文件。
	loaded, found, err := a.loadBrowserProxySnapshot()
	if err != nil {
		log.Warn("读取代理持久快照失败", logger.F("error", err.Error()))
	}
	if found {
		proxies := normalizeBuiltinProxyNames(ensureBuiltins(loaded))
		a.config.Browser.Proxies = proxies
		log.Info("代理数据从持久快照加载完成", logger.F("count", len(proxies)))
		return
	}
	if a.browserProxyStoreInitialized() {
		proxies := normalizeBuiltinProxyNames(defaultBrowserProxies())
		a.config.Browser.Proxies = proxies
		log.Warn("代理存储已初始化但数据库和快照为空，跳过旧配置并恢复内置代理")
		return
	}

	// 最终降级：使用 config.yaml 中的数据
	proxies := normalizeBuiltinProxyNames(ensureBuiltins(a.config.Browser.Proxies))
	a.config.Browser.Proxies = proxies
	log.Info("代理数据使用 config.yaml 默认值", logger.F("count", len(proxies)))
}

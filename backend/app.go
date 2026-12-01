package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"trace-browser/backend/internal/apppath"
	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/cloudsync"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/database"
	"trace-browser/backend/internal/launchcode"
	"trace-browser/backend/internal/logger"
	"trace-browser/backend/internal/platform"
	"trace-browser/backend/internal/proxy"
	"trace-browser/backend/internal/rpa"
	"trace-browser/backend/internal/rpa/authorization"
)

type quitMode uint8

const (
	quitModeFull quitMode = iota
	quitModeAppOnly
)

// App 应用结构体
type App struct {
	ctx                         context.Context
	config                      *config.Config
	configReloadMu              sync.Mutex
	configReloadPath            string
	configReloadMod             time.Time
	configReloadSize            int64
	configReloadCheck           time.Time
	db                          *database.DB
	interceptor                 *logger.MethodInterceptor
	browserMgr                  *browser.Manager
	rpaDAO                      *rpa.SQLiteDAO
	rpaAISanitizeOnce           sync.Once
	rpaAISanitizeErr            error
	xrayMgr                     *proxy.XrayManager
	clashBridgeMgr              *proxy.ClashBridgeManager
	singboxMgr                  *proxy.SingBoxManager
	proxyRouteDAO               browser.ProxyRouteDAO
	proxySourcePolicyDAO        browser.ProxySourcePolicyDAO
	proxyQuarantineDAO          browser.ProxyQuarantineDAO
	proxyMaintenanceConfigDAO   browser.ProxyMaintenanceConfigDAO
	proxyChainService           *ProxyChainService
	proxyProbeService           *ProxyProbeService
	proxyAvailabilityMu         sync.Mutex
	proxyAvailability           *proxyAvailabilityService
	proxyMaintenanceCoordinator *ProxyMaintenanceCoordinator
	proxySourceMutationMu       sync.Mutex
	proxySnapshotMu             sync.Mutex
	manualProxyHealthMu         sync.Mutex
	manualProxyHealthActive     map[string]string
	manualIPHealthCacheMu       sync.Mutex
	manualIPHealthCache         map[string]manualIPHealthCacheEntry
	launchCodeSvc               *launchcode.LaunchCodeService
	launchServer                *launchcode.LaunchServer
	profileDragTransport        profileDragTransport
	rpaScheduler                *rpaScheduler
	rpaAssistant                *rpaAssistantRuntime
	rpaTrialPermits             *authorization.TrialPermitService
	rpaDesignerRunEffects       *rpaDesignerRunEffects
	cloudSync                   *cloudsync.Manager
	platformRuntime             platform.Runtime
	protoEventMu                sync.RWMutex
	protoEventSink              func(eventName string, payload []byte)
	appRoot                     string
	version                     string
	localDataReady              chan struct{}
	localDataReadyOnce          sync.Once
	startupReady                chan struct{}
	startupReadyOnce            sync.Once
	updateRuntimeMu             sync.Mutex
	updateCheckMu               sync.Mutex
	updateDownloadMu            sync.Mutex
	updateRuntime               *wailsUpdateRuntime
	portableUpdateMu            sync.Mutex
	portableUpdatePayload       string
	instanceMarkerMu            sync.Mutex
	instanceMarkers             map[string]int
	coreDownloadMu              sync.Mutex
	coreDownloadCancel          context.CancelFunc
	coreDownloadSeq             uint64
	deepLinkMu                  sync.Mutex
	pendingDeepLink             *ProfileTransferDeepLink

	forceQuit                bool       // 强制退出标志，用于跳过 OnBeforeClose 的拦截
	quitMode                 quitMode   // 退出模式：全量退出 / 仅退出应用
	maintenanceMu            sync.Mutex // 维护类操作（初始化/导入/导出）互斥锁
	profileOpMu              sync.Mutex
	profileOpLocks           map[string]*sync.Mutex
	browserPageMonitorMu     sync.Mutex
	browserPageMonitors      map[string]browserPageMonitorState
	browserPageMonitorSeq    atomic.Int64
	bridgeMu                 sync.Mutex
	xrayBridgeRefs           map[string]string
	clashBridgeRefs          map[string]string
	singboxBridgeRefs        map[string]string
	switchBridgeRefs         map[string]*switchingProxyBridge
	proxyRouteBridgeRefs     map[string]*proxyRoutingBridge
	authProxyBridgeRefs      map[string]*authenticatedProxyBridge
	windowSyncMu             sync.Mutex
	windowSyncState          *WindowSyncState
	windowSyncLayout         WindowSyncLayoutSettings
	windowSyncCancel         chan struct{}
	windowSyncSeq            int
	windowSyncInputEpoch     uint64
	windowSyncFollowerMu     sync.Mutex
	windowSyncFollowers      map[string]*windowSyncFollower
	windowSyncToolbar        windowSyncToolbarController
	windowSyncToolbarMu      sync.RWMutex
	windowSyncToolbarAdapter WindowSyncToolbarAdapter
	windowSyncPromptMu       sync.RWMutex
	windowSyncPromptAdapter  WindowSyncPromptAdapter
	rpaDesignerWindowMu      sync.RWMutex
	rpaDesignerWindowAdapter RpaDesignerWindowAdapter
	windowSyncUpdateMu       sync.Mutex
	windowSyncStateEmitTimer *time.Timer
	windowSyncToolbarTimer   *time.Timer
	windowSyncPendingState   *WindowSyncState
	windowSyncPendingToolbar *WindowSyncState
	windowSyncThrottleMu     sync.Mutex
	windowSyncDispatchMu     sync.Mutex
	windowSyncThrottleTimers map[string]*windowSyncPendingEvent
	windowSyncLastMouseMoves map[string]windowSyncEvent
	windowSyncDispatchFails  map[int]time.Time
	windowSyncEventsTotal    atomic.Int64
	windowSyncDispatchTotal  atomic.Int64
	profilesDataVersion      atomic.Int64
	groupsDataVersion        atomic.Int64
	proxiesDataVersion       atomic.Int64
	coresDataVersion         atomic.Int64
	extensionsDataVersion    atomic.Int64
	defaultsDataVersion      atomic.Int64
	settingsDataVersion      atomic.Int64
	cookiesDataVersion       atomic.Int64
	snapshotsDataVersion     atomic.Int64
	logsDataVersion          atomic.Int64
	extensionAutoSyncMu      sync.Mutex
	extensionAutoSyncBlocked map[string]struct{}
	stopServicesOnce         sync.Once
	finalizeOnce             sync.Once
	startupMu                sync.Mutex
	startupStarted           bool
}

// NewApp 创建新的应用实例
func NewApp(appRoot string, appVersion ...string) *App {
	version := ""
	if len(appVersion) > 0 {
		version = strings.TrimSpace(appVersion[0])
	}
	return &App{
		appRoot:                 strings.TrimSpace(appRoot),
		version:                 version,
		platformRuntime:         platform.DefaultRuntime(),
		profileOpLocks:          make(map[string]*sync.Mutex),
		browserPageMonitors:     make(map[string]browserPageMonitorState),
		xrayBridgeRefs:          make(map[string]string),
		clashBridgeRefs:         make(map[string]string),
		singboxBridgeRefs:       make(map[string]string),
		switchBridgeRefs:        make(map[string]*switchingProxyBridge),
		proxyRouteBridgeRefs:    make(map[string]*proxyRoutingBridge),
		authProxyBridgeRefs:     make(map[string]*authenticatedProxyBridge),
		manualProxyHealthActive: make(map[string]string),
		manualIPHealthCache:     make(map[string]manualIPHealthCacheEntry),
		localDataReady:          make(chan struct{}),
		startupReady:            make(chan struct{}),
		rpaTrialPermits:         authorization.NewTrialPermitService(),
	}
}

func (a *App) appName() string {
	if a.config != nil {
		if name := strings.TrimSpace(a.config.App.Name); name != "" {
			return name
		}
	}
	return "Trace Browser"
}

func (a *App) appVersion() string {
	version := strings.TrimSpace(a.version)
	if version == "" {
		return "dev"
	}
	return version
}

func (a *App) appRuntime() platform.Runtime {
	if a != nil && a.platformRuntime != nil {
		return a.platformRuntime
	}
	return platform.DefaultRuntime()
}

func (a *App) useRuntime(runtime platform.Runtime) {
	if a == nil || runtime == nil {
		return
	}
	a.platformRuntime = runtime
}

func (a *App) emitEvent(eventName string, optionalData ...any) {
	if a == nil || a.ctx == nil {
		return
	}
	a.appRuntime().EmitEvent(a.ctx, eventName, optionalData...)
	a.emitProtoRuntimeEvent(eventName, optionalData...)
}

func (a *App) setProtoEventSink(sink func(eventName string, payload []byte)) {
	if a == nil {
		return
	}
	a.protoEventMu.Lock()
	a.protoEventSink = sink
	a.protoEventMu.Unlock()
}

func (a *App) emitProtoEvent(eventName string, payload []byte) {
	if a == nil {
		return
	}
	a.protoEventMu.RLock()
	sink := a.protoEventSink
	a.protoEventMu.RUnlock()
	if sink == nil {
		return
	}
	sink(eventName, payload)
}

// startup 应用启动时调用
func (a *App) startup(ctx context.Context) {
	if a == nil {
		return
	}
	a.startupMu.Lock()
	if a.startupStarted {
		a.startupMu.Unlock()
		logger.New("App").Warn("忽略重复的后端初始化请求")
		return
	}
	a.startupStarted = true
	a.startupMu.Unlock()

	a.startupOnce(ctx)
}

// startupOnce 执行真正的后端初始化。startup 负责幂等保护，避免
// ApplicationStarted、恢复流程或重复入口再次创建后台服务和定时器。
func (a *App) startupOnce(ctx context.Context) {
	a.ctx = ctx
	if err := apppath.EnsureWritableLayout(a.appRoot); err != nil {
		a.appRuntime().LogFatal(ctx, fmt.Sprintf("初始化用户数据目录失败: %v", err))
		a.markLocalDataReady()
		a.markStartupReady()
		return
	}
	cfg, err := LoadConfig(a.resolveAppPath("config.yaml"))
	if err != nil {
		cfg = config.DefaultConfig()
	}
	a.config = cfg
	if info, statErr := os.Stat(a.resolveAppPath("config.yaml")); statErr == nil {
		a.markConfigReloadChecked(a.resolveAppPath("config.yaml"), info.ModTime(), info.Size(), time.Now())
	}
	a.applyRuntimeConfig(cfg.Runtime)

	logConfig := logger.LoggerConfig{
		Level:           cfg.Logging.Level,
		FileEnabled:     true,
		FilePath:        a.resolveAppPath(filepath.Join("logs", "app.log")),
		Format:          cfg.Logging.Format,
		BufferSize:      cfg.Logging.BufferSize,
		AsyncQueueSize:  cfg.Logging.AsyncQueueSize,
		FlushIntervalMs: cfg.Logging.FlushIntervalMs,
		Rotation: logger.RotationConfig{
			Enabled:      cfg.Logging.Rotation.Enabled,
			MaxSizeMB:    cfg.Logging.Rotation.MaxSizeMB,
			MaxAge:       cfg.Logging.Rotation.MaxAge,
			MaxBackups:   cfg.Logging.Rotation.MaxBackups,
			TimeInterval: cfg.Logging.Rotation.TimeInterval,
		},
	}
	logger.InitWithConfig(ctx, logConfig)
	logger.InstallStandardLogBridge("Runtime")

	log := logger.New("App")
	log.Info("应用启动中...",
		logger.F("version", a.appVersion()),
		logger.F("log_file", logConfig.FilePath),
		logger.F("max_memory_mb", cfg.Runtime.MaxMemoryMB),
		logger.F("gc_percent", cfg.Runtime.GCPercent),
	)
	if apppath.IsDetached(a.appRoot) {
		log.Info("检测到安装目录需要只读运行，已切换到用户数据目录",
			logger.F("install_root", apppath.InstallRoot(a.appRoot)),
			logger.F("state_root", apppath.StateRoot(a.appRoot)),
		)
	}

	// 确保 data 目录存在（存放数据库、用户数据、快照等）
	if err := os.MkdirAll(a.resolveAppPath("data"), 0755); err != nil {
		log.Error("创建 data 目录失败", logger.F("error", err))
	}
	a.cloudSync = cloudsync.NewManager(a.resolveAppPath(filepath.Join("data", "cloud-sync")), a.appVersion())

	if cfg.Logging.Interceptor.Enabled {
		interceptorConfig := logger.InterceptorConfig{
			Enabled:         cfg.Logging.Interceptor.Enabled,
			LogParameters:   cfg.Logging.Interceptor.LogParameters,
			LogResults:      cfg.Logging.Interceptor.LogResults,
			SensitiveFields: cfg.Logging.Interceptor.SensitiveFields,
		}
		a.interceptor = logger.NewMethodInterceptor(log, interceptorConfig)
	}

	dbPath, err := ResolveManagedRuntimePath(a.appRoot, cfg.Database.SQLite.Path)
	if err != nil {
		log.Error("数据库目录无效", logger.F("error", err))
		a.appRuntime().LogFatal(ctx, fmt.Sprintf("数据库目录无效: %v", err))
		a.markLocalDataReady()
		a.markStartupReady()
		return
	}
	db, err := database.NewDB(dbPath)
	if err != nil {
		log.Error("初始化数据库失败", logger.F("error", err))
		a.appRuntime().LogFatal(ctx, fmt.Sprintf("初始化数据库失败: %v", err))
		a.markLocalDataReady()
		a.markStartupReady()
		return
	}
	a.db = db
	if err := db.Migrate(); err != nil {
		log.Error("数据库迁移失败", logger.F("error", err))
		a.appRuntime().LogFatal(ctx, fmt.Sprintf("数据库迁移/修复失败: %v", err))
		a.markLocalDataReady()
		a.markStartupReady()
		return
	}
	if err := a.initializeRpaAssistant(ctx); err != nil {
		log.Error("初始化 RPA Assistant 私有存储失败", logger.F("error", err))
	}

	a.browserMgr = browser.NewManager(cfg, a.appRoot)
	a.xrayMgr = proxy.NewXrayManager(cfg, a.appRoot)
	a.clashBridgeMgr = proxy.NewClashBridgeManager(cfg, a.appRoot)
	a.singboxMgr = proxy.NewSingBoxManager(cfg, a.appRoot)

	// 注入 DAO（必须在 InitData 之前）
	conn := db.GetConn()
	a.browserMgr.ProfileDAO = browser.NewCachedProfileDAO(browser.NewSQLiteProfileDAO(conn))
	a.browserMgr.ProxyDAO = browser.NewCachedProxyDAO(browser.NewSQLiteProxyDAO(conn))
	a.proxyRouteDAO = browser.NewCachedProxyRouteDAO(browser.NewSQLiteProxyRouteDAO(conn))
	a.proxySourcePolicyDAO = browser.NewSQLiteProxySourcePolicyDAO(conn)
	a.proxyQuarantineDAO = browser.NewSQLiteProxyQuarantineDAO(conn)
	a.proxyMaintenanceConfigDAO = browser.NewSQLiteProxyMaintenanceConfigDAO(conn)
	a.browserMgr.CoreDAO = browser.NewCachedCoreDAO(browser.NewSQLiteCoreDAO(conn))
	a.browserMgr.BookmarkDAO = browser.NewSQLiteBookmarkDAO(conn)
	a.browserMgr.GroupDAO = browser.NewCachedGroupDAO(browser.NewSQLiteGroupDAO(conn))
	a.browserMgr.ExtensionDAO = browser.NewCachedExtensionDAO(browser.NewSQLiteExtensionDAO(conn))
	a.rpaDAO = rpa.NewSQLiteDAO(conn)
	a.rpaAISanitizeOnce.Do(func() { a.rpaAISanitizeErr = a.rpaDAO.SanitizeStoredAIAuditData() })
	if a.rpaAISanitizeErr != nil {
		log.Error("清理历史 RPA AI 审计数据失败", logger.F("error", a.rpaAISanitizeErr))
	}

	// 一次性迁移：若 SQLite 表为空则从旧文件导入
	a.migrateToSQLite()

	a.browserMgr.InitData()
	a.loadProxies()
	a.reconcileProfileProxyBindings()
	a.proxyChainService = NewProxyChainService(a)
	a.proxyProbeService = NewProxyProbeService(a)
	a.proxyMaintenanceCoordinator = NewProxyMaintenanceCoordinator(a)
	a.proxyMaintenanceCoordinator.Start()
	a.markLocalDataReady()

	// 初始化 LaunchCode 服务
	launchCodeDAO := launchcode.NewSQLiteLaunchCodeDAO(a.db.GetConn())
	a.launchCodeSvc = launchcode.NewLaunchCodeService(launchCodeDAO)
	if err := a.launchCodeSvc.LoadAll(); err != nil {
		log.Error("LaunchCode 加载失败", logger.F("error", err))
	}
	a.browserMgr.CodeProvider = a.launchCodeSvc

	a.startLaunchServer(log)

	// 连接池失效通知
	a.xrayMgr.OnBridgeDied = func(key string, err error) {
		if a.ctx != nil {
			a.emitEvent("proxy:bridge:died", map[string]interface{}{
				"engine": "xray",
				"key":    shortKeyPrefix(key),
				"error":  err.Error(),
			})
		}
	}
	a.singboxMgr.OnBridgeDied = func(key string, err error) {
		if a.ctx != nil {
			a.emitEvent("proxy:bridge:died", map[string]interface{}{
				"engine": "singbox",
				"key":    shortKeyPrefix(key),
				"error":  err.Error(),
			})
		}
	}
	a.clashBridgeMgr.OnBridgeDied = func(key string, err error) {
		if a.ctx != nil {
			a.emitEvent("proxy:bridge:died", map[string]interface{}{
				"engine": "mihomo",
				"key":    shortKeyPrefix(key),
				"error":  err.Error(),
			})
		}
	}

	// 代理池的自动测延迟、IP 健康和失效清理由前端“全局自动刷新”统一编排。
	// 不在这里再启动旧的后台定时器，避免开关关闭时仍偷偷检测，或与批量检测
	// 同时占用桥接进程导致批量结果失真。
	a.rpaScheduler = newRpaScheduler(a)
	a.rpaScheduler.Start()

	go a.runPostStartupLocalDiscovery()
	a.cloudSync.Start(ctx)

	a.markStartupReady()
	log.Info("应用启动成功")
	a.emitPendingAppUpdateIfNeeded()
}

func (a *App) startLaunchServer(log *logger.Logger) {
	if a == nil || a.config == nil || a.launchCodeSvc == nil || a.browserMgr == nil {
		return
	}
	port := a.config.LaunchServer.Port
	portable := RuntimeUsesPortableLayout(a.appRoot)
	bindPort := port
	if portable && bindPort == config.DefaultLaunchServerPort {
		bindPort = 0
	}
	auth := launchcode.APIAuthConfig{
		Enabled: a.config.LaunchServer.Auth.Enabled,
		APIKey:  a.config.LaunchServer.Auth.APIKey,
		Header:  a.config.LaunchServer.Auth.Header,
	}
	start := func(port int) (*launchcode.LaunchServer, error) {
		server := launchcode.NewLaunchServer(a.launchCodeSvc, a, a.browserMgr, port)
		server.SetAPIAuthConfig(auth)
		return server, server.Start()
	}
	server, err := start(bindPort)
	if err != nil && portable && bindPort > 0 {
		log.Warn("便携模式首选启动端口不可用，将使用动态端口", logger.F("port", bindPort))
		server, err = start(0)
	}
	if err != nil {
		log.Error("LaunchServer 启动失败", logger.F("error", err))
		return
	}
	a.launchServer = server
	log.Info("LaunchServer 监听地址",
		logger.F("url", fmt.Sprintf("http://127.0.0.1:%d", a.launchServer.Port())),
		logger.F("preferred_port", port),
	)
}

func (a *App) runPostStartupLocalDiscovery() {
	if a == nil || a.browserMgr == nil {
		return
	}
	log := logger.New("App")
	startedAt := time.Now()
	a.ensureDefaultCores()
	a.autoDetectCores()
	log.Info("启动后本地资源检测完成", logger.F("elapsed_ms", time.Since(startedAt).Milliseconds()))
}

func (a *App) markLocalDataReady() {
	if a == nil || a.localDataReady == nil {
		return
	}
	a.localDataReadyOnce.Do(func() {
		close(a.localDataReady)
	})
}

func (a *App) markStartupReady() {
	if a == nil || a.startupReady == nil {
		return
	}
	a.startupReadyOnce.Do(func() {
		close(a.startupReady)
	})
}

func (a *App) waitLocalDataReady(ctx context.Context, timeout time.Duration) error {
	if a == nil || a.localDataReady == nil {
		return nil
	}
	select {
	case <-a.localDataReady:
		return nil
	default:
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-a.localDataReady:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return fmt.Errorf("本地数据仍在初始化")
	}
}

func (a *App) waitStartupReady(ctx context.Context, timeout time.Duration) error {
	if a == nil || a.startupReady == nil {
		return nil
	}
	select {
	case <-a.startupReady:
		return nil
	default:
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-a.startupReady:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return fmt.Errorf("应用启动仍在初始化")
	}
}

// ReloadConfig 开放给前端重新读取配置，用于应对手动修补后的配置重载
func (a *App) ReloadConfig() error {
	log := logger.New("App")
	cfg, err := LoadConfig(a.resolveAppPath("config.yaml"))
	if err != nil {
		log.Error("重载配置文件失败", logger.F("error", err))
		return fmt.Errorf("重载配置文件失败: %w", err)
	}

	a.config = cfg
	a.applyRuntimeConfig(cfg.Runtime)
	// Update browser manager config reference
	if a.browserMgr != nil {
		a.browserMgr.Config = cfg
		a.browserMgr.ListCores()
		a.loadProxies()
		a.reconcileProfileProxyBindings()
	}
	if a.xrayMgr != nil {
		a.xrayMgr.Config = cfg
	}
	if a.clashBridgeMgr != nil {
		a.clashBridgeMgr.Config = cfg
	}
	if a.singboxMgr != nil {
		a.singboxMgr.Config = cfg
	}
	if a.launchServer != nil {
		a.launchServer.SetAPIAuthConfig(launchcode.APIAuthConfig{
			Enabled: cfg.LaunchServer.Auth.Enabled,
			APIKey:  cfg.LaunchServer.Auth.APIKey,
			Header:  cfg.LaunchServer.Auth.Header,
		})
	}

	log.Info("前端触发配置重载成功")
	return nil
}

func (a *App) refreshConfigCacheFromDiskIfPresent() error {
	if a == nil {
		return nil
	}
	configPath := a.resolveAppPath("config.yaml")
	now := time.Now()
	a.configReloadMu.Lock()
	if a.configReloadPath == configPath && !a.configReloadCheck.IsZero() && now.Sub(a.configReloadCheck) < 750*time.Millisecond {
		a.configReloadMu.Unlock()
		return nil
	}
	a.configReloadMu.Unlock()

	info, err := os.Stat(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			a.markConfigReloadChecked(configPath, time.Time{}, 0, now)
			return nil
		}
		return fmt.Errorf("检查配置文件失败: %w", err)
	}
	modTime := info.ModTime()
	size := info.Size()
	a.configReloadMu.Lock()
	if a.configReloadPath == configPath && a.configReloadMod.Equal(modTime) && a.configReloadSize == size {
		a.configReloadCheck = now
		a.configReloadMu.Unlock()
		return nil
	}
	a.configReloadMu.Unlock()

	cfg, err := LoadConfig(configPath)
	if err != nil {
		return fmt.Errorf("重载配置文件失败: %w", err)
	}
	a.markConfigReloadChecked(configPath, modTime, size, now)
	a.config = cfg
	if a.browserMgr != nil {
		a.browserMgr.Config = cfg
		a.browserMgr.ListCores()
		a.loadProxies()
	}
	return nil
}

func (a *App) markConfigReloadChecked(path string, modTime time.Time, size int64, checkedAt time.Time) {
	if a == nil {
		return
	}
	a.configReloadMu.Lock()
	a.configReloadPath = path
	a.configReloadMod = modTime
	a.configReloadSize = size
	a.configReloadCheck = checkedAt
	a.configReloadMu.Unlock()
}

func (a *App) applyRuntimeConfig(cfg config.RuntimeConfig) {
	if cfg.GCPercent > 0 {
		debug.SetGCPercent(cfg.GCPercent)
	}
	if cfg.MaxMemoryMB > 0 {
		maxMemoryBytes := int64(cfg.MaxMemoryMB) * 1024 * 1024
		debug.SetMemoryLimit(maxMemoryBytes)
		return
	}
	// 0 表示禁用自定义软限制，避免 ReloadConfig 后残留旧的 GOMEMLIMIT。
	debug.SetMemoryLimit(1 << 60)
}

func (a *App) shutdown(ctx context.Context) {
	log := logger.New("App")
	a.profileDragTransport.close()
	a.hideWindowSyncToolbar()
	if a.cloudSync != nil {
		a.cloudSync.Stop()
	}
	if a.shouldStopRuntimeServicesOnShutdown() {
		log.Info("应用正在关闭...")
		a.stopRuntimeServices()
	} else {
		log.Info("应用正在关闭（保留当前已打开的浏览器实例）...")
	}
	a.finalizeShutdown()
}

func (a *App) GetInterceptor() *logger.MethodInterceptor {
	return a.interceptor
}

// ForceQuit 设置强制退出标志并调用平台退出能力。
func (a *App) ForceQuit() {
	log := logger.New("App")
	log.Info("收到退出所有应用与浏览器请求")
	a.setQuitMode(quitModeFull)
	// Cancel probes before waiting for the maintenance coordinator. A running
	// maintenance round may be inside a network request; cancelling its probe
	// context first lets the coordinator drain quickly instead of waiting for
	// the request timeout while shutdown is already in progress.
	if a.proxyProbeService != nil {
		a.proxyProbeService.Stop()
	}
	if a.proxyMaintenanceCoordinator != nil {
		a.proxyMaintenanceCoordinator.Stop()
	}
	// Close bridge admission synchronously after probes have drained. Cleanup
	// itself remains bounded and asynchronous, but no new kernel can be launched
	// after this click.
	a.beginProxyRuntimeShutdown()
	// Runtime cleanup includes process-tree termination and network-backed
	// maintenance workers. Keep it off the Wails callback path and put a hard
	// upper bound around it: a stuck child must never leave the desktop app in
	// the task manager indefinitely.
	cleanupDone := make(chan struct{})
	go func() {
		a.stopRuntimeServices()
		close(cleanupDone)
	}()
	select {
	case <-cleanupDone:
		log.Info("退出清理完成，准备退出应用")
	case <-time.After(fullQuitCleanupDeadline):
		log.Error("退出清理超过最大等待时间，终止 Trace Browser 进程树")
		if err := forceTerminateCurrentProcessTree(a.appRoot); err != nil {
			log.Error("终止 Trace Browser 进程树失败，继续请求 Wails 退出", logger.F("error", err.Error()))
		} else {
			// The platform process-tree command is asynchronous on Windows.
			// Do not return here: if taskkill is delayed or cannot terminate the
			// current Wails process immediately, the runtime Quit call below is
			// still required to close the main window and WebView2 host.
			log.Warn("已发起 Trace Browser 进程树终止，继续请求 Wails 退出")
		}
	}
	if a.ctx != nil {
		if err := a.saveCurrentWindowState(a.ctx); err != nil {
			logger.New("App").Warn("保存窗口尺寸失败", logger.F("error", err.Error()))
		}
		// Destroy the main window before Wails cleanup detaches the window
		// registry. Otherwise the async close event is dropped ("Window #1 not
		// found" storm) and the window stays alive, stalling the exit loop.
		a.appRuntime().CloseWindowAndWait(a.ctx)
		a.appRuntime().Quit(a.ctx)
	} else {
		log.Warn("退出请求缺少运行时上下文")
	}
}

// QuitAppOnly 仅退出应用本身，保留当前已打开的浏览器实例。
func (a *App) QuitAppOnly() {
	a.setQuitMode(quitModeAppOnly)
	if a.ctx != nil {
		if err := a.saveCurrentWindowState(a.ctx); err != nil {
			logger.New("App").Warn("保存窗口尺寸失败", logger.F("error", err.Error()))
		}
		a.appRuntime().CloseWindowAndWait(a.ctx)
		a.appRuntime().Quit(a.ctx)
	}
}

func Start(a *App, ctx context.Context) {
	a.startup(ctx)
}

func Stop(a *App, ctx context.Context) {
	a.shutdown(ctx)
}

func platformSupportsTrayCloseFlow() bool {
	return platformSupportsTrayCloseFlowForOS(goruntime.GOOS)
}

func platformSupportsTrayCloseFlowForOS(goos string) bool {
	return goos == "windows"
}

func (a *App) setQuitMode(mode quitMode) {
	a.forceQuit = true
	a.quitMode = mode
}

func (a *App) shouldStopRuntimeServicesOnShutdown() bool {
	return a.quitMode != quitModeAppOnly
}

func ShouldBlockClose(a *App, ctx context.Context) bool {
	return shouldBlockClose(a, ctx, platformSupportsTrayCloseFlow())
}

func shouldBlockClose(a *App, ctx context.Context, supportsCloseFlow bool) bool {
	if a == nil {
		return false
	}
	if a.forceQuit {
		return false
	}
	if !supportsCloseFlow {
		return false
	}
	a.appRuntime().EmitEvent(ctx, "app:request-close")
	a.emitProtoRuntimeEvent("app:request-close")
	return true
}

func (a *App) bindProfileXrayBridge(profileId string, bridgeKey string) {
	profileId = strings.TrimSpace(profileId)
	bridgeKey = strings.TrimSpace(bridgeKey)
	if profileId == "" || bridgeKey == "" {
		return
	}

	a.bridgeMu.Lock()
	a.xrayBridgeRefs[profileId] = bridgeKey
	a.bridgeMu.Unlock()
}

func (a *App) releaseProfileXrayBridge(profileId string) {
	profileId = strings.TrimSpace(profileId)
	if profileId == "" {
		return
	}

	a.bridgeMu.Lock()
	bridgeKey := a.xrayBridgeRefs[profileId]
	delete(a.xrayBridgeRefs, profileId)
	a.bridgeMu.Unlock()

	if bridgeKey != "" && a.xrayMgr != nil {
		a.xrayMgr.ReleaseBridge(bridgeKey)
	}
}

func (a *App) bindProfileClashBridge(profileId string, bridgeKey string) {
	profileId = strings.TrimSpace(profileId)
	bridgeKey = strings.TrimSpace(bridgeKey)
	if profileId == "" || bridgeKey == "" {
		return
	}

	a.bridgeMu.Lock()
	a.clashBridgeRefs[profileId] = bridgeKey
	a.bridgeMu.Unlock()
}

func (a *App) releaseProfileClashBridge(profileId string) {
	profileId = strings.TrimSpace(profileId)
	if profileId == "" {
		return
	}

	a.bridgeMu.Lock()
	bridgeKey := a.clashBridgeRefs[profileId]
	delete(a.clashBridgeRefs, profileId)
	a.bridgeMu.Unlock()

	if bridgeKey != "" && a.clashBridgeMgr != nil {
		a.clashBridgeMgr.ReleaseBridge(bridgeKey)
	}
}

func (a *App) clearProfileXrayBridges() {
	a.bridgeMu.Lock()
	a.xrayBridgeRefs = make(map[string]string)
	a.bridgeMu.Unlock()
}

func (a *App) clearProfileClashBridges() {
	a.bridgeMu.Lock()
	a.clashBridgeRefs = make(map[string]string)
	a.bridgeMu.Unlock()
}

func (a *App) bindProfileSingBoxBridge(profileId string, bridgeKey string) {
	profileId = strings.TrimSpace(profileId)
	bridgeKey = strings.TrimSpace(bridgeKey)
	if profileId == "" || bridgeKey == "" {
		return
	}
	a.bridgeMu.Lock()
	if a.singboxBridgeRefs == nil {
		a.singboxBridgeRefs = make(map[string]string)
	}
	a.singboxBridgeRefs[profileId] = bridgeKey
	a.bridgeMu.Unlock()
}

func (a *App) releaseProfileSingBoxBridge(profileId string) {
	profileId = strings.TrimSpace(profileId)
	if profileId == "" {
		return
	}
	a.bridgeMu.Lock()
	bridgeKey := a.singboxBridgeRefs[profileId]
	delete(a.singboxBridgeRefs, profileId)
	a.bridgeMu.Unlock()

	if bridgeKey != "" && a.singboxMgr != nil {
		a.singboxMgr.ReleaseBridge(bridgeKey)
	}
}

func (a *App) clearProfileSingBoxBridges() {
	a.bridgeMu.Lock()
	a.singboxBridgeRefs = make(map[string]string)
	a.bridgeMu.Unlock()
}

func (a *App) startProfileSwitchBridge(profile *BrowserProfile) (string, error) {
	if profile == nil || !profile.AutoProxySwitchEnabled {
		return "", nil
	}
	a.releaseProfileSwitchBridge(profile.ProfileId)
	bridge := newSwitchingProxyBridge(a, profile)
	proxyURL, err := bridge.start()
	if err != nil {
		return "", err
	}
	bridge.mu.RLock()
	if bridge.hasCurrent {
		profile.AutoProxySwitchLastProxyId = bridge.current.ProxyId
		profile.AutoProxySwitchUsedProxyIds = append([]string{}, bridge.usedProxyIDs...)
	}
	bridge.mu.RUnlock()
	a.bridgeMu.Lock()
	if a.switchBridgeRefs == nil {
		a.switchBridgeRefs = make(map[string]*switchingProxyBridge)
	}
	a.switchBridgeRefs[profile.ProfileId] = bridge
	a.bridgeMu.Unlock()
	return proxyURL, nil
}

func (a *App) releaseProfileSwitchBridge(profileId string) {
	profileId = strings.TrimSpace(profileId)
	if profileId == "" {
		return
	}
	a.bridgeMu.Lock()
	if a.switchBridgeRefs == nil {
		a.switchBridgeRefs = make(map[string]*switchingProxyBridge)
	}
	bridge := a.switchBridgeRefs[profileId]
	delete(a.switchBridgeRefs, profileId)
	a.bridgeMu.Unlock()
	if bridge != nil {
		bridge.stop()
	}
}

func (a *App) startProfileProxyRouteBridge(profile *BrowserProfile) (string, error) {
	if profile == nil || strings.TrimSpace(profile.ProxyRouteID) == "" {
		return "", nil
	}
	route, ok := a.BrowserProxyRouteGet(profile.ProxyRouteID)
	if !ok {
		return "", fmt.Errorf("代理路由不存在: %s", profile.ProxyRouteID)
	}
	if !route.Enabled {
		return "", fmt.Errorf("代理路由已禁用: %s", route.RouteName)
	}
	a.releaseProfileProxyRouteBridge(profile.ProfileId)
	bridge := newProxyRoutingBridge(a, profile, route)
	proxyURL, err := bridge.start()
	if err != nil {
		return "", err
	}
	a.bridgeMu.Lock()
	if a.proxyRouteBridgeRefs == nil {
		a.proxyRouteBridgeRefs = make(map[string]*proxyRoutingBridge)
	}
	a.proxyRouteBridgeRefs[profile.ProfileId] = bridge
	a.bridgeMu.Unlock()
	return proxyURL, nil
}

func (a *App) releaseProfileProxyRouteBridge(profileId string) {
	profileId = strings.TrimSpace(profileId)
	if profileId == "" {
		return
	}
	a.bridgeMu.Lock()
	if a.proxyRouteBridgeRefs == nil {
		a.proxyRouteBridgeRefs = make(map[string]*proxyRoutingBridge)
	}
	bridge := a.proxyRouteBridgeRefs[profileId]
	delete(a.proxyRouteBridgeRefs, profileId)
	a.bridgeMu.Unlock()
	if bridge != nil {
		bridge.stop()
	}
}

func (a *App) startProfileAuthProxyBridge(profileId string, proxyURL string) (string, bool, error) {
	if !proxyNeedsBrowserAuthBridge(proxyURL) {
		return proxyURL, false, nil
	}
	a.releaseProfileAuthProxyBridge(profileId)
	bridge := newAuthenticatedProxyBridge(proxyURL)
	localProxyURL, err := bridge.start()
	if err != nil {
		return "", false, err
	}
	a.bridgeMu.Lock()
	if a.authProxyBridgeRefs == nil {
		a.authProxyBridgeRefs = make(map[string]*authenticatedProxyBridge)
	}
	a.authProxyBridgeRefs[profileId] = bridge
	a.bridgeMu.Unlock()
	return localProxyURL, true, nil
}

func (a *App) releaseProfileAuthProxyBridge(profileId string) {
	profileId = strings.TrimSpace(profileId)
	if profileId == "" {
		return
	}
	a.bridgeMu.Lock()
	if a.authProxyBridgeRefs == nil {
		a.authProxyBridgeRefs = make(map[string]*authenticatedProxyBridge)
	}
	bridge := a.authProxyBridgeRefs[profileId]
	delete(a.authProxyBridgeRefs, profileId)
	a.bridgeMu.Unlock()
	if bridge != nil {
		bridge.stop()
	}
}

func (a *App) BrowserProfileSwitchProxyNow(profileId string) (*BrowserProfile, error) {
	a.refreshBrowserProfileConfigCacheFromStore()
	a.reconcileBrowserProfileRuntimeStates()
	profileId = strings.TrimSpace(profileId)
	if profileId == "" {
		return nil, fmt.Errorf("profile id is required")
	}

	a.browserMgr.Mutex.Lock()
	profile, exists := a.browserMgr.Profiles[profileId]
	if !exists {
		a.browserMgr.Mutex.Unlock()
		return nil, fmt.Errorf("profile not found")
	}
	if !profile.AutoProxySwitchEnabled {
		a.browserMgr.Mutex.Unlock()
		return nil, fmt.Errorf("当前实例未启用代理池切换")
	}
	if !profile.Running {
		a.browserMgr.Mutex.Unlock()
		return nil, fmt.Errorf("实例未运行，启动后才能手动切换出口")
	}
	a.browserMgr.Mutex.Unlock()

	a.bridgeMu.Lock()
	bridge := a.switchBridgeRefs[profileId]
	a.bridgeMu.Unlock()
	if bridge == nil {
		if profile, attempted, err := a.switchProfileProxyNowViaRuntimeBridge(profileId); attempted {
			return profile, err
		}
		return nil, fmt.Errorf("代理切换中转未运行，请先启动实例")
	}

	if err := bridge.switchNow(); err != nil {
		return nil, err
	}

	bridge.mu.RLock()
	currentProxyID := ""
	if bridge.hasCurrent {
		currentProxyID = bridge.current.ProxyId
	}
	bridge.mu.RUnlock()
	snapshot, _, err := a.saveProfileSwitchProxyID(profileId, currentProxyID)
	if err != nil {
		return nil, err
	}
	a.emitBrowserInstanceUpdated(snapshot)
	return snapshot, nil
}

func (a *App) saveProfileSwitchProxyID(profileId string, proxyID string) (*BrowserProfile, bool, error) {
	return a.saveProfileSwitchRotationState(profileId, proxyID, nil, false)
}

func (a *App) saveProfileSwitchRotationState(profileId string, proxyID string, usedProxyIDs []string, replaceHistory bool) (*BrowserProfile, bool, error) {
	profileId = strings.TrimSpace(profileId)
	proxyID = strings.TrimSpace(proxyID)
	if a == nil || a.browserMgr == nil {
		return nil, false, fmt.Errorf("browser manager is not initialized")
	}
	if profileId == "" || proxyID == "" {
		return nil, false, fmt.Errorf("profile id and proxy id are required")
	}

	a.refreshBrowserProfileConfigCacheFromStore()
	a.browserMgr.Mutex.Lock()
	profile, exists := a.browserMgr.Profiles[profileId]
	if !exists || profile == nil {
		a.browserMgr.Mutex.Unlock()
		return nil, false, fmt.Errorf("profile not found")
	}
	normalizedUsedProxyIDs := normalizeProxyRotationIDs(usedProxyIDs)
	historyChanged := replaceHistory && !sameProxyRotationIDs(profile.AutoProxySwitchUsedProxyIds, normalizedUsedProxyIDs)
	if profile.AutoProxySwitchLastProxyId == proxyID && !historyChanged {
		snapshot := *profile
		snapshot.AutoProxySwitchUsedProxyIds = append([]string{}, profile.AutoProxySwitchUsedProxyIds...)
		a.browserMgr.Mutex.Unlock()
		return &snapshot, false, nil
	}
	profile.AutoProxySwitchLastProxyId = proxyID
	if replaceHistory {
		profile.AutoProxySwitchUsedProxyIds = append([]string{}, normalizedUsedProxyIDs...)
	}
	profile.UpdatedAt = time.Now().Format(time.RFC3339)
	var saveErr error
	if a.browserMgr.ProfileDAO != nil {
		saveErr = a.browserMgr.ProfileDAO.Upsert(profile)
	} else {
		saveErr = a.browserMgr.SaveProfiles()
	}
	snapshot := *profile
	snapshot.AutoProxySwitchUsedProxyIds = append([]string{}, profile.AutoProxySwitchUsedProxyIds...)
	a.browserMgr.Mutex.Unlock()
	if saveErr != nil {
		return nil, false, saveErr
	}
	return &snapshot, true, nil
}

func (a *App) updateProfileSwitchRotationState(profileId string, proxyID string, usedProxyIDs []string) {
	profileId = strings.TrimSpace(profileId)
	proxyID = strings.TrimSpace(proxyID)
	if a == nil || a.browserMgr == nil || profileId == "" || proxyID == "" {
		return
	}

	snapshot, changed, err := a.saveProfileSwitchRotationState(profileId, proxyID, usedProxyIDs, true)
	if err != nil {
		logger.New("ProxySwitch").Warn("代理轮换周期持久化失败", logger.F("profile_id", profileId), logger.F("proxy_id", proxyID), logger.F("error", err.Error()))
		return
	}
	if changed {
		a.emitBrowserInstanceUpdated(snapshot)
	}
}

func (a *App) updateProfileSwitchProxyID(profileId string, proxyID string) {
	profileId = strings.TrimSpace(profileId)
	proxyID = strings.TrimSpace(proxyID)
	if a == nil || a.browserMgr == nil || profileId == "" || proxyID == "" {
		return
	}

	snapshot, changed, err := a.saveProfileSwitchProxyID(profileId, proxyID)
	if err != nil {
		logger.New("ProxySwitch").Warn("代理切换状态持久化失败", logger.F("profile_id", profileId), logger.F("proxy_id", proxyID), logger.F("error", err.Error()))
		return
	}
	if changed {
		a.emitBrowserInstanceUpdated(snapshot)
	}
}

func (a *App) clearProfileSwitchBridges() {
	a.bridgeMu.Lock()
	bridges := make([]*switchingProxyBridge, 0, len(a.switchBridgeRefs))
	for _, bridge := range a.switchBridgeRefs {
		bridges = append(bridges, bridge)
	}
	a.switchBridgeRefs = make(map[string]*switchingProxyBridge)
	a.bridgeMu.Unlock()
	for _, bridge := range bridges {
		if bridge != nil {
			bridge.stop()
		}
	}
}

func (a *App) clearProfileProxyRouteBridges() {
	a.bridgeMu.Lock()
	bridges := make([]*proxyRoutingBridge, 0, len(a.proxyRouteBridgeRefs))
	for _, bridge := range a.proxyRouteBridgeRefs {
		bridges = append(bridges, bridge)
	}
	a.proxyRouteBridgeRefs = make(map[string]*proxyRoutingBridge)
	a.bridgeMu.Unlock()
	for _, bridge := range bridges {
		if bridge != nil {
			bridge.stop()
		}
	}
}

func (a *App) clearProfileAuthProxyBridges() {
	a.bridgeMu.Lock()
	bridges := make([]*authenticatedProxyBridge, 0, len(a.authProxyBridgeRefs))
	for _, bridge := range a.authProxyBridgeRefs {
		bridges = append(bridges, bridge)
	}
	a.authProxyBridgeRefs = make(map[string]*authenticatedProxyBridge)
	a.bridgeMu.Unlock()
	for _, bridge := range bridges {
		if bridge != nil {
			bridge.stop()
		}
	}
}

// ============================================================================
// 仪表盘 API
// ============================================================================

func (a *App) GetDashboardStats() map[string]interface{} {
	a.reconcileBrowserProfileRuntimeStates()
	profiles := a.browserMgr.List()
	totalInstances := len(profiles)
	runningInstances := 0
	for _, p := range profiles {
		if p.Running {
			runningInstances++
		}
	}
	proxyCount := len(a.getLatestProxies())
	coreCount := len(a.browserMgr.ListCores())

	var mem goruntime.MemStats
	goruntime.ReadMemStats(&mem)
	memUsedMB := float64(mem.Alloc) / 1024 / 1024

	return map[string]interface{}{
		"totalInstances":   totalInstances,
		"runningInstances": runningInstances,
		"proxyCount":       proxyCount,
		"coreCount":        coreCount,
		"memUsedMB":        int(memUsedMB),
		"appVersion":       a.appVersion(),
	}
}

func (a *App) GetAppConfig() map[string]interface{} {
	return map[string]interface{}{
		"name":             a.appName(),
		"version":          a.appVersion(),
		"projectGithubUrl": PROJECT_RELEASE_URL,
	}
}

func (a *App) GetMemoryStats() map[string]interface{} {
	var m goruntime.MemStats
	goruntime.ReadMemStats(&m)
	return map[string]interface{}{
		"alloc_mb":       float64(m.Alloc) / 1024 / 1024,
		"total_alloc_mb": float64(m.TotalAlloc) / 1024 / 1024,
		"sys_mb":         float64(m.Sys) / 1024 / 1024,
		"num_gc":         m.NumGC,
		"limit_mb":       a.config.Runtime.MaxMemoryMB,
		"gc_percent":     a.config.Runtime.GCPercent,
	}
}

func (a *App) TriggerGC()               { goruntime.GC() }
func (a *App) SetLogLevel(level string) { logger.SetGlobalLevelString(level) }
func (a *App) GetLogLevel() string      { return logger.New("App").GetLevel().String() }

// GetAppLogs 获取内存缓冲日志
func (a *App) GetAppLogs() []logger.MemoryLogEntry {
	return logger.GetMemoryWriter().GetEntries()
}

// ClearAppLogs 清空内存缓冲日志
func (a *App) ClearAppLogs() {
	logger.GetMemoryWriter().Clear()
	a.emitBrowserLogsUpdated()
}

// GetRunningInstances 获取运行中实例的详细信息
func (a *App) GetRunningInstances() []BrowserProfile {
	a.reconcileBrowserProfileRuntimeStates()
	all := a.browserMgr.List()
	result := make([]BrowserProfile, 0)
	for _, p := range all {
		if p.Running {
			result = append(result, p)
		}
	}
	return result
}

// ============================================================================
// 浏览器类型别名 (保持 Wails 绑定兼容)
// ============================================================================

type BrowserProfile = browser.Profile
type BrowserProfileInput = browser.ProfileInput
type BrowserTab = browser.Tab
type BrowserSettings = browser.Settings
type BrowserProxy = browser.Proxy
type BrowserProxyRoute = browser.ProxyRoute
type BrowserProxyRouteRule = browser.ProxyRouteRule
type BrowserCore = browser.Core
type BrowserCoreInput = browser.CoreInput
type BrowserCoreValidateResult = browser.CoreValidateResult
type BrowserCoreExtendedInfo = browser.CoreExtendedInfo
type BrowserExtension = browser.Extension
type BrowserExtensionBinding = browser.ExtensionBinding

// ============================================================================
// 浏览器配置 API
// ============================================================================

// BrowserProfileList 获取所有实例列表
func (a *App) BrowserProfileList() []BrowserProfile {
	a.reconcileBrowserProfileRuntimeStates()
	return a.browserMgr.List()
}

// BrowserProfileListByTag 按标签筛选实例列表
func (a *App) BrowserProfileListByTag(tag string) []BrowserProfile {
	a.reconcileBrowserProfileRuntimeStates()
	return a.browserMgr.ListByTag(tag)
}

// BrowserGetAllTags 获取所有已使用的标签
func (a *App) BrowserGetAllTags() []string {
	a.refreshBrowserProfileConfigCacheFromStore()
	return a.browserMgr.GetAllTags()
}

// BrowserProfileSetKeywords 设置实例关键字
func (a *App) BrowserProfileSetKeywords(profileId string, keywords []string) (*BrowserProfile, error) {
	a.refreshBrowserProfileConfigCacheFromStore()
	if err := a.ensureWindowSyncProfileMutable(profileId); err != nil {
		return nil, err
	}
	profile, err := a.browserMgr.SetKeywords(profileId, keywords)
	if err != nil {
		return nil, err
	}
	a.emitProfileDataUpdated()
	return profile, nil
}

func (a *App) BrowserProfileCreate(input BrowserProfileInput) (*BrowserProfile, error) {
	if input.ExtensionRequestID != "" && a.browserMgr.ExtensionDAO != nil {
		requestProfile := &browser.Profile{UserDataDir: filepath.Join(".extension-requests", extensionHash([]byte(input.ExtensionRequestID)))}
		unlock, err := a.lockExtensionProfile(requestProfile)
		if err != nil {
			return nil, err
		}
		defer unlock()
	}
	if input.SyncGroupExtensions && input.GroupId != "" && input.ExtensionPlanID == "" {
		plan, err := a.BrowserExtensionPrepareGroupPlan(input.GroupId)
		if err != nil {
			return nil, err
		}
		input.ExtensionPlanID = plan.ID
	}
	_ = a.refreshConfigCacheFromDiskIfPresent()
	a.refreshBrowserProfileConfigCacheFromStore()
	if err := a.validateProfileGroupID(input.GroupId); err != nil {
		return nil, err
	}
	if err := a.validateProxyRouteID(input.ProxyRouteID); err != nil {
		return nil, err
	}
	profile, err := a.browserMgr.Create(input)
	if err != nil {
		return nil, err
	}
	if err := a.initializeCreatedProfileExtensions(profile, input); err != nil {
		return nil, err
	}
	a.emitProfileDataUpdated()
	a.emitGroupDataUpdated()
	a.emitBrowserExtensionsUpdated()
	return profile, nil
}

func (a *App) BrowserProfileUpdate(profileId string, input BrowserProfileInput) (*BrowserProfile, error) {
	opLock := a.profileOperationLock(profileId)
	opLock.Lock()
	defer opLock.Unlock()
	if a.isProfileRunning(profileId) {
		return nil, fmt.Errorf("运行中的实例不能编辑配置，请先停止；可在组织管理中随时换组")
	}
	a.refreshBrowserProfileConfigCacheFromStore()
	previous, err := a.requireProfile(profileId)
	if err != nil {
		return nil, err
	}
	oldGroupID := previous.GroupId
	if a.browserMgr.ExtensionDAO != nil {
		unlock, err := a.lockExtensionProfile(previous)
		if err != nil {
			return nil, err
		}
		defer unlock()
		if a.isProfileRunning(profileId) {
			return nil, fmt.Errorf("实例已启动，请停止后编辑配置")
		}
		if err := a.publishStoppedExtensionSession(previous); err != nil {
			return nil, err
		}
	}
	if err := a.ensureWindowSyncProfileMutable(profileId); err != nil {
		return nil, err
	}
	if err := a.validateProfileGroupID(input.GroupId); err != nil {
		return nil, err
	}
	if err := a.validateProxyRouteID(input.ProxyRouteID); err != nil {
		return nil, err
	}
	profile, err := a.browserMgr.Update(profileId, input)
	if err != nil {
		return nil, err
	}
	if oldGroupID != profile.GroupId || input.SyncGroupExtensions {
		if err := a.queueGroupExtensionInitialization(profileId, oldGroupID, profile.GroupId, input.SyncGroupExtensions, input.ExtensionPlanID); err != nil {
			return nil, fmt.Errorf("配置已保存，插件初始化登记失败：%w", err)
		}
	}
	a.emitProfileDataUpdated()
	a.emitGroupDataUpdated()
	return profile, nil
}

func (a *App) BrowserProfileFingerprintMigrationPreflight(profileId string) (browser.FingerprintLegacyPreflight, error) {
	a.refreshBrowserProfileConfigCacheFromStore()
	return a.browserMgr.FingerprintMigrationPreflight(profileId)
}

func (a *App) BrowserProfileFingerprintMigrationConfirm(profileId, requestedGPUMode string) (*BrowserProfile, error) {
	profileId = strings.TrimSpace(profileId)
	opLock := a.profileOperationLock(profileId)
	opLock.Lock()
	defer opLock.Unlock()
	a.reconcileBrowserProfileRuntimeStates()
	if a.isProfileRunning(profileId) {
		return nil, fmt.Errorf("实例正在运行，请先停止后再迁移旧指纹")
	}
	if err := a.ensureWindowSyncProfileMutable(profileId); err != nil {
		return nil, err
	}
	profile, err := a.browserMgr.ConfirmFingerprintMigration(profileId, requestedGPUMode)
	if err != nil {
		return nil, err
	}
	a.emitProfileDataUpdated()
	return profile, nil
}

func (a *App) BrowserProfileDelete(profileId string) error {
	a.reconcileBrowserProfileRuntimeStates()
	if err := a.ensureWindowSyncProfileMutable(profileId); err != nil {
		return err
	}
	if err := a.deleteProfileWithData(profileId); err != nil {
		return err
	}
	a.emitProfileDataUpdated()
	a.emitGroupDataUpdated()
	return nil
}

func (a *App) BrowserProfileSetLocked(profileId string, locked bool) (*BrowserProfile, error) {
	if err := a.ensureWindowSyncProfileMutable(profileId); err != nil {
		return nil, err
	}
	profile, err := a.browserMgr.SetLocked(profileId, locked)
	if err != nil {
		return nil, err
	}
	a.emitProfileDataUpdated()
	return profile, nil
}

// BrowserProfileCopy 生成新指纹种子，可选复制已停止实例的插件及数据。
func (a *App) BrowserProfileCopy(profileId string, newName string, copyExtensions bool) (*BrowserProfile, error) {
	return a.BrowserProfileCopyWithOptions(profileId, newName, copyExtensions, "", false, false, "")
}

func (a *App) BrowserProfileCopyWithOptions(profileId, newName string, copyExtensions bool, groupID string, setGroup, syncGroup bool, templateID string) (*BrowserProfile, error) {
	profileId = strings.TrimSpace(profileId)
	opLock := a.profileOperationLock(profileId)
	opLock.Lock()
	defer opLock.Unlock()
	_ = a.refreshConfigCacheFromDiskIfPresent()
	a.refreshBrowserProfileConfigCacheFromStore()
	if a.isProfileRunning(profileId) {
		return nil, fmt.Errorf("源实例正在运行，请先停止实例后再复制插件数据")
	}
	if setGroup {
		if err := a.validateProfileGroupID(groupID); err != nil {
			return nil, err
		}
	}
	source, err := a.requireProfile(profileId)
	if err != nil {
		return nil, err
	}
	if a.browserMgr.ExtensionDAO != nil {
		unlock, err := a.lockExtensionProfile(source)
		if err != nil {
			return nil, err
		}
		defer unlock()
		if a.isProfileRunning(profileId) {
			return nil, fmt.Errorf("源实例正在运行")
		}
		if err := a.publishStoppedExtensionSession(source); err != nil {
			return nil, err
		}
	}
	profile, err := a.browserMgr.Copy(profileId, newName)
	if err != nil {
		return nil, err
	}
	if setGroup {
		if err := a.MoveInstancesToGroupWithExtensions([]string{profile.ProfileId}, groupID, false); err != nil {
			return nil, a.rollbackProfileCopy(profile, err)
		}
		profile.GroupId = groupID
	}
	if copyExtensions {
		if err := a.copyProfileExtensions(profileId, profile); err != nil {
			return nil, a.rollbackProfileCopy(profile, err)
		}
	}
	if err := a.queueGroupExtensionInitialization(profile.ProfileId, source.GroupId, profile.GroupId, syncGroup, templateID); err != nil {
		return nil, a.rollbackProfileCopy(profile, err)
	}
	a.emitProfileDataUpdated()
	a.emitGroupDataUpdated()
	a.emitBrowserExtensionsUpdated()
	return profile, nil
}

// ============================================================================
// 浏览器设置 API
// ============================================================================

func (a *App) GetBrowserSettings() BrowserSettings {
	_ = a.refreshConfigCacheFromDiskIfPresent()
	cfg := a.config
	if cfg == nil {
		cfg = config.DefaultConfig()
	}
	return BrowserSettings{
		UserDataRoot:           cfg.Browser.UserDataRoot,
		DefaultFingerprintArgs: append([]string{}, cfg.Browser.DefaultFingerprintArgs...),
		DefaultLaunchArgs:      append([]string{}, cfg.Browser.DefaultLaunchArgs...),
		DefaultProxy:           cfg.Browser.DefaultProxy,
		StartReadyTimeoutMs:    browserStartReadyTimeoutMillis(cfg),
		StartStableWindowMs:    browserStartStableWindowMillis(cfg),
	}
}

func (a *App) SaveBrowserSettings(settings BrowserSettings) error {
	log := logger.New("Browser")
	if err := a.refreshConfigCacheFromDiskIfPresent(); err != nil {
		log.Error("浏览器配置重载失败", logger.F("error", err))
		return err
	}
	if a.config == nil {
		a.config = config.DefaultConfig()
		if a.browserMgr != nil {
			a.browserMgr.Config = a.config
		}
	}
	userDataRoot := strings.TrimSpace(settings.UserDataRoot)
	if RuntimeUsesPortableLayout(a.appRoot) && userDataRoot != "" {
		path, err := ResolveManagedRuntimePath(a.appRoot, userDataRoot)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(a.appRootAbs(), path)
		if err != nil {
			return err
		}
		userDataRoot = filepath.ToSlash(relative)
	}
	a.config.Browser.UserDataRoot = userDataRoot
	a.config.Browser.DefaultFingerprintArgs = []string{}
	a.config.Browser.DefaultLaunchArgs = append([]string{}, settings.DefaultLaunchArgs...)
	a.config.Browser.DefaultProxy = strings.TrimSpace(settings.DefaultProxy)
	if settings.StartReadyTimeoutMs > 0 {
		a.config.Browser.StartReadyTimeoutMs = settings.StartReadyTimeoutMs
	} else if a.config.Browser.StartReadyTimeoutMs <= 0 {
		a.config.Browser.StartReadyTimeoutMs = browserStartReadyTimeoutMillis(nil)
	}
	if settings.StartStableWindowMs > 0 {
		a.config.Browser.StartStableWindowMs = settings.StartStableWindowMs
	} else if a.config.Browser.StartStableWindowMs <= 0 {
		a.config.Browser.StartStableWindowMs = browserStartStableWindowMillis(nil)
	}
	if err := a.config.Save(a.resolveAppPath("config.yaml")); err != nil {
		log.Error("浏览器配置保存失败", logger.F("error", err))
		return err
	}
	a.emitBrowserSettingsUpdated()
	return nil
}

// ============================================================================
// 内核管理 API
// ============================================================================

func (a *App) BrowserCoreList() []BrowserCore {
	if a.browserMgr.CoreDAO == nil {
		_ = a.refreshConfigCacheFromDiskIfPresent()
	}
	return a.browserMgr.ListCores()
}

func (a *App) BrowserCoreSave(input BrowserCoreInput) error {
	if a.browserMgr.CoreDAO == nil {
		_ = a.refreshConfigCacheFromDiskIfPresent()
	}
	if err := a.browserMgr.SaveCore(input); err != nil {
		return err
	}
	a.emitBrowserCoresUpdated()
	return nil
}

func (a *App) BrowserCoreDelete(coreId string) error {
	if a.browserMgr.CoreDAO == nil {
		_ = a.refreshConfigCacheFromDiskIfPresent()
	}
	if err := a.browserMgr.DeleteCore(coreId); err != nil {
		return err
	}
	a.emitBrowserCoresUpdated()
	return nil
}

func (a *App) BrowserCoreSetDefault(coreId string) error {
	if a.browserMgr.CoreDAO == nil {
		_ = a.refreshConfigCacheFromDiskIfPresent()
	}
	if err := a.browserMgr.SetDefaultCore(coreId); err != nil {
		return err
	}
	a.emitBrowserCoresUpdated()
	return nil
}

func (a *App) BrowserCoreValidate(corePath string) BrowserCoreValidateResult {
	return a.browserMgr.ValidateCorePath(corePath)
}

func (a *App) BrowserCoreRenamePath(corePath, newFolderName string) error {
	if a.browserMgr.CoreDAO == nil {
		_ = a.refreshConfigCacheFromDiskIfPresent()
	}
	if err := a.browserMgr.RenameCorePath(corePath, newFolderName); err != nil {
		return err
	}
	a.emitBrowserCoresUpdated()
	return nil
}

func (a *App) BrowserCoreExtendedInfo() []BrowserCoreExtendedInfo {
	a.refreshBrowserProfileConfigCacheFromStore()
	if a.browserMgr.CoreDAO == nil {
		_ = a.refreshConfigCacheFromDiskIfPresent()
	}
	return a.browserMgr.GetCoresExtendedInfo()
}

// BrowserCoreScan 重新扫描 chrome 目录，自动注册新内核
func (a *App) BrowserCoreScan() []BrowserCore {
	if a == nil || a.browserMgr == nil {
		return nil
	}
	// 手动扫描必须和启动阶段使用同一套发现、注册逻辑；此前这里只
	// 校验已有配置，没有把 TraceBrowser/chrome 下的新内核写入列表。
	a.ensureDefaultCores()
	a.autoDetectCores()
	cores := a.browserMgr.ListCores()
	a.emitBrowserCoresUpdated()
	return cores
}

// BrowserCoreDownload 在线下载并自动解压配置内核
func (a *App) BrowserCoreDownload(coreName, url, proxyConfig string) error {
	if a.ctx == nil {
		return fmt.Errorf("app context is nil")
	}
	a.coreDownloadMu.Lock()
	if a.coreDownloadCancel != nil {
		a.coreDownloadMu.Unlock()
		return fmt.Errorf("已有内核下载正在进行，请先中断或等待完成")
	}
	downloadCtx, cancel := context.WithCancel(a.ctx)
	a.coreDownloadCancel = cancel
	a.coreDownloadSeq++
	downloadSeq := a.coreDownloadSeq
	a.coreDownloadMu.Unlock()

	go func() {
		defer a.clearCoreDownloadCancel(downloadSeq)
		a.browserMgr.DownloadAndExtractCore(downloadCtx, coreName, url, proxyConfig, a.emitCoreDownloadProgressEvent)
	}()
	return nil
}

// BrowserCoreCancelDownload 中断当前正在进行的内核下载。
func (a *App) BrowserCoreCancelDownload() error {
	a.coreDownloadMu.Lock()
	cancel := a.coreDownloadCancel
	a.coreDownloadMu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	return nil
}

func (a *App) clearCoreDownloadCancel(downloadSeq uint64) {
	a.coreDownloadMu.Lock()
	if a.coreDownloadSeq == downloadSeq {
		a.coreDownloadCancel = nil
	}
	a.coreDownloadMu.Unlock()
}

// ============================================================================
// 代理池 API
// ============================================================================

// ProxyValidationResult 代理验证结果
type ProxyValidationResult struct {
	Supported bool   `json:"supported"`
	ErrorMsg  string `json:"errorMsg"`
}

func (a *App) BrowserProxyList() []BrowserProxy {
	if a.browserMgr.ProxyDAO != nil {
		if list, err := a.browserMgr.ProxyDAO.List(); err == nil {
			list = normalizeBuiltinProxyNames(list)
			a.config.Browser.Proxies = append([]BrowserProxy{}, list...)
			return a.projectProxyAvailability(list)
		}
	}
	_ = a.refreshConfigCacheFromDiskIfPresent()
	return a.projectProxyAvailability(a.config.Browser.Proxies)
}

// BrowserProxyListGroups 获取所有代理分组名称
func (a *App) BrowserProxyListGroups() []string {
	if a.browserMgr.ProxyDAO != nil {
		if groups, err := a.browserMgr.ProxyDAO.ListGroups(); err == nil {
			return groups
		}
	}
	return nil
}

// BrowserProxyListByGroup 按分组名称查询代理
func (a *App) BrowserProxyListByGroup(groupName string) []BrowserProxy {
	if a.browserMgr.ProxyDAO != nil {
		if list, err := a.browserMgr.ProxyDAO.ListByGroup(groupName); err == nil {
			return a.projectProxyAvailability(normalizeBuiltinProxyNames(list))
		}
	}
	_ = a.refreshConfigCacheFromDiskIfPresent()
	// 降级：内存过滤
	var result []BrowserProxy
	for _, p := range a.config.Browser.Proxies {
		if p.GroupName == groupName {
			result = append(result, p)
		}
	}
	return a.projectProxyAvailability(result)
}

// ValidateProxyConfig 验证代理配置是否支持
func (a *App) ValidateProxyConfig(proxyConfig string, proxyId string) ProxyValidationResult {
	proxies := a.getLatestProxies()
	supported, errorMsg := proxy.ValidateProxyConfig(proxyConfig, proxies, proxyId)
	return ProxyValidationResult{
		Supported: supported,
		ErrorMsg:  errorMsg,
	}
}

// ProxyTestResult 代理测试结果
type ProxyTestResult struct {
	ProxyId            string `json:"proxyId"`
	Ok                 bool   `json:"ok"`
	LatencyMs          int64  `json:"latencyMs"`
	Error              string `json:"error"`
	Status             string `json:"status"`
	ProbeMode          string `json:"probeMode"`
	ActualFrontProxyId string `json:"actualFrontProxyId"`
	FrontSelection     string `json:"frontSelection"`
	FailureStage       string `json:"failureStage"`
}

// ProxyPreviewTestInput 导入预览阶段的临时代理测试输入。
type ProxyPreviewTestInput struct {
	ProxyId         string `json:"proxyId"`
	ProxyConfig     string `json:"proxyConfig"`
	ProbePolicyJSON string `json:"probePolicyJson"`
}

// ProxyIPHealthResult 代理出口 IP 健康信息（自有 Worker 主检测，可附加多源风险数据）
type ProxyIPHealthResult struct {
	ProxyId            string                 `json:"proxyId"`
	ProbeRunID         string                 `json:"probeRunId"`
	Ok                 bool                   `json:"ok"`
	Source             string                 `json:"source"`
	Error              string                 `json:"error"`
	IP                 string                 `json:"ip"`
	FraudScore         int64                  `json:"fraudScore"`
	IsResidential      bool                   `json:"isResidential"`
	IsBroadcast        bool                   `json:"isBroadcast"`
	Country            string                 `json:"country"`
	Region             string                 `json:"region"`
	City               string                 `json:"city"`
	AsOrganization     string                 `json:"asOrganization"`
	RawData            map[string]interface{} `json:"rawData"`
	UpdatedAt          string                 `json:"updatedAt"`
	Status             string                 `json:"status"`
	ProbeMode          string                 `json:"probeMode"`
	ActualFrontProxyId string                 `json:"actualFrontProxyId"`
	FrontSelection     string                 `json:"frontSelection"`
	FailureStage       string                 `json:"failureStage"`
}

// TestProxyConnectivity 测试代理连通性
func (a *App) TestProxyConnectivity(proxyId string, proxyConfig string) ProxyTestResult {
	proxies := a.getLatestProxies()
	r := proxy.TestConnectivity(proxyId, proxyConfig, proxies, nil)
	return ProxyTestResult{ProxyId: r.ProxyId, Ok: r.Ok, LatencyMs: r.LatencyMs, Error: r.Error}
}

// TestProxyRealConnectivity 通过真实 HTTP 请求测试代理连通性（Wails 绑定）
// 单节点与批量节点共用同一套 HTTP HEAD 测延迟探测，不使用下载测速或 TCP 伪成功降级。
func (a *App) TestProxyRealConnectivity(proxyId string) ProxyTestResult {
	return proxyProbeExecutionToTestResult(a.proxyProbeService.Probe(proxyId, ProxyProbeLatency, nil))
}

// BrowserProxyTestSpeed 手动触发单个代理测延迟并持久化结果
func (a *App) BrowserProxyTestSpeed(proxyId string) ProxyTestResult {
	result := proxyProbeExecutionToTestResult(a.proxyProbeService.Probe(proxyId, ProxyProbeLatency, nil))
	a.emitBrowserProxiesUpdated()
	return result
}

const (
	maxBrowserProxySpeedConcurrency    = 5
	maxBrowserProxyIPHealthConcurrency = 5
)

func normalizeProxyProbeConcurrency(requested, fallback, maximum, itemCount int) int {
	if requested <= 0 {
		requested = fallback
	}
	if requested > maximum {
		requested = maximum
	}
	if requested > itemCount {
		requested = itemCount
	}
	return requested
}

// BrowserProxyBatchTestSpeed 批量并发测延迟。后端固定并发上限，避免大量节点同时
// 建立代理链路、创建连接和向前端广播结果，拖慢整个桌面进程。
func (a *App) BrowserProxyBatchTestSpeed(proxyIds []string, concurrency int) []ProxyTestResult {
	return a.browserProxyBatchTestSpeed(proxyIds, concurrency, "unknown")
}

func excludeLocalApplicationProxyFromBatch(proxyIDs []string) []string {
	filtered := make([]string, 0, len(proxyIDs))
	for _, proxyID := range proxyIDs {
		if strings.EqualFold(strings.TrimSpace(proxyID), "__local__") {
			continue
		}
		filtered = append(filtered, proxyID)
	}
	return filtered
}

func (a *App) browserProxyBatchTestSpeed(proxyIds []string, concurrency int, trigger string) []ProxyTestResult {
	proxyIds = excludeLocalApplicationProxyFromBatch(proxyIds)
	if len(proxyIds) == 0 {
		return []ProxyTestResult{}
	}
	concurrency = normalizeProxyProbeConcurrency(concurrency, maxBrowserProxySpeedConcurrency, maxBrowserProxySpeedConcurrency, len(proxyIds))
	proxies := a.getLatestProxies()
	trigger = normalizeProxyProbeTrigger(trigger)
	workerTrigger := batchProxyProbeTrigger(trigger)
	runID := newProxyProbeRunID("speed-batch")
	startedAt := time.Now()
	probeLog := logger.New("ProxyProbe")
	probeLog.Info("批量测延迟开始",
		logger.F("run_id", runID),
		logger.F("trigger", trigger),
		logger.F("count", len(proxyIds)),
		logger.F("concurrency", concurrency),
	)
	results := make([]ProxyTestResult, len(proxyIds))
	type speedJob struct {
		Idx     int
		ProxyId string
	}
	jobs := make(chan speedJob)
	var wg sync.WaitGroup

	// 固定大小 worker 池，避免大量代理时创建过多 goroutine
	for worker := 0; worker < concurrency; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				if a.ctx != nil {
					a.emitProxyTestResultEvent("proxy:speed:result", proxyLatencyProgressResult(job.ProxyId))
				}
				result := proxyProbeExecutionToTestResult(a.proxyProbeService.probe(job.ProxyId, ProxyProbeLatency, nil, proxyProbeOptions{
					Persist: true, Trigger: workerTrigger, Proxies: proxies,
				}))
				results[job.Idx] = result
				// 按单条结果通知前端，前端会按动画帧合并状态更新，既能实时显示又避免
				// 每个结果都触发一次完整页面重渲染。
				if a.ctx != nil {
					a.emitProxyTestResultEvent("proxy:speed:result", result)
				}

			}
		}()
	}

	for i, pid := range proxyIds {
		jobs <- speedJob{Idx: i, ProxyId: pid}
	}
	close(jobs)

	wg.Wait()

	a.emitBrowserProxiesUpdated()
	failedCount := 0
	for _, result := range results {
		if !result.Ok {
			failedCount++
		}
	}
	probeLog.Info("批量测延迟完成",
		logger.F("run_id", runID),
		logger.F("trigger", trigger),
		logger.F("count", len(results)),
		logger.F("success", len(results)-failedCount),
		logger.F("failed", failedCount),
		logger.F("duration_ms", time.Since(startedAt).Milliseconds()),
	)
	return results
}

// BrowserProxyPreviewBatchTestSpeed 批量测试导入预览里的临时代理，不持久化结果。
func (a *App) BrowserProxyPreviewBatchTestSpeed(items []ProxyPreviewTestInput, concurrency int) []ProxyTestResult {
	if len(items) == 0 {
		return []ProxyTestResult{}
	}
	concurrency = normalizeProxyProbeConcurrency(concurrency, maxBrowserProxySpeedConcurrency, maxBrowserProxySpeedConcurrency, len(items))

	proxies := append([]config.BrowserProxy{}, a.getLatestProxies()...)
	proxies = append(proxies, previewInputsToBrowserProxies(items)...)
	results := make([]ProxyTestResult, len(items))
	type speedJob struct {
		Idx     int
		ProxyId string
	}
	jobs := make(chan speedJob)
	var wg sync.WaitGroup

	for worker := 0; worker < concurrency; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				if a.ctx != nil {
					a.emitProxyTestResultEvent("proxy:preview:speed:result", proxyLatencyProgressResult(job.ProxyId))
				}
				var policy *config.BrowserProxyProbePolicy
				for _, item := range items {
					if strings.EqualFold(item.ProxyId, job.ProxyId) {
						parsed := parseProxyProbePolicy(item.ProbePolicyJSON, "direct")
						policy = &parsed
						break
					}
				}
				result := proxyProbeExecutionToTestResult(a.proxyProbeService.ProbePreview(job.ProxyId, ProxyProbeLatency, policy, proxies))
				results[job.Idx] = result
				if a.ctx != nil {
					a.emitProxyTestResultEvent("proxy:preview:speed:result", result)
				}
			}
		}()
	}

	for i, item := range items {
		jobs <- speedJob{Idx: i, ProxyId: strings.TrimSpace(item.ProxyId)}
	}
	close(jobs)

	wg.Wait()
	return results
}

// BrowserProxyCheckIPHealth 通过 Trace 专属接口检测单个代理的出口 IP 健康信息，
// 成功后再异步排队补充 IPPure 风险数据。
func (a *App) BrowserProxyCheckIPHealth(proxyId string) ProxyIPHealthResult {
	return a.browserProxyCheckIPHealthWithRunID(proxyId, newProxyProbeRunID("manual-health"))
}

func (a *App) browserProxyCheckIPHealthWithRunID(proxyId, runID string) ProxyIPHealthResult {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		runID = newProxyProbeRunID("manual-health")
	}
	proxies := a.getLatestProxies()
	execution := a.proxyProbeService.probe(proxyId, ProxyProbeIPHealth, nil, proxyProbeOptions{
		RunID: runID, Persist: true, Trigger: "manual", Proxies: proxies,
		Progress: a.proxyIPHealthProgressEmitter("proxy:iphealth:result", proxyId, runID),
	})
	result := proxyProbeExecutionToIPHealthResult(execution, proxies)
	a.emitBrowserProxiesUpdated()
	if a.ctx != nil {
		a.emitProxyIPHealthResultEvent("proxy:iphealth:result", result)
	}
	return result
}

func (a *App) proxyIPHealthProgressEmitter(eventName, proxyID, runID string) func(stage string) {
	return func(stage string) {
		if a == nil || a.ctx == nil || strings.TrimSpace(proxyID) == "" || strings.TrimSpace(stage) == "" {
			return
		}
		a.emitProxyIPHealthResultEvent(eventName, ProxyIPHealthResult{
			ProxyId:      proxyID,
			ProbeRunID:   runID,
			Source:       "trace-cloudflare",
			Status:       "progress",
			FailureStage: stage,
			RawData:      map[string]interface{}{},
			UpdatedAt:    time.Now().Format(time.RFC3339),
		})
	}
}

// StartBrowserProxyCheckIPHealth starts a user-requested single-node probe and
// returns immediately. The final result is delivered by proxy:iphealth:result;
// long-running bridge startup/fallback work must never occupy the UI IPC call.
func (a *App) StartBrowserProxyCheckIPHealth(proxyId string, requestedRunIDs ...string) ProxyIPHealthResult {
	proxyId = strings.TrimSpace(proxyId)
	runID := ""
	if len(requestedRunIDs) > 0 {
		runID = strings.TrimSpace(requestedRunIDs[0])
	}
	if runID == "" {
		runID = newProxyProbeRunID("manual-health")
	}
	queued := ProxyIPHealthResult{
		ProxyId: proxyId, ProbeRunID: runID, Source: "trace-cloudflare", Status: "queued",
		RawData: map[string]interface{}{}, UpdatedAt: time.Now().Format(time.RFC3339),
	}
	if proxyId == "" {
		queued.Status = ProxyProbeConfigError
		queued.Error = "代理 ID 不能为空"
		return queued
	}
	if a == nil || a.proxyProbeService == nil {
		queued.Status = ProxyProbeConfigError
		queued.Error = "代理健康检测服务尚未初始化"
		return queued
	}
	a.manualProxyHealthMu.Lock()
	if a.manualProxyHealthActive == nil {
		a.manualProxyHealthActive = make(map[string]string)
	}
	key := strings.ToLower(proxyId)
	if activeRunID, exists := a.manualProxyHealthActive[key]; exists {
		queued.ProbeRunID = activeRunID
		a.manualProxyHealthMu.Unlock()
		return queued
	}
	a.manualProxyHealthActive[key] = runID
	a.manualProxyHealthMu.Unlock()

	go func() {
		defer func() {
			a.manualProxyHealthMu.Lock()
			delete(a.manualProxyHealthActive, key)
			a.manualProxyHealthMu.Unlock()
		}()
		result := a.browserProxyCheckIPHealthWithRunID(proxyId, runID)
		a.storeManualIPHealthResult(proxyId, runID, result)
	}()
	return queued
}

// manualIPHealthCacheTTL 手动 IP 健康检测结果的内存保留时长。结果事件
// （proxy:iphealth:result）偶尔会在事件通道上丢失，前端看门狗触发时通过
// BrowserProxyGetManualIPHealthResult 查询该缓存，避免把成功的检测误报为超时。
const manualIPHealthCacheTTL = 3 * time.Minute

type manualIPHealthCacheEntry struct {
	RunID  string
	Result ProxyIPHealthResult
	Stored time.Time
}

func (a *App) storeManualIPHealthResult(proxyId, runID string, result ProxyIPHealthResult) {
	if a == nil || strings.TrimSpace(proxyId) == "" {
		return
	}
	a.manualIPHealthCacheMu.Lock()
	if a.manualIPHealthCache == nil {
		a.manualIPHealthCache = make(map[string]manualIPHealthCacheEntry)
	}
	a.manualIPHealthCache[strings.ToLower(proxyId)] = manualIPHealthCacheEntry{
		RunID:  runID,
		Result: result,
		Stored: time.Now(),
	}
	a.manualIPHealthCacheMu.Unlock()
}

// BrowserProxyGetManualIPHealthResult 返回最近一次手动 IP 健康检测的最终结果。
// runID 非空时要求精确匹配，避免返回旧一轮检测的过期结果；未命中返回 queued
// 状态（即"暂无结果"），调用方据此决定是否真的报超时。
func (a *App) BrowserProxyGetManualIPHealthResult(proxyId, runID string) ProxyIPHealthResult {
	notFound := ProxyIPHealthResult{
		ProxyId: proxyId, ProbeRunID: runID, Source: "trace-cloudflare", Status: "queued",
		RawData: map[string]interface{}{}, UpdatedAt: time.Now().Format(time.RFC3339),
	}
	if a == nil || strings.TrimSpace(proxyId) == "" {
		notFound.Error = "代理 ID 不能为空"
		return notFound
	}
	key := strings.ToLower(proxyId)
	a.manualIPHealthCacheMu.Lock()
	if a.manualIPHealthCache == nil {
		a.manualIPHealthCache = make(map[string]manualIPHealthCacheEntry)
	}
	now := time.Now()
	for cachedKey, entry := range a.manualIPHealthCache {
		if now.Sub(entry.Stored) > manualIPHealthCacheTTL {
			delete(a.manualIPHealthCache, cachedKey)
		}
	}
	entry, exists := a.manualIPHealthCache[key]
	a.manualIPHealthCacheMu.Unlock()
	if !exists || now.Sub(entry.Stored) > manualIPHealthCacheTTL {
		return notFound
	}
	if strings.TrimSpace(runID) != "" && entry.RunID != runID {
		return notFound
	}
	return entry.Result
}

// BrowserProxyBatchCheckIPHealth 批量并发检测代理出口 IP 健康信息。
// 主健康请求和代理桥接都比普通测延迟更重，单独设置并发上限。
func (a *App) BrowserProxyBatchCheckIPHealth(proxyIds []string, concurrency int) []ProxyIPHealthResult {
	return a.browserProxyBatchCheckIPHealth(proxyIds, concurrency, "unknown")
}

func (a *App) browserProxyBatchCheckIPHealth(proxyIds []string, concurrency int, trigger string) []ProxyIPHealthResult {
	proxyIds = excludeLocalApplicationProxyFromBatch(proxyIds)
	if len(proxyIds) == 0 {
		return []ProxyIPHealthResult{}
	}
	concurrency = normalizeProxyProbeConcurrency(concurrency, maxBrowserProxyIPHealthConcurrency, maxBrowserProxyIPHealthConcurrency, len(proxyIds))

	proxies := a.getLatestProxies()
	trigger = normalizeProxyProbeTrigger(trigger)
	workerTrigger := batchProxyProbeTrigger(trigger)
	runID := newProxyProbeRunID("health-batch")
	startedAt := time.Now()
	probeLog := logger.New("ProxyProbe")
	probeLog.Info("批量 IP 健康检测开始",
		logger.F("run_id", runID),
		logger.F("trigger", trigger),
		logger.F("count", len(proxyIds)),
		logger.F("concurrency", concurrency),
	)
	results := make([]ProxyIPHealthResult, len(proxyIds))
	executions := make([]ProxyProbeExecutionResult, len(proxyIds))
	type healthJob struct {
		Idx     int
		ProxyId string
	}
	jobs := make(chan healthJob)
	var wg sync.WaitGroup

	for worker := 0; worker < concurrency; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				itemRunID := fmt.Sprintf("%s-%d", runID, job.Idx+1)
				execution := a.proxyProbeService.probe(job.ProxyId, ProxyProbeIPHealth, nil, proxyProbeOptions{
					RunID: itemRunID, Persist: true, Trigger: workerTrigger, Proxies: proxies,
					Progress: a.proxyIPHealthProgressEmitter("proxy:iphealth:result", job.ProxyId, itemRunID),
				})
				executions[job.Idx] = execution
				result := proxyProbeExecutionToIPHealthResult(execution, proxies)
				results[job.Idx] = result
				if a.ctx != nil {
					a.emitProxyIPHealthResultEvent("proxy:iphealth:result", result)
				}
			}
		}()
	}

	for i, pid := range proxyIds {
		jobs <- healthJob{Idx: i, ProxyId: pid}
	}
	close(jobs)

	wg.Wait()

	deleteIDs := []string{}
	if strings.EqualFold(strings.TrimSpace(trigger), "manual-button") {
		deleteIDs = confirmedFailedProxyIDs(executions)
	}
	cleanup := a.removeConfirmedFailedProxies(deleteIDs, trigger)
	if len(cleanup.Deleted) == 0 {
		a.emitBrowserProxiesUpdated()
		a.reconcileRunningSwitchBridges(nil)
	}
	// The authoritative trace-cloudflare results above are complete and visible
	// before optional IPPure/risk aggregation begins. The round is serialized in
	// the background and never participates in this batch's worker concurrency.
	if a.proxyProbeService != nil {
		a.proxyProbeService.scheduleRiskSupplementRound(proxyIds, trigger)
	}
	failedCount := 0
	for _, result := range results {
		if !result.Ok {
			failedCount++
		}
	}
	probeLog.Info("批量 IP 健康检测完成",
		logger.F("run_id", runID),
		logger.F("trigger", trigger),
		logger.F("count", len(results)),
		logger.F("success", len(results)-failedCount),
		logger.F("failed", failedCount),
		logger.F("duration_ms", time.Since(startedAt).Milliseconds()),
	)
	return results
}

func batchProxyProbeTrigger(trigger string) string {
	trigger = normalizeProxyProbeTrigger(trigger)
	if strings.HasSuffix(strings.ToLower(trigger), "-batch") {
		return trigger
	}
	return trigger + "-batch"
}

// BrowserProxyPreviewBatchCheckIPHealth 批量检测导入预览里的临时代理出口 IP，不持久化结果。
func (a *App) BrowserProxyPreviewBatchCheckIPHealth(items []ProxyPreviewTestInput, concurrency int) []ProxyIPHealthResult {
	if len(items) == 0 {
		return []ProxyIPHealthResult{}
	}
	concurrency = normalizeProxyProbeConcurrency(concurrency, maxBrowserProxyIPHealthConcurrency, maxBrowserProxyIPHealthConcurrency, len(items))

	proxies := append([]config.BrowserProxy{}, a.getLatestProxies()...)
	proxies = append(proxies, previewInputsToBrowserProxies(items)...)
	runID := newProxyProbeRunID("preview-health-batch")
	results := make([]ProxyIPHealthResult, len(items))
	type healthJob struct {
		Idx     int
		ProxyId string
	}
	jobs := make(chan healthJob)
	var wg sync.WaitGroup

	for worker := 0; worker < concurrency; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				itemRunID := fmt.Sprintf("%s-%d", runID, job.Idx+1)
				var policy *config.BrowserProxyProbePolicy
				for _, item := range items {
					if strings.EqualFold(item.ProxyId, job.ProxyId) {
						parsed := parseProxyProbePolicy(item.ProbePolicyJSON, "direct")
						policy = &parsed
						break
					}
				}
				execution := a.proxyProbeService.probe(job.ProxyId, ProxyProbeIPHealth, policy, proxyProbeOptions{
					RunID: itemRunID, Persist: false, Trigger: "preview", Proxies: proxies,
					Progress: a.proxyIPHealthProgressEmitter("proxy:preview:iphealth:result", job.ProxyId, itemRunID),
				})
				result := proxyProbeExecutionToIPHealthResult(execution, proxies)
				results[job.Idx] = result
				if a.ctx != nil {
					a.emitProxyIPHealthResultEvent("proxy:preview:iphealth:result", result)
				}
			}
		}()
	}

	for i, item := range items {
		jobs <- healthJob{Idx: i, ProxyId: strings.TrimSpace(item.ProxyId)}
	}
	close(jobs)

	wg.Wait()
	// Import/subscription preview follows the same two-stage contract as saved
	// nodes: return the authoritative health batch first, then enrich one preview
	// row at a time without delaying the dialog or the next main-health chunk.
	if a.proxyProbeService != nil {
		a.proxyProbeService.schedulePreviewRiskSupplementRound(proxies, results, "import-preview")
	}
	return results
}

func previewInputsToBrowserProxies(items []ProxyPreviewTestInput) []config.BrowserProxy {
	proxies := make([]config.BrowserProxy, 0, len(items))
	for _, item := range items {
		proxyId := strings.TrimSpace(item.ProxyId)
		if proxyId == "" {
			continue
		}
		proxies = append(proxies, config.BrowserProxy{
			ProxyId:             proxyId,
			ProxyConfig:         strings.TrimSpace(item.ProxyConfig),
			ProbePolicyJSON:     strings.TrimSpace(item.ProbePolicyJSON),
			AllowAutoProbeFront: true,
		})
	}
	return proxies
}

func proxyProbeExecutionToTestResult(result ProxyProbeExecutionResult) ProxyTestResult {
	return ProxyTestResult{
		ProxyId: result.ProxyID, Ok: result.OK, LatencyMs: result.Latency, Error: result.Error,
		Status: result.Meta.Status, ProbeMode: result.Meta.ProbeMode,
		ActualFrontProxyId: result.Meta.ActualFrontProxyId, FrontSelection: result.Meta.FrontSelection,
		FailureStage: result.Meta.FailureStage,
	}
}

func proxyLatencyProgressResult(proxyID string) ProxyTestResult {
	return ProxyTestResult{
		ProxyId:      strings.TrimSpace(proxyID),
		LatencyMs:    -1,
		Status:       "progress",
		FailureStage: "latency_request",
	}
}

func proxyProbeExecutionToIPHealthResult(result ProxyProbeExecutionResult, proxies []config.BrowserProxy) ProxyIPHealthResult {
	health := buildProxyIPHealthResult(result.ProxyID, result.Data, errorFromString(result.Error))
	health.ProbeRunID = result.RunID
	health.Status = result.Meta.Status
	health.ProbeMode = result.Meta.ProbeMode
	health.ActualFrontProxyId = result.Meta.ActualFrontProxyId
	health.FrontSelection = result.Meta.FrontSelection
	health.FailureStage = result.Meta.FailureStage
	preserveProxyHealthLocation(&health, proxies)
	preserveProxyRiskSupplement(&health, proxies)
	return health
}

func buildProxyIPHealthResult(proxyId string, data map[string]interface{}, err error) ProxyIPHealthResult {
	if err != nil {
		return ProxyIPHealthResult{
			ProxyId:   proxyId,
			Ok:        false,
			Source:    "trace-cloudflare",
			Error:     err.Error(),
			RawData:   map[string]interface{}{},
			UpdatedAt: time.Now().Format(time.RFC3339),
		}
	}

	if data == nil {
		data = map[string]interface{}{}
	}

	source := mapString(data, "source")
	if source == "" {
		source = "trace-cloudflare"
	}
	return ProxyIPHealthResult{
		ProxyId:        proxyId,
		Ok:             true,
		Source:         source,
		Error:          "",
		IP:             mapString(data, "ip"),
		FraudScore:     mapInt64(data, "fraudScore"),
		IsResidential:  mapBool(data, "isResidential"),
		IsBroadcast:    mapBool(data, "isBroadcast"),
		Country:        mapString(data, "country"),
		Region:         mapString(data, "region"),
		City:           mapString(data, "city"),
		AsOrganization: mapString(data, "asOrganization"),
		RawData:        data,
		UpdatedAt:      time.Now().Format(time.RFC3339),
	}
}

// preserveProxyHealthLocation keeps the last known location on a failed
// probe. A failed probe has no new IP metadata, but the route editor still
// needs to know that the failed node used to satisfy a country/region rule so
// it can warn when that location no longer has any healthy candidates.
func preserveProxyHealthLocation(result *ProxyIPHealthResult, proxies []BrowserProxy) {
	if result == nil || result.Ok {
		return
	}
	item, found := findBrowserProxyByID(proxies, result.ProxyId)
	if !found {
		return
	}
	previous, ok := parseProxyIPHealth(item.LastIPHealthJSON)
	if !ok {
		return
	}
	if result.Country == "" {
		result.Country = previous.Country
	}
	if result.Region == "" {
		result.Region = previous.Region
	}
	if result.City == "" {
		result.City = previous.City
	}
	if result.RawData == nil {
		result.RawData = map[string]interface{}{}
	}
	for _, key := range []string{
		"countryCode", "country_code", "countryCode2", "country_code2",
		"countryIso", "country_iso", "countryIsoCode", "country_iso_code",
		"isoCode", "iso_code",
	} {
		if _, exists := result.RawData[key]; exists {
			continue
		}
		if value, exists := previous.RawData[key]; exists {
			result.RawData[key] = value
		}
	}
}

// preserveProxyRiskSupplement keeps the latest slow multi-provider enrichment while
// the authoritative Worker refreshes connectivity and exit metadata. Risk
// fields are retained only while the observed exit IP remains unchanged.
func preserveProxyRiskSupplement(result *ProxyIPHealthResult, proxies []BrowserProxy) {
	if result == nil || !result.Ok || strings.TrimSpace(result.IP) == "" {
		return
	}
	item, found := findBrowserProxyByID(proxies, result.ProxyId)
	previous := ProxyIPHealthResult{}
	ok := false
	if found {
		previous, ok = parseProxyIPHealth(item.LastIPHealthJSON)
		ok = ok && previous.Ok && strings.EqualFold(strings.TrimSpace(previous.IP), strings.TrimSpace(result.IP))
	}
	if !ok {
		// The same transport may exist in several saved resource categories.
		// Reuse its already completed slow supplement instead of replacing it
		// with an empty "pending" result when another row is checked.
		previous, ok = reusableEquivalentRiskHealth(*result, proxies)
		if !ok {
			return
		}
	}
	if result.RawData == nil {
		result.RawData = map[string]interface{}{}
	}
	for _, key := range []string{"riskSupplement", "riskSupplementStatus", "riskSupplementCheckedAt", "riskSupplementNextRetryAt", "riskSupplementError", "riskSupplementSource", "riskSupplementHistory", "riskSupplementLastAttempt", "riskSupplementLastAttemptAt", "riskSupplementLastAttemptStatus", "riskSupplementStale"} {
		if value, exists := previous.RawData[key]; exists {
			result.RawData[key] = value
		}
	}
	if _, exists := previous.RawData["riskSupplementCheckedAt"]; exists {
		result.FraudScore = previous.FraudScore
		result.IsResidential = previous.IsResidential
		result.IsBroadcast = previous.IsBroadcast
	}
}

func (a *App) persistProxyIPHealthResult(result ProxyIPHealthResult) bool {
	if a == nil || a.browserMgr == nil || a.browserMgr.ProxyDAO == nil {
		return false
	}
	proxies := a.getLatestProxies()
	target, found := findBrowserProxyByID(proxies, result.ProxyId)
	if !found {
		return false
	}
	return a.persistEquivalentProxyHealthResult(config.BrowserProxy(target), result, proxies, false) > 0
}

func mapString(m map[string]interface{}, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return s
	default:
		return fmt.Sprint(v)
	}
}

func mapInt64(m map[string]interface{}, key string) int64 {
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	switch n := v.(type) {
	case int:
		return int64(n)
	case int8:
		return int64(n)
	case int16:
		return int64(n)
	case int32:
		return int64(n)
	case int64:
		return n
	case uint:
		return int64(n)
	case uint8:
		return int64(n)
	case uint16:
		return int64(n)
	case uint32:
		return int64(n)
	case uint64:
		return int64(n)
	case float32:
		return int64(n)
	case float64:
		return int64(n)
	case json.Number:
		if iv, err := n.Int64(); err == nil {
			return iv
		}
		if fv, err := n.Float64(); err == nil {
			return int64(fv)
		}
	case string:
		if iv, err := strconv.ParseInt(n, 10, 64); err == nil {
			return iv
		}
		if fv, err := strconv.ParseFloat(n, 64); err == nil {
			return int64(fv)
		}
	}
	return 0
}

func mapBool(m map[string]interface{}, key string) bool {
	v, ok := m[key]
	if !ok || v == nil {
		return false
	}
	switch b := v.(type) {
	case bool:
		return b
	case string:
		return strings.EqualFold(b, "true") || b == "1"
	case int:
		return b != 0
	case int64:
		return b != 0
	case float64:
		return b != 0
	}
	return false
}

// getLatestProxies 获取最新的代理列表，优先从数据库读取。
// 维护协调器可能在 App 配置未完成初始化（测试环境）时触发，需防御 nil。
func (a *App) getLatestProxies() []BrowserProxy {
	if a.browserMgr != nil && a.browserMgr.ProxyDAO != nil {
		if list, err := a.browserMgr.ProxyDAO.List(); err == nil {
			if a.config != nil {
				a.config.Browser.Proxies = append([]BrowserProxy{}, list...)
			}
			return list
		}
	}
	_ = a.refreshConfigCacheFromDiskIfPresent()
	if a.config == nil {
		return []BrowserProxy{}
	}
	return append([]BrowserProxy{}, a.config.Browser.Proxies...)
}

func (a *App) SaveBrowserProxies(proxies []BrowserProxy) error {
	a.proxySourceMutationMu.Lock()
	defer a.proxySourceMutationMu.Unlock()
	log := logger.New("Browser")
	normalized := make([]BrowserProxy, 0, len(proxies))
	usedProxyIDs := make(map[string]struct{}, len(proxies))
	for i, item := range proxies {
		proxyName := strings.TrimSpace(item.ProxyName)
		proxyConfig := strings.TrimSpace(item.ProxyConfig)
		if proxyName == "" || proxyConfig == "" {
			continue
		}
		proxyId := strings.TrimSpace(item.ProxyId)
		if proxyId == "" {
			proxyId = generateUUID()
		}
		proxyIDKey := strings.ToLower(proxyId)
		if _, duplicated := usedProxyIDs[proxyIDKey]; duplicated {
			if proxyIDKey == "__direct__" || proxyIDKey == "__local__" {
				continue
			}
			for {
				proxyId = generateUUID()
				proxyIDKey = strings.ToLower(proxyId)
				if _, exists := usedProxyIDs[proxyIDKey]; !exists {
					break
				}
			}
			log.Warn("检测到重复代理隐藏 ID，已分配新的动态 ID",
				logger.F("proxy_name", proxyName), logger.F("new_proxy_id", proxyId))
		}
		usedProxyIDs[proxyIDKey] = struct{}{}
		sourceURL := strings.TrimSpace(item.SourceURL)
		sourceID := strings.TrimSpace(item.SourceID)
		sourceDisplayName := strings.TrimSpace(item.SourceDisplayName)
		sourceNamePrefix := strings.TrimSpace(item.SourceNamePrefix)
		sourceFilterJSON := strings.TrimSpace(item.SourceFilterJSON)
		sourceLastRefreshAt := strings.TrimSpace(item.SourceLastRefreshAt)
		sourceRefreshIntervalM := item.SourceRefreshIntervalM
		if sourceRefreshIntervalM < 0 {
			sourceRefreshIntervalM = 0
		}
		if sourceRefreshIntervalM > browser.MaxProxyMaintenanceIntervalM {
			sourceRefreshIntervalM = browser.MaxProxyMaintenanceIntervalM
		}
		sourceAutoRefresh := item.SourceAutoRefresh && sourceURL != ""
		if sourceAutoRefresh && sourceRefreshIntervalM < browser.MinProxyMaintenanceIntervalM {
			sourceRefreshIntervalM = browser.MinProxyMaintenanceIntervalM
		}
		if !sourceAutoRefresh {
			sourceRefreshIntervalM = 0
		}
		if sourceURL == "" {
			sourceID = ""
			sourceDisplayName = ""
			sourceNamePrefix = ""
			sourceFilterJSON = ""
			sourceLastRefreshAt = ""
			sourceAutoRefresh = false
			sourceRefreshIntervalM = 0
		}
		normalized = append(normalized, BrowserProxy{
			ProxyId:                proxyId,
			ProxyName:              proxyName,
			ProxyConfig:            proxyConfig,
			DnsServers:             strings.TrimSpace(item.DnsServers),
			GroupName:              strings.TrimSpace(item.GroupName),
			SourceID:               sourceID,
			SourceURL:              sourceURL,
			SourceDisplayName:      sourceDisplayName,
			SourceNamePrefix:       sourceNamePrefix,
			SourceFilterJSON:       sourceFilterJSON,
			SourceAutoRefresh:      sourceAutoRefresh,
			SourceRefreshIntervalM: sourceRefreshIntervalM,
			SourceLastRefreshAt:    sourceLastRefreshAt,
			LastLatencyMs:          item.LastLatencyMs,
			LastTestOk:             item.LastTestOk,
			LastTestedAt:           strings.TrimSpace(item.LastTestedAt),
			LastIPHealthJSON:       strings.TrimSpace(item.LastIPHealthJSON),
			ProbePolicyJSON:        strings.TrimSpace(item.ProbePolicyJSON),
			LastProbeMetaJSON:      strings.TrimSpace(item.LastProbeMetaJSON),
			AllowAutoProbeFront:    item.AllowAutoProbeFront,
			SortOrder:              i,
		})
	}

	// 确保内置代理始终存在（直连 + 应用代理）
	builtins := []BrowserProxy{
		{ProxyId: "__direct__", ProxyName: "直连（不走代理）", ProxyConfig: "direct://"},
		{ProxyId: "__local__", ProxyName: "应用代理", ProxyConfig: "http://127.0.0.1:7890"},
	}
	for _, b := range builtins {
		found := false
		for _, p := range normalized {
			if p.ProxyId == b.ProxyId {
				found = true
				break
			}
		}
		if !found {
			normalized = append([]BrowserProxy{b}, normalized...)
		}
	}
	normalized = normalizeBuiltinProxyNames(normalized)

	a.config.Browser.Proxies = normalized

	// 优先写入 SQLite
	if a.browserMgr.ProxyDAO != nil {
		existing, err := a.browserMgr.ProxyDAO.List()
		if err != nil {
			log.Error("查询代理列表失败", logger.F("error", err))
			return err
		}
		existingByID := make(map[string]BrowserProxy, len(existing))
		for _, item := range existing {
			existingByID[strings.ToLower(strings.TrimSpace(item.ProxyId))] = item
		}
		nextIDs := make(map[string]struct{}, len(normalized))
		for _, p := range normalized {
			nextIDs[p.ProxyId] = struct{}{}
		}
		deletedCount := 0
		removedIDs := make([]string, 0)
		for _, existingProxy := range existing {
			proxyId := strings.TrimSpace(existingProxy.ProxyId)
			if proxyId == "" {
				continue
			}
			if _, ok := nextIDs[proxyId]; ok {
				continue
			}
			if err := a.browserMgr.ProxyDAO.Delete(proxyId); err != nil {
				log.Error("删除已移除代理失败", logger.F("proxy_id", proxyId), logger.F("error", err))
				return err
			}
			deletedCount++
			removedIDs = append(removedIDs, proxyId)
		}
		for _, p := range normalized {
			if prior, ok := existingByID[strings.ToLower(strings.TrimSpace(p.ProxyId))]; ok && proxyRuntimeIdentity(prior) == proxyRuntimeIdentity(p) && prior.ProbePolicyJSON == p.ProbePolicyJSON && prior.SourceID == p.SourceID {
				p.LastLatencyMs, p.LastTestOk, p.LastTestedAt = prior.LastLatencyMs, prior.LastTestOk, prior.LastTestedAt
				p.LastIPHealthJSON, p.LastProbeMetaJSON = prior.LastIPHealthJSON, prior.LastProbeMetaJSON
			}
			if err := a.browserMgr.ProxyDAO.Upsert(p); err != nil {
				log.Error("代理保存失败", logger.F("proxy_id", p.ProxyId), logger.F("error", err))
				return err
			}
		}
		// A subscription may be saved repeatedly with different group/prefix
		// rules. Backfill new rows from an identical already-checked transport
		// instead of showing a blank IP-health column and probing it again.
		latest := a.reconcileEquivalentProxyHealth(a.getLatestProxies())
		a.config.Browser.Proxies = append([]BrowserProxy{}, latest...)
		if err := a.persistBrowserProxySnapshot(latest); err != nil {
			log.Error("同步代理持久快照失败", logger.F("error", err))
			return err
		}
		if a.proxyProbeService != nil {
			a.proxyProbeService.scheduleStoredRiskSupplements(latest)
			newHealthIDs := make([]string, 0)
			for _, item := range latest {
				if shouldSkipProxyMaintenance(item) || strings.TrimSpace(item.LastIPHealthJSON) != "" {
					continue
				}
				previous, existed := existingByID[strings.ToLower(strings.TrimSpace(item.ProxyId))]
				if !existed || strings.TrimSpace(previous.ProxyConfig) != strings.TrimSpace(item.ProxyConfig) {
					newHealthIDs = append(newHealthIDs, item.ProxyId)
				}
			}
			if len(newHealthIDs) > 0 {
				go a.browserProxyBatchCheckIPHealth(newHealthIDs, maxBrowserProxyIPHealthConcurrency, "resource-save")
			}
		}
		log.Info("代理列表已差异保存到数据库", logger.F("count", len(normalized)), logger.F("deleted", deletedCount))
		if len(removedIDs) > 0 {
			a.afterProxyCatalogChanged(removedIDs)
		} else {
			a.reconcileProfileProxyBindings()
			a.emitBrowserProxiesUpdated()
		}
		a.emitProfileDataUpdated()
		return nil
	}

	// 降级：写入 proxies.yaml
	if err := a.persistBrowserProxySnapshot(normalized); err != nil {
		log.Error("代理列表保存失败", logger.F("error", err))
		return err
	}
	a.reconcileProfileProxyBindings()
	a.emitBrowserProxiesUpdated()
	a.emitProfileDataUpdated()
	return nil
}

// ============================================================================
// 文件系统 API
// ============================================================================

// OpenUserDataDir 在资源管理器中打开用户数据目录
func (a *App) OpenUserDataDir(userDataDir string) error {
	log := logger.New("Browser")
	if err := a.refreshConfigCacheFromDiskIfPresent(); err != nil {
		log.Error("浏览器配置重载失败", logger.F("error", err))
		return fmt.Errorf("浏览器配置重载失败: %w", err)
	}

	// 解析完整路径
	userDataDir = strings.TrimSpace(userDataDir)
	if userDataDir == "" {
		return fmt.Errorf("用户数据目录不能为空")
	}

	var fullPath string
	if filepath.IsAbs(userDataDir) {
		fullPath = userDataDir
	} else {
		root := strings.TrimSpace(a.config.Browser.UserDataRoot)
		if root == "" {
			root = "data"
		}
		root = a.resolveAppPath(root)
		fullPath = filepath.Join(root, userDataDir)
	}
	if RuntimeUsesPortableLayout(a.appRoot) {
		var err error
		fullPath, err = ResolveManagedRuntimePath(a.appRoot, fullPath)
		if err != nil {
			return err
		}
	}

	// 检查目录是否存在
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		// 目录不存在，尝试创建
		if err := os.MkdirAll(fullPath, 0755); err != nil {
			log.Error("创建用户数据目录失败", logger.F("path", fullPath), logger.F("error", err))
			return fmt.Errorf("创建目录失败: %v", err)
		}
	}

	// 获取绝对路径
	absPath, err := filepath.Abs(fullPath)
	if err != nil {
		log.Error("获取绝对路径失败", logger.F("path", fullPath), logger.F("error", err))
		return err
	}

	if err := openPathInFileManager(absPath); err != nil {
		log.Error("打开资源管理器失败", logger.F("path", absPath), logger.F("error", err))
		return fmt.Errorf("打开目录失败 %s: %w", absPath, err)
	}

	log.Info("已打开用户数据目录", logger.F("path", absPath))
	return nil
}

// OpenCorePath 在资源管理器中打开内核路径
func (a *App) OpenCorePath(corePath string) error {
	log := logger.New("Browser")

	corePath = strings.TrimSpace(corePath)
	if corePath == "" {
		return fmt.Errorf("内核路径不能为空")
	}

	fullPath, err := ResolveManagedRuntimePath(a.appRoot, corePath)
	if err != nil {
		return err
	}

	// 检查目录是否存在
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		return fmt.Errorf("路径不存在: %s", fullPath)
	}

	// 获取绝对路径
	absPath, err := filepath.Abs(fullPath)
	if err != nil {
		log.Error("获取绝对路径失败", logger.F("path", fullPath), logger.F("error", err))
		return err
	}

	if err := openPathInFileManager(absPath); err != nil {
		log.Error("打开资源管理器失败", logger.F("path", absPath), logger.F("error", err))
		return fmt.Errorf("打开路径失败 %s: %w", absPath, err)
	}

	log.Info("已打开内核路径", logger.F("path", absPath))
	return nil
}

// openPathInFileManager 调用系统文件管理器打开路径。
// Windows 下不能复用 hideWindow，否则可能导致资源管理器窗口被隐藏。
func openPathInFileManager(absPath string) error {
	info, err := os.Stat(absPath)
	if err != nil {
		return err
	}

	switch goruntime.GOOS {
	case "windows":
		if info.IsDir() {
			return startWindowsExplorer(absPath)
		}
		return startWindowsExplorer("/select," + absPath)
	case "darwin":
		if info.IsDir() {
			return exec.Command("open", absPath).Start()
		}
		return exec.Command("open", "-R", absPath).Start()
	default:
		target := absPath
		if !info.IsDir() {
			target = filepath.Dir(absPath)
		}
		return exec.Command("xdg-open", target).Start()
	}
}

func startWindowsExplorer(args ...string) error {
	explorerPath := windowsExplorerPath()
	if err := exec.Command(explorerPath, args...).Start(); err != nil {
		if explorerPath != "explorer.exe" {
			if fallbackErr := exec.Command("explorer.exe", args...).Start(); fallbackErr == nil {
				return nil
			}
		}
		return err
	}
	return nil
}

func windowsExplorerPath() string {
	for _, envName := range []string{"WINDIR", "SystemRoot"} {
		root := strings.TrimSpace(os.Getenv(envName))
		if root == "" {
			continue
		}
		candidate := filepath.Join(root, "explorer.exe")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}

	const defaultExplorer = `C:\Windows\explorer.exe`
	if _, err := os.Stat(defaultExplorer); err == nil {
		return defaultExplorer
	}
	return "explorer.exe"
}

// ============================================================================
// 数据迁移
// ============================================================================

// migrateToSQLite 一次性迁移：若 SQLite 表为空则从旧文件导入数据，或初始化默认数据
// 迁移顺序：cores → proxies → profiles → bookmarks
func (a *App) migrateToSQLite() {
	log := logger.New("Migration")

	// 迁移/初始化内核
	if cores, err := a.browserMgr.CoreDAO.List(); err == nil && len(cores) == 0 {
		// 优先从 config.yaml 迁移
		if len(a.config.Browser.Cores) > 0 {
			for _, c := range a.config.Browser.Cores {
				if err := a.browserMgr.CoreDAO.Upsert(c); err != nil {
					log.Error("内核迁移失败", logger.F("core_id", c.CoreId), logger.F("error", err))
				}
			}
			log.Info("内核数据已迁移", logger.F("count", len(a.config.Browser.Cores)))
		} else {
			// 初始化默认内核（自动检测会补充）
			log.Info("内核表为空，将通过自动检测初始化")
		}
	}

	// 迁移/初始化代理
	if proxies, err := a.browserMgr.ProxyDAO.List(); err == nil && len(proxies) == 0 {
		var srcProxies []browser.Proxy
		// 新的 data/proxies.yaml 是升级时保留的权威回退快照；旧根目录
		// proxies.yaml 仅用于兼容。存储一旦初始化，数据库/快照为空也不能
		// 再从陈旧 config.yaml 导入，否则用户删除的订阅会在升级后复活。
		if loaded, found, loadErr := a.loadBrowserProxySnapshot(); loadErr != nil {
			log.Warn("读取代理持久快照失败", logger.F("error", loadErr))
		} else if found {
			srcProxies = loaded
			if len(srcProxies) == 0 {
				srcProxies = defaultBrowserProxies()
			}
		} else if a.browserProxyStoreInitialized() {
			srcProxies = defaultBrowserProxies()
		} else if len(a.config.Browser.Proxies) > 0 {
			srcProxies = a.config.Browser.Proxies
		} else {
			// 初始化默认代理
			srcProxies = defaultBrowserProxies()
			log.Info("代理表为空，初始化默认代理")
		}
		for _, p := range srcProxies {
			if err := a.browserMgr.ProxyDAO.Upsert(p); err != nil {
				log.Error("代理迁移失败", logger.F("proxy_id", p.ProxyId), logger.F("error", err))
			}
		}
		if len(srcProxies) > 0 {
			log.Info("代理数据已初始化", logger.F("count", len(srcProxies)))
		}
	}

	// 迁移实例配置（如果为空则自动创建一个默认实例）
	if routes, err := a.proxyRouteDAO.List(); err == nil && len(routes) == 0 && len(a.config.Browser.ProxyRoutes) > 0 {
		for _, route := range a.config.Browser.ProxyRoutes {
			normalized, normalizeErr := normalizeProxyRoute(route)
			if normalizeErr != nil {
				log.Error("代理路由迁移失败", logger.F("route_id", route.RouteId), logger.F("error", normalizeErr))
				continue
			}
			if err := a.proxyRouteDAO.Upsert(normalized); err != nil {
				log.Error("代理路由迁移失败", logger.F("route_id", normalized.RouteId), logger.F("error", err))
			}
		}
	}

	// 迁移实例配置（如果为空则自动创建一个默认实例）
	if profiles, err := a.browserMgr.ProfileDAO.List(); err == nil && len(profiles) == 0 {
		if len(a.config.Browser.Profiles) > 0 {
			for _, pc := range a.config.Browser.Profiles {
				coreId := strings.TrimSpace(pc.CoreId)
				if strings.EqualFold(coreId, "default") {
					coreId = ""
				}
				p := &browser.Profile{
					ProfileId:          pc.ProfileId,
					ProfileName:        pc.ProfileName,
					UserDataDir:        pc.UserDataDir,
					CoreId:             coreId,
					FingerprintArgs:    pc.FingerprintArgs,
					ProxyId:            pc.ProxyId,
					ProxyConfig:        pc.ProxyConfig,
					ProxyRouteID:       pc.ProxyRouteID,
					ProxyBindSourceID:  pc.ProxyBindSourceID,
					ProxyBindSourceURL: pc.ProxyBindSourceURL,
					ProxyBindName:      pc.ProxyBindName,
					ProxyBindUpdatedAt: pc.ProxyBindUpdatedAt,
					LaunchArgs:         pc.LaunchArgs,
					Tags:               pc.Tags,
					Keywords:           pc.Keywords,
					GroupId:            strings.TrimSpace(pc.GroupId),
					CreatedAt:          pc.CreatedAt,
					UpdatedAt:          pc.UpdatedAt,
				}
				if err := a.browserMgr.ProfileDAO.Upsert(p); err != nil {
					log.Error("实例迁移失败", logger.F("profile_id", pc.ProfileId), logger.F("error", err))
				}
			}
			log.Info("实例数据已迁移", logger.F("count", len(a.config.Browser.Profiles)))
		} else {
			log.Info("实例表为空，自动创建默认实例")
			seed, seedErr := browser.NewFingerprintRootSeed()
			if seedErr != nil {
				log.Error("自动创建默认实例失败", logger.F("error", seedErr))
			} else {
				intent := browser.NormalizeFingerprintIntent(browser.FingerprintIntent{RequestedPlatform: "windows", RequestedProfileMode: "auto"})
				defaultProfile := &browser.Profile{
					ProfileId:           generateUUID(),
					ProfileName:         "默认实例",
					UserDataDir:         "default",
					CoreId:              "",
					FingerprintArgs:     []string{},
					FingerprintIntent:   intent.Projection(seed),
					FingerprintRootSeed: seed,
					LaunchArgs:          a.config.Browser.DefaultLaunchArgs,
					Tags:                []string{"默认"},
					ProxyId:             a.config.Browser.DefaultProxy,
					CreatedAt:           time.Now().Format(time.RFC3339),
					UpdatedAt:           time.Now().Format(time.RFC3339),
				}
				if err := a.browserMgr.ProfileDAO.Upsert(defaultProfile); err != nil {
					log.Error("自动创建默认实例失败", logger.F("error", err))
				}
			}
		}
	}

	// 迁移/初始化书签
	if bookmarks, err := a.browserMgr.BookmarkDAO.List(); err == nil && len(bookmarks) == 0 && !a.config.Browser.DefaultBookmarksSet {
		src := a.config.Browser.DefaultBookmarks
		if len(src) == 0 {
			// 初始化默认书签
			src = []config.BrowserBookmark{
				{Name: "Google", URL: "https://www.google.com/"},
				{Name: "Gmail", URL: "https://mail.google.com/"},
				{Name: "Claude", URL: "https://claude.ai/"},
				{Name: "ChatGPT", URL: "https://chatgpt.com/"},
				{Name: "YouTube", URL: "https://www.youtube.com/"},
			}
		}
		if err := a.browserMgr.BookmarkDAO.ReplaceAll(src); err != nil {
			log.Error("书签迁移失败", logger.F("error", err))
		} else {
			log.Info("书签数据已迁移", logger.F("count", len(src)))
		}
	}
}

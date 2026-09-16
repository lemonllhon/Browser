package backend

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	stdruntime "runtime"
	"strings"
	"time"

	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/logger"
	"trace-browser/backend/internal/proxy"
)

// ============================================================================
// 浏览器实例管理 API
// ============================================================================

func (a *App) BrowserInstanceStart(profileId string) (*BrowserProfile, error) {
	a.reconcileBrowserProfileRuntimeStates()
	return a.browserInstanceStartInternal(profileId, nil, nil, false, false, 0)
}

func (a *App) BrowserInstanceStartWithMarker(profileId string, preferredMarkerIndex int) (*BrowserProfile, error) {
	a.reconcileBrowserProfileRuntimeStates()
	return a.browserInstanceStartInternal(profileId, nil, nil, false, false, preferredMarkerIndex)
}

// BrowserInstanceStartWithParams 通过额外参数启动实例（仅本次启动生效，不落库）
func (a *App) BrowserInstanceStartWithParams(profileId string, extraLaunchArgs []string, startURLs []string, skipDefaultStartURLs bool) (*BrowserProfile, error) {
	a.reconcileBrowserProfileRuntimeStates()
	return a.browserInstanceStartInternal(profileId, extraLaunchArgs, startURLs, skipDefaultStartURLs, true, 0)
}

// adoptLegacyDefaultUserDataDirLocked 兼容早期默认实例使用的 data/default。
// 调用方已持有 browserMgr.Mutex；只有当前实例是唯一未指定目录的实例时才
// 采用旧目录，避免多个实例意外共享同一套 Chromium 资料。
// 当所有受支持版本完成一次启动迁移、数据库中的 user_data_dir 全部非空后，
// 可移除此兼容探测分支。
func (a *App) adoptLegacyDefaultUserDataDirLocked(profile *browser.Profile) bool {
	if a == nil || a.browserMgr == nil || profile == nil || strings.TrimSpace(profile.UserDataDir) != "" {
		return false
	}
	profileID := strings.TrimSpace(profile.ProfileId)
	if profileID == "" {
		return false
	}

	for otherID, other := range a.browserMgr.Profiles {
		if otherID == profileID || other == nil {
			continue
		}
		otherDir := strings.TrimSpace(other.UserDataDir)
		if otherDir == "" || strings.EqualFold(otherDir, "default") {
			return false
		}
	}

	root := strings.TrimSpace(a.browserMgr.Config.Browser.UserDataRoot)
	if root == "" {
		root = "data"
	}
	root = a.browserMgr.ResolveRelativePath(root)
	legacyDir := filepath.Join(root, "default")
	if filepath.Clean(legacyDir) == filepath.Clean(a.browserMgr.ResolveUserDataDir(profile)) {
		return false
	}
	if !hasChromiumUserDataFiles(legacyDir) {
		return false
	}

	profile.UserDataDir = "default"
	logger.New("Browser").Info("实例沿用旧默认用户数据目录",
		logger.F("profile_id", profileID),
		logger.F("user_data_dir", legacyDir),
	)
	return true
}

func hasChromiumUserDataFiles(userDataDir string) bool {
	for _, candidate := range []string{
		filepath.Join(userDataDir, "Local State"),
		filepath.Join(userDataDir, "Default", "Preferences"),
	} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func (a *App) browserInstanceStartInternal(profileId string, extraLaunchArgs []string, startURLs []string, skipDefaultStartURLs bool, preferVisibleWindow bool, preferredMarkerIndex int) (*BrowserProfile, error) {
	log := logger.New("Browser")
	opLock := a.profileOperationLock(profileId)
	opLock.Lock()
	defer opLock.Unlock()

	if err := a.refreshConfigCacheFromDiskIfPresent(); err != nil {
		log.Warn("启动前重载浏览器配置失败，继续使用当前缓存", logger.F("error", err.Error()))
	}
	if a.browserMgr != nil && a.browserMgr.ProfileDAO != nil {
		a.refreshBrowserProfileConfigCacheFromStore()
	}
	normalizedExtraLaunchArgs := normalizeNonEmptyStrings(extraLaunchArgs)
	normalizedStartURLs := normalizeNonEmptyStrings(startURLs)
	if preferVisibleWindow {
		normalizedExtraLaunchArgs = ensureNewWindowLaunchArg(normalizedExtraLaunchArgs)
	}

	a.browserMgr.Mutex.Lock()
	profile, exists := a.browserMgr.Profiles[profileId]
	if !exists {
		a.browserMgr.Mutex.Unlock()
		err := fmt.Errorf("实例启动失败：未找到实例配置（ID=%s）。请刷新列表后重试。", profileId)
		log.Error("实例不存在", logger.F("profile_id", profileId), logger.F("reason", err.Error()))
		return nil, err
	}
	if profile.Running {
		if !isBrowserProfileLive(profile, a.browserMgr.BrowserProcesses[profileId]) {
			log.Info("检测到实例运行状态已失效，准备重新启动",
				logger.F("profile_id", profileId),
				logger.F("pid", profile.Pid),
				logger.F("debug_port", profile.DebugPort),
			)
			a.markProfileStoppedLocked(profileId, profile)
		} else {
			runningSnapshot := copyBrowserProfileSnapshot(profile)
			if preferredMarkerIndex > 0 {
				a.setBrowserInstanceRuntimeMarkerIndex(profileId, preferredMarkerIndex)
			}
			identity := a.browserInstanceIdentityLocked(profile)
			a.browserMgr.Mutex.Unlock()

			if preferVisibleWindow {
				if err := a.openBrowserWindowForRunningProfile(runningSnapshot, normalizedExtraLaunchArgs, normalizedStartURLs); err != nil {
					startErr := fmt.Errorf("实例已在运行，但窗口唤起失败：%w", err)
					log.Error("运行中实例窗口唤起失败",
						logger.F("profile_id", profileId),
						logger.F("debug_port", runningSnapshot.DebugPort),
						logger.F("error", err.Error()),
						logger.F("reason", startErr.Error()),
					)
					return a.setProfileLastError(profileId, runningSnapshot, startErr.Error()), startErr
				}
			}
			if a.launchServer != nil && runningSnapshot.DebugReady {
				a.launchServer.SetActiveProfile(runningSnapshot)
			}
			a.emitBrowserInstanceStarted(runningSnapshot, true)
			if runningSnapshot.DebugReady && runningSnapshot.DebugPort > 0 {
				a.startBrowserPageMonitor(profileId, runningSnapshot.DebugPort)
			}
			go a.applyBrowserInstanceIdentityMarker(identity)
			return runningSnapshot, nil
		}
	}
	if profile.FingerprintIntent.ContractVersion != browser.FingerprintContractVersion || profile.FingerprintRootSeed == "" {
		profile = copyBrowserProfileSnapshot(profile)
		a.browserMgr.Mutex.Unlock()
		startErr := fmt.Errorf("实例启动失败：fingerprint-migration-required")
		return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
	}
	sanitizedProfileLaunchArgs, managedProfileArgs := sanitizeManagedLaunchArgs(profile.LaunchArgs)
	sanitizedExtraLaunchArgs, managedExtraArgs := sanitizeManagedLaunchArgs(normalizedExtraLaunchArgs)

	// 旧版/旧迁移可能把默认实例的 user_data_dir 留空，而旧资料仍在
	// data/default。先在唯一且未被其他实例占用时复用这个目录，避免升级后
	// 空值回退到 profile ID，导致登录态落到第二套资料中。
	legacyUserDataChanged := a.adoptLegacyDefaultUserDataDirLocked(profile)
	profileDefaultsChanged := a.browserMgr.ApplyDefaults(profile)
	if legacyUserDataChanged || profileDefaultsChanged {
		if a.browserMgr.ProfileDAO != nil {
			_ = a.browserMgr.ProfileDAO.Upsert(profile)
		} else {
			_ = a.browserMgr.SaveProfiles()
		}
	}
	profile = copyBrowserProfileSnapshot(profile)
	a.browserMgr.Mutex.Unlock()

	logManagedLaunchArgOverrides(log, profileId, "profile.launchArgs", managedProfileArgs)
	logManagedLaunchArgOverrides(log, profileId, "start.extraLaunchArgs", managedExtraArgs)
	if err := browser.ValidateFingerprintIntent(profile.FingerprintIntent.FingerprintIntent); err != nil {
		startErr := fmt.Errorf("实例启动失败：%w", err)
		log.Error("指纹参数校验失败", logger.F("profile_id", profileId), logger.F("error", err.Error()), logger.F("reason", startErr.Error()))
		return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
	}

	chromeBinaryPath, err := a.browserMgr.ResolveChromeBinary(profile)
	if err != nil {
		startErr := fmt.Errorf("实例启动失败：%w", err)
		log.Error("内核路径解析失败", logger.F("profile_id", profileId), logger.F("error", err.Error()), logger.F("reason", startErr.Error()))
		return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
	}

	userDataDir := a.browserMgr.ResolveUserDataDir(profile)
	log.Info("实例用户数据目录已解析",
		logger.F("profile_id", profileId),
		logger.F("user_data_dir", userDataDir),
	)
	if err := os.MkdirAll(userDataDir, 0755); err != nil {
		startErr := fmt.Errorf("实例启动失败：无法创建用户数据目录 %s。原因：%w。请检查目录权限或路径配置。", userDataDir, err)
		log.Error("用户数据目录创建失败", logger.F("profile_id", profileId), logger.F("dir", userDataDir), logger.F("error", err.Error()), logger.F("reason", startErr.Error()))
		return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
	}
	// 每次启动时按全局、标签和分组规则合并默认书签（已存在的 URL 不重复添加）
	if err := browser.EnsureDefaultBookmarks(userDataDir, a.BookmarkListForProfile(profile)); err != nil {
		log.Error("默认书签写入失败", logger.F("error", err.Error()))
	}
	if a.browserMgr.ExtensionDAO != nil {
		unlock, err := a.lockExtensionProfile(profile)
		if err != nil {
			startErr := fmt.Errorf("实例启动失败：无法锁定插件数据：%w", err)
			log.Error("启动前锁定插件数据失败", logger.F("profile_id", profileId), logger.F("error", err.Error()))
			return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
		}
		defer unlock() // Also excludes another desktop window until the PID is persisted.
		if err := a.prepareExtensionSession(profile); err != nil {
			startErr := fmt.Errorf("实例启动失败：插件初始化失败：%w", err)
			log.Error("启动前插件初始化失败", logger.F("profile_id", profileId), logger.F("error", err.Error()))
			return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
		}
	}

	proxies := a.getLatestProxies()
	if err := a.prepareProfileProxyForLaunch(profile, proxies); err != nil {
		startErr := fmt.Errorf("实例启动失败：%w", err)
		return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
	}
	proxies = a.getLatestProxies()
	acquiredXrayBridgeKey := ""
	acquiredClashBridgeKey := ""
	acquiredSingBoxBridgeKey := ""
	releaseXrayBridge := false
	releaseClashBridge := false
	releaseSingBoxBridge := false
	releaseSwitchBridge := false
	releaseProxyRouteBridge := false
	releaseAuthProxyBridge := false
	defer func() {
		if releaseXrayBridge && acquiredXrayBridgeKey != "" && a.xrayMgr != nil {
			a.xrayMgr.ReleaseBridge(acquiredXrayBridgeKey)
		}
		if releaseClashBridge && acquiredClashBridgeKey != "" && a.clashBridgeMgr != nil {
			a.clashBridgeMgr.ReleaseBridge(acquiredClashBridgeKey)
		}
		if releaseSingBoxBridge && acquiredSingBoxBridgeKey != "" && a.singboxMgr != nil {
			a.singboxMgr.ReleaseBridge(acquiredSingBoxBridgeKey)
		}
		if releaseSwitchBridge {
			a.releaseProfileSwitchBridge(profileId)
		}
		if releaseProxyRouteBridge {
			a.releaseProfileProxyRouteBridge(profileId)
		}
		if releaseAuthProxyBridge {
			a.releaseProfileAuthProxyBridge(profileId)
		}
	}()

	// 解析实际代理配置（可能来自 proxyId 引用）
	resolvedProxyConfig := strings.TrimSpace(profile.ProxyConfig)
	if profile.ProxyId != "" {
		for _, item := range proxies {
			if strings.EqualFold(item.ProxyId, profile.ProxyId) {
				resolvedProxyConfig = strings.TrimSpace(item.ProxyConfig)
				break
			}
		}
	}
	effectiveProxy := resolvedProxyConfig
	autoSwitchProxy := false
	routeProxy := false
	authProxyBridgeActive := false
	if strings.TrimSpace(profile.ProxyRouteID) != "" {
		routeProxyURL, routeErr := a.startProfileProxyRouteBridge(profile)
		if routeErr != nil {
			startErr := fmt.Errorf("实例启动失败：代理路由中转启动失败。原因：%v。请检查路由规则、节点健康状态和代理路由配置。", routeErr)
			log.Error("代理路由中转启动失败", logger.F("profile_id", profileId), logger.F("route_id", profile.ProxyRouteID), logger.F("error", routeErr))
			return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
		}
		resolvedProxyConfig = routeProxyURL
		effectiveProxy = routeProxyURL
		routeProxy = true
		releaseProxyRouteBridge = true
	} else if profile.AutoProxySwitchEnabled {
		switchProxyURL, switchErr := a.startProfileSwitchBridge(profile)
		if switchErr != nil {
			startErr := fmt.Errorf("实例启动失败：代理自动切换中转启动失败。原因：%v。请检查代理池分组是否存在可用代理。", switchErr)
			log.Error("代理自动切换中转启动失败",
				logger.F("profile_id", profileId),
				logger.F("group", profile.AutoProxySwitchGroupName),
				logger.F("mode", profile.AutoProxySwitchMode),
				logger.F("interval_m", profile.AutoProxySwitchIntervalM),
				logger.F("error", switchErr.Error()),
			)
			return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
		}
		resolvedProxyConfig = switchProxyURL
		effectiveProxy = switchProxyURL
		autoSwitchProxy = true
		releaseSwitchBridge = true
		if profile.AutoProxySwitchLastProxyId != "" {
			a.browserMgr.Mutex.Lock()
			if currentProfile, ok := a.browserMgr.Profiles[profileId]; ok && currentProfile != nil {
				currentProfile.AutoProxySwitchLastProxyId = profile.AutoProxySwitchLastProxyId
				currentProfile.AutoProxySwitchUsedProxyIds = append([]string{}, profile.AutoProxySwitchUsedProxyIds...)
			}
			a.browserMgr.Mutex.Unlock()
		}
	}
	if !autoSwitchProxy && !routeProxy {
		bridgedProxy, bridged, bridgeErr := a.startProfileAuthProxyBridge(profileId, effectiveProxy)
		if bridgeErr != nil {
			startErr := fmt.Errorf("实例启动失败：代理认证中转启动失败。原因：%v。请检查代理地址、账号密码以及本地端口权限。", bridgeErr)
			log.Error("代理认证中转启动失败",
				logger.F("profile_id", profileId),
				logger.F("proxy_id", profile.ProxyId),
				logger.F("error", bridgeErr.Error()),
			)
			return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
		}
		if bridged {
			effectiveProxy = bridgedProxy
			authProxyBridgeActive = true
			releaseAuthProxyBridge = true
		}
	}
	log.Info("代理配置检查",
		logger.F("profile_id", profileId),
		logger.F("proxy_id", profile.ProxyId),
		logger.F("profile_proxy_config", profile.ProxyConfig),
		logger.F("resolved_proxy_config", resolvedProxyConfig),
		logger.F("effective_proxy", effectiveProxy),
		logger.F("auto_switch", autoSwitchProxy),
		logger.F("proxy_route", routeProxy),
		logger.F("auth_bridge", authProxyBridgeActive),
	)
	if !autoSwitchProxy && !routeProxy {
		if supported, errorMsg := proxy.ValidateProxyConfig(resolvedProxyConfig, proxies, profile.ProxyId); !supported {
			startErr := fmt.Errorf("实例启动失败：%s", errorMsg)
			log.Error("代理配置无效", logger.F("profile_id", profileId), logger.F("proxy_id", profile.ProxyId), logger.F("error", errorMsg), logger.F("reason", startErr.Error()))
			return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
		}
	}

	if !autoSwitchProxy && !routeProxy && proxy.RequiresClashBridge(resolvedProxyConfig, proxies, profile.ProxyId) {
		// Clash YAML / Clash.Meta native nodes -> mihomo bridge
		if a.clashBridgeMgr == nil {
			startErr := fmt.Errorf("实例启动失败：代理桥接启动失败（mihomo）。原因：mihomo 管理器未初始化。")
			log.Error("代理桥接失败(mihomo)", logger.F("reason", startErr.Error()))
			return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
		}
		socksURL, bridgeKey, bridgeErr := a.clashBridgeMgr.AcquireBridge(resolvedProxyConfig, proxies, profile.ProxyId)
		if bridgeErr != nil {
			startErr := fmt.Errorf("实例启动失败：代理桥接启动失败（mihomo）。原因：%v。请检查 Clash/Mihomo 节点配置、mihomo 可执行文件是否存在，以及本地端口是否被占用。", bridgeErr)
			log.Error("代理桥接失败(mihomo)", logger.F("error", bridgeErr.Error()), logger.F("reason", startErr.Error()))
			if a.ctx != nil {
				a.emitEvent("proxy:bridge:failed", map[string]interface{}{
					"profileId":   profileId,
					"profileName": profile.ProfileName,
					"error":       startErr.Error(),
				})
			}
			return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
		}
		acquiredClashBridgeKey = bridgeKey
		releaseClashBridge = bridgeKey != ""
		effectiveProxy = socksURL
		log.Info("mihomo 桥接成功", logger.F("socks_url", socksURL))
	} else if !autoSwitchProxy && !routeProxy && proxy.IsSingBoxProtocol(resolvedProxyConfig) {
		// hysteria2 / tuic / anytls → sing-box 桥接
		socksURL, bridgeKey, bridgeErr := a.singboxMgr.AcquireBridge(resolvedProxyConfig, proxies, profile.ProxyId)
		if bridgeErr != nil {
			startErr := fmt.Errorf("实例启动失败：代理桥接启动失败（sing-box）。原因：%v。请检查代理节点配置、sing-box 可执行文件是否存在，以及本地端口是否被占用。", bridgeErr)
			log.Error("代理桥接失败(sing-box)", logger.F("error", bridgeErr.Error()), logger.F("reason", startErr.Error()))
			if a.ctx != nil {
				a.emitEvent("proxy:bridge:failed", map[string]interface{}{
					"profileId":   profileId,
					"profileName": profile.ProfileName,
					"error":       startErr.Error(),
				})
			}
			return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
		}
		acquiredSingBoxBridgeKey = bridgeKey
		releaseSingBoxBridge = bridgeKey != ""
		effectiveProxy = socksURL
		log.Info("sing-box 桥接成功", logger.F("socks_url", socksURL))
	} else if !autoSwitchProxy && !routeProxy && proxy.RequiresBridge(resolvedProxyConfig, proxies, profile.ProxyId) {
		// vmess / vless / trojan / ss → xray 桥接
		socksURL, bridgeKey, bridgeErr := a.xrayMgr.AcquireBridge(resolvedProxyConfig, proxies, profile.ProxyId)
		if bridgeErr != nil {
			startErr := fmt.Errorf("实例启动失败：代理桥接启动失败（xray）。原因：%v。请检查代理节点配置、xray 可执行文件是否存在，以及本地端口是否被占用。", bridgeErr)
			log.Error("代理桥接失败(xray)", logger.F("error", bridgeErr.Error()), logger.F("reason", startErr.Error()))
			if a.ctx != nil {
				a.emitEvent("proxy:bridge:failed", map[string]interface{}{
					"profileId":   profileId,
					"profileName": profile.ProfileName,
					"error":       startErr.Error(),
				})
			}
			return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
		}
		acquiredXrayBridgeKey = bridgeKey
		releaseXrayBridge = bridgeKey != ""
		effectiveProxy = socksURL
		log.Info("xray 桥接成功", logger.F("socks_url", socksURL))
	}

	startReadyTimeout, startStableWindow := a.browserStartTimingSettings()
	maxStartAttempts := browserStartAttemptCount()
	totalReadyTimeout := time.Duration(maxStartAttempts) * startReadyTimeout
	var lastStartErr error
	debugPortReservation, err := reserveAvailablePort()
	if err != nil {
		startErr := fmt.Errorf("实例启动失败：本地调试端口分配失败。原因：%v。请关闭占用端口的程序后重试。", err)
		log.Error("调试端口分配失败", logger.F("profile_id", profileId), logger.F("error", err.Error()), logger.F("reason", startErr.Error()))
		return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
	}
	assignedDebugPort := debugPortReservation.Port
	closeDebugPortReservation := func() error {
		if debugPortReservation == nil {
			return nil
		}
		err := debugPortReservation.Close()
		debugPortReservation = nil
		return err
	}
	defer func() {
		_ = closeDebugPortReservation()
	}()

	args := []string{
		fmt.Sprintf("--user-data-dir=%s", userDataDir),
		fmt.Sprintf("--remote-debugging-port=%d", assignedDebugPort),
		"--disable-session-crashed-bubble",
	}

	// Selection may have changed the active proxy and background observations.
	proxies = a.getLatestProxies()
	effectiveIntent := profile.FingerprintIntent.FingerprintIntent
	if effectiveIntent.LocaleIntent.Region == "" {
		if effectiveIntent.LocaleIntent.Lang == "" {
			effectiveIntent.LocaleIntent.Lang = a.profileLaunchProxyCountry(profile, proxies)
		}
		if effectiveIntent.LocaleIntent.Timezone == "" {
			effectiveIntent.LocaleIntent.Timezone = a.profileLaunchProxyTimezone(profile, proxies)
		}
	}
	effectiveFingerprintArgs, err := browser.FinalizeFingerprintCLI(effectiveIntent, profile.FingerprintRootSeed)
	if err != nil {
		startErr := fmt.Errorf("实例启动失败：%w", err)
		return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
	}

	extensionLaunchArg, extensionCount, extensionErr := a.buildExtensionLaunchArg(profileId, profile.LaunchArgs, normalizedExtraLaunchArgs)
	if extensionErr != nil {
		_ = closeDebugPortReservation()
		startErr := fmt.Errorf("实例启动失败：扩展插件加载参数生成失败。原因：%w", extensionErr)
		log.Error("扩展插件加载参数生成失败", logger.F("profile_id", profileId), logger.F("error", extensionErr.Error()), logger.F("reason", startErr.Error()))
		return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
	}
	if extensionLaunchArg != "" {
		args = append(args, extensionLaunchArg)
		log.Info("实例启用扩展插件",
			logger.F("profile_id", profileId),
			logger.F("extension_count", extensionCount),
			logger.F("load_extension", extensionLaunchArg),
		)
	}
	args = append(args, effectiveFingerprintArgs...)
	args = append(args, sanitizedProfileLaunchArgs...)
	args = append(args, sanitizedExtraLaunchArgs...)
	args = appendEffectiveProxyLaunchArgs(args, effectiveProxy)
	args = a.finalizeBrowserInstanceIndexLaunchArgs(profileId, preferredMarkerIndex, args)
	args = appendLaunchTargets(args, profile, normalizedStartURLs, skipDefaultStartURLs, a.DefaultStartURLValuesForProfile(profile))

	cmd := exec.Command(chromeBinaryPath, args...)
	cmd.Dir = filepath.Dir(chromeBinaryPath)
	monitor, err := newBrowserProcessMonitor(cmd)
	if err != nil {
		_ = closeDebugPortReservation()
		startErr := fmt.Errorf("实例启动失败：无法建立浏览器错误输出捕获。可执行文件：%s。原因：%v。", chromeBinaryPath, err)
		log.Error("浏览器错误输出捕获初始化失败", logger.F("profile_id", profileId), logger.F("chrome", chromeBinaryPath), logger.F("error", err.Error()), logger.F("reason", startErr.Error()))
		return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
	}
	if err := closeDebugPortReservation(); err != nil {
		startErr := fmt.Errorf("实例启动失败：本地调试端口释放失败。端口：%d。原因：%w。", assignedDebugPort, err)
		log.Error("调试端口释放失败", logger.F("profile_id", profileId), logger.F("debug_port", assignedDebugPort), logger.F("error", err.Error()), logger.F("reason", startErr.Error()))
		return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
	}
	if err := cmd.Start(); err != nil {
		startErr := fmt.Errorf("%s", describeChromeProcessStartError(chromeBinaryPath, err))
		log.Error("浏览器进程启动失败", logger.F("profile_id", profileId), logger.F("chrome", chromeBinaryPath), logger.F("error", err.Error()), logger.F("reason", startErr.Error()))
		return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
	}
	monitor.Start()

	for attempt := 1; attempt <= maxStartAttempts; attempt++ {
		stableDebugPort, readyErr := waitBrowserDebugPortStable(assignedDebugPort, userDataDir, startReadyTimeout, startStableWindow, monitor)
		if readyErr == nil {
			a.browserMgr.Mutex.Lock()
			currentProfile, exists := a.browserMgr.Profiles[profileId]
			if !exists || currentProfile == nil {
				a.browserMgr.Mutex.Unlock()
				_ = a.stopBrowserProcess(cmd)
				return profile, fmt.Errorf("实例启动完成前配置已被删除（ID=%s）", profileId)
			}
			a.markProfileRunningLocked(profileId, currentProfile, cmd, cmd.Process.Pid, stableDebugPort, true, "")
			if acquiredXrayBridgeKey != "" {
				a.bindProfileXrayBridge(profileId, acquiredXrayBridgeKey)
				releaseXrayBridge = false
			}
			if acquiredClashBridgeKey != "" {
				a.bindProfileClashBridge(profileId, acquiredClashBridgeKey)
				releaseClashBridge = false
			}
			if acquiredSingBoxBridgeKey != "" {
				a.bindProfileSingBoxBridge(profileId, acquiredSingBoxBridgeKey)
				releaseSingBoxBridge = false
			}
			releaseSwitchBridge = false
			releaseProxyRouteBridge = false
			releaseAuthProxyBridge = false
			if preferredMarkerIndex > 0 {
				a.setBrowserInstanceRuntimeMarkerIndex(profileId, preferredMarkerIndex)
			}
			startedSnapshot := copyBrowserProfileSnapshot(currentProfile)
			identity := a.browserInstanceIdentityLocked(currentProfile)
			a.browserMgr.Mutex.Unlock()

			log.Info("实例启动",
				logger.F("profile_id", profileId),
				logger.F("debug_port", stableDebugPort),
				logger.F("pid", startedSnapshot.Pid),
				logger.F("proxy", effectiveProxy),
				logger.F("attempt", attempt),
				logger.F("max_attempts", maxStartAttempts),
				logger.F("args", strings.Join(redactFingerprintSeedArgs(args), " ")),
			)
			a.emitBrowserInstanceStarted(startedSnapshot, false)
			a.startBrowserPageMonitor(profileId, stableDebugPort)
			go a.applyBrowserInstanceIdentityMarker(identity)

			go a.waitBrowserProcess(profileId, monitor)
			return startedSnapshot, nil
		}

		startErr := fmt.Errorf("%s", describeBrowserReadyFailure(chromeBinaryPath, assignedDebugPort, totalReadyTimeout, readyErr))
		lastStartErr = startErr
		log.Error("浏览器启动未就绪",
			logger.F("profile_id", profileId),
			logger.F("chrome", chromeBinaryPath),
			logger.F("debug_port", assignedDebugPort),
			logger.F("attempt", attempt),
			logger.F("max_attempts", maxStartAttempts),
			logger.F("error", readyErr.Error()),
			logger.F("reason", startErr.Error()),
		)

		if attempt < maxStartAttempts && shouldRetryBrowserReadyFailure(readyErr) {
			log.Warn("浏览器启动未就绪，继续检测",
				logger.F("profile_id", profileId),
				logger.F("debug_port", assignedDebugPort),
				logger.F("attempt", attempt),
				logger.F("next_attempt", attempt+1),
				logger.F("max_attempts", maxStartAttempts),
				logger.F("timeout_ms", startReadyTimeout.Milliseconds()),
			)
			continue
		}

		break
	}

	pendingStartNotice := ""
	if shouldKeepBrowserRunningPendingDebugReady(assignedDebugPort, monitor) {
		runtimeWarning := browserDebugPendingWarning(totalReadyTimeout)
		pendingStartNotice = browserDebugPendingStartNotice(totalReadyTimeout)
		a.browserMgr.Mutex.Lock()
		currentProfile, exists := a.browserMgr.Profiles[profileId]
		if !exists || currentProfile == nil {
			a.browserMgr.Mutex.Unlock()
			_ = a.stopBrowserProcess(cmd)
			return profile, fmt.Errorf("实例启动完成前配置已被删除（ID=%s）", profileId)
		}
		a.markProfileRunningLocked(profileId, currentProfile, cmd, cmd.Process.Pid, assignedDebugPort, false, runtimeWarning)
		if acquiredXrayBridgeKey != "" {
			a.bindProfileXrayBridge(profileId, acquiredXrayBridgeKey)
			releaseXrayBridge = false
		}
		if acquiredClashBridgeKey != "" {
			a.bindProfileClashBridge(profileId, acquiredClashBridgeKey)
			releaseClashBridge = false
		}
		if acquiredSingBoxBridgeKey != "" {
			a.bindProfileSingBoxBridge(profileId, acquiredSingBoxBridgeKey)
			releaseSingBoxBridge = false
		}
		releaseSwitchBridge = false
		releaseProxyRouteBridge = false
		releaseAuthProxyBridge = false
		if preferredMarkerIndex > 0 {
			a.setBrowserInstanceRuntimeMarkerIndex(profileId, preferredMarkerIndex)
		}
		profile = copyBrowserProfileSnapshot(currentProfile)
		identity := a.browserInstanceIdentityLocked(currentProfile)
		a.browserMgr.Mutex.Unlock()

		log.Warn("浏览器窗口已启动，但调试接口在等待窗口内未就绪，转入后台附着",
			logger.F("profile_id", profileId),
			logger.F("debug_port", assignedDebugPort),
			logger.F("pid", profile.Pid),
			logger.F("max_attempts", maxStartAttempts),
			logger.F("warning", runtimeWarning),
		)
		a.emitBrowserInstanceStarted(profile, false)
		go a.applyBrowserInstanceIdentityMarker(identity)
		go a.waitBrowserProcess(profileId, monitor)
		go a.waitBrowserDebugReadyAsync(profileId, assignedDebugPort, browserAsyncDebugAttachTimeout)
	}

	if pendingStartNotice != "" {
		return a.setProfileLastError(profileId, profile, pendingStartNotice), fmt.Errorf("%s", pendingStartNotice)
	}

	if lastStartErr != nil {
		return a.setProfileLastError(profileId, profile, lastStartErr.Error()), lastStartErr
	}
	startErr := fmt.Errorf("实例启动失败：浏览器在等待窗口内仍未就绪")
	return a.setProfileLastError(profileId, profile, startErr.Error()), startErr
}

func redactFingerprintSeedArgs(args []string) []string {
	out := append([]string{}, args...)
	for index, arg := range out {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(arg)), "--fingerprint=") {
			out[index] = "--fingerprint=<redacted>"
		}
	}
	return out
}

func (a *App) BrowserInstanceStop(profileId string) (*BrowserProfile, error) {
	a.reconcileBrowserProfileRuntimeStates()
	opLock := a.profileOperationLock(profileId)
	opLock.Lock()
	defer opLock.Unlock()

	return a.browserInstanceStopWithProfileLock(profileId)
}

func (a *App) browserInstanceStopWithProfileLock(profileId string) (*BrowserProfile, error) {
	log := logger.New("Browser")

	a.browserMgr.Mutex.Lock()
	profile, exists := a.browserMgr.Profiles[profileId]
	if !exists {
		a.browserMgr.Mutex.Unlock()
		return nil, fmt.Errorf("profile not found")
	}

	cmd := a.browserMgr.BrowserProcesses[profileId]
	debugPort := profile.DebugPort
	wasRunning := profile.Running
	snapshot := copyBrowserProfileSnapshot(profile)
	a.browserMgr.Mutex.Unlock()

	if tryCloseBrowserViaCDP(debugPort, 5*time.Second) {
		a.browserMgr.Mutex.Lock()
		profile, exists = a.browserMgr.Profiles[profileId]
		if exists {
			wasRunning = profile.Running
			a.markProfileStoppedLocked(profileId, profile)
			snapshot = copyBrowserProfileSnapshot(profile)
		}
		a.browserMgr.Mutex.Unlock()

		if wasRunning {
			a.revokeRpaAssistantGroundingProfile(profileId)
			a.handleWindowSyncProfileStopped(profileId, "stopped")
			a.scheduleAutoSyncSharedExtensionDataAfterProfileStopped(profileId)
			a.emitEvent("browser:instance:stopped", profileId)
		}
		log.Info("实例停止", logger.F("profile_id", profileId), logger.F("method", "cdp"), logger.F("debug_port", debugPort))
		return snapshot, nil
	}

	if cmd != nil && cmd.Process != nil {
		if err := a.stopBrowserProcess(cmd); err != nil {
			a.browserMgr.Mutex.Lock()
			profile, exists = a.browserMgr.Profiles[profileId]
			if exists {
				profile.LastError = err.Error()
				snapshot = copyBrowserProfileSnapshot(profile)
			}
			a.browserMgr.Mutex.Unlock()

			log.Error("实例停止失败", logger.F("profile_id", profileId), logger.F("error", err))
			return snapshot, err
		}
	}

	if debugPort > 0 && canConnectDebugPort(debugPort, 250*time.Millisecond) {
		err := fmt.Errorf("实例停止失败：浏览器仍在运行（调试端口 %d 仍可访问）", debugPort)
		a.browserMgr.Mutex.Lock()
		profile, exists = a.browserMgr.Profiles[profileId]
		if exists {
			profile.LastError = err.Error()
			snapshot = copyBrowserProfileSnapshot(profile)
		}
		a.browserMgr.Mutex.Unlock()

		log.Error("实例停止失败", logger.F("profile_id", profileId), logger.F("debug_port", debugPort), logger.F("reason", err.Error()))
		return snapshot, err
	}

	a.browserMgr.Mutex.Lock()
	profile, exists = a.browserMgr.Profiles[profileId]
	if exists {
		wasRunning = profile.Running
		a.markProfileStoppedLocked(profileId, profile)
		snapshot = copyBrowserProfileSnapshot(profile)
	}
	a.browserMgr.Mutex.Unlock()

	if wasRunning {
		a.revokeRpaAssistantGroundingProfile(profileId)
		a.handleWindowSyncProfileStopped(profileId, "stopped")
		a.scheduleAutoSyncSharedExtensionDataAfterProfileStopped(profileId)
		a.emitEvent("browser:instance:stopped", profileId)
	}
	log.Info("实例停止", logger.F("profile_id", profileId))
	return snapshot, nil
}

func (a *App) BrowserInstanceRestart(profileId string) (*BrowserProfile, error) {
	a.refreshBrowserProfileConfigCacheFromStore()
	if err := a.ensureWindowSyncProfileMutable(profileId); err != nil {
		return nil, err
	}
	preferredMarkerIndex := a.browserInstanceRuntimeMarkerIndex(profileId)
	if preferredMarkerIndex <= 0 {
		if identity, ok := a.browserInstanceIdentityForProfileID(profileId); ok {
			preferredMarkerIndex = identity.Index
		}
	}
	if _, err := a.BrowserInstanceStop(profileId); err != nil {
		return nil, err
	}
	return a.browserInstanceStartInternal(profileId, nil, nil, false, false, preferredMarkerIndex)
}

// BrowserProfileBatchSetTags 批量为实例设置标签（追加模式：将 tags 加入已有标签；replace 模式：直接替换）
func (a *App) BrowserProfileBatchSetTags(profileIds []string, tags []string, replace bool) error {
	a.refreshBrowserProfileConfigCacheFromStore()
	log := logger.New("Browser")
	a.browserMgr.Mutex.Lock()
	shouldEmitProfileUpdate := false
	defer func() {
		a.browserMgr.Mutex.Unlock()
		if shouldEmitProfileUpdate {
			a.emitProfileDataUpdated()
		}
	}()

	for _, profileId := range profileIds {
		profile, exists := a.browserMgr.Profiles[profileId]
		if !exists {
			continue
		}
		shouldEmitProfileUpdate = true
		if replace {
			profile.Tags = tags
		} else {
			// 追加去重
			existing := make(map[string]struct{})
			for _, t := range profile.Tags {
				existing[t] = struct{}{}
			}
			for _, t := range tags {
				if _, ok := existing[t]; !ok {
					profile.Tags = append(profile.Tags, t)
					existing[t] = struct{}{}
				}
			}
		}
		profile.UpdatedAt = time.Now().Format(time.RFC3339)
		if a.browserMgr.ProfileDAO != nil {
			if err := a.browserMgr.ProfileDAO.Upsert(profile); err != nil {
				log.Error("批量设置标签失败", logger.F("profile_id", profileId), logger.F("error", err))
				return err
			}
		}
	}
	if shouldEmitProfileUpdate && a.browserMgr.ProfileDAO == nil {
		if err := a.browserMgr.SaveProfiles(); err != nil {
			return err
		}
	}
	return nil
}

// BrowserProfileBatchRemoveTags 批量从实例移除指定标签
func (a *App) BrowserProfileBatchRemoveTags(profileIds []string, tags []string) error {
	a.refreshBrowserProfileConfigCacheFromStore()
	log := logger.New("Browser")
	a.browserMgr.Mutex.Lock()
	shouldEmitProfileUpdate := false
	defer func() {
		a.browserMgr.Mutex.Unlock()
		if shouldEmitProfileUpdate {
			a.emitProfileDataUpdated()
		}
	}()

	removeSet := make(map[string]struct{})
	for _, t := range tags {
		removeSet[t] = struct{}{}
	}

	for _, profileId := range profileIds {
		profile, exists := a.browserMgr.Profiles[profileId]
		if !exists {
			continue
		}
		shouldEmitProfileUpdate = true
		filtered := profile.Tags[:0]
		for _, t := range profile.Tags {
			if _, ok := removeSet[t]; !ok {
				filtered = append(filtered, t)
			}
		}
		profile.Tags = filtered
		profile.UpdatedAt = time.Now().Format(time.RFC3339)
		if a.browserMgr.ProfileDAO != nil {
			if err := a.browserMgr.ProfileDAO.Upsert(profile); err != nil {
				log.Error("批量移除标签失败", logger.F("profile_id", profileId), logger.F("error", err))
				return err
			}
		}
	}
	if shouldEmitProfileUpdate && a.browserMgr.ProfileDAO == nil {
		if err := a.browserMgr.SaveProfiles(); err != nil {
			return err
		}
	}
	return nil
}

// BrowserRenameTag 重命名所有实例中的指定标签
func (a *App) BrowserRenameTag(oldName string, newName string) error {
	a.refreshBrowserProfileConfigCacheFromStore()
	log := logger.New("Browser")
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if oldName == "" || newName == "" {
		return fmt.Errorf("标签名称不能为空")
	}

	changedCount := 0
	a.browserMgr.Mutex.Lock()
	defer func() {
		a.browserMgr.Mutex.Unlock()
		if changedCount > 0 {
			a.emitProfileDataUpdated()
		}
	}()
	for profileId, profile := range a.browserMgr.Profiles {
		tagChanged := false
		var newTags []string
		for _, t := range profile.Tags {
			if strings.EqualFold(t, oldName) {
				newTags = append(newTags, newName)
				tagChanged = true
			} else {
				newTags = append(newTags, t)
			}
		}

		if tagChanged {
			// 去重
			uniqueTags := make([]string, 0)
			seen := make(map[string]struct{})
			for _, t := range newTags {
				if _, ok := seen[t]; !ok {
					uniqueTags = append(uniqueTags, t)
					seen[t] = struct{}{}
				}
			}

			profile.Tags = uniqueTags
			profile.UpdatedAt = time.Now().Format(time.RFC3339)
			if a.browserMgr.ProfileDAO != nil {
				if err := a.browserMgr.ProfileDAO.Upsert(profile); err != nil {
					log.Error("重命名标签保存失败", logger.F("profile_id", profileId), logger.F("error", err))
					return err
				}
			}
			changedCount++
		}
	}

	if changedCount > 0 && a.browserMgr.ProfileDAO == nil {
		if err := a.browserMgr.SaveProfiles(); err != nil {
			return err
		}
	}

	if changedCount > 0 {
		log.Info("重命名标签成功", logger.F("old", oldName), logger.F("new", newName), logger.F("changed_profiles", changedCount))
	}
	return nil
}

func (a *App) BrowserInstanceStatus(profileId string) (*BrowserProfile, error) {
	a.reconcileBrowserProfileRuntimeStates()
	a.browserMgr.Mutex.Lock()
	defer a.browserMgr.Mutex.Unlock()
	profile, exists := a.browserMgr.Profiles[profileId]
	if !exists {
		return nil, fmt.Errorf("profile not found")
	}
	return profile, nil
}

func (a *App) BrowserInstanceOpenUrl(profileId string, targetUrl string) bool {
	a.reconcileBrowserProfileRuntimeStates()
	a.browserMgr.Mutex.Lock()
	profile, exists := a.browserMgr.Profiles[profileId]
	a.browserMgr.Mutex.Unlock()
	if !exists || !profile.Running {
		return false
	}
	return true
}

func (a *App) BrowserInstanceGetTabs(profileId string) []BrowserTab {
	return []BrowserTab{
		{TabId: "tab-1", Title: "新标签页", Url: "about:blank", Active: true},
		{TabId: "tab-2", Title: "示例站点", Url: "https://example.com", Active: false},
	}
}

func (a *App) waitBrowserProcess(profileId string, monitor *browserProcessMonitor) {
	err := monitor.Wait()

	log := logger.New("Browser")
	debugPort := 0
	profileName := profileId
	shouldMonitorDetached := false

	a.browserMgr.Mutex.Lock()
	profile, exists := a.browserMgr.Profiles[profileId]
	wasRunning := exists && profile.Running
	if exists {
		profileName = profile.ProfileName
		debugPort = profile.DebugPort
	}
	a.browserMgr.Mutex.Unlock()

	if wasRunning && debugPort > 0 {
		snapshot, changed := a.waitForBrowserDebugReady(profileId, debugPort, browserLauncherDetachGraceWindow)
		if snapshot != nil {
			if changed {
				log.Info("浏览器启动器进程退出后，调试接口延迟就绪",
					logger.F("profile_id", profileId),
					logger.F("debug_port", debugPort),
				)
				a.startBrowserPageMonitor(profileId, debugPort)
				a.emitBrowserInstanceUpdated(snapshot)
				if identity, ok := a.browserInstanceIdentityForProfileID(profileId); ok {
					go a.applyBrowserInstanceIdentityMarker(identity)
				}
			}
		}

		a.browserMgr.Mutex.Lock()
		profile, exists = a.browserMgr.Profiles[profileId]
		if exists && profile.Running && profile.DebugPort == debugPort && profile.DebugReady && canConnectDebugPort(debugPort, 250*time.Millisecond) {
			delete(a.browserMgr.BrowserProcesses, profileId)
			profile.Pid = 0
			shouldMonitorDetached = true
		}
		a.browserMgr.Mutex.Unlock()
		if shouldMonitorDetached {
			log.Info("浏览器启动器进程已退出，切换为调试端口存活监控",
				logger.F("profile_id", profileId),
				logger.F("profile_name", profileName),
				logger.F("debug_port", debugPort),
			)
			a.waitDetachedBrowser(profileId, debugPort)
			return
		}
	}

	a.browserMgr.Mutex.Lock()
	profile, exists = a.browserMgr.Profiles[profileId]
	wasRunning = exists && profile.Running
	if exists {
		profileName = profile.ProfileName
		a.markProfileStoppedLocked(profileId, profile)
	}
	a.browserMgr.Mutex.Unlock()

	if wasRunning {
		reason := "stopped"
		if err != nil {
			reason = "crashed"
		}
		a.handleWindowSyncProfileStopped(profileId, reason)
	}
	if wasRunning && err == nil {
		a.scheduleAutoSyncSharedExtensionDataAfterProfileStopped(profileId)
	}

	if a.ctx == nil {
		return
	}

	// 进程是正常退出（用户手动关闭）还是异常崩溃
	if wasRunning && err != nil {
		// 异常退出，推送崩溃通知
		if exists && profile != nil {
			profile.LastError = fmt.Sprintf("实例运行异常退出：%s", err.Error())
		}
		log.Error("浏览器进程异常退出", logger.F("profile_id", profileId), logger.F("profile_name", profileName), logger.F("error", err))
		a.emitEvent("browser:instance:crashed", map[string]interface{}{
			"profileId":   profileId,
			"profileName": profileName,
			"error":       err.Error(),
		})
	} else {
		a.emitEvent("browser:instance:stopped", profileId)
	}
}

func (a *App) waitDetachedBrowser(profileId string, debugPort int) {
	const (
		pollInterval = 500 * time.Millisecond
		maxMisses    = 3
	)

	log := logger.New("Browser")
	misses := 0
	for {
		if canConnectDebugPort(debugPort, 250*time.Millisecond) {
			misses = 0
			time.Sleep(pollInterval)
			continue
		}

		misses++
		if misses < maxMisses {
			time.Sleep(pollInterval)
			continue
		}

		profileName := profileId
		a.browserMgr.Mutex.Lock()
		profile, exists := a.browserMgr.Profiles[profileId]
		if !exists || !profile.Running || profile.DebugPort != debugPort {
			a.browserMgr.Mutex.Unlock()
			return
		}
		profileName = profile.ProfileName
		a.markProfileStoppedLocked(profileId, profile)
		a.browserMgr.Mutex.Unlock()
		a.handleWindowSyncProfileStopped(profileId, "stopped")
		a.scheduleAutoSyncSharedExtensionDataAfterProfileStopped(profileId)

		log.Info("检测到浏览器调试端口关闭，实例已停止",
			logger.F("profile_id", profileId),
			logger.F("profile_name", profileName),
			logger.F("debug_port", debugPort),
		)
		if a.ctx != nil {
			a.emitEvent("browser:instance:stopped", profileId)
		}
		return
	}
}

func tryCloseBrowserViaCDP(debugPort int, timeout time.Duration) bool {
	if debugPort <= 0 || !canConnectDebugPort(debugPort, 250*time.Millisecond) {
		return false
	}

	_ = cdpBrowserCall(debugPort, "Browser.close", nil)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !canConnectDebugPort(debugPort, 250*time.Millisecond) {
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false
}

func normalizeNonEmptyStrings(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		v := strings.TrimSpace(item)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func ensureNewWindowLaunchArg(args []string) []string {
	for _, arg := range args {
		if strings.EqualFold(strings.TrimSpace(arg), "--new-window") {
			return args
		}
	}
	return append(args, "--new-window")
}

func hasLaunchArgValue(args []string, target string) bool {
	target = strings.ToLower(strings.TrimSpace(target))
	if target == "" {
		return false
	}
	for _, arg := range args {
		if strings.ToLower(strings.TrimSpace(arg)) == target {
			return true
		}
	}
	return false
}

func appendLaunchTargets(args []string, profile *BrowserProfile, startURLs []string, skipDefaultStartURLs bool, defaultStartURLs []string) []string {
	if len(startURLs) > 0 {
		return append(args, startURLs...)
	}
	if !skipDefaultStartURLs {
		return browser.BuildLaunchArgs(args, profile, defaultStartURLs)
	}
	return args
}

func (a *App) setProfileLastError(profileId string, fallback *BrowserProfile, message string) *BrowserProfile {
	if a == nil || a.browserMgr == nil {
		if fallback != nil {
			fallback.LastError = message
		}
		return fallback
	}

	var snapshot *BrowserProfile
	a.browserMgr.Mutex.Lock()
	if profile, ok := a.browserMgr.Profiles[profileId]; ok && profile != nil {
		profile.LastError = message
		snapshot = copyBrowserProfileSnapshot(profile)
	} else if fallback != nil {
		fallback.LastError = message
		snapshot = copyBrowserProfileSnapshot(fallback)
	}
	a.browserMgr.Mutex.Unlock()
	return snapshot
}

func (a *App) markProfileStoppedLocked(profileId string, profile *BrowserProfile) {
	if profile != nil {
		a.recordExtensionSessionStopped(profile)
	}
	if profile == nil {
		return
	}
	profile.Running = false
	profile.DebugReady = false
	profile.Pid = 0
	profile.DebugPort = 0
	profile.RuntimeWarning = ""
	profile.LastStopAt = time.Now().Format(time.RFC3339)
	delete(a.browserMgr.BrowserProcesses, profileId)
	a.stopBrowserPageMonitor(profileId)
	a.releaseProfileXrayBridge(profileId)
	a.releaseProfileClashBridge(profileId)
	a.releaseProfileSingBoxBridge(profileId)
	a.releaseProfileSwitchBridge(profileId)
	a.releaseProfileProxyRouteBridge(profileId)
	a.releaseProfileAuthProxyBridge(profileId)
	a.clearBrowserInstanceRuntimeMarkerIndex(profileId)
	if a.launchServer != nil {
		a.launchServer.ClearActiveProfile(profileId)
	}
	a.persistBrowserProfileRuntimeState(profile)
}

func (a *App) openBrowserWindowForRunningProfile(profile *BrowserProfile, extraLaunchArgs []string, startURLs []string) error {
	chromeBinaryPath, err := a.browserMgr.ResolveChromeBinary(profile)
	if err != nil {
		return err
	}

	userDataDir := a.browserMgr.ResolveUserDataDir(profile)
	if err := os.MkdirAll(userDataDir, 0755); err != nil {
		return fmt.Errorf("无法创建用户数据目录 %s：%w", userDataDir, err)
	}

	args := []string{
		fmt.Sprintf("--user-data-dir=%s", userDataDir),
	}
	sanitizedExtraLaunchArgs, managedExtraArgs := sanitizeManagedLaunchArgs(extraLaunchArgs)
	logManagedLaunchArgOverrides(logger.New("Browser"), profile.ProfileId, "running-window.extraLaunchArgs", managedExtraArgs)
	args = append(args, sanitizedExtraLaunchArgs...)
	args = a.finalizeBrowserInstanceIndexLaunchArgs(profile.ProfileId, 0, args)
	if len(startURLs) > 0 {
		args = append(args, startURLs...)
	} else {
		args = append(args, "about:blank")
	}

	cmd := exec.Command(chromeBinaryPath, args...)
	cmd.Dir = filepath.Dir(chromeBinaryPath)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s", describeChromeProcessStartError(chromeBinaryPath, err))
	}

	go func() {
		_ = cmd.Wait()
	}()
	return nil
}

func (a *App) stopBrowserProcess(cmd *exec.Cmd) error {
	return a.stopProcessCmd(cmd)
}

func (a *App) stopProcessCmd(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}

	// Windows 下优先非强制 taskkill，尽量让 Chromium 走正常退出路径，减少“恢复页面”提示。
	if stdruntime.GOOS == "windows" {
		pid := cmd.Process.Pid
		if pid > 0 {
			softKillCmd := exec.Command("taskkill", "/PID", fmt.Sprintf("%d", pid), "/T")
			hideWindow(softKillCmd)
			if err := softKillCmd.Run(); err == nil {
				if waitProcessExitWindows(pid, 3*time.Second) {
					return nil
				}
				forceKillCmd := exec.Command("taskkill", "/F", "/PID", fmt.Sprintf("%d", pid), "/T")
				hideWindow(forceKillCmd)
				if forceErr := forceKillCmd.Run(); forceErr == nil {
					_ = waitProcessExitWindows(pid, 2*time.Second)
					return nil
				}
			}
		}
	}

	err := cmd.Process.Kill()
	if err == nil || isProcessAlreadyFinished(err) {
		return nil
	}
	return err
}

func isProcessAlreadyFinished(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(err.Error()))
	if msg == "" {
		return false
	}
	if strings.Contains(msg, "process already finished") {
		return true
	}
	if strings.Contains(msg, "not found") {
		return true
	}
	if strings.Contains(msg, "no process") {
		return true
	}
	if strings.Contains(msg, "不存在") {
		return true
	}
	return false
}

func waitProcessExitWindows(pid int, timeout time.Duration) bool {
	if pid <= 0 {
		return true
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		alive, err := isProcessAliveWindows(pid)
		if err == nil && !alive {
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
	alive, err := isProcessAliveWindows(pid)
	if err != nil {
		return false
	}
	return !alive
}

func isProcessAliveWindows(pid int) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()

	cmd := exec.CommandContext(ctx, "tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/FO", "CSV", "/NH")
	hideWindow(cmd)
	out, err := cmd.Output()
	if ctx.Err() == context.DeadlineExceeded {
		return true, fmt.Errorf("tasklist timed out")
	}
	if err != nil {
		return false, err
	}
	line := strings.TrimSpace(string(out))
	if line == "" {
		return false, nil
	}
	if strings.HasPrefix(strings.ToUpper(line), "INFO:") {
		return false, nil
	}
	token := fmt.Sprintf("\",\"%d\",", pid)
	return strings.Contains(line, token), nil
}

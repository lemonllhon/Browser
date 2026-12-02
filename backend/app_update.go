package backend

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"time"
	"trace-browser/backend/internal/logger"
	"trace-browser/backend/internal/platform"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
	updatergithub "github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

const (
	PROJECT_OFFICIAL_URL    = "https://browser.lemon.vin"
	PROJECT_RELEASE_URL     = PROJECT_OFFICIAL_URL + "/#downloads"
	OFFICIAL_UPDATE_API_URL = PROJECT_OFFICIAL_URL + "/api/trace-browser/latest"
)

const defaultWailsChecksumAssetName = "SHA256SUMS"

const (
	appUpdatePackageInstaller  = "installer"
	appUpdatePackageSelfUpdate = "selfupdate"
	appUpdatePackageManual     = "manual"
)

type AppUpdateAsset struct {
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	DownloadURL string `json:"downloadUrl"`
	Checksum    string `json:"checksum,omitempty"`
}

type AppUpdateInfo struct {
	CurrentVersion         string          `json:"currentVersion"`
	LatestVersion          string          `json:"latestVersion"`
	ReleaseName            string          `json:"releaseName"`
	ReleaseURL             string          `json:"releaseUrl"`
	PublishedAt            string          `json:"publishedAt"`
	Body                   string          `json:"body"`
	HasUpdate              bool            `json:"hasUpdate"`
	Downloaded             bool            `json:"downloaded"`
	Asset                  *AppUpdateAsset `json:"asset,omitempty"`
	InstallerAsset         *AppUpdateAsset `json:"installerAsset,omitempty"`
	PortableAsset          *AppUpdateAsset `json:"portableAsset,omitempty"`
	DistributionKind       string          `json:"distributionKind"`
	RecommendedPackageKind string          `json:"recommendedPackageKind"`
	CanSelfUpdatePortable  bool            `json:"canSelfUpdatePortable"`
	Message                string          `json:"message"`
}

type AppUpdateDownloadResult struct {
	Cancelled        bool   `json:"cancelled"`
	Message          string `json:"message"`
	Version          string `json:"version"`
	InstallerPath    string `json:"installerPath"`
	PackagePath      string `json:"packagePath"`
	ExtractedPath    string `json:"extractedPath"`
	InstallOnRestart bool   `json:"installOnRestart"`
	RestartScheduled bool   `json:"restartScheduled"`
	PackageKind      string `json:"packageKind"`
}

type AppUpdateDownloadProgress struct {
	Phase    string `json:"phase"`
	Progress int    `json:"progress"`
	Message  string `json:"message"`
}

type pendingAppUpdate struct {
	Version            string `json:"version"`
	InstallerPath      string `json:"installerPath"`
	ReleaseURL         string `json:"releaseUrl"`
	InstallOnNextStart bool   `json:"installOnNextStart"`
	CreatedAt          string `json:"createdAt"`
}

type wailsUpdateRuntime struct {
	app              *application.App
	sourceURL        string
	checksumAsset    string
	platform         string
	arch             string
	distributionKind string
	initialized      bool
	eventsRegistered bool
}

func (a *App) ConfigureOfficialWailsUpdater(wailsApp *application.App) {
	if a == nil || wailsApp == nil {
		return
	}
	a.updateRuntimeMu.Lock()
	defer a.updateRuntimeMu.Unlock()
	if a.updateRuntime == nil {
		a.updateRuntime = &wailsUpdateRuntime{}
	}
	a.updateRuntime.app = wailsApp
}

func (a *App) CheckAppUpdate() (*AppUpdateInfo, error) {
	if a == nil {
		return nil, fmt.Errorf("app is nil")
	}
	a.updateCheckMu.Lock()
	defer a.updateCheckMu.Unlock()

	currentVersion := a.appVersion()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	info, err := a.checkAppUpdateFromOfficialWailsRuntime(ctx, currentVersion)
	if err != nil {
		logger.New("App").Warn("官网 updater 检查失败，尝试备用官网 API 检查", logger.F("error", err.Error()))
		fallback, fallbackErr := a.checkAppUpdateFromWebsite(context.Background(), currentVersion)
		if fallbackErr == nil {
			return a.markDownloadedAppUpdate(ctx, fallback), nil
		}
		return nil, fmt.Errorf("%w；备用检查失败: %v", err, fallbackErr)
	}
	return a.markDownloadedAppUpdate(ctx, info), nil
}

func (a *App) checkAppUpdateFromOfficialWailsRuntime(ctx context.Context, currentVersion string) (*AppUpdateInfo, error) {
	runtime, err := a.officialWailsUpdateRuntime(ctx)
	if err != nil {
		return nil, err
	}
	result, err := runtime.app.Updater.Check(ctx)
	if err != nil {
		return nil, fmt.Errorf("Wails3 官方 updater 检查失败: %w", err)
	}
	distributionKind := a.currentUpdateDistributionKind()
	recommendedPackageKind := recommendedAppUpdatePackageKind(distributionKind)
	if result == nil {
		return &AppUpdateInfo{
			CurrentVersion:         currentVersion,
			LatestVersion:          currentVersion,
			ReleaseURL:             PROJECT_RELEASE_URL,
			HasUpdate:              false,
			DistributionKind:       distributionKind,
			RecommendedPackageKind: recommendedPackageKind,
			CanSelfUpdatePortable:  false,
			Message:                "当前已是最新版本",
		}, nil
	}

	latestVersion := normalizeVersion(result.Version)
	if latestVersion == "" {
		latestVersion = normalizeVersion(currentVersion)
	}
	asset := appUpdateAssetFromOfficialRelease(result)
	canApplyInApp := canApplyOfficialUpdateInApp(recommendedPackageKind)
	info := &AppUpdateInfo{
		CurrentVersion:         currentVersion,
		LatestVersion:          latestVersion,
		ReleaseName:            firstNonEmpty(result.Name, "v"+latestVersion, result.Version),
		ReleaseURL:             firstNonEmpty(officialReleaseURL(result), PROJECT_RELEASE_URL),
		PublishedAt:            formatOfficialReleaseTime(result.PublishedAt),
		Body:                   strings.TrimSpace(result.Notes),
		HasUpdate:              appReleaseVersionsDiffer(latestVersion, currentVersion),
		Asset:                  asset,
		InstallerAsset:         assetForInAppUpdate(asset, canApplyInApp),
		PortableAsset:          assetForPortableUpdate(asset, distributionKind),
		DistributionKind:       distributionKind,
		RecommendedPackageKind: recommendedPackageKind,
		CanSelfUpdatePortable:  recommendedPackageKind == appUpdatePackageSelfUpdate,
	}
	if !info.HasUpdate {
		info.Message = "当前已是最新版本"
	} else if asset == nil {
		info.Message = "检测到新版本，但没有找到适用于当前系统的更新包"
	} else if recommendedPackageKind == appUpdatePackageManual {
		info.Message = manualPackageUpdateMessage(distributionKind, asset.Name)
	} else if recommendedPackageKind == appUpdatePackageSelfUpdate {
		info.Message = "检测到新版本，可下载当前平台更新包并重启应用完成更新"
	} else {
		info.Message = "检测到新版本，可下载当前平台安装包进行更新"
	}
	return info, nil
}

func appUpdateAssetFromOfficialRelease(release *updater.Release) *AppUpdateAsset {
	if release == nil {
		return nil
	}
	downloadURL := officialReleaseDownloadURL(release)
	if strings.TrimSpace(downloadURL) == "" {
		return nil
	}
	return &AppUpdateAsset{
		Name:        firstNonEmpty(release.Artifact.Filename, fileNameFromURL(downloadURL), "TraceBrowser-Setup.exe"),
		Size:        release.Artifact.Size,
		DownloadURL: downloadURL,
		Checksum:    officialReleaseChecksum(release.Verification),
	}
}

func officialReleaseURL(release *updater.Release) string {
	if release == nil || release.Metadata == nil {
		return ""
	}
	if value, ok := release.Metadata["official.website.release.url"].(string); ok {
		return strings.TrimSpace(value)
	}
	if value, ok := release.Metadata["github.release.htmlURL"].(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

func officialReleaseDownloadURL(release *updater.Release) string {
	if release == nil || release.Metadata == nil {
		return ""
	}
	if value, ok := release.Metadata["official.website.asset.url"].(string); ok {
		return strings.TrimSpace(value)
	}
	if value, ok := release.Metadata["github.asset.url"].(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

func officialReleaseChecksum(verification *updater.Verification) string {
	if verification == nil || len(verification.Digest) == 0 {
		return ""
	}
	if !strings.EqualFold(strings.TrimSpace(verification.DigestAlgo), "sha256") {
		return ""
	}
	return hex.EncodeToString(verification.Digest)
}

func formatOfficialReleaseTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func (a *App) officialWailsUpdateRuntime(ctx context.Context) (*wailsUpdateRuntime, error) {
	if a == nil {
		return nil, fmt.Errorf("app is nil")
	}
	sourceURL := strings.TrimSpace(os.Getenv("TRACE_BROWSER_UPDATE_API_URL"))
	if sourceURL == "" {
		sourceURL = OFFICIAL_UPDATE_API_URL
	}
	checksumAsset := strings.TrimSpace(os.Getenv("TRACE_BROWSER_UPDATE_CHECKSUM_ASSET"))
	if checksumAsset == "" {
		checksumAsset = defaultWailsChecksumAssetName
	}
	platform := currentUpdatePlatform()
	arch := currentUpdateArch()
	distributionKind := a.currentUpdateDistributionKind()

	a.updateRuntimeMu.Lock()
	defer a.updateRuntimeMu.Unlock()
	if a.updateRuntime == nil || a.updateRuntime.app == nil {
		return nil, fmt.Errorf("Wails3 官方 updater 尚未初始化")
	}
	if a.updateRuntime.initialized &&
		a.updateRuntime.sourceURL == sourceURL &&
		a.updateRuntime.checksumAsset == checksumAsset &&
		a.updateRuntime.platform == platform &&
		a.updateRuntime.arch == arch &&
		a.updateRuntime.distributionKind == distributionKind {
		return a.updateRuntime, nil
	}

	provider := newOfficialWebsiteUpdateProvider(sourceURL, checksumAsset, distributionKind)
	wrappedProvider := &concurrentOfficialUpdateProvider{
		delegate: provider,
		cacheDir: a.appUpdateCacheDir(),
		emit:     a.emitAppUpdateDownloadProgress,
	}
	if RuntimeUsesPortableLayout(a.appRoot) {
		wrappedProvider.tempDir = a.appUpdateWorkDir()
	}
	if err := a.updateRuntime.app.Updater.Init(updater.Config{
		Providers:      []updater.Provider{wrappedProvider},
		CurrentVersion: normalizeVersion(a.appVersion()),
		Platform:       platform,
		Arch:           arch,
		Window:         updater.WindowNone,
	}); err != nil {
		return nil, fmt.Errorf("初始化 Wails3 官方 updater 失败: %w", err)
	}
	if !a.updateRuntime.eventsRegistered {
		a.registerOfficialWailsUpdateEvents(a.updateRuntime.app)
		a.updateRuntime.eventsRegistered = true
	}
	a.updateRuntime.sourceURL = sourceURL
	a.updateRuntime.checksumAsset = checksumAsset
	a.updateRuntime.platform = platform
	a.updateRuntime.arch = arch
	a.updateRuntime.distributionKind = distributionKind
	a.updateRuntime.initialized = true
	return a.updateRuntime, nil
}

func (a *App) OpenAppReleasePage(url string) error {
	target := strings.TrimSpace(url)
	if target == "" {
		target = PROJECT_RELEASE_URL
	}
	if a.ctx != nil {
		a.appRuntime().OpenExternalURL(a.ctx, target)
		return nil
	}
	return openURLWithSystem(target)
}

func (a *App) DownloadAppUpdate(info AppUpdateInfo, installOnRestart bool) (*AppUpdateDownloadResult, error) {
	a.updateDownloadMu.Lock()
	defer a.updateDownloadMu.Unlock()
	if installOnRestart {
		return nil, fmt.Errorf("请选择立即安装更新")
	}
	// Recheck online metadata before reusing any local package; the dialog may
	// refer to an older release, and client-supplied paths/digests are not authority.
	latest, err := a.CheckAppUpdate()
	if err != nil {
		return nil, err
	}
	if latest == nil || !latest.HasUpdate {
		return nil, fmt.Errorf("当前已是最新版本，请重新检查更新")
	}
	info = *latest
	kind := strings.ToLower(strings.TrimSpace(info.RecommendedPackageKind))
	if !isOfficialInstallablePackageKind(kind) {
		return nil, fmt.Errorf("当前版本不走应用内更新，请打开官方下载页手动下载并解压/安装")
	}
	switch kind {
	case appUpdatePackageInstaller:
		return a.downloadOfficialInstallerUpdate(info, installOnRestart)
	case appUpdatePackageSelfUpdate:
		return a.downloadOfficialSelfUpdate(info, installOnRestart)
	default:
		return nil, fmt.Errorf("不支持的更新包类型: %s", kind)
	}
}

func (a *App) downloadOfficialInstallerUpdate(info AppUpdateInfo, installOnRestart bool) (*AppUpdateDownloadResult, error) {
	if goruntime.GOOS != "windows" && goruntime.GOOS != "darwin" {
		return nil, fmt.Errorf("当前平台不使用安装包更新")
	}
	if installOnRestart {
		return nil, fmt.Errorf("当前平台安装包更新不支持保留下次启动安装，请选择立即下载并应用更新")
	}
	if goruntime.GOOS == "windows" {
		return a.downloadWindowsInstallerUpdate(info)
	}
	runtime, err := a.officialWailsUpdateRuntime(context.Background())
	if err != nil {
		return nil, err
	}
	if normalizeVersion(info.LatestVersion) != "" {
		release, err := runtime.app.Updater.Check(context.Background())
		if err != nil {
			return nil, fmt.Errorf("官方 updater 刷新版本信息失败: %w", err)
		}
		if release == nil {
			return nil, fmt.Errorf("当前已是最新版本，请重新检查更新")
		}
		info = *appUpdateInfoFromWebsiteRelease(a.appVersion(), a.currentUpdateDistributionKind(), release)
		a.markDownloadedAppUpdate(context.Background(), &info)
	}
	a.emitAppUpdateDownloadProgress("starting", 0, "准备下载当前平台安装包...")
	if err := runtime.app.Updater.DownloadAndInstall(context.Background()); err != nil {
		a.emitAppUpdateDownloadProgress("error", 0, err.Error())
		return nil, fmt.Errorf("当前平台安装包下载或校验失败: %w", err)
	}
	installerPath, err := a.officialDownloadedInstallerPath("")
	if err != nil {
		a.emitAppUpdateDownloadProgress("error", 0, err.Error())
		return nil, err
	}
	a.emitAppUpdateDownloadProgress("done", 100, "当前平台安装包已下载，等待打开安装程序")
	return &AppUpdateDownloadResult{
		Message:       "当前平台安装包已下载，正在打开安装程序",
		Version:       resolveUpdateVersion(info),
		InstallerPath: installerPath,
		PackageKind:   appUpdatePackageInstaller,
	}, nil
}

func (a *App) downloadOfficialSelfUpdate(info AppUpdateInfo, installOnRestart bool) (*AppUpdateDownloadResult, error) {
	if installOnRestart {
		return nil, fmt.Errorf("当前平台更新不支持保留下次启动安装，请选择立即下载并应用更新")
	}
	if goruntime.GOOS == "windows" && strings.EqualFold(a.currentUpdateDistributionKind(), "portable") {
		return a.downloadWindowsPortableUpdate(info)
	}
	runtime, err := a.officialWailsUpdateRuntime(context.Background())
	if err != nil {
		return nil, err
	}
	if normalizeVersion(info.LatestVersion) != "" {
		release, err := runtime.app.Updater.Check(context.Background())
		if err != nil {
			return nil, fmt.Errorf("官方 updater 刷新版本信息失败: %w", err)
		}
		if release == nil {
			return nil, fmt.Errorf("当前已是最新版本，请重新检查更新")
		}
		info = *appUpdateInfoFromWebsiteRelease(a.appVersion(), a.currentUpdateDistributionKind(), release)
		a.markDownloadedAppUpdate(context.Background(), &info)
	}
	a.emitAppUpdateDownloadProgress("starting", 0, "准备下载当前平台更新包...")
	if err := runtime.app.Updater.DownloadAndInstall(context.Background()); err != nil {
		a.emitAppUpdateDownloadProgress("error", 0, err.Error())
		return nil, fmt.Errorf("当前平台更新包下载或校验失败: %w", err)
	}
	packagePath, err := a.officialDownloadedUpdatePath("", appUpdatePackageSelfUpdate)
	if err != nil {
		a.emitAppUpdateDownloadProgress("error", 0, err.Error())
		return nil, err
	}
	a.emitAppUpdateDownloadProgress("done", 100, "当前平台更新包已下载，等待重启应用完成更新")
	return &AppUpdateDownloadResult{
		Message:     "当前平台更新包已下载，正在重启应用完成更新",
		Version:     resolveUpdateVersion(info),
		PackagePath: packagePath,
		PackageKind: appUpdatePackageSelfUpdate,
	}, nil
}

func (a *App) DownloadAndExtractPortableUpdate(info AppUpdateInfo) (*AppUpdateDownloadResult, error) {
	target := firstNonEmpty(updateAssetDownloadURL(info.Asset), info.ReleaseURL)
	if err := a.OpenAppReleasePage(target); err != nil {
		return nil, err
	}
	return &AppUpdateDownloadResult{
		Message:     "已打开当前平台更新包下载页，请手动安装或解压",
		Version:     resolveUpdateVersion(info),
		PackageKind: appUpdatePackageManual,
	}, nil
}

func (a *App) OpenPath(path string) error {
	target := strings.TrimSpace(path)
	if target == "" {
		return fmt.Errorf("路径不能为空")
	}
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		target = filepath.Dir(target)
	}
	return openPathInFileManager(target)
}

func (a *App) InstallDownloadedAppUpdate(installerPath string) error {
	return a.installOfficialDownloadedInstallerUpdate(installerPath)
}

func (a *App) installOfficialDownloadedInstallerUpdate(installerPath string) error {
	switch recommendedAppUpdatePackageKind(a.currentUpdateDistributionKind()) {
	case appUpdatePackageInstaller:
		return a.launchOfficialDownloadedInstallerUpdate(installerPath)
	case appUpdatePackageSelfUpdate:
		return a.restartIntoOfficialDownloadedSelfUpdate(installerPath)
	default:
		return fmt.Errorf("当前平台需要手动安装更新包")
	}
}

func (a *App) launchOfficialDownloadedInstallerUpdate(installerPath string) error {
	a.updateDownloadMu.Lock()
	defer a.updateDownloadMu.Unlock()
	if err := a.openOfficialDownloadedInstaller(installerPath); err != nil {
		a.emitAppUpdatePendingEvent("app:update:pending:install-failed", map[string]interface{}{
			"version": "",
			"error":   err.Error(),
		})
		return fmt.Errorf("打开当前平台安装包失败: %w", err)
	}
	a.clearPendingAppUpdate()
	a.emitAppUpdateDownloadProgress("done", 100, "当前平台安装包已打开，应用即将退出")
	a.setQuitMode(quitModeFull)
	go func(ctx context.Context) {
		time.Sleep(600 * time.Millisecond)
		if ctx != nil {
			if err := a.saveCurrentWindowState(ctx); err != nil {
				logger.New("App").Warn("保存窗口尺寸失败", logger.F("error", err.Error()))
			}
			a.appRuntime().CloseWindowAndWait(ctx)
			a.appRuntime().Quit(ctx)
		}
	}(a.ctx)
	return nil
}

func (a *App) openOfficialDownloadedInstaller(installerPath string) error {
	if goruntime.GOOS == "windows" {
		return a.openVerifiedWindowsInstaller(installerPath)
	}
	target, err := a.officialDownloadedUpdatePath(installerPath, appUpdatePackageInstaller)
	if err != nil {
		return err
	}
	return launchOfficialUpdateInstaller(target, nil)
}

func (a *App) restartIntoOfficialDownloadedSelfUpdate(packagePath string) error {
	if goruntime.GOOS == "windows" && strings.EqualFold(a.currentUpdateDistributionKind(), "portable") {
		return a.restartIntoWindowsPortableUpdate(packagePath)
	}
	target, err := a.officialDownloadedUpdatePath(packagePath, appUpdatePackageSelfUpdate)
	if err != nil {
		return err
	}
	if !looksLikeOfficialSelfUpdatePath(target) {
		return fmt.Errorf("当前平台更新包格式无效: %s", filepath.Base(target))
	}
	a.clearPendingAppUpdate()
	a.emitAppUpdateDownloadProgress("done", 100, "当前平台更新包已准备好，应用即将重启完成更新")
	if a.ctx != nil {
		if err := a.saveCurrentWindowState(a.ctx); err != nil {
			logger.New("App").Warn("保存窗口尺寸失败", logger.F("error", err.Error()))
		}
	}
	a.setQuitMode(quitModeFull)
	a.updateRuntimeMu.Lock()
	runtime := a.updateRuntime
	a.updateRuntimeMu.Unlock()
	if runtime == nil || runtime.app == nil || !runtime.initialized {
		return fmt.Errorf("官方 updater 尚未初始化")
	}
	if err := runtime.app.Updater.Restart(context.Background()); err != nil {
		a.emitAppUpdatePendingEvent("app:update:pending:install-failed", map[string]interface{}{
			"version": "",
			"error":   err.Error(),
		})
		return fmt.Errorf("重启应用完成更新失败: %w", err)
	}
	return nil
}

func (a *App) officialDownloadedInstallerPath(installerPath string) (string, error) {
	return a.officialDownloadedUpdatePath(installerPath, appUpdatePackageInstaller)
}

func (a *App) officialDownloadedUpdatePath(updatePath string, packageKind string) (string, error) {
	if a == nil {
		return "", fmt.Errorf("app is nil")
	}
	a.updateRuntimeMu.Lock()
	runtime := a.updateRuntime
	a.updateRuntimeMu.Unlock()
	if runtime == nil || runtime.app == nil || !runtime.initialized {
		return "", fmt.Errorf("官方 updater 尚未下载更新")
	}
	stagedPath := strings.TrimSpace(runtime.app.Updater.DownloadedPath())
	target := strings.TrimSpace(updatePath)
	if target == "" {
		target = stagedPath
	}
	if target == "" {
		return "", fmt.Errorf("当前平台安装包尚未下载")
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	if stagedPath == "" {
		return "", fmt.Errorf("当前平台安装包尚未下载")
	}
	stagedAbs, err := filepath.Abs(stagedPath)
	if err != nil {
		return "", err
	}
	if !sameUpdatePath(targetAbs, stagedAbs) {
		return "", fmt.Errorf("安装包路径不是官方 updater 本次下载的文件")
	}
	switch strings.ToLower(strings.TrimSpace(packageKind)) {
	case appUpdatePackageInstaller:
		if !looksLikeOfficialInstallerPath(targetAbs) {
			return "", fmt.Errorf("当前平台安装包格式无效: %s", filepath.Base(targetAbs))
		}
	case appUpdatePackageSelfUpdate:
		if !looksLikeOfficialSelfUpdatePath(targetAbs) {
			return "", fmt.Errorf("当前平台更新包格式无效: %s", filepath.Base(targetAbs))
		}
	}
	return targetAbs, nil
}

func (a *App) emitAppUpdateDownloadProgress(phase string, progress int, message string) {
	if a.ctx == nil {
		return
	}
	if progress < 0 {
		progress = 0
	}
	if progress > 100 {
		progress = 100
	}
	a.emitAppUpdateDownloadProgressEvent("app:update:download:progress", AppUpdateDownloadProgress{
		Phase:    phase,
		Progress: progress,
		Message:  strings.TrimSpace(message),
	})
}

func (a *App) registerOfficialWailsUpdateEvents(wailsApp *application.App) {
	if a == nil || wailsApp == nil {
		return
	}
	wailsApp.Event.On(updater.EventDownloadStarted, func(event *application.CustomEvent) {
		a.emitAppUpdateDownloadProgress("started", 0, "官方 updater 已开始下载当前平台更新包")
	})
	wailsApp.Event.On(updater.EventDownloadProgress, func(event *application.CustomEvent) {
		written, total := officialProgressBytes(event)
		progress := 0
		if total > 0 {
			progress = int(float64(written) * 100 / float64(total))
		}
		a.emitAppUpdateDownloadProgress("downloading", progress, formatDownloadProgress(written, total))
	})
	wailsApp.Event.On(updater.EventDownloadComplete, func(event *application.CustomEvent) {
		a.emitAppUpdateDownloadProgress("downloaded", 100, "当前平台更新包下载完成")
	})
	wailsApp.Event.On(updater.EventError, func(event *application.CustomEvent) {
		a.emitAppUpdateDownloadProgress("error", 0, firstNonEmpty(officialEventMessage(event), "官方 updater 更新失败"))
	})
}

func matchOfficialPlatformAsset(req updater.CheckRequest, assets []updatergithub.ReleaseAsset) int {
	return matchOfficialPlatformAssetForDistribution(req, assets, appUpdatePackageInstaller)
}

func matchOfficialPlatformAssetForDistribution(req updater.CheckRequest, assets []updatergithub.ReleaseAsset, distributionKind string) int {
	if len(assets) == 0 {
		return -1
	}
	platform := normalizeUpdatePlatform(req.Platform)
	arch := normalizeUpdateArch(req.Arch)
	platformAliases := updatePlatformAliases(platform)
	archAliases := updateArchAliases(arch)

	bestIndex := -1
	bestScore := 0
	for i, asset := range assets {
		name := strings.ToLower(strings.TrimSpace(asset.Name))
		if shouldSkipOfficialUpdateAsset(name) || !officialUpdateAssetMatchesTarget(name, platform, arch) {
			continue
		}
		score := platformUpdateAssetScoreForDistribution(name, platform, platformAliases, archAliases, distributionKind)
		if score > bestScore {
			bestScore = score
			bestIndex = i
		}
	}
	if bestScore < 125 {
		return -1
	}
	return bestIndex
}

// Scoring chooses a package format only after platform/architecture eligibility.
// An ARM64 package must never become the fallback for an unfinished amd64 build.
func officialUpdateAssetMatchesTarget(name, platform, arch string) bool {
	switch platform {
	case "windows":
		if !strings.HasSuffix(name, ".exe") && !strings.Contains(name, "windows") && !strings.Contains(name, "win-") {
			return false
		}
	case "darwin":
		if !strings.HasSuffix(name, ".dmg") {
			return false
		}
	case "linux":
		if !strings.Contains(name, "linux") && !strings.HasSuffix(name, ".deb") && !strings.HasSuffix(name, ".rpm") && !strings.HasSuffix(name, ".appimage") {
			return false
		}
	default:
		return false
	}
	for _, candidate := range []string{"amd64", "arm64"} {
		if candidate == arch {
			continue
		}
		for _, alias := range updateArchAliases(candidate) {
			if strings.Contains(name, alias) {
				return false
			}
		}
	}
	for _, alias := range updateArchAliases(arch) {
		if alias != "" && strings.Contains(name, alias) {
			return true
		}
	}
	// Historical Windows installers without an architecture suffix were x64.
	return platform == "windows" && arch == "amd64" && looksLikeOfficialInstallerAsset(name)
}

func shouldSkipOfficialUpdateAsset(name string) bool {
	if name == "" {
		return true
	}
	return strings.Contains(name, "sha256sums") ||
		strings.HasSuffix(name, ".json") ||
		strings.HasSuffix(name, ".txt") ||
		strings.HasSuffix(name, ".sig") ||
		strings.HasSuffix(name, ".asc")
}

func platformUpdateAssetScore(name string, platform string, platformAliases []string, archAliases []string) int {
	return platformUpdateAssetScoreForDistribution(name, platform, platformAliases, archAliases, appUpdatePackageInstaller)
}

func platformUpdateAssetScoreForDistribution(name string, platform string, platformAliases []string, archAliases []string, distributionKind string) int {
	if platform == "windows" {
		if strings.EqualFold(strings.TrimSpace(distributionKind), "portable") {
			return windowsPortableAssetScore(name, platformAliases, archAliases)
		}
		return windowsInstallerAssetScore(name, archAliases)
	}
	if platform == "darwin" {
		return darwinUpdateAssetScore(name, platformAliases, archAliases)
	}
	if platform == "linux" {
		return linuxUpdateAssetScore(name, platformAliases, archAliases)
	}
	return platformArchiveAssetScore(name, platformAliases, archAliases)
}

func windowsPortableAssetScore(name string, platformAliases []string, archAliases []string) int {
	if looksLikeOfficialSelfUpdateAsset(name) {
		return 250 + platformArchTokenScore(name, platformAliases, archAliases)
	}
	if !looksLikeOfficialPortableAsset(name) {
		return 0
	}
	return 180 + platformArchTokenScore(name, platformAliases, archAliases)
}

func windowsInstallerAssetScore(name string, archAliases []string) int {
	if !looksLikeOfficialInstallerAsset(name) {
		return 0
	}
	score := 150
	if strings.Contains(name, "setup") {
		score += 40
	}
	if strings.Contains(name, "windows") || strings.Contains(name, "win") {
		score += 20
	}
	for _, alias := range archAliases {
		if alias != "" && strings.Contains(name, alias) {
			score += 20
			break
		}
	}
	return score
}

func darwinUpdateAssetScore(name string, platformAliases []string, archAliases []string) int {
	if packageAssetNameDisallowed(name) {
		return 0
	}
	if !strings.HasSuffix(name, ".dmg") {
		return 0
	}
	score := platformArchTokenScore(name, platformAliases, archAliases)
	score += 70
	return score
}

func linuxUpdateAssetScore(name string, platformAliases []string, archAliases []string) int {
	score := platformArchiveAssetScore(name, platformAliases, archAliases)
	if strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tgz") {
		score += 35
	} else if strings.HasSuffix(name, ".deb") {
		score += 15
	}
	return score
}

func platformArchiveAssetScore(name string, platformAliases []string, archAliases []string) int {
	if packageAssetNameDisallowed(name) {
		return 0
	}
	if !(strings.HasSuffix(name, ".zip") || strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tgz") || strings.HasSuffix(name, ".appimage") || strings.HasSuffix(name, ".deb") || strings.HasSuffix(name, ".rpm")) {
		return 0
	}
	return platformArchTokenScore(name, platformAliases, archAliases)
}

func platformArchTokenScore(name string, platformAliases []string, archAliases []string) int {
	score := 0
	for _, alias := range platformAliases {
		if alias != "" && strings.Contains(name, alias) {
			score += 75
			break
		}
	}
	for _, alias := range archAliases {
		if alias != "" && strings.Contains(name, alias) {
			score += 50
			break
		}
	}
	return score
}

func packageAssetNameDisallowed(name string) bool {
	return strings.Contains(name, "portable") || strings.Contains(name, "selfupdate") || strings.Contains(name, "self-update")
}

func looksLikeOfficialInstallerAsset(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if !strings.HasSuffix(name, ".exe") {
		return false
	}
	if packageAssetNameDisallowed(name) {
		return false
	}
	compact := strings.NewReplacer("-", "", "_", "", " ", "").Replace(name)
	if !strings.Contains(compact, "tracebrowser") {
		return false
	}
	return strings.Contains(name, "setup") || strings.Contains(name, "installer")
}

func looksLikeOfficialSelfUpdateAsset(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if !strings.HasSuffix(name, ".zip") || (!strings.Contains(name, "windows") && !strings.Contains(name, "win")) {
		return false
	}
	if !strings.Contains(name, "selfupdate") && !strings.Contains(name, "self-update") {
		return false
	}
	compact := strings.NewReplacer("-", "", "_", "", " ", "").Replace(name)
	return strings.Contains(compact, "tracebrowser")
}

func looksLikeOfficialPortableAsset(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if !strings.HasSuffix(name, ".zip") || strings.Contains(name, "selfupdate") || strings.Contains(name, "self-update") || !strings.Contains(name, "portable") {
		return false
	}
	compact := strings.NewReplacer("-", "", "_", "", " ", "").Replace(name)
	return strings.Contains(compact, "tracebrowser")
}

func looksLikeOfficialDarwinInstallerAsset(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if !strings.HasSuffix(name, ".dmg") {
		return false
	}
	if packageAssetNameDisallowed(name) {
		return false
	}
	compact := strings.NewReplacer("-", "", "_", "", " ", "").Replace(name)
	return strings.Contains(compact, "tracebrowser")
}

func looksLikeOfficialInstallerPath(path string) bool {
	name := filepath.Base(strings.TrimSpace(path))
	switch goruntime.GOOS {
	case "windows":
		return looksLikeOfficialInstallerAsset(name)
	case "darwin":
		return looksLikeOfficialDarwinInstallerAsset(name)
	default:
		return false
	}
}

func looksLikeOfficialSelfUpdatePath(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	switch goruntime.GOOS {
	case "windows":
		return strings.EqualFold(filepath.Base(path), "trace-browser.exe")
	case "darwin":
		return strings.HasSuffix(strings.ToLower(path), ".app")
	case "linux":
		info, err := os.Stat(path)
		if err != nil {
			return false
		}
		return !info.IsDir()
	default:
		return false
	}
}

func updateAssetDownloadURL(asset *AppUpdateAsset) string {
	if asset == nil {
		return ""
	}
	return strings.TrimSpace(asset.DownloadURL)
}

func assetForInAppUpdate(asset *AppUpdateAsset, canApply bool) *AppUpdateAsset {
	if !canApply {
		return nil
	}
	return asset
}

func assetForPortableUpdate(asset *AppUpdateAsset, distributionKind string) *AppUpdateAsset {
	if !strings.EqualFold(strings.TrimSpace(distributionKind), "portable") {
		return nil
	}
	return asset
}

func recommendedAppUpdatePackageKind(distributionKind string) string {
	if shouldUseManualPackageUpdate(distributionKind) {
		return appUpdatePackageManual
	}
	if strings.EqualFold(strings.TrimSpace(distributionKind), "portable") {
		return appUpdatePackageSelfUpdate
	}
	switch goruntime.GOOS {
	case "windows":
		return appUpdatePackageInstaller
	case "darwin":
		return appUpdatePackageInstaller
	default:
		return appUpdatePackageManual
	}
}

func canApplyOfficialUpdateInApp(packageKind string) bool {
	switch strings.ToLower(strings.TrimSpace(packageKind)) {
	case appUpdatePackageInstaller, appUpdatePackageSelfUpdate:
		return true
	default:
		return false
	}
}

func currentUpdatePlatform() string {
	return normalizeUpdatePlatform(goruntime.GOOS)
}

func currentUpdateArch() string {
	return normalizeUpdateArch(platform.NativeArchitecture())
}

func normalizeUpdatePlatform(platform string) string {
	platform = strings.ToLower(strings.TrimSpace(platform))
	switch platform {
	case "win", "win32", "windows":
		return "windows"
	case "mac", "macos", "osx", "darwin":
		return "darwin"
	case "linux":
		return "linux"
	default:
		if platform == "" {
			return goruntime.GOOS
		}
		return platform
	}
}

func normalizeUpdateArch(arch string) string {
	arch = strings.ToLower(strings.TrimSpace(arch))
	switch arch {
	case "x64", "x86_64", "amd64":
		return "amd64"
	case "aarch64", "arm64":
		return "arm64"
	default:
		if arch == "" {
			return goruntime.GOARCH
		}
		return arch
	}
}

func updatePlatformAliases(platform string) []string {
	switch normalizeUpdatePlatform(platform) {
	case "windows":
		return []string{"windows", "win"}
	case "darwin":
		return []string{"darwin", "macos", "mac"}
	case "linux":
		return []string{"linux"}
	default:
		return []string{strings.ToLower(strings.TrimSpace(platform))}
	}
}

func updateArchAliases(arch string) []string {
	switch normalizeUpdateArch(arch) {
	case "amd64":
		return []string{"amd64", "x64", "x86_64"}
	case "arm64":
		return []string{"arm64", "aarch64"}
	default:
		return []string{strings.ToLower(strings.TrimSpace(arch))}
	}
}

func sameUpdatePath(a string, b string) bool {
	a = filepath.Clean(strings.TrimSpace(a))
	b = filepath.Clean(strings.TrimSpace(b))
	if goruntime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func officialProgressBytes(event *application.CustomEvent) (int64, int64) {
	if event == nil {
		return 0, 0
	}
	if progress, ok := event.Data.(updater.Progress); ok {
		return progress.Written, progress.Total
	}
	if progress, ok := event.Data.(*updater.Progress); ok && progress != nil {
		return progress.Written, progress.Total
	}
	var progress updater.Progress
	payload, err := json.Marshal(event.Data)
	if err != nil {
		return 0, 0
	}
	if err := json.Unmarshal(payload, &progress); err != nil {
		return 0, 0
	}
	return progress.Written, progress.Total
}

func officialEventMessage(event *application.CustomEvent) string {
	if event == nil {
		return ""
	}
	if info, ok := event.Data.(updater.ErrorInfo); ok {
		return strings.TrimSpace(info.Message)
	}
	if info, ok := event.Data.(*updater.ErrorInfo); ok && info != nil {
		return strings.TrimSpace(info.Message)
	}
	var info updater.ErrorInfo
	payload, err := json.Marshal(event.Data)
	if err != nil {
		return ""
	}
	if err := json.Unmarshal(payload, &info); err != nil {
		return ""
	}
	return strings.TrimSpace(info.Message)
}

func (a *App) emitPendingAppUpdateIfNeeded() {
	a.clearPendingAppUpdate()
}

func (a *App) pendingAppUpdatePath() string {
	return filepath.Join(a.appUpdateWorkDir(), "pending-update.json")
}

func (a *App) legacyPendingAppUpdatePath() string {
	return filepath.Join(a.localAppUpdateWorkDir(), "pending-update.json")
}

func (a *App) appUpdateWorkDir() string {
	if RuntimeUsesPortableLayout(a.appRoot) {
		return a.localAppUpdateWorkDir()
	}
	if base, err := os.UserCacheDir(); err == nil && strings.TrimSpace(base) != "" {
		return filepath.Join(base, "Trace Browser", "updates")
	}
	if tmp := strings.TrimSpace(os.TempDir()); tmp != "" {
		return filepath.Join(tmp, "trace-browser-updates")
	}
	return a.localAppUpdateWorkDir()
}

func (a *App) localAppUpdateWorkDir() string {
	return a.resolveAppPath(filepath.Join("data", "updates"))
}

func (a *App) clearPendingAppUpdate() {
	_ = os.Remove(a.pendingAppUpdatePath())
	_ = os.Remove(a.legacyPendingAppUpdatePath())
}

func formatDownloadProgress(written int64, totalSize int64) string {
	if totalSize > 0 {
		return fmt.Sprintf("正在下载 %.1f/%.1f MB", float64(written)/1024/1024, float64(totalSize)/1024/1024)
	}
	return fmt.Sprintf("正在下载 %.1f MB", float64(written)/1024/1024)
}

func resolveUpdateVersion(info AppUpdateInfo) string {
	version := normalizeVersion(firstNonEmpty(info.LatestVersion, info.ReleaseName))
	if version == "" {
		return "latest"
	}
	return version
}

func openURLWithSystem(url string) error {
	switch goruntime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}

func normalizeVersion(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(strings.TrimPrefix(value, "v"), "V")
	return strings.TrimSpace(value)
}

func compareVersions(a string, b string) int {
	ap := versionParts(a)
	bp := versionParts(b)
	maxLen := len(ap)
	if len(bp) > maxLen {
		maxLen = len(bp)
	}
	for i := 0; i < maxLen; i++ {
		av, bv := 0, 0
		if i < len(ap) {
			av = ap[i]
		}
		if i < len(bp) {
			bv = bp[i]
		}
		if av > bv {
			return 1
		}
		if av < bv {
			return -1
		}
	}
	return 0
}

func appReleaseVersionsDiffer(latestVersion string, currentVersion string) bool {
	latest := normalizeVersion(latestVersion)
	current := normalizeVersion(currentVersion)
	if latest == "" || current == "" || strings.EqualFold(current, "unknown") {
		return latest != ""
	}
	return compareVersions(latest, current) > 0
}

func (a *App) currentUpdateDistributionKind() string {
	if a.isSourceCheckoutRoot() {
		return "dev"
	}
	if goruntime.GOOS == "windows" {
		if _, err := os.Stat(filepath.Join(a.appRootAbs(), "Uninstall.exe")); err == nil {
			return "installer"
		}
		return "portable"
	}
	return "installer"
}

func shouldUseManualPackageUpdate(distributionKind string) bool {
	switch strings.ToLower(strings.TrimSpace(distributionKind)) {
	case "dev":
		return true
	default:
		return false
	}
}

func isOfficialInstallablePackageKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case appUpdatePackageInstaller, appUpdatePackageSelfUpdate:
		return true
	default:
		return false
	}
}

func manualPackageUpdateMessage(distributionKind string, assetName string) string {
	if strings.EqualFold(strings.TrimSpace(distributionKind), "portable") {
		return "检测到新版本，当前为解压版，请打开官方下载页下载 ZIP 后自行解压"
	}
	label := updatePackageDisplayName(assetName)
	if label == "" {
		label = "发布包"
	}
	return "检测到新版本，请打开官方下载页手动下载" + label
}

func updatePackageDisplayName(assetName string) string {
	name := strings.ToLower(strings.TrimSpace(assetName))
	switch {
	case strings.HasSuffix(name, ".dmg"):
		return "DMG 安装包"
	case strings.HasSuffix(name, ".exe"):
		return "EXE 安装包"
	case strings.HasSuffix(name, ".deb"):
		return "DEB 安装包"
	case strings.HasSuffix(name, ".tar.gz"), strings.HasSuffix(name, ".tgz"):
		return "TAR.GZ 发布包"
	case strings.HasSuffix(name, ".zip"):
		return "ZIP 发布包"
	default:
		return ""
	}
}

func (a *App) isSourceCheckoutRoot() bool {
	root := a.appRootAbs()
	if root == "" {
		return false
	}
	requiredFiles := []string{"go.mod", filepath.Join("build", "config.yml")}
	for _, name := range requiredFiles {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			return false
		}
	}
	if info, err := os.Stat(filepath.Join(root, "frontend")); err != nil || !info.IsDir() {
		return false
	}
	return true
}

func versionParts(value string) []int {
	value = normalizeVersion(value)
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == '.' || r == '-' || r == '_'
	})
	out := make([]int, 0, len(parts))
	for _, part := range parts {
		n := 0
		for _, r := range part {
			if r < '0' || r > '9' {
				break
			}
			n = n*10 + int(r-'0')
		}
		out = append(out, n)
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func fileNameFromURL(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err == nil && strings.TrimSpace(parsed.Path) != "" {
		return filepath.Base(parsed.Path)
	}
	if rawURL = strings.TrimSpace(rawURL); rawURL != "" {
		return filepath.Base(rawURL)
	}
	return ""
}

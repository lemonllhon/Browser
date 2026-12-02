package backend

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

func (a *App) downloadWindowsInstallerUpdate(info AppUpdateInfo) (*AppUpdateDownloadResult, error) {
	release, err := windowsInstallerRelease(info)
	if err != nil {
		return nil, err
	}

	// Wails stages in the executable's directory before invoking its provider.
	// The installer does not need a same-filesystem swap, so download it to the
	// user's update cache and wait until launch to request elevation.
	provider := &concurrentOfficialUpdateProvider{
		delegate: newOfficialWebsiteUpdateProvider("", "", "installer"),
		cacheDir: a.appUpdateCacheDir(),
		tempDir:  a.appUpdateWorkDir(),
		emit:     a.emitAppUpdateDownloadProgress,
	}
	a.emitAppUpdateDownloadProgress("starting", 0, "正在核对官方安装包...")
	path, err := provider.downloadToCache(context.Background(), release)
	if err != nil {
		a.emitAppUpdateDownloadProgress("error", 0, err.Error())
		return nil, fmt.Errorf("Windows 安装包下载或校验失败: %w", err)
	}
	a.emitAppUpdateDownloadProgress("done", 100, "当前平台安装包已下载，等待打开安装程序")
	return &AppUpdateDownloadResult{
		Message:       "当前平台安装包已下载，正在打开安装程序",
		Version:       release.Version,
		InstallerPath: path,
		PackageKind:   appUpdatePackageInstaller,
	}, nil
}

func (a *App) openVerifiedWindowsInstaller(installerPath string) error {
	info, err := a.CheckAppUpdate()
	if err != nil {
		return err
	}
	release, err := windowsInstallerRelease(*info)
	if err != nil {
		return err
	}
	target, err := windowsInstallerCacheTarget(a.appUpdateCacheDir(), release, installerPath)
	if err != nil {
		return err
	}
	return launchOfficialUpdateInstaller(target, func() error {
		if err := verifyAppUpdateFile(context.Background(), target, release); err != nil {
			return fmt.Errorf("当前官方安装包不可用，请重新下载: %w", err)
		}
		return nil
	})
}

func windowsInstallerRelease(info AppUpdateInfo) (*updater.Release, error) {
	if !info.HasUpdate {
		return nil, fmt.Errorf("当前已是最新版本，请重新检查更新")
	}
	if info.RecommendedPackageKind != appUpdatePackageInstaller || info.Asset == nil ||
		filepath.Base(info.Asset.Name) != info.Asset.Name || !looksLikeOfficialInstallerAsset(info.Asset.Name) {
		return nil, fmt.Errorf("官网未提供当前 Windows 版本的安装包")
	}
	release := appUpdateReleaseForInfo(&info)
	if release.Verification == nil {
		return nil, fmt.Errorf("官网未提供当前 Windows 安装包的完整 SHA-256 校验信息")
	}
	return release, nil
}

func windowsInstallerCacheTarget(cacheDir string, release *updater.Release, suppliedPath string) (string, error) {
	path := appUpdateCachePath(cacheDir, release)
	if path == "" {
		return "", fmt.Errorf("当前 Windows 安装包尚未下载")
	}
	target, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if suppliedPath = strings.TrimSpace(suppliedPath); suppliedPath != "" {
		if !filepath.IsAbs(suppliedPath) || !sameUpdatePath(target, suppliedPath) {
			return "", fmt.Errorf("请选择当前版本的官方更新安装包，或重新下载")
		}
	}
	return target, nil
}

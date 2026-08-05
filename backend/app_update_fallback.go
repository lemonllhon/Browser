package backend

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

func (a *App) checkAppUpdateFromWebsite(ctx context.Context, currentVersion string) (*AppUpdateInfo, error) {
	if a == nil {
		return nil, fmt.Errorf("app is nil")
	}
	endpoint := strings.TrimSpace(os.Getenv("TRACE_BROWSER_UPDATE_API_URL"))
	if endpoint == "" {
		endpoint = OFFICIAL_UPDATE_API_URL
	}
	checksumAsset := strings.TrimSpace(os.Getenv("TRACE_BROWSER_UPDATE_CHECKSUM_ASSET"))
	if checksumAsset == "" {
		checksumAsset = defaultWailsChecksumAssetName
	}
	provider := newOfficialWebsiteUpdateProvider(endpoint, checksumAsset, a.currentUpdateDistributionKind())
	release, err := provider.Check(ctx, updater.CheckRequest{
		CurrentVersion: currentVersion,
		Platform:       currentUpdatePlatform(),
		Arch:           currentUpdateArch(),
	})
	if err != nil {
		return nil, err
	}
	if release == nil {
		return appUpdateNoUpdateInfo(currentVersion, a.currentUpdateDistributionKind(), "当前已是最新版本"), nil
	}
	return appUpdateInfoFromWebsiteRelease(currentVersion, a.currentUpdateDistributionKind(), release), nil
}

func appUpdateNoUpdateInfo(currentVersion string, distributionKind string, message string) *AppUpdateInfo {
	recommendedPackageKind := recommendedAppUpdatePackageKind(distributionKind)
	return &AppUpdateInfo{
		CurrentVersion:         currentVersion,
		LatestVersion:          currentVersion,
		ReleaseURL:             PROJECT_RELEASE_URL,
		HasUpdate:              false,
		DistributionKind:       distributionKind,
		RecommendedPackageKind: recommendedPackageKind,
		CanSelfUpdatePortable:  false,
		Message:                firstNonEmpty(message, "当前已是最新版本"),
	}
}

func appUpdateInfoFromWebsiteRelease(currentVersion string, distributionKind string, release *updater.Release) *AppUpdateInfo {
	recommendedPackageKind := recommendedAppUpdatePackageKind(distributionKind)
	canApplyInApp := canApplyOfficialUpdateInApp(recommendedPackageKind)
	latestVersion := normalizeVersion(release.Version)
	asset := appUpdateAssetFromOfficialRelease(release)
	info := &AppUpdateInfo{
		CurrentVersion:         currentVersion,
		LatestVersion:          latestVersion,
		ReleaseName:            firstNonEmpty(release.Name, "v"+latestVersion, release.Version),
		ReleaseURL:             firstNonEmpty(officialReleaseURL(release), PROJECT_RELEASE_URL),
		PublishedAt:            formatOfficialReleaseTime(release.PublishedAt),
		Body:                   release.Notes,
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
	return info
}

package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
	updatergithub "github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

type githubReleaseResponse struct {
	TagName     string                    `json:"tag_name"`
	Name        string                    `json:"name"`
	Body        string                    `json:"body"`
	HTMLURL     string                    `json:"html_url"`
	PublishedAt time.Time                 `json:"published_at"`
	Assets      []githubReleaseAssetEntry `json:"assets"`
}

type githubReleaseAssetEntry struct {
	Name               string `json:"name"`
	ContentType        string `json:"content_type"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

func (a *App) checkAppUpdateFromGithubRelease(ctx context.Context, currentVersion string) (*AppUpdateInfo, error) {
	owner, repo, err := resolveOfficialUpdateRepository()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	endpoint := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", owner, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if token := strings.TrimSpace(os.Getenv("TRACE_BROWSER_UPDATE_TOKEN")); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GitHub Releases 请求失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return appUpdateNoUpdateInfo(currentVersion, a.currentUpdateDistributionKind(), "未找到官方发布版本"), nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("GitHub Releases 返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var release githubReleaseResponse
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return nil, fmt.Errorf("解析 GitHub Releases 响应失败: %w", err)
	}
	return appUpdateInfoFromGithubRelease(currentVersion, a.currentUpdateDistributionKind(), release), nil
}

func appUpdateNoUpdateInfo(currentVersion string, distributionKind string, message string) *AppUpdateInfo {
	recommendedPackageKind := recommendedAppUpdatePackageKind(distributionKind)
	return &AppUpdateInfo{
		CurrentVersion:         currentVersion,
		LatestVersion:          currentVersion,
		ReleaseURL:             PROJECT_GITHUB_URL + "/latest",
		HasUpdate:              false,
		DistributionKind:       distributionKind,
		RecommendedPackageKind: recommendedPackageKind,
		CanSelfUpdatePortable:  false,
		Message:                firstNonEmpty(message, "当前已是最新版本"),
	}
}

func appUpdateInfoFromGithubRelease(currentVersion string, distributionKind string, release githubReleaseResponse) *AppUpdateInfo {
	latestVersion := normalizeVersion(firstNonEmpty(release.TagName, release.Name))
	if latestVersion == "" {
		latestVersion = normalizeVersion(currentVersion)
	}
	recommendedPackageKind := recommendedAppUpdatePackageKind(distributionKind)
	canApplyInApp := canApplyOfficialUpdateInApp(recommendedPackageKind)
	asset := appUpdateAssetFromGithubRelease(release, distributionKind)

	info := &AppUpdateInfo{
		CurrentVersion:         currentVersion,
		LatestVersion:          latestVersion,
		ReleaseName:            firstNonEmpty(release.Name, "v"+latestVersion, release.TagName),
		ReleaseURL:             firstNonEmpty(release.HTMLURL, PROJECT_GITHUB_URL+"/latest"),
		PublishedAt:            formatOfficialReleaseTime(release.PublishedAt),
		Body:                   strings.TrimSpace(release.Body),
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

func appUpdateAssetFromGithubRelease(release githubReleaseResponse, distributionKind string) *AppUpdateAsset {
	assets := make([]updatergithub.ReleaseAsset, 0, len(release.Assets))
	for _, asset := range release.Assets {
		assets = append(assets, updatergithub.ReleaseAsset{
			Name:        asset.Name,
			ContentType: asset.ContentType,
			Size:        asset.Size,
			URL:         asset.BrowserDownloadURL,
		})
	}
	idx := matchOfficialPlatformAssetForDistribution(updater.CheckRequest{
		Platform: currentUpdatePlatform(),
		Arch:     currentUpdateArch(),
	}, assets, distributionKind)
	if idx < 0 || idx >= len(assets) {
		return nil
	}
	picked := assets[idx]
	return &AppUpdateAsset{
		Name:        firstNonEmpty(picked.Name, fileNameFromURL(picked.URL), "TraceBrowser-Setup.exe"),
		Size:        picked.Size,
		DownloadURL: strings.TrimSpace(picked.URL),
	}
}

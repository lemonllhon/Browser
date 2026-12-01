package backend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

// Cache identities bind a package to the freshly checked version, architecture
// and official digest. A matching filename or file size alone is insufficient.
func appUpdateCachePath(root string, release *updater.Release) string {
	if root == "" || release == nil || normalizeVersion(release.Version) == "" ||
		release.Verification == nil || !strings.EqualFold(release.Verification.DigestAlgo, "sha256") || len(release.Verification.Digest) != sha256.Size {
		return ""
	}
	identity, _ := json.Marshal(struct {
		Version, Platform, Arch, Name, Digest string
		Size                                  int64
	}{normalizeVersion(release.Version), release.Artifact.Platform, release.Artifact.Arch, release.Artifact.Filename,
		hex.EncodeToString(release.Verification.Digest), release.Artifact.Size})
	key := sha256.Sum256(identity)
	return filepath.Join(root, hex.EncodeToString(key[:]), "package"+officialUpdateTempSuffix(release))
}

func verifyAppUpdateFile(ctx context.Context, path string, release *updater.Release) error {
	if release == nil {
		return fmt.Errorf("缺少更新包元数据")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 {
		return fmt.Errorf("更新包不是有效文件")
	}
	if release.Artifact.Size > 0 && info.Size() != release.Artifact.Size {
		return fmt.Errorf("更新包大小不匹配")
	}
	if release.Verification == nil || !strings.EqualFold(release.Verification.DigestAlgo, "sha256") || len(release.Verification.Digest) != sha256.Size {
		return fmt.Errorf("缺少用于核对本地更新包的 SHA-256")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := copyWithContext(ctx, digest, file); err != nil {
		return err
	}
	if !bytes.Equal(digest.Sum(nil), release.Verification.Digest) {
		return fmt.Errorf("本地更新包校验失败")
	}
	return nil
}

func findCachedAppUpdate(ctx context.Context, root string, release *updater.Release) string {
	path := appUpdateCachePath(root, release)
	if path == "" || verifyAppUpdateFile(ctx, path, release) != nil {
		return ""
	}
	return path
}

func cacheAppUpdateFile(ctx context.Context, root string, release *updater.Release, source string) error {
	destination := appUpdateCachePath(root, release)
	if destination == "" {
		return nil
	}
	if err := verifyAppUpdateFile(ctx, source, release); err != nil {
		return err
	}
	if filepath.Clean(source) == filepath.Clean(destination) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		return err
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.CreateTemp(filepath.Dir(destination), ".partial-*")
	if err != nil {
		return err
	}
	tempPath := output.Name()
	defer os.Remove(tempPath)
	_, copyErr := copyWithContext(ctx, output, input)
	if copyErr == nil {
		copyErr = output.Sync()
	}
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tempPath, destination)
}

func appUpdateReleaseForInfo(info *AppUpdateInfo) *updater.Release {
	if info == nil || info.Asset == nil {
		return nil
	}
	asset := info.Asset
	release := &updater.Release{
		Version:  normalizeVersion(info.LatestVersion),
		Artifact: updater.Artifact{Filename: asset.Name, Size: asset.Size, Platform: currentUpdatePlatform(), Arch: currentUpdateArch()},
		Metadata: map[string]any{"official.website.asset.url": asset.DownloadURL},
	}
	if digest, err := hex.DecodeString(strings.TrimSpace(asset.Checksum)); err == nil && len(digest) == sha256.Size {
		release.Verification = &updater.Verification{DigestAlgo: "sha256", Digest: digest}
	}
	return release
}

func (a *App) appUpdateCacheDir() string { return filepath.Join(a.appUpdateWorkDir(), "packages") }

func (a *App) markDownloadedAppUpdate(ctx context.Context, info *AppUpdateInfo) *AppUpdateInfo {
	if info == nil || !info.HasUpdate || !isOfficialInstallablePackageKind(info.RecommendedPackageKind) {
		return info
	}
	release := appUpdateReleaseForInfo(info)
	if appUpdateCachePath(a.appUpdateCacheDir(), release) == "" {
		return info
	}
	cached := findCachedAppUpdate(ctx, a.appUpdateCacheDir(), release)
	if cached == "" {
		for _, candidate := range a.existingAppUpdatePackages(release) {
			if ctx.Err() != nil {
				break
			}
			if cacheAppUpdateFile(ctx, a.appUpdateCacheDir(), release, candidate) == nil {
				cached = findCachedAppUpdate(ctx, a.appUpdateCacheDir(), release)
				if cached != "" {
					break
				}
			}
		}
	}
	info.Downloaded = cached != ""
	if info.Downloaded {
		info.Message = "本地已有最新版本更新包，已校验，可直接安装"
	}
	return info
}

// Include prior updater staging and the exact official filename in Downloads.
// Never scan arbitrary user files or trust an old staging manifest's version.
func (a *App) existingAppUpdatePackages(release *updater.Release) []string {
	candidates := []string{}
	a.updateRuntimeMu.Lock()
	runtime := a.updateRuntime
	a.updateRuntimeMu.Unlock()
	if runtime != nil && runtime.app != nil {
		if staged := runtime.app.Updater.DownloadedPath(); staged != "" {
			candidates = append(candidates, staged)
		}
	}
	filename := filepath.Base(release.Artifact.Filename)
	portableLayout := RuntimeUsesPortableLayout(a.appRoot)
	if root, err := os.UserHomeDir(); !portableLayout && err == nil && filename != "." && filename != "" {
		candidates = append(candidates, filepath.Join(root, "Downloads", filename))
	}
	type stagedFile struct {
		path     string
		modified time.Time
	}
	staged := []stagedFile{}
	type stagedLocation struct{ root, prefix, filename string }
	locations := []stagedLocation{{a.appUpdateWorkDir(), "portable-update-", "package.zip"}}
	if !portableLayout {
		locations = append(locations, stagedLocation{os.TempDir(), "wails-update-", filename})
	}
	for _, location := range locations {
		entries, _ := os.ReadDir(location.root)
		for _, entry := range entries {
			if !entry.IsDir() || !strings.HasPrefix(entry.Name(), location.prefix) {
				continue
			}
			path := filepath.Join(location.root, entry.Name(), location.filename)
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				staged = append(staged, stagedFile{path, info.ModTime()})
			}
		}
	}
	sort.Slice(staged, func(i, j int) bool { return staged[i].modified.After(staged[j].modified) })
	for index, item := range staged {
		if index >= 32 {
			break
		}
		candidates = append(candidates, item.path)
	}
	return candidates
}

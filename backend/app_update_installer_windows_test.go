//go:build windows

package backend

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWindowsInstallerDownloadUsesVerifiedUserCache(t *testing.T) {
	const version = "99.88.77"
	filename := "TraceBrowser-Setup-" + version + "-win-x64.exe"
	if currentUpdateArch() == "arm64" {
		filename = "TraceBrowser-Setup-" + version + "-win-arm64.exe"
	}
	content := []byte("test-only Windows installer")
	digest := sha256.Sum256(content)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release":
			if r.URL.Query().Get("arch") != currentUpdateArch() || r.URL.Query().Get("package") != "installer" {
				http.Error(w, "wrong release selection", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(officialWebsiteReleaseResponse{
				OK: true, Version: version,
				Assets: []officialWebsiteReleaseAsset{
					{Name: filename, Size: int64(len(content)), DownloadURL: "/setup.exe"},
					{Name: "SHA256SUMS", DownloadURL: "/checksums"},
				},
			})
		case "/checksums":
			_, _ = fmt.Fprintf(w, "%x  %s\n", digest, filename)
		case "/setup.exe":
			requests.Add(1)
			http.ServeContent(w, r, filename, time.Time{}, bytes.NewReader(content))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	userCache := t.TempDir()
	t.Setenv("LOCALAPPDATA", userCache)
	t.Setenv("TRACE_BROWSER_UPDATE_API_URL", server.URL+"/release")
	t.Setenv("TRACE_BROWSER_UPDATE_CHECKSUM_ASSET", "SHA256SUMS")
	installRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(installRoot, "Uninstall.exe"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	app := &App{appRoot: installRoot, version: "2.9.0"}
	result, err := app.DownloadAppUpdate(AppUpdateInfo{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Version != version || result.PackageKind != appUpdatePackageInstaller {
		t.Fatalf("unexpected download result: %+v", result)
	}
	relative, err := filepath.Rel(userCache, result.InstallerPath)
	if err != nil || strings.HasPrefix(relative, "..") {
		t.Fatalf("installer was staged outside the user cache: %s", result.InstallerPath)
	}
	entries, err := os.ReadDir(installRoot)
	if err != nil || len(entries) != 1 {
		t.Fatalf("download wrote into the installation directory: %v, %v", entries, err)
	}

	firstRequests := requests.Load()
	if firstRequests == 0 {
		t.Fatal("installer was never downloaded")
	}
	reopened := &App{appRoot: installRoot, version: "2.9.0"}
	latest, err := reopened.CheckAppUpdate()
	if err != nil || latest == nil || !latest.Downloaded {
		t.Fatalf("reopened app did not recognize the verified installer: %+v, %v", latest, err)
	}
	reused, err := reopened.DownloadAppUpdate(AppUpdateInfo{}, false)
	if err != nil || reused.InstallerPath != result.InstallerPath || requests.Load() != firstRequests {
		t.Fatalf("cache was not reused: %+v, %v", reused, err)
	}
	release, err := windowsInstallerRelease(*latest)
	if err != nil {
		t.Fatal(err)
	}
	target, err := windowsInstallerCacheTarget(reopened.appUpdateCacheDir(), release, "")
	if err != nil || target != result.InstallerPath || verifyAppUpdateFile(t.Context(), target, release) != nil {
		t.Fatalf("empty installer path did not resolve to the verified update: %s, %v", target, err)
	}
	if err := reopened.openVerifiedWindowsInstaller(filepath.Join(installRoot, filename)); err == nil || !strings.Contains(err.Error(), "官方更新安装包") {
		t.Fatalf("arbitrary caller path reached the installer launcher: %v", err)
	}
	if err := os.WriteFile(target, bytes.Repeat([]byte("x"), len(content)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := reopened.openVerifiedWindowsInstaller(""); err == nil || !strings.Contains(err.Error(), "校验失败") {
		t.Fatalf("corrupt installer reached the installer launcher: %v", err)
	}
}

func TestWindowsInstallerNeedsOfficialSHA256(t *testing.T) {
	info := AppUpdateInfo{
		HasUpdate: true, LatestVersion: "99.88.77", RecommendedPackageKind: appUpdatePackageInstaller,
		Asset: &AppUpdateAsset{Name: "TraceBrowser-Setup-99.88.77-win-x64.exe", DownloadURL: "https://example.test/setup.exe"},
	}
	for _, checksum := range []string{"", strings.Repeat("z", 64), strings.Repeat("a", 32)} {
		info.Asset.Checksum = checksum
		if _, err := windowsInstallerRelease(info); err == nil || !strings.Contains(err.Error(), "SHA-256") {
			t.Fatalf("invalid or absent checksum was accepted: %v", err)
		}
	}
}

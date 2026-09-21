package backend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

func cacheTestRelease(content []byte, url string) *updater.Release {
	digest := sha256.Sum256(content)
	return &updater.Release{
		Version: "2.9.1", Artifact: updater.Artifact{Filename: "TraceBrowser-Setup-2.9.1-win-x64.exe", Size: int64(len(content)), Platform: "windows", Arch: "amd64"},
		Verification: &updater.Verification{DigestAlgo: "sha256", Digest: digest[:]},
		Metadata:     map[string]any{"official.website.asset.url": url},
	}
}

func TestUpdateDownloadReusesVerifiedCacheAcrossProviders(t *testing.T) {
	content := []byte(strings.Repeat("official update payload", 100))
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.ServeContent(w, r, "setup.exe", time.Time{}, bytes.NewReader(content))
	}))
	defer server.Close()
	root := t.TempDir()
	release := cacheTestRelease(content, server.URL)
	newProvider := func() *concurrentOfficialUpdateProvider {
		return &concurrentOfficialUpdateProvider{delegate: newOfficialWebsiteUpdateProvider(server.URL, "", "installer"), client: server.Client(), cacheDir: root}
	}
	var first bytes.Buffer
	if err := newProvider().Download(t.Context(), release, &first, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Bytes(), content) {
		t.Fatal("first package content mismatch")
	}
	before := requests.Load()
	if before == 0 {
		t.Fatal("first download never fetched the package")
	}
	var second bytes.Buffer
	if err := newProvider().Download(t.Context(), release, &second, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(second.Bytes(), content) || requests.Load() != before {
		t.Fatal("verified local update was downloaded again")
	}

	// A corrupt file must be replaced, even when its length and name are correct.
	path := appUpdateCachePath(root, release)
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), len(content)), 0600); err != nil {
		t.Fatal(err)
	}
	var repaired bytes.Buffer
	if err := newProvider().Download(t.Context(), release, &repaired, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(repaired.Bytes(), content) || requests.Load() <= before {
		t.Fatal("corrupt cache was not redownloaded")
	}
	if got := findCachedAppUpdate(t.Context(), root, release); got == "" {
		t.Fatal("replacement package was not cached")
	}
}

func TestUpdateCacheIdentityRequiresLatestVersionArchitectureAndDigest(t *testing.T) {
	content := []byte("verified cached installer")
	release := cacheTestRelease(content, "https://example.test/update")
	root := t.TempDir()
	source := filepath.Join(t.TempDir(), "download.exe")
	if err := os.WriteFile(source, content, 0600); err != nil {
		t.Fatal(err)
	}
	if err := cacheAppUpdateFile(t.Context(), root, release, source); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		change func(*updater.Release)
	}{
		{"new-version", func(r *updater.Release) { r.Version = "2.9.2" }},
		{"other-arch", func(r *updater.Release) { r.Artifact.Arch = "arm64" }},
		{"changed-package", func(r *updater.Release) { r.Artifact.Filename = "another.exe" }},
		{"new-digest", func(r *updater.Release) {
			r.Verification = &updater.Verification{DigestAlgo: "sha256", Digest: bytes.Repeat([]byte{1}, 32)}
		}},
		{"no-trusted-digest", func(r *updater.Release) { r.Verification = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := *release
			tc.change(&changed)
			if findCachedAppUpdate(t.Context(), root, &changed) != "" {
				t.Fatal("stale or incompatible package was reused")
			}
		})
	}
	if findCachedAppUpdate(t.Context(), root, release) == "" {
		t.Fatal("valid cache disappeared")
	}
}

func TestInvalidUpdateDownloadNeverCreatesReusableCache(t *testing.T) {
	expected := []byte("trusted payload")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "setup.exe", time.Time{}, bytes.NewReader(bytes.Repeat([]byte("x"), len(expected))))
	}))
	defer server.Close()
	root := t.TempDir()
	release := cacheTestRelease(expected, server.URL)
	provider := &concurrentOfficialUpdateProvider{delegate: newOfficialWebsiteUpdateProvider(server.URL, "", "installer"), client: server.Client(), cacheDir: root}
	var output bytes.Buffer
	if err := provider.Download(t.Context(), release, &output, nil); err == nil {
		t.Fatal("checksum mismatch was accepted")
	}
	if output.Len() != 0 || findCachedAppUpdate(t.Context(), root, release) != "" {
		t.Fatal("invalid download became installable")
	}
}

func TestDownloadedUpdateFlagReflectsValidatedLocalPackage(t *testing.T) {
	cacheRoot := t.TempDir()
	t.Setenv("LOCALAPPDATA", cacheRoot)
	t.Setenv("XDG_CACHE_HOME", cacheRoot)
	app := &App{}
	content := []byte("current platform cached update")
	digest := sha256.Sum256(content)
	info := &AppUpdateInfo{HasUpdate: true, LatestVersion: "2.9.1", RecommendedPackageKind: "installer",
		Asset: &AppUpdateAsset{Name: "TraceBrowser-Setup-2.9.1.exe", Size: int64(len(content)), Checksum: hex.EncodeToString(digest[:])}}
	release := appUpdateReleaseForInfo(info)
	source := filepath.Join(t.TempDir(), "existing.exe")
	if err := os.WriteFile(source, content, 0600); err != nil {
		t.Fatal(err)
	}
	if err := cacheAppUpdateFile(t.Context(), app.appUpdateCacheDir(), release, source); err != nil {
		t.Fatal(err)
	}
	if !app.markDownloadedAppUpdate(t.Context(), info).Downloaded {
		t.Fatal("verified package was not offered for direct installation")
	}
	if err := os.WriteFile(appUpdateCachePath(app.appUpdateCacheDir(), release), []byte("partial"), 0600); err != nil {
		t.Fatal(err)
	}
	if app.markDownloadedAppUpdate(t.Context(), info).Downloaded {
		t.Fatal("invalid package was advertised as downloaded")
	}
}

func TestUpdateCacheVerificationHonorsCancellation(t *testing.T) {
	root := t.TempDir()
	content := []byte("downloaded package")
	release := cacheTestRelease(content, "")
	source := filepath.Join(t.TempDir(), "update.exe")
	if err := os.WriteFile(source, content, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := cacheAppUpdateFile(ctx, root, release, source); err == nil {
		t.Fatal("cancelled validation saved a cache entry")
	}
	if findCachedAppUpdate(t.Context(), root, release) != "" {
		t.Fatal("cancelled download created a cache entry")
	}
}

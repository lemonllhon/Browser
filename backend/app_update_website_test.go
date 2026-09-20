package backend

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

func TestOfficialWebsiteUpdateProviderReadsReleaseAndChecksum(t *testing.T) {
	content := []byte("Trace Browser update payload")
	digest := sha256.Sum256(content)
	assetName := "TraceBrowser-Setup-2.1.57.exe"

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/latest":
			_ = json.NewEncoder(writer).Encode(map[string]any{
				"ok":          true,
				"repository":  "lemon-casino/trace-browser-release",
				"version":     "2.1.57",
				"tagName":     "v2.1.57",
				"name":        "Trace Browser 2.1.57",
				"publishedAt": "2026-08-05T00:00:00Z",
				"releaseUrl":  "https://browser.lemon.vin/#downloads",
				"assets": []map[string]any{
					{"name": "SHA256SUMS", "downloadUrl": server.URL + "/checksums"},
					{"name": assetName, "size": len(content), "downloadUrl": server.URL + "/asset/" + assetName},
				},
			})
		case "/checksums":
			writer.WriteHeader(http.StatusOK)
			_, _ = writer.Write([]byte(hex.EncodeToString(digest[:]) + "  " + assetName + "\n"))
		case "/asset/" + assetName:
			writer.WriteHeader(http.StatusOK)
			_, _ = writer.Write(content)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	provider := newOfficialWebsiteUpdateProvider(server.URL+"/api/latest", "SHA256SUMS", appUpdatePackageInstaller)
	release, err := provider.Check(t.Context(), updater.CheckRequest{
		CurrentVersion: "2.1.56",
		Platform:       "windows",
		Arch:           "amd64",
	})
	if err != nil {
		t.Fatalf("check official website update: %v", err)
	}
	if release == nil {
		t.Fatal("expected an available update")
	}
	if release.Artifact.Filename != assetName {
		t.Fatalf("expected %q, got %q", assetName, release.Artifact.Filename)
	}
	if release.Verification == nil || hex.EncodeToString(release.Verification.Digest) != hex.EncodeToString(digest[:]) {
		t.Fatalf("expected SHA-256 verification digest, got %#v", release.Verification)
	}
	if got := officialReleaseDownloadURL(release); got != server.URL+"/asset/"+assetName {
		t.Fatalf("unexpected official download URL: %q", got)
	}
}

func TestOfficialWebsiteUpdateProviderChecksEachTargetIndependently(t *testing.T) {
	for _, tc := range []struct{ platform, arch, distribution, kind, asset, checksum string }{
		{"windows", "amd64", "installer", "installer", "TraceBrowser-Setup-2.1.60-win-x64.exe", "TraceBrowser-2.1.60-windows-amd64.sha256.txt"},
		{"windows", "arm64", "installer", "installer", "TraceBrowser-Setup-2.1.60-win-arm64.exe", "TraceBrowser-2.1.60-windows-arm64.sha256.txt"},
		{"windows", "amd64", "portable", "selfupdate", "TraceBrowser-SelfUpdate-2.1.60-windows-amd64.zip", "TraceBrowser-2.1.60-windows-amd64.sha256.txt"},
		{"windows", "arm64", "portable", "selfupdate", "TraceBrowser-SelfUpdate-2.1.60-windows-arm64.zip", "TraceBrowser-2.1.60-windows-arm64.sha256.txt"},
		{"darwin", "amd64", "installer", "installer", "TraceBrowser-2.1.60-macos-amd64.dmg", "TraceBrowser-2.1.60-macos-amd64.sha256.txt"},
		{"darwin", "arm64", "installer", "installer", "TraceBrowser-2.1.60-macos-arm64.dmg", "TraceBrowser-2.1.60-macos-arm64.sha256.txt"},
		{"linux", "amd64", "installer", "portable", "TraceBrowser-2.1.60-linux-amd64.tar.gz", "TraceBrowser-2.1.60-linux-amd64.sha256.txt"},
		{"linux", "arm64", "installer", "portable", "TraceBrowser-2.1.60-linux-arm64.tar.gz", "TraceBrowser-2.1.60-linux-arm64.sha256.txt"},
	} {
		t.Run(tc.platform+"/"+tc.arch+"/"+tc.distribution, func(t *testing.T) {
			const content = "a single completed architecture update"
			digest := sha256.Sum256([]byte(content))
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/latest":
					q := r.URL.Query()
					if q.Get("platform") != tc.platform || q.Get("arch") != tc.arch || q.Get("package") != tc.kind || q.Get("channel") != "stable" {
						t.Errorf("update request did not identify its target or preserve endpoint parameters: %s", r.URL)
					}
					_ = json.NewEncoder(w).Encode(map[string]any{
						"ok": true, "ready": true, "version": "2.1.60", "tagName": "v2.1.60",
						"assets": []map[string]any{
							{"name": tc.asset, "size": len(content), "downloadUrl": "/package"},
							{"name": tc.checksum, "size": 100, "downloadUrl": "/checksum"},
						},
					})
				case "/checksum":
					_, _ = w.Write([]byte(hex.EncodeToString(digest[:]) + "  " + tc.asset + "\n"))
				case "/package":
					_, _ = w.Write([]byte(content))
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			provider := newOfficialWebsiteUpdateProvider(server.URL+"/latest?channel=stable", "SHA256SUMS", tc.distribution)
			release, err := provider.Check(t.Context(), updater.CheckRequest{Platform: tc.platform, Arch: tc.arch, CurrentVersion: "2.1.59"})
			if err != nil || release == nil {
				t.Fatalf("single-target release was blocked: release=%+v err=%v", release, err)
			}
			if release.Artifact.Filename != tc.asset || release.Verification == nil || hex.EncodeToString(release.Verification.Digest) != hex.EncodeToString(digest[:]) {
				t.Fatalf("target package/checksum mismatch: %+v", release)
			}
			var downloaded strings.Builder
			if err := provider.Download(t.Context(), release, &downloaded, nil); err != nil {
				t.Fatal(err)
			}
			if downloaded.String() != content {
				t.Fatalf("unexpected update download: %q", downloaded.String())
			}
		})
	}
}

func TestOfficialWebsiteUpdateProviderUnavailableTargetIsNotAnError(t *testing.T) {
	for _, payload := range []map[string]any{
		{"ok": true, "ready": false, "assets": []any{}},
		{"ok": true, "version": "2.1.60", "assets": []map[string]any{{"name": "TraceBrowser-Setup-2.1.60-win-arm64.exe", "size": 100, "downloadUrl": "/other-arch"}}},
		{"ok": true, "version": "2.1.60", "assets": []map[string]any{{"name": "TraceBrowser-Setup-2.1.60-win-x64.exe", "size": 0, "downloadUrl": "/uploading"}}},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(payload) }))
		provider := newOfficialWebsiteUpdateProvider(server.URL, "SHA256SUMS", "installer")
		release, err := provider.Check(t.Context(), updater.CheckRequest{Platform: "windows", Arch: "amd64", CurrentVersion: "2.1.59"})
		server.Close()
		if err != nil || release != nil {
			t.Fatalf("unavailable target must return no update: %+v, %v", release, err)
		}
	}
}

func TestOfficialWebsiteUpdateProviderDefersIncompleteChecksumManifest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/checksums" {
			_, _ = w.Write([]byte(strings.Repeat("a", 64) + "  TraceBrowser-Setup-2.1.60-win-arm64.exe\n"))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "version": "2.1.60", "assets": []map[string]any{
				{"name": "TraceBrowser-Setup-2.1.60-win-x64.exe", "size": 100, "downloadUrl": "/package"},
				{"name": "SHA256SUMS", "size": 100, "downloadUrl": "/checksums"},
			},
		})
	}))
	defer server.Close()
	provider := newOfficialWebsiteUpdateProvider(server.URL, "SHA256SUMS", "installer")
	release, err := provider.Check(t.Context(), updater.CheckRequest{Platform: "windows", Arch: "amd64", CurrentVersion: "2.1.59"})
	if err != nil || release != nil {
		t.Fatalf("package without its checksum was advertised: %+v, %v", release, err)
	}
}

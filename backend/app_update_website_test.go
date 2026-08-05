package backend

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

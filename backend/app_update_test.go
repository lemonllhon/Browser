package backend

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/updater"
	updatergithub "github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

func TestMatchOfficialPlatformAssetPrefersSetupExeOnWindows(t *testing.T) {
	assets := []updatergithub.ReleaseAsset{
		{Name: "TraceBrowser-Portable-0.2.7-win-x64.zip"},
		{Name: "TraceBrowser-SelfUpdate-0.2.7-windows-amd64.zip"},
		{Name: "TraceBrowser-Setup-0.2.7.exe"},
	}

	got := matchOfficialPlatformAsset(updater.CheckRequest{Platform: "windows", Arch: "amd64"}, assets)
	if got != 2 {
		t.Fatalf("expected setup exe at index 2, got %d", got)
	}
}

func TestMatchOfficialPlatformAssetRejectsPortableAndSelfUpdateOnWindows(t *testing.T) {
	assets := []updatergithub.ReleaseAsset{
		{Name: "TraceBrowser-Portable-0.2.7-win-x64.zip"},
		{Name: "TraceBrowser-SelfUpdate-0.2.7-windows-amd64.zip"},
		{Name: "SHA256SUMS"},
	}

	got := matchOfficialPlatformAsset(updater.CheckRequest{Platform: "windows", Arch: "amd64"}, assets)
	if got != -1 {
		t.Fatalf("expected no installable asset, got %d", got)
	}
}

func TestMatchOfficialPlatformAssetPrefersArchSpecificSetupExe(t *testing.T) {
	assets := []updatergithub.ReleaseAsset{
		{Name: "TraceBrowser-Setup-0.2.7.exe"},
		{Name: "TraceBrowser-Setup-0.2.7-win-x64.exe"},
	}

	got := matchOfficialPlatformAsset(updater.CheckRequest{Platform: "windows", Arch: "amd64"}, assets)
	if got != 1 {
		t.Fatalf("expected arch-specific setup exe at index 1, got %d", got)
	}
}

func TestMatchOfficialPlatformAssetPrefersDarwinDMG(t *testing.T) {
	assets := []updatergithub.ReleaseAsset{
		{Name: "TraceBrowser-Setup-0.2.7.exe"},
		{Name: "TraceBrowser-0.2.7-macos-amd64.dmg"},
		{Name: "TraceBrowser-0.2.7-macos-arm64.dmg"},
		{Name: "TraceBrowser-0.2.7-macos-arm64.zip"},
	}

	got := matchOfficialPlatformAsset(updater.CheckRequest{Platform: "darwin", Arch: "arm64"}, assets)
	if got != 2 {
		t.Fatalf("expected darwin arm64 dmg at index 2, got %d", got)
	}
}

func TestMatchOfficialPlatformAssetRejectsDarwinZip(t *testing.T) {
	assets := []updatergithub.ReleaseAsset{
		{Name: "TraceBrowser-0.2.7-macos-arm64.zip"},
		{Name: "TraceBrowser-Setup-0.2.7.exe"},
	}

	got := matchOfficialPlatformAsset(updater.CheckRequest{Platform: "darwin", Arch: "arm64"}, assets)
	if got != -1 {
		t.Fatalf("expected no darwin dmg asset, got %d", got)
	}
}

func TestMatchOfficialPlatformAssetPrefersLinuxPackage(t *testing.T) {
	assets := []updatergithub.ReleaseAsset{
		{Name: "TraceBrowser-0.2.7-macos-arm64.dmg"},
		{Name: "TraceBrowser-Setup-0.2.7.exe"},
		{Name: "TraceBrowser-0.2.7-linux-amd64.tar.gz"},
		{Name: "trace-browser_0.2.7_arm64.deb"},
	}

	got := matchOfficialPlatformAsset(updater.CheckRequest{Platform: "linux", Arch: "amd64"}, assets)
	if got != 2 {
		t.Fatalf("expected linux amd64 tar.gz at index 2, got %d", got)
	}
}

func TestLooksLikeOfficialInstallerAsset(t *testing.T) {
	valid := []string{
		"TraceBrowser-Setup-0.2.7.exe",
		"Trace Browser Installer 0.2.7.exe",
	}
	for _, name := range valid {
		if !looksLikeOfficialInstallerAsset(name) {
			t.Fatalf("expected %q to be accepted", name)
		}
	}

	invalid := []string{
		"TraceBrowser-Portable-0.2.7-win-x64.zip",
		"TraceBrowser-SelfUpdate-0.2.7-windows-amd64.zip",
		"TraceBrowser-SelfUpdate-0.2.7.exe",
		"OtherApp-Setup-0.2.7.exe",
	}
	for _, name := range invalid {
		if looksLikeOfficialInstallerAsset(name) {
			t.Fatalf("expected %q to be rejected", name)
		}
	}
}

func TestLooksLikeOfficialDarwinInstallerAsset(t *testing.T) {
	valid := []string{
		"TraceBrowser-0.2.7-macos-arm64.dmg",
		"Trace Browser 0.2.7 macOS.dmg",
	}
	for _, name := range valid {
		if !looksLikeOfficialDarwinInstallerAsset(name) {
			t.Fatalf("expected %q to be accepted", name)
		}
	}

	invalid := []string{
		"TraceBrowser-0.2.7-macos-arm64.zip",
		"TraceBrowser-Portable-0.2.7-macos-arm64.dmg",
		"OtherApp-0.2.7-macos-arm64.dmg",
	}
	for _, name := range invalid {
		if looksLikeOfficialDarwinInstallerAsset(name) {
			t.Fatalf("expected %q to be rejected", name)
		}
	}
}

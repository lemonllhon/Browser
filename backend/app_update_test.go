package backend

import (
	"archive/zip"
	"os"
	"path/filepath"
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

func TestMatchOfficialPlatformAssetSelectsSelfUpdateForPortableWindows(t *testing.T) {
	assets := []updatergithub.ReleaseAsset{
		{Name: "TraceBrowser-Portable-0.2.7-win-x64.zip"},
		{Name: "TraceBrowser-SelfUpdate-0.2.7-windows-amd64.zip"},
		{Name: "TraceBrowser-Setup-0.2.7.exe"},
	}

	got := matchOfficialPlatformAssetForDistribution(updater.CheckRequest{Platform: "windows", Arch: "amd64"}, assets, "portable")
	if got != 1 {
		t.Fatalf("expected self-update ZIP at index 1, got %d", got)
	}
}

func TestMatchOfficialPlatformAssetSelectsFullPortableZipForPortableWindows(t *testing.T) {
	assets := []updatergithub.ReleaseAsset{
		{Name: "SHA256SUMS"},
		{Name: "TraceBrowser-Portable-2.1.53-win-x64.zip"},
		{Name: "TraceBrowser-Setup-2.1.53.exe"},
	}

	got := matchOfficialPlatformAssetForDistribution(updater.CheckRequest{Platform: "windows", Arch: "amd64"}, assets, "portable")
	if got != 1 {
		t.Fatalf("expected full portable ZIP at index 1, got %d", got)
	}
}

func TestRecommendedAppUpdatePackageKindForPortableWindows(t *testing.T) {
	if got := recommendedAppUpdatePackageKind("portable"); got != appUpdatePackageSelfUpdate {
		t.Fatalf("expected portable distribution to use self-update, got %q", got)
	}
}

func TestExtractPortableUpdateExecutable(t *testing.T) {
	root := t.TempDir()
	archivePath := filepath.Join(root, "update.zip")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("create archive: %v", err)
	}
	writer := zip.NewWriter(file)
	entry, err := writer.Create("trace-browser.exe")
	if err != nil {
		file.Close()
		t.Fatalf("create archive entry: %v", err)
	}
	if _, err := entry.Write([]byte("new executable")); err != nil {
		file.Close()
		t.Fatalf("write archive entry: %v", err)
	}
	if err := writer.Close(); err != nil {
		file.Close()
		t.Fatalf("close archive: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close archive file: %v", err)
	}

	payloadDir := filepath.Join(root, "payload")
	if err := extractPortableUpdateExecutable(archivePath, payloadDir); err != nil {
		t.Fatalf("extract portable update executable: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(payloadDir, "trace-browser.exe"))
	if err != nil {
		t.Fatalf("read extracted executable: %v", err)
	}
	if string(data) != "new executable" {
		t.Fatalf("unexpected extracted executable: %q", string(data))
	}
}

func TestPreparePortableUpdateHelperCopiesExecutable(t *testing.T) {
	root := t.TempDir()
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("locate test executable: %v", err)
	}
	helperPath, err := preparePortableUpdateHelper(executable, filepath.Join(root, "update-plan.json"))
	if err != nil {
		t.Fatalf("prepare portable update helper: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(helperPath) })

	sourceInfo, err := os.Stat(executable)
	if err != nil {
		t.Fatalf("stat source executable: %v", err)
	}
	helperInfo, err := os.Stat(helperPath)
	if err != nil {
		t.Fatalf("stat helper executable: %v", err)
	}
	if helperInfo.Size() != sourceInfo.Size() {
		t.Fatalf("expected helper size %d, got %d", sourceInfo.Size(), helperInfo.Size())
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

func TestMatchOfficialPlatformAssetRejectsOtherArchitecture(t *testing.T) {
	for _, tc := range []struct{ platform, arch, distribution, name string }{
		{"windows", "amd64", "installer", "TraceBrowser-Setup-2.1.60-win-arm64.exe"},
		{"windows", "arm64", "installer", "TraceBrowser-Setup-2.1.60-win-x64.exe"},
		{"windows", "arm64", "installer", "TraceBrowser-Setup-2.1.60.exe"},
		{"windows", "amd64", "portable", "TraceBrowser-SelfUpdate-2.1.60-windows-arm64.zip"},
		{"windows", "arm64", "portable", "TraceBrowser-Portable-2.1.60-win-x64.zip"},
		{"windows", "arm64", "portable", "TraceBrowser-Portable-2.1.60-macos-arm64.zip"},
		{"darwin", "amd64", "installer", "TraceBrowser-2.1.60-macos-arm64.dmg"},
		{"darwin", "arm64", "installer", "TraceBrowser-2.1.60-macos-amd64.dmg"},
		{"linux", "amd64", "installer", "TraceBrowser-2.1.60-linux-arm64.tar.gz"},
		{"linux", "arm64", "installer", "TraceBrowser-2.1.60-linux-amd64.tar.gz"},
	} {
		t.Run(tc.platform+"/"+tc.arch+"/"+tc.name, func(t *testing.T) {
			got := matchOfficialPlatformAssetForDistribution(updater.CheckRequest{Platform: tc.platform, Arch: tc.arch}, []updatergithub.ReleaseAsset{{Name: tc.name}}, tc.distribution)
			if got != -1 {
				t.Fatalf("selected incompatible update package: %s", tc.name)
			}
		})
	}
}

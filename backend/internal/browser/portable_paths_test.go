package browser

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"trace-browser/backend/internal/config"
)

func TestPortableBrowserUsesRelativeManagedPaths(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("portable storage is a Windows mode")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "portable.flag"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	manager := NewManager(config.DefaultConfig(), root)
	customProfile := filepath.Join(root, "data", "custom-profile")
	storedDir, err := manager.portableUserDataDirInput(customProfile)
	if err != nil || storedDir != "custom-profile" {
		t.Fatalf("stored profile data path = %q, %v", storedDir, err)
	}
	actualDir, err := manager.ResolveManagedUserDataDir(&Profile{UserDataDir: storedDir})
	if err != nil || actualDir != customProfile {
		t.Fatalf("resolved profile data path = %q, %v", actualDir, err)
	}
	outside := t.TempDir()
	if _, err := manager.ResolveManagedUserDataDir(&Profile{UserDataDir: outside}); err == nil {
		t.Fatal("a portable profile can still use an external data directory")
	}
	if err := manager.SaveCore(CoreInput{CoreName: "Local", CorePath: filepath.Join(root, "chrome", "core")}); err != nil {
		t.Fatal(err)
	}
	cores := manager.ListCores()
	if len(cores) != 1 || cores[0].CorePath != "chrome/core" {
		t.Fatalf("stored core path is not relative: %+v", cores)
	}
	if err := manager.SaveCore(CoreInput{CoreName: "Outside", CorePath: outside}); err == nil {
		t.Fatal("a portable core can still use an external directory")
	}
}

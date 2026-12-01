package backend

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"trace-browser/backend/internal/config"
)

func TestPortableBackupRejectsExternalPaths(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("portable storage is a Windows mode")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "portable.flag"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultConfig()
	app := &App{appRoot: root, config: cfg}
	if _, err := app.BackupGetScopeDefinition(); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	cfg.Browser.Cores = []config.BrowserCore{{CoreId: "outside", CorePath: outside}}
	if _, err := app.BackupGetScopeDefinition(); err == nil {
		t.Fatal("portable export accepted an external kernel path")
	}
	if _, err := app.backupCollectExternalCorePaths(cfg); err == nil {
		t.Fatal("portable restore accepted an external kernel path")
	}
	cfg.Browser.UserDataRoot = outside
	if err := app.validatePortableBackupLayout(cfg); err == nil {
		t.Fatal("portable restore accepted an external profile data root")
	}
}

func TestPortableBackupRejectsLinkedRestoreTarget(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("portable storage is a Windows mode")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "portable.flag"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	destination := filepath.Join(root, "data")
	if err := os.MkdirAll(destination, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, filepath.Join(destination, "profiles")); err != nil {
		t.Skipf("cannot create directory symlink: %v", err)
	}
	payload := t.TempDir()
	profileSource := filepath.Join(payload, "app", "data", "profiles")
	if err := os.MkdirAll(profileSource, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profileSource, "imported"), []byte("test"), 0644); err != nil {
		t.Fatal(err)
	}
	app := &App{appRoot: root, config: config.DefaultConfig()}
	var issues []error
	app.backupImportFileTrees(payload, nil, false, &backupMergeStats{}, func(_, _ string, err error) {
		issues = append(issues, err)
	})
	if len(issues) != 1 {
		t.Fatalf("expected rejected restore destination, issues = %v", issues)
	}
	if entries, err := os.ReadDir(out); err != nil || len(entries) != 0 {
		t.Fatalf("restore wrote outside the portable directory, entries = %v, %v", entries, err)
	}
}

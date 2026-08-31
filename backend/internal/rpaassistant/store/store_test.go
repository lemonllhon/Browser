package store

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPrivateStoreOpenClose(t *testing.T) {
	root := t.TempDir()
	privateStore, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(root, filepath.FromSlash(PrivateDatabaseRelativePath))
	if privateStore.Path() != wantPath {
		t.Fatalf("path = %q, want %q", privateStore.Path(), wantPath)
	}

	if runtime.GOOS != "windows" {
		dirInfo, err := os.Stat(filepath.Dir(wantPath))
		if err != nil {
			t.Fatal(err)
		}
		if got := dirInfo.Mode().Perm(); got != 0o700 {
			t.Fatalf("private directory mode = %o", got)
		}
		fileInfo, err := os.Stat(wantPath)
		if err != nil {
			t.Fatal(err)
		}
		if got := fileInfo.Mode().Perm(); got != 0o600 {
			t.Fatalf("private database mode = %o", got)
		}
	}

	var busyTimeout int64
	if err := privateStore.db.QueryRowContext(context.Background(), "PRAGMA busy_timeout").Scan(&busyTimeout); err != nil {
		t.Fatal(err)
	}
	if busyTimeout != BusyTimeout.Milliseconds() {
		t.Fatalf("busy timeout = %d", busyTimeout)
	}
	var globalTableCount int
	if err := privateStore.db.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'browser_profiles'",
	).Scan(&globalTableCount); err != nil {
		t.Fatal(err)
	}
	if globalTableCount != 0 {
		t.Fatal("global application schema entered private database")
	}
	if err := privateStore.Close(); err != nil {
		t.Fatal(err)
	}
	if err := privateStore.Close(); err != nil {
		t.Fatal(err)
	}
}

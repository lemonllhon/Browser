package apppath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPortableMarkerKeepsEachWindowsStateRootLocal(t *testing.T) {
	shared := t.TempDir()
	t.Setenv("LOCALAPPDATA", shared)
	for range 2 {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, portableMarker), nil, 0644); err != nil {
			t.Fatal(err)
		}
		if err := ensureWritableLayoutForOS(root, "windows"); err != nil {
			t.Fatal(err)
		}
		layout := detectForOS(root, "windows")
		if !layout.portable || layout.detached || layout.stateRoot != root {
			t.Fatalf("unexpected portable layout: %+v", layout)
		}
		if got, err := resolveManagedPathForOS(root, "chrome/core", "windows"); err != nil || got != filepath.Join(root, "chrome", "core") {
			t.Fatalf("resolve chrome/core = %q, %v", got, err)
		}
		if _, err := resolveManagedPathForOS(root, filepath.Join(shared, "app.db"), "windows"); err == nil {
			t.Fatal("portable mode allowed a database outside the program directory")
		}
	}
	if entries, err := os.ReadDir(shared); err != nil || len(entries) != 0 {
		t.Fatalf("portable mode populated shared data directory: %v, %v", entries, err)
	}
}

func TestPortableMarkerRejectsReadOnlyRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, portableMarker), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0755) })
	if err := ensureWritableLayoutForOS(root, "windows"); err == nil {
		t.Fatal("portable mode accepted an unwritable program directory")
	}
	if layout := detectForOS(root, "windows"); !layout.portable || layout.detached {
		t.Fatalf("portable mode fell back to user storage: %+v", layout)
	}
}

func TestPortableLayoutRejectsPathsOutsideViaLink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "data")); err != nil {
		t.Skipf("cannot create directory symlink: %v", err)
	}
	if _, err := resolvePortablePath(root, filepath.Join("data", "not-yet-created", "app.db")); err == nil {
		t.Fatal("portable mode accepted new files under an external directory link")
	}
	if _, err := resolvePortablePath(root, filepath.Join("..", "app.db")); err == nil {
		t.Fatal("portable mode accepted traversal outside the root")
	}
}

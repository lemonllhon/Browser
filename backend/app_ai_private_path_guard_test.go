package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileUserDataRejectsCanonicalAIPrivateOverlap(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	privateRoot := app.resolveAppPath("data/local-private")
	if err := os.MkdirAll(filepath.Join(privateRoot, "nested"), 0755); err != nil {
		t.Fatal(err)
	}

	for _, userDataDir := range []string{
		privateRoot,
		filepath.Join(privateRoot, "nested"),
		filepath.Dir(privateRoot),
	} {
		_, err := app.safeProfileUserDataDir(&BrowserProfile{ProfileId: "private-overlap", UserDataDir: userDataDir})
		if err == nil || !strings.Contains(err.Error(), "AI 私有目录") {
			t.Fatalf("private overlap accepted for %s: %v", userDataDir, err)
		}
	}

	alias := filepath.Join(t.TempDir(), "private-alias")
	if err := os.Symlink(privateRoot, alias); err == nil {
		_, guardErr := app.safeProfileUserDataDir(&BrowserProfile{ProfileId: "private-alias", UserDataDir: alias})
		if guardErr == nil || !strings.Contains(guardErr.Error(), "AI 私有目录") {
			t.Fatalf("symlinked private overlap accepted: %v", guardErr)
		}
	}
}

func TestDeleteProfileRejectsAIPrivateBeforeMetadataOrDataDeletion(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "private-delete"
	privateRoot := app.resolveAppPath("data/local-private")
	canary := filepath.Join(privateRoot, "rpa-assistant.db")
	if err := os.MkdirAll(privateRoot, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(canary, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	profile := &BrowserProfile{ProfileId: profileID, ProfileName: "Private overlap", UserDataDir: "local-private"}
	app.browserMgr.Profiles[profileID] = profile
	app.browserMgr.ProfileDAO = &profileDAOListStub{profiles: []*BrowserProfile{profile}}

	err := app.deleteProfileWithData(profileID)
	if err == nil || !strings.Contains(err.Error(), "AI 私有目录") {
		t.Fatalf("private profile deletion error = %v", err)
	}
	if _, exists := app.browserMgr.Profiles[profileID]; !exists {
		t.Fatal("profile metadata was deleted before private overlap rejection")
	}
	if data, readErr := os.ReadFile(canary); readErr != nil || string(data) != "private" {
		t.Fatalf("private canary changed: data=%q err=%v", data, readErr)
	}
}

func TestSnapshotCreateAndRestoreRejectAIPrivateBeforeFilesystemMutation(t *testing.T) {
	app := newRuntimeStateTestApp(t.TempDir())
	profileID := "private-snapshot"
	privateRoot := app.resolveAppPath("data/local-private")
	canary := filepath.Join(privateRoot, "rpa-assistant.db")
	if err := os.MkdirAll(privateRoot, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(canary, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	profile := &BrowserProfile{ProfileId: profileID, ProfileName: "Private snapshot", UserDataDir: "local-private"}
	app.browserMgr.Profiles[profileID] = profile
	app.browserMgr.ProfileDAO = &profileDAOListStub{profiles: []*BrowserProfile{profile}}

	if _, err := app.BrowserSnapshotCreate(profileID, "blocked"); err == nil || !strings.Contains(err.Error(), "AI 私有目录") {
		t.Fatalf("private snapshot create error = %v", err)
	}
	if err := app.BrowserSnapshotRestore(profileID, "missing"); err == nil || !strings.Contains(err.Error(), "AI 私有目录") {
		t.Fatalf("private snapshot restore error = %v", err)
	}
	if _, err := os.Stat(app.resolveAppPath(filepath.Join("data", "snapshots", profileID))); !os.IsNotExist(err) {
		t.Fatalf("snapshot storage was created before private overlap rejection: %v", err)
	}
	if data, err := os.ReadFile(canary); err != nil || string(data) != "private" {
		t.Fatalf("private canary changed: data=%q err=%v", data, err)
	}
}

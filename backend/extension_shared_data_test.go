package backend

import (
	"encoding/json"
	"fmt"

	"github.com/syndtr/goleveldb/leveldb"

	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/database"

	"trace-browser/backend/internal/browser"
)

func TestChromeExtensionIDForDirectoryUsesManifestKey(t *testing.T) {
	dir := t.TempDir()
	key := []byte("trace-browser-test-public-key")
	manifest := `{"manifest_version":3,"name":"Shared","version":"1.0","key":"` + base64ForTest(key) + `"}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}

	got, err := chromeExtensionIDForDirectory(dir)
	if err != nil {
		t.Fatalf("chromeExtensionIDForDirectory failed: %v", err)
	}
	want := chromeExtensionIDFromBytes(key)
	if got != want {
		t.Fatalf("extension id mismatch: got=%s want=%s", got, want)
	}
	if len(got) != 32 || strings.Trim(got, "abcdefghijklmnop") != "" {
		t.Fatalf("extension id should be 32 chars in a-p alphabet: %s", got)
	}
}

func TestPrepareSharedExtensionDataBindingLinksProfileStorage(t *testing.T) {
	app := NewApp(t.TempDir())
	userDataDir := filepath.Join(app.appRootAbs(), "data", "profile-1")
	extensionDir := filepath.Join(app.extensionLibraryRoot(), "extension-1")
	if err := os.MkdirAll(filepath.Join(userDataDir, "Default", "Local Extension Settings"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(extensionDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extensionDir, "manifest.json"), []byte(`{"manifest_version":3,"name":"Shared","version":"1.0"}`), 0644); err != nil {
		t.Fatal(err)
	}

	chromeID, err := chromeExtensionIDForDirectory(extensionDir)
	if err != nil {
		t.Fatal(err)
	}
	existingDataDir := filepath.Join(userDataDir, "Default", "Local Extension Settings", chromeID)
	if err := os.MkdirAll(existingDataDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(existingDataDir, "state.json"), []byte(`{"ok":true}`), 0644); err != nil {
		t.Fatal(err)
	}

	err = app.prepareSharedExtensionDataBinding(userDataDir, browser.ExtensionBinding{
		ProfileId:   "profile-1",
		ExtensionId: "extension-1",
		Mode:        "shared",
		Enabled:     true,
	}, &browser.Extension{
		ExtensionId: "extension-1",
		Name:        "Shared",
		InstallDir:  filepath.Join("data", "extensions", "library", "extension-1"),
	})
	if err != nil {
		t.Fatalf("prepareSharedExtensionDataBinding failed: %v", err)
	}

	sharedData := filepath.Join(app.extensionSharedDataRoot(), "extension-1", chromeID, "local-extension-settings", "state.json")
	if _, err := os.Stat(sharedData); err != nil {
		t.Fatalf("expected existing profile extension data to be migrated to shared dir: %v", err)
	}
	if !linkedToTarget(existingDataDir, filepath.Dir(sharedData)) {
		t.Fatalf("expected profile extension data dir to link to shared dir")
	}
}

func TestPrepareSharedExtensionDataBindingLinksLegacyLocalStorageFile(t *testing.T) {
	app := NewApp(t.TempDir())
	userDataDir := filepath.Join(app.appRootAbs(), "data", "profile-1")
	extensionDir := filepath.Join(app.extensionLibraryRoot(), "extension-1")
	if err := os.MkdirAll(extensionDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extensionDir, "manifest.json"), []byte(`{"manifest_version":2,"name":"Shared","version":"1.0"}`), 0644); err != nil {
		t.Fatal(err)
	}

	chromeID, err := chromeExtensionIDForDirectory(extensionDir)
	if err != nil {
		t.Fatal(err)
	}
	localStorageFile := filepath.Join(userDataDir, "Default", "Local Storage", "chrome-extension_"+chromeID+"_0.localstorage")
	if err := os.MkdirAll(filepath.Dir(localStorageFile), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localStorageFile, []byte("legacy-state"), 0644); err != nil {
		t.Fatal(err)
	}

	err = app.prepareSharedExtensionDataBinding(userDataDir, browser.ExtensionBinding{
		ProfileId:   "profile-1",
		ExtensionId: "extension-1",
		Mode:        "shared",
		Enabled:     true,
	}, &browser.Extension{
		ExtensionId: "extension-1",
		Name:        "Shared",
		InstallDir:  filepath.Join("data", "extensions", "library", "extension-1"),
	})
	if err != nil {
		t.Fatalf("prepareSharedExtensionDataBinding failed: %v", err)
	}

	sharedFile := filepath.Join(app.extensionSharedDataRoot(), "extension-1", chromeID, "local-storage", "chrome-extension_"+chromeID+"_0.localstorage")
	data, err := os.ReadFile(sharedFile)
	if err != nil {
		t.Fatalf("expected legacy local storage to be migrated to shared file: %v", err)
	}
	if string(data) != "legacy-state" {
		t.Fatalf("unexpected shared local storage content: %q", string(data))
	}
	if !linkedToTarget(localStorageFile, sharedFile) {
		t.Fatalf("expected profile legacy local storage file to link to shared file")
	}
}

func TestPrepareSharedExtensionDataBindingUsesSecurePreferencesChromeID(t *testing.T) {
	app := NewApp(t.TempDir())
	userDataDir := filepath.Join(app.appRootAbs(), "data", "profile-1")
	extensionDir := filepath.Join(app.extensionLibraryRoot(), "extension-1")
	if err := os.MkdirAll(extensionDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extensionDir, "manifest.json"), []byte(`{"manifest_version":3,"name":"Shared","version":"1.0"}`), 0644); err != nil {
		t.Fatal(err)
	}

	actualChromeID := strings.Repeat("c", 32)
	writeProfileExtensionPreferenceFile(t, filepath.Join(userDataDir, "Default", "Secure Preferences"), actualChromeID, extensionDir)
	actualDataDir := filepath.Join(userDataDir, "Default", "Local Extension Settings", actualChromeID)
	if err := os.MkdirAll(actualDataDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(actualDataDir, "state.json"), []byte(`{"actual":true}`), 0644); err != nil {
		t.Fatal(err)
	}

	err := app.prepareSharedExtensionDataBinding(userDataDir, browser.ExtensionBinding{
		ProfileId:   "profile-1",
		ExtensionId: "extension-1",
		Mode:        "shared",
		Enabled:     true,
	}, &browser.Extension{
		ExtensionId: "extension-1",
		Name:        "Shared",
		InstallDir:  filepath.Join("data", "extensions", "library", "extension-1"),
	})
	if err != nil {
		t.Fatalf("prepareSharedExtensionDataBinding failed: %v", err)
	}

	sharedData := filepath.Join(app.extensionSharedDataRoot(), "extension-1", actualChromeID, "local-extension-settings", "state.json")
	if _, err := os.Stat(sharedData); err != nil {
		t.Fatalf("expected actual chrome ID data to be migrated to shared dir: %v", err)
	}
	if !linkedToTarget(actualDataDir, filepath.Dir(sharedData)) {
		t.Fatalf("expected actual chrome ID profile data to link to shared dir")
	}
}

func TestMaterializeSharedExtensionDataBindingRestoresProfileStorage(t *testing.T) {
	app := NewApp(t.TempDir())
	userDataDir := filepath.Join(app.appRootAbs(), "data", "profile-1")
	extensionDir := filepath.Join(app.extensionLibraryRoot(), "extension-1")
	if err := os.MkdirAll(extensionDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extensionDir, "manifest.json"), []byte(`{"manifest_version":3,"name":"Shared","version":"1.0"}`), 0644); err != nil {
		t.Fatal(err)
	}

	chromeID, err := chromeExtensionIDForDirectory(extensionDir)
	if err != nil {
		t.Fatal(err)
	}
	existingDataDir := filepath.Join(userDataDir, "Default", "Local Extension Settings", chromeID)
	if err := os.MkdirAll(existingDataDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(existingDataDir, "state.json"), []byte(`{"ok":true}`), 0644); err != nil {
		t.Fatal(err)
	}

	binding := browser.ExtensionBinding{
		ProfileId:   "profile-1",
		ExtensionId: "extension-1",
		Mode:        "shared",
		Enabled:     true,
	}
	extension := &browser.Extension{
		ExtensionId: "extension-1",
		Name:        "Shared",
		InstallDir:  filepath.Join("data", "extensions", "library", "extension-1"),
	}
	if err := app.prepareSharedExtensionDataBinding(userDataDir, binding, extension); err != nil {
		t.Fatalf("prepareSharedExtensionDataBinding failed: %v", err)
	}
	sharedDir := filepath.Join(app.extensionSharedDataRoot(), "extension-1", chromeID, "local-extension-settings")
	if !linkedToTarget(existingDataDir, sharedDir) {
		t.Fatalf("expected shared storage link before materialize")
	}

	binding.Mode = "exclusive"
	if err := app.materializeSharedExtensionDataBinding(userDataDir, binding, extension); err != nil {
		t.Fatalf("materializeSharedExtensionDataBinding failed: %v", err)
	}
	if linkedToTarget(existingDataDir, sharedDir) {
		t.Fatalf("expected profile storage to be materialized back to a local directory")
	}
	if _, err := os.Stat(filepath.Join(existingDataDir, "state.json")); err != nil {
		t.Fatalf("expected materialized profile data to keep shared state: %v", err)
	}
}

func TestBrowserExtensionDeleteRemovesSharedDataDir(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root)
	cfg := config.DefaultConfig()
	app.config = cfg
	dbPath := filepath.Join(root, "data", "test.db")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		t.Fatal(err)
	}
	db, err := database.NewDB(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	app.browserMgr = browser.NewManager(cfg, root)
	app.browserMgr.ExtensionDAO = browser.NewSQLiteExtensionDAO(db.GetConn())
	dao, err := app.extensionDAO()
	if err != nil {
		t.Fatal(err)
	}

	extensionDir := filepath.Join(app.extensionLibraryRoot(), "extension-1")
	if err := os.MkdirAll(extensionDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extensionDir, "manifest.json"), []byte(`{"manifest_version":3,"name":"Shared","version":"1.0"}`), 0644); err != nil {
		t.Fatal(err)
	}
	sharedDir := app.extensionSharedDataDir("extension-1")
	if err := os.MkdirAll(filepath.Join(sharedDir, "state"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := dao.Upsert(browser.Extension{
		ExtensionId:     "extension-1",
		Name:            "Shared",
		Version:         "1.0",
		ManifestVersion: 3,
		SourceType:      "directory",
		InstallDir:      filepath.Join("data", "extensions", "library", "extension-1"),
	}); err != nil {
		t.Fatal(err)
	}

	if err := app.BrowserExtensionDelete("extension-1"); err != nil {
		t.Fatalf("BrowserExtensionDelete failed: %v", err)
	}
	if _, err := os.Stat(sharedDir); !os.IsNotExist(err) {
		t.Fatalf("expected shared data dir to be removed, stat err=%v", err)
	}
	if _, err := os.Stat(extensionDir); !os.IsNotExist(err) {
		t.Fatalf("expected extension library dir to be removed, stat err=%v", err)
	}
}

// The legacy cross-instance sync API remains retired. Existing callers must get
// a clear migration message without touching either running or stopped targets.
func TestBrowserExtensionSyncProfileDataIsRetiredWithoutMutation(t *testing.T) {
	for _, running := range []bool{false, true} {
		t.Run(fmt.Sprint("running=", running), func(t *testing.T) {
			app, dao := newExtensionSyncTestApp(t)
			extension := seedExtensionSyncData(t, app, dao)
			source := &browser.Profile{ProfileId: "source", UserDataDir: "source"}
			target := &browser.Profile{ProfileId: "target", UserDataDir: "target", Running: running}
			app.browserMgr.Profiles[source.ProfileId] = source
			app.browserMgr.Profiles[target.ProfileId] = target
			path := filepath.Join(app.browserMgr.ResolveUserDataDir(target), "Default", "state")
			writeTestFile(t, path, "target-private-data")
			_, err := app.BrowserExtensionSyncProfileData(BrowserExtensionSyncDataInput{
				ExtensionId: extension.ExtensionId, SourceProfileId: source.ProfileId, TargetProfileIds: []string{target.ProfileId},
			})
			if err == nil || !strings.Contains(err.Error(), "旧共享同步已停用") {
				t.Fatalf("expected retired API guidance: %v", err)
			}
			assertExtensionTestFile(t, path, "target-private-data")
			bindings, err := dao.ListBindingsByProfile(target.ProfileId)
			if err != nil || len(bindings) != 0 {
				t.Fatalf("retired API changed bindings: %#v, %v", bindings, err)
			}
		})
	}
}

func TestChromeExtensionIDForProfileBindingUsesPreferences(t *testing.T) {
	app, dao := newExtensionSyncTestApp(t)
	extension := seedExtensionSyncData(t, app, dao)
	profile := &browser.Profile{ProfileId: "source", UserDataDir: "source"}
	extensionDir := app.resolveAppPath(extension.InstallDir)
	actualID := strings.Repeat("b", 32)
	writeProfileExtensionPreference(t, app, profile, actualID, extensionDir)
	id, _, fromPreferences, err := app.chromeExtensionIDForProfileBinding(profile,
		browser.ExtensionBinding{ProfileId: profile.ProfileId, ExtensionId: extension.ExtensionId, Mode: "shared"}, &extension)
	if err != nil || !fromPreferences || id != actualID {
		t.Fatalf("existing Chromium registration was ignored: %s, %v, %v", id, fromPreferences, err)
	}
}

func newExtensionGroupTestApp(t *testing.T) (*App, browser.Extension, *browser.Profile, *browser.Profile, string) {
	t.Helper()
	app, dao := newExtensionSyncTestApp(t)
	extension := seedExtensionSyncData(t, app, dao)
	source := &browser.Profile{ProfileId: "source", ProfileName: "来源", GroupId: "group", UserDataDir: "source"}
	target := &browser.Profile{ProfileId: "target", ProfileName: "目标", GroupId: "group", UserDataDir: "target"}
	app.browserMgr.Profiles[source.ProfileId] = source
	app.browserMgr.Profiles[target.ProfileId] = target
	if err := dao.UpsertBinding(browser.ExtensionBinding{ProfileId: source.ProfileId, ExtensionId: extension.ExtensionId, Mode: "shared", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := app.BrowserExtensionSetGroups(extension.ExtensionId, []string{source.GroupId}); err != nil {
		t.Fatal(err)
	}
	id, err := chromeExtensionIDForDirectory(app.resolveAppPath(extension.InstallDir))
	if err != nil {
		t.Fatal(err)
	}
	return app, extension, source, target, id
}

func assertExtensionTestFile(t *testing.T, path, expected string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != expected {
		t.Fatalf("unexpected extension data at %s: %q, %v", path, data, err)
	}
}

func writeExtensionTestKV(t *testing.T, path string, values map[string]string) {
	t.Helper()
	db, err := leveldb.OpenFile(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for key, value := range values {
		if err := db.Put([]byte(key), []byte(value), nil); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExtensionGroupInitializationCopiesOnlyExtensionDataOnce(t *testing.T) {
	app, extension, source, target, id := newExtensionGroupTestApp(t)
	sourceDir := app.browserMgr.ResolveUserDataDir(source)
	targetDir := app.browserMgr.ResolveUserDataDir(target)
	files := map[string]string{
		"Local Extension Settings/" + id + "/state":                      "source-settings",
		"IndexedDB/chrome-extension_" + id + "_0.indexeddb.leveldb/data": "source-indexeddb",
		"IndexedDB/chrome-extension_" + id + "_0.indexeddb.blob/1/blob":  "source-blob",
		"Storage/ext/" + id + "/bucket":                                  "source-bucket",
		"Local Storage/chrome-extension_" + id + "_0.localstorage":       "legacy-storage",
	}
	for rel, value := range files {
		writeTestFile(t, filepath.Join(sourceDir, "Default", filepath.FromSlash(rel)), value)
	}
	sharedDir := filepath.Join(app.extensionSharedDataDir(extension.ExtensionId), id, "sync-extension-settings")
	writeTestFile(t, filepath.Join(sharedDir, "state"), "shared-settings")
	linkDirForTest(t, filepath.Join(sourceDir, "Default", "Sync Extension Settings", id), sharedDir)
	files["Sync Extension Settings/"+id+"/state"] = "shared-settings"
	writeTestFile(t, filepath.Join(targetDir, "Default", "Cookies"), "target-cookie")
	writeTestFile(t, filepath.Join(sourceDir, "Default", "Cookies"), "source-cookie")
	extensionKey := "_chrome-extension://" + id + "\x00\x01script"
	websiteKey := "_https://example.com\x00\x01login"
	writeExtensionTestKV(t, filepath.Join(sourceDir, "Default", "Local Storage", "leveldb"), map[string]string{extensionKey: "script", websiteKey: "source-login"})
	writeExtensionTestKV(t, filepath.Join(targetDir, "Default", "Local Storage", "leveldb"), map[string]string{websiteKey: "target-login"})
	if err := app.BrowserExtensionCaptureGroupSource(source.ProfileId, extension.ExtensionId, source.GroupId); err != nil {
		t.Fatal(err)
	}
	if err := app.BrowserExtensionScheduleProfiles([]string{target.ProfileId}, target.GroupId, true); err != nil {
		t.Fatal(err)
	}
	if err := app.BrowserExtensionApplyPending(target.ProfileId); err != nil {
		t.Fatal(err)
	}
	for rel, value := range files {
		assertExtensionTestFile(t, filepath.Join(targetDir, "Default", filepath.FromSlash(rel)), value)
	}
	assertExtensionTestFile(t, filepath.Join(targetDir, "Default", "Cookies"), "target-cookie")
	db, err := leveldb.OpenFile(filepath.Join(targetDir, "Default", "Local Storage", "leveldb"), nil)
	if err != nil {
		t.Fatal(err)
	}
	for key, expected := range map[string]string{extensionKey: "script", websiteKey: "target-login"} {
		value, err := db.Get([]byte(key), nil)
		if err != nil || string(value) != expected {
			db.Close()
			t.Fatalf("mixed-origin data was not isolated: %q, %v", value, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	targetState := filepath.Join(targetDir, "Default", "Local Extension Settings", id, "state")
	writeTestFile(t, targetState, "target-changed")
	if err := app.BrowserExtensionApplyPending(target.ProfileId); err != nil {
		t.Fatal(err)
	}
	assertExtensionTestFile(t, targetState, "target-changed")
	assertExtensionTestFile(t, filepath.Join(sourceDir, "Default", "Local Extension Settings", id, "state"), "source-settings")
	writeTestFile(t, filepath.Join(targetDir, "Default", "Sync Extension Settings", id, "state"), "target-private-sync")
	assertExtensionTestFile(t, filepath.Join(sharedDir, "state"), "shared-settings")
}

func TestExtensionGroupInitializationWaitsForRunningTarget(t *testing.T) {
	app, extension, source, target, id := newExtensionGroupTestApp(t)
	sourceState := filepath.Join(app.browserMgr.ResolveUserDataDir(source), "Default", "Local Extension Settings", id, "state")
	targetState := filepath.Join(app.browserMgr.ResolveUserDataDir(target), "Default", "Local Extension Settings", id, "state")
	writeTestFile(t, sourceState, "source-data")
	if err := app.BrowserExtensionCaptureGroupSource(source.ProfileId, extension.ExtensionId, source.GroupId); err != nil {
		t.Fatal(err)
	}
	target.Running = true
	if err := app.BrowserExtensionScheduleProfiles([]string{target.ProfileId}, target.GroupId, true); err != nil {
		t.Fatal(err)
	}
	plan, err := app.BrowserExtensionPendingPlan(target.ProfileId)
	if err != nil || plan.Status != "waiting-stop" {
		t.Fatalf("expected deferred initialization: %#v, %v", plan, err)
	}
	if err := app.BrowserExtensionApplyPending(target.ProfileId); err == nil || !strings.Contains(err.Error(), "正在运行") {
		t.Fatalf("running target was not protected: %v", err)
	}
	if _, err := os.Stat(targetState); !os.IsNotExist(err) {
		t.Fatalf("running target was modified: %v", err)
	}
	target.Running = false
	if err := app.BrowserExtensionApplyPending(target.ProfileId); err != nil {
		t.Fatal(err)
	}
	assertExtensionTestFile(t, targetState, "source-data")
}

func TestPublishStoppedExtensionSessionDoesNotOverwriteOtherProfiles(t *testing.T) {
	for _, running := range []bool{false, true} {
		t.Run(fmt.Sprint("target-running=", running), func(t *testing.T) {
			app, extension, source, target, id := newExtensionGroupTestApp(t)
			sourceState := filepath.Join(app.browserMgr.ResolveUserDataDir(source), "Default", "Local Extension Settings", id, "state")
			targetState := filepath.Join(app.browserMgr.ResolveUserDataDir(target), "Default", "Local Extension Settings", id, "state")
			writeTestFile(t, sourceState, "before-session")
			if err := app.BrowserExtensionCaptureGroupSource(source.ProfileId, extension.ExtensionId, source.GroupId); err != nil {
				t.Fatal(err)
			}
			if err := app.prepareExtensionSession(source); err != nil {
				t.Fatal(err)
			}
			// A nonzero, nonexistent process represents a browser that has exited.
			source.Pid = 2147483647
			app.recordExtensionSessionStarted(source)
			writeTestFile(t, sourceState, "after-session")
			writeTestFile(t, targetState, "target-private")
			target.Running = running
			app.recordExtensionSessionStopped(source)
			if err := app.publishStoppedExtensionSession(source); err != nil {
				t.Fatal(err)
			}
			group, _, err := readExtensionRecord[ExtensionGroupState](app, "group", source.GroupId)
			if err != nil {
				t.Fatal(err)
			}
			snapshot, err := app.loadExtensionSnapshot(group.Heads[extension.ExtensionId])
			if err != nil {
				t.Fatal(err)
			}
			root, err := app.extensionSnapshotDir(snapshot.ID)
			if err != nil {
				t.Fatal(err)
			}
			assertExtensionTestFile(t, filepath.Join(root, "profile", "Default", "Local Extension Settings", id, "state"), "after-session")
			assertExtensionTestFile(t, targetState, "target-private")
		})
	}
}

func TestExtensionDirForBindingSyncsLocalDirectorySourceToLibrary(t *testing.T) {
	app := NewApp(t.TempDir())
	sourceDir := filepath.Join(app.appRootAbs(), "source-extension")
	libraryDir := filepath.Join(app.extensionLibraryRoot(), "extension-1")
	if err := os.MkdirAll(sourceDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(libraryDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "manifest.json"), []byte(`{"manifest_version":3,"name":"Local","version":"2.0"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "content.js"), []byte(`console.log("new")`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(libraryDir, "manifest.json"), []byte(`{"manifest_version":3,"name":"Local","version":"1.0"}`), 0644); err != nil {
		t.Fatal(err)
	}

	got, err := app.extensionDirForBinding(browser.ExtensionBinding{
		ProfileId:   "profile-1",
		ExtensionId: "extension-1",
		Mode:        "shared",
		Enabled:     true,
	}, &browser.Extension{
		ExtensionId: "extension-1",
		Name:        "Local",
		SourceType:  "directory",
		SourceURL:   sourceDir,
		InstallDir:  filepath.Join("data", "extensions", "library", "extension-1"),
	})
	if err != nil {
		t.Fatalf("extensionDirForBinding returned error: %v", err)
	}
	if !strings.EqualFold(filepath.Clean(got), filepath.Clean(libraryDir)) {
		t.Fatalf("expected stable library dir, got=%s want=%s", got, libraryDir)
	}
	if _, err := os.Stat(filepath.Join(libraryDir, "content.js")); err != nil {
		t.Fatalf("expected local source update to be synced into library dir: %v", err)
	}
}

func TestPrepareExtensionExclusiveDirCopiesLocalDirectorySource(t *testing.T) {
	app := NewApp(t.TempDir())
	sourceDir := filepath.Join(app.appRootAbs(), "source-extension")
	libraryDir := filepath.Join(app.extensionLibraryRoot(), "extension-1")
	if err := os.MkdirAll(sourceDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(libraryDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "manifest.json"), []byte(`{"manifest_version":3,"name":"Local","version":"2.0"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "content.js"), []byte(`console.log("new")`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(libraryDir, "manifest.json"), []byte(`{"manifest_version":3,"name":"Local","version":"1.0"}`), 0644); err != nil {
		t.Fatal(err)
	}

	exclusiveDir, err := app.prepareExtensionExclusiveDir(&browser.Extension{
		ExtensionId: "extension-1",
		Name:        "Local",
		SourceType:  "directory",
		SourceURL:   sourceDir,
		InstallDir:  filepath.Join("data", "extensions", "library", "extension-1"),
	}, "profile-1")
	if err != nil {
		t.Fatalf("prepareExtensionExclusiveDir returned error: %v", err)
	}
	copied := app.resolveAppPath(filepath.Join(exclusiveDir, "content.js"))
	if _, err := os.Stat(copied); err != nil {
		t.Fatalf("expected exclusive dir to include source file: %v", err)
	}
}

func TestIsPathInsideAnyAcceptsResolvedChildUnderAliasedRoot(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "child")
	if err := os.Mkdir(child, 0755); err != nil {
		t.Fatal(err)
	}
	rootLink := filepath.Join(t.TempDir(), "root-link")
	if err := os.Symlink(root, rootLink); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	resolvedChild, err := filepath.EvalSymlinks(filepath.Join(rootLink, "child"))
	if err != nil {
		t.Fatal(err)
	}
	if !isPathInsideAny(resolvedChild, []string{rootLink}) {
		t.Fatalf("resolved child rejected: child=%s root=%s", resolvedChild, rootLink)
	}
}

func base64ForTest(data []byte) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	if len(data) == 0 {
		return ""
	}
	var builder strings.Builder
	for i := 0; i < len(data); i += 3 {
		remaining := len(data) - i
		b0 := data[i]
		b1 := byte(0)
		b2 := byte(0)
		if remaining > 1 {
			b1 = data[i+1]
		}
		if remaining > 2 {
			b2 = data[i+2]
		}
		builder.WriteByte(alphabet[b0>>2])
		builder.WriteByte(alphabet[((b0&0x03)<<4)|(b1>>4)])
		if remaining > 1 {
			builder.WriteByte(alphabet[((b1&0x0f)<<2)|(b2>>6)])
		} else {
			builder.WriteByte('=')
		}
		if remaining > 2 {
			builder.WriteByte(alphabet[b2&0x3f])
		} else {
			builder.WriteByte('=')
		}
	}
	return builder.String()
}

func newExtensionSyncTestApp(t *testing.T) (*App, browser.ExtensionDAO) {
	t.Helper()
	root := t.TempDir()
	app := NewApp(root)
	cfg := config.DefaultConfig()
	app.config = cfg
	dbPath := filepath.Join(root, "data", "test.db")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		t.Fatal(err)
	}
	db, err := database.NewDB(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	app.browserMgr = browser.NewManager(cfg, root)
	app.browserMgr.ExtensionDAO = browser.NewSQLiteExtensionDAO(db.GetConn())
	dao, err := app.extensionDAO()
	if err != nil {
		t.Fatal(err)
	}
	return app, dao
}

func seedExtensionSyncData(t *testing.T, app *App, dao browser.ExtensionDAO) browser.Extension {
	t.Helper()
	extensionDir := filepath.Join(app.extensionLibraryRoot(), "extension-1")
	if err := os.MkdirAll(extensionDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extensionDir, "manifest.json"), []byte(`{"manifest_version":3,"name":"Shared","version":"1.0"}`), 0644); err != nil {
		t.Fatal(err)
	}
	extension := browser.Extension{
		ExtensionId:     "extension-1",
		Name:            "Shared",
		Version:         "1.0",
		ManifestVersion: 3,
		SourceType:      "directory",
		InstallDir:      filepath.Join("data", "extensions", "library", "extension-1"),
	}
	if err := dao.Upsert(extension); err != nil {
		t.Fatal(err)
	}
	return extension
}

func writeProfileExtensionPreference(t *testing.T, app *App, profile *browser.Profile, chromeID string, extensionDir string) {
	t.Helper()
	userDataDir := app.browserMgr.ResolveUserDataDir(profile)
	preferencesPath := filepath.Join(userDataDir, "Default", "Secure Preferences")
	writeProfileExtensionPreferenceFile(t, preferencesPath, chromeID, extensionDir)
}

func writeProfileExtensionPreferenceFile(t *testing.T, preferencesPath string, chromeID string, extensionDir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(preferencesPath), 0755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]interface{}{
		"extensions": map[string]interface{}{
			"settings": map[string]interface{}{
				chromeID: map[string]interface{}{
					"path": extensionDir,
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(preferencesPath, data, 0644); err != nil {
		t.Fatal(err)
	}
}

func linkDirForTest(t *testing.T, linkPath string, targetPath string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(linkPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(targetPath, linkPath); err == nil {
		return
	} else if runtime.GOOS != "windows" {
		t.Fatalf("create symlink failed: %v", err)
	}
	if err := createWindowsJunction(linkPath, targetPath); err != nil {
		t.Fatalf("create junction failed: %v", err)
	}
}

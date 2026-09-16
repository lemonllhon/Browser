package backend

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/database"
)

func newProfileCopyTestApp(t *testing.T) (*App, browser.ExtensionDAO) {
	app, dao := newExtensionSyncTestApp(t)
	db, err := database.NewDB(app.resolveAppPath("data/profile-copy-test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	app.browserMgr.ProfileDAO = browser.NewSQLiteProfileDAO(db.GetConn())
	return app, dao
}

func TestBrowserProfileCopyExtensions(t *testing.T) {
	for _, mode := range []string{"shared", "exclusive"} {
		t.Run(mode, func(t *testing.T) {
			app, dao := newProfileCopyTestApp(t)
			extension := seedExtensionSyncData(t, app, dao)
			extension.SourceURL = app.resolveAppPath(extension.InstallDir)
			if err := dao.Upsert(extension); err != nil {
				t.Fatal(err)
			}
			source, err := app.browserMgr.Create(browser.ProfileInput{ProfileName: "源实例", Tags: []string{"tag"}, LaunchArgs: []string{"--start-maximized"}})
			if err != nil {
				t.Fatal(err)
			}
			if err := app.assignExtensionToProfile(dao, &extension, source.ProfileId, mode, false, false); err != nil {
				t.Fatal(err)
			}
			bindings, _ := dao.ListBindingsByProfile(source.ProfileId)
			chromeID, extensionDir, _, err := app.chromeExtensionIDForProfileBinding(source, bindings[0], &extension)
			if err != nil {
				t.Fatal(err)
			}
			sourceDir := app.browserMgr.ResolveUserDataDir(source)
			manualKey := []byte("manual-extension-test-key")
			manualID := chromeExtensionIDFromBytes(manualKey)
			files := map[string]string{
				"Default/Local Extension Settings/" + chromeID + "/state":                      "userscript",
				"Default/IndexedDB/chrome-extension_" + chromeID + "_0.indexeddb.leveldb/data": "script database",
				"Default/IndexedDB/chrome-extension_" + chromeID + "_0.indexeddb.blob/1/blob":  "script blob",
				"Default/Extensions/" + manualID + "/1/manifest.json":                          `{"manifest_version":3,"name":"manual","version":"1.0","key":"` + base64ForTest(manualKey) + `"}`,
				"Default/Local Extension Settings/" + manualID + "/state":                      "manual settings",
				"Default/Extension State/state":                                                "extension registrations",
				"Default/Cookies":                                                              "secret cookie",
				"Default/Network/Cookies":                                                      "secret network cookie",
				"Default/History":                                                              "history",
				"Default/Local Storage/leveldb/data":                                           "website login",
				"Default/Session Storage/data":                                                 "website session",
				"Default/Service Worker/data":                                                  "website worker",
				"Default/IndexedDB/https_example.com_0.indexeddb.leveldb/data":                 "website database",
				"Local State": "old fingerprint identity",
			}
			for rel, value := range files {
				writeTestFile(t, filepath.Join(sourceDir, filepath.FromSlash(rel)), value)
			}
			sharedDir := filepath.Join(app.extensionSharedDataDir(extension.ExtensionId), chromeID, "sync-extension-settings")
			writeTestFile(t, filepath.Join(sharedDir, "state"), "linked scripts")
			linkDirForTest(t, filepath.Join(sourceDir, "Default", "Sync Extension Settings", chromeID), sharedDir)
			files["Default/Sync Extension Settings/"+chromeID+"/state"] = "linked scripts"
			writeProfileExtensionPreference(t, app, source, chromeID, extensionDir)
			writeTestFile(t, filepath.Join(sourceDir, "Default", "Preferences"), `{"extensions":{"ui":{"developer_mode":true}},"trace":{"seed":"old"},"account_info":[{"email":"private"}]}`)
			plain, err := app.BrowserProfileCopy(source.ProfileId, "仅配置", false)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(app.browserMgr.ResolveUserDataDir(plain)); !os.IsNotExist(err) {
				t.Fatalf("plain copy created data: %v", err)
			}
			plainBindings, _ := dao.ListBindingsByProfile(plain.ProfileId)
			if len(plainBindings) != 0 {
				t.Fatal("plain copy inherited source bindings")
			}
			cloned, err := app.BrowserProfileCopy(source.ProfileId, "携带插件", true)
			if err != nil {
				t.Fatal(err)
			}
			if cloned.FingerprintRootSeed == "" || cloned.FingerprintRootSeed == source.FingerprintRootSeed || cloned.FingerprintRootSeed == plain.FingerprintRootSeed {
				t.Fatal("clone did not generate a unique fingerprint root seed")
			}
			if !reflect.DeepEqual(source.Tags, cloned.Tags) || !reflect.DeepEqual(source.LaunchArgs, cloned.LaunchArgs) || cloned.Running {
				t.Fatal("configuration or stopped state was not preserved")
			}
			clonedBindings, _ := dao.ListBindingsByProfile(cloned.ProfileId)
			if len(clonedBindings) != 2 {
				t.Fatalf("expected managed and manually installed extensions: %#v", clonedBindings)
			}
			var managedBinding browser.ExtensionBinding
			for _, binding := range clonedBindings {
				if binding.Mode != "independent" {
					t.Fatalf("copied extension must have independent data: %#v", binding)
				}
				if binding.ExtensionId == extension.ExtensionId {
					managedBinding = binding
					if binding.Enabled {
						t.Fatal("disabled source extension became enabled")
					}
				} else {
					manifest, err := readExtensionManifest(binding.ExclusiveDir)
					if err != nil || manifest.Name != "manual" {
						t.Fatalf("manual extension code was not collected: %#v, %v", manifest, err)
					}
				}
			}
			targetChromeID, targetExtensionDir, _, err := app.chromeExtensionIDForProfileBinding(cloned, managedBinding, &extension)
			if err != nil {
				t.Fatal(err)
			}
			actualID, err := chromeExtensionIDForDirectory(targetExtensionDir)
			if err != nil || actualID != chromeID || targetChromeID != chromeID {
				t.Fatalf("extension origin changed after code refresh: %s, %v", actualID, err)
			}
			targetDir := app.browserMgr.ResolveUserDataDir(cloned)
			if info, err := os.Lstat(filepath.Join(targetDir, "Default", "Sync Extension Settings", targetChromeID)); err != nil || info.Mode()&os.ModeSymlink != 0 {
				t.Fatalf("shared data must be materialized as a copy: %v", err)
			}
			for rel, value := range files {
				if strings.HasSuffix(rel, "/manifest.json") {
					continue // Collected code is installed in the independent binding directory.
				}
				targetRel := strings.ReplaceAll(rel, chromeID, targetChromeID)
				data, err := os.ReadFile(filepath.Join(targetDir, filepath.FromSlash(targetRel)))
				isExtension := strings.Contains(rel, chromeID) || strings.Contains(rel, manualID)
				if isExtension {
					if err != nil || string(data) != value {
						t.Fatalf("missing extension data %s: %q, %v", targetRel, data, err)
					}
				} else if !os.IsNotExist(err) {
					t.Fatalf("copied private browser data %s", rel)
				}
			}
			data, err := os.ReadFile(filepath.Join(targetDir, "Default", "Preferences"))
			var preferences map[string]interface{}
			if err != nil || json.Unmarshal(data, &preferences) != nil || len(preferences) != 1 || preferences["extensions"] == nil {
				t.Fatalf("preferences contain non-extension data: %s, %v", data, err)
			}
			writeTestFile(t, filepath.Join(targetDir, "Default", "Local Extension Settings", targetChromeID, "state"), "changed clone")
			original, _ := os.ReadFile(filepath.Join(sourceDir, "Default", "Local Extension Settings", chromeID, "state"))
			if string(original) != "userscript" {
				t.Fatal("copy modified the source")
			}
		})
	}
}

func TestChromeExtensionIDForPathMatchesChromium(t *testing.T) {
	path, expected := "/tmp/插件", "aomnccgohgobpcegnpmfalgghnnidaoh"
	if runtime.GOOS == "windows" {
		path, expected = `c:\Extensions\油猴`, "bmcjehkdghalfhabjnbbpldcjdlgkicc"
	}
	if actual := chromeExtensionIDFromBytes(chromeExtensionPathBytes(path)); actual != expected {
		t.Fatalf("Chromium path ID mismatch on %s: got %s, want %s", runtime.GOOS, actual, expected)
	}
}

func TestBrowserProfileCopyRejectsRunningSourceAndRollsBack(t *testing.T) {
	app, dao := newProfileCopyTestApp(t)
	extension := seedExtensionSyncData(t, app, dao)
	source, err := app.browserMgr.Create(browser.ProfileInput{ProfileName: "source"})
	if err != nil {
		t.Fatal(err)
	}
	source.Running = true
	if _, err := app.BrowserProfileCopy(source.ProfileId, "running", true); err == nil || !strings.Contains(err.Error(), "先停止") {
		t.Fatalf("running source not rejected: %v", err)
	}
	app.browserMgr.Profiles[source.ProfileId].Running = false
	if err := dao.SetAutoBind(extension.ExtensionId, true, "exclusive"); err != nil {
		t.Fatal(err)
	}
	sourceDir := app.browserMgr.ResolveUserDataDir(source)
	writeTestFile(t, filepath.Join(sourceDir, "Default", "Preferences"), "broken JSON")
	if _, err := app.BrowserProfileCopy(source.ProfileId, "broken", true); err == nil {
		t.Fatal("malformed data did not fail")
	}
	if len(app.browserMgr.Profiles) != 1 {
		t.Fatal("failed copy left a partial profile")
	}
	bindings, _ := dao.ListBindings(extension.ExtensionId)
	if len(bindings) != 0 {
		t.Fatalf("failed copy left bindings: %#v", bindings)
	}
	entries, err := os.ReadDir(app.extensionExclusiveRoot())
	if err != nil && !os.IsNotExist(err) || len(entries) != 0 {
		t.Fatalf("failed copy left extension code: %v, %v", entries, err)
	}
}

package backend

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/database"
)

func newDraggedProfileTestApp(t *testing.T, suffix string) (*App, *browser.Group) {
	t.Helper()
	root := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.Browser.DefaultProxy = "http://localhost:8040"
	cfg.Browser.Cores = []config.BrowserCore{{CoreId: "core-" + suffix, CoreName: "Core " + suffix, IsDefault: true}}
	cfg.Browser.Proxies = []config.BrowserProxy{{ProxyId: "proxy-" + suffix, ProxyName: "Proxy " + suffix, ProxyConfig: "http://localhost:9050"}}
	app := NewApp(root)
	app.config = cfg
	app.browserMgr = browser.NewManager(cfg, root)
	db, err := database.NewDB(filepath.Join(root, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	app.db = db
	app.browserMgr.ProfileDAO = browser.NewSQLiteProfileDAO(db.GetConn())
	app.browserMgr.GroupDAO = browser.NewSQLiteGroupDAO(db.GetConn())
	group, err := app.browserMgr.GroupDAO.Create(browser.GroupInput{GroupName: "Group " + suffix})
	if err != nil {
		t.Fatal(err)
	}
	return app, group
}

func TestDraggedProfileCopiesIndependentBrowserDataAndUsesTargetFilters(t *testing.T) {
	source, sourceGroup := newDraggedProfileTestApp(t, "A")
	target, targetGroup := newDraggedProfileTestApp(t, "B")
	profile, err := source.browserMgr.Create(BrowserProfileInput{
		ProfileName:              "source",
		GroupId:                  sourceGroup.GroupId,
		CoreId:                   "core-A",
		AutoProxySwitchEnabled:   true,
		AutoProxySwitchGroupName: "source-proxy-group",
		LaunchArgs:               []string{"--start-maximized", "--disk-cache-dir=C:\\other", "--load-extension", "C:\\extension", "https://example.com"},
		Tags:                     []string{"test"},
	})
	if err != nil {
		t.Fatal(err)
	}
	sourceData := source.browserMgr.ResolveUserDataDir(profile)
	fixtures := map[string]string{
		"Default/History":                          "history",
		"Default/Network/Cookies":                  "encrypted cookies",
		"Default/Local Storage/leveldb/000001.ldb": "local website data",
		"Default/Cache/resource":                   "temporary cache",
		"Default/Preferences":                      `{"profile":{"name":"preserved"},"extensions":{"settings":{"host":{"path":"C:\\old\\unpacked"},"local":{"path":"extension/1"}}}}`,
	}
	for name, value := range fixtures {
		writeTestFile(t, filepath.Join(sourceData, filepath.FromSlash(name)), value)
	}
	externalData := t.TempDir()
	writeTestFile(t, filepath.Join(externalData, "external.txt"), "external")
	linkDirForTest(t, filepath.Join(sourceData, "Default", "external"), externalData)
	existing, err := target.browserMgr.Create(BrowserProfileInput{ProfileName: "source"})
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := source.exportDraggedProfile(profile.ProfileId, &archive); err != nil {
		t.Fatal(err)
	}
	proxyID, coreID := "proxy-B", "core-B"
	result, err := target.importDraggedProfile(bytes.NewReader(archive.Bytes()), ProfileDragTarget{
		GroupID: &targetGroup.GroupId,
		ProxyID: &proxyID,
		CoreID:  &coreID,
	})
	if err != nil {
		t.Fatal(err)
	}
	copyProfile, err := target.browserMgr.ProfileDAO.GetById(result.ProfileID)
	if err != nil {
		t.Fatal(err)
	}
	if result.ProfileName == existing.ProfileName || copyProfile.ProfileId == profile.ProfileId || copyProfile.ProfileId == existing.ProfileId || copyProfile.Running {
		t.Fatalf("copied profile does not have a new stopped identity: %+v", copyProfile)
	}
	if copyProfile.GroupId != targetGroup.GroupId || copyProfile.ProxyId != proxyID || copyProfile.CoreId != coreID || copyProfile.AutoProxySwitchEnabled || copyProfile.ProxyRouteID != "" {
		t.Fatalf("target filters were not applied: %+v", copyProfile)
	}
	if !reflect.DeepEqual(copyProfile.LaunchArgs, []string{"--start-maximized", "https://example.com"}) || !reflect.DeepEqual(copyProfile.Tags, []string{"test"}) {
		t.Fatalf("unexpected profile configuration: %+v", copyProfile)
	}
	targetData := target.browserMgr.ResolveUserDataDir(copyProfile)
	for _, name := range []string{"Default/History", "Default/Network/Cookies", "Default/Local Storage/leveldb/000001.ldb"} {
		data, err := os.ReadFile(filepath.Join(targetData, filepath.FromSlash(name)))
		if err != nil || string(data) != fixtures[name] {
			t.Fatalf("data for %s missing or different: %q, %v", name, data, err)
		}
	}
	if _, err := os.Stat(filepath.Join(targetData, "Default", "Cache", "resource")); !os.IsNotExist(err) {
		t.Fatalf("temporary cache was copied: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(targetData, "Default", "external")); !os.IsNotExist(err) {
		t.Fatalf("outward browser data link was copied: %v", err)
	}
	prefs, err := os.ReadFile(filepath.Join(targetData, "Default", "Preferences"))
	if err != nil || strings.Contains(string(prefs), "unpacked") || !strings.Contains(string(prefs), "preserved") || !strings.Contains(string(prefs), "extension/1") {
		t.Fatalf("unexpected copied preferences: %s, %v", prefs, err)
	}
	writeTestFile(t, filepath.Join(targetData, "Default", "History"), "changed B")
	data, err := os.ReadFile(filepath.Join(sourceData, "Default", "History"))
	if err != nil || string(data) != "history" {
		t.Fatalf("editing B modified A: %s, %v", data, err)
	}

	noProxy, noGroup := "__none__", "__ungrouped__"
	direct, err := target.importDraggedProfile(bytes.NewReader(archive.Bytes()), ProfileDragTarget{GroupID: &noGroup, ProxyID: &noProxy})
	if err != nil {
		t.Fatal(err)
	}
	directProfile, err := target.browserMgr.ProfileDAO.GetById(direct.ProfileID)
	if err != nil {
		t.Fatal(err)
	}
	if directProfile.GroupId != "" || directProfile.ProxyConfig != "direct://" || directProfile.ProxyId != "" || directProfile.AutoProxySwitchEnabled {
		t.Fatalf("ungrouped/direct target inherited a source or default assignment: %+v", directProfile)
	}
}

func TestDraggedProfileInvalidPackageLeavesTargetUntouched(t *testing.T) {
	target, _ := newDraggedProfileTestApp(t, "B")
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	if err := profileBackupZipWriteJSON(writer, draggedProfileManifestName, draggedProfileManifest{
		Version: draggedProfileVersion,
		Profile: profileBackupProfile{ProfileName: "unsafe"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := profileBackupZipWriteString(writer, "browser-data/../../outside", "invalid"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := target.importDraggedProfile(&archive, ProfileDragTarget{}); err == nil {
		t.Fatal("import accepted an out-of-directory entry")
	}
	profiles, err := target.browserMgr.ProfileDAO.List()
	if err != nil || len(profiles) != 0 {
		t.Fatalf("failed import left a profile: %v, %v", profiles, err)
	}
	entries, err := os.ReadDir(target.resolveAppPath("data"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("failed import left staged files: %v, %v", entries, err)
	}
}

func TestDraggedProfileRejectsRunningSource(t *testing.T) {
	source, _ := newDraggedProfileTestApp(t, "A")
	profile, err := source.browserMgr.Create(BrowserProfileInput{ProfileName: "running"})
	if err != nil {
		t.Fatal(err)
	}
	profile.Running = true
	var archive bytes.Buffer
	if err := source.exportDraggedProfile(profile.ProfileId, &archive); err == nil || !strings.Contains(err.Error(), "停止") || archive.Len() != 0 {
		t.Fatalf("running session was exported: %v (%d bytes)", err, archive.Len())
	}
}

func TestDraggedProfileCopiesYAMLInstanceWithoutFingerprintSettings(t *testing.T) {
	source, _ := newDraggedProfileTestApp(t, "A")
	target, _ := newDraggedProfileTestApp(t, "B")
	const legacyYAML = `browser:
  user_data_root: data
  profiles:
    - profile_id: qa-drag-source
      profile_name: QA drag source
      user_data_dir: qa-drag-source
`
	writeTestFile(t, filepath.Join(source.appRoot, "portable.flag"), "")
	writeTestFile(t, filepath.Join(target.appRoot, "portable.flag"), "")
	writeTestFile(t, source.resolveAppPath("config.yaml"), legacyYAML)
	if err := source.refreshConfigCacheFromDiskIfPresent(); err != nil {
		t.Fatal(err)
	}
	conn := source.db.GetConn()
	source.browserMgr.CoreDAO = browser.NewSQLiteCoreDAO(conn)
	source.browserMgr.ProxyDAO = browser.NewSQLiteProxyDAO(conn)
	source.browserMgr.BookmarkDAO = browser.NewSQLiteBookmarkDAO(conn)
	source.proxyRouteDAO = browser.NewSQLiteProxyRouteDAO(conn)
	source.migrateToSQLite()
	if _, err := target.browserMgr.Create(BrowserProfileInput{ProfileName: "默认实例"}); err != nil {
		t.Fatal(err)
	}
	const profileID = "qa-drag-source"
	const history = "legacy source history"
	sourceFile := source.resolveAppPath(filepath.Join("data", profileID, "Default", "History"))
	writeTestFile(t, sourceFile, history)
	var archive bytes.Buffer
	if err := source.exportDraggedProfile(profileID, &archive); err != nil {
		t.Fatal(err)
	}
	result, err := target.importDraggedProfile(&archive, ProfileDragTarget{})
	if err != nil {
		t.Fatal(err)
	}
	created, err := target.browserMgr.ProfileDAO.GetById(result.ProfileID)
	if err != nil || created.ProfileId == profileID || created.FingerprintRootSeed == "" || created.FingerprintIntent.RequestedGPUMode != "native" {
		t.Fatalf("invalid fingerprint defaults on the new instance: %+v, %v", created, err)
	}
	data, err := os.ReadFile(filepath.Join(target.browserMgr.ResolveUserDataDir(created), "Default", "History"))
	if err != nil || string(data) != history {
		t.Fatalf("copied history is unavailable: %q, %v", data, err)
	}
	original, err := source.browserMgr.ProfileDAO.GetById(profileID)
	if err != nil || original.FingerprintRootSeed != "" {
		t.Fatalf("source instance was changed: %+v, %v", original, err)
	}
}

func TestDraggedProfileSupportsPortableProgramDirectoryAsUserDataRoot(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows portable mode")
	}
	source, _ := newDraggedProfileTestApp(t, "A")
	target, _ := newDraggedProfileTestApp(t, "B")
	for _, app := range []*App{source, target} {
		writeTestFile(t, filepath.Join(app.appRoot, "portable.flag"), "")
		app.config.Browser.UserDataRoot = "."
	}
	profile, err := source.browserMgr.Create(BrowserProfileInput{ProfileName: "program directory profile"})
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(source.appRoot, profile.UserDataDir, "Default", "History"), "browser history")
	var archive bytes.Buffer
	if err := source.exportDraggedProfile(profile.ProfileId, &archive); err != nil {
		t.Fatal(err)
	}
	result, err := target.importDraggedProfile(&archive, ProfileDragTarget{})
	if err != nil {
		t.Fatal(err)
	}
	created, err := target.browserMgr.ProfileDAO.GetById(result.ProfileID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(target.appRoot, created.UserDataDir, "Default", "History"))
	if err != nil || string(data) != "browser history" {
		t.Fatalf("copied history is unavailable in the target program directory: %q, %v", data, err)
	}
}

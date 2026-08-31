package backend

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"trace-browser/backend/internal/backup"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/database"
	"trace-browser/backend/internal/rpa"
	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/store"
)

func TestBackupEnsureZipSuffix(t *testing.T) {
	if got := backupEnsureZipSuffix("c:/tmp/a.zip"); got != "c:/tmp/a.zip" {
		t.Fatalf("zip 后缀重复追加: %s", got)
	}
	if got := backupEnsureZipSuffix("c:/tmp/a"); got != "c:/tmp/a.zip" {
		t.Fatalf("zip 后缀追加失败: %s", got)
	}
}

func TestBackupMergeConfigDedup(t *testing.T) {
	current := config.DefaultConfig()
	current.App.MaxProfileLimit = 12
	current.App.UsedCDKeys = []string{"A1", "B2"}
	current.Browser.DefaultBookmarks = []config.BrowserBookmark{
		{Name: "Google", URL: "https://www.google.com/"},
	}
	current.Browser.Proxies = []config.BrowserProxy{
		{ProxyId: "p1", ProxyName: "P1", ProxyConfig: "http://127.0.0.1:7890"},
	}
	current.Browser.Cores = []config.BrowserCore{
		{CoreId: "c1", CoreName: "C1", CorePath: "chrome/c1"},
	}
	current.Browser.Profiles = []config.BrowserProfileConfig{
		{ProfileId: "u1", ProfileName: "U1", UserDataDir: "u1"},
	}

	incoming := config.DefaultConfig()
	incoming.App.UsedCDKeys = []string{"b2", "C3"}
	incoming.Browser.DefaultBookmarks = []config.BrowserBookmark{
		{Name: "Google Dup", URL: "https://www.google.com/"},
		{Name: "ChatGPT", URL: "https://chatgpt.com/"},
	}
	incoming.Browser.Proxies = []config.BrowserProxy{
		{ProxyId: "p1", ProxyName: "P1 Dup", ProxyConfig: "http://127.0.0.1:7890"},
		{ProxyId: "p2", ProxyName: "P2", ProxyConfig: "socks5://127.0.0.1:1080"},
	}
	incoming.Browser.Cores = []config.BrowserCore{
		{CoreId: "c1", CoreName: "C1 Dup", CorePath: "chrome/c1"},
		{CoreId: "c2", CoreName: "C2", CorePath: "chrome/c2"},
	}
	incoming.Browser.Profiles = []config.BrowserProfileConfig{
		{ProfileId: "u1", ProfileName: "U1 Dup", UserDataDir: "u1"},
		{ProfileId: "u2", ProfileName: "U2", UserDataDir: "u2"},
	}

	merged := backupMergeConfig(current, incoming)
	if merged == nil {
		t.Fatalf("merged 为空")
	}

	if merged.App.MaxProfileLimit != 12 {
		t.Fatalf("license limit 不应被导入配置改写: got=%d", merged.App.MaxProfileLimit)
	}
	if len(merged.App.UsedCDKeys) != 2 {
		t.Fatalf("used cd keys 不应被导入配置改写: %+v", merged.App.UsedCDKeys)
	}
	if len(merged.Browser.DefaultBookmarks) != 2 {
		t.Fatalf("bookmarks 判重失败: %+v", merged.Browser.DefaultBookmarks)
	}
	if len(merged.Browser.Proxies) != 2 {
		t.Fatalf("proxies 判重失败: %+v", merged.Browser.Proxies)
	}
	if len(merged.Browser.Cores) != 2 {
		t.Fatalf("cores 判重失败: %+v", merged.Browser.Cores)
	}
	if len(merged.Browser.Profiles) != 2 {
		t.Fatalf("profiles 判重失败: %+v", merged.Browser.Profiles)
	}
}

func TestBackupSyncDirConflictAndOverwrite(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(src, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dst, 0755); err != nil {
		t.Fatal(err)
	}

	srcFile := filepath.Join(src, "a.txt")
	dstFile := filepath.Join(dst, "a.txt")
	if err := os.WriteFile(srcFile, []byte("new-content"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dstFile, []byte("old-content"), 0644); err != nil {
		t.Fatal(err)
	}

	stats := &backupMergeStats{}
	if err := backupSyncDir(src, dst, false, stats, nil); err != nil {
		t.Fatal(err)
	}
	if stats.Conflicts != 1 || stats.Imported != 0 {
		t.Fatalf("非覆盖模式统计异常: %+v", stats)
	}
	got, err := os.ReadFile(dstFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old-content" {
		t.Fatalf("非覆盖模式不应改写目标文件: %s", string(got))
	}

	stats2 := &backupMergeStats{}
	if err := backupSyncDir(src, dst, true, stats2, nil); err != nil {
		t.Fatal(err)
	}
	if stats2.Imported != 1 {
		t.Fatalf("覆盖模式导入统计异常: %+v", stats2)
	}
	got2, err := os.ReadFile(dstFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got2) != "new-content" {
		t.Fatalf("覆盖模式应改写目标文件: %s", string(got2))
	}
}

func TestBackupZipAddDirSkipsCloudSyncSession(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "app.db"), []byte("database"), 0644); err != nil {
		t.Fatal(err)
	}
	sessionPath := filepath.Join(src, "cloud-sync", "session.json")
	if err := os.MkdirAll(filepath.Dir(sessionPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sessionPath, []byte(`{"refreshToken":"secret"}`), 0644); err != nil {
		t.Fatal(err)
	}
	extensionFiles := map[string]string{
		filepath.Join("extensions", "library", "extension-1", "manifest.json"):                                            `{"name":"Trace Helper"}`,
		filepath.Join("extensions", "packages", "extension-1.zip"):                                                        "zip-data",
		filepath.Join("extensions", "exclusive", "profile-1", "extension-1", "manifest.json"):                             `{"name":"Trace Helper Exclusive"}`,
		filepath.Join("extensions", "shared-data", "extension-1", "chromeid", "local-extension-settings", "000003.log"):   "shared-state",
		filepath.Join("profile-1", "Default", "Local Extension Settings", "chromeid", "000003.log"):                       "profile-extension-state",
		filepath.Join("profile-1", "Default", "IndexedDB", "chrome-extension_chromeid_0.indexeddb.leveldb", "000003.log"): "profile-indexeddb",
		filepath.Join("profile-1", "Default", "Extension State", "chrome-extension_chromeid", "CURRENT"):                  "profile-extension-state-root",
		filepath.Join("extensions", "tmp", "extension-1", "manifest.json"):                                                `{"name":"Temporary"}`,
	}
	for rel, content := range extensionFiles {
		target := filepath.Join(src, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	zipPath := filepath.Join(t.TempDir(), "backup.zip")
	out, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(out)
	count, err := backupZipAddDir(writer, src, "payload/app/data/", zipPath, filepath.Dir(src))
	closeErr := writer.Close()
	fileCloseErr := out.Close()
	if err != nil {
		t.Fatal(err)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	if fileCloseErr != nil {
		t.Fatal(fileCloseErr)
	}
	if count != 8 {
		t.Fatalf("unexpected archived file count: %d", count)
	}

	entries := readBackupZipEntries(t, zipPath)
	if !entries["payload/app/data/app.db"] {
		t.Fatalf("expected app data file in backup, got %+v", entries)
	}
	if entries["payload/app/data/cloud-sync/session.json"] {
		t.Fatalf("cloud sync session should not be archived")
	}
	expectedExtensionEntries := []string{
		"payload/app/data/extensions/library/extension-1/manifest.json",
		"payload/app/data/extensions/packages/extension-1.zip",
		"payload/app/data/extensions/exclusive/profile-1/extension-1/manifest.json",
		"payload/app/data/extensions/shared-data/extension-1/chromeid/local-extension-settings/000003.log",
		"payload/app/data/profile-1/Default/Local Extension Settings/chromeid/000003.log",
		"payload/app/data/profile-1/Default/IndexedDB/chrome-extension_chromeid_0.indexeddb.leveldb/000003.log",
		"payload/app/data/profile-1/Default/Extension State/chrome-extension_chromeid/CURRENT",
	}
	for _, name := range expectedExtensionEntries {
		if !entries[name] {
			t.Fatalf("expected extension data file in backup: %s", name)
		}
	}
	if entries["payload/app/data/extensions/tmp/extension-1/manifest.json"] {
		t.Fatalf("extension tmp data should not be archived")
	}
}

func TestFullBackupExcludesAIPrivate(t *testing.T) {
	root, scope, manifest := createAIPrivateBackupFixture(t)
	scope.Entries = append(scope.Entries, backup.ScopeEntry{
		ID: "misconfigured_logs", Category: backup.CategoryLogs, EntryType: backup.EntryTypeDir,
		SourcePath: root, ArchivePath: "payload/logs/", Description: "source-root bypass probe",
	})
	zipPath := filepath.Join(t.TempDir(), "manual.zip")
	if _, _, _, err := backupWritePackageZip(zipPath, scope, manifest, nil); err != nil {
		t.Fatal(err)
	}
	assertAIPrivateArchiveCanaries(t, zipPath)
	if _, err := os.Stat(filepath.Join(root, "data", "local-private", "rpa-assistant.db")); err != nil {
		t.Fatalf("export modified private source: %v", err)
	}
}

func TestFullBackupRejectsSymlinkedPrivateStagingFile(t *testing.T) {
	root, scope, manifest := createAIPrivateBackupFixture(t)
	zipPath := filepath.Join(t.TempDir(), "manual.zip")
	privateFile := filepath.Join(root, "data", "local-private", "rpa-assistant.db")
	before, err := os.ReadFile(privateFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(privateFile, zipPath+".tmp"); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, _, _, err := backupWritePackageZip(zipPath, scope, manifest, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(privateFile)
	if err != nil || !bytes.Equal(data, before) {
		t.Fatalf("export wrote through private staging symlink: data=%q err=%v", data, err)
	}
}

func TestCloudFullBackupExcludesAIPrivate(t *testing.T) {
	root, _, _ := createAIPrivateBackupFixture(t)
	app := NewApp(root)
	app.config = config.DefaultConfig()
	app.config.Logging.FilePath = filepath.Join(root, "data", "local-private", "prompts", "raw.txt")
	zipPath := filepath.Join(t.TempDir(), "cloud.zip")
	if _, _, _, err := app.cloudSyncExportFullBackupToPath(zipPath, nil); err != nil {
		t.Fatal(err)
	}
	assertAIPrivateArchiveCanaries(t, zipPath)
}

func TestWorkflowJSONV1BackupExportImportPreservesSelectorBindingWithoutElementRef(t *testing.T) {
	source, sourceDB := newBackupMergeDatabaseTestApp(t)
	if err := os.WriteFile(filepath.Join(source.appRoot, "config.yaml"), []byte("app: {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	definition := `{"schemaVersion":1,"nodes":[{"id":"click","type":"event-click","label":"Click","x":0,"y":0,"config":{"selector":"#safe","selectorBindings":{"/config/selector":{"schemaVersion":1,"source":"ai-element-ref","pageOrigin":"https://example.test","selectedSelector":"#safe","fallbackSelectors":["[data-testid=safe]"],"capturedAt":"2026-08-31T00:00:00Z","semanticFingerprint":{"tag":"button","role":"button","nameHash":"abc"}}}}}],"edges":[],"variables":{},"settings":{}}`
	created, err := rpa.NewSQLiteDAO(sourceDB.GetConn()).CreateWorkflow(rpa.WorkflowInput{Name: "selector binding v1", DefinitionJSON: definition})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sourceDB.GetConn().Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "workflow-v1.zip")
	if _, _, _, err := source.cloudSyncExportFullBackupToPath(archive, nil); err != nil {
		t.Fatal(err)
	}

	target, targetDB := newBackupMergeDatabaseTestApp(t)
	if err := os.WriteFile(filepath.Join(target.appRoot, "config.yaml"), []byte("app: {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	reader, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	importDB := filepath.Join(t.TempDir(), "app.db")
	found := false
	for _, file := range reader.File {
		if file.Name != "payload/app/data/app.db" {
			continue
		}
		sourceFile, openErr := file.Open()
		if openErr != nil {
			t.Fatal(openErr)
		}
		data, readErr := io.ReadAll(sourceFile)
		_ = sourceFile.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if writeErr := os.WriteFile(importDB, data, 0600); writeErr != nil {
			t.Fatal(writeErr)
		}
		found = true
		break
	}
	if !found {
		t.Fatal("workflow database missing from backup")
	}
	if err := target.backupMergeDatabaseFromSource(importDB, false, &backupMergeStats{}); err != nil {
		t.Fatal(err)
	}
	restoredWorkflows, err := rpa.NewSQLiteDAO(targetDB.GetConn()).ListWorkflows()
	if err != nil {
		t.Fatal(err)
	}
	var restored rpa.Workflow
	for _, workflow := range restoredWorkflows {
		if workflow.Name == created.Name {
			restored = workflow
			break
		}
	}
	if restored.WorkflowID == "" {
		t.Fatal("restored selector binding workflow missing")
	}
	if !strings.Contains(restored.DefinitionJSON, `"schemaVersion":1`) || !strings.Contains(restored.DefinitionJSON, `"selectorBindings"`) || !strings.Contains(restored.DefinitionJSON, `"source":"ai-element-ref"`) {
		t.Fatalf("workflow v1 selector binding did not survive backup round trip: %s", restored.DefinitionJSON)
	}
	if strings.Contains(strings.ToLower(restored.DefinitionJSON), "elementref") || strings.Contains(strings.ToLower(restored.DefinitionJSON), "element_ref") {
		t.Fatalf("transient ElementRef entered restored workflow: %s", restored.DefinitionJSON)
	}
}

func TestBackupImportRejectsAIPrivate(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "malicious.zip")
	out, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(out)
	manifest := backup.Manifest{Format: backup.PackageFormat, ManifestVersion: backup.ManifestVersion, CreatedAt: time.Now().UTC().Format(time.RFC3339), App: backup.ManifestAppInfo{Name: "test", Version: "1"}}
	manifestData, _ := json.Marshal(manifest)
	for name, content := range map[string][]byte{
		"manifest.json": manifestData,
		"payload/":      nil,
		"payload/app/data/cache/../local-private/rpa-assistant.db": []byte("private"),
	} {
		entry, createErr := writer.Create(name)
		if createErr != nil {
			t.Fatal(createErr)
		}
		if _, writeErr := entry.Write(content); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := backupExtractAndValidate(zipPath); err == nil || !strings.Contains(err.Error(), "私有路径") {
		t.Fatalf("private archive entry accepted: %v", err)
	}
	app, _ := newBackupMergeDatabaseTestApp(t)
	app.config.Browser.UserDataRoot = "data/local-private"
	privateFile := writeAIPrivateResetCanary(t, app)
	payloadRoot := t.TempDir()
	incoming := filepath.Join(payloadRoot, "browser", "user-data", "imported.txt")
	if err := os.MkdirAll(filepath.Dir(incoming), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(incoming, []byte("archive"), 0644); err != nil {
		t.Fatal(err)
	}
	issues := 0
	app.backupImportFileTrees(payloadRoot, nil, true, &backupMergeStats{}, func(_, _ string, err error) {
		if err != nil {
			issues++
		}
	})
	if issues == 0 {
		t.Fatal("private import destination overlap accepted")
	}
	if data, err := os.ReadFile(privateFile); err != nil || string(data) != "private" {
		t.Fatalf("private destination was modified: data=%q err=%v", data, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(privateFile), "imported.txt")); !os.IsNotExist(err) {
		t.Fatalf("archive wrote into private destination: %v", err)
	}
	app.config.Browser.UserDataRoot = "data"
	nestedIncoming := filepath.Join(payloadRoot, "browser", "user-data", "local-private", "nested.txt")
	if err := os.MkdirAll(filepath.Dir(nestedIncoming), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nestedIncoming, []byte("archive"), 0644); err != nil {
		t.Fatal(err)
	}
	app.backupImportFileTrees(payloadRoot, nil, false, &backupMergeStats{}, nil)
	if _, err := os.Stat(filepath.Join(filepath.Dir(privateFile), "nested.txt")); !os.IsNotExist(err) {
		t.Fatalf("archive wrote through ancestor destination: %v", err)
	}
	externalSrc := filepath.Join(payloadRoot, "browser", "cores", "external", "external-01", "core.bin")
	if err := os.MkdirAll(filepath.Dir(externalSrc), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(externalSrc, []byte("archive"), 0644); err != nil {
		t.Fatal(err)
	}
	incomingConfig := config.DefaultConfig()
	incomingConfig.Browser.Cores = []config.BrowserCore{{CoreId: "private", CorePath: "data/local-private"}}
	issues = 0
	app.backupImportFileTrees(payloadRoot, incomingConfig, true, &backupMergeStats{}, func(_, _ string, err error) {
		if err != nil {
			issues++
		}
	})
	if issues == 0 {
		t.Fatal("external core private destination accepted")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(privateFile), "core.bin")); !os.IsNotExist(err) {
		t.Fatalf("external core wrote into private destination: %v", err)
	}
}

func TestBackupRestorePreservesAIPrivate(t *testing.T) {
	app, _ := newBackupMergeDatabaseTestApp(t)
	app.config.Browser.UserDataRoot = "data/local-private"
	privateFile := writeAIPrivateResetCanary(t, app)
	purged := false
	privateStore := &fakeRpaAssistantPrivateStore{path: app.resolveAppPath(store.PrivateDatabaseRelativePath)}
	service := &fakeRpaAssistantSettingsService{onPurge: func() { purged = true }}
	app.rpaAssistant = newMaintenanceTestRuntime(privateStore, service)
	if !backupPathWithin(app.resolveAppPath("data/local-private."), filepath.Dir(privateFile)) {
		t.Fatal("Win32 trailing-dot private alias was not normalized")
	}
	if _, err := app.backupInitializeLocked(false, backupResetRestore); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(privateFile); err != nil || string(data) != "private" {
		t.Fatalf("restore reset removed private state: data=%q err=%v", data, err)
	}
	if purged {
		t.Fatal("restore reset invoked RPA Assistant maintenance purge")
	}
}

func TestExplicitInitializeRemovesAIPrivate(t *testing.T) {
	app, _ := newBackupMergeDatabaseTestApp(t)
	privateFile := writeAIPrivateResetCanary(t, app)
	if _, err := app.backupInitializeLocked(false, backupResetInitializeSystem); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(privateFile); !os.IsNotExist(err) {
		t.Fatalf("explicit initialization retained private state: %v", err)
	}
}

func TestBackupResetIntents(t *testing.T) {
	TestBackupRestorePreservesAIPrivate(t)
	TestExplicitInitializeRemovesAIPrivate(t)
}

func TestAIPrivateBackupCanaries(t *testing.T) {
	TestFullBackupExcludesAIPrivate(t)
}

func TestAIPrivateImportDeny(t *testing.T) {
	TestBackupImportRejectsAIPrivate(t)
}

func TestBackupSyncDirSkipsAppDataRuntimeOnlyPaths(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	sourceFiles := map[string]string{
		"app.db": "database",
		filepath.Join("cloud-sync", "session.json"):                            "secret",
		filepath.Join("extensions", "tmp", "extension-1", "a.js"):              "temporary",
		filepath.Join("extensions", "library", "extension-1", "manifest.json"): "extension",
		filepath.Join("local-private", "rpa-assistant.db"):                     "private",
	}
	for rel, content := range sourceFiles {
		target := filepath.Join(src, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	stats := &backupMergeStats{}
	if err := backupSyncDir(src, dst, true, stats, backupShouldSkipAppDataImportRelPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "extensions", "library", "extension-1", "manifest.json")); err != nil {
		t.Fatalf("extension library should be imported: %v", err)
	}
	skipped := []string{
		"app.db",
		filepath.Join("cloud-sync", "session.json"),
		filepath.Join("extensions", "tmp", "extension-1", "a.js"),
		filepath.Join("local-private", "rpa-assistant.db"),
	}
	for _, rel := range skipped {
		if _, err := os.Stat(filepath.Join(dst, rel)); err == nil {
			t.Fatalf("runtime-only app data path should be skipped: %s", rel)
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func TestBackupSyncDirRejectsSymlinkedPrivateTarget(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	privateRoot := filepath.Join(t.TempDir(), "data", "local-private")
	if err := os.MkdirAll(filepath.Join(src, "escape"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "escape", "injected.txt"), []byte("archive"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(privateRoot, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dst, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(privateRoot, filepath.Join(dst, "escape")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := backupSyncDir(src, dst, true, &backupMergeStats{}, nil, privateRoot); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(privateRoot, "injected.txt")); !os.IsNotExist(err) {
		t.Fatalf("sync wrote through private symlink: %v", err)
	}
}

func TestBackupSyncDirRejectsSymlinkedPrivateStagingFile(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	privateRoot := filepath.Join(t.TempDir(), "data", "local-private")
	if err := os.MkdirAll(privateRoot, 0755); err != nil {
		t.Fatal(err)
	}
	privateFile := filepath.Join(privateRoot, "secret.txt")
	if err := os.WriteFile(privateFile, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "public.txt"), []byte("archive"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(privateFile, filepath.Join(dst, "public.txt.tmp")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := backupSyncDir(src, dst, true, &backupMergeStats{}, nil, privateRoot); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(privateFile)
	if err != nil || string(data) != "private" {
		t.Fatalf("sync wrote through private staging symlink: data=%q err=%v", data, err)
	}
}

func createAIPrivateBackupFixture(t *testing.T) (string, backup.Scope, backup.Manifest) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "config.yaml"), []byte("app: {}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	canaries := []string{
		"prompts/raw.txt", "provider-metadata.json", "api-key.txt", "page-context.json", "selector-copy.json", "saved-selector.json",
		"sessions/redacted-session.json", "sessions/raw-context-canary.json", "repair/evidence.json", "repair/attempts.json",
		"repair/checkpoint-payload.json", "cleanup/tombstone.json",
	}
	for _, rel := range canaries {
		path := filepath.Join(root, "data", "local-private", filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("private"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	privateStore, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = privateStore.Close() })
	now := time.Now().UTC()
	if err := store.NewSessionStore(privateStore).AppendEvent(context.Background(), store.AssistantEventRecord{
		SessionID: "backup-session", RequestID: "backup-request", GlobalSequence: 1, EventType: "request",
		RedactedUserText: "private-db-session-canary", CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := privateStore.ReserveRepairAttempt(context.Background(), store.FailureChainRecord{
		ChainID: "backup-chain", RunID: "backup-run", StepID: "backup-step", WorkflowID: "backup-workflow", NodeID: "backup-node", ExpiresAt: now.Add(time.Hour),
	}, "backup-scope", strings.Repeat("a", 64), now); err != nil {
		t.Fatal(err)
	}
	if _, err := privateStore.SaveMetadata(context.Background(), 0, store.ProviderMetadata{
		ServiceURL: "https://provider.invalid/v1", Protocol: provider.ProtocolResponses, Model: "private-provider-canary",
		Endpoints: provider.EndpointSet{ResponsesURL: "https://provider.invalid/v1/responses"}, ScreenshotPolicy: "never",
		ConversationRetentionEnabled: true, ConversationRetentionDays: 30,
	}); err != nil {
		t.Fatal(err)
	}
	nativeSelector := filepath.Join(root, "data", "rpa", "selectors", "native-selector.json")
	if err := os.MkdirAll(filepath.Dir(nativeSelector), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nativeSelector, []byte(`{"selector":"#safe"}`), 0644); err != nil {
		t.Fatal(err)
	}
	scope, err := backup.BuildScope(backup.BuildOptions{AppRoot: root, Config: config.DefaultConfig()})
	if err != nil {
		t.Fatal(err)
	}
	return root, scope, backup.BuildManifest(scope, "test", "1", time.Now())
}

func assertAIPrivateArchiveCanaries(t *testing.T, zipPath string) {
	t.Helper()
	entries := readBackupZipEntries(t, zipPath)
	for name := range entries {
		if backup.IsAIPrivatePath(name) {
			t.Fatalf("private canary archived: %s", name)
		}
	}
	if !entries["payload/app/data/rpa/selectors/native-selector.json"] {
		t.Fatal("native saved selector missing from backup")
	}
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		stream, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, readErr := io.ReadAll(stream)
		stream.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if string(content) == "private" {
			t.Fatalf("private canary rehomed in archive: %s", file.Name)
		}
	}
}

func writeAIPrivateResetCanary(t *testing.T, app *App) string {
	t.Helper()
	path := app.resolveAppPath("data/local-private/rpa-assistant.db")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readBackupZipEntries(t *testing.T, zipPath string) map[string]bool {
	t.Helper()
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	entries := map[string]bool{}
	for _, file := range reader.File {
		entries[file.Name] = true
	}
	return entries
}

func TestBackupMergeDatabaseFromLegacySourceFillsMissingColumns(t *testing.T) {
	app, db := newBackupMergeDatabaseTestApp(t)
	srcPath := filepath.Join(t.TempDir(), "legacy.db")
	src, err := database.NewDB(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	srcConn := src.GetConn()
	legacyStmts := []string{
		`CREATE TABLE browser_profiles (
			profile_id TEXT PRIMARY KEY,
			profile_name TEXT NOT NULL,
			user_data_dir TEXT NOT NULL DEFAULT '',
			core_id TEXT NOT NULL DEFAULT '',
			fingerprint_args TEXT NOT NULL DEFAULT '[]',
			proxy_id TEXT NOT NULL DEFAULT '',
			proxy_config TEXT NOT NULL DEFAULT '',
			launch_args TEXT NOT NULL DEFAULT '[]',
			tags TEXT NOT NULL DEFAULT '[]',
			keywords TEXT NOT NULL DEFAULT '[]',
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL
		)`,
		`CREATE TABLE browser_proxies (
			proxy_id TEXT PRIMARY KEY,
			proxy_name TEXT NOT NULL,
			proxy_config TEXT NOT NULL,
			dns_servers TEXT NOT NULL DEFAULT '',
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE browser_extensions (
			extension_id TEXT PRIMARY KEY,
			name TEXT NOT NULL DEFAULT '',
			version TEXT NOT NULL DEFAULT '',
			manifest_version INTEGER NOT NULL DEFAULT 0,
			description TEXT NOT NULL DEFAULT '',
			source_type TEXT NOT NULL DEFAULT '',
			source_url TEXT NOT NULL DEFAULT '',
			install_dir TEXT NOT NULL DEFAULT '',
			package_path TEXT NOT NULL DEFAULT '',
			manifest_json TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE browser_profile_extensions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			profile_id TEXT NOT NULL,
			extension_id TEXT NOT NULL,
			mode TEXT NOT NULL DEFAULT 'shared',
			enabled INTEGER NOT NULL DEFAULT 1,
			exclusive_dir TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(profile_id, extension_id)
		)`,
		`INSERT INTO browser_profiles (profile_id, profile_name, user_data_dir, core_id, fingerprint_args, proxy_id, proxy_config, launch_args, tags, keywords, created_at, updated_at)
		 VALUES ('profile-old', '旧实例', 'profiles/old', '', '[]', 'proxy-old', 'http://127.0.0.1:7890', '[]', '[]', '[]', '2024-01-01T00:00:00Z', '2024-01-01T00:00:00Z')`,
		`INSERT INTO browser_proxies (proxy_id, proxy_name, proxy_config, dns_servers, sort_order, created_at)
		 VALUES ('proxy-old', '旧代理', 'http://127.0.0.1:7890', '', 7, '2024-01-01T00:00:00Z')`,
		`INSERT INTO browser_extensions (extension_id, name, version, manifest_version, description, source_type, source_url, install_dir, package_path, manifest_json, created_at, updated_at)
		 VALUES ('extension-old', '旧扩展', '1.0.0', 3, '', 'directory', '', 'data/extensions/library/extension-old', '', '{}', '2024-01-01T00:00:00Z', '2024-01-01T00:00:00Z')`,
		`INSERT INTO browser_profile_extensions (profile_id, extension_id, mode, enabled, exclusive_dir, created_at, updated_at)
		 VALUES ('profile-old', 'extension-old', 'shared', 1, '', '2024-01-01T00:00:00Z', '2024-01-01T00:00:00Z')`,
	}
	for _, stmt := range legacyStmts {
		if _, err := srcConn.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}

	stats := &backupMergeStats{}
	if err := app.backupMergeDatabaseFromSource(srcPath, false, stats); err != nil {
		t.Fatalf("backupMergeDatabaseFromSource failed: %v", err)
	}

	var switchMode, usedProxyIDs string
	var rotateByGroup int
	var groupID string
	if err := db.GetConn().QueryRow(`SELECT auto_proxy_switch_mode, auto_proxy_switch_rotate_by_group, auto_proxy_switch_used_proxy_ids, group_id FROM browser_profiles WHERE profile_id = 'profile-old'`).Scan(&switchMode, &rotateByGroup, &usedProxyIDs, &groupID); err != nil {
		t.Fatal(err)
	}
	if switchMode != "interval" || rotateByGroup != 0 || usedProxyIDs != "[]" || groupID != "" {
		t.Fatalf("legacy profile defaults mismatch: mode=%q rotate=%d used=%q group=%q", switchMode, rotateByGroup, usedProxyIDs, groupID)
	}

	var sourceFilter, probePolicy, probeMeta string
	var lastLatency int
	var allowAutoFront int
	if err := db.GetConn().QueryRow(`SELECT source_filter_json, last_latency_ms, probe_policy_json, last_probe_meta_json, allow_auto_probe_front
		FROM browser_proxies WHERE proxy_id = 'proxy-old'`).Scan(&sourceFilter, &lastLatency, &probePolicy, &probeMeta, &allowAutoFront); err != nil {
		t.Fatal(err)
	}
	if sourceFilter != "" || lastLatency != -1 || probePolicy != `{"mode":"inherit"}` || probeMeta != "" || allowAutoFront != 1 {
		t.Fatalf("legacy proxy defaults mismatch: source_filter=%q latency=%d policy=%q meta=%q allow=%d", sourceFilter, lastLatency, probePolicy, probeMeta, allowAutoFront)
	}

	var autoBindEnabled int
	var autoBindMode string
	if err := db.GetConn().QueryRow(`SELECT auto_bind_enabled, auto_bind_mode FROM browser_extensions WHERE extension_id = 'extension-old'`).Scan(&autoBindEnabled, &autoBindMode); err != nil {
		t.Fatal(err)
	}
	if autoBindEnabled != 0 || autoBindMode != "shared" {
		t.Fatalf("legacy extension defaults mismatch: enabled=%d mode=%q", autoBindEnabled, autoBindMode)
	}

	var bindingCount int
	if err := db.GetConn().QueryRow(`SELECT COUNT(1) FROM browser_profile_extensions WHERE profile_id = 'profile-old' AND extension_id = 'extension-old'`).Scan(&bindingCount); err != nil {
		t.Fatal(err)
	}
	if bindingCount != 1 {
		t.Fatalf("expected extension binding to be imported, got %d", bindingCount)
	}
}

func TestBackupMergeDatabasePreservesProxyProbePolicies(t *testing.T) {
	app, db := newBackupMergeDatabaseTestApp(t)
	srcPath := filepath.Join(t.TempDir(), "proxy-probe.db")
	src, err := database.NewDB(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := src.Migrate(); err != nil {
		t.Fatal(err)
	}
	srcConn := src.GetConn()
	statements := []string{
		`INSERT INTO browser_proxies (proxy_id, proxy_name, proxy_config, source_id, source_url, probe_policy_json, last_probe_meta_json, allow_auto_probe_front)
		 VALUES ('proxy-chain', '链式节点', 'http://example.test:8080', 'source-1', 'https://example.test/sub', '{"mode":"chain"}', '{"status":"passed"}', 0)`,
		`INSERT INTO browser_proxy_source_probe_policies (source_id, probe_policy_json, fetch_policy_json, source_meta_json, updated_at)
		 VALUES ('source-1', '{"mode":"chain"}', '{"mode":"chain","frontCountry":"US"}', '{"sourceId":"source-1","sourceUrl":"https://example.test/sub"}', '2026-08-04T00:00:00Z')`,
		`INSERT INTO browser_proxy_source_quarantine (source_id, node_key, proxy_name, config_hash, reason, first_failed_at, last_failed_at, retry_after)
		 VALUES ('source-1', 'node-key', '失效节点', 'hash', 'target_failed', 'first', 'last', 'retry')`,
		`UPDATE browser_proxy_maintenance_config SET enabled=1, interval_m=60, auto_delete=0, updated_at='now' WHERE config_id='global'`,
	}
	for _, statement := range statements {
		if _, err := srcConn.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}
	if err := app.backupClearBusinessTables(); err != nil {
		t.Fatal(err)
	}
	stats := &backupMergeStats{}
	if err := app.backupMergeDatabaseFromSource(srcPath, true, stats); err != nil {
		t.Fatalf("restore proxy probe state failed: %v", err)
	}

	var policy, meta string
	var allow int
	if err := db.GetConn().QueryRow(`SELECT probe_policy_json, last_probe_meta_json, allow_auto_probe_front FROM browser_proxies WHERE proxy_id='proxy-chain'`).Scan(&policy, &meta, &allow); err != nil {
		t.Fatal(err)
	}
	if policy != `{"mode":"chain"}` || meta != `{"status":"passed"}` || allow != 0 {
		t.Fatalf("proxy probe state not restored: policy=%q meta=%q allow=%d", policy, meta, allow)
	}
	var fetchPolicy, sourceMeta string
	if err := db.GetConn().QueryRow(`SELECT fetch_policy_json, source_meta_json FROM browser_proxy_source_probe_policies WHERE source_id='source-1'`).Scan(&fetchPolicy, &sourceMeta); err != nil {
		t.Fatal(err)
	}
	if fetchPolicy == "" || sourceMeta == "" {
		t.Fatalf("source policy metadata not restored: fetch=%q meta=%q", fetchPolicy, sourceMeta)
	}
	var quarantineCount, enabled, intervalM, autoDelete int
	if err := db.GetConn().QueryRow(`SELECT COUNT(1) FROM browser_proxy_source_quarantine WHERE source_id='source-1' AND node_key='node-key'`).Scan(&quarantineCount); err != nil {
		t.Fatal(err)
	}
	if err := db.GetConn().QueryRow(`SELECT enabled, interval_m, auto_delete FROM browser_proxy_maintenance_config WHERE config_id='global'`).Scan(&enabled, &intervalM, &autoDelete); err != nil {
		t.Fatal(err)
	}
	if quarantineCount != 1 || enabled != 1 || intervalM != 60 || autoDelete != 0 {
		t.Fatalf("maintenance state not restored: quarantine=%d enabled=%d interval=%d autoDelete=%d", quarantineCount, enabled, intervalM, autoDelete)
	}
}

func newBackupMergeDatabaseTestApp(t *testing.T) (*App, *database.DB) {
	t.Helper()
	root := t.TempDir()
	app := NewApp(root)
	app.config = config.DefaultConfig()
	dbPath := filepath.Join(root, "data", "app.db")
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
	app.db = db
	return app, db
}

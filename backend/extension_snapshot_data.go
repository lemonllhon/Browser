package backend

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/syndtr/goleveldb/leveldb"
	"github.com/syndtr/goleveldb/leveldb/opt"
	"trace-browser/backend/internal/browser"
)

type extensionKV struct {
	Key   []byte `json:"key"`
	Value []byte `json:"value"`
}

func extensionOwnedPaths(id string) []extensionSharedDataPath {
	paths := sharedExtensionDataPaths(id)
	for _, rel := range []string{"IndexedDB/chrome-extension_" + id + "_0.indexeddb.blob", "Storage/ext/" + id, "Storage/ext/chrome-extension_" + id, "Storage/ext/chrome-extension_" + id + "_0"} {
		paths = append(paths, extensionSharedDataPath{profileRel: rel, kind: extensionSharedDataDir})
	}
	return paths
}

// Local Storage is a mixed-origin LevelDB. Export only the extension origin.
// Extension State/Rules/Scripts use the extension ID followed by a dot.
func extensionKVBelongs(kind, id string, key []byte) bool {
	if kind != "Local Storage/leveldb" {
		return bytes.HasPrefix(key, []byte(id+"."))
	}
	origin := "chrome-extension://" + id
	return bytes.HasPrefix(key, []byte("_"+origin+"\x00")) || bytes.Equal(key, []byte("META:"+origin)) || bytes.Equal(key, []byte("METAACCESS:"+origin))
}

var extensionMixedStores = []string{"Local Storage/leveldb", "Extension State", "Extension Rules", "Extension Scripts"}

func readExtensionKV(path, kind, id string) ([]extensionKV, error) {
	if _, err := os.Stat(filepath.Join(path, "CURRENT")); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	db, err := leveldb.OpenFile(path, &opt.Options{ReadOnly: true, ErrorIfMissing: true})
	if err != nil {
		return nil, fmt.Errorf("读取插件存储 %s 失败: %w", kind, err)
	}
	defer db.Close()
	var out []extensionKV
	it := db.NewIterator(nil, nil)
	for it.Next() {
		if extensionKVBelongs(kind, id, it.Key()) {
			out = append(out, extensionKV{Key: append([]byte{}, it.Key()...), Value: append([]byte{}, it.Value()...)})
		}
	}
	err = it.Error()
	it.Release()
	return out, err
}

func writeExtensionKV(path, kind, id string, entries []extensionKV) error {
	if len(entries) == 0 && !pathExists(filepath.Join(path, "CURRENT")) {
		return nil
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	db, err := leveldb.OpenFile(path, nil)
	if err != nil {
		return err
	}
	defer db.Close()
	batch := new(leveldb.Batch)
	it := db.NewIterator(nil, nil)
	for it.Next() {
		if extensionKVBelongs(kind, id, it.Key()) {
			batch.Delete(append([]byte{}, it.Key()...))
		}
	}
	err = it.Error()
	it.Release()
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !extensionKVBelongs(kind, id, entry.Key) {
			return fmt.Errorf("插件存储包含其他来源的数据")
		}
		batch.Put(entry.Key, entry.Value)
	}
	if kind == "Local Storage/leveldb" {
		if _, err := db.Get([]byte("VERSION"), nil); err == leveldb.ErrNotFound {
			batch.Put([]byte("VERSION"), []byte("1"))
		}
	}
	return db.Write(batch, &opt.WriteOptions{Sync: true})
}

// Copies resolved files only. A plugin data link may point at the legacy shared
// root, but links escaping both roots are never followed.
func copyExtensionSnapshotPath(source, target string, roots []string) error {
	resolved, info, exists, err := resolveExtensionDataSyncSource(source, roots)
	if err != nil || !exists {
		return err
	}
	if !info.IsDir() {
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		return copyFileContents(resolved, target)
	}
	return filepath.WalkDir(resolved, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(resolved, path)
		if err != nil {
			return err
		}
		dest := filepath.Join(target, rel)
		if entry.IsDir() {
			return os.MkdirAll(dest, 0700)
		}
		if entry.Name() == "LOCK" || entry.Name() == "LOG" || entry.Name() == "LOG.old" {
			return nil
		}
		file, fileInfo, _, err := resolveExtensionDataSyncSource(path, roots)
		if err != nil {
			return err
		}
		if fileInfo == nil || !fileInfo.Mode().IsRegular() {
			return fmt.Errorf("插件数据包含不支持的链接或特殊文件: %s", rel)
		}
		return copyFileContents(file, dest)
	})
}

var extensionPreferenceKeys = []string{"state", "disable_reasons", "incognito", "allow_file_access", "user_scripts_enabled", "user_script_enabled", "active_permissions", "granted_permissions", "runtime_granted_permissions", "withholding_permissions", "run_on_all_urls", "ack_external", "was_installed_by_default"}

// The journal preserves the complete registration, including its original path
// and manifest, when initialization switches between two extension origins.
func readExtensionPreferenceEntry(userDir, name, id string) (json.RawMessage, error) {
	data, err := os.ReadFile(filepath.Join(userDir, "Default", name))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var root struct {
		Extensions struct {
			Settings map[string]json.RawMessage `json:"settings"`
		} `json:"extensions"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	return root.Extensions.Settings[id], nil
}

func replaceExtensionPreferenceEntry(userDir, name, id string, entry json.RawMessage) error {
	if !isChromeExtensionID(id) || (name != "Preferences" && name != "Secure Preferences") {
		return fmt.Errorf("插件偏好设置位置无效")
	}
	path := filepath.Join(userDir, "Default", name)
	if err := ensureExtensionWritablePath(userDir, path); err != nil {
		return err
	}
	remove := len(entry) == 0 || bytes.Equal(bytes.TrimSpace(entry), []byte("null"))
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) && remove {
		return nil
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	root := map[string]json.RawMessage{}
	if err == nil {
		if err := json.Unmarshal(data, &root); err != nil {
			return err
		}
	}
	if root == nil {
		root = map[string]json.RawMessage{}
	}
	extensions := map[string]json.RawMessage{}
	if raw := root["extensions"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &extensions); err != nil {
			return err
		}
	}
	if extensions == nil {
		extensions = map[string]json.RawMessage{}
	}
	settings := map[string]json.RawMessage{}
	if raw := extensions["settings"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &settings); err != nil {
			return err
		}
	}
	if settings == nil {
		settings = map[string]json.RawMessage{}
	}
	if remove {
		delete(settings, id)
	} else {
		settings[id] = entry
	}
	extensions["settings"], err = json.Marshal(settings)
	if err != nil {
		return err
	}
	root["extensions"], err = json.Marshal(extensions)
	if err != nil {
		return err
	}
	data, err = json.Marshal(root)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return writeExtensionAtomicFile(path, data)
}

func readExtensionPreference(userDir, name, id string) (map[string]json.RawMessage, error) {
	data, err := os.ReadFile(filepath.Join(userDir, "Default", name))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var root struct {
		Extensions struct {
			Settings map[string]map[string]json.RawMessage `json:"settings"`
		} `json:"extensions"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	out := map[string]json.RawMessage{}
	for _, key := range extensionPreferenceKeys {
		if value := root.Extensions.Settings[id][key]; len(value) > 0 {
			out[key] = value
		}
	}
	return out, nil
}

func mergeExtensionPreference(userDir, name, id, codeDir string, entry map[string]json.RawMessage) error {
	path := filepath.Join(userDir, "Default", name)
	root := map[string]json.RawMessage{}
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &root); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	extensions := map[string]json.RawMessage{}
	if raw := root["extensions"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &extensions); err != nil {
			return err
		}
	}
	settings := map[string]map[string]json.RawMessage{}
	if raw := extensions["settings"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &settings); err != nil {
			return err
		}
	}
	current := settings[id]
	if current == nil {
		current = map[string]json.RawMessage{}
	}
	for _, key := range extensionPreferenceKeys {
		delete(current, key)
		if value := entry[key]; len(value) > 0 {
			current[key] = value
		}
	}
	if codeDir != "" {
		current["path"], _ = json.Marshal(codeDir)
	} else {
		delete(current, "path")
	}
	settings[id] = current
	extensions["settings"], _ = json.Marshal(settings)
	root["extensions"], _ = json.Marshal(extensions)
	if codeDir == "" && len(entry) == 0 {
		delete(settings, id)
		extensions["settings"], _ = json.Marshal(settings)
		root["extensions"], _ = json.Marshal(extensions)
	}
	data, err = json.Marshal(root)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return writeExtensionAtomicFile(path, data)
}

func writeExtensionAtomicFile(path string, data []byte) error {
	tmp := path + ".tmp-" + uuid.NewString()
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (a *App) exportExtensionSnapshot(profile *browser.Profile, extension *browser.Extension, binding browser.ExtensionBinding, groupID, parentID, closedAt string) (ExtensionSnapshot, error) {
	id, codeDir, _, err := a.chromeExtensionIDForProfileBinding(profile, binding, extension)
	if err != nil {
		return ExtensionSnapshot{}, err
	}
	return a.exportExtensionSnapshotFromDirectory(profile, extension, binding.Enabled, id, codeDir, groupID, parentID, closedAt)
}

func (a *App) exportExtensionSnapshotFromDirectory(profile *browser.Profile, extension *browser.Extension, enabled bool, id, codeDir, groupID, parentID, closedAt string) (snapshot ExtensionSnapshot, err error) {
	if !isChromeExtensionID(id) {
		return snapshot, fmt.Errorf("插件真实 ID 无效")
	}
	snapshot = ExtensionSnapshot{ID: uuid.NewString(), GroupID: groupID, ExtensionID: extension.ExtensionId, ChromeID: id, Name: extension.Name, Version: extension.Version, ProfileID: profile.ProfileId, ProfileName: profile.ProfileName, ClosedAt: closedAt, ParentID: parentID, Enabled: enabled}
	manifest, err := readExtensionManifest(codeDir)
	if err != nil {
		return snapshot, err
	}
	snapshot.Name = manifest.Name
	snapshot.Version = manifest.Version
	dir, err := a.extensionSnapshotDir(snapshot.ID)
	if err != nil {
		return snapshot, err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return snapshot, err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dir)
		}
	}()
	if err = copyExtensionSnapshotPath(codeDir, filepath.Join(dir, "code"), []string{codeDir}); err != nil {
		return snapshot, err
	}
	if err = pinClonedExtensionID(codeDir, filepath.Join(dir, "code"), id); err != nil {
		return snapshot, err
	}
	snapshot.CodeDigest, err = extensionCodeDigest(filepath.Join(dir, "code"))
	if err != nil {
		return snapshot, err
	}
	userDir, err := a.browserMgr.ResolveManagedUserDataDir(profile)
	if err != nil {
		return snapshot, err
	}
	dataDir := filepath.Join(dir, "profile", "Default")
	if err = os.MkdirAll(dataDir, 0700); err != nil {
		return snapshot, err
	}
	roots := []string{userDir, a.extensionSharedDataRoot()}
	for _, item := range extensionOwnedPaths(id) {
		if err = copyExtensionSnapshotPath(filepath.Join(userDir, "Default", filepath.FromSlash(item.profileRel)), filepath.Join(dataDir, filepath.FromSlash(item.profileRel)), roots); err != nil {
			return snapshot, err
		}
	}
	for index, kind := range extensionMixedStores {
		var entries []extensionKV
		var sourcePath string
		sourcePath, _, _, err = resolveExtensionDataSyncSource(filepath.Join(userDir, "Default", filepath.FromSlash(kind)), roots)
		if err != nil {
			return snapshot, err
		}
		entries, err = readExtensionKV(sourcePath, kind, id)
		if err != nil {
			return snapshot, err
		}
		var data []byte
		data, err = json.Marshal(entries)
		if err != nil {
			return snapshot, err
		}
		if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("kv-%d.json", index)), data, 0600); err != nil {
			return snapshot, err
		}
		if len(entries) > 0 {
			snapshot.HasData = true
		}
	}
	for _, name := range []string{"Preferences", "Secure Preferences"} {
		var entry map[string]json.RawMessage
		entry, err = readExtensionPreference(userDir, name, id)
		if err != nil {
			return snapshot, err
		}
		if raw := entry["state"]; len(raw) > 0 {
			var state int
			if json.Unmarshal(raw, &state) == nil && state != 1 {
				snapshot.Enabled = false
			}
		}
		var data []byte
		data, err = json.Marshal(entry)
		if err != nil {
			return snapshot, err
		}
		if err = os.WriteFile(filepath.Join(dir, name+".json"), data, 0600); err != nil {
			return snapshot, err
		}
	}
	var hasFiles bool
	snapshot.Digest, hasFiles, err = extensionSnapshotDigest(dir)
	snapshot.HasData = snapshot.HasData || hasFiles
	if err != nil {
		return snapshot, err
	}
	err = putExtensionRecord(a, "snapshot", snapshot.ID, snapshot)
	return snapshot, err
}

// Hash logical LevelDB records, not WAL names or compaction artifacts.
func extensionSnapshotDigest(root string) (string, bool, error) {
	hash := sha256.New()
	hasData := false
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if rel == "code" {
			return filepath.SkipDir
		}
		if entry.IsDir() {
			// IndexedDB uses Chromium's custom idb_cmp1 comparator. Keep its
			// complete native database and hash it conservatively as opaque files.
			if pathExists(filepath.Join(path, "CURRENT")) && !strings.Contains(rel, "IndexedDB/") {
				db, err := leveldb.OpenFile(path, &opt.Options{ReadOnly: true, ErrorIfMissing: true})
				if err != nil {
					return err
				}
				it := db.NewIterator(nil, nil)
				for it.Next() {
					fmt.Fprintf(hash, "%s:%x:%x\n", rel, it.Key(), it.Value())
					hasData = true
				}
				err = it.Error()
				it.Release()
				closeErr := db.Close()
				if err != nil {
					return err
				}
				if closeErr != nil {
					return closeErr
				}
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Name() == "LOCK" || entry.Name() == "LOG" || entry.Name() == "LOG.old" {
			return nil
		}
		if strings.HasPrefix(rel, "kv-") {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			var entries []extensionKV
			if err := json.Unmarshal(data, &entries); err != nil {
				return err
			}
			for _, value := range entries {
				if bytes.HasPrefix(value.Key, []byte("META")) {
					continue
				}
				fmt.Fprintf(hash, "%s:%x:%x\n", rel, value.Key, value.Value)
				hasData = true
			}
		} else {
			if err := hashExtensionFile(hash, rel, path); err != nil {
				return err
			}
			if strings.HasPrefix(rel, "profile/") {
				hasData = true
			}
		}
		return nil
	})
	return hex.EncodeToString(hash.Sum(nil)), hasData, err
}

func (a *App) restoreExtensionSnapshotData(snapshot ExtensionSnapshot, userDir, codeDir string) error {
	dir, err := a.extensionSnapshotDir(snapshot.ID)
	if err != nil {
		return err
	}
	for _, item := range extensionOwnedPaths(snapshot.ChromeID) {
		rel := filepath.FromSlash(item.profileRel)
		source := filepath.Join(dir, "profile", "Default", rel)
		target := filepath.Join(userDir, "Default", rel)
		if err := ensureExtensionWritablePath(userDir, filepath.Dir(target)); err != nil {
			return err
		}
		// Do not resolve a target link into the legacy shared store and overwrite it.
		if info, err := os.Lstat(target); err == nil && (info.Mode()&os.ModeSymlink != 0 || isExtensionReparsePoint(target)) {
			if err := removeExtensionProfileDataPath(target); err != nil {
				return err
			}
		}
		if !pathExists(source) {
			if err := removeExtensionProfileDataPath(target); err != nil {
				return err
			}
			continue
		}
		if err := copyExtensionSnapshotReplace(source, target, item.kind); err != nil {
			return err
		}
	}
	for index, kind := range extensionMixedStores {
		if err := ensureExtensionWritablePath(userDir, filepath.Join(userDir, "Default", filepath.FromSlash(kind))); err != nil {
			return err
		}
		data, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("kv-%d.json", index)))
		if err != nil {
			return err
		}
		var entries []extensionKV
		if err := json.Unmarshal(data, &entries); err != nil {
			return err
		}
		if err := writeExtensionKV(filepath.Join(userDir, "Default", filepath.FromSlash(kind)), kind, snapshot.ChromeID, entries); err != nil {
			return err
		}
	}
	for _, name := range []string{"Preferences", "Secure Preferences"} {
		if err := ensureExtensionWritablePath(userDir, filepath.Join(userDir, "Default", name)); err != nil {
			return err
		}
		data, err := os.ReadFile(filepath.Join(dir, name+".json"))
		if err != nil {
			return err
		}
		var entry map[string]json.RawMessage
		if err := json.Unmarshal(data, &entry); err != nil {
			return err
		}
		if codeDir != "" {
			if entry == nil {
				entry = map[string]json.RawMessage{}
			}
			if snapshot.Enabled {
				entry["state"] = json.RawMessage("1")
			} else {
				entry["state"] = json.RawMessage("0")
			}
		}
		if err := mergeExtensionPreference(userDir, name, snapshot.ChromeID, codeDir, entry); err != nil {
			return err
		}
	}
	return nil
}

func copyExtensionSnapshotReplace(source, target string, kind extensionSharedDataKind) error {
	if kind == extensionSharedDataFile {
		return replaceExtensionProfileDataFile(source, target)
	}
	return replaceExtensionProfileDataDir(source, target)
}

func isExtensionReparsePoint(path string) bool {
	resolved, err := filepath.EvalSymlinks(path)
	return err == nil && !sameCleanPath(path, resolved)
}

func extensionCodeDigest(root string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("插件代码快照不能包含符号链接")
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		return hashExtensionFile(h, filepath.ToSlash(rel), path)
	})
	return hex.EncodeToString(h.Sum(nil)), err
}

func hashExtensionFile(h hash.Hash, name, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	_ = binary.Write(h, binary.LittleEndian, uint64(len(name)))
	_, _ = h.Write([]byte(name))
	_ = binary.Write(h, binary.LittleEndian, uint64(info.Size()))
	_, err = io.Copy(h, file)
	return err
}

// User-data roots may themselves be symlinks (common on macOS/Linux). Links
// below that root must never redirect an origin-scoped write into another root.
func ensureExtensionWritablePath(root, target string) error {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("插件写入路径不属于实例目录")
	}
	current := absRoot
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == "." || part == "" {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("插件写入路径包含符号链接：%s", current)
		}
		// EvalSymlinks on Windows also resolves directory junctions.
		parent, err := filepath.EvalSymlinks(filepath.Dir(current))
		if err != nil {
			return err
		}
		resolved, err := filepath.EvalSymlinks(current)
		if err != nil {
			return err
		}
		if !sameCleanPath(resolved, filepath.Join(parent, part)) {
			return fmt.Errorf("插件写入路径包含重定向目录：%s", current)
		}
	}
	return nil
}

package backend

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"trace-browser/backend/internal/browser"
)

const (
	draggedProfileManifestName = "profile.json"
	draggedProfileDataPrefix   = "browser-data/"
	draggedProfileVersion      = 1
	draggedProfileManifestMax  = 1 << 20
	draggedProfilePrefsMax     = 32 << 20
	draggedProfileArchiveMax   = 8 << 30
	draggedProfileDataMax      = 16 << 30
	draggedProfileFileLimit    = 100000
)

type ProfileDragTarget struct {
	GroupID *string `json:"groupId,omitempty"`
	ProxyID *string `json:"proxyId,omitempty"`
	CoreID  *string `json:"coreId,omitempty"`
}

type ProfileDragResult struct {
	ProfileID   string   `json:"profileId"`
	ProfileName string   `json:"profileName"`
	Warnings    []string `json:"warnings,omitempty"`
}

type draggedProfileManifest struct {
	Version       int                  `json:"version"`
	Profile       profileBackupProfile `json:"profile"`
	OmittedFiles  bool                 `json:"omittedFiles,omitempty"`
	OmittedArgs   bool                 `json:"omittedArgs,omitempty"`
	HasExtensions bool                 `json:"hasExtensions,omitempty"`
}

func (a *App) exportDraggedProfile(profileID string, dst io.Writer) error {
	operation := a.profileOperationLock(profileID)
	operation.Lock()
	defer operation.Unlock()
	profile, err := a.getProfileForSnapshot(profileID)
	if err != nil {
		return err
	}
	if profile.Running || a.isProfileRunning(profile.ProfileId) {
		return fmt.Errorf("请先停止源实例再复制")
	}
	if a.browserMgr.ExtensionDAO != nil {
		unlock, err := a.lockExtensionProfile(profile)
		if err != nil {
			return err
		}
		defer unlock()
		if a.isProfileRunning(profile.ProfileId) {
			return fmt.Errorf("请先停止源实例再复制")
		}
	}

	dataPath, err := a.safeProfileUserDataDir(profile)
	if err != nil {
		return err
	}
	manifest := draggedProfileManifest{Version: draggedProfileVersion, Profile: profileBackupProfileFromBrowser(*profile)}
	manifest.Profile.FingerprintIntent, err = a.draggedProfileFingerprintIntent(profile)
	if err != nil {
		return err
	}
	manifest.Profile.UserDataDir = ""
	manifest.Profile.LaunchCode = ""
	manifest.Profile.LaunchArgs, manifest.OmittedArgs = sanitizeDraggedProfileLaunchArgs(manifest.Profile.LaunchArgs)
	if dao := a.browserMgr.ExtensionDAO; dao != nil {
		bindings, err := dao.ListBindingsByProfile(profile.ProfileId)
		if err != nil {
			return fmt.Errorf("查询源实例插件绑定失败: %w", err)
		}
		manifest.HasExtensions = len(bindings) > 0
	}

	writer := zip.NewWriter(dst)
	if err := a.writeDraggedProfileData(writer, dataPath, &manifest); err != nil {
		return err
	}
	manifestBytes, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	if len(manifestBytes) > draggedProfileManifestMax {
		return fmt.Errorf("实例配置过大，无法传输")
	}
	if err := profileBackupZipWriteBytes(writer, draggedProfileManifestName, manifestBytes); err != nil {
		return err
	}
	return writer.Close()
}

func (a *App) draggedProfileFingerprintIntent(profile *BrowserProfile) (browser.FingerprintIntent, error) {
	intent := profile.FingerprintIntent.FingerprintIntent
	if profile.FingerprintRootSeed != "" || browser.ValidateFingerprintIntent(intent) == nil {
		return intent, nil
	}
	legacy, err := a.browserMgr.FingerprintMigrationPreflight(profile.ProfileId)
	if err != nil {
		return browser.FingerprintIntent{}, err
	}
	if legacy.LegacyArgsCount == 0 {
		return browser.NormalizeFingerprintIntent(browser.FingerprintIntent{}), nil
	}
	if legacy.Blocked {
		return browser.FingerprintIntent{}, fmt.Errorf("源实例有待确认的旧指纹设置，请在源实例中完成迁移后再复制")
	}
	return legacy.Intent, nil
}

func (a *App) writeDraggedProfileData(writer *zip.Writer, dataPath string, manifest *draggedProfileManifest) error {
	dataPath, err := filepath.EvalSymlinks(dataPath)
	if os.IsNotExist(err) {
		return nil // An instance that has never started can have no browser directory.
	}
	if err != nil {
		return err
	}
	userDataDir, err := a.browserMgr.ResolveManagedUserDataDir(&BrowserProfile{UserDataDir: "drag-root-check"})
	if err != nil {
		return err
	}
	userDataRoot, err := filepath.EvalSymlinks(filepath.Dir(userDataDir))
	if err != nil {
		return err
	}
	stateRoot, err := filepath.EvalSymlinks(a.appStateRootAbs())
	if err != nil {
		return err
	}
	if !isPathInside(dataPath, userDataRoot) || !isPathInside(dataPath, stateRoot) || backupPathsOverlap(dataPath, filepath.Join(stateRoot, "data", "local-private")) {
		return fmt.Errorf("源实例的数据目录必须位于当前 Trace Browser 的数据目录内")
	}
	root, err := os.OpenRoot(dataPath)
	if err != nil {
		return err
	}
	defer root.Close()
	var totalSize int64
	fileCount := 0
	return fs.WalkDir(root.FS(), ".", func(relative string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || relative == "." {
			return walkErr
		}
		if skipDraggedProfileEntry(relative) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !validDraggedProfilePath(relative) || (!info.IsDir() && !info.Mode().IsRegular()) {
			manifest.OmittedFiles = true
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if info.IsDir() {
			return nil
		}
		fileCount++
		if fileCount > draggedProfileFileLimit || info.Size() > draggedProfileDataMax-totalSize {
			return fmt.Errorf("源实例浏览器数据超出传输大小限制")
		}
		file, err := root.Open(filepath.FromSlash(relative))
		if err != nil {
			return err
		}
		defer file.Close()
		archiveFile, err := writer.Create(draggedProfileDataPrefix + relative)
		if err != nil {
			return err
		}
		written, err := io.Copy(archiveFile, io.LimitReader(file, draggedProfileDataMax-totalSize+1))
		totalSize += written
		if err == nil && totalSize > draggedProfileDataMax {
			return fmt.Errorf("源实例浏览器数据超出传输大小限制")
		}
		return err
	})
}

func (a *App) importDraggedProfile(src io.Reader, target ProfileDragTarget) (ProfileDragResult, error) {
	if a == nil || a.browserMgr == nil {
		return ProfileDragResult{}, fmt.Errorf("浏览器实例服务尚未初始化")
	}
	if err := a.refreshConfigCacheFromDiskIfPresent(); err != nil {
		return ProfileDragResult{}, err
	}
	directoryID := generateUUID()
	destination, err := a.draggedProfileDestination(directoryID)
	if err != nil {
		return ProfileDragResult{}, err
	}
	staging, err := os.MkdirTemp(filepath.Dir(destination), ".profile-drag-*")
	if err != nil {
		return ProfileDragResult{}, err
	}
	defer os.RemoveAll(staging)
	archive, err := receiveDraggedProfileArchive(src, filepath.Join(staging, "package.zip"))
	if err != nil {
		return ProfileDragResult{}, err
	}
	defer archive.Close()
	manifest, err := readDraggedProfileManifest(&archive.Reader)
	if err != nil {
		return ProfileDragResult{}, err
	}
	data := filepath.Join(staging, "data")
	if err := os.Mkdir(data, 0700); err != nil {
		return ProfileDragResult{}, err
	}
	if err := extractDraggedProfileData(&archive.Reader, data); err != nil {
		return ProfileDragResult{}, err
	}
	prefsChanged, err := clearDraggedProfileExtensionPaths(data)
	if err != nil {
		return ProfileDragResult{}, err
	}

	a.maintenanceMu.Lock()
	defer a.maintenanceMu.Unlock()
	if err := a.refreshConfigCacheFromDiskIfPresent(); err != nil {
		return ProfileDragResult{}, err
	}
	currentDestination, err := a.draggedProfileDestination(directoryID)
	if err != nil {
		return ProfileDragResult{}, err
	}
	if currentDestination != destination {
		return ProfileDragResult{}, fmt.Errorf("实例数据目录已更改，请重新拖入源实例")
	}
	input, warnings, err := a.draggedProfileCreateInput(manifest.Profile, target)
	if err != nil {
		return ProfileDragResult{}, err
	}
	input.UserDataDir = directoryID
	if manifest.OmittedFiles {
		warnings = append(warnings, "已跳过链接及其他不适合复制的浏览器文件")
	}
	if manifest.OmittedArgs {
		warnings = append(warnings, "已跳过指向原目录或本机文件的启动参数")
	}
	if manifest.HasExtensions || prefsChanged {
		warnings = append(warnings, "原目录的插件及 Trace Browser 插件绑定需在目标端重新配置")
	}
	if err := os.Rename(data, destination); err != nil {
		return ProfileDragResult{}, err
	}
	profile, err := a.browserMgr.Create(input)
	if err != nil {
		return ProfileDragResult{}, errors.Join(err, os.RemoveAll(destination))
	}
	a.emitProfileDataUpdated()
	a.emitGroupDataUpdated()
	return ProfileDragResult{ProfileID: profile.ProfileId, ProfileName: profile.ProfileName, Warnings: warnings}, nil
}

func (a *App) draggedProfileDestination(directoryID string) (string, error) {
	destination, err := a.browserMgr.ResolveManagedUserDataDir(&BrowserProfile{UserDataDir: directoryID})
	if err != nil {
		return "", err
	}
	root, err := filepath.Abs(filepath.Dir(destination))
	if err != nil {
		return "", err
	}
	stateRoot := a.appStateRootAbs()
	if !backupPathWithin(root, stateRoot) || backupPathsOverlap(filepath.Join(root, directoryID), filepath.Join(stateRoot, "data", "local-private")) {
		return "", fmt.Errorf("目标实例的数据根目录必须位于当前 Trace Browser 的数据目录内")
	}
	relative, err := filepath.Rel(stateRoot, root)
	if err != nil {
		return "", err
	}
	state, err := os.OpenRoot(stateRoot)
	if err != nil {
		return "", err
	}
	defer state.Close()
	if err := state.MkdirAll(relative, 0700); err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	stateRoot, err = filepath.EvalSymlinks(stateRoot)
	if err != nil {
		return "", err
	}
	privateDir := filepath.Join(stateRoot, "data", "local-private")
	destination = filepath.Join(root, directoryID)
	if !backupPathWithin(root, stateRoot) || !isPathInside(destination, root) || backupPathsOverlap(destination, privateDir) {
		return "", fmt.Errorf("目标实例的数据根目录必须位于当前 Trace Browser 的数据目录内")
	}
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		return "", fmt.Errorf("目标实例的数据目录不可用")
	}
	return destination, nil
}

func receiveDraggedProfileArchive(src io.Reader, archivePath string) (*zip.ReadCloser, error) {
	file, err := os.OpenFile(archivePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	length, copyErr := io.Copy(file, io.LimitReader(src, draggedProfileArchiveMax+1))
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return nil, err
	}
	if length > draggedProfileArchiveMax {
		return nil, fmt.Errorf("实例传输文件过大")
	}
	return zip.OpenReader(archivePath)
}

func readDraggedProfileManifest(reader *zip.Reader) (draggedProfileManifest, error) {
	var manifest draggedProfileManifest
	var found bool
	for _, entry := range reader.File {
		if entry.Name != draggedProfileManifestName {
			continue
		}
		if found || !entry.Mode().IsRegular() || entry.UncompressedSize64 > draggedProfileManifestMax {
			return manifest, fmt.Errorf("实例传输清单格式无效")
		}
		found = true
	}
	if !found {
		return manifest, fmt.Errorf("实例传输缺少清单")
	}
	value, err := readProfileBackupZipString(reader, draggedProfileManifestName, draggedProfileManifestMax)
	if err != nil {
		return manifest, err
	}
	if err := json.Unmarshal([]byte(value), &manifest); err != nil {
		return manifest, fmt.Errorf("实例传输清单格式无效: %w", err)
	}
	if manifest.Version != draggedProfileVersion || strings.TrimSpace(manifest.Profile.ProfileName) == "" {
		return manifest, fmt.Errorf("实例传输清单版本或内容无效")
	}
	return manifest, nil
}

func extractDraggedProfileData(reader *zip.Reader, dataDir string) error {
	if len(reader.File) > draggedProfileFileLimit+1 {
		return fmt.Errorf("实例传输包含过多文件")
	}
	root, err := os.OpenRoot(dataDir)
	if err != nil {
		return err
	}
	defer root.Close()
	var size uint64
	seen := make(map[string]struct{}, len(reader.File))
	for _, entry := range reader.File {
		if entry.Name == draggedProfileManifestName {
			continue
		}
		relative, ok := strings.CutPrefix(entry.Name, draggedProfileDataPrefix)
		key := strings.ToLower(relative)
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf("实例传输包含重复的浏览器文件")
		}
		seen[key] = struct{}{}
		if !ok || !validDraggedProfilePath(relative) || !entry.Mode().IsRegular() || skipDraggedProfileEntry(relative) {
			return fmt.Errorf("实例传输包含无效的浏览器数据路径")
		}
		if entry.UncompressedSize64 > draggedProfileDataMax-size {
			return fmt.Errorf("实例传输的浏览器数据过大")
		}
		size += entry.UncompressedSize64
		if err := extractDraggedProfileFile(root, filepath.FromSlash(relative), entry); err != nil {
			return err
		}
	}
	return nil
}

func extractDraggedProfileFile(root *os.Root, relative string, entry *zip.File) error {
	if err := root.MkdirAll(filepath.Dir(relative), 0700); err != nil {
		return err
	}
	source, err := entry.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	file, err := root.OpenFile(relative, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	length, copyErr := io.Copy(file, io.LimitReader(source, int64(entry.UncompressedSize64)+1))
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return err
	}
	if uint64(length) != entry.UncompressedSize64 {
		return fmt.Errorf("实例传输包含损坏的浏览器文件")
	}
	return nil
}

func validDraggedProfilePath(relative string) bool {
	if !fs.ValidPath(relative) || relative == "." || strings.ContainsAny(relative, "\\:\x00") || !filepath.IsLocal(filepath.FromSlash(relative)) {
		return false
	}
	for _, component := range strings.Split(relative, "/") {
		if strings.HasSuffix(component, ".") || strings.HasSuffix(component, " ") {
			return false
		}
	}
	return true
}

func skipDraggedProfileEntry(relative string) bool {
	name := strings.ToLower(path.Base(relative))
	switch name {
	case "singletoncookie", "singletonlock", "singletonsocket", "devtoolsactiveport", "lock", ".lock":
		return true
	}
	if strings.Count(relative, "/") > 1 {
		return false
	}
	switch name {
	case "cache", "code cache", "gpucache", "shadercache", "grshadercache", "dawngraphitecache", "dawnwebgpucache", "crashpad":
		return true
	}
	return false
}

func (a *App) draggedProfileCreateInput(source profileBackupProfile, target ProfileDragTarget) (BrowserProfileInput, []string, error) {
	if target.GroupID != nil {
		source.GroupID = strings.TrimSpace(*target.GroupID)
		if source.GroupID == "__ungrouped__" {
			source.GroupID = ""
		}
		if err := a.validateProfileGroupID(source.GroupID); err != nil {
			return BrowserProfileInput{}, nil, err
		}
	}
	if target.CoreID != nil {
		source.CoreID = strings.TrimSpace(*target.CoreID)
		if source.CoreID != "" {
			core, ok := a.browserMgr.GetCore(source.CoreID)
			if !ok {
				return BrowserProfileInput{}, nil, fmt.Errorf("目标内核不存在")
			}
			source.CoreID = core.CoreId
		}
	}
	if target.ProxyID != nil {
		source.ProxyID = strings.TrimSpace(*target.ProxyID)
		source.ProxyConfig = ""
		source.ProxyRouteID = ""
		source.AutoProxySwitchEnabled = false
		source.AutoProxySwitchGroupName = ""
		source.AutoProxySwitchMode = ""
		source.AutoProxySwitchIntervalM = 0
		source.AutoProxySwitchRotateByGroup = false
		source.AutoProxySwitchFixed = false
		switch source.ProxyID {
		case "__none__":
			source.ProxyID = ""
			source.ProxyConfig = "direct://"
		case "":
		default:
			proxy, ok := a.browserMgr.GetProxyByID(source.ProxyID)
			if !ok || strings.TrimSpace(proxy.ProxyConfig) == "" {
				return BrowserProfileInput{}, nil, fmt.Errorf("目标代理节点不存在或配置不可用")
			}
			source.ProxyID = proxy.ProxyId
		}
	}
	var omitted bool
	source.LaunchArgs, omitted = sanitizeDraggedProfileLaunchArgs(source.LaunchArgs)
	input, warnings := a.profileBackupBuildCreateInput(source, a.profileBackupCoreIDSet(), a.profileBackupProxyIDSet(), a.profileBackupRouteIDSet(), a.profileBackupGroupIDSet(), a.profileBackupUsedProfileNames())
	if omitted {
		warnings = append(warnings, "已跳过指向原目录或本机文件的启动参数")
	}
	return input, warnings, nil
}

var draggedProfileLocalArgument = regexp.MustCompile(`(?i)(^|[=,;\s"'])([a-z]:|[/\\]|\.\.?[/\\])|file:`)

func sanitizeDraggedProfileLaunchArgs(args []string) ([]string, bool) {
	clean := make([]string, 0, len(args))
	omitted := false
	for i := 0; i < len(args); i++ {
		argument := strings.TrimSpace(args[i])
		name, _, valueInline := strings.Cut(strings.ToLower(argument), "=")
		drop := draggedProfileLocalArgument.MatchString(argument)
		switch name {
		case "--user-data-dir", "--profile-directory", "--load-extension", "--disable-extensions-except", "--pack-extension", "--pack-extension-key", "--disk-cache-dir", "--crash-dumps-dir", "--log-file", "--log-net-log", "--trace-config-file", "--trace-startup-file":
			drop = true
		}
		if !valueInline && strings.HasPrefix(name, "--") && i+1 < len(args) && !strings.HasPrefix(strings.TrimSpace(args[i+1]), "-") {
			if drop || draggedProfileLocalArgument.MatchString(args[i+1]) {
				i++
				drop = true
			}
		}
		if drop {
			omitted = true
			continue
		}
		clean = append(clean, argument)
	}
	return clean, omitted
}

// Chromium preferences can point at source-side unpacked extension directories.
// Clear these entries so the copied browser data cannot load external code from A.
func clearDraggedProfileExtensionPaths(dataDir string) (bool, error) {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return false, err
	}
	directories := []string{dataDir}
	for _, entry := range entries {
		if entry.IsDir() {
			directories = append(directories, filepath.Join(dataDir, entry.Name()))
		}
	}
	changed := false
	for _, directory := range directories {
		for _, fileName := range []string{"Preferences", "Secure Preferences"} {
			removed, err := clearDraggedProfileExtensionFile(filepath.Join(directory, fileName))
			if err != nil {
				return false, err
			}
			changed = changed || removed
		}
	}
	return changed, nil
}

func clearDraggedProfileExtensionFile(filePath string) (bool, error) {
	file, err := os.Open(filePath)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	data, readErr := io.ReadAll(io.LimitReader(file, draggedProfilePrefsMax+1))
	if err := errors.Join(readErr, file.Close()); err != nil {
		return false, err
	}
	if len(data) > draggedProfilePrefsMax {
		return false, fmt.Errorf("浏览器偏好文件过大，无法复制")
	}
	var prefs map[string]json.RawMessage
	if err := json.Unmarshal(data, &prefs); err != nil {
		return false, fmt.Errorf("无法读取复制实例的浏览器偏好 %s: %w", filepath.Base(filePath), err)
	}
	if len(prefs["extensions"]) == 0 {
		return false, nil
	}
	var extensions map[string]json.RawMessage
	if err := json.Unmarshal(prefs["extensions"], &extensions); err != nil {
		return false, err
	}
	if len(extensions["settings"]) == 0 {
		return false, nil
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(extensions["settings"], &settings); err != nil {
		return false, err
	}
	changed := false
	for id, raw := range settings {
		var extension struct{ Path string }
		if err := json.Unmarshal(raw, &extension); err != nil {
			return false, err
		}
		if extension.Path == "" || validDraggedProfilePath(strings.ReplaceAll(extension.Path, "\\", "/")) {
			continue
		}
		delete(settings, id)
		changed = true
	}
	if !changed {
		return false, nil
	}
	if extensions["settings"], err = json.Marshal(settings); err != nil {
		return false, err
	}
	if prefs["extensions"], err = json.Marshal(extensions); err != nil {
		return false, err
	}
	data, err = json.Marshal(prefs)
	if err != nil {
		return false, err
	}
	return true, os.WriteFile(filePath, data, 0600)
}

package backend

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func (a *App) rollbackProfileCopy(profile *BrowserProfile, cause error) error {
	if a.browserMgr.ExtensionDAO != nil {
		dao := a.browserMgr.ExtensionDAO
		bindings, err := dao.ListBindingsByProfile(profile.ProfileId)
		cause = errors.Join(cause, err)
		for _, binding := range bindings {
			cause = errors.Join(cause, dao.DeleteBinding(profile.ProfileId, binding.ExtensionId))
		}
		// The directory belongs only to the newly generated profile ID.
		dir := filepath.Join(a.extensionExclusiveRoot(), profile.ProfileId)
		cause = errors.Join(cause, a.removeExtensionExclusiveDir(dir))
	}
	if err := a.deleteProfileWithData(profile.ProfileId); err != nil {
		cause = errors.Join(cause, fmt.Errorf("清理未完成的副本失败: %w", err))
	}
	return cause
}

func (a *App) copyProfileExtensions(sourceID string, target *BrowserProfile) error {
	source, err := a.requireProfile(sourceID)
	if err != nil {
		return err
	}
	sourceDir := a.browserMgr.ResolveUserDataDir(source)
	targetDir := a.browserMgr.ResolveUserDataDir(target)
	ids := map[string]bool{}
	paths := map[string]string{}
	if a.browserMgr.ExtensionDAO != nil {
		dao, err := a.extensionDAO()
		if err != nil {
			return err
		}
		bindings, err := dao.ListBindingsByProfile(sourceID)
		if err != nil {
			return err
		}
		for _, binding := range bindings {
			if isEnabledSharedExtensionBinding(binding) {
				sharedBindings, err := dao.ListBindings(binding.ExtensionId)
				if err != nil {
					return err
				}
				for _, shared := range sharedBindings {
					if isEnabledSharedExtensionBinding(shared) && a.isProfileRunning(shared.ProfileId) {
						return fmt.Errorf("共享插件仍有实例正在运行，请先停止使用该插件的实例后再复制")
					}
				}
			}
			extension, err := dao.Get(binding.ExtensionId)
			if err != nil {
				return err
			}
			sourceChromeID, sourcePath, _, err := a.chromeExtensionIDForProfileBinding(source, binding, extension)
			if err != nil {
				return err
			}
			if err := a.assignExtensionToProfile(dao, extension, target.ProfileId, binding.Mode, binding.Enabled, false); err != nil {
				return err
			}
			targetBindings, err := dao.ListBindingsByProfile(target.ProfileId)
			if err != nil {
				return err
			}
			for _, targetBinding := range targetBindings {
				if targetBinding.ExtensionId != binding.ExtensionId {
					continue
				}
				targetChromeID, targetPath, _, err := a.chromeExtensionIDForProfileBinding(target, targetBinding, extension)
				if err != nil {
					return err
				}
				if targetChromeID != sourceChromeID {
					if normalizeExtensionBindingMode(targetBinding.Mode) != "exclusive" {
						return fmt.Errorf("源实例插件 ID 与共享插件不一致，请先启动源实例确认插件后再复制")
					}
					if err := pinClonedExtensionID(sourcePath, targetPath, sourceChromeID); err != nil {
						return err
					}
				}
				ids[sourceChromeID] = true
				paths[sourceChromeID] = targetPath
			}
		}
	}
	for _, name := range []string{"Preferences", "Secure Preferences"} {
		if err := copyExtensionPreferences(sourceDir, targetDir, name, ids, paths); err != nil {
			return err
		}
	}
	// Include extensions installed directly in Chromium, including disabled ones.
	for _, name := range []string{"Extensions", "Local Extension Settings", "Sync Extension Settings"} {
		entries, err := os.ReadDir(filepath.Join(sourceDir, "Default", name))
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		for _, entry := range entries {
			if id := entry.Name(); isChromeExtensionID(id) {
				ids[id] = true
			}
		}
	}
	copyPath := func(rel string, kind extensionSharedDataKind) error {
		_, err := a.syncExtensionDataPath(sourceDir, targetDir,
			filepath.Join(sourceDir, "Default", filepath.FromSlash(rel)),
			filepath.Join(targetDir, "Default", filepath.FromSlash(rel)), kind, false)
		return err
	}
	if err := copyPath("Extension State", extensionSharedDataDir); err != nil {
		return err
	}
	for sourceChromeID := range ids {
		items := sharedExtensionDataPaths(sourceChromeID)
		for _, rel := range []string{
			"Extensions/" + sourceChromeID,
			"IndexedDB/chrome-extension_" + sourceChromeID + "_0.indexeddb.blob",
			"Storage/ext/" + sourceChromeID,
			"Storage/ext/chrome-extension_" + sourceChromeID,
			"Storage/ext/chrome-extension_" + sourceChromeID + "_0",
		} {
			items = append(items, extensionSharedDataPath{profileRel: rel, kind: extensionSharedDataDir})
		}
		// ponytail: mixed-origin Local/Session Storage and workers need origin-level export to exclude website state.
		for _, item := range items {
			if err := copyPath(item.profileRel, item.kind); err != nil {
				return fmt.Errorf("复制插件数据 %s 失败: %w", item.profileRel, err)
			}
		}
	}
	return nil
}

func copyExtensionPreferences(sourceDir, targetDir, name string, ids map[string]bool, paths map[string]string) error {
	path, _, exists, err := resolveExtensionDataSyncSource(filepath.Join(sourceDir, "Default", name), []string{sourceDir})
	if err != nil || !exists {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("解析插件配置 %s 失败: %w", name, err)
	}
	if len(root["extensions"]) == 0 {
		return nil
	}
	var extensions map[string]json.RawMessage
	if err := json.Unmarshal(root["extensions"], &extensions); err != nil {
		return err
	}
	var settings map[string]map[string]json.RawMessage
	if raw := extensions["settings"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &settings); err != nil {
			return err
		}
	}
	for id, setting := range settings {
		if !isChromeExtensionID(id) || setting == nil {
			delete(settings, id)
			continue
		}
		ids[id] = true
		var path string
		if err := json.Unmarshal(setting["path"], &path); len(setting["path"]) > 0 && err != nil {
			return err
		}
		if paths[id] != "" {
			path = paths[id]
		} else if filepath.IsAbs(path) && isPathInside(path, sourceDir) {
			rel, err := filepath.Rel(sourceDir, path)
			if err != nil {
				return err
			}
			path = filepath.Join(targetDir, rel)
		}
		if path != "" {
			setting["path"], _ = json.Marshal(path)
		}
	}
	if settings != nil {
		extensions["settings"], err = json.Marshal(settings)
		if err != nil {
			return err
		}
	}
	// Keep extension permissions/user-script settings; omit browser identity and site settings.
	data, err = json.Marshal(map[string]interface{}{"extensions": extensions})
	if err != nil {
		return err
	}
	dir := filepath.Join(targetDir, "Default")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, name), data, 0600)
}

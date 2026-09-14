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
	if a.browserMgr.ExtensionDAO == nil {
		return nil
	}
	if err := a.migrateIndependentExtensionBindings(source); err != nil {
		return err
	}
	return a.cloneIndependentProfileExtensions(source, target)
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

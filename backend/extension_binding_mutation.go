package backend

import (
	"fmt"
	"path/filepath"
	"sort"
	"trace-browser/backend/internal/browser"
)

func (a *App) lockStoppedExtensionProfiles(bindings []browser.ExtensionBinding) (func(), error) {
	ids := []string{}
	for _, binding := range bindings {
		ids = append(ids, binding.ProfileId)
	}
	ids = normalizeStringList(ids)
	sort.Strings(ids)
	unlocks := []func(){}
	release := func() {
		for i := len(unlocks) - 1; i >= 0; i-- {
			unlocks[i]()
		}
	}
	for _, id := range ids {
		lock := a.profileOperationLock(id)
		lock.Lock()
		unlocks = append(unlocks, lock.Unlock)
		profile, err := a.requireProfile(id)
		if err != nil {
			// Old databases can contain bindings whose profile was already deleted.
			state, _, stateErr := readExtensionRecord[ExtensionProfileState](a, "profile", id)
			if stateErr != nil {
				release()
				return nil, stateErr
			}
			if state.Session != nil && state.Session.PID > 0 && isProcessAlive(state.Session.PID) {
				release()
				return nil, fmt.Errorf("已删除实例仍有浏览器进程使用插件，请先关闭")
			}
			continue
		}
		unlock, err := a.lockExtensionProfile(profile)
		if err != nil {
			release()
			return nil, err
		}
		unlocks = append(unlocks, unlock)
		if err := a.ensureProfileExtensionDataIdle(id); err != nil {
			release()
			return nil, err
		}
		if err := a.recoverExtensionInitialization(profile); err != nil {
			release()
			return nil, err
		}
	}
	return release, nil
}

func (a *App) removeProfileExtensionBinding(profileID, extensionID string) error {
	lock := a.profileOperationLock(profileID)
	lock.Lock()
	defer lock.Unlock()
	profile, err := a.requireProfile(profileID)
	if err != nil {
		return err
	}
	unlock, err := a.lockExtensionProfile(profile)
	if err != nil {
		return err
	}
	defer unlock()
	if err := a.ensureProfileExtensionDataIdle(profileID); err != nil {
		return err
	}
	if err := a.publishStoppedExtensionSession(profile); err != nil {
		return err
	}
	if err := a.recoverExtensionInitialization(profile); err != nil {
		return err
	}
	if err := a.migrateIndependentExtensionBindings(profile); err != nil {
		return err
	}
	dao, err := a.extensionDAO()
	if err != nil {
		return err
	}
	bindings, err := dao.ListBindingsByProfile(profileID)
	if err != nil {
		return err
	}
	for _, binding := range bindings {
		if binding.ExtensionId != extensionID {
			continue
		}
		if err := dao.DeleteBinding(profileID, extensionID); err != nil {
			return err
		}
		if err := a.removeExtensionExclusiveDir(binding.ExclusiveDir); err != nil {
			return err
		}
		break
	}
	if err := updateExtensionRecord[ExtensionProfileState](a, "profile", profileID, func(state *ExtensionProfileState) error { delete(state.Origins, extensionID); return nil }); err != nil {
		return err
	}
	return a.invalidateExtensionInitialization(profileID)
}

func (a *App) ensureExtensionPlanStillMatches(profile *browser.Profile, plan ExtensionInitPlan) error {
	dao, err := a.extensionDAO()
	if err != nil {
		return err
	}
	bindings, err := dao.ListBindingsByProfile(profile.ProfileId)
	if err != nil {
		return err
	}
	for _, item := range plan.Items {
		if item.BeforeSnapshotID == "" || item.Decision == "skip" {
			continue
		}
		before, err := a.loadExtensionSnapshot(item.BeforeSnapshotID)
		if err != nil {
			return err
		}
		extension, err := dao.Get(item.ExtensionID)
		if err != nil {
			return err
		}
		code := item.BeforeCodeDir
		if item.DataOnly {
			dir, err := a.extensionSnapshotDir(item.BeforeSnapshotID)
			if err != nil {
				return err
			}
			code = filepath.Join(dir, "code")
		}
		enabled := before.Enabled
		for _, binding := range bindings {
			if binding.ExtensionId == item.ExistingExtensionID {
				candidate, err := dao.Get(binding.ExtensionId)
				if err != nil {
					return err
				}
				code, err = a.extensionDirForBinding(binding, candidate)
				if err != nil {
					return err
				}
				enabled = binding.Enabled
				break
			}
		}
		if code == "" {
			if err := a.invalidateExtensionInitialization(profile.ProfileId); err != nil {
				return err
			}
			return fmt.Errorf("extension-initialization-pending:%s：插件绑定已变化，请重新选择", profile.ProfileId)
		}
		actual, err := a.exportExtensionSnapshotFromDirectory(profile, extension, enabled, before.ChromeID, code, before.GroupID, before.ParentID, "")
		if err != nil {
			return err
		}
		if actual.Digest != before.Digest || actual.CodeDigest != before.CodeDigest || actual.Enabled != before.Enabled {
			if err := a.invalidateExtensionInitialization(profile.ProfileId); err != nil {
				return err
			}
			return fmt.Errorf("extension-initialization-pending:%s：实例插件数据已变化，请重新选择", profile.ProfileId)
		}
	}
	return nil
}

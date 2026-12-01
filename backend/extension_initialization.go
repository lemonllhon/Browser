package backend

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"trace-browser/backend/internal/browser"
)

// The journal is persisted before touching any instance files. A crash or a
// concurrent group move restores the previous datasets before another launch.
type extensionInitializationJournal struct {
	ID                string
	Plan              ExtensionInitPlan
	Bindings          []browser.ExtensionBinding
	Before            map[string]string
	InstalledDirs     []string
	AdditionalBefore  map[string]string
	PreferenceEntries map[string]map[string]json.RawMessage
}

func (journal *extensionInitializationJournal) backupPreferences(userDir, chromeID string) error {
	if journal.PreferenceEntries == nil {
		journal.PreferenceEntries = map[string]map[string]json.RawMessage{}
	}
	if _, ok := journal.PreferenceEntries[chromeID]; ok {
		return nil
	}
	entries := map[string]json.RawMessage{}
	for _, name := range []string{"Preferences", "Secure Preferences"} {
		entry, err := readExtensionPreferenceEntry(userDir, name, chromeID)
		if err != nil {
			return err
		}
		entries[name] = entry
	}
	journal.PreferenceEntries[chromeID] = entries
	return nil
}

func (a *App) installExtensionSnapshot(profile *browser.Profile, snapshot ExtensionSnapshot, enabled bool) (string, error) {
	dir := filepath.Join(a.extensionExclusiveRoot(), profile.ProfileId, snapshot.ExtensionID+"-"+uuid.NewString())
	return a.installExtensionSnapshotAt(profile, snapshot, enabled, dir)
}

func (a *App) installExtensionSnapshotAt(profile *browser.Profile, snapshot ExtensionSnapshot, enabled bool, dir string) (string, error) {
	userDataDir, err := a.browserMgr.ResolveManagedUserDataDir(profile)
	if err != nil {
		return "", err
	}
	snapshot.Enabled = enabled
	root, err := a.extensionSnapshotDir(snapshot.ID)
	if err != nil {
		return "", err
	}
	dir, err = a.safeExtensionExclusiveDir(dir)
	if err != nil {
		return "", err
	}
	if err := copyExtensionSnapshotPath(filepath.Join(root, "code"), dir, []string{root}); err != nil {
		return "", err
	}
	if err := a.restoreExtensionSnapshotData(snapshot, userDataDir, dir); err != nil {
		return dir, err
	}
	dao, err := a.extensionDAO()
	if err != nil {
		return dir, err
	}
	err = dao.UpsertBinding(browser.ExtensionBinding{ProfileId: profile.ProfileId, ExtensionId: snapshot.ExtensionID, Mode: "independent", Enabled: enabled, ExclusiveDir: dir, UpdatedAt: extensionNow()})
	return dir, err
}

func (a *App) recoverExtensionInitialization(profile *browser.Profile) error {
	state, _, err := readExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId)
	if err != nil || state.JournalID == "" {
		return err
	}
	journal, _, err := readExtensionRecord[extensionInitializationJournal](a, "journal", state.JournalID)
	if err != nil {
		return err
	}
	if journal.ID == "" {
		return fmt.Errorf("插件恢复日志丢失，请保留实例数据并联系维护者")
	}
	userDataDir, err := a.browserMgr.ResolveManagedUserDataDir(profile)
	if err != nil {
		return err
	}
	dao, err := a.extensionDAO()
	if err != nil {
		return err
	}
	for _, item := range journal.Plan.Items {
		if journal.Before[item.ExtensionID] == "" {
			continue
		}
		if snapshotID := journal.Before[item.ExtensionID]; snapshotID != "" {
			snapshot, err := a.loadExtensionSnapshot(snapshotID)
			if err != nil {
				return err
			}
			codeDir := item.BeforeCodeDir
			for _, binding := range journal.Bindings {
				if binding.ExtensionId == item.ExistingExtensionID {
					extension, err := dao.Get(binding.ExtensionId)
					if err != nil {
						return err
					}
					codeDir, err = a.extensionDirForBinding(binding, extension)
					if err != nil {
						return err
					}
					break
				}
			}
			if err := a.restoreExtensionSnapshotData(snapshot, userDataDir, codeDir); err != nil {
				return err
			}
		}
		if err := dao.DeleteBinding(profile.ProfileId, item.ExtensionID); err != nil {
			return err
		}
	}
	for _, binding := range journal.Bindings {
		if err := dao.UpsertBinding(binding); err != nil {
			return err
		}
	}
	for _, snapshotID := range journal.AdditionalBefore {
		snapshot, err := a.loadExtensionSnapshot(snapshotID)
		if err != nil {
			return err
		}
		if err := a.restoreExtensionSnapshotData(snapshot, userDataDir, ""); err != nil {
			return err
		}
	}
	for chromeID, entries := range journal.PreferenceEntries {
		for name, entry := range entries {
			if err := replaceExtensionPreferenceEntry(userDataDir, name, chromeID, entry); err != nil {
				return err
			}
		}
	}
	for _, dir := range journal.InstalledDirs {
		if err := a.removeExtensionExclusiveDir(dir); err != nil {
			return err
		}
	}
	if err := updateExtensionRecord[ExtensionInitPlan](a, "plan", journal.Plan.ID, func(plan *ExtensionInitPlan) error { plan.Frozen = false; return nil }); err != nil {
		return err
	}
	return updateExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId, func(current *ExtensionProfileState) error {
		if current.JournalID == journal.ID {
			current.JournalID = ""
			if current.GroupRevision == journal.Plan.GroupRevision {
				current.Status = "pending"
				current.PlanID = journal.Plan.ID
			}
		}
		return nil
	})
}

func (a *App) applyPendingExtensionInitialization(profile *browser.Profile) (err error) {
	if err = a.recoverExtensionInitialization(profile); err != nil {
		return err
	}
	state, _, err := readExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId)
	if err != nil || !state.Pending {
		return err
	}
	// Metadata is authoritative even after an interrupted move in another window.
	if state.GroupID != profile.GroupId {
		return fmt.Errorf("分组正在更新，请稍后重试")
	}
	userDataDir, err := a.browserMgr.ResolveManagedUserDataDir(profile)
	if err != nil {
		return err
	}
	plan, err := a.buildProfileExtensionPlan(profile, state)
	if err != nil {
		return err
	}
	if plan.Status == "needs-confirmation" {
		return fmt.Errorf("extension-initialization-pending:%s：请先选择同名插件的数据来源", profile.ProfileId)
	}
	if err := a.ensureExtensionPlanStillMatches(profile, plan); err != nil {
		return err
	}
	if err := updateExtensionRecord[ExtensionInitPlan](a, "plan", plan.ID, func(current *ExtensionInitPlan) error {
		if current.Status != "ready" {
			return fmt.Errorf("插件选择已变化，请重试")
		}
		current.Frozen = true
		plan = *current
		return nil
	}); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = updateExtensionRecord[ExtensionInitPlan](a, "plan", plan.ID, func(current *ExtensionInitPlan) error { current.Frozen = false; return nil })
		}
	}()
	dao, err := a.extensionDAO()
	if err != nil {
		return err
	}
	bindings, err := dao.ListBindingsByProfile(profile.ProfileId)
	if err != nil {
		return err
	}
	journal := extensionInitializationJournal{ID: uuid.NewString(), Plan: plan, Bindings: bindings, Before: map[string]string{}, AdditionalBefore: map[string]string{}}
	selectedChromeIDs := map[string]bool{}
	for _, item := range plan.Items {
		if item.Decision == "keep" || item.Decision == "skip" {
			continue
		}
		snapshotID := item.SnapshotID
		if item.Decision == "restore" {
			snapshotID = item.RestoreSnapshotID
		}
		snapshot, err := a.loadExtensionSnapshot(snapshotID)
		if err != nil {
			return err
		}
		if selectedChromeIDs[snapshot.ChromeID] {
			return fmt.Errorf("所选来源包含重复插件 ID，请重新选择插件数据来源")
		}
		selectedChromeIDs[snapshot.ChromeID] = true
		for _, binding := range bindings {
			if binding.ExtensionId == item.ExistingExtensionID {
				continue
			}
			extension, err := dao.Get(binding.ExtensionId)
			if err != nil {
				return err
			}
			id, _, _, err := a.chromeExtensionIDForProfileBinding(profile, binding, extension)
			if err != nil {
				return err
			}
			if id == snapshot.ChromeID {
				return fmt.Errorf("插件 %s 的目标 ID 已被另一条实例插件绑定使用，请先处理重复绑定后刷新计划", item.Name)
			}
		}
		beforeID := item.BeforeSnapshotID
		if beforeID == "" {
			extension, err := dao.Get(item.ExtensionID)
			if err != nil {
				return err
			}
			source, err := a.extensionSnapshotDir(snapshot.ID)
			if err != nil {
				return err
			}
			before, err := a.exportExtensionSnapshotFromDirectory(profile, extension, false, snapshot.ChromeID, filepath.Join(source, "code"), state.AppliedGroupID, "", extensionNow())
			if err != nil {
				return err
			}
			beforeID = before.ID
		}
		journal.Before[item.ExtensionID] = beforeID
		before, err := a.loadExtensionSnapshot(beforeID)
		if err != nil {
			return err
		}
		if before.ChromeID != snapshot.ChromeID {
			// A legacy copy can switch origins. Back up the destination's existing
			// data too: restoring only the old origin would leave a partial import.
			extension, err := dao.Get(item.ExtensionID)
			if err != nil {
				return err
			}
			source, err := a.extensionSnapshotDir(snapshot.ID)
			if err != nil {
				return err
			}
			targetBefore, err := a.exportExtensionSnapshotFromDirectory(profile, extension, false, snapshot.ChromeID, filepath.Join(source, "code"), state.AppliedGroupID, "", extensionNow())
			if err != nil {
				return err
			}
			journal.AdditionalBefore[snapshot.ChromeID] = targetBefore.ID
		}
		for _, id := range []string{before.ChromeID, snapshot.ChromeID} {
			if err := journal.backupPreferences(userDataDir, id); err != nil {
				return err
			}
		}
		journal.InstalledDirs = append(journal.InstalledDirs, filepath.Join(a.extensionExclusiveRoot(), profile.ProfileId, item.ExtensionID+"-"+journal.ID))
	}
	if err = putExtensionRecord(a, "journal", journal.ID, journal); err != nil {
		return err
	}
	if err = updateExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId, func(current *ExtensionProfileState) error {
		if current.GroupRevision != state.GroupRevision || current.PlanID != plan.ID {
			return fmt.Errorf("分组已变化，请重新处理插件")
		}
		current.JournalID = journal.ID
		return nil
	}); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, a.recoverExtensionInitialization(profile))
		}
	}()
	origins := state.Origins
	if origins == nil {
		origins = map[string]ExtensionProfileOrigin{}
	}
	retiredChromeIDs := state.RetiredChromeIDs
	if retiredChromeIDs == nil {
		retiredChromeIDs = map[string]bool{}
	}
	for _, item := range plan.Items {
		if item.Decision == "skip" {
			continue
		}
		previous := origins[item.ExistingExtensionID]
		if item.Decision == "keep" {
			if item.BeforeSnapshotID != "" {
				before, err := a.loadExtensionSnapshot(item.BeforeSnapshotID)
				if err != nil {
					return err
				}
				previous.ChromeID = before.ChromeID
				previous.Digest = before.Digest
				previous.CodeDigest = before.CodeDigest
				if previous.SnapshotID == "" {
					previous.SnapshotID = before.ID
				}
			}
			previous.Publish = previous.GroupID == plan.GroupID
			if item.Status == "identical" {
				previous.GroupID = plan.GroupID
				previous.SnapshotID = item.SnapshotID
				previous.Publish = true
			}
			origins[item.ExistingExtensionID] = previous
			continue
		}
		snapshotID := item.SnapshotID
		if item.Decision == "restore" {
			snapshotID = item.RestoreSnapshotID
		}
		snapshot, loadErr := a.loadExtensionSnapshot(snapshotID)
		if loadErr != nil {
			return loadErr
		}
		enabled := snapshot.Enabled
		beforeChromeID := ""
		if item.BeforeSnapshotID != "" {
			before, err := a.loadExtensionSnapshot(item.BeforeSnapshotID)
			if err != nil {
				return err
			}
			enabled = before.Enabled
			beforeChromeID = before.ChromeID
		}
		// Restored history can belong to the previous manager ID for the same Chrome ID.
		snapshot.ExtensionID = item.ExtensionID
		if _, err = a.installExtensionSnapshotAt(profile, snapshot, enabled, filepath.Join(a.extensionExclusiveRoot(), profile.ProfileId, item.ExtensionID+"-"+journal.ID)); err != nil {
			return err
		}
		if beforeChromeID != "" && beforeChromeID != snapshot.ChromeID {
			// Keep the previous origin's data and package for history/rollback,
			// but remove its registration so Chromium runs only the chosen copy.
			for _, name := range []string{"Preferences", "Secure Preferences"} {
				if err = replaceExtensionPreferenceEntry(userDataDir, name, beforeChromeID, nil); err != nil {
					return err
				}
			}
			retiredChromeIDs[beforeChromeID] = true
		}
		delete(retiredChromeIDs, snapshot.ChromeID)
		if item.ExistingExtensionID != "" && item.ExistingExtensionID != item.ExtensionID {
			if err = dao.DeleteBinding(profile.ProfileId, item.ExistingExtensionID); err != nil {
				return err
			}
			delete(origins, item.ExistingExtensionID)
		}
		history := previous.History
		if history == nil {
			history = map[string]string{}
		}
		if item.BeforeSnapshotID != "" {
			history[previous.GroupID] = item.BeforeSnapshotID
		}
		origins[item.ExtensionID] = ExtensionProfileOrigin{GroupID: plan.GroupID, SnapshotID: snapshot.ID, ChromeID: snapshot.ChromeID, Digest: snapshot.Digest, CodeDigest: snapshot.CodeDigest, Publish: true, History: history}
	}
	err = updateExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId, func(current *ExtensionProfileState) error {
		if current.GroupRevision != state.GroupRevision || current.PlanID != plan.ID {
			return fmt.Errorf("分组已变化，本次插件修改已撤回")
		}
		current.Origins = origins
		current.RetiredChromeIDs = retiredChromeIDs
		current.AppliedGroupID = plan.GroupID
		current.Pending = false
		current.Status = "initialized"
		current.Error = ""
		current.JournalID = ""
		return nil
	})
	return err
}

// Legacy shared links are detached once, preserving the instance's selected
// enabled state and real Chrome ID. New launches never create writable links.
func (a *App) migrateIndependentExtensionBindings(profile *browser.Profile) error {
	userDataDir, err := a.browserMgr.ResolveManagedUserDataDir(profile)
	if err != nil {
		return err
	}
	dao, err := a.extensionDAO()
	if err != nil {
		return err
	}
	bindings, err := dao.ListBindingsByProfile(profile.ProfileId)
	if err != nil {
		return err
	}
	for _, binding := range bindings {
		if binding.Mode == "independent" {
			continue
		}
		extension, err := dao.Get(binding.ExtensionId)
		if err != nil {
			return err
		}
		if binding.Mode == "shared" {
			all, err := dao.ListBindings(binding.ExtensionId)
			if err != nil {
				return err
			}
			for _, other := range all {
				if other.ProfileId != profile.ProfileId && other.Mode == "shared" && a.isProfileRunning(other.ProfileId) {
					return fmt.Errorf("旧共享插件 %s 仍被运行中的实例使用，请关闭相关实例完成一次性迁移", extension.Name)
				}
			}
		}
		id, code, _, err := a.chromeExtensionIDForProfileBinding(profile, binding, extension)
		if err != nil {
			return err
		}
		if err := a.materializeSharedExtensionDataBinding(userDataDir, binding, extension); err != nil {
			return err
		}
		dir := filepath.Join(a.extensionExclusiveRoot(), profile.ProfileId, binding.ExtensionId+"-local")
		if err := copyExtensionSnapshotPath(code, dir, []string{code}); err != nil {
			return err
		}
		if err := pinClonedExtensionID(code, dir, id); err != nil {
			return err
		}
		binding.Mode = "independent"
		binding.ExclusiveDir = dir
		binding.UpdatedAt = extensionNow()
		if err := dao.UpsertBinding(binding); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) BrowserExtensionApplyPending(profileID string) error {
	profile, err := a.requireStoppedProfileForExtensionSync(profileID, "实例")
	if err != nil {
		return err
	}
	lock := a.profileOperationLock(profileID)
	lock.Lock()
	defer lock.Unlock()
	unlock, err := a.lockExtensionProfile(profile)
	if err != nil {
		return err
	}
	defer unlock()
	if a.isProfileRunning(profileID) {
		return fmt.Errorf("实例正在运行，请关闭后处理插件")
	}
	if err := a.publishStoppedExtensionSession(profile); err != nil {
		return err
	}
	if err := a.migrateIndependentExtensionBindings(profile); err != nil {
		return err
	}
	if err := a.applyPendingExtensionInitialization(profile); err != nil {
		return err
	}
	a.emitBrowserExtensionsUpdated()
	a.emitProfileDataUpdated()
	return nil
}

// Clear a selected extension only; preserve all other extension and site origins.
func (a *App) emptyExtensionSnapshot(profile *browser.Profile, extension *browser.Extension, id, code string) (ExtensionSnapshot, error) {
	root := a.extensionTempRootReady()
	dir, err := os.MkdirTemp(root, "empty-")
	if err != nil {
		return ExtensionSnapshot{}, err
	}
	defer os.RemoveAll(dir)
	return a.exportExtensionSnapshotFromDirectory(&browser.Profile{UserDataDir: dir}, extension, true, id, code, profile.GroupId, "", "")
}

package backend

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/google/uuid"
	"trace-browser/backend/internal/browser"
)

func (a *App) BrowserExtensionGroups(extensionID string) ([]string, error) {
	s, err := a.extensionLifecycleStore()
	if err != nil {
		return nil, err
	}
	records, err := s.List("group")
	if err != nil {
		return nil, err
	}
	out := []string{}
	for id, raw := range records {
		var group ExtensionGroupState
		if err := json.Unmarshal(raw, &group); err != nil {
			return nil, err
		}
		if slices.Contains(group.ExtensionIDs, extensionID) {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (a *App) BrowserExtensionSetGroups(extensionID string, groupIDs []string) error {
	dao, err := a.extensionDAO()
	if err != nil {
		return err
	}
	extension, err := dao.Get(extensionID)
	if err != nil {
		return err
	}
	groups := normalizeStringList(groupIDs)
	for _, id := range groups {
		if err := a.validateProfileGroupID(id); err != nil {
			return err
		}
	}
	existing, err := a.BrowserExtensionGroups(extensionID)
	if err != nil {
		return err
	}
	for _, id := range normalizeStringList(append(existing, groups...)) {
		err = updateExtensionRecord[ExtensionGroupState](a, "group", id, func(group *ExtensionGroupState) error {
			group.GroupID = id
			group.ExtensionIDs = slices.DeleteFunc(group.ExtensionIDs, func(value string) bool { return value == extensionID })
			if slices.Contains(groups, id) {
				group.ExtensionIDs = append(group.ExtensionIDs, extensionID)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	// Old global automation must never re-enable or rebind instances on launch.
	if extension.AutoBindEnabled {
		if err := dao.SetAutoBind(extensionID, false, extension.AutoBindMode); err != nil {
			return err
		}
	}
	a.emitBrowserExtensionsUpdated()
	a.emitGroupDataUpdated()
	return nil
}

func (a *App) groupExtensionPlan(groupID string) (ExtensionInitPlan, error) {
	plan := ExtensionInitPlan{ID: uuid.NewString(), GroupID: groupID, CreatedAt: extensionNow(), Status: "ready", Items: []ExtensionPlanItem{}}
	plan.GroupName = a.extensionGroupName(groupID)
	if groupID == "" {
		return plan, nil
	}
	if err := a.validateProfileGroupID(groupID); err != nil {
		return plan, err
	}
	group, _, err := readExtensionRecord[ExtensionGroupState](a, "group", groupID)
	if err != nil {
		return plan, err
	}
	dao, err := a.extensionDAO()
	if err != nil {
		return plan, err
	}
	for _, extensionID := range group.ExtensionIDs {
		extension, err := dao.Get(extensionID)
		if err != nil {
			return plan, fmt.Errorf("分组插件 %s 已不可用: %w", extensionID, err)
		}
		var snapshot ExtensionSnapshot
		if snapshotID := group.Heads[extensionID]; snapshotID != "" {
			snapshot, err = a.latestValidExtensionSnapshot(snapshotID)
			if err != nil {
				return plan, err
			}
			if snapshot.ID == "" {
				return plan, fmt.Errorf("插件数据版本不存在: %s", snapshotID)
			}
		} else {
			codeDir, err := a.extensionContentDir(extension)
			if err != nil {
				return plan, err
			}
			chromeID, err := chromeExtensionIDForDirectory(codeDir)
			if err != nil {
				return plan, err
			}
			// A private empty directory gives every first member a real, pinned package
			// without manufacturing a historical data source.
			emptyDir, err := os.MkdirTemp(a.extensionTempRootReady(), "empty-")
			if err != nil {
				return plan, err
			}
			empty := &browser.Profile{UserDataDir: emptyDir}
			snapshot, err = a.exportExtensionSnapshotFromDirectory(empty, extension, true, chromeID, codeDir, groupID, "", "")
			_ = os.RemoveAll(emptyDir)
			if err != nil {
				return plan, err
			}
		}
		status := "available"
		if snapshot.ProfileID == "" {
			status = "no-source"
		}
		if group.Heads[extensionID] != "" && snapshot.ID != group.Heads[extensionID] {
			status = "fallback-source"
		}
		plan.Items = append(plan.Items, ExtensionPlanItem{ExtensionID: extensionID, Name: snapshot.Name, Version: snapshot.Version, ChromeID: snapshot.ChromeID, SnapshotID: snapshot.ID, SourceProfileID: snapshot.ProfileID, SourceProfileName: snapshot.ProfileName, ClosedAt: snapshot.ClosedAt, HasData: snapshot.HasData, Status: status, Decision: "use-group", SourceConflict: len(group.Conflicts[extensionID]) > 0})
	}
	seen := map[string]bool{}
	for _, item := range plan.Items {
		if seen[item.ChromeID] {
			return plan, fmt.Errorf("分组包含重复真实 ID 的插件：%s，请保留一个代码来源", item.Name)
		}
		seen[item.ChromeID] = true
	}
	return plan, nil
}

func (a *App) extensionTempRootReady() string {
	path := a.extensionTempRoot()
	_ = os.MkdirAll(path, 0700)
	return path
}

func (a *App) BrowserExtensionPrepareGroupPlan(groupID string) (ExtensionInitPlan, error) {
	if err := a.refreshClosedGroupExtensionSources(groupID); err != nil {
		return ExtensionInitPlan{}, err
	}
	plan, err := a.groupExtensionPlan(groupID)
	if err != nil {
		return plan, err
	}
	err = putExtensionRecord(a, "plan", plan.ID, plan)
	return plan, err
}

func (a *App) queueGroupExtensionInitialization(profileID, oldGroupID, groupID string, sync bool, templateID string) error {
	if a.browserMgr == nil || a.browserMgr.ExtensionDAO == nil {
		return nil
	}
	if !sync {
		templateID = ""
	}
	if templateID != "" {
		plan, _, err := readExtensionRecord[ExtensionInitPlan](a, "plan", templateID)
		if err != nil {
			return err
		}
		if plan.ID == "" || plan.ProfileID != "" || plan.GroupID != groupID {
			return fmt.Errorf("插件来源计划无效或分组不一致")
		}
	}
	if templateID != "" {
		if err := updateExtensionRecord[ExtensionInitPlan](a, "plan", templateID, func(plan *ExtensionInitPlan) error { plan.Frozen = true; return nil }); err != nil {
			return err
		}
	}
	return updateExtensionRecord[ExtensionProfileState](a, "profile", profileID, func(state *ExtensionProfileState) error {
		if state.Origins == nil {
			state.Origins = map[string]ExtensionProfileOrigin{}
		}
		if state.GroupRevision == 0 {
			state.AppliedGroupID = oldGroupID
		}
		state.GroupID = groupID
		state.GroupRevision++
		state.PlanID = templateID
		state.Error = ""
		state.Pending = sync && groupID != ""
		// An unapplied A → B → A move must not replace A's current dataset.
		if oldGroupID != groupID && state.AppliedGroupID == groupID {
			state.Pending = false
			state.PlanID = ""
		}
		state.Status = "not-requested"
		if state.Pending {
			state.Status = "pending"
		}
		return nil
	})
}

func (a *App) buildProfileExtensionPlan(profile *browser.Profile, state ExtensionProfileState) (ExtensionInitPlan, error) {
	var plan ExtensionInitPlan
	var err error
	if state.PlanID != "" {
		plan, _, err = readExtensionRecord[ExtensionInitPlan](a, "plan", state.PlanID)
		if err != nil {
			return plan, err
		}
		if plan.ID == "" {
			return plan, fmt.Errorf("插件初始化计划不存在")
		}
		if plan.GroupID != state.GroupID {
			return plan, fmt.Errorf("插件初始化计划与当前分组不一致")
		}
		if plan.ProfileID == profile.ProfileId && plan.GroupRevision == state.GroupRevision {
			return plan, nil
		}
	} else {
		plan, err = a.groupExtensionPlan(state.GroupID)
		if err != nil {
			return plan, err
		}
	}
	plan.ID = uuid.NewString()
	plan.ProfileID = profile.ProfileId
	plan.ProfileName = profile.ProfileName
	plan.GroupName = a.extensionGroupName(state.GroupID)
	plan.GroupRevision = state.GroupRevision
	plan.Frozen = false
	plan.Status = "ready"
	dao, err := a.extensionDAO()
	if err != nil {
		return plan, err
	}
	bindings, err := dao.ListBindingsByProfile(profile.ProfileId)
	if err != nil {
		return plan, err
	}
	manual, err := a.discoverProfileExtensions(profile)
	if err != nil {
		return plan, err
	}
	for index := range plan.Items {
		item := &plan.Items[index]
		if item.Decision == "skip" {
			continue
		}
		if _, err := dao.Get(item.ExtensionID); err != nil {
			item.Status = "unavailable"
			item.Decision = "skip"
			continue
		}
		for _, binding := range bindings {
			extension, err := dao.Get(binding.ExtensionId)
			if err != nil {
				return plan, err
			}
			chromeID, _, _, err := a.chromeExtensionIDForProfileBinding(profile, binding, extension)
			if err != nil {
				return plan, err
			}
			if binding.ExtensionId != item.ExtensionID && chromeID != item.ChromeID {
				continue
			}
			// Legacy keyless copies of one library entry have path-derived IDs.
			// Switching to a group snapshot changes the active origin; it is a
			// data-source decision, not evidence that the snapshot is corrupt.
			origin := state.Origins[binding.ExtensionId]
			before, err := a.exportExtensionSnapshot(profile, extension, binding, origin.GroupID, origin.SnapshotID, extensionNow())
			if err != nil {
				return plan, err
			}
			item.ExistingExtensionID = binding.ExtensionId
			item.BeforeSnapshotID = before.ID
			item.CurrentGroupID = origin.GroupID
			item.RestoreSnapshotID = origin.History[state.GroupID]
			target, _, err := readExtensionRecord[ExtensionSnapshot](a, "snapshot", item.SnapshotID)
			if err != nil {
				return plan, err
			}
			if before.Digest == target.Digest && before.ChromeID == target.ChromeID && before.CodeDigest == target.CodeDigest {
				item.Status = "identical"
				item.Decision = "keep"
			} else if !before.HasData && before.ChromeID == target.ChromeID {
				item.Status = "empty-current"
			} else {
				markExtensionPlanConflict(&plan, item)
			}
			break
		}
		if item.ExistingExtensionID == "" {
			for _, entry := range manual {
				if entry.ChromeID != item.ChromeID {
					continue
				}
				extension, err := dao.Get(item.ExtensionID)
				if err != nil {
					return plan, err
				}
				before, err := a.exportExtensionSnapshotFromDirectory(profile, extension, entry.Enabled, entry.ChromeID, entry.CodeDir, state.AppliedGroupID, "", extensionNow())
				if err != nil {
					return plan, err
				}
				item.ExistingExtensionID = item.ExtensionID
				item.BeforeSnapshotID = before.ID
				item.BeforeCodeDir = entry.CodeDir
				item.CurrentGroupID = state.AppliedGroupID
				markExtensionPlanConflict(&plan, item)
				break
			}
		}
	}
	// Unbinding a plugin deliberately retains its data. Treat those residual
	// origins as conflicts too, even when no package remains installed.
	for i := range plan.Items {
		item := &plan.Items[i]
		if item.ExistingExtensionID != "" || item.Decision == "skip" {
			continue
		}
		extension, err := dao.Get(item.ExtensionID)
		if err != nil {
			return plan, err
		}
		sourceDir, err := a.extensionSnapshotDir(item.SnapshotID)
		if err != nil {
			return plan, err
		}
		before, err := a.exportExtensionSnapshotFromDirectory(profile, extension, false, item.ChromeID, filepath.Join(sourceDir, "code"), state.AppliedGroupID, "", "")
		if err != nil {
			return plan, err
		}
		if before.HasData {
			item.ExistingExtensionID = item.ExtensionID
			item.BeforeSnapshotID = before.ID
			item.CurrentGroupID = state.AppliedGroupID
			item.DataOnly = true
			markExtensionPlanConflict(&plan, item)
		}
	}
	for i := range plan.Items {
		plan.Items[i].CurrentGroupName = a.extensionGroupName(plan.Items[i].CurrentGroupID)
	}
	if err := putExtensionRecord(a, "plan", plan.ID, plan); err != nil {
		return plan, err
	}
	err = updateExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId, func(current *ExtensionProfileState) error {
		if current.GroupRevision != state.GroupRevision {
			return fmt.Errorf("分组已变化，请刷新插件计划")
		}
		current.PlanID = plan.ID
		current.Status = plan.Status
		return nil
	})
	return plan, err
}

func markExtensionPlanConflict(plan *ExtensionInitPlan, item *ExtensionPlanItem) {
	item.Status = "conflict"
	if item.DecisionConfirmed && (item.Decision == "keep" || item.Decision == "use-group" || (item.Decision == "restore" && item.RestoreSnapshotID != "")) {
		return
	}
	item.Decision = ""
	plan.Status = "needs-confirmation"
}

func (a *App) BrowserExtensionPendingPlan(profileID string) (ExtensionInitPlan, error) {
	profile, err := a.requireProfile(profileID)
	if err != nil {
		return ExtensionInitPlan{}, err
	}
	state, _, err := readExtensionRecord[ExtensionProfileState](a, "profile", profileID)
	if err != nil {
		return ExtensionInitPlan{}, err
	}
	if !state.Pending {
		return ExtensionInitPlan{ProfileID: profileID, GroupID: profile.GroupId, Status: state.Status, Items: []ExtensionPlanItem{}}, nil
	}
	if a.isProfileRunning(profileID) {
		return ExtensionInitPlan{ProfileID: profileID, GroupID: state.GroupID, Status: "waiting-stop", Items: []ExtensionPlanItem{}}, nil
	}
	lock := a.profileOperationLock(profileID)
	lock.Lock()
	defer lock.Unlock()
	unlock, err := a.lockExtensionProfile(profile)
	if err != nil {
		return ExtensionInitPlan{}, err
	}
	defer unlock()
	if a.isProfileRunning(profileID) {
		return ExtensionInitPlan{}, fmt.Errorf("实例已启动，请停止后处理插件数据")
	}
	if err := a.recoverExtensionInitialization(profile); err != nil {
		return ExtensionInitPlan{}, err
	}
	if err := a.publishStoppedExtensionSession(profile); err != nil {
		return ExtensionInitPlan{}, err
	}
	if err := a.migrateIndependentExtensionBindings(profile); err != nil {
		return ExtensionInitPlan{}, err
	}
	state, _, err = readExtensionRecord[ExtensionProfileState](a, "profile", profileID)
	if err != nil {
		return ExtensionInitPlan{}, err
	}
	return a.buildProfileExtensionPlan(profile, state)
}

func (a *App) initializeCreatedProfileExtensions(profile *browser.Profile, input BrowserProfileInput) error {
	if a.browserMgr.ExtensionDAO == nil {
		return nil
	}
	state, rev, err := readExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId)
	if err != nil {
		return err
	}
	if rev > 0 && (state.GroupRevision > 0 || state.Status == "initialized") {
		return nil
	}
	planID := input.ExtensionPlanID
	if input.SyncGroupExtensions && input.GroupId != "" && planID == "" {
		plan, err := a.BrowserExtensionPrepareGroupPlan(input.GroupId)
		if err != nil {
			return fmt.Errorf("配置已创建，插件来源准备失败：%w", err)
		}
		planID = plan.ID
	}
	return a.queueGroupExtensionInitialization(profile.ProfileId, "", profile.GroupId, input.SyncGroupExtensions, planID)
}

func (a *App) BrowserExtensionResolvePlan(planID string, decisions map[string]string) error {
	plan, _, err := readExtensionRecord[ExtensionInitPlan](a, "plan", planID)
	if err != nil {
		return err
	}
	if plan.ID == "" {
		return fmt.Errorf("插件计划不存在")
	}
	if plan.ProfileID != "" {
		state, _, err := readExtensionRecord[ExtensionProfileState](a, "profile", plan.ProfileID)
		if err != nil {
			return err
		}
		if state.GroupRevision != plan.GroupRevision || state.PlanID != planID {
			return fmt.Errorf("分组或插件计划已变化，请刷新")
		}
	}
	return updateExtensionRecord[ExtensionInitPlan](a, "plan", planID, func(current *ExtensionInitPlan) error {
		if current.Frozen {
			return fmt.Errorf("此插件来源计划已被使用，请重新生成预览")
		}
		current.Status = "ready"
		for index := range current.Items {
			item := &current.Items[index]
			if decision, ok := decisions[item.ExtensionID]; ok {
				switch decision {
				case "keep", "skip", "use-group":
					item.Decision = decision
				case "restore":
					if item.RestoreSnapshotID == "" {
						return fmt.Errorf("没有可恢复的分组数据")
					}
					item.Decision = decision
				default:
					return fmt.Errorf("无效的插件冲突选择")
				}
				item.DecisionConfirmed = true
			}
			if item.Status == "unavailable" && item.Decision != "skip" {
				return fmt.Errorf("插件已被删除，只能跳过此项")
			}
			if item.Status == "conflict" && item.Decision == "" {
				current.Status = "needs-confirmation"
			}
		}
		return nil
	})
}

func (a *App) BrowserExtensionScheduleProfiles(profileIDs []string, groupID string, sync bool) error {
	for _, id := range normalizeStringList(profileIDs) {
		profile, err := a.requireProfile(id)
		if err != nil {
			return err
		}
		if profile.GroupId != groupID {
			return fmt.Errorf("实例分组已变化，请刷新")
		}
	}
	for _, id := range normalizeStringList(profileIDs) {
		profile, err := a.requireProfile(id)
		if err != nil {
			return err
		}
		if profile.GroupId != groupID {
			return fmt.Errorf("实例分组已变化，请刷新")
		}
		if err := a.queueGroupExtensionInitialization(id, groupID, groupID, sync, ""); err != nil {
			return err
		}
	}
	a.emitBrowserExtensionsUpdated()
	a.emitProfileDataUpdated()
	return nil
}

func (a *App) removeExtensionGroupAllocations(extensionID string) error {
	groups, err := a.BrowserExtensionGroups(extensionID)
	if err != nil {
		return err
	}
	for _, id := range groups {
		if err := updateExtensionRecord[ExtensionGroupState](a, "group", id, func(group *ExtensionGroupState) error {
			group.ExtensionIDs = slices.DeleteFunc(group.ExtensionIDs, func(value string) bool { return value == extensionID })
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) loadExtensionSnapshot(id string) (ExtensionSnapshot, error) {
	snapshot, _, err := readExtensionRecord[ExtensionSnapshot](a, "snapshot", id)
	if err != nil {
		return snapshot, err
	}
	if snapshot.ID == "" {
		return snapshot, fmt.Errorf("插件数据版本不存在: %s", id)
	}
	dir, err := a.extensionSnapshotDir(id)
	if err != nil {
		return snapshot, err
	}
	actual, err := chromeExtensionIDForDirectory(filepath.Join(dir, "code"))
	if err != nil {
		return snapshot, err
	}
	if actual != snapshot.ChromeID {
		return snapshot, fmt.Errorf("插件代码身份校验失败")
	}
	codeDigest, err := extensionCodeDigest(filepath.Join(dir, "code"))
	if err != nil {
		return snapshot, err
	}
	if snapshot.CodeDigest != "" && codeDigest != snapshot.CodeDigest {
		return snapshot, fmt.Errorf("插件代码版本已损坏，请重新采集")
	}
	digest, _, err := extensionSnapshotDigest(dir)
	if err != nil {
		return snapshot, err
	}
	if digest != snapshot.Digest {
		return snapshot, fmt.Errorf("插件数据版本校验失败，请重新采集")
	}
	return snapshot, nil
}

func (a *App) publishGroupExtensionSnapshot(snapshot ExtensionSnapshot) error {
	return updateExtensionRecord[ExtensionGroupState](a, "group", snapshot.GroupID, func(group *ExtensionGroupState) error {
		if !slices.Contains(group.ExtensionIDs, snapshot.ExtensionID) {
			return nil
		}
		if group.Heads == nil {
			group.Heads = map[string]string{}
		}
		if group.Conflicts == nil {
			group.Conflicts = map[string][]string{}
		}
		headID := group.Heads[snapshot.ExtensionID]
		if headID != "" {
			head, _, err := readExtensionRecord[ExtensionSnapshot](a, "snapshot", headID)
			if err != nil {
				return err
			}
			if head.Digest == snapshot.Digest && head.CodeDigest == snapshot.CodeDigest {
				return nil
			}
			if snapshot.ParentID != headID {
				if !slices.Contains(group.Conflicts[snapshot.ExtensionID], snapshot.ID) {
					group.Conflicts[snapshot.ExtensionID] = append(group.Conflicts[snapshot.ExtensionID], snapshot.ID)
				}
				return nil
			}
		}
		group.Heads[snapshot.ExtensionID] = snapshot.ID
		return nil
	})
}

func (a *App) BrowserExtensionSelectGroupSnapshot(groupID, extensionID, snapshotID string) error {
	snapshot, err := a.loadExtensionSnapshot(snapshotID)
	if err != nil {
		return err
	}
	if snapshot.GroupID != groupID || snapshot.ExtensionID != extensionID {
		return fmt.Errorf("插件数据版本不属于所选分组")
	}
	err = updateExtensionRecord[ExtensionGroupState](a, "group", groupID, func(group *ExtensionGroupState) error {
		if !slices.Contains(group.ExtensionIDs, extensionID) {
			return fmt.Errorf("该插件未分配到分组")
		}
		if group.Heads == nil {
			group.Heads = map[string]string{}
		}
		group.Heads[extensionID] = snapshotID
		delete(group.Conflicts, extensionID)
		return nil
	})
	if err == nil {
		a.emitBrowserExtensionsUpdated()
	}
	return err
}

func (a *App) BrowserExtensionCaptureGroupSource(profileID, extensionID, groupID string) error {
	profile, err := a.requireStoppedProfileForExtensionSync(profileID, "来源实例")
	if err != nil {
		return err
	}
	if profile.GroupId != groupID {
		return fmt.Errorf("来源实例不属于所选分组")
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
		return fmt.Errorf("来源实例正在运行")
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
	extension, err := dao.Get(extensionID)
	if err != nil {
		return err
	}
	bindings, err := dao.ListBindingsByProfile(profileID)
	if err != nil {
		return err
	}
	var binding browser.ExtensionBinding
	for _, candidate := range bindings {
		if candidate.ExtensionId == extensionID {
			binding = candidate
			break
		}
	}
	if binding.ExtensionId == "" {
		return fmt.Errorf("来源实例未绑定此插件，请先绑定或从实例收录")
	}
	group, _, err := readExtensionRecord[ExtensionGroupState](a, "group", groupID)
	if err != nil {
		return err
	}
	if !slices.Contains(group.ExtensionIDs, extensionID) {
		return fmt.Errorf("请先将插件分配到当前分组")
	}
	snapshot, err := a.exportExtensionSnapshot(profile, extension, binding, groupID, group.Heads[extensionID], extensionNow())
	if err != nil {
		return err
	}
	if err := a.BrowserExtensionSelectGroupSnapshot(groupID, extensionID, snapshot.ID); err != nil {
		return err
	}
	if err := updateExtensionRecord[ExtensionProfileState](a, "profile", profileID, func(state *ExtensionProfileState) error {
		if state.Origins == nil {
			state.Origins = map[string]ExtensionProfileOrigin{}
		}
		state.Origins[extensionID] = ExtensionProfileOrigin{GroupID: groupID, SnapshotID: snapshot.ID, ChromeID: snapshot.ChromeID, Digest: snapshot.Digest, CodeDigest: snapshot.CodeDigest, Publish: true}
		return nil
	}); err != nil {
		return err
	}
	return a.invalidateExtensionInitialization(profileID)
}

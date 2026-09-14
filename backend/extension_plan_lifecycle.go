package backend

import (
	"fmt"
	"github.com/google/uuid"
)

func (a *App) extensionGroupName(id string) string {
	if id == "" {
		return "本实例数据"
	}
	if a.browserMgr.GroupDAO != nil {
		if group, err := a.browserMgr.GroupDAO.GetById(id); err == nil && group != nil {
			return group.GroupName
		}
	}
	return "原分组（已删除）"
}

func (a *App) latestValidExtensionSnapshot(id string) (ExtensionSnapshot, error) {
	visited := map[string]bool{}
	for id != "" && !visited[id] {
		visited[id] = true
		if snapshot, err := a.loadExtensionSnapshot(id); err == nil {
			return snapshot, nil
		}
		metadata, _, err := readExtensionRecord[ExtensionSnapshot](a, "snapshot", id)
		if err != nil {
			return ExtensionSnapshot{}, err
		}
		id = metadata.ParentID
	}
	return ExtensionSnapshot{}, fmt.Errorf("插件来源及其历史版本不可用，请从已停止的实例重新采集")
}

// Resolve interrupted close publications when the application is reopened.
// Plans only use completed snapshots, never files from a running Chromium.
func (a *App) refreshClosedGroupExtensionSources(groupID string) error {
	if groupID == "" || a.browserMgr == nil || a.browserMgr.ExtensionDAO == nil {
		return nil
	}
	for _, profile := range a.browserMgr.List() {
		state, _, err := readExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId)
		if err != nil {
			return err
		}
		if state.Session == nil || state.Session.GroupID != groupID || state.Session.Published || state.Session.PID == 0 || isProcessAlive(state.Session.PID) {
			continue
		}
		if a.isProfileRunning(profile.ProfileId) {
			continue
		}
		lock := a.profileOperationLock(profile.ProfileId)
		lock.Lock()
		unlock, err := a.lockExtensionProfile(&profile)
		if err == nil {
			if !a.isProfileRunning(profile.ProfileId) {
				err = a.publishStoppedExtensionSession(&profile)
			}
			unlock()
		}
		lock.Unlock()
		if err != nil {
			return fmt.Errorf("读取已关闭实例 %s 的插件数据失败：%w", profile.ProfileName, err)
		}
	}
	return nil
}

// Local binding/source edits invalidate only conflict decisions. Keep the
// original immutable source versions so a batch never changes sources on retry.
func (a *App) invalidateExtensionInitialization(profileID string) error {
	state, _, err := readExtensionRecord[ExtensionProfileState](a, "profile", profileID)
	if err != nil || !state.Pending {
		return err
	}
	planID := ""
	if state.PlanID != "" {
		plan, _, err := readExtensionRecord[ExtensionInitPlan](a, "plan", state.PlanID)
		if err != nil {
			return err
		}
		if plan.ID != "" {
			plan.ID = uuid.NewString()
			plan.ProfileID = ""
			plan.GroupRevision = 0
			plan.Frozen = true
			plan.Status = "ready"
			for i := range plan.Items {
				item := &plan.Items[i]
				item.DecisionConfirmed = false
				item.ExistingExtensionID = ""
				item.BeforeSnapshotID = ""
				item.BeforeCodeDir = ""
				item.DataOnly = false
				item.CurrentGroupID = ""
				item.RestoreSnapshotID = ""
				item.Status = "available"
				if item.SourceProfileID == "" {
					item.Status = "no-source"
				}
				if item.Decision != "skip" {
					item.Decision = "use-group"
				}
			}
			if err := putExtensionRecord(a, "plan", plan.ID, plan); err != nil {
				return err
			}
			planID = plan.ID
		}
	}
	return updateExtensionRecord[ExtensionProfileState](a, "profile", profileID, func(current *ExtensionProfileState) error {
		if current.GroupRevision != state.GroupRevision {
			return fmt.Errorf("分组已变化，请刷新插件计划")
		}
		current.GroupRevision++
		current.PlanID = planID
		current.Status = "pending"
		return nil
	})
}

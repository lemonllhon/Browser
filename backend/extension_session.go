package backend

import (
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/logger"
)

const (
	extensionSessionExitWait         = 5 * time.Second
	extensionSessionExitPollInterval = 100 * time.Millisecond
)

// Called with the profile operation/file locks held, before starting Chromium.
func (a *App) prepareExtensionSession(profile *browser.Profile) error {
	if a.browserMgr.ExtensionDAO == nil {
		return nil
	}
	if err := a.waitForStoppedExtensionSessionProcess(profile); err != nil {
		return err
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
	state, _, err := readExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId)
	if err != nil {
		return err
	}
	group, _, err := readExtensionRecord[ExtensionGroupState](a, "group", profile.GroupId)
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
	origins := map[string]ExtensionProfileOrigin{}
	for _, binding := range bindings {
		if !slices.Contains(group.ExtensionIDs, binding.ExtensionId) {
			continue
		}
		origin, known := state.Origins[binding.ExtensionId]
		if known {
			origins[binding.ExtensionId] = origin
			continue
		}
		extension, err := dao.Get(binding.ExtensionId)
		if err != nil {
			return err
		}
		baseline, err := a.exportExtensionSnapshot(profile, extension, binding, profile.GroupId, group.Heads[binding.ExtensionId], "")
		if err != nil {
			return err
		}
		publish := group.Heads[binding.ExtensionId] == ""
		if !publish {
			head, err := a.loadExtensionSnapshot(group.Heads[binding.ExtensionId])
			if err != nil {
				return err
			}
			publish = head.Digest == baseline.Digest && head.ChromeID == baseline.ChromeID
		}
		origins[binding.ExtensionId] = ExtensionProfileOrigin{GroupID: profile.GroupId, SnapshotID: group.Heads[binding.ExtensionId], ChromeID: baseline.ChromeID, Digest: baseline.Digest, CodeDigest: baseline.CodeDigest, Publish: publish}
	}
	return updateExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId, func(current *ExtensionProfileState) error {
		if current.GroupRevision != state.GroupRevision || current.Pending {
			return fmt.Errorf("分组已变化，请重新启动以处理最新插件计划")
		}
		current.Session = &ExtensionSession{ID: uuid.NewString(), GroupID: profile.GroupId, StartedAt: extensionNow(), Origins: origins}
		return nil
	})
}

// waitForStoppedExtensionSessionProcess absorbs the short shutdown race between
// Chromium closing its debug port and the process releasing its profile files.
// The caller still gets the existing safety error when the process remains alive:
// plugin data must never be read while Chromium may still be writing it.
func (a *App) waitForStoppedExtensionSessionProcess(profile *browser.Profile) error {
	state, _, err := readExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId)
	if err != nil {
		return err
	}
	session := state.Session
	if session == nil || session.Published || session.PID <= 0 || !isProcessAlive(session.PID) {
		return nil
	}

	log := logger.New("Extension")
	log.Info("浏览器进程仍在退出，等待后自动继续插件数据处理",
		logger.F("profile_id", profile.ProfileId),
		logger.F("pid", session.PID),
		logger.F("timeout_ms", extensionSessionExitWait.Milliseconds()),
	)
	if waitForExtensionSessionProcessExit(session.PID, extensionSessionExitWait, extensionSessionExitPollInterval, isProcessAlive) {
		log.Info("浏览器进程已完全退出，继续插件数据处理",
			logger.F("profile_id", profile.ProfileId),
			logger.F("pid", session.PID),
		)
		return nil
	}

	log.Warn("等待浏览器进程退出超时，停止插件数据处理",
		logger.F("profile_id", profile.ProfileId),
		logger.F("pid", session.PID),
		logger.F("timeout_ms", extensionSessionExitWait.Milliseconds()),
	)
	return fmt.Errorf("浏览器进程尚未完全退出，请稍后重试插件数据处理")
}

func waitForExtensionSessionProcessExit(pid int, timeout time.Duration, pollInterval time.Duration, processAlive func(int) bool) bool {
	if pid <= 0 || processAlive == nil {
		return true
	}
	if pollInterval <= 0 {
		pollInterval = extensionSessionExitPollInterval
	}

	deadline := time.Now().Add(timeout)
	for processAlive(pid) {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return false
		}
		if remaining < pollInterval {
			time.Sleep(remaining)
		} else {
			time.Sleep(pollInterval)
		}
	}
	return true
}

// These two hooks must not acquire Manager.Mutex: the caller already holds it.
func (a *App) recordExtensionSessionStarted(profile *browser.Profile) {
	if a.browserMgr.ExtensionDAO == nil {
		return
	}
	err := updateExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId, func(state *ExtensionProfileState) error {
		if state.Session != nil && !state.Session.Published && state.Session.StoppedAt == "" {
			state.Session.PID = profile.Pid
			state.LastStartAt = state.Session.StartedAt
		}
		return nil
	})
	if err != nil {
		logger.New("Extension").Error("保存插件启动记录失败", logger.F("error", err))
	}
}

func (a *App) recordExtensionSessionStopped(profile *browser.Profile) {
	if a.browserMgr.ExtensionDAO == nil {
		return
	}
	err := updateExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId, func(state *ExtensionProfileState) error {
		if state.Session != nil && !state.Session.Published && state.Session.StoppedAt == "" {
			state.Session.StoppedAt = extensionNow()
			state.LastStopAt = state.Session.StoppedAt
		}
		return nil
	})
	if err != nil {
		logger.New("Extension").Error("保存插件关闭记录失败", logger.F("error", err))
	}
}

func (a *App) publishStoppedExtensionSession(profile *browser.Profile) error {
	if a.browserMgr.ExtensionDAO == nil {
		return nil
	}
	state, _, err := readExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId)
	if err != nil {
		return err
	}
	session := state.Session
	if session == nil || session.Published {
		return nil
	}
	if session.PID > 0 && isProcessAlive(session.PID) {
		return fmt.Errorf("浏览器进程尚未完全退出，请稍后重试插件数据处理")
	}
	if session.PID == 0 {
		return nil
	} // A failed launch must not publish a fabricated close.
	if session.StoppedAt == "" {
		session.StoppedAt = extensionNow()
	}
	dao, err := a.extensionDAO()
	if err != nil {
		return err
	}
	bindings, err := dao.ListBindingsByProfile(profile.ProfileId)
	if err != nil {
		return err
	}
	updated := map[string]ExtensionProfileOrigin{}
	for _, binding := range bindings {
		origin, ok := session.Origins[binding.ExtensionId]
		if !ok || !origin.Publish || origin.GroupID != session.GroupID {
			continue
		}
		extension, err := dao.Get(binding.ExtensionId)
		if err != nil {
			return err
		}
		snapshot, err := a.exportExtensionSnapshot(profile, extension, binding, session.GroupID, origin.SnapshotID, session.StoppedAt)
		if err != nil {
			return err
		}
		// No-change closes never advance a head and cannot roll back a newer writer.
		group, _, err := readExtensionRecord[ExtensionGroupState](a, "group", session.GroupID)
		if err != nil {
			return err
		}
		if snapshot.Digest != origin.Digest || snapshot.CodeDigest != origin.CodeDigest || group.Heads[binding.ExtensionId] == "" {
			if err := a.publishGroupExtensionSnapshot(snapshot); err != nil {
				return err
			}
			origin.SnapshotID = snapshot.ID
			origin.Digest = snapshot.Digest
			origin.CodeDigest = snapshot.CodeDigest
		}
		// Convergent writers share the selected head as their next base, even
		// when their equivalent snapshot did not need a new group revision.
		latest, _, err := readExtensionRecord[ExtensionGroupState](a, "group", session.GroupID)
		if err != nil {
			return err
		}
		if headID := latest.Heads[binding.ExtensionId]; headID != "" {
			head, _, err := readExtensionRecord[ExtensionSnapshot](a, "snapshot", headID)
			if err != nil {
				return err
			}
			if head.Digest == snapshot.Digest && head.CodeDigest == snapshot.CodeDigest {
				origin.SnapshotID = head.ID
			}
		}
		if origin.History == nil {
			origin.History = map[string]string{}
		}
		origin.History[session.GroupID] = snapshot.ID
		updated[binding.ExtensionId] = origin
	}
	err = updateExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId, func(current *ExtensionProfileState) error {
		if current.Session == nil || current.Session.ID != session.ID {
			return fmt.Errorf("实例已开启新会话，旧会话发布已停止")
		}
		current.Session.Published = true
		current.Session.StoppedAt = session.StoppedAt
		current.LastStopAt = session.StoppedAt
		if current.Origins == nil {
			current.Origins = map[string]ExtensionProfileOrigin{}
		}
		for id, origin := range updated {
			current.Origins[id] = origin
		}
		return nil
	})
	if err == nil {
		a.emitBrowserExtensionsUpdated()
	}
	return err
}

func (a *App) scheduleExtensionSnapshotAfterStop(profileID string) {
	if a == nil || a.browserMgr == nil || a.browserMgr.ExtensionDAO == nil {
		return
	}
	go func() {
		// A CDP close acknowledgement can precede actual process exit.
		for attempt := 0; attempt < 30; attempt++ {
			time.Sleep(time.Second)
			state, _, err := readExtensionRecord[ExtensionProfileState](a, "profile", profileID)
			if err != nil {
				return
			}
			if state.Session == nil || state.Session.Published {
				return
			}
			if state.Session.PID > 0 && isProcessAlive(state.Session.PID) {
				continue
			}
			lock := a.profileOperationLock(profileID)
			lock.Lock()
			profile, err := a.requireProfile(profileID)
			if err == nil && !a.isProfileRunning(profileID) {
				var unlock func()
				unlock, err = a.lockExtensionProfile(profile)
				if err == nil {
					err = a.publishStoppedExtensionSession(profile)
					unlock()
				}
			}
			lock.Unlock()
			if err != nil {
				logger.New("Extension").Error("发布分组插件数据失败", logger.F("profile_id", profileID), logger.F("error", err))
				_ = updateExtensionRecord[ExtensionProfileState](a, "profile", profileID, func(s *ExtensionProfileState) error { s.Error = err.Error(); return nil })
			}
			return
		}
	}()
}

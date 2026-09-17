package backend

import (
	"fmt"
	"strings"
	"time"
)

const windowSyncFollowerQueueLimit = 256

type windowSyncFollowerTask struct {
	sessionID   string
	epoch       uint64
	item        WindowSyncCandidate
	event       *windowSyncEvent
	tabs        []windowSyncTarget
	activeIndex int
	tabKey      string
}

// Each browser has one FIFO for input and tab mutations. Network I/O never
// holds the global dispatch lock, so a slow follower cannot stall healthy ones.
type windowSyncFollower struct {
	pending     []windowSyncFollowerTask
	running     bool
	reset       bool
	retire      bool
	lastTabs    string
	pendingTabs map[string]bool
	// Owned only by the worker; retained while idle to release on pause/stop.
	pressed map[string]windowSyncFollowerTask
}

func (a *App) enqueueWindowSyncFollower(task windowSyncFollowerTask) {
	a.windowSyncMu.Lock()
	if !a.windowSyncFollowerAllowedLocked(task, false) {
		a.windowSyncMu.Unlock()
		return
	}
	task.epoch = a.windowSyncInputEpoch
	key := fmt.Sprintf("%s:%d", task.item.ProfileId, task.item.DebugPort)
	a.windowSyncFollowerMu.Lock()
	if a.windowSyncFollowers == nil {
		a.windowSyncFollowers = make(map[string]*windowSyncFollower)
	}
	follower := a.windowSyncFollowers[key]
	if follower == nil {
		follower = &windowSyncFollower{pressed: make(map[string]windowSyncFollowerTask)}
		a.windowSyncFollowers[key] = follower
	}
	duplicate := task.tabKey != "" && (follower.lastTabs == task.tabKey || follower.pendingTabs[task.tabKey])
	overflow := !duplicate && len(follower.pending) >= windowSyncFollowerQueueLimit
	if !duplicate && !overflow {
		follower.pending = append(follower.pending, task)
		follower.retire = false
		if task.tabKey != "" {
			if follower.pendingTabs == nil {
				follower.pendingTabs = make(map[string]bool)
			}
			follower.pendingTabs[task.tabKey] = true
		}
		if !follower.running {
			follower.running = true
			go a.runWindowSyncFollower(key, follower)
		}
	}
	a.windowSyncFollowerMu.Unlock()
	a.windowSyncMu.Unlock()
	if overflow {
		a.pauseWindowSyncBacklog(task)
	}
}

// Caller holds windowSyncMu. Pause, stop and setting changes invalidate queued
// work before a quick resume can accidentally replay old clicks or text.
func (a *App) resetWindowSyncFollowersLocked() {
	a.windowSyncInputEpoch++
	a.windowSyncFollowerMu.Lock()
	defer a.windowSyncFollowerMu.Unlock()
	for key, follower := range a.windowSyncFollowers {
		follower.pending = nil
		follower.pendingTabs = nil
		follower.lastTabs = ""
		follower.reset, follower.retire = true, true
		if !follower.running {
			follower.running = true
			go a.runWindowSyncFollower(key, follower)
		}
	}
}

func (a *App) windowSyncFollowerAllowedLocked(task windowSyncFollowerTask, checkEpoch bool) bool {
	state := a.windowSyncState
	if state == nil || !state.Active || state.Paused || state.SessionId != task.sessionID || (checkEpoch && task.epoch != a.windowSyncInputEpoch) {
		return false
	}
	item := findWindowSyncWindow(state.Windows, task.item.ProfileId)
	if item == nil || item.Master || item.DebugPort != task.item.DebugPort || !windowSyncCandidateControllable(*item) {
		return false
	}
	if task.event != nil && (task.event.Type == "keyDown" || task.event.Type == "keyUp" || task.event.Type == "input") {
		return state.SyncKeyboard
	}
	return state.SyncMouse
}

func (a *App) windowSyncFollowerAllowed(task windowSyncFollowerTask) bool {
	a.windowSyncMu.Lock()
	defer a.windowSyncMu.Unlock()
	return a.windowSyncFollowerAllowedLocked(task, true)
}

func (a *App) runWindowSyncFollower(key string, follower *windowSyncFollower) {
	for {
		a.windowSyncFollowerMu.Lock()
		if follower.reset {
			follower.reset = false
			a.windowSyncFollowerMu.Unlock()
			for pressedKey, task := range follower.pressed {
				event := *task.event
				event.Modifiers = 0
				if event.Type == "mouseDown" {
					event.Type, event.Buttons = "mouseUp", 0
				} else {
					event.Type, event.Text = "keyUp", ""
				}
				// Best effort release only; never replay a press after cancellation.
				_ = dispatchWindowSyncEvent(task.item.DebugPort, event)
				delete(follower.pressed, pressedKey)
			}
			continue
		}
		if len(follower.pending) == 0 {
			follower.running = false
			if follower.retire {
				delete(a.windowSyncFollowers, key)
			}
			a.windowSyncFollowerMu.Unlock()
			return
		}
		task := follower.pending[0]
		follower.pending[0] = windowSyncFollowerTask{}
		follower.pending = follower.pending[1:]
		previousTabs := follower.lastTabs
		a.windowSyncFollowerMu.Unlock()
		if !a.windowSyncFollowerAllowed(task) {
			continue
		}
		var err error
		if task.event != nil {
			event := *task.event
			if a.windowSyncDispatchInCooldown(task.item.DebugPort) && event.Type != "mouseUp" && event.Type != "keyUp" {
				continue
			}
			err = dispatchWindowSyncEvent(task.item.DebugPort, event)
			code := event.Code
			if code == "" {
				code = strings.ToLower(event.Key)
			}
			pressedKey := fmt.Sprintf("%d:%s:%s", event.TargetIndex, event.Button, code)
			switch event.Type {
			case "mouseDown", "keyDown":
				follower.pressed[pressedKey] = task // A failed response may still have applied the press.
			case "mouseUp", "keyUp":
				if err == nil {
					delete(follower.pressed, pressedKey)
				}
			}
			if err == nil {
				a.windowSyncDispatchTotal.Add(1)
			}
		} else {
			if windowSyncTabSetStateTopologyKey(previousTabs) == windowSyncTabSetStateTopologyKey(task.tabKey) {
				err = syncWindowSyncActiveTabToControlled(task.item.DebugPort, task.activeIndex)
				if err != nil {
					err = syncWindowSyncTabSetToControlled(task.item.DebugPort, task.tabs, task.activeIndex)
				}
			} else {
				err = syncWindowSyncTabSetToControlled(task.item.DebugPort, task.tabs, task.activeIndex)
			}
		}
		a.windowSyncMu.Lock()
		current := a.windowSyncFollowerAllowedLocked(task, true)
		if current && task.tabKey != "" {
			a.windowSyncFollowerMu.Lock()
			delete(follower.pendingTabs, task.tabKey)
			if err == nil {
				follower.lastTabs = task.tabKey
			}
			a.windowSyncFollowerMu.Unlock()
		}
		if current {
			if err != nil {
				a.markWindowSyncDispatchFailure(task.item.DebugPort)
			} else {
				a.clearWindowSyncDispatchFailure(task.item.DebugPort)
			}
		}
		a.windowSyncMu.Unlock()
		if !current {
			continue
		}
		a.recordWindowSyncDispatchResultForEpoch(task.sessionID, task.item.ProfileId, err, &task.epoch)
		if err != nil {
			a.handleWindowSyncControlledUnavailable(task.item, "dispatch-unavailable")
		}
	}
}

func (a *App) pauseWindowSyncBacklog(task windowSyncFollowerTask) {
	a.windowSyncMu.Lock()
	if !a.windowSyncFollowerAllowedLocked(task, true) {
		a.windowSyncMu.Unlock()
		return
	}
	a.windowSyncState.Paused = true
	a.windowSyncState.UpdatedAt = time.Now().Format(time.RFC3339Nano)
	for index := range a.windowSyncState.Windows {
		if a.windowSyncState.Windows[index].ProfileId == task.item.ProfileId {
			a.windowSyncState.Windows[index].SyncError = "窗口响应过慢，同步已暂停并清除积压操作；检查连接后可恢复"
		}
	}
	a.resetWindowSyncThrottle()
	a.resetWindowSyncFollowersLocked()
	state := cloneWindowSyncState(a.windowSyncState)
	a.windowSyncMu.Unlock()
	a.emitWindowSyncStateChanged(state)
	a.updateWindowSyncToolbar(state)
}

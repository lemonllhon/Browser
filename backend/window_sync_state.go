package backend

import (
	"fmt"
	"strings"
	"time"
)

func (a *App) WindowSyncGetState() *WindowSyncState {
	return a.windowSyncGetState(true)
}

// Old in-flight CDP calls must never publish results into a newer session.
func (a *App) recordWindowSyncDispatchResult(sessionID, profileID string, dispatchErr error) {
	a.recordWindowSyncDispatchResultForEpoch(sessionID, profileID, dispatchErr, nil)
}

func (a *App) recordWindowSyncDispatchResultForEpoch(sessionID, profileID string, dispatchErr error, epoch *uint64) {
	message := ""
	if dispatchErr != nil {
		message = dispatchErr.Error()
	}
	a.windowSyncMu.Lock()
	if a.windowSyncState == nil || !a.windowSyncState.Active || a.windowSyncState.SessionId != sessionID || (epoch != nil && *epoch != a.windowSyncInputEpoch) {
		a.windowSyncMu.Unlock()
		return
	}
	var changed *WindowSyncState
	for index := range a.windowSyncState.Windows {
		item := &a.windowSyncState.Windows[index]
		if item.ProfileId != profileID {
			continue
		}
		publish := item.SyncError != message || (dispatchErr == nil && item.LastSyncedAt == "")
		item.SyncError = message
		if dispatchErr == nil {
			item.LastSyncedAt = time.Now().Format(time.RFC3339Nano)
		}
		if publish {
			a.windowSyncState.UpdatedAt = time.Now().Format(time.RFC3339Nano)
			changed = cloneWindowSyncState(a.windowSyncState)
		}
		break
	}
	a.windowSyncMu.Unlock()
	if changed != nil {
		a.emitWindowSyncStateChanged(changed)
	}
}

func (a *App) windowSyncGetState(refreshRuntime bool) *WindowSyncState {
	if a == nil {
		return nil
	}
	if refreshRuntime {
		a.reconcileBrowserProfileRuntimeStates()
	}
	a.windowSyncMu.Lock()
	state := cloneWindowSyncState(a.windowSyncState)
	a.windowSyncMu.Unlock()
	if state == nil || !state.Active {
		return state
	}
	return a.refreshWindowSyncRuntimeState(state)
}

func (a *App) WindowSyncStop() (*WindowSyncState, error) {
	if a == nil {
		return nil, nil
	}
	a.windowSyncMu.Lock()
	previous := cloneWindowSyncState(a.windowSyncState)
	a.stopWindowSyncListenerLocked()
	a.windowSyncState = nil
	a.windowSyncMu.Unlock()

	if previous != nil {
		previous.Active = false
		previous.UpdatedAt = time.Now().Format(time.RFC3339)
	}
	a.hideWindowSyncToolbar()
	a.emitWindowSyncStateChanged(previous)
	return previous, nil
}

func (a *App) WindowSyncGetSettings() WindowSyncSettings {
	state := a.WindowSyncGetState()
	if state != nil && state.Active {
		return WindowSyncSettings{
			MasterColor:  state.MasterColor,
			SyncKeyboard: state.SyncKeyboard,
			SyncMouse:    state.SyncMouse,
		}
	}
	return defaultWindowSyncSettings()
}

func (a *App) WindowSyncSaveSettings(input WindowSyncSettings) (*WindowSyncState, error) {
	settings := normalizeWindowSyncSettings(input)
	a.windowSyncMu.Lock()
	if a.windowSyncState == nil || !a.windowSyncState.Active {
		a.windowSyncMu.Unlock()
		return nil, fmt.Errorf("窗口同步未启动")
	}
	if a.windowSyncState.SyncKeyboard != settings.SyncKeyboard || a.windowSyncState.SyncMouse != settings.SyncMouse {
		a.resetWindowSyncFollowersLocked()
	}
	a.windowSyncState.MasterColor = settings.MasterColor
	a.windowSyncState.SyncKeyboard = settings.SyncKeyboard
	a.windowSyncState.SyncMouse = settings.SyncMouse
	a.windowSyncState.UpdatedAt = time.Now().Format(time.RFC3339)
	state := cloneWindowSyncState(a.windowSyncState)
	a.windowSyncMu.Unlock()

	a.applyWindowSyncMasterMarker(state)
	a.emitWindowSyncStateChanged(state)
	a.updateWindowSyncToolbar(state)
	return state, nil
}

func (a *App) WindowSyncPause() (*WindowSyncState, error) {
	state, err := a.updateWindowSyncPaused(true)
	if err != nil {
		return nil, err
	}
	return state, nil
}

func (a *App) WindowSyncResume() (*WindowSyncState, error) {
	state, err := a.updateWindowSyncPaused(false)
	if err != nil {
		return nil, err
	}
	return state, nil
}

func (a *App) updateWindowSyncPaused(paused bool) (*WindowSyncState, error) {
	if a == nil {
		return nil, fmt.Errorf("窗口同步未启动")
	}
	a.windowSyncMu.Lock()
	if a.windowSyncState == nil || !a.windowSyncState.Active {
		a.windowSyncMu.Unlock()
		return nil, fmt.Errorf("窗口同步未启动")
	}
	a.windowSyncState.Paused = paused
	if paused {
		a.resetWindowSyncThrottle()
		a.resetWindowSyncFollowersLocked()
	}
	a.windowSyncState.UpdatedAt = time.Now().Format(time.RFC3339)
	state := cloneWindowSyncState(a.windowSyncState)
	a.windowSyncMu.Unlock()

	a.emitWindowSyncStateChanged(state)
	a.updateWindowSyncToolbar(state)
	return state, nil
}

func (a *App) requireWindowSyncState() (*WindowSyncState, error) {
	return a.requireWindowSyncStateWithRefresh(true)
}

func (a *App) requireWindowSyncStateWithRefresh(refreshRuntime bool) (*WindowSyncState, error) {
	if a == nil {
		return nil, fmt.Errorf("窗口同步未启动")
	}
	if refreshRuntime {
		a.reconcileBrowserProfileRuntimeStates()
	}
	a.windowSyncMu.Lock()
	if a.windowSyncState == nil || !a.windowSyncState.Active {
		a.windowSyncMu.Unlock()
		return nil, fmt.Errorf("窗口同步未启动")
	}
	state := cloneWindowSyncState(a.windowSyncState)
	a.windowSyncMu.Unlock()
	return a.refreshWindowSyncRuntimeState(state), nil
}

func defaultWindowSyncSettings() WindowSyncSettings {
	return WindowSyncSettings{
		MasterColor:  defaultWindowSyncMasterColor,
		SyncKeyboard: true,
		SyncMouse:    true,
	}
}

func normalizeWindowSyncSettings(input WindowSyncSettings) WindowSyncSettings {
	out := defaultWindowSyncSettings()
	out.MasterColor = normalizeWindowSyncMasterColor(input.MasterColor)
	out.SyncKeyboard = input.SyncKeyboard
	out.SyncMouse = input.SyncMouse
	return out
}

func normalizeWindowSyncMasterColor(color string) string {
	value := strings.TrimSpace(color)
	if value == "" {
		return defaultWindowSyncMasterColor
	}
	if !strings.HasPrefix(value, "#") {
		value = "#" + value
	}
	if len(value) == 4 {
		value = fmt.Sprintf("#%c%c%c%c%c%c", value[1], value[1], value[2], value[2], value[3], value[3])
	}
	if len(value) != 7 {
		return defaultWindowSyncMasterColor
	}
	for _, ch := range value[1:] {
		if (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F') {
			continue
		}
		return defaultWindowSyncMasterColor
	}
	return strings.ToLower(value)
}

func cloneWindowSyncState(state *WindowSyncState) *WindowSyncState {
	if state == nil {
		return nil
	}
	snapshot := *state
	snapshot.ProfileIds = append([]string{}, state.ProfileIds...)
	snapshot.Windows = append([]WindowSyncCandidate{}, state.Windows...)
	return &snapshot
}

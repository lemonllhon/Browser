package backend

import (
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"trace-browser/backend/internal/logger"
)

const (
	browserPageMonitorPollInterval = 500 * time.Millisecond
	browserPageMonitorMaxMisses    = 3
)

type browserPageMonitorState struct {
	DebugPort  int
	Generation int64
}

func fetchBrowserDebugTargets(debugPort int, timeout time.Duration) ([]cdpTarget, error) {
	if debugPort <= 0 {
		return nil, fmt.Errorf("invalid debug port %d", debugPort)
	}
	if timeout <= 0 {
		timeout = browserDebugProbeTimeout
	}

	client := &http.Client{Timeout: timeout}
	var lastErr error
	for _, path := range []string{"/json/list", "/json"} {
		var targets []cdpTarget
		if err := fetchBrowserDebugJSON(client, debugPort, path, &targets); err != nil {
			lastErr = err
			continue
		}
		return targets, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("CDP targets unavailable")
}

func browserDebugPortHasPageTargets(debugPort int, timeout time.Duration) (bool, error) {
	targets, err := fetchBrowserDebugTargets(debugPort, timeout)
	if err != nil {
		return false, err
	}
	for _, target := range targets {
		targetType := strings.ToLower(strings.TrimSpace(target.Type))
		targetID := strings.TrimSpace(target.Id)
		if targetID != "" && (targetType == "page" || targetType == "") {
			return true, nil
		}
	}
	return false, nil
}

func (a *App) startBrowserPageMonitor(profileId string, debugPort int) {
	if a == nil || debugPort <= 0 {
		return
	}

	a.browserPageMonitorMu.Lock()
	if a.browserPageMonitors == nil {
		a.browserPageMonitors = make(map[string]browserPageMonitorState)
	}
	state := a.browserPageMonitors[profileId]
	if state.DebugPort == debugPort && state.Generation > 0 {
		a.browserPageMonitorMu.Unlock()
		return
	}
	state.Generation = a.browserPageMonitorSeq.Add(1)
	state.DebugPort = debugPort
	a.browserPageMonitors[profileId] = state
	a.browserPageMonitorMu.Unlock()

	go a.waitBrowserPageTargets(profileId, debugPort, state.Generation)
}

func (a *App) stopBrowserPageMonitor(profileId string) {
	if a == nil {
		return
	}
	a.browserPageMonitorMu.Lock()
	delete(a.browserPageMonitors, profileId)
	a.browserPageMonitorMu.Unlock()
}

func (a *App) finishBrowserPageMonitor(profileId string, debugPort int, generation int64) {
	if a == nil {
		return
	}
	a.browserPageMonitorMu.Lock()
	state, ok := a.browserPageMonitors[profileId]
	if ok && state.DebugPort == debugPort && state.Generation == generation {
		delete(a.browserPageMonitors, profileId)
	}
	a.browserPageMonitorMu.Unlock()
}

func (a *App) isBrowserPageMonitorCurrent(profileId string, debugPort int, generation int64) bool {
	if a == nil {
		return false
	}
	a.browserPageMonitorMu.Lock()
	defer a.browserPageMonitorMu.Unlock()
	state, ok := a.browserPageMonitors[profileId]
	return ok && state.DebugPort == debugPort && state.Generation == generation
}

func (a *App) waitBrowserPageTargets(profileId string, debugPort int, generation int64) {
	defer a.finishBrowserPageMonitor(profileId, debugPort, generation)

	noPageMisses := 0
	portMisses := 0
	for {
		if !a.isBrowserPageMonitorCurrent(profileId, debugPort, generation) {
			return
		}

		hasPages, err := browserDebugPortHasPageTargets(debugPort, browserDebugProbeTimeout)
		if err == nil {
			portMisses = 0
			if hasPages {
				noPageMisses = 0
			} else {
				noPageMisses++
			}
		} else if canConnectDebugPort(debugPort, 250*time.Millisecond) {
			// The port is alive but the target list was transiently unavailable.
			portMisses = 0
			noPageMisses = 0
		} else {
			portMisses++
		}

		if noPageMisses >= browserPageMonitorMaxMisses {
			a.handleBrowserPageTargetsGone(profileId, debugPort)
			return
		}
		if portMisses >= browserPageMonitorMaxMisses {
			a.handleBrowserDebugPortGone(profileId, debugPort)
			return
		}

		time.Sleep(browserPageMonitorPollInterval)
	}
}

func (a *App) handleBrowserPageTargetsGone(profileId string, debugPort int) {
	log := logger.New("Browser")

	var cmdToStop *exec.Cmd
	profileName := profileId
	wasRunning := false

	a.browserMgr.Mutex.Lock()
	profile, exists := a.browserMgr.Profiles[profileId]
	if exists && profile != nil && profile.Running && profile.DebugPort == debugPort {
		profileName = profile.ProfileName
		wasRunning = true
		cmdToStop = a.browserMgr.BrowserProcesses[profileId]
		a.markProfileStoppedLocked(profileId, profile)
	}
	a.browserMgr.Mutex.Unlock()

	if !wasRunning {
		return
	}

	if debugPort > 0 && canConnectDebugPort(debugPort, 250*time.Millisecond) {
		_ = cdpBrowserCall(debugPort, "Browser.close", nil)
	}
	if cmdToStop != nil && debugPort > 0 && canConnectDebugPort(debugPort, 500*time.Millisecond) {
		_ = a.stopBrowserProcess(cmdToStop)
	}

	a.handleWindowSyncProfileStopped(profileId, "stopped")
	a.revokeRpaAssistantGroundingProfile(profileId)
	a.scheduleAutoSyncSharedExtensionDataAfterProfileStopped(profileId)
	if a.ctx != nil {
		a.emitEvent("browser:instance:stopped", profileId)
	}
	log.Info("检测到浏览器页面已全部关闭，实例已停止",
		logger.F("profile_id", profileId),
		logger.F("profile_name", profileName),
		logger.F("debug_port", debugPort),
	)
}

func (a *App) handleBrowserDebugPortGone(profileId string, debugPort int) {
	log := logger.New("Browser")

	profileName := profileId
	wasRunning := false

	a.browserMgr.Mutex.Lock()
	profile, exists := a.browserMgr.Profiles[profileId]
	if exists && profile != nil && profile.Running && profile.DebugPort == debugPort {
		profileName = profile.ProfileName
		wasRunning = true
		a.markProfileStoppedLocked(profileId, profile)
	}
	a.browserMgr.Mutex.Unlock()

	if !wasRunning {
		return
	}

	a.handleWindowSyncProfileStopped(profileId, "stopped")
	a.revokeRpaAssistantGroundingProfile(profileId)
	a.scheduleAutoSyncSharedExtensionDataAfterProfileStopped(profileId)
	if a.ctx != nil {
		a.emitEvent("browser:instance:stopped", profileId)
	}
	log.Info("检测到浏览器调试端口关闭，实例已停止",
		logger.F("profile_id", profileId),
		logger.F("profile_name", profileName),
		logger.F("debug_port", debugPort),
	)
}

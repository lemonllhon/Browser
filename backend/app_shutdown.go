package backend

import (
	"ant-chrome/backend/internal/logger"
	"context"
	"fmt"
	"os/exec"
	stdruntime "runtime"
	"sync"
	"time"
)

const shutdownProcessCommandTimeout = 4 * time.Second

// fullQuitCleanupDeadline is the last-resort boundary for the complete exit
// action. Individual cleanup operations have their own shorter timeouts, but
// this guard protects the UI from a future blocking subsystem or a runtime
// process that ignores termination.
const fullQuitCleanupDeadline = 15 * time.Second

type browserProcessSnapshot struct {
	profileID string
	cmd       *exec.Cmd
}

func (a *App) stopRuntimeServices() {
	a.stopServicesOnce.Do(func() {
		log := logger.New("App")

		if a.rpaScheduler != nil {
			a.rpaScheduler.Stop()
			a.rpaScheduler = nil
		}
		// Cancel every in-flight probe before waiting for the maintenance
		// coordinator. Closing mihomo first leaves a retrying health probe alive;
		// its next attempt then reports "manager is shutting down" and can race
		// with process cleanup. Probe cancellation is context-aware and drains the
		// current workers before the coordinator and kernel managers are closed.
		if a.proxyProbeService != nil {
			a.proxyProbeService.Stop()
			a.proxyProbeService = nil
		}
		if a.proxyMaintenanceCoordinator != nil {
			a.proxyMaintenanceCoordinator.Stop()
			a.proxyMaintenanceCoordinator = nil
		}
		// Close bridge admission only after probes have stopped. This is also
		// idempotent and protects non-probe runtime callers during the remainder
		// of shutdown.
		a.beginProxyRuntimeShutdown()

		a.stopAllBrowserProcessesForExit(log)
		a.clearProfileSwitchBridges()
		a.clearProfileProxyRouteBridges()
		a.clearProfileAuthProxyBridges()

		// Stop all proxy runtimes at the same time. Each manager owns its own
		// process map and bounded taskkill, so a stalled mihomo must not delay
		// sing-box/xray or keep the close dialog waiting behind it.
		var proxyWG sync.WaitGroup
		if a.xrayMgr != nil {
			proxyWG.Add(1)
			go func() { defer proxyWG.Done(); a.xrayMgr.StopAll() }()
		}
		if a.clashBridgeMgr != nil {
			proxyWG.Add(1)
			go func() { defer proxyWG.Done(); a.clashBridgeMgr.StopAll() }()
		}
		if a.singboxMgr != nil {
			proxyWG.Add(1)
			go func() { defer proxyWG.Done(); a.singboxMgr.StopAll() }()
		}
		if a.clashMgr != nil {
			proxyWG.Add(1)
			go func() { defer proxyWG.Done(); a.clashMgr.StopAll() }()
		}
		proxyWG.Wait()
		a.clearProfileXrayBridges()
		a.clearProfileClashBridges()
		a.clearProfileSingBoxBridges()

		a.updateRuntimeMu.Lock()
		updateRuntime := a.updateRuntime
		a.updateRuntime = nil
		a.updateRuntimeMu.Unlock()
		if updateRuntime != nil && updateRuntime.app != nil && updateRuntime.initialized {
			updateRuntime.app.Updater.StopPeriodicCheck()
		}

		if a.launchServer != nil {
			if err := a.launchServer.Stop(); err != nil {
				log.Error("LaunchServer 关闭失败", logger.F("error", err))
			}
			a.launchServer = nil
		}

		if err := killResidualRuntimeProcesses(a.appRoot); err != nil {
			log.Error("退出前清理残留进程失败", logger.F("error", err.Error()))
		}
	})
}

// beginProxyRuntimeShutdown is deliberately separate from stopRuntimeServices
// so ForceQuit can close the admission gate synchronously, before its cleanup
// goroutine is scheduled. This removes the last small window in which a
// frontend request could launch a kernel after the user chose full exit.
func (a *App) beginProxyRuntimeShutdown() {
	if a == nil {
		return
	}
	if a.xrayMgr != nil {
		a.xrayMgr.BeginShutdown()
	}
	if a.clashBridgeMgr != nil {
		a.clashBridgeMgr.BeginShutdown()
	}
	if a.singboxMgr != nil {
		a.singboxMgr.BeginShutdown()
	}
	if a.clashMgr != nil {
		a.clashMgr.BeginShutdown()
	}
}

func (a *App) finalizeShutdown() {
	a.finalizeOnce.Do(func() {
		if a.db != nil {
			a.db.Close()
			a.db = nil
		}
		if err := logger.Close(); err != nil {
			fmt.Printf("关闭日志系统失败: %v\n", err)
		}
	})
}

func (a *App) stopAllBrowserProcessesForExit(log *logger.Logger) {
	if a.browserMgr == nil {
		return
	}

	stoppedAt := time.Now().Format(time.RFC3339)

	a.browserMgr.Mutex.Lock()
	processes := make([]browserProcessSnapshot, 0, len(a.browserMgr.BrowserProcesses))
	for profileID, cmd := range a.browserMgr.BrowserProcesses {
		if profile, ok := a.browserMgr.Profiles[profileID]; ok && profile != nil {
			profile.Running = false
			profile.LastStopAt = stoppedAt
		}
		if cmd != nil && cmd.Process != nil {
			processes = append(processes, browserProcessSnapshot{
				profileID: profileID,
				cmd:       cmd,
			})
		}
	}
	a.browserMgr.BrowserProcesses = make(map[string]*exec.Cmd)
	a.browserMgr.Mutex.Unlock()

	if len(processes) == 0 {
		return
	}

	var wg sync.WaitGroup
	for _, item := range processes {
		wg.Add(1)
		go func(item browserProcessSnapshot) {
			defer wg.Done()

			pid := 0
			if item.cmd != nil && item.cmd.Process != nil {
				pid = item.cmd.Process.Pid
			}
			log.Info("退出前关闭浏览器实例", logger.F("profile_id", item.profileID), logger.F("pid", pid))
			if err := stopProcessCmdForShutdown(item.cmd); err != nil {
				log.Error("退出前关闭浏览器实例失败", logger.F("profile_id", item.profileID), logger.F("pid", pid), logger.F("error", err.Error()))
			}
		}(item)
	}
	wg.Wait()
}

func stopProcessCmdForShutdown(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}

	pid := cmd.Process.Pid
	if pid > 0 {
		if err := forceKillProcessTree(pid); err == nil || isProcessAlreadyFinished(err) {
			return nil
		}
	}

	err := cmd.Process.Kill()
	if err == nil || isProcessAlreadyFinished(err) {
		return nil
	}
	return err
}

func forceKillProcessTree(pid int) error {
	if pid <= 0 {
		return nil
	}
	if stdruntime.GOOS != "windows" {
		return forceKillProcessTreePlatform(pid)
	}

	ctx, cancel := context.WithTimeout(context.Background(), shutdownProcessCommandTimeout)
	defer cancel()

	killCmd := exec.CommandContext(ctx, "taskkill", "/F", "/T", "/PID", fmt.Sprintf("%d", pid))
	hideWindow(killCmd)
	err := killCmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		if waitProcessExitWindows(pid, 300*time.Millisecond) {
			return nil
		}
		return fmt.Errorf("taskkill timed out after %s", shutdownProcessCommandTimeout)
	}
	if err == nil {
		_ = waitProcessExitWindows(pid, 1500*time.Millisecond)
		return nil
	}
	if waitProcessExitWindows(pid, 300*time.Millisecond) {
		return nil
	}
	return err
}

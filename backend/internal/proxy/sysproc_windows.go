//go:build windows
// +build windows

package proxy

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const stopProcessCommandTimeout = 4 * time.Second

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

// Windows uses taskkill /T for the complete process tree; no extra process
// group is needed and assigning one would change the native launch behavior.
func prepareManagedProcess(cmd *exec.Cmd) {}

func stopProcessTree(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}

	pid := cmd.Process.Pid
	if pid <= 0 {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), stopProcessCommandTimeout)
	defer cancel()

	killCmd := exec.CommandContext(ctx, "taskkill", "/F", "/T", "/PID", fmt.Sprintf("%d", pid))
	hideWindow(killCmd)
	err := killCmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		if waitProcessExit(pid, 300*time.Millisecond) {
			return nil
		}
		return fmt.Errorf("taskkill timed out after %s", stopProcessCommandTimeout)
	}
	if err == nil || waitProcessExit(pid, 2*time.Second) {
		return nil
	}
	return err
}

func waitProcessExit(pid int, timeout time.Duration) bool {
	if pid <= 0 {
		return true
	}

	deadline := time.Now().Add(timeout)
	for {
		alive, err := isProcessAlive(pid)
		if err == nil && !alive {
			return true
		}
		if time.Now().After(deadline) {
			alive, err = isProcessAlive(pid)
			return err == nil && !alive
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func isProcessAlive(pid int) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()

	cmd := exec.CommandContext(ctx, "tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/FO", "CSV", "/NH")
	hideWindow(cmd)
	output, err := cmd.Output()
	if ctx.Err() == context.DeadlineExceeded {
		return true, fmt.Errorf("tasklist timed out")
	}
	if err != nil {
		return false, err
	}

	text := strings.TrimSpace(string(output))
	if text == "" || strings.Contains(text, "No tasks are running") || strings.Contains(text, "没有运行的任务") {
		return false, nil
	}
	return strings.Contains(text, fmt.Sprintf(`"%d"`, pid)) || strings.Contains(text, fmt.Sprintf(",%d,", pid)), nil
}

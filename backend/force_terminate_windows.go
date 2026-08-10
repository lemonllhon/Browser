//go:build windows
// +build windows

package backend

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
)

// forceTerminateCurrentProcessTree is used only after the graceful shutdown
// deadline. It terminates this Trace Browser process together with its
// WebView2 and bundled runtime children, so a stuck cleanup goroutine cannot
// leave the app in Task Manager forever.
func forceTerminateCurrentProcessTree(_ string) error {
	pid := os.Getpid()
	if pid <= 0 {
		return fmt.Errorf("无效的当前进程 PID")
	}
	cmd := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(pid))
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return nil
}

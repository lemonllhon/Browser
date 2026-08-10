//go:build windows
// +build windows

package backend

import "fmt"

// Windows uses taskkill directly in app_shutdown.go. This stub only satisfies
// the shared platform dispatch used by non-Windows builds.
func forceKillProcessTreePlatform(pid int) error {
	return fmt.Errorf("Windows 不使用 Unix 进程树终止实现（pid=%d）", pid)
}

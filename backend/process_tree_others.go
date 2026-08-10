//go:build !windows
// +build !windows

package backend

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// forceKillProcessTreePlatform recursively terminates a process and its
// descendants on Linux/macOS. Chromium and proxy runtimes may create helper
// children without keeping them in the original exec.Cmd, so killing only the
// root PID is not sufficient on these platforms.
func forceKillProcessTreePlatform(rootPID int) error {
	if rootPID <= 0 {
		return nil
	}
	pids, err := processTreePIDs(rootPID)
	if err != nil || len(pids) == 0 {
		pids = []int{rootPID}
	}
	var firstErr error
	for index := len(pids) - 1; index >= 0; index-- {
		if killErr := syscall.Kill(pids[index], syscall.SIGKILL); killErr != nil && !errors.Is(killErr, syscall.ESRCH) && firstErr == nil {
			firstErr = killErr
		}
	}
	if firstErr != nil {
		return firstErr
	}
	return nil
}

func processTreePIDs(rootPID int) ([]int, error) {
	output, err := exec.Command("ps", "-eo", "pid=,ppid=").Output()
	if err != nil {
		return nil, fmt.Errorf("读取进程树失败: %w", err)
	}
	children := make(map[int][]int)
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, pidErr := strconv.Atoi(fields[0])
		parent, parentErr := strconv.Atoi(fields[1])
		if pidErr == nil && parentErr == nil && pid > 0 {
			children[parent] = append(children[parent], pid)
		}
	}
	result := make([]int, 0, 8)
	seen := make(map[int]struct{})
	var visit func(int)
	visit = func(pid int) {
		if _, ok := seen[pid]; ok {
			return
		}
		seen[pid] = struct{}{}
		result = append(result, pid)
		for _, child := range children[pid] {
			visit(child)
		}
	}
	visit(rootPID)
	return result, nil
}

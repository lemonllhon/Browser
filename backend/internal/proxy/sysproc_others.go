//go:build !windows
// +build !windows

package proxy

import (
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func hideWindow(cmd *exec.Cmd) {
	// do nothing on non-windows platforms
}

func stopProcessTree(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	rootPID := cmd.Process.Pid
	pids, err := proxyProcessTreePIDs(rootPID)
	if err != nil || len(pids) == 0 {
		pids = []int{rootPID}
	}
	var firstErr error
	for index := len(pids) - 1; index >= 0; index-- {
		if killErr := syscall.Kill(pids[index], syscall.SIGKILL); killErr != nil && !errors.Is(killErr, syscall.ESRCH) && firstErr == nil {
			firstErr = killErr
		}
	}
	return firstErr
}

func proxyProcessTreePIDs(rootPID int) ([]int, error) {
	output, err := exec.Command("ps", "-eo", "pid=,ppid=").Output()
	if err != nil {
		return nil, err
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

func isProcessAlive(pid int) (bool, error) {
	if pid <= 0 {
		return false, nil
	}
	err := syscall.Kill(pid, 0)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, syscall.ESRCH) {
		return false, nil
	}
	return true, err
}

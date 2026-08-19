//go:build !windows
// +build !windows

package backend

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func killResidualRuntimeProcesses(appRoot string) error {
	root := strings.TrimRight(filepath.ToSlash(filepath.Clean(strings.TrimSpace(appRoot))), "/")
	if root == "" || root == "." {
		return nil
	}
	rootLower := strings.ToLower(root)
	currentPID := os.Getpid()
	var firstErr error
	for round := 0; round < 4; round++ {
		output, err := exec.Command("ps", "-axo", "pid=,args=").Output()
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("读取残留进程失败: %w", err)
			}
			break
		}
		for _, line := range strings.Split(string(output), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			pid, parseErr := strconv.Atoi(fields[0])
			if parseErr != nil || pid <= 0 || pid == currentPID {
				continue
			}
			args := strings.Join(fields[1:], " ")
			argsLower := strings.ToLower(args)
			name := strings.ToLower(filepath.Base(fields[1]))
			bundled := strings.Contains(argsLower, rootLower+"/chrome/")
			if !bundled {
				continue
			}
			if killErr := forceKillProcessTreePlatform(pid); killErr != nil && firstErr == nil {
				firstErr = fmt.Errorf("终止残留进程 %d 失败: %w", pid, killErr)
			}
		}
		if round < 3 {
			time.Sleep(150 * time.Millisecond)
		}
	}
	return firstErr
}

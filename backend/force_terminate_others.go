//go:build !windows
// +build !windows

package backend

import (
	"fmt"
	"os"
)

func forceTerminateCurrentProcessTree(_ string) error {
	if err := forceKillProcessTreePlatform(os.Getpid()); err != nil {
		return err
	}
	return fmt.Errorf("当前进程未能终止")
}

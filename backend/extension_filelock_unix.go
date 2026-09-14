//go:build !windows

package backend

import (
	"golang.org/x/sys/unix"
	"os"
)

func tryExtensionFileLock(file *os.File) error {
	return unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
}
func releaseExtensionFileLock(file *os.File) {
	_ = unix.Flock(int(file.Fd()), unix.LOCK_UN)
	_ = file.Close()
}

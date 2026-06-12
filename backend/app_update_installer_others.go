//go:build !windows

package backend

import (
	"os/exec"
	"runtime"
)

func launchOfficialUpdateInstaller(installerPath string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", installerPath).Start()
	}
	return exec.Command(installerPath).Start()
}

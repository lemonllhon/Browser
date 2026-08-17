//go:build darwin

package platform

import (
	"os/exec"
	"strings"
)

func nativeDarwinArchitecture() string {
	// hw.optional.arm64 remains 1 when an amd64 process is translated by
	// Rosetta, which is the reliable way to distinguish the host CPU from the
	// process architecture on Apple Silicon.
	if output, err := exec.Command("/usr/sbin/sysctl", "-n", "hw.optional.arm64").Output(); err == nil {
		if strings.TrimSpace(string(output)) == "1" {
			return "arm64"
		}
	}

	if output, err := exec.Command("/usr/bin/uname", "-m").Output(); err == nil {
		switch strings.TrimSpace(string(output)) {
		case "arm64":
			return "arm64"
		case "x86_64":
			return "amd64"
		}
	}

	return ""
}

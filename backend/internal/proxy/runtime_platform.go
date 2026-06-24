package proxy

import (
	"fmt"
	"os/exec"
	goruntime "runtime"
	"strings"
)

func runtimePlatformDirs() []string {
	nativeArch := ""
	if goruntime.GOOS == "darwin" {
		nativeArch = detectDarwinNativeArch()
	}
	return runtimePlatformDirsFor(goruntime.GOOS, goruntime.GOARCH, nativeArch)
}

func runtimePlatformDirsFor(goos, goarch, nativeArch string) []string {
	dirs := make([]string, 0, 2)
	add := func(arch string) {
		if arch == "" {
			return
		}
		dir := fmt.Sprintf("%s-%s", goos, arch)
		for _, existing := range dirs {
			if existing == dir {
				return
			}
		}
		dirs = append(dirs, dir)
	}

	add(nativeArch)
	add(goarch)
	return dirs
}

func detectDarwinNativeArch() string {
	if out, err := exec.Command("/usr/sbin/sysctl", "-n", "hw.optional.arm64").Output(); err == nil {
		if strings.TrimSpace(string(out)) == "1" {
			return "arm64"
		}
	}

	if out, err := exec.Command("/usr/bin/uname", "-m").Output(); err == nil {
		switch strings.TrimSpace(string(out)) {
		case "arm64":
			return "arm64"
		case "x86_64":
			return "amd64"
		}
	}

	return ""
}

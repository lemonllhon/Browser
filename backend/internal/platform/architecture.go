package platform

import (
	goruntime "runtime"
	"strings"
)

// NativeArchitecture returns the host CPU architecture where the operating
// system exposes it, falling back to the current process architecture. This
// distinction matters on macOS under Rosetta and on Windows ARM64 running an
// amd64 process.
func NativeArchitecture() string {
	return nativeArchitectureFor(
		goruntime.GOOS,
		goruntime.GOARCH,
		nativeDarwinArchitecture(),
		nativeWindowsArchitecture(),
	)
}

func nativeArchitectureFor(goos, goarch, darwinArch, windowsArch string) string {
	switch strings.ToLower(strings.TrimSpace(goos)) {
	case "darwin":
		if arch := normalizeArchitecture(darwinArch); arch != "" {
			return arch
		}
	case "windows":
		if arch := normalizeArchitecture(windowsArch); arch != "" {
			return arch
		}
	}

	if arch := normalizeArchitecture(goarch); arch != "" {
		return arch
	}
	return strings.ToLower(strings.TrimSpace(goarch))
}

func normalizeArchitecture(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "arm64", "aarch64", "armv8", "armv8l":
		return "arm64"
	case "amd64", "x64", "x86_64", "x86-64":
		return "amd64"
	case "386", "x86", "i386", "i686":
		return "386"
	case "arm", "arm32", "armv7", "armv7l":
		return "arm"
	default:
		return ""
	}
}

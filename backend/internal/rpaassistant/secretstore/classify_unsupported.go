package secretstore

import "strings"

func classifyPlatformError(goos string, err error) State {
	switch goos {
	case "windows":
		return classifyWindowsError(err)
	case "darwin":
		return classifyDarwinError(err)
	case "linux":
		return classifyLinuxError(err)
	default:
		return classifyUnsupportedError(err)
	}
}

func classifyUnsupportedError(error) State {
	return StateUnavailable
}

func containsAny(value string, candidates ...string) bool {
	for _, candidate := range candidates {
		if strings.Contains(value, candidate) {
			return true
		}
	}
	return false
}

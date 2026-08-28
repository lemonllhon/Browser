package backend

import "strings"

func containsLaunchArg(args []string, target string) bool {
	for _, arg := range args {
		if strings.EqualFold(strings.TrimSpace(arg), target) {
			return true
		}
	}
	return false
}

func launchArgValue(args []string, key string) string {
	prefix := strings.ToLower(strings.TrimSpace(key)) + "="
	for _, arg := range args {
		trimmed := strings.TrimSpace(arg)
		if strings.HasPrefix(strings.ToLower(trimmed), prefix) {
			return trimmed[len(prefix):]
		}
	}
	return ""
}

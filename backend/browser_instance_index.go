package backend

import (
	"fmt"
	"strings"
)

const (
	traceBrowserInstanceIndexSwitch      = "--trace-instance-index"
	legacyBrowserInstanceIconSwitch      = "--trace-browser-instance-icon"
)

func browserInstanceIndexLaunchArg(index int) string {
	if index <= 0 {
		index = 1
	}
	return fmt.Sprintf("%s=%d", traceBrowserInstanceIndexSwitch, index)
}

func finalizeBrowserInstanceIndexLaunchArgs(index int, args []string) []string {
	sanitized := make([]string, 0, len(args)+1)
	for i := 0; i < len(args); i++ {
		arg := strings.TrimSpace(args[i])
		if arg == "--" {
			sanitized = append(sanitized, args[i:]...)
			break
		}
		if strings.EqualFold(arg, traceBrowserInstanceIndexSwitch) ||
			strings.HasPrefix(strings.ToLower(arg), strings.ToLower(traceBrowserInstanceIndexSwitch)+"=") {
			if !strings.Contains(arg, "=") && i+1 < len(args) {
				next := strings.TrimSpace(args[i+1])
				if next != "" && !strings.HasPrefix(next, "-") {
					i++
				}
			}
			continue
		}
		sanitized = append(sanitized, args[i])
	}

	managedArg := browserInstanceIndexLaunchArg(index)
	for i, arg := range sanitized {
		if strings.TrimSpace(arg) != "--" {
			continue
		}
		withManagedArg := make([]string, 0, len(sanitized)+1)
		withManagedArg = append(withManagedArg, sanitized[:i]...)
		withManagedArg = append(withManagedArg, managedArg)
		withManagedArg = append(withManagedArg, sanitized[i:]...)
		return withManagedArg
	}
	return append(sanitized, managedArg)
}

func (a *App) finalizeBrowserInstanceIndexLaunchArgs(profileID string, preferredMarkerIndex int, args []string) []string {
	index := preferredMarkerIndex
	if index <= 0 {
		identity, ok := a.browserInstanceIdentityForProfileID(profileID)
		if ok {
			index = identity.Index
		}
	}
	return finalizeBrowserInstanceIndexLaunchArgs(index, args)
}

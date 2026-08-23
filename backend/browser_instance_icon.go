package backend

import (
	stdruntime "runtime"
	"strings"

	"trace-browser/backend/internal/logger"
)

const traceBrowserInstanceIconSwitch = "--trace-browser-instance-icon"

func browserInstanceIconLaunchArg(goos, iconPath string) string {
	iconPath = strings.TrimSpace(iconPath)
	if goos != "darwin" || iconPath == "" {
		return ""
	}
	return traceBrowserInstanceIconSwitch + "=" + iconPath
}

func finalizeBrowserInstanceIconLaunchArgs(goos, iconPath string, args []string) []string {
	sanitized := make([]string, 0, len(args)+1)
	for i := 0; i < len(args); i++ {
		arg := strings.TrimSpace(args[i])
		if arg == "--" {
			sanitized = append(sanitized, args[i:]...)
			break
		}
		if strings.EqualFold(arg, traceBrowserInstanceIconSwitch) ||
			strings.HasPrefix(strings.ToLower(arg), strings.ToLower(traceBrowserInstanceIconSwitch)+"=") {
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

	managedArg := browserInstanceIconLaunchArg(goos, iconPath)
	if managedArg == "" {
		return sanitized
	}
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

// finalizeBrowserInstanceIconLaunchArgs keeps the signed Chromium app bundle
// untouched and makes the generated icon switch the final authoritative
// switch. The browser process changes only its in-memory Dock tile image, so
// the app identity used by Keychain remains the original Chromium identity.
func (a *App) finalizeBrowserInstanceIconLaunchArgs(profileID string, preferredMarkerIndex int, args []string) []string {
	if stdruntime.GOOS != "darwin" {
		return finalizeBrowserInstanceIconLaunchArgs(stdruntime.GOOS, "", args)
	}

	index := preferredMarkerIndex
	if index <= 0 {
		identity, ok := a.browserInstanceIdentityForProfileID(profileID)
		if !ok {
			return finalizeBrowserInstanceIconLaunchArgs(stdruntime.GOOS, "", args)
		}
		index = identity.Index
	}

	iconPath, err := a.browserInstanceMarkerIconPath(index)
	if err != nil {
		logger.New("Browser").Warn("实例 Dock 图标生成失败，使用内核默认图标",
			logger.F("profile_id", profileID),
			logger.F("error", err.Error()),
		)
		return finalizeBrowserInstanceIconLaunchArgs(stdruntime.GOOS, "", args)
	}

	logger.New("Browser").Info("实例将使用进程内 Dock 图标",
		logger.F("profile_id", profileID),
		logger.F("icon_path", iconPath),
	)
	return finalizeBrowserInstanceIconLaunchArgs(stdruntime.GOOS, iconPath, args)
}

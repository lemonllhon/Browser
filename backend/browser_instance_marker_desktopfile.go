package backend

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// linuxInstanceWindowClass 返回 Linux 实例的 WM_CLASS / app-id。
// 桌面环境通过 StartupWMClass 将运行窗口匹配到对应 desktop 文件，从而显示实例图标。
func linuxInstanceWindowClass(index int) string {
	if index <= 0 {
		index = 1
	}
	return fmt.Sprintf("trace-browser-instance-%02d", index)
}

func renderLinuxInstanceDesktopFile(class, name, execPath, iconPath string) []byte {
	return []byte(fmt.Sprintf(`[Desktop Entry]
Type=Application
Version=1.0
Name=%s
Exec="%s" %%U
Icon=%s
StartupWMClass=%s
Terminal=false
NoDisplay=true
`,
		linuxDesktopValue(name),
		linuxDesktopValue(execPath),
		linuxDesktopValue(iconPath),
		linuxDesktopValue(class)))
}

func linuxDesktopValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return value
	}
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ")
	return replacer.Replace(value)
}

func (a *App) ensureLinuxInstanceDesktopFile(identity browserInstanceIdentity, chromeBinaryPath string) error {
	class := linuxInstanceWindowClass(identity.Index)
	iconPath, err := a.browserInstanceMarkerIconPath(identity.Index)
	if err != nil {
		return fmt.Errorf("生成实例图标失败: %w", err)
	}
	name := strings.TrimSpace(fmt.Sprintf("Trace Browser %02d", identity.Index))
	content := renderLinuxInstanceDesktopFile(class, name, chromeBinaryPath, iconPath)

	dir := linuxApplicationsDir()
	if dir == "" {
		return errors.New("无法确定 XDG applications 目录")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	path := filepath.Join(dir, class+".desktop")
	if existing, readErr := os.ReadFile(path); readErr == nil && bytes.Equal(existing, content) {
		return nil
	}
	return os.WriteFile(path, content, 0644)
}

func linuxApplicationsDir() string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		return filepath.Join(xdg, "applications")
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, ".local", "share", "applications")
	}
	return ""
}

//go:build darwin

package backend

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// setBrowserWindowsIcon 在 macOS 上通过 NSRunningApplication.setIcon: 更换
// 指定进程的 Dock 图标（公开 AppKit API，无需辅助功能权限）。
func setBrowserWindowsIcon(pid int, titleMarker string, iconPath string) error {
	iconPath = strings.TrimSpace(iconPath)
	if pid <= 0 || iconPath == "" {
		return fmt.Errorf("pid and icon path are required")
	}

	script := fmt.Sprintf(`ObjC.import('AppKit')
const app = $.NSRunningApplication.runningApplicationWithProcessIdentifier(%d)
if (app.isNil()) throw new Error('process not found: %d')
const icon = $.NSImage.alloc.initWithContentsOfFile(%s)
if (icon.isNil()) throw new Error('icon load failed')
if (!app.setIcon(icon)) throw new Error('setIcon rejected')`,
		pid, pid, jsQuoteString(iconPath))

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "osascript", "-l", "JavaScript", "-e", script)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("更换 Dock 图标失败: %s", message)
	}
	return nil
}

func jsQuoteString(value string) string {
	var out strings.Builder
	out.WriteByte('"')
	for _, r := range value {
		switch r {
		case '"':
			out.WriteString(`\"`)
		case '\\':
			out.WriteString(`\\`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		default:
			out.WriteRune(r)
		}
	}
	out.WriteByte('"')
	return out.String()
}

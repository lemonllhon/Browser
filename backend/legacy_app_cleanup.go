package backend

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"regexp"
	"strings"
)

const legacyMacAppBundleName = "Ant Browser.app"

var legacyBrandNamePattern = regexp.MustCompile(`(?i)ant[._\- ]?browser`)

var legacyMacMetadataSubdirs = []string{
	"Preferences",
	"Preferences/ByHost",
	"Caches",
	"Saved Application State",
	"WebKit",
	"HTTPStorages",
	"Logs",
	"Application Support",
	"LaunchAgents",
}

// DetectLegacyAppBundle 在 macOS 上查找旧品牌应用包（仅扫描 /Applications 与
// ~/Applications），返回其路径；非 macOS 或未找到时返回 false。
func DetectLegacyAppBundle() (string, bool) {
	if goruntime.GOOS != "darwin" {
		return "", false
	}
	ownRoot := ownMacAppBundleRoot()
	for _, dir := range legacyMacAppSearchDirs() {
		candidate := filepath.Join(dir, legacyMacAppBundleName)
		info, err := os.Stat(candidate)
		if err != nil || !info.IsDir() {
			continue
		}
		if ownRoot != "" && strings.EqualFold(candidate, ownRoot) {
			continue
		}
		return candidate, true
	}
	return "", false
}

// DetectLegacyAppMetadata 扫描 ~/Library 下与旧品牌相关的残留元数据
// （偏好设置、缓存、窗口状态、WebKit 存储、日志、启动代理等）。
func DetectLegacyAppMetadata() []string {
	if goruntime.GOOS != "darwin" {
		return nil
	}
	libDir, err := macUserLibraryDir()
	if err != nil {
		return nil
	}
	var found []string
	for _, sub := range legacyMacMetadataSubdirs {
		entries, err := os.ReadDir(filepath.Join(libDir, filepath.FromSlash(sub)))
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if !isLegacyMetadataName(name) {
				continue
			}
			if sub == "LaunchAgents" && !strings.EqualFold(filepath.Ext(name), ".plist") {
				continue
			}
			found = append(found, filepath.Join(libDir, filepath.FromSlash(sub), name))
		}
	}
	return found
}

// TrashLegacyAppBundleAndMetadata 把旧版应用包与残留元数据一并移入废纸篓。
// 逐项校验路径合法性，任何单项失败都会中断并返回错误，不会误删其他内容。
func TrashLegacyAppBundleAndMetadata(appPath string, metadataPaths []string) error {
	if goruntime.GOOS != "darwin" {
		return errors.New("旧版应用清理仅在 macOS 上可用")
	}

	var targets []string
	appPath = strings.TrimSpace(appPath)
	if appPath != "" {
		clean := filepath.Clean(appPath)
		if filepath.Base(clean) != legacyMacAppBundleName {
			return fmt.Errorf("拒绝处理非旧版应用路径: %s", appPath)
		}
		info, err := os.Stat(clean)
		if err != nil {
			return fmt.Errorf("旧版应用不存在: %w", err)
		}
		if !info.IsDir() {
			return fmt.Errorf("目标不是应用包目录: %s", clean)
		}
		if !isUnderLegacyMacAppSearchDir(clean) {
			return fmt.Errorf("路径不在允许的安装位置: %s", clean)
		}
		if ownRoot := ownMacAppBundleRoot(); ownRoot != "" && strings.EqualFold(clean, ownRoot) {
			return errors.New("不能移动当前正在运行的应用")
		}
		targets = append(targets, clean)
	}

	libDir, err := macUserLibraryDir()
	if err != nil {
		return err
	}
	for _, p := range metadataPaths {
		clean := filepath.Clean(strings.TrimSpace(p))
		if !isValidLegacyMetadataPath(libDir, clean) {
			return fmt.Errorf("拒绝处理非法元数据路径: %s", p)
		}
		targets = append(targets, clean)
	}

	var failures []string
	for _, target := range targets {
		if err := moveToTrash(target); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", target, err))
		}
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
	}
	return nil
}

func isLegacyMetadataName(name string) bool {
	lower := strings.ToLower(name)
	return strings.Contains(lower, "antbrowser") ||
		strings.Contains(lower, "ant-browser") ||
		strings.Contains(lower, "ant.browser")
}

func isValidLegacyMetadataPath(libDir, path string) bool {
	if !isLegacyMetadataName(filepath.Base(path)) {
		return false
	}
	rel, err := filepath.Rel(libDir, path)
	if err != nil {
		return false
	}
	if rel == ".." || rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	parts := strings.Split(filepath.ToSlash(filepath.Clean(rel)), "/")
	if len(parts) == 3 && parts[0] == "Preferences" && parts[1] == "ByHost" {
		return true
	}
	if len(parts) != 2 {
		return false
	}
	for _, allowed := range legacyMacMetadataSubdirs {
		if parts[0] == filepath.FromSlash(allowed) {
			return true
		}
	}
	return false
}

func legacyMacAppSearchDirs() []string {
	dirs := []string{"/Applications"}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	return dirs
}

func isUnderLegacyMacAppSearchDir(path string) bool {
	clean := filepath.Clean(strings.TrimSpace(path))
	for _, dir := range legacyMacAppSearchDirs() {
		if strings.EqualFold(clean, filepath.Join(dir, legacyMacAppBundleName)) {
			return true
		}
	}
	return false
}

func macUserLibraryDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("无法确定用户主目录: %w", err)
	}
	return filepath.Join(home, "Library"), nil
}

func macTrashDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("无法确定用户主目录: %w", err)
	}
	return filepath.Join(home, ".Trash"), nil
}

func moveToTrash(src string) error {
	trashDir, err := macTrashDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(trashDir, 0700); err != nil {
		return err
	}
	base := sanitizeTrashName(filepath.Base(src))
	target := filepath.Join(trashDir, base)
	for i := 2; ; i++ {
		if _, statErr := os.Stat(target); os.IsNotExist(statErr) {
			break
		} else if statErr != nil {
			return statErr
		}
		target = filepath.Join(trashDir, fmt.Sprintf("%s %d", base, i))
	}
	if err := os.Rename(src, target); err != nil {
		return fmt.Errorf("移入废纸篓失败: %w", err)
	}
	return nil
}

// sanitizeTrashName 移除废纸篓条目名称中的旧品牌字样，避免在废纸篓中暴露来源。
func sanitizeTrashName(name string) string {
	return legacyBrandNamePattern.ReplaceAllStringFunc(name, func(match string) string {
		if match != "" && match[0] >= 'A' && match[0] <= 'Z' {
			return "Browser"
		}
		return "browser"
	})
}

func ownMacAppBundleRoot() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return macAppBundleRootForExe(exe)
}

func macAppBundleRootForExe(exe string) string {
	abs, err := filepath.Abs(exe)
	if err != nil {
		return ""
	}
	macOSDir := filepath.Dir(abs)
	if !strings.EqualFold(filepath.Base(macOSDir), "MacOS") {
		return ""
	}
	contentsDir := filepath.Dir(macOSDir)
	if !strings.EqualFold(filepath.Base(contentsDir), "Contents") {
		return ""
	}
	return filepath.Dir(contentsDir)
}

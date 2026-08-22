package backend

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	stdruntime "runtime"
	"strings"

	"trace-browser/backend/internal/logger"
)

const darwinInstanceWrapperMarkerVersion = "trace-browser-instance-wrapper-v2"
const darwinInstanceIconsetTempPattern = "trace-browser-iconset-*.iconset"

// darwinInstanceBundleInfo 解析内核可执行路径所属的 .app bundle，
// 返回 bundle 根目录与可执行文件名。仅接受 <root>/X.app/Contents/MacOS/<name> 布局。
func darwinInstanceBundleInfo(chromeBinaryPath string) (root, execName string, ok bool) {
	clean := filepath.Clean(strings.TrimSpace(chromeBinaryPath))
	lower := strings.ToLower(clean)
	const marker = ".app" + string(filepath.Separator)
	pos := strings.LastIndex(lower, marker)
	if pos < 0 {
		return "", "", false
	}
	execName = filepath.Base(clean)
	parts := strings.Split(filepath.ToSlash(clean[pos+len(marker):]), "/")
	if len(parts) != 3 || !strings.EqualFold(parts[0], "Contents") || !strings.EqualFold(parts[1], "MacOS") || !strings.EqualFold(parts[2], execName) {
		return "", "", false
	}
	root = clean[:pos+len(".app")]
	return root, execName, true
}

func darwinInstanceAppName(index int) string {
	if index <= 0 {
		index = 1
	}
	return fmt.Sprintf("Trace Browser %02d", index)
}

func darwinInstanceWrapperMarker(sourceBundle string) string {
	return darwinInstanceWrapperMarkerVersion + "\n" + filepath.Clean(sourceBundle)
}

// prepareDarwinInstanceWrapper 为实例准备独立 .app 包装包并返回应使用的可执行路径。
// 包装包只修改外层 plist 和图标资源，不重新签名 Chromium 主可执行文件；
// 这样实例可以拥有自己的 Dock 图标，同时保留 Chromium Safe Storage 所需的 cdhash。
// 无法识别 .app 布局（如裸二进制内核）时原样返回，由调用方继续按原路径启动。
func (a *App) prepareDarwinInstanceWrapper(identity browserInstanceIdentity, chromeBinaryPath string) (string, error) {
	if stdruntime.GOOS != "darwin" {
		return chromeBinaryPath, nil
	}
	root, execName, ok := darwinInstanceBundleInfo(chromeBinaryPath)
	if !ok {
		return chromeBinaryPath, nil
	}
	index := identity.Index
	if index <= 0 {
		index = 1
	}
	wrappersDir := a.resolveAppPath(filepath.Join("data", "generated", "instance-apps"))
	wrapper := filepath.Join(wrappersDir, darwinInstanceAppName(index)+".app")
	markerPath := filepath.Join(wrapper, "Contents", "Resources", ".trace-wrapper-source")
	iconPath := filepath.Join(wrapper, "Contents", "Resources", "instance-icon.icns")

	if data, err := os.ReadFile(markerPath); err == nil && strings.TrimSpace(string(data)) == darwinInstanceWrapperMarker(root) {
		if _, statErr := os.Stat(filepath.Join(wrapper, "Contents", "MacOS", execName)); statErr == nil {
			if _, iconStatErr := os.Stat(iconPath); iconStatErr == nil {
				return filepath.Join(wrapper, "Contents", "MacOS", execName), nil
			}
		}
	}

	if err := buildDarwinInstanceWrapper(root, wrapper, index, execName); err != nil {
		return "", err
	}
	return filepath.Join(wrapper, "Contents", "MacOS", execName), nil
}

func (a *App) resolveDarwinInstanceLaunchBinary(profileID, chromeBinaryPath string) string {
	if stdruntime.GOOS != "darwin" {
		return chromeBinaryPath
	}
	identity, ok := a.browserInstanceIdentityForProfileID(profileID)
	if !ok {
		return chromeBinaryPath
	}

	wrapped, err := a.prepareDarwinInstanceWrapper(identity, chromeBinaryPath)
	if err != nil {
		logger.New("Browser").Warn("实例独立应用包准备失败，使用原始内核启动",
			logger.F("profile_id", profileID),
			logger.F("error", err.Error()),
		)
		return chromeBinaryPath
	}
	if wrapped == "" || wrapped == chromeBinaryPath {
		return chromeBinaryPath
	}
	logger.New("Browser").Info("实例将以独立应用包启动",
		logger.F("profile_id", profileID),
		logger.F("app_path", wrapped),
	)
	return wrapped
}

func buildDarwinInstanceWrapper(sourceBundle, wrapper string, index int, execName string) error {
	if err := os.RemoveAll(wrapper); err != nil {
		return fmt.Errorf("清理旧包装包失败: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(wrapper), 0755); err != nil {
		return err
	}

	if err := cloneDarwinBundle(sourceBundle, wrapper); err != nil {
		return err
	}

	appName := darwinInstanceAppName(index)
	plist := filepath.Join(wrapper, "Contents", "Info.plist")
	plistPatch := [][2]string{
		{"CFBundleName", appName},
		{"CFBundleDisplayName", appName},
		{"CFBundleIconFile", "instance-icon"},
		{"CFBundleIconName", "instance-icon"},
	}
	for _, patch := range plistPatch {
		if err := replaceOrInsertPlistString(plist, patch[0], patch[1]); err != nil {
			return fmt.Errorf("修改包装包 Info.plist(%s) 失败: %w", patch[0], err)
		}
	}

	icnsPath := filepath.Join(wrapper, "Contents", "Resources", "instance-icon.icns")
	if err := renderDarwinInstanceICNS(index, icnsPath); err != nil {
		return fmt.Errorf("生成实例 icns 图标失败: %w", err)
	}

	// The copied bundle's resource seal no longer matches the edited plist/icon.
	// Remove that stale outer seal, but keep the embedded signature on the main
	// Chromium executable unchanged so its Safe Storage cdhash remains stable.
	if err := os.RemoveAll(filepath.Join(wrapper, "Contents", "_CodeSignature")); err != nil {
		return fmt.Errorf("清理包装包外层签名失败: %w", err)
	}

	if err := os.WriteFile(
		filepath.Join(wrapper, "Contents", "Resources", ".trace-wrapper-source"),
		[]byte(darwinInstanceWrapperMarker(sourceBundle)),
		0644,
	); err != nil {
		return fmt.Errorf("写入包装包来源标记失败: %w", err)
	}
	return nil
}

func replaceOrInsertPlistString(plistPath, key, value string) error {
	if err := runCommandNoLog("plutil", "-replace", key, "-string", value, plistPath); err == nil {
		return nil
	}
	return runCommandNoLog("plutil", "-insert", key, "-string", value, plistPath)
}

func cloneDarwinBundle(source, target string) error {
	if err := runCommandNoLog("cp", "-cR", source, target); err == nil {
		return nil
	}
	return runCommandNoLog("cp", "-R", source, target)
}

func renderDarwinInstanceICNS(index int, outputPath string) error {
	baseFrames, _ := decodeBrowserInstanceBaseIconFrames(browserInstanceBaseIconICO)
	iconsetDir, err := os.MkdirTemp("", darwinInstanceIconsetTempPattern)
	if err != nil {
		return err
	}
	defer os.RemoveAll(iconsetDir)

	specs := []struct {
		file string
		size int
	}{
		{"icon_16x16.png", 16},
		{"icon_16x16@2x.png", 32},
		{"icon_32x32.png", 32},
		{"icon_32x32@2x.png", 64},
		{"icon_128x128.png", 128},
		{"icon_128x128@2x.png", 256},
		{"icon_256x256.png", 256},
		{"icon_256x256@2x.png", 512},
		{"icon_512x512.png", 512},
	}
	for _, spec := range specs {
		data, renderErr := renderBrowserInstanceIconPNG(spec.size, browserInstanceIconLabel(index), browserInstanceIconColor(index), baseFrames[spec.size])
		if renderErr != nil {
			return renderErr
		}
		if writeErr := os.WriteFile(filepath.Join(iconsetDir, spec.file), data, 0644); writeErr != nil {
			return writeErr
		}
	}
	if err := runCommandNoLog("iconutil", "-c", "icns", iconsetDir, "-o", outputPath); err != nil {
		return err
	}
	return nil
}

func runCommandNoLog(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %v: %s", name, err, strings.TrimSpace(string(output)))
	}
	return nil
}

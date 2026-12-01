package apppath

import (
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"trace-browser/backend/internal/fsutil"
)

const portableMarker = "portable.flag"

func hasPortableMarker(goos, root string) bool {
	if normalizeGOOS(goos) != "windows" {
		return false
	}
	info, err := os.Lstat(filepath.Join(root, portableMarker))
	return err == nil && info.Mode().IsRegular()
}

func ensurePortableLayout(root string) error {
	if !dirWritable(root) {
		return fmt.Errorf("便携模式需要对程序目录有写入权限: %s", root)
	}
	for _, path := range []string{
		"config.yaml", "proxies.yaml", "data", "data/webview", "data/updates/packages", "chrome", "logs", "logs/app.log",
		"bin", "runtime", "runtime/profile-transfers",
	} {
		if _, err := resolvePortablePath(root, path); err != nil {
			return err
		}
	}
	return nil
}

// ResolveManagedPath 解析应用托管路径。便携模式中的路径须留在程序目录内。
func ResolveManagedPath(appRoot, path string) (string, error) {
	return resolveManagedPathForOS(appRoot, path, goruntime.GOOS)
}

func resolveManagedPathForOS(appRoot, path, goos string) (string, error) {
	root := detectForOS(appRoot, goos)
	if !root.portable {
		return resolveForOS(appRoot, path, goos), nil
	}
	return resolvePortablePath(root.installRoot, path)
}

func resolvePortablePath(root, path string) (string, error) {
	input := strings.TrimSpace(path)
	if input == "" {
		return "", fmt.Errorf("便携模式的托管路径不能为空")
	}
	path = fsutil.NormalizePathInput(input)
	if path == "" {
		path = "."
	}
	if !filepath.IsAbs(path) {
		if !filepath.IsLocal(path) {
			return "", fmt.Errorf("便携模式路径必须位于程序目录内: %s", path)
		}
		path = filepath.Join(root, path)
	}
	path = filepath.Clean(path)
	if !pathWithinRoot(root, path) {
		return "", fmt.Errorf("便携模式路径必须位于程序目录内: %s", path)
	}
	canonicalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("读取便携模式程序目录失败: %w", err)
	}
	// 尚未创建的文件也须检查其现存父目录，防止目录链接将写入引到根外。
	for existing := path; ; existing = filepath.Dir(existing) {
		canonical, err := filepath.EvalSymlinks(existing)
		if err == nil {
			if !pathWithinRoot(canonicalRoot, canonical) {
				return "", fmt.Errorf("便携模式路径指向程序目录之外: %s", path)
			}
			return path, nil
		}
		if !os.IsNotExist(err) {
			return "", fmt.Errorf("读取便携模式路径失败: %w", err)
		}
		if _, statErr := os.Lstat(existing); !os.IsNotExist(statErr) {
			return "", fmt.Errorf("无法解析便携模式路径: %s: %w", existing, err)
		}
		if existing == root {
			return "", fmt.Errorf("读取便携模式程序目录失败: %w", err)
		}
	}
}

func pathWithinRoot(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(relative)
}

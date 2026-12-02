package apppath

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/fsutil"
)

// UseLegacyWindowsInstallData selects an existing Windows install-directory
// database for the current process. Call it before initializing runtime paths.
func UseLegacyWindowsInstallData(appRoot string) error {
	if runtime.GOOS != "windows" || strings.TrimSpace(appRoot) == "" {
		return fmt.Errorf("旧安装目录数据恢复仅适用于 Windows 安装版")
	}
	root := normalizeRoot(appRoot)
	uninstaller, err := os.Lstat(filepath.Join(root, "Uninstall.exe"))
	if err != nil || !uninstaller.Mode().IsRegular() || hasPortableMarker("windows", root) {
		return fmt.Errorf("旧安装目录数据恢复仅适用于 Windows 安装版")
	}
	if !dirWritable(root) {
		return fmt.Errorf("当前权限无法写入旧安装目录: %s", root)
	}
	configPath := filepath.Join(root, "config.yaml")
	if info, err := os.Lstat(configPath); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("旧安装目录配置必须是常规文件: %s", configPath)
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		return fmt.Errorf("无法读取旧安装目录配置: %w", err)
	}
	dbPath, err := legacyInstallDatabasePath(root, cfg.Database.SQLite.Path)
	if err != nil {
		return err
	}
	if !dirWritable(filepath.Dir(dbPath)) {
		return fmt.Errorf("当前权限无法写入旧数据库目录: %s", filepath.Dir(dbPath))
	}
	if err := checkLegacyInstallDatabase(dbPath); err != nil {
		return err
	}

	rootsCache.Store(buildCacheKey("windows", root), roots{installRoot: root, stateRoot: root})
	return nil
}

func legacyInstallDatabasePath(root, configuredPath string) (string, error) {
	dbPath := fsutil.NormalizePathInput(configuredPath)
	if !filepath.IsAbs(dbPath) {
		dbPath = filepath.Join(root, dbPath)
	}
	if !pathWithinRoot(root, dbPath) {
		return "", fmt.Errorf("旧数据库必须位于安装目录内: %s", dbPath)
	}
	canonicalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	canonicalDB, err := filepath.EvalSymlinks(dbPath)
	if err != nil {
		return "", fmt.Errorf("无法找到旧安装目录数据库: %w", err)
	}
	if !pathWithinRoot(canonicalRoot, canonicalDB) {
		return "", fmt.Errorf("旧数据库链接指向安装目录之外: %s", dbPath)
	}
	return dbPath, nil
}

func checkLegacyInstallDatabase(path string) error {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("未找到可用的旧安装目录数据库: %s", path)
	}
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("无法打开旧安装目录数据库进行读写: %w", err)
	}
	defer file.Close()
	const sqliteHeader = "SQLite format 3\x00"
	var header [len(sqliteHeader)]byte
	if _, err := io.ReadFull(file, header[:]); err != nil || string(header[:]) != sqliteHeader {
		return fmt.Errorf("旧安装目录数据库不是有效的 SQLite 文件: %s", path)
	}
	return nil
}

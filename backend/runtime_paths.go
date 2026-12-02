package backend

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"trace-browser/backend/internal/apppath"
)

// EnsureRuntimeLayout 为运行时准备已安装应用的用户可写目录。
func EnsureRuntimeLayout(appRoot string) error {
	return apppath.EnsureWritableLayout(appRoot)
}

// ResolveRuntimePath 将相对路径解析到安装目录或用户状态目录。
func ResolveRuntimePath(appRoot, p string) string {
	return apppath.Resolve(appRoot, p)
}

// ResolveManagedRuntimePath 解析应用托管路径，并阻止便携数据引用目录之外的文件。
func ResolveManagedRuntimePath(appRoot, p string) (string, error) {
	return apppath.ResolveManagedPath(appRoot, p)
}

// RuntimeStateRoot 返回当前运行时使用的状态目录。
func RuntimeStateRoot(appRoot string) string {
	return apppath.StateRoot(appRoot)
}

// RuntimeUsesDetachedState 表示当前是否启用了“安装目录只读、状态目录独立”的模式。
func RuntimeUsesDetachedState(appRoot string) bool {
	return apppath.IsDetached(appRoot)
}

// RuntimeUsesPortableLayout 表示当前 Windows 副本是否显式启用了便携存储。
func RuntimeUsesPortableLayout(appRoot string) bool {
	return apppath.IsPortable(appRoot)
}

// UseLegacyWindowsInstallData 为当前进程显式打开安装目录中的旧数据。
func UseLegacyWindowsInstallData(appRoot string) error {
	return apppath.UseLegacyWindowsInstallData(appRoot)
}

// PortableDirectoryID 为同一程序目录生成稳定的单实例和运行态标识。
func PortableDirectoryID(root string) string {
	if absolute, err := filepath.Abs(root); err == nil {
		root = absolute
	}
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	root = filepath.Clean(root)
	if runtime.GOOS == "windows" {
		root = strings.ToLower(root)
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(root)))
}

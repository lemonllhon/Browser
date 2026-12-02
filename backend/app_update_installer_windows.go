//go:build windows

package backend

import (
	"fmt"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32ShellExecute = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteW")
)

func launchOfficialUpdateInstaller(installerPath string, verify func() error) error {
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(installerPath)
	if err != nil {
		return err
	}
	dir, err := windows.UTF16PtrFromString(filepath.Dir(installerPath))
	if err != nil {
		return err
	}
	if verify != nil {
		// Reject writes and replacement while validating and opening the package.
		handle, err := windows.CreateFile(file, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil,
			windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
		if err != nil {
			return fmt.Errorf("无法读取当前官方安装包，请重新下载: %w", err)
		}
		defer windows.CloseHandle(handle)
		if err := verify(); err != nil {
			return err
		}
	}
	ret, _, callErr := shell32ShellExecute.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		0,
		uintptr(unsafe.Pointer(dir)),
		uintptr(windows.SW_SHOWNORMAL),
	)
	if ret > 32 {
		return nil
	}
	if callErr == windows.ERROR_CANCELLED {
		return fmt.Errorf("已取消管理员授权，可重新打开安装包: %w", callErr)
	}
	if callErr != nil && callErr != windows.ERROR_SUCCESS {
		return callErr
	}
	return fmt.Errorf("ShellExecuteW returned %d", ret)
}

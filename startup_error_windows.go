//go:build windows

package main

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func reportPortableStartupError(root string, err error) {
	reportStartupError(fmt.Sprintf("无法在便携目录启动 Trace Browser。请检查目录权限或把整个文件夹移到可写位置。\n\n%s\n%v", root, err))
}

func reportStartupError(message string) {
	fmt.Fprintln(os.Stderr, message)
	body, bodyErr := windows.UTF16PtrFromString(message)
	title, titleErr := windows.UTF16PtrFromString("Trace Browser")
	if bodyErr != nil || titleErr != nil {
		return
	}
	messageBox := windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW")
	_, _, _ = messageBox.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 0x10)
}

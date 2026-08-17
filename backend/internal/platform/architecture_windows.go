//go:build windows

package platform

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	processorArchitectureAMD64 = 9
	processorArchitectureARM64 = 12
)

// systemInfo only needs the first field of Windows SYSTEM_INFO. Keeping the
// complete native structure out of the public code also keeps this helper
// compatible with the x86, amd64 and arm64 Windows builds.
type systemInfo struct {
	processorArchitecture uint16
	reserved              uint16
	_                     [56]byte
}

func nativeWindowsArchitecture() string {
	getNativeSystemInfo := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetNativeSystemInfo")
	var info systemInfo
	if err := getNativeSystemInfo.Find(); err == nil {
		_, _, _ = getNativeSystemInfo.Call(uintptr(unsafe.Pointer(&info)))
		switch info.processorArchitecture {
		case processorArchitectureARM64:
			return "arm64"
		case processorArchitectureAMD64:
			return "amd64"
		}
	}

	// The environment fallback covers older Windows environments and 32-bit
	// processes, where PROCESSOR_ARCHITEW6432 exposes the native architecture.
	for _, key := range []string{"PROCESSOR_ARCHITEW6432", "PROCESSOR_ARCHITECTURE"} {
		if value := normalizeArchitecture(os.Getenv(key)); value != "" {
			return value
		}
	}
	return ""
}

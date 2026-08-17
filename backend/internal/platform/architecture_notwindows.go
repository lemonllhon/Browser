//go:build !windows

package platform

func nativeWindowsArchitecture() string {
	return ""
}

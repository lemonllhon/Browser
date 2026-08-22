//go:build !windows && !darwin

package backend

func setBrowserWindowsIcon(pid int, titleMarker string, iconPath string) error {
	return nil
}

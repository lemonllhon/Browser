//go:build !darwin

package platform

func nativeDarwinArchitecture() string {
	return ""
}

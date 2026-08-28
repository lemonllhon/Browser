package browser

import (
	"fmt"
	"strings"
)

var legacyProfileFingerprintArgs = map[string]struct{}{
	"--fingerprinting-canvas-image-data-noise":  {},
	"--fingerprinting-canvas-measuretext-noise": {},
	"--fingerprinting-client-rects-noise":       {},
}

func normalizeProfileFingerprintArgs(fingerprintArgs, launchArgs []string) ([]string, []string) {
	fingerprint := make([]string, 0, len(fingerprintArgs)+4)
	for _, arg := range fingerprintArgs {
		arg = strings.TrimSpace(arg)
		if arg != "" {
			fingerprint = append(fingerprint, arg)
		}
	}

	launch := make([]string, 0, len(launchArgs))
	for i := 0; i < len(launchArgs); i++ {
		arg := strings.TrimSpace(launchArgs[i])
		if arg == "" {
			continue
		}
		if !isProfileFingerprintArg(arg) {
			launch = append(launch, arg)
			continue
		}
		if isInternalProfileFingerprintArg(arg) {
			if !strings.Contains(arg, "=") && i+1 < len(launchArgs) && hasSeparateValue(launchArgs[i+1]) {
				i++
			}
			continue
		}

		key := strings.ToLower(profileFingerprintArgKey(arg))
		if !strings.Contains(arg, "=") && !isLegacyProfileFingerprintArg(arg) && i+1 < len(launchArgs) && hasSeparateValue(launchArgs[i+1]) {
			arg = fmt.Sprintf("%s=%s", arg, strings.TrimSpace(launchArgs[i+1]))
			i++
		}
		if !containsProfileFingerprintKey(fingerprint, key) {
			fingerprint = append(fingerprint, arg)
		}
	}
	return fingerprint, launch
}

// NormalizeProfileFingerprintArgs migrates fingerprint-only and internally derived
// arguments out of the persistent launch argument list.
func NormalizeProfileFingerprintArgs(fingerprintArgs, launchArgs []string) ([]string, []string) {
	return normalizeProfileFingerprintArgs(fingerprintArgs, launchArgs)
}

func copyNormalizedLaunchArgs(args []string) []string {
	_, launch := normalizeProfileFingerprintArgs(nil, args)
	return launch
}

func isProfileFingerprintArg(arg string) bool {
	normalized := strings.ToLower(strings.TrimSpace(arg))
	return normalized == "--fingerprint" ||
		strings.HasPrefix(normalized, "--fingerprint=") ||
		strings.HasPrefix(normalized, "--fingerprint-") ||
		isLegacyProfileFingerprintArg(normalized) ||
		isInternalProfileFingerprintArg(normalized)
}

func isLegacyProfileFingerprintArg(arg string) bool {
	normalized := strings.ToLower(strings.TrimSpace(arg))
	if equal := strings.Index(normalized, "="); equal >= 0 {
		normalized = normalized[:equal]
	}
	_, ok := legacyProfileFingerprintArgs[normalized]
	return ok
}

func isInternalProfileFingerprintArg(arg string) bool {
	normalized := strings.ToLower(strings.TrimSpace(arg))
	if strings.HasPrefix(normalized, "--trace-fingerprint-") {
		return true
	}
	for _, prefix := range []string{
		"--user-agent",
		"--force-device-scale-factor",
		"--touch-events",
		"--force-webrtc-ip-handling-policy",
		"--use-angle",
		"--use-webgpu-adapter",
		"--use-fake-device-for-media-stream",
	} {
		if normalized == prefix || strings.HasPrefix(normalized, prefix+"=") {
			return true
		}
	}
	for _, exact := range []string{
		"--disable-gpu",
		"--disable-gpu-compositing",
		"--enable-unsafe-swiftshader",
		"--enable-unsafe-webgpu",
		"--disable-software-rasterizer",
		"--disable-accelerated-video-decode",
		"--disable-accelerated-video-encode",
	} {
		if normalized == exact {
			return true
		}
	}
	return false
}

func profileFingerprintArgKey(arg string) string {
	if equal := strings.Index(arg, "="); equal >= 0 {
		return strings.TrimSpace(arg[:equal])
	}
	return strings.TrimSpace(arg)
}

func containsProfileFingerprintKey(args []string, key string) bool {
	if key == "" {
		return false
	}
	for _, arg := range args {
		if strings.EqualFold(profileFingerprintArgKey(arg), key) {
			return true
		}
	}
	return false
}

func hasSeparateValue(arg string) bool {
	value := strings.TrimSpace(arg)
	return value != "" && !strings.HasPrefix(value, "-")
}

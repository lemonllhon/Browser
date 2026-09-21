package backend

import (
	"fmt"
	"strings"

	"trace-browser/backend/internal/logger"
)

type managedLaunchArgSpec struct {
	prefix     string
	takesValue bool
}

var managedLaunchArgSpecs = []managedLaunchArgSpec{
	{prefix: "--user-data-dir", takesValue: true},
	{prefix: traceBrowserInstanceIndexSwitch, takesValue: true},
	{prefix: legacyBrowserInstanceIconSwitch, takesValue: true},
	{prefix: "--remote-debugging-port", takesValue: true},
	{prefix: "--remote-debugging-address", takesValue: true},
	{prefix: "--remote-debugging-pipe", takesValue: false},
	{prefix: "--proxy-server", takesValue: true},
	{prefix: "--no-proxy-server", takesValue: false},
	{prefix: "--proxy-auto-detect", takesValue: false},
	{prefix: "--proxy-pac-url", takesValue: true},
	{prefix: "--proxy-bypass-list", takesValue: true},
	{prefix: "--load-extension", takesValue: true},
	{prefix: "--disable-gpu", takesValue: false},
	{prefix: "--disable-gpu-compositing", takesValue: false},
	{prefix: "--user-agent", takesValue: true},
	{prefix: "--lang", takesValue: true},
	{prefix: "--accept-lang", takesValue: true},
	{prefix: "--timezone", takesValue: true},
	{prefix: "--force-device-scale-factor", takesValue: true},
	{prefix: "--touch-events", takesValue: true},
	{prefix: "--force-webrtc-ip-handling-policy", takesValue: true},
	{prefix: "--webrtc-ip-handling-policy", takesValue: true},
	{prefix: "--enable-quic", takesValue: false},
	{prefix: "--use-angle", takesValue: true},
	{prefix: "--use-webgpu-adapter", takesValue: true},
	{prefix: "--enable-unsafe-swiftshader", takesValue: false},
	{prefix: "--enable-unsafe-webgpu", takesValue: false},
	{prefix: "--disable-software-rasterizer", takesValue: false},
	{prefix: "--disable-accelerated-video-decode", takesValue: false},
	{prefix: "--disable-accelerated-video-encode", takesValue: false},
	{prefix: "--use-fake-device-for-media-stream", takesValue: true},
}

const proxySafeWebRTCPolicy = "disable_non_proxied_udp"

var proxyRoutingLaunchArgSpecs = []managedLaunchArgSpec{
	{prefix: "--proxy-server", takesValue: true},
	{prefix: "--no-proxy-server", takesValue: false},
	{prefix: "--proxy-auto-detect", takesValue: false},
	{prefix: "--proxy-pac-url", takesValue: true},
	{prefix: "--proxy-bypass-list", takesValue: true},
}

var proxyPrivacyLaunchArgSpecs = []managedLaunchArgSpec{
	{prefix: "--force-webrtc-ip-handling-policy", takesValue: true},
	{prefix: "--webrtc-ip-handling-policy", takesValue: true},
	{prefix: "--enable-quic", takesValue: false},
}

var legacyFingerprintLaunchArgs = map[string]struct{}{
	"--fingerprinting-canvas-image-data-noise":  {},
	"--fingerprinting-canvas-measuretext-noise": {},
	"--fingerprinting-client-rects-noise":       {},
}

func sanitizeManagedLaunchArgs(args []string) ([]string, []string) {
	if len(args) == 0 {
		return nil, nil
	}

	sanitized := make([]string, 0, len(args))
	removed := make([]string, 0, 4)

	for i := 0; i < len(args); i++ {
		arg := strings.TrimSpace(args[i])
		if arg == "" {
			continue
		}

		spec, matched := matchManagedLaunchArg(arg)
		if !matched {
			sanitized = append(sanitized, arg)
			continue
		}

		removed = appendUniqueString(removed, spec.prefix)
		if spec.takesValue && !strings.Contains(arg, "=") && i+1 < len(args) {
			next := strings.TrimSpace(args[i+1])
			if next != "" && !strings.HasPrefix(next, "-") {
				i++
			}
		}
	}

	return sanitized, removed
}

func matchManagedLaunchArg(arg string) (managedLaunchArgSpec, bool) {
	if isInternalFingerprintLaunchArg(arg) {
		return managedLaunchArgSpec{prefix: "--trace-fingerprint", takesValue: true}, true
	}
	if isLegacyFingerprintLaunchArg(arg) {
		return managedLaunchArgSpec{prefix: strings.TrimSpace(arg), takesValue: false}, true
	}
	if isManagedFingerprintLaunchArg(arg) {
		return managedLaunchArgSpec{prefix: "--fingerprint", takesValue: true}, true
	}
	for _, spec := range managedLaunchArgSpecs {
		if strings.EqualFold(arg, spec.prefix) || strings.HasPrefix(strings.ToLower(arg), strings.ToLower(spec.prefix)+"=") {
			return spec, true
		}
	}
	return managedLaunchArgSpec{}, false
}

func isManagedFingerprintLaunchArg(arg string) bool {
	normalized := strings.ToLower(strings.TrimSpace(arg))
	return normalized == "--fingerprint" ||
		strings.HasPrefix(normalized, "--fingerprint=") ||
		strings.HasPrefix(normalized, "--fingerprint-")
}

func isLegacyFingerprintLaunchArg(arg string) bool {
	normalized := strings.ToLower(strings.TrimSpace(arg))
	if eq := strings.Index(normalized, "="); eq >= 0 {
		normalized = normalized[:eq]
	}
	_, ok := legacyFingerprintLaunchArgs[normalized]
	return ok
}

func isInternalFingerprintLaunchArg(arg string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(arg)), "--trace-fingerprint-")
}

func logManagedLaunchArgOverrides(log *logger.Logger, profileId string, source string, managedArgs []string) {
	if log == nil || len(managedArgs) == 0 {
		return
	}
	log.Warn("忽略由系统接管的浏览器启动参数",
		logger.F("profile_id", profileId),
		logger.F("source", source),
		logger.F("managed_args", managedArgs),
	)
}

func appendUniqueString(items []string, value string) []string {
	for _, item := range items {
		if strings.EqualFold(item, value) {
			return items
		}
	}
	return append(items, value)
}

func sanitizeProxyLaunchArgs(args []string, includePrivacy bool) ([]string, []string) {
	if len(args) == 0 {
		return nil, nil
	}

	sanitized := make([]string, 0, len(args))
	removed := make([]string, 0, 4)
	specs := proxyRoutingLaunchArgSpecs
	if includePrivacy {
		specs = append(append([]managedLaunchArgSpec{}, specs...), proxyPrivacyLaunchArgSpecs...)
	}

	for i := 0; i < len(args); i++ {
		arg := strings.TrimSpace(args[i])
		if arg == "" {
			continue
		}
		spec, matched := matchLaunchArgSpec(arg, specs)
		if !matched {
			sanitized = append(sanitized, arg)
			continue
		}

		removed = appendUniqueString(removed, spec.prefix)
		if spec.takesValue && !strings.Contains(arg, "=") && i+1 < len(args) {
			next := strings.TrimSpace(args[i+1])
			if next != "" && !strings.HasPrefix(next, "-") {
				i++
			}
		}
	}

	return sanitized, removed
}

func matchLaunchArgSpec(arg string, specs []managedLaunchArgSpec) (managedLaunchArgSpec, bool) {
	for _, spec := range specs {
		if strings.EqualFold(arg, spec.prefix) || strings.HasPrefix(strings.ToLower(arg), strings.ToLower(spec.prefix)+"=") {
			return spec, true
		}
	}
	return managedLaunchArgSpec{}, false
}

func appendEffectiveProxyLaunchArgs(args []string, effectiveProxy string) []string {
	proxy := strings.TrimSpace(effectiveProxy)
	if proxy == "" {
		return args
	}

	if strings.EqualFold(proxy, "direct://") {
		sanitized, _ := sanitizeProxyLaunchArgs(args, false)
		return append(sanitized, "--proxy-server=direct://")
	}

	// Remove every user/fingerprint override before adding the final system
	// policy. This makes proxy routing fail closed even when a profile contains
	// PAC, bypass-list, QUIC, or permissive WebRTC arguments.
	sanitized, _ := sanitizeProxyLaunchArgs(args, true)
	sanitized = append(sanitized, fmt.Sprintf("--proxy-server=%s", proxy))
	if !hasLaunchArgValue(sanitized, "--disable-quic") {
		sanitized = append(sanitized, "--disable-quic")
	}
	sanitized = append(sanitized,
		"--force-webrtc-ip-handling-policy="+proxySafeWebRTCPolicy,
		"--webrtc-ip-handling-policy="+proxySafeWebRTCPolicy,
	)
	return sanitized
}

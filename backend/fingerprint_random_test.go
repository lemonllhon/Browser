package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveFingerprintArgsForLaunchAutoHardwareKeepsLocaleAndLocalizesFonts(t *testing.T) {
	got := resolveFingerprintArgsForLaunch([]string{
		"--fingerprint-auto-hardware=true",
		"--fingerprint-region=JP",
		"--lang=ja-JP",
		"--timezone=Asia/Tokyo",
	})

	if containsLaunchArg(got, "--fingerprint-auto-hardware=true") {
		t.Fatalf("auto hardware marker should not be passed to browser: %v", got)
	}
	if containsLaunchArg(got, "--fingerprint-region=JP") {
		t.Fatalf("region marker should not be passed to browser: %v", got)
	}
	if !containsLaunchArg(got, "--lang=ja-JP") || !containsLaunchArg(got, "--timezone=Asia/Tokyo") {
		t.Fatalf("locale args should be preserved: %v", got)
	}

	fonts := launchArgValue(got, "--fingerprint-fonts")
	if fonts == "" {
		t.Fatalf("expected localized fonts arg: %v", got)
	}
	if !containsAnyFold(fonts, []string{"Yu Gothic", "Meiryo", "Hiragino", "Noto Sans CJK JP", "Noto Sans JP"}) {
		t.Fatalf("expected Japanese font candidates, got %q", fonts)
	}
}

func TestResolveFingerprintArgsForLaunchAutoHardwareDoesNotOverrideExplicitHardware(t *testing.T) {
	got := resolveFingerprintArgsForLaunch([]string{
		"--fingerprint-auto-hardware=true",
		"--lang=zh-CN",
		"--fingerprint-platform=mac",
		"--fingerprint-webgl-vendor=Apple",
		"--fingerprint-device-memory=16",
	})

	if value := launchArgValue(got, "--fingerprint-platform"); value != "mac" {
		t.Fatalf("explicit platform should be preserved, got %q in %v", value, got)
	}
	if value := launchArgValue(got, "--fingerprint-webgl-vendor"); value != "Apple" {
		t.Fatalf("explicit WebGL vendor should be preserved, got %q in %v", value, got)
	}
	if value := launchArgValue(got, "--fingerprint-device-memory"); value != "16" {
		t.Fatalf("explicit device memory should be preserved, got %q in %v", value, got)
	}
}

func TestResolveFingerprintArgsForLaunchAutoHardwareFollowsExplicitPlatform(t *testing.T) {
	got := resolveFingerprintArgsForLaunch([]string{
		"--fingerprint-auto-hardware=true",
		"--fingerprint-platform=macos",
		"--lang=ja-JP",
	})

	if value := launchArgValue(got, "--fingerprint-platform"); value != "macos" {
		t.Fatalf("explicit platform should be preserved, got %q in %v", value, got)
	}
	if value := launchArgValue(got, "--fingerprint-webgl-vendor"); value != "Apple" {
		t.Fatalf("macOS auto hardware should use Apple graphics, got %q in %v", value, got)
	}
}

func TestValidateFingerprintArgsForLaunch(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want bool
	}{
		{name: "platform is required", args: []string{"--fingerprint=123"}, want: false},
		{name: "valid platform", args: []string{"--fingerprint-platform=macos"}, want: true},
		{name: "legacy platform alias", args: []string{"--fingerprint-platform=mac"}, want: true},
		{name: "valid absolute report", args: []string{"--fingerprint-platform=windows", "--fingerprint-profile-report=" + filepath.Join(os.TempDir(), "reports", "profile.json")}, want: true},
		{name: "invalid platform", args: []string{"--fingerprint-platform=android"}, want: false},
		{name: "report requires platform", args: []string{"--fingerprint-profile-report=C:\\reports\\profile.json"}, want: false},
		{name: "relative report", args: []string{"--fingerprint-platform=windows", "--fingerprint-profile-report=reports\\profile.json"}, want: false},
		{name: "relative font directory", args: []string{"--fingerprint-platform=windows", "--fingerprint-font-dir=fonts"}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validateFingerprintArgsForLaunch(tt.args) == nil; got != tt.want {
				t.Fatalf("validateFingerprintArgsForLaunch(%v) success=%v, want %v", tt.args, got, tt.want)
			}
		})
	}
}

func containsLaunchArg(args []string, target string) bool {
	for _, arg := range args {
		if arg == target {
			return true
		}
	}
	return false
}

func launchArgValue(args []string, key string) string {
	prefix := key + "="
	for _, arg := range args {
		if strings.HasPrefix(arg, prefix) {
			return strings.TrimPrefix(arg, prefix)
		}
	}
	return ""
}

func containsAnyFold(value string, needles []string) bool {
	normalized := strings.ToLower(value)
	for _, needle := range needles {
		if strings.Contains(normalized, strings.ToLower(needle)) {
			return true
		}
	}
	return false
}

package browser

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestNewFingerprintRootSeedIsSecureShapeAndUnique(t *testing.T) {
	first, err := NewFingerprintRootSeed()
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewFingerprintRootSeed()
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 64 || len(second) != 64 || first == second {
		t.Fatalf("unexpected seeds: %q %q", first, second)
	}
	if projection := (FingerprintIntent{}).Projection(first); !projection.SeedGenerated || len(projection.SeedDigest) != 16 {
		t.Fatalf("unexpected projection: %#v", projection)
	}
}

func TestValidateFingerprintIntentModeMatrix(t *testing.T) {
	value := 8
	tests := []struct {
		name    string
		intent  FingerprintIntent
		wantErr string
	}{
		{name: "platform auto", intent: FingerprintIntent{RequestedPlatform: "windows", RequestedProfileMode: "auto"}},
		{name: "platform manual", intent: FingerprintIntent{RequestedPlatform: "linux", RequestedProfileMode: "manual", ManualConstraints: FingerprintManualConstraints{HardwareConcurrency: &value}}},
		{name: "native", intent: FingerprintIntent{RequestedGPUMode: "native"}},
		{name: "swiftshader", intent: FingerprintIntent{RequestedGPUMode: "swiftshader"}},
		{name: "warp", intent: FingerprintIntent{RequestedGPUMode: "warp"}},
		{name: "manual empty", intent: FingerprintIntent{RequestedPlatform: "windows", RequestedProfileMode: "manual"}, wantErr: "fingerprint-manual-constraint-required"},
		{name: "auto constraints", intent: FingerprintIntent{RequestedPlatform: "windows", RequestedProfileMode: "auto", ManualConstraints: FingerprintManualConstraints{HardwareConcurrency: &value}}, wantErr: "fingerprint-auto-manual-constraints-conflict"},
		{name: "platform gpu", intent: FingerprintIntent{RequestedPlatform: "windows", RequestedProfileMode: "auto", RequestedGPUMode: "native"}, wantErr: "fingerprint-gpu-mode-conflicts-with-platform"},
		{name: "no platform constraints", intent: FingerprintIntent{RequestedGPUMode: "native", ManualConstraints: FingerprintManualConstraints{HardwareConcurrency: &value}}, wantErr: "fingerprint-profile-fields-require-platform"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateFingerprintIntent(NormalizeFingerprintIntent(test.intent))
			if test.wantErr == "" && err != nil {
				t.Fatal(err)
			}
			if test.wantErr != "" && (err == nil || err.Error() != test.wantErr) {
				t.Fatalf("got %v want %s", err, test.wantErr)
			}
		})
	}
}

func TestFinalizeFingerprintCLI(t *testing.T) {
	seed := strings.Repeat("ab", 32)
	concurrency := 8
	dpr := 2.0
	tests := []struct {
		name   string
		intent FingerprintIntent
		want   []string
	}{
		{name: "auto", intent: FingerprintIntent{RequestedPlatform: "windows", RequestedProfileMode: "auto"}, want: []string{"--fingerprint=" + seed, "--fingerprint-platform=windows", "--fingerprint-profile-mode=auto", "--fingerprint-do-not-track=false"}},
		{name: "manual", intent: FingerprintIntent{RequestedPlatform: "macos", RequestedProfileMode: "manual", ManualConstraints: FingerprintManualConstraints{Architecture: "arm64", HardwareConcurrency: &concurrency, DPR: &dpr}}, want: []string{"--fingerprint=" + seed, "--fingerprint-platform=macos", "--fingerprint-profile-mode=manual", "--fingerprint-architecture=arm64", "--fingerprint-hardware-concurrency=8", "--fingerprint-dpr=2", "--fingerprint-do-not-track=false"}},
		{name: "native omitted", intent: FingerprintIntent{RequestedGPUMode: "native"}, want: []string{"--fingerprint=" + seed, "--fingerprint-do-not-track=false"}},
		{name: "software", intent: FingerprintIntent{RequestedGPUMode: "swiftshader"}, want: []string{"--fingerprint=" + seed, "--fingerprint-gpu-mode=swiftshader", "--fingerprint-do-not-track=false"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := FinalizeFingerprintCLI(test.intent, seed)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("got %#v want %#v", got, test.want)
			}
		})
	}
}

func TestPreflightLegacyFingerprint(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		platform    string
		profileMode string
		gpuMode     string
		blocked     bool
	}{
		{name: "auto discards hardware", args: []string{"--fingerprint-platform=windows", "--fingerprint-auto-hardware=true", "--fingerprint-webgl-vendor=NVIDIA"}, platform: "windows", profileMode: "auto"},
		{name: "manual keeps constraints", args: []string{"--fingerprint-platform=linux", "--fingerprint-architecture=x64"}, platform: "linux", profileMode: "manual"},
		{name: "swiftshader", args: []string{"--use-angle=swiftshader", "--use-webgpu-adapter=swiftshader"}, gpuMode: "swiftshader"},
		{name: "swiftshader separated values", args: []string{"--use-angle", "swiftshader", "--use-webgpu-adapter", "swiftshader"}, gpuMode: "swiftshader"},
		{name: "warp", args: []string{"--use-angle=d3d11-warp", "--use-webgpu-adapter=disabled"}, gpuMode: "warp"},
		{name: "platform separated value", args: []string{"--fingerprint-platform", "windows", "--fingerprint-auto-hardware", "true"}, platform: "windows", profileMode: "auto"},
		{name: "native proof", args: []string{"--fingerprint-gpu-mode=native"}, gpuMode: "native"},
		{name: "ambiguous", args: []string{"--fingerprint=123"}, blocked: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := PreflightLegacyFingerprint(test.args)
			if got.Intent.RequestedPlatform != test.platform || got.Intent.RequestedProfileMode != test.profileMode || got.Intent.RequestedGPUMode != test.gpuMode || got.Blocked != test.blocked {
				t.Fatalf("unexpected preflight: %#v", got)
			}
			if got.Blocked && got.Intent.RequestedGPUMode != "" {
				t.Fatalf("ambiguous legacy GPU intent must remain unresolved: %#v", got)
			}
		})
	}
}

func TestPreflightLegacyFingerprintDropsAutoPlaceholdersFromManualConstraints(t *testing.T) {
	preflight := PreflightLegacyFingerprint([]string{
		"--fingerprint-platform=windows",
		"--fingerprint-profile-mode=manual",
		"--fingerprint-platform-version=auto",
		"--fingerprint-architecture=auto",
		"--fingerprint-brand=chrome",
	})

	if preflight.Intent.RequestedProfileMode != "manual" || preflight.Intent.ManualConstraints.Brand != "chrome" {
		t.Fatalf("expected the real manual constraint to survive migration: %#v", preflight.Intent)
	}
	if preflight.Intent.ManualConstraints.PlatformVersion != "" || preflight.Intent.ManualConstraints.Architecture != "" {
		t.Fatalf("legacy auto placeholders became hard constraints: %#v", preflight.Intent.ManualConstraints)
	}
	if err := ValidateFingerprintIntent(preflight.Intent); err != nil {
		t.Fatalf("migrated legacy intent should validate: %v", err)
	}
}

func TestValidateFingerprintIntentRejectsMalformedManualConstraints(t *testing.T) {
	negative := -1
	nan := math.NaN()
	tests := []FingerprintManualConstraints{
		{Architecture: "mips"},
		{HardwareConcurrency: &negative},
		{TouchPoints: &negative},
		{DPR: &nan},
		{ScreenSize: "1920x1080"},
		{MediaDevices: "1,1"},
	}
	for _, constraints := range tests {
		intent := NormalizeFingerprintIntent(FingerprintIntent{RequestedPlatform: "windows", RequestedProfileMode: "manual", ManualConstraints: constraints})
		if err := ValidateFingerprintIntent(intent); err == nil {
			t.Fatalf("expected malformed constraints to fail: %#v", constraints)
		}
	}
}

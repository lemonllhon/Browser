package browser

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const FingerprintContractVersion = 2

type FingerprintManualConstraints struct {
	PlatformVersion     string   `json:"platformVersion,omitempty"`
	Architecture        string   `json:"architecture,omitempty"`
	Brand               string   `json:"brand,omitempty"`
	ColorDepth          *int     `json:"colorDepth,omitempty"`
	HardwareConcurrency *int     `json:"hardwareConcurrency,omitempty"`
	DeviceMemory        *int     `json:"deviceMemory,omitempty"`
	TouchPoints         *int     `json:"touchPoints,omitempty"`
	CanvasNoise         *bool    `json:"canvasNoise,omitempty"`
	WebGLVendor         string   `json:"webglVendor,omitempty"`
	WebGLRenderer       string   `json:"webglRenderer,omitempty"`
	AudioNoise          *bool    `json:"audioNoise,omitempty"`
	Fonts               string   `json:"fonts,omitempty"`
	MediaDevices        string   `json:"mediaDevices,omitempty"`
	ScreenSize          string   `json:"screenSize,omitempty"`
	DPR                 *float64 `json:"dpr,omitempty"`
}

type FingerprintLocaleIntent struct {
	Region   string `json:"region,omitempty"`
	Lang     string `json:"lang,omitempty"`
	Timezone string `json:"timezone,omitempty"`
}

type FingerprintWindowIntent struct {
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
}

type FingerprintPrivacyIntent struct {
	WebRTCPolicy string `json:"webrtcPolicy,omitempty"`
	DoNotTrack   bool   `json:"doNotTrack"`
}

type FingerprintMigration struct {
	Status           string   `json:"status"`
	Reason           string   `json:"reason,omitempty"`
	LegacySnapshotID string   `json:"legacySnapshotId,omitempty"`
	Warnings         []string `json:"warnings"`
	JournalRevision  int      `json:"journalRevision"`
}

type FingerprintIntent struct {
	ContractVersion      int                          `json:"contractVersion"`
	RequestedPlatform    string                       `json:"requestedPlatform,omitempty"`
	RequestedProfileMode string                       `json:"requestedProfileMode,omitempty"`
	RequestedGPUMode     string                       `json:"requestedGpuMode,omitempty"`
	ManualConstraints    FingerprintManualConstraints `json:"manualConstraints"`
	LocaleIntent         FingerprintLocaleIntent      `json:"localeIntent"`
	WindowIntent         FingerprintWindowIntent      `json:"windowIntent"`
	PrivacyIntent        FingerprintPrivacyIntent     `json:"privacyIntent"`
	Migration            FingerprintMigration         `json:"migration"`
}

type FingerprintIntentProjection struct {
	FingerprintIntent
	SeedGenerated bool   `json:"seedGenerated"`
	SeedDigest    string `json:"seedDigest,omitempty"`
}

type FingerprintRuntimeProjection struct {
	RequestedPlatform             string `json:"requestedPlatform,omitempty"`
	EffectivePlatform             string `json:"effectivePlatform,omitempty"`
	RequestedProfileMode          string `json:"requestedProfileMode,omitempty"`
	EffectiveProfileMode          string `json:"effectiveProfileMode,omitempty"`
	RequestedGPUMode              string `json:"requestedGpuMode,omitempty"`
	EffectiveGPUMode              string `json:"effectiveGpuMode,omitempty"`
	ConfigurationFallbackOccurred bool   `json:"configurationFallbackOccurred"`
	ConfigurationFallbackReason   string `json:"configurationFallbackReason,omitempty"`
	RuntimeFallbackOccurred       bool   `json:"runtimeFallbackOccurred"`
	RuntimeFallbackReason         string `json:"runtimeFallbackReason,omitempty"`
	EffectiveRuntimeStatus        string `json:"effectiveRuntimeStatus,omitempty"`
	IsolationLevel                string `json:"isolationLevel,omitempty"`
	PersonaID                     string `json:"personaId,omitempty"`
	PresentationGPU               string `json:"presentationGpu,omitempty"`
	ExecutionGPU                  string `json:"executionGpu,omitempty"`
}

type FingerprintLegacyPreflight struct {
	Intent          FingerprintIntent `json:"intent"`
	Warnings        []string          `json:"warnings"`
	Blocked         bool              `json:"blocked"`
	Reason          string            `json:"reason,omitempty"`
	LegacyArgsCount int               `json:"legacyArgsCount"`
}

func NewFingerprintRootSeed() (string, error) {
	seed := make([]byte, 32)
	if _, err := rand.Read(seed); err != nil {
		return "", fmt.Errorf("generate fingerprint root seed: %w", err)
	}
	return hex.EncodeToString(seed), nil
}

func FingerprintSeedDigest(seed string) string {
	if seed == "" {
		return ""
	}
	digest := sha256.Sum256([]byte(seed))
	return hex.EncodeToString(digest[:8])
}

func (intent FingerprintIntent) Projection(seed string) FingerprintIntentProjection {
	intent.Migration.Warnings = append([]string{}, intent.Migration.Warnings...)
	return FingerprintIntentProjection{
		FingerprintIntent: intent,
		SeedGenerated:     seed != "",
		SeedDigest:        FingerprintSeedDigest(seed),
	}
}

func (constraints FingerprintManualConstraints) Empty() bool {
	return constraints.PlatformVersion == "" && constraints.Architecture == "" && constraints.Brand == "" &&
		constraints.ColorDepth == nil && constraints.HardwareConcurrency == nil && constraints.DeviceMemory == nil &&
		constraints.TouchPoints == nil && constraints.CanvasNoise == nil && constraints.WebGLVendor == "" &&
		constraints.WebGLRenderer == "" && constraints.AudioNoise == nil && constraints.Fonts == "" &&
		constraints.MediaDevices == "" && constraints.ScreenSize == "" && constraints.DPR == nil
}

func NormalizeFingerprintIntent(intent FingerprintIntent) FingerprintIntent {
	if intent.ContractVersion == 0 {
		intent.ContractVersion = FingerprintContractVersion
	}
	intent.RequestedPlatform = normalizeV2Platform(intent.RequestedPlatform)
	intent.RequestedProfileMode = strings.ToLower(strings.TrimSpace(intent.RequestedProfileMode))
	intent.RequestedGPUMode = strings.ToLower(strings.TrimSpace(intent.RequestedGPUMode))
	if intent.RequestedPlatform != "" && intent.RequestedProfileMode == "" {
		intent.RequestedProfileMode = "auto"
	}
	if intent.RequestedPlatform == "" && intent.RequestedGPUMode == "" && intent.Migration.Status != "needs-user-resolution" {
		intent.RequestedGPUMode = "native"
	}
	intent.LocaleIntent.Region = strings.TrimSpace(intent.LocaleIntent.Region)
	intent.LocaleIntent.Lang = strings.TrimSpace(intent.LocaleIntent.Lang)
	intent.LocaleIntent.Timezone = strings.TrimSpace(intent.LocaleIntent.Timezone)
	intent.PrivacyIntent.WebRTCPolicy = strings.TrimSpace(intent.PrivacyIntent.WebRTCPolicy)
	if intent.Migration.Status == "" {
		intent.Migration.Status = "current"
	}
	if intent.Migration.JournalRevision == 0 {
		intent.Migration.JournalRevision = 1
	}
	if intent.Migration.Warnings == nil {
		intent.Migration.Warnings = []string{}
	}
	return intent
}

func ValidateFingerprintIntent(intent FingerprintIntent) error {
	if intent.ContractVersion != FingerprintContractVersion {
		return fmt.Errorf("fingerprint-contract-version-invalid")
	}
	intent = NormalizeFingerprintIntent(intent)
	if intent.Migration.Status == "needs-user-resolution" {
		return fmt.Errorf("fingerprint-migration-needs-user-resolution")
	}
	if intent.RequestedPlatform != "" {
		if intent.RequestedPlatform != "windows" && intent.RequestedPlatform != "linux" && intent.RequestedPlatform != "macos" {
			return fmt.Errorf("fingerprint-platform-invalid")
		}
		if intent.RequestedGPUMode != "" {
			return fmt.Errorf("fingerprint-gpu-mode-conflicts-with-platform")
		}
		if intent.RequestedProfileMode != "auto" && intent.RequestedProfileMode != "manual" {
			return fmt.Errorf("fingerprint-profile-mode-invalid")
		}
		if intent.RequestedProfileMode == "auto" && !intent.ManualConstraints.Empty() {
			return fmt.Errorf("fingerprint-auto-manual-constraints-conflict")
		}
		if intent.RequestedProfileMode == "manual" && intent.ManualConstraints.Empty() {
			return fmt.Errorf("fingerprint-manual-constraint-required")
		}
	} else {
		if intent.RequestedProfileMode != "" || !intent.ManualConstraints.Empty() {
			return fmt.Errorf("fingerprint-profile-fields-require-platform")
		}
		if intent.RequestedGPUMode != "native" && intent.RequestedGPUMode != "swiftshader" && intent.RequestedGPUMode != "warp" {
			return fmt.Errorf("fingerprint-gpu-mode-invalid")
		}
	}
	if intent.WindowIntent.Width < 0 || intent.WindowIntent.Height < 0 || (intent.WindowIntent.Width == 0) != (intent.WindowIntent.Height == 0) {
		return fmt.Errorf("fingerprint-window-size-invalid")
	}
	if intent.ManualConstraints.DPR != nil && *intent.ManualConstraints.DPR <= 0 {
		return fmt.Errorf("fingerprint-dpr-invalid")
	}
	if err := validateManualConstraintFormats(intent.ManualConstraints); err != nil {
		return err
	}
	return nil
}

func validateManualConstraintFormats(constraints FingerprintManualConstraints) error {
	if constraints.Architecture != "" && constraints.Architecture != "x64" && constraints.Architecture != "arm64" {
		return fmt.Errorf("fingerprint-architecture-invalid")
	}
	for _, value := range []*int{constraints.ColorDepth, constraints.HardwareConcurrency, constraints.DeviceMemory} {
		if value != nil && *value <= 0 {
			return fmt.Errorf("fingerprint-positive-constraint-invalid")
		}
	}
	if constraints.TouchPoints != nil && *constraints.TouchPoints < 0 {
		return fmt.Errorf("fingerprint-touch-points-invalid")
	}
	if constraints.DPR != nil && (math.IsNaN(*constraints.DPR) || math.IsInf(*constraints.DPR, 0) || *constraints.DPR <= 0) {
		return fmt.Errorf("fingerprint-dpr-invalid")
	}
	if constraints.ScreenSize != "" && !validPositivePair(constraints.ScreenSize) {
		return fmt.Errorf("fingerprint-screen-size-invalid")
	}
	if constraints.MediaDevices != "" && !validNonNegativeTriple(constraints.MediaDevices) {
		return fmt.Errorf("fingerprint-media-devices-invalid")
	}
	return nil
}

func validPositivePair(value string) bool {
	parts := strings.Split(value, ",")
	if len(parts) != 2 {
		return false
	}
	for _, part := range parts {
		parsed, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || parsed <= 0 {
			return false
		}
	}
	return true
}

func validNonNegativeTriple(value string) bool {
	parts := strings.Split(value, ",")
	if len(parts) != 3 {
		return false
	}
	for _, part := range parts {
		parsed, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || parsed < 0 {
			return false
		}
	}
	return true
}

func FinalizeFingerprintCLI(intent FingerprintIntent, seed string) ([]string, error) {
	intent = NormalizeFingerprintIntent(intent)
	if err := ValidateFingerprintIntent(intent); err != nil {
		return nil, err
	}
	if len(seed) != 64 {
		return nil, fmt.Errorf("fingerprint-root-seed-invalid")
	}
	if _, err := hex.DecodeString(seed); err != nil {
		return nil, fmt.Errorf("fingerprint-root-seed-invalid")
	}
	args := []string{"--fingerprint=" + seed}
	if intent.RequestedPlatform != "" {
		args = append(args, "--fingerprint-platform="+intent.RequestedPlatform, "--fingerprint-profile-mode="+intent.RequestedProfileMode)
		if intent.RequestedProfileMode == "manual" {
			args = appendManualConstraintArgs(args, intent.ManualConstraints)
		}
	} else if intent.RequestedGPUMode != "native" {
		args = append(args, "--fingerprint-gpu-mode="+intent.RequestedGPUMode)
	}
	if intent.LocaleIntent.Lang != "" {
		args = append(args, "--lang="+intent.LocaleIntent.Lang)
	}
	if intent.LocaleIntent.Timezone != "" {
		args = append(args, "--timezone="+intent.LocaleIntent.Timezone)
	}
	if intent.WindowIntent.Width > 0 {
		args = append(args, fmt.Sprintf("--window-size=%d,%d", intent.WindowIntent.Width, intent.WindowIntent.Height))
	}
	if intent.PrivacyIntent.WebRTCPolicy != "" {
		args = append(args, "--webrtc-ip-handling-policy="+intent.PrivacyIntent.WebRTCPolicy)
	}
	args = append(args, "--fingerprint-do-not-track="+strconv.FormatBool(intent.PrivacyIntent.DoNotTrack))
	return args, nil
}

func appendManualConstraintArgs(args []string, constraints FingerprintManualConstraints) []string {
	stringsByArg := []struct{ key, value string }{
		{"--fingerprint-platform-version", constraints.PlatformVersion},
		{"--fingerprint-architecture", constraints.Architecture},
		{"--fingerprint-brand", constraints.Brand},
		{"--fingerprint-webgl-vendor", constraints.WebGLVendor},
		{"--fingerprint-webgl-renderer", constraints.WebGLRenderer},
		{"--fingerprint-fonts", constraints.Fonts},
		{"--fingerprint-media-devices", constraints.MediaDevices},
		{"--fingerprint-screen-size", constraints.ScreenSize},
	}
	for _, item := range stringsByArg {
		if strings.TrimSpace(item.value) != "" {
			args = append(args, item.key+"="+strings.TrimSpace(item.value))
		}
	}
	intsByArg := []struct {
		key   string
		value *int
	}{
		{"--fingerprint-color-depth", constraints.ColorDepth},
		{"--fingerprint-hardware-concurrency", constraints.HardwareConcurrency},
		{"--fingerprint-device-memory", constraints.DeviceMemory},
		{"--fingerprint-touch-points", constraints.TouchPoints},
	}
	for _, item := range intsByArg {
		if item.value != nil {
			args = append(args, item.key+"="+strconv.Itoa(*item.value))
		}
	}
	boolsByArg := []struct {
		key   string
		value *bool
	}{
		{"--fingerprint-canvas-noise", constraints.CanvasNoise},
		{"--fingerprint-audio-noise", constraints.AudioNoise},
	}
	for _, item := range boolsByArg {
		if item.value != nil {
			args = append(args, item.key+"="+strconv.FormatBool(*item.value))
		}
	}
	if constraints.DPR != nil {
		args = append(args, "--fingerprint-dpr="+strconv.FormatFloat(*constraints.DPR, 'f', -1, 64))
	}
	return args
}

func PreflightLegacyFingerprint(args []string, launchArgs ...[]string) FingerprintLegacyPreflight {
	intent := NormalizeFingerprintIntent(FingerprintIntent{})
	values := make(map[string]string)
	warnings := []string{}
	if len(launchArgs) > 0 {
		args = append(append([]string{}, args...), launchArgs[0]...)
	}
	legacyArgsCount := len(args)
	for _, raw := range coalesceLegacyFingerprintArgs(args) {
		key, value := splitLegacyFingerprintArg(raw)
		if key == "" {
			continue
		}
		values[key] = value
		switch key {
		case "--fingerprint-font-mode":
			warnings = append(warnings, "legacy-font-mode-retired")
		case "--fingerprinting-canvas-image-data-noise", "--fingerprinting-canvas-measuretext-noise":
			warnings = append(warnings, "legacy-canvas-policy-merged")
		case "--fingerprinting-client-rects-noise":
			warnings = append(warnings, "legacy-client-rects-retired")
		}
	}
	platform := normalizeV2Platform(values["--fingerprint-platform"])
	intent.RequestedPlatform = platform
	manual := legacyManualConstraints(values)
	if platform != "" {
		intent.RequestedGPUMode = ""
		if strings.EqualFold(values["--fingerprint-auto-hardware"], "true") || manual.Empty() {
			intent.RequestedProfileMode = "auto"
			intent.ManualConstraints = FingerprintManualConstraints{}
		} else {
			intent.RequestedProfileMode = "manual"
			intent.ManualConstraints = manual
		}
	} else {
		intent.RequestedProfileMode = ""
		intent.ManualConstraints = FingerprintManualConstraints{}
		gpuMode, proven := classifyLegacyGPUMode(values)
		if !proven {
			intent.Migration.Status = "needs-user-resolution"
			intent.Migration.Reason = "legacy-gpu-intent-ambiguous"
			intent.RequestedGPUMode = ""
			intent.Migration.Warnings = append(warnings, "legacy-gpu-intent-ambiguous")
			return FingerprintLegacyPreflight{Intent: intent, Warnings: intent.Migration.Warnings, Blocked: true, Reason: intent.Migration.Reason, LegacyArgsCount: legacyArgsCount}
		}
		intent.RequestedGPUMode = gpuMode
	}
	intent.Migration.Status = "preflight-ready"
	intent.Migration.Warnings = warnings
	return FingerprintLegacyPreflight{Intent: intent, Warnings: warnings, LegacyArgsCount: legacyArgsCount}
}

func coalesceLegacyFingerprintArgs(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		raw := strings.TrimSpace(args[i])
		if raw == "" {
			continue
		}
		if isProfileFingerprintArg(raw) && !strings.Contains(raw, "=") && i+1 < len(args) && hasSeparateValue(args[i+1]) {
			raw += "=" + strings.TrimSpace(args[i+1])
			i++
		}
		out = append(out, raw)
	}
	return out
}

// PrepareFingerprintProfileForRead captures legacy evidence before removing managed launch flags.
func PrepareFingerprintProfileForRead(profile *Profile) {
	if profile == nil {
		return
	}
	if profile.FingerprintRootSeed == "" && len(profile.fingerprintLegacyEvidence) == 0 {
		profile.fingerprintLegacyEvidence = append(append([]string{}, profile.FingerprintArgs...), profile.LaunchArgs...)
	}
	profile.FingerprintArgs, profile.LaunchArgs = normalizeProfileFingerprintArgs(profile.FingerprintArgs, profile.LaunchArgs)
	if profile.FingerprintIntent.ContractVersion == FingerprintContractVersion {
		profile.FingerprintIntent = profile.FingerprintIntent.FingerprintIntent.Projection(profile.FingerprintRootSeed)
		return
	}
	preflight := PreflightLegacyFingerprint(profileLegacyFingerprintEvidence(profile))
	profile.FingerprintIntent = preflight.Intent.Projection("")
}

func profileLegacyFingerprintEvidence(profile *Profile) []string {
	if len(profile.fingerprintLegacyEvidence) > 0 {
		return append([]string{}, profile.fingerprintLegacyEvidence...)
	}
	if len(profile.FingerprintLegacySnapshot) > 0 {
		return append([]string{}, profile.FingerprintLegacySnapshot...)
	}
	return append(append([]string{}, profile.FingerprintArgs...), profile.LaunchArgs...)
}

func splitLegacyFingerprintArg(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	if equal := strings.Index(raw, "="); equal >= 0 {
		return strings.ToLower(strings.TrimSpace(raw[:equal])), strings.TrimSpace(raw[equal+1:])
	}
	return strings.ToLower(raw), ""
}

func legacyManualConstraints(values map[string]string) FingerprintManualConstraints {
	constraints := FingerprintManualConstraints{
		PlatformVersion: values["--fingerprint-platform-version"], Architecture: values["--fingerprint-architecture"], Brand: values["--fingerprint-brand"],
		WebGLVendor: values["--fingerprint-webgl-vendor"], WebGLRenderer: values["--fingerprint-webgl-renderer"], Fonts: values["--fingerprint-fonts"],
		MediaDevices: values["--fingerprint-media-devices"], ScreenSize: values["--fingerprint-screen-size"],
	}
	if strings.EqualFold(strings.TrimSpace(constraints.PlatformVersion), "auto") {
		constraints.PlatformVersion = ""
	}
	if strings.EqualFold(strings.TrimSpace(constraints.Architecture), "auto") {
		constraints.Architecture = ""
	}
	constraints.ColorDepth = parseLegacyInt(values["--fingerprint-color-depth"])
	constraints.HardwareConcurrency = parseLegacyInt(values["--fingerprint-hardware-concurrency"])
	constraints.DeviceMemory = parseLegacyInt(values["--fingerprint-device-memory"])
	constraints.TouchPoints = parseLegacyInt(values["--fingerprint-touch-points"])
	constraints.CanvasNoise = parseLegacyBool(values["--fingerprint-canvas-noise"])
	constraints.AudioNoise = parseLegacyBool(values["--fingerprint-audio-noise"])
	if value, err := strconv.ParseFloat(values["--fingerprint-dpr"], 64); err == nil && value > 0 {
		constraints.DPR = &value
	}
	return constraints
}

func parseLegacyInt(value string) *int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return nil
	}
	return &parsed
}

func parseLegacyBool(value string) *bool {
	if value != "true" && value != "false" {
		return nil
	}
	parsed := value == "true"
	return &parsed
}

func classifyLegacyGPUMode(values map[string]string) (string, bool) {
	angle := strings.ToLower(values["--use-angle"])
	webgpu := strings.ToLower(values["--use-webgpu-adapter"])
	if angle == "swiftshader" && (webgpu == "" || webgpu == "swiftshader") {
		return "swiftshader", true
	}
	if (angle == "d3d11-warp" || angle == "warp") && (webgpu == "" || webgpu == "disabled") {
		return "warp", true
	}
	if values["--fingerprint-gpu-mode"] == "native" {
		return "native", true
	}
	return "", false
}

func normalizeV2Platform(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "win", "win32":
		return "windows"
	case "mac", "osx", "darwin":
		return "macos"
	default:
		return strings.ToLower(strings.TrimSpace(value))
	}
}

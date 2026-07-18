package browser

import (
	"reflect"
	"testing"
)

func TestNormalizeProfileFingerprintArgsMovesFingerprintOnlyLaunchArgs(t *testing.T) {
	fingerprint, launch := normalizeProfileFingerprintArgs(
		[]string{"--fingerprint-platform=windows"},
		[]string{
			"--fingerprint-brand=chrome",
			"--fingerprinting-canvas-image-data-noise",
			"--trace-fingerprint-screen-size=1920,1080",
			"--trace-browser-extension-user-scripts=all",
			"--disable-sync",
		},
	)

	wantFingerprint := []string{
		"--fingerprint-platform=windows",
		"--fingerprint-brand=chrome",
		"--fingerprinting-canvas-image-data-noise",
	}
	wantLaunch := []string{"--trace-browser-extension-user-scripts=all", "--disable-sync"}
	if !reflect.DeepEqual(fingerprint, wantFingerprint) {
		t.Fatalf("fingerprint args mismatch: got=%v want=%v", fingerprint, wantFingerprint)
	}
	if !reflect.DeepEqual(launch, wantLaunch) {
		t.Fatalf("launch args mismatch: got=%v want=%v", launch, wantLaunch)
	}
}

func TestNormalizeProfileFingerprintArgsDoesNotDuplicateKeys(t *testing.T) {
	fingerprint, launch := normalizeProfileFingerprintArgs(
		[]string{"--fingerprint-brand=edge"},
		[]string{"--fingerprint-brand=chrome", "--trace-browser-extension-incognito=all"},
	)

	if !reflect.DeepEqual(fingerprint, []string{"--fingerprint-brand=edge"}) {
		t.Fatalf("explicit fingerprint args should win: got=%v", fingerprint)
	}
	if !reflect.DeepEqual(launch, []string{"--trace-browser-extension-incognito=all"}) {
		t.Fatalf("extension startup args should remain launch args: got=%v", launch)
	}
}

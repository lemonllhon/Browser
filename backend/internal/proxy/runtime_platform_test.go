package proxy

import (
	"reflect"
	"testing"
)

func TestRuntimePlatformDirsForPrefersNativeDarwinArm64(t *testing.T) {
	got := runtimePlatformDirsFor("darwin", "amd64", "arm64")
	want := []string{"darwin-arm64", "darwin-amd64"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected dirs: got %#v want %#v", got, want)
	}
}

func TestRuntimePlatformDirsForDeduplicatesNativeArch(t *testing.T) {
	got := runtimePlatformDirsFor("darwin", "arm64", "arm64")
	want := []string{"darwin-arm64"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected dirs: got %#v want %#v", got, want)
	}
}

func TestRuntimePlatformDirsForFallsBackToGoArch(t *testing.T) {
	got := runtimePlatformDirsFor("linux", "amd64", "")
	want := []string{"linux-amd64"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected dirs: got %#v want %#v", got, want)
	}
}

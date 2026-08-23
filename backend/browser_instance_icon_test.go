package backend

import "testing"

func TestBrowserInstanceIconLaunchArgUsesRuntimeDockIconOnDarwin(t *testing.T) {
	iconPath := "/Users/lemon/Library/Application Support/trace-browser/data/generated/instance-icons/trace-instance-01.png"
	want := "--trace-browser-instance-icon=" + iconPath
	if got := browserInstanceIconLaunchArg("darwin", iconPath); got != want {
		t.Fatalf("browserInstanceIconLaunchArg()=%q want=%q", got, want)
	}
}

func TestBrowserInstanceIconLaunchArgIsDarwinOnly(t *testing.T) {
	for _, goos := range []string{"windows", "linux"} {
		if got := browserInstanceIconLaunchArg(goos, "/tmp/instance.png"); got != "" {
			t.Fatalf("browserInstanceIconLaunchArg(%q)=%q want empty", goos, got)
		}
	}
	if got := browserInstanceIconLaunchArg("darwin", "  "); got != "" {
		t.Fatalf("browserInstanceIconLaunchArg(empty)=%q want empty", got)
	}
}

func TestFinalizeBrowserInstanceIconLaunchArgsReplacesUntrustedOverrides(t *testing.T) {
	trustedPath := "/Users/lemon/Library/Application Support/trace-browser/trace-instance-01.png"
	got := finalizeBrowserInstanceIconLaunchArgs("darwin", trustedPath, []string{
		"--fingerprint-platform=macos",
		"--trace-browser-instance-icon=/tmp/untrusted-fingerprint.png",
		"--trace-browser-instance-icon", "/tmp/untrusted-split.png",
		"https://example.com/",
		"--",
		"--trace-browser-instance-icon=/literal-launch-target",
	})
	want := []string{
		"--fingerprint-platform=macos",
		"https://example.com/",
		"--trace-browser-instance-icon=" + trustedPath,
		"--",
		"--trace-browser-instance-icon=/literal-launch-target",
	}
	if len(got) != len(want) {
		t.Fatalf("finalized args length=%d want=%d: got=%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("finalized args[%d]=%q want=%q; all=%v", i, got[i], want[i], got)
		}
	}
}

func TestFinalizeBrowserInstanceIconLaunchArgsRemovesSwitchOffDarwin(t *testing.T) {
	got := finalizeBrowserInstanceIconLaunchArgs("windows", "", []string{
		"--trace-browser-instance-icon=C:\\icons\\untrusted.png",
		"about:blank",
	})
	if len(got) != 1 || got[0] != "about:blank" {
		t.Fatalf("non-Darwin args=%v want=[about:blank]", got)
	}
}

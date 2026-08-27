package backend

import "testing"

func TestBrowserInstanceIndexLaunchArgUsesNumber(t *testing.T) {
	if got := browserInstanceIndexLaunchArg(7); got != "--trace-instance-index=7" {
		t.Fatalf("browserInstanceIndexLaunchArg(7)=%q", got)
	}
	if got := browserInstanceIndexLaunchArg(0); got != "--trace-instance-index=1" {
		t.Fatalf("browserInstanceIndexLaunchArg(0)=%q", got)
	}
}

func TestFinalizeBrowserInstanceIndexLaunchArgsReplacesUntrustedOverrides(t *testing.T) {
	got := finalizeBrowserInstanceIndexLaunchArgs(7, []string{
		"--fingerprint-platform=macos",
		"--trace-instance-index=99",
		"--trace-instance-index", "88",
		"https://example.com/",
		"--",
		"--trace-instance-index=/literal-launch-target",
	})
	want := []string{
		"--fingerprint-platform=macos",
		"https://example.com/",
		"--trace-instance-index=7",
		"--",
		"--trace-instance-index=/literal-launch-target",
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

func TestFinalizeBrowserInstanceIndexLaunchArgsInsertsBeforeLaunchTargets(t *testing.T) {
	got := finalizeBrowserInstanceIndexLaunchArgs(4, []string{"--lang=zh-CN"})
	got = append(got, "about:blank")
	if len(got) != 3 || got[0] != "--lang=zh-CN" || got[1] != "--trace-instance-index=4" || got[2] != "about:blank" {
		t.Fatalf("args=%v", got)
	}
}

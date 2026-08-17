package platform

import "testing"

func TestNativeArchitectureForPrefersHostArchitecture(t *testing.T) {
	cases := []struct {
		name        string
		goos        string
		goarch      string
		darwinArch  string
		windowsArch string
		want        string
	}{
		{name: "macOS arm64 under Rosetta", goos: "darwin", goarch: "amd64", darwinArch: "arm64", want: "arm64"},
		{name: "native macOS x64", goos: "darwin", goarch: "amd64", darwinArch: "amd64", want: "amd64"},
		{name: "Windows ARM64 under emulation", goos: "windows", goarch: "amd64", windowsArch: "arm64", want: "arm64"},
		{name: "native Windows x64", goos: "windows", goarch: "amd64", windowsArch: "amd64", want: "amd64"},
		{name: "Linux ARM64", goos: "linux", goarch: "arm64", want: "arm64"},
		{name: "Linux x64", goos: "linux", goarch: "amd64", want: "amd64"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := nativeArchitectureFor(testCase.goos, testCase.goarch, testCase.darwinArch, testCase.windowsArch); got != testCase.want {
				t.Fatalf("nativeArchitectureFor() = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestNormalizeArchitecture(t *testing.T) {
	cases := map[string]string{
		"arm64":   "arm64",
		"aarch64": "arm64",
		"amd64":   "amd64",
		"x64":     "amd64",
		"x86_64":  "amd64",
		"x86":     "386",
		"armv7l":  "arm",
	}
	for input, want := range cases {
		if got := normalizeArchitecture(input); got != want {
			t.Errorf("normalizeArchitecture(%q) = %q, want %q", input, got, want)
		}
	}
}

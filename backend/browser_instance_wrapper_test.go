package backend

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDarwinInstanceBundleInfo(t *testing.T) {
	cases := []struct {
		path     string
		wantRoot string
		wantExe  string
		wantOK   bool
	}{
		{
			path:     filepath.Join(string(filepath.Separator), "Applications", "Chromium.app", "Contents", "MacOS", "Chromium"),
			wantRoot: filepath.Join(string(filepath.Separator), "Applications", "Chromium.app"),
			wantExe:  "Chromium",
			wantOK:   true,
		},
		{
			path:     filepath.Join(string(filepath.Separator), "Applications", "Google Chrome.app", "Contents", "MacOS", "Google Chrome"),
			wantRoot: filepath.Join(string(filepath.Separator), "Applications", "Google Chrome.app"),
			wantExe:  "Google Chrome",
			wantOK:   true,
		},
		{
			path:   filepath.Join(string(filepath.Separator), "opt", "chrome"),
			wantOK: false,
		},
		{
			path:   filepath.Join(string(filepath.Separator), "Applications", "Chromium.app", "Contents", "MacOS", "sub", "Chromium"),
			wantOK: false,
		},
		{
			path:   filepath.Join(string(filepath.Separator), "Applications", "Chromium.app", "Contents", "Resources", "Chromium"),
			wantOK: false,
		},
	}
	for _, tc := range cases {
		root, exe, ok := darwinInstanceBundleInfo(tc.path)
		if ok != tc.wantOK {
			t.Fatalf("darwinInstanceBundleInfo(%s) ok=%v want=%v", tc.path, ok, tc.wantOK)
		}
		if !ok {
			continue
		}
		if !strings.EqualFold(root, tc.wantRoot) {
			t.Fatalf("root=%s want=%s", root, tc.wantRoot)
		}
		if exe != tc.wantExe {
			t.Fatalf("exe=%s want=%s", exe, tc.wantExe)
		}
	}
}

func TestDarwinInstanceAppName(t *testing.T) {
	if darwinInstanceAppName(7) != "Trace Browser 07" {
		t.Fatalf("darwinInstanceAppName(7)=%q", darwinInstanceAppName(7))
	}
	if darwinInstanceAppName(0) != "Trace Browser 01" {
		t.Fatalf("darwinInstanceAppName(0)=%q", darwinInstanceAppName(0))
	}
}

func TestDarwinInstanceWrapperMarkerVersionInvalidatesOldWrapper(t *testing.T) {
	marker := darwinInstanceWrapperMarker(filepath.Join(string(filepath.Separator), "Applications", "Chromium.app"))
	if !strings.HasPrefix(marker, darwinInstanceWrapperMarkerVersion+"\n") {
		t.Fatalf("marker=%q missing version prefix", marker)
	}
	if strings.TrimSpace(marker) == filepath.Join(string(filepath.Separator), "Applications", "Chromium.app") {
		t.Fatal("versioned marker must not match the old source-only marker")
	}
}

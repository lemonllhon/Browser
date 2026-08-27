package backend

import (
	"strings"
	"testing"

	"trace-browser/backend/internal/browser"
)

func TestBrowserInstanceIdentityUsesStableProfileOrder(t *testing.T) {
	app := NewApp(t.TempDir())
	app.browserMgr = &browser.Manager{
		Profiles: map[string]*browser.Profile{
			"profile-b": {ProfileId: "profile-b", ProfileName: "Beta", CreatedAt: "2026-01-02T00:00:00Z", DebugPort: 9223, Pid: 12},
			"profile-a": {ProfileId: "profile-a", ProfileName: "Alpha", CreatedAt: "2026-01-01T00:00:00Z", DebugPort: 9222, Pid: 11},
		},
	}

	identity := app.browserInstanceIdentityLocked(app.browserMgr.Profiles["profile-b"])
	if identity.Index != 2 {
		t.Fatalf("expected Beta to be second in profile order, got %d", identity.Index)
	}
	if !strings.HasPrefix(identity.Marker, "[Trace #02] Beta") {
		t.Fatalf("unexpected marker: %q", identity.Marker)
	}

	protoProfile := app.browserProfileToProto(*app.browserMgr.Profiles["profile-b"])
	if protoProfile.InstanceMarkerIndex != 2 {
		t.Fatalf("expected proto profile marker index 2, got %d", protoProfile.InstanceMarkerIndex)
	}
	if protoProfile.InstanceMarker != identity.Marker {
		t.Fatalf("expected proto profile marker %q, got %q", identity.Marker, protoProfile.InstanceMarker)
	}
}

func TestBrowserInstanceIdentityMapUsesRuntimeMarker(t *testing.T) {
	app := NewApp(t.TempDir())
	app.browserMgr = &browser.Manager{
		Profiles: map[string]*browser.Profile{
			"profile-a": {ProfileId: "profile-a", ProfileName: "Alpha", CreatedAt: "2026-01-01T00:00:00Z", Running: true, DebugPort: 9222, Pid: 11},
			"profile-b": {ProfileId: "profile-b", ProfileName: "Beta", CreatedAt: "2026-01-02T00:00:00Z", Running: true, DebugPort: 9223, Pid: 12},
		},
	}
	app.setBrowserInstanceRuntimeMarkerIndex("profile-b", 3)

	profiles := app.browserProfilesToProto([]BrowserProfile{
		*app.browserMgr.Profiles["profile-a"],
		*app.browserMgr.Profiles["profile-b"],
	})

	if profiles[1].InstanceMarkerIndex != 3 {
		t.Fatalf("expected runtime marker 3 in list response, got %d", profiles[1].InstanceMarkerIndex)
	}
	if !strings.HasPrefix(profiles[1].InstanceMarker, "[Trace #03] Beta") {
		t.Fatalf("expected list marker to keep runtime identity, got %q", profiles[1].InstanceMarker)
	}
}

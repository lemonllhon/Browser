package backend

import (
	"trace-browser/backend/internal/cloudsync"
	"strings"
	"testing"
	"time"
)

func TestProfileTransferDeepLinkParsingAndConsume(t *testing.T) {
	app := NewApp(t.TempDir(), "test")
	raw := "trace-browser://profile-transfer?code=TB-42ZZ-4X3G&server=http%3A%2F%2F192.168.126.130%3A8000"

	if !app.HandleProfileTransferDeepLink(raw, "test") {
		t.Fatal("expected profile transfer deep link to be accepted")
	}
	link, ok := app.ConsumePendingProfileTransferDeepLink()
	if !ok {
		t.Fatal("expected pending profile transfer deep link")
	}
	if link.Action != "profile-transfer" {
		t.Fatalf("unexpected action: %q", link.Action)
	}
	if link.Code != "TB-42ZZ-4X3G" {
		t.Fatalf("unexpected code: %q", link.Code)
	}
	if link.ServerURL != "http://192.168.126.130:8000" {
		t.Fatalf("unexpected server URL: %q", link.ServerURL)
	}
	if link.URL != raw {
		t.Fatalf("unexpected raw URL: %q", link.URL)
	}
}

func TestProfileTransferDeepLinkRejectsOtherActions(t *testing.T) {
	app := NewApp(t.TempDir(), "test")
	if app.HandleProfileTransferDeepLink("trace-browser://settings?code=TB-42ZZ-4X3G&server=http%3A%2F%2F127.0.0.1%3A8000", "test") {
		t.Fatal("expected non profile-transfer deep link to be rejected")
	}
}

func TestProfileTransferShareTargetParsingAcceptsCopiedText(t *testing.T) {
	app := NewApp(t.TempDir(), "test")
	text := "实例流转分享\r\n分享链接：trace-browser://profile-transfer?code=TB-9K4X-27Q&server=http%3A%2F%2F192.168.1.8%3A8000\r\n24 小时有效"

	target, err := app.resolveProfileTransferShareTarget(text, "")
	if err != nil {
		t.Fatalf("resolveProfileTransferShareTarget failed: %v", err)
	}
	if target.Code != "TB-9K4X-27Q" {
		t.Fatalf("unexpected code: %q", target.Code)
	}
	if target.ServerURL != "http://192.168.1.8:8000" {
		t.Fatalf("unexpected server URL: %q", target.ServerURL)
	}
}

func TestProfileTransferShareTargetParsingAcceptsDirectDownloadURL(t *testing.T) {
	app := NewApp(t.TempDir(), "test")
	raw := "https://sync.example.test/base/v1/sync/shares/TB-9K4X-27Q/download"

	target, err := app.resolveProfileTransferShareTarget(raw, "")
	if err != nil {
		t.Fatalf("resolveProfileTransferShareTarget failed: %v", err)
	}
	if target.Code != "TB-9K4X-27Q" {
		t.Fatalf("unexpected code: %q", target.Code)
	}
	if target.ServerURL != "https://sync.example.test/base" {
		t.Fatalf("unexpected server URL: %q", target.ServerURL)
	}
}

func TestProfileTransferShareTargetParsingAcceptsFragmentURL(t *testing.T) {
	app := NewApp(t.TempDir(), "test")
	raw := "https://trace.example.test/#/profile-transfer?server=https%3A%2F%2Fsync.example.test&code=TB-9K4X-27Q"

	target, err := app.resolveProfileTransferShareTarget(raw, "")
	if err != nil {
		t.Fatalf("resolveProfileTransferShareTarget failed: %v", err)
	}
	if target.Code != "TB-9K4X-27Q" {
		t.Fatalf("unexpected code: %q", target.Code)
	}
	if target.ServerURL != "https://sync.example.test" {
		t.Fatalf("unexpected server URL: %q", target.ServerURL)
	}
}

func TestProfileTransferShareTargetParsingAcceptsCodeAndServerText(t *testing.T) {
	app := NewApp(t.TempDir(), "test")
	text := "同步服务：http://sync.example.test:8000\n短授权码：TB-9K4X-27Q"

	target, err := app.resolveProfileTransferShareTarget(text, "")
	if err != nil {
		t.Fatalf("resolveProfileTransferShareTarget failed: %v", err)
	}
	if target.Code != "TB-9K4X-27Q" {
		t.Fatalf("unexpected code: %q", target.Code)
	}
	if target.ServerURL != "http://sync.example.test:8000" {
		t.Fatalf("unexpected server URL: %q", target.ServerURL)
	}
}

func TestBuildProfileTransferShareDeepLink(t *testing.T) {
	raw := buildProfileTransferShareDeepLink("http://sync.example.test:8000/", "TB-9K4X-27Q")
	app := NewApp(t.TempDir(), "test")

	target, err := app.resolveProfileTransferShareTarget(raw, "")
	if err != nil {
		t.Fatalf("resolveProfileTransferShareTarget failed: %v", err)
	}
	if target.Code != "TB-9K4X-27Q" {
		t.Fatalf("unexpected code: %q", target.Code)
	}
	if target.ServerURL != "http://sync.example.test:8000" {
		t.Fatalf("unexpected server URL: %q", target.ServerURL)
	}
}

func TestValidateProfileTransferShareStateMessages(t *testing.T) {
	cases := []struct {
		name  string
		share cloudsync.BackupShareItem
		want  string
	}{
		{
			name:  "expired status",
			share: cloudsync.BackupShareItem{EffectiveStatus: "expired", ExpiresAt: "2026-06-12T12:00:00Z"},
			want:  "已失效",
		},
		{
			name:  "used status",
			share: cloudsync.BackupShareItem{EffectiveStatus: "used", UsedAt: "2026-06-12T12:00:00Z"},
			want:  "次数已消耗完",
		},
		{
			name:  "revoked status",
			share: cloudsync.BackupShareItem{EffectiveStatus: "revoked", RevokedAt: "2026-06-12T12:00:00Z"},
			want:  "已被撤销",
		},
		{
			name:  "expired timestamp",
			share: cloudsync.BackupShareItem{Status: "active", ExpiresAt: time.Now().Add(-time.Hour).Format(time.RFC3339)},
			want:  "已失效",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateProfileTransferShareState(tc.share)
			if err == nil {
				t.Fatal("expected validation error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q in error, got %q", tc.want, err.Error())
			}
		})
	}
}

func TestProfileTransferShareReceiveErrorMessages(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "expired api error",
			err:  &cloudsync.APIError{StatusCode: 410, Message: "share expired"},
			want: "已失效",
		},
		{
			name: "used api error",
			err:  &cloudsync.APIError{StatusCode: 409, Message: "share already used"},
			want: "次数已消耗完",
		},
		{
			name: "not found api error",
			err:  &cloudsync.APIError{StatusCode: 404},
			want: "不存在",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := profileTransferShareReceiveError(tc.err)
			if err == nil {
				t.Fatal("expected receive error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q in error, got %q", tc.want, err.Error())
			}
		})
	}
}

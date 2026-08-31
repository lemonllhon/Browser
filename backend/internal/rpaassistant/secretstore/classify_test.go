package secretstore

import (
	"errors"
	"syscall"
	"testing"

	keyring "github.com/zalando/go-keyring"
)

type exitCodeError int

func (e exitCodeError) Error() string { return "security command failed" }
func (e exitCodeError) ExitCode() int { return int(e) }

func TestSecretStateMapping(t *testing.T) {
	if state := classifyKeyringError("windows", keyring.ErrNotFound, false); state != StateUnconfigured {
		t.Fatalf("unreferenced missing state = %q", state)
	}
	if state := classifyKeyringError("windows", keyring.ErrNotFound, true); state != StateKeyMissingAfterRestart {
		t.Fatalf("referenced missing state = %q", state)
	}
	if state := classifyPlatformError("unsupported-os", errors.New("unknown")); state != StateUnavailable {
		t.Fatalf("unsupported state = %q", state)
	}
}

func TestWindowsSecretStateMapping(t *testing.T) {
	cases := []struct {
		err  error
		want State
	}{
		{syscall.Errno(1312), StateLocked},
		{syscall.Errno(5), StateDenied},
		{errors.New("unknown credential manager failure"), StateUnavailable},
	}
	for _, tc := range cases {
		if got := classifyWindowsError(tc.err); got != tc.want {
			t.Fatalf("windows state = %q, want %q", got, tc.want)
		}
	}
}

func TestDarwinSecretStateMapping(t *testing.T) {
	cases := []struct {
		err  error
		want State
	}{
		{exitCodeError(36), StateLocked},
		{exitCodeError(51), StateDenied},
		{errors.New("no such keychain"), StateUnavailable},
	}
	for _, tc := range cases {
		if got := classifyDarwinError(tc.err); got != tc.want {
			t.Fatalf("darwin state = %q, want %q", got, tc.want)
		}
	}
}

func TestLinuxSecretStateMapping(t *testing.T) {
	cases := []struct {
		err  error
		want State
	}{
		{errors.New("org.freedesktop.Secret.Error.IsLocked"), StateLocked},
		{errors.New("org.freedesktop.DBus.Error.AccessDenied"), StateDenied},
		{errors.New("org.freedesktop.DBus.Error.ServiceUnknown"), StateUnavailable},
		{errors.New("unknown secret service failure"), StateUnavailable},
	}
	for _, tc := range cases {
		if got := classifyLinuxError(tc.err); got != tc.want {
			t.Fatalf("linux state = %q, want %q", got, tc.want)
		}
	}
}

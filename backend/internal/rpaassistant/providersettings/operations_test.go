package providersettings

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/secretstore"
	"trace-browser/backend/internal/rpaassistant/store"
)

func TestKeyReplaceFailures(t *testing.T) {
	t.Run("secret write failure preserves metadata", func(t *testing.T) {
		ctx := context.Background()
		privateStore, err := store.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer privateStore.Close()
		persistent := newFakeSecretStore()
		persistent.setErr = errors.New("credential store unavailable")
		service, err := NewService(ctx, privateStore, persistent, newFakeSecretStore(), &fakeProvider{})
		if err != nil {
			t.Fatal(err)
		}
		key := []byte("failed-write-secret-canary")
		if _, err := service.ReplaceKey(ctx, 0, key, KeyModePersistent); err == nil {
			t.Fatal("failed secret write succeeded")
		}
		assertZeroed(t, key)
		settings, err := privateStore.LoadProviderSettings(ctx)
		if err != nil {
			t.Fatal(err)
		}
		pending, err := privateStore.PendingSecretOperationCount(ctx)
		if err != nil || settings.Revision != 0 || settings.CredentialReference != "" || pending != 0 {
			t.Fatalf("failed write state = %#v/%d, %v", settings, pending, err)
		}
	})

	t.Run("retired key cleanup tombstone", func(t *testing.T) {
		ctx := context.Background()
		privateStore, err := store.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer privateStore.Close()
		persistent := newFakeSecretStore()
		service, err := NewService(ctx, privateStore, persistent, newFakeSecretStore(), &fakeProvider{})
		if err != nil {
			t.Fatal(err)
		}

		firstKey := []byte("first-secret-canary")
		first, err := service.ReplaceKey(ctx, 0, firstKey, KeyModePersistent)
		if err != nil {
			t.Fatal(err)
		}
		assertZeroed(t, firstKey)
		persistent.deleteErrs = 1
		secondKey := []byte("second-secret-canary")
		second, err := service.ReplaceKey(ctx, first.Revision, secondKey, KeyModePersistent)
		if err != nil || second.Revision != first.Revision+1 || !second.KeyCleanupPending || second.KeyMask != keyMask {
			t.Fatalf("replacement result = %#v, %v", second, err)
		}
		assertZeroed(t, secondKey)
		if persistent.valueCount() != 2 {
			t.Fatal("failed retired-key deletion lost cleanup target")
		}
		thirdKey := []byte("third-secret-canary")
		third, err := service.ReplaceKey(ctx, second.Revision, thirdKey, KeyModePersistent)
		if err != nil || !third.KeyCleanupPending {
			t.Fatalf("older tombstone was hidden after later cleanup: %#v, %v", third, err)
		}
		assertZeroed(t, thirdKey)
	})

	t.Run("metadata commit conflict compensates new key", func(t *testing.T) {
		ctx := context.Background()
		privateStore, err := store.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer privateStore.Close()
		persistent := newFakeSecretStore()
		service, err := NewService(ctx, privateStore, persistent, newFakeSecretStore(), &fakeProvider{})
		if err != nil {
			t.Fatal(err)
		}
		defaultInput := MetadataInput{Protocol: provider.ProtocolAutomatic}
		_, fingerprint, err := normalizeMetadata(defaultInput)
		if err != nil {
			t.Fatal(err)
		}
		persistent.onSet = func(secretstore.Reference) {
			_, saveErr := privateStore.SaveMetadata(ctx, 0, store.ProviderMetadata{
				Protocol:                     provider.ProtocolAutomatic,
				ScreenshotPolicy:             string(ScreenshotPolicyAsk),
				ConversationRetentionEnabled: false,
				ConversationRetentionDays:    0,
				CapabilityFingerprint:        fingerprint,
			})
			if saveErr != nil {
				t.Errorf("inject revision change: %v", saveErr)
			}
		}
		key := []byte("compensated-secret-canary")
		_, err = service.ReplaceKey(ctx, 0, key, KeyModePersistent)
		if !errors.Is(err, store.ErrRevisionConflict) {
			t.Fatalf("replacement error = %v", err)
		}
		assertZeroed(t, key)
		if persistent.valueCount() != 0 {
			t.Fatal("new key survived failed metadata commit")
		}
		pending, err := privateStore.PendingSecretOperationCount(ctx)
		if err != nil || pending != 0 {
			t.Fatalf("compensation journal count = %d, %v", pending, err)
		}
	})

	t.Run("failed compensation remains recoverable", func(t *testing.T) {
		ctx := context.Background()
		privateStore, err := store.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer privateStore.Close()
		persistent := newFakeSecretStore()
		service, err := NewService(ctx, privateStore, persistent, newFakeSecretStore(), &fakeProvider{})
		if err != nil {
			t.Fatal(err)
		}
		_, fingerprint, err := normalizeMetadata(MetadataInput{Protocol: provider.ProtocolAutomatic})
		if err != nil {
			t.Fatal(err)
		}
		persistent.onSet = func(secretstore.Reference) {
			_, saveErr := privateStore.SaveMetadata(ctx, 0, store.ProviderMetadata{
				Protocol:              provider.ProtocolAutomatic,
				ScreenshotPolicy:      string(ScreenshotPolicyAsk),
				CapabilityFingerprint: fingerprint,
			})
			if saveErr != nil {
				t.Errorf("inject revision change: %v", saveErr)
			}
		}
		persistent.deleteErrs = 1
		if _, err := service.ReplaceKey(ctx, 0, []byte("orphan-compensation-canary"), KeyModePersistent); !errors.Is(err, store.ErrRevisionConflict) {
			t.Fatalf("replacement error = %v", err)
		}
		pending, err := privateStore.PendingSecretOperationCount(ctx)
		if err != nil || pending != 1 || persistent.valueCount() != 1 {
			t.Fatalf("failed compensation state = %d/%d, %v", pending, persistent.valueCount(), err)
		}
		persistent.onSet = nil
		if err := service.Reconcile(ctx); err != nil {
			t.Fatal(err)
		}
		pending, err = privateStore.PendingSecretOperationCount(ctx)
		if err != nil || pending != 0 || persistent.valueCount() != 0 {
			t.Fatalf("compensation reconciliation = %d/%d, %v", pending, persistent.valueCount(), err)
		}
	})
}

func TestKeyDeleteFailures(t *testing.T) {
	ctx := context.Background()
	privateStore, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	persistent := newFakeSecretStore()
	service, err := NewService(ctx, privateStore, persistent, newFakeSecretStore(), &fakeProvider{})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := service.ReplaceKey(ctx, 0, []byte("delete-secret-canary"), KeyModePersistent)
	if err != nil {
		t.Fatal(err)
	}
	persistent.deleteErrs = 1
	snapshot, err = service.DeleteKey(ctx, snapshot.Revision)
	if err != nil || snapshot.KeyState != secretstore.StateUnconfigured || snapshot.KeyMask != "" || !snapshot.KeyCleanupPending {
		t.Fatalf("failed delete snapshot = %#v, %v", snapshot, err)
	}
	if persistent.valueCount() != 1 {
		t.Fatal("failed deletion lost cleanup target")
	}
	snapshot, err = service.DeleteKey(ctx, snapshot.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.KeyCleanupPending || persistent.valueCount() != 0 {
		t.Fatal("delete retry did not clear tombstone")
	}
}

func TestReconcile(t *testing.T) {
	t.Run("active reference missing after restart", func(t *testing.T) {
		ctx := context.Background()
		privateStore, err := store.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer privateStore.Close()
		persistent := newFakeSecretStore()
		service, err := NewService(ctx, privateStore, persistent, newFakeSecretStore(), &fakeProvider{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := service.ReplaceKey(ctx, 0, []byte("restart-secret-canary"), KeyModePersistent); err != nil {
			t.Fatal(err)
		}
		persistent.removeAll()
		restarted, err := NewService(ctx, privateStore, persistent, newFakeSecretStore(), &fakeProvider{})
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := restarted.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if snapshot.KeyState != secretstore.StateKeyMissingAfterRestart || snapshot.KeyMask != keyMask {
			t.Fatalf("restart snapshot = %#v", snapshot)
		}
	})

	t.Run("prepared orphan is removed", func(t *testing.T) {
		ctx := context.Background()
		privateStore, err := store.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer privateStore.Close()
		persistent := newFakeSecretStore()
		reference, err := secretstore.NewDefaultProviderAccountReference()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := privateStore.PrepareKeyReplacement(ctx, 0, string(KeyModePersistent), reference); err != nil {
			t.Fatal(err)
		}
		if _, err := persistent.Set(reference, []byte("orphan-secret-canary")); err != nil {
			t.Fatal(err)
		}
		if _, err := NewService(ctx, privateStore, persistent, newFakeSecretStore(), &fakeProvider{}); err != nil {
			t.Fatal(err)
		}
		pending, err := privateStore.PendingSecretOperationCount(ctx)
		if err != nil || pending != 0 || persistent.valueCount() != 0 {
			t.Fatalf("orphan reconciliation = %d/%d, %v", pending, persistent.valueCount(), err)
		}
	})
}

func TestProviderSnapshotSecretRedaction(t *testing.T) {
	ctx := context.Background()
	privateStore, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	service, err := NewService(ctx, privateStore, newFakeSecretStore(), newFakeSecretStore(), &fakeProvider{})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := service.ReplaceKey(ctx, 0, []byte("serialization-secret-canary"), KeyModePersistent)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	encoded := string(payload)
	if strings.Contains(encoded, "serialization-secret-canary") || strings.Contains(encoded, secretstore.DefaultProviderAccountPrefix) {
		t.Fatalf("snapshot leaked secret metadata: %s", encoded)
	}
}

func assertZeroed(t *testing.T, value []byte) {
	t.Helper()
	for _, item := range value {
		if item != 0 {
			t.Fatal("secret input was not zeroed")
		}
	}
}

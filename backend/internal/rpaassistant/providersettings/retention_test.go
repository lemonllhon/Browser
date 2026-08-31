package providersettings

import (
	"context"
	"errors"
	"testing"

	"trace-browser/backend/internal/rpaassistant/store"
)

func TestRetentionDisableRequiresConfirmedSuccessfulPurge(t *testing.T) {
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
	disabled := configuredMetadata("responses", "fixture-model")
	disabled.ConversationRetentionEnabled = false
	disabled.ConversationRetentionDays = 0
	if _, err := service.SaveMetadata(ctx, 0, disabled); !errors.Is(err, ErrRetentionConfirmation) {
		t.Fatalf("unconfirmed disable error = %v", err)
	}

	disabled.RetentionDisableConfirmed = true
	snapshot, err := service.SaveMetadata(ctx, 0, disabled)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.ConversationRetentionEnabled || snapshot.Revision != 1 {
		t.Fatalf("confirmed disable result = %+v", snapshot)
	}
}

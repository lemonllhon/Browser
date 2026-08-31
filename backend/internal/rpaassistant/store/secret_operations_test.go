package store

import (
	"context"
	"testing"

	"trace-browser/backend/internal/rpaassistant/secretstore"
)

func TestSecretOperationJournal(t *testing.T) {
	ctx := context.Background()
	privateStore, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()

	firstReference := secretstore.Reference(secretstore.DefaultProviderAccountPrefix + "00112233445566778899aabbccddeeff")
	prepared, err := privateStore.PrepareKeyReplacement(ctx, 0, "persistent", firstReference)
	if err != nil {
		t.Fatal(err)
	}
	first, cleanup, err := privateStore.CommitKeyReplacement(
		ctx, 0, prepared.ID, "persistent", secretstore.StateAvailable, firstReference,
	)
	if err != nil {
		t.Fatal(err)
	}
	if cleanup != nil || first.Revision != 1 || first.CredentialReference != firstReference {
		t.Fatal("initial replacement journal transition was invalid")
	}

	secondReference := secretstore.Reference(secretstore.DefaultProviderAccountPrefix + "ffeeddccbbaa99887766554433221100")
	prepared, err = privateStore.PrepareKeyReplacement(ctx, 1, "persistent", secondReference)
	if err != nil {
		t.Fatal(err)
	}
	second, cleanup, err := privateStore.CommitKeyReplacement(
		ctx, 1, prepared.ID, "persistent", secretstore.StateAvailable, secondReference,
	)
	if err != nil {
		t.Fatal(err)
	}
	if cleanup == nil || cleanup.CredentialReference != firstReference || second.Revision != 2 {
		t.Fatal("retired credential was not journaled")
	}
	if err := privateStore.CompleteSecretOperation(ctx, cleanup.ID); err != nil {
		t.Fatal(err)
	}

	disabled, cleanup, err := privateStore.DisableKey(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if cleanup == nil || disabled.CredentialReference != "" || disabled.KeyState != secretstore.StateUnconfigured {
		t.Fatal("key deletion did not disable reference before cleanup")
	}
	operations, err := privateStore.PendingSecretOperations(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(operations) != 1 || operations[0].CredentialReference != secondReference {
		t.Fatalf("pending cleanup operations = %#v", operations)
	}
}

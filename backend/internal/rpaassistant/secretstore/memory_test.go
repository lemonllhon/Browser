package secretstore

import "testing"

func TestMemoryOnly(t *testing.T) {
	reference := testReference("abcdefabcdefabcdefabcdefabcdefab")
	input := []byte("memory-secret")
	store := NewMemoryOnlyStore()
	var _ SecretStore = store

	if state, err := store.Set(reference, input); err != nil || state != StateMemoryOnly {
		t.Fatal("memory-only set failed")
	}
	zero(input)
	secret, state, err := store.Get(reference)
	if err != nil || state != StateMemoryOnly || string(secret) != "memory-secret" {
		t.Fatal("memory-only get failed")
	}
	zero(secret)

	stored := store.secrets[reference]
	store.Clear()
	for _, value := range stored {
		if value != 0 {
			t.Fatal("clear did not zero memory")
		}
	}
	if _, state, err := store.Get(reference); state != StateKeyMissingAfterRestart || StateOf(err) != StateKeyMissingAfterRestart {
		t.Fatal("cleared memory key did not report missing-after-restart")
	}

	if _, err := store.Set(reference, []byte("shutdown-secret")); err != nil {
		t.Fatal("second memory-only set failed")
	}
	stored = store.secrets[reference]
	store.Shutdown()
	for _, value := range stored {
		if value != 0 {
			t.Fatal("shutdown did not zero memory")
		}
	}
	if _, state, err := store.Get(reference); state != StateUnavailable || StateOf(err) != StateUnavailable {
		t.Fatal("shutdown store remained available")
	}

	restarted := NewMemoryOnlyStore()
	if _, state, err := restarted.Get(reference); state != StateKeyMissingAfterRestart || StateOf(err) != StateKeyMissingAfterRestart {
		t.Fatal("new process-memory store did not require re-entry")
	}
}

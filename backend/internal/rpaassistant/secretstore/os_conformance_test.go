package secretstore

import (
	"crypto/rand"
	"os"
	"testing"
)

func TestOSSecretStoreConformance(t *testing.T) {
	if os.Getenv("TRACE_RUN_OS_SECRETSTORE_TESTS") != "1" {
		t.Skip("OS SecretStore conformance is opt-in")
	}

	reference, err := NewDefaultProviderAccountReference()
	if err != nil {
		t.Fatal("could not create test credential reference")
	}
	store := NewKeyringStore()
	defer store.Shutdown()
	defer func() {
		_, _ = store.Delete(reference)
	}()

	first := make([]byte, 32)
	second := make([]byte, 32)
	if _, err := rand.Read(first); err != nil {
		t.Fatal("could not create first test secret")
	}
	if _, err := rand.Read(second); err != nil {
		zero(first)
		t.Fatal("could not create replacement test secret")
	}
	defer zero(first)
	defer zero(second)

	if state, err := store.Set(reference, first); err != nil || state != StateAvailable {
		t.Fatal("OS credential set failed")
	}
	got, state, err := store.Get(reference)
	if err != nil || state != StateAvailable || !equalSecret(got, first) {
		zero(got)
		t.Fatal("OS credential get failed")
	}
	zero(got)

	if state, err := store.Set(reference, second); err != nil || state != StateAvailable {
		t.Fatal("OS credential replacement failed")
	}
	got, state, err = store.Get(reference)
	if err != nil || state != StateAvailable || !equalSecret(got, second) {
		zero(got)
		t.Fatal("OS credential replacement read failed")
	}
	zero(got)

	if state, err := store.Delete(reference); err != nil || state != StateUnconfigured {
		t.Fatal("OS credential delete failed")
	}
}

func equalSecret(left, right []byte) bool {
	if len(left) != len(right) {
		return false
	}
	var different byte
	for i := range left {
		different |= left[i] ^ right[i]
	}
	return different == 0
}

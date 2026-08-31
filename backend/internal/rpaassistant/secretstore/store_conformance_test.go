package secretstore

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	keyring "github.com/zalando/go-keyring"
)

type fakeKeyring struct {
	mu        sync.Mutex
	values    map[string]string
	getErr    error
	setErr    error
	deleteErr error
	service   string
}

func newFakeKeyring() *fakeKeyring {
	return &fakeKeyring{values: make(map[string]string)}
}

func (f *fakeKeyring) Get(service, account string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.service = service
	if f.getErr != nil {
		return "", f.getErr
	}
	secret, ok := f.values[account]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return secret, nil
}

func (f *fakeKeyring) Set(service, account, secret string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.service = service
	if f.setErr != nil {
		return f.setErr
	}
	f.values[account] = secret
	return nil
}

func (f *fakeKeyring) Delete(service, account string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.service = service
	if f.deleteErr != nil {
		return f.deleteErr
	}
	if _, ok := f.values[account]; !ok {
		return keyring.ErrNotFound
	}
	delete(f.values, account)
	return nil
}

func TestSecretStoreConformance(t *testing.T) {
	reference := testReference("00112233445566778899aabbccddeeff")
	backend := newFakeKeyring()
	store := newKeyringStore(backend)
	var _ SecretStore = store

	if secret, state, err := store.Get(""); err != nil || secret != nil || state != StateUnconfigured {
		t.Fatal("empty reference was not unconfigured")
	}
	if state, err := store.Set(reference, []byte("first-secret")); err != nil || state != StateAvailable {
		t.Fatal("set failed")
	}
	if backend.service != ServiceName {
		t.Fatal("unexpected credential service")
	}
	secret, state, err := store.Get(reference)
	if err != nil || state != StateAvailable || string(secret) != "first-secret" {
		t.Fatal("get failed")
	}
	zero(secret)
	if state, err := store.Set(reference, []byte("replacement-secret")); err != nil || state != StateAvailable {
		t.Fatal("replace failed")
	}
	secret, state, err = store.Get(reference)
	if err != nil || state != StateAvailable || string(secret) != "replacement-secret" {
		t.Fatal("replacement was not stored")
	}
	zero(secret)
	if state, err := store.Delete(reference); err != nil || state != StateUnconfigured {
		t.Fatal("delete failed")
	}
	if _, state, err := store.Get(reference); StateOf(err) != StateKeyMissingAfterRestart || state != StateKeyMissingAfterRestart {
		t.Fatal("missing referenced key state was not preserved")
	}
}

func TestKeyringAdapter(t *testing.T) {
	backend := newFakeKeyring()
	store := newKeyringStore(backend)
	reference := testReference("102132435465768798a9bacbdcedfe0f")

	backend.getErr = errors.New("raw secret=leak reference=leak")
	_, state, err := store.Get(reference)
	if state != StateUnavailable || StateOf(err) != StateUnavailable {
		t.Fatal("unknown keyring error was not unavailable")
	}
	if strings.Contains(err.Error(), "leak") {
		t.Fatal("raw keyring error escaped sanitization")
	}
	if _, err := json.Marshal(reference); err == nil {
		t.Fatal("credential reference serialized")
	}
	if _, err := json.Marshal(Secret([]byte("serialization-canary"))); err == nil {
		t.Fatal("secret serialized")
	}

	backend.getErr = nil
	if _, err := store.Set(reference, []byte("persisted-secret")); err != nil {
		t.Fatal("persistent set failed")
	}
	store.Clear()
	store.Shutdown()
	if state, err := store.Set(reference, []byte("never-written")); state != StateUnavailable || StateOf(err) != StateUnavailable {
		t.Fatal("shutdown store accepted a write")
	}
	if len(backend.values) != 1 {
		t.Fatal("shutdown changed persistent credentials")
	}
}

func TestReplacement(t *testing.T) {
	store := NewMemoryOnlyStore()
	reference := testReference("ffeeddccbbaa99887766554433221100")
	if _, err := store.Set(reference, []byte("old")); err != nil {
		t.Fatal("initial set failed")
	}
	oldBuffer := store.secrets[reference]
	if _, err := store.Set(reference, []byte("new")); err != nil {
		t.Fatal("replacement failed")
	}
	for _, value := range oldBuffer {
		if value != 0 {
			t.Fatal("replaced memory secret was not cleared")
		}
	}
}

func TestAttachmentKeyReferenceIsAccepted(t *testing.T) {
	store := NewMemoryOnlyStore()
	if _, err := store.Set(AttachmentKeyReference, []byte("01234567890123456789012345678901")); err != nil {
		t.Fatal(err)
	}
	secret, state, err := store.Get(AttachmentKeyReference)
	if err != nil || state != StateMemoryOnly || len(secret) != 32 {
		t.Fatalf("attachment key state = %q, len = %d, err = %v", state, len(secret), err)
	}
	zero(secret)
}

func testReference(suffix string) Reference {
	return Reference(DefaultProviderAccountPrefix + suffix)
}

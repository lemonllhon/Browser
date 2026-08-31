package secretstore

import (
	"errors"
	"runtime"
	"sync"

	keyring "github.com/zalando/go-keyring"
)

type keyringProvider interface {
	Get(service, account string) (string, error)
	Set(service, account, secret string) error
	Delete(service, account string) error
}

type osKeyringProvider struct{}

func (osKeyringProvider) Get(service, account string) (string, error) {
	return keyring.Get(service, account)
}

func (osKeyringProvider) Set(service, account, secret string) error {
	return keyring.Set(service, account, secret)
}

func (osKeyringProvider) Delete(service, account string) error {
	return keyring.Delete(service, account)
}

type KeyringStore struct {
	mu       sync.RWMutex
	provider keyringProvider
	closed   bool
}

func NewKeyringStore() *KeyringStore {
	return newKeyringStore(osKeyringProvider{})
}

func newKeyringStore(provider keyringProvider) *KeyringStore {
	return &KeyringStore{provider: provider}
}

func (s *KeyringStore) Get(reference Reference) (Secret, State, error) {
	if reference == "" {
		return nil, StateUnconfigured, nil
	}
	if !validReference(reference) {
		return nil, StateUnavailable, storeError(OperationGet, StateUnavailable)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, StateUnavailable, storeError(OperationGet, StateUnavailable)
	}

	secret, err := s.provider.Get(ServiceName, string(reference))
	if err != nil {
		state := classifyKeyringError(runtime.GOOS, err, true)
		return nil, state, storeError(OperationGet, state)
	}
	return Secret([]byte(secret)), StateAvailable, nil
}

func (s *KeyringStore) Set(reference Reference, secret []byte) (State, error) {
	if !validReference(reference) || len(secret) == 0 {
		return StateUnconfigured, storeError(OperationSet, StateUnconfigured)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return StateUnavailable, storeError(OperationSet, StateUnavailable)
	}

	if err := s.provider.Set(ServiceName, string(reference), string(secret)); err != nil {
		state := classifyKeyringError(runtime.GOOS, err, true)
		return state, storeError(OperationSet, state)
	}
	return StateAvailable, nil
}

func (s *KeyringStore) Delete(reference Reference) (State, error) {
	if reference == "" {
		return StateUnconfigured, nil
	}
	if !validReference(reference) {
		return StateUnavailable, storeError(OperationDelete, StateUnavailable)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return StateUnavailable, storeError(OperationDelete, StateUnavailable)
	}

	if err := s.provider.Delete(ServiceName, string(reference)); err != nil {
		state := classifyKeyringError(runtime.GOOS, err, true)
		return state, storeError(OperationDelete, state)
	}
	return StateUnconfigured, nil
}

// Clear releases process-held material. Persistent credentials require Delete.
func (s *KeyringStore) Clear() {}

func (s *KeyringStore) Shutdown() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}

func classifyKeyringError(goos string, err error, hasReference bool) State {
	if errors.Is(err, keyring.ErrNotFound) {
		if hasReference {
			return StateKeyMissingAfterRestart
		}
		return StateUnconfigured
	}
	if errors.Is(err, keyring.ErrUnsupportedPlatform) {
		return StateUnavailable
	}
	return classifyPlatformError(goos, err)
}

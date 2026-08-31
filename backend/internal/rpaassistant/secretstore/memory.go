package secretstore

import "sync"

type MemoryOnlyStore struct {
	mu      sync.RWMutex
	secrets map[Reference][]byte
	closed  bool
}

// NewMemoryOnlyStore is the only memory fallback entry point; callers must use
// it only after explicit user selection.
func NewMemoryOnlyStore() *MemoryOnlyStore {
	return &MemoryOnlyStore{secrets: make(map[Reference][]byte)}
}

func (s *MemoryOnlyStore) Get(reference Reference) (Secret, State, error) {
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
	secret, ok := s.secrets[reference]
	if !ok {
		return nil, StateKeyMissingAfterRestart, storeError(OperationGet, StateKeyMissingAfterRestart)
	}
	return Secret(append([]byte(nil), secret...)), StateMemoryOnly, nil
}

func (s *MemoryOnlyStore) Set(reference Reference, secret []byte) (State, error) {
	if !validReference(reference) || len(secret) == 0 {
		return StateUnconfigured, storeError(OperationSet, StateUnconfigured)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return StateUnavailable, storeError(OperationSet, StateUnavailable)
	}
	if previous := s.secrets[reference]; previous != nil {
		zero(previous)
	}
	s.secrets[reference] = append([]byte(nil), secret...)
	return StateMemoryOnly, nil
}

func (s *MemoryOnlyStore) Delete(reference Reference) (State, error) {
	if reference == "" {
		return StateUnconfigured, nil
	}
	if !validReference(reference) {
		return StateUnavailable, storeError(OperationDelete, StateUnavailable)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return StateUnavailable, storeError(OperationDelete, StateUnavailable)
	}
	secret, ok := s.secrets[reference]
	if !ok {
		return StateKeyMissingAfterRestart, storeError(OperationDelete, StateKeyMissingAfterRestart)
	}
	zero(secret)
	delete(s.secrets, reference)
	return StateUnconfigured, nil
}

func (s *MemoryOnlyStore) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clearLocked()
}

func (s *MemoryOnlyStore) Shutdown() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clearLocked()
	s.closed = true
}

func (s *MemoryOnlyStore) clearLocked() {
	for reference, secret := range s.secrets {
		zero(secret)
		delete(s.secrets, reference)
	}
}

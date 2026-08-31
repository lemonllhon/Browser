package providersettings

import (
	"context"
	"errors"
	"fmt"

	"trace-browser/backend/internal/rpaassistant/secretstore"
	"trace-browser/backend/internal/rpaassistant/store"
)

const maxProviderKeyBytes = 64 << 10

func (s *Service) ReplaceKey(ctx context.Context, expectedRevision int64, key []byte, mode KeyMode) (ProviderSnapshot, error) {
	defer zeroBytes(key)
	if len(key) == 0 || len(key) > maxProviderKeyBytes || (mode != KeyModePersistent && mode != KeyModeMemoryOnly) {
		return ProviderSnapshot{}, ErrCredentialUnavailable
	}
	secrets, err := s.secretStore(mode)
	if err != nil {
		return ProviderSnapshot{}, err
	}
	reference, err := secretstore.NewDefaultProviderAccountReference()
	if err != nil {
		return ProviderSnapshot{}, err
	}

	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	prepared, err := s.private.PrepareKeyReplacement(ctx, expectedRevision, string(mode), reference)
	if err != nil {
		return ProviderSnapshot{}, err
	}
	state, setErr := secrets.Set(reference, key)
	if setErr != nil {
		cleanupErr := s.compensatePrepared(ctx, secrets, prepared)
		return ProviderSnapshot{}, errors.Join(setErr, cleanupErr)
	}

	settings, cleanup, commitErr := s.private.CommitKeyReplacement(
		ctx,
		expectedRevision,
		prepared.ID,
		string(mode),
		state,
		reference,
	)
	if commitErr != nil {
		cleanupErr := s.compensatePrepared(ctx, secrets, prepared)
		return ProviderSnapshot{}, errors.Join(commitErr, cleanupErr)
	}

	snapshot, err := s.snapshotFromSettings(ctx, settings)
	if err != nil {
		return ProviderSnapshot{}, err
	}
	if cleanup != nil {
		if err := s.cleanupOperation(ctx, *cleanup); err != nil {
			snapshot.KeyCleanupPending = true
			return snapshot, nil
		}
		refreshed, refreshErr := s.snapshotFromSettings(ctx, settings)
		if refreshErr != nil {
			snapshot.KeyCleanupPending = true
			return snapshot, nil
		}
		snapshot = refreshed
	}
	return snapshot, nil
}

func (s *Service) DeleteKey(ctx context.Context, expectedRevision int64) (ProviderSnapshot, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	settings, cleanup, err := s.private.DisableKey(ctx, expectedRevision)
	if err != nil {
		return ProviderSnapshot{}, err
	}
	var cleanupErr error
	if cleanup != nil {
		cleanupErr = s.cleanupOperation(ctx, *cleanup)
		if cleanupErr == nil {
			cleanupErr = s.retryPendingCleanups(ctx)
		}
	} else {
		cleanupErr = s.retryPendingCleanups(ctx)
	}
	snapshot, snapshotErr := s.snapshotFromSettings(ctx, settings)
	if snapshotErr != nil {
		return ProviderSnapshot{}, snapshotErr
	}
	if cleanupErr != nil {
		snapshot.KeyCleanupPending = true
	}
	return snapshot, nil
}

func (s *Service) Reconcile(ctx context.Context) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	_ = s.retryPendingCleanups(ctx)

	settings, err := s.private.LoadProviderSettings(ctx)
	if err != nil {
		return err
	}
	if settings.CredentialReference == "" {
		return s.private.SetObservedKeyState(ctx, "", secretstore.StateUnconfigured)
	}
	secrets, err := s.secretStore(KeyMode(settings.KeyMode))
	if err != nil {
		return s.private.SetObservedKeyState(ctx, settings.CredentialReference, secretstore.StateUnavailable)
	}
	secret, state, getErr := secrets.Get(settings.CredentialReference)
	if getErr == nil && len(secret) == 0 {
		state = secretstore.StateKeyMissingAfterRestart
	}
	zeroBytes(secret)
	if getErr != nil && state == "" {
		state = secretstore.StateOf(getErr)
	}
	return s.private.SetObservedKeyState(ctx, settings.CredentialReference, state)
}

func (s *Service) PurgeAll(ctx context.Context) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	settings, err := s.private.LoadProviderSettings(ctx)
	if err != nil {
		return err
	}
	if settings.CredentialReference != "" {
		if _, _, err := s.private.DisableKey(ctx, settings.Revision); err != nil {
			return err
		}
	}
	if err := s.retryPendingCleanups(ctx); err != nil {
		return err
	}
	pending, err := s.private.PendingSecretOperationCount(ctx)
	if err != nil {
		return err
	}
	if pending != 0 {
		return errors.New("rpa assistant credential cleanup remains pending")
	}
	s.persistent.Clear()
	s.memoryOnly.Clear()
	return s.private.Purge(ctx)
}

func (s *Service) compensatePrepared(ctx context.Context, secrets secretstore.SecretStore, operation store.SecretOperation) error {
	state, err := secrets.Delete(operation.CredentialReference)
	if err != nil && state != secretstore.StateKeyMissingAfterRestart {
		if journalErr := s.private.MarkSecretOperationAttempt(ctx, operation.ID, effectiveSecretState(state, err)); journalErr != nil {
			return errors.Join(err, journalErr)
		}
		return err
	}
	return s.private.CompleteSecretOperation(ctx, operation.ID)
}

func (s *Service) retryPendingCleanups(ctx context.Context) error {
	operations, err := s.private.PendingSecretOperations(ctx)
	if err != nil {
		return err
	}
	var firstErr error
	for _, operation := range operations {
		if err := s.cleanupOperation(ctx, operation); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (s *Service) cleanupOperation(ctx context.Context, operation store.SecretOperation) error {
	secrets, err := s.secretStore(KeyMode(operation.KeyMode))
	if err != nil {
		if journalErr := s.private.MarkSecretOperationAttempt(ctx, operation.ID, secretstore.StateUnavailable); journalErr != nil {
			return errors.Join(err, journalErr)
		}
		return err
	}
	state, deleteErr := secrets.Delete(operation.CredentialReference)
	if deleteErr != nil && state != secretstore.StateKeyMissingAfterRestart {
		if journalErr := s.private.MarkSecretOperationAttempt(ctx, operation.ID, effectiveSecretState(state, deleteErr)); journalErr != nil {
			return errors.Join(deleteErr, journalErr)
		}
		return deleteErr
	}
	return s.private.CompleteSecretOperation(ctx, operation.ID)
}

func (s *Service) secretStore(mode KeyMode) (secretstore.SecretStore, error) {
	switch mode {
	case KeyModePersistent:
		return s.persistent, nil
	case KeyModeMemoryOnly:
		return s.memoryOnly, nil
	default:
		return nil, fmt.Errorf("%w: invalid key mode", ErrCredentialUnavailable)
	}
}

func effectiveSecretState(state secretstore.State, err error) secretstore.State {
	if state != "" {
		return state
	}
	return secretstore.StateOf(err)
}

func zeroBytes(value []byte) {
	for index := range value {
		value[index] = 0
	}
}

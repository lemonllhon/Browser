package store

import (
	"context"
	"database/sql"
	"fmt"

	"trace-browser/backend/internal/rpaassistant/secretstore"
)

type SecretOperationKind string

const (
	SecretOperationCompensateNew SecretOperationKind = "compensate_new"
	SecretOperationCleanup       SecretOperationKind = "cleanup"
)

type SecretOperation struct {
	ID                  int64
	Kind                SecretOperationKind
	KeyMode             string
	CredentialReference secretstore.Reference `json:"-"`
	AttemptCount        int
	LastState           secretstore.State
}

func (s *Store) PrepareKeyReplacement(ctx context.Context, expectedRevision int64, mode string, reference secretstore.Reference) (SecretOperation, error) {
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return SecretOperation{}, err
	}
	defer tx.Rollback()

	current, err := scanProviderSettings(tx.QueryRowContext(ctx, selectProviderSettingsSQL))
	if err != nil {
		return SecretOperation{}, err
	}
	if current.Revision != expectedRevision {
		return SecretOperation{}, ErrRevisionConflict
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO secret_operation_journal
		(kind, key_mode, credential_reference) VALUES (?, ?, ?)`,
		string(SecretOperationCompensateNew), mode, string(reference))
	if err != nil {
		return SecretOperation{}, fmt.Errorf("prepare rpa assistant key replacement: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return SecretOperation{}, fmt.Errorf("read rpa assistant key operation id: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return SecretOperation{}, fmt.Errorf("commit rpa assistant key replacement preparation: %w", err)
	}
	return SecretOperation{ID: id, Kind: SecretOperationCompensateNew, KeyMode: mode, CredentialReference: reference}, nil
}

func (s *Store) CommitKeyReplacement(
	ctx context.Context,
	expectedRevision int64,
	preparedID int64,
	mode string,
	state secretstore.State,
	reference secretstore.Reference,
) (ProviderSettings, *SecretOperation, error) {
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return ProviderSettings{}, nil, err
	}
	defer tx.Rollback()

	current, err := scanProviderSettings(tx.QueryRowContext(ctx, selectProviderSettingsSQL))
	if err != nil {
		return ProviderSettings{}, nil, err
	}
	if current.Revision != expectedRevision {
		return ProviderSettings{}, nil, ErrRevisionConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE provider_settings SET
		revision = revision + 1,
		key_state = ?, key_mode = ?, credential_reference = ?,
		capability_json = '', capability_fingerprint = '', updated_at = CURRENT_TIMESTAMP
		WHERE id = 1 AND revision = ?`,
		string(state), mode, string(reference), expectedRevision)
	if err != nil {
		return ProviderSettings{}, nil, fmt.Errorf("switch rpa assistant credential reference: %w", err)
	}
	if err := requireOneRevision(result); err != nil {
		return ProviderSettings{}, nil, err
	}
	deleteResult, err := tx.ExecContext(ctx, `DELETE FROM secret_operation_journal
		WHERE id = ? AND kind = ? AND credential_reference = ?`,
		preparedID, string(SecretOperationCompensateNew), string(reference))
	if err != nil {
		return ProviderSettings{}, nil, fmt.Errorf("complete rpa assistant replacement journal: %w", err)
	}
	if err := requireJournalRow(deleteResult); err != nil {
		return ProviderSettings{}, nil, err
	}

	var cleanup *SecretOperation
	if current.CredentialReference != "" && current.CredentialReference != reference {
		cleanup, err = insertSecretOperation(
			ctx,
			tx,
			SecretOperationCleanup,
			current.KeyMode,
			current.CredentialReference,
		)
		if err != nil {
			return ProviderSettings{}, nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return ProviderSettings{}, nil, fmt.Errorf("commit rpa assistant credential switch: %w", err)
	}

	current.Revision++
	current.KeyState = state
	current.KeyMode = mode
	current.CredentialReference = reference
	current.CapabilityJSON = nil
	current.CapabilityFingerprint = ""
	return current, cleanup, nil
}

func (s *Store) DisableKey(ctx context.Context, expectedRevision int64) (ProviderSettings, *SecretOperation, error) {
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return ProviderSettings{}, nil, err
	}
	defer tx.Rollback()

	current, err := scanProviderSettings(tx.QueryRowContext(ctx, selectProviderSettingsSQL))
	if err != nil {
		return ProviderSettings{}, nil, err
	}
	if current.Revision != expectedRevision {
		return ProviderSettings{}, nil, ErrRevisionConflict
	}
	if current.CredentialReference == "" {
		if err := tx.Commit(); err != nil {
			return ProviderSettings{}, nil, fmt.Errorf("commit empty rpa assistant key deletion: %w", err)
		}
		return current, nil, nil
	}

	result, err := tx.ExecContext(ctx, `UPDATE provider_settings SET
		revision = revision + 1,
		key_state = ?, key_mode = '', credential_reference = '',
		capability_json = '', capability_fingerprint = '', updated_at = CURRENT_TIMESTAMP
		WHERE id = 1 AND revision = ?`, string(secretstore.StateUnconfigured), expectedRevision)
	if err != nil {
		return ProviderSettings{}, nil, fmt.Errorf("disable rpa assistant credential reference: %w", err)
	}
	if err := requireOneRevision(result); err != nil {
		return ProviderSettings{}, nil, err
	}
	cleanup, err := insertSecretOperation(
		ctx,
		tx,
		SecretOperationCleanup,
		current.KeyMode,
		current.CredentialReference,
	)
	if err != nil {
		return ProviderSettings{}, nil, err
	}
	if err := tx.Commit(); err != nil {
		return ProviderSettings{}, nil, fmt.Errorf("commit rpa assistant key disable: %w", err)
	}

	current.Revision++
	current.KeyState = secretstore.StateUnconfigured
	current.KeyMode = ""
	current.CredentialReference = ""
	current.CapabilityJSON = nil
	current.CapabilityFingerprint = ""
	return current, cleanup, nil
}

func insertSecretOperation(
	ctx context.Context,
	tx *sql.Tx,
	kind SecretOperationKind,
	mode string,
	reference secretstore.Reference,
) (*SecretOperation, error) {
	result, err := tx.ExecContext(ctx, `INSERT INTO secret_operation_journal
		(kind, key_mode, credential_reference) VALUES (?, ?, ?)`,
		string(kind), mode, string(reference))
	if err != nil {
		return nil, fmt.Errorf("journal rpa assistant secret cleanup: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("read rpa assistant cleanup operation id: %w", err)
	}
	return &SecretOperation{ID: id, Kind: kind, KeyMode: mode, CredentialReference: reference}, nil
}

type sqlResult interface {
	LastInsertId() (int64, error)
	RowsAffected() (int64, error)
}

func (s *Store) PendingSecretOperations(ctx context.Context) ([]SecretOperation, error) {
	if s == nil || s.db == nil {
		return nil, ErrClosed
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, kind, key_mode, credential_reference,
		attempt_count, last_state FROM secret_operation_journal ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list rpa assistant secret operations: %w", err)
	}
	defer rows.Close()

	var operations []SecretOperation
	for rows.Next() {
		var operation SecretOperation
		var kind, reference, lastState string
		if err := rows.Scan(
			&operation.ID,
			&kind,
			&operation.KeyMode,
			&reference,
			&operation.AttemptCount,
			&lastState,
		); err != nil {
			return nil, fmt.Errorf("read rpa assistant secret operation: %w", err)
		}
		operation.Kind = SecretOperationKind(kind)
		operation.CredentialReference = secretstore.Reference(reference)
		operation.LastState = secretstore.State(lastState)
		operations = append(operations, operation)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate rpa assistant secret operations: %w", err)
	}
	return operations, nil
}

func (s *Store) PendingSecretOperationCount(ctx context.Context) (int, error) {
	if s == nil || s.db == nil {
		return 0, ErrClosed
	}
	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM secret_operation_journal").Scan(&count); err != nil {
		return 0, fmt.Errorf("count rpa assistant secret operations: %w", err)
	}
	return count, nil
}

func (s *Store) CompleteSecretOperation(ctx context.Context, id int64) error {
	if s == nil || s.db == nil {
		return ErrClosed
	}
	result, err := s.db.ExecContext(ctx, "DELETE FROM secret_operation_journal WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("complete rpa assistant secret operation: %w", err)
	}
	return requireJournalRow(result)
}

func (s *Store) MarkSecretOperationAttempt(ctx context.Context, id int64, state secretstore.State) error {
	if s == nil || s.db == nil {
		return ErrClosed
	}
	result, err := s.db.ExecContext(ctx, `UPDATE secret_operation_journal SET
		attempt_count = attempt_count + 1, last_state = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?`, string(state), id)
	if err != nil {
		return fmt.Errorf("mark rpa assistant secret cleanup attempt: %w", err)
	}
	return requireJournalRow(result)
}

func requireJournalRow(result sqlResult) error {
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read rpa assistant journal update count: %w", err)
	}
	if count != 1 {
		return fmt.Errorf("rpa assistant secret journal entry changed concurrently")
	}
	return nil
}

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/secretstore"
)

var ErrRevisionConflict = errors.New("rpa assistant provider settings revision conflict")

type ProviderMetadata struct {
	ServiceURL                   string
	Protocol                     provider.Protocol
	Model                        string
	Endpoints                    provider.EndpointSet
	ScreenshotPolicy             string
	ConversationRetentionEnabled bool
	ConversationRetentionDays    int
	CapabilityFingerprint        string
}

type ProviderSettings struct {
	Revision                     int64
	ServiceURL                   string
	Protocol                     provider.Protocol
	Model                        string
	Endpoints                    provider.EndpointSet
	ScreenshotPolicy             string
	ConversationRetentionEnabled bool
	ConversationRetentionDays    int
	KeyState                     secretstore.State
	KeyMode                      string
	CredentialReference          secretstore.Reference `json:"-"`
	CapabilityJSON               []byte                `json:"-"`
	CapabilityFingerprint        string                `json:"-"`
}

const selectProviderSettingsSQL = `SELECT
	revision, service_url, protocol, model, models_url, responses_url,
	chat_completions_url, messages_url, screenshot_policy, conversation_retention_enabled,
	conversation_retention_days, key_state, key_mode, credential_reference,
	capability_json, capability_fingerprint
	FROM provider_settings WHERE id = 1`

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *Store) LoadProviderSettings(ctx context.Context) (ProviderSettings, error) {
	tx, err := s.beginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ProviderSettings{}, err
	}
	defer tx.Rollback()

	settings, err := scanProviderSettings(tx.QueryRowContext(ctx, selectProviderSettingsSQL))
	if err != nil {
		return ProviderSettings{}, err
	}
	if err := tx.Commit(); err != nil {
		return ProviderSettings{}, fmt.Errorf("commit rpa assistant settings read: %w", err)
	}
	return settings, nil
}

func scanProviderSettings(row rowScanner) (ProviderSettings, error) {
	var settings ProviderSettings
	var protocol, keyState, credentialReference, capabilityJSON string
	var retentionEnabled int
	if err := row.Scan(
		&settings.Revision,
		&settings.ServiceURL,
		&protocol,
		&settings.Model,
		&settings.Endpoints.ModelsURL,
		&settings.Endpoints.ResponsesURL,
		&settings.Endpoints.ChatCompletionsURL,
		&settings.Endpoints.MessagesURL,
		&settings.ScreenshotPolicy,
		&retentionEnabled,
		&settings.ConversationRetentionDays,
		&keyState,
		&settings.KeyMode,
		&credentialReference,
		&capabilityJSON,
		&settings.CapabilityFingerprint,
	); err != nil {
		return ProviderSettings{}, fmt.Errorf("read rpa assistant provider settings: %w", err)
	}
	settings.Protocol = provider.Protocol(protocol)
	settings.ConversationRetentionEnabled = retentionEnabled != 0
	settings.KeyState = secretstore.State(keyState)
	settings.CredentialReference = secretstore.Reference(credentialReference)
	if capabilityJSON != "" {
		settings.CapabilityJSON = []byte(capabilityJSON)
	}
	return settings, nil
}

func (s *Store) SaveMetadata(ctx context.Context, expectedRevision int64, metadata ProviderMetadata) (ProviderSettings, error) {
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return ProviderSettings{}, err
	}
	defer tx.Rollback()

	current, err := scanProviderSettings(tx.QueryRowContext(ctx, selectProviderSettingsSQL))
	if err != nil {
		return ProviderSettings{}, err
	}
	if current.Revision != expectedRevision {
		return ProviderSettings{}, ErrRevisionConflict
	}

	capabilityJSON := current.CapabilityJSON
	capabilityFingerprint := current.CapabilityFingerprint
	if capabilityFingerprint != metadata.CapabilityFingerprint {
		capabilityJSON = nil
		capabilityFingerprint = ""
	}
	result, err := tx.ExecContext(ctx, `UPDATE provider_settings SET
		revision = revision + 1,
		service_url = ?, protocol = ?, model = ?, models_url = ?, responses_url = ?,
		chat_completions_url = ?, messages_url = ?, screenshot_policy = ?, conversation_retention_enabled = ?,
		conversation_retention_days = ?, capability_json = ?, capability_fingerprint = ?,
		updated_at = CURRENT_TIMESTAMP
		WHERE id = 1 AND revision = ?`,
		metadata.ServiceURL,
		string(metadata.Protocol),
		metadata.Model,
		metadata.Endpoints.ModelsURL,
		metadata.Endpoints.ResponsesURL,
		metadata.Endpoints.ChatCompletionsURL,
		metadata.Endpoints.MessagesURL,
		metadata.ScreenshotPolicy,
		boolInt(metadata.ConversationRetentionEnabled),
		metadata.ConversationRetentionDays,
		string(capabilityJSON),
		capabilityFingerprint,
		expectedRevision,
	)
	if err != nil {
		return ProviderSettings{}, fmt.Errorf("save rpa assistant provider metadata: %w", err)
	}
	if err := requireOneRevision(result); err != nil {
		return ProviderSettings{}, err
	}
	if err := tx.Commit(); err != nil {
		return ProviderSettings{}, fmt.Errorf("commit rpa assistant provider metadata: %w", err)
	}

	current.Revision++
	current.ServiceURL = metadata.ServiceURL
	current.Protocol = metadata.Protocol
	current.Model = metadata.Model
	current.Endpoints = metadata.Endpoints
	current.ScreenshotPolicy = metadata.ScreenshotPolicy
	current.ConversationRetentionEnabled = metadata.ConversationRetentionEnabled
	current.ConversationRetentionDays = metadata.ConversationRetentionDays
	current.CapabilityJSON = append([]byte(nil), capabilityJSON...)
	current.CapabilityFingerprint = capabilityFingerprint
	return current, nil
}

func (s *Store) SaveCapability(ctx context.Context, expectedRevision int64, capabilityJSON []byte, fingerprint string) (ProviderSettings, error) {
	if len(capabilityJSON) == 0 || fingerprint == "" {
		return ProviderSettings{}, errors.New("rpa assistant capability cache is invalid")
	}
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return ProviderSettings{}, err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `UPDATE provider_settings SET
		revision = revision + 1,
		capability_json = ?, capability_fingerprint = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = 1 AND revision = ?`, string(capabilityJSON), fingerprint, expectedRevision)
	if err != nil {
		return ProviderSettings{}, fmt.Errorf("save rpa assistant capability cache: %w", err)
	}
	if err := requireOneRevision(result); err != nil {
		return ProviderSettings{}, err
	}
	settings, err := scanProviderSettings(tx.QueryRowContext(ctx, selectProviderSettingsSQL))
	if err != nil {
		return ProviderSettings{}, err
	}
	if err := tx.Commit(); err != nil {
		return ProviderSettings{}, fmt.Errorf("commit rpa assistant capability cache: %w", err)
	}
	return settings, nil
}

func (s *Store) SetObservedKeyState(ctx context.Context, reference secretstore.Reference, state secretstore.State) error {
	if s == nil || s.db == nil {
		return ErrClosed
	}
	_, err := s.db.ExecContext(ctx, `UPDATE provider_settings
		SET key_state = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = 1 AND credential_reference = ?`, string(state), string(reference))
	if err != nil {
		return fmt.Errorf("update rpa assistant key state: %w", err)
	}
	return nil
}

func (s *Store) Purge(ctx context.Context) error {
	if s == nil || s.db == nil {
		return ErrClosed
	}
	if _, err := s.db.ExecContext(ctx, "PRAGMA secure_delete = ON"); err != nil {
		return fmt.Errorf("enable secure rpa assistant private purge: %w", err)
	}
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, table := range []string{"assistant_events", "assistant_sessions", "repair_attempts", "failure_chains", "cleanup_tombstones", "secret_operation_journal", "provider_settings"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table); err != nil {
			return fmt.Errorf("purge rpa assistant private table %s: %w", table, err)
		}
	}
	if _, err := tx.ExecContext(ctx, defaultProviderSettingsSQL); err != nil {
		return fmt.Errorf("recreate rpa assistant provider settings: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit rpa assistant private purge: %w", err)
	}
	return nil
}

func requireOneRevision(result sql.Result) error {
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read rpa assistant update count: %w", err)
	}
	if count != 1 {
		return ErrRevisionConflict
	}
	return nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

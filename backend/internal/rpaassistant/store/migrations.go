package store

import (
	"context"
	"database/sql"
	"fmt"
)

const CurrentSchemaVersion = 4

type migration struct {
	version     int
	description string
	statements  []string
}

var privateMigrations = []migration{
	{
		version:     1,
		description: "provider settings",
		statements: []string{
			providerSettingsTableSQL,
			defaultProviderSettingsSQL,
		},
	},
	{
		version:     2,
		description: "secret operation journal",
		statements: []string{
			secretOperationJournalTableSQL,
			secretOperationJournalIndexSQL,
		},
	},
	{
		version:     3,
		description: "assistant sessions and bounded repair",
		statements: []string{
			assistantSessionsTableSQL,
			assistantEventsTableSQL,
			assistantEventsUniqueSQL,
			assistantSessionsExpirySQL,
			failureChainsTableSQL,
			failureChainsRunStepSQL,
			repairAttemptsTableSQL,
			cleanupTombstonesTableSQL,
		},
	},
	{
		version:     4,
		description: "encrypted assistant messages and attachments",
		statements: []string{
			assistantMessagesTableSQL,
			assistantAttachmentsTableSQL,
			assistantAttachmentsDigestSQL,
			assistantMessageAttachmentsTableSQL,
			assistantMessagesSessionSQL,
		},
	},
}

const assistantMessagesTableSQL = `CREATE TABLE IF NOT EXISTS assistant_messages (
	message_id TEXT PRIMARY KEY,
	session_id TEXT NOT NULL REFERENCES assistant_sessions(session_id) ON DELETE CASCADE,
	ordinal INTEGER NOT NULL CHECK (ordinal > 0),
	role TEXT NOT NULL CHECK (role IN ('user', 'assistant')),
	request_kind TEXT NOT NULL DEFAULT 'chat',
	ciphertext BLOB NOT NULL,
	nonce BLOB NOT NULL,
	redacted_text TEXT NOT NULL DEFAULT '[encrypted]',
	created_at TEXT NOT NULL,
	expires_at TEXT NOT NULL,
	UNIQUE(session_id, ordinal)
)`

const assistantAttachmentsTableSQL = `CREATE TABLE IF NOT EXISTS assistant_attachments (
	attachment_id TEXT PRIMARY KEY,
	session_id TEXT NOT NULL REFERENCES assistant_sessions(session_id) ON DELETE CASCADE,
	message_id TEXT NOT NULL DEFAULT '',
	source_kind TEXT NOT NULL CHECK (source_kind IN ('upload', 'paste', 'page_screenshot')),
	display_name TEXT NOT NULL,
	mime TEXT NOT NULL CHECK (mime IN ('image/png', 'image/jpeg')),
	width INTEGER NOT NULL CHECK (width BETWEEN 1 AND 2048),
	height INTEGER NOT NULL CHECK (height BETWEEN 1 AND 2048),
	size_bytes INTEGER NOT NULL CHECK (size_bytes BETWEEN 1 AND 2097152),
	sha256 TEXT NOT NULL,
	ciphertext_name TEXT NOT NULL UNIQUE,
	state TEXT NOT NULL DEFAULT 'available' CHECK (state IN ('available', 'missing', 'pending_delete')),
	created_at TEXT NOT NULL,
	expires_at TEXT NOT NULL
)`

const assistantAttachmentsDigestSQL = `CREATE UNIQUE INDEX IF NOT EXISTS idx_assistant_attachments_session_digest
	ON assistant_attachments(session_id, sha256)`

const assistantMessageAttachmentsTableSQL = `CREATE TABLE IF NOT EXISTS assistant_message_attachments (
	message_id TEXT NOT NULL REFERENCES assistant_messages(message_id) ON DELETE CASCADE,
	attachment_id TEXT NOT NULL REFERENCES assistant_attachments(attachment_id) ON DELETE CASCADE,
	ordinal INTEGER NOT NULL CHECK (ordinal BETWEEN 1 AND 4),
	PRIMARY KEY (message_id, ordinal),
	UNIQUE (message_id, attachment_id)
)`

const assistantMessagesSessionSQL = `CREATE INDEX IF NOT EXISTS idx_assistant_messages_session
	ON assistant_messages(session_id, ordinal)`

const assistantSessionsTableSQL = `CREATE TABLE IF NOT EXISTS assistant_sessions (
	session_id TEXT PRIMARY KEY,
	workflow_id TEXT NOT NULL DEFAULT '',
	run_id TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'active',
	redacted_user_text TEXT NOT NULL DEFAULT '',
	redacted_assistant_text TEXT NOT NULL DEFAULT '',
	task_spec_json TEXT NOT NULL DEFAULT '',
	patch_json TEXT NOT NULL DEFAULT '',
	report_json TEXT NOT NULL DEFAULT '',
	decision TEXT NOT NULL DEFAULT '',
	provider TEXT NOT NULL DEFAULT '',
	model TEXT NOT NULL DEFAULT '',
	protocol TEXT NOT NULL DEFAULT '',
	usage_json TEXT NOT NULL DEFAULT '',
	definition_hash TEXT NOT NULL DEFAULT '',
	event_count INTEGER NOT NULL DEFAULT 0 CHECK (event_count >= 0 AND event_count <= 512),
	size_bytes INTEGER NOT NULL DEFAULT 0 CHECK (size_bytes >= 0 AND size_bytes <= 262144),
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	expires_at TEXT NOT NULL
)`

const assistantEventsTableSQL = `CREATE TABLE IF NOT EXISTS assistant_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	session_id TEXT NOT NULL REFERENCES assistant_sessions(session_id) ON DELETE CASCADE,
	request_id TEXT NOT NULL,
	global_sequence INTEGER NOT NULL CHECK (global_sequence > 0),
	event_type TEXT NOT NULL,
	stage TEXT NOT NULL DEFAULT '',
	payload_json TEXT NOT NULL DEFAULT '',
	provider TEXT NOT NULL DEFAULT '',
	model TEXT NOT NULL DEFAULT '',
	protocol TEXT NOT NULL DEFAULT '',
	usage_json TEXT NOT NULL DEFAULT '',
	size_bytes INTEGER NOT NULL CHECK (size_bytes >= 0 AND size_bytes <= 32768),
	created_at TEXT NOT NULL
)`

const assistantEventsUniqueSQL = `CREATE UNIQUE INDEX IF NOT EXISTS idx_assistant_events_idempotency
	ON assistant_events(session_id, request_id, global_sequence)`
const assistantSessionsExpirySQL = `CREATE INDEX IF NOT EXISTS idx_assistant_sessions_expiry ON assistant_sessions(expires_at, session_id)`

const failureChainsTableSQL = `CREATE TABLE IF NOT EXISTS failure_chains (
	chain_id TEXT PRIMARY KEY,
	run_id TEXT NOT NULL,
	step_id TEXT NOT NULL,
	workflow_id TEXT NOT NULL,
	node_id TEXT NOT NULL,
	state TEXT NOT NULL CHECK (state IN ('available', 'reserved', 'completed', 'exhausted', 'expired')),
	reserved_attempts INTEGER NOT NULL DEFAULT 0 CHECK (reserved_attempts BETWEEN 0 AND 2),
	expires_at TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
)`
const failureChainsRunStepSQL = `CREATE UNIQUE INDEX IF NOT EXISTS idx_failure_chains_run_step ON failure_chains(run_id, step_id)`

const repairAttemptsTableSQL = `CREATE TABLE IF NOT EXISTS repair_attempts (
	chain_id TEXT NOT NULL REFERENCES failure_chains(chain_id) ON DELETE CASCADE,
	ordinal INTEGER NOT NULL CHECK (ordinal BETWEEN 1 AND 2),
	scope_id TEXT NOT NULL,
	scope_digest TEXT NOT NULL,
	provider_outcome TEXT NOT NULL DEFAULT '',
	outcome_code TEXT NOT NULL DEFAULT '',
	admission_disposition TEXT NOT NULL DEFAULT '',
	disposition_code TEXT NOT NULL DEFAULT '',
	reserved_at TEXT NOT NULL,
	completed_at TEXT,
	disposition_at TEXT,
	PRIMARY KEY (chain_id, ordinal)
)`

const cleanupTombstonesTableSQL = `CREATE TABLE IF NOT EXISTS cleanup_tombstones (
	tombstone_id TEXT PRIMARY KEY,
	kind TEXT NOT NULL,
	state TEXT NOT NULL,
	detail_code TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
)`

const providerSettingsTableSQL = `CREATE TABLE IF NOT EXISTS provider_settings (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	revision INTEGER NOT NULL DEFAULT 0 CHECK (revision >= 0),
	service_url TEXT NOT NULL DEFAULT '',
	protocol TEXT NOT NULL DEFAULT 'automatic',
	model TEXT NOT NULL DEFAULT '',
	models_url TEXT NOT NULL DEFAULT '',
	responses_url TEXT NOT NULL DEFAULT '',
	chat_completions_url TEXT NOT NULL DEFAULT '',
	messages_url TEXT NOT NULL DEFAULT '',
	screenshot_policy TEXT NOT NULL DEFAULT 'ask',
	conversation_retention_enabled INTEGER NOT NULL DEFAULT 1 CHECK (conversation_retention_enabled IN (0, 1)),
	conversation_retention_days INTEGER NOT NULL DEFAULT 30 CHECK (conversation_retention_days BETWEEN 0 AND 3650),
	key_state TEXT NOT NULL DEFAULT 'unconfigured',
	key_mode TEXT NOT NULL DEFAULT '',
	credential_reference TEXT NOT NULL DEFAULT '',
	capability_json TEXT NOT NULL DEFAULT '',
	capability_fingerprint TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
)`

const defaultProviderSettingsSQL = `INSERT OR IGNORE INTO provider_settings (id) VALUES (1)`

const secretOperationJournalTableSQL = `CREATE TABLE IF NOT EXISTS secret_operation_journal (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	kind TEXT NOT NULL,
	key_mode TEXT NOT NULL,
	credential_reference TEXT NOT NULL,
	attempt_count INTEGER NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
	last_state TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
)`

const secretOperationJournalIndexSQL = `CREATE INDEX IF NOT EXISTS idx_secret_operation_journal_pending
	ON secret_operation_journal(kind, id)`

var providerSettingsRepairColumns = map[string]string{
	"revision":                       "INTEGER NOT NULL DEFAULT 0",
	"service_url":                    "TEXT NOT NULL DEFAULT ''",
	"protocol":                       "TEXT NOT NULL DEFAULT 'automatic'",
	"model":                          "TEXT NOT NULL DEFAULT ''",
	"models_url":                     "TEXT NOT NULL DEFAULT ''",
	"responses_url":                  "TEXT NOT NULL DEFAULT ''",
	"chat_completions_url":           "TEXT NOT NULL DEFAULT ''",
	"messages_url":                   "TEXT NOT NULL DEFAULT ''",
	"screenshot_policy":              "TEXT NOT NULL DEFAULT 'ask'",
	"conversation_retention_enabled": "INTEGER NOT NULL DEFAULT 1",
	"conversation_retention_days":    "INTEGER NOT NULL DEFAULT 30",
	"key_state":                      "TEXT NOT NULL DEFAULT 'unconfigured'",
	"key_mode":                       "TEXT NOT NULL DEFAULT ''",
	"credential_reference":           "TEXT NOT NULL DEFAULT ''",
	"capability_json":                "TEXT NOT NULL DEFAULT ''",
	"capability_fingerprint":         "TEXT NOT NULL DEFAULT ''",
	"updated_at":                     "TEXT NOT NULL DEFAULT ''",
}

var secretJournalRepairColumns = map[string]string{
	"kind":                 "TEXT NOT NULL DEFAULT ''",
	"key_mode":             "TEXT NOT NULL DEFAULT ''",
	"credential_reference": "TEXT NOT NULL DEFAULT ''",
	"attempt_count":        "INTEGER NOT NULL DEFAULT 0",
	"last_state":           "TEXT NOT NULL DEFAULT ''",
	"created_at":           "TEXT NOT NULL DEFAULT ''",
	"updated_at":           "TEXT NOT NULL DEFAULT ''",
}

var assistantSessionRepairColumns = map[string]string{
	"workflow_id": "TEXT NOT NULL DEFAULT ''", "run_id": "TEXT NOT NULL DEFAULT ''", "status": "TEXT NOT NULL DEFAULT 'active'",
	"redacted_user_text": "TEXT NOT NULL DEFAULT ''", "redacted_assistant_text": "TEXT NOT NULL DEFAULT ''",
	"task_spec_json": "TEXT NOT NULL DEFAULT ''", "patch_json": "TEXT NOT NULL DEFAULT ''", "report_json": "TEXT NOT NULL DEFAULT ''",
	"decision": "TEXT NOT NULL DEFAULT ''", "provider": "TEXT NOT NULL DEFAULT ''", "model": "TEXT NOT NULL DEFAULT ''", "protocol": "TEXT NOT NULL DEFAULT ''",
	"usage_json": "TEXT NOT NULL DEFAULT ''", "definition_hash": "TEXT NOT NULL DEFAULT ''", "event_count": "INTEGER NOT NULL DEFAULT 0",
	"size_bytes": "INTEGER NOT NULL DEFAULT 0", "created_at": "TEXT NOT NULL DEFAULT ''", "updated_at": "TEXT NOT NULL DEFAULT ''", "expires_at": "TEXT NOT NULL DEFAULT ''",
}

var assistantEventRepairColumns = map[string]string{
	"request_id": "TEXT NOT NULL DEFAULT ''", "global_sequence": "INTEGER NOT NULL DEFAULT 0", "event_type": "TEXT NOT NULL DEFAULT ''",
	"stage": "TEXT NOT NULL DEFAULT ''", "payload_json": "TEXT NOT NULL DEFAULT ''", "provider": "TEXT NOT NULL DEFAULT ''",
	"model": "TEXT NOT NULL DEFAULT ''", "protocol": "TEXT NOT NULL DEFAULT ''", "usage_json": "TEXT NOT NULL DEFAULT ''",
	"size_bytes": "INTEGER NOT NULL DEFAULT 0", "created_at": "TEXT NOT NULL DEFAULT ''",
}

var failureChainRepairColumns = map[string]string{
	"run_id": "TEXT NOT NULL DEFAULT ''", "step_id": "TEXT NOT NULL DEFAULT ''", "workflow_id": "TEXT NOT NULL DEFAULT ''",
	"node_id": "TEXT NOT NULL DEFAULT ''", "state": "TEXT NOT NULL DEFAULT 'expired'", "reserved_attempts": "INTEGER NOT NULL DEFAULT 0",
	"expires_at": "TEXT NOT NULL DEFAULT ''", "created_at": "TEXT NOT NULL DEFAULT ''", "updated_at": "TEXT NOT NULL DEFAULT ''",
}

var repairAttemptRepairColumns = map[string]string{
	"ordinal": "INTEGER NOT NULL DEFAULT 0", "scope_id": "TEXT NOT NULL DEFAULT ''", "scope_digest": "TEXT NOT NULL DEFAULT ''",
	"provider_outcome": "TEXT NOT NULL DEFAULT ''", "outcome_code": "TEXT NOT NULL DEFAULT ''", "admission_disposition": "TEXT NOT NULL DEFAULT ''",
	"disposition_code": "TEXT NOT NULL DEFAULT ''", "reserved_at": "TEXT NOT NULL DEFAULT ''", "completed_at": "TEXT", "disposition_at": "TEXT",
}

var cleanupTombstoneRepairColumns = map[string]string{
	"kind": "TEXT NOT NULL DEFAULT ''", "state": "TEXT NOT NULL DEFAULT 'erasure_incomplete'", "detail_code": "TEXT NOT NULL DEFAULT ''",
	"target_name": "TEXT NOT NULL DEFAULT ''", "created_at": "TEXT NOT NULL DEFAULT ''", "updated_at": "TEXT NOT NULL DEFAULT ''",
}

var assistantMessageRepairColumns = map[string]string{
	"session_id": "TEXT NOT NULL DEFAULT ''", "ordinal": "INTEGER NOT NULL DEFAULT 0", "role": "TEXT NOT NULL DEFAULT 'user'",
	"request_kind": "TEXT NOT NULL DEFAULT 'chat'", "ciphertext": "BLOB NOT NULL DEFAULT X''", "nonce": "BLOB NOT NULL DEFAULT X''",
	"redacted_text": "TEXT NOT NULL DEFAULT '[encrypted]'", "created_at": "TEXT NOT NULL DEFAULT ''", "expires_at": "TEXT NOT NULL DEFAULT ''",
}

var assistantAttachmentRepairColumns = map[string]string{
	"session_id": "TEXT NOT NULL DEFAULT ''", "message_id": "TEXT NOT NULL DEFAULT ''", "source_kind": "TEXT NOT NULL DEFAULT 'upload'",
	"display_name": "TEXT NOT NULL DEFAULT ''", "mime": "TEXT NOT NULL DEFAULT 'image/png'", "width": "INTEGER NOT NULL DEFAULT 1",
	"height": "INTEGER NOT NULL DEFAULT 1", "size_bytes": "INTEGER NOT NULL DEFAULT 1", "sha256": "TEXT NOT NULL DEFAULT ''",
	"ciphertext_name": "TEXT NOT NULL DEFAULT ''", "state": "TEXT NOT NULL DEFAULT 'missing'", "created_at": "TEXT NOT NULL DEFAULT ''", "expires_at": "TEXT NOT NULL DEFAULT ''",
}

var assistantMessageAttachmentRepairColumns = map[string]string{
	"message_id": "TEXT NOT NULL DEFAULT ''", "attachment_id": "TEXT NOT NULL DEFAULT ''", "ordinal": "INTEGER NOT NULL DEFAULT 0",
}

func (s *Store) migrate(ctx context.Context) error {
	if s == nil || s.db == nil {
		return ErrClosed
	}
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		description TEXT NOT NULL,
		applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		return fmt.Errorf("create rpa assistant migration table: %w", err)
	}

	var current int
	if err := s.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(version), 0) FROM schema_migrations").Scan(&current); err != nil {
		return fmt.Errorf("read rpa assistant schema version: %w", err)
	}
	var userVersion int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&userVersion); err != nil {
		return fmt.Errorf("read rpa assistant user version: %w", err)
	}
	if current > CurrentSchemaVersion || userVersion > CurrentSchemaVersion {
		return fmt.Errorf("rpa assistant private schema is newer than this build: migrations=%d user_version=%d supported=%d", current, userVersion, CurrentSchemaVersion)
	}
	for _, next := range privateMigrations {
		if next.version <= current {
			continue
		}
		if err := s.applyMigration(ctx, next); err != nil {
			return err
		}
	}
	if err := s.repairSchema(ctx); err != nil {
		return fmt.Errorf("repair rpa assistant private schema: %w", err)
	}
	return nil
}

func (s *Store) applyMigration(ctx context.Context, next migration) error {
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, statement := range next.statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply rpa assistant migration %d: %w", next.version, err)
		}
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO schema_migrations(version, description) VALUES (?, ?)",
		next.version, next.description,
	); err != nil {
		return fmt.Errorf("record rpa assistant migration %d: %w", next.version, err)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", next.version)); err != nil {
		return fmt.Errorf("record rpa assistant user version %d: %w", next.version, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit rpa assistant migration %d: %w", next.version, err)
	}
	return nil
}

func (s *Store) repairSchema(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, providerSettingsTableSQL); err != nil {
		return err
	}
	if err := ensureColumns(ctx, s.db, "provider_settings", providerSettingsRepairColumns); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, defaultProviderSettingsSQL); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, secretOperationJournalTableSQL); err != nil {
		return err
	}
	if err := ensureColumns(ctx, s.db, "secret_operation_journal", secretJournalRepairColumns); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, secretOperationJournalIndexSQL); err != nil {
		return err
	}
	for _, statement := range []string{assistantSessionsTableSQL, assistantEventsTableSQL, failureChainsTableSQL, repairAttemptsTableSQL, cleanupTombstonesTableSQL, assistantMessagesTableSQL, assistantAttachmentsTableSQL, assistantMessageAttachmentsTableSQL} {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	for table, columns := range map[string]map[string]string{
		"assistant_sessions": assistantSessionRepairColumns, "assistant_events": assistantEventRepairColumns,
		"failure_chains": failureChainRepairColumns, "repair_attempts": repairAttemptRepairColumns,
		"cleanup_tombstones": cleanupTombstoneRepairColumns, "assistant_messages": assistantMessageRepairColumns,
		"assistant_attachments": assistantAttachmentRepairColumns, "assistant_message_attachments": assistantMessageAttachmentRepairColumns,
	} {
		if err := ensureColumns(ctx, s.db, table, columns); err != nil {
			return err
		}
	}
	for _, statement := range []string{assistantEventsUniqueSQL, assistantSessionsExpirySQL, failureChainsRunStepSQL, assistantAttachmentsDigestSQL, assistantMessagesSessionSQL} {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	_, err := s.db.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", CurrentSchemaVersion))
	return err
}

func ensureColumns(ctx context.Context, db *sql.DB, table string, definitions map[string]string) error {
	rows, err := db.QueryContext(ctx, "PRAGMA table_info("+table+")")
	if err != nil {
		return err
	}
	present := make(map[string]bool)
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, dataType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		present[name] = true
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for name, definition := range definitions {
		if present[name] {
			continue
		}
		if _, err := db.ExecContext(ctx, "ALTER TABLE "+table+" ADD COLUMN "+name+" "+definition); err != nil {
			return fmt.Errorf("repair %s.%s: %w", table, name, err)
		}
	}
	return nil
}

func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	if s == nil || s.db == nil {
		return 0, ErrClosed
	}
	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, fmt.Errorf("read rpa assistant user version: %w", err)
	}
	return version, nil
}

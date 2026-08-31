package store

import (
	"context"
	"strings"
	"testing"
)

func TestPrivateMigrations(t *testing.T) {
	ctx := context.Background()
	privateStore, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()

	version, err := privateStore.SchemaVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if version != CurrentSchemaVersion {
		t.Fatalf("schema version = %d", version)
	}
	for _, table := range []string{"provider_settings", "secret_operation_journal", "assistant_sessions", "assistant_events", "assistant_messages", "assistant_attachments", "assistant_message_attachments", "failure_chains", "repair_attempts", "cleanup_tombstones", "schema_migrations"} {
		var count int
		if err := privateStore.db.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table,
		).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("missing private table %q", table)
		}
	}

	if _, err := privateStore.db.ExecContext(ctx, "DROP TABLE secret_operation_journal"); err != nil {
		t.Fatal(err)
	}
	if err := privateStore.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := privateStore.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var repaired int
	if err := privateStore.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'secret_operation_journal'",
	).Scan(&repaired); err != nil {
		t.Fatal(err)
	}
	if repaired != 1 {
		t.Fatal("idempotent repair did not restore secret journal")
	}

	if _, err := privateStore.db.ExecContext(ctx, "DROP TABLE provider_settings"); err != nil {
		t.Fatal(err)
	}
	if _, err := privateStore.db.ExecContext(ctx, "CREATE TABLE provider_settings (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	if err := privateStore.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	settings, err := privateStore.LoadProviderSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Revision != 0 || settings.Protocol == "" {
		t.Fatalf("repaired provider settings = %#v", settings)
	}

	if _, err := privateStore.db.ExecContext(ctx, "DROP TABLE assistant_events"); err != nil {
		t.Fatal(err)
	}
	if _, err := privateStore.db.ExecContext(ctx, "CREATE TABLE assistant_events (id INTEGER PRIMARY KEY, session_id TEXT NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	if err := privateStore.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err := privateStore.db.QueryContext(ctx, "PRAGMA table_info(assistant_events)")
	if err != nil {
		t.Fatal(err)
	}
	columns := map[string]bool{}
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, dataType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &primaryKey); err != nil {
			t.Fatal(err)
		}
		columns[name] = true
	}
	rows.Close()
	for _, column := range []string{"request_id", "global_sequence", "event_type", "payload_json", "created_at"} {
		if !columns[column] {
			t.Fatalf("assistant event repair missed %s", column)
		}
	}
}

func TestPrivateMigrationRefusesFutureSchema(t *testing.T) {
	root := t.TempDir()
	privateStore, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := privateStore.db.Exec("INSERT INTO schema_migrations(version, description) VALUES (?, ?)", CurrentSchemaVersion+1, "future"); err != nil {
		t.Fatal(err)
	}
	if _, err := privateStore.db.Exec("PRAGMA user_version = 5"); err != nil {
		t.Fatal(err)
	}
	if err := privateStore.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root); err == nil || !strings.Contains(err.Error(), "newer than this build") {
		t.Fatalf("future schema open error = %v", err)
	}
}

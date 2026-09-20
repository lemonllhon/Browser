package database

import (
	"path/filepath"
	"testing"
)

func TestMigrateRepairsSchemaWhenMigrationVersionIsAlreadyLatest(t *testing.T) {
	db, err := NewDB(filepath.Join(t.TempDir(), "damaged.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.conn.Exec(`
		CREATE TABLE schema_migrations (
			version    INTEGER PRIMARY KEY,
			desc       TEXT NOT NULL DEFAULT '',
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.conn.Exec(
		`INSERT INTO schema_migrations (version, desc) VALUES (?, ?)`,
		migrations[len(migrations)-1].version,
		"damaged latest marker",
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.conn.Exec(`CREATE TABLE browser_profiles (
		profile_id       TEXT PRIMARY KEY,
		profile_name     TEXT NOT NULL,
		user_data_dir    TEXT NOT NULL DEFAULT '',
		core_id          TEXT NOT NULL DEFAULT '',
		fingerprint_args TEXT NOT NULL DEFAULT '[]',
		proxy_id         TEXT NOT NULL DEFAULT '',
		proxy_config     TEXT NOT NULL DEFAULT '',
		launch_args      TEXT NOT NULL DEFAULT '[]',
		tags             TEXT NOT NULL DEFAULT '[]',
		keywords         TEXT NOT NULL DEFAULT '[]',
		created_at       DATETIME NOT NULL,
		updated_at       DATETIME NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.conn.Exec(`CREATE TABLE browser_proxies (
		proxy_id     TEXT PRIMARY KEY,
		proxy_name   TEXT NOT NULL,
		proxy_config TEXT NOT NULL,
		dns_servers  TEXT NOT NULL DEFAULT '',
		sort_order   INTEGER NOT NULL DEFAULT 0,
		created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		t.Fatal(err)
	}

	if err := db.Migrate(); err != nil {
		t.Fatalf("Migrate should repair damaged latest schema: %v", err)
	}

	requiredColumns := map[string][]string{
		"browser_profiles": {
			"group_id",
			"proxy_bind_source_id",
			"auto_proxy_switch_mode",
			"auto_proxy_switch_rotate_by_group",
			"auto_proxy_switch_used_proxy_ids",
			"auto_proxy_switch_fixed",
			"is_locked",
		},
		"browser_proxies": {
			"group_name",
			"last_ip_health_json",
			"source_display_name",
			"source_filter_json",
			"probe_policy_json",
			"last_probe_meta_json",
			"allow_auto_probe_front",
		},
		"browser_proxy_source_probe_policies": {
			"source_meta_json",
		},
	}
	for table, columns := range requiredColumns {
		for _, column := range columns {
			if !testColumnExists(t, db, table, column) {
				t.Fatalf("expected repaired column %s.%s", table, column)
			}
		}
	}
	for _, table := range []string{
		"browser_groups",
		"browser_extensions",
		"browser_profile_extensions",
		"rpa_scheduler_states",
		"browser_proxy_source_probe_policies",
		"browser_proxy_source_quarantine",
		"browser_proxy_maintenance_config",
	} {
		if !testTableExists(t, db, table) {
			t.Fatalf("expected repaired table %s", table)
		}
	}
	var enabled, intervalM, autoDelete int
	if err := db.conn.QueryRow(`SELECT enabled, interval_m, auto_delete
		FROM browser_proxy_maintenance_config WHERE config_id='global'`).Scan(&enabled, &intervalM, &autoDelete); err != nil {
		t.Fatalf("expected default proxy maintenance config: %v", err)
	}
	if enabled != 0 || intervalM != 60 || autoDelete != 1 {
		t.Fatalf("unexpected default proxy maintenance config: enabled=%d interval=%d autoDelete=%d", enabled, intervalM, autoDelete)
	}
}

func testTableExists(t *testing.T, db *DB, table string) bool {
	t.Helper()
	var count int
	if err := db.conn.QueryRow(`SELECT COUNT(1) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count > 0
}

func testColumnExists(t *testing.T, db *DB, table string, column string) bool {
	t.Helper()
	rows, err := db.conn.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name string
		var dataType string
		var notNull int
		var defaultValue interface{}
		var pk int
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &pk); err != nil {
			t.Fatal(err)
		}
		if name == column {
			return true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return false
}

func TestMigrateMultiTemplateRunProvenanceFromSingleTemplate(t *testing.T) {
	db, err := NewDB(filepath.Join(t.TempDir(), "single-template.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.conn.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, desc TEXT NOT NULL DEFAULT '', applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	for _, migration := range migrations {
		if migration.version > 36 {
			break
		}
		if err := db.applyMigration(migration); err != nil {
			t.Fatal(err)
		}
	}
	for _, statement := range []string{
		`INSERT INTO rpa_workflows (workflow_id,created_at,updated_at) VALUES ('w','now','now')`,
		`INSERT INTO rpa_tasks (task_id,task_name,workflow_id,task_type,created_at,updated_at) VALUES ('t','task','w','immediate','now','now')`,
		`INSERT INTO rpa_runs (run_id,task_id,instance_template_id,created_at) VALUES ('r','t','legacy-template','now')`,
		`INSERT INTO rpa_run_instances (run_instance_id,run_id,profile_id,created_at) VALUES ('i','r','legacy-profile','now')`,
	} {
		if _, err := db.conn.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	var templateID, profileID string
	if err := db.conn.QueryRow(`SELECT instance_template_id,profile_id FROM rpa_run_instances WHERE run_instance_id='i'`).Scan(&templateID, &profileID); err != nil {
		t.Fatal(err)
	}
	if templateID != "legacy-template" || profileID != "legacy-profile" {
		t.Fatalf("legacy mapping lost: %s %s", templateID, profileID)
	}
	if _, err := db.conn.Exec(`UPDATE rpa_run_instances SET instance_template_id='per-instance-template' WHERE run_instance_id='i'`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	if err := db.conn.QueryRow(`SELECT instance_template_id FROM rpa_run_instances WHERE run_instance_id='i'`).Scan(&templateID); err != nil {
		t.Fatal(err)
	}
	if templateID != "per-instance-template" {
		t.Fatal("schema repair overwrote per-instance provenance")
	}
}

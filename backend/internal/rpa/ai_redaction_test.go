package rpa

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRedactAIAuditMapRemovesSecretsContentAndURLQueries(t *testing.T) {
	redacted := RedactAIAuditMap(map[string]any{
		"password": "hunter2",
		"nested": map[string]any{
			"email": "alice@example.com",
			"phone": "+1 (415) 555-0123",
			"otp":   "123456",
			"url":   "https://example.test/path?token=secret#fragment",
			"value": "sensitive form value",
		},
	})
	encoded, err := json.Marshal(redacted)
	if err != nil {
		t.Fatal(err)
	}
	text := string(encoded)
	for _, secret := range []string{"hunter2", "alice@example.com", "555-0123", "123456", "token=secret", "fragment", "sensitive form value"} {
		if strings.Contains(text, secret) {
			t.Fatalf("redacted AI audit payload still contains %q: %s", secret, text)
		}
	}
	if !strings.Contains(text, AIAuditRedacted) || !strings.Contains(text, "https://example.test/path") {
		t.Fatalf("redacted AI audit payload lost its safe projection: %s", text)
	}
}

func TestSanitizeStoredAIAuditDataRewritesLegacyRows(t *testing.T) {
	dao := newAIDAOForTest(t)
	legacy := "alice@example.com 123456 https://example.test/path?token=secret#fragment"
	if _, err := dao.db.Exec(`
		INSERT INTO rpa_ai_agent_runs
			(run_id, workflow_id, node_id, kind, objective, status, stop_reason, summary, step_count, max_steps, duration_ms, started_at, ended_at, created_at)
		VALUES ('legacy-run', 'wf', 'node', 'node', ?, 'failed', ?, ?, 1, 1, 1, '', '', '2026-09-20T00:00:00Z')`, legacy, legacy, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := dao.db.Exec(`
		INSERT INTO rpa_ai_agent_steps
			(run_id, step_index, tool, ok, summary, error, duration_ms, result_json, params_json, created_at)
		VALUES ('legacy-run', 1, 'forms', 0, ?, ?, 1, '{"value":"secret-value"}', '{"password":"secret-password"}', '2026-09-20T00:00:00Z')`, legacy, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := dao.db.Exec(`
		INSERT INTO rpa_ai_failure_chains
			(run_id, workflow_id, node_id, node_type, classification, bundle_json, outcome, summary, created_at)
		VALUES ('legacy-run', 'wf', 'node', 'forms', 'failed', '{"html":"secret-html"}', 'failed', ?, '2026-09-20T00:00:00Z')`, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := dao.db.Exec(`
		INSERT INTO rpa_ai_tool_approvals
			(approval_id, run_id, node_id, tool, params_json, state, issued_at, expires_at, decided_at, created_at)
		VALUES ('legacy-approval', 'legacy-run', 'node', 'forms', '{"token":"secret-token"}', 'auto_granted', '', '', '', '2026-09-20T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	loaded, err := dao.GetAIAgentRun("legacy-run", "wf")
	if err != nil {
		t.Fatal(err)
	}
	readProjection := loaded.Objective + loaded.StopReason + loaded.Summary
	for _, secret := range []string{"alice@example.com", "123456", "token=secret", "fragment"} {
		if strings.Contains(readProjection, secret) {
			t.Fatalf("legacy AI audit read projection still contains %q: %s", secret, readProjection)
		}
	}
	if err := dao.SanitizeStoredAIAuditData(); err != nil {
		t.Fatal(err)
	}
	queries := []string{
		`SELECT objective || stop_reason || summary FROM rpa_ai_agent_runs WHERE run_id='legacy-run'`,
		`SELECT summary || error || result_json || params_json FROM rpa_ai_agent_steps WHERE run_id='legacy-run'`,
		`SELECT bundle_json || summary FROM rpa_ai_failure_chains WHERE run_id='legacy-run'`,
		`SELECT params_json FROM rpa_ai_tool_approvals WHERE approval_id='legacy-approval'`,
	}
	for _, query := range queries {
		var stored string
		if err := dao.db.QueryRow(query).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"alice@example.com", "123456", "token=secret", "secret-value", "secret-password", "secret-html", "secret-token"} {
			if strings.Contains(stored, secret) {
				t.Fatalf("legacy AI audit row still contains %q: %s", secret, stored)
			}
		}
	}
}

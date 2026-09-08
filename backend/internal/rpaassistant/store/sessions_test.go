package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"trace-browser/backend/internal/rpaassistant/provider"
)

func TestSessionMigrationsRetentionAndClearHistory(t *testing.T) {
	privateStore, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	var secureDelete int
	if err := privateStore.db.QueryRow("PRAGMA secure_delete").Scan(&secureDelete); err != nil || secureDelete != 1 {
		t.Fatalf("secure_delete=%d err=%v", secureDelete, err)
	}
	sessions := NewSessionStore(privateStore)
	now := time.Now().UTC()
	event := AssistantEventRecord{SessionID: "session", RequestID: "request", GlobalSequence: 1, EventType: "request", RedactedUserText: "redacted task", WorkflowID: "workflow", RunID: "run", CreatedAt: now, ExpiresAt: now.Add(30 * 24 * time.Hour)}
	if err := sessions.AppendEvent(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if err := sessions.AppendEvent(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	foreign := event
	foreign.RequestID, foreign.GlobalSequence, foreign.WorkflowID = "request-2", 2, "other-workflow"
	if err := sessions.AppendEvent(context.Background(), foreign); !errors.Is(err, ErrSessionWorkflowMismatch) {
		t.Fatalf("workflow rebinding error = %v", err)
	}
	loaded, err := sessions.LoadSession(context.Background(), "session")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.EventCount != 1 || len(loaded.Events) != 1 {
		t.Fatalf("idempotency failed: %+v", loaded)
	}
	if _, err := privateStore.db.Exec(`INSERT INTO failure_chains(chain_id,run_id,step_id,workflow_id,node_id,state,reserved_attempts,expires_at,created_at,updated_at) VALUES('chain','run','step','workflow','node','available',0,?,?,?)`, formatUTC(now.Add(time.Hour)), formatUTC(now), formatUTC(now)); err != nil {
		t.Fatal(err)
	}
	result, err := sessions.ClearSessions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !result.PhysicalErasureComplete || result.DeletedSessions != 1 {
		t.Fatalf("clear result: %+v", result)
	}
	var chainCount int
	if err := privateStore.db.QueryRow("SELECT COUNT(*) FROM failure_chains").Scan(&chainCount); err != nil || chainCount != 1 {
		t.Fatalf("failure chain was cleared")
	}
}

func TestSessionPrivacyBoundaryAndErasureRetry(t *testing.T) {
	privateStore, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	sessions := NewSessionStore(privateStore)
	err = sessions.AppendEvent(context.Background(), AssistantEventRecord{SessionID: "session", RequestID: "request", GlobalSequence: 1, EventType: "request", Payload: map[string]any{"pageContext": map[string]any{"elementRef": "secret"}}})
	if !errors.Is(err, ErrSessionPrivacyBoundary) {
		t.Fatalf("expected privacy error, got %v", err)
	}
	err = sessions.AppendEvent(context.Background(), AssistantEventRecord{SessionID: "session", RequestID: "selector", GlobalSequence: 1, EventType: "request", Payload: map[string]any{"selector": "#raw-private-copy"}})
	if !errors.Is(err, ErrSessionPrivacyBoundary) {
		t.Fatalf("expected selector privacy error, got %v", err)
	}
	for index, key := range []string{"api_key", "API-KEY", "element_ref", "Element-Ref", "page_context", "Page-Context", "selector_binding", "Selector-Binding"} {
		err = sessions.AppendEvent(context.Background(), AssistantEventRecord{SessionID: "session", RequestID: "private-key", GlobalSequence: uint64(index + 2), EventType: "request", Payload: map[string]any{key: "private"}})
		if !errors.Is(err, ErrSessionPrivacyBoundary) {
			t.Fatalf("expected normalized privacy error for %q, got %v", key, err)
		}
	}
	if err := sessions.AppendEvent(context.Background(), AssistantEventRecord{SessionID: "session", RequestID: "request", GlobalSequence: 1, EventType: "request", RedactedUserText: "canary"}); err != nil {
		t.Fatal(err)
	}
	failed := true
	privateStore.maintenanceExec = func(ctx context.Context, statement string) error {
		if statement == "VACUUM" && failed {
			failed = false
			return os.ErrPermission
		}
		_, err := privateStore.db.ExecContext(ctx, statement)
		return err
	}
	if _, err := sessions.ClearSessions(context.Background()); !errors.Is(err, ErrErasureIncomplete) {
		t.Fatalf("expected erasure failure, got %v", err)
	}
	count, _ := privateStore.PendingCleanupTombstones(context.Background())
	if count != 1 {
		t.Fatalf("tombstones=%d", count)
	}
	if err := privateStore.RetryPhysicalErasure(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestRetentionUsesSessionCreationTimeAndConfiguredDays(t *testing.T) {
	privateStore, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	if _, err := privateStore.db.Exec("UPDATE provider_settings SET conversation_retention_days = 7 WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	sessions := NewSessionStore(privateStore)
	// 相对当前时间构造创建时刻：硬编码的过去日期会随真实时间推移跨过保留期
	// （此前固定 2026-08-31 + 7 天保留，9 月 8 日起附件过期导致 LoadSession 失败）。
	created := time.Now().UTC().Add(-24 * time.Hour).Truncate(time.Second)
	for sequence, at := range []time.Time{created, created.Add(24 * time.Hour)} {
		if err := sessions.AppendEvent(context.Background(), AssistantEventRecord{SessionID: "session", RequestID: "request", GlobalSequence: uint64(sequence + 1), EventType: "request", CreatedAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := sessions.LoadSession(context.Background(), "session")
	if err != nil {
		t.Fatal(err)
	}
	want := created.Add(7 * 24 * time.Hour)
	if !loaded.ExpiresAt.Equal(want) {
		t.Fatalf("expiresAt = %s, want %s", loaded.ExpiresAt, want)
	}
}

func TestErasureRetryRunsBeforeStoreReopens(t *testing.T) {
	root := t.TempDir()
	privateStore, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	sessions := NewSessionStore(privateStore)
	if err := sessions.AppendEvent(context.Background(), AssistantEventRecord{SessionID: "session", RequestID: "request", GlobalSequence: 1, EventType: "request", RedactedUserText: "restart-erasure-canary"}); err != nil {
		t.Fatal(err)
	}
	privateStore.maintenanceExec = func(ctx context.Context, statement string) error {
		if statement == "VACUUM" {
			return os.ErrPermission
		}
		_, err := privateStore.db.ExecContext(ctx, statement)
		return err
	}
	if _, err := sessions.ClearSessions(context.Background()); !errors.Is(err, ErrErasureIncomplete) {
		t.Fatalf("clear error = %v", err)
	}
	privateStore.maintenanceExec = nil
	if err := privateStore.Close(); err != nil {
		t.Fatal(err)
	}
	privateStore, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	if pending, err := privateStore.PendingCleanupTombstones(context.Background()); err != nil || pending != 0 {
		t.Fatalf("pending tombstones = %d, %v", pending, err)
	}
}

func TestRetentionDisableFailureLeavesSettingEnabled(t *testing.T) {
	privateStore, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	sessions := NewSessionStore(privateStore)
	if err := sessions.AppendEvent(context.Background(), AssistantEventRecord{SessionID: "session", RequestID: "request", GlobalSequence: 1, EventType: "request", RedactedUserText: "retention-canary"}); err != nil {
		t.Fatal(err)
	}
	privateStore.maintenanceExec = func(ctx context.Context, statement string) error {
		if statement == "VACUUM" {
			return os.ErrPermission
		}
		_, err := privateStore.db.ExecContext(ctx, statement)
		return err
	}
	_, err = sessions.DisableRetentionAndSaveMetadata(context.Background(), 0, ProviderMetadata{
		Protocol: provider.ProtocolAutomatic, ScreenshotPolicy: "ask", ConversationRetentionEnabled: false,
	})
	if !errors.Is(err, ErrErasureIncomplete) {
		t.Fatalf("disable error = %v", err)
	}
	settings, err := privateStore.LoadProviderSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !settings.ConversationRetentionEnabled || settings.Revision != 0 {
		t.Fatalf("failed disable changed settings: %+v", settings)
	}
}

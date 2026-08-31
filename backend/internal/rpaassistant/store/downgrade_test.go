package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPurgeForDowngradeConfirmationAndPrivateTables(t *testing.T) {
	privateStore, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	if _, err := privateStore.PurgeForDowngrade(context.Background(), "continue"); !errors.Is(err, ErrDowngradeConfirmationRequired) {
		t.Fatalf("expected confirmation, got %v", err)
	}
	now := time.Now().UTC()
	if _, err := privateStore.db.Exec(`INSERT INTO failure_chains(chain_id,run_id,step_id,workflow_id,node_id,state,reserved_attempts,expires_at,created_at,updated_at) VALUES('chain','run','step','workflow','node','available',0,?,?,?)`, formatUTC(now.Add(time.Hour)), formatUTC(now), formatUTC(now)); err != nil {
		t.Fatal(err)
	}
	result, err := privateStore.PurgeForDowngrade(context.Background(), DowngradePurgeConfirmation)
	if err != nil {
		t.Fatal(err)
	}
	if !result.ReadyForRemoval || !result.PhysicalErasureComplete {
		t.Fatalf("result=%+v", result)
	}
	var count int
	if err := privateStore.db.QueryRow("SELECT COUNT(*) FROM failure_chains").Scan(&count); err != nil || count != 0 {
		t.Fatalf("count=%d err=%v", count, err)
	}
}

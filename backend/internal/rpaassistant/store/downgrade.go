package store

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const DowngradePurgeConfirmation = "PURGE AI PRIVATE DATA FOR DOWNGRADE"

var ErrDowngradeConfirmationRequired = errors.New("downgrade purge confirmation required")

type DowngradePurgeResult struct {
	Code                    string `json:"code"`
	PhysicalErasureComplete bool   `json:"physicalErasureComplete"`
	ReadyForRemoval         bool   `json:"readyForRemoval"`
}

func (s *Store) PurgeForDowngrade(ctx context.Context, confirmation string) (DowngradePurgeResult, error) {
	if confirmation != DowngradePurgeConfirmation {
		return DowngradePurgeResult{Code: "confirmation_required"}, ErrDowngradeConfirmationRequired
	}
	if s == nil || s.db == nil {
		return DowngradePurgeResult{}, ErrClosed
	}
	s.maintenance.Lock()
	defer s.maintenance.Unlock()
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return DowngradePurgeResult{}, err
	}
	defer tx.Rollback()
	for _, table := range []string{"assistant_events", "assistant_sessions", "repair_attempts", "failure_chains", "cleanup_tombstones", "secret_operation_journal", "provider_settings"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table); err != nil {
			return DowngradePurgeResult{}, fmt.Errorf("purge downgrade table %s: %w", table, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return DowngradePurgeResult{}, fmt.Errorf("commit downgrade private purge: %w", err)
	}
	if err := s.secureEraseLocked(ctx); err != nil {
		return DowngradePurgeResult{Code: "erasure_incomplete"}, errors.Join(ErrErasureIncomplete, err)
	}
	return DowngradePurgeResult{Code: "purged", PhysicalErasureComplete: true, ReadyForRemoval: true}, nil
}

func (s *Store) PendingCleanupTombstones(ctx context.Context) (int, error) {
	if s == nil || s.db == nil {
		return 0, ErrClosed
	}
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cleanup_tombstones WHERE state <> 'complete'").Scan(&count)
	return count, err
}

func (s *Store) RetryPhysicalErasure(ctx context.Context) error {
	if s == nil || s.db == nil {
		return ErrClosed
	}
	s.maintenance.Lock()
	defer s.maintenance.Unlock()
	return s.retryPhysicalErasureLocked(ctx)
}

func cleanupTimestamp() string {
	return formatUTC(time.Now().UTC())
}

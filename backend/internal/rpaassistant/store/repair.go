package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrRepairAttemptsExhausted = errors.New("rpa assistant repair attempts exhausted")
	ErrRepairAttemptConflict   = errors.New("rpa assistant repair attempt conflict")
)

type FailureChainRecord struct {
	ChainID          string
	RunID            string
	StepID           string
	WorkflowID       string
	NodeID           string
	State            string
	ReservedAttempts int
	ExpiresAt        time.Time
}

type RepairAttemptRecord struct {
	ChainID         string
	Ordinal         int
	ScopeID         string
	ScopeDigest     string
	Outcome         string
	OutcomeCode     string
	Disposition     string
	DispositionCode string
	ReservedAt      time.Time
	CompletedAt     *time.Time
}

func (s *Store) ReserveRepairAttempt(ctx context.Context, chain FailureChainRecord, scopeID, scopeDigest string, now time.Time) (RepairAttemptRecord, error) {
	if s == nil || s.db == nil {
		return RepairAttemptRecord{}, ErrClosed
	}
	chain.ChainID = strings.TrimSpace(chain.ChainID)
	chain.RunID = strings.TrimSpace(chain.RunID)
	chain.StepID = strings.TrimSpace(chain.StepID)
	chain.WorkflowID = strings.TrimSpace(chain.WorkflowID)
	chain.NodeID = strings.TrimSpace(chain.NodeID)
	scopeID = strings.TrimSpace(scopeID)
	scopeDigest = strings.TrimSpace(scopeDigest)
	now = now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if chain.ChainID == "" || chain.RunID == "" || chain.StepID == "" || chain.WorkflowID == "" || chain.NodeID == "" || scopeID == "" || scopeDigest == "" || chain.ExpiresAt.IsZero() || !now.Before(chain.ExpiresAt) {
		return RepairAttemptRecord{}, ErrRepairAttemptConflict
	}
	s.maintenance.RLock()
	defer s.maintenance.RUnlock()
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return RepairAttemptRecord{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM failure_chains WHERE expires_at <= ?", formatUTC(now)); err != nil {
		return RepairAttemptRecord{}, fmt.Errorf("purge expired repair chains before reservation: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO failure_chains
		(chain_id, run_id, step_id, workflow_id, node_id, state, reserved_attempts, expires_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 'available', 0, ?, ?, ?)`,
		chain.ChainID, chain.RunID, chain.StepID, chain.WorkflowID, chain.NodeID,
		formatUTC(chain.ExpiresAt), formatUTC(now), formatUTC(now))
	if err != nil {
		return RepairAttemptRecord{}, fmt.Errorf("create repair failure chain: %w", err)
	}
	var stored FailureChainRecord
	var expiresAt string
	err = tx.QueryRowContext(ctx, `SELECT chain_id, run_id, step_id, workflow_id, node_id, state, reserved_attempts, expires_at
		FROM failure_chains WHERE chain_id = ?`, chain.ChainID).Scan(
		&stored.ChainID, &stored.RunID, &stored.StepID, &stored.WorkflowID, &stored.NodeID,
		&stored.State, &stored.ReservedAttempts, &expiresAt,
	)
	if err != nil {
		return RepairAttemptRecord{}, fmt.Errorf("read repair failure chain: %w", err)
	}
	stored.ExpiresAt, err = parseUTC(expiresAt)
	if err != nil || stored.RunID != chain.RunID || stored.StepID != chain.StepID || stored.WorkflowID != chain.WorkflowID || stored.NodeID != chain.NodeID || !now.Before(stored.ExpiresAt) {
		return RepairAttemptRecord{}, ErrRepairAttemptConflict
	}
	if stored.ReservedAttempts >= 2 {
		_, _ = tx.ExecContext(ctx, "UPDATE failure_chains SET state = 'exhausted', updated_at = ? WHERE chain_id = ?", formatUTC(now), chain.ChainID)
		_ = tx.Commit()
		return RepairAttemptRecord{}, ErrRepairAttemptsExhausted
	}
	ordinal := stored.ReservedAttempts + 1
	result, err := tx.ExecContext(ctx, `UPDATE failure_chains SET reserved_attempts = ?, state = 'reserved', updated_at = ?
		WHERE chain_id = ? AND reserved_attempts = ? AND expires_at > ?`, ordinal, formatUTC(now), chain.ChainID, stored.ReservedAttempts, formatUTC(now))
	if err != nil {
		return RepairAttemptRecord{}, fmt.Errorf("reserve repair attempt: %w", err)
	}
	if count, _ := result.RowsAffected(); count != 1 {
		return RepairAttemptRecord{}, ErrRepairAttemptConflict
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO repair_attempts
		(chain_id, ordinal, scope_id, scope_digest, provider_outcome, admission_disposition, reserved_at)
		VALUES (?, ?, ?, ?, '', '', ?)`, chain.ChainID, ordinal, scopeID, scopeDigest, formatUTC(now)); err != nil {
		return RepairAttemptRecord{}, fmt.Errorf("record repair attempt reservation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return RepairAttemptRecord{}, fmt.Errorf("commit repair attempt reservation: %w", err)
	}
	return RepairAttemptRecord{ChainID: chain.ChainID, Ordinal: ordinal, ScopeID: scopeID, ScopeDigest: scopeDigest, ReservedAt: now}, nil
}

func (s *Store) FinalizeRepairAttempt(ctx context.Context, chainID string, ordinal int, outcome, outcomeCode string, now time.Time) (RepairAttemptRecord, error) {
	if s == nil || s.db == nil {
		return RepairAttemptRecord{}, ErrClosed
	}
	if !validRepairOutcome(outcome) || ordinal < 1 || ordinal > 2 {
		return RepairAttemptRecord{}, ErrRepairAttemptConflict
	}
	now = effectiveUTC(now)
	s.maintenance.RLock()
	defer s.maintenance.RUnlock()
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return RepairAttemptRecord{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE repair_attempts SET provider_outcome = ?, outcome_code = ?, completed_at = ?
		WHERE chain_id = ? AND ordinal = ? AND provider_outcome = ''`, outcome, boundedReason(outcomeCode), formatUTC(now), strings.TrimSpace(chainID), ordinal)
	if err != nil {
		return RepairAttemptRecord{}, fmt.Errorf("finalize repair attempt: %w", err)
	}
	if count, _ := result.RowsAffected(); count != 1 {
		return RepairAttemptRecord{}, ErrRepairAttemptConflict
	}
	state := "available"
	if outcome == "admission_created" {
		state = "completed"
	}
	var reserved int
	if err := tx.QueryRowContext(ctx, "SELECT reserved_attempts FROM failure_chains WHERE chain_id = ?", strings.TrimSpace(chainID)).Scan(&reserved); err != nil {
		return RepairAttemptRecord{}, fmt.Errorf("read repair attempt count: %w", err)
	}
	if reserved >= 2 && outcome != "admission_created" {
		state = "exhausted"
	}
	if _, err := tx.ExecContext(ctx, "UPDATE failure_chains SET state = ?, updated_at = ? WHERE chain_id = ?", state, formatUTC(now), strings.TrimSpace(chainID)); err != nil {
		return RepairAttemptRecord{}, fmt.Errorf("update repair failure chain: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return RepairAttemptRecord{}, fmt.Errorf("commit repair attempt outcome: %w", err)
	}
	return s.LoadRepairAttempt(ctx, chainID, ordinal)
}

func (s *Store) SetRepairAdmissionDisposition(ctx context.Context, chainID string, ordinal int, disposition, reason string, now time.Time) error {
	if !validAdmissionDisposition(disposition) || ordinal < 1 || ordinal > 2 {
		return ErrRepairAttemptConflict
	}
	s.maintenance.RLock()
	defer s.maintenance.RUnlock()
	result, err := s.db.ExecContext(ctx, `UPDATE repair_attempts SET admission_disposition = ?, disposition_code = ?, disposition_at = ?
		WHERE chain_id = ? AND ordinal = ? AND provider_outcome = 'admission_created'`,
		disposition, boundedReason(reason), formatUTC(effectiveUTC(now)), strings.TrimSpace(chainID), ordinal)
	if err != nil {
		return fmt.Errorf("set repair admission disposition: %w", err)
	}
	if count, _ := result.RowsAffected(); count != 1 {
		return ErrRepairAttemptConflict
	}
	return nil
}

func (s *Store) LoadFailureChain(ctx context.Context, chainID string, now time.Time) (FailureChainRecord, error) {
	if s == nil || s.db == nil {
		return FailureChainRecord{}, ErrClosed
	}
	now = effectiveUTC(now)
	s.maintenance.RLock()
	defer s.maintenance.RUnlock()
	var record FailureChainRecord
	var expiresAt string
	err := s.db.QueryRowContext(ctx, `SELECT chain_id, run_id, step_id, workflow_id, node_id, state, reserved_attempts, expires_at
		FROM failure_chains WHERE chain_id = ?`, strings.TrimSpace(chainID)).Scan(
		&record.ChainID, &record.RunID, &record.StepID, &record.WorkflowID, &record.NodeID,
		&record.State, &record.ReservedAttempts, &expiresAt,
	)
	if err != nil {
		return FailureChainRecord{}, err
	}
	record.ExpiresAt, err = parseUTC(expiresAt)
	if err != nil {
		return FailureChainRecord{}, err
	}
	if !now.Before(record.ExpiresAt) {
		record.State = "expired"
	}
	return record, nil
}

func (s *Store) LoadRepairAttempt(ctx context.Context, chainID string, ordinal int) (RepairAttemptRecord, error) {
	if s == nil || s.db == nil {
		return RepairAttemptRecord{}, ErrClosed
	}
	s.maintenance.RLock()
	defer s.maintenance.RUnlock()
	return loadRepairAttempt(ctx, s.db, chainID, ordinal)
}

func (s *Store) ListRepairAttempts(ctx context.Context, chainID string) ([]RepairAttemptRecord, error) {
	if s == nil || s.db == nil {
		return nil, ErrClosed
	}
	s.maintenance.RLock()
	defer s.maintenance.RUnlock()
	rows, err := s.db.QueryContext(ctx, `SELECT ordinal FROM repair_attempts WHERE chain_id = ? ORDER BY ordinal`, strings.TrimSpace(chainID))
	if err != nil {
		return nil, err
	}
	ordinals := []int{}
	for rows.Next() {
		var ordinal int
		if err := rows.Scan(&ordinal); err != nil {
			rows.Close()
			return nil, err
		}
		ordinals = append(ordinals, ordinal)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	result := make([]RepairAttemptRecord, 0, len(ordinals))
	for _, ordinal := range ordinals {
		record, err := loadRepairAttempt(ctx, s.db, chainID, ordinal)
		if err != nil {
			return nil, err
		}
		result = append(result, record)
	}
	return result, nil
}

func loadRepairAttempt(ctx context.Context, query rowQueryer, chainID string, ordinal int) (RepairAttemptRecord, error) {
	var record RepairAttemptRecord
	var reservedAt, completedAt sql.NullString
	err := query.QueryRowContext(ctx, `SELECT chain_id, ordinal, scope_id, scope_digest, provider_outcome, outcome_code,
		admission_disposition, disposition_code, reserved_at, completed_at
		FROM repair_attempts WHERE chain_id = ? AND ordinal = ?`, strings.TrimSpace(chainID), ordinal).Scan(
		&record.ChainID, &record.Ordinal, &record.ScopeID, &record.ScopeDigest, &record.Outcome, &record.OutcomeCode,
		&record.Disposition, &record.DispositionCode, &reservedAt, &completedAt,
	)
	if err != nil {
		return RepairAttemptRecord{}, err
	}
	if reservedAt.Valid {
		record.ReservedAt, err = parseUTC(reservedAt.String)
		if err != nil {
			return RepairAttemptRecord{}, err
		}
	}
	if completedAt.Valid && completedAt.String != "" {
		value, parseErr := parseUTC(completedAt.String)
		if parseErr != nil {
			return RepairAttemptRecord{}, parseErr
		}
		record.CompletedAt = &value
	}
	return record, nil
}

func (s *Store) RecoverInterruptedRepairAttempts(ctx context.Context, now time.Time) (int64, error) {
	if s == nil || s.db == nil {
		return 0, ErrClosed
	}
	now = effectiveUTC(now)
	s.maintenance.RLock()
	defer s.maintenance.RUnlock()
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE repair_attempts
		SET provider_outcome = 'process_interrupted', outcome_code = 'process_restart', completed_at = ?
		WHERE provider_outcome = ''`, formatUTC(now))
	if err != nil {
		return 0, fmt.Errorf("recover interrupted repair attempts: %w", err)
	}
	count, _ := result.RowsAffected()
	if _, err := tx.ExecContext(ctx, `UPDATE failure_chains SET
		state = CASE WHEN reserved_attempts >= 2 THEN 'exhausted' ELSE 'available' END,
		updated_at = ? WHERE state = 'reserved'`, formatUTC(now)); err != nil {
		return 0, fmt.Errorf("recover interrupted repair chains: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit interrupted repair recovery: %w", err)
	}
	return count, nil
}

type rowQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func validRepairOutcome(value string) bool {
	switch value {
	case "admission_created", "validation_rejected", "provider_failed", "cancelled", "invalid_output", "policy_rejected", "process_interrupted":
		return true
	default:
		return false
	}
}

func validAdmissionDisposition(value string) bool {
	switch value {
	case "admission_pending", "discarded", "commit_rejected", "committed":
		return true
	default:
		return false
	}
}

func boundedReason(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 256 {
		value = value[:256]
	}
	return value
}

func effectiveUTC(value time.Time) time.Time {
	value = value.UTC()
	if value.IsZero() {
		return time.Now().UTC()
	}
	return value
}

func formatUTC(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}

func parseUTC(value string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse rpa assistant UTC timestamp: %w", err)
	}
	return parsed.UTC(), nil
}

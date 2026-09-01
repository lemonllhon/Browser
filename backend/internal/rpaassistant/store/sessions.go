package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	DefaultSessionRetention = 30 * 24 * time.Hour
	MaxSessionBytes         = 256 * 1024
	MaxSessionEvents        = 512
	MaxEventBytes           = 32 * 1024
	MaxSessionTextBytes     = 16 * 1024
)

var (
	ErrSessionPrivacyBoundary  = errors.New("rpa assistant session payload crosses privacy boundary")
	ErrSessionLimit            = errors.New("rpa assistant session limit exceeded")
	ErrSessionWorkflowMismatch = errors.New("rpa assistant session belongs to another workflow")
	ErrErasureIncomplete       = errors.New("erasure_incomplete")
)

type AssistantEventRecord struct {
	SessionID             string
	RequestID             string
	GlobalSequence        uint64
	EventType             string
	Stage                 string
	Payload               any
	Provider              string
	Model                 string
	Protocol              string
	Usage                 any
	WorkflowID            string
	RunID                 string
	RedactedUserText      string
	RedactedAssistantText string
	TaskSpec              any
	Patch                 any
	Report                any
	Decision              string
	DefinitionHash        string
	CreatedAt             time.Time
	ExpiresAt             time.Time
}

type AssistantSession struct {
	SessionID             string                 `json:"sessionId"`
	WorkflowID            string                 `json:"workflowId"`
	RunID                 string                 `json:"runId"`
	RunAvailable          bool                   `json:"runAvailable"`
	Status                string                 `json:"status"`
	RedactedUserText      string                 `json:"redactedUserText"`
	RedactedAssistantText string                 `json:"redactedAssistantText"`
	TaskSpec              json.RawMessage        `json:"taskSpec,omitempty"`
	Patch                 json.RawMessage        `json:"patch,omitempty"`
	Report                json.RawMessage        `json:"report,omitempty"`
	Decision              string                 `json:"decision"`
	Provider              string                 `json:"provider"`
	Model                 string                 `json:"model"`
	Protocol              string                 `json:"protocol"`
	Usage                 json.RawMessage        `json:"usage,omitempty"`
	DefinitionHash        string                 `json:"definitionHash"`
	EventCount            int                    `json:"eventCount"`
	SizeBytes             int                    `json:"sizeBytes"`
	CreatedAt             time.Time              `json:"createdAt"`
	UpdatedAt             time.Time              `json:"updatedAt"`
	ExpiresAt             time.Time              `json:"expiresAt"`
	Events                []AssistantStoredEvent `json:"events"`
}

type AssistantStoredEvent struct {
	RequestID      string          `json:"requestId"`
	GlobalSequence uint64          `json:"globalSequence"`
	EventType      string          `json:"eventType"`
	Stage          string          `json:"stage"`
	Payload        json.RawMessage `json:"payload,omitempty"`
	Provider       string          `json:"provider"`
	Model          string          `json:"model"`
	Protocol       string          `json:"protocol"`
	Usage          json.RawMessage `json:"usage,omitempty"`
	CreatedAt      time.Time       `json:"createdAt"`
}

type SessionQuery struct {
	Before time.Time
	Limit  int
}

type SessionPage struct {
	Sessions   []AssistantSession `json:"sessions"`
	NextBefore *time.Time         `json:"nextBefore,omitempty"`
}

type ClearResult struct {
	DeletedSessions         int64  `json:"deletedSessions"`
	DeletedEvents           int64  `json:"deletedEvents"`
	PhysicalErasureComplete bool   `json:"physicalErasureComplete"`
	Code                    string `json:"code"`
}

type PurgeResult struct {
	DeletedSessions int64 `json:"deletedSessions"`
	DeletedEvents   int64 `json:"deletedEvents"`
	DeletedChains   int64 `json:"deletedChains"`
}

type SessionStore struct {
	private *Store
}

func NewSessionStore(private *Store) *SessionStore {
	return &SessionStore{private: private}
}

func (s *SessionStore) AppendEvent(ctx context.Context, event AssistantEventRecord) error {
	if s == nil || s.private == nil || s.private.db == nil {
		return ErrClosed
	}
	explicitExpiry := !event.ExpiresAt.IsZero()
	normalized, payloadJSON, usageJSON, taskJSON, patchJSON, reportJSON, err := normalizeSessionEvent(event)
	if err != nil {
		return err
	}
	s.private.maintenance.RLock()
	defer s.private.maintenance.RUnlock()
	tx, err := s.private.beginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var retentionEnabled, retentionDays int
	if err := tx.QueryRowContext(ctx, "SELECT conversation_retention_enabled, conversation_retention_days FROM provider_settings WHERE id = 1").Scan(&retentionEnabled, &retentionDays); err != nil {
		return fmt.Errorf("read assistant session retention setting: %w", err)
	}
	if retentionEnabled == 0 {
		return nil
	}
	if retentionDays < 1 || retentionDays > 3650 {
		return ErrSessionLimit
	}
	if !explicitExpiry {
		normalized.ExpiresAt = normalized.CreatedAt.Add(time.Duration(retentionDays) * 24 * time.Hour)
	}
	created := formatUTC(normalized.CreatedAt)
	expires := formatUTC(normalized.ExpiresAt)
	metadataBytes := sessionMetadataBytes(normalized, usageJSON, taskJSON, patchJSON, reportJSON)
	if metadataBytes > MaxSessionBytes {
		return ErrSessionLimit
	}
	_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO assistant_sessions
		(session_id, workflow_id, run_id, status, redacted_user_text, redacted_assistant_text,
		task_spec_json, patch_json, report_json, decision, provider, model, protocol, usage_json,
		definition_hash, event_count, size_bytes, created_at, updated_at, expires_at)
		VALUES (?, ?, ?, 'active', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?, ?, ?)`,
		normalized.SessionID, normalized.WorkflowID, normalized.RunID,
		normalized.RedactedUserText, normalized.RedactedAssistantText,
		taskJSON, patchJSON, reportJSON, boundedReason(normalized.Decision),
		boundedReason(normalized.Provider), boundedReason(normalized.Model), boundedReason(normalized.Protocol), usageJSON,
		boundedReason(normalized.DefinitionHash), created, created, expires,
	)
	if err != nil {
		return fmt.Errorf("create assistant session: %w", err)
	}
	var eventCount, sizeBytes int
	var storedWorkflowID string
	if err := tx.QueryRowContext(ctx, "SELECT workflow_id, event_count, size_bytes FROM assistant_sessions WHERE session_id = ?", normalized.SessionID).Scan(&storedWorkflowID, &eventCount, &sizeBytes); err != nil {
		return fmt.Errorf("read assistant session limits: %w", err)
	}
	if storedWorkflowID != "" && normalized.WorkflowID != "" && storedWorkflowID != normalized.WorkflowID {
		return ErrSessionWorkflowMismatch
	}
	eventBytes := len(payloadJSON) + len(usageJSON) + len(normalized.EventType) + len(normalized.Stage) + len(normalized.Provider) + len(normalized.Model) + len(normalized.Protocol)
	if eventBytes > MaxEventBytes || eventCount >= MaxSessionEvents || sizeBytes+eventBytes+metadataBytes > MaxSessionBytes {
		return ErrSessionLimit
	}
	result, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO assistant_events
		(session_id, request_id, global_sequence, event_type, stage, payload_json, provider, model, protocol, usage_json, size_bytes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		normalized.SessionID, normalized.RequestID, normalized.GlobalSequence, normalized.EventType,
		normalized.Stage, payloadJSON, normalized.Provider, normalized.Model, normalized.Protocol, usageJSON, eventBytes, created,
	)
	if err != nil {
		return fmt.Errorf("append assistant event: %w", err)
	}
	inserted, _ := result.RowsAffected()
	if inserted == 0 {
		return tx.Commit()
	}
	_, err = tx.ExecContext(ctx, `UPDATE assistant_sessions SET
		workflow_id = CASE WHEN workflow_id = '' AND ? <> '' THEN ? ELSE workflow_id END,
		run_id = CASE WHEN ? <> '' THEN ? ELSE run_id END,
		redacted_user_text = CASE WHEN ? <> '' THEN ? ELSE redacted_user_text END,
		redacted_assistant_text = CASE WHEN ? <> '' THEN ? ELSE redacted_assistant_text END,
		task_spec_json = CASE WHEN ? <> '' THEN ? ELSE task_spec_json END,
		patch_json = CASE WHEN ? <> '' THEN ? ELSE patch_json END,
		report_json = CASE WHEN ? <> '' THEN ? ELSE report_json END,
		decision = CASE WHEN ? <> '' THEN ? ELSE decision END,
		provider = CASE WHEN ? <> '' THEN ? ELSE provider END,
		model = CASE WHEN ? <> '' THEN ? ELSE model END,
		protocol = CASE WHEN ? <> '' THEN ? ELSE protocol END,
		usage_json = CASE WHEN ? <> '' THEN ? ELSE usage_json END,
		definition_hash = CASE WHEN ? <> '' THEN ? ELSE definition_hash END,
		event_count = event_count + 1, size_bytes = size_bytes + ?, updated_at = ?
		WHERE session_id = ?`,
		normalized.WorkflowID, normalized.WorkflowID, normalized.RunID, normalized.RunID,
		normalized.RedactedUserText, normalized.RedactedUserText, normalized.RedactedAssistantText, normalized.RedactedAssistantText,
		taskJSON, taskJSON, patchJSON, patchJSON, reportJSON, reportJSON,
		normalized.Decision, boundedReason(normalized.Decision), normalized.Provider, boundedReason(normalized.Provider),
		normalized.Model, boundedReason(normalized.Model), normalized.Protocol, boundedReason(normalized.Protocol),
		usageJSON, usageJSON, normalized.DefinitionHash, boundedReason(normalized.DefinitionHash), eventBytes+metadataBytes, created, normalized.SessionID,
	)
	if err != nil {
		return fmt.Errorf("update assistant session audit: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit assistant event: %w", err)
	}
	return nil
}

func (s *SessionStore) LoadSession(ctx context.Context, sessionID string) (AssistantSession, error) {
	if s == nil || s.private == nil || s.private.db == nil {
		return AssistantSession{}, ErrClosed
	}
	s.private.maintenance.RLock()
	defer s.private.maintenance.RUnlock()
	session, err := loadAssistantSession(ctx, s.private.db, strings.TrimSpace(sessionID))
	if err != nil {
		return AssistantSession{}, err
	}
	if !session.ExpiresAt.After(time.Now().UTC()) {
		return AssistantSession{}, ErrAttachmentExpired
	}
	rows, err := s.private.db.QueryContext(ctx, `SELECT request_id, global_sequence, event_type, stage, payload_json,
		provider, model, protocol, usage_json, created_at FROM assistant_events WHERE session_id = ? ORDER BY created_at, id`, session.SessionID)
	if err != nil {
		return AssistantSession{}, fmt.Errorf("list assistant session events: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var event AssistantStoredEvent
		var payload, usage, created string
		if err := rows.Scan(&event.RequestID, &event.GlobalSequence, &event.EventType, &event.Stage, &payload,
			&event.Provider, &event.Model, &event.Protocol, &usage, &created); err != nil {
			return AssistantSession{}, fmt.Errorf("read assistant session event: %w", err)
		}
		event.Payload = rawJSON(payload)
		event.Usage = rawJSON(usage)
		event.CreatedAt, err = parseUTC(created)
		if err != nil {
			return AssistantSession{}, err
		}
		session.Events = append(session.Events, event)
	}
	return session, rows.Err()
}

func (s *SessionStore) ListSessions(ctx context.Context, query SessionQuery) (SessionPage, error) {
	if s == nil || s.private == nil || s.private.db == nil {
		return SessionPage{}, ErrClosed
	}
	limit := query.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	before := query.Before.UTC()
	if before.IsZero() {
		before = time.Now().UTC().Add(100 * 365 * 24 * time.Hour)
	}
	s.private.maintenance.RLock()
	defer s.private.maintenance.RUnlock()
	rows, err := s.private.db.QueryContext(ctx, `SELECT session_id FROM assistant_sessions
		WHERE created_at < ? AND expires_at > ? ORDER BY created_at DESC, session_id DESC LIMIT ?`, formatUTC(before), formatUTC(time.Now().UTC()), limit+1)
	if err != nil {
		return SessionPage{}, fmt.Errorf("list assistant sessions: %w", err)
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return SessionPage{}, err
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return SessionPage{}, err
	}
	page := SessionPage{Sessions: []AssistantSession{}}
	if len(ids) > limit {
		ids = ids[:limit]
		last, loadErr := loadAssistantSession(ctx, s.private.db, ids[len(ids)-1])
		if loadErr != nil {
			return SessionPage{}, loadErr
		}
		value := last.CreatedAt
		page.NextBefore = &value
	}
	for _, id := range ids {
		session, loadErr := loadAssistantSession(ctx, s.private.db, id)
		if loadErr != nil {
			return SessionPage{}, loadErr
		}
		page.Sessions = append(page.Sessions, session)
	}
	return page, nil
}

func (s *SessionStore) ClearSessions(ctx context.Context) (ClearResult, error) {
	if s == nil || s.private == nil || s.private.db == nil {
		return ClearResult{}, ErrClosed
	}
	s.private.maintenance.Lock()
	defer s.private.maintenance.Unlock()
	return s.clearSessionsLocked(ctx, "assistant_history_clear")
}

func (s *SessionStore) DisableRetentionAndSaveMetadata(ctx context.Context, expectedRevision int64, metadata ProviderMetadata) (ProviderSettings, error) {
	if s == nil || s.private == nil || s.private.db == nil {
		return ProviderSettings{}, ErrClosed
	}
	if metadata.ConversationRetentionEnabled {
		return ProviderSettings{}, errors.New("retention disable metadata must be disabled")
	}
	s.private.maintenance.Lock()
	defer s.private.maintenance.Unlock()
	current, err := s.private.LoadProviderSettings(ctx)
	if err != nil {
		return ProviderSettings{}, err
	}
	if current.Revision != expectedRevision {
		return ProviderSettings{}, ErrRevisionConflict
	}
	if _, err := s.clearSessionsLocked(ctx, "retention_disabled"); err != nil {
		return ProviderSettings{}, err
	}
	return s.private.SaveMetadata(ctx, expectedRevision, metadata)
}

func (s *SessionStore) clearSessionsLocked(ctx context.Context, kind string) (ClearResult, error) {
	var pending int
	if err := s.private.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cleanup_tombstones WHERE state <> 'complete'").Scan(&pending); err != nil {
		return ClearResult{}, err
	}
	if pending > 0 {
		if err := s.private.retryPhysicalErasureLocked(ctx); err != nil {
			return ClearResult{Code: "erasure_incomplete"}, err
		}
	}
	var sessions, events int64
	if err := s.private.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM assistant_sessions").Scan(&sessions); err != nil {
		return ClearResult{}, err
	}
	if err := s.private.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM assistant_events").Scan(&events); err != nil {
		return ClearResult{}, err
	}
	attachmentNames, err := s.private.attachmentCiphertextNames(ctx, "")
	if err != nil {
		return ClearResult{}, err
	}
	now := time.Now().UTC()
	tombstoneID := fmt.Sprintf("cleanup-%d", now.UnixNano())
	tx, err := s.private.beginTx(ctx, nil)
	if err != nil {
		return ClearResult{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM assistant_events"); err != nil {
		return ClearResult{}, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM assistant_sessions"); err != nil {
		return ClearResult{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO cleanup_tombstones
		(tombstone_id, kind, state, created_at, updated_at) VALUES (?, ?, 'pending', ?, ?)`, tombstoneID, kind, formatUTC(now), formatUTC(now)); err != nil {
		return ClearResult{}, err
	}
	for index, name := range attachmentNames {
		if _, err := tx.ExecContext(ctx, `INSERT INTO cleanup_tombstones
			(tombstone_id, kind, state, target_name, created_at, updated_at) VALUES (?, 'attachment_file', 'pending', ?, ?, ?)`,
			fmt.Sprintf("%s-file-%d", tombstoneID, index), name, formatUTC(now), formatUTC(now)); err != nil {
			return ClearResult{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return ClearResult{}, err
	}
	if err := s.private.retryPhysicalErasureLocked(ctx); err != nil {
		_, _ = s.private.db.ExecContext(context.Background(), `UPDATE cleanup_tombstones
			SET state = 'erasure_incomplete', detail_code = ?, updated_at = ? WHERE tombstone_id = ?`, boundedReason(err.Error()), formatUTC(time.Now().UTC()), tombstoneID)
		return ClearResult{DeletedSessions: sessions, DeletedEvents: events, Code: "erasure_incomplete"}, errors.Join(ErrErasureIncomplete, err)
	}
	return ClearResult{DeletedSessions: sessions, DeletedEvents: events, PhysicalErasureComplete: true, Code: "cleared"}, nil
}

func (s *SessionStore) PurgeExpired(ctx context.Context, now time.Time) (PurgeResult, error) {
	if s == nil || s.private == nil || s.private.db == nil {
		return PurgeResult{}, ErrClosed
	}
	now = effectiveUTC(now)
	s.private.maintenance.Lock()
	defer s.private.maintenance.Unlock()
	tx, err := s.private.beginTx(ctx, nil)
	if err != nil {
		return PurgeResult{}, err
	}
	defer tx.Rollback()
	var result PurgeResult
	attachmentNames, err := attachmentCiphertextNamesQuery(ctx, tx, formatUTC(now))
	if err != nil {
		return PurgeResult{}, err
	}
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM assistant_events WHERE session_id IN (SELECT session_id FROM assistant_sessions WHERE expires_at <= ?)", formatUTC(now)).Scan(&result.DeletedEvents); err != nil {
		return PurgeResult{}, err
	}
	sessionResult, err := tx.ExecContext(ctx, "DELETE FROM assistant_sessions WHERE expires_at <= ?", formatUTC(now))
	if err != nil {
		return PurgeResult{}, err
	}
	result.DeletedSessions, _ = sessionResult.RowsAffected()
	chainResult, err := tx.ExecContext(ctx, "DELETE FROM failure_chains WHERE expires_at <= ?", formatUTC(now))
	if err != nil {
		return PurgeResult{}, err
	}
	result.DeletedChains, _ = chainResult.RowsAffected()
	for index, name := range attachmentNames {
		stamp := time.Now().UTC()
		if _, err := tx.ExecContext(ctx, `INSERT INTO cleanup_tombstones
			(tombstone_id, kind, state, target_name, created_at, updated_at) VALUES (?, 'attachment_file', 'pending', ?, ?, ?)`,
			fmt.Sprintf("expiry-%d-%d", stamp.UnixNano(), index), name, formatUTC(stamp), formatUTC(stamp)); err != nil {
			return PurgeResult{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return PurgeResult{}, err
	}
	if result.DeletedSessions+result.DeletedChains > 0 {
		if err := s.private.retryPhysicalErasureLocked(ctx); err != nil {
			tombstoneID := fmt.Sprintf("cleanup-%d", time.Now().UTC().UnixNano())
			_, _ = s.private.db.ExecContext(context.Background(), `INSERT OR REPLACE INTO cleanup_tombstones
				(tombstone_id, kind, state, detail_code, created_at, updated_at) VALUES (?, 'retention_purge', 'erasure_incomplete', ?, ?, ?)`,
				tombstoneID, boundedReason(err.Error()), formatUTC(time.Now().UTC()), formatUTC(time.Now().UTC()))
			return result, errors.Join(ErrErasureIncomplete, err)
		}
	}
	return result, nil
}

func (s *SessionStore) MarkRunUnavailable(ctx context.Context, runID string) error {
	if s == nil || s.private == nil || s.private.db == nil {
		return ErrClosed
	}
	_, err := s.private.db.ExecContext(ctx, "UPDATE assistant_sessions SET status = 'run_unavailable', updated_at = ? WHERE run_id = ?", formatUTC(time.Now().UTC()), strings.TrimSpace(runID))
	return err
}

func (s *SessionStore) ReconcileRunAvailability(ctx context.Context, available func(string) bool) error {
	if s == nil || s.private == nil || s.private.db == nil {
		return ErrClosed
	}
	if available == nil {
		return errors.New("run availability callback is required")
	}
	s.private.maintenance.RLock()
	defer s.private.maintenance.RUnlock()
	rows, err := s.private.db.QueryContext(ctx, "SELECT DISTINCT run_id FROM assistant_sessions WHERE run_id <> '' AND status <> 'run_unavailable'")
	if err != nil {
		return err
	}
	runIDs := []string{}
	for rows.Next() {
		var runID string
		if err := rows.Scan(&runID); err != nil {
			rows.Close()
			return err
		}
		runIDs = append(runIDs, runID)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, runID := range runIDs {
		if !available(runID) {
			if _, err := s.private.db.ExecContext(ctx, "UPDATE assistant_sessions SET status = 'run_unavailable', updated_at = ? WHERE run_id = ?", formatUTC(time.Now().UTC()), runID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) secureEraseLocked(ctx context.Context) error {
	for _, statement := range []string{"PRAGMA secure_delete = ON", "VACUUM", "PRAGMA wal_checkpoint(TRUNCATE)"} {
		if err := s.executeMaintenance(ctx, statement); err != nil {
			return fmt.Errorf("rpa assistant physical erasure failed: %w", err)
		}
	}
	return s.secureDatabaseFiles()
}

func (s *Store) completeCleanupTombstonesLocked(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM cleanup_tombstones WHERE state <> 'complete'"); err != nil {
		return err
	}
	if err := s.executeMaintenance(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		now := time.Now().UTC()
		_, _ = s.db.ExecContext(context.Background(), `INSERT OR REPLACE INTO cleanup_tombstones
			(tombstone_id, kind, state, detail_code, created_at, updated_at) VALUES (?, 'final_wal_truncate', 'erasure_incomplete', ?, ?, ?)`,
			fmt.Sprintf("cleanup-%d", now.UnixNano()), boundedReason(err.Error()), formatUTC(now), formatUTC(now))
		return err
	}
	return s.secureDatabaseFiles()
}

func (s *Store) retryPhysicalErasureLocked(ctx context.Context) error {
	if err := s.eraseAttachmentTombstonesLocked(ctx); err != nil {
		return errors.Join(ErrErasureIncomplete, err)
	}
	if err := s.secureEraseLocked(ctx); err != nil {
		return errors.Join(ErrErasureIncomplete, err)
	}
	if err := s.completeCleanupTombstonesLocked(ctx); err != nil {
		return errors.Join(ErrErasureIncomplete, err)
	}
	return nil
}

func normalizeSessionEvent(event AssistantEventRecord) (AssistantEventRecord, string, string, string, string, string, error) {
	event.SessionID = strings.TrimSpace(event.SessionID)
	event.RequestID = strings.TrimSpace(event.RequestID)
	event.EventType = strings.TrimSpace(event.EventType)
	event.Stage = boundedReason(event.Stage)
	if event.SessionID == "" || event.RequestID == "" || event.GlobalSequence == 0 || !allowedSessionEventType(event.EventType) {
		return AssistantEventRecord{}, "", "", "", "", "", ErrSessionPrivacyBoundary
	}
	if len(event.RedactedUserText) > MaxSessionTextBytes || len(event.RedactedAssistantText) > MaxSessionTextBytes || containsForbiddenAssistantText(event.RedactedUserText) || containsForbiddenAssistantText(event.RedactedAssistantText) {
		return AssistantEventRecord{}, "", "", "", "", "", ErrSessionPrivacyBoundary
	}
	payload, err := marshalPrivateJSON(event.Payload)
	if err != nil {
		return AssistantEventRecord{}, "", "", "", "", "", err
	}
	usage, err := marshalPrivateJSON(event.Usage)
	if err != nil {
		return AssistantEventRecord{}, "", "", "", "", "", err
	}
	task, err := marshalPrivateJSON(event.TaskSpec)
	if err != nil {
		return AssistantEventRecord{}, "", "", "", "", "", err
	}
	patch, err := marshalPrivateJSON(event.Patch)
	if err != nil {
		return AssistantEventRecord{}, "", "", "", "", "", err
	}
	report, err := marshalPrivateJSON(event.Report)
	if err != nil {
		return AssistantEventRecord{}, "", "", "", "", "", err
	}
	event.CreatedAt = effectiveUTC(event.CreatedAt)
	if event.ExpiresAt.IsZero() {
		event.ExpiresAt = event.CreatedAt.Add(DefaultSessionRetention)
	} else {
		event.ExpiresAt = event.ExpiresAt.UTC()
	}
	if !event.CreatedAt.Before(event.ExpiresAt) {
		return AssistantEventRecord{}, "", "", "", "", "", ErrSessionLimit
	}
	return event, payload, usage, task, patch, report, nil
}

func marshalPrivateJSON(value any) (string, error) {
	if value == nil {
		return "", nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	if len(encoded) > MaxSessionBytes {
		return "", ErrSessionLimit
	}
	var decoded any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		return "", err
	}
	if containsForbiddenAssistantValue(decoded) {
		return "", ErrSessionPrivacyBoundary
	}
	return string(encoded), nil
}

func sessionMetadataBytes(event AssistantEventRecord, usage, task, patch, report string) int {
	return len(event.WorkflowID) + len(event.RunID) + len(event.RedactedUserText) + len(event.RedactedAssistantText) +
		len(event.Decision) + len(event.Provider) + len(event.Model) + len(event.Protocol) + len(event.DefinitionHash) +
		len(usage) + len(task) + len(patch) + len(report)
}

func containsForbiddenAssistantValue(value any) bool {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			lower := normalizeAssistantPrivateKey(key)
			for _, forbidden := range []string{"pagecontext", "pagesnapshot", "elementref", "screenshot", "cookie", "localstorage", "sessionstorage", "credential", "apikey", "password", "formvalue", "rawlog", "checkpointpayload", "variables", "selectorbinding", "nativeselector", "rawselector"} {
				if strings.Contains(lower, forbidden) {
					return true
				}
			}
			if lower == "selector" {
				return true
			}
			if containsForbiddenAssistantValue(child) {
				return true
			}
		}
	case []any:
		for _, child := range typed {
			if containsForbiddenAssistantValue(child) {
				return true
			}
		}
	case string:
		return containsForbiddenAssistantText(typed)
	}
	return false
}

func normalizeAssistantPrivateKey(key string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.TrimSpace(key)))
}

func containsForbiddenAssistantText(value string) bool {
	lower := strings.ToLower(value)
	return strings.Contains(lower, "authorization: bearer ") || strings.Contains(lower, "api_key=") || strings.Contains(lower, "cookie:") || strings.Contains(lower, "<html")
}

func allowedSessionEventType(value string) bool {
	switch value {
	case "request", "context", "interpretation", "clarification", "retrieval", "generation", "draft", "correction", "validation", "admission", "usage", "decision", "run_link", "repair_scope", "repair_attempt", "error", "cancelled", "completed":
		return true
	default:
		return false
	}
}

func loadAssistantSession(ctx context.Context, query rowQueryer, sessionID string) (AssistantSession, error) {
	var session AssistantSession
	var task, patch, report, usage, created, updated, expires string
	err := query.QueryRowContext(ctx, `SELECT session_id, workflow_id, run_id, status, redacted_user_text,
		redacted_assistant_text, task_spec_json, patch_json, report_json, decision, provider, model,
		protocol, usage_json, definition_hash, event_count, size_bytes, created_at, updated_at, expires_at
		FROM assistant_sessions WHERE session_id = ?`, sessionID).Scan(
		&session.SessionID, &session.WorkflowID, &session.RunID, &session.Status, &session.RedactedUserText,
		&session.RedactedAssistantText, &task, &patch, &report, &session.Decision, &session.Provider, &session.Model,
		&session.Protocol, &usage, &session.DefinitionHash, &session.EventCount, &session.SizeBytes, &created, &updated, &expires,
	)
	if err != nil {
		return AssistantSession{}, err
	}
	session.TaskSpec, session.Patch, session.Report, session.Usage = rawJSON(task), rawJSON(patch), rawJSON(report), rawJSON(usage)
	session.CreatedAt, err = parseUTC(created)
	if err != nil {
		return AssistantSession{}, err
	}
	session.UpdatedAt, err = parseUTC(updated)
	if err != nil {
		return AssistantSession{}, err
	}
	session.ExpiresAt, err = parseUTC(expires)
	session.RunAvailable = session.RunID != "" && session.Status != "run_unavailable"
	return session, err
}

func rawJSON(value string) json.RawMessage {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return json.RawMessage(value)
}

var _ rowQueryer = (*sql.DB)(nil)

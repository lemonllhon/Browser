package store

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const (
	MaxAttachmentBytes        = 2 << 20
	MaxAttachmentDimension    = 2048
	MaxAttachmentSessionBytes = 64 << 20
	MaxMessageCiphertextBytes = 128 << 10
	MaxMessageAttachments     = 4
)

var (
	ErrAttachmentInvalid  = errors.New("rpa assistant attachment is invalid")
	ErrAttachmentNotFound = errors.New("rpa assistant attachment was not found")
	ErrAttachmentExpired  = errors.New("rpa assistant attachment has expired")
	ErrAttachmentLimit    = errors.New("rpa assistant attachment limit exceeded")
)

type AttachmentRecord struct {
	AttachmentID   string    `json:"attachmentId"`
	SessionID      string    `json:"sessionId"`
	MessageID      string    `json:"messageId,omitempty"`
	SourceKind     string    `json:"sourceKind"`
	DisplayName    string    `json:"displayName"`
	MIME           string    `json:"mime"`
	Width          int       `json:"width"`
	Height         int       `json:"height"`
	SizeBytes      int       `json:"sizeBytes"`
	SHA256         string    `json:"sha256"`
	CiphertextName string    `json:"-"`
	State          string    `json:"state"`
	CreatedAt      time.Time `json:"createdAt"`
	ExpiresAt      time.Time `json:"expiresAt"`
}

type MessageRecord struct {
	MessageID     string    `json:"messageId"`
	SessionID     string    `json:"sessionId"`
	Ordinal       int       `json:"ordinal"`
	Role          string    `json:"role"`
	RequestKind   string    `json:"requestKind"`
	Ciphertext    []byte    `json:"-"`
	Nonce         []byte    `json:"-"`
	RedactedText  string    `json:"redactedText"`
	AttachmentIDs []string  `json:"attachmentIds"`
	CreatedAt     time.Time `json:"createdAt"`
	ExpiresAt     time.Time `json:"expiresAt"`
}

func (s *Store) EnsureConversationSession(ctx context.Context, sessionID, workflowID string, createdAt, expiresAt time.Time) error {
	if s == nil || s.db == nil || !validStoreID(sessionID) {
		return ErrAttachmentInvalid
	}
	createdAt = effectiveUTC(createdAt)
	if expiresAt.IsZero() {
		expiresAt = createdAt.Add(DefaultSessionRetention)
	} else {
		expiresAt = expiresAt.UTC()
	}
	if !createdAt.Before(expiresAt) {
		return ErrAttachmentInvalid
	}
	workflowID = strings.TrimSpace(workflowID)
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO assistant_sessions
		(session_id, workflow_id, status, created_at, updated_at, expires_at)
		VALUES (?, ?, 'active', ?, ?, ?)`, sessionID, workflowID, formatUTC(createdAt), formatUTC(createdAt), formatUTC(expiresAt))
	if err != nil {
		return err
	}
	var storedWorkflowID string
	if err := tx.QueryRowContext(ctx, "SELECT workflow_id FROM assistant_sessions WHERE session_id = ?", sessionID).Scan(&storedWorkflowID); err != nil {
		return err
	}
	if storedWorkflowID != "" && workflowID != "" && storedWorkflowID != workflowID {
		return ErrSessionWorkflowMismatch
	}
	if storedWorkflowID == "" && workflowID != "" {
		if _, err := tx.ExecContext(ctx, "UPDATE assistant_sessions SET workflow_id = ? WHERE session_id = ? AND workflow_id = ''", workflowID, sessionID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE assistant_sessions SET expires_at = ?, updated_at = ? WHERE session_id = ? AND expires_at < ?", formatUTC(expiresAt), formatUTC(createdAt), sessionID, formatUTC(expiresAt)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ValidateConversationSession(ctx context.Context, sessionID, workflowID string) error {
	if s == nil || s.db == nil || !validStoreID(sessionID) || strings.TrimSpace(workflowID) == "" {
		return ErrSessionWorkflowMismatch
	}
	var storedWorkflowID string
	if err := s.db.QueryRowContext(ctx, "SELECT workflow_id FROM assistant_sessions WHERE session_id = ? AND expires_at > ?", sessionID, formatUTC(time.Now().UTC())).Scan(&storedWorkflowID); err != nil {
		return ErrSessionWorkflowMismatch
	}
	if storedWorkflowID != strings.TrimSpace(workflowID) {
		return ErrSessionWorkflowMismatch
	}
	return nil
}

func (s *Store) ConversationWorkflow(ctx context.Context, sessionID string) (string, error) {
	if s == nil || s.db == nil || !validStoreID(sessionID) {
		return "", ErrAttachmentInvalid
	}
	var workflowID string
	if err := s.db.QueryRowContext(ctx, "SELECT workflow_id FROM assistant_sessions WHERE session_id = ?", sessionID).Scan(&workflowID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrAttachmentNotFound
		}
		return "", err
	}
	return strings.TrimSpace(workflowID), nil
}

func (s *Store) SaveAttachment(ctx context.Context, record AttachmentRecord) (AttachmentRecord, bool, error) {
	if s == nil || s.db == nil {
		return AttachmentRecord{}, false, ErrClosed
	}
	record.CreatedAt = effectiveUTC(record.CreatedAt)
	if record.ExpiresAt.IsZero() {
		record.ExpiresAt = record.CreatedAt.Add(DefaultSessionRetention)
	} else {
		record.ExpiresAt = record.ExpiresAt.UTC()
	}
	if err := validateAttachmentRecord(record); err != nil {
		return AttachmentRecord{}, false, err
	}
	s.maintenance.RLock()
	defer s.maintenance.RUnlock()
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return AttachmentRecord{}, false, err
	}
	defer tx.Rollback()
	existing, err := scanAttachment(tx.QueryRowContext(ctx, attachmentSelectSQL+" WHERE session_id = ? AND sha256 = ?", record.SessionID, record.SHA256))
	if err == nil {
		if existing.State == "available" && existing.ExpiresAt.After(time.Now().UTC()) {
			return existing, true, tx.Commit()
		}
		now := time.Now().UTC()
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO cleanup_tombstones
			(tombstone_id, kind, state, target_name, created_at, updated_at) VALUES (?, 'attachment_file', 'pending', ?, ?, ?)`,
			fmt.Sprintf("replace-%d-%s", now.UnixNano(), existing.AttachmentID), existing.CiphertextName, formatUTC(now), formatUTC(now)); err != nil {
			return AttachmentRecord{}, false, err
		}
		if record.AttachmentID != existing.AttachmentID {
			return AttachmentRecord{}, false, ErrAttachmentInvalid
		}
		if _, err := tx.ExecContext(ctx, `UPDATE assistant_attachments SET source_kind = ?, display_name = ?, mime = ?, width = ?, height = ?,
			size_bytes = ?, ciphertext_name = ?, state = 'available', created_at = ?, expires_at = ? WHERE attachment_id = ?`,
			record.SourceKind, record.DisplayName, record.MIME, record.Width, record.Height, record.SizeBytes, record.CiphertextName,
			formatUTC(record.CreatedAt), formatUTC(record.ExpiresAt), record.AttachmentID); err != nil {
			return AttachmentRecord{}, false, err
		}
		if err := tx.Commit(); err != nil {
			return AttachmentRecord{}, false, err
		}
		return record, false, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return AttachmentRecord{}, false, err
	}
	var total int
	if err := tx.QueryRowContext(ctx, "SELECT COALESCE(SUM(size_bytes), 0) FROM assistant_attachments WHERE session_id = ? AND state = 'available'", record.SessionID).Scan(&total); err != nil {
		return AttachmentRecord{}, false, err
	}
	if total+record.SizeBytes > MaxAttachmentSessionBytes {
		return AttachmentRecord{}, false, ErrAttachmentLimit
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO assistant_attachments
		(attachment_id, session_id, message_id, source_kind, display_name, mime, width, height, size_bytes, sha256, ciphertext_name, state, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'available', ?, ?)`,
		record.AttachmentID, record.SessionID, record.MessageID, record.SourceKind, record.DisplayName, record.MIME,
		record.Width, record.Height, record.SizeBytes, record.SHA256, record.CiphertextName,
		formatUTC(record.CreatedAt), formatUTC(record.ExpiresAt))
	if err != nil {
		return AttachmentRecord{}, false, fmt.Errorf("save assistant attachment: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return AttachmentRecord{}, false, err
	}
	return record, false, nil
}

func (s *Store) FindAttachmentByDigest(ctx context.Context, sessionID, digest string) (AttachmentRecord, error) {
	if s == nil || s.db == nil {
		return AttachmentRecord{}, ErrClosed
	}
	record, err := scanAttachment(s.db.QueryRowContext(ctx, attachmentSelectSQL+" WHERE session_id = ? AND sha256 = ?", sessionID, digest))
	if errors.Is(err, sql.ErrNoRows) {
		return AttachmentRecord{}, ErrAttachmentNotFound
	}
	return record, err
}

func (s *Store) GetAttachment(ctx context.Context, sessionID, attachmentID string) (AttachmentRecord, error) {
	if s == nil || s.db == nil {
		return AttachmentRecord{}, ErrClosed
	}
	record, err := scanAttachment(s.db.QueryRowContext(ctx, attachmentSelectSQL+" WHERE session_id = ? AND attachment_id = ? AND state = 'available'", sessionID, attachmentID))
	if errors.Is(err, sql.ErrNoRows) {
		return AttachmentRecord{}, ErrAttachmentNotFound
	}
	if err == nil && !record.ExpiresAt.After(time.Now().UTC()) {
		return AttachmentRecord{}, ErrAttachmentExpired
	}
	return record, err
}

func (s *Store) ListAttachments(ctx context.Context, sessionID string) ([]AttachmentRecord, error) {
	if s == nil || s.db == nil {
		return nil, ErrClosed
	}
	rows, err := s.db.QueryContext(ctx, attachmentSelectSQL+" WHERE session_id = ? AND state = 'available' AND expires_at > ? ORDER BY created_at, attachment_id", sessionID, formatUTC(time.Now().UTC()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []AttachmentRecord{}
	for rows.Next() {
		record, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, record)
	}
	return result, rows.Err()
}

func (s *Store) SaveMessage(ctx context.Context, record MessageRecord) (MessageRecord, error) {
	if s == nil || s.db == nil {
		return MessageRecord{}, ErrClosed
	}
	if !validStoreID(record.MessageID) || !validStoreID(record.SessionID) || (record.Role != "user" && record.Role != "assistant") || len(record.Ciphertext) == 0 || len(record.Ciphertext) > MaxMessageCiphertextBytes || len(record.Nonce) != 12 || len(record.AttachmentIDs) > MaxMessageAttachments {
		return MessageRecord{}, ErrAttachmentInvalid
	}
	record.RequestKind = strings.TrimSpace(record.RequestKind)
	if record.RequestKind == "" || len(record.RequestKind) > 32 {
		return MessageRecord{}, ErrAttachmentInvalid
	}
	record.CreatedAt = effectiveUTC(record.CreatedAt)
	if record.ExpiresAt.IsZero() {
		record.ExpiresAt = record.CreatedAt.Add(DefaultSessionRetention)
	} else {
		record.ExpiresAt = record.ExpiresAt.UTC()
	}
	if !record.CreatedAt.Before(record.ExpiresAt) {
		return MessageRecord{}, ErrAttachmentInvalid
	}
	s.maintenance.RLock()
	defer s.maintenance.RUnlock()
	tx, err := s.beginTx(ctx, nil)
	if err != nil {
		return MessageRecord{}, err
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(ordinal), 0) + 1 FROM assistant_messages WHERE session_id = ?", record.SessionID).Scan(&record.Ordinal); err != nil {
		return MessageRecord{}, err
	}
	seen := make(map[string]struct{}, len(record.AttachmentIDs))
	for _, attachmentID := range record.AttachmentIDs {
		if !validStoreID(attachmentID) {
			return MessageRecord{}, ErrAttachmentInvalid
		}
		if _, duplicate := seen[attachmentID]; duplicate {
			return MessageRecord{}, ErrAttachmentInvalid
		}
		seen[attachmentID] = struct{}{}
		var expires string
		if err := tx.QueryRowContext(ctx, "SELECT expires_at FROM assistant_attachments WHERE session_id = ? AND attachment_id = ? AND state = 'available'", record.SessionID, attachmentID).Scan(&expires); errors.Is(err, sql.ErrNoRows) {
			return MessageRecord{}, ErrAttachmentNotFound
		} else if err != nil {
			return MessageRecord{}, err
		}
		expiresAt, err := parseUTC(expires)
		if err != nil {
			return MessageRecord{}, err
		}
		if !expiresAt.After(time.Now().UTC()) {
			return MessageRecord{}, ErrAttachmentExpired
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO assistant_messages
		(message_id, session_id, ordinal, role, request_kind, ciphertext, nonce, redacted_text, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, '[encrypted]', ?, ?)`, record.MessageID, record.SessionID, record.Ordinal, record.Role,
		record.RequestKind, record.Ciphertext, record.Nonce, formatUTC(record.CreatedAt), formatUTC(record.ExpiresAt))
	if err != nil {
		return MessageRecord{}, err
	}
	for index, attachmentID := range record.AttachmentIDs {
		if _, err := tx.ExecContext(ctx, "INSERT INTO assistant_message_attachments(message_id, attachment_id, ordinal) VALUES (?, ?, ?)", record.MessageID, attachmentID, index+1); err != nil {
			return MessageRecord{}, err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE assistant_attachments SET message_id = CASE WHEN message_id = '' THEN ? ELSE message_id END WHERE attachment_id = ?", record.MessageID, attachmentID); err != nil {
			return MessageRecord{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return MessageRecord{}, err
	}
	record.RedactedText = "[encrypted]"
	return record, nil
}

func (s *Store) ListMessages(ctx context.Context, sessionID string) ([]MessageRecord, error) {
	if s == nil || s.db == nil {
		return nil, ErrClosed
	}
	rows, err := s.db.QueryContext(ctx, `SELECT message_id, session_id, ordinal, role, request_kind, ciphertext, nonce, redacted_text, created_at, expires_at
		FROM assistant_messages WHERE session_id = ? AND expires_at > ? ORDER BY ordinal`, sessionID, formatUTC(time.Now().UTC()))
	if err != nil {
		return nil, err
	}
	result := []MessageRecord{}
	for rows.Next() {
		var record MessageRecord
		var created, expires string
		if err := rows.Scan(&record.MessageID, &record.SessionID, &record.Ordinal, &record.Role, &record.RequestKind, &record.Ciphertext, &record.Nonce, &record.RedactedText, &created, &expires); err != nil {
			rows.Close()
			return nil, err
		}
		record.CreatedAt, err = parseUTC(created)
		if err == nil {
			record.ExpiresAt, err = parseUTC(expires)
		}
		if err != nil {
			rows.Close()
			return nil, err
		}
		result = append(result, record)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for index := range result {
		attachmentRows, err := s.db.QueryContext(ctx, "SELECT attachment_id FROM assistant_message_attachments WHERE message_id = ? ORDER BY ordinal", result[index].MessageID)
		if err != nil {
			return nil, err
		}
		for attachmentRows.Next() {
			var attachmentID string
			if err := attachmentRows.Scan(&attachmentID); err != nil {
				attachmentRows.Close()
				return nil, err
			}
			result[index].AttachmentIDs = append(result[index].AttachmentIDs, attachmentID)
		}
		if err := attachmentRows.Close(); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (s *Store) HasConversationCiphertext(ctx context.Context) (bool, error) {
	if s == nil || s.db == nil {
		return false, ErrClosed
	}
	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT (SELECT COUNT(*) FROM assistant_attachments) + (SELECT COUNT(*) FROM assistant_messages)").Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *Store) attachmentCiphertextNames(ctx context.Context, expiresBefore string) ([]string, error) {
	return attachmentCiphertextNamesQuery(ctx, s.db, expiresBefore)
}

type rowsQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func attachmentCiphertextNamesQuery(ctx context.Context, query rowsQueryer, expiresBefore string) ([]string, error) {
	statement := "SELECT ciphertext_name FROM assistant_attachments"
	arguments := []any{}
	if expiresBefore != "" {
		statement += " WHERE session_id IN (SELECT session_id FROM assistant_sessions WHERE expires_at <= ?)"
		arguments = append(arguments, expiresBefore)
	}
	rows, err := query.QueryContext(ctx, statement, arguments...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		if !validCiphertextName(name) {
			return nil, ErrAttachmentInvalid
		}
		result = append(result, name)
	}
	return result, rows.Err()
}

func (s *Store) eraseAttachmentTombstonesLocked(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, "SELECT tombstone_id, target_name FROM cleanup_tombstones WHERE state <> 'complete' AND target_name <> ''")
	if err != nil {
		return err
	}
	type target struct{ id, name string }
	targets := []target{}
	for rows.Next() {
		var item target
		if err := rows.Scan(&item.id, &item.name); err != nil {
			rows.Close()
			return err
		}
		targets = append(targets, item)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, item := range targets {
		if !validCiphertextName(item.name) {
			return ErrAttachmentInvalid
		}
		if err := os.Remove(filepath.Join(s.attachmentRoot, item.name)); err != nil && !os.IsNotExist(err) {
			_, _ = s.db.ExecContext(context.Background(), "UPDATE cleanup_tombstones SET state = 'erasure_incomplete', detail_code = ?, updated_at = ? WHERE tombstone_id = ?", boundedReason(err.Error()), formatUTC(time.Now().UTC()), item.id)
			return err
		}
		if _, err := s.db.ExecContext(ctx, "UPDATE cleanup_tombstones SET state = 'complete', detail_code = '', updated_at = ? WHERE tombstone_id = ?", formatUTC(time.Now().UTC()), item.id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) reconcileAttachmentFiles(ctx context.Context) error {
	known := make(map[string]string)
	rows, err := s.db.QueryContext(ctx, "SELECT attachment_id, ciphertext_name FROM assistant_attachments WHERE state = 'available'")
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return err
		}
		known[name] = id
	}
	if err := rows.Close(); err != nil {
		return err
	}
	entries, err := os.ReadDir(s.attachmentRoot)
	if err != nil {
		return err
	}
	present := make(map[string]bool, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			continue
		}
		if strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".tmp") {
			if err := os.Remove(filepath.Join(s.attachmentRoot, name)); err != nil && !os.IsNotExist(err) {
				return err
			}
			continue
		}
		if !validCiphertextName(name) {
			continue
		}
		present[name] = true
		if _, ok := known[name]; !ok {
			if err := os.Remove(filepath.Join(s.attachmentRoot, name)); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	for name, id := range known {
		if !present[name] {
			if _, err := s.db.ExecContext(ctx, "UPDATE assistant_attachments SET state = 'missing' WHERE attachment_id = ?", id); err != nil {
				return err
			}
		}
	}
	return nil
}

const attachmentSelectSQL = `SELECT attachment_id, session_id, message_id, source_kind, display_name, mime, width, height,
	size_bytes, sha256, ciphertext_name, state, created_at, expires_at FROM assistant_attachments`

func scanAttachment(row rowScanner) (AttachmentRecord, error) {
	var record AttachmentRecord
	var created, expires string
	if err := row.Scan(&record.AttachmentID, &record.SessionID, &record.MessageID, &record.SourceKind, &record.DisplayName, &record.MIME,
		&record.Width, &record.Height, &record.SizeBytes, &record.SHA256, &record.CiphertextName, &record.State, &created, &expires); err != nil {
		return AttachmentRecord{}, err
	}
	var err error
	record.CreatedAt, err = parseUTC(created)
	if err == nil {
		record.ExpiresAt, err = parseUTC(expires)
	}
	return record, err
}

func validateAttachmentRecord(record AttachmentRecord) error {
	if !validStoreID(record.AttachmentID) || !validStoreID(record.SessionID) || !validCiphertextName(record.CiphertextName) || len(record.DisplayName) == 0 || len(record.DisplayName) > 255 || len(record.SHA256) != 64 || record.SizeBytes < 1 || record.SizeBytes > MaxAttachmentBytes || record.Width < 1 || record.Width > MaxAttachmentDimension || record.Height < 1 || record.Height > MaxAttachmentDimension {
		return ErrAttachmentInvalid
	}
	if _, err := hex.DecodeString(record.SHA256); err != nil {
		return ErrAttachmentInvalid
	}
	if record.SourceKind != "upload" && record.SourceKind != "paste" && record.SourceKind != "page_screenshot" {
		return ErrAttachmentInvalid
	}
	if record.MIME != "image/png" && record.MIME != "image/jpeg" {
		return ErrAttachmentInvalid
	}
	record.CreatedAt = effectiveUTC(record.CreatedAt)
	if record.ExpiresAt.IsZero() || !record.CreatedAt.Before(record.ExpiresAt.UTC()) {
		return ErrAttachmentInvalid
	}
	return nil
}

func validStoreID(value string) bool {
	if value == "" || len(value) > 128 || strings.TrimSpace(value) != value {
		return false
	}
	for _, char := range value {
		if unicode.IsControl(char) {
			return false
		}
	}
	return true
}

func validCiphertextName(value string) bool {
	if len(value) != 36 || !strings.HasSuffix(value, ".bin") {
		return false
	}
	_, err := hex.DecodeString(strings.TrimSuffix(value, ".bin"))
	return err == nil
}

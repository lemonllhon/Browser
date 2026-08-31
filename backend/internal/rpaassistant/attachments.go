package rpaassistant

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/secretstore"
	"trace-browser/backend/internal/rpaassistant/store"
)

var (
	ErrAttachmentKeyUnavailable = errors.New("rpa assistant attachment key is unavailable")
	ErrAttachmentTampered       = errors.New("rpa assistant attachment could not be authenticated")
)

type AttachmentInput struct {
	SessionID   string
	WorkflowID  string
	SourceKind  string
	DisplayName string
	MIME        string
	Bytes       []byte
	CreatedAt   time.Time
}

type Attachment struct {
	AttachmentID string    `json:"attachmentId"`
	SessionID    string    `json:"sessionId"`
	SourceKind   string    `json:"sourceKind"`
	DisplayName  string    `json:"displayName"`
	MIME         string    `json:"mime"`
	Width        int       `json:"width"`
	Height       int       `json:"height"`
	SizeBytes    int       `json:"sizeBytes"`
	SHA256       string    `json:"sha256"`
	CreatedAt    time.Time `json:"createdAt"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

type ConversationMessage struct {
	MessageID     string    `json:"messageId"`
	SessionID     string    `json:"sessionId"`
	Ordinal       int       `json:"ordinal"`
	Role          string    `json:"role"`
	RequestKind   string    `json:"requestKind"`
	Text          string    `json:"text"`
	AttachmentIDs []string  `json:"attachmentIds"`
	CreatedAt     time.Time `json:"createdAt"`
	WorkflowID    string    `json:"-"`
}

type memoryAttachment struct {
	meta  Attachment
	bytes []byte
}

type memoryMessage struct {
	message   ConversationMessage
	expiresAt time.Time
}

type AttachmentService struct {
	store           *store.Store
	secrets         secretstore.SecretStore
	root            string
	mu              sync.RWMutex
	memory          map[string]map[string]memoryAttachment
	memoryTurns     map[string][]memoryMessage
	memoryWorkflows map[string]string
}

func NewAttachmentService(private *store.Store, secrets secretstore.SecretStore) (*AttachmentService, error) {
	if private == nil || secrets == nil || private.AttachmentRoot() == "" {
		return nil, errors.New("rpa assistant attachment service dependencies are required")
	}
	if err := os.MkdirAll(private.AttachmentRoot(), 0o700); err != nil {
		return nil, fmt.Errorf("create attachment vault: %w", err)
	}
	return &AttachmentService{
		store: private, secrets: secrets, root: private.AttachmentRoot(),
		memory: make(map[string]map[string]memoryAttachment), memoryTurns: make(map[string][]memoryMessage), memoryWorkflows: make(map[string]string),
	}, nil
}

func (s *AttachmentService) AddImage(ctx context.Context, input AttachmentInput) (Attachment, error) {
	settings, err := s.store.LoadProviderSettings(ctx)
	if err != nil {
		return Attachment{}, err
	}
	created := input.CreatedAt.UTC()
	if input.CreatedAt.IsZero() {
		created = time.Now().UTC()
	}
	expires := created.Add(time.Duration(maxInt(settings.ConversationRetentionDays, 1)) * 24 * time.Hour)
	meta, err := inspectAttachment(input, created, expires)
	if err != nil {
		return Attachment{}, err
	}
	if !settings.ConversationRetentionEnabled {
		s.mu.Lock()
		if err := s.bindMemoryWorkflowLocked(input.SessionID, input.WorkflowID); err != nil {
			s.mu.Unlock()
			return Attachment{}, err
		}
		if s.memory[input.SessionID] == nil {
			s.memory[input.SessionID] = make(map[string]memoryAttachment)
		}
		totalBytes := 0
		for attachmentID, existing := range s.memory[input.SessionID] {
			if !existing.meta.ExpiresAt.After(time.Now().UTC()) {
				zeroBytes(existing.bytes)
				delete(s.memory[input.SessionID], attachmentID)
				continue
			}
			if existing.meta.SHA256 == meta.SHA256 {
				s.mu.Unlock()
				return existing.meta, nil
			}
			totalBytes += existing.meta.SizeBytes
		}
		if totalBytes+meta.SizeBytes > store.MaxAttachmentSessionBytes {
			s.mu.Unlock()
			return Attachment{}, store.ErrAttachmentLimit
		}
		s.memory[input.SessionID][meta.AttachmentID] = memoryAttachment{meta: meta, bytes: append([]byte(nil), input.Bytes...)}
		s.mu.Unlock()
		return meta, nil
	}
	if err := s.store.EnsureConversationSession(ctx, input.SessionID, input.WorkflowID, created, expires); err != nil {
		return Attachment{}, err
	}
	if existing, ok, err := s.findDurableByDigest(ctx, input.SessionID, meta.SHA256); err != nil {
		return Attachment{}, err
	} else if ok {
		return existing, nil
	}
	if existing, err := s.store.FindAttachmentByDigest(ctx, input.SessionID, meta.SHA256); err == nil {
		meta.AttachmentID = existing.AttachmentID
	} else if !errors.Is(err, store.ErrAttachmentNotFound) {
		return Attachment{}, err
	}
	key, err := s.attachmentKey(ctx, true)
	if err != nil {
		return Attachment{}, err
	}
	defer zeroBytes(key)
	plaintext := append([]byte(nil), input.Bytes...)
	defer zeroBytes(plaintext)
	workflowID, err := s.store.ConversationWorkflow(ctx, input.SessionID)
	if err != nil {
		return Attachment{}, err
	}
	nonce, ciphertext, err := sealBytes(key, attachmentAAD(meta, workflowID), plaintext)
	if err != nil {
		return Attachment{}, err
	}
	defer zeroBytes(ciphertext)
	name, err := randomOpaqueName()
	if err != nil {
		return Attachment{}, err
	}
	if err := writeCiphertextFile(s.root, name, nonce, ciphertext); err != nil {
		return Attachment{}, err
	}
	record := attachmentRecord(meta, name)
	saved, duplicate, err := s.store.SaveAttachment(ctx, record)
	if err != nil || duplicate {
		_ = os.Remove(filepath.Join(s.root, name))
	}
	if err != nil {
		return Attachment{}, err
	}
	return attachmentFromRecord(saved), nil
}

func (s *AttachmentService) ListAttachments(ctx context.Context, sessionID string) ([]Attachment, error) {
	records, err := s.store.ListAttachments(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	result := make([]Attachment, 0, len(records))
	for _, record := range records {
		result = append(result, attachmentFromRecord(record))
	}
	s.mu.RLock()
	for _, item := range s.memory[sessionID] {
		if item.meta.ExpiresAt.After(time.Now().UTC()) {
			result = append(result, item.meta)
		}
	}
	s.mu.RUnlock()
	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].AttachmentID < result[j].AttachmentID
		}
		return result[i].CreatedAt.Before(result[j].CreatedAt)
	})
	return result, nil
}

func (s *AttachmentService) GetAttachment(ctx context.Context, sessionID, attachmentID string) (Attachment, error) {
	s.mu.RLock()
	if item, ok := s.memory[sessionID][attachmentID]; ok {
		s.mu.RUnlock()
		if !item.meta.ExpiresAt.After(time.Now().UTC()) {
			return Attachment{}, store.ErrAttachmentExpired
		}
		return item.meta, nil
	}
	s.mu.RUnlock()
	record, err := s.store.GetAttachment(ctx, sessionID, attachmentID)
	if err != nil {
		return Attachment{}, err
	}
	return attachmentFromRecord(record), nil
}

func (s *AttachmentService) LoadImage(ctx context.Context, sessionID, attachmentID string) (provider.ImageAttachment, error) {
	s.mu.RLock()
	if item, ok := s.memory[sessionID][attachmentID]; ok {
		if !item.meta.ExpiresAt.After(time.Now().UTC()) {
			s.mu.RUnlock()
			return provider.ImageAttachment{}, store.ErrAttachmentExpired
		}
		image := provider.ImageAttachment{MIME: item.meta.MIME, Bytes: append([]byte(nil), item.bytes...)}
		s.mu.RUnlock()
		return image, nil
	}
	s.mu.RUnlock()
	record, err := s.store.GetAttachment(ctx, sessionID, attachmentID)
	if err != nil {
		return provider.ImageAttachment{}, err
	}
	key, err := s.attachmentKey(ctx, false)
	if err != nil {
		return provider.ImageAttachment{}, err
	}
	defer zeroBytes(key)
	nonce, ciphertext, err := readCiphertextFile(s.root, record.CiphertextName, store.MaxAttachmentBytes+64)
	if err != nil {
		return provider.ImageAttachment{}, err
	}
	defer zeroBytes(ciphertext)
	workflowID, err := s.store.ConversationWorkflow(ctx, sessionID)
	if err != nil {
		return provider.ImageAttachment{}, err
	}
	plaintext, err := openBytes(key, attachmentAAD(attachmentFromRecord(record), workflowID), nonce, ciphertext)
	if err != nil {
		return provider.ImageAttachment{}, err
	}
	if len(plaintext) != record.SizeBytes {
		zeroBytes(plaintext)
		return provider.ImageAttachment{}, ErrAttachmentTampered
	}
	hash := sha256.Sum256(plaintext)
	if hex.EncodeToString(hash[:]) != record.SHA256 {
		zeroBytes(plaintext)
		return provider.ImageAttachment{}, ErrAttachmentTampered
	}
	return provider.ImageAttachment{MIME: record.MIME, Bytes: plaintext}, nil
}

func (s *AttachmentService) AppendMessage(ctx context.Context, message ConversationMessage) (ConversationMessage, error) {
	if len(message.Text) == 0 || len(message.Text) > store.MaxSessionTextBytes || len(message.AttachmentIDs) > store.MaxMessageAttachments || (message.Role != "user" && message.Role != "assistant") {
		return ConversationMessage{}, store.ErrAttachmentInvalid
	}
	seen := make(map[string]struct{}, len(message.AttachmentIDs))
	for _, attachmentID := range message.AttachmentIDs {
		if _, duplicate := seen[attachmentID]; strings.TrimSpace(attachmentID) == "" || duplicate {
			return ConversationMessage{}, store.ErrAttachmentInvalid
		}
		seen[attachmentID] = struct{}{}
		if _, err := s.GetAttachment(ctx, message.SessionID, attachmentID); err != nil {
			return ConversationMessage{}, err
		}
	}
	if message.MessageID == "" {
		var err error
		message.MessageID, err = randomOpaqueID("msg_")
		if err != nil {
			return ConversationMessage{}, err
		}
	}
	if message.RequestKind == "" {
		message.RequestKind = "chat"
	}
	if message.CreatedAt.IsZero() {
		message.CreatedAt = time.Now().UTC()
	} else {
		message.CreatedAt = message.CreatedAt.UTC()
	}
	settings, err := s.store.LoadProviderSettings(ctx)
	if err != nil {
		return ConversationMessage{}, err
	}
	expires := message.CreatedAt.Add(time.Duration(maxInt(settings.ConversationRetentionDays, 1)) * 24 * time.Hour)
	if !settings.ConversationRetentionEnabled {
		s.mu.Lock()
		if err := s.bindMemoryWorkflowLocked(message.SessionID, message.WorkflowID); err != nil {
			s.mu.Unlock()
			return ConversationMessage{}, err
		}
		message.Ordinal = len(s.memoryTurns[message.SessionID]) + 1
		message.Text = strings.Clone(message.Text)
		message.AttachmentIDs = append([]string(nil), message.AttachmentIDs...)
		s.memoryTurns[message.SessionID] = append(s.memoryTurns[message.SessionID], memoryMessage{message: message, expiresAt: expires})
		s.mu.Unlock()
		return message, nil
	}
	if err := s.store.EnsureConversationSession(ctx, message.SessionID, message.WorkflowID, message.CreatedAt, expires); err != nil {
		return ConversationMessage{}, err
	}
	message.WorkflowID, err = s.store.ConversationWorkflow(ctx, message.SessionID)
	if err != nil {
		return ConversationMessage{}, err
	}
	key, err := s.attachmentKey(ctx, true)
	if err != nil {
		return ConversationMessage{}, err
	}
	defer zeroBytes(key)
	plaintext := []byte(message.Text)
	defer zeroBytes(plaintext)
	nonce, ciphertext, err := sealBytes(key, messageAAD(message, expires), plaintext)
	if err != nil {
		return ConversationMessage{}, err
	}
	defer zeroBytes(ciphertext)
	record, err := s.store.SaveMessage(ctx, store.MessageRecord{
		MessageID: message.MessageID, SessionID: message.SessionID, Role: message.Role, RequestKind: message.RequestKind,
		Ciphertext: ciphertext, Nonce: nonce, AttachmentIDs: message.AttachmentIDs, CreatedAt: message.CreatedAt, ExpiresAt: expires,
	})
	if err != nil {
		return ConversationMessage{}, err
	}
	message.Ordinal = record.Ordinal
	return message, nil
}

func (s *AttachmentService) ListMessages(ctx context.Context, sessionID string) ([]ConversationMessage, error) {
	records, err := s.store.ListMessages(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	result := make([]ConversationMessage, 0, len(records))
	if len(records) > 0 {
		workflowID, err := s.store.ConversationWorkflow(ctx, sessionID)
		if err != nil {
			return nil, err
		}
		key, err := s.attachmentKey(ctx, false)
		if err != nil {
			return nil, err
		}
		defer zeroBytes(key)
		for _, record := range records {
			plaintext, err := openBytes(key, messageRecordAAD(record, workflowID), record.Nonce, record.Ciphertext)
			zeroBytes(record.Nonce)
			zeroBytes(record.Ciphertext)
			if err != nil {
				return nil, err
			}
			result = append(result, ConversationMessage{
				MessageID: record.MessageID, SessionID: record.SessionID, Ordinal: record.Ordinal, Role: record.Role,
				RequestKind: record.RequestKind, Text: string(plaintext), AttachmentIDs: record.AttachmentIDs, CreatedAt: record.CreatedAt, WorkflowID: workflowID,
			})
			zeroBytes(plaintext)
		}
	}
	s.mu.RLock()
	for _, item := range s.memoryTurns[sessionID] {
		if item.expiresAt.After(time.Now().UTC()) {
			result = append(result, item.message)
		}
	}
	s.mu.RUnlock()
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.Before(result[j].CreatedAt) })
	for index := range result {
		result[index].Ordinal = index + 1
	}
	return result, nil
}

func (s *AttachmentService) ClearMemory() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for sessionID, attachments := range s.memory {
		for attachmentID, item := range attachments {
			zeroBytes(item.bytes)
			delete(attachments, attachmentID)
		}
		delete(s.memory, sessionID)
	}
	clear(s.memoryTurns)
	clear(s.memoryWorkflows)
}

func (s *AttachmentService) ValidateWorkflow(ctx context.Context, sessionID, workflowID string) error {
	s.mu.RLock()
	storedWorkflowID, ok := s.memoryWorkflows[sessionID]
	s.mu.RUnlock()
	if ok {
		if storedWorkflowID != strings.TrimSpace(workflowID) || storedWorkflowID == "" {
			return store.ErrSessionWorkflowMismatch
		}
		return nil
	}
	return s.store.ValidateConversationSession(ctx, sessionID, workflowID)
}

func (s *AttachmentService) bindMemoryWorkflowLocked(sessionID, workflowID string) error {
	workflowID = strings.TrimSpace(workflowID)
	if sessionID == "" {
		return store.ErrSessionWorkflowMismatch
	}
	if workflowID == "" {
		return nil
	}
	if existing := s.memoryWorkflows[sessionID]; existing != "" && existing != workflowID {
		return store.ErrSessionWorkflowMismatch
	}
	s.memoryWorkflows[sessionID] = workflowID
	return nil
}

func (s *AttachmentService) findDurableByDigest(ctx context.Context, sessionID, digest string) (Attachment, bool, error) {
	records, err := s.store.ListAttachments(ctx, sessionID)
	if err != nil {
		return Attachment{}, false, err
	}
	for _, record := range records {
		if record.SHA256 == digest {
			return attachmentFromRecord(record), true, nil
		}
	}
	return Attachment{}, false, nil
}

func (s *AttachmentService) attachmentKey(ctx context.Context, create bool) ([]byte, error) {
	secret, state, err := s.secrets.Get(secretstore.AttachmentKeyReference)
	if err == nil && len(secret) == 32 {
		return []byte(secret), nil
	}
	zeroBytes(secret)
	if !create || (state != secretstore.StateKeyMissingAfterRestart && state != secretstore.StateUnconfigured) {
		return nil, ErrAttachmentKeyUnavailable
	}
	hasCiphertext, checkErr := s.store.HasConversationCiphertext(ctx)
	if checkErr != nil {
		return nil, checkErr
	}
	if hasCiphertext {
		return nil, ErrAttachmentKeyUnavailable
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, ErrAttachmentKeyUnavailable
	}
	if _, err := s.secrets.Set(secretstore.AttachmentKeyReference, key); err != nil {
		zeroBytes(key)
		return nil, ErrAttachmentKeyUnavailable
	}
	return key, nil
}

func inspectAttachment(input AttachmentInput, created, expires time.Time) (Attachment, error) {
	if strings.TrimSpace(input.SessionID) == "" || len(input.DisplayName) == 0 || len(input.DisplayName) > 255 || len(input.Bytes) == 0 || len(input.Bytes) > store.MaxAttachmentBytes || (input.SourceKind != "upload" && input.SourceKind != "paste" && input.SourceKind != "page_screenshot") || (input.MIME != "image/png" && input.MIME != "image/jpeg") {
		return Attachment{}, store.ErrAttachmentInvalid
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(input.Bytes))
	if err != nil {
		return Attachment{}, store.ErrAttachmentInvalid
	}
	width, height := config.Width, config.Height
	if width < 1 || width > store.MaxAttachmentDimension || height < 1 || height > store.MaxAttachmentDimension || formatMIME(format) != input.MIME {
		return Attachment{}, store.ErrAttachmentInvalid
	}
	decoded, decodedFormat, err := image.Decode(bytes.NewReader(input.Bytes))
	if err != nil || decodedFormat != format || decoded.Bounds().Dx() != width || decoded.Bounds().Dy() != height {
		return Attachment{}, store.ErrAttachmentInvalid
	}
	id, err := randomOpaqueID("att_")
	if err != nil {
		return Attachment{}, err
	}
	hash := sha256.Sum256(input.Bytes)
	return Attachment{
		AttachmentID: id, SessionID: input.SessionID, SourceKind: input.SourceKind, DisplayName: input.DisplayName,
		MIME: input.MIME, Width: width, Height: height, SizeBytes: len(input.Bytes), SHA256: hex.EncodeToString(hash[:]),
		CreatedAt: created, ExpiresAt: expires,
	}, nil
}

func formatMIME(format string) string {
	if format == "jpeg" {
		return "image/jpeg"
	}
	if format == "png" {
		return "image/png"
	}
	return ""
}

func attachmentRecord(meta Attachment, ciphertextName string) store.AttachmentRecord {
	return store.AttachmentRecord{
		AttachmentID: meta.AttachmentID, SessionID: meta.SessionID, SourceKind: meta.SourceKind, DisplayName: meta.DisplayName,
		MIME: meta.MIME, Width: meta.Width, Height: meta.Height, SizeBytes: meta.SizeBytes, SHA256: meta.SHA256,
		CiphertextName: ciphertextName, State: "available", CreatedAt: meta.CreatedAt, ExpiresAt: meta.ExpiresAt,
	}
}

func attachmentFromRecord(record store.AttachmentRecord) Attachment {
	return Attachment{
		AttachmentID: record.AttachmentID, SessionID: record.SessionID, SourceKind: record.SourceKind, DisplayName: record.DisplayName,
		MIME: record.MIME, Width: record.Width, Height: record.Height, SizeBytes: record.SizeBytes, SHA256: record.SHA256,
		CreatedAt: record.CreatedAt, ExpiresAt: record.ExpiresAt,
	}
}

func sealBytes(key, aad, plaintext []byte) ([]byte, []byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	return nonce, gcm.Seal(nil, nonce, plaintext, aad), nil
}

func openBytes(key, aad, nonce, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrAttachmentTampered
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil || len(nonce) != gcm.NonceSize() {
		return nil, ErrAttachmentTampered
	}
	plaintext, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, ErrAttachmentTampered
	}
	return plaintext, nil
}

func writeCiphertextFile(root, name string, nonce, ciphertext []byte) error {
	temporary := filepath.Join(root, "."+name+".tmp")
	final := filepath.Join(root, name)
	file, err := os.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	removeTemporary := true
	defer func() {
		_ = file.Close()
		if removeTemporary {
			_ = os.Remove(temporary)
		}
	}()
	if _, err := file.Write(nonce); err != nil {
		return err
	}
	if _, err := file.Write(ciphertext); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporary, final); err != nil {
		return err
	}
	removeTemporary = false
	return nil
}

func readCiphertextFile(root, name string, maxCiphertext int) ([]byte, []byte, error) {
	if filepath.Base(name) != name {
		return nil, nil, ErrAttachmentTampered
	}
	file, err := os.Open(filepath.Join(root, name))
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() < 13 || info.Size() > int64(maxCiphertext+12) {
		return nil, nil, ErrAttachmentTampered
	}
	payload, err := io.ReadAll(io.LimitReader(file, int64(maxCiphertext+13)))
	if err != nil || len(payload) != int(info.Size()) {
		return nil, nil, ErrAttachmentTampered
	}
	return append([]byte(nil), payload[:12]...), append([]byte(nil), payload[12:]...), nil
}

func attachmentAAD(meta Attachment, workflowID string) []byte {
	encoded, _ := json.Marshal(struct {
		SessionID, WorkflowID, AttachmentID, SourceKind, DisplayName, MIME, SHA256 string
		Width, Height, SizeBytes                                                   int
		CreatedAt, ExpiresAt                                                       string
	}{
		SessionID: meta.SessionID, WorkflowID: workflowID, AttachmentID: meta.AttachmentID, SourceKind: meta.SourceKind, DisplayName: meta.DisplayName,
		MIME: meta.MIME, SHA256: meta.SHA256, Width: meta.Width, Height: meta.Height, SizeBytes: meta.SizeBytes,
		CreatedAt: meta.CreatedAt.UTC().Format(time.RFC3339Nano), ExpiresAt: meta.ExpiresAt.UTC().Format(time.RFC3339Nano),
	})
	return append([]byte("attachment\x00"), encoded...)
}

func messageAAD(message ConversationMessage, expiresAt time.Time) []byte {
	return encodeMessageAAD(message.SessionID, message.WorkflowID, message.MessageID, message.Role, message.RequestKind, message.AttachmentIDs, message.CreatedAt, expiresAt)
}

func messageRecordAAD(record store.MessageRecord, workflowID string) []byte {
	return encodeMessageAAD(record.SessionID, workflowID, record.MessageID, record.Role, record.RequestKind, record.AttachmentIDs, record.CreatedAt, record.ExpiresAt)
}

func encodeMessageAAD(sessionID, workflowID, messageID, role, requestKind string, attachmentIDs []string, createdAt, expiresAt time.Time) []byte {
	encoded, _ := json.Marshal(struct {
		SessionID, WorkflowID, MessageID, Role, RequestKind string
		AttachmentIDs                                       []string
		CreatedAt, ExpiresAt                                string
	}{
		SessionID: sessionID, WorkflowID: workflowID, MessageID: messageID, Role: role, RequestKind: requestKind,
		AttachmentIDs: attachmentIDs, CreatedAt: createdAt.UTC().Format(time.RFC3339Nano), ExpiresAt: expiresAt.UTC().Format(time.RFC3339Nano),
	})
	return append([]byte("message\x00"), encoded...)
}

func randomOpaqueID(prefix string) (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(value[:]), nil
}

func randomOpaqueName() (string, error) {
	value, err := randomOpaqueID("")
	if err != nil {
		return "", err
	}
	return value + ".bin", nil
}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

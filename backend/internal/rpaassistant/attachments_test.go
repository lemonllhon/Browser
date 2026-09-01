package rpaassistant

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"trace-browser/backend/internal/rpaassistant/secretstore"
	"trace-browser/backend/internal/rpaassistant/store"
)

func TestAttachmentServiceRoundTripAcrossStoreRestart(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	secrets := secretstore.NewMemoryOnlyStore()
	private, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewAttachmentService(private, secrets)
	if err != nil {
		t.Fatal(err)
	}
	imageBytes := testPNG(t)
	attachment, err := service.AddImage(ctx, AttachmentInput{
		SessionID: "session-restart", WorkflowID: "workflow-1", SourceKind: "upload", DisplayName: "reference.png", MIME: "image/png", Bytes: imageBytes,
	})
	if err != nil {
		t.Fatal(err)
	}
	message, err := service.AppendMessage(ctx, ConversationMessage{
		SessionID: "session-restart", Role: "user", RequestKind: "chat", Text: "compare this image", AttachmentIDs: []string{attachment.AttachmentID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := private.Close(); err != nil {
		t.Fatal(err)
	}

	private, err = store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer private.Close()
	service, err = NewAttachmentService(private, secrets)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := service.LoadImage(ctx, "session-restart", attachment.AttachmentID)
	if err != nil {
		t.Fatal(err)
	}
	defer zeroBytes(loaded.Bytes)
	if loaded.MIME != "image/png" || !bytes.Equal(loaded.Bytes, imageBytes) {
		t.Fatal("restarted attachment bytes changed")
	}
	messages, err := service.ListMessages(ctx, "session-restart")
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].MessageID != message.MessageID || messages[0].Text != "compare this image" || len(messages[0].AttachmentIDs) != 1 || messages[0].AttachmentIDs[0] != attachment.AttachmentID {
		t.Fatalf("restarted messages = %#v", messages)
	}
	for _, path := range []string{private.Path(), private.Path() + "-wal", private.Path() + "-shm"} {
		payload, _ := os.ReadFile(path)
		if bytes.Contains(payload, []byte("compare this image")) {
			t.Fatalf("plaintext message entered %s", filepath.Base(path))
		}
	}
}

func TestAttachmentServiceFailsClosedOnTamperAndWrongKey(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	secrets := secretstore.NewMemoryOnlyStore()
	private, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer private.Close()
	service, err := NewAttachmentService(private, secrets)
	if err != nil {
		t.Fatal(err)
	}
	attachment, err := service.AddImage(ctx, AttachmentInput{SessionID: "session-tamper", WorkflowID: "workflow-a", SourceKind: "paste", DisplayName: "pasted.png", MIME: "image/png", Bytes: testPNG(t)})
	if err != nil {
		t.Fatal(err)
	}
	record, err := private.GetAttachment(ctx, "session-tamper", attachment.AttachmentID)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(private.AttachmentRoot(), record.CiphertextName)
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	key, _, err := secrets.Get(secretstore.AttachmentKeyReference)
	if err != nil {
		t.Fatal(err)
	}
	nonce, ciphertext, err := readCiphertextFile(private.AttachmentRoot(), record.CiphertextName, store.MaxAttachmentBytes+64)
	if err != nil {
		t.Fatal(err)
	}
	changed := attachment
	changed.DisplayName = "tampered-name.png"
	if _, err := openBytes(key, attachmentAAD(changed, "workflow-a"), nonce, ciphertext); !errors.Is(err, ErrAttachmentTampered) {
		t.Fatalf("metadata tamper error = %v", err)
	}
	if _, err := openBytes(key, attachmentAAD(attachment, "workflow-b"), nonce, ciphertext); !errors.Is(err, ErrAttachmentTampered) {
		t.Fatalf("workflow reparent tamper error = %v", err)
	}
	zeroBytes(key)
	zeroBytes(nonce)
	zeroBytes(ciphertext)
	payload[len(payload)-1] ^= 0xff
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := service.LoadImage(ctx, "session-tamper", attachment.AttachmentID); !errorsIs(err, ErrAttachmentTampered) {
		t.Fatalf("tampered image error = %v", err)
	}

	wrongSecrets := secretstore.NewMemoryOnlyStore()
	if _, err := wrongSecrets.Set(secretstore.AttachmentKeyReference, bytes.Repeat([]byte{0x5a}, 32)); err != nil {
		t.Fatal(err)
	}
	wrongService, err := NewAttachmentService(private, wrongSecrets)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wrongService.LoadImage(ctx, "session-tamper", attachment.AttachmentID); !errorsIs(err, ErrAttachmentTampered) {
		t.Fatalf("wrong-key image error = %v", err)
	}
}

func TestAttachmentServiceUsesMemoryOnlyWhenRetentionDisabled(t *testing.T) {
	ctx := context.Background()
	private, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer private.Close()
	settings, err := private.LoadProviderSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := private.SaveMetadata(ctx, settings.Revision, store.ProviderMetadata{ScreenshotPolicy: settings.ScreenshotPolicy}); err != nil {
		t.Fatal(err)
	}
	secrets := secretstore.NewMemoryOnlyStore()
	service, err := NewAttachmentService(private, secrets)
	if err != nil {
		t.Fatal(err)
	}
	attachment, err := service.AddImage(ctx, AttachmentInput{SessionID: "memory-session", SourceKind: "upload", DisplayName: "memory.png", MIME: "image/png", Bytes: testPNG(t)})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := secrets.Get(secretstore.AttachmentKeyReference); err == nil {
		t.Fatal("memory-only attachment created a durable attachment key")
	}
	if persisted, err := private.ListAttachments(ctx, "memory-session"); err != nil || len(persisted) != 0 {
		t.Fatalf("memory-only persisted attachments = %#v, %v", persisted, err)
	}
	loaded, err := service.LoadImage(ctx, "memory-session", attachment.AttachmentID)
	if err != nil || !bytes.Equal(loaded.Bytes, testPNG(t)) {
		t.Fatalf("memory-only load failed: %v", err)
	}
	zeroBytes(loaded.Bytes)
	service.ClearMemory()
	if _, err := service.LoadImage(ctx, "memory-session", attachment.AttachmentID); err == nil {
		t.Fatal("cleared memory attachment remained available")
	}
}

func TestAttachmentMessageRejectsForeignSessionImage(t *testing.T) {
	ctx := context.Background()
	private, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer private.Close()
	service, err := NewAttachmentService(private, secretstore.NewMemoryOnlyStore())
	if err != nil {
		t.Fatal(err)
	}
	attachment, err := service.AddImage(ctx, AttachmentInput{SessionID: "source-session", SourceKind: "upload", DisplayName: "source.png", MIME: "image/png", Bytes: testPNG(t)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.AppendMessage(ctx, ConversationMessage{SessionID: "other-session", Role: "user", Text: "cross-session reference", AttachmentIDs: []string{attachment.AttachmentID}})
	if !errors.Is(err, store.ErrAttachmentNotFound) {
		t.Fatalf("foreign attachment error = %v", err)
	}
}

func TestAttachmentFilesFollowSessionErasureAndStartupReconciliation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	private, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewAttachmentService(private, secretstore.NewMemoryOnlyStore())
	if err != nil {
		t.Fatal(err)
	}
	attachment, err := service.AddImage(ctx, AttachmentInput{SessionID: "erase-session", SourceKind: "upload", DisplayName: "erase.png", MIME: "image/png", Bytes: testPNG(t)})
	if err != nil {
		t.Fatal(err)
	}
	record, err := private.GetAttachment(ctx, "erase-session", attachment.AttachmentID)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(private.AttachmentRoot(), record.CiphertextName)
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(private.AttachmentRoot(), ".orphan.bin.tmp")
	if err := os.WriteFile(staging, []byte("staging"), 0o600); err != nil {
		t.Fatal(err)
	}
	if result, err := store.NewSessionStore(private).ClearSessions(ctx); err != nil || !result.PhysicalErasureComplete {
		t.Fatalf("clear result = %#v, %v", result, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("attachment ciphertext survived clear: %v", err)
	}
	if err := private.Close(); err != nil {
		t.Fatal(err)
	}
	private, err = store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer private.Close()
	if _, err := os.Stat(staging); !os.IsNotExist(err) {
		t.Fatalf("staging ciphertext survived restart reconciliation: %v", err)
	}
}

func TestImageAuthorizationBindsMixedImagesInOrderAndConsumesOnce(t *testing.T) {
	ctx := context.Background()
	private, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer private.Close()
	attachments, err := NewAttachmentService(private, secretstore.NewMemoryOnlyStore())
	if err != nil {
		t.Fatal(err)
	}
	first, err := attachments.AddImage(ctx, AttachmentInput{SessionID: "mixed-session", SourceKind: "upload", DisplayName: "first.png", MIME: "image/png", Bytes: testPNG(t)})
	if err != nil {
		t.Fatal(err)
	}
	second, err := attachments.AddImage(ctx, AttachmentInput{SessionID: "mixed-session", SourceKind: "paste", DisplayName: "second.png", MIME: "image/png", Bytes: testPNGColor(t, color.RGBA{G: 255, A: 255})})
	if err != nil {
		t.Fatal(err)
	}
	screenshot := testPNGColor(t, color.RGBA{B: 255, A: 255})
	digest := sha256.Sum256(screenshot)
	authorizations := NewImageAuthorizations(attachments)
	if _, err := authorizations.RegisterSnapshot(ScreenshotImage{SnapshotID: "mixed-snapshot", ProfileID: "profile", TargetID: "target", ImageSHA256: hex.EncodeToString(digest[:]), MIME: "image/png", Width: 2, Height: 2, ImageBytes: screenshot}); err != nil {
		t.Fatal(err)
	}
	grant, err := authorizations.IssueImages(ctx, "mixed-request", "mixed-session", "mixed-snapshot", []string{first.AttachmentID, second.AttachmentID})
	if err != nil {
		t.Fatal(err)
	}
	if len(grant.Images) != 3 || grant.Images[0].SourceKind != "page_screenshot" || grant.Images[1].ReferenceID != first.AttachmentID || grant.Images[2].ReferenceID != second.AttachmentID {
		t.Fatalf("public mixed grant = %#v", grant)
	}
	if _, err := authorizations.ConsumeImages(grant.AuthorizationID, "wrong-session", "mixed-request", "mixed-snapshot"); !IsErrorCode(err, CodeScreenshotUnauthorized) {
		t.Fatalf("wrong-session consume error = %v", err)
	}
	if _, err := authorizations.ConsumeImages(grant.AuthorizationID, "mixed-session", "mixed-request", "mixed-snapshot"); !IsErrorCode(err, CodeScreenshotConsumed) {
		t.Fatalf("consumed mixed grant error = %v", err)
	}
	attachmentGrant, err := authorizations.IssueImages(ctx, "attachment-request", "mixed-session", "", []string{first.AttachmentID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := authorizations.ConsumeImages(attachmentGrant.AuthorizationID, "mixed-session", "attachment-request", "current-page-snapshot"); err != nil {
		t.Fatalf("attachment-only grant rejected current page context: %v", err)
	}
	screenshotGrant, err := authorizations.IssueImages(ctx, "screenshot-request", "mixed-session", "mixed-snapshot", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := authorizations.ConsumeImages(screenshotGrant.AuthorizationID, "mixed-session", "screenshot-request", "wrong-snapshot"); !IsErrorCode(err, CodeScreenshotUnauthorized) {
		t.Fatalf("screenshot grant accepted wrong snapshot: %v", err)
	}
}

func TestAttachmentWorkflowBindingExpiryAndReplacement(t *testing.T) {
	ctx := context.Background()
	private, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer private.Close()
	service, err := NewAttachmentService(private, secretstore.NewMemoryOnlyStore())
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().UTC().Add(-31 * 24 * time.Hour)
	imageBytes := testPNGSize(t, 320, 80, color.RGBA{R: 255, A: 255})
	expired, err := service.AddImage(ctx, AttachmentInput{SessionID: "bound-session", WorkflowID: "workflow-a", SourceKind: "upload", DisplayName: "old.png", MIME: "image/png", Bytes: imageBytes, CreatedAt: old})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.LoadImage(ctx, "bound-session", expired.AttachmentID); !errors.Is(err, store.ErrAttachmentExpired) {
		t.Fatalf("expired attachment error = %v", err)
	}
	if _, err := service.AddImage(ctx, AttachmentInput{SessionID: "bound-session", WorkflowID: "workflow-b", SourceKind: "upload", DisplayName: "wrong.png", MIME: "image/png", Bytes: imageBytes}); !errors.Is(err, store.ErrSessionWorkflowMismatch) {
		t.Fatalf("workflow mismatch error = %v", err)
	}
	replacement, err := service.AddImage(ctx, AttachmentInput{SessionID: "bound-session", WorkflowID: "workflow-a", SourceKind: "upload", DisplayName: "new.png", MIME: "image/png", Bytes: imageBytes})
	if err != nil || replacement.AttachmentID != expired.AttachmentID {
		t.Fatalf("replacement = %#v, %v", replacement, err)
	}
}

func TestBoundedRecentConversationExcludesCurrentPrompt(t *testing.T) {
	messages := make([]ConversationMessage, 0, 20)
	for index := 0; index < 15; index++ {
		messages = append(messages, ConversationMessage{Role: "assistant", Text: strings.Repeat("x", 3000)})
	}
	messages = append(messages, ConversationMessage{Role: "user", Text: "current prompt"})
	result := boundedRecentConversation(messages, "current prompt")
	if len(result) != 6 {
		t.Fatalf("bounded turns = %d", len(result))
	}
	total := 0
	for _, message := range result {
		total += len(message.Content)
		if len(message.Content) > 2<<10 || message.Content == "current prompt" {
			t.Fatalf("unbounded or duplicated message = %#v", message)
		}
	}
	if total > 12<<10 {
		t.Fatalf("conversation bytes = %d", total)
	}
}

func TestExpiredConversationMessagesAreNotReturned(t *testing.T) {
	ctx := context.Background()
	private, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer private.Close()
	service, err := NewAttachmentService(private, secretstore.NewMemoryOnlyStore())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AppendMessage(ctx, ConversationMessage{SessionID: "expired-message-session", WorkflowID: "workflow-a", Role: "user", RequestKind: "generate", Text: "expired", CreatedAt: time.Now().UTC().Add(-31 * 24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	messages, err := service.ListMessages(ctx, "expired-message-session")
	if err != nil || len(messages) != 0 {
		t.Fatalf("expired messages = %#v, %v", messages, err)
	}
}

func testPNG(t *testing.T) []byte {
	return testPNGColor(t, color.RGBA{R: 255, A: 255})
}

func testPNGColor(t *testing.T, fill color.RGBA) []byte {
	return testPNGSize(t, 2, 2, fill)
}

func testPNGSize(t *testing.T, width, height int, fill color.RGBA) []byte {
	t.Helper()
	var encoded bytes.Buffer
	value := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			value.Set(x, y, fill)
		}
	}
	if err := png.Encode(&encoded, value); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

func errorsIs(err, target error) bool {
	return err != nil && (err == target || errors.Is(err, target))
}

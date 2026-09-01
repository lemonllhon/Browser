package rpaassistant

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"

	"trace-browser/backend/internal/rpa/authorization"
	"trace-browser/backend/internal/rpaassistant/grounding"
	"trace-browser/backend/internal/rpaassistant/providersettings"
	sharedrpa "trace-browser/shared/rpa"
)

func TestAssistantContracts(t *testing.T) {
	for _, name := range []string{"assistant-task.v1.schema.json", "assistant-event.v1.schema.json", "patch-admission.v1.schema.json"} {
		if _, err := sharedrpa.CompileSchema(name); err != nil {
			t.Fatalf("compile %s: %v", name, err)
		}
	}
	schema, err := sharedrpa.CompileSchema("assistant-task.v1.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	valid := map[string]any{"kind": "task_spec", "message": nil, "clarification": nil, "taskSpec": map[string]any{
		"outcome": "collect results", "startingState": "search page", "inputs": []any{}, "operations": []any{"search"},
		"expectedOutput": "rows", "stopCondition": "results exhausted", "constraints": []any{}, "prohibitedEffects": []any{"submit"},
	}}
	if err := schema.Validate(valid); err != nil {
		t.Fatalf("valid task rejected: %v", err)
	}
	if err := schema.Validate(map[string]any{"kind": "chat_response", "message": "I can explain the current workflow.", "taskSpec": nil, "clarification": nil}); err != nil {
		t.Fatalf("valid chat response rejected: %v", err)
	}
	valid["unknown"] = true
	if err := schema.Validate(valid); err == nil {
		t.Fatal("unknown task field accepted")
	}
}

func TestInterfaceConformance(t *testing.T) {
	var _ Catalog = (*StaticCatalog)(nil)
	var _ Inference = (providersettings.InferenceService)(nil)
	var _ ContextService = (*grounding.Service)(nil)
	var _ Validator = StrictValidator{}
	var _ RiskPolicy = (authorization.RiskPolicy)(nil)
	var _ AdmissionStore = (*MemoryAdmissionStore)(nil)
}

func TestAssistantEventSequence(t *testing.T) {
	events := []AssistantEvent{}
	session := &generationSession{request: GenerationRequest{SessionID: "session"}, terminals: map[string]bool{}, revoked: map[string]bool{}}
	orchestrator := &Orchestrator{emit: func(event AssistantEvent) { events = append(events, event) }, sessions: map[string]*generationSession{"session": session}}
	orchestrator.emitEvent(session, "generation", "generation", "started", false, map[string]any{})
	orchestrator.emitEvent(session, "generation", "completed", "patch_ready", true, map[string]any{})
	orchestrator.emitEvent(session, "generation", "usage", "late", false, map[string]any{})
	orchestrator.emitEvent(session, "repair", "generation", "started", false, map[string]any{})
	orchestrator.emitEvent(session, "repair", "completed", "patch_ready", true, map[string]any{})
	if len(events) != 4 {
		t.Fatalf("got %d accepted events", len(events))
	}
	for index, event := range events {
		if event.Sequence != uint64(index+1) {
			t.Fatalf("event %d sequence=%d", index, event.Sequence)
		}
	}
	if !events[1].Terminal || !events[3].Terminal || events[2].RequestID != "repair" {
		t.Fatalf("terminal/request isolation failed: %#v", events)
	}
}

func TestScreenshotAuthorization(t *testing.T) {
	now := time.Date(2026, 8, 31, 12, 0, 0, 0, time.UTC)
	store := NewScreenshotAuthorizations()
	store.now = func() time.Time { return now }
	store.newID = func() (string, error) { return "screenshot-authorization-fixed", nil }
	if _, err := store.Consume("", "request", "snapshot"); !IsErrorCode(err, CodeScreenshotUnauthorized) {
		t.Fatalf("default-off consume error=%v", err)
	}
	image := []byte("verified-backend-image")
	grant, err := store.RegisterSnapshot(ScreenshotImage{SnapshotID: "snapshot", ProfileID: "profile", TargetID: "target", ImageSHA256: string(make([]byte, 64)), MIME: "image/png", Width: 800, Height: 600, ImageBytes: image})
	if err == nil {
		t.Fatal("non-hex screenshot hash accepted")
	}
	digest := sha256.Sum256(image)
	_, err = store.RegisterSnapshot(ScreenshotImage{SnapshotID: "snapshot", ProfileID: "profile", TargetID: "target", ImageSHA256: hex.EncodeToString(digest[:]), MIME: "image/png", Width: 800, Height: 600, ImageBytes: image})
	if err != nil {
		t.Fatal(err)
	}
	grant, err = store.Issue("request", "snapshot")
	if err != nil {
		t.Fatal(err)
	}
	consumed, err := store.Consume(grant.AuthorizationID, "request", "snapshot")
	if err != nil {
		t.Fatal(err)
	}
	if string(consumed.ImageBytes) != string(image) {
		t.Fatal("consumed authorization did not carry backend image bytes")
	}
	zeroBytes(consumed.ImageBytes)
	if _, err := store.Consume(grant.AuthorizationID, "request", "snapshot"); !IsErrorCode(err, CodeScreenshotConsumed) {
		t.Fatalf("second consume error=%v", err)
	}
}

func TestTransientSnapshotReplacementAndTimerExpiryRevokeIssuanceEpoch(t *testing.T) {
	now := time.Date(2026, 8, 31, 12, 0, 0, 0, time.UTC)
	store := NewScreenshotAuthorizations()
	store.now = func() time.Time { return now }
	callbacks := []func(){}
	store.schedule = func(_ time.Duration, callback func()) { callbacks = append(callbacks, callback) }
	image := []byte("verified-backend-image")
	digest := sha256.Sum256(image)
	input := ScreenshotImage{SnapshotID: "snapshot", ProfileID: "profile", TargetID: "target", ImageSHA256: hex.EncodeToString(digest[:]), MIME: "image/png", Width: 800, Height: 600, ImageBytes: image}
	if _, err := store.RegisterSnapshot(input); err != nil {
		t.Fatal(err)
	}
	first := store.transient["snapshot"].image.ImageBytes
	epoch := store.revocationEpoch
	if _, err := store.RegisterSnapshot(input); err != nil {
		t.Fatal(err)
	}
	if store.revocationEpoch <= epoch || !bytes.Equal(first, make([]byte, len(first))) {
		t.Fatal("snapshot replacement did not revoke the prior epoch and plaintext")
	}
	second := store.transient["snapshot"].image.ImageBytes
	now = now.Add(imageAuthorizationTTL)
	for _, callback := range callbacks {
		callback()
	}
	if _, ok := store.transient["snapshot"]; ok || !bytes.Equal(second, make([]byte, len(second))) {
		t.Fatal("snapshot timer did not remove and zero expired plaintext")
	}
}

func TestAssistantContractsJSONRoundTrip(t *testing.T) {
	event := AssistantEvent{SchemaVersion: 1, SessionID: "session", RequestID: "request", Sequence: 1, Type: "context", Stage: "ready", Payload: map[string]any{}, Terminal: false}
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	var decoded AssistantEvent
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded.RequestID != event.RequestID {
		t.Fatalf("round trip: %#v err=%v", decoded, err)
	}
}

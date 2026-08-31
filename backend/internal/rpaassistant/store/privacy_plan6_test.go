package store

import (
	"bytes"
	"context"
	"os"
	"testing"
)

func TestAIPrivatePhysicalErasure(t *testing.T) {
	privateStore, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	canary := "plan6-private-erasure-canary"
	sessions := NewSessionStore(privateStore)
	if err := sessions.AppendEvent(context.Background(), AssistantEventRecord{SessionID: "session", RequestID: "request", GlobalSequence: 1, EventType: "request", RedactedUserText: canary}); err != nil {
		t.Fatal(err)
	}
	if _, err := sessions.ClearSessions(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{privateStore.Path(), privateStore.Path() + "-wal", privateStore.Path() + "-shm"} {
		content, readErr := os.ReadFile(path)
		if readErr == nil && bytes.Contains(content, []byte(canary)) {
			t.Fatalf("canary remained in %s", path)
		}
	}
}

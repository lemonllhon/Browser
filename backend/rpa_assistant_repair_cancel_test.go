package backend

import (
	"context"
	"testing"
)

func TestRepairCancelRequiresMatchingSession(t *testing.T) {
	registry := newRpaAssistantOperationRegistry()
	registry.resume()
	runtime := &rpaAssistantRuntime{operations: registry}
	operationCtx, done, err := registry.begin(context.Background(), "request")
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	runtime.repairOperationSessions.Store("request", "session")
	defer runtime.repairOperationSessions.Delete("request")
	if runtime.cancelRepair("other", "request") {
		t.Fatal("cross-session cancellation was accepted")
	}
	if err := operationCtx.Err(); err != nil {
		t.Fatalf("cross-session cancellation changed context: %v", err)
	}
	if !runtime.cancelRepair("session", "request") {
		t.Fatal("matching cancellation was rejected")
	}
	<-operationCtx.Done()
}

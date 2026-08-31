package rpaassistant

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"trace-browser/backend/internal/rpa/authorization"
	sharedrpa "trace-browser/shared/rpa"
)

func TestAdmissionCommitConcurrent(t *testing.T) {
	store := testAdmissionStore()
	var calls atomic.Int32
	draft := testAdmissionDraft(func(context.Context, PatchAdmission, sharedrpa.WorkflowDefinition) (CommitResult, error) {
		calls.Add(1)
		time.Sleep(time.Millisecond)
		return testCommitResult(), nil
	})
	admission, err := store.Create(draft)
	if err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	for index := 0; index < 16; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, _ = store.Commit(context.Background(), CommitRequest{AdmissionID: admission.AdmissionID, WorkflowID: admission.WorkflowID, CurrentDefinition: admission.BaseDefinition})
		}()
	}
	wait.Wait()
	if calls.Load() != 1 {
		t.Fatalf("revalidation calls=%d", calls.Load())
	}
}

func TestAdmissionRevokeConcurrent(t *testing.T) {
	store := testAdmissionStore()
	admission, err := store.Create(testAdmissionDraft(func(context.Context, PatchAdmission, sharedrpa.WorkflowDefinition) (CommitResult, error) {
		return testCommitResult(), nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	for index := 0; index < 16; index++ {
		wait.Add(1)
		go func() { defer wait.Done(); _ = store.Revoke(admission.AdmissionID, RevokeDiscard) }()
	}
	wait.Wait()
	stored, err := store.Get(admission.AdmissionID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.State != AdmissionRevoked {
		t.Fatalf("state=%s", stored.State)
	}
}

func TestAdmissionExpireConcurrent(t *testing.T) {
	now := time.Date(2026, 8, 31, 12, 0, 0, 0, time.UTC)
	store := NewMemoryAdmissionStore(AdmissionStoreOptions{Now: func() time.Time { return now }, NewID: func() (string, error) { return "admission-expire-fixed", nil }, TTL: time.Second})
	admission, err := store.Create(testAdmissionDraft(func(context.Context, PatchAdmission, sharedrpa.WorkflowDefinition) (CommitResult, error) {
		return testCommitResult(), nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Second)
	var wait sync.WaitGroup
	for index := 0; index < 8; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if _, err := store.Commit(context.Background(), CommitRequest{AdmissionID: admission.AdmissionID, WorkflowID: admission.WorkflowID, CurrentDefinition: admission.BaseDefinition}); !IsErrorCode(err, CodeAdmissionExpired) {
				t.Errorf("commit error=%v", err)
			}
		}()
	}
	wait.Wait()
}

func TestAdmissionShutdownConcurrent(t *testing.T) {
	store := testAdmissionStore()
	started := make(chan struct{})
	release := make(chan struct{})
	admission, err := store.Create(testAdmissionDraft(func(ctx context.Context, _ PatchAdmission, _ sharedrpa.WorkflowDefinition) (CommitResult, error) {
		close(started)
		select {
		case <-ctx.Done():
			return CommitResult{}, ctx.Err()
		case <-release:
			return testCommitResult(), nil
		}
	}))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := store.Commit(context.Background(), CommitRequest{AdmissionID: admission.AdmissionID, WorkflowID: admission.WorkflowID, CurrentDefinition: admission.BaseDefinition})
		done <- err
	}()
	<-started
	store.Shutdown()
	if err := <-done; !IsErrorCode(err, CodeAdmissionRejected) {
		t.Fatalf("shutdown commit error=%v", err)
	}
	close(release)
}

func TestAdmissionRecoverConcurrent(t *testing.T) {
	store := testAdmissionStore()
	admission, err := store.Create(testAdmissionDraft(func(context.Context, PatchAdmission, sharedrpa.WorkflowDefinition) (CommitResult, error) {
		return testCommitResult(), nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	committed, err := store.Commit(context.Background(), CommitRequest{AdmissionID: admission.AdmissionID, WorkflowID: admission.WorkflowID, CurrentDefinition: admission.BaseDefinition})
	if err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	for index := 0; index < 16; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			recovered, recoverErr := store.GetCommitted(admission.AdmissionID)
			if recoverErr != nil || recovered.DefinitionHash != committed.DefinitionHash {
				t.Errorf("recover=%#v err=%v", recovered, recoverErr)
			}
		}()
	}
	wait.Wait()
}

func TestAdmissionWorkflowEditRejected(t *testing.T) {
	store := testAdmissionStore()
	admission, err := store.Create(testAdmissionDraft(func(_ context.Context, admission PatchAdmission, current sharedrpa.WorkflowDefinition) (CommitResult, error) {
		hash, _ := sharedrpa.DefinitionHash(current)
		if hash != admission.BaseDefinitionHash {
			return CommitResult{}, NewError(CodeWorkflowStale, "stale", false, nil)
		}
		return testCommitResult(), nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	changed := admission.BaseDefinition
	changed.Nodes[0].X++
	if _, err := store.Commit(context.Background(), CommitRequest{AdmissionID: admission.AdmissionID, WorkflowID: admission.WorkflowID, CurrentDefinition: changed}); !IsErrorCode(err, CodeWorkflowStale) {
		t.Fatalf("workflow edit error=%v", err)
	}
}

func TestAdmissionCommitRejectsIneligibleRevalidation(t *testing.T) {
	for _, test := range []struct {
		name   string
		result CommitResult
	}{
		{name: "apply disabled", result: CommitResult{Validation: sharedrpa.ValidationReport{SchemaVersion: 1, Status: "error", ApplyEnabled: false}}},
		{name: "prohibited", result: CommitResult{Validation: sharedrpa.ValidationReport{SchemaVersion: 1, Status: "pass", ApplyEnabled: true}, Risk: authorization.RiskAssessment{Level: authorization.RiskProhibited}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := testAdmissionStore()
			admission, err := store.Create(testAdmissionDraft(func(context.Context, PatchAdmission, sharedrpa.WorkflowDefinition) (CommitResult, error) {
				return test.result, nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.Commit(context.Background(), CommitRequest{AdmissionID: admission.AdmissionID, WorkflowID: admission.WorkflowID, CurrentDefinition: admission.BaseDefinition}); !IsErrorCode(err, CodeAdmissionRejected) {
				t.Fatalf("commit error=%v", err)
			}
		})
	}
}

func testAdmissionStore() *MemoryAdmissionStore {
	var sequence atomic.Int32
	return NewMemoryAdmissionStore(AdmissionStoreOptions{NewID: func() (string, error) {
		return "admission-fixed-0000000" + string(rune('0'+sequence.Add(1))), nil
	}})
}

func testAdmissionDraft(revalidate func(context.Context, PatchAdmission, sharedrpa.WorkflowDefinition) (CommitResult, error)) AdmissionDraft {
	definition := sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{{ID: "trigger", Type: "trigger", Label: "Start", Config: map[string]any{}}}, Edges: []sharedrpa.WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{}}
	hash, _ := sharedrpa.DefinitionHash(definition)
	return AdmissionDraft{PatchAdmission: PatchAdmission{
		PatchAdmissionSummary: PatchAdmissionSummary{
			SessionID: "session", RequestID: "request", WorkflowID: "workflow", BaseDefinitionHash: hash,
			DefinitionHash: hash, ExecutionHash: hash, SnapshotID: "snapshot", CatalogHash: string(make([]byte, 64)),
			CatalogVersion: 1, PromptVersion: PromptVersion, ProviderVersion: "provider/model/protocol",
			Preview: PreviewDiff{ApplyEnabled: true, Validation: sharedrpa.ValidationReport{SchemaVersion: 1, Status: "pass", ApplyEnabled: true, Findings: []sharedrpa.ValidationFinding{}, BlockingReasons: []string{}}, IDMap: map[string]string{}},
		},
		BaseDefinition: definition, PreviewDefinition: definition,
		ProfileID: "profile", TargetID: "target",
	}, Revalidate: revalidate}
}

func testCommitResult() CommitResult {
	definition := sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{{ID: "trigger", Type: "trigger", Label: "Start", Config: map[string]any{}}}, Edges: []sharedrpa.WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{}}
	hash, _ := sharedrpa.DefinitionHash(definition)
	return CommitResult{Definition: definition, DefinitionHash: hash, ExecutionHash: hash, IDMap: map[string]string{}, Validation: sharedrpa.ValidationReport{SchemaVersion: 1, Status: "pass", ApplyEnabled: true, Findings: []sharedrpa.ValidationFinding{}, BlockingReasons: []string{}}}
}

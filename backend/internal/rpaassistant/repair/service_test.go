package repair

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"trace-browser/backend/internal/rpaassistant"
	"trace-browser/backend/internal/rpaassistant/grounding"
	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/providersettings"
	"trace-browser/backend/internal/rpaassistant/store"
	sharedrpa "trace-browser/shared/rpa"
)

type repairInferenceStub struct {
	fail             error
	malformed        bool
	started          chan struct{}
	correctionDetail string
}

func (s *repairInferenceStub) Invoke(ctx context.Context, request providersettings.InferenceRequest, _ func(provider.Event) error) (provider.Result, error) {
	if err := ctx.Err(); err != nil {
		return provider.Result{}, err
	}
	if s.started != nil {
		close(s.started)
		<-ctx.Done()
		return provider.Result{}, ctx.Err()
	}
	if s.fail != nil {
		return provider.Result{}, s.fail
	}
	if s.malformed && !strings.Contains(request.OperationID, "correction") {
		return provider.Result{StructuredMode: provider.StructuredJSONSchema, Protocol: provider.ProtocolResponses, Text: `{"bad":`}, nil
	}
	var prompt map[string]any
	_ = json.Unmarshal([]byte(request.Messages[0].Content), &prompt)
	if correction, ok := prompt["schemaCorrection"].(map[string]any); ok {
		s.correctionDetail, _ = correction["error"].(string)
	}
	scope := prompt["repairScope"].(map[string]any)
	graph := prompt["currentRepairGraph"].(map[string]any)
	nodes := graph["nodes"].([]any)
	node := nodes[len(nodes)-1].(map[string]any)
	nodeHash, _ := node["expectedNodeHash"].(string)
	patch := map[string]any{"schemaVersion": 1, "catalogVersion": int(scope["catalogVersion"].(float64)), "patchId": "patch", "sessionId": prompt["sessionId"], "baseDefinitionHash": prompt["baseDefinitionHash"], "catalogHash": prompt["catalogHash"], "operations": []any{map[string]any{"opId": "update", "kind": "updateNode", "nodeId": "delay", "expectedNodeHash": nodeHash, "set": map[string]any{"/config/time": 2}, "unset": []any{}}}, "elementAssignments": []any{}, "referencedElementRefs": []any{}, "unresolvedRequirements": []any{}, "rationale": "repair", "riskSummary": map[string]any{"minimumRisk": "low", "actionCount": 0, "effects": []any{}}, "provider": map[string]any{"providerId": "fixture", "modelId": "fixture", "protocol": "responses"}, "generatedAt": time.Now().UTC().Format(time.RFC3339Nano)}
	encoded, _ := json.Marshal(patch)
	return provider.Result{SchemaVersion: 1, OperationID: request.OperationID, Protocol: provider.ProtocolResponses, StructuredMode: provider.StructuredJSONSchema, Text: string(encoded)}, nil
}

type repairContextStub struct {
	fail        bool
	pageContext grounding.UntrustedPageContext
}

func (s *repairContextStub) Capture(context.Context, grounding.CaptureRequest) (grounding.SnapshotSummary, error) {
	return grounding.SnapshotSummary{SnapshotID: "refreshed", ProfileID: "profile", TargetID: "target", DOMSignature: strings.Repeat("e", 64)}, nil
}
func (s *repairContextStub) CaptureContext(ctx context.Context, request grounding.CaptureRequest, contextRequest grounding.ContextRequest) (grounding.SnapshotSummary, grounding.UntrustedPageContext, error) {
	summary, err := s.Capture(ctx, request)
	if err != nil {
		return grounding.SnapshotSummary{}, grounding.UntrustedPageContext{}, err
	}
	page, err := s.ContextForProvider(ctx, summary.SnapshotID, contextRequest)
	return summary, page, err
}
func (s *repairContextStub) SnapshotContext(ctx context.Context, snapshotID, profileID, targetID string, contextRequest grounding.ContextRequest) (grounding.SnapshotSummary, grounding.UntrustedPageContext, error) {
	summary, err := s.VerifySnapshot(ctx, snapshotID, profileID, targetID)
	if err != nil {
		return grounding.SnapshotSummary{}, grounding.UntrustedPageContext{}, err
	}
	page, err := s.ContextForProvider(ctx, snapshotID, contextRequest)
	return summary, page, err
}
func (s *repairContextStub) VerifySnapshot(context.Context, string, string, string) (grounding.SnapshotSummary, error) {
	if s.fail {
		return grounding.SnapshotSummary{}, errors.New("stale")
	}
	return grounding.SnapshotSummary{SnapshotID: "snapshot", ProfileID: "profile", TargetID: "target", URL: "https://fixture.invalid"}, nil
}
func (s *repairContextStub) ContextForProvider(context.Context, string, grounding.ContextRequest) (grounding.UntrustedPageContext, error) {
	if s.pageContext.SnapshotID != "" {
		return s.pageContext, nil
	}
	return grounding.UntrustedPageContext(grounding.PageContextSnapshot{SchemaVersion: 1, Kind: grounding.ContextKind, SnapshotID: "snapshot", ProfileID: "profile", TargetID: "target", URL: "https://fixture.invalid", Elements: []grounding.ElementRecord{}}), nil
}
func (s *repairContextStub) ResolveAssignments(context.Context, grounding.ResolveAssignmentsRequest) (grounding.ResolvedAssignments, error) {
	return grounding.ResolvedAssignments{}, nil
}
func (s *repairContextStub) VerifyBindings(context.Context, grounding.VerifyBindingsRequest) (grounding.BindingVerification, error) {
	return grounding.BindingVerification{Fresh: true}, nil
}

type repairAdmissionStub struct{}

func (repairAdmissionStub) AdmitRepair(_ context.Context, input rpaassistant.RepairAdmissionInput) (rpaassistant.PatchAdmission, error) {
	return rpaassistant.PatchAdmission{PatchAdmissionSummary: rpaassistant.PatchAdmissionSummary{SchemaVersion: 1, AdmissionID: "admission", SessionID: input.SessionID, RequestID: input.RequestID, WorkflowID: input.WorkflowID, BaseDefinitionHash: input.BaseDefinitionHash, DefinitionHash: strings.Repeat("a", 64), ExecutionHash: strings.Repeat("b", 64), SnapshotID: input.SnapshotID, CatalogHash: input.Patch.CatalogHash, CatalogVersion: 1, RepairScopeID: input.ScopeID, RepairScopeDigest: input.ScopeDigest, FailureChainID: input.FailureChainID, RepairEvidenceDigest: input.EvidenceDigest, RepairAttempt: input.Attempt, Preview: rpaassistant.PreviewDiff{ApplyEnabled: true, Validation: sharedrpa.ValidationReport{ApplyEnabled: true}}}}, nil
}
func (repairAdmissionStub) RevokeAdmission(string, rpaassistant.RevokeReason) error { return nil }

func TestRepairGenerationTwoRoundsScopeCommitAndCorrection(t *testing.T) {
	privateStore, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	request := repairServiceRequest(t)
	inference := &repairInferenceStub{malformed: true}
	service, err := NewService(ServiceOptions{Inference: inference, Context: &repairContextStub{}, Admissions: repairAdmissionStub{}, Store: privateStore})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Start(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if result.Attempt.Ordinal != 1 || result.Admission.RepairScopeID != request.Scope.ScopeID {
		t.Fatalf("result=%+v", result)
	}
	if !strings.Contains(inference.correctionDetail, "JSON") {
		t.Fatalf("repair correction detail=%q", inference.correctionDetail)
	}
	if err := service.RecordAdmissionDisposition(context.Background(), result.Admission.AdmissionID, DispositionDiscarded, "discard"); err != nil {
		t.Fatal(err)
	}
	request.RequestID = "request-2"
	request.Scope.ScopeID = "scope-2"
	request.Scope.Digest, _ = scopeDigest(request.Scope)
	if _, err := service.Start(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	request.RequestID = "request-3"
	if _, err := service.Start(context.Background(), request); !IsErrorCode(err, CodeAttemptsExhausted) {
		t.Fatalf("expected exhausted, got %v", err)
	}
}

func TestRepairGenerationPreProviderFailureDoesNotChargeAndCancelDoes(t *testing.T) {
	privateStore, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	request := repairServiceRequest(t)
	pre, _ := NewService(ServiceOptions{Inference: &repairInferenceStub{}, Context: &repairContextStub{fail: true}, Admissions: repairAdmissionStub{}, Store: privateStore})
	if _, err := pre.Start(context.Background(), request); err == nil {
		t.Fatal("expected pre-provider failure")
	}
	if _, err := privateStore.LoadFailureChain(context.Background(), request.Scope.FailureChainID, time.Now()); !errors.Is(err, store.ErrRepairAttemptConflict) && err == nil {
		t.Fatal("failure chain was charged")
	}
	started := make(chan struct{})
	charged, _ := NewService(ServiceOptions{Inference: &repairInferenceStub{started: started}, Context: &repairContextStub{}, Admissions: repairAdmissionStub{}, Store: privateStore})
	cancelled, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { _, startErr := charged.Start(cancelled, request); result <- startErr }()
	<-started
	cancel()
	if err := <-result; err == nil {
		t.Fatal("expected cancellation")
	}
	chain, err := privateStore.LoadFailureChain(context.Background(), request.Scope.FailureChainID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if chain.ReservedAttempts != 1 {
		t.Fatalf("attempts=%d", chain.ReservedAttempts)
	}
}

func TestRepairGenerationOversizedPreparedPromptDoesNotReserveAttempt(t *testing.T) {
	privateStore, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	request := repairServiceRequest(t)
	contextStub := &repairContextStub{pageContext: grounding.UntrustedPageContext(grounding.PageContextSnapshot{
		SchemaVersion: 1, Kind: grounding.ContextKind, SnapshotID: "snapshot", ProfileID: "profile", TargetID: "target",
		TextSummary: strings.Repeat("x", 130*1024),
	})}
	service, err := NewService(ServiceOptions{Inference: &repairInferenceStub{}, Context: contextStub, Admissions: repairAdmissionStub{}, Store: privateStore})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Start(context.Background(), request); !IsErrorCode(err, CodeInvalidFailure) {
		t.Fatalf("oversized preparation error = %v", err)
	}
	if _, err := privateStore.LoadFailureChain(context.Background(), request.Scope.FailureChainID, time.Now()); err == nil {
		t.Fatal("oversized pre-provider preparation reserved an attempt")
	}
}

func TestRepairGenerationCommittedDispositionIsIdempotent(t *testing.T) {
	privateStore, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	request := repairServiceRequest(t)
	service, err := NewService(ServiceOptions{Inference: &repairInferenceStub{}, Context: &repairContextStub{}, Admissions: repairAdmissionStub{}, Store: privateStore})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Start(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	committed := rpaassistant.CommitResult{AdmissionID: result.Admission.AdmissionID, Definition: request.BaseDefinition}
	first, err := service.FinalizeCommittedAdmission(context.Background(), result.Admission.AdmissionID, committed)
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.FinalizeCommittedAdmission(context.Background(), result.Admission.AdmissionID, committed)
	if err != nil || !reflect.DeepEqual(second, first) {
		t.Fatalf("second finalize = %+v, %v", second, err)
	}
	attempt, err := privateStore.LoadRepairAttempt(context.Background(), request.Scope.FailureChainID, 1)
	if err != nil || attempt.Disposition != string(DispositionCommitted) {
		t.Fatalf("attempt = %+v, %v", attempt, err)
	}
}

func repairServiceRequest(t *testing.T) Request {
	t.Helper()
	scope, _ := repairTestScopeAndPatch(t)
	evidence := SanitizedEvidence{SchemaVersion: 1, FailureChainID: scope.FailureChainID, RunID: scope.FailedRunID, StepID: scope.FailedStepID, NodeID: scope.FailedNodeID, NodeType: "delay", Category: scope.Category, CapturedAt: scope.IssuedAt}
	digest, _ := DigestEvidence(evidence)
	scope.EvidenceDigest = digest
	scope.Digest, _ = scopeDigest(scope)
	return Request{SessionID: "session", RequestID: "request", WorkflowID: "workflow", ProfileID: "profile", TargetID: "target", SnapshotID: "snapshot", BaseDefinition: repairTestDefinition(), Scope: scope, Evidence: evidence}
}

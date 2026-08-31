package authorization

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"trace-browser/backend/internal/rpaassistant/grounding"
)

type checkpointAuthorityStub struct {
	mu       sync.Mutex
	active   bool
	consumed int
	aborted  int
	state    map[string]any
}

func (s *checkpointAuthorityStub) ClaimCheckpoint(id, digest string, now time.Time) (RepairCheckpointSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active {
		return RepairCheckpointSnapshot{}, newError(CodeRepairCheckpointStale, "stale", true, nil)
	}
	s.active = false
	return RepairCheckpointSnapshot{CheckpointID: id, CheckpointDigest: digest, StateDigest: strings.Repeat("s", 64), ClaimID: "claim", WorkflowID: "workflow", NodeID: "node", ProfileID: "profile", TargetID: "target", DependencyDigest: strings.Repeat("d", 64), PageBindingSignature: strings.Repeat("p", 64), CommittedExecutionHash: strings.Repeat("a", 64), RiskLevel: RiskLow, ExpiresAt: now.Add(time.Hour)}, nil
}
func (s *checkpointAuthorityStub) CommitCheckpoint(_ string, _ time.Time, authorize func() error) (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if authorize != nil {
		if err := authorize(); err != nil {
			return nil, err
		}
	}
	s.consumed++
	return s.state, nil
}
func (s *checkpointAuthorityStub) AbortCheckpoint(string) {
	s.mu.Lock()
	s.active = true
	s.aborted++
	s.mu.Unlock()
}

func TestRepairResumeCheckpointConcurrentConsume(t *testing.T) {
	clock := &permitTestClock{now: time.Now().UTC()}
	authority := &checkpointAuthorityStub{active: true, state: map[string]any{"currentNodeId": "node"}}
	coordinator := NewResumeAuthorizationCoordinator(authority, NewTrialPermitService(WithPermitClock(clock)), clock)
	claim, err := coordinator.Claim(context.Background(), "checkpoint", "digest")
	if err != nil {
		t.Fatal(err)
	}
	snapshot := RunStartSnapshot{SchemaVersion: 1, RunID: "run", WorkflowID: "workflow", ExecutionHash: strings.Repeat("a", 64), CatalogHash: strings.Repeat("b", 64), ProfileID: "profile", TargetID: "target", Mode: InteractiveRunFromNode, StartNodeID: "node", Origin: "interactive", Settings: map[string]any{}, Storage: map[string]any{}, InitialVariables: map[string]any{}, ReservedState: map[string]any{}, Resume: map[string]any{}, RenderedInitialValues: map[string]string{}, BindingVerification: grounding.BindingVerification{Fresh: true, DOMSignature: strings.Repeat("p", 64)}, Dependencies: map[string]DependencySnapshot{}, DependencySnapshotDigest: strings.Repeat("d", 64), RepairCheckpointID: "checkpoint", RepairCheckpointDigest: "digest", RepairStateDigest: strings.Repeat("s", 64)}
	claim, err = coordinator.BindRun(claim, snapshot, RiskAssessment{Level: RiskLow}, "")
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := RunStartHash(snapshot)
	var wait sync.WaitGroup
	successes := 0
	var mu sync.Mutex
	for index := 0; index < 8; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if _, commitErr := coordinator.CommitWithPermit(context.Background(), claim, "", hash); commitErr == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}
	wait.Wait()
	if successes != 1 || authority.consumed != 1 {
		t.Fatalf("successes=%d consumed=%d", successes, authority.consumed)
	}
}

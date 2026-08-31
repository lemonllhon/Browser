package repair

import (
	"errors"
	"strings"
	"testing"
	"time"

	"trace-browser/backend/internal/rpa/authorization"
	sharedrpa "trace-browser/shared/rpa"
)

func TestRepairResumeCheckpointLifecycle(t *testing.T) {
	now := time.Now().UTC()
	manager := NewCheckpointManager(func() time.Time { return now }, func(prefix string) (string, error) { return prefix + "fixed", nil })
	summary, err := manager.Capture(CheckpointInput{RunID: "run", WorkflowID: "workflow", ExecutionHash: strings.Repeat("a", 64), RunStartHash: strings.Repeat("b", 64), ProfileID: "profile", TargetID: "target", NodeID: "delay", NodeHash: strings.Repeat("c", 64), DependencyDigest: strings.Repeat("d", 64), Variables: map[string]any{"value": "before"}, LastOutput: map[string]any{"ok": true}, LastStatus: true, PredecessorHashes: map[string]string{}, PageBindingSignature: strings.Repeat("e", 64), RiskLevel: authorization.RiskLow, CapturedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	claim, err := manager.ClaimCheckpoint(summary.CheckpointID, summary.CheckpointDigest, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.ClaimCheckpoint(summary.CheckpointID, summary.CheckpointDigest, now); err == nil {
		t.Fatal("concurrent claim succeeded")
	}
	manager.AbortCheckpoint(claim.ClaimID)
	claim, err = manager.ClaimCheckpoint(summary.CheckpointID, summary.CheckpointDigest, now)
	if err != nil {
		t.Fatal(err)
	}
	state := manager.ConsumeCheckpoint(claim.ClaimID)
	if state["currentNodeId"] != "delay" || state["variables"].(map[string]any)["value"] != "before" {
		t.Fatalf("unexpected state: %#v", state)
	}
	if _, ok := manager.FindActive("run", "delay", now); ok {
		t.Fatal("consumed checkpoint remained active")
	}
}

func TestRepairResumeCheckpointCommitCallbackIsAllOrNeither(t *testing.T) {
	now := time.Now().UTC()
	manager := NewCheckpointManager(func() time.Time { return now }, nil)
	summary, err := manager.Capture(CheckpointInput{
		RunID: "run", WorkflowID: "workflow", ExecutionHash: strings.Repeat("a", 64), RunStartHash: strings.Repeat("b", 64),
		ProfileID: "profile", TargetID: "target", NodeID: "node", NodeHash: strings.Repeat("c", 64),
		DependencyDigest: strings.Repeat("d", 64), PageBindingSignature: strings.Repeat("e", 64), RiskLevel: authorization.RiskLow,
	})
	if err != nil {
		t.Fatal(err)
	}
	claim, err := manager.ClaimCheckpoint(summary.CheckpointID, summary.CheckpointDigest, now)
	if err != nil {
		t.Fatal(err)
	}
	permitFailure := errors.New("permit changed")
	if _, err := manager.CommitCheckpoint(claim.ClaimID, now, func() error { return permitFailure }); !errors.Is(err, permitFailure) {
		t.Fatalf("commit error = %v", err)
	}
	manager.AbortCheckpoint(claim.ClaimID)
	if _, err := manager.Validate(summary.CheckpointID, summary.CheckpointDigest, "profile", "target", now); err != nil {
		t.Fatalf("failed permit consumed checkpoint: %v", err)
	}
}

func TestRepairResumeCheckpointRejectsUnserializableState(t *testing.T) {
	manager := NewCheckpointManager(nil, nil)
	_, err := manager.Capture(CheckpointInput{
		RunID: "run", WorkflowID: "workflow", ExecutionHash: strings.Repeat("a", 64), RunStartHash: strings.Repeat("b", 64),
		ProfileID: "profile", TargetID: "target", NodeID: "node", NodeHash: strings.Repeat("c", 64),
		DependencyDigest: strings.Repeat("d", 64), PageBindingSignature: strings.Repeat("e", 64), RiskLevel: authorization.RiskLow,
		Variables: map[string]any{"invalid": func() {}},
	})
	if !IsErrorCode(err, CodeCheckpointStale) {
		t.Fatalf("error = %v", err)
	}
}

func TestRepairResumeCheckpointBoundsCanonicalState(t *testing.T) {
	manager := NewCheckpointManager(nil, nil)
	base := CheckpointInput{
		RunID: "run", WorkflowID: "workflow", ExecutionHash: strings.Repeat("a", 64), RunStartHash: strings.Repeat("b", 64),
		ProfileID: "profile", TargetID: "target", NodeID: "node", NodeHash: strings.Repeat("c", 64),
		DependencyDigest: strings.Repeat("d", 64), PageBindingSignature: strings.Repeat("e", 64), RiskLevel: authorization.RiskLow,
	}
	base.Variables = map[string]any{"oversized": strings.Repeat("x", checkpointMaxBytes)}
	if _, err := manager.Capture(base); !IsErrorCode(err, CodeCheckpointStale) {
		t.Fatalf("oversized checkpoint error = %v", err)
	}
	deep := any("leaf")
	for index := 0; index < checkpointMaxDepth+2; index++ {
		deep = map[string]any{"next": deep}
	}
	base.Variables = map[string]any{"deep": deep}
	if _, err := manager.Capture(base); !IsErrorCode(err, CodeCheckpointStale) {
		t.Fatalf("deep checkpoint error = %v", err)
	}
}

func TestRepairResumeRequiresCommittedExecutionAuthority(t *testing.T) {
	now := time.Now().UTC()
	manager := NewCheckpointManager(func() time.Time { return now }, nil)
	summary, err := manager.Capture(CheckpointInput{RunID: "run", WorkflowID: "workflow", ExecutionHash: strings.Repeat("a", 64), RunStartHash: strings.Repeat("b", 64), ProfileID: "profile", TargetID: "target", NodeID: "node", NodeHash: strings.Repeat("c", 64), DependencyDigest: strings.Repeat("d", 64), PageBindingSignature: strings.Repeat("e", 64), RiskLevel: authorization.RiskLow})
	if err != nil {
		t.Fatal(err)
	}
	claim, err := manager.ClaimCheckpoint(summary.CheckpointID, summary.CheckpointDigest, now)
	if err != nil {
		t.Fatal(err)
	}
	if claim.CommittedExecutionHash != "" {
		t.Fatal("uncommitted checkpoint carried resume authority")
	}
	manager.AbortCheckpoint(claim.ClaimID)
	bound, err := manager.BindCommittedRepair(summary.CheckpointID, summary.CheckpointDigest, strings.Repeat("f", 64))
	if err != nil || bound.CommittedExecutionHash != strings.Repeat("f", 64) {
		t.Fatalf("bound checkpoint = %+v, %v", bound, err)
	}
}

func TestRepairResumeUnsafeClasses(t *testing.T) {
	scope, patch := repairTestScopeAndPatch(t)
	before := repairTestDefinition()
	after := repairTestDefinition()
	after.Nodes[1].Config["time"] = 2
	triggerHash, _ := sharedrpa.NodeHash(before.Nodes[0])
	checkpoint := CheckpointSummary{CheckpointID: "checkpoint", CheckpointDigest: strings.Repeat("a", 64), StateDigest: strings.Repeat("b", 64), NodeID: "delay", ProfileID: "profile", TargetID: "target", DependencyDigest: "deps", PageBindingSignature: "bindings", PredecessorHashes: map[string]string{"trigger": triggerHash}, State: CheckpointActive}
	safe := ClassifyResumeSafety(ResumeSafetyInput{Scope: scope, Patch: patch, Before: before, After: after, Checkpoint: checkpoint, ProfileID: "profile", TargetID: "target", DependencyDigest: "deps", PageBindingSignature: "bindings", BeforeRisk: authorization.RiskLow, AfterRisk: authorization.RiskLow})
	if !safe.Safe {
		t.Fatalf("safe repair rejected: %v", safe.Reasons)
	}
	unsafePatch := patch
	unsafePatch.Operations = []sharedrpa.PatchOperation{&sharedrpa.RemoveEdgeOperation{OperationBase: sharedrpa.OperationBase{OpID: "remove", Kind: "removeEdge"}, EdgeID: "edge"}}
	unsafe := ClassifyResumeSafety(ResumeSafetyInput{Scope: scope, Patch: unsafePatch, Before: before, After: after, Checkpoint: checkpoint, ProfileID: "other", TargetID: "target", DependencyDigest: "changed", PageBindingSignature: "bindings", BeforeRisk: authorization.RiskLow, AfterRisk: authorization.RiskHigh})
	if unsafe.Safe || len(unsafe.Reasons) < 3 {
		t.Fatalf("unsafe repair accepted: %+v", unsafe)
	}
}

package authorization

import (
	"context"
	"strings"
	"sync"
	"time"
)

type RepairCheckpointSnapshot struct {
	CheckpointID           string
	CheckpointDigest       string
	StateDigest            string
	ClaimID                string
	WorkflowID             string
	RunID                  string
	NodeID                 string
	ProfileID              string
	TargetID               string
	ExecutionHash          string
	DependencyDigest       string
	PageBindingSignature   string
	RiskLevel              RiskLevel
	ExpiresAt              time.Time
	CommittedExecutionHash string
}

type RepairCheckpointAuthority interface {
	ClaimCheckpoint(checkpointID, checkpointDigest string, now time.Time) (RepairCheckpointSnapshot, error)
	CommitCheckpoint(claimID string, now time.Time, authorize func() error) (map[string]any, error)
	AbortCheckpoint(claimID string)
}

type ResumeClaim struct {
	ClaimID          string    `json:"claimId"`
	CheckpointID     string    `json:"checkpointId"`
	CheckpointDigest string    `json:"checkpointDigest"`
	StateDigest      string    `json:"stateDigest"`
	RunStartHash     string    `json:"runStartHash,omitempty"`
	PermitRequired   bool      `json:"permitRequired"`
	ExpiresAt        time.Time `json:"expiresAt"`
}

type AuthorizedResume struct {
	CheckpointID string         `json:"checkpointId"`
	ResumeState  map[string]any `json:"-"`
	AuthorizedAt time.Time      `json:"authorizedAt"`
}

type ResumeAuthorizationCoordinator struct {
	mu          sync.Mutex
	checkpoints RepairCheckpointAuthority
	permits     *TrialPermitService
	clock       Clock
	claims      map[string]resumeClaimEntry
}

type resumeClaimEntry struct {
	claim      ResumeClaim
	checkpoint RepairCheckpointSnapshot
}

func NewResumeAuthorizationCoordinator(checkpoints RepairCheckpointAuthority, permits *TrialPermitService, clock Clock) *ResumeAuthorizationCoordinator {
	if clock == nil {
		clock = realClock{}
	}
	return &ResumeAuthorizationCoordinator{checkpoints: checkpoints, permits: permits, clock: clock, claims: map[string]resumeClaimEntry{}}
}

func (c *ResumeAuthorizationCoordinator) Claim(ctx context.Context, checkpointID, checkpointDigest string) (ResumeClaim, error) {
	if c == nil || c.checkpoints == nil {
		return ResumeClaim{}, newError(CodeRepairCheckpointStale, "repair checkpoint authority is unavailable", true, nil)
	}
	if err := contextError(ctx); err != nil {
		return ResumeClaim{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	snapshot, err := c.checkpoints.ClaimCheckpoint(strings.TrimSpace(checkpointID), strings.TrimSpace(checkpointDigest), c.clock.Now().UTC())
	if err != nil {
		return ResumeClaim{}, err
	}
	claim := ResumeClaim{
		ClaimID: snapshot.ClaimID, CheckpointID: snapshot.CheckpointID, CheckpointDigest: snapshot.CheckpointDigest,
		StateDigest: snapshot.StateDigest, ExpiresAt: snapshot.ExpiresAt,
	}
	c.claims[claim.ClaimID] = resumeClaimEntry{claim: claim, checkpoint: snapshot}
	return claim, nil
}

func (c *ResumeAuthorizationCoordinator) BindRun(claim ResumeClaim, snapshot RunStartSnapshot, assessment RiskAssessment, permitID string) (ResumeClaim, error) {
	if c == nil {
		return ResumeClaim{}, newError(CodeRepairCheckpointStale, "repair resume coordinator is unavailable", true, nil)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.claims[claim.ClaimID]
	stored := entry.claim
	if !ok || stored.CheckpointID != claim.CheckpointID || stored.CheckpointDigest != claim.CheckpointDigest || stored.StateDigest != claim.StateDigest {
		return ResumeClaim{}, newError(CodeRepairResumeMismatch, "repair resume claim changed", false, nil)
	}
	if !c.clock.Now().UTC().Before(stored.ExpiresAt) {
		c.abortLocked(stored)
		return ResumeClaim{}, newError(CodeRepairCheckpointStale, "repair checkpoint expired during authorization", true, nil)
	}
	if snapshot.RepairCheckpointID != stored.CheckpointID || snapshot.RepairCheckpointDigest != stored.CheckpointDigest || snapshot.RepairStateDigest != stored.StateDigest {
		c.abortLocked(stored)
		return ResumeClaim{}, newError(CodeRepairResumeMismatch, "run snapshot is not bound to repair checkpoint", true, nil)
	}
	checkpoint := entry.checkpoint
	if snapshot.Origin != RunOriginInteractive.String() || snapshot.Mode != InteractiveRunFromNode ||
		snapshot.WorkflowID != checkpoint.WorkflowID || snapshot.ProfileID != checkpoint.ProfileID ||
		snapshot.TargetID != checkpoint.TargetID || snapshot.StartNodeID != checkpoint.NodeID ||
		snapshot.DependencySnapshotDigest != checkpoint.DependencyDigest ||
		strings.TrimSpace(snapshot.BindingVerification.DOMSignature) == "" || snapshot.BindingVerification.DOMSignature != checkpoint.PageBindingSignature ||
		strings.TrimSpace(checkpoint.CommittedExecutionHash) == "" || snapshot.ExecutionHash != checkpoint.CommittedExecutionHash {
		c.abortLocked(stored)
		return ResumeClaim{}, newError(CodeRepairResumeMismatch, "repair resume state no longer matches the failed run checkpoint", true, nil)
	}
	if riskRank(assessment.Level) > riskRank(checkpoint.RiskLevel) {
		c.abortLocked(stored)
		return ResumeClaim{}, newError(CodeRepairResumeMismatch, "repair resume risk increased", true, nil)
	}
	runStartHash, err := RunStartHash(snapshot)
	if err != nil {
		c.abortLocked(stored)
		return ResumeClaim{}, err
	}
	if assessment.Level == RiskProhibited {
		c.abortLocked(stored)
		return ResumeClaim{}, newError(CodePolicyProhibited, "prohibited repair resume cannot execute", false, nil)
	}
	stored.RunStartHash = runStartHash
	stored.PermitRequired = assessment.Level == RiskHigh
	if stored.PermitRequired {
		if c.permits == nil {
			c.abortLocked(stored)
			return ResumeClaim{}, newError(CodeRiskApprovalRequired, "high-risk repair resume requires authorization", false, nil)
		}
		if err := c.permits.Validate(strings.TrimSpace(permitID), snapshot, assessment); err != nil {
			c.abortLocked(stored)
			return ResumeClaim{}, err
		}
	}
	entry.claim = stored
	c.claims[stored.ClaimID] = entry
	return stored, nil
}

func (c *ResumeAuthorizationCoordinator) CommitWithPermit(ctx context.Context, claim ResumeClaim, permitID string, runStartHash string) (AuthorizedResume, error) {
	if c == nil || c.checkpoints == nil {
		return AuthorizedResume{}, newError(CodeRepairCheckpointStale, "repair resume coordinator is unavailable", true, nil)
	}
	if err := contextError(ctx); err != nil {
		return AuthorizedResume{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.claims[claim.ClaimID]
	stored := entry.claim
	if !ok || stored.CheckpointID != claim.CheckpointID || stored.CheckpointDigest != claim.CheckpointDigest || stored.StateDigest != claim.StateDigest || stored.RunStartHash == "" || stored.RunStartHash != strings.TrimSpace(runStartHash) {
		if ok {
			c.abortLocked(stored)
		}
		return AuthorizedResume{}, newError(CodeRepairResumeMismatch, "repair resume authorization changed", true, nil)
	}
	if !c.clock.Now().UTC().Before(stored.ExpiresAt) {
		c.abortLocked(stored)
		return AuthorizedResume{}, newError(CodeRepairCheckpointStale, "repair checkpoint expired during authorization", true, nil)
	}
	var consumePermit func() error
	if stored.PermitRequired {
		if c.permits == nil || strings.TrimSpace(permitID) == "" {
			c.abortLocked(stored)
			return AuthorizedResume{}, newError(CodeRiskApprovalRequired, "high-risk repair resume requires a trial permit", false, nil)
		}
		consumePermit = func() error { return c.permits.consumeBound(strings.TrimSpace(permitID), stored.RunStartHash) }
	}
	state, err := c.checkpoints.CommitCheckpoint(stored.ClaimID, c.clock.Now().UTC(), consumePermit)
	if err != nil {
		c.abortLocked(stored)
		return AuthorizedResume{}, err
	}
	delete(c.claims, stored.ClaimID)
	if state == nil {
		return AuthorizedResume{}, newError(CodeRepairCheckpointStale, "repair checkpoint could not be consumed", true, nil)
	}
	return AuthorizedResume{CheckpointID: stored.CheckpointID, ResumeState: state, AuthorizedAt: c.clock.Now().UTC()}, nil
}

func (c *ResumeAuthorizationCoordinator) Abort(claim ResumeClaim) {
	if c == nil || c.checkpoints == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if stored, ok := c.claims[claim.ClaimID]; ok {
		c.abortLocked(stored.claim)
	}
}

func (c *ResumeAuthorizationCoordinator) abortLocked(claim ResumeClaim) {
	c.checkpoints.AbortCheckpoint(claim.ClaimID)
	delete(c.claims, claim.ClaimID)
}

func contextError(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

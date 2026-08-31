package repair

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"trace-browser/backend/internal/rpa/authorization"
	sharedrpa "trace-browser/shared/rpa"
)

type CheckpointState string

const (
	CheckpointActive   CheckpointState = "active"
	CheckpointClaimed  CheckpointState = "claimed"
	CheckpointConsumed CheckpointState = "consumed"
	CheckpointRevoked  CheckpointState = "revoked"
	CheckpointExpired  CheckpointState = "expired"
	checkpointMaxBytes                 = 128 * 1024
	checkpointMaxDepth                 = 16
	checkpointMaxItems                 = 4096
)

type CheckpointInput struct {
	RunID                string
	WorkflowID           string
	ExecutionHash        string
	RunStartHash         string
	ProfileID            string
	TargetID             string
	NodeID               string
	NodeHash             string
	PredecessorHashes    map[string]string
	DependencyDigest     string
	Variables            map[string]any
	LastOutput           map[string]any
	LastStatus           bool
	LoopState            map[string]any
	ReservedState        map[string]any
	CallStack            []string
	PageBindingSignature string
	RiskLevel            authorization.RiskLevel
	StepIndex            int
	CapturedAt           time.Time
}

type checkpoint struct {
	input                  CheckpointInput
	id                     string
	digest                 string
	stateDigest            string
	claimID                string
	state                  CheckpointState
	expiresAt              time.Time
	committedExecutionHash string
}

type CheckpointSummary struct {
	CheckpointID           string                  `json:"checkpointId"`
	CheckpointDigest       string                  `json:"checkpointDigest"`
	StateDigest            string                  `json:"stateDigest"`
	RunID                  string                  `json:"runId"`
	WorkflowID             string                  `json:"workflowId"`
	ExecutionHash          string                  `json:"executionHash"`
	RunStartHash           string                  `json:"runStartHash"`
	ProfileID              string                  `json:"profileId"`
	TargetID               string                  `json:"targetId"`
	NodeID                 string                  `json:"nodeId"`
	NodeHash               string                  `json:"nodeHash"`
	PredecessorHashes      map[string]string       `json:"predecessorHashes"`
	DependencyDigest       string                  `json:"dependencyDigest"`
	PageBindingSignature   string                  `json:"pageBindingSignature"`
	RiskLevel              authorization.RiskLevel `json:"riskLevel"`
	StepIndex              int                     `json:"stepIndex"`
	State                  CheckpointState         `json:"state"`
	CapturedAt             time.Time               `json:"capturedAt"`
	ExpiresAt              time.Time               `json:"expiresAt"`
	CommittedExecutionHash string                  `json:"committedExecutionHash,omitempty"`
}

type CheckpointManager struct {
	mu      sync.Mutex
	now     func() time.Time
	newID   func(string) (string, error)
	ttl     time.Duration
	closed  bool
	entries map[string]*checkpoint
	claims  map[string]*checkpoint
}

func NewCheckpointManager(now func() time.Time, newID func(string) (string, error)) *CheckpointManager {
	if now == nil {
		now = time.Now
	}
	if newID == nil {
		newID = checkpointRandomID
	}
	return &CheckpointManager{now: now, newID: newID, ttl: FailureChainTTL, entries: map[string]*checkpoint{}, claims: map[string]*checkpoint{}}
}

func (m *CheckpointManager) Capture(input CheckpointInput) (CheckpointSummary, error) {
	if m == nil {
		return CheckpointSummary{}, &Error{Code: CodeCheckpointStale, Message: "Repair checkpoint manager is unavailable"}
	}
	canonical, err := sharedrpa.CanonicalJSON(input)
	if err != nil || len(canonical) > checkpointMaxBytes {
		return CheckpointSummary{}, &Error{Code: CodeCheckpointStale, Message: "Repair checkpoint exceeds canonical size limit", Cause: err}
	}
	var bounded any
	if err := json.Unmarshal(canonical, &bounded); err != nil || !checkpointValueBounded(bounded, 0, new(int)) {
		return CheckpointSummary{}, &Error{Code: CodeCheckpointStale, Message: "Repair checkpoint exceeds depth or item limits", Cause: err}
	}
	var cloneErr error
	input, cloneErr = cloneCheckpointInput(input)
	if cloneErr != nil {
		return CheckpointSummary{}, &Error{Code: CodeCheckpointStale, Message: "Repair checkpoint state is not serializable", Cause: cloneErr}
	}
	if strings.TrimSpace(input.RunID) == "" || strings.TrimSpace(input.WorkflowID) == "" || strings.TrimSpace(input.ExecutionHash) == "" || strings.TrimSpace(input.RunStartHash) == "" || strings.TrimSpace(input.ProfileID) == "" || strings.TrimSpace(input.TargetID) == "" || strings.TrimSpace(input.NodeID) == "" || strings.TrimSpace(input.NodeHash) == "" || strings.TrimSpace(input.DependencyDigest) == "" || strings.TrimSpace(input.PageBindingSignature) == "" || !validCheckpointRisk(input.RiskLevel) {
		return CheckpointSummary{}, &Error{Code: CodeCheckpointStale, Message: "Repair checkpoint identity is incomplete"}
	}
	if input.CapturedAt.IsZero() {
		input.CapturedAt = m.now().UTC()
	} else {
		input.CapturedAt = input.CapturedAt.UTC()
	}
	id, err := m.newID("repair-checkpoint-")
	if err != nil || strings.TrimSpace(id) == "" {
		return CheckpointSummary{}, &Error{Code: CodeCheckpointStale, Message: "Repair checkpoint ID could not be issued", Cause: err}
	}
	digest, stateDigest, err := checkpointDigests(id, input)
	if err != nil {
		return CheckpointSummary{}, &Error{Code: CodeCheckpointStale, Message: "Repair checkpoint could not be bound", Cause: err}
	}
	entry := &checkpoint{input: input, id: id, digest: digest, stateDigest: stateDigest, state: CheckpointActive, expiresAt: input.CapturedAt.Add(m.ttl)}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return CheckpointSummary{}, &Error{Code: CodeCheckpointStale, Message: "Repair checkpoint manager is shut down"}
	}
	m.expireLocked(m.now().UTC())
	for key, current := range m.entries {
		if current.input.RunID == input.RunID && current.state == CheckpointActive {
			current.state = CheckpointRevoked
			delete(m.entries, key)
		}
	}
	m.entries[id] = entry
	return checkpointSummary(entry), nil
}

func (m *CheckpointManager) BindCommittedRepair(checkpointID, checkpointDigest, executionHash string) (CheckpointSummary, error) {
	if m == nil || strings.TrimSpace(executionHash) == "" {
		return CheckpointSummary{}, &Error{Code: CodeCheckpointStale, Message: "Committed repair execution authority is incomplete"}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.expireLocked(m.now().UTC())
	entry := m.entries[strings.TrimSpace(checkpointID)]
	if entry == nil || entry.state != CheckpointActive || entry.digest != strings.TrimSpace(checkpointDigest) {
		return CheckpointSummary{}, &Error{Code: CodeCheckpointStale, Message: "Repair checkpoint is stale or mismatched"}
	}
	entry.committedExecutionHash = strings.TrimSpace(executionHash)
	return checkpointSummary(entry), nil
}

func (m *CheckpointManager) Validate(checkpointID, digest, profileID, targetID string, now time.Time) (CheckpointSummary, error) {
	if m == nil {
		return CheckpointSummary{}, &Error{Code: CodeCheckpointStale, Message: "Repair checkpoint manager is unavailable"}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now = effectiveRepairTime(now, m.now)
	m.expireLocked(now)
	entry := m.entries[strings.TrimSpace(checkpointID)]
	if entry == nil || entry.state != CheckpointActive || entry.digest != strings.TrimSpace(digest) || entry.input.ProfileID != strings.TrimSpace(profileID) || entry.input.TargetID != strings.TrimSpace(targetID) {
		return CheckpointSummary{}, &Error{Code: CodeCheckpointStale, Message: "Repair checkpoint is stale or mismatched"}
	}
	return checkpointSummary(entry), nil
}

func (m *CheckpointManager) FindActive(runID, nodeID string, now time.Time) (CheckpointSummary, bool) {
	if m == nil {
		return CheckpointSummary{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now = effectiveRepairTime(now, m.now)
	m.expireLocked(now)
	for _, entry := range m.entries {
		if entry.state == CheckpointActive && entry.input.RunID == strings.TrimSpace(runID) && entry.input.NodeID == strings.TrimSpace(nodeID) {
			return checkpointSummary(entry), true
		}
	}
	return CheckpointSummary{}, false
}

func (m *CheckpointManager) StateForPreflight(checkpointID, digest, profileID, targetID string, now time.Time) (map[string]any, error) {
	summary, err := m.Validate(checkpointID, digest, profileID, targetID, now)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := m.entries[summary.CheckpointID]
	if entry == nil || entry.state != CheckpointActive {
		return nil, &Error{Code: CodeCheckpointStale, Message: "Repair checkpoint changed during preflight"}
	}
	return map[string]any{
		"variables": cloneAnyMap(entry.input.Variables), "lastOutput": cloneAnyMap(entry.input.LastOutput),
		"lastOk": entry.input.LastStatus, "stepIndex": entry.input.StepIndex,
		"loopState": cloneAnyMap(entry.input.LoopState), "reservedState": cloneAnyMap(entry.input.ReservedState),
		"callStack": append([]string(nil), entry.input.CallStack...),
	}, nil
}

func (m *CheckpointManager) ClaimCheckpoint(checkpointID, checkpointDigest string, now time.Time) (authorization.RepairCheckpointSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now = effectiveRepairTime(now, m.now)
	m.expireLocked(now)
	entry := m.entries[strings.TrimSpace(checkpointID)]
	if entry == nil || entry.digest != strings.TrimSpace(checkpointDigest) || entry.state != CheckpointActive {
		return authorization.RepairCheckpointSnapshot{}, &authorization.Error{Code: authorization.CodeRepairCheckpointStale, Message: "repair checkpoint is stale, claimed, or unavailable", Retriable: true}
	}
	claimID, err := m.newID("repair-claim-")
	if err != nil || strings.TrimSpace(claimID) == "" {
		return authorization.RepairCheckpointSnapshot{}, &authorization.Error{Code: authorization.CodeRepairCheckpointClaimed, Message: "repair checkpoint claim could not be created", Cause: err}
	}
	entry.state = CheckpointClaimed
	entry.claimID = claimID
	m.claims[claimID] = entry
	return authorization.RepairCheckpointSnapshot{
		CheckpointID: entry.id, CheckpointDigest: entry.digest, StateDigest: entry.stateDigest, ClaimID: claimID,
		WorkflowID: entry.input.WorkflowID, RunID: entry.input.RunID, NodeID: entry.input.NodeID,
		ProfileID: entry.input.ProfileID, TargetID: entry.input.TargetID, ExecutionHash: entry.input.ExecutionHash,
		DependencyDigest: entry.input.DependencyDigest, PageBindingSignature: entry.input.PageBindingSignature,
		RiskLevel: entry.input.RiskLevel, ExpiresAt: entry.expiresAt,
		CommittedExecutionHash: entry.committedExecutionHash,
	}, nil
}

func (m *CheckpointManager) CommitCheckpoint(claimID string, now time.Time, authorize func() error) (map[string]any, error) {
	if m == nil {
		return nil, &authorization.Error{Code: authorization.CodeRepairCheckpointStale, Message: "repair checkpoint authority is unavailable", Retriable: true}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now = effectiveRepairTime(now, m.now)
	entry := m.claims[strings.TrimSpace(claimID)]
	if entry == nil || entry.state != CheckpointClaimed || entry.claimID != strings.TrimSpace(claimID) {
		return nil, &authorization.Error{Code: authorization.CodeRepairCheckpointStale, Message: "repair checkpoint claim is stale", Retriable: true}
	}
	if !now.Before(entry.expiresAt) {
		entry.state = CheckpointExpired
		delete(m.claims, entry.claimID)
		delete(m.entries, entry.id)
		return nil, &authorization.Error{Code: authorization.CodeRepairCheckpointStale, Message: "repair checkpoint expired during authorization", Retriable: true}
	}
	if authorize != nil {
		if err := authorize(); err != nil {
			return nil, err
		}
	}
	entry.state = CheckpointConsumed
	delete(m.claims, entry.claimID)
	delete(m.entries, entry.id)
	return checkpointResumeState(entry), nil
}

func (m *CheckpointManager) ConsumeCheckpoint(claimID string) map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := m.claims[strings.TrimSpace(claimID)]
	if entry == nil || entry.state != CheckpointClaimed || entry.claimID != strings.TrimSpace(claimID) {
		return nil
	}
	entry.state = CheckpointConsumed
	delete(m.claims, entry.claimID)
	delete(m.entries, entry.id)
	return checkpointResumeState(entry)
}

func checkpointResumeState(entry *checkpoint) map[string]any {
	return map[string]any{
		"currentNodeId": entry.input.NodeID,
		"variables":     cloneAnyMap(entry.input.Variables),
		"lastOutput":    cloneAnyMap(entry.input.LastOutput),
		"lastOk":        entry.input.LastStatus,
		"stepIndex":     entry.input.StepIndex,
		"loopState":     cloneAnyMap(entry.input.LoopState),
		"reservedState": cloneAnyMap(entry.input.ReservedState),
		"callStack":     append([]string(nil), entry.input.CallStack...),
		"reason":        "AI repair resume",
		"pausedAt":      entry.input.CapturedAt.Format(time.RFC3339Nano),
	}
}

func (m *CheckpointManager) AbortCheckpoint(claimID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := m.claims[strings.TrimSpace(claimID)]
	if entry == nil {
		return
	}
	delete(m.claims, entry.claimID)
	entry.claimID = ""
	if m.now().UTC().Before(entry.expiresAt) {
		entry.state = CheckpointActive
	} else {
		entry.state = CheckpointExpired
		delete(m.entries, entry.id)
	}
}

func (m *CheckpointManager) Revoke(checkpointID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := m.entries[strings.TrimSpace(checkpointID)]
	if entry == nil {
		return
	}
	entry.state = CheckpointRevoked
	delete(m.claims, entry.claimID)
	delete(m.entries, entry.id)
}

func (m *CheckpointManager) RevokeRun(runID string) {
	m.revokeMatching(func(entry *checkpoint) bool { return entry.input.RunID == strings.TrimSpace(runID) })
}
func (m *CheckpointManager) RevokeProfile(profileID string) {
	m.revokeMatching(func(entry *checkpoint) bool { return entry.input.ProfileID == strings.TrimSpace(profileID) })
}
func (m *CheckpointManager) RevokeTarget(targetID string) {
	m.revokeMatching(func(entry *checkpoint) bool { return entry.input.TargetID == strings.TrimSpace(targetID) })
}

func (m *CheckpointManager) Shutdown() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.closed = true
	for _, entry := range m.entries {
		entry.state = CheckpointRevoked
	}
	m.entries = map[string]*checkpoint{}
	m.claims = map[string]*checkpoint{}
	m.mu.Unlock()
}

func (m *CheckpointManager) revokeMatching(match func(*checkpoint) bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, entry := range m.entries {
		if match(entry) {
			entry.state = CheckpointRevoked
			delete(m.claims, entry.claimID)
			delete(m.entries, id)
		}
	}
}

func (m *CheckpointManager) expireLocked(now time.Time) {
	for id, entry := range m.entries {
		if (entry.state == CheckpointActive || entry.state == CheckpointClaimed) && !now.Before(entry.expiresAt) {
			entry.state = CheckpointExpired
			delete(m.claims, entry.claimID)
			delete(m.entries, id)
		}
	}
}

type ResumeSafetyInput struct {
	Scope                RepairScope
	Patch                sharedrpa.WorkflowPatch
	Before               sharedrpa.WorkflowDefinition
	After                sharedrpa.WorkflowDefinition
	Checkpoint           CheckpointSummary
	ProfileID            string
	TargetID             string
	DependencyDigest     string
	PageBindingSignature string
	BeforeRisk           authorization.RiskLevel
	AfterRisk            authorization.RiskLevel
}

type ResumeSafety struct {
	Safe    bool     `json:"safe"`
	Reasons []string `json:"reasons"`
}

func ClassifyResumeSafety(input ResumeSafetyInput) ResumeSafety {
	reasons := []string{}
	if input.Checkpoint.State != CheckpointActive || input.Checkpoint.NodeID != input.Scope.FailedNodeID {
		reasons = append(reasons, "checkpoint_state")
	}
	if input.ProfileID != input.Checkpoint.ProfileID || input.TargetID != input.Checkpoint.TargetID {
		reasons = append(reasons, "target_changed")
	}
	if input.DependencyDigest != input.Checkpoint.DependencyDigest {
		reasons = append(reasons, "dependencies_changed")
	}
	if input.PageBindingSignature != input.Checkpoint.PageBindingSignature {
		reasons = append(reasons, "page_binding_changed")
	}
	if riskRank(input.AfterRisk) > riskRank(input.BeforeRisk) {
		reasons = append(reasons, "risk_increased")
	}
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		reasons = append(reasons, "catalog_unavailable")
	} else {
		policies := map[string]sharedrpa.CatalogRepairPolicy{}
		for _, node := range catalog.Nodes {
			policies[node.Type] = node.RepairPolicy
		}
		beforeNodes := map[string]sharedrpa.WorkflowNode{}
		for _, node := range input.Before.Nodes {
			beforeNodes[node.ID] = node
		}
		for _, operation := range input.Patch.Operations {
			update, ok := operation.(*sharedrpa.UpdateNodeOperation)
			if !ok {
				reasons = append(reasons, "graph_or_control_flow_changed")
				continue
			}
			node, exists := beforeNodes[update.NodeID]
			if !exists || !pathsAllowed(policies[node.Type].ResumeSafePaths, update.Set, update.Unset) {
				reasons = append(reasons, "non_resume_safe_path")
			}
		}
	}
	afterNodes := map[string]sharedrpa.WorkflowNode{}
	for _, node := range input.After.Nodes {
		afterNodes[node.ID] = node
	}
	for nodeID, expectedHash := range input.Checkpoint.PredecessorHashes {
		node, ok := afterNodes[nodeID]
		hash, hashErr := sharedrpa.NodeHash(node)
		if !ok || hashErr != nil || hash != expectedHash {
			reasons = append(reasons, "predecessor_changed")
			break
		}
	}
	reasons = uniqueReasons(reasons)
	return ResumeSafety{Safe: len(reasons) == 0, Reasons: reasons}
}

func checkpointDigests(id string, input CheckpointInput) (string, string, error) {
	stateCanonical, err := sharedrpa.CanonicalJSON(struct {
		Variables     map[string]any
		LastOutput    map[string]any
		LastStatus    bool
		LoopState     map[string]any
		ReservedState map[string]any
		CallStack     []string
	}{input.Variables, input.LastOutput, input.LastStatus, input.LoopState, input.ReservedState, input.CallStack})
	if err != nil {
		return "", "", err
	}
	stateHash := sha256.Sum256(stateCanonical)
	stateDigest := hex.EncodeToString(stateHash[:])
	identity := struct {
		ID          string
		Input       CheckpointInput
		StateDigest string
	}{id, input, stateDigest}
	canonical, err := sharedrpa.CanonicalJSON(identity)
	if err != nil {
		return "", "", err
	}
	hash := sha256.Sum256(canonical)
	return hex.EncodeToString(hash[:]), stateDigest, nil
}

func checkpointSummary(entry *checkpoint) CheckpointSummary {
	return CheckpointSummary{
		CheckpointID: entry.id, CheckpointDigest: entry.digest, StateDigest: entry.stateDigest,
		RunID: entry.input.RunID, WorkflowID: entry.input.WorkflowID, ExecutionHash: entry.input.ExecutionHash,
		RunStartHash: entry.input.RunStartHash, ProfileID: entry.input.ProfileID, TargetID: entry.input.TargetID,
		NodeID: entry.input.NodeID, NodeHash: entry.input.NodeHash, PredecessorHashes: cloneStringMap(entry.input.PredecessorHashes),
		DependencyDigest: entry.input.DependencyDigest, PageBindingSignature: entry.input.PageBindingSignature,
		RiskLevel: entry.input.RiskLevel, StepIndex: entry.input.StepIndex, State: entry.state,
		CapturedAt: entry.input.CapturedAt, ExpiresAt: entry.expiresAt,
		CommittedExecutionHash: entry.committedExecutionHash,
	}
}

func checkpointValueBounded(value any, depth int, items *int) bool {
	if depth > checkpointMaxDepth {
		return false
	}
	switch typed := value.(type) {
	case map[string]any:
		*items += len(typed)
		if *items > checkpointMaxItems {
			return false
		}
		for _, child := range typed {
			if !checkpointValueBounded(child, depth+1, items) {
				return false
			}
		}
	case []any:
		*items += len(typed)
		if *items > checkpointMaxItems {
			return false
		}
		for _, child := range typed {
			if !checkpointValueBounded(child, depth+1, items) {
				return false
			}
		}
	}
	return true
}

func cloneCheckpointInput(input CheckpointInput) (CheckpointInput, error) {
	data, err := json.Marshal(input)
	if err != nil {
		return CheckpointInput{}, err
	}
	var result CheckpointInput
	if err := json.Unmarshal(data, &result); err != nil {
		return CheckpointInput{}, err
	}
	return result, nil
}

func cloneAnyMap(input map[string]any) map[string]any {
	if input == nil {
		return map[string]any{}
	}
	data, _ := json.Marshal(input)
	result := map[string]any{}
	_ = json.Unmarshal(data, &result)
	return result
}

func cloneStringMap(input map[string]string) map[string]string {
	result := make(map[string]string, len(input))
	for key, value := range input {
		result[key] = value
	}
	return result
}

func checkpointRandomID(prefix string) (string, error) {
	value := make([]byte, 24)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(value), nil
}

func effectiveRepairTime(value time.Time, now func() time.Time) time.Time {
	value = value.UTC()
	if value.IsZero() {
		return now().UTC()
	}
	return value
}

func riskRank(level authorization.RiskLevel) int {
	switch level {
	case authorization.RiskLow:
		return 1
	case authorization.RiskMedium:
		return 2
	case authorization.RiskHigh:
		return 3
	case authorization.RiskProhibited:
		return 4
	default:
		return 5
	}
}

func validCheckpointRisk(level authorization.RiskLevel) bool {
	return level == authorization.RiskLow || level == authorization.RiskMedium || level == authorization.RiskHigh
}

func uniqueReasons(input []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, reason := range input {
		if !seen[reason] {
			seen[reason] = true
			result = append(result, reason)
		}
	}
	sort.Strings(result)
	return result
}

func (s CheckpointSummary) String() string {
	return fmt.Sprintf("%s/%s (%s)", s.RunID, s.NodeID, s.State)
}

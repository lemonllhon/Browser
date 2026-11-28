package rpaassistant

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"trace-browser/backend/internal/rpa/authorization"
	sharedrpa "trace-browser/shared/rpa"
)

const (
	defaultAdmissionTTL          = 10 * time.Minute
	defaultAdmissionWorkflowMax  = 4
	defaultAdmissionTotalMax     = 32
	defaultAdmissionTombstoneTTL = 10 * time.Minute
	defaultAdmissionTombstoneMax = 128
)

type AdmissionStoreOptions struct {
	Now          func() time.Time
	NewID        func() (string, error)
	TTL          time.Duration
	TombstoneTTL time.Duration
	WorkflowMax  int
	TotalMax     int
	TombstoneMax int
}

type admissionEntry struct {
	draft        AdmissionDraft
	state        AdmissionState
	order        uint64
	terminalAt   time.Time
	revokeReason RevokeReason
	commitCancel context.CancelFunc
	commitDone   chan struct{}
	result       *CommitResult
}

type MemoryAdmissionStore struct {
	mu           sync.Mutex
	now          func() time.Time
	newID        func() (string, error)
	ttl          time.Duration
	tombstoneTTL time.Duration
	workflowMax  int
	totalMax     int
	tombstoneMax int
	order        uint64
	shutdown     bool
	entries      map[string]*admissionEntry
}

func NewMemoryAdmissionStore(options AdmissionStoreOptions) *MemoryAdmissionStore {
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.NewID == nil {
		options.NewID = func() (string, error) {
			value := make([]byte, 24)
			if _, err := rand.Read(value); err != nil {
				return "", err
			}
			return "admission-" + hex.EncodeToString(value), nil
		}
	}
	if options.TTL <= 0 {
		options.TTL = defaultAdmissionTTL
	}
	if options.TombstoneTTL <= 0 {
		options.TombstoneTTL = defaultAdmissionTombstoneTTL
	}
	if options.WorkflowMax <= 0 {
		options.WorkflowMax = defaultAdmissionWorkflowMax
	}
	if options.TotalMax <= 0 {
		options.TotalMax = defaultAdmissionTotalMax
	}
	if options.TombstoneMax <= 0 {
		options.TombstoneMax = defaultAdmissionTombstoneMax
	}
	return &MemoryAdmissionStore{
		now: options.Now, newID: options.NewID, ttl: options.TTL, tombstoneTTL: options.TombstoneTTL,
		workflowMax: options.WorkflowMax, totalMax: options.TotalMax, tombstoneMax: options.TombstoneMax, entries: map[string]*admissionEntry{},
	}
}

func (s *MemoryAdmissionStore) Create(input AdmissionDraft) (PatchAdmission, error) {
	if err := validateAdmissionDraft(input); err != nil {
		return PatchAdmission{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shutdown {
		return PatchAdmission{}, NewError(CodeAdmissionConflict, "Patch admissions are unavailable", false, nil)
	}
	now := s.now().UTC()
	s.sweepLocked(now)
	if len(s.entries) >= s.totalMax+s.tombstoneMax {
		return PatchAdmission{}, NewError(CodeAdmissionConflict, "Patch admission tombstone capacity is full", true, nil)
	}
	if !s.makeCapacityLocked(input.WorkflowID, now) {
		return PatchAdmission{}, NewError(CodeAdmissionConflict, "Patch admission capacity is occupied by in-flight commits", true, nil)
	}
	id, err := s.newID()
	if err != nil {
		return PatchAdmission{}, NewError(CodeAdmissionConflict, "Patch admission ID could not be created", true, err)
	}
	if strings.TrimSpace(id) == "" || s.entries[id] != nil {
		return PatchAdmission{}, NewError(CodeAdmissionConflict, "Patch admission ID is invalid or duplicated", false, nil)
	}
	cloned, err := cloneAdmission(input.PatchAdmission)
	if err != nil {
		return PatchAdmission{}, NewError(CodeAdmissionConflict, "Patch admission could not be isolated", false, err)
	}
	cloned.SchemaVersion = SchemaVersion
	cloned.AdmissionID = id
	cloned.State = AdmissionActive
	cloned.CreatedAt = now
	cloned.ExpiresAt = now.Add(s.ttl)
	input.PatchAdmission = cloned
	s.order++
	s.entries[id] = &admissionEntry{draft: input, state: AdmissionActive, order: s.order}
	return cloneAdmission(cloned)
}

func (s *MemoryAdmissionStore) Commit(ctx context.Context, request CommitRequest) (CommitResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	request.AdmissionID = strings.TrimSpace(request.AdmissionID)
	request.WorkflowID = strings.TrimSpace(request.WorkflowID)
	if request.AdmissionID == "" || request.WorkflowID == "" {
		return CommitResult{}, NewError(CodeInvalidRequest, "Admission and workflow IDs are required", false, nil)
	}
	current, err := cloneDefinition(request.CurrentDefinition)
	if err != nil {
		return CommitResult{}, NewError(CodeInvalidRequest, "Current workflow definition is invalid", false, err)
	}

	s.mu.Lock()
	now := s.now().UTC()
	s.sweepLocked(now)
	entry := s.entries[request.AdmissionID]
	if entry == nil {
		s.mu.Unlock()
		return CommitResult{}, NewError(CodeAdmissionNotFound, "Patch admission was not found", false, nil)
	}
	if entry.draft.WorkflowID != request.WorkflowID {
		s.mu.Unlock()
		return CommitResult{}, NewError(CodeAdmissionConflict, "Patch admission belongs to a different workflow", false, nil)
	}
	if entry.state == AdmissionCommitted && entry.result != nil {
		result, cloneErr := cloneCommitResult(*entry.result)
		s.mu.Unlock()
		return result, cloneErr
	}
	if entry.state == AdmissionCommitting {
		done := entry.commitDone
		s.mu.Unlock()
		select {
		case <-done:
			return s.Commit(ctx, request)
		case <-ctx.Done():
			return CommitResult{}, ctx.Err()
		}
	}
	if stateErr := admissionStateError(entry.state); stateErr != nil {
		s.mu.Unlock()
		return CommitResult{}, stateErr
	}
	entry.state = AdmissionCommitting
	entry.draft.State = AdmissionCommitting
	entry.commitDone = make(chan struct{})
	commitCtx, cancel := context.WithCancel(ctx)
	entry.commitCancel = cancel
	draft, cloneErr := cloneAdmission(entry.draft.PatchAdmission)
	revalidate := entry.draft.Revalidate
	s.mu.Unlock()
	if cloneErr != nil {
		cancel()
		s.finishRejected(request.AdmissionID)
		return CommitResult{}, NewError(CodeAdmissionRejected, "Patch admission could not be isolated for commit", false, cloneErr)
	}

	result, commitErr := revalidate(commitCtx, draft, current)
	if commitErr == nil && (!result.Validation.ApplyEnabled || result.Risk.Level == authorization.RiskProhibited) {
		commitErr = NewError(CodeAdmissionRejected, "Patch revalidation is not apply-eligible", false, nil)
	}
	wasCancelled := errors.Is(commitCtx.Err(), context.Canceled)
	cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	entry = s.entries[request.AdmissionID]
	if entry == nil || entry.state != AdmissionCommitting {
		return CommitResult{}, NewError(CodeAdmissionRejected, "Patch commit lost its admission state", false, nil)
	}
	entry.commitCancel = nil
	commitDone := entry.commitDone
	entry.commitDone = nil
	defer close(commitDone)
	entry.terminalAt = s.now().UTC()
	if commitErr != nil {
		entry.state = AdmissionRejected
		entry.draft.State = AdmissionRejected
		if errors.Is(commitErr, context.Canceled) || wasCancelled {
			return CommitResult{}, NewError(CodeAdmissionRejected, "Patch commit was cancelled during revalidation", false, commitErr)
		}
		return CommitResult{}, commitErr
	}
	result.SchemaVersion = SchemaVersion
	result.AdmissionID = request.AdmissionID
	result.WorkflowID = request.WorkflowID
	result.CommittedAt = entry.terminalAt
	clonedResult, cloneErr := cloneCommitResult(result)
	if cloneErr != nil {
		entry.state = AdmissionRejected
		entry.draft.State = AdmissionRejected
		return CommitResult{}, NewError(CodeAdmissionRejected, "Patch commit result could not be isolated", false, cloneErr)
	}
	entry.state = AdmissionCommitted
	entry.draft.State = AdmissionCommitted
	entry.result = &clonedResult
	return cloneCommitResult(clonedResult)
}

func (s *MemoryAdmissionStore) Revoke(admissionID string, reason RevokeReason) error {
	if s == nil {
		return NewError(CodeAdmissionNotFound, "Patch admission was not found", false, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	s.sweepLocked(now)
	entry := s.entries[strings.TrimSpace(admissionID)]
	if entry == nil {
		return NewError(CodeAdmissionNotFound, "Patch admission was not found", false, nil)
	}
	if entry.state == AdmissionCommitting {
		if reason == RevokeWorkflowClosed || reason == RevokeSessionClosed || reason == RevokeProviderChange || reason == RevokeRequestCancel || reason == RevokeShutdown {
			if entry.commitCancel != nil {
				entry.commitCancel()
			}
			return nil
		}
		return NewError(CodeAdmissionConflict, "Patch admission is committing and cannot be revoked", true, nil)
	}
	if entry.state != AdmissionActive {
		return admissionStateError(entry.state)
	}
	s.revokeLocked(entry, reason, now)
	return nil
}

func (s *MemoryAdmissionStore) Get(admissionID string) (PatchAdmission, error) {
	if s == nil {
		return PatchAdmission{}, NewError(CodeAdmissionNotFound, "Patch admission was not found", false, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked(s.now().UTC())
	entry := s.entries[strings.TrimSpace(admissionID)]
	if entry == nil {
		return PatchAdmission{}, NewError(CodeAdmissionNotFound, "Patch admission was not found", false, nil)
	}
	entry.draft.State = entry.state
	return cloneAdmission(entry.draft.PatchAdmission)
}

func (s *MemoryAdmissionStore) GetCommitted(admissionID string) (CommitResult, error) {
	if s == nil {
		return CommitResult{}, NewError(CodeAdmissionNotFound, "Committed patch result was not found", false, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked(s.now().UTC())
	entry := s.entries[strings.TrimSpace(admissionID)]
	if entry == nil || entry.state != AdmissionCommitted || entry.result == nil {
		if entry != nil {
			return CommitResult{}, admissionStateError(entry.state)
		}
		return CommitResult{}, NewError(CodeAdmissionNotFound, "Committed patch result was not found", false, nil)
	}
	return cloneCommitResult(*entry.result)
}

func (s *MemoryAdmissionStore) Validate(ctx context.Context, request CommitRequest) (CommitResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	current, err := cloneDefinition(request.CurrentDefinition)
	if err != nil {
		return CommitResult{}, NewError(CodeInvalidRequest, "Current workflow definition is invalid", false, err)
	}
	s.mu.Lock()
	s.sweepLocked(s.now().UTC())
	entry := s.entries[strings.TrimSpace(request.AdmissionID)]
	if entry == nil {
		s.mu.Unlock()
		return CommitResult{}, NewError(CodeAdmissionNotFound, "Patch admission was not found", false, nil)
	}
	if entry.draft.WorkflowID != strings.TrimSpace(request.WorkflowID) {
		s.mu.Unlock()
		return CommitResult{}, NewError(CodeAdmissionConflict, "Patch admission belongs to a different workflow", false, nil)
	}
	if stateErr := admissionStateError(entry.state); stateErr != nil {
		s.mu.Unlock()
		return CommitResult{}, stateErr
	}
	draft, cloneErr := cloneAdmission(entry.draft.PatchAdmission)
	revalidate := entry.draft.Revalidate
	s.mu.Unlock()
	if cloneErr != nil {
		return CommitResult{}, NewError(CodeAdmissionRejected, "Patch admission could not be isolated for validation", false, cloneErr)
	}
	return revalidate(ctx, draft, current)
}

func (s *MemoryAdmissionStore) RevokeWorkflow(workflowID string, reason RevokeReason) {
	s.revokeMatching(reason, func(entry *admissionEntry) bool { return entry.draft.WorkflowID == strings.TrimSpace(workflowID) })
}

func (s *MemoryAdmissionStore) RevokeSession(sessionID string, reason RevokeReason) {
	s.revokeMatching(reason, func(entry *admissionEntry) bool { return entry.draft.SessionID == strings.TrimSpace(sessionID) })
}

func (s *MemoryAdmissionStore) RevokeRequest(requestID string, reason RevokeReason) {
	s.revokeMatching(reason, func(entry *admissionEntry) bool { return entry.draft.RequestID == strings.TrimSpace(requestID) })
}

func (s *MemoryAdmissionStore) RevokeAll(reason RevokeReason) {
	s.revokeMatching(reason, func(*admissionEntry) bool { return true })
}

func (s *MemoryAdmissionStore) Shutdown() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.shutdown = true
	now := s.now().UTC()
	for _, entry := range s.entries {
		if entry.state == AdmissionCommitting && entry.commitCancel != nil {
			entry.commitCancel()
		} else if entry.state == AdmissionActive {
			s.revokeLocked(entry, RevokeShutdown, now)
		}
	}
	s.mu.Unlock()
}

func (s *MemoryAdmissionStore) revokeMatching(reason RevokeReason, match func(*admissionEntry) bool) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	s.sweepLocked(now)
	for _, entry := range s.entries {
		if !match(entry) {
			continue
		}
		if entry.state == AdmissionCommitting && entry.commitCancel != nil {
			entry.commitCancel()
		} else if entry.state == AdmissionActive {
			s.revokeLocked(entry, reason, now)
		}
	}
}

func (s *MemoryAdmissionStore) makeCapacityLocked(workflowID string, now time.Time) bool {
	for s.activeWorkflowCountLocked(workflowID) >= s.workflowMax {
		entry := s.oldestActiveLocked(workflowID)
		if entry == nil {
			return false
		}
		s.revokeLocked(entry, RevokeCapacity, now)
	}
	for s.liveCountLocked() >= s.totalMax {
		entry := s.oldestActiveLocked("")
		if entry == nil {
			return false
		}
		s.revokeLocked(entry, RevokeCapacity, now)
	}
	return true
}

func (s *MemoryAdmissionStore) oldestActiveLocked(workflowID string) *admissionEntry {
	items := make([]*admissionEntry, 0, len(s.entries))
	for _, entry := range s.entries {
		if entry.state == AdmissionActive && (workflowID == "" || entry.draft.WorkflowID == workflowID) {
			items = append(items, entry)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].order != items[j].order {
			return items[i].order < items[j].order
		}
		return items[i].draft.AdmissionID < items[j].draft.AdmissionID
	})
	if len(items) == 0 {
		return nil
	}
	return items[0]
}

func (s *MemoryAdmissionStore) activeWorkflowCountLocked(workflowID string) int {
	count := 0
	for _, entry := range s.entries {
		if entry.draft.WorkflowID == workflowID && (entry.state == AdmissionActive || entry.state == AdmissionCommitting) {
			count++
		}
	}
	return count
}

func (s *MemoryAdmissionStore) liveCountLocked() int {
	count := 0
	for _, entry := range s.entries {
		if entry.state == AdmissionActive || entry.state == AdmissionCommitting {
			count++
		}
	}
	return count
}

func (s *MemoryAdmissionStore) sweepLocked(now time.Time) {
	for id, entry := range s.entries {
		if entry.state == AdmissionActive && !entry.draft.ExpiresAt.After(now) {
			entry.state = AdmissionExpired
			entry.draft.State = AdmissionExpired
			entry.terminalAt = now
		}
		if entry.state != AdmissionActive && entry.state != AdmissionCommitting && !entry.terminalAt.IsZero() && now.Sub(entry.terminalAt) >= s.tombstoneTTL {
			delete(s.entries, id)
		}
	}
}

func (s *MemoryAdmissionStore) revokeLocked(entry *admissionEntry, reason RevokeReason, now time.Time) {
	entry.state = AdmissionRevoked
	entry.draft.State = AdmissionRevoked
	entry.revokeReason = reason
	entry.terminalAt = now
}

func (s *MemoryAdmissionStore) finishRejected(admissionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry := s.entries[admissionID]; entry != nil && entry.state == AdmissionCommitting {
		entry.state = AdmissionRejected
		entry.draft.State = AdmissionRejected
		entry.terminalAt = s.now().UTC()
		entry.commitCancel = nil
		if entry.commitDone != nil {
			close(entry.commitDone)
			entry.commitDone = nil
		}
	}
}

func admissionStateError(state AdmissionState) error {
	switch state {
	case AdmissionActive:
		return nil
	case AdmissionExpired:
		return NewError(CodeAdmissionExpired, "Patch admission expired", false, nil)
	case AdmissionRevoked:
		return NewError(CodeAdmissionRevoked, "Patch admission was revoked", false, nil)
	case AdmissionCommitted:
		return NewError(CodeAdmissionConsumed, "Patch admission was already committed", false, nil)
	case AdmissionRejected:
		return NewError(CodeAdmissionRejected, "Patch admission was rejected", false, nil)
	default:
		return NewError(CodeAdmissionConflict, "Patch admission is already committing", true, nil)
	}
}

func workflowPatchRequiresPageContext(patch sharedrpa.WorkflowPatch) bool {
	return len(patch.ElementAssignments) > 0 || len(patch.ReferencedElementRefs) > 0
}

func validateAdmissionDraft(draft AdmissionDraft) error {
	if draft.Revalidate == nil || strings.TrimSpace(draft.SessionID) == "" || strings.TrimSpace(draft.RequestID) == "" || strings.TrimSpace(draft.WorkflowID) == "" {
		return NewError(CodeInvalidRequest, "Patch admission scope and revalidator are required", false, nil)
	}
	contextScoped := strings.TrimSpace(draft.SnapshotID) != "" && strings.TrimSpace(draft.TargetID) != "" && strings.TrimSpace(draft.ProfileID) != ""
	contextFreePatch := strings.TrimSpace(draft.SnapshotID) == "" && strings.TrimSpace(draft.TargetID) == "" && !workflowPatchRequiresPageContext(draft.Patch)
	if strings.TrimSpace(draft.BaseDefinitionHash) == "" || strings.TrimSpace(draft.DefinitionHash) == "" || strings.TrimSpace(draft.ExecutionHash) == "" || (!contextScoped && !contextFreePatch) {
		return NewError(CodeInvalidRequest, "Patch admission hashes and required page context are missing", false, nil)
	}
	if !draft.Preview.ApplyEnabled || !draft.Preview.Validation.ApplyEnabled {
		return NewError(CodePatchValidation, "Only apply-eligible patches can be admitted", false, nil)
	}
	return nil
}

func cloneAdmission(input PatchAdmission) (PatchAdmission, error) {
	data, err := json.Marshal(input)
	if err != nil {
		return PatchAdmission{}, err
	}
	var output PatchAdmission
	if err := json.Unmarshal(data, &output); err != nil {
		return PatchAdmission{}, err
	}
	patchData, err := json.Marshal(input.Patch)
	if err != nil {
		return PatchAdmission{}, err
	}
	if err := json.Unmarshal(patchData, &output.Patch); err != nil {
		return PatchAdmission{}, err
	}
	output.BaseDefinition, err = cloneDefinition(input.BaseDefinition)
	if err != nil {
		return PatchAdmission{}, err
	}
	output.PreviewDefinition, err = cloneDefinition(input.PreviewDefinition)
	if err != nil {
		return PatchAdmission{}, err
	}
	bindingsData, err := json.Marshal(input.Bindings)
	if err != nil {
		return PatchAdmission{}, err
	}
	if err := json.Unmarshal(bindingsData, &output.Bindings); err != nil {
		return PatchAdmission{}, err
	}
	output.SnapshotURL = input.SnapshotURL
	output.ProfileID = input.ProfileID
	output.TargetID = input.TargetID
	output.PatchPlacement = input.PatchPlacement
	output.SelectedNodeIDs = append([]string(nil), input.SelectedNodeIDs...)
	return output, nil
}

func cloneAnyMap(input map[string]any) (map[string]any, error) {
	data, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	output := map[string]any{}
	if err := json.Unmarshal(data, &output); err != nil {
		return nil, err
	}
	return output, nil
}

func cloneDefinition(input sharedrpa.WorkflowDefinition) (sharedrpa.WorkflowDefinition, error) {
	data, err := json.Marshal(input)
	if err != nil {
		return sharedrpa.WorkflowDefinition{}, err
	}
	var output sharedrpa.WorkflowDefinition
	if err := json.Unmarshal(data, &output); err != nil {
		return sharedrpa.WorkflowDefinition{}, err
	}
	return output, nil
}

func cloneCommitResult(input CommitResult) (CommitResult, error) {
	data, err := json.Marshal(input)
	if err != nil {
		return CommitResult{}, err
	}
	var output CommitResult
	if err := json.Unmarshal(data, &output); err != nil {
		return CommitResult{}, err
	}
	return output, nil
}

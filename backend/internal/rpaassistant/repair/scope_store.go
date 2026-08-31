package repair

import (
	"encoding/json"
	"strings"
	"sync"
	"time"
)

type IssuedScope struct {
	SessionID  string
	Scope      RepairScope
	Evidence   SanitizedEvidence
	SnapshotID string
	ProfileID  string
	TargetID   string
	Checkpoint *CheckpointSummary
}

func (r *ScopeRegistry) RevokeSession(sessionID string) []string {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	checkpointIDs := []string{}
	for id, entry := range r.entries {
		if entry.SessionID == strings.TrimSpace(sessionID) {
			if entry.Checkpoint != nil {
				checkpointIDs = append(checkpointIDs, entry.Checkpoint.CheckpointID)
			}
			delete(r.entries, id)
		}
	}
	return checkpointIDs
}

type ScopeRegistry struct {
	mu      sync.Mutex
	now     func() time.Time
	closed  bool
	entries map[string]IssuedScope
}

func NewScopeRegistry(now func() time.Time) *ScopeRegistry {
	if now == nil {
		now = time.Now
	}
	return &ScopeRegistry{now: now, entries: map[string]IssuedScope{}}
}

func (r *ScopeRegistry) Put(input IssuedScope) error {
	if r == nil || input.Scope.ScopeID == "" || input.Scope.Digest == "" || input.Scope.EvidenceDigest == "" {
		return &Error{Code: CodeInvalidFailure, Message: "Issued repair scope is incomplete"}
	}
	copy, err := cloneIssuedScope(input)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked(r.now().UTC())
	if r.closed {
		return &Error{Code: CodeScopeStale, Message: "Repair scope registry is shut down"}
	}
	r.entries[input.Scope.ScopeID] = copy
	return nil
}

func (r *ScopeRegistry) Get(scopeID, digest string) (IssuedScope, error) {
	if r == nil {
		return IssuedScope{}, &Error{Code: CodeScopeStale, Message: "Repair scope registry is unavailable"}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked(r.now().UTC())
	entry, ok := r.entries[strings.TrimSpace(scopeID)]
	if !ok || entry.Scope.Digest != strings.TrimSpace(digest) {
		return IssuedScope{}, &Error{Code: CodeScopeStale, Message: "Repair scope is stale or mismatched"}
	}
	return cloneIssuedScope(entry)
}

func (r *ScopeRegistry) Revoke(scopeID string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	delete(r.entries, strings.TrimSpace(scopeID))
	r.mu.Unlock()
}

func (r *ScopeRegistry) Shutdown() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.closed = true
	r.entries = map[string]IssuedScope{}
	r.mu.Unlock()
}

func (r *ScopeRegistry) expireLocked(now time.Time) {
	for id, entry := range r.entries {
		if !now.Before(entry.Scope.ExpiresAt) {
			delete(r.entries, id)
		}
	}
}

func cloneIssuedScope(input IssuedScope) (IssuedScope, error) {
	data, err := json.Marshal(input)
	if err != nil {
		return IssuedScope{}, err
	}
	var output IssuedScope
	if err := json.Unmarshal(data, &output); err != nil {
		return IssuedScope{}, err
	}
	return output, nil
}

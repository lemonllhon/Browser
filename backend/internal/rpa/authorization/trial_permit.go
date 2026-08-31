package authorization

import (
	cryptorand "crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"sync"
	"time"

	sharedrpa "trace-browser/shared/rpa"
)

const (
	TrialPermitTTL                        = 5 * time.Minute
	defaultMaxPreflightEntries            = 128
	defaultMaxPermitEntries               = 128
	defaultMaxAuthorizationEntryBytes     = 8 << 20
	defaultMaxAuthorizationCanonicalBytes = 32 << 20
)

type Clock interface {
	Now() time.Time
}

type IDSource interface {
	NewID(prefix string) (string, error)
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

type cryptoIDSource struct{}

func (cryptoIDSource) NewID(prefix string) (string, error) {
	value := make([]byte, 24)
	if _, err := cryptorand.Read(value); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(value), nil
}

type PermitOption func(*permitOptions)

type permitOptions struct {
	clock             Clock
	ids               IDSource
	ttl               time.Duration
	maxPreflights     int
	maxPermits        int
	maxEntryBytes     int
	maxCanonicalBytes int
}

func WithPermitClock(clock Clock) PermitOption {
	return func(options *permitOptions) { options.clock = clock }
}

func WithPermitIDSource(ids IDSource) PermitOption {
	return func(options *permitOptions) { options.ids = ids }
}

func WithPermitTTL(ttl time.Duration) PermitOption {
	return func(options *permitOptions) { options.ttl = ttl }
}

func withPermitLimits(maxPreflights, maxPermits, maxEntryBytes, maxCanonicalBytes int) PermitOption {
	return func(options *permitOptions) {
		options.maxPreflights = maxPreflights
		options.maxPermits = maxPermits
		options.maxEntryBytes = maxEntryBytes
		options.maxCanonicalBytes = maxCanonicalBytes
	}
}

type permitState string

const (
	stateActive   permitState = "active"
	stateIssued   permitState = "issued"
	stateConsumed permitState = "consumed"
	stateRevoked  permitState = "revoked"
	stateExpired  permitState = "expired"
)

type PreflightResult struct {
	PreflightID              string                  `json:"preflightId"`
	WorkflowID               string                  `json:"workflowId"`
	ExecutionHash            string                  `json:"executionHash"`
	RunStartHash             string                  `json:"runStartHash"`
	RiskLevel                RiskLevel               `json:"riskLevel"`
	Findings                 []RiskFinding           `json:"findings"`
	ActionIDs                []string                `json:"actionIds"`
	Reachable                ReachableRiskProjection `json:"reachable"`
	ProfileID                string                  `json:"profileId"`
	TargetID                 string                  `json:"targetId"`
	TargetOrigin             string                  `json:"targetOrigin"`
	Mode                     InteractiveRunMode      `json:"mode"`
	StartNodeID              string                  `json:"startNodeId"`
	BindingDigest            string                  `json:"bindingDigest"`
	DependencySnapshotDigest string                  `json:"dependencySnapshotDigest"`
	ExpiresAt                time.Time               `json:"expiresAt"`
}

type TrialPermit struct {
	PermitID      string    `json:"permitId"`
	PreflightID   string    `json:"preflightId"`
	WorkflowID    string    `json:"workflowId"`
	ExecutionHash string    `json:"executionHash"`
	RunStartHash  string    `json:"runStartHash"`
	IssuedAt      time.Time `json:"issuedAt"`
	ExpiresAt     time.Time `json:"expiresAt"`
}

type preflightEntry struct {
	result         PreflightResult
	snapshot       RunStartSnapshot
	assessment     RiskAssessment
	state          permitState
	permitID       string
	canonicalBytes int
}

type permitEntry struct {
	permit            TrialPermit
	state             permitState
	runID             string
	profileID         string
	mode              InteractiveRunMode
	startNodeID       string
	targetID          string
	targetOrigin      string
	bindingDigest     string
	dependencyDigest  string
	riskActionIDs     []string
	riskEffectsDigest string
	canonicalBytes    int
}

type TrialPermitService struct {
	mu                sync.Mutex
	clock             Clock
	ids               IDSource
	ttl               time.Duration
	maxPreflights     int
	maxPermits        int
	maxEntryBytes     int
	maxCanonicalBytes int
	canonicalBytes    int
	closed            bool
	preflights        map[string]*preflightEntry
	permits           map[string]*permitEntry
}

func NewTrialPermitService(options ...PermitOption) *TrialPermitService {
	settings := permitOptions{
		clock: realClock{}, ids: cryptoIDSource{}, ttl: TrialPermitTTL,
		maxPreflights: defaultMaxPreflightEntries, maxPermits: defaultMaxPermitEntries,
		maxEntryBytes: defaultMaxAuthorizationEntryBytes, maxCanonicalBytes: defaultMaxAuthorizationCanonicalBytes,
	}
	for _, option := range options {
		option(&settings)
	}
	if settings.clock == nil {
		settings.clock = realClock{}
	}
	if settings.ids == nil {
		settings.ids = cryptoIDSource{}
	}
	if settings.ttl <= 0 {
		settings.ttl = TrialPermitTTL
	}
	if settings.maxPreflights <= 0 {
		settings.maxPreflights = defaultMaxPreflightEntries
	}
	if settings.maxPermits <= 0 {
		settings.maxPermits = defaultMaxPermitEntries
	}
	if settings.maxEntryBytes <= 0 {
		settings.maxEntryBytes = defaultMaxAuthorizationEntryBytes
	}
	if settings.maxCanonicalBytes <= 0 {
		settings.maxCanonicalBytes = defaultMaxAuthorizationCanonicalBytes
	}
	return &TrialPermitService{
		clock: settings.clock, ids: settings.ids, ttl: settings.ttl,
		maxPreflights: settings.maxPreflights, maxPermits: settings.maxPermits,
		maxEntryBytes: settings.maxEntryBytes, maxCanonicalBytes: settings.maxCanonicalBytes,
		preflights: map[string]*preflightEntry{}, permits: map[string]*permitEntry{},
	}
}

func (s *TrialPermitService) Preflight(snapshot RunStartSnapshot, assessment RiskAssessment) (PreflightResult, error) {
	if s == nil {
		return PreflightResult{}, newError(CodeAuthorizationShutdown, "authorization service is unavailable", true, nil)
	}
	id, err := s.ids.NewID("preflight-")
	if err != nil {
		return PreflightResult{}, fmt.Errorf("create preflight ID: %w", err)
	}
	runStartHash, err := RunStartHash(snapshot)
	if err != nil {
		return PreflightResult{}, err
	}
	now := s.clock.Now().UTC()
	result := PreflightResult{
		PreflightID: id, WorkflowID: snapshot.WorkflowID, ExecutionHash: snapshot.ExecutionHash,
		RunStartHash: runStartHash, RiskLevel: assessment.Level,
		Findings: append([]RiskFinding(nil), assessment.Findings...), ActionIDs: append([]string(nil), assessment.ActionIDs...),
		Reachable: snapshot.Reachable, ProfileID: snapshot.ProfileID, TargetID: snapshot.TargetID,
		TargetOrigin: snapshot.TargetOrigin, Mode: snapshot.Mode, StartNodeID: snapshot.StartNodeID,
		BindingDigest: snapshot.BindingVerificationDigest, DependencySnapshotDigest: snapshot.DependencySnapshotDigest,
		ExpiresAt: now.Add(s.ttl),
	}
	canonicalBytes := 0
	if assessment.Level == RiskHigh {
		canonicalBytes, err = preflightCanonicalBytes(snapshot, assessment)
		if err != nil {
			return PreflightResult{}, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanupLocked(now)
	if s.closed {
		return PreflightResult{}, newError(CodeAuthorizationShutdown, "authorization service is shut down", true, nil)
	}
	if assessment.Level != RiskHigh {
		return result, nil
	}
	if err := s.ensureCapacityLocked("preflight", canonicalBytes); err != nil {
		return PreflightResult{}, err
	}
	s.preflights[id] = &preflightEntry{result: result, snapshot: snapshot, assessment: assessment, state: stateActive, canonicalBytes: canonicalBytes}
	s.canonicalBytes += canonicalBytes
	return result, nil
}

func (s *TrialPermitService) SnapshotForIssue(preflightID string) (RunStartSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now().UTC()
	s.cleanupLocked(now)
	entry, err := s.requirePreflightLocked(preflightID, now)
	if err != nil {
		return RunStartSnapshot{}, err
	}
	if entry.state != stateActive {
		return RunStartSnapshot{}, preflightStateError(entry.state)
	}
	return entry.snapshot, nil
}

func (s *TrialPermitService) Issue(preflightID string, freshSnapshot RunStartSnapshot, freshAssessment RiskAssessment) (TrialPermit, error) {
	if freshAssessment.Level == RiskProhibited {
		return TrialPermit{}, newError(CodePolicyProhibited, "prohibited actions cannot receive a trial permit", false, nil)
	}
	if freshAssessment.Level != RiskHigh {
		return TrialPermit{}, invalidRun("trial permits are issued only for high-risk runs")
	}
	freshHash, err := RunStartHash(freshSnapshot)
	if err != nil {
		return TrialPermit{}, err
	}
	effectsDigest, err := riskEffectsDigest(freshAssessment)
	if err != nil {
		return TrialPermit{}, err
	}
	permitID, err := s.ids.NewID("permit-")
	if err != nil {
		return TrialPermit{}, fmt.Errorf("create trial permit ID: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now().UTC()
	s.cleanupLocked(now)
	entry, err := s.requirePreflightLocked(preflightID, now)
	if err != nil {
		return TrialPermit{}, err
	}
	if entry.state != stateActive {
		return TrialPermit{}, preflightStateError(entry.state)
	}
	if !preflightMatches(entry, freshSnapshot, freshHash, freshAssessment) {
		return TrialPermit{}, newError(CodeTrialPermitMismatch, "preflight no longer matches the execution snapshot", true, nil)
	}
	permit := TrialPermit{
		PermitID: permitID, PreflightID: preflightID, WorkflowID: freshSnapshot.WorkflowID,
		ExecutionHash: freshSnapshot.ExecutionHash, RunStartHash: freshHash,
		IssuedAt: now, ExpiresAt: now.Add(s.ttl),
	}
	permitRecord := &permitEntry{
		permit: permit, state: stateIssued, runID: freshSnapshot.RunID, profileID: freshSnapshot.ProfileID,
		mode: freshSnapshot.Mode, startNodeID: freshSnapshot.StartNodeID,
		targetID: freshSnapshot.TargetID, targetOrigin: freshSnapshot.TargetOrigin,
		bindingDigest: freshSnapshot.BindingVerificationDigest, dependencyDigest: freshSnapshot.DependencySnapshotDigest,
		riskActionIDs: append([]string(nil), freshAssessment.ActionIDs...), riskEffectsDigest: effectsDigest,
	}
	permitRecord.canonicalBytes, err = permitCanonicalBytes(permitRecord)
	if err != nil {
		return TrialPermit{}, err
	}
	if err := s.ensureCapacityLocked("permit", permitRecord.canonicalBytes); err != nil {
		return TrialPermit{}, err
	}
	s.permits[permitID] = permitRecord
	s.canonicalBytes += permitRecord.canonicalBytes
	entry.state = stateIssued
	entry.permitID = permitID
	return permit, nil
}

func (s *TrialPermitService) Consume(permitID string, snapshot RunStartSnapshot, assessment RiskAssessment) error {
	if assessment.Level == RiskProhibited {
		return newError(CodePolicyProhibited, "prohibited actions cannot execute", false, nil)
	}
	if assessment.Level != RiskHigh {
		return nil
	}
	runStartHash, err := RunStartHash(snapshot)
	if err != nil {
		return err
	}
	effectsDigest, err := riskEffectsDigest(assessment)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now().UTC()
	s.cleanupLocked(now)
	if s.closed {
		return newError(CodeAuthorizationShutdown, "authorization service is shut down", true, nil)
	}
	entry, ok := s.permits[permitID]
	if !ok {
		return newError(CodeRiskApprovalRequired, "high-risk run requires a matching trial permit", false, nil)
	}
	s.expirePermitLocked(entry, now)
	if entry.state != stateIssued {
		return permitStateError(entry.state)
	}
	if !permitMatches(entry, snapshot, runStartHash, assessment.ActionIDs, effectsDigest) {
		return newError(CodeTrialPermitMismatch, "trial permit does not match the execution snapshot", true, nil)
	}
	entry.state = stateConsumed
	if preflight := s.preflights[entry.permit.PreflightID]; preflight != nil {
		preflight.state = stateConsumed
	}
	return nil
}

func (s *TrialPermitService) Validate(permitID string, snapshot RunStartSnapshot, assessment RiskAssessment) error {
	if assessment.Level == RiskProhibited {
		return newError(CodePolicyProhibited, "prohibited actions cannot execute", false, nil)
	}
	if assessment.Level != RiskHigh {
		return nil
	}
	runStartHash, err := RunStartHash(snapshot)
	if err != nil {
		return err
	}
	effectsDigest, err := riskEffectsDigest(assessment)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now().UTC()
	s.cleanupLocked(now)
	entry := s.permits[permitID]
	if entry == nil {
		return newError(CodeRiskApprovalRequired, "high-risk run requires a matching trial permit", false, nil)
	}
	s.expirePermitLocked(entry, now)
	if entry.state != stateIssued {
		return permitStateError(entry.state)
	}
	if !permitMatches(entry, snapshot, runStartHash, assessment.ActionIDs, effectsDigest) {
		return newError(CodeTrialPermitMismatch, "trial permit does not match the execution snapshot", true, nil)
	}
	return nil
}

func (s *TrialPermitService) consumeBound(permitID, runStartHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now().UTC()
	s.cleanupLocked(now)
	entry := s.permits[permitID]
	if entry == nil {
		return newError(CodeRiskApprovalRequired, "high-risk repair resume requires a matching trial permit", false, nil)
	}
	s.expirePermitLocked(entry, now)
	if entry.state != stateIssued {
		return permitStateError(entry.state)
	}
	if entry.permit.RunStartHash != runStartHash {
		return newError(CodeTrialPermitMismatch, "trial permit does not match repair resume state", true, nil)
	}
	entry.state = stateConsumed
	if preflight := s.preflights[entry.permit.PreflightID]; preflight != nil {
		preflight.state = stateConsumed
	}
	return nil
}

func (s *TrialPermitService) Revoke(permitID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now().UTC()
	s.cleanupLocked(now)
	if s.closed {
		return newError(CodeAuthorizationShutdown, "authorization service is shut down", true, nil)
	}
	entry, ok := s.permits[permitID]
	if !ok {
		return newError(CodeTrialPermitMismatch, "trial permit does not exist", false, nil)
	}
	s.expirePermitLocked(entry, now)
	if entry.state != stateIssued {
		return permitStateError(entry.state)
	}
	entry.state = stateRevoked
	if preflight := s.preflights[entry.permit.PreflightID]; preflight != nil {
		preflight.state = stateRevoked
	}
	return nil
}

func (s *TrialPermitService) Shutdown() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.closed = true
	for _, entry := range s.preflights {
		if entry.state == stateActive || entry.state == stateIssued {
			entry.state = stateRevoked
		}
	}
	for _, entry := range s.permits {
		if entry.state == stateIssued {
			entry.state = stateRevoked
		}
	}
	s.mu.Unlock()
}

func (s *TrialPermitService) requirePreflightLocked(id string, now time.Time) (*preflightEntry, error) {
	if s.closed {
		return nil, newError(CodeAuthorizationShutdown, "authorization service is shut down", true, nil)
	}
	entry, ok := s.preflights[id]
	if !ok {
		return nil, newError(CodeTrialPermitMismatch, "preflight does not exist", false, nil)
	}
	if (entry.state == stateActive || entry.state == stateIssued) && !now.Before(entry.result.ExpiresAt) {
		entry.state = stateExpired
	}
	return entry, nil
}

func (s *TrialPermitService) expirePermitLocked(entry *permitEntry, now time.Time) {
	if entry != nil && entry.state == stateIssued && !now.Before(entry.permit.ExpiresAt) {
		entry.state = stateExpired
		if preflight := s.preflights[entry.permit.PreflightID]; preflight != nil && preflight.state == stateIssued {
			preflight.state = stateExpired
		}
	}
}

func (s *TrialPermitService) cleanupLocked(now time.Time) {
	for id, entry := range s.preflights {
		if (entry.state == stateActive || entry.state == stateIssued) && !now.Before(entry.result.ExpiresAt) {
			entry.state = stateExpired
		}
		if !now.Before(entry.result.ExpiresAt.Add(s.ttl)) {
			permit := s.permits[entry.permitID]
			if permit == nil || !now.Before(permit.permit.ExpiresAt.Add(s.ttl)) {
				s.removeAuthorizationUnitLocked(id)
			}
		}
	}
	for id, entry := range s.permits {
		s.expirePermitLocked(entry, now)
		if _, ok := s.permits[id]; ok && s.preflights[entry.permit.PreflightID] == nil && !now.Before(entry.permit.ExpiresAt.Add(s.ttl)) {
			s.canonicalBytes -= entry.canonicalBytes
			delete(s.permits, id)
		}
	}
}

func (s *TrialPermitService) ensureCapacityLocked(kind string, entryBytes int) error {
	if entryBytes <= 0 || entryBytes > s.maxEntryBytes {
		return newError(CodeAuthorizationCapacity, "authorization entry exceeds canonical byte limit", false, nil)
	}
	for !s.capacityAvailableLocked(kind, entryBytes) {
		candidates := s.terminalPreflightsLocked()
		if len(candidates) == 0 {
			return newError(CodeAuthorizationCapacity, "authorization service capacity is exhausted", true, nil)
		}
		s.removeAuthorizationUnitLocked(candidates[0].id)
	}
	return nil
}

func (s *TrialPermitService) capacityAvailableLocked(kind string, entryBytes int) bool {
	if kind == "preflight" && len(s.preflights) >= s.maxPreflights {
		return false
	}
	if kind == "permit" && len(s.permits) >= s.maxPermits {
		return false
	}
	return s.canonicalBytes+entryBytes <= s.maxCanonicalBytes
}

type terminalPreflight struct {
	id        string
	expiresAt time.Time
}

func (s *TrialPermitService) terminalPreflightsLocked() []terminalPreflight {
	candidates := []terminalPreflight{}
	for id, entry := range s.preflights {
		if entry.state == stateActive || entry.state == stateIssued {
			continue
		}
		if permit := s.permits[entry.permitID]; permit != nil && permit.state == stateIssued {
			continue
		}
		expiresAt := entry.result.ExpiresAt
		if permit := s.permits[entry.permitID]; permit != nil && permit.permit.ExpiresAt.After(expiresAt) {
			expiresAt = permit.permit.ExpiresAt
		}
		candidates = append(candidates, terminalPreflight{id: id, expiresAt: expiresAt})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if !candidates[i].expiresAt.Equal(candidates[j].expiresAt) {
			return candidates[i].expiresAt.Before(candidates[j].expiresAt)
		}
		return candidates[i].id < candidates[j].id
	})
	return candidates
}

func (s *TrialPermitService) removeAuthorizationUnitLocked(preflightID string) {
	entry := s.preflights[preflightID]
	if entry == nil {
		return
	}
	s.canonicalBytes -= entry.canonicalBytes
	delete(s.preflights, preflightID)
	if permit := s.permits[entry.permitID]; permit != nil {
		s.canonicalBytes -= permit.canonicalBytes
		delete(s.permits, entry.permitID)
	}
	if s.canonicalBytes < 0 {
		s.canonicalBytes = 0
	}
}

func preflightCanonicalBytes(snapshot RunStartSnapshot, assessment RiskAssessment) (int, error) {
	canonical, err := sharedrpa.CanonicalJSON(struct {
		Snapshot   RunStartSnapshot
		Assessment RiskAssessment
	}{snapshot, assessment})
	if err != nil {
		return 0, fmt.Errorf("canonicalize trial preflight: %w", err)
	}
	return len(canonical), nil
}

func permitCanonicalBytes(entry *permitEntry) (int, error) {
	canonical, err := sharedrpa.CanonicalJSON(struct {
		Permit            TrialPermit
		RunID             string
		ProfileID         string
		Mode              InteractiveRunMode
		StartNodeID       string
		TargetID          string
		TargetOrigin      string
		BindingDigest     string
		DependencyDigest  string
		RiskActionIDs     []string
		RiskEffectsDigest string
	}{
		entry.permit, entry.runID, entry.profileID, entry.mode, entry.startNodeID,
		entry.targetID, entry.targetOrigin, entry.bindingDigest, entry.dependencyDigest,
		entry.riskActionIDs, entry.riskEffectsDigest,
	})
	if err != nil {
		return 0, fmt.Errorf("canonicalize trial permit: %w", err)
	}
	return len(canonical), nil
}

func preflightMatches(entry *preflightEntry, snapshot RunStartSnapshot, runStartHash string, assessment RiskAssessment) bool {
	return entry.result.ExecutionHash == snapshot.ExecutionHash &&
		entry.result.RunStartHash == runStartHash &&
		entry.result.BindingDigest == snapshot.BindingVerificationDigest &&
		entry.result.DependencySnapshotDigest == snapshot.DependencySnapshotDigest &&
		equalStrings(entry.result.ActionIDs, assessment.ActionIDs) &&
		entry.result.RiskLevel == assessment.Level
}

func permitMatches(entry *permitEntry, snapshot RunStartSnapshot, runStartHash string, actionIDs []string, effectsDigest string) bool {
	return entry.permit.WorkflowID == snapshot.WorkflowID && entry.permit.ExecutionHash == snapshot.ExecutionHash &&
		entry.permit.RunStartHash == runStartHash && entry.runID == snapshot.RunID && entry.profileID == snapshot.ProfileID &&
		entry.mode == snapshot.Mode && entry.startNodeID == snapshot.StartNodeID && entry.targetID == snapshot.TargetID &&
		entry.targetOrigin == snapshot.TargetOrigin && entry.bindingDigest == snapshot.BindingVerificationDigest &&
		entry.dependencyDigest == snapshot.DependencySnapshotDigest && equalStrings(entry.riskActionIDs, actionIDs) &&
		entry.riskEffectsDigest == effectsDigest
}

func riskEffectsDigest(assessment RiskAssessment) (string, error) {
	effects := make([]struct {
		ActionID string
		Risk     RiskLevel
		Effect   string
	}, 0, len(assessment.Findings))
	for _, finding := range assessment.Findings {
		effects = append(effects, struct {
			ActionID string
			Risk     RiskLevel
			Effect   string
		}{finding.ActionID, finding.Risk, finding.Effect})
	}
	sort.Slice(effects, func(i, j int) bool { return effects[i].ActionID < effects[j].ActionID })
	return hashCanonical(effects)
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func preflightStateError(state permitState) error {
	switch state {
	case stateIssued, stateConsumed:
		return newError(CodePreflightConsumed, "preflight has already issued or consumed a permit", false, nil)
	case stateRevoked:
		return newError(CodePreflightRevoked, "preflight was revoked", false, nil)
	case stateExpired:
		return newError(CodePreflightExpired, "preflight expired", true, nil)
	default:
		return newError(CodeTrialPermitMismatch, "preflight state is invalid", false, nil)
	}
}

func permitStateError(state permitState) error {
	switch state {
	case stateConsumed:
		return newError(CodeTrialPermitConsumed, "trial permit has already been consumed", false, nil)
	case stateRevoked:
		return newError(CodeTrialPermitRevoked, "trial permit was revoked", false, nil)
	case stateExpired:
		return newError(CodeTrialPermitExpired, "trial permit expired", true, nil)
	default:
		return newError(CodeTrialPermitMismatch, "trial permit state is invalid", false, nil)
	}
}

package grounding

import (
	"crypto/rand"
	"encoding/hex"
	"sort"
	"strings"
	"sync"
	"time"
)

type StoreOptions struct {
	Clock        Clock
	IDGenerator  IDGenerator
	SnapshotTTL  time.Duration
	UserPickTTL  time.Duration
	ProfileLimit int
	TotalLimit   int
}

type snapshotEntry struct {
	snapshot PageContextSnapshot
	expires  time.Time
	used     uint64
}

type userPickEntry struct {
	observation      UserPickObservation
	expires          time.Time
	used             uint64
	claimed          bool
	claimedCandidate string
}

type SnapshotStore struct {
	mu            sync.Mutex
	clock         Clock
	idGenerator   IDGenerator
	snapshotTTL   time.Duration
	userPickTTL   time.Duration
	profileLimit  int
	totalLimit    int
	sequence      uint64
	snapshots     map[string]snapshotEntry
	userPicks     map[string]userPickEntry
	revoked       map[string]ErrorCode
	consumedPicks map[string]struct{}
	shutdown      bool
}

func NewSnapshotStore(options StoreOptions) *SnapshotStore {
	if options.Clock == nil {
		options.Clock = realClock{}
	}
	if options.IDGenerator == nil {
		options.IDGenerator = randomID
	}
	if options.SnapshotTTL <= 0 {
		options.SnapshotTTL = DefaultSnapshotTTL
	}
	if options.UserPickTTL <= 0 {
		options.UserPickTTL = DefaultUserPickTTL
	}
	if options.ProfileLimit <= 0 {
		options.ProfileLimit = DefaultProfileLimit
	}
	if options.TotalLimit <= 0 {
		options.TotalLimit = DefaultTotalLimit
	}
	return &SnapshotStore{
		clock: options.Clock, idGenerator: options.IDGenerator,
		snapshotTTL: options.SnapshotTTL, userPickTTL: options.UserPickTTL,
		profileLimit: options.ProfileLimit, totalLimit: options.TotalLimit,
		snapshots: make(map[string]snapshotEntry), userPicks: make(map[string]userPickEntry),
		revoked: make(map[string]ErrorCode), consumedPicks: make(map[string]struct{}),
	}
}

func randomID(prefix string) (string, error) {
	bytes := make([]byte, 18)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return prefix + "_" + hex.EncodeToString(bytes), nil
}

func (s *SnapshotStore) NewID(prefix string) (string, error) {
	if s == nil {
		return "", newError(CodeSnapshotRevoked, "snapshot store is unavailable", true, nil)
	}
	return s.idGenerator(prefix)
}

func (s *SnapshotStore) Put(snapshot PageContextSnapshot) error {
	if s == nil {
		return newError(CodeSnapshotRevoked, "snapshot store is unavailable", true, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shutdown {
		return newError(CodeSnapshotRevoked, "snapshot store is shut down", true, nil)
	}
	s.purgeExpiredLocked()
	s.sequence++
	s.snapshots[snapshot.SnapshotID] = snapshotEntry{snapshot: cloneSnapshot(snapshot), expires: s.clock.Now().Add(s.snapshotTTL), used: s.sequence}
	delete(s.revoked, snapshot.SnapshotID)
	s.enforceLimitsLocked(snapshot.ProfileID, snapshot.SnapshotID)
	return nil
}

func (s *SnapshotStore) Get(snapshotID string) (PageContextSnapshot, error) {
	if s == nil {
		return PageContextSnapshot{}, newError(CodeSnapshotNotFound, "snapshot was not found", true, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shutdown {
		return PageContextSnapshot{}, newError(CodeSnapshotRevoked, "snapshot store is shut down", true, nil)
	}
	entry, ok := s.snapshots[strings.TrimSpace(snapshotID)]
	if !ok {
		if code, revoked := s.revoked[strings.TrimSpace(snapshotID)]; revoked {
			return PageContextSnapshot{}, newError(code, "snapshot is no longer available", true, nil)
		}
		return PageContextSnapshot{}, newError(CodeSnapshotNotFound, "snapshot was not found", true, nil)
	}
	if !s.clock.Now().Before(entry.expires) {
		delete(s.snapshots, snapshotID)
		s.rememberRevokedLocked(snapshotID, CodeSnapshotExpired)
		return PageContextSnapshot{}, newError(CodeSnapshotExpired, "snapshot has expired", true, nil)
	}
	s.sequence++
	entry.used = s.sequence
	s.snapshots[snapshotID] = entry
	return cloneSnapshot(entry.snapshot), nil
}

func (s *SnapshotStore) RevokeSnapshot(snapshotID string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.snapshots[snapshotID]; ok {
		delete(s.snapshots, snapshotID)
		s.rememberRevokedLocked(snapshotID, CodeSnapshotRevoked)
		return true
	}
	return false
}

func (s *SnapshotStore) RevokeTarget(profileID, targetID string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, entry := range s.snapshots {
		if entry.snapshot.ProfileID == profileID && entry.snapshot.TargetID == targetID {
			delete(s.snapshots, id)
			s.rememberRevokedLocked(id, CodeSnapshotRevoked)
		}
	}
	s.revokePicksLocked(profileID, targetID)
}

func (s *SnapshotStore) RevokeChangedTarget(profileID, targetID, canonicalURL string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, entry := range s.snapshots {
		if entry.snapshot.ProfileID == profileID && entry.snapshot.TargetID == targetID && entry.snapshot.CanonicalURL != canonicalURL {
			delete(s.snapshots, id)
			s.rememberRevokedLocked(id, CodeNavigationChanged)
		}
	}
	for token, entry := range s.userPicks {
		if entry.observation.ProfileID == profileID && entry.observation.TargetID == targetID && canonicalURLForComparison(entry.observation.PageURL) != canonicalURL {
			delete(s.userPicks, token)
		}
	}
}

func (s *SnapshotStore) RevokeProfile(profileID string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, entry := range s.snapshots {
		if entry.snapshot.ProfileID == profileID {
			delete(s.snapshots, id)
			s.rememberRevokedLocked(id, CodeSnapshotRevoked)
		}
	}
	s.revokePicksLocked(profileID, "")
}

func (s *SnapshotStore) RevokeUserPicks(profileID, targetID string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revokePicksLocked(profileID, targetID)
}

func (s *SnapshotStore) RegisterUserPick(observation UserPickObservation) (UserPickToken, error) {
	if s == nil {
		return UserPickToken{}, newError(CodeUserPickNotFound, "user pick store is unavailable", true, nil)
	}
	token, err := s.NewID("pick")
	if err != nil {
		return UserPickToken{}, newError(CodeUserPickNotFound, "user pick token could not be created", true, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shutdown {
		return UserPickToken{}, newError(CodeUserPickNotFound, "user pick store is shut down", true, nil)
	}
	s.purgeExpiredLocked()
	s.sequence++
	expires := s.clock.Now().Add(s.userPickTTL)
	s.userPicks[token] = userPickEntry{observation: cloneUserPick(observation), expires: expires, used: s.sequence}
	delete(s.consumedPicks, token)
	s.enforceUserPickLimitLocked(token)
	return UserPickToken{Token: token, ExpiresAt: expires}, nil
}

func (s *SnapshotStore) ConsumeUserPick(token string) (UserPickObservation, error) {
	if s == nil {
		return UserPickObservation{}, newError(CodeUserPickNotFound, "user pick was not found", true, nil)
	}
	token = strings.TrimSpace(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shutdown {
		return UserPickObservation{}, newError(CodeUserPickNotFound, "user pick store is shut down", true, nil)
	}
	entry, ok := s.userPicks[token]
	if !ok {
		if _, consumed := s.consumedPicks[token]; consumed {
			return UserPickObservation{}, newError(CodeUserPickConsumed, "user pick token has already been consumed", false, nil)
		}
		return UserPickObservation{}, newError(CodeUserPickNotFound, "user pick token was not found", true, nil)
	}
	delete(s.userPicks, token)
	s.rememberConsumedLocked(token)
	if !s.clock.Now().Before(entry.expires) {
		return UserPickObservation{}, newError(CodeUserPickExpired, "user pick token has expired", true, nil)
	}
	return cloneUserPick(entry.observation), nil
}

func (s *SnapshotStore) ClaimUserPick(token, candidateID string) (UserPickObservation, error) {
	if s == nil {
		return UserPickObservation{}, newError(CodeUserPickNotFound, "user pick was not found", true, nil)
	}
	token, candidateID = strings.TrimSpace(token), strings.TrimSpace(candidateID)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shutdown {
		return UserPickObservation{}, newError(CodeUserPickNotFound, "user pick store is shut down", true, nil)
	}
	entry, ok := s.userPicks[token]
	if !ok {
		return UserPickObservation{}, newError(CodeUserPickNotFound, "user pick token was not found", true, nil)
	}
	if !s.clock.Now().Before(entry.expires) {
		delete(s.userPicks, token)
		return UserPickObservation{}, newError(CodeUserPickExpired, "user pick token has expired", true, nil)
	}
	if entry.claimed && entry.claimedCandidate != candidateID {
		return UserPickObservation{}, newError(CodeUserPickConsumed, "user pick token has already been consumed with another candidate", false, nil)
	}
	s.sequence++
	entry.used = s.sequence
	entry.claimed = true
	entry.claimedCandidate = candidateID
	s.userPicks[token] = entry
	return cloneUserPick(entry.observation), nil
}

func (s *SnapshotStore) RestoreUserPick(token string, observation UserPickObservation) {
	if s == nil {
		return
	}
	token = strings.TrimSpace(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shutdown || token == "" {
		return
	}
	s.sequence++
	entry, exists := s.userPicks[token]
	if !exists {
		entry = userPickEntry{observation: cloneUserPick(observation), expires: s.clock.Now().Add(s.userPickTTL)}
	}
	entry.used = s.sequence
	entry.claimed = false
	entry.claimedCandidate = ""
	s.userPicks[token] = entry
	delete(s.consumedPicks, token)
	s.enforceUserPickLimitLocked(token)
}

func (s *SnapshotStore) Shutdown() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shutdown = true
	s.snapshots = make(map[string]snapshotEntry)
	s.userPicks = make(map[string]userPickEntry)
	s.revoked = make(map[string]ErrorCode)
	s.consumedPicks = make(map[string]struct{})
}

func (s *SnapshotStore) enforceLimitsLocked(profileID, keepID string) {
	profileEntries := s.sortedEntriesLocked(func(entry snapshotEntry) bool { return entry.snapshot.ProfileID == profileID })
	for len(profileEntries) > s.profileLimit {
		candidate := profileEntries[0]
		profileEntries = profileEntries[1:]
		if candidate.id == keepID && len(profileEntries) > 0 {
			candidate = profileEntries[0]
			profileEntries = profileEntries[1:]
		}
		delete(s.snapshots, candidate.id)
		s.rememberRevokedLocked(candidate.id, CodeSnapshotRevoked)
	}
	for len(s.snapshots) > s.totalLimit {
		entries := s.sortedEntriesLocked(nil)
		candidate := entries[0]
		if candidate.id == keepID && len(entries) > 1 {
			candidate = entries[1]
		}
		delete(s.snapshots, candidate.id)
		s.rememberRevokedLocked(candidate.id, CodeSnapshotRevoked)
	}
}

func (s *SnapshotStore) enforceUserPickLimitLocked(keepToken string) {
	for len(s.userPicks) > s.totalLimit {
		entries := make([]orderedUserPickEntry, 0, len(s.userPicks))
		for token, entry := range s.userPicks {
			entries = append(entries, orderedUserPickEntry{token: token, used: entry.used, expires: entry.expires})
		}
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].used != entries[j].used {
				return entries[i].used < entries[j].used
			}
			if !entries[i].expires.Equal(entries[j].expires) {
				return entries[i].expires.Before(entries[j].expires)
			}
			return entries[i].token < entries[j].token
		})
		candidate := entries[0]
		if candidate.token == keepToken && len(entries) > 1 {
			candidate = entries[1]
		}
		delete(s.userPicks, candidate.token)
	}
}

type orderedSnapshotEntry struct {
	id       string
	used     uint64
	captured time.Time
}

type orderedUserPickEntry struct {
	token   string
	used    uint64
	expires time.Time
}

func (s *SnapshotStore) sortedEntriesLocked(filter func(snapshotEntry) bool) []orderedSnapshotEntry {
	entries := make([]orderedSnapshotEntry, 0, len(s.snapshots))
	for id, entry := range s.snapshots {
		if filter == nil || filter(entry) {
			entries = append(entries, orderedSnapshotEntry{id: id, used: entry.used, captured: entry.snapshot.CapturedAt})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].used != entries[j].used {
			return entries[i].used < entries[j].used
		}
		if !entries[i].captured.Equal(entries[j].captured) {
			return entries[i].captured.Before(entries[j].captured)
		}
		return entries[i].id < entries[j].id
	})
	return entries
}

func (s *SnapshotStore) purgeExpiredLocked() {
	now := s.clock.Now()
	for id, entry := range s.snapshots {
		if !now.Before(entry.expires) {
			delete(s.snapshots, id)
			s.rememberRevokedLocked(id, CodeSnapshotExpired)
		}
	}
	for token, entry := range s.userPicks {
		if !now.Before(entry.expires) {
			delete(s.userPicks, token)
		}
	}
}

func (s *SnapshotStore) revokePicksLocked(profileID, targetID string) {
	for token, entry := range s.userPicks {
		if entry.observation.ProfileID == profileID && (targetID == "" || entry.observation.TargetID == targetID) {
			delete(s.userPicks, token)
		}
	}
}

func (s *SnapshotStore) rememberRevokedLocked(id string, code ErrorCode) {
	if len(s.revoked) >= s.totalLimit*2 {
		keys := make([]string, 0, len(s.revoked))
		for key := range s.revoked {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		delete(s.revoked, keys[0])
	}
	s.revoked[id] = code
}

func (s *SnapshotStore) rememberConsumedLocked(token string) {
	if len(s.consumedPicks) >= s.totalLimit*2 {
		keys := make([]string, 0, len(s.consumedPicks))
		for key := range s.consumedPicks {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		delete(s.consumedPicks, keys[0])
	}
	s.consumedPicks[token] = struct{}{}
}

func cloneSnapshot(snapshot PageContextSnapshot) PageContextSnapshot {
	clone := snapshot
	clone.Elements = make([]ElementRecord, len(snapshot.Elements))
	for index := range snapshot.Elements {
		clone.Elements[index] = cloneElement(snapshot.Elements[index])
	}
	clone.UnresolvedCapabilities = append([]string(nil), snapshot.UnresolvedCapabilities...)
	clone.FrameTree = clonePath(snapshot.FrameTree)
	if snapshot.Viewport != nil {
		viewport := *snapshot.Viewport
		clone.Viewport = &viewport
	}
	return clone
}

func cloneElement(element ElementRecord) ElementRecord {
	clone := element
	clone.State = cloneAnyMap(element.State)
	clone.Attributes = cloneStringMap(element.Attributes)
	clone.SelectorCandidates = append([]SelectorCandidate(nil), element.SelectorCandidates...)
	clone.FramePath = clonePath(element.FramePath)
	clone.ShadowPath = clonePath(element.ShadowPath)
	clone.SelectorAction = cloneAnyMap(element.SelectorAction)
	if element.BoundingRect != nil {
		rect := *element.BoundingRect
		clone.BoundingRect = &rect
	}
	return clone
}

func cloneUserPick(observation UserPickObservation) UserPickObservation {
	clone := observation
	clone.Target.Config = cloneAnyMap(observation.Target.Config)
	element := ElementRecord{
		Tag: observation.Element.Tag, Role: observation.Element.Role, Name: observation.Element.Name,
		State: observation.Element.State, Attributes: observation.Element.Attributes,
		SelectorCandidates: observation.Element.SelectorCandidates, FramePath: observation.Element.FramePath,
		ShadowPath: observation.Element.ShadowPath, BoundingRect: observation.Element.BoundingRect,
		CoarsePath: observation.Element.CoarsePath, SelectorAction: observation.Element.SelectorAction,
		TargetID: observation.Element.TargetID,
	}
	element = cloneElement(element)
	clone.Element = CollectedElement{
		Tag: element.Tag, Role: element.Role, Name: element.Name, State: element.State,
		Attributes: element.Attributes, SelectorCandidates: element.SelectorCandidates,
		FramePath: element.FramePath, ShadowPath: element.ShadowPath, BoundingRect: element.BoundingRect,
		CoarsePath: element.CoarsePath, SelectorAction: element.SelectorAction, TargetID: element.TargetID,
	}
	if observation.HostCoordinate != nil {
		strategy := *observation.HostCoordinate
		strategy.FramePath = clonePath(observation.HostCoordinate.FramePath)
		strategy.ShadowPath = clonePath(observation.HostCoordinate.ShadowPath)
		if observation.HostCoordinate.ClickPoint != nil {
			point := *observation.HostCoordinate.ClickPoint
			strategy.ClickPoint = &point
		}
		clone.HostCoordinate = &strategy
	}
	return clone
}

func clonePath(path []PathSegment) []PathSegment {
	clone := make([]PathSegment, len(path))
	for index, segment := range path {
		clone[index] = PathSegment(cloneAnyMap(map[string]any(segment)))
	}
	return clone
}

func cloneStringMap(input map[string]string) map[string]string {
	if input == nil {
		return map[string]string{}
	}
	clone := make(map[string]string, len(input))
	for key, value := range input {
		clone[key] = value
	}
	return clone
}

func cloneAnyMap(input map[string]any) map[string]any {
	if input == nil {
		return map[string]any{}
	}
	clone := make(map[string]any, len(input))
	for key, value := range input {
		clone[key] = cloneAny(value)
	}
	return clone
}

func cloneAny(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return cloneAnyMap(typed)
	case []any:
		clone := make([]any, len(typed))
		for index := range typed {
			clone[index] = cloneAny(typed[index])
		}
		return clone
	case []map[string]any:
		clone := make([]map[string]any, len(typed))
		for index := range typed {
			clone[index] = cloneAnyMap(typed[index])
		}
		return clone
	default:
		return value
	}
}

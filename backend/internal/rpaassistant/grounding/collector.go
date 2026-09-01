package grounding

import (
	"context"
	_ "embed"
	"errors"
	"sort"
	"strings"
	"time"
)

//go:embed collector.js
var collectorScript string

func CollectorScript() string {
	return collectorScript
}

func (s *Service) Capture(ctx context.Context, req CaptureRequest) (SnapshotSummary, error) {
	if err := s.requireCollector(); err != nil {
		return SnapshotSummary{}, err
	}
	if err := ctx.Err(); err != nil {
		return SnapshotSummary{}, err
	}
	req.ProfileID = strings.TrimSpace(req.ProfileID)
	req.TargetID = strings.TrimSpace(req.TargetID)
	if req.ProfileID == "" {
		return SnapshotSummary{}, invalidRequest("profile ID is required")
	}
	page, err := s.collector.Collect(ctx, req)
	if err != nil {
		return SnapshotSummary{}, newError(CodeCollectorUnavailable, "semantic page context could not be collected", true, err)
	}
	if err := ctx.Err(); err != nil {
		return SnapshotSummary{}, err
	}
	snapshot, err := s.snapshotFromCollection(page, true)
	if err != nil {
		return SnapshotSummary{}, err
	}
	if snapshot.ProfileID != req.ProfileID {
		return SnapshotSummary{}, newError(CodeTargetChanged, "collector returned a different profile", true, nil)
	}
	if req.TargetID != "" && snapshot.TargetID != req.TargetID {
		return SnapshotSummary{}, newError(CodeTargetChanged, "collector returned a different target", true, nil)
	}
	s.store.RevokeChangedTarget(snapshot.ProfileID, snapshot.TargetID, snapshot.CanonicalURL)
	if err := ctx.Err(); err != nil {
		return SnapshotSummary{}, err
	}
	if err := s.store.Put(snapshot); err != nil {
		return SnapshotSummary{}, err
	}
	return summaryFromSnapshot(snapshot), nil
}

func (s *Service) CaptureContext(ctx context.Context, captureReq CaptureRequest, contextReq ContextRequest) (SnapshotSummary, UntrustedPageContext, error) {
	summary, err := s.Capture(ctx, captureReq)
	if err != nil {
		return SnapshotSummary{}, UntrustedPageContext{}, err
	}
	stored, err := s.store.Get(summary.SnapshotID)
	if err != nil {
		s.RevokeSnapshot(summary.SnapshotID)
		return SnapshotSummary{}, UntrustedPageContext{}, err
	}
	page, err := contextForProvider(stored, contextReq, s.policy)
	if err != nil {
		s.RevokeSnapshot(summary.SnapshotID)
		return SnapshotSummary{}, UntrustedPageContext{}, err
	}
	return summary, page, nil
}

func (s *Service) SnapshotContext(ctx context.Context, snapshotID, profileID, targetID string, req ContextRequest) (SnapshotSummary, UntrustedPageContext, error) {
	if err := s.requireCollector(); err != nil {
		return SnapshotSummary{}, UntrustedPageContext{}, err
	}
	if s == nil || s.store == nil {
		return SnapshotSummary{}, UntrustedPageContext{}, newError(CodeSnapshotNotFound, "snapshot store is unavailable", true, nil)
	}
	if err := ctx.Err(); err != nil {
		return SnapshotSummary{}, UntrustedPageContext{}, err
	}
	snapshot, err := s.store.Get(strings.TrimSpace(snapshotID))
	if err != nil {
		return SnapshotSummary{}, UntrustedPageContext{}, err
	}
	profileID, targetID = strings.TrimSpace(profileID), strings.TrimSpace(targetID)
	if profileID == "" || snapshot.ProfileID != profileID || (targetID != "" && snapshot.TargetID != targetID) {
		return SnapshotSummary{}, UntrustedPageContext{}, newError(CodeTargetChanged, "snapshot profile or target does not match the request", true, nil)
	}
	current, err := s.collectCurrent(ctx, snapshot.ProfileID, snapshot.TargetID)
	if err != nil {
		return SnapshotSummary{}, UntrustedPageContext{}, err
	}
	if freshness := MaterialChange(snapshot, current, nil, s.policy); freshness.Material {
		s.store.RevokeSnapshot(snapshot.SnapshotID)
		return SnapshotSummary{}, UntrustedPageContext{}, freshnessError(freshness)
	}
	page, err := contextForProvider(snapshot, req, s.policy)
	if err != nil {
		return SnapshotSummary{}, UntrustedPageContext{}, err
	}
	return summaryFromSnapshot(snapshot), page, nil
}

func (s *Service) CaptureDestination(ctx context.Context, req DestinationRequest) (DestinationContext, error) {
	collector, ok := s.collector.(DestinationCollector)
	if !ok {
		return DestinationContext{}, newError(CodeCollectorUnavailable, "destination page grounding is unavailable", true, nil)
	}
	lease, err := collector.OpenDestination(ctx, req)
	if err != nil {
		return DestinationContext{}, newError(CodeCollectorUnavailable, "destination page could not be opened", true, err)
	}
	release := true
	defer func() {
		if release {
			_ = collector.CloseDestination(context.Background(), lease)
		}
	}()
	snapshot, page, err := s.captureStableDestinationContext(ctx, lease)
	if err != nil {
		return DestinationContext{}, err
	}
	release = false
	return DestinationContext{Snapshot: snapshot, Page: page, Lease: lease}, nil
}

func (s *Service) captureStableDestinationContext(ctx context.Context, lease DestinationLease) (SnapshotSummary, UntrustedPageContext, error) {
	deadline := time.Now().Add(5 * time.Second)
	for {
		snapshot, page, err := s.CaptureContext(ctx, CaptureRequest{ProfileID: lease.ProfileID, TargetID: lease.TargetID}, ContextRequest{})
		if err == nil || !transientDestinationContextError(err) || time.Now().After(deadline) {
			return snapshot, page, err
		}
		select {
		case <-ctx.Done():
			return SnapshotSummary{}, UntrustedPageContext{}, ctx.Err()
		case <-time.After(120 * time.Millisecond):
		}
	}
}

func transientDestinationContextError(err error) bool {
	var groundingErr *Error
	if !errors.As(err, &groundingErr) || !groundingErr.Retriable {
		return false
	}
	switch groundingErr.Code {
	case CodeCollectorUnavailable, CodeSnapshotNotFound, CodeSnapshotExpired, CodeSnapshotRevoked,
		CodeTargetChanged, CodeNavigationChanged, CodeDOMMaterialChange:
		return true
	default:
		return false
	}
}

func (s *Service) ReleaseDestination(ctx context.Context, lease DestinationLease) error {
	if s == nil {
		return nil
	}
	s.RevokeTarget(lease.ProfileID, lease.TargetID)
	collector, ok := s.collector.(DestinationCollector)
	if !ok {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return collector.CloseDestination(ctx, lease)
}

func (s *Service) Refresh(ctx context.Context, snapshotID string) (SnapshotSummary, error) {
	if s == nil || s.store == nil {
		return SnapshotSummary{}, newError(CodeSnapshotNotFound, "snapshot store is unavailable", true, nil)
	}
	previous, err := s.store.Get(strings.TrimSpace(snapshotID))
	if err != nil {
		return SnapshotSummary{}, err
	}
	summary, err := s.Capture(ctx, CaptureRequest{ProfileID: previous.ProfileID, TargetID: previous.TargetID})
	if err != nil {
		return SnapshotSummary{}, err
	}
	s.store.RevokeSnapshot(previous.SnapshotID)
	return summary, nil
}

func (s *Service) Cancel(snapshotID string) bool {
	return s != nil && s.store != nil && s.store.RevokeSnapshot(strings.TrimSpace(snapshotID))
}

func (s *Service) VerifySnapshot(ctx context.Context, snapshotID, profileID, targetID string) (SnapshotSummary, error) {
	if err := s.requireCollector(); err != nil {
		return SnapshotSummary{}, err
	}
	if err := ctx.Err(); err != nil {
		return SnapshotSummary{}, err
	}
	if s == nil || s.store == nil {
		return SnapshotSummary{}, newError(CodeSnapshotNotFound, "snapshot store is unavailable", true, nil)
	}
	snapshot, err := s.store.Get(strings.TrimSpace(snapshotID))
	if err != nil {
		return SnapshotSummary{}, err
	}
	profileID = strings.TrimSpace(profileID)
	targetID = strings.TrimSpace(targetID)
	if profileID == "" || snapshot.ProfileID != profileID || (targetID != "" && snapshot.TargetID != targetID) {
		return SnapshotSummary{}, newError(CodeTargetChanged, "snapshot profile or target does not match the request", true, nil)
	}
	current, err := s.collectCurrent(ctx, snapshot.ProfileID, snapshot.TargetID)
	if err != nil {
		return SnapshotSummary{}, err
	}
	freshness := MaterialChange(snapshot, current, nil, s.policy)
	if freshness.Material {
		s.store.RevokeSnapshot(snapshot.SnapshotID)
		return SnapshotSummary{}, freshnessError(freshness)
	}
	if err := ctx.Err(); err != nil {
		return SnapshotSummary{}, err
	}
	return summaryFromSnapshot(snapshot), nil
}

func (s *Service) ContextForProvider(ctx context.Context, snapshotID string, req ContextRequest) (UntrustedPageContext, error) {
	if err := s.requireCollector(); err != nil {
		return UntrustedPageContext{}, err
	}
	if err := ctx.Err(); err != nil {
		return UntrustedPageContext{}, err
	}
	if s == nil || s.store == nil {
		return UntrustedPageContext{}, newError(CodeSnapshotNotFound, "snapshot store is unavailable", true, nil)
	}
	snapshot, err := s.store.Get(strings.TrimSpace(snapshotID))
	if err != nil {
		return UntrustedPageContext{}, err
	}
	current, err := s.collectCurrent(ctx, snapshot.ProfileID, snapshot.TargetID)
	if err != nil {
		return UntrustedPageContext{}, err
	}
	freshness := MaterialChange(snapshot, current, nil, s.policy)
	if freshness.Material {
		s.store.RevokeSnapshot(snapshot.SnapshotID)
		return UntrustedPageContext{}, freshnessError(freshness)
	}
	if err := ctx.Err(); err != nil {
		return UntrustedPageContext{}, err
	}
	return contextForProvider(snapshot, req, s.policy)
}

func (s *Service) snapshotFromCollection(page CollectedPage, allocateIDs bool) (PageContextSnapshot, error) {
	profileID := strings.TrimSpace(page.ProfileID)
	targetID := strings.TrimSpace(page.TargetID)
	if profileID == "" || targetID == "" {
		return PageContextSnapshot{}, invalidRequest("collector profile and target IDs are required")
	}
	canonicalURL, err := canonicalPageURL(page.URL)
	if err != nil {
		return PageContextSnapshot{}, err
	}
	snapshotID := "current"
	if allocateIDs {
		snapshotID, err = s.store.NewID("snapshot")
		if err != nil {
			return PageContextSnapshot{}, newError(CodeCollectorUnavailable, "snapshot ID could not be created", true, err)
		}
	}
	policy := s.policy.normalized()
	elements := make([]ElementRecord, 0, minInt(len(page.Elements), policy.MaxElements))
	for index, collected := range page.Elements {
		if len(elements) >= policy.MaxElements {
			break
		}
		elementRef := "current-" + hashString(targetID + "\x00" + collected.CoarsePath)[:24]
		if allocateIDs {
			elementRef, err = s.store.NewID("element")
			if err != nil {
				return PageContextSnapshot{}, newError(CodeCollectorUnavailable, "element reference could not be created", true, err)
			}
		}
		elementTargetID := strings.TrimSpace(collected.TargetID)
		if elementTargetID == "" {
			elementTargetID = targetID
		}
		element := ElementRecord{
			ElementRef: elementRef, Tag: strings.ToLower(strings.TrimSpace(collected.Tag)),
			Role: strings.ToLower(strings.TrimSpace(collected.Role)), Name: collected.Name,
			State: cloneAnyMap(collected.State), Attributes: cloneStringMap(collected.Attributes),
			SelectorCandidates: normalizeCandidates(collected.SelectorCandidates),
			FramePath:          clonePath(collected.FramePath), ShadowPath: clonePath(collected.ShadowPath),
			BoundingRect: collected.BoundingRect, TargetID: elementTargetID,
			CoarsePath: strings.TrimSpace(collected.CoarsePath), Order: index,
			SelectorAction: safeSelectorAction(collected.SelectorAction, policy),
		}
		element.NameHash = hashString(normalizedName(element.Name))
		element.CoarsePathHash = hashString(element.CoarsePath)
		elements = append(elements, element)
	}
	unresolved := categoricalCapabilities(page.UnresolvedCapabilities, 64)
	snapshot := PageContextSnapshot{
		SchemaVersion: SchemaVersion, Kind: ContextKind, SnapshotID: snapshotID,
		ProfileID: profileID, TargetID: targetID, URL: canonicalURL,
		Title: page.Title, CapturedAt: s.store.clock.Now().UTC(), Elements: elements,
		TextSummary: page.TextSummary, Classification: "public", Viewport: page.Viewport,
		UnresolvedCapabilities: unresolved, CanonicalURL: canonicalURL, FrameTree: clonePath(page.FrameTree),
		TargetGeneration: strings.TrimSpace(page.TargetGeneration),
	}
	if len(page.Elements) > len(elements) {
		snapshot.Redaction.TruncatedCount = len(page.Elements) - len(elements)
	}
	snapshot = redactSnapshot(snapshot, policy, nil)
	snapshot.DOMSignature = DOMSignature(snapshot, policy)
	contextSnapshot, err := contextForProvider(snapshot, ContextRequest{}, policy)
	if err != nil {
		return PageContextSnapshot{}, err
	}
	limited := PageContextSnapshot(contextSnapshot)
	limited.CanonicalURL = snapshot.CanonicalURL
	limited.FrameTree = clonePath(snapshot.FrameTree)
	for index := range limited.Elements {
		if original, ok := elementByRef(snapshot.Elements, limited.Elements[index].ElementRef); ok {
			limited.Elements[index].TargetID = original.TargetID
			limited.Elements[index].CoarsePath = original.CoarsePath
			limited.Elements[index].CoarsePathHash = original.CoarsePathHash
			limited.Elements[index].Order = original.Order
			limited.Elements[index].SelectorAction = cloneAnyMap(original.SelectorAction)
		}
	}
	limited.DOMSignature = DOMSignature(limited, policy)
	return limited, nil
}

func normalizeCandidates(candidates []SelectorCandidate) []SelectorCandidate {
	result := make([]SelectorCandidate, 0, minInt(len(candidates), 16))
	seen := map[string]struct{}{}
	for _, candidate := range candidates {
		candidate.Kind = strings.TrimSpace(candidate.Kind)
		candidate.Selector = strings.TrimSpace(candidate.Selector)
		candidate.Stability = strings.ToLower(strings.TrimSpace(candidate.Stability))
		if candidate.Score < 0 {
			candidate.Score = 0
		}
		if candidate.Score > 1 {
			candidate.Score = 1
		}
		key := candidate.Kind + "\x00" + candidate.Selector
		if candidate.Selector == "" {
			continue
		}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, candidate)
		if len(result) == 16 {
			break
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Score != result[j].Score {
			return result[i].Score > result[j].Score
		}
		if result[i].Stability != result[j].Stability {
			return stabilityRank(result[i].Stability) > stabilityRank(result[j].Stability)
		}
		return result[i].Selector < result[j].Selector
	})
	return result
}

func stabilityRank(stability string) int {
	switch stability {
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}

func summaryFromSnapshot(snapshot PageContextSnapshot) SnapshotSummary {
	return SnapshotSummary{
		SnapshotID: snapshot.SnapshotID, ProfileID: snapshot.ProfileID, TargetID: snapshot.TargetID,
		URL: snapshot.URL, Title: snapshot.Title, CapturedAt: snapshot.CapturedAt,
		DOMSignature: snapshot.DOMSignature, ElementCount: len(snapshot.Elements),
		Classification: snapshot.Classification, Redaction: snapshot.Redaction,
		UnresolvedCapabilities: append([]string(nil), snapshot.UnresolvedCapabilities...),
	}
}

func uniqueSortedStrings(values []string, limit int) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = truncateUTF8(strings.TrimSpace(value), 256)
		if value == "" {
			continue
		}
		if _, duplicate := seen[value]; duplicate {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	if limit > 0 && len(result) > limit {
		result = result[:limit]
	}
	return result
}

func categoricalCapabilities(values []string, limit int) []string {
	allowed := map[string]struct{}{
		"closed-or-inaccessible-shadow":   {},
		"inaccessible-cross-origin-frame": {},
		"inaccessible-oopif":              {},
	}
	filtered := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if _, ok := allowed[value]; ok {
			filtered = append(filtered, value)
		}
	}
	return uniqueSortedStrings(filtered, limit)
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}

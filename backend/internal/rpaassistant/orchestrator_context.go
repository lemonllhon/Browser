package rpaassistant

import (
	"context"
	"errors"
	"strings"

	"trace-browser/backend/internal/rpaassistant/grounding"
)

func (o *Orchestrator) verifyOrRefreshContext(ctx context.Context, session *generationSession, requestID string, retrieval RetrievalResult) (RetrievalResult, bool, error) {
	snapshotID := strings.TrimSpace(session.snapshot.SnapshotID)
	if snapshotID == "" {
		return retrieval, false, nil
	}
	_, verifyErr := o.context.VerifySnapshot(ctx, snapshotID, session.request.ProfileID, session.request.TargetID)
	if verifyErr == nil {
		return retrieval, false, nil
	} else if !refreshableContextError(verifyErr) {
		return retrieval, false, contextError(verifyErr)
	}

	targetID := session.request.TargetID
	var groundingErr *grounding.Error
	if errors.As(verifyErr, &groundingErr) && groundingErr.Code == grounding.CodeTargetChanged {
		targetID = ""
	}
	summary, page, err := o.context.CaptureContext(ctx, grounding.CaptureRequest{ProfileID: session.request.ProfileID, TargetID: targetID}, grounding.ContextRequest{})
	if err != nil {
		return retrieval, false, contextError(err)
	}
	o.mu.Lock()
	session.snapshot = summary
	session.request.SnapshotID = summary.SnapshotID
	session.request.TargetID = summary.TargetID
	if session.request.ContextPolicy.IncludePage {
		session.context = page
	}
	o.mu.Unlock()
	o.emitEvent(session, requestID, "context", "refreshed", false, map[string]any{
		"snapshotId": summary.SnapshotID, "profileId": summary.ProfileID, "targetId": summary.TargetID,
		"url": summary.URL, "title": summary.Title, "elementCount": summary.ElementCount,
	})
	query := capabilityQuery(*session.task, session.request, session.context, session.request.ContextPolicy)
	refreshed, err := RetrieveCapabilities(o.catalog, query)
	if err != nil {
		return retrieval, false, err
	}
	o.emitEvent(session, requestID, "retrieval", "refreshed", false, map[string]any{
		"nodeTypes": refreshed.Capabilities.NodeTypes, "templateKeys": templateKeys(refreshed.Templates.Templates),
		"explanation": append(append([]string{}, refreshed.Capabilities.Explanation...), refreshed.Templates.Explanation...),
	})
	return refreshed, true, nil
}

func refreshableContextError(err error) bool {
	var groundingErr *grounding.Error
	if !errors.As(err, &groundingErr) {
		return false
	}
	switch groundingErr.Code {
	case grounding.CodeSnapshotNotFound, grounding.CodeSnapshotExpired, grounding.CodeSnapshotRevoked,
		grounding.CodeTargetChanged, grounding.CodeNavigationChanged, grounding.CodeDOMMaterialChange:
		return true
	default:
		return false
	}
}

func contextError(err error) error {
	var groundingErr *grounding.Error
	if !errors.As(err, &groundingErr) {
		return err
	}
	if groundingErr.Code == grounding.CodeCollectorUnavailable {
		return NewError(CodeCollectorUnavailable, "Page context collector is unavailable", groundingErr.Retriable, err)
	}
	if refreshableContextError(err) {
		return NewError(CodeContextStale, "Page context changed or could not be grounded", groundingErr.Retriable, err)
	}
	return NewError(CodeInvalidRequest, groundingErr.Message, groundingErr.Retriable, err)
}

package rpaassistant

import (
	"context"
	"net/url"
	"strings"

	"trace-browser/backend/internal/rpaassistant/grounding"
	sharedrpa "trace-browser/shared/rpa"
)

type destinationContextService interface {
	CaptureDestination(context.Context, grounding.DestinationRequest) (grounding.DestinationContext, error)
	ReleaseDestination(context.Context, grounding.DestinationLease) error
}

func (o *Orchestrator) groundPatchDestination(ctx context.Context, session *generationSession, requestID string, patch sharedrpa.WorkflowPatch) (RetrievalResult, bool, error) {
	service, ok := o.context.(destinationContextService)
	if !ok {
		return RetrievalResult{}, false, nil
	}
	destinationURL := workflowPatchDestinationURL(session.request.BaseDefinition, patch)
	if destinationURL == "" {
		return RetrievalResult{}, false, nil
	}
	o.mu.Lock()
	destinationReady := session.destination != nil && safeDestinationURL(session.snapshot.URL) == destinationURL
	o.mu.Unlock()
	if destinationReady {
		return RetrievalResult{}, false, nil
	}
	o.emitEvent(session, requestID, "context", "opening_destination", false, map[string]any{"url": destinationURL})
	o.mu.Lock()
	session.destinationOpening = true
	o.mu.Unlock()
	captured, err := service.CaptureDestination(ctx, grounding.DestinationRequest{ProfileID: session.request.ProfileID, URL: destinationURL})
	if err != nil {
		o.mu.Lock()
		session.destinationOpening = false
		o.mu.Unlock()
		return RetrievalResult{}, false, contextError(err)
	}
	if err := ctx.Err(); err != nil {
		o.mu.Lock()
		session.destinationOpening = false
		o.mu.Unlock()
		_ = service.ReleaseDestination(context.Background(), captured.Lease)
		return RetrievalResult{}, false, err
	}
	o.mu.Lock()
	if o.sessions[session.request.SessionID] != session || session.active[requestID] == nil || session.revoked[requestID] {
		session.destinationOpening = false
		o.mu.Unlock()
		_ = service.ReleaseDestination(context.Background(), captured.Lease)
		return RetrievalResult{}, false, NewError(CodeCancelled, "Assistant request was revoked while grounding the destination page", false, nil)
	}
	session.snapshot = captured.Snapshot
	session.context = captured.Page
	session.request.TargetID = captured.Snapshot.TargetID
	session.request.SnapshotID = captured.Snapshot.SnapshotID
	session.request.ContextPolicy.IncludePage = true
	lease := captured.Lease
	session.destination = &lease
	session.destinationOpening = false
	o.mu.Unlock()
	o.emitEvent(session, requestID, "context", "destination_ready", false, map[string]any{
		"snapshotId": captured.Snapshot.SnapshotID, "profileId": captured.Snapshot.ProfileID,
		"targetId": captured.Snapshot.TargetID, "url": captured.Snapshot.URL, "title": captured.Snapshot.Title,
		"elementCount": captured.Snapshot.ElementCount, "redactedCount": captured.Snapshot.Redaction.RedactedCount,
		"categories": []string{"semantic-elements", "redacted-visible-text", "page-identity"},
	})
	query := capabilityQuery(*session.task, session.request, session.context, session.request.ContextPolicy)
	retrieval, err := RetrieveCapabilities(o.catalog, query)
	if err != nil {
		return RetrievalResult{}, false, err
	}
	o.emitEvent(session, requestID, "retrieval", "destination_ready", false, map[string]any{
		"nodeTypes": retrieval.Capabilities.NodeTypes, "templateKeys": templateKeys(retrieval.Templates.Templates),
		"explanation": append(append([]string{}, retrieval.Capabilities.Explanation...), retrieval.Templates.Explanation...),
	})
	return retrieval, true, nil
}

func workflowPatchDestinationURL(base sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch) string {
	nodeTypes := make(map[string]string, len(base.Nodes))
	for _, node := range base.Nodes {
		nodeTypes[node.ID] = node.Type
	}
	patchDestinations := []string{}
	for _, operation := range patch.Operations {
		switch typed := operation.(type) {
		case sharedrpa.AddNodeOperation:
			if destination := nodeDestinationURL(typed.NodeType, typed.Config); destination != "" {
				patchDestinations = append(patchDestinations, destination)
			}
		case *sharedrpa.AddNodeOperation:
			if typed != nil {
				if destination := nodeDestinationURL(typed.NodeType, typed.Config); destination != "" {
					patchDestinations = append(patchDestinations, destination)
				}
			}
		case sharedrpa.UpdateNodeOperation:
			if destination := updatedNodeDestinationURL(nodeTypes[typed.NodeID], typed.Set); destination != "" {
				patchDestinations = append(patchDestinations, destination)
			}
		case *sharedrpa.UpdateNodeOperation:
			if typed != nil {
				if destination := updatedNodeDestinationURL(nodeTypes[typed.NodeID], typed.Set); destination != "" {
					patchDestinations = append(patchDestinations, destination)
				}
			}
		}
	}
	if len(patchDestinations) > 0 {
		return singleDestinationURL(patchDestinations)
	}
	baseDestinations := []string{}
	for _, node := range base.Nodes {
		if destination := nodeDestinationURL(node.Type, node.Config); destination != "" {
			baseDestinations = append(baseDestinations, destination)
		}
	}
	return singleDestinationURL(baseDestinations)
}

func singleDestinationURL(values []string) string {
	unique := ""
	for _, value := range values {
		if unique == "" {
			unique = value
		} else if unique != value {
			return ""
		}
	}
	return unique
}

func updatedNodeDestinationURL(nodeType string, set map[string]any) string {
	config := map[string]any{}
	for path, value := range set {
		switch path {
		case "/config/url":
			config["url"] = value
		case "/config/matchPattern":
			config["matchPattern"] = value
		}
	}
	return nodeDestinationURL(nodeType, config)
}

func nodeDestinationURL(nodeType string, config map[string]any) string {
	var keys []string
	switch strings.ToLower(strings.TrimSpace(nodeType)) {
	case "new-tab", "new-window":
		keys = []string{"url"}
	case "switch-tab":
		keys = []string{"url", "matchPattern"}
	default:
		return ""
	}
	for _, key := range keys {
		raw, _ := config[key].(string)
		if destination := safeDestinationURL(raw); destination != "" {
			return destination
		}
	}
	return ""
}

func safeDestinationURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "*{}<>") {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User != nil || parsed.Host == "" {
		return ""
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	parsed.Host = strings.ToLower(parsed.Host)
	if parsed.Path == "" {
		parsed.Path = "/"
	}
	parsed.Fragment = ""
	return parsed.String()
}

func (o *Orchestrator) releaseAdmissionDestination(admissionID string) {
	admissionID = strings.TrimSpace(admissionID)
	o.mu.Lock()
	var session *generationSession
	for _, candidate := range o.sessions {
		if candidate.admissionID == admissionID {
			session = candidate
			break
		}
	}
	o.mu.Unlock()
	if session != nil {
		o.releaseSessionDestination(session)
	}
}

func (o *Orchestrator) releaseSessionDestination(session *generationSession) {
	if session == nil {
		return
	}
	o.mu.Lock()
	lease := session.destination
	session.destination = nil
	o.mu.Unlock()
	service, ok := o.context.(destinationContextService)
	if lease != nil && ok {
		_ = service.ReleaseDestination(context.Background(), *lease)
	}
}

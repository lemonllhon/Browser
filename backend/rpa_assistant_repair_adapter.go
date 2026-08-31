package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"trace-browser/backend/internal/rpaassistant"
	"trace-browser/backend/internal/rpaassistant/grounding"
	"trace-browser/backend/internal/rpaassistant/repair"
	"trace-browser/backend/internal/rpaassistant/store"
	"trace-browser/backend/internal/transport/protoipc"
	sharedrpa "trace-browser/shared/rpa"
)

type RpaAssistantRepairPreview struct {
	SchemaVersion       int                       `json:"schemaVersion"`
	Eligible            bool                      `json:"eligible"`
	Category            repair.FailureCategory    `json:"category"`
	Scope               repair.RepairScope        `json:"scope"`
	Evidence            RepairEvidencePreview     `json:"evidence"`
	AttemptsUsed        int                       `json:"attemptsUsed"`
	AttemptsMaximum     int                       `json:"attemptsMaximum"`
	Exhausted           bool                      `json:"exhausted"`
	Checkpoint          *repair.CheckpointSummary `json:"checkpoint,omitempty"`
	ResumeAvailable     bool                      `json:"resumeAvailable"`
	DefaultRecovery     string                    `json:"defaultRecovery"`
	SnapshotID          string                    `json:"snapshotId"`
	ScreenshotAvailable bool                      `json:"screenshotAvailable"`
}

type RepairEvidencePreview struct {
	ErrorCode         string   `json:"errorCode"`
	Categories        []string `json:"categories"`
	DurationMS        int64    `json:"durationMs"`
	PageOrigin        string   `json:"pageOrigin"`
	ContextBytes      int      `json:"contextBytes"`
	RedactionCount    int      `json:"redactionCount"`
	NeighborNodeCount int      `json:"neighborNodeCount"`
}

func (a *App) RpaAssistantRepairPreview(ctx context.Context, input protoipc.RpaAssistantRepairPreviewRequest) (RpaAssistantRepairPreview, error) {
	if a == nil || a.rpaAssistant == nil || a.rpaAssistant.grounding == nil || a.rpaAssistant.repairScopes == nil {
		return RpaAssistantRepairPreview{}, newRpaAssistantError("assistant_repair_unavailable", "Assistant repair is unavailable.", true, nil)
	}
	definition, err := sharedrpa.ParseDefinitionJSON([]byte(input.BaseDefinitionJSON), sharedrpa.DefaultLimits())
	if err != nil {
		return RpaAssistantRepairPreview{}, err
	}
	run, err := a.RpaDesignerRunHistoryGet(RpaDesignerRunIDInput{RunID: input.RunID})
	if err != nil {
		return RpaAssistantRepairPreview{}, err
	}
	if run.Status != "failed" || run.WorkflowID != strings.TrimSpace(input.WorkflowID) {
		return RpaAssistantRepairPreview{}, &repair.Error{Code: repair.CodeInvalidFailure, Message: "Repair requires a failed run from the current workflow"}
	}
	step, ok := failedRepairStep(run, input.StepID)
	if !ok {
		return RpaAssistantRepairPreview{}, &repair.Error{Code: repair.CodeInvalidFailure, Message: "Failed repair step was not found"}
	}
	node, ok := repairWorkflowNode(definition, step.NodeID)
	if !ok {
		return RpaAssistantRepairPreview{}, &repair.Error{Code: repair.CodeInvalidFailure, Message: "Failed repair node is absent from current workflow"}
	}
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		return RpaAssistantRepairPreview{}, err
	}
	catalogNode, ok := repairCatalogNode(catalog, node.Type)
	if !ok {
		return RpaAssistantRepairPreview{}, &repair.Error{Code: repair.CodeIneligible, Message: "Failed node has no catalog repair contract"}
	}
	profileID := strings.TrimSpace(input.ProfileID)
	if profileID == "" {
		profileID = run.ProfileID
	}
	if profileID == "" || profileID != run.ProfileID {
		return RpaAssistantRepairPreview{}, &repair.Error{Code: repair.CodeInvalidFailure, Message: "Failed run profile does not match repair request"}
	}
	live, err := a.resolveRpaDesignerRunSession(profileID)
	if err != nil || strings.TrimSpace(live.Target.Id) == "" {
		return RpaAssistantRepairPreview{}, &repair.Error{Code: repair.CodeCheckpointStale, Message: "Live failed-run target is unavailable", Cause: err}
	}
	snapshot, err := a.rpaAssistant.grounding.Capture(ctx, grounding.CaptureRequest{ProfileID: profileID, TargetID: live.Target.Id})
	if err != nil {
		return RpaAssistantRepairPreview{}, err
	}
	_, screenshotErr := a.captureRpaAssistantScreenshot(ctx, snapshot)
	category := repair.ClassifyFailure(repair.FailedStepInput{
		Status: step.Status, ErrorCode: step.ErrorCode, NodeType: node.Type,
	}, catalogNode.RepairPolicy.Eligible)
	neighbors := repairNeighborNodeIDs(definition, node.ID)
	chainID := repair.FailureChainID(run.RunID, step.StepID)
	priorRepairResults := a.repairPriorResults(ctx, chainID)
	evidence, err := repair.BuildSanitizedEvidence(repair.FailedStepInput{
		RunID: run.RunID, StepID: step.StepID, NodeID: step.NodeID, NodeType: step.NodeType,
		Status: step.Status, ErrorCode: step.ErrorCode, ErrorMessage: step.Error, Input: step.Input, Output: step.Output,
		DurationMS: step.DurationMs, PageURL: step.PageURL, NeighborNodeIDs: neighbors,
		PriorRepairResults: priorRepairResults,
		SnapshotID:         snapshot.SnapshotID, ContextCategories: []string{"typed-error", "bounded-input-summary", "bounded-output-summary", "page-origin", "redacted-page-context", "allowed-neighbors"},
		ContextBytes: snapshot.Redaction.SerializedBytes, RedactionCount: snapshot.Redaction.RedactedCount,
		CapturedAt: time.Now().UTC(),
	}, category, chainID)
	if err != nil {
		return RpaAssistantRepairPreview{}, err
	}
	evidenceDigest, err := repair.DigestEvidence(evidence)
	if err != nil {
		return RpaAssistantRepairPreview{}, err
	}
	baseHash, err := sharedrpa.DefinitionHash(definition)
	if err != nil {
		return RpaAssistantRepairPreview{}, err
	}
	executionHash, err := sharedrpa.ExecutionHash(definition)
	if err != nil {
		return RpaAssistantRepairPreview{}, err
	}
	scope, err := repair.BuildScope(repair.ScopeInput{
		WorkflowID: input.WorkflowID, Definition: definition, BaseDefinitionHash: baseHash, ExecutionHash: executionHash,
		Catalog: catalog, CatalogHash: sharedrpa.CatalogHash(), RunID: run.RunID, StepID: step.StepID,
		NodeID: step.NodeID, Category: category, EvidenceDigest: evidenceDigest, Now: time.Now().UTC(),
	})
	if err != nil {
		return RpaAssistantRepairPreview{}, err
	}
	var checkpoint *repair.CheckpointSummary
	if value, found := a.rpaAssistant.checkpoints.FindActive(run.RunID, step.NodeID, time.Now().UTC()); found {
		checkpoint = &value
	}
	if err := a.rpaAssistant.repairScopes.Put(repair.IssuedScope{
		SessionID: input.SessionID, Scope: scope, Evidence: evidence, SnapshotID: snapshot.SnapshotID, ProfileID: profileID,
		TargetID: snapshot.TargetID, Checkpoint: checkpoint,
	}); err != nil {
		return RpaAssistantRepairPreview{}, err
	}
	attemptsUsed := a.repairAttemptsUsed(ctx, scope.FailureChainID)
	preview := RpaAssistantRepairPreview{
		SchemaVersion: repair.SchemaVersion, Eligible: attemptsUsed < repair.MaxAttempts, Category: category, Scope: scope,
		Evidence: RepairEvidencePreview{
			ErrorCode: evidence.ErrorCode, Categories: append([]string(nil), evidence.ContextCategories...), DurationMS: evidence.DurationMS,
			PageOrigin: evidence.PageOrigin, ContextBytes: evidence.ContextBytes, RedactionCount: evidence.RedactionCount,
			NeighborNodeCount: len(evidence.NeighborNodeIDs),
		},
		AttemptsUsed: attemptsUsed, AttemptsMaximum: repair.MaxAttempts, Exhausted: attemptsUsed >= repair.MaxAttempts,
		Checkpoint: checkpoint, ResumeAvailable: checkpoint != nil, DefaultRecovery: "full_rerun",
		SnapshotID: snapshot.SnapshotID, ScreenshotAvailable: screenshotErr == nil,
	}
	a.appendRpaAssistantAudit(store.AssistantEventRecord{
		SessionID: input.SessionID, RequestID: input.RequestID, GlobalSequence: 1, EventType: "repair_scope", Stage: "issued",
		Payload:    map[string]any{"scope": scope, "evidenceCategories": preview.Evidence.Categories, "attemptsUsed": attemptsUsed},
		WorkflowID: input.WorkflowID, RunID: input.RunID, CreatedAt: time.Now().UTC(),
	})
	return preview, nil
}

func (a *App) revokeRpaAssistantRepairSession(sessionID string) {
	if a == nil || a.rpaAssistant == nil || a.rpaAssistant.repairScopes == nil {
		return
	}
	for _, checkpointID := range a.rpaAssistant.repairScopes.RevokeSession(sessionID) {
		a.revokeRpaDesignerRepairCheckpoint(checkpointID)
	}
}

func (a *App) reconcileRpaAssistantRunLinks() {
	if a == nil || a.rpaAssistant == nil {
		return
	}
	sessions, err := a.rpaAssistant.sessionStore()
	if err != nil {
		return
	}
	_ = sessions.ReconcileRunAvailability(context.Background(), func(runID string) bool {
		_, loadErr := a.RpaDesignerRunHistoryGet(RpaDesignerRunIDInput{RunID: runID})
		return loadErr == nil
	})
}

func (a *App) RpaAssistantRepairStart(input protoipc.RpaAssistantRepairStartRequest) error {
	if a == nil || a.rpaAssistant == nil || a.rpaAssistant.repairScopes == nil {
		return newRpaAssistantError("assistant_repair_unavailable", "Assistant repair is unavailable.", true, nil)
	}
	issued, err := a.rpaAssistant.repairScopes.Get(input.ScopeID, input.ScopeDigest)
	if err != nil {
		return err
	}
	if strings.TrimSpace(input.SessionID) != issued.SessionID {
		return &repair.Error{Code: repair.CodeScopeStale, Message: "Repair scope belongs to a different assistant session"}
	}
	definition, err := sharedrpa.ParseDefinitionJSON([]byte(input.BaseDefinitionJSON), sharedrpa.DefaultLimits())
	if err != nil {
		return err
	}
	service, err := a.rpaAssistant.repairService()
	if err != nil {
		return err
	}
	if issued.Checkpoint != nil && a.rpaAssistant.checkpoints != nil {
		checkpoint, checkpointErr := a.rpaAssistant.checkpoints.Validate(issued.Checkpoint.CheckpointID, issued.Checkpoint.CheckpointDigest, issued.ProfileID, issued.TargetID, time.Now().UTC())
		if checkpointErr != nil || checkpoint.StateDigest != issued.Checkpoint.StateDigest {
			issued.Checkpoint = nil
		} else {
			issued.Checkpoint = &checkpoint
		}
	} else {
		issued.Checkpoint = nil
	}
	operationCtx, done, err := a.rpaAssistant.operations.begin(context.Background(), input.RequestID)
	if err != nil {
		return err
	}
	a.rpaAssistant.repairOperationSessions.Store(input.RequestID, input.SessionID)
	go func() {
		defer done()
		defer a.rpaAssistant.repairOperationSessions.Delete(input.RequestID)
		_, runErr := service.Start(operationCtx, repair.Request{
			SessionID: input.SessionID, RequestID: input.RequestID, WorkflowID: issued.Scope.WorkflowID,
			ProfileID: issued.ProfileID, TargetID: issued.TargetID, SnapshotID: issued.SnapshotID,
			BaseDefinition: definition, Scope: issued.Scope, Evidence: issued.Evidence,
			IncludeScreenshot: input.IncludeScreenshot, ScreenshotAuthorizationID: input.ScreenshotAuthorizationID, ImageAuthorizationID: input.ImageAuthorizationID,
			Checkpoint: issued.Checkpoint,
		})
		if runErr != nil && !repairOperationEmitsTerminal(runErr) {
			a.emitRpaAssistantRepairEvent(repair.Event{
				SchemaVersion: repair.SchemaVersion, SessionID: input.SessionID, RequestID: input.RequestID,
				Sequence: 1, Type: "failed", Stage: "pre_provider_failed", Terminal: true,
				Payload: map[string]any{"code": repairFailureCode(runErr)},
			})
		}
	}()
	return nil
}

func (a *App) emitRpaAssistantRepairEvent(event repair.Event) {
	if a == nil {
		return
	}
	payload, err := json.Marshal(event.Payload)
	if err != nil {
		return
	}
	a.emitProtoEvent(protoipc.EventRpaAssistantRepair, protoipc.EncodeRpaAssistantRepairEvent(protoipc.RpaAssistantRepairEvent{
		SchemaVersion: int32(event.SchemaVersion), SessionID: event.SessionID, RequestID: event.RequestID,
		Sequence: event.Sequence, EventType: event.Type, Stage: event.Stage, Terminal: event.Terminal, PayloadJSON: string(payload),
	}))
	eventType := event.Type
	if eventType == "repair" {
		eventType = "repair_attempt"
	} else if eventType == "failed" {
		eventType = "error"
	}
	record := store.AssistantEventRecord{
		SessionID: event.SessionID, RequestID: event.RequestID, GlobalSequence: event.Sequence,
		EventType: eventType, Stage: event.Stage, Payload: event.Payload, CreatedAt: time.Now().UTC(),
	}
	if event.Type == "usage" {
		record.Usage = event.Payload["usage"]
	}
	if admission := auditObject(event.Payload["admission"]); admission != nil {
		record.DefinitionHash, _ = admission["definitionHash"].(string)
		if identity, _ := admission["providerVersion"].(string); identity != "" {
			parts := strings.SplitN(identity, "/", 3)
			if len(parts) > 0 {
				record.Provider = parts[0]
			}
			if len(parts) > 1 {
				record.Model = parts[1]
			}
			if len(parts) > 2 {
				record.Protocol = parts[2]
			}
		}
	}
	a.appendRpaAssistantAudit(record)
}

func (a *App) appendRpaAssistantAudit(event store.AssistantEventRecord) {
	if a == nil || a.rpaAssistant == nil {
		return
	}
	sessions, err := a.rpaAssistant.sessionStore()
	if err != nil {
		return
	}
	event.Payload = sanitizedRpaAssistantAuditPayload(event.Payload)
	_ = sessions.AppendEvent(context.Background(), event)
}

func (a *App) appendRpaAssistantGenerationAudit(event rpaassistant.AssistantEvent) {
	redacted, _ := grounding.RedactValue(event.Payload, grounding.Policy{}, nil)
	payload, _ := redacted.(map[string]any)
	eventType := event.Type
	if eventType == "failed" {
		eventType = "error"
	}
	record := store.AssistantEventRecord{
		SessionID: event.SessionID, RequestID: event.RequestID, GlobalSequence: event.Sequence + 1,
		EventType: eventType, Stage: event.Stage, Payload: payload, CreatedAt: time.Now().UTC(),
	}
	if event.Type == "interpretation" && event.Stage == "ready" {
		record.TaskSpec = payload
	}
	if event.Type == "validation" {
		record.Report = payload
	}
	if event.Type == "usage" {
		record.Usage = payload
	}
	if event.Type == "admission" || event.Type == "completed" {
		if admission := auditObject(event.Payload["admission"]); admission != nil {
			record.DefinitionHash, _ = admission["definitionHash"].(string)
			if identity, _ := admission["providerVersion"].(string); identity != "" {
				parts := strings.SplitN(identity, "/", 3)
				if len(parts) > 0 {
					record.Provider = parts[0]
				}
				if len(parts) > 1 {
					record.Model = parts[1]
				}
				if len(parts) > 2 {
					record.Protocol = parts[2]
				}
			}
		}
	}
	a.appendRpaAssistantAudit(record)
}

func auditObject(value any) map[string]any {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	result := map[string]any{}
	if err := json.Unmarshal(encoded, &result); err != nil {
		return nil
	}
	return result
}

func (a *App) repairAttemptsUsed(ctx context.Context, chainID string) int {
	if a == nil || a.rpaAssistant == nil {
		return 0
	}
	a.rpaAssistant.mu.RLock()
	private, _ := a.rpaAssistant.private.(*store.Store)
	a.rpaAssistant.mu.RUnlock()
	if private == nil {
		return 0
	}
	chain, err := private.LoadFailureChain(ctx, chainID, time.Now().UTC())
	if err != nil {
		return 0
	}
	if chain.State == string(repair.ChainExpired) {
		return 0
	}
	return chain.ReservedAttempts
}

func (a *App) repairPriorResults(ctx context.Context, chainID string) []string {
	if a == nil || a.rpaAssistant == nil {
		return nil
	}
	a.rpaAssistant.mu.RLock()
	private, _ := a.rpaAssistant.private.(*store.Store)
	a.rpaAssistant.mu.RUnlock()
	if private == nil {
		return nil
	}
	chain, err := private.LoadFailureChain(ctx, chainID, time.Now().UTC())
	if err != nil || chain.State == string(repair.ChainExpired) {
		return nil
	}
	attempts, err := private.ListRepairAttempts(ctx, chainID)
	if err != nil {
		return nil
	}
	results := make([]string, 0, len(attempts))
	for _, attempt := range attempts {
		results = append(results, fmt.Sprintf("attempt_%d:%s:%s:%s", attempt.Ordinal, attempt.Outcome, attempt.Disposition, attempt.DispositionCode))
	}
	return results
}

func failedRepairStep(run *RpaDesignerRunResult, stepID string) (RpaDesignerStepLog, bool) {
	stepID = strings.TrimSpace(stepID)
	for index := len(run.Steps) - 1; index >= 0; index-- {
		step := run.Steps[index]
		if step.Status == "failed" && (stepID == "" || step.StepID == stepID) {
			return step, true
		}
	}
	return RpaDesignerStepLog{}, false
}

func repairWorkflowNode(definition sharedrpa.WorkflowDefinition, nodeID string) (sharedrpa.WorkflowNode, bool) {
	for _, node := range definition.Nodes {
		if node.ID == nodeID {
			return node, true
		}
	}
	return sharedrpa.WorkflowNode{}, false
}

func repairCatalogNode(catalog sharedrpa.NodeCatalog, nodeType string) (sharedrpa.CatalogNode, bool) {
	for _, node := range catalog.Nodes {
		if node.Type == nodeType {
			return node, true
		}
	}
	return sharedrpa.CatalogNode{}, false
}

func repairNeighborNodeIDs(definition sharedrpa.WorkflowDefinition, nodeID string) []string {
	seen := map[string]bool{}
	for _, edge := range definition.Edges {
		if edge.Source == nodeID && edge.Target != "" {
			seen[edge.Target] = true
		}
		if edge.Target == nodeID && edge.Source != "" {
			seen[edge.Source] = true
		}
	}
	result := make([]string, 0, len(seen))
	for id := range seen {
		result = append(result, id)
	}
	sort.Strings(result)
	return result
}

func repairOperationEmitsTerminal(err error) bool {
	var operationErr *repair.OperationError
	return errors.As(err, &operationErr) && operationErr.TerminalEmitted
}

func repairFailureCode(err error) string {
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var repairErr *repair.Error
	if errors.As(err, &repairErr) {
		return string(repairErr.Code)
	}
	return "repair_failed"
}

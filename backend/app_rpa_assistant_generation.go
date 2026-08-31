package backend

import (
	"context"
	"encoding/json"
	"fmt"

	"trace-browser/backend/internal/rpa/authorization"
	"trace-browser/backend/internal/rpaassistant"
	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/providersettings"
	"trace-browser/backend/internal/rpaassistant/store"
	"trace-browser/backend/internal/transport/protoipc"
)

type rpaAssistantRuntimeInference struct {
	runtime *rpaAssistantRuntime
}

type rpaAssistantRunSnapshotReader struct {
	app *App
}

func (r rpaAssistantRunSnapshotReader) ReadRunSnapshot(ctx context.Context, workflowID string) (authorization.RunSnapshotData, error) {
	if r.app == nil {
		return authorization.RunSnapshotData{}, fmt.Errorf("RPA authorization snapshot reader is unavailable")
	}
	return r.app.readRpaAuthorizationSnapshot(ctx, workflowID)
}

func (i rpaAssistantRuntimeInference) Invoke(ctx context.Context, request providersettings.InferenceRequest, emit func(provider.Event) error) (provider.Result, error) {
	if i.runtime == nil {
		return provider.Result{}, fmt.Errorf("RPA assistant inference is unavailable")
	}
	if err := i.runtime.ensureOpen(ctx); err != nil {
		return provider.Result{}, err
	}
	service, err := i.runtime.service()
	if err != nil {
		return provider.Result{}, err
	}
	inference, ok := service.(providersettings.InferenceService)
	if !ok {
		return provider.Result{}, fmt.Errorf("RPA assistant inference service is unavailable")
	}
	return inference.Invoke(ctx, request, emit)
}

func (r *rpaAssistantRuntime) initializeGeneration(app *App) {
	if r == nil {
		return
	}
	catalog, err := rpaassistant.NewStaticCatalog()
	if err != nil {
		r.generationErr = err
		return
	}
	riskPolicy, err := authorization.DefaultRiskPolicy()
	if err != nil {
		r.generationErr = err
		return
	}
	r.screenshots = rpaassistant.NewScreenshotAuthorizations()
	admissions := rpaassistant.NewMemoryAdmissionStore(rpaassistant.AdmissionStoreOptions{})
	r.generation, r.generationErr = rpaassistant.NewOrchestrator(rpaassistant.OrchestratorOptions{
		Inference: rpaAssistantRuntimeInference{runtime: r}, Context: r.grounding, Catalog: catalog,
		Validator: rpaassistant.StrictValidator{}, RiskPolicy: riskPolicy, RunSnapshots: rpaAssistantRunSnapshotReader{app: app}, Admissions: admissions,
		Screenshots: r.screenshots,
		Emit: func(event rpaassistant.AssistantEvent) {
			if app == nil {
				return
			}
			payload, marshalErr := json.Marshal(event.Payload)
			if marshalErr != nil {
				return
			}
			app.emitProtoEvent(protoipc.EventRpaAssistantGeneration, protoipc.EncodeRpaAssistantGenerationEvent(protoipc.RpaAssistantGenerationEvent{
				SchemaVersion: int32(event.SchemaVersion), SessionID: event.SessionID, RequestID: event.RequestID,
				Sequence: event.Sequence, EventType: event.Type, Stage: event.Stage, Terminal: event.Terminal,
				PayloadJSON: string(payload),
			}))
			app.appendRpaAssistantGenerationAudit(event)
		},
	})
}

func (r *rpaAssistantRuntime) generationService() (*rpaassistant.Orchestrator, error) {
	if r == nil || r.generation == nil {
		return nil, newRpaAssistantError("assistant_unavailable", "Workflow assistant is unavailable.", true, r.generationErr)
	}
	return r.generation, nil
}

func (r *rpaAssistantRuntime) startGeneration(request rpaassistant.GenerationRequest) error {
	service, err := r.generationService()
	if err != nil {
		return err
	}
	if r.app != nil {
		r.app.appendRpaAssistantAudit(store.AssistantEventRecord{
			SessionID: request.SessionID, RequestID: request.RequestID, GlobalSequence: 1,
			EventType: "request", Stage: "accepted", RedactedUserText: redactedRpaAssistantAuditText(request.Prompt),
			WorkflowID: request.WorkflowID,
		})
	}
	return service.StartAsync(context.Background(), request)
}

func (r *rpaAssistantRuntime) submitClarification(input rpaassistant.ClarificationSubmission) error {
	service, err := r.generationService()
	if err != nil {
		return err
	}
	return service.SubmitClarificationAsync(context.Background(), input)
}

func (r *rpaAssistantRuntime) providerChanged() {
	if r != nil && r.generation != nil {
		r.generation.ProviderChanged()
	}
}

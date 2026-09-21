package backend

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"trace-browser/backend/internal/rpa/authorization"
	"trace-browser/backend/internal/rpaassistant"
	"trace-browser/backend/internal/rpaassistant/grounding"
	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/providersettings"
	"trace-browser/backend/internal/rpaassistant/repair"
	"trace-browser/backend/internal/rpaassistant/secretstore"
	"trace-browser/backend/internal/rpaassistant/store"
	"trace-browser/backend/internal/transport/protoipc"
)

const (
	rpaAssistantOperationDiscovery  = "discovery"
	rpaAssistantOperationCapability = "capability_test"
)

type rpaAssistantSettingsService interface {
	Snapshot(context.Context) (providersettings.ProviderSnapshot, error)
	SaveMetadata(context.Context, int64, providersettings.MetadataInput) (providersettings.ProviderSnapshot, error)
	ReplaceKey(context.Context, int64, []byte, providersettings.KeyMode) (providersettings.ProviderSnapshot, error)
	DeleteKey(context.Context, int64) (providersettings.ProviderSnapshot, error)
	Discover(context.Context, providersettings.DiscoveryInput) (provider.DiscoveryResult, error)
	TestCapability(context.Context, providersettings.InferenceCapabilityRequest, func(provider.Event) error) (provider.CapabilityResult, error)
	SaveCapability(context.Context, int64, provider.CapabilityResult) (providersettings.ProviderSnapshot, error)
	PurgeAll(context.Context) error
}

type rpaAssistantPrivateStore interface {
	Path() string
	Close() error
}

type rpaAssistantOpenFunc func(context.Context) (rpaAssistantPrivateStore, rpaAssistantSettingsService, error)

type rpaAssistantRuntime struct {
	mu                      sync.RWMutex
	private                 rpaAssistantPrivateStore
	settings                rpaAssistantSettingsService
	persistent              secretstore.SecretStore
	memoryOnly              secretstore.SecretStore
	operations              *rpaAssistantOperationRegistry
	maintenance             *rpaAssistantMaintenanceCoordinator
	grounding               *grounding.Service
	generation              *rpaassistant.Orchestrator
	repair                  *repair.Service
	repairScopes            *repair.ScopeRegistry
	checkpoints             *repair.CheckpointManager
	resumeAuth              *authorization.ResumeAuthorizationCoordinator
	sessions                *store.SessionStore
	attachments             *rpaassistant.AttachmentService
	screenshots             *rpaassistant.ScreenshotAuthorizations
	generationErr           error
	openStore               rpaAssistantOpenFunc
	removeAll               func(string) error
	emit                    func(protoipc.RpaAssistantProviderOperationEvent)
	purgeCancel             context.CancelFunc
	repairOperationSessions sync.Map
	app                     *App
}

func newRpaAssistantRuntime(app *App) *rpaAssistantRuntime {
	persistent := secretstore.NewKeyringStore()
	memoryOnly := secretstore.NewMemoryOnlyStore()
	adapter := provider.NewAdapter(provider.HTTPConfig{})
	runtime := &rpaAssistantRuntime{
		app:        app,
		persistent: persistent,
		memoryOnly: memoryOnly,
		operations: newRpaAssistantOperationRegistry(),
		removeAll:  os.RemoveAll,
	}
	runtime.checkpoints = repair.NewCheckpointManager(nil, nil)
	runtime.repairScopes = repair.NewScopeRegistry(nil)
	runtime.resumeAuth = authorization.NewResumeAuthorizationCoordinator(runtime.checkpoints, app.rpaTrialPermits, nil)
	runtime.grounding = newRpaAssistantGroundingService(app)
	runtime.openStore = func(ctx context.Context) (rpaAssistantPrivateStore, rpaAssistantSettingsService, error) {
		privateStore, err := store.Open(app.appRoot)
		if err != nil {
			return nil, nil, err
		}
		service, err := providersettings.NewService(ctx, privateStore, persistent, memoryOnly, adapter)
		if err != nil {
			_ = privateStore.Close()
			return nil, nil, err
		}
		return privateStore, service, nil
	}
	runtime.emit = func(event protoipc.RpaAssistantProviderOperationEvent) {
		app.emitProtoEvent(protoipc.EventRpaAssistantProviderOperation, protoipc.EncodeRpaAssistantProviderOperationEvent(event))
	}
	runtime.initializeGeneration(app)
	runtime.maintenance = &rpaAssistantMaintenanceCoordinator{runtime: runtime}
	return runtime
}

func (r *rpaAssistantRuntime) activatePrivateStore(privateStore rpaAssistantPrivateStore) error {
	concrete, ok := privateStore.(*store.Store)
	if !ok || concrete == nil {
		return nil
	}
	var attachments *rpaassistant.AttachmentService
	if r.persistent != nil {
		var err error
		attachments, err = rpaassistant.NewAttachmentService(concrete, r.persistent)
		if err != nil {
			return err
		}
		if r.screenshots != nil {
			r.screenshots.SetAttachmentService(attachments)
		}
		if r.generation != nil {
			r.generation.SetAttachmentService(attachments)
		}
	}
	service, err := repair.NewService(repair.ServiceOptions{
		Inference: rpaAssistantRuntimeInference{runtime: r}, Context: r.grounding, Admissions: r.generation,
		Store: concrete, Screenshots: r.screenshots,
		Checkpoints: r.checkpoints,
		Emit: func(event repair.Event) {
			if r.app != nil {
				r.app.emitRpaAssistantRepairEvent(event)
			}
		},
	})
	if err != nil {
		return err
	}
	r.mu.Lock()
	if r.purgeCancel != nil {
		r.purgeCancel()
	}
	purgeCtx, purgeCancel := context.WithCancel(context.Background())
	r.purgeCancel = purgeCancel
	r.repair = service
	r.sessions = store.NewSessionStore(concrete)
	r.attachments = attachments
	sessions := r.sessions
	r.mu.Unlock()
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case now := <-ticker.C:
				_, _ = sessions.PurgeExpired(context.Background(), now.UTC())
			case <-purgeCtx.Done():
				return
			}
		}
	}()
	return nil
}

func (r *rpaAssistantRuntime) repairService() (*repair.Service, error) {
	if r == nil {
		return nil, newRpaAssistantError("assistant_repair_unavailable", "Assistant repair is unavailable.", true, nil)
	}
	r.mu.RLock()
	service := r.repair
	r.mu.RUnlock()
	if service == nil {
		return nil, newRpaAssistantError("assistant_repair_unavailable", "Assistant repair is unavailable.", true, nil)
	}
	return service, nil
}

func (r *rpaAssistantRuntime) sessionStore() (*store.SessionStore, error) {
	if r == nil {
		return nil, newRpaAssistantError("assistant_sessions_unavailable", "Assistant sessions are unavailable.", true, nil)
	}
	r.mu.RLock()
	sessions := r.sessions
	r.mu.RUnlock()
	if sessions == nil {
		return nil, newRpaAssistantError("assistant_sessions_unavailable", "Assistant sessions are unavailable.", true, nil)
	}
	return sessions, nil
}

func (a *App) initializeRpaAssistant(ctx context.Context) error {
	if a == nil {
		return nil
	}
	if a.rpaAssistant == nil {
		a.rpaAssistant = newRpaAssistantRuntime(a)
	}
	return a.rpaAssistant.ensureOpen(ctx)
}

func (r *rpaAssistantRuntime) ensureOpen(ctx context.Context) error {
	if r == nil || r.maintenance == nil {
		return newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, nil)
	}
	return r.maintenance.EnsureOpen(ctx)
}

func (r *rpaAssistantRuntime) service() (rpaAssistantSettingsService, error) {
	if r == nil {
		return nil, newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, nil)
	}
	r.mu.RLock()
	service := r.settings
	r.mu.RUnlock()
	if service == nil {
		return nil, newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, nil)
	}
	return service, nil
}

func (r *rpaAssistantRuntime) withService(ctx context.Context, requestID string, action func(context.Context, rpaAssistantSettingsService) error) error {
	if r == nil || r.operations == nil {
		return newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, nil)
	}
	if err := r.ensureOpen(ctx); err != nil {
		return err
	}
	operationCtx, done, err := r.operations.begin(ctx, requestID)
	if err != nil {
		return err
	}
	defer done()
	service, err := r.service()
	if err != nil {
		return err
	}
	return action(operationCtx, service)
}

func (r *rpaAssistantRuntime) startDiscovery(input protoipc.RpaAssistantProviderDiscoveryStartRequest) error {
	if r == nil || r.operations == nil {
		return newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, nil)
	}
	if err := r.ensureOpen(context.Background()); err != nil {
		return err
	}
	operationCtx, done, err := r.operations.begin(context.Background(), input.RequestID)
	if err != nil {
		return err
	}
	service, err := r.service()
	if err != nil {
		done()
		return err
	}
	go func() {
		defer done()
		sequence := uint64(1)
		r.emitEvent(protoipc.RpaAssistantProviderOperationEvent{
			SchemaVersion: 1,
			RequestID:     input.RequestID,
			Sequence:      sequence,
			OperationKind: rpaAssistantOperationDiscovery,
			EventType:     string(provider.EventStarted),
			Started:       &protoipc.RpaAssistantStartedEvent{Provider: "openai_compatible"},
		})
		result, discoverErr := service.Discover(operationCtx, providersettings.DiscoveryInput{
			ServiceURL:        input.ServiceURL,
			CurrentModel:      input.CurrentModel,
			ManualModel:       input.ManualModel,
			EndpointOverrides: endpointSetFromProto(input.EndpointOverrides),
		})
		sequence++
		event := protoipc.RpaAssistantProviderOperationEvent{
			SchemaVersion: 1,
			RequestID:     input.RequestID,
			Sequence:      sequence,
			OperationKind: rpaAssistantOperationDiscovery,
			Discovery:     discoveryResultToProto(result),
		}
		if discoverErr == nil {
			event.EventType = string(provider.EventCompleted)
			event.Completed = &protoipc.RpaAssistantCompletedEvent{FinishReason: "discovery_complete"}
		} else {
			applyOperationError(&event, discoverErr, "provider_discovery")
		}
		r.emitEvent(event)
	}()
	return nil
}

func (r *rpaAssistantRuntime) startCapabilityTest(input protoipc.RpaAssistantCapabilityTestStartRequest) error {
	if r == nil || r.operations == nil {
		return newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, nil)
	}
	if err := r.ensureOpen(context.Background()); err != nil {
		return err
	}
	operationCtx, done, err := r.operations.begin(context.Background(), input.RequestID)
	if err != nil {
		return err
	}
	service, err := r.service()
	if err != nil {
		done()
		return err
	}
	go func() {
		defer done()
		stream := newRpaAssistantCapabilityStream(input.RequestID, r.emitEvent)
		result, capabilityErr := service.TestCapability(operationCtx, capabilityRequest(input), stream.accept)
		if capabilityErr == nil {
			_, capabilityErr = service.SaveCapability(operationCtx, input.ExpectedRevision, result)
		}
		stream.finish(result, capabilityErr)
	}()
	return nil
}

func capabilityRequest(input protoipc.RpaAssistantCapabilityTestStartRequest) providersettings.InferenceCapabilityRequest {
	mode := provider.StructuredMode(strings.TrimSpace(input.StructuredMode))
	if mode == "" {
		mode = provider.StructuredJSONSchema
	}
	request := providersettings.InferenceCapabilityRequest{
		ExpectedRevision: input.ExpectedRevision,
		OperationID:      input.RequestID,
		StructuredMode:   mode,
		Messages:         []provider.Message{{Role: provider.RoleUser, Content: "Return one JSON capability check result."}},
		MaxOutputTokens:  64,
	}
	switch mode {
	case provider.StructuredJSONSchema:
		request.JSONSchema = &provider.JSONSchemaDefinition{
			Name:   "trace_capability_check",
			Schema: json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}`),
		}
	case provider.StructuredFunctionTool:
		request.Tool = &provider.FunctionTool{
			Name:       "trace_capability_check",
			Parameters: json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}`),
		}
	}
	return request
}

func (r *rpaAssistantRuntime) cancel(requestID string) bool {
	if r == nil || r.operations == nil {
		return false
	}
	return r.operations.cancel(requestID)
}

func (r *rpaAssistantRuntime) cancelRepair(sessionID, requestID string) bool {
	if r == nil {
		return false
	}
	owner, active := r.repairOperationSessions.Load(strings.TrimSpace(requestID))
	return active && owner == strings.TrimSpace(sessionID) && r.cancel(requestID)
}

func (r *rpaAssistantRuntime) emitEvent(event protoipc.RpaAssistantProviderOperationEvent) {
	if r != nil && r.emit != nil {
		r.emit(event)
	}
}

func (r *rpaAssistantRuntime) close() error {
	if r == nil {
		return nil
	}
	if r.maintenance == nil {
		return newRpaAssistantError("provider_settings_unavailable", "Provider settings are unavailable.", true, nil)
	}
	return r.maintenance.Shutdown(context.Background())
}

func (a *App) shutdownRpaAssistant() {
	if a == nil || a.rpaAssistant == nil {
		return
	}
	_ = a.rpaAssistant.close()
}

type rpaAssistantOperationRegistry struct {
	mu        sync.Mutex
	accepting bool
	shutdown  bool
	active    map[string]context.CancelFunc
	wg        sync.WaitGroup
}

func newRpaAssistantOperationRegistry() *rpaAssistantOperationRegistry {
	return &rpaAssistantOperationRegistry{active: make(map[string]context.CancelFunc)}
}

func (r *rpaAssistantOperationRegistry) begin(parent context.Context, requestID string) (context.Context, func(), error) {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" || len(requestID) > 128 {
		return nil, nil, newRpaAssistantError("invalid_provider_request", "Provider request ID is invalid.", false, nil)
	}
	if parent == nil {
		parent = context.Background()
	}
	r.mu.Lock()
	if !r.accepting || r.shutdown {
		r.mu.Unlock()
		return nil, nil, newRpaAssistantError("provider_maintenance_active", "Provider operations are temporarily unavailable.", true, nil)
	}
	if _, exists := r.active[requestID]; exists {
		r.mu.Unlock()
		return nil, nil, newRpaAssistantError("provider_operation_conflict", "Provider request ID is already active.", false, nil)
	}
	ctx, cancel := context.WithCancel(parent)
	r.active[requestID] = cancel
	r.wg.Add(1)
	r.mu.Unlock()
	var once sync.Once
	done := func() {
		once.Do(func() {
			cancel()
			r.mu.Lock()
			delete(r.active, requestID)
			r.mu.Unlock()
			r.wg.Done()
		})
	}
	return ctx, done, nil
}

func (r *rpaAssistantOperationRegistry) cancel(requestID string) bool {
	r.mu.Lock()
	cancel := r.active[strings.TrimSpace(requestID)]
	r.mu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	return true
}

func (r *rpaAssistantOperationRegistry) stopAndWait(ctx context.Context) error {
	return r.stopAndWaitMode(ctx, false)
}

func (r *rpaAssistantOperationRegistry) shutdownAndWait(ctx context.Context) error {
	return r.stopAndWaitMode(ctx, true)
}

func (r *rpaAssistantOperationRegistry) stopAndWaitMode(ctx context.Context, shutdown bool) error {
	r.mu.Lock()
	r.accepting = false
	if shutdown {
		r.shutdown = true
	}
	cancels := make([]context.CancelFunc, 0, len(r.active))
	for _, cancel := range r.active {
		cancels = append(cancels, cancel)
	}
	r.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *rpaAssistantOperationRegistry) resume() {
	r.mu.Lock()
	if !r.shutdown && len(r.active) == 0 {
		r.accepting = true
	}
	r.mu.Unlock()
}

func (r *rpaAssistantOperationRegistry) pause() {
	r.mu.Lock()
	r.accepting = false
	r.mu.Unlock()
}

type rpaAssistantCapabilityStream struct {
	mu        sync.Mutex
	requestID string
	last      uint64
	terminal  *provider.Event
	closed    bool
	emit      func(protoipc.RpaAssistantProviderOperationEvent)
}

func newRpaAssistantCapabilityStream(requestID string, emit func(protoipc.RpaAssistantProviderOperationEvent)) *rpaAssistantCapabilityStream {
	return &rpaAssistantCapabilityStream{requestID: requestID, emit: emit}
}

func (s *rpaAssistantCapabilityStream) accept(event provider.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || event.OperationID != s.requestID || event.Sequence <= s.last {
		return nil
	}
	s.last = event.Sequence
	if isProviderTerminalEvent(event.Type) {
		copy := event
		s.terminal = &copy
		return nil
	}
	s.emit(providerEventToProto(rpaAssistantOperationCapability, event))
	return nil
}

func (s *rpaAssistantCapabilityStream) finish(result provider.CapabilityResult, operationErr error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	var event protoipc.RpaAssistantProviderOperationEvent
	if s.terminal != nil {
		event = providerEventToProto(rpaAssistantOperationCapability, *s.terminal)
	} else {
		s.last++
		event = protoipc.RpaAssistantProviderOperationEvent{
			SchemaVersion: 1,
			RequestID:     s.requestID,
			Sequence:      s.last,
			OperationKind: rpaAssistantOperationCapability,
		}
	}
	event.Capability = capabilityResultToProto(result)
	if operationErr != nil {
		applyOperationError(&event, operationErr, "provider_capability_test")
	} else if event.EventType == "" {
		event.EventType = string(provider.EventCompleted)
		event.Completed = &protoipc.RpaAssistantCompletedEvent{FinishReason: "capability_test_complete", StructuredMode: string(result.StructuredMode), Protocol: string(result.Protocol)}
	}
	s.emit(event)
}

func providerEventToProto(kind string, event provider.Event) protoipc.RpaAssistantProviderOperationEvent {
	result := protoipc.RpaAssistantProviderOperationEvent{
		SchemaVersion: int32(event.SchemaVersion),
		RequestID:     event.OperationID,
		Sequence:      event.Sequence,
		OperationKind: kind,
		EventType:     string(event.Type),
	}
	if event.Started != nil {
		result.Started = &protoipc.RpaAssistantStartedEvent{Provider: event.Started.Provider, Model: event.Started.Model, Protocol: string(event.Started.Protocol)}
	}
	if event.TextDelta != nil {
		result.TextDelta = event.TextDelta.Delta
	}
	if event.ToolArgumentsDelta != nil {
		result.ToolCallID = event.ToolArgumentsDelta.ToolCallID
		result.ToolArgumentsDelta = event.ToolArgumentsDelta.Delta
	}
	if event.Usage != nil {
		result.Usage = &protoipc.RpaAssistantUsage{InputTokens: event.Usage.InputTokens, OutputTokens: event.Usage.OutputTokens, TotalTokens: event.Usage.TotalTokens}
	}
	if event.Completed != nil {
		result.Completed = &protoipc.RpaAssistantCompletedEvent{FinishReason: event.Completed.FinishReason, StructuredMode: string(event.Completed.StructuredMode), Protocol: string(event.Completed.Protocol)}
	}
	if event.Failed != nil {
		result.Error = &protoipc.RpaAssistantError{SchemaVersion: 1, Code: string(event.Failed.Code), Message: event.Failed.Message, Retriable: event.Failed.Retriable}
	}
	if event.Cancelled != nil {
		result.CancelledStage = event.Cancelled.Stage
	}
	return result
}

func applyOperationError(event *protoipc.RpaAssistantProviderOperationEvent, err error, cancelledStage string) {
	sanitized := sanitizeRpaAssistantError(err)
	if sanitized.code == "cancelled" {
		event.EventType = string(provider.EventCancelled)
		event.CancelledStage = cancelledStage
		event.Error = nil
		return
	}
	event.EventType = string(provider.EventFailed)
	event.Completed = nil
	event.Error = &protoipc.RpaAssistantError{SchemaVersion: 1, Code: sanitized.code, Message: sanitized.message, Retriable: sanitized.retriable}
}

func isProviderTerminalEvent(eventType provider.EventType) bool {
	return eventType == provider.EventCompleted || eventType == provider.EventFailed || eventType == provider.EventCancelled
}

func endpointSetFromProto(input protoipc.RpaAssistantEndpointSet) provider.EndpointSet {
	return provider.EndpointSet{ModelsURL: input.ModelsURL, ResponsesURL: input.ResponsesURL, ChatCompletionsURL: input.ChatCompletionsURL, MessagesURL: input.MessagesURL}
}

func endpointSetToProto(input provider.EndpointSet) protoipc.RpaAssistantEndpointSet {
	return protoipc.RpaAssistantEndpointSet{ModelsURL: input.ModelsURL, ResponsesURL: input.ResponsesURL, ChatCompletionsURL: input.ChatCompletionsURL, MessagesURL: input.MessagesURL}
}

func providerSnapshotToProto(input providersettings.ProviderSnapshot) protoipc.RpaAssistantProviderSnapshot {
	result := protoipc.RpaAssistantProviderSnapshot{
		Revision:                     input.Revision,
		ServiceURL:                   input.ServiceURL,
		Protocol:                     string(input.Protocol),
		Model:                        input.Model,
		Endpoints:                    endpointSetToProto(input.Endpoints),
		ScreenshotPolicy:             string(input.ScreenshotPolicy),
		ConversationRetentionEnabled: input.ConversationRetentionEnabled,
		ConversationRetentionDays:    int32(input.ConversationRetentionDays),
		KeyState:                     string(input.KeyState),
		KeyMask:                      input.KeyMask,
		KeyCleanupPending:            input.KeyCleanupPending,
	}
	if input.Capability != nil {
		result.Capability = capabilityResultToProto(*input.Capability)
	}
	return result
}

func capabilityResultToProto(input provider.CapabilityResult) *protoipc.RpaAssistantCapabilityResult {
	result := &protoipc.RpaAssistantCapabilityResult{
		SchemaVersion:  int32(input.SchemaVersion),
		RequestID:      input.OperationID,
		Supported:      input.Supported,
		Protocol:       string(input.Protocol),
		StructuredMode: string(input.StructuredMode),
	}
	for _, attempt := range input.Attempts {
		result.Attempts = append(result.Attempts, protoipc.RpaAssistantCapabilityAttempt{
			Protocol:     string(attempt.Protocol),
			Endpoint:     attempt.Endpoint,
			StatusCode:   int32(attempt.StatusCode),
			ErrorCode:    string(attempt.ErrorCode),
			ProviderCode: attempt.ProviderCode,
			Supported:    attempt.Supported,
		})
	}
	return result
}

func discoveryResultToProto(input provider.DiscoveryResult) *protoipc.RpaAssistantDiscoveryResult {
	result := &protoipc.RpaAssistantDiscoveryResult{
		ServiceURL:    input.ServiceURL,
		APIRoot:       input.APIRoot,
		Endpoints:     endpointSetToProto(input.Endpoints),
		SelectedModel: input.SelectedModel,
		Warning:       input.Warning,
		Partial:       input.Partial,
	}
	for _, model := range input.Models {
		result.Models = append(result.Models, protoipc.RpaAssistantDiscoveryModel{ID: model.ID, OwnedBy: model.OwnedBy, Available: model.Available, Manual: model.Manual})
	}
	for _, attempt := range input.Attempts {
		result.Attempts = append(result.Attempts, protoipc.RpaAssistantDiscoveryAttempt{
			URL: attempt.URL, Kind: string(attempt.Kind), StatusCode: int32(attempt.StatusCode), ErrorCode: string(attempt.ErrorCode), RedirectedTo: attempt.RedirectedTo,
		})
	}
	return result
}

func privateDirectoryForStore(privateStore rpaAssistantPrivateStore) (string, error) {
	if privateStore == nil || strings.TrimSpace(privateStore.Path()) == "" {
		return "", errors.New("rpa assistant private store path is unavailable")
	}
	return filepath.Dir(privateStore.Path()), nil
}

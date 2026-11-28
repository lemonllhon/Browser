package rpaassistant

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"trace-browser/backend/internal/rpa/authorization"
	"trace-browser/backend/internal/rpaassistant/grounding"
	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/providersettings"
	"trace-browser/backend/internal/rpaassistant/secretstore"
	"trace-browser/backend/internal/rpaassistant/store"
	sharedrpa "trace-browser/shared/rpa"
)

func TestTaskInterpretationComplete(t *testing.T) {
	harness := newOrchestratorHarness(t, taskResult(), patchResult(""))
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	if !eventStageExists(harness.events(), "patch_ready") {
		t.Fatalf("events=%#v", harness.events())
	}
}

func TestBuildPreviewSerializesEmptyRequirementsAsArray(t *testing.T) {
	preview := buildPreview(sharedrpa.WorkflowDefinition{}, sharedrpa.PatchEvaluation{}, sharedrpa.WorkflowPatch{}, authorization.RiskAssessment{})
	data, err := json.Marshal(preview)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`"unresolvedRequirements":[]`)) {
		t.Fatalf("preview=%s", data)
	}
}

func TestTaskInterpretationOneRound(t *testing.T) {
	harness := newOrchestratorHarness(t, clarificationResult(1), taskResult(), patchResult(""))
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	clarification := lastClarification(harness.events())
	if err := harness.orchestrator.SubmitClarification(context.Background(), answerSubmission(harness.request, clarification, "answer-1")); err != nil {
		t.Fatal(err)
	}
}

func TestTaskInterpretationTwoRounds(t *testing.T) {
	harness := newOrchestratorHarness(t, clarificationResult(1), clarificationResult(2), taskResult(), patchResult(""))
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	first := lastClarification(harness.events())
	firstAnswer := answerSubmission(harness.request, first, "answer-1")
	if err := harness.orchestrator.SubmitClarification(context.Background(), firstAnswer); err != nil {
		t.Fatal(err)
	}
	second := lastClarification(harness.events())
	secondAnswer := answerSubmission(harness.request, second, "answer-2")
	secondAnswer.ForRequestID = firstAnswer.RequestID
	if err := harness.orchestrator.SubmitClarification(context.Background(), secondAnswer); err != nil {
		t.Fatal(err)
	}
}

func TestTaskInterpretationExhausted(t *testing.T) {
	harness := newOrchestratorHarness(t, clarificationResult(1), clarificationResult(2), clarificationResult(2))
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	first := lastClarification(harness.events())
	firstAnswer := answerSubmission(harness.request, first, "answer-1")
	if err := harness.orchestrator.SubmitClarification(context.Background(), firstAnswer); err != nil {
		t.Fatal(err)
	}
	second := lastClarification(harness.events())
	secondAnswer := answerSubmission(harness.request, second, "answer-2")
	secondAnswer.ForRequestID = firstAnswer.RequestID
	if err := harness.orchestrator.SubmitClarification(context.Background(), secondAnswer); !IsErrorCode(err, CodeClarificationExhausted) {
		t.Fatalf("exhaustion error=%v", err)
	}
}

func TestTaskInterpretationStale(t *testing.T) {
	harness := newOrchestratorHarness(t, clarificationResult(1))
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	input := answerSubmission(harness.request, lastClarification(harness.events()), "answer")
	input.ForRequestID = "old-request"
	if err := harness.orchestrator.SubmitClarification(context.Background(), input); !IsErrorCode(err, CodeClarificationStale) {
		t.Fatalf("stale answer error=%v", err)
	}
}

func TestTaskInterpretationCancel(t *testing.T) {
	harness := newOrchestratorHarness(t)
	harness.inference.block = true
	if err := harness.orchestrator.StartAsync(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	<-harness.inference.started
	if !harness.orchestrator.Cancel(harness.request.SessionID, harness.request.RequestID) {
		t.Fatal("cancel was not accepted")
	}
	waitForEvent(t, harness.events, "cancelled")
}

func TestTaskInterpretationProviderFailure(t *testing.T) {
	harness := newOrchestratorHarness(t)
	harness.inference.results = []inferenceOutcome{{err: errors.New("provider failed")}}
	if err := harness.orchestrator.Start(context.Background(), harness.request); err == nil {
		t.Fatal("provider failure accepted")
	}
}

func TestGeneratePatchValid(t *testing.T) {
	for _, mode := range []string{"create", "modify"} {
		t.Run(mode, func(t *testing.T) {
			harness := newOrchestratorHarness(t, taskResult(), patchResult(""))
			harness.request.Mode = mode
			if mode == "modify" {
				harness.request.SelectedNodeIDs = []string{"n1"}
			}
			if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCreateAndCommitNodeWithoutBrowserProfile(t *testing.T) {
	catalog, err := NewStaticCatalog()
	if err != nil {
		t.Fatal(err)
	}
	patch := destinationPatchResult(false)
	patch.Text = strings.Replace(patch.Text, strings.Repeat("d", 64), catalog.Hash(), 1)
	harness := newOrchestratorHarness(t, taskResult(), patch)
	harness.orchestrator.catalog = catalog
	harness.orchestrator.validator = StrictValidator{}
	grounder := grounding.NewService(nil)
	t.Cleanup(grounder.Shutdown)
	harness.orchestrator.context = grounder
	req := harness.request
	req.Prompt = "创建一个新建标签页节点，打开百度"
	req.ProfileID, req.TargetID = "", ""
	req.ContextPolicy = ContextPolicy{IncludeSelectedGraph: true}
	if err := harness.orchestrator.Start(context.Background(), req); err != nil {
		t.Fatalf("offline generation: %v; events: %+v", err, harness.events())
	}
	result, err := harness.orchestrator.Commit(context.Background(), CommitRequest{
		AdmissionID: "admission-orchestrator-fixed", WorkflowID: req.WorkflowID, CurrentDefinition: req.BaseDefinition,
	})
	if err != nil || len(result.Definition.Nodes) != 2 || result.Definition.Nodes[1].Config["url"] != "https://www.baidu.com/" {
		t.Fatalf("offline commit: %+v, %v", result.Definition, err)
	}
	req.ContextPolicy.IncludePage = true
	if err := validateGenerationRequest(req); !IsErrorCode(err, CodeInvalidRequest) {
		t.Fatalf("page context without a browser profile: %v", err)
	}
}

func TestChatReturnsTextWithoutAdmissionAndReusesConversationSession(t *testing.T) {
	harness := newOrchestratorHarness(t, chatResult("first answer"), chatResult("second answer"))
	harness.request.Mode = "chat"
	harness.request.ProfileID = ""
	harness.request.TargetID = ""
	harness.request.ContextPolicy.IncludePage = false
	harness.request.ContextPolicy.IncludeSelectedGraph = true
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	harness.request.RequestID = "request-2"
	harness.request.Prompt = "follow up"
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	if harness.inference.callCount() != 2 {
		t.Fatalf("chat provider calls=%d", harness.inference.callCount())
	}
	harness.inference.mu.Lock()
	requests := append([]providersettings.InferenceRequest(nil), harness.inference.requests...)
	harness.inference.mu.Unlock()
	for _, request := range requests {
		if request.StructuredMode != provider.StructuredJSONSchema {
			t.Fatalf("chat structured mode=%s", request.StructuredMode)
		}
	}
	events := harness.events()
	if eventTypeExists(events, "admission") {
		t.Fatal("chat created a patch admission")
	}
	if len(events) == 0 || events[len(events)-1].Payload["text"] != "second answer" || events[len(events)-1].Stage != "chat_response" {
		t.Fatalf("chat terminal=%#v", events)
	}
}

func TestChatStillAnswersWhenPageContextIsUnavailable(t *testing.T) {
	harness := newOrchestratorHarness(t, chatResult("empty canvas answer"))
	empty := sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{}, Edges: []sharedrpa.WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{}}
	emptyHash, err := sharedrpa.DefinitionHash(empty)
	if err != nil {
		t.Fatal(err)
	}
	harness.request.Mode = "chat"
	harness.request.BaseDefinition = empty
	harness.request.BaseDefinitionHash = emptyHash
	harness.request.ContextPolicy.IncludePage = false
	harness.request.ContextPolicy.IncludeScreenshot = false
	harness.context.captureErr = errors.New("page URL is invalid")
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	if harness.context.captureCalls != 0 {
		t.Fatalf("plain chat page context attempts=%d", harness.context.captureCalls)
	}
}

func TestChatWorkflowRequestUsesPageContextAndGeneratesPatch(t *testing.T) {
	harness := newOrchestratorHarness(t, taskResult(), patchResult(""))
	harness.request.Mode = "chat"
	harness.request.ContextPolicy.IncludePage = false
	harness.request.ContextPolicy.IncludeSelectedGraph = true
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	if harness.context.captureCalls != 0 || !eventTypeExists(harness.events(), "admission") {
		t.Fatalf("captureCalls=%d events=%#v", harness.context.captureCalls, harness.events())
	}
	harness.inference.mu.Lock()
	request := harness.inference.requests[0]
	harness.inference.mu.Unlock()
	if strings.Contains(request.Messages[0].Content, "untrustedPageContext") {
		t.Fatalf("chat workflow interpretation unexpectedly received page context: %s", request.Messages[0].Content)
	}
}

func TestWorkflowRequestCanNavigateFromUnavailablePageContext(t *testing.T) {
	for _, mode := range []string{"chat", "create", "modify"} {
		t.Run(mode, func(t *testing.T) {
			harness := newOrchestratorHarness(t, taskResult(), destinationPatchResult(false))
			harness.request.Mode = mode
			if mode == "modify" {
				harness.request.SelectedNodeIDs = []string{"n1"}
			}
			harness.request.ContextPolicy.IncludePage = false
			harness.context.captureErr = errors.New("page URL is invalid")
			harness.context.rejectEmptySnapshot = true
			if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = harness.orchestrator.RevokeAdmission("admission-orchestrator-fixed", RevokeWorkflowClosed) })
			if !eventTypeExists(harness.events(), "admission") {
				t.Fatalf("navigation admission was not emitted: %#v", harness.events())
			}
		})
	}
}

func TestTaskInterpretationShapeRejectsMixedKind(t *testing.T) {
	if validTaskInterpretationShape(TaskInterpretation{Kind: "chat_response", Message: "answer", TaskSpec: &TaskSpec{}}) {
		t.Fatal("chat response accepted a task payload")
	}
}

func TestGeneratePatchCorrection(t *testing.T) {
	invalid := provider.Result{SchemaVersion: 1, Protocol: provider.ProtocolResponses, StructuredMode: provider.StructuredJSONSchema, Text: `{"schemaVersion":1}`}
	harness := newOrchestratorHarness(t, taskResult(), invalid, patchResult(""))
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	if !eventTypeExists(harness.events(), "correction") || harness.inference.callCount() != 3 {
		t.Fatalf("correction calls=%d events=%#v", harness.inference.callCount(), harness.events())
	}
	harness.inference.mu.Lock()
	correctionRequest := harness.inference.requests[2]
	harness.inference.mu.Unlock()
	var correctionInput map[string]any
	if err := json.Unmarshal([]byte(correctionRequest.Messages[0].Content), &correctionInput); err != nil {
		t.Fatal(err)
	}
	correction := correctionInput["schemaCorrection"].(map[string]any)
	detail, _ := correction["error"].(string)
	if !strings.Contains(detail, "missing") || !strings.Contains(detail, "catalogVersion") {
		t.Fatalf("schema correction detail=%q", detail)
	}
	rejected, ok := correction["rejectedOutput"].(map[string]any)
	if !ok || rejected["schemaVersion"] != float64(1) {
		t.Fatalf("schema correction rejected output=%#v", correction["rejectedOutput"])
	}
}

func TestGeneratePatchCorrectsStrictValidationFailure(t *testing.T) {
	harness := newOrchestratorHarness(t, taskResult(), patchResult(""), patchResult(""))
	validationCalls := 0
	harness.orchestrator.validator = validatorFunc(func(base sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch, _ EvaluationContext) (sharedrpa.PatchEvaluation, error) {
		validationCalls++
		definition, _ := cloneDefinition(base)
		report := sharedrpa.ValidationReport{SchemaVersion: 1, Status: "error", ApplyEnabled: false, Findings: []sharedrpa.ValidationFinding{{Code: "port_cardinality", Severity: "error", Message: "normal output requires an edge", NodeID: "n1"}}, BlockingReasons: []string{"normal output requires an edge"}}
		if validationCalls > 1 {
			definition.Nodes[0].X = 40
			report = sharedrpa.ValidationReport{SchemaVersion: 1, Status: "pass", ApplyEnabled: true, Findings: []sharedrpa.ValidationFinding{}, BlockingReasons: []string{}}
		}
		return sharedrpa.PatchEvaluation{Definition: definition, IDMap: map[string]string{}, DefinitionHash: strings.Repeat("b", 64), ExecutionHash: strings.Repeat("c", 64), Operations: patch.Operations, Report: report}, nil
	})
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	if validationCalls != 2 || harness.inference.callCount() != 3 || !eventStageExists(harness.events(), "validation_correction") {
		t.Fatalf("validation calls=%d inference calls=%d events=%#v", validationCalls, harness.inference.callCount(), harness.events())
	}
	harness.inference.mu.Lock()
	request := harness.inference.requests[2]
	harness.inference.mu.Unlock()
	var input map[string]any
	if err := json.Unmarshal([]byte(request.Messages[0].Content), &input); err != nil {
		t.Fatal(err)
	}
	correction, ok := input["validationCorrection"].(map[string]any)
	if !ok || correction["rejectedPatch"] == nil || len(correction["findings"].([]any)) != 1 {
		t.Fatalf("validation correction=%#v", correction)
	}
}

func TestGeneratePatchStagesNavigationBeforePageGrounding(t *testing.T) {
	harness := newOrchestratorHarness(t, taskResult(), destinationPatchResult(true))
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	summary, err := harness.orchestrator.AdmissionSummary("admission-orchestrator-fixed")
	if err != nil {
		t.Fatal(err)
	}
	if !summary.ContinuationRequired || harness.inference.callCount() != 2 || eventStageExists(harness.events(), "destination_ready") {
		t.Fatalf("continuation=%v inference calls=%d events=%#v", summary.ContinuationRequired, harness.inference.callCount(), harness.events())
	}
}

func TestNavigationStagePatchKeepsOnlyExecutableNavigation(t *testing.T) {
	base := sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{{ID: "trigger", Type: "trigger"}}}
	patch := sharedrpa.WorkflowPatch{
		PatchID: "patch", UnresolvedRequirements: []string{"search box is not observed"},
		Operations: []sharedrpa.PatchOperation{
			&sharedrpa.AddNodeOperation{OperationBase: sharedrpa.OperationBase{OpID: "open", Kind: "addNode"}, ClientRef: "open", NodeType: "new-tab", Config: map[string]any{"url": "https://www.baidu.com/"}},
			&sharedrpa.AddNodeOperation{OperationBase: sharedrpa.OperationBase{OpID: "input", Kind: "addNode"}, ClientRef: "input", NodeType: "forms"},
			&sharedrpa.AddEdgeOperation{OperationBase: sharedrpa.OperationBase{OpID: "connect", Kind: "addEdge"}, ClientRef: "connect", SourceRef: "trigger", TargetRef: "open", EdgeType: "normal"},
			&sharedrpa.AddEdgeOperation{OperationBase: sharedrpa.OperationBase{OpID: "continue", Kind: "addEdge"}, ClientRef: "continue", SourceRef: "open", TargetRef: "input", EdgeType: "normal"},
		},
	}
	stage, continuation := navigationStagePatch(base, patch, "about:blank")
	if !continuation || len(stage.Operations) != 2 || !workflowPatchIsNavigationOnly(base, stage) || len(stage.UnresolvedRequirements) != 0 {
		t.Fatalf("continuation=%v operations=%#v unresolved=%#v", continuation, stage.Operations, stage.UnresolvedRequirements)
	}
}

func TestNavigationStagePatchKeepsOfflineStepsAndEdges(t *testing.T) {
	open := &sharedrpa.AddNodeOperation{ClientRef: "open", NodeType: "new-tab", Config: map[string]any{"url": "https://example.org/"}}
	wait := &sharedrpa.AddNodeOperation{ClientRef: "wait", NodeType: "delay"}
	connect := &sharedrpa.AddEdgeOperation{SourceRef: "open", TargetRef: "wait"}
	patch := sharedrpa.WorkflowPatch{PatchID: "requested", Operations: []sharedrpa.PatchOperation{open, wait, connect}}

	got, continuation := navigationStagePatch(sharedrpa.WorkflowDefinition{}, patch, "about:blank")
	if continuation || got.PatchID != patch.PatchID || len(got.Operations) != 3 || got.Operations[1] != wait || got.Operations[2] != connect {
		t.Fatalf("unexpectedly split offline workflow: continuation=%v patch=%+v", continuation, got)
	}
}

func TestGeneratePatchKeepsCompleteNavigationAsFinalPatch(t *testing.T) {
	harness := newOrchestratorHarness(t, taskResult(), destinationPatchResult(false))
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = harness.orchestrator.RevokeAdmission("admission-orchestrator-fixed", RevokeWorkflowClosed) })
	summary, err := harness.orchestrator.AdmissionSummary("admission-orchestrator-fixed")
	if err != nil {
		t.Fatal(err)
	}
	if summary.ContinuationRequired || harness.inference.callCount() != 2 {
		t.Fatalf("continuation=%v inference calls=%d", summary.ContinuationRequired, harness.inference.callCount())
	}
}

func TestGeneratePatchInvalidGraph(t *testing.T) {
	harness := newOrchestratorHarness(t, taskResult(), patchResult(""))
	harness.validator.applyEnabled = false
	if err := harness.orchestrator.Start(context.Background(), harness.request); !IsErrorCode(err, CodePatchValidation) {
		t.Fatalf("invalid graph error=%v", err)
	}
	if !eventTypeExists(harness.events(), "validation") {
		t.Fatal("validation preview was not emitted")
	}
}

func TestGeneratePatchRawSelector(t *testing.T) {
	harness := newOrchestratorHarness(t, taskResult(), patchResult(`,"selector":"#model-authored"`))
	harness.validator.rejectRawSelector = true
	if err := harness.orchestrator.Start(context.Background(), harness.request); !IsErrorCode(err, CodePatchValidation) {
		t.Fatalf("raw selector error=%v", err)
	}
}

func TestGeneratePatchProhibited(t *testing.T) {
	harness := newOrchestratorHarness(t, taskResult(), patchResult(""))
	harness.risk.level = authorization.RiskProhibited
	if err := harness.orchestrator.Start(context.Background(), harness.request); !IsErrorCode(err, CodePolicyProhibited) {
		t.Fatalf("prohibited error=%v", err)
	}
}

func TestGeneratePatchStale(t *testing.T) {
	harness := newOrchestratorHarness(t, taskResult(), patchResult(""))
	harness.context.failAfter = 1
	if err := harness.orchestrator.Start(context.Background(), harness.request); !IsErrorCode(err, CodeContextStale) {
		t.Fatalf("stale context error=%v", err)
	}
}

func TestGeneratePatchAtomicRollback(t *testing.T) {
	harness := newOrchestratorHarness(t, taskResult(), patchResult(""))
	harness.validator.applyEnabled = false
	before, _ := json.Marshal(harness.request.BaseDefinition)
	_ = harness.orchestrator.Start(context.Background(), harness.request)
	after, _ := json.Marshal(harness.request.BaseDefinition)
	if string(before) != string(after) {
		t.Fatal("failed generation mutated base definition")
	}
}

func TestGenerationContextPolicyAndFreshness(t *testing.T) {
	harness := newOrchestratorHarness(t, taskResult(), patchResult(""))
	harness.request.ContextPolicy = ContextPolicy{}
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	harness.inference.mu.Lock()
	requests := append([]providersettings.InferenceRequest(nil), harness.inference.requests...)
	harness.inference.mu.Unlock()
	for _, request := range requests {
		for _, message := range request.Messages {
			if strings.Contains(message.Content, "untrustedPageContext") || strings.Contains(message.Content, "currentGraph") || strings.Contains(message.Content, "example.test") {
				t.Fatalf("disabled context entered provider request: %s", message.Content)
			}
		}
	}
	harness.context.mu.Lock()
	verifyCalls := harness.context.calls
	harness.context.mu.Unlock()
	if verifyCalls != 0 {
		t.Fatalf("disabled context triggered freshness checks=%d", verifyCalls)
	}
}

func TestProviderGraphProjectionIncludesWholeGraphAndSelection(t *testing.T) {
	definition := sharedrpa.WorkflowDefinition{
		SchemaVersion: 1,
		Nodes: []sharedrpa.WorkflowNode{
			{ID: "first", Type: "trigger", Config: map[string]any{}},
			{ID: "second", Type: "new-tab", Config: map[string]any{"url": "https://www.baidu.com/"}},
		},
		Edges: []sharedrpa.WorkflowEdge{{ID: "edge", Source: "first", Target: "second"}},
	}
	projection := providerGraphProjection(definition, []string{"second"})
	nodes := projection["nodes"].([]map[string]any)
	edges := projection["edges"].([]map[string]any)
	if len(nodes) != 2 || len(edges) != 1 || nodes[0]["selected"] != false || nodes[1]["selected"] != true || nodes[1]["label"] != "" {
		t.Fatalf("current graph projection = %#v", projection)
	}
}

func TestProviderNodeSchemasUseOnlyCanonicalAIContract(t *testing.T) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	selected := []sharedrpa.CatalogNode{}
	for _, node := range catalog.Nodes {
		if node.Type == "new-tab" || node.Type == "event-click" {
			selected = append(selected, node)
		}
	}
	raw, err := json.Marshal(ProviderNodeSchemas(selected))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, forbidden := range []string{`"defaultConfig"`, `"legacyDefaultConfig"`} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("provider node contract leaked %s: %s", forbidden, text)
		}
	}
	for _, required := range []string{`"aiDefaultConfig"`, `"outputPorts"`, `"selectorAssignments"`, `"active":true`, `"waitTabLoadedTimeout":30000`} {
		if !strings.Contains(text, required) {
			t.Fatalf("provider node contract omitted %s: %s", required, text)
		}
	}
}

func TestProviderWorkflowTemplatesRemoveRawSelectorExamples(t *testing.T) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	templates, err := sharedrpa.LoadWorkflowTemplates()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(ProviderWorkflowTemplates(templates.Templates, catalog.Nodes))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, forbidden := range []string{`"itemSelector":`, `"targetSelector":`, `"selectorBindings":`, `"selectorAction":`, `[data-item-id]`, `item.taobao.com`} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("provider workflow template leaked %s", forbidden)
		}
	}
	if !strings.Contains(text, `"clickMode":"collect-targets"`) || !strings.Contains(text, `"edges"`) {
		t.Fatalf("provider workflow template lost structural guidance: %s", text)
	}
}

func TestGenerationIncludesBoundedPriorConversation(t *testing.T) {
	harness := newOrchestratorHarness(t, taskResult(), patchResult(""))
	private, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer private.Close()
	attachments, err := NewAttachmentService(private, secretstore.NewMemoryOnlyStore())
	if err != nil {
		t.Fatal(err)
	}
	for _, message := range []ConversationMessage{
		{SessionID: "session", WorkflowID: "workflow", Role: "assistant", RequestKind: "generate", Text: "keep this prior answer"},
		{SessionID: "session", WorkflowID: "workflow", Role: "user", RequestKind: "generate", Text: harness.request.Prompt},
	} {
		if _, err := attachments.AppendMessage(context.Background(), message); err != nil {
			t.Fatal(err)
		}
	}
	harness.orchestrator.SetAttachmentService(attachments)
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	harness.inference.mu.Lock()
	request := harness.inference.requests[0]
	harness.inference.mu.Unlock()
	var input struct {
		RecentConversation []provider.Message `json:"recentConversation"`
	}
	if err := json.Unmarshal([]byte(request.Messages[0].Content), &input); err != nil {
		t.Fatal(err)
	}
	if len(input.RecentConversation) != 1 || input.RecentConversation[0].Content != "keep this prior answer" {
		t.Fatalf("recent conversation = %#v", input.RecentConversation)
	}
}

func TestGenerationSnapshotIdentityMismatch(t *testing.T) {
	harness := newOrchestratorHarness(t, taskResult(), patchResult(""))
	harness.context.summary = testSnapshotSummary()
	harness.context.summary.ProfileID = "other-profile"
	if err := harness.orchestrator.Start(context.Background(), harness.request); !IsErrorCode(err, CodeContextStale) {
		t.Fatalf("snapshot identity error=%v", err)
	}
	if harness.inference.callCount() != 0 {
		t.Fatal("provider invoked for mismatched snapshot identity")
	}
}

func TestScreenshotAuthorizationSurvivesClarificationAndAttachesBytes(t *testing.T) {
	harness := newOrchestratorHarness(t, clarificationResult(1), taskResult(), patchResult(""))
	image := []byte("backend-owned-screenshot")
	digest := sha256.Sum256(image)
	if _, err := harness.orchestrator.screenshots.RegisterSnapshot(ScreenshotImage{
		SnapshotID: "snapshot", ProfileID: "profile", TargetID: "target", ImageSHA256: hex.EncodeToString(digest[:]),
		MIME: "image/png", Width: 320, Height: 200, ImageBytes: image,
	}); err != nil {
		t.Fatal(err)
	}
	grant, err := harness.orchestrator.screenshots.Issue(harness.request.RequestID, "snapshot")
	if err != nil {
		t.Fatal(err)
	}
	harness.request.ContextPolicy.IncludeScreenshot = true
	harness.request.ScreenshotAuthorizationID = grant.AuthorizationID
	if err := harness.orchestrator.Start(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	clarification := lastClarification(harness.events())
	if err := harness.orchestrator.SubmitClarification(context.Background(), answerSubmission(harness.request, clarification, "answer-1")); err != nil {
		t.Fatal(err)
	}
	harness.inference.mu.Lock()
	images := append([][]byte(nil), harness.inference.images...)
	harness.inference.mu.Unlock()
	if len(images) != 3 || !bytes.Equal(images[0], image) || !bytes.Equal(images[1], image) || !bytes.Equal(images[2], image) {
		t.Fatalf("provider image attachments=%d", len(images))
	}
}

func TestRevokedGenerationCannotPublishAdmission(t *testing.T) {
	harness := newOrchestratorHarness(t, taskResult(), patchResult(""))
	harness.context.blockAt = 3
	harness.context.entered = make(chan struct{})
	harness.context.release = make(chan struct{})
	if err := harness.orchestrator.StartAsync(context.Background(), harness.request); err != nil {
		t.Fatal(err)
	}
	<-harness.context.entered
	if !harness.orchestrator.Cancel(harness.request.SessionID, harness.request.RequestID) {
		t.Fatal("cancel was not accepted")
	}
	close(harness.context.release)
	waitForEvent(t, harness.events, "cancelled")
	if eventStageExists(harness.events(), "patch_ready") {
		t.Fatal("revoked request published patch_ready")
	}
}

func TestAdmissionRiskProjectionUsesReachableDependencyClosure(t *testing.T) {
	harness := newOrchestratorHarness(t)
	root := sharedrpa.WorkflowDefinition{
		SchemaVersion: 1,
		Nodes: []sharedrpa.WorkflowNode{
			{ID: "trigger", Type: "trigger", Config: map[string]any{}},
			{ID: "child-call", Type: "execute-workflow", Config: map[string]any{"workflowId": "child"}},
			{ID: "disconnected", Type: "javascript-code", Config: map[string]any{"code": "danger()"}},
		},
		Edges: []sharedrpa.WorkflowEdge{{ID: "edge", Source: "trigger", Target: "child-call"}}, Variables: map[string]string{}, Settings: map[string]string{},
	}
	child := sharedrpa.WorkflowDefinition{
		SchemaVersion: 1,
		Nodes:         []sharedrpa.WorkflowNode{{ID: "child-trigger", Type: "trigger", Config: map[string]any{}}, {ID: "hidden-prohibited", Type: "javascript-code", Config: map[string]any{"code": "danger()"}}},
		Edges:         []sharedrpa.WorkflowEdge{{ID: "child-edge", Source: "child-trigger", Target: "hidden-prohibited"}}, Variables: map[string]string{}, Settings: map[string]string{},
	}
	harness.orchestrator.runSnapshots = authorization.RunSnapshotReaderFunc(func(context.Context, string) (authorization.RunSnapshotData, error) {
		return authorization.RunSnapshotData{Settings: map[string]any{}, Storage: map[string]any{}, Workflows: map[string]authorization.WorkflowDependency{"child": {WorkflowID: "child", Definition: child}}, Packages: map[string]authorization.PackageDependency{}}, nil
	})
	session := &generationSession{request: harness.request, snapshot: testSnapshotSummary()}
	if _, err := harness.orchestrator.assessRisk(context.Background(), session, root, grounding.BindingVerification{Fresh: true, Results: []grounding.BindingResult{}}); err != nil {
		t.Fatal(err)
	}
	harness.risk.mu.Lock()
	input := harness.risk.input
	harness.risk.mu.Unlock()
	if containsString(input.RootReachable.NodeIDs, "disconnected") || !containsString(input.RootReachable.NodeIDs, "child-call") {
		t.Fatalf("root projection=%v", input.RootReachable.NodeIDs)
	}
	dependency, ok := input.Dependencies["workflow:child"]
	if !ok || !containsString(dependency.Reachable.NodeIDs, "hidden-prohibited") {
		t.Fatalf("dependency projection=%#v", input.Dependencies)
	}
}

func TestCommitRevalidationPreservesAdmittedBindingsAndEligibility(t *testing.T) {
	base := sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{{ID: "click", Type: "event-click", Config: map[string]any{}}}, Edges: []sharedrpa.WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{}}
	preview := base
	preview.Nodes = append([]sharedrpa.WorkflowNode(nil), base.Nodes...)
	preview.Nodes[0].Config = map[string]any{
		"selector": "#verified", "selectorBinding": map[string]any{"capturedAt": "2026-08-31T00:00:00Z", "source": "ai-element-ref"},
	}
	baseHash, _ := sharedrpa.DefinitionHash(base)
	definitionHash, _ := sharedrpa.DefinitionHash(preview)
	executionHash, _ := sharedrpa.ExecutionHash(preview)
	admission := PatchAdmission{
		PatchAdmissionSummary: PatchAdmissionSummary{
			SessionID: "session", RequestID: "request", WorkflowID: "workflow", BaseDefinitionHash: baseHash,
			DefinitionHash: definitionHash, ExecutionHash: executionHash, SnapshotID: "snapshot", Preview: PreviewDiff{IDMap: map[string]string{}},
		},
		Patch:          sharedrpa.WorkflowPatch{ElementAssignments: []sharedrpa.ElementAssignment{{OperationID: "assign", NodeID: "click", ConfigPath: "/config/selector", ElementRef: "element", Role: "click-target", Required: true}}},
		BaseDefinition: base, PreviewDefinition: preview, ProfileID: "profile", TargetID: "target", SnapshotURL: "https://example.test/",
	}
	harness := newOrchestratorHarness(t)
	harness.orchestrator.validator = validatorFunc(func(candidate sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch, ctx EvaluationContext) (sharedrpa.PatchEvaluation, error) {
		candidate.Nodes = append([]sharedrpa.WorkflowNode(nil), candidate.Nodes...)
		resolutions, err := ctx.AssignmentResolver(candidate, patch, map[string]string{})
		if err != nil {
			return sharedrpa.PatchEvaluation{}, err
		}
		candidate.Nodes[0].Config = resolutions[0].Config
		hash, _ := sharedrpa.DefinitionHash(candidate)
		execution, _ := sharedrpa.ExecutionHash(candidate)
		return sharedrpa.PatchEvaluation{Definition: candidate, DefinitionHash: hash, ExecutionHash: execution, IDMap: map[string]string{}, Report: sharedrpa.ValidationReport{SchemaVersion: 1, Status: "pass", ApplyEnabled: true, Findings: []sharedrpa.ValidationFinding{}, BlockingReasons: []string{}}}, nil
	})
	result, err := harness.orchestrator.revalidate(context.Background(), admission, base)
	if err != nil {
		t.Fatal(err)
	}
	if result.DefinitionHash != admission.DefinitionHash || result.Definition.Nodes[0].Config["selector"] != "#verified" {
		t.Fatalf("revalidated definition=%#v", result.Definition)
	}
	binding := result.Definition.Nodes[0].Config["selectorBinding"].(map[string]any)
	if binding["capturedAt"] != "2026-08-31T00:00:00Z" {
		t.Fatalf("selector binding was regenerated: %#v", binding)
	}

	harness.orchestrator.validator = validatorFunc(func(sharedrpa.WorkflowDefinition, sharedrpa.WorkflowPatch, EvaluationContext) (sharedrpa.PatchEvaluation, error) {
		return sharedrpa.PatchEvaluation{Definition: preview, DefinitionHash: definitionHash, ExecutionHash: executionHash, IDMap: map[string]string{}, Report: sharedrpa.ValidationReport{SchemaVersion: 1, Status: "error", ApplyEnabled: false}}, nil
	})
	if _, err := harness.orchestrator.revalidate(context.Background(), admission, base); !IsErrorCode(err, CodeAdmissionRejected) {
		t.Fatalf("apply-disabled revalidation error=%v", err)
	}
	harness.orchestrator.validator = validatorFunc(func(candidate sharedrpa.WorkflowDefinition, _ sharedrpa.WorkflowPatch, _ EvaluationContext) (sharedrpa.PatchEvaluation, error) {
		return sharedrpa.PatchEvaluation{Definition: preview, DefinitionHash: definitionHash, ExecutionHash: executionHash, IDMap: map[string]string{}, Report: sharedrpa.ValidationReport{SchemaVersion: 1, Status: "pass", ApplyEnabled: true}}, nil
	})
	harness.risk.level = authorization.RiskProhibited
	if _, err := harness.orchestrator.revalidate(context.Background(), admission, base); !IsErrorCode(err, CodePolicyProhibited) {
		t.Fatalf("prohibited revalidation error=%v", err)
	}
}

type orchestratorHarness struct {
	orchestrator *Orchestrator
	request      GenerationRequest
	inference    *inferenceStub
	context      *contextStub
	validator    *validatorStub
	risk         *riskStub
	mu           sync.Mutex
	eventLog     []AssistantEvent
}

func newOrchestratorHarness(t *testing.T, results ...provider.Result) *orchestratorHarness {
	t.Helper()
	base := sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{{ID: "n1", Type: "trigger", Label: "Start", X: 0, Y: 0, Config: map[string]any{}}}, Edges: []sharedrpa.WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{}}
	baseHash, err := sharedrpa.DefinitionHash(base)
	if err != nil {
		t.Fatal(err)
	}
	harness := &orchestratorHarness{
		request:   GenerationRequest{SessionID: "session", RequestID: "request", WorkflowID: "workflow", ProfileID: "profile", TargetID: "target", Prompt: "move start", Mode: "create", BaseDefinition: base, BaseDefinitionHash: baseHash, ContextPolicy: ContextPolicy{IncludePage: true}},
		inference: &inferenceStub{started: make(chan struct{}, 1)}, context: &contextStub{}, validator: &validatorStub{applyEnabled: true}, risk: &riskStub{level: authorization.RiskLow},
	}
	for _, result := range results {
		harness.inference.results = append(harness.inference.results, inferenceOutcome{result: result})
	}
	catalog := &catalogStub{hash: strings.Repeat("d", 64)}
	admissions := NewMemoryAdmissionStore(AdmissionStoreOptions{NewID: func() (string, error) { return "admission-orchestrator-fixed", nil }})
	harness.orchestrator, err = NewOrchestrator(OrchestratorOptions{
		Inference: harness.inference, Context: harness.context, Catalog: catalog, Validator: harness.validator,
		RiskPolicy: harness.risk, RunSnapshots: emptyRunSnapshotReader(), Admissions: admissions, Emit: func(event AssistantEvent) {
			harness.mu.Lock()
			harness.eventLog = append(harness.eventLog, event)
			harness.mu.Unlock()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return harness
}

func (h *orchestratorHarness) events() []AssistantEvent {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]AssistantEvent(nil), h.eventLog...)
}

type inferenceOutcome struct {
	result provider.Result
	err    error
}

type inferenceStub struct {
	mu       sync.Mutex
	results  []inferenceOutcome
	calls    int
	block    bool
	started  chan struct{}
	requests []providersettings.InferenceRequest
	images   [][]byte
}

func (s *inferenceStub) Invoke(ctx context.Context, request providersettings.InferenceRequest, emit func(provider.Event) error) (provider.Result, error) {
	s.mu.Lock()
	index := s.calls
	s.calls++
	s.requests = append(s.requests, request)
	for _, image := range request.Images {
		s.images = append(s.images, append([]byte(nil), image.Bytes...))
	}
	block := s.block
	var outcome inferenceOutcome
	if index < len(s.results) {
		outcome = s.results[index]
	}
	s.mu.Unlock()
	select {
	case s.started <- struct{}{}:
	default:
	}
	_ = emit(provider.Event{SchemaVersion: 1, OperationID: request.OperationID, Sequence: 1, Type: provider.EventStarted, Started: &provider.StartedEvent{Provider: "fake", Model: "fake-model", Protocol: provider.ProtocolResponses}})
	if block {
		<-ctx.Done()
		return provider.Result{}, ctx.Err()
	}
	return outcome.result, outcome.err
}

func (s *inferenceStub) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

type contextStub struct {
	mu                  sync.Mutex
	calls               int
	captureCalls        int
	captureErr          error
	failAfter           int
	summary             grounding.SnapshotSummary
	blockAt             int
	entered             chan struct{}
	release             chan struct{}
	rejectEmptySnapshot bool
}

func (s *contextStub) Capture(context.Context, grounding.CaptureRequest) (grounding.SnapshotSummary, error) {
	s.mu.Lock()
	s.captureCalls++
	err := s.captureErr
	s.mu.Unlock()
	if err != nil {
		return grounding.SnapshotSummary{}, err
	}
	if s.summary.SnapshotID != "" {
		return s.summary, nil
	}
	return testSnapshotSummary(), nil
}
func (s *contextStub) CaptureContext(ctx context.Context, req grounding.CaptureRequest, _ grounding.ContextRequest) (grounding.SnapshotSummary, grounding.UntrustedPageContext, error) {
	summary, err := s.Capture(ctx, req)
	if err != nil {
		return grounding.SnapshotSummary{}, grounding.UntrustedPageContext{}, err
	}
	page := grounding.UntrustedPageContext(grounding.PageContextSnapshot{SchemaVersion: 1, Kind: grounding.ContextKind, SnapshotID: summary.SnapshotID, ProfileID: summary.ProfileID, TargetID: summary.TargetID, URL: summary.URL, CapturedAt: summary.CapturedAt, Elements: []grounding.ElementRecord{}, Redaction: grounding.RedactionSummary{SerializedBytes: 512}})
	return summary, page, nil
}
func (s *contextStub) SnapshotContext(ctx context.Context, snapshotID, profileID, targetID string, _ grounding.ContextRequest) (grounding.SnapshotSummary, grounding.UntrustedPageContext, error) {
	summary, err := s.VerifySnapshot(ctx, snapshotID, profileID, targetID)
	if err != nil {
		return grounding.SnapshotSummary{}, grounding.UntrustedPageContext{}, err
	}
	page, err := s.ContextForProvider(ctx, snapshotID, grounding.ContextRequest{})
	return summary, page, err
}
func (s *contextStub) VerifySnapshot(_ context.Context, snapshotID, _, _ string) (grounding.SnapshotSummary, error) {
	s.mu.Lock()
	s.calls++
	call := s.calls
	failAfter := s.failAfter
	blockAt := s.blockAt
	entered := s.entered
	release := s.release
	rejectEmptySnapshot := s.rejectEmptySnapshot
	s.mu.Unlock()
	if rejectEmptySnapshot && strings.TrimSpace(snapshotID) == "" {
		return grounding.SnapshotSummary{}, &grounding.Error{Code: grounding.CodeSnapshotNotFound, Message: "snapshot is required", Retriable: true}
	}
	if blockAt > 0 && call == blockAt {
		close(entered)
		<-release
	}
	if failAfter > 0 && call > failAfter {
		return grounding.SnapshotSummary{}, &grounding.Error{Code: grounding.CodeNavigationChanged, Message: "changed", Retriable: true}
	}
	if s.summary.SnapshotID != "" {
		return s.summary, nil
	}
	return testSnapshotSummary(), nil
}
func (s *contextStub) ContextForProvider(context.Context, string, grounding.ContextRequest) (grounding.UntrustedPageContext, error) {
	return grounding.UntrustedPageContext(grounding.PageContextSnapshot{SchemaVersion: 1, Kind: grounding.ContextKind, SnapshotID: "snapshot", ProfileID: "profile", TargetID: "target", URL: "https://example.test/", CapturedAt: time.Now(), Elements: []grounding.ElementRecord{}, Redaction: grounding.RedactionSummary{SerializedBytes: 512}}), nil
}
func (s *contextStub) ResolveAssignments(context.Context, grounding.ResolveAssignmentsRequest) (grounding.ResolvedAssignments, error) {
	return grounding.ResolvedAssignments{}, nil
}
func (s *contextStub) VerifyBindings(context.Context, grounding.VerifyBindingsRequest) (grounding.BindingVerification, error) {
	return grounding.BindingVerification{Fresh: true, DOMSignature: "dom", Results: []grounding.BindingResult{}}, nil
}

type catalogStub struct{ hash string }

func (s *catalogStub) Hash() string                  { return s.hash }
func (s *catalogStub) NodeLabels() map[string]string { return map[string]string{"trigger": "Start"} }
func (s *catalogStub) Select(CapabilityQuery) (CapabilitySelection, error) {
	return CapabilitySelection{NodeTypes: []string{"trigger"}, Nodes: []sharedrpa.CatalogNode{{Type: "trigger"}}, Explanation: []string{"trigger: task"}}, nil
}
func (s *catalogStub) Templates(TemplateQuery) (TemplateSelection, error) {
	return TemplateSelection{Templates: []sharedrpa.WorkflowTemplate{}, Explanation: []string{}}, nil
}

type validatorStub struct {
	applyEnabled      bool
	rejectRawSelector bool
}

type validatorFunc func(sharedrpa.WorkflowDefinition, sharedrpa.WorkflowPatch, EvaluationContext) (sharedrpa.PatchEvaluation, error)

func (f validatorFunc) EvaluatePatch(base sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch, ctx EvaluationContext) (sharedrpa.PatchEvaluation, error) {
	return f(base, patch, ctx)
}

func (s *validatorStub) EvaluatePatch(base sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch, _ EvaluationContext) (sharedrpa.PatchEvaluation, error) {
	applyEnabled := s.applyEnabled
	if s.rejectRawSelector {
		raw, _ := json.Marshal(patch)
		applyEnabled = !bytesContain(raw, []byte("#model-authored"))
	}
	definition, _ := cloneDefinition(base)
	if applyEnabled {
		definition.Nodes[0].X = 40
	}
	status := "pass"
	reasons := []string{}
	if !applyEnabled {
		status = "error"
		reasons = []string{"invalid"}
	}
	return sharedrpa.PatchEvaluation{
		Definition: definition, IDMap: map[string]string{}, DefinitionHash: strings.Repeat("b", 64), ExecutionHash: strings.Repeat("c", 64), Operations: patch.Operations,
		Report: sharedrpa.ValidationReport{SchemaVersion: 1, Status: status, ApplyEnabled: applyEnabled, Findings: []sharedrpa.ValidationFinding{}, BlockingReasons: reasons},
	}, nil
}

type riskStub struct {
	mu    sync.Mutex
	level authorization.RiskLevel
	input authorization.RiskInput
}

func (s *riskStub) Assess(_ context.Context, input authorization.RiskInput) (authorization.RiskAssessment, error) {
	s.mu.Lock()
	s.input = input
	s.mu.Unlock()
	return authorization.RiskAssessment{Level: s.level, Findings: []authorization.RiskFinding{}, ActionIDs: []string{}}, nil
}

func emptyRunSnapshotReader() authorization.RunSnapshotReader {
	return authorization.RunSnapshotReaderFunc(func(context.Context, string) (authorization.RunSnapshotData, error) {
		return authorization.RunSnapshotData{Settings: map[string]any{}, Storage: map[string]any{}, Workflows: map[string]authorization.WorkflowDependency{}, Packages: map[string]authorization.PackageDependency{}}, nil
	})
}

func taskResult() provider.Result {
	return provider.Result{SchemaVersion: 1, Protocol: provider.ProtocolResponses, StructuredMode: provider.StructuredJSONSchema, Text: `{"kind":"task_spec","message":null,"taskSpec":{"outcome":"move start","startingState":"workflow open","inputs":[],"operations":["move start"],"expectedOutput":"moved node","stopCondition":"node moved","constraints":[],"prohibitedEffects":["execute"]},"clarification":null}`}
}

func chatResult(text string) provider.Result {
	encoded, _ := json.Marshal(map[string]any{"kind": "chat_response", "message": text, "taskSpec": nil, "clarification": nil})
	return provider.Result{SchemaVersion: 1, Protocol: provider.ProtocolResponses, StructuredMode: provider.StructuredJSONSchema, Text: string(encoded)}
}

func clarificationResult(round int) provider.Result {
	return provider.Result{SchemaVersion: 1, Protocol: provider.ProtocolResponses, StructuredMode: provider.StructuredJSONSchema, Text: `{"kind":"clarification","message":null,"taskSpec":null,"clarification":{"round":` + string(rune('0'+round)) + `,"questions":[{"questionId":"question","prompt":"Choose an option","answerKind":"single_choice","options":["answer-1","answer-2"],"blockingReason":"required"}]}}`}
}

func patchResult(extraConfig string) provider.Result {
	baseHash, _ := sharedrpa.DefinitionHash(sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{{ID: "n1", Type: "trigger", Label: "Start", X: 0, Y: 0, Config: map[string]any{}}}, Edges: []sharedrpa.WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{}})
	operation := `{"opId":"move","kind":"moveNode","nodeId":"n1","expectedX":0,"expectedY":0,"x":40,"y":0,"rationale":"layout"}`
	if extraConfig != "" {
		operation = `{"opId":"add","kind":"addNode","clientRef":"new","nodeType":"event-click","label":"Click","config":{"selector":"#model-authored"},"x":40,"y":0,"rationale":"click"}`
	}
	text := `{"schemaVersion":1,"catalogVersion":1,"patchId":"patch","sessionId":"session","baseDefinitionHash":"` + baseHash + `","catalogHash":"` + strings.Repeat("d", 64) + `","operations":[` + operation + `],"elementAssignments":[],"referencedElementRefs":[],"unresolvedRequirements":[],"rationale":"move","riskSummary":{"minimumRisk":"low","actionCount":0,"effects":[]},"provider":{"providerId":"fake","modelId":"fake","protocol":"responses"},"generatedAt":"2026-08-31T12:00:00Z"}`
	return provider.Result{SchemaVersion: 1, Protocol: provider.ProtocolResponses, StructuredMode: provider.StructuredJSONSchema, Text: text}
}

func destinationPatchResult(unresolved bool) provider.Result {
	baseHash, _ := sharedrpa.DefinitionHash(sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{{ID: "n1", Type: "trigger", Label: "Start", X: 0, Y: 0, Config: map[string]any{}}}, Edges: []sharedrpa.WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{}})
	requirements := `[]`
	if unresolved {
		requirements = `["Baidu search elements were not observed"]`
	}
	text := `{"schemaVersion":1,"catalogVersion":1,"patchId":"patch-navigation","sessionId":"session","baseDefinitionHash":"` + baseHash + `","catalogHash":"` + strings.Repeat("d", 64) + `","operations":[{"opId":"open","kind":"addNode","clientRef":"open-baidu","nodeType":"new-tab","label":"打开百度","config":{"url":"https://www.baidu.com/","active":true,"waitTabLoaded":true},"x":40,"y":0,"rationale":"open destination"}],"elementAssignments":[],"referencedElementRefs":[],"unresolvedRequirements":` + requirements + `,"rationale":"navigate before grounding","riskSummary":{"minimumRisk":"low","actionCount":0,"effects":[]},"provider":{"providerId":"fake","modelId":"fake","protocol":"responses"},"generatedAt":"2026-08-31T12:00:00Z"}`
	return provider.Result{SchemaVersion: 1, Protocol: provider.ProtocolResponses, StructuredMode: provider.StructuredJSONSchema, Text: text}
}

func answerSubmission(request GenerationRequest, clarification ClarificationRequest, value string) ClarificationSubmission {
	return ClarificationSubmission{SessionID: request.SessionID, RequestID: "clarification-" + string(rune('0'+clarification.Round)), ForRequestID: request.RequestID, Round: clarification.Round, Answers: []ClarificationAnswer{{QuestionID: "question", Values: []string{value}}}}
}

func lastClarification(events []AssistantEvent) ClarificationRequest {
	for index := len(events) - 1; index >= 0; index-- {
		if events[index].Type == "clarification" {
			raw, _ := json.Marshal(events[index].Payload)
			var result ClarificationRequest
			_ = json.Unmarshal(raw, &result)
			return result
		}
	}
	return ClarificationRequest{}
}

func testSnapshotSummary() grounding.SnapshotSummary {
	return grounding.SnapshotSummary{SnapshotID: "snapshot", ProfileID: "profile", TargetID: "target", URL: "https://example.test/", CapturedAt: time.Now(), ElementCount: 0, Classification: "public", Redaction: grounding.RedactionSummary{SerializedBytes: 512}}
}

func eventStageExists(events []AssistantEvent, stage string) bool {
	for _, event := range events {
		if event.Stage == stage {
			return true
		}
	}
	return false
}
func eventTypeExists(events []AssistantEvent, eventType string) bool {
	for _, event := range events {
		if event.Type == eventType {
			return true
		}
	}
	return false
}
func bytesContain(value, fragment []byte) bool {
	return strings.Contains(string(value), string(fragment))
}

func waitForEvent(t *testing.T, events func() []AssistantEvent, eventType string) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if eventTypeExists(events(), eventType) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("event %s not observed", eventType)
}

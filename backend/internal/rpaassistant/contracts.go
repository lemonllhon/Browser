package rpaassistant

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"trace-browser/backend/internal/rpa/authorization"
	"trace-browser/backend/internal/rpa/validator"
	"trace-browser/backend/internal/rpaassistant/grounding"
	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/providersettings"
	sharedrpa "trace-browser/shared/rpa"
)

const (
	schemaCorrectionDetailLimit = 2048
	schemaCorrectionOutputLimit = 32 * 1024
)

func SchemaCorrectionDetail(err error) string {
	if err == nil {
		return "Previous structured result did not match the required schema."
	}
	for errors.Unwrap(err) != nil {
		err = errors.Unwrap(err)
	}
	detail := strings.TrimSpace(err.Error())
	if detail == "" {
		return "Previous structured result did not match the required schema."
	}
	runes := []rune(detail)
	if len(runes) > schemaCorrectionDetailLimit {
		detail = string(runes[:schemaCorrectionDetailLimit])
	}
	return detail
}

type schemaCorrectionError struct {
	cause  error
	output []byte
}

func (e *schemaCorrectionError) Error() string { return e.cause.Error() }
func (e *schemaCorrectionError) Unwrap() error { return e.cause }

func NewSchemaCorrectionError(cause error, output []byte) error {
	return &schemaCorrectionError{cause: cause, output: append([]byte(nil), output...)}
}

func SchemaCorrectionInput(err error) map[string]any {
	result := map[string]any{"attempt": 1, "error": SchemaCorrectionDetail(err)}
	var schemaErr *schemaCorrectionError
	if !errors.As(err, &schemaErr) || len(schemaErr.output) == 0 || len(schemaErr.output) > schemaCorrectionOutputLimit {
		return result
	}
	var output any
	if json.Unmarshal(schemaErr.output, &output) == nil {
		result["rejectedOutput"] = output
	}
	return result
}

func StampWorkflowPatchMetadata(raw []byte, patchProvider sharedrpa.PatchProvider, generatedAt time.Time) ([]byte, error) {
	var patch map[string]any
	if err := json.Unmarshal(raw, &patch); err != nil {
		return nil, err
	}
	if patch == nil {
		return nil, errors.New("workflow patch must be a JSON object")
	}
	patch["provider"] = patchProvider
	patch["generatedAt"] = generatedAt.UTC().Format(time.RFC3339Nano)
	return json.Marshal(patch)
}

const (
	SchemaVersion       = 1
	PromptVersion       = "workflow-generation.v5"
	RepairPromptVersion = "workflow-repair.v3"
)

type ErrorCode string

const (
	CodeInvalidRequest          ErrorCode = "assistant_invalid_request"
	CodeSessionConflict         ErrorCode = "assistant_session_conflict"
	CodeSessionNotFound         ErrorCode = "assistant_session_not_found"
	CodeRequestStale            ErrorCode = "assistant_request_stale"
	CodeWorkflowStale           ErrorCode = "workflow_stale"
	CodeContextStale            ErrorCode = "context_stale"
	CodeCollectorUnavailable    ErrorCode = "collector_unavailable"
	CodeClarificationStale      ErrorCode = "clarification_stale"
	CodeClarificationExhausted  ErrorCode = "clarification_exhausted"
	CodeTaskIncomplete          ErrorCode = "task_incomplete"
	CodeRetrievalBudget         ErrorCode = "retrieval_budget_exceeded"
	CodeRetrievalUnsupported    ErrorCode = "retrieval_unsupported"
	CodeModelStructure          ErrorCode = "model_structure_invalid"
	CodePatchValidation         ErrorCode = "patch_validation_failed"
	CodePolicyProhibited        ErrorCode = "policy_prohibited"
	CodeAdmissionNotFound       ErrorCode = "admission_not_found"
	CodeAdmissionExpired        ErrorCode = "admission_expired"
	CodeAdmissionRevoked        ErrorCode = "admission_revoked"
	CodeAdmissionConsumed       ErrorCode = "admission_consumed"
	CodeAdmissionRejected       ErrorCode = "admission_rejected"
	CodeAdmissionConflict       ErrorCode = "admission_conflict"
	CodeScreenshotUnauthorized  ErrorCode = "screenshot_unauthorized"
	CodeScreenshotConsumed      ErrorCode = "screenshot_authorization_consumed"
	CodeAttachmentExpired       ErrorCode = "attachment_expired"
	CodeSessionWorkflowMismatch ErrorCode = "assistant_session_workflow_mismatch"
	CodeCancelled               ErrorCode = "cancelled"
)

type Error struct {
	Code      ErrorCode
	Message   string
	Retriable bool
	cause     error
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func NewError(code ErrorCode, message string, retriable bool, cause error) *Error {
	return &Error{Code: code, Message: message, Retriable: retriable, cause: cause}
}

func IsErrorCode(err error, code ErrorCode) bool {
	var target *Error
	return errors.As(err, &target) && target.Code == code
}

type TaskSpec struct {
	Outcome           string   `json:"outcome"`
	StartingState     string   `json:"startingState"`
	Inputs            []string `json:"inputs"`
	Operations        []string `json:"operations"`
	ExpectedOutput    string   `json:"expectedOutput"`
	StopCondition     string   `json:"stopCondition"`
	Constraints       []string `json:"constraints"`
	ProhibitedEffects []string `json:"prohibitedEffects"`
}

type ClarificationQuestion struct {
	QuestionID     string   `json:"questionId"`
	Prompt         string   `json:"prompt"`
	AnswerKind     string   `json:"answerKind"`
	Options        []string `json:"options"`
	BlockingReason string   `json:"blockingReason"`
}

type ClarificationRequest struct {
	Round     int                     `json:"round"`
	Questions []ClarificationQuestion `json:"questions"`
}

type ClarificationAnswer struct {
	QuestionID string   `json:"questionId"`
	Values     []string `json:"values"`
}

type ClarificationSubmission struct {
	SessionID    string                `json:"sessionId"`
	RequestID    string                `json:"requestId"`
	ForRequestID string                `json:"forRequestId"`
	Round        int                   `json:"round"`
	Answers      []ClarificationAnswer `json:"answers"`
}

type TaskInterpretation struct {
	Kind          string                `json:"kind"`
	Message       string                `json:"message,omitempty"`
	TaskSpec      *TaskSpec             `json:"taskSpec,omitempty"`
	Clarification *ClarificationRequest `json:"clarification,omitempty"`
}

type ContextPolicy struct {
	IncludePage          bool `json:"includePage"`
	IncludeSelectedGraph bool `json:"includeSelectedGraph"`
	IncludeScreenshot    bool `json:"includeScreenshot"`
}

type GenerationRequest struct {
	SessionID                 string                       `json:"sessionId"`
	RequestID                 string                       `json:"requestId"`
	WorkflowID                string                       `json:"workflowId"`
	ProfileID                 string                       `json:"profileId"`
	TargetID                  string                       `json:"targetId"`
	SnapshotID                string                       `json:"snapshotId,omitempty"`
	Prompt                    string                       `json:"prompt"`
	Mode                      string                       `json:"mode"`
	SelectedNodeIDs           []string                     `json:"selectedNodeIds"`
	BaseDefinition            sharedrpa.WorkflowDefinition `json:"baseDefinition"`
	BaseDefinitionHash        string                       `json:"baseDefinitionHash"`
	ContextPolicy             ContextPolicy                `json:"contextPolicy"`
	ScreenshotAuthorizationID string                       `json:"screenshotAuthorizationId,omitempty"`
	ImageAuthorizationID      string                       `json:"imageAuthorizationId,omitempty"`
}

type CapabilityQuery struct {
	Terms             []string `json:"terms"`
	TemplateNodeTypes []string `json:"templateNodeTypes,omitempty"`
	SelectedNodeTypes []string `json:"selectedNodeTypes"`
	CurrentGraphTypes []string `json:"currentGraphTypes"`
	PageRoles         []string `json:"pageRoles"`
	OutputNeeds       []string `json:"outputNeeds"`
}

type TemplateQuery struct {
	Terms         []string `json:"terms"`
	RequiredTypes []string `json:"requiredTypes"`
	Limit         int      `json:"limit"`
}

type CapabilitySelection struct {
	Nodes       []sharedrpa.CatalogNode `json:"nodes"`
	NodeTypes   []string                `json:"nodeTypes"`
	Explanation []string                `json:"explanation"`
}

type TemplateSelection struct {
	Templates   []sharedrpa.WorkflowTemplate `json:"templates"`
	Explanation []string                     `json:"explanation"`
}

type RetrievalResult struct {
	Capabilities CapabilitySelection `json:"capabilities"`
	Templates    TemplateSelection   `json:"templates"`
}

type NodeProjection struct {
	ID    string  `json:"id"`
	Type  string  `json:"type"`
	Label string  `json:"label"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

type EdgeProjection struct {
	ID           string  `json:"id"`
	Source       string  `json:"source"`
	Target       string  `json:"target"`
	Label        string  `json:"label"`
	Condition    string  `json:"condition"`
	EdgeType     string  `json:"edgeType"`
	PathStrategy string  `json:"pathStrategy"`
	Description  string  `json:"description"`
	SourceX      float64 `json:"sourceX"`
	SourceY      float64 `json:"sourceY"`
	TargetX      float64 `json:"targetX"`
	TargetY      float64 `json:"targetY"`
}

type NodeChange struct {
	ID     string          `json:"id"`
	Kind   string          `json:"kind"`
	Before *NodeProjection `json:"before,omitempty"`
	After  *NodeProjection `json:"after,omitempty"`
}

type EdgeChange struct {
	ID     string          `json:"id"`
	Kind   string          `json:"kind"`
	Before *EdgeProjection `json:"before,omitempty"`
	After  *EdgeProjection `json:"after,omitempty"`
}

type PreviewDiff struct {
	Nodes                  []NodeChange                 `json:"nodes"`
	Edges                  []EdgeChange                 `json:"edges"`
	UnresolvedRequirements []string                     `json:"unresolvedRequirements"`
	Validation             sharedrpa.ValidationReport   `json:"validation"`
	Risk                   authorization.RiskAssessment `json:"risk"`
	IDMap                  map[string]string            `json:"idMap"`
	ApplyEnabled           bool                         `json:"applyEnabled"`
	BlockingReasons        []string                     `json:"blockingReasons"`
}

type AssistantEvent struct {
	SchemaVersion int            `json:"schemaVersion"`
	SessionID     string         `json:"sessionId"`
	RequestID     string         `json:"requestId"`
	Sequence      uint64         `json:"sequence"`
	Type          string         `json:"type"`
	Stage         string         `json:"stage"`
	Terminal      bool           `json:"terminal"`
	Payload       map[string]any `json:"payload"`
}

type AdmissionState string

const (
	AdmissionActive     AdmissionState = "active"
	AdmissionCommitting AdmissionState = "committing"
	AdmissionCommitted  AdmissionState = "committed"
	AdmissionRejected   AdmissionState = "rejected"
	AdmissionRevoked    AdmissionState = "revoked"
	AdmissionExpired    AdmissionState = "expired"
)

type RevokeReason string

const (
	RevokeDiscard         RevokeReason = "discard"
	RevokeWorkflowClosed  RevokeReason = "workflow_closed"
	RevokeSessionClosed   RevokeReason = "session_closed"
	RevokeProviderChange  RevokeReason = "provider_changed"
	RevokeRequestCancel   RevokeReason = "request_cancelled"
	RevokeShutdown        RevokeReason = "shutdown"
	RevokeCapacity        RevokeReason = "capacity"
	RevokeAdmissionFailed RevokeReason = "admission_failed"
)

type PatchAdmissionSummary struct {
	SchemaVersion        int            `json:"schemaVersion"`
	AdmissionID          string         `json:"admissionId"`
	SessionID            string         `json:"sessionId"`
	RequestID            string         `json:"requestId"`
	WorkflowID           string         `json:"workflowId"`
	State                AdmissionState `json:"state"`
	CreatedAt            time.Time      `json:"createdAt"`
	ExpiresAt            time.Time      `json:"expiresAt"`
	BaseDefinitionHash   string         `json:"baseDefinitionHash"`
	DefinitionHash       string         `json:"definitionHash"`
	ExecutionHash        string         `json:"executionHash"`
	SnapshotID           string         `json:"snapshotId"`
	CatalogHash          string         `json:"catalogHash"`
	CatalogVersion       int            `json:"catalogVersion"`
	PromptVersion        string         `json:"promptVersion"`
	ProviderVersion      string         `json:"providerVersion"`
	RepairScopeID        string         `json:"repairScopeId,omitempty"`
	RepairScopeDigest    string         `json:"repairScopeDigest,omitempty"`
	FailureChainID       string         `json:"failureChainId,omitempty"`
	RepairEvidenceDigest string         `json:"repairEvidenceDigest,omitempty"`
	RepairAttempt        int            `json:"repairAttempt,omitempty"`
	ContinuationRequired bool           `json:"continuationRequired,omitempty"`
	Preview              PreviewDiff    `json:"preview"`
}

type PatchAdmission struct {
	PatchAdmissionSummary
	Patch             sharedrpa.WorkflowPatch       `json:"-"`
	BaseDefinition    sharedrpa.WorkflowDefinition  `json:"-"`
	PreviewDefinition sharedrpa.WorkflowDefinition  `json:"-"`
	Bindings          grounding.ResolvedAssignments `json:"-"`
	ProfileID         string                        `json:"-"`
	TargetID          string                        `json:"-"`
	SnapshotURL       string                        `json:"-"`
	PatchPlacement    string                        `json:"-"`
	SelectedNodeIDs   []string                      `json:"-"`
}

type RepairAdmissionInput struct {
	SessionID          string
	RequestID          string
	WorkflowID         string
	ProfileID          string
	TargetID           string
	SnapshotID         string
	BaseDefinition     sharedrpa.WorkflowDefinition
	BaseDefinitionHash string
	Patch              sharedrpa.WorkflowPatch
	ProviderVersion    string
	ScopeID            string
	ScopeDigest        string
	FailureChainID     string
	EvidenceDigest     string
	Attempt            int
	ValidateBinding    func(sharedrpa.WorkflowDefinition, sharedrpa.WorkflowPatch) error
}

type CommitRequest struct {
	AdmissionID       string                       `json:"admissionId"`
	WorkflowID        string                       `json:"workflowId"`
	CurrentDefinition sharedrpa.WorkflowDefinition `json:"currentDefinition"`
}

type CommitResult struct {
	SchemaVersion  int                          `json:"schemaVersion"`
	AdmissionID    string                       `json:"admissionId"`
	WorkflowID     string                       `json:"workflowId"`
	Definition     sharedrpa.WorkflowDefinition `json:"definition"`
	DefinitionHash string                       `json:"definitionHash"`
	ExecutionHash  string                       `json:"executionHash"`
	IDMap          map[string]string            `json:"idMap"`
	Validation     sharedrpa.ValidationReport   `json:"validation"`
	Risk           authorization.RiskAssessment `json:"risk"`
	CommittedAt    time.Time                    `json:"committedAt"`
	RepairRecovery *RepairRecovery              `json:"repairRecovery,omitempty"`
}

type RepairRecovery struct {
	DefaultRecovery  string   `json:"defaultRecovery"`
	ResumeSafe       bool     `json:"resumeSafe"`
	ResumeReasons    []string `json:"resumeReasons"`
	CheckpointID     string   `json:"checkpointId,omitempty"`
	CheckpointDigest string   `json:"checkpointDigest,omitempty"`
	StateDigest      string   `json:"stateDigest,omitempty"`
}

type AdmissionDraft struct {
	PatchAdmission
	Revalidate func(context.Context, PatchAdmission, sharedrpa.WorkflowDefinition) (CommitResult, error)
}

type EvaluationContext struct {
	AssignmentResolver    validator.AssignmentResolver
	PatchPlacement        string
	SelectedAnchorNodeIDs []string
}

type Catalog interface {
	Hash() string
	NodeLabels() map[string]string
	Select(CapabilityQuery) (CapabilitySelection, error)
	Templates(TemplateQuery) (TemplateSelection, error)
}

type Inference interface {
	Invoke(context.Context, providersettings.InferenceRequest, func(provider.Event) error) (provider.Result, error)
}

type ContextService interface {
	Capture(context.Context, grounding.CaptureRequest) (grounding.SnapshotSummary, error)
	CaptureContext(context.Context, grounding.CaptureRequest, grounding.ContextRequest) (grounding.SnapshotSummary, grounding.UntrustedPageContext, error)
	SnapshotContext(context.Context, string, string, string, grounding.ContextRequest) (grounding.SnapshotSummary, grounding.UntrustedPageContext, error)
	VerifySnapshot(context.Context, string, string, string) (grounding.SnapshotSummary, error)
	ContextForProvider(context.Context, string, grounding.ContextRequest) (grounding.UntrustedPageContext, error)
	ResolveAssignments(context.Context, grounding.ResolveAssignmentsRequest) (grounding.ResolvedAssignments, error)
	VerifyBindings(context.Context, grounding.VerifyBindingsRequest) (grounding.BindingVerification, error)
}

type Validator interface {
	EvaluatePatch(base sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch, ctx EvaluationContext) (sharedrpa.PatchEvaluation, error)
}

type RiskPolicy interface {
	Assess(context.Context, authorization.RiskInput) (authorization.RiskAssessment, error)
}

type AdmissionStore interface {
	Create(AdmissionDraft) (PatchAdmission, error)
	Commit(context.Context, CommitRequest) (CommitResult, error)
	Revoke(string, RevokeReason) error
}

type ScreenshotAuthorization struct {
	AuthorizationID string    `json:"authorizationId"`
	RequestID       string    `json:"requestId"`
	SnapshotID      string    `json:"snapshotId"`
	ImageSHA256     string    `json:"imageSha256"`
	MIME            string    `json:"mime"`
	Width           int       `json:"width"`
	Height          int       `json:"height"`
	SizeBytes       int       `json:"sizeBytes"`
	ExpiresAt       time.Time `json:"expiresAt"`
	ImageBytes      []byte    `json:"-"`
}

type ScreenshotImage struct {
	SnapshotID  string
	ProfileID   string
	TargetID    string
	ImageSHA256 string
	MIME        string
	Width       int
	Height      int
	ImageBytes  []byte
}

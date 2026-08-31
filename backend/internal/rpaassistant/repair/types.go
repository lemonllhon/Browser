package repair

import (
	"errors"
	"time"
)

const (
	SchemaVersion   = 1
	FailureChainTTL = 24 * time.Hour
	MaxAttempts     = 2
)

type FailureCategory string

const (
	CategorySelectorMissing   FailureCategory = "selector_missing"
	CategorySelectorAmbiguous FailureCategory = "selector_ambiguous"
	CategorySelectorStale     FailureCategory = "selector_stale"
	CategoryTimeout           FailureCategory = "timeout"
	CategoryNavigation        FailureCategory = "navigation"
	CategoryAssertion         FailureCategory = "assertion_condition"
	CategoryInputConfig       FailureCategory = "input_config"
	CategoryRuntime           FailureCategory = "provider_independent_runtime"
	CategoryPolicy            FailureCategory = "policy"
	CategoryCancellation      FailureCategory = "cancellation"
	CategoryUnsupported       FailureCategory = "unsupported"
)

type ChainState string

const (
	ChainAvailable ChainState = "available"
	ChainReserved  ChainState = "reserved"
	ChainCompleted ChainState = "completed"
	ChainExhausted ChainState = "exhausted"
	ChainExpired   ChainState = "expired"
)

type ProviderOutcome string

const (
	OutcomeAdmissionCreated   ProviderOutcome = "admission_created"
	OutcomeValidationRejected ProviderOutcome = "validation_rejected"
	OutcomeProviderFailed     ProviderOutcome = "provider_failed"
	OutcomeCancelled          ProviderOutcome = "cancelled"
	OutcomeInvalidOutput      ProviderOutcome = "invalid_output"
	OutcomePolicyRejected     ProviderOutcome = "policy_rejected"
	OutcomeProcessInterrupted ProviderOutcome = "process_interrupted"
)

type AdmissionDisposition string

const (
	DispositionPending        AdmissionDisposition = "admission_pending"
	DispositionDiscarded      AdmissionDisposition = "discarded"
	DispositionCommitRejected AdmissionDisposition = "commit_rejected"
	DispositionCommitted      AdmissionDisposition = "committed"
)

type ScopeAttachment struct {
	SourceNodeID string `json:"sourceNodeId"`
	TargetNodeID string `json:"targetNodeId"`
	EdgeID       string `json:"edgeId,omitempty"`
}

type RepairScope struct {
	SchemaVersion        int                 `json:"schemaVersion"`
	ScopeID              string              `json:"scopeId"`
	Digest               string              `json:"digest"`
	FailureChainID       string              `json:"failureChainId"`
	WorkflowID           string              `json:"workflowId"`
	BaseDefinitionHash   string              `json:"baseDefinitionHash"`
	ExecutionHash        string              `json:"executionHash"`
	CatalogVersion       int                 `json:"catalogVersion"`
	CatalogHash          string              `json:"catalogHash"`
	FailedRunID          string              `json:"failedRunId"`
	FailedStepID         string              `json:"failedStepId"`
	FailedNodeID         string              `json:"failedNodeId"`
	Category             FailureCategory     `json:"category"`
	AllowedNodeIDs       []string            `json:"allowedNodeIds"`
	AllowedEdgeIDs       []string            `json:"allowedEdgeIds"`
	AttachmentBoundaries []ScopeAttachment   `json:"attachmentBoundaries"`
	OperationKinds       []string            `json:"operationKinds"`
	WritablePaths        map[string][]string `json:"writablePaths"`
	AllowedNewNodeTypes  []string            `json:"allowedNewNodeTypes"`
	AllowedNewNodePaths  map[string][]string `json:"allowedNewNodePaths"`
	EvidenceDigest       string              `json:"evidenceDigest"`
	IssuedAt             time.Time           `json:"issuedAt"`
	ExpiresAt            time.Time           `json:"expiresAt"`
}

type SanitizedEvidence struct {
	SchemaVersion      int             `json:"schemaVersion"`
	FailureChainID     string          `json:"failureChainId"`
	RunID              string          `json:"runId"`
	StepID             string          `json:"stepId"`
	NodeID             string          `json:"nodeId"`
	NodeType           string          `json:"nodeType"`
	Category           FailureCategory `json:"category"`
	ErrorCode          string          `json:"errorCode"`
	ErrorSummary       string          `json:"errorSummary"`
	InputSummary       any             `json:"inputSummary,omitempty"`
	OutputSummary      any             `json:"outputSummary,omitempty"`
	DurationMS         int64           `json:"durationMs"`
	PageOrigin         string          `json:"pageOrigin"`
	NeighborNodeIDs    []string        `json:"neighborNodeIds"`
	PriorRepairResults []string        `json:"priorRepairResults"`
	ContextSnapshotID  string          `json:"contextSnapshotId"`
	ContextCategories  []string        `json:"contextCategories"`
	ContextBytes       int             `json:"contextBytes"`
	RedactionCount     int             `json:"redactionCount"`
	CapturedAt         time.Time       `json:"capturedAt"`
}

type FailureChain struct {
	ChainID          string     `json:"chainId"`
	RunID            string     `json:"runId"`
	StepID           string     `json:"stepId"`
	WorkflowID       string     `json:"workflowId"`
	NodeID           string     `json:"nodeId"`
	State            ChainState `json:"state"`
	ReservedAttempts int        `json:"reservedAttempts"`
	ExpiresAt        time.Time  `json:"expiresAt"`
}

type Attempt struct {
	FailureChainID  string               `json:"failureChainId"`
	Ordinal         int                  `json:"ordinal"`
	ScopeID         string               `json:"scopeId"`
	ScopeDigest     string               `json:"scopeDigest"`
	Outcome         ProviderOutcome      `json:"outcome,omitempty"`
	OutcomeCode     string               `json:"outcomeCode,omitempty"`
	Disposition     AdmissionDisposition `json:"disposition,omitempty"`
	DispositionCode string               `json:"dispositionCode,omitempty"`
	ReservedAt      time.Time            `json:"reservedAt"`
	CompletedAt     *time.Time           `json:"completedAt,omitempty"`
}

type ErrorCode string

const (
	CodeInvalidFailure    ErrorCode = "repair_invalid_failure"
	CodeIneligible        ErrorCode = "repair_ineligible"
	CodeScopeViolation    ErrorCode = "repair_scope_violated"
	CodeScopeStale        ErrorCode = "repair_scope_stale"
	CodeAttemptsExhausted ErrorCode = "repair_attempts_exhausted"
	CodeAttemptConflict   ErrorCode = "repair_attempt_conflict"
	CodeInvalidOutput     ErrorCode = "repair_invalid_output"
	CodeCheckpointStale   ErrorCode = "repair_checkpoint_stale"
	CodeResumeUnsafe      ErrorCode = "repair_resume_unsafe"
)

type Error struct {
	Code    ErrorCode
	Message string
	Cause   error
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
	return e.Cause
}

func IsErrorCode(err error, code ErrorCode) bool {
	var target *Error
	return errors.As(err, &target) && target.Code == code
}

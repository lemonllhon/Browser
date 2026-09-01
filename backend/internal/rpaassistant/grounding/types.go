package grounding

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	sharedrpa "trace-browser/shared/rpa"
)

const (
	SchemaVersion   = 1
	MatchingVersion = 1
	ContextKind     = "untrusted-page-data"

	DefaultSnapshotTTL  = 10 * time.Minute
	DefaultUserPickTTL  = 5 * time.Minute
	DefaultProfileLimit = 8
	DefaultTotalLimit   = 64
	DefaultContextLimit = 50 * 1024
)

type ErrorCode string

const (
	CodeInvalidRequest       ErrorCode = "invalid_request"
	CodeCollectorUnavailable ErrorCode = "collector_unavailable"
	CodeSnapshotNotFound     ErrorCode = "snapshot_not_found"
	CodeSnapshotExpired      ErrorCode = "snapshot_expired"
	CodeSnapshotRevoked      ErrorCode = "snapshot_revoked"
	CodeTargetChanged        ErrorCode = "target_changed"
	CodeNavigationChanged    ErrorCode = "navigation_changed"
	CodeDOMMaterialChange    ErrorCode = "dom_material_change"
	CodeElementNotFound      ErrorCode = "element_not_found"
	CodeElementAmbiguous     ErrorCode = "element_ambiguous"
	CodeMatchBelowThreshold  ErrorCode = "match_below_threshold"
	CodeCatalogMismatch      ErrorCode = "catalog_mismatch"
	CodeSelectorPrivacy      ErrorCode = "selector_privacy"
	CodeBoundaryUnresolved   ErrorCode = "boundary_unresolved"
	CodeUserPickNotFound     ErrorCode = "user_pick_not_found"
	CodeUserPickExpired      ErrorCode = "user_pick_expired"
	CodeUserPickConsumed     ErrorCode = "user_pick_consumed"
	CodeContextLimit         ErrorCode = "context_limit"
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

func newError(code ErrorCode, message string, retriable bool, cause error) *Error {
	return &Error{Code: code, Message: message, Retriable: retriable, cause: cause}
}

func IsErrorCode(err error, code ErrorCode) bool {
	var groundingErr *Error
	return errors.As(err, &groundingErr) && groundingErr.Code == code
}

type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

type IDGenerator func(prefix string) (string, error)

type Rect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type Viewport struct {
	Width             float64 `json:"width"`
	Height            float64 `json:"height"`
	DeviceScaleFactor float64 `json:"deviceScaleFactor"`
}

type PathSegment map[string]any

type SelectorCandidate struct {
	CandidateID string  `json:"-"`
	Kind        string  `json:"kind"`
	Selector    string  `json:"selector"`
	Score       float64 `json:"score"`
	Stability   string  `json:"stability"`
	MatchCount  int     `json:"-"`
}

func (candidate SelectorCandidate) MarshalJSON() ([]byte, error) {
	type persistedCandidate struct {
		Kind      string  `json:"kind"`
		Selector  string  `json:"selector"`
		Score     float64 `json:"score"`
		Stability string  `json:"stability"`
	}
	return json.Marshal(persistedCandidate{
		Kind: candidate.Kind, Selector: candidate.Selector,
		Score: candidate.Score, Stability: candidate.Stability,
	})
}

func (candidate *SelectorCandidate) UnmarshalJSON(data []byte) error {
	var decoded struct {
		Kind       string  `json:"kind"`
		Selector   string  `json:"selector"`
		Score      float64 `json:"score"`
		Stability  string  `json:"stability"`
		MatchCount int     `json:"matchCount"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*candidate = SelectorCandidate{
		Kind: decoded.Kind, Selector: decoded.Selector, Score: decoded.Score,
		Stability: decoded.Stability, MatchCount: decoded.MatchCount,
	}
	return nil
}

type ElementRecord struct {
	ElementRef         string              `json:"elementRef"`
	Tag                string              `json:"tag"`
	Role               string              `json:"role"`
	Name               string              `json:"name"`
	NameHash           string              `json:"nameHash"`
	State              map[string]any      `json:"state"`
	Attributes         map[string]string   `json:"attributes"`
	SelectorCandidates []SelectorCandidate `json:"selectorCandidates"`
	FramePath          []PathSegment       `json:"framePath"`
	ShadowPath         []PathSegment       `json:"shadowPath"`
	BoundingRect       *Rect               `json:"boundingRect,omitempty"`

	TargetID       string         `json:"-"`
	CoarsePath     string         `json:"-"`
	CoarsePathHash string         `json:"-"`
	Order          int            `json:"-"`
	SelectorAction map[string]any `json:"-"`
}

type RedactionSummary struct {
	RedactedCount   int `json:"redactedCount"`
	TruncatedCount  int `json:"truncatedCount"`
	SerializedBytes int `json:"serializedBytes"`
}

type PageContextSnapshot struct {
	SchemaVersion          int              `json:"schemaVersion"`
	Kind                   string           `json:"kind"`
	SnapshotID             string           `json:"snapshotId"`
	ProfileID              string           `json:"profileId"`
	TargetID               string           `json:"targetId"`
	URL                    string           `json:"url"`
	Title                  string           `json:"title"`
	CapturedAt             time.Time        `json:"capturedAt"`
	DOMSignature           string           `json:"domSignature"`
	Elements               []ElementRecord  `json:"elements"`
	TextSummary            string           `json:"textSummary"`
	Classification         string           `json:"classification"`
	Redaction              RedactionSummary `json:"redaction"`
	Viewport               *Viewport        `json:"viewport,omitempty"`
	UnresolvedCapabilities []string         `json:"unresolvedCapabilities"`

	CanonicalURL     string        `json:"-"`
	FrameTree        []PathSegment `json:"-"`
	TargetGeneration string        `json:"-"`
}

type UntrustedPageContext PageContextSnapshot

type SnapshotSummary struct {
	SnapshotID             string           `json:"snapshotId"`
	ProfileID              string           `json:"profileId"`
	TargetID               string           `json:"targetId"`
	URL                    string           `json:"url"`
	Title                  string           `json:"title"`
	CapturedAt             time.Time        `json:"capturedAt"`
	DOMSignature           string           `json:"domSignature"`
	ElementCount           int              `json:"elementCount"`
	Classification         string           `json:"classification"`
	Redaction              RedactionSummary `json:"redaction"`
	UnresolvedCapabilities []string         `json:"unresolvedCapabilities"`
}

type CaptureRequest struct {
	ProfileID string
	TargetID  string
}

type ContextRequest struct {
	RelevantElementRefs []string
	SensitiveTerms      []string
	MaxElements         int
}

type CollectedElement struct {
	Tag                string              `json:"tag"`
	Role               string              `json:"role"`
	Name               string              `json:"name"`
	State              map[string]any      `json:"state"`
	Attributes         map[string]string   `json:"attributes"`
	SelectorCandidates []SelectorCandidate `json:"selectorCandidates"`
	FramePath          []PathSegment       `json:"framePath"`
	ShadowPath         []PathSegment       `json:"shadowPath"`
	BoundingRect       *Rect               `json:"boundingRect,omitempty"`
	CoarsePath         string              `json:"coarsePath"`
	SelectorAction     map[string]any      `json:"selectorAction"`
	TargetID           string              `json:"-"`
}

type CollectedDocument struct {
	URL                    string             `json:"url"`
	Title                  string             `json:"title"`
	TextSummary            string             `json:"textSummary"`
	Viewport               *Viewport          `json:"viewport"`
	Elements               []CollectedElement `json:"elements"`
	UnresolvedCapabilities []string           `json:"unresolvedCapabilities"`
}

type CollectedPage struct {
	ProfileID              string
	TargetID               string
	URL                    string
	Title                  string
	TextSummary            string
	Viewport               *Viewport
	Elements               []CollectedElement
	FrameTree              []PathSegment
	UnresolvedCapabilities []string
	TargetGeneration       string
}

type Collector interface {
	Collect(context.Context, CaptureRequest) (CollectedPage, error)
}

type DestinationRequest struct {
	ProfileID string
	URL       string
}

type DestinationLease struct {
	ProfileID        string
	TargetID         string
	PreviousTargetID string
	PreviousURL      string
	Created          bool
}

type DestinationContext struct {
	Snapshot SnapshotSummary
	Page     UntrustedPageContext
	Lease    DestinationLease
}

type DestinationCollector interface {
	OpenDestination(context.Context, DestinationRequest) (DestinationLease, error)
	CloseDestination(context.Context, DestinationLease) error
}

type AssignmentTarget struct {
	OperationID string
	NodeID      string
	ClientRef   string
	NodeType    string
	Config      map[string]any
}

type ElementAssignment struct {
	OperationID        string
	NodeID             string
	ClientRef          string
	ConfigPath         string
	BindingRole        string
	ElementRef         string
	Required           bool
	PreferredCandidate *SelectorCandidate
}

type ResolveAssignmentsRequest struct {
	SnapshotID  string
	Targets     []AssignmentTarget
	Assignments []ElementAssignment
	Source      string
}

type SelectorFingerprint struct {
	Tag                  string `json:"tag"`
	Role                 string `json:"role"`
	NameHash             string `json:"nameHash"`
	StableAttributesHash string `json:"stableAttributesHash"`
	CoarsePathHash       string `json:"coarsePathHash"`
}

type SelectorBinding struct {
	SchemaVersion   int                 `json:"schemaVersion"`
	Source          string              `json:"source"`
	PagePattern     string              `json:"pagePattern"`
	Selected        SelectorCandidate   `json:"selected"`
	Fallbacks       []SelectorCandidate `json:"fallbacks"`
	FramePath       []PathSegment       `json:"framePath"`
	ShadowPath      []PathSegment       `json:"shadowPath"`
	CapturedAt      time.Time           `json:"capturedAt"`
	MatchingVersion int                 `json:"matchingVersion"`
	Fingerprint     SelectorFingerprint `json:"fingerprint"`
}

type ResolvedElementBinding struct {
	OperationID       string
	NodeID            string
	ClientRef         string
	ConfigPath        string
	Role              string
	NativeSelector    string
	FindBy            string
	Binding           SelectorBinding
	NativeConfigPatch map[string]any
}

type ResolvedTarget struct {
	OperationID string
	NodeID      string
	ClientRef   string
	NodeType    string
	Config      map[string]any
}

type ResolvedAssignments struct {
	Targets  []ResolvedTarget
	Bindings []ResolvedElementBinding
}

type UserPickObservation struct {
	ProfileID        string
	TargetID         string
	DocumentTargetID string
	TargetGeneration string
	PageURL          string
	Target           AssignmentTarget
	Assignment       ElementAssignment
	Element          CollectedElement
	HostCoordinate   *HostCoordinateStrategy
}

type CoordinatePoint struct {
	X float64
	Y float64
}

type HostCoordinateStrategy struct {
	HostSelector     string
	ResponseSelector string
	LocatorStrategy  string
	TargetKind       string
	FramePath        []PathSegment
	ShadowPath       []PathSegment
	ClickPoint       *CoordinatePoint
	DynamicHost      bool
	NeedsFrameSwitch bool
}

type ResolveHostCoordinateRequest struct {
	ProfileID        string
	TargetID         string
	TargetGeneration string
	Strategy         HostCoordinateStrategy
}

type HostCoordinateResolver interface {
	ResolveHostCoordinate(context.Context, ResolveHostCoordinateRequest) (CollectedElement, error)
}

type ResolveUserPickRequest struct {
	ProfileID        string
	TargetID         string
	DocumentTargetID string
	TargetGeneration string
	Candidate        SelectorCandidate
	FramePath        []PathSegment
	ShadowPath       []PathSegment
}

type UserPickResolver interface {
	ResolveUserPick(context.Context, ResolveUserPickRequest) (CollectedElement, error)
}

type UserPickToken struct {
	Token        string
	ExpiresAt    time.Time
	CandidateIDs []string
}

type ConsumeUserPickRequest struct {
	Token       string
	CandidateID string
}

type BindingResult struct {
	OwnerID     string
	CallPath    string
	NodeID      string
	ConfigPath  string
	BindingRole string
	Status      string
	Score       float64
	Reason      string
	Tag         string
	Role        string
	Semantic    string
}

type VerifyBindingsRequest struct {
	ProfileID  string
	TargetID   string
	Definition sharedrpa.WorkflowDefinition
}

type BindingVerification struct {
	Fresh               bool
	MaterialChange      bool
	DOMSignature        string
	CheckedBindingCount int
	LegacySelectorCount int
	Results             []BindingResult
}

type FreshnessResult struct {
	Fresh       bool
	Material    bool
	ChangeRatio float64
	Reasons     []string
}

type MatchExpectation struct {
	TargetID    string
	Selected    SelectorCandidate
	FramePath   []PathSegment
	ShadowPath  []PathSegment
	Fingerprint SelectorFingerprint
}

type MatchResult struct {
	Element ElementRecord
	Score   float64
	Margin  float64
}

type Service struct {
	collector  Collector
	store      *SnapshotStore
	policy     Policy
	catalog    sharedrpa.NodeCatalog
	catalogErr error
}

type Option func(*serviceOptions)

type serviceOptions struct {
	clock        Clock
	idGenerator  IDGenerator
	policy       Policy
	catalog      *sharedrpa.NodeCatalog
	snapshotTTL  time.Duration
	userPickTTL  time.Duration
	profileLimit int
	totalLimit   int
}

func WithClock(clock Clock) Option {
	return func(options *serviceOptions) { options.clock = clock }
}

func WithIDGenerator(generator IDGenerator) Option {
	return func(options *serviceOptions) { options.idGenerator = generator }
}

func WithPolicy(policy Policy) Option {
	return func(options *serviceOptions) { options.policy = policy }
}

func WithCatalog(catalog sharedrpa.NodeCatalog) Option {
	return func(options *serviceOptions) { options.catalog = &catalog }
}

func WithStoreLimits(snapshotTTL, userPickTTL time.Duration, profileLimit, totalLimit int) Option {
	return func(options *serviceOptions) {
		options.snapshotTTL = snapshotTTL
		options.userPickTTL = userPickTTL
		options.profileLimit = profileLimit
		options.totalLimit = totalLimit
	}
}

func NewService(collector Collector, options ...Option) *Service {
	settings := serviceOptions{
		clock:        realClock{},
		policy:       DefaultPolicy(),
		snapshotTTL:  DefaultSnapshotTTL,
		userPickTTL:  DefaultUserPickTTL,
		profileLimit: DefaultProfileLimit,
		totalLimit:   DefaultTotalLimit,
	}
	for _, option := range options {
		option(&settings)
	}
	store := NewSnapshotStore(StoreOptions{
		Clock: settings.clock, IDGenerator: settings.idGenerator,
		SnapshotTTL: settings.snapshotTTL, UserPickTTL: settings.userPickTTL,
		ProfileLimit: settings.profileLimit, TotalLimit: settings.totalLimit,
	})
	catalog := sharedrpa.NodeCatalog{}
	var catalogErr error
	if settings.catalog != nil {
		catalog = *settings.catalog
	} else {
		catalog, catalogErr = sharedrpa.LoadCatalog()
	}
	return &Service{collector: collector, store: store, policy: settings.policy, catalog: catalog, catalogErr: catalogErr}
}

func (s *Service) RevokeSnapshot(snapshotID string) {
	if s != nil && s.store != nil {
		s.store.RevokeSnapshot(snapshotID)
	}
}

func (s *Service) RevokeTarget(profileID, targetID string) {
	if s != nil && s.store != nil {
		s.store.RevokeTarget(profileID, targetID)
	}
}

func (s *Service) RevokeProfile(profileID string) {
	if s != nil && s.store != nil {
		s.store.RevokeProfile(profileID)
	}
}

func (s *Service) RevokeUserPicks(profileID, targetID string) {
	if s != nil && s.store != nil {
		s.store.RevokeUserPicks(profileID, targetID)
	}
}

func (s *Service) Shutdown() {
	if s != nil && s.store != nil {
		s.store.Shutdown()
	}
}

func (s *Service) requireCollector() error {
	if s == nil || s.collector == nil {
		return newError(CodeCollectorUnavailable, "page grounding collector is unavailable", true, nil)
	}
	return nil
}

func (s *Service) requireCatalog() error {
	if s == nil {
		return newError(CodeCatalogMismatch, "RPA node catalog is unavailable", false, nil)
	}
	if s.catalogErr != nil {
		return newError(CodeCatalogMismatch, "RPA node catalog could not be loaded", false, s.catalogErr)
	}
	return nil
}

func invalidRequest(format string, args ...any) error {
	return newError(CodeInvalidRequest, fmt.Sprintf(format, args...), false, nil)
}

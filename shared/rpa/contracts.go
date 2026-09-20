package rpa

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

type Limits struct {
	MaxBytes       int
	MaxDepth       int
	MaxNodes       int
	MaxEdges       int
	MaxStringBytes int
}

func DefaultLimits() Limits {
	return Limits{
		MaxBytes:       256 * 1024,
		MaxDepth:       16,
		MaxNodes:       500,
		MaxEdges:       1000,
		MaxStringBytes: 64 * 1024,
	}
}

type WorkflowDefinition struct {
	SchemaVersion int               `json:"schemaVersion"`
	Nodes         []WorkflowNode    `json:"nodes"`
	Edges         []WorkflowEdge    `json:"edges"`
	Variables     map[string]string `json:"variables"`
	Settings      map[string]string `json:"settings"`
}

type WorkflowNode struct {
	ID     string         `json:"id"`
	Type   string         `json:"type"`
	Label  string         `json:"label"`
	X      float64        `json:"x"`
	Y      float64        `json:"y"`
	Config map[string]any `json:"config"`
}

type WorkflowEdge struct {
	ID           string `json:"id"`
	Source       string `json:"source"`
	Target       string `json:"target"`
	Label        string `json:"label"`
	Condition    string `json:"condition"`
	EdgeType     string `json:"edgeType"`
	PathStrategy string `json:"pathStrategy"`
	Description  string `json:"description"`
}

func ParseDefinitionJSON(raw []byte, limits Limits) (WorkflowDefinition, error) {
	limits = normalizedLimits(limits)
	if len(raw) == 0 {
		return WorkflowDefinition{}, fmt.Errorf("workflow definition is empty")
	}
	if len(raw) > limits.MaxBytes {
		return WorkflowDefinition{}, fmt.Errorf("workflow definition exceeds %d bytes", limits.MaxBytes)
	}
	value, err := decodeUniqueJSON(raw, limits.MaxDepth)
	if err != nil {
		return WorkflowDefinition{}, fmt.Errorf("parse workflow definition: %w", err)
	}
	if err := validateStringLimit(value, limits.MaxStringBytes); err != nil {
		return WorkflowDefinition{}, err
	}
	schema, err := CompileSchema("workflow-definition.v1.schema.json")
	if err != nil {
		return WorkflowDefinition{}, fmt.Errorf("load workflow definition schema: %w", err)
	}
	if err := schema.Validate(value); err != nil {
		return WorkflowDefinition{}, fmt.Errorf("validate workflow definition schema: %w", err)
	}
	var definition WorkflowDefinition
	data, err := json.Marshal(value)
	if err != nil {
		return WorkflowDefinition{}, fmt.Errorf("normalize workflow definition: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&definition); err != nil {
		return WorkflowDefinition{}, fmt.Errorf("decode workflow definition: %w", err)
	}
	for _, node := range definition.Nodes {
		if node.Type != "sms-verification" {
			continue
		}
		for key := range node.Config {
			switch strings.ToLower(strings.ReplaceAll(key, "_", "")) {
			case "apikey", "token", "key", "authorization":
				return WorkflowDefinition{}, fmt.Errorf("sms-verification requires credentialRef; plaintext credentials are not allowed")
			}
		}
	}
	if definition.SchemaVersion != SchemaVersion {
		return WorkflowDefinition{}, fmt.Errorf("unsupported workflow schema version %d", definition.SchemaVersion)
	}
	if len(definition.Nodes) > limits.MaxNodes {
		return WorkflowDefinition{}, fmt.Errorf("workflow has %d nodes; limit is %d", len(definition.Nodes), limits.MaxNodes)
	}
	if len(definition.Edges) > limits.MaxEdges {
		return WorkflowDefinition{}, fmt.Errorf("workflow has %d edges; limit is %d", len(definition.Edges), limits.MaxEdges)
	}
	return definition, nil
}

// ParseDefinitionJSONWithPackageMetadata validates a Designer package envelope
// whose workflow definition carries the explicit packageMeta extension. The
// extension is removed before strict v1 parsing because it is package metadata,
// not an executable workflow field.
func ParseDefinitionJSONWithPackageMetadata(raw []byte, limits Limits) (WorkflowDefinition, error) {
	limits = normalizedLimits(limits)
	if len(raw) == 0 {
		return WorkflowDefinition{}, fmt.Errorf("package workflow definition is empty")
	}
	if len(raw) > limits.MaxBytes {
		return WorkflowDefinition{}, fmt.Errorf("package workflow definition exceeds %d bytes", limits.MaxBytes)
	}
	value, err := decodeUniqueJSON(raw, limits.MaxDepth)
	if err != nil {
		return WorkflowDefinition{}, fmt.Errorf("parse package workflow definition: %w", err)
	}
	object, ok := value.(map[string]any)
	if !ok {
		return WorkflowDefinition{}, fmt.Errorf("package workflow definition must be an object")
	}
	metadata, ok := object["packageMeta"]
	if !ok {
		return WorkflowDefinition{}, fmt.Errorf("package workflow definition has no packageMeta extension")
	}
	if _, ok := metadata.(map[string]any); !ok {
		return WorkflowDefinition{}, fmt.Errorf("packageMeta must be an object")
	}
	delete(object, "packageMeta")
	base, err := json.Marshal(object)
	if err != nil {
		return WorkflowDefinition{}, fmt.Errorf("normalize package workflow definition: %w", err)
	}
	return ParseDefinitionJSON(base, limits)
}

// ParseLegacyDefinitionJSON is an explicit compatibility reader for workflow
// rows written before the v1 envelope was enforced. It deliberately does not
// claim that the returned value is a valid v1 definition and must not be used
// by new write or execution paths. Callers should surface the legacy state or
// migrate it through ParseDefinitionJSON before saving or running it.
func ParseLegacyDefinitionJSON(raw []byte, limits Limits) (WorkflowDefinition, error) {
	limits = normalizedLimits(limits)
	if len(raw) == 0 {
		return WorkflowDefinition{}, fmt.Errorf("legacy workflow definition is empty")
	}
	if len(raw) > limits.MaxBytes {
		return WorkflowDefinition{}, fmt.Errorf("legacy workflow definition exceeds %d bytes", limits.MaxBytes)
	}
	value, err := decodeUniqueJSON(raw, limits.MaxDepth)
	if err != nil {
		return WorkflowDefinition{}, fmt.Errorf("parse legacy workflow definition: %w", err)
	}
	if err := validateStringLimit(value, limits.MaxStringBytes); err != nil {
		return WorkflowDefinition{}, err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return WorkflowDefinition{}, fmt.Errorf("normalize legacy workflow definition: %w", err)
	}
	var definition WorkflowDefinition
	if err := json.Unmarshal(data, &definition); err != nil {
		return WorkflowDefinition{}, fmt.Errorf("decode legacy workflow definition: %w", err)
	}
	if definition.Nodes == nil {
		definition.Nodes = []WorkflowNode{}
	}
	if definition.Edges == nil {
		definition.Edges = []WorkflowEdge{}
	}
	if definition.Variables == nil {
		definition.Variables = map[string]string{}
	}
	if definition.Settings == nil {
		definition.Settings = map[string]string{}
	}
	return definition, nil
}

type WorkflowPatch struct {
	SchemaVersion          int                 `json:"schemaVersion"`
	CatalogVersion         int                 `json:"catalogVersion"`
	PatchID                string              `json:"patchId"`
	SessionID              string              `json:"sessionId"`
	BaseDefinitionHash     string              `json:"baseDefinitionHash"`
	CatalogHash            string              `json:"catalogHash"`
	Operations             []PatchOperation    `json:"operations"`
	ElementAssignments     []ElementAssignment `json:"elementAssignments"`
	ReferencedElementRefs  []string            `json:"referencedElementRefs"`
	UnresolvedRequirements []string            `json:"unresolvedRequirements"`
	Rationale              string              `json:"rationale"`
	RiskSummary            PatchRiskSummary    `json:"riskSummary"`
	Provider               PatchProvider       `json:"provider"`
	GeneratedAt            string              `json:"generatedAt"`
}

type PatchRiskSummary struct {
	MinimumRisk string   `json:"minimumRisk"`
	ActionCount int      `json:"actionCount"`
	Effects     []string `json:"effects"`
}

type PatchProvider struct {
	ProviderID string `json:"providerId"`
	ModelID    string `json:"modelId"`
	Protocol   string `json:"protocol"`
}

type PatchOperation interface {
	OperationKind() string
}

type OperationBase struct {
	OpID      string `json:"opId"`
	Kind      string `json:"kind"`
	Rationale string `json:"rationale,omitempty"`
}

type AddNodeOperation struct {
	OperationBase
	ClientRef string         `json:"clientRef"`
	NodeType  string         `json:"nodeType"`
	Label     string         `json:"label"`
	Config    map[string]any `json:"config"`
	X         float64        `json:"x"`
	Y         float64        `json:"y"`
}

func (AddNodeOperation) OperationKind() string { return "addNode" }

type UpdateNodeOperation struct {
	OperationBase
	NodeID           string         `json:"nodeId"`
	ExpectedNodeHash string         `json:"expectedNodeHash"`
	Set              map[string]any `json:"set"`
	Unset            []string       `json:"unset"`
}

func (UpdateNodeOperation) OperationKind() string { return "updateNode" }

type MoveNodeOperation struct {
	OperationBase
	NodeID    string  `json:"nodeId"`
	ExpectedX float64 `json:"expectedX"`
	ExpectedY float64 `json:"expectedY"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
}

func (MoveNodeOperation) OperationKind() string { return "moveNode" }

type RemoveNodeOperation struct {
	OperationBase
	NodeID           string   `json:"nodeId"`
	ExpectedNodeHash string   `json:"expectedNodeHash"`
	IncidentEdgeIDs  []string `json:"incidentEdgeIds"`
}

func (RemoveNodeOperation) OperationKind() string { return "removeNode" }

type AddEdgeOperation struct {
	OperationBase
	ClientRef    string `json:"clientRef"`
	SourceRef    string `json:"sourceRef"`
	TargetRef    string `json:"targetRef"`
	EdgeType     string `json:"edgeType"`
	Label        string `json:"label,omitempty"`
	Condition    string `json:"condition,omitempty"`
	PathStrategy string `json:"pathStrategy,omitempty"`
	Description  string `json:"description,omitempty"`
}

func (AddEdgeOperation) OperationKind() string { return "addEdge" }

type UpdateEdgeOperation struct {
	OperationBase
	EdgeID           string         `json:"edgeId"`
	ExpectedEdgeHash string         `json:"expectedEdgeHash"`
	Set              map[string]any `json:"set"`
}

func (UpdateEdgeOperation) OperationKind() string { return "updateEdge" }

type RemoveEdgeOperation struct {
	OperationBase
	EdgeID           string `json:"edgeId"`
	ExpectedEdgeHash string `json:"expectedEdgeHash"`
}

func (RemoveEdgeOperation) OperationKind() string { return "removeEdge" }

type SetVariableOperation struct {
	OperationBase
	Name              string `json:"name"`
	ExpectedValueHash string `json:"expectedValueHash"`
	Value             string `json:"value"`
}

func (SetVariableOperation) OperationKind() string { return "setVariable" }

type RemoveVariableOperation struct {
	OperationBase
	Name              string `json:"name"`
	ExpectedValueHash string `json:"expectedValueHash"`
}

func (RemoveVariableOperation) OperationKind() string { return "removeVariable" }

func (patch *WorkflowPatch) UnmarshalJSON(data []byte) error {
	value, err := decodeUniqueJSON(data, DefaultLimits().MaxDepth)
	if err != nil {
		return err
	}
	normalized, err := json.Marshal(value)
	if err != nil {
		return err
	}
	var raw struct {
		SchemaVersion          int                 `json:"schemaVersion"`
		CatalogVersion         int                 `json:"catalogVersion"`
		PatchID                string              `json:"patchId"`
		SessionID              string              `json:"sessionId"`
		BaseDefinitionHash     string              `json:"baseDefinitionHash"`
		CatalogHash            string              `json:"catalogHash"`
		Operations             []json.RawMessage   `json:"operations"`
		ElementAssignments     []ElementAssignment `json:"elementAssignments"`
		ReferencedElementRefs  []string            `json:"referencedElementRefs"`
		UnresolvedRequirements []string            `json:"unresolvedRequirements"`
		Rationale              string              `json:"rationale"`
		RiskSummary            PatchRiskSummary    `json:"riskSummary"`
		Provider               PatchProvider       `json:"provider"`
		GeneratedAt            string              `json:"generatedAt"`
	}
	decoder := json.NewDecoder(bytes.NewReader(normalized))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&raw); err != nil {
		return err
	}
	operations := make([]PatchOperation, 0, len(raw.Operations))
	for index, operationData := range raw.Operations {
		operation, err := decodePatchOperation(operationData)
		if err != nil {
			return fmt.Errorf("operation %d: %w", index, err)
		}
		operations = append(operations, operation)
	}
	*patch = WorkflowPatch{
		SchemaVersion: raw.SchemaVersion, CatalogVersion: raw.CatalogVersion, PatchID: raw.PatchID, SessionID: raw.SessionID,
		BaseDefinitionHash: raw.BaseDefinitionHash, CatalogHash: raw.CatalogHash,
		Operations: operations, ElementAssignments: raw.ElementAssignments,
		ReferencedElementRefs: raw.ReferencedElementRefs, UnresolvedRequirements: raw.UnresolvedRequirements,
		Rationale: raw.Rationale, RiskSummary: raw.RiskSummary, Provider: raw.Provider, GeneratedAt: raw.GeneratedAt,
	}
	return nil
}

func decodePatchOperation(data []byte) (PatchOperation, error) {
	var discriminator struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(data, &discriminator); err != nil {
		return nil, err
	}
	var operation PatchOperation
	switch discriminator.Kind {
	case "addNode":
		operation = &AddNodeOperation{}
	case "updateNode":
		operation = &UpdateNodeOperation{}
	case "moveNode":
		operation = &MoveNodeOperation{}
	case "removeNode":
		operation = &RemoveNodeOperation{}
	case "addEdge":
		operation = &AddEdgeOperation{}
	case "updateEdge":
		operation = &UpdateEdgeOperation{}
	case "removeEdge":
		operation = &RemoveEdgeOperation{}
	case "setVariable":
		operation = &SetVariableOperation{}
	case "removeVariable":
		operation = &RemoveVariableOperation{}
	default:
		return nil, fmt.Errorf("unknown operation kind %q", discriminator.Kind)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(operation); err != nil {
		return nil, err
	}
	return operation, nil
}

type ElementAssignment struct {
	OperationID string `json:"operationId"`
	NodeID      string `json:"nodeId,omitempty"`
	ClientRef   string `json:"clientRef,omitempty"`
	ConfigPath  string `json:"configPath"`
	ElementRef  string `json:"elementRef"`
	Role        string `json:"role"`
	Required    bool   `json:"required"`
}

type ValidationFinding struct {
	Code        string `json:"code"`
	Severity    string `json:"severity"`
	Message     string `json:"message"`
	OperationID string `json:"operationId,omitempty"`
	NodeID      string `json:"nodeId,omitempty"`
	EdgeID      string `json:"edgeId,omitempty"`
	ConfigPath  string `json:"configPath,omitempty"`
	Action      string `json:"action,omitempty"`
}

type ValidationReport struct {
	SchemaVersion   int                 `json:"schemaVersion"`
	Status          string              `json:"status"`
	Findings        []ValidationFinding `json:"findings"`
	ApplyEnabled    bool                `json:"applyEnabled"`
	BlockingReasons []string            `json:"blockingReasons"`
}

type PatchEvaluation struct {
	Definition     WorkflowDefinition `json:"definition"`
	IDMap          map[string]string  `json:"idMap"`
	DefinitionHash string             `json:"definitionHash"`
	ExecutionHash  string             `json:"executionHash"`
	Operations     []PatchOperation   `json:"operations"`
	Report         ValidationReport   `json:"report"`
}

type NodeCatalog struct {
	SchemaVersion       int           `json:"schemaVersion"`
	Version             int           `json:"version"`
	Kind                string        `json:"kind"`
	ReservedRuntimeKeys []string      `json:"reservedRuntimeKeys"`
	Nodes               []CatalogNode `json:"nodes"`
}

type CatalogNode struct {
	Type                string               `json:"type"`
	Label               string               `json:"label"`
	Group               string               `json:"group"`
	Description         string               `json:"description"`
	Aliases             []string             `json:"aliases"`
	AutomaCategory      string               `json:"automaCategory,omitempty"`
	AutomaID            string               `json:"automaId,omitempty"`
	DocsURL             string               `json:"docsUrl,omitempty"`
	RunnerHandler       string               `json:"runnerHandler"`
	RegistryStatus      string               `json:"registryStatus,omitempty"`
	DefaultConfig       map[string]any       `json:"defaultConfig"`
	LegacyDefaultConfig map[string]any       `json:"legacyDefaultConfig"`
	AIDefaultConfig     map[string]any       `json:"aiDefaultConfig"`
	Sections            []CatalogSection     `json:"sections"`
	Ports               []CatalogPort        `json:"ports"`
	ControlFlow         bool                 `json:"controlFlow"`
	RuntimeStateKeys    []string             `json:"runtimeStateKeys"`
	SelectorAssignments []SelectorAssignment `json:"selectorAssignments"`
	Entry               bool                 `json:"entry"`
	LoopController      bool                 `json:"loopController"`
	LoopControllerWhen  map[string]any       `json:"loopControllerWhen,omitempty"`
	AI                  CatalogAIPolicy      `json:"ai"`
	RepairPolicy        CatalogRepairPolicy  `json:"repairPolicy"`
}

type CatalogSection struct {
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Fields      []CatalogField `json:"fields"`
}

type CatalogField struct {
	Key              string           `json:"key"`
	Label            string           `json:"label"`
	Kind             string           `json:"kind"`
	Required         bool             `json:"required"`
	DefaultValue     any              `json:"defaultValue,omitempty"`
	Placeholder      string           `json:"placeholder,omitempty"`
	Hint             string           `json:"hint,omitempty"`
	Rows             int              `json:"rows,omitempty"`
	Min              *float64         `json:"min,omitempty"`
	Max              *float64         `json:"max,omitempty"`
	Span             string           `json:"span,omitempty"`
	AddLabel         string           `json:"addLabel,omitempty"`
	Language         string           `json:"language,omitempty"`
	ConditionScope   string           `json:"conditionScope,omitempty"`
	VisibleCondition map[string]any   `json:"visibleCondition"`
	Options          []map[string]any `json:"options"`
	ObjectFields     []map[string]any `json:"objectFields"`
	AIWritable       bool             `json:"aiWritable"`
	UIHidden         bool             `json:"uiHidden,omitempty"`
}

type CatalogPort struct {
	EdgeType     string         `json:"edgeType"`
	Label        string         `json:"label"`
	Condition    string         `json:"condition"`
	MinEdges     int            `json:"minEdges"`
	MaxEdges     int            `json:"maxEdges"`
	RequiredWhen map[string]any `json:"requiredWhen,omitempty"`
}

type SelectorAssignment struct {
	SelectorPath        string `json:"selectorPath,omitempty"`
	SelectorPathPattern string `json:"selectorPathPattern,omitempty"`
	FindByPath          string `json:"findByPath,omitempty"`
	FindByPathPattern   string `json:"findByPathPattern,omitempty"`
	BindingPath         string `json:"bindingPath"`
	SelectorActionPath  string `json:"selectorActionPath,omitempty"`
	Role                string `json:"role"`
	Required            bool   `json:"required,omitempty"`
	AIWritable          *bool  `json:"aiWritable,omitempty"`
}

type CatalogAIPolicy struct {
	Eligible    bool             `json:"eligible"`
	MinimumRisk string           `json:"minimumRisk"`
	RiskRules   []map[string]any `json:"riskRules"`
}

type CatalogRepairPolicy struct {
	Eligible        bool     `json:"eligible"`
	WritablePaths   []string `json:"writablePaths"`
	ResumeSafePaths []string `json:"resumeSafePaths"`
}

type WorkflowTemplateCatalog struct {
	SchemaVersion int                `json:"schemaVersion"`
	Kind          string             `json:"kind"`
	Templates     []WorkflowTemplate `json:"templates"`
}

type WorkflowTemplate struct {
	Key           string                 `json:"key"`
	Title         string                 `json:"title"`
	Category      string                 `json:"category"`
	Description   string                 `json:"description"`
	Tags          []string               `json:"tags"`
	Kind          string                 `json:"kind"`
	SchemaVersion int                    `json:"schemaVersion"`
	Nodes         []WorkflowTemplateNode `json:"nodes"`
	Edges         []WorkflowTemplateEdge `json:"edges"`
	Variables     map[string]string      `json:"variables"`
	Settings      map[string]string      `json:"settings"`
}

type WorkflowTemplateNode struct {
	Ref    string         `json:"ref"`
	Type   string         `json:"type"`
	Label  string         `json:"label"`
	X      float64        `json:"x"`
	Y      float64        `json:"y"`
	Config map[string]any `json:"config"`
}

type WorkflowTemplateEdge struct {
	SourceRef    string `json:"sourceRef"`
	TargetRef    string `json:"targetRef"`
	Label        string `json:"label,omitempty"`
	Condition    string `json:"condition,omitempty"`
	EdgeType     string `json:"edgeType,omitempty"`
	PathStrategy string `json:"pathStrategy,omitempty"`
	Description  string `json:"description,omitempty"`
}

func normalizedLimits(limits Limits) Limits {
	defaults := DefaultLimits()
	if limits.MaxBytes <= 0 {
		limits.MaxBytes = defaults.MaxBytes
	}
	if limits.MaxDepth <= 0 {
		limits.MaxDepth = defaults.MaxDepth
	}
	if limits.MaxNodes <= 0 {
		limits.MaxNodes = defaults.MaxNodes
	}
	if limits.MaxEdges <= 0 {
		limits.MaxEdges = defaults.MaxEdges
	}
	if limits.MaxStringBytes <= 0 {
		limits.MaxStringBytes = defaults.MaxStringBytes
	}
	return limits
}

func decodeUniqueJSON(raw []byte, maxDepth int) (any, error) {
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("JSON contains invalid UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	value, err := decodeUniqueValue(decoder, 0, maxDepth)
	if err != nil {
		return nil, err
	}
	if token, err := decoder.Token(); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("unexpected trailing JSON token %v", token)
	}
	return value, nil
}

func decodeUniqueValue(decoder *json.Decoder, depth, maxDepth int) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	delimiter, isDelimiter := token.(json.Delim)
	if !isDelimiter {
		return token, nil
	}
	containerDepth := depth + 1
	if containerDepth > maxDepth {
		return nil, fmt.Errorf("JSON depth exceeds %d", maxDepth)
	}
	switch delimiter {
	case '{':
		object := map[string]any{}
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyToken.(string)
			if !ok {
				return nil, fmt.Errorf("object key is not a string")
			}
			if _, exists := object[key]; exists {
				return nil, fmt.Errorf("duplicate JSON key %q", key)
			}
			value, err := decodeUniqueValue(decoder, containerDepth, maxDepth)
			if err != nil {
				return nil, err
			}
			object[key] = value
		}
		if _, err := decoder.Token(); err != nil {
			return nil, err
		}
		return object, nil
	case '[':
		array := []any{}
		for decoder.More() {
			value, err := decodeUniqueValue(decoder, containerDepth, maxDepth)
			if err != nil {
				return nil, err
			}
			array = append(array, value)
		}
		if _, err := decoder.Token(); err != nil {
			return nil, err
		}
		return array, nil
	default:
		return nil, fmt.Errorf("unexpected JSON delimiter %q", delimiter)
	}
}

func validateStringLimit(value any, maxBytes int) error {
	switch typed := value.(type) {
	case string:
		if len(typed) > maxBytes {
			return fmt.Errorf("JSON string exceeds %d bytes", maxBytes)
		}
	case []any:
		for _, item := range typed {
			if err := validateStringLimit(item, maxBytes); err != nil {
				return err
			}
		}
	case map[string]any:
		for key, item := range typed {
			if len(key) > maxBytes {
				return fmt.Errorf("JSON key exceeds %d bytes", maxBytes)
			}
			if err := validateStringLimit(item, maxBytes); err != nil {
				return err
			}
		}
	}
	return nil
}

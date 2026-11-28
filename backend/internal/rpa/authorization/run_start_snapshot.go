package authorization

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"trace-browser/backend/internal/rpaassistant/grounding"
	sharedrpa "trace-browser/shared/rpa"
)

type RunOrigin uint8

const (
	RunOriginInteractive RunOrigin = iota + 1
	RunOriginDesignerPlan
	RunOriginRPATask
)

func (o RunOrigin) String() string {
	switch o {
	case RunOriginInteractive:
		return "interactive"
	case RunOriginDesignerPlan:
		return "designer-plan"
	case RunOriginRPATask:
		return "rpa-task"
	default:
		return "unknown"
	}
}

type InteractiveRunMode string

const (
	InteractiveRunWorkflow   InteractiveRunMode = "workflow"
	InteractiveRunFromNode   InteractiveRunMode = "from-node"
	InteractiveRunSingleNode InteractiveRunMode = "single-node"
)

func ParseInteractiveRunMode(value string) (InteractiveRunMode, error) {
	switch strings.TrimSpace(value) {
	case "", string(InteractiveRunWorkflow):
		return InteractiveRunWorkflow, nil
	case string(InteractiveRunFromNode):
		return InteractiveRunFromNode, nil
	case string(InteractiveRunSingleNode):
		return InteractiveRunSingleNode, nil
	default:
		return "", invalidRun("interactive run mode is not supported: %s", value)
	}
}

type InteractiveRunRequest struct {
	RunID                  string
	WorkflowID             string
	Definition             sharedrpa.WorkflowDefinition
	ProfileID              string
	TargetID               string
	TargetURL              string
	TargetOrigin           string
	Mode                   InteractiveRunMode
	StartNodeID            string
	Resume                 map[string]any
	RepairCheckpointID     string
	RepairCheckpointDigest string
	RepairStateDigest      string
	Origin                 RunOrigin
}

type WorkflowDependency struct {
	WorkflowID     string
	Name           string
	Definition     sharedrpa.WorkflowDefinition
	DefinitionJSON string
}

type PackageDependency struct {
	PackageID      string
	WorkflowID     string
	Name           string
	PackageType    string
	Definition     sharedrpa.WorkflowDefinition
	DefinitionJSON string
}

type RunSnapshotData struct {
	Settings  map[string]any
	Storage   map[string]any
	Workflows map[string]WorkflowDependency
	Packages  map[string]PackageDependency
}

type RunSnapshotReader interface {
	ReadRunSnapshot(context.Context, string) (RunSnapshotData, error)
}

type RunSnapshotReaderFunc func(context.Context, string) (RunSnapshotData, error)

func (f RunSnapshotReaderFunc) ReadRunSnapshot(ctx context.Context, workflowID string) (RunSnapshotData, error) {
	return f(ctx, workflowID)
}

type ReachableRiskProjection struct {
	OwnerID       string   `json:"ownerId"`
	CallPath      string   `json:"callPath"`
	StartNodeID   string   `json:"startNodeId"`
	NodeIDs       []string `json:"nodeIds"`
	ExecutionMode string   `json:"executionMode"`
}

type DependencySnapshot struct {
	Key           string                       `json:"key"`
	Kind          string                       `json:"kind"`
	ID            string                       `json:"id"`
	WorkflowID    string                       `json:"workflowId"`
	Name          string                       `json:"name"`
	PackageType   string                       `json:"packageType,omitempty"`
	Definition    sharedrpa.WorkflowDefinition `json:"definition"`
	ExecutionHash string                       `json:"executionHash"`
	CallPaths     []string                     `json:"callPaths"`
	Reachable     ReachableRiskProjection      `json:"reachable"`
}

type RunStartSnapshot struct {
	SchemaVersion             int                           `json:"schemaVersion"`
	RunID                     string                        `json:"runId"`
	WorkflowID                string                        `json:"workflowId"`
	Definition                sharedrpa.WorkflowDefinition  `json:"definition"`
	ExecutionHash             string                        `json:"executionHash"`
	CatalogHash               string                        `json:"catalogHash"`
	Reachable                 ReachableRiskProjection       `json:"reachable"`
	ProfileID                 string                        `json:"profileId"`
	TargetID                  string                        `json:"targetId"`
	TargetURL                 string                        `json:"targetUrl"`
	TargetOrigin              string                        `json:"targetOrigin"`
	Mode                      InteractiveRunMode            `json:"mode"`
	StartNodeID               string                        `json:"startNodeId"`
	Origin                    string                        `json:"origin"`
	Settings                  map[string]any                `json:"settings"`
	Storage                   map[string]any                `json:"storage"`
	InitialVariables          map[string]any                `json:"initialVariables"`
	ReservedState             map[string]any                `json:"reservedState"`
	Resume                    map[string]any                `json:"resume"`
	RepairCheckpointID        string                        `json:"repairCheckpointId,omitempty"`
	RepairCheckpointDigest    string                        `json:"repairCheckpointDigest,omitempty"`
	RepairStateDigest         string                        `json:"repairStateDigest,omitempty"`
	RenderedInitialValues     map[string]string             `json:"renderedInitialValues"`
	BindingVerification       grounding.BindingVerification `json:"bindingVerification"`
	BindingVerificationDigest string                        `json:"bindingVerificationDigest"`
	Dependencies              map[string]DependencySnapshot `json:"dependencies"`
	DependencySnapshotDigest  string                        `json:"dependencySnapshotDigest"`
}

func BuildRunStartSnapshot(ctx context.Context, reader RunSnapshotReader, req InteractiveRunRequest, bindings grounding.BindingVerification) (RunStartSnapshot, error) {
	if strings.TrimSpace(req.ProfileID) == "" {
		return RunStartSnapshot{}, invalidRun("profile ID is required")
	}
	return BuildWorkflowPreviewSnapshot(ctx, reader, req, bindings)
}

// BuildWorkflowPreviewSnapshot projects the graph for risk assessment while editing,
// before a browser profile is selected for a run.
func BuildWorkflowPreviewSnapshot(ctx context.Context, reader RunSnapshotReader, req InteractiveRunRequest, bindings grounding.BindingVerification) (RunStartSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return RunStartSnapshot{}, err
	}
	if reader == nil {
		return RunStartSnapshot{}, invalidRun("run snapshot reader is required")
	}
	req.WorkflowID = strings.TrimSpace(req.WorkflowID)
	req.ProfileID = strings.TrimSpace(req.ProfileID)
	if req.WorkflowID == "" {
		return RunStartSnapshot{}, invalidRun("workflow ID is required")
	}
	if req.Origin == 0 {
		req.Origin = RunOriginInteractive
	}
	if req.Origin == RunOriginInteractive {
		mode, err := ParseInteractiveRunMode(string(req.Mode))
		if err != nil {
			return RunStartSnapshot{}, err
		}
		req.Mode = mode
	} else if req.Mode == "" {
		req.Mode = InteractiveRunWorkflow
	}
	if req.Origin == RunOriginInteractive && !bindings.Fresh {
		return RunStartSnapshot{}, newError(CodeBindingStale, "selector bindings are stale or ambiguous", true, nil)
	}

	data, err := reader.ReadRunSnapshot(ctx, req.WorkflowID)
	if err != nil {
		return RunStartSnapshot{}, fmt.Errorf("read run snapshot: %w", err)
	}
	executionHash, err := sharedrpa.ExecutionHash(req.Definition)
	if err != nil {
		return RunStartSnapshot{}, fmt.Errorf("hash execution definition: %w", err)
	}
	initial := initialVariables(req.Definition, data.Settings, data.Storage, req.Resume)
	dependencies, rendered, err := buildDependencyClosure(req, data, initial)
	if err != nil {
		return RunStartSnapshot{}, err
	}
	reachable, err := projectReachable(req.WorkflowID, "root", req.Definition, req.Mode, req.StartNodeID)
	if err != nil {
		return RunStartSnapshot{}, err
	}
	bindingDigest, err := hashCanonical(bindingDigestProjection(bindings))
	if err != nil {
		return RunStartSnapshot{}, fmt.Errorf("hash binding verification: %w", err)
	}
	dependencyDigest, err := dependencySnapshotDigest(dependencies)
	if err != nil {
		return RunStartSnapshot{}, fmt.Errorf("hash dependency snapshot: %w", err)
	}
	targetOrigin := strings.TrimSpace(req.TargetOrigin)
	if targetOrigin == "" {
		targetOrigin = canonicalOrigin(req.TargetURL)
	}
	return RunStartSnapshot{
		SchemaVersion: 1, RunID: strings.TrimSpace(req.RunID), WorkflowID: req.WorkflowID,
		Definition: cloneDefinition(req.Definition), ExecutionHash: executionHash, CatalogHash: sharedrpa.CatalogHash(),
		Reachable: reachable, ProfileID: req.ProfileID, TargetID: strings.TrimSpace(req.TargetID),
		TargetURL: strings.TrimSpace(req.TargetURL), TargetOrigin: targetOrigin, Mode: req.Mode,
		StartNodeID: strings.TrimSpace(req.StartNodeID), Origin: req.Origin.String(),
		Settings: cloneMap(data.Settings), Storage: cloneMap(data.Storage), InitialVariables: initial,
		ReservedState: reservedValues(initial), Resume: cloneMap(req.Resume),
		RepairCheckpointID: strings.TrimSpace(req.RepairCheckpointID), RepairCheckpointDigest: strings.TrimSpace(req.RepairCheckpointDigest),
		RepairStateDigest: strings.TrimSpace(req.RepairStateDigest), RenderedInitialValues: rendered,
		BindingVerification: bindings, BindingVerificationDigest: bindingDigest,
		Dependencies: dependencies, DependencySnapshotDigest: dependencyDigest,
	}, nil
}

func RunStartHash(snapshot RunStartSnapshot) (string, error) {
	// Full definitions remain frozen for execution. Their semantic hashes bind the
	// permit while presentation-only layout stays outside authorization identity.
	snapshot.Definition = sharedrpa.WorkflowDefinition{}
	snapshot.Dependencies = nil
	return hashCanonical(snapshot)
}

func dependencySnapshotDigest(dependencies map[string]DependencySnapshot) (string, error) {
	type dependencyIdentity struct {
		Key, Kind, ID, WorkflowID, Name, PackageType, ExecutionHash string
		CallPaths                                                   []string
		Reachable                                                   ReachableRiskProjection
	}
	identities := make([]dependencyIdentity, 0, len(dependencies))
	for _, dependency := range dependencies {
		identities = append(identities, dependencyIdentity{
			Key: dependency.Key, Kind: dependency.Kind, ID: dependency.ID, WorkflowID: dependency.WorkflowID,
			Name: dependency.Name, PackageType: dependency.PackageType, ExecutionHash: dependency.ExecutionHash,
			CallPaths: append([]string(nil), dependency.CallPaths...), Reachable: dependency.Reachable,
		})
	}
	sort.Slice(identities, func(i, j int) bool { return identities[i].Key < identities[j].Key })
	return hashCanonical(identities)
}

func initialVariables(definition sharedrpa.WorkflowDefinition, settings, storage, resume map[string]any) map[string]any {
	values := make(map[string]any, len(definition.Variables))
	for key, value := range definition.Variables {
		values[key] = value
	}
	if strings.TrimSpace(stringValue(settings["variableRestoreMode"])) != "definition-only" {
		stored := mapValue(storage["allVariables"])
		if len(stored) == 0 {
			stored = mapValue(storage["variables"])
		}
		for key, value := range stored {
			values[key] = value
		}
	}
	for key, value := range mapValue(resume["variables"]) {
		values[key] = value
	}
	return cloneMap(values)
}

func reservedValues(values map[string]any) map[string]any {
	reserved := map[string]any{}
	for key, value := range values {
		if strings.HasPrefix(key, "__") {
			reserved[key] = value
		}
	}
	return reserved
}

func bindingDigestProjection(verification grounding.BindingVerification) any {
	results := append([]grounding.BindingResult(nil), verification.Results...)
	sort.Slice(results, func(i, j int) bool {
		if results[i].OwnerID != results[j].OwnerID {
			return results[i].OwnerID < results[j].OwnerID
		}
		if results[i].CallPath != results[j].CallPath {
			return results[i].CallPath < results[j].CallPath
		}
		if results[i].NodeID != results[j].NodeID {
			return results[i].NodeID < results[j].NodeID
		}
		return results[i].ConfigPath < results[j].ConfigPath
	})
	return struct {
		Fresh, MaterialChange            bool
		DOMSignature                     string
		CheckedBindingCount, LegacyCount int
		Results                          []grounding.BindingResult
	}{verification.Fresh, verification.MaterialChange, verification.DOMSignature, verification.CheckedBindingCount, verification.LegacySelectorCount, results}
}

func canonicalOrigin(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	return strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host)
}

func cloneDefinition(definition sharedrpa.WorkflowDefinition) sharedrpa.WorkflowDefinition {
	data, _ := json.Marshal(definition)
	var cloned sharedrpa.WorkflowDefinition
	_ = json.Unmarshal(data, &cloned)
	return cloned
}

func cloneMap(input map[string]any) map[string]any {
	if input == nil {
		return map[string]any{}
	}
	data, _ := json.Marshal(input)
	result := map[string]any{}
	_ = json.Unmarshal(data, &result)
	return result
}

func mapValue(value any) map[string]any {
	if typed, ok := value.(map[string]any); ok {
		return typed
	}
	return map[string]any{}
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func hashCanonical(value any) (string, error) {
	canonical, err := sharedrpa.CanonicalJSON(value)
	if err != nil {
		return "", err
	}
	return sha256Hex(canonical), nil
}

func sha256Hex(value []byte) string {
	sum := sha256.Sum256(value)
	return fmt.Sprintf("%x", sum[:])
}

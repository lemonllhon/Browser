package repair

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	sharedrpa "trace-browser/shared/rpa"
)

type ScopeInput struct {
	WorkflowID         string
	Definition         sharedrpa.WorkflowDefinition
	BaseDefinitionHash string
	ExecutionHash      string
	Catalog            sharedrpa.NodeCatalog
	CatalogHash        string
	RunID              string
	StepID             string
	NodeID             string
	Category           FailureCategory
	EvidenceDigest     string
	Now                time.Time
	NewID              func(string) (string, error)
}

func BuildScope(input ScopeInput) (RepairScope, error) {
	input.WorkflowID = strings.TrimSpace(input.WorkflowID)
	input.RunID = strings.TrimSpace(input.RunID)
	input.StepID = strings.TrimSpace(input.StepID)
	input.NodeID = strings.TrimSpace(input.NodeID)
	input.EvidenceDigest = strings.TrimSpace(input.EvidenceDigest)
	if input.WorkflowID == "" || input.RunID == "" || input.StepID == "" || input.NodeID == "" || input.BaseDefinitionHash == "" || input.ExecutionHash == "" || input.CatalogHash == "" || input.EvidenceDigest == "" {
		return RepairScope{}, &Error{Code: CodeInvalidFailure, Message: "Repair failure identity is incomplete"}
	}
	if !validFailureCategory(input.Category) {
		return RepairScope{}, &Error{Code: CodeInvalidFailure, Message: "Repair failure category is invalid"}
	}
	nodes := make(map[string]sharedrpa.WorkflowNode, len(input.Definition.Nodes))
	for _, node := range input.Definition.Nodes {
		nodes[node.ID] = node
	}
	failed, ok := nodes[input.NodeID]
	if !ok {
		return RepairScope{}, &Error{Code: CodeInvalidFailure, Message: "Failed node is absent from workflow"}
	}
	policies := make(map[string]sharedrpa.CatalogRepairPolicy, len(input.Catalog.Nodes))
	for _, node := range input.Catalog.Nodes {
		policies[node.Type] = node.RepairPolicy
	}
	failedPolicy, ok := policies[failed.Type]
	if !ok || !failedPolicy.Eligible || len(failedPolicy.WritablePaths) == 0 || input.Category == CategoryPolicy || input.Category == CategoryCancellation || input.Category == CategoryUnsupported {
		return RepairScope{}, &Error{Code: CodeIneligible, Message: "Failed step is not eligible for AI repair"}
	}

	allowedNodes := map[string]bool{input.NodeID: true}
	allowedEdges := map[string]bool{}
	attachments := []ScopeAttachment{}
	if categoryAllowsNeighborRepair(input.Category) {
		for _, edge := range input.Definition.Edges {
			if edge.Source != input.NodeID && edge.Target != input.NodeID {
				continue
			}
			neighborID := edge.Source
			if neighborID == input.NodeID {
				neighborID = edge.Target
			}
			if neighbor, exists := nodes[neighborID]; exists && policies[neighbor.Type].Eligible {
				allowedNodes[neighborID] = true
				allowedEdges[edge.ID] = true
				attachments = append(attachments, ScopeAttachment{SourceNodeID: edge.Source, TargetNodeID: edge.Target, EdgeID: edge.ID})
			}
		}
	}
	writable := make(map[string][]string, len(allowedNodes))
	for nodeID := range allowedNodes {
		paths := append([]string(nil), policies[nodes[nodeID].Type].WritablePaths...)
		if nodeID != input.NodeID {
			paths = intersectStrings(paths, policies[nodes[nodeID].Type].ResumeSafePaths)
		}
		sort.Strings(paths)
		writable[nodeID] = paths
	}
	nodeIDs := sortedKeys(allowedNodes)
	edgeIDs := sortedKeys(allowedEdges)
	sort.Slice(attachments, func(i, j int) bool {
		return attachments[i].EdgeID < attachments[j].EdgeID
	})
	operationKinds := []string{"updateNode"}
	newNodeTypes := []string{}
	if categoryAllowsNeighborRepair(input.Category) {
		operationKinds = append(operationKinds, "addNode", "addEdge", "updateEdge", "removeEdge")
		if input.Category == CategoryTimeout || input.Category == CategoryNavigation {
			newNodeTypes = append(newNodeTypes, "delay", "wait-connections")
		}
		if input.Category == CategoryAssertion {
			newNodeTypes = append(newNodeTypes, "conditions")
		}
	}
	newNodeTypes = existingEligibleTypes(newNodeTypes, policies)
	newNodePaths := make(map[string][]string, len(newNodeTypes))
	for _, nodeType := range newNodeTypes {
		paths := append([]string(nil), policies[nodeType].WritablePaths...)
		sort.Strings(paths)
		newNodePaths[nodeType] = paths
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if input.NewID == nil {
		input.NewID = randomID
	}
	scopeID, err := input.NewID("repair-scope-")
	if err != nil || strings.TrimSpace(scopeID) == "" {
		return RepairScope{}, &Error{Code: CodeInvalidFailure, Message: "Repair scope ID could not be issued", Cause: err}
	}
	chainID := failureChainID(input.RunID, input.StepID)
	scope := RepairScope{
		SchemaVersion: SchemaVersion, ScopeID: scopeID, FailureChainID: chainID,
		WorkflowID: input.WorkflowID, BaseDefinitionHash: input.BaseDefinitionHash, ExecutionHash: input.ExecutionHash,
		CatalogVersion: input.Catalog.Version, CatalogHash: input.CatalogHash,
		FailedRunID: input.RunID, FailedStepID: input.StepID, FailedNodeID: input.NodeID, Category: input.Category,
		AllowedNodeIDs: nodeIDs, AllowedEdgeIDs: edgeIDs, AttachmentBoundaries: attachments,
		OperationKinds: operationKinds, WritablePaths: writable, AllowedNewNodeTypes: newNodeTypes, AllowedNewNodePaths: newNodePaths,
		EvidenceDigest: input.EvidenceDigest, IssuedAt: now, ExpiresAt: now.Add(FailureChainTTL),
	}
	scope.Digest, err = scopeDigest(scope)
	if err != nil {
		return RepairScope{}, &Error{Code: CodeInvalidFailure, Message: "Repair scope could not be bound", Cause: err}
	}
	return scope, nil
}

func ValidateScope(scope RepairScope, patch sharedrpa.WorkflowPatch, now time.Time) error {
	if now.UTC().IsZero() {
		now = time.Now().UTC()
	}
	if !now.UTC().Before(scope.ExpiresAt) {
		return &Error{Code: CodeScopeStale, Message: "Repair scope expired"}
	}
	digest, err := scopeDigest(scope)
	if err != nil || digest != scope.Digest {
		return &Error{Code: CodeScopeStale, Message: "Repair scope binding changed", Cause: err}
	}
	if patch.BaseDefinitionHash != scope.BaseDefinitionHash || patch.CatalogVersion != scope.CatalogVersion || patch.CatalogHash != scope.CatalogHash {
		return &Error{Code: CodeScopeStale, Message: "Repair patch contract is stale"}
	}
	allowedKinds := stringSet(scope.OperationKinds)
	allowedNodes := stringSet(scope.AllowedNodeIDs)
	allowedEdges := stringSet(scope.AllowedEdgeIDs)
	allowedTypes := stringSet(scope.AllowedNewNodeTypes)
	addedRefs := map[string]bool{}
	addedAt := map[string]int{}
	for operationIndex, operation := range patch.Operations {
		if added, ok := operation.(*sharedrpa.AddNodeOperation); ok {
			if !allowedTypes[added.NodeType] || strings.TrimSpace(added.ClientRef) == "" || addedRefs[added.ClientRef] {
				return &Error{Code: CodeScopeViolation, Message: "Repair patch adds an out-of-scope node"}
			}
			addedRefs[added.ClientRef] = true
			addedAt[added.ClientRef] = operationIndex
		}
	}
	boundaryEdges := map[string][]struct {
		index  int
		source string
		target string
	}{}
	removedEdges := map[string]bool{}
	for operationIndex, operation := range patch.Operations {
		if operation == nil || !allowedKinds[operation.OperationKind()] {
			return &Error{Code: CodeScopeViolation, Message: "Repair patch contains an out-of-scope operation"}
		}
		switch typed := operation.(type) {
		case *sharedrpa.UpdateNodeOperation:
			if !allowedNodes[typed.NodeID] || !pathsAllowed(scope.WritablePaths[typed.NodeID], typed.Set, typed.Unset) {
				return &Error{Code: CodeScopeViolation, Message: "Repair patch writes an out-of-scope node path"}
			}
		case *sharedrpa.AddNodeOperation:
			if !addedRefs[typed.ClientRef] || !addNodeConfigAllowed(scope.AllowedNewNodePaths[typed.NodeType], typed.Config) {
				return &Error{Code: CodeScopeViolation, Message: "Repair patch adds an out-of-scope node"}
			}
		case *sharedrpa.UpdateEdgeOperation:
			if !allowedEdges[typed.EdgeID] || !edgeFieldsAllowed(typed.Set) {
				return &Error{Code: CodeScopeViolation, Message: "Repair patch writes an out-of-scope edge"}
			}
		case *sharedrpa.AddEdgeOperation:
			clientRef := ""
			if addedRefs[typed.SourceRef] {
				clientRef = typed.SourceRef
			} else if addedRefs[typed.TargetRef] {
				clientRef = typed.TargetRef
			}
			if clientRef == "" || !attachmentAllowed(scope.AttachmentBoundaries, typed.SourceRef, typed.TargetRef, allowedNodes, addedRefs) {
				return &Error{Code: CodeScopeViolation, Message: "Repair patch attaches an edge outside the issued boundary"}
			}
			boundaryEdges[clientRef] = append(boundaryEdges[clientRef], struct {
				index  int
				source string
				target string
			}{operationIndex, typed.SourceRef, typed.TargetRef})
		case *sharedrpa.RemoveEdgeOperation:
			if !allowedEdges[typed.EdgeID] {
				return &Error{Code: CodeScopeViolation, Message: "Repair patch removes an out-of-scope edge"}
			}
			removedEdges[typed.EdgeID] = true
		default:
			return &Error{Code: CodeScopeViolation, Message: "Repair patch operation is not admitted by repair mode"}
		}
	}
	usedBoundaries := map[string]bool{}
	for clientRef := range addedRefs {
		edges := boundaryEdges[clientRef]
		if len(edges) != 2 || addedAt[clientRef] >= edges[0].index || edges[0].index >= edges[1].index {
			return &Error{Code: CodeScopeViolation, Message: "Repair node must occupy one ordered source-to-new-to-target boundary"}
		}
		matched := false
		for _, boundary := range scope.AttachmentBoundaries {
			if !usedBoundaries[boundary.EdgeID] && removedEdges[boundary.EdgeID] && edges[0].source == boundary.SourceNodeID && edges[0].target == clientRef && edges[1].source == clientRef && edges[1].target == boundary.TargetNodeID {
				matched = true
				usedBoundaries[boundary.EdgeID] = true
				break
			}
		}
		if !matched {
			return &Error{Code: CodeScopeViolation, Message: "Repair node attachment does not match one issued boundary"}
		}
	}
	for _, assignment := range patch.ElementAssignments {
		if assignment.NodeID != "" && !allowedNodes[assignment.NodeID] {
			return &Error{Code: CodeScopeViolation, Message: "Repair element assignment targets an out-of-scope node"}
		}
		if assignment.ClientRef != "" && !addedRefs[assignment.ClientRef] {
			return &Error{Code: CodeScopeViolation, Message: "Repair element assignment targets an unknown repair node"}
		}
		if assignment.ClientRef != "" {
			for _, operation := range patch.Operations {
				if added, ok := operation.(*sharedrpa.AddNodeOperation); ok && added.ClientRef == assignment.ClientRef && !pathAllowed(scope.AllowedNewNodePaths[added.NodeType], assignment.ConfigPath) {
					return &Error{Code: CodeScopeViolation, Message: "Repair element assignment uses an out-of-scope new-node path"}
				}
			}
		}
	}
	return nil
}

func scopeDigest(scope RepairScope) (string, error) {
	copy := scope
	copy.Digest = ""
	canonical, err := sharedrpa.CanonicalJSON(copy)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(canonical)
	return hex.EncodeToString(hash[:]), nil
}

func DigestEvidence(evidence SanitizedEvidence) (string, error) {
	canonical, err := sharedrpa.CanonicalJSON(evidence)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(canonical)
	return hex.EncodeToString(hash[:]), nil
}

func failureChainID(runID, stepID string) string {
	hash := sha256.Sum256([]byte(strings.TrimSpace(runID) + "\x00" + strings.TrimSpace(stepID)))
	return "failure-chain-" + hex.EncodeToString(hash[:16])
}

func FailureChainID(runID, stepID string) string {
	return failureChainID(runID, stepID)
}

func randomID(prefix string) (string, error) {
	value := make([]byte, 24)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(value), nil
}

func validFailureCategory(category FailureCategory) bool {
	switch category {
	case CategorySelectorMissing, CategorySelectorAmbiguous, CategorySelectorStale, CategoryTimeout, CategoryNavigation,
		CategoryAssertion, CategoryInputConfig, CategoryRuntime, CategoryPolicy, CategoryCancellation, CategoryUnsupported:
		return true
	default:
		return false
	}
}

func categoryAllowsNeighborRepair(category FailureCategory) bool {
	return category == CategoryTimeout || category == CategoryNavigation || category == CategoryAssertion
}

func existingEligibleTypes(input []string, policies map[string]sharedrpa.CatalogRepairPolicy) []string {
	result := []string{}
	for _, nodeType := range input {
		if policy, ok := policies[nodeType]; ok && policy.Eligible {
			result = append(result, nodeType)
		}
	}
	sort.Strings(result)
	return result
}

func sortedKeys(input map[string]bool) []string {
	result := make([]string, 0, len(input))
	for value := range input {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func intersectStrings(left, right []string) []string {
	allowed := stringSet(right)
	result := []string{}
	for _, value := range left {
		if allowed[value] {
			result = append(result, value)
		}
	}
	return result
}

func stringSet(values []string) map[string]bool {
	result := make(map[string]bool, len(values))
	for _, value := range values {
		result[value] = true
	}
	return result
}

func pathsAllowed(allowed []string, set map[string]any, unset []string) bool {
	for path := range set {
		if !pathAllowed(allowed, path) {
			return false
		}
	}
	for _, path := range unset {
		if !pathAllowed(allowed, path) {
			return false
		}
	}
	return len(set)+len(unset) > 0
}

func pathAllowed(allowed []string, path string) bool {
	for _, pattern := range allowed {
		if repairPathPatternMatches(pattern, path) {
			return true
		}
	}
	return false
}

func addNodeConfigAllowed(allowed []string, config map[string]any) bool {
	for key := range config {
		path := "/config/" + encodeRepairJSONPointerToken(key)
		if !pathAllowed(allowed, path) {
			return false
		}
	}
	return len(config) > 0
}

func edgeFieldsAllowed(set map[string]any) bool {
	if len(set) == 0 {
		return false
	}
	for path := range set {
		switch path {
		case "condition", "edgeType", "pathStrategy", "description", "label":
		default:
			return false
		}
	}
	return true
}

func attachmentAllowed(boundaries []ScopeAttachment, source, target string, allowedNodes, addedRefs map[string]bool) bool {
	if allowedNodes[source] && allowedNodes[target] {
		for _, boundary := range boundaries {
			if boundary.SourceNodeID == source && boundary.TargetNodeID == target {
				return true
			}
		}
	}
	if addedRefs[source] && allowedNodes[target] || allowedNodes[source] && addedRefs[target] {
		for _, boundary := range boundaries {
			if boundary.SourceNodeID == source || boundary.TargetNodeID == source || boundary.SourceNodeID == target || boundary.TargetNodeID == target {
				return true
			}
		}
	}
	return false
}

func ScopeSummary(scope RepairScope) string {
	return fmt.Sprintf("%s: %d node(s), %d edge(s), %d operation kind(s)", scope.Category, len(scope.AllowedNodeIDs), len(scope.AllowedEdgeIDs), len(scope.OperationKinds))
}

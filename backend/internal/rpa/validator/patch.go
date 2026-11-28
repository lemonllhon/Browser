package validator

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	sharedrpa "trace-browser/shared/rpa"
)

func ValidatePatch(ctx ValidationContext, base sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch) (sharedrpa.PatchEvaluation, error) {
	baseClone, err := cloneDefinition(base)
	if err != nil {
		return sharedrpa.PatchEvaluation{}, err
	}
	baseDefinitionHash, err := sharedrpa.DefinitionHash(baseClone)
	if err != nil {
		return sharedrpa.PatchEvaluation{}, err
	}
	baseExecutionHash, err := sharedrpa.ExecutionHash(baseClone)
	if err != nil {
		return sharedrpa.PatchEvaluation{}, err
	}
	evaluation := sharedrpa.PatchEvaluation{
		Definition: baseClone, IDMap: map[string]string{}, Operations: []sharedrpa.PatchOperation{},
		DefinitionHash: baseDefinitionHash, ExecutionHash: baseExecutionHash,
	}
	patchJSON, err := json.Marshal(patch)
	if err != nil {
		return sharedrpa.PatchEvaluation{}, err
	}
	normalizedPatch, err := ParsePatchJSON(patchJSON, DefaultLimits())
	if err != nil {
		evaluation.Report = reportFromFindings([]sharedrpa.ValidationFinding{finding("patch_limits_exceeded", "error", err.Error())})
		return evaluation, nil
	}
	patch = normalizedPatch
	evaluation.Operations = patch.Operations
	admissionFindings := []sharedrpa.ValidationFinding{}
	if _, err := sharedrpa.CanonicalJSON(patch); err != nil {
		admissionFindings = append(admissionFindings, finding("patch_canonical_invalid", "error", err.Error()))
	}
	if err := validateContractSchema("workflow-patch.v1.schema.json", patch); err != nil {
		admissionFindings = append(admissionFindings, finding("patch_schema_invalid", "error", err.Error()))
	}
	findings, catalog, nodeRefs, edgeRefs, err := validatePatchPreconditions(ctx, baseClone, patch)
	if err != nil {
		return sharedrpa.PatchEvaluation{}, err
	}
	placement := ctx.PatchPlacement
	if placement == "auto" {
		placement = inferPatchPlacement(patch, nodeRefs)
	}
	findings = append(findings, validatePatchPlacement(baseClone, patch, placement, ctx.SelectedAnchorNodeIDs)...)
	findings = append(admissionFindings, findings...)
	for ref, id := range nodeRefs {
		evaluation.IDMap[ref] = id
	}
	for ref, id := range edgeRefs {
		evaluation.IDMap[ref] = id
	}
	if hasErrorFindings(findings) {
		evaluation.Report = reportFromFindings(findings)
		return evaluation, nil
	}
	candidate, applyFindings := applyPatchOperations(baseClone, patch, catalog, nodeRefs, edgeRefs)
	findings = append(findings, applyFindings...)
	if hasErrorFindings(findings) {
		evaluation.Report = reportFromFindings(findings)
		return evaluation, nil
	}
	findings = append(findings, validateElementAssignments(patch, candidate, catalog, nodeRefs)...)
	if len(patch.UnresolvedRequirements) > 0 {
		findings = append(findings, finding("unresolved_requirement", "error", "workflow patch contains unresolved requirements"))
	}
	if !hasErrorFindings(findings) && len(patch.ElementAssignments) > 0 && ctx.AssignmentResolver != nil {
		resolutions, resolveErr := ctx.AssignmentResolver(candidate, patch, cloneStringMap(evaluation.IDMap))
		if resolveErr != nil {
			return sharedrpa.PatchEvaluation{}, resolveErr
		}
		findings = append(findings, applyAssignmentResolutions(&candidate, patch, nodeRefs, resolutions)...)
	}
	resultNodeLimit := len(base.Nodes)
	if resultNodeLimit < 500 {
		resultNodeLimit = 500
	}
	allowedIneligible := map[string]bool{}
	for _, node := range base.Nodes {
		if catalogNode, ok := catalogNode(catalog, node.Type); ok && !catalogNode.AI.Eligible {
			allowedIneligible[node.ID] = true
		}
	}
	allowedReserved := map[string]bool{}
	for name := range base.Variables {
		if strings.HasPrefix(name, "__") {
			allowedReserved[name] = true
		}
	}
	definitionContext := ValidationContext{Catalog: &catalog, MaxNodes: resultNodeLimit, AllowedIneligibleNodeIDs: allowedIneligible, AllowedReservedVariableDefinitions: allowedReserved}
	baseReport, err := ValidateDefinition(definitionContext, baseClone)
	if err != nil {
		return sharedrpa.PatchEvaluation{}, err
	}
	definitionReport, err := ValidateDefinition(definitionContext, candidate)
	if err != nil {
		return sharedrpa.PatchEvaluation{}, err
	}
	definitionFindings := findingsBeyondBaseline(baseReport.Findings, definitionReport.Findings)
	if placement == "detached" {
		definitionFindings = omitDetachedReachabilityFindings(definitionFindings, nodeRefs)
	}
	findings = append(findings, definitionFindings...)
	if len(candidate.Nodes) > resultNodeLimit {
		findings = append(findings, finding("result_node_limit", "error", fmt.Sprintf("patched workflow has %d nodes; limit is %d", len(candidate.Nodes), resultNodeLimit)))
	}
	if len(candidate.Edges) > DefaultLimits().Definition.MaxEdges {
		findings = append(findings, finding("result_edge_limit", "error", fmt.Sprintf("patched workflow has %d edges; limit is %d", len(candidate.Edges), DefaultLimits().Definition.MaxEdges)))
	}
	evaluation.Report = reportFromFindings(findings)
	if hasErrorFindings(findings) {
		return evaluation, nil
	}
	candidateDefinitionHash, err := sharedrpa.DefinitionHash(candidate)
	if err != nil {
		evaluation.Report = reportFromFindings(append(findings, finding("candidate_hash_invalid", "error", err.Error())))
		return evaluation, nil
	}
	candidateExecutionHash, err := sharedrpa.ExecutionHash(candidate)
	if err != nil {
		evaluation.Report = reportFromFindings(append(findings, finding("candidate_hash_invalid", "error", err.Error())))
		return evaluation, nil
	}
	evaluation.Definition = candidate
	evaluation.DefinitionHash = candidateDefinitionHash
	evaluation.ExecutionHash = candidateExecutionHash
	return evaluation, nil
}

func applyAssignmentResolutions(definition *sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch, nodeRefs map[string]string, resolutions []AssignmentResolution) []sharedrpa.ValidationFinding {
	allowed := map[string]bool{}
	for _, assignment := range patch.ElementAssignments {
		nodeID := assignment.NodeID
		if nodeID == "" {
			nodeID = nodeRefs[assignment.ClientRef]
		}
		if nodeID != "" {
			allowed[nodeID] = true
		}
	}
	resolved := map[string]map[string]any{}
	findings := []sharedrpa.ValidationFinding{}
	for _, resolution := range resolutions {
		if !allowed[resolution.NodeID] || resolution.Config == nil || resolved[resolution.NodeID] != nil {
			findings = append(findings, nodeFinding("invalid_assignment_resolution", resolution.NodeID, "", "trusted assignment resolution does not match exactly one patch target"))
			continue
		}
		resolved[resolution.NodeID] = deepCloneMap(resolution.Config)
	}
	for nodeID := range allowed {
		if resolved[nodeID] == nil {
			findings = append(findings, nodeFinding("missing_assignment_resolution", nodeID, "", "patch assignment target was not resolved"))
		}
	}
	if hasErrorFindings(findings) {
		return findings
	}
	for index := range definition.Nodes {
		if config := resolved[definition.Nodes[index].ID]; config != nil {
			definition.Nodes[index].Config = config
		}
	}
	return findings
}

func hasErrorFindings(findings []sharedrpa.ValidationFinding) bool {
	for _, item := range findings {
		if item.Severity == "error" {
			return true
		}
	}
	return false
}

func findingsBeyondBaseline(base, candidate []sharedrpa.ValidationFinding) []sharedrpa.ValidationFinding {
	remaining := map[string]int{}
	for _, item := range base {
		remaining[findingKey(item)]++
	}
	result := make([]sharedrpa.ValidationFinding, 0, len(candidate))
	for _, item := range candidate {
		key := findingKey(item)
		if remaining[key] > 0 {
			remaining[key]--
			continue
		}
		result = append(result, item)
	}
	return result
}

func validatePatchPreconditions(ctx ValidationContext, base sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch) ([]sharedrpa.ValidationFinding, sharedrpa.NodeCatalog, map[string]string, map[string]string, error) {
	catalog, err := catalogForContext(ctx)
	if err != nil {
		return nil, sharedrpa.NodeCatalog{}, nil, nil, err
	}
	findings := []sharedrpa.ValidationFinding{}
	if patch.SchemaVersion != sharedrpa.SchemaVersion || patch.CatalogVersion != sharedrpa.CatalogVersion {
		findings = append(findings, finding("unsupported_patch_version", "error", "workflow patch schema or catalog version is unsupported"))
	}
	if patch.CatalogHash != sharedrpa.CatalogHash() {
		findings = append(findings, finding("catalog_hash_mismatch", "error", "workflow patch catalog hash is stale"))
	}
	baseHash, err := sharedrpa.DefinitionHash(base)
	if err != nil {
		return nil, sharedrpa.NodeCatalog{}, nil, nil, err
	}
	if patch.BaseDefinitionHash != baseHash {
		findings = append(findings, finding("base_definition_hash_mismatch", "error", "workflow patch base definition hash is stale"))
	}
	baseNodes := map[string]sharedrpa.WorkflowNode{}
	baseEdges := map[string]sharedrpa.WorkflowEdge{}
	nodeCounts := map[string]int{}
	edgeCounts := map[string]int{}
	occupiedIDs := map[string]bool{}
	for _, node := range base.Nodes {
		nodeCounts[node.ID]++
		baseNodes[node.ID] = node
		occupiedIDs[node.ID] = true
	}
	for _, edge := range base.Edges {
		edgeCounts[edge.ID]++
		baseEdges[edge.ID] = edge
		occupiedIDs[edge.ID] = true
	}
	nodeRefs := map[string]string{}
	edgeRefs := map[string]string{}
	allRefs := map[string]bool{}
	opIDs := map[string]bool{}
	for _, operation := range patch.Operations {
		baseInfo := operationBase(operation)
		if baseInfo.OpID == "" || opIDs[baseInfo.OpID] {
			findings = append(findings, operationFinding("duplicate_operation_id", baseInfo.OpID, "workflow patch operation IDs must be non-empty and unique"))
		}
		opIDs[baseInfo.OpID] = true
		switch typed := operation.(type) {
		case *sharedrpa.AddNodeOperation:
			allocateClientRef(typed.ClientRef, "node", patch.PatchID, occupiedIDs, allRefs, nodeRefs, &findings, baseInfo.OpID)
		case sharedrpa.AddNodeOperation:
			allocateClientRef(typed.ClientRef, "node", patch.PatchID, occupiedIDs, allRefs, nodeRefs, &findings, baseInfo.OpID)
		case *sharedrpa.AddEdgeOperation:
			allocateClientRef(typed.ClientRef, "edge", patch.PatchID, occupiedIDs, allRefs, edgeRefs, &findings, baseInfo.OpID)
		case sharedrpa.AddEdgeOperation:
			allocateClientRef(typed.ClientRef, "edge", patch.PatchID, occupiedIDs, allRefs, edgeRefs, &findings, baseInfo.OpID)
		}
	}
	for _, operation := range patch.Operations {
		findings = append(findings, validateUnambiguousOperationTargets(operation, nodeCounts, edgeCounts)...)
		findings = append(findings, validateOperationPrecondition(operation, base, baseNodes, baseEdges, catalog, nodeRefs, edgeRefs)...)
	}
	return findings, catalog, nodeRefs, edgeRefs, nil
}

func validateUnambiguousOperationTargets(operation sharedrpa.PatchOperation, nodeCounts, edgeCounts map[string]int) []sharedrpa.ValidationFinding {
	opID := operationBase(operation).OpID
	nodeIDs := []string{}
	edgeIDs := []string{}
	switch typed := operation.(type) {
	case *sharedrpa.UpdateNodeOperation:
		nodeIDs = append(nodeIDs, typed.NodeID)
	case sharedrpa.UpdateNodeOperation:
		nodeIDs = append(nodeIDs, typed.NodeID)
	case *sharedrpa.MoveNodeOperation:
		nodeIDs = append(nodeIDs, typed.NodeID)
	case sharedrpa.MoveNodeOperation:
		nodeIDs = append(nodeIDs, typed.NodeID)
	case *sharedrpa.RemoveNodeOperation:
		nodeIDs = append(nodeIDs, typed.NodeID)
		edgeIDs = append(edgeIDs, typed.IncidentEdgeIDs...)
	case sharedrpa.RemoveNodeOperation:
		nodeIDs = append(nodeIDs, typed.NodeID)
		edgeIDs = append(edgeIDs, typed.IncidentEdgeIDs...)
	case *sharedrpa.AddEdgeOperation:
		nodeIDs = append(nodeIDs, typed.SourceRef, typed.TargetRef)
	case sharedrpa.AddEdgeOperation:
		nodeIDs = append(nodeIDs, typed.SourceRef, typed.TargetRef)
	case *sharedrpa.UpdateEdgeOperation:
		edgeIDs = append(edgeIDs, typed.EdgeID)
	case sharedrpa.UpdateEdgeOperation:
		edgeIDs = append(edgeIDs, typed.EdgeID)
	case *sharedrpa.RemoveEdgeOperation:
		edgeIDs = append(edgeIDs, typed.EdgeID)
	case sharedrpa.RemoveEdgeOperation:
		edgeIDs = append(edgeIDs, typed.EdgeID)
	}
	for _, id := range nodeIDs {
		if nodeCounts[id] > 1 {
			return []sharedrpa.ValidationFinding{operationFinding("ambiguous_node_target", opID, fmt.Sprintf("node ID %q is not unique in the base workflow", id))}
		}
	}
	for _, id := range edgeIDs {
		if edgeCounts[id] > 1 {
			return []sharedrpa.ValidationFinding{operationFinding("ambiguous_edge_target", opID, fmt.Sprintf("edge ID %q is not unique in the base workflow", id))}
		}
	}
	return nil
}

func allocateClientRef(ref, prefix, patchID string, occupied, allRefs map[string]bool, refs map[string]string, findings *[]sharedrpa.ValidationFinding, opID string) {
	if strings.TrimSpace(ref) == "" || allRefs[ref] || occupied[ref] {
		*findings = append(*findings, operationFinding("duplicate_client_ref", opID, fmt.Sprintf("%s client references must be non-empty and unique", prefix)))
		return
	}
	allRefs[ref] = true
	base := deterministicID(prefix, patchID, ref)
	id := base
	for suffix := 2; occupied[id]; suffix++ {
		id = base + "-" + strconv.Itoa(suffix)
	}
	occupied[id] = true
	refs[ref] = id
}

func validateOperationPrecondition(operation sharedrpa.PatchOperation, base sharedrpa.WorkflowDefinition, nodes map[string]sharedrpa.WorkflowNode, edges map[string]sharedrpa.WorkflowEdge, catalog sharedrpa.NodeCatalog, nodeRefs, edgeRefs map[string]string) []sharedrpa.ValidationFinding {
	opID := operationBase(operation).OpID
	findings := []sharedrpa.ValidationFinding{}
	if nodeID := existingNodeOperationTarget(operation); nodeID != "" {
		if node, ok := nodes[nodeID]; ok {
			if catalogNode, known := catalogNode(catalog, node.Type); known && !catalogNode.AI.Eligible {
				findings = append(findings, operationFinding("ai_ineligible_node_operation", opID, fmt.Sprintf("AI patch cannot modify existing node type %q", node.Type)))
			}
		}
	}
	findings = append(findings, validateIneligibleEdgeOperation(operation, nodes, edges, catalog)...)
	switch typed := operation.(type) {
	case *sharedrpa.AddNodeOperation:
		findings = append(findings, validateAddNodeOperation(*typed, catalog)...)
	case sharedrpa.AddNodeOperation:
		findings = append(findings, validateAddNodeOperation(typed, catalog)...)
	case *sharedrpa.UpdateNodeOperation:
		findings = append(findings, validateUpdateNodePrecondition(*typed, nodes, catalog)...)
	case sharedrpa.UpdateNodeOperation:
		findings = append(findings, validateUpdateNodePrecondition(typed, nodes, catalog)...)
	case *sharedrpa.MoveNodeOperation:
		findings = append(findings, validateMoveNodePrecondition(*typed, nodes)...)
	case sharedrpa.MoveNodeOperation:
		findings = append(findings, validateMoveNodePrecondition(typed, nodes)...)
	case *sharedrpa.RemoveNodeOperation:
		findings = append(findings, validateRemoveNodePrecondition(*typed, base, nodes)...)
	case sharedrpa.RemoveNodeOperation:
		findings = append(findings, validateRemoveNodePrecondition(typed, base, nodes)...)
	case *sharedrpa.AddEdgeOperation:
		findings = append(findings, validateAddEdgeOperation(*typed, nodes, nodeRefs)...)
	case sharedrpa.AddEdgeOperation:
		findings = append(findings, validateAddEdgeOperation(typed, nodes, nodeRefs)...)
	case *sharedrpa.UpdateEdgeOperation:
		findings = append(findings, validateEdgeHash(typed.EdgeID, typed.ExpectedEdgeHash, edges, opID)...)
	case sharedrpa.UpdateEdgeOperation:
		findings = append(findings, validateEdgeHash(typed.EdgeID, typed.ExpectedEdgeHash, edges, opID)...)
	case *sharedrpa.RemoveEdgeOperation:
		findings = append(findings, validateEdgeHash(typed.EdgeID, typed.ExpectedEdgeHash, edges, opID)...)
	case sharedrpa.RemoveEdgeOperation:
		findings = append(findings, validateEdgeHash(typed.EdgeID, typed.ExpectedEdgeHash, edges, opID)...)
	case *sharedrpa.SetVariableOperation:
		findings = append(findings, validateVariablePrecondition(typed.Name, typed.ExpectedValueHash, base, catalog, opID)...)
	case sharedrpa.SetVariableOperation:
		findings = append(findings, validateVariablePrecondition(typed.Name, typed.ExpectedValueHash, base, catalog, opID)...)
	case *sharedrpa.RemoveVariableOperation:
		findings = append(findings, validateVariablePrecondition(typed.Name, typed.ExpectedValueHash, base, catalog, opID)...)
	case sharedrpa.RemoveVariableOperation:
		findings = append(findings, validateVariablePrecondition(typed.Name, typed.ExpectedValueHash, base, catalog, opID)...)
	default:
		findings = append(findings, operationFinding("unknown_operation", opID, fmt.Sprintf("unsupported operation type %T", operation)))
	}
	_ = edgeRefs
	return findings
}

func validateIneligibleEdgeOperation(operation sharedrpa.PatchOperation, nodes map[string]sharedrpa.WorkflowNode, edges map[string]sharedrpa.WorkflowEdge, catalog sharedrpa.NodeCatalog) []sharedrpa.ValidationFinding {
	opID := operationBase(operation).OpID
	endpointIDs := []string{}
	switch typed := operation.(type) {
	case *sharedrpa.AddEdgeOperation:
		endpointIDs = []string{typed.SourceRef, typed.TargetRef}
	case sharedrpa.AddEdgeOperation:
		endpointIDs = []string{typed.SourceRef, typed.TargetRef}
	case *sharedrpa.UpdateEdgeOperation:
		if edge, ok := edges[typed.EdgeID]; ok {
			endpointIDs = []string{edge.Source, edge.Target}
		}
	case sharedrpa.UpdateEdgeOperation:
		if edge, ok := edges[typed.EdgeID]; ok {
			endpointIDs = []string{edge.Source, edge.Target}
		}
	case *sharedrpa.RemoveEdgeOperation:
		if edge, ok := edges[typed.EdgeID]; ok {
			endpointIDs = []string{edge.Source, edge.Target}
		}
	case sharedrpa.RemoveEdgeOperation:
		if edge, ok := edges[typed.EdgeID]; ok {
			endpointIDs = []string{edge.Source, edge.Target}
		}
	}
	for _, nodeID := range endpointIDs {
		if node, ok := nodes[nodeID]; ok {
			if catalogNode, known := catalogNode(catalog, node.Type); known && !catalogNode.AI.Eligible {
				return []sharedrpa.ValidationFinding{operationFinding("ai_ineligible_edge_operation", opID, fmt.Sprintf("AI patch cannot modify edges incident to existing node type %q", node.Type))}
			}
		}
	}
	return nil
}

func existingNodeOperationTarget(operation sharedrpa.PatchOperation) string {
	switch typed := operation.(type) {
	case *sharedrpa.UpdateNodeOperation:
		return typed.NodeID
	case sharedrpa.UpdateNodeOperation:
		return typed.NodeID
	case *sharedrpa.MoveNodeOperation:
		return typed.NodeID
	case sharedrpa.MoveNodeOperation:
		return typed.NodeID
	case *sharedrpa.RemoveNodeOperation:
		return typed.NodeID
	case sharedrpa.RemoveNodeOperation:
		return typed.NodeID
	default:
		return ""
	}
}

func validateAddNodeOperation(operation sharedrpa.AddNodeOperation, catalog sharedrpa.NodeCatalog) []sharedrpa.ValidationFinding {
	catalogNode, ok := catalogNode(catalog, operation.NodeType)
	if !ok {
		return []sharedrpa.ValidationFinding{operationFinding("unknown_node", operation.OpID, fmt.Sprintf("unknown node type %q", operation.NodeType))}
	}
	if !catalogNode.AI.Eligible {
		return []sharedrpa.ValidationFinding{operationFinding("ai_ineligible_node", operation.OpID, fmt.Sprintf("node type %q is not AI eligible", operation.NodeType))}
	}
	findings := []sharedrpa.ValidationFinding{}
	for key, value := range operation.Config {
		path := "/config/" + encodeJSONPointerToken(key)
		if !catalogConfigPathWritable(catalogNode, path) || protectedAIConfigRoot(catalogNode.Type, key) {
			findings = append(findings, operationFinding("config_path_not_writable", operation.OpID, fmt.Sprintf("config path /config/%s is not AI writable", key)))
		}
		findings = append(findings, validatePowerfulAIConfig(operation.OpID, catalogNode.Type, key, value, catalog)...)
		if path, found := pickerOwnedConfigPath(key, value); found {
			findings = append(findings, operationFinding("picker_owned_config", operation.OpID, fmt.Sprintf("config path %q may only be populated by the trusted element resolver", path)))
		}
	}
	return findings
}

func validateUpdateNodePrecondition(operation sharedrpa.UpdateNodeOperation, nodes map[string]sharedrpa.WorkflowNode, catalog sharedrpa.NodeCatalog) []sharedrpa.ValidationFinding {
	node, ok := nodes[operation.NodeID]
	if !ok {
		return []sharedrpa.ValidationFinding{operationFinding("missing_node", operation.OpID, fmt.Sprintf("node %q does not exist", operation.NodeID))}
	}
	hash, err := sharedrpa.NodeHash(node)
	if err != nil || hash != operation.ExpectedNodeHash {
		return []sharedrpa.ValidationFinding{operationFinding("node_hash_mismatch", operation.OpID, fmt.Sprintf("node %q precondition hash is stale", operation.NodeID))}
	}
	catalogNode, _ := catalogNode(catalog, node.Type)
	findings := []sharedrpa.ValidationFinding{}
	for path := range operation.Set {
		if path == "/label" {
			if _, ok := operation.Set[path].(string); !ok {
				findings = append(findings, operationFinding("invalid_label_type", operation.OpID, "node label update must be a string"))
			}
		} else if !catalogConfigPathWritable(catalogNode, path) || protectedAIConfigPath(catalogNode.Type, path) {
			findings = append(findings, operationFinding("config_path_not_writable", operation.OpID, fmt.Sprintf("config path %q is not AI writable", path)))
		} else if segments, err := configPathSegments(path); err == nil && len(segments) > 0 {
			findings = append(findings, validatePowerfulAIConfig(operation.OpID, catalogNode.Type, segments[0], operation.Set[path], catalog)...)
		}
		if protectedPath, found := pickerOwnedUpdatePath(path, operation.Set[path]); found {
			findings = append(findings, operationFinding("picker_owned_config", operation.OpID, fmt.Sprintf("config path %q may only be populated by the trusted element resolver", protectedPath)))
		}
	}
	for _, path := range operation.Unset {
		if path != "/label" && (!catalogConfigPathWritable(catalogNode, path) || protectedAIConfigPath(catalogNode.Type, path)) {
			findings = append(findings, operationFinding("config_path_not_writable", operation.OpID, fmt.Sprintf("config path %q is not AI writable", path)))
		}
		if protectedPath, found := pickerOwnedUpdatePath(path, nil); found {
			findings = append(findings, operationFinding("picker_owned_config", operation.OpID, fmt.Sprintf("config path %q may only be changed by the trusted element resolver", protectedPath)))
		}
	}
	return findings
}

var protectedAIConfigRoots = map[string]map[string]bool{
	"email": {
		"baseUrl": true, "adminAuth": true, "customAuth": true, "accountEmail": true, "domain": true,
		"createPath": true, "createUrl": true, "createMethod": true, "createHeaders": true, "createBody": true,
		"receiveUrl": true, "receiveMethod": true, "receiveHeaders": true, "receiveBody": true,
		"emailPath": true, "sessionIdPath": true, "messagesPath": true, "codePath": true,
		"cloudflareTempEmailJson": true, "emailApiJson": true,
	},
	"cookie":          {"value": true, "jsonCode": true, "useJson": true},
	"javascript-code": {"preloadScripts": true},
	"create-element":  {"preloadScripts": true, "selector": true, "findBy": true},
	"block-package":   {"blocks": true},
}

func protectedAIConfigPath(nodeType, path string) bool {
	segments, err := configPathSegments(path)
	if err != nil || len(segments) == 0 {
		return false
	}
	if protectedAIConfigRoot(nodeType, segments[0]) {
		return true
	}
	return len(segments) > 1 && exactRootOnlyAIConfigFields[nodeType][segments[0]]
}

var exactRootOnlyAIConfigFields = map[string]map[string]bool{
	"javascript-code": {"code": true},
	"create-element":  {"html": true, "css": true, "javascript": true},
	"blocks-group":    {"blocks": true, "packageId": true},
	"block-package":   {"packageId": true},
}

func protectedAIConfigRoot(nodeType, root string) bool {
	return protectedAIConfigRoots[nodeType][root]
}

var forbiddenAIScriptTokens = []string{
	"document.cookie", "localstorage", "sessionstorage", "indexeddb", "credential", "password",
	"authorization", "api_key", "apikey", "captcha", "turnstile", "security-control", "security check",
	"xmlhttprequest", "websocket", "fetch(", "import(", "<script", "src=\"http", "src='http",
}

// forbiddenAIDynamicExecTokens 动态执行/解码通道：可把任意隐藏字符串变成可执行代码，
// 出现在 AI 生成内容中一律拒绝。注意只拦字符串参数形式的 setTimeout/setInterval 与
// Function 构造器，不拦 function(){}/setTimeout(fn) 等合法事件逻辑。
var forbiddenAIDynamicExecTokens = []string{
	"eval(", "new function", "function constructor", "settimeout(\"", "setinterval(\"",
	"atob(", "btoa(", "frombase64", "decodeuricomponent(atob",
}

func validatePowerfulAIConfig(opID, nodeType, root string, value any, catalog sharedrpa.NodeCatalog) []sharedrpa.ValidationFinding {
	switch nodeType {
	case "javascript-code":
		if root == "code" && containsForbiddenAIScriptContent(value) {
			return []sharedrpa.ValidationFinding{operationFinding("unsafe_ai_script", opID, "AI-generated JavaScript contains prohibited credential, storage, network, or security-control access")}
		}
	case "create-element":
		if (root == "html" || root == "css" || root == "javascript") && containsForbiddenAIScriptContent(value) {
			return []sharedrpa.ValidationFinding{operationFinding("unsafe_ai_content", opID, "AI-generated element content contains prohibited credential, storage, network, remote script, or security-control access")}
		}
	case "blocks-group":
		if root == "blocks" {
			return validateInlineAIBlocks(opID, value, catalog)
		}
	}
	return nil
}

func containsForbiddenAIScriptContent(value any) bool {
	raw := fmt.Sprint(value)
	// 结构感知扫描：在归一化文本上匹配 token——注释已剥离（注释里的示例不算代码）、
	// 字符串/标识符中的 \xHH 与 \uHHHH 转义已解码（覆盖 \u003c 等编码变体）、
	// 字符串拼接缝隙与括号成员访问已折叠。
	normalized := normalizeJSScriptText(raw)
	lower := strings.ToLower(normalized)
	for _, token := range forbiddenAIScriptTokens {
		if strings.Contains(lower, token) {
			return true
		}
	}
	for _, token := range forbiddenAIDynamicExecTokens {
		if strings.Contains(lower, token) {
			return true
		}
	}
	return false
}

// normalizeJSScriptText 归一化 JS 文本以便扫描：
//   - 解码字符串与标识符中的 \xHH / \uHHHH 转义；
//   - 删除注释内容；
//   - 折叠字符串字面量之间的 "+" 拼接缝隙。
func normalizeJSScriptText(text string) string {
	var builder strings.Builder
	builder.Grow(len(text))
	inString := byte(0)
	inLineComment := false
	inBlockComment := false
	for index := 0; index < len(text); index++ {
		char := text[index]
		if inLineComment {
			if char == '\n' {
				inLineComment = false
				builder.WriteByte(char)
			}
			continue
		}
		if inBlockComment {
			if char == '*' && index+1 < len(text) && text[index+1] == '/' {
				inBlockComment = false
				index++
			}
			continue
		}
		if inString != 0 {
			if char == '\\' && index+1 < len(text) {
				index++
				escaped := text[index]
				switch escaped {
				case 'x':
					if index+2 < len(text) {
						if value, err := strconv.ParseUint(text[index+1:index+3], 16, 8); err == nil {
							builder.WriteByte(byte(value))
							index += 2
							continue
						}
					}
					builder.WriteByte(escaped)
				case 'u':
					if index+4 < len(text) {
						if value, err := strconv.ParseUint(text[index+1:index+5], 16, 32); err == nil {
							builder.WriteRune(rune(value))
							index += 4
							continue
						}
					}
					builder.WriteByte(escaped)
				default:
					builder.WriteByte(escaped)
				}
				continue
			}
			if char == inString {
				inString = 0
			}
			builder.WriteByte(char)
			continue
		}
		switch char {
		case '\'', '"', '`':
			inString = char
			builder.WriteByte(char)
		case '/':
			if index+1 < len(text) && text[index+1] == '/' {
				inLineComment = true
				index++
				continue
			}
			if index+1 < len(text) && text[index+1] == '*' {
				inBlockComment = true
				index++
				continue
			}
			builder.WriteByte(char)
		default:
			builder.WriteByte(char)
		}
	}
	normalized := builder.String()
	// 折叠字符串拼接缝隙：'...' + '...' / "..." + "..." → 直接相连。
	for _, seam := range []string{"' + '", "\" + \""} {
		for strings.Contains(normalized, seam) {
			normalized = strings.ReplaceAll(normalized, seam, "")
		}
	}
	// 括号成员访问折叠为点访问：obj["prop"] / obj['prop'] → obj.prop。
	for _, pattern := range bracketMemberPatterns {
		normalized = pattern.ReplaceAllString(normalized, ".$1")
	}
	return normalized
}

var bracketMemberPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\[\s*"([A-Za-z_$][A-Za-z0-9_$]*)"\s*\]`),
	regexp.MustCompile(`\[\s*'([A-Za-z_$][A-Za-z0-9_$]*)'\s*\]`),
}

func validateInlineAIBlocks(opID string, value any, catalog sharedrpa.NodeCatalog) []sharedrpa.ValidationFinding {
	blocks, ok := value.([]any)
	if !ok {
		return []sharedrpa.ValidationFinding{operationFinding("invalid_inline_blocks", opID, "blocks-group blocks must be an array")}
	}
	findings := []sharedrpa.ValidationFinding{}
	for index, raw := range blocks {
		block, ok := raw.(map[string]any)
		if !ok {
			findings = append(findings, operationFinding("invalid_inline_blocks", opID, fmt.Sprintf("inline block %d must be an object", index)))
			continue
		}
		nodeType := strings.TrimSpace(fmt.Sprint(block["type"]))
		if nodeType == "" {
			nodeType = strings.TrimSpace(fmt.Sprint(block["id"]))
		}
		if nodeType == "blocks-group-2" {
			nodeType = "blocks-group"
		}
		node, exists := catalogNode(catalog, nodeType)
		if !exists || !node.AI.Eligible {
			findings = append(findings, operationFinding("ai_ineligible_nested_node", opID, fmt.Sprintf("inline block %d type %q is not AI eligible", index, nodeType)))
			continue
		}
		config, _ := block["data"].(map[string]any)
		if config == nil {
			config, _ = block["config"].(map[string]any)
		}
		for key, nestedValue := range config {
			path := "/config/" + encodeJSONPointerToken(key)
			if !catalogConfigPathWritable(node, path) || protectedAIConfigRoot(nodeType, key) {
				findings = append(findings, operationFinding("config_path_not_writable", opID, fmt.Sprintf("inline block %d config path %s is not AI writable", index, path)))
				continue
			}
			findings = append(findings, validatePowerfulAIConfig(opID, nodeType, key, nestedValue, catalog)...)
		}
	}
	return findings
}

var pickerOwnedContainers = map[string]bool{
	"selectorAction": true, "lastSelectorPick": true, "multiClicks": true, "formFields": true,
	"dynamicCapture": true, "listCapture": true, "listCaptures": true, "detailFields": true,
}

var pickerOwnedKeys = map[string]bool{
	"selectorAction": true, "lastSelectorPick": true, "requiresCoordinateClick": true, "clickPoint": true,
}

func pickerOwnedUpdatePath(path string, value any) (string, bool) {
	segments, err := configPathSegments(path)
	if err != nil || len(segments) == 0 || !pickerOwnedContainers[segments[0]] {
		return "", false
	}
	for _, segment := range segments {
		if pickerOwnedKeys[segment] {
			return path, true
		}
	}
	return pickerOwnedConfigPath(strings.Join(segments, "/"), value)
}

func pickerOwnedConfigPath(path string, value any) (string, bool) {
	root := strings.Split(path, "/")[0]
	if !pickerOwnedContainers[root] {
		return "", false
	}
	switch typed := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			nestedPath := path + "/" + key
			if pickerOwnedKeys[key] {
				return "/config/" + nestedPath, true
			}
			if result, found := pickerOwnedConfigPath(nestedPath, typed[key]); found {
				return result, true
			}
		}
	case []any:
		for index, item := range typed {
			if result, found := pickerOwnedConfigPath(fmt.Sprintf("%s/%d", path, index), item); found {
				return result, true
			}
		}
	}
	return "", false
}

func validateMoveNodePrecondition(operation sharedrpa.MoveNodeOperation, nodes map[string]sharedrpa.WorkflowNode) []sharedrpa.ValidationFinding {
	node, ok := nodes[operation.NodeID]
	if !ok {
		return []sharedrpa.ValidationFinding{operationFinding("missing_node", operation.OpID, fmt.Sprintf("node %q does not exist", operation.NodeID))}
	}
	if node.X != operation.ExpectedX || node.Y != operation.ExpectedY {
		return []sharedrpa.ValidationFinding{operationFinding("node_position_mismatch", operation.OpID, fmt.Sprintf("node %q position precondition is stale", operation.NodeID))}
	}
	return nil
}

func validateRemoveNodePrecondition(operation sharedrpa.RemoveNodeOperation, base sharedrpa.WorkflowDefinition, nodes map[string]sharedrpa.WorkflowNode) []sharedrpa.ValidationFinding {
	node, ok := nodes[operation.NodeID]
	if !ok {
		return []sharedrpa.ValidationFinding{operationFinding("missing_node", operation.OpID, fmt.Sprintf("node %q does not exist", operation.NodeID))}
	}
	hash, err := sharedrpa.NodeHash(node)
	if err != nil || hash != operation.ExpectedNodeHash {
		return []sharedrpa.ValidationFinding{operationFinding("node_hash_mismatch", operation.OpID, fmt.Sprintf("node %q precondition hash is stale", operation.NodeID))}
	}
	actual := []string{}
	for _, edge := range base.Edges {
		if edge.Source == operation.NodeID || edge.Target == operation.NodeID {
			actual = append(actual, edge.ID)
		}
	}
	sort.Strings(actual)
	expected := append([]string(nil), operation.IncidentEdgeIDs...)
	sort.Strings(expected)
	if !reflect.DeepEqual(actual, expected) {
		return []sharedrpa.ValidationFinding{operationFinding("incident_edge_mismatch", operation.OpID, fmt.Sprintf("node %q incident edge precondition is stale", operation.NodeID))}
	}
	return nil
}

func validateAddEdgeOperation(operation sharedrpa.AddEdgeOperation, nodes map[string]sharedrpa.WorkflowNode, nodeRefs map[string]string) []sharedrpa.ValidationFinding {
	findings := []sharedrpa.ValidationFinding{}
	for label, ref := range map[string]string{"source": operation.SourceRef, "target": operation.TargetRef} {
		if _, ok := nodes[ref]; !ok && nodeRefs[ref] == "" {
			findings = append(findings, operationFinding("missing_edge_endpoint", operation.OpID, fmt.Sprintf("addEdge %s reference %q does not exist", label, ref)))
		}
	}
	return findings
}

func validateEdgeHash(edgeID, expectedHash string, edges map[string]sharedrpa.WorkflowEdge, opID string) []sharedrpa.ValidationFinding {
	edge, ok := edges[edgeID]
	if !ok {
		return []sharedrpa.ValidationFinding{operationFinding("missing_edge", opID, fmt.Sprintf("edge %q does not exist", edgeID))}
	}
	hash, err := sharedrpa.EdgeHash(edge)
	if err != nil || hash != expectedHash {
		return []sharedrpa.ValidationFinding{operationFinding("edge_hash_mismatch", opID, fmt.Sprintf("edge %q precondition hash is stale", edgeID))}
	}
	return nil
}

func validateVariablePrecondition(name, expectedHash string, base sharedrpa.WorkflowDefinition, catalog sharedrpa.NodeCatalog, opID string) []sharedrpa.ValidationFinding {
	if strings.HasPrefix(name, "__") || containsString(catalog.ReservedRuntimeKeys, name) {
		return []sharedrpa.ValidationFinding{operationFinding("reserved_variable", opID, fmt.Sprintf("variable %q is reserved", name))}
	}
	value, present := base.Variables[name]
	hash, err := sharedrpa.ValueHash(value, present)
	if err != nil || hash != expectedHash {
		return []sharedrpa.ValidationFinding{operationFinding("value_hash_mismatch", opID, fmt.Sprintf("variable %q precondition hash is stale", name))}
	}
	return nil
}

func applyPatchOperations(base sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch, catalog sharedrpa.NodeCatalog, nodeRefs, edgeRefs map[string]string) (sharedrpa.WorkflowDefinition, []sharedrpa.ValidationFinding) {
	definition, _ := cloneDefinition(base)
	findings := []sharedrpa.ValidationFinding{}
	for _, operation := range patch.Operations {
		switch typed := operation.(type) {
		case *sharedrpa.AddNodeOperation:
			definition.Nodes = append(definition.Nodes, nodeFromAdd(*typed, nodeRefs[typed.ClientRef], catalog))
		case sharedrpa.AddNodeOperation:
			definition.Nodes = append(definition.Nodes, nodeFromAdd(typed, nodeRefs[typed.ClientRef], catalog))
		case *sharedrpa.UpdateNodeOperation:
			findings = append(findings, applyUpdateNode(&definition, *typed)...)
		case sharedrpa.UpdateNodeOperation:
			findings = append(findings, applyUpdateNode(&definition, typed)...)
		case *sharedrpa.MoveNodeOperation:
			if !moveNode(&definition, *typed) {
				findings = append(findings, operationFinding("operation_order_conflict", typed.OpID, "moveNode target no longer exists"))
			}
		case sharedrpa.MoveNodeOperation:
			if !moveNode(&definition, typed) {
				findings = append(findings, operationFinding("operation_order_conflict", typed.OpID, "moveNode target no longer exists"))
			}
		case *sharedrpa.RemoveNodeOperation:
			findings = append(findings, applyRemoveNode(&definition, *typed)...)
		case sharedrpa.RemoveNodeOperation:
			findings = append(findings, applyRemoveNode(&definition, typed)...)
		case *sharedrpa.AddEdgeOperation:
			findings = append(findings, applyAddEdge(&definition, *typed, edgeRefs[typed.ClientRef], nodeRefs)...)
		case sharedrpa.AddEdgeOperation:
			findings = append(findings, applyAddEdge(&definition, typed, edgeRefs[typed.ClientRef], nodeRefs)...)
		case *sharedrpa.UpdateEdgeOperation:
			findings = append(findings, applyUpdateEdge(&definition, *typed)...)
		case sharedrpa.UpdateEdgeOperation:
			findings = append(findings, applyUpdateEdge(&definition, typed)...)
		case *sharedrpa.RemoveEdgeOperation:
			if !removeEdge(&definition, typed.EdgeID) {
				findings = append(findings, operationFinding("operation_order_conflict", typed.OpID, "removeEdge target no longer exists"))
			}
		case sharedrpa.RemoveEdgeOperation:
			if !removeEdge(&definition, typed.EdgeID) {
				findings = append(findings, operationFinding("operation_order_conflict", typed.OpID, "removeEdge target no longer exists"))
			}
		case *sharedrpa.SetVariableOperation:
			definition.Variables[typed.Name] = typed.Value
		case sharedrpa.SetVariableOperation:
			definition.Variables[typed.Name] = typed.Value
		case *sharedrpa.RemoveVariableOperation:
			delete(definition.Variables, typed.Name)
		case sharedrpa.RemoveVariableOperation:
			delete(definition.Variables, typed.Name)
		}
		if hasErrorFindings(findings) {
			return definition, findings
		}
	}
	return definition, findings
}

func nodeFromAdd(operation sharedrpa.AddNodeOperation, id string, catalog sharedrpa.NodeCatalog) sharedrpa.WorkflowNode {
	catalogNode, _ := catalogNode(catalog, operation.NodeType)
	config := deepCloneMap(catalogNode.AIDefaultConfig)
	for key, value := range operation.Config {
		config[key] = deepCloneValue(value)
	}
	return sharedrpa.WorkflowNode{ID: id, Type: operation.NodeType, Label: operation.Label, X: operation.X, Y: operation.Y, Config: config}
}

func applyUpdateNode(definition *sharedrpa.WorkflowDefinition, operation sharedrpa.UpdateNodeOperation) []sharedrpa.ValidationFinding {
	for index := range definition.Nodes {
		if definition.Nodes[index].ID != operation.NodeID {
			continue
		}
		paths := make([]string, 0, len(operation.Set))
		for path := range operation.Set {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		for _, path := range paths {
			if err := setNodePath(&definition.Nodes[index], path, operation.Set[path]); err != nil {
				return []sharedrpa.ValidationFinding{operationFinding("invalid_config_path", operation.OpID, err.Error())}
			}
		}
		for _, path := range operation.Unset {
			if err := unsetNodePath(&definition.Nodes[index], path); err != nil {
				return []sharedrpa.ValidationFinding{operationFinding("invalid_config_path", operation.OpID, err.Error())}
			}
		}
		return nil
	}
	return []sharedrpa.ValidationFinding{operationFinding("operation_order_conflict", operation.OpID, "updateNode target no longer exists")}
}

func setNodePath(node *sharedrpa.WorkflowNode, path string, value any) error {
	if path == "/label" {
		node.Label = stringValue(value)
		return nil
	}
	segments, err := configPathSegments(path)
	if err != nil || len(segments) == 0 {
		return fmt.Errorf("invalid config path %q", path)
	}
	updated, err := setJSONPath(node.Config, segments, deepCloneValue(value))
	if err != nil {
		return err
	}
	node.Config = updated.(map[string]any)
	return nil
}

func unsetNodePath(node *sharedrpa.WorkflowNode, path string) error {
	if path == "/label" {
		node.Label = ""
		return nil
	}
	segments, err := configPathSegments(path)
	if err != nil || len(segments) == 0 {
		return fmt.Errorf("invalid config path %q", path)
	}
	updated, err := unsetJSONPath(node.Config, segments)
	if err != nil {
		return err
	}
	node.Config = updated.(map[string]any)
	return nil
}

func moveNode(definition *sharedrpa.WorkflowDefinition, operation sharedrpa.MoveNodeOperation) bool {
	for index := range definition.Nodes {
		if definition.Nodes[index].ID == operation.NodeID {
			definition.Nodes[index].X = operation.X
			definition.Nodes[index].Y = operation.Y
			return true
		}
	}
	return false
}

func applyRemoveNode(definition *sharedrpa.WorkflowDefinition, operation sharedrpa.RemoveNodeOperation) []sharedrpa.ValidationFinding {
	actual := []string{}
	found := false
	for _, node := range definition.Nodes {
		if node.ID == operation.NodeID {
			found = true
			break
		}
	}
	if !found {
		return []sharedrpa.ValidationFinding{operationFinding("operation_order_conflict", operation.OpID, "removeNode target no longer exists")}
	}
	for _, edge := range definition.Edges {
		if edge.Source == operation.NodeID || edge.Target == operation.NodeID {
			actual = append(actual, edge.ID)
		}
	}
	sort.Strings(actual)
	expected := append([]string(nil), operation.IncidentEdgeIDs...)
	sort.Strings(expected)
	if !reflect.DeepEqual(actual, expected) {
		return []sharedrpa.ValidationFinding{operationFinding("incident_edge_mismatch", operation.OpID, "removeNode incident edges changed during declared operations")}
	}
	nodes := definition.Nodes[:0]
	for _, node := range definition.Nodes {
		if node.ID != operation.NodeID {
			nodes = append(nodes, node)
		}
	}
	definition.Nodes = nodes
	edges := definition.Edges[:0]
	for _, edge := range definition.Edges {
		if edge.Source != operation.NodeID && edge.Target != operation.NodeID {
			edges = append(edges, edge)
		}
	}
	definition.Edges = edges
	return nil
}

func edgeFromAdd(operation sharedrpa.AddEdgeOperation, id string, nodeRefs map[string]string) sharedrpa.WorkflowEdge {
	return sharedrpa.WorkflowEdge{ID: id, Source: resolveNodeRef(operation.SourceRef, nodeRefs), Target: resolveNodeRef(operation.TargetRef, nodeRefs), Label: operation.Label, Condition: operation.Condition, EdgeType: operation.EdgeType, PathStrategy: operation.PathStrategy, Description: operation.Description}
}

func applyAddEdge(definition *sharedrpa.WorkflowDefinition, operation sharedrpa.AddEdgeOperation, id string, nodeRefs map[string]string) []sharedrpa.ValidationFinding {
	edge := edgeFromAdd(operation, id, nodeRefs)
	if !definitionHasNode(*definition, edge.Source) || !definitionHasNode(*definition, edge.Target) {
		return []sharedrpa.ValidationFinding{operationFinding("operation_order_conflict", operation.OpID, "addEdge endpoint no longer exists")}
	}
	definition.Edges = append(definition.Edges, edge)
	return nil
}

func applyUpdateEdge(definition *sharedrpa.WorkflowDefinition, operation sharedrpa.UpdateEdgeOperation) []sharedrpa.ValidationFinding {
	for index := range definition.Edges {
		if definition.Edges[index].ID != operation.EdgeID {
			continue
		}
		for key, value := range operation.Set {
			switch key {
			case "label":
				definition.Edges[index].Label = stringValue(value)
			case "condition":
				definition.Edges[index].Condition = stringValue(value)
			case "edgeType":
				definition.Edges[index].EdgeType = stringValue(value)
			case "pathStrategy":
				definition.Edges[index].PathStrategy = stringValue(value)
			case "description":
				definition.Edges[index].Description = stringValue(value)
			default:
				return []sharedrpa.ValidationFinding{operationFinding("edge_path_not_writable", operation.OpID, fmt.Sprintf("edge field %q is not writable", key))}
			}
		}
		return nil
	}
	return []sharedrpa.ValidationFinding{operationFinding("operation_order_conflict", operation.OpID, "updateEdge target no longer exists")}
}

func removeEdge(definition *sharedrpa.WorkflowDefinition, edgeID string) bool {
	found := false
	edges := definition.Edges[:0]
	for _, edge := range definition.Edges {
		if edge.ID != edgeID {
			edges = append(edges, edge)
		} else {
			found = true
		}
	}
	definition.Edges = edges
	return found
}

func catalogConfigPathWritable(node sharedrpa.CatalogNode, path string) bool {
	segments, err := configPathSegments(path)
	if err != nil || len(segments) == 0 {
		return false
	}
	for _, section := range node.Sections {
		for _, field := range section.Fields {
			if field.Key == segments[0] {
				return field.AIWritable
			}
		}
	}
	return false
}

func operationBase(operation sharedrpa.PatchOperation) sharedrpa.OperationBase {
	switch typed := operation.(type) {
	case *sharedrpa.AddNodeOperation:
		return typed.OperationBase
	case sharedrpa.AddNodeOperation:
		return typed.OperationBase
	case *sharedrpa.UpdateNodeOperation:
		return typed.OperationBase
	case sharedrpa.UpdateNodeOperation:
		return typed.OperationBase
	case *sharedrpa.MoveNodeOperation:
		return typed.OperationBase
	case sharedrpa.MoveNodeOperation:
		return typed.OperationBase
	case *sharedrpa.RemoveNodeOperation:
		return typed.OperationBase
	case sharedrpa.RemoveNodeOperation:
		return typed.OperationBase
	case *sharedrpa.AddEdgeOperation:
		return typed.OperationBase
	case sharedrpa.AddEdgeOperation:
		return typed.OperationBase
	case *sharedrpa.UpdateEdgeOperation:
		return typed.OperationBase
	case sharedrpa.UpdateEdgeOperation:
		return typed.OperationBase
	case *sharedrpa.RemoveEdgeOperation:
		return typed.OperationBase
	case sharedrpa.RemoveEdgeOperation:
		return typed.OperationBase
	case *sharedrpa.SetVariableOperation:
		return typed.OperationBase
	case sharedrpa.SetVariableOperation:
		return typed.OperationBase
	case *sharedrpa.RemoveVariableOperation:
		return typed.OperationBase
	case sharedrpa.RemoveVariableOperation:
		return typed.OperationBase
	default:
		return sharedrpa.OperationBase{}
	}
}

func operationFinding(code, opID, message string) sharedrpa.ValidationFinding {
	item := finding(code, "error", message)
	item.OperationID = opID
	return item
}

func cloneDefinition(definition sharedrpa.WorkflowDefinition) (sharedrpa.WorkflowDefinition, error) {
	data, err := json.Marshal(definition)
	if err != nil {
		return sharedrpa.WorkflowDefinition{}, err
	}
	var result sharedrpa.WorkflowDefinition
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil {
		return sharedrpa.WorkflowDefinition{}, err
	}
	if result.Nodes == nil {
		result.Nodes = []sharedrpa.WorkflowNode{}
	}
	if result.Edges == nil {
		result.Edges = []sharedrpa.WorkflowEdge{}
	}
	if result.Variables == nil {
		result.Variables = map[string]string{}
	}
	if result.Settings == nil {
		result.Settings = map[string]string{}
	}
	return result, nil
}

func deterministicID(prefix, patchID, ref string) string {
	sum := sha256.Sum256([]byte(prefix + "\x00" + patchID + "\x00" + ref))
	return prefix + "-" + hex.EncodeToString(sum[:8])
}

func resolveNodeRef(ref string, refs map[string]string) string {
	if refs[ref] != "" {
		return refs[ref]
	}
	return ref
}
func definitionHasNode(definition sharedrpa.WorkflowDefinition, nodeID string) bool {
	for _, node := range definition.Nodes {
		if node.ID == nodeID {
			return true
		}
	}
	return false
}
func catalogNode(catalog sharedrpa.NodeCatalog, nodeType string) (sharedrpa.CatalogNode, bool) {
	for _, node := range catalog.Nodes {
		if node.Type == nodeType {
			return node, true
		}
	}
	return sharedrpa.CatalogNode{}, false
}
func deepCloneMap(value map[string]any) map[string]any {
	data, err := json.Marshal(value)
	if err != nil {
		return map[string]any{}
	}
	result := map[string]any{}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil {
		return map[string]any{}
	}
	return result
}
func cloneStringMap(value map[string]string) map[string]string {
	result := make(map[string]string, len(value))
	for key, item := range value {
		result[key] = item
	}
	return result
}
func containsString(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

package validator

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	sharedrpa "trace-browser/shared/rpa"
)

type groundingRequirement struct {
	opID      string
	nodeID    string
	clientRef string
	path      string
	role      string
	required  bool
}

func validateElementAssignments(patch sharedrpa.WorkflowPatch, definition sharedrpa.WorkflowDefinition, catalog sharedrpa.NodeCatalog, nodeRefs map[string]string) []sharedrpa.ValidationFinding {
	findings := []sharedrpa.ValidationFinding{}
	nodes := map[string]sharedrpa.WorkflowNode{}
	for _, node := range definition.Nodes {
		nodes[node.ID] = node
	}
	requirements := groundingRequirements(patch, nodes, catalog, nodeRefs, &findings)
	requirementByKey := map[string]groundingRequirement{}
	for _, requirement := range requirements {
		requirementByKey[requirement.opID+"\x00"+requirement.path] = requirement
	}
	counts := map[string]int{}
	assignmentRefs := map[string]bool{}
	for _, assignment := range patch.ElementAssignments {
		key := assignment.OperationID + "\x00" + assignment.ConfigPath
		requirement, expected := requirementByKey[key]
		if !expected {
			findings = append(findings, operationFinding("invalid_element_assignment", assignment.OperationID, fmt.Sprintf("element assignment path %q is not required or modified by its operation", assignment.ConfigPath)))
			continue
		}
		if (requirement.nodeID != "" && assignment.NodeID != requirement.nodeID) || (requirement.clientRef != "" && assignment.ClientRef != requirement.clientRef) {
			findings = append(findings, operationFinding("invalid_element_assignment", assignment.OperationID, "element assignment target does not belong to its operation"))
		}
		if assignment.Role != requirement.role || assignment.Required != requirement.required {
			findings = append(findings, operationFinding("invalid_element_assignment", assignment.OperationID, "element assignment role or required flag conflicts with catalog metadata"))
		}
		if strings.TrimSpace(assignment.ElementRef) == "" {
			findings = append(findings, operationFinding("invalid_element_assignment", assignment.OperationID, "element assignment requires a non-empty ElementRef"))
		} else {
			assignmentRefs[assignment.ElementRef] = true
		}
		counts[key]++
	}
	for key, requirement := range requirementByKey {
		if counts[key] != 1 {
			findings = append(findings, operationFinding("missing_element_assignment", requirement.opID, fmt.Sprintf("selector path %q requires exactly one compatible element assignment", requirement.path)))
		}
	}
	declaredRefs := map[string]bool{}
	for _, ref := range patch.ReferencedElementRefs {
		if declaredRefs[ref] {
			findings = append(findings, finding("duplicate_element_ref", "error", fmt.Sprintf("referenced ElementRef %q is duplicated", ref)))
		}
		declaredRefs[ref] = true
	}
	if !sameStringSet(assignmentRefs, declaredRefs) {
		findings = append(findings, finding("element_ref_mismatch", "error", "referencedElementRefs must exactly match element assignments"))
	}
	return findings
}

func groundingRequirements(patch sharedrpa.WorkflowPatch, nodes map[string]sharedrpa.WorkflowNode, catalog sharedrpa.NodeCatalog, nodeRefs map[string]string, findings *[]sharedrpa.ValidationFinding) []groundingRequirement {
	requirements := []groundingRequirement{}
	for _, operation := range patch.Operations {
		base := operationBase(operation)
		switch typed := operation.(type) {
		case *sharedrpa.AddNodeOperation:
			requirements = append(requirements, addNodeGroundingRequirements(base.OpID, typed.ClientRef, nodes[nodeRefs[typed.ClientRef]], catalog, typed.Config, findings)...)
		case sharedrpa.AddNodeOperation:
			requirements = append(requirements, addNodeGroundingRequirements(base.OpID, typed.ClientRef, nodes[nodeRefs[typed.ClientRef]], catalog, typed.Config, findings)...)
		case *sharedrpa.UpdateNodeOperation:
			requirements = append(requirements, updateNodeGroundingRequirements(base.OpID, typed.NodeID, nodes[typed.NodeID], catalog, typed.Set, typed.Unset, findings)...)
		case sharedrpa.UpdateNodeOperation:
			requirements = append(requirements, updateNodeGroundingRequirements(base.OpID, typed.NodeID, nodes[typed.NodeID], catalog, typed.Set, typed.Unset, findings)...)
		}
	}
	return requirements
}

func addNodeGroundingRequirements(opID, clientRef string, node sharedrpa.WorkflowNode, catalog sharedrpa.NodeCatalog, providedConfig map[string]any, findings *[]sharedrpa.ValidationFinding) []groundingRequirement {
	catalogNode, _ := catalogNode(catalog, node.Type)
	requirements := []groundingRequirement{}
	for _, contract := range catalogNode.SelectorAssignments {
		if contract.AIWritable != nil && !*contract.AIWritable {
			continue
		}
		paths := selectorContractPaths(contract, node.Config)
		for _, path := range paths {
			if value, present := valueAtConfigPath(providedConfig, path); present && nonEmptyJSONValue(value) {
				*findings = append(*findings, operationFinding("raw_selector_not_allowed", opID, fmt.Sprintf("AI patch cannot provide raw selector at %q", path)))
			}
			if contract.Required || configPathPresent(providedConfig, path) {
				requirements = append(requirements, groundingRequirement{opID: opID, clientRef: clientRef, path: path, role: contract.Role, required: contract.Required})
			}
		}
	}
	return requirements
}

func updateNodeGroundingRequirements(opID, nodeID string, node sharedrpa.WorkflowNode, catalog sharedrpa.NodeCatalog, set map[string]any, unset []string, findings *[]sharedrpa.ValidationFinding) []groundingRequirement {
	catalogNode, _ := catalogNode(catalog, node.Type)
	prospective := node
	prospective.Config = deepCloneMap(node.Config)
	changedPaths := make([]string, 0, len(set)+len(unset))
	setPaths := make([]string, 0, len(set))
	for path := range set {
		setPaths = append(setPaths, path)
	}
	sort.Strings(setPaths)
	for _, path := range setPaths {
		value := set[path]
		changedPaths = append(changedPaths, path)
		_ = setNodePath(&prospective, path, value)
	}
	for _, path := range unset {
		changedPaths = append(changedPaths, path)
		_ = unsetNodePath(&prospective, path)
	}
	sort.Strings(changedPaths)
	requirements := []groundingRequirement{}
	seen := map[string]bool{}
	for _, contract := range catalogNode.SelectorAssignments {
		if contract.AIWritable != nil && !*contract.AIWritable {
			continue
		}
		paths := selectorContractPaths(contract, prospective.Config)
		for _, selectorPath := range paths {
			affected := false
			for _, changedPath := range changedPaths {
				if pathsOverlap(changedPath, selectorPath) {
					affected = true
					break
				}
			}
			if !affected || seen[selectorPath] {
				continue
			}
			seen[selectorPath] = true
			if value, present := valueAtConfigPath(prospective.Config, selectorPath); present && nonEmptyJSONValue(value) {
				*findings = append(*findings, operationFinding("raw_selector_not_allowed", opID, fmt.Sprintf("AI patch cannot provide raw selector at %q", selectorPath)))
			}
			for _, unsetPath := range unset {
				if contract.Required && pathsOverlap(unsetPath, selectorPath) {
					*findings = append(*findings, operationFinding("required_selector_unset", opID, fmt.Sprintf("required selector path %q cannot be unset", selectorPath)))
				}
			}
			requirements = append(requirements, groundingRequirement{opID: opID, nodeID: nodeID, path: selectorPath, role: contract.Role, required: contract.Required})
		}
	}
	return requirements
}

func pathsOverlap(left, right string) bool {
	return left == right || strings.HasPrefix(left, right+"/") || strings.HasPrefix(right, left+"/")
}

func selectorContractPaths(contract sharedrpa.SelectorAssignment, config map[string]any) []string {
	if contract.SelectorPath != "" {
		return []string{contract.SelectorPath}
	}
	if contract.SelectorPathPattern == "" {
		return nil
	}
	return expandConfigPathPattern(config, contract.SelectorPathPattern)
}

func expandConfigPathPattern(config map[string]any, pattern string) []string {
	segments, err := configPathSegments(strings.ReplaceAll(pattern, "*", "~0star"))
	if err != nil {
		return nil
	}
	for index := range segments {
		if segments[index] == "~star" {
			segments[index] = "*"
		}
	}
	paths := []string{}
	var expand func(any, int, []string)
	expand = func(current any, index int, concrete []string) {
		if index == len(segments) {
			paths = append(paths, "/config/"+strings.Join(concrete, "/"))
			return
		}
		segment := segments[index]
		if segment == "*" {
			switch typed := current.(type) {
			case []any:
				for itemIndex, item := range typed {
					expand(item, index+1, append(concrete, strconv.Itoa(itemIndex)))
				}
			case map[string]any:
				keys := make([]string, 0, len(typed))
				for key := range typed {
					keys = append(keys, key)
				}
				sort.Strings(keys)
				for _, key := range keys {
					expand(typed[key], index+1, append(concrete, key))
				}
			}
			return
		}
		if index == len(segments)-1 {
			expand(nil, index+1, append(concrete, segment))
			return
		}
		if object, ok := current.(map[string]any); ok {
			expand(object[segment], index+1, append(concrete, segment))
		}
	}
	expand(config, 0, nil)
	return paths
}

func selectorContractForPath(node sharedrpa.CatalogNode, path string) (sharedrpa.SelectorAssignment, bool) {
	for _, contract := range node.SelectorAssignments {
		if contract.AIWritable != nil && !*contract.AIWritable {
			continue
		}
		if pathMatches(contract.SelectorPath, path) || pathMatches(contract.SelectorPathPattern, path) {
			return contract, true
		}
	}
	return sharedrpa.SelectorAssignment{}, false
}

func valueAtConfigPath(config map[string]any, path string) (any, bool) {
	segments, err := configPathSegments(path)
	if err != nil {
		return nil, false
	}
	var current any = config
	for _, segment := range segments {
		switch typed := current.(type) {
		case map[string]any:
			next, exists := typed[segment]
			if !exists {
				return nil, false
			}
			current = next
		case []any:
			index, err := strconv.Atoi(segment)
			if err != nil || index < 0 || index >= len(typed) {
				return nil, false
			}
			current = typed[index]
		default:
			return nil, false
		}
	}
	return current, true
}

func configPathPresent(config map[string]any, path string) bool {
	_, present := valueAtConfigPath(config, path)
	return present
}
func nonEmptyJSONValue(value any) bool { return !emptyRequiredValue(value) }

func sameStringSet(left, right map[string]bool) bool {
	if len(left) != len(right) {
		return false
	}
	for value := range left {
		if !right[value] {
			return false
		}
	}
	return true
}

func catalogSelectorPathWritable(node sharedrpa.CatalogNode, path, role string) bool {
	contract, ok := selectorContractForPath(node, path)
	return ok && (role == "" || contract.Role == role)
}

func pathMatches(pattern, path string) bool {
	if pattern == "" {
		return false
	}
	patternParts := strings.Split(strings.Trim(pattern, "/"), "/")
	pathParts := strings.Split(strings.Trim(path, "/"), "/")
	if len(patternParts) != len(pathParts) {
		return false
	}
	for index := range patternParts {
		if patternParts[index] != "*" && patternParts[index] != pathParts[index] {
			return false
		}
	}
	return true
}

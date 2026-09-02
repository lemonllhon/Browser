package rpaassistant

import (
	"net/url"
	"strings"

	sharedrpa "trace-browser/shared/rpa"
)

// navigationStagePatch makes the browser page a result of workflow execution,
// never a hidden Assistant side effect. Page-bound work is generated again
// after this independently valid navigation patch has run.
func navigationStagePatch(base sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch, currentURL string) (sharedrpa.WorkflowPatch, bool) {
	destination := workflowPatchDestinationURL(base, patch)
	if destination == "" || destinationMatches(currentURL, destination) {
		return patch, false
	}
	nodeTypes, baseNodes := baseNodeMaps(base)
	navigationRefs := map[string]bool{}
	hasPageWork := len(patch.UnresolvedRequirements) > 0 || len(patch.ElementAssignments) > 0 || len(patch.ReferencedElementRefs) > 0
	for _, operation := range patch.Operations {
		switch typed := operation.(type) {
		case *sharedrpa.AddNodeOperation:
			if isNavigationNodeType(typed.NodeType) {
				navigationRefs[typed.ClientRef] = true
			} else {
				hasPageWork = true
			}
		case *sharedrpa.UpdateNodeOperation:
			if isNavigationNodeType(nodeTypes[typed.NodeID]) {
				navigationRefs[typed.NodeID] = true
			} else {
				hasPageWork = true
			}
		case *sharedrpa.MoveNodeOperation:
			if isNavigationNodeType(nodeTypes[typed.NodeID]) {
				navigationRefs[typed.NodeID] = true
			} else {
				hasPageWork = true
			}
		case *sharedrpa.AddEdgeOperation, *sharedrpa.UpdateEdgeOperation, *sharedrpa.RemoveEdgeOperation:
		default:
			hasPageWork = true
		}
	}
	if !hasPageWork || len(navigationRefs) == 0 {
		return patch, false
	}

	stage := patch
	stage.PatchID += "-navigation"
	stage.Operations = []sharedrpa.PatchOperation{}
	stage.ElementAssignments = []sharedrpa.ElementAssignment{}
	stage.ReferencedElementRefs = []string{}
	stage.UnresolvedRequirements = []string{}
	stage.Rationale = "Run the proposed navigation before grounding page interactions."
	nodeOperations, edgeOperations := []sharedrpa.PatchOperation{}, []sharedrpa.PatchOperation{}
	keptEdgeSources := map[string]bool{}
	for _, operation := range patch.Operations {
		switch typed := operation.(type) {
		case *sharedrpa.AddNodeOperation:
			if navigationRefs[typed.ClientRef] {
				nodeOperations = append(nodeOperations, operation)
			}
		case *sharedrpa.UpdateNodeOperation:
			if navigationRefs[typed.NodeID] {
				nodeOperations = append(nodeOperations, operation)
			}
		case *sharedrpa.MoveNodeOperation:
			if navigationRefs[typed.NodeID] {
				nodeOperations = append(nodeOperations, operation)
			}
		case *sharedrpa.AddEdgeOperation:
			if stageEdgeAllowed(typed.SourceRef, typed.TargetRef, baseNodes, navigationRefs) {
				edgeOperations = append(edgeOperations, operation)
				keptEdgeSources[typed.SourceRef] = true
			}
		}
	}
	for _, operation := range patch.Operations {
		removed, ok := operation.(*sharedrpa.RemoveEdgeOperation)
		if !ok {
			continue
		}
		for _, edge := range base.Edges {
			if edge.ID == removed.EdgeID && keptEdgeSources[edge.Source] {
				stage.Operations = append(stage.Operations, operation)
				break
			}
		}
	}
	stage.Operations = append(nodeOperations, stage.Operations...)
	stage.Operations = append(stage.Operations, edgeOperations...)
	return stage, true
}

func workflowPatchIsNavigationOnly(base sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch) bool {
	if len(patch.ElementAssignments) > 0 || len(patch.ReferencedElementRefs) > 0 || len(patch.UnresolvedRequirements) > 0 {
		return false
	}
	nodeTypes, _ := baseNodeMaps(base)
	hasNavigation := false
	for _, operation := range patch.Operations {
		switch typed := operation.(type) {
		case *sharedrpa.AddNodeOperation:
			if !isNavigationNodeType(typed.NodeType) {
				return false
			}
			hasNavigation = true
		case *sharedrpa.UpdateNodeOperation:
			if !isNavigationNodeType(nodeTypes[typed.NodeID]) {
				return false
			}
			hasNavigation = true
		case *sharedrpa.MoveNodeOperation:
			if !isNavigationNodeType(nodeTypes[typed.NodeID]) {
				return false
			}
		case *sharedrpa.AddEdgeOperation, *sharedrpa.UpdateEdgeOperation, *sharedrpa.RemoveEdgeOperation:
		default:
			return false
		}
	}
	return hasNavigation
}

func workflowPatchDestinationURL(base sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch) string {
	nodeTypes, _ := baseNodeMaps(base)
	destinations := []string{}
	for _, operation := range patch.Operations {
		switch typed := operation.(type) {
		case *sharedrpa.AddNodeOperation:
			if destination := nodeDestinationURL(typed.NodeType, typed.Config); destination != "" {
				destinations = append(destinations, destination)
			}
		case *sharedrpa.UpdateNodeOperation:
			if destination := updatedNodeDestinationURL(nodeTypes[typed.NodeID], typed.Set); destination != "" {
				destinations = append(destinations, destination)
			}
		}
	}
	return singleDestinationURL(destinations)
}

func baseNodeMaps(base sharedrpa.WorkflowDefinition) (map[string]string, map[string]bool) {
	types, ids := make(map[string]string, len(base.Nodes)), make(map[string]bool, len(base.Nodes))
	for _, node := range base.Nodes {
		types[node.ID], ids[node.ID] = node.Type, true
	}
	return types, ids
}

func destinationMatches(currentURL, destinationURL string) bool {
	current, destination := safeDestinationURL(currentURL), safeDestinationURL(destinationURL)
	if current == "" || destination == "" {
		return false
	}
	if current == destination {
		return true
	}
	currentParsed, currentErr := url.Parse(current)
	destinationParsed, destinationErr := url.Parse(destination)
	return currentErr == nil && destinationErr == nil && destinationParsed.RawQuery == "" &&
		currentParsed.Scheme == destinationParsed.Scheme && currentParsed.Host == destinationParsed.Host && currentParsed.Path == destinationParsed.Path
}

func stageEdgeAllowed(source, target string, baseNodes, navigationRefs map[string]bool) bool {
	return (baseNodes[source] || navigationRefs[source]) && (baseNodes[target] || navigationRefs[target]) && (navigationRefs[source] || navigationRefs[target])
}

func singleDestinationURL(values []string) string {
	unique := ""
	for _, value := range values {
		if unique == "" {
			unique = value
		} else if unique != value {
			return ""
		}
	}
	return unique
}

func updatedNodeDestinationURL(nodeType string, set map[string]any) string {
	config := map[string]any{}
	for path, value := range set {
		if path == "/config/url" {
			config["url"] = value
		} else if path == "/config/matchPattern" {
			config["matchPattern"] = value
		}
	}
	return nodeDestinationURL(nodeType, config)
}

func nodeDestinationURL(nodeType string, config map[string]any) string {
	keys := []string{}
	switch strings.ToLower(strings.TrimSpace(nodeType)) {
	case "new-tab", "new-window":
		keys = []string{"url"}
	case "switch-tab":
		keys = []string{"url", "matchPattern"}
	}
	for _, key := range keys {
		if raw, ok := config[key].(string); ok {
			if destination := safeDestinationURL(raw); destination != "" {
				return destination
			}
		}
	}
	return ""
}

func isNavigationNodeType(nodeType string) bool {
	switch strings.ToLower(strings.TrimSpace(nodeType)) {
	case "new-tab", "new-window", "switch-tab":
		return true
	default:
		return false
	}
}

func safeDestinationURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "*{}<>") {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User != nil || parsed.Host == "" {
		return ""
	}
	parsed.Scheme, parsed.Host, parsed.Fragment = strings.ToLower(parsed.Scheme), strings.ToLower(parsed.Host), ""
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	if parsed.Path == "" {
		parsed.Path = "/"
	}
	return parsed.String()
}

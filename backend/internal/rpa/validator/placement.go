package validator

import sharedrpa "trace-browser/shared/rpa"

// With no selected anchor the request can describe either a connected edit
// or a standalone segment. Connected edits use normal graph reachability.
func inferPatchPlacement(patch sharedrpa.WorkflowPatch, added map[string]string) string {
	for _, operation := range patch.Operations {
		if edge, ok := operation.(*sharedrpa.AddEdgeOperation); ok {
			_, sourceAdded := added[edge.SourceRef]
			_, targetAdded := added[edge.TargetRef]
			if sourceAdded != targetAdded {
				return "connected"
			}
		}
	}
	return "detached"
}

func validatePatchPlacement(base sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch, mode string, selectedNodeIDs []string) []sharedrpa.ValidationFinding {
	if mode != "after-selected" && mode != "detached" {
		return nil
	}
	existing := map[string]bool{}
	for _, node := range base.Nodes {
		existing[node.ID] = true
	}
	added := map[string]bool{}
	for _, operation := range patch.Operations {
		switch typed := operation.(type) {
		case *sharedrpa.AddNodeOperation:
			added[typed.ClientRef] = true
		case sharedrpa.AddNodeOperation:
			added[typed.ClientRef] = true
		}
	}
	if len(added) == 0 {
		return nil
	}
	anchors := map[string]bool{}
	for _, nodeID := range selectedNodeIDs {
		anchors[nodeID] = true
	}
	findings := []sharedrpa.ValidationFinding{}
	attached := false
	detachedIncoming := map[string]int{}
	detachedOutgoing := map[string][]string{}
	for _, operation := range patch.Operations {
		var edge sharedrpa.AddEdgeOperation
		switch typed := operation.(type) {
		case *sharedrpa.AddEdgeOperation:
			edge = *typed
		case sharedrpa.AddEdgeOperation:
			edge = typed
		default:
			continue
		}
		crossesExisting := existing[edge.SourceRef] && added[edge.TargetRef] || added[edge.SourceRef] && existing[edge.TargetRef]
		if mode == "detached" && crossesExisting {
			findings = append(findings, operationFinding("detached_segment_connected", edge.OpID, "no node is selected, so added nodes must not connect to existing workflow nodes"))
		}
		if mode == "detached" && added[edge.SourceRef] && added[edge.TargetRef] {
			detachedIncoming[edge.TargetRef]++
			detachedOutgoing[edge.SourceRef] = append(detachedOutgoing[edge.SourceRef], edge.TargetRef)
		}
		if mode == "after-selected" && existing[edge.SourceRef] && added[edge.TargetRef] {
			if anchors[edge.SourceRef] {
				attached = true
			} else {
				findings = append(findings, operationFinding("invalid_selected_anchor", edge.OpID, "added nodes may only be attached after a selected workflow node"))
			}
		}
	}
	if mode == "after-selected" && !attached {
		findings = append(findings, finding("missing_selected_anchor", "error", "added nodes must be connected immediately after a selected workflow node"))
	}
	if mode == "detached" && !oneConnectedAddedSegment(added, detachedIncoming, detachedOutgoing) {
		findings = append(findings, finding("invalid_detached_segment", "error", "added nodes must form one internally connected detached segment"))
	}
	return findings
}

func oneConnectedAddedSegment(added map[string]bool, incoming map[string]int, outgoing map[string][]string) bool {
	roots := []string{}
	for ref := range added {
		if incoming[ref] == 0 {
			roots = append(roots, ref)
		}
	}
	if len(roots) != 1 {
		return false
	}
	visited := map[string]bool{}
	queue := roots
	for len(queue) > 0 {
		ref := queue[0]
		queue = queue[1:]
		if visited[ref] {
			continue
		}
		visited[ref] = true
		queue = append(queue, outgoing[ref]...)
	}
	return len(visited) == len(added)
}

func omitDetachedReachabilityFindings(findings []sharedrpa.ValidationFinding, addedNodeRefs map[string]string) []sharedrpa.ValidationFinding {
	allowed := map[string]bool{}
	for _, nodeID := range addedNodeRefs {
		allowed[nodeID] = true
	}
	result := make([]sharedrpa.ValidationFinding, 0, len(findings))
	for _, item := range findings {
		if item.Code != "unreachable_node" || !allowed[item.NodeID] {
			result = append(result, item)
		}
	}
	return result
}

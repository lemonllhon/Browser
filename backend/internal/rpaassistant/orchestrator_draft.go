package rpaassistant

import sharedrpa "trace-browser/shared/rpa"

func (o *Orchestrator) emitPatchDraft(session *generationSession, requestID string, patch sharedrpa.WorkflowPatch) {
	changes, addedRefs := patchDraftNodes(session.request.BaseDefinition, patch)
	for index := range changes {
		visible := changes[:index+1]
		o.emitEvent(session, requestID, "draft", "node", false, map[string]any{
			"preview": map[string]any{
				"nodes": visible,
				"edges": patchDraftEdges(session.request.BaseDefinition, patch, addedRefs, visible),
			},
			"index": index + 1, "total": len(changes), "workingNodeId": changes[index].ID,
		})
	}
}

func patchDraftNodes(base sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch) ([]NodeChange, map[string]bool) {
	baseNodes := make(map[string]sharedrpa.WorkflowNode, len(base.Nodes))
	for _, node := range base.Nodes {
		baseNodes[node.ID] = node
	}
	changes := []NodeChange{}
	addedRefs := map[string]bool{}
	for _, operation := range patch.Operations {
		switch typed := operation.(type) {
		case sharedrpa.AddNodeOperation:
			projection := NodeProjection{ID: typed.ClientRef, Type: typed.NodeType, Label: typed.Label, X: typed.X, Y: typed.Y}
			changes = append(changes, NodeChange{ID: typed.ClientRef, Kind: "added", After: &projection})
			addedRefs[typed.ClientRef] = true
		case *sharedrpa.AddNodeOperation:
			if typed != nil {
				projection := NodeProjection{ID: typed.ClientRef, Type: typed.NodeType, Label: typed.Label, X: typed.X, Y: typed.Y}
				changes = append(changes, NodeChange{ID: typed.ClientRef, Kind: "added", After: &projection})
				addedRefs[typed.ClientRef] = true
			}
		case sharedrpa.UpdateNodeOperation:
			changes = appendDraftUpdatedNode(changes, baseNodes[typed.NodeID])
		case *sharedrpa.UpdateNodeOperation:
			if typed != nil {
				changes = appendDraftUpdatedNode(changes, baseNodes[typed.NodeID])
			}
		case sharedrpa.MoveNodeOperation:
			changes = appendDraftMovedNode(changes, baseNodes[typed.NodeID], typed.X, typed.Y)
		case *sharedrpa.MoveNodeOperation:
			if typed != nil {
				changes = appendDraftMovedNode(changes, baseNodes[typed.NodeID], typed.X, typed.Y)
			}
		case sharedrpa.RemoveNodeOperation:
			changes = appendDraftRemovedNode(changes, baseNodes[typed.NodeID])
		case *sharedrpa.RemoveNodeOperation:
			if typed != nil {
				changes = appendDraftRemovedNode(changes, baseNodes[typed.NodeID])
			}
		}
	}
	return changes, addedRefs
}

func appendDraftUpdatedNode(changes []NodeChange, node sharedrpa.WorkflowNode) []NodeChange {
	if node.ID == "" {
		return changes
	}
	before, after := nodeProjection(node), nodeProjection(node)
	return append(changes, NodeChange{ID: node.ID, Kind: "updated", Before: &before, After: &after})
}

func appendDraftMovedNode(changes []NodeChange, node sharedrpa.WorkflowNode, x, y float64) []NodeChange {
	if node.ID == "" {
		return changes
	}
	before, after := nodeProjection(node), nodeProjection(node)
	after.X, after.Y = x, y
	return append(changes, NodeChange{ID: node.ID, Kind: "moved", Before: &before, After: &after})
}

func appendDraftRemovedNode(changes []NodeChange, node sharedrpa.WorkflowNode) []NodeChange {
	if node.ID == "" {
		return changes
	}
	before := nodeProjection(node)
	return append(changes, NodeChange{ID: node.ID, Kind: "removed", Before: &before})
}

func patchDraftEdges(base sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch, addedRefs map[string]bool, visible []NodeChange) []EdgeChange {
	points := map[string]NodeProjection{}
	for _, node := range base.Nodes {
		points[node.ID] = nodeProjection(node)
	}
	visibleRefs := map[string]bool{}
	for _, change := range visible {
		if change.After != nil {
			points[change.After.ID] = *change.After
			visibleRefs[change.After.ID] = true
		}
	}
	edges := []EdgeChange{}
	for _, operation := range patch.Operations {
		var edge *sharedrpa.AddEdgeOperation
		switch typed := operation.(type) {
		case sharedrpa.AddEdgeOperation:
			copy := typed
			edge = &copy
		case *sharedrpa.AddEdgeOperation:
			edge = typed
		}
		if edge == nil || (addedRefs[edge.SourceRef] && !visibleRefs[edge.SourceRef]) || (addedRefs[edge.TargetRef] && !visibleRefs[edge.TargetRef]) {
			continue
		}
		source, sourceOK := points[edge.SourceRef]
		target, targetOK := points[edge.TargetRef]
		if !sourceOK || !targetOK {
			continue
		}
		projection := EdgeProjection{
			ID: edge.ClientRef, Source: edge.SourceRef, Target: edge.TargetRef, Label: edge.Label,
			Condition: edge.Condition, EdgeType: edge.EdgeType, PathStrategy: edge.PathStrategy, Description: edge.Description,
			SourceX: source.X + 218, SourceY: source.Y + 54, TargetX: target.X, TargetY: target.Y + 54,
		}
		edges = append(edges, EdgeChange{ID: edge.ClientRef, Kind: "added", After: &projection})
	}
	return edges
}

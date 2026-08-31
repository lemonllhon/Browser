package authorization

import (
	"fmt"
	"sort"
	"strings"

	sharedrpa "trace-browser/shared/rpa"
)

func projectReachable(ownerID, callPath string, definition sharedrpa.WorkflowDefinition, mode InteractiveRunMode, requestedStart string) (ReachableRiskProjection, error) {
	nodes := make(map[string]sharedrpa.WorkflowNode, len(definition.Nodes))
	for _, node := range definition.Nodes {
		if strings.TrimSpace(node.ID) != "" {
			nodes[node.ID] = node
		}
	}
	start := strings.TrimSpace(requestedStart)
	if start == "" {
		for _, node := range definition.Nodes {
			if node.Type == "trigger" && strings.TrimSpace(node.ID) != "" {
				start = node.ID
				break
			}
		}
	}
	if start == "" {
		incoming := map[string]bool{}
		for _, edge := range definition.Edges {
			incoming[edge.Target] = true
		}
		for _, node := range definition.Nodes {
			if strings.TrimSpace(node.ID) != "" && !incoming[node.ID] {
				start = node.ID
				break
			}
		}
	}
	if start == "" && len(definition.Nodes) > 0 {
		start = definition.Nodes[0].ID
	}
	if start == "" || nodes[start].ID == "" {
		return ReachableRiskProjection{}, invalidRun("run start node does not exist: %s", start)
	}
	if mode == InteractiveRunSingleNode {
		return ReachableRiskProjection{OwnerID: ownerID, CallPath: callPath, StartNodeID: start, NodeIDs: []string{start}, ExecutionMode: string(mode)}, nil
	}
	outgoing := map[string][]string{}
	for _, edge := range definition.Edges {
		if nodes[edge.Source].ID != "" && nodes[edge.Target].ID != "" {
			outgoing[edge.Source] = append(outgoing[edge.Source], edge.Target)
		}
	}
	seen := map[string]bool{}
	queue := []string{start}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if seen[current] {
			continue
		}
		seen[current] = true
		queue = append(queue, outgoing[current]...)
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return ReachableRiskProjection{}, fmt.Errorf("reachable run projection is empty")
	}
	return ReachableRiskProjection{OwnerID: ownerID, CallPath: callPath, StartNodeID: start, NodeIDs: ids, ExecutionMode: string(mode)}, nil
}

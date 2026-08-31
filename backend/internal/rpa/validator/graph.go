package validator

import (
	"fmt"
	"sort"
	"strings"

	sharedrpa "trace-browser/shared/rpa"
)

type graphIndex struct {
	nodesByID     map[string]sharedrpa.WorkflowNode
	catalogByType map[string]sharedrpa.CatalogNode
	outgoing      map[string][]sharedrpa.WorkflowEdge
	incoming      map[string][]sharedrpa.WorkflowEdge
}

func validateGraph(definition sharedrpa.WorkflowDefinition, catalog sharedrpa.NodeCatalog) []sharedrpa.ValidationFinding {
	index := graphIndex{
		nodesByID: map[string]sharedrpa.WorkflowNode{}, catalogByType: map[string]sharedrpa.CatalogNode{},
		outgoing: map[string][]sharedrpa.WorkflowEdge{}, incoming: map[string][]sharedrpa.WorkflowEdge{},
	}
	for _, node := range catalog.Nodes {
		index.catalogByType[node.Type] = node
	}
	findings := []sharedrpa.ValidationFinding{}
	for _, node := range definition.Nodes {
		if strings.TrimSpace(node.ID) == "" {
			findings = append(findings, nodeFinding("missing_node_id", node.ID, "", "workflow node ID is required"))
			continue
		}
		if _, exists := index.nodesByID[node.ID]; exists {
			findings = append(findings, nodeFinding("duplicate_node_id", node.ID, "", fmt.Sprintf("duplicate node ID %q", node.ID)))
			continue
		}
		index.nodesByID[node.ID] = node
	}
	edgeIDs := map[string]bool{}
	for _, edge := range definition.Edges {
		if strings.TrimSpace(edge.ID) == "" {
			findings = append(findings, edgeFinding("missing_edge_id", edge.ID, "workflow edge ID is required"))
		} else if edgeIDs[edge.ID] {
			findings = append(findings, edgeFinding("duplicate_edge_id", edge.ID, fmt.Sprintf("duplicate edge ID %q", edge.ID)))
		}
		edgeIDs[edge.ID] = true
		_, sourceOK := index.nodesByID[edge.Source]
		_, targetOK := index.nodesByID[edge.Target]
		if !sourceOK || !targetOK {
			findings = append(findings, edgeFinding("dangling_edge", edge.ID, fmt.Sprintf("edge %q references missing endpoint %q -> %q", edge.ID, edge.Source, edge.Target)))
			continue
		}
		index.outgoing[edge.Source] = append(index.outgoing[edge.Source], edge)
		index.incoming[edge.Target] = append(index.incoming[edge.Target], edge)
	}
	entries := []string{}
	for id, node := range index.nodesByID {
		if index.catalogByType[node.Type].Entry {
			entries = append(entries, id)
		}
	}
	sort.Strings(entries)
	if len(entries) != 1 {
		findings = append(findings, finding("invalid_entry_count", "error", fmt.Sprintf("workflow requires exactly one catalog entry node; found %d", len(entries))))
	}
	findings = append(findings, validateReachability(index, entries)...)
	findings = append(findings, validatePorts(index)...)
	findings = append(findings, validateLoopComponents(index)...)
	return findings
}

func validateReachability(index graphIndex, entries []string) []sharedrpa.ValidationFinding {
	visited := map[string]bool{}
	queue := append([]string(nil), entries...)
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if visited[current] {
			continue
		}
		visited[current] = true
		for _, edge := range index.outgoing[current] {
			queue = append(queue, edge.Target)
		}
	}
	findings := []sharedrpa.ValidationFinding{}
	ids := sortedNodeIDs(index.nodesByID)
	for _, id := range ids {
		if !visited[id] {
			findings = append(findings, nodeFinding("unreachable_node", id, "", fmt.Sprintf("node %q is not reachable from the workflow entry", id)))
		}
	}
	return findings
}

func validatePorts(index graphIndex) []sharedrpa.ValidationFinding {
	findings := []sharedrpa.ValidationFinding{}
	for _, nodeID := range sortedNodeIDs(index.nodesByID) {
		node := index.nodesByID[nodeID]
		catalogNode, known := index.catalogByType[node.Type]
		if !known {
			continue
		}
		ports := map[string]sharedrpa.CatalogPort{}
		for _, port := range catalogNode.Ports {
			ports[port.EdgeType] = port
		}
		counts := map[string]int{}
		for _, edge := range index.outgoing[nodeID] {
			edgeType := strings.TrimSpace(edge.EdgeType)
			if edgeType == "" {
				edgeType = "normal"
			}
			counts[edgeType]++
			if _, ok := ports[edgeType]; !ok {
				findings = append(findings, edgeFinding("unsupported_output_port", edge.ID, fmt.Sprintf("node %q does not support output port %q", nodeID, edgeType)))
			}
		}
		portTypes := make([]string, 0, len(ports))
		for edgeType := range ports {
			portTypes = append(portTypes, edgeType)
		}
		sort.Strings(portTypes)
		for _, edgeType := range portTypes {
			port := ports[edgeType]
			active := portConditionMatches(port.RequiredWhen, node.Config)
			count := counts[edgeType]
			if !active && count > 0 {
				findings = append(findings, nodeFinding("inactive_output_port", nodeID, "", fmt.Sprintf("node %q output port %q is inactive for current config", nodeID, edgeType)))
				continue
			}
			if active && count < port.MinEdges {
				findings = append(findings, nodeFinding("missing_output_port", nodeID, "", fmt.Sprintf("node %q output port %q requires at least %d edge(s)", nodeID, edgeType, port.MinEdges)))
			}
			if count > port.MaxEdges {
				findings = append(findings, nodeFinding("output_port_cardinality", nodeID, "", fmt.Sprintf("node %q output port %q has %d edges; maximum is %d", nodeID, edgeType, count, port.MaxEdges)))
			}
		}
	}
	return findings
}

func portConditionMatches(condition map[string]any, config map[string]any) bool {
	if len(condition) == 0 {
		return true
	}
	path := stringValue(condition["path"])
	key := strings.TrimPrefix(path, "/config/")
	value := config[key]
	switch stringValue(condition["op"]) {
	case "equals":
		return jsonValuesEqual(value, condition["value"])
	case "in":
		for _, candidate := range anySlice(condition["values"]) {
			if jsonValuesEqual(value, candidate) {
				return true
			}
		}
	}
	return false
}

func validateLoopComponents(index graphIndex) []sharedrpa.ValidationFinding {
	components := stronglyConnectedComponents(index)
	findings := []sharedrpa.ValidationFinding{}
	totalControllers := 0
	for _, node := range index.nodesByID {
		if catalogNodeIsLoopController(index.catalogByType[node.Type], node.Config) {
			totalControllers++
		}
	}
	if totalControllers > 16 {
		findings = append(findings, finding("loop_controller_limit", "error", fmt.Sprintf("workflow has %d loop controllers; limit is 16", totalControllers)))
	}
	for _, component := range components {
		if !isCyclicComponent(component, index) {
			continue
		}
		if len(component) > 100 {
			findings = append(findings, finding("loop_component_limit", "error", fmt.Sprintf("loop component has %d nodes; limit is 100", len(component))))
		}
		componentSet := map[string]bool{}
		controllers := []string{}
		for _, nodeID := range component {
			componentSet[nodeID] = true
			node := index.nodesByID[nodeID]
			if catalogNodeIsLoopController(index.catalogByType[node.Type], node.Config) {
				controllers = append(controllers, nodeID)
			}
		}
		sort.Strings(controllers)
		if len(controllers) != 1 {
			findings = append(findings, finding("invalid_loop_controller", "error", fmt.Sprintf("loop component requires exactly one controller; found %d", len(controllers))))
			continue
		}
		controller := controllers[0]
		if bodyHasCycle(componentSet, controller, index) {
			findings = append(findings, nodeFinding("invalid_loop_back_edge", controller, "", "loop body contains a cycle that does not return through its controller"))
		}
		for nodeID := range componentSet {
			if nodeID == controller {
				continue
			}
			for _, edge := range index.incoming[nodeID] {
				if !componentSet[edge.Source] {
					findings = append(findings, edgeFinding("invalid_loop_entry", edge.ID, fmt.Sprintf("loop body node %q is entered outside controller %q", nodeID, controller)))
				}
			}
		}
		hasExit := false
		for _, edge := range index.outgoing[controller] {
			if !componentSet[edge.Target] && strings.TrimSpace(edge.EdgeType) == "condition-false" {
				hasExit = true
				break
			}
		}
		if !hasExit {
			findings = append(findings, nodeFinding("missing_loop_exit", controller, "", fmt.Sprintf("loop controller %q lacks a false exit outside its component", controller)))
		}
	}
	return findings
}

func catalogNodeIsLoopController(node sharedrpa.CatalogNode, config map[string]any) bool {
	return node.LoopController && portConditionMatches(node.LoopControllerWhen, config)
}

func stronglyConnectedComponents(index graphIndex) [][]string {
	nextIndex := 0
	stack := []string{}
	onStack := map[string]bool{}
	indices := map[string]int{}
	lowLink := map[string]int{}
	components := [][]string{}
	var visit func(string)
	visit = func(nodeID string) {
		indices[nodeID] = nextIndex
		lowLink[nodeID] = nextIndex
		nextIndex++
		stack = append(stack, nodeID)
		onStack[nodeID] = true
		for _, edge := range index.outgoing[nodeID] {
			target := edge.Target
			if _, seen := indices[target]; !seen {
				visit(target)
				lowLink[nodeID] = minInt(lowLink[nodeID], lowLink[target])
			} else if onStack[target] {
				lowLink[nodeID] = minInt(lowLink[nodeID], indices[target])
			}
		}
		if lowLink[nodeID] != indices[nodeID] {
			return
		}
		component := []string{}
		for len(stack) > 0 {
			last := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[last] = false
			component = append(component, last)
			if last == nodeID {
				break
			}
		}
		sort.Strings(component)
		components = append(components, component)
	}
	for _, nodeID := range sortedNodeIDs(index.nodesByID) {
		if _, seen := indices[nodeID]; !seen {
			visit(nodeID)
		}
	}
	return components
}

func isCyclicComponent(component []string, index graphIndex) bool {
	if len(component) > 1 {
		return true
	}
	if len(component) == 0 {
		return false
	}
	for _, edge := range index.outgoing[component[0]] {
		if edge.Target == component[0] {
			return true
		}
	}
	return false
}

func bodyHasCycle(component map[string]bool, controller string, index graphIndex) bool {
	state := map[string]int{}
	var visit func(string) bool
	visit = func(nodeID string) bool {
		state[nodeID] = 1
		for _, edge := range index.outgoing[nodeID] {
			if edge.Target == controller || !component[edge.Target] {
				continue
			}
			if state[edge.Target] == 1 || (state[edge.Target] == 0 && visit(edge.Target)) {
				return true
			}
		}
		state[nodeID] = 2
		return false
	}
	for nodeID := range component {
		if nodeID != controller && state[nodeID] == 0 && visit(nodeID) {
			return true
		}
	}
	return false
}

func sortedNodeIDs(nodes map[string]sharedrpa.WorkflowNode) []string {
	ids := make([]string, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}

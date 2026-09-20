package rpa

import (
	"encoding/json"

	sharedrpa "trace-browser/shared/rpa"
)

func testWorkflowDefinitionJSON(nodeIDs ...string) string {
	nodes := make([]sharedrpa.WorkflowNode, 0, len(nodeIDs))
	for index, nodeID := range nodeIDs {
		nodes = append(nodes, sharedrpa.WorkflowNode{
			ID: nodeID, Type: "delay", Label: nodeID,
			X: float64(index * 180), Y: 0, Config: map[string]any{},
		})
	}
	data, err := json.Marshal(sharedrpa.WorkflowDefinition{
		SchemaVersion: sharedrpa.SchemaVersion,
		Nodes:         nodes, Edges: []sharedrpa.WorkflowEdge{},
		Variables: map[string]string{}, Settings: map[string]string{},
	})
	if err != nil {
		panic(err)
	}
	return string(data)
}

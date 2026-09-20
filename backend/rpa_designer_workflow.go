package backend

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	sharedrpa "trace-browser/shared/rpa"
)

type rpaDesignerWorkflowDefinition struct {
	SchemaVersion int                       `json:"schemaVersion"`
	Nodes         []rpaDesignerWorkflowNode `json:"nodes"`
	Edges         []rpaDesignerWorkflowEdge `json:"edges"`
	Variables     map[string]string         `json:"variables"`
	Settings      map[string]string         `json:"settings"`
}

type rpaDesignerWorkflowNode struct {
	ID     string         `json:"id"`
	Type   string         `json:"type"`
	Label  string         `json:"label"`
	X      float64        `json:"x"`
	Y      float64        `json:"y"`
	Config map[string]any `json:"config"`
}

type rpaDesignerWorkflowEdge struct {
	ID           string `json:"id"`
	Source       string `json:"source"`
	Target       string `json:"target"`
	Label        string `json:"label"`
	Condition    string `json:"condition"`
	EdgeType     string `json:"edgeType"`
	PathStrategy string `json:"pathStrategy"`
	Description  string `json:"description"`
}

func parseRpaDesignerWorkflowDefinition(raw string) (rpaDesignerWorkflowDefinition, error) {
	canonical, err := parseRpaDesignerCanonicalWorkflowDefinition(raw)
	if err != nil {
		return rpaDesignerWorkflowDefinition{}, err
	}
	return rpaDesignerWorkflowDefinitionFromCanonical(canonical), nil
}

func parseRpaDesignerCanonicalWorkflowDefinition(raw string) (sharedrpa.WorkflowDefinition, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return sharedrpa.WorkflowDefinition{}, fmt.Errorf("工作流 definition_json 为空")
	}
	definition, err := sharedrpa.ParseDefinitionJSON([]byte(raw), sharedrpa.DefaultLimits())
	if err != nil {
		if _, legacyErr := sharedrpa.ParseLegacyDefinitionJSON([]byte(raw), sharedrpa.DefaultLimits()); legacyErr == nil {
			return sharedrpa.WorkflowDefinition{}, fmt.Errorf("工作流 definition_json 是 legacy 草稿，必须先迁移到严格 v1: %w", err)
		}
		return sharedrpa.WorkflowDefinition{}, fmt.Errorf("工作流 definition_json 严格解析失败: %w", err)
	}
	if definition.Variables == nil {
		definition.Variables = map[string]string{}
	}
	if definition.Settings == nil {
		definition.Settings = map[string]string{}
	}
	for index := range definition.Nodes {
		definition.Nodes[index].ID = strings.TrimSpace(definition.Nodes[index].ID)
		definition.Nodes[index].Type = strings.TrimSpace(definition.Nodes[index].Type)
		definition.Nodes[index].Label = strings.TrimSpace(definition.Nodes[index].Label)
		if definition.Nodes[index].Config == nil {
			definition.Nodes[index].Config = map[string]any{}
		}
	}
	return definition, nil
}

func rpaDesignerWorkflowDefinitionFromCanonical(definition sharedrpa.WorkflowDefinition) rpaDesignerWorkflowDefinition {
	nodes := make([]rpaDesignerWorkflowNode, 0, len(definition.Nodes))
	for _, node := range definition.Nodes {
		nodes = append(nodes, rpaDesignerWorkflowNode{
			ID: node.ID, Type: node.Type, Label: node.Label, X: node.X, Y: node.Y,
			Config: cloneRpaDesignerWorkflowConfig(node.Config),
		})
	}
	edges := make([]rpaDesignerWorkflowEdge, 0, len(definition.Edges))
	for _, edge := range definition.Edges {
		edges = append(edges, rpaDesignerWorkflowEdge{
			ID: edge.ID, Source: edge.Source, Target: edge.Target, Label: edge.Label,
			Condition: edge.Condition, EdgeType: edge.EdgeType, PathStrategy: edge.PathStrategy,
			Description: edge.Description,
		})
	}
	return rpaDesignerWorkflowDefinition{
		SchemaVersion: definition.SchemaVersion,
		Nodes:         nodes,
		Edges:         edges,
		Variables:     cloneRpaDesignerStringMap(definition.Variables),
		Settings:      cloneRpaDesignerStringMap(definition.Settings),
	}
}

func rpaDesignerWorkflowDefinitionToCanonical(definition rpaDesignerWorkflowDefinition) sharedrpa.WorkflowDefinition {
	nodes := make([]sharedrpa.WorkflowNode, 0, len(definition.Nodes))
	for _, node := range definition.Nodes {
		nodes = append(nodes, sharedrpa.WorkflowNode{
			ID: node.ID, Type: node.Type, Label: node.Label, X: node.X, Y: node.Y,
			Config: cloneRpaDesignerWorkflowConfig(node.Config),
		})
	}
	edges := make([]sharedrpa.WorkflowEdge, 0, len(definition.Edges))
	for _, edge := range definition.Edges {
		edges = append(edges, sharedrpa.WorkflowEdge{
			ID: edge.ID, Source: edge.Source, Target: edge.Target, Label: edge.Label,
			Condition: edge.Condition, EdgeType: edge.EdgeType, PathStrategy: edge.PathStrategy,
			Description: edge.Description,
		})
	}
	return sharedrpa.WorkflowDefinition{
		SchemaVersion: definition.SchemaVersion,
		Nodes:         nodes,
		Edges:         edges,
		Variables:     cloneRpaDesignerStringMap(definition.Variables),
		Settings:      cloneRpaDesignerStringMap(definition.Settings),
	}
}

func cloneRpaDesignerWorkflowConfig(config map[string]any) map[string]any {
	if config == nil {
		return map[string]any{}
	}
	data, err := json.Marshal(config)
	if err != nil {
		return map[string]any{}
	}
	result := map[string]any{}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&result); err != nil {
		return map[string]any{}
	}
	return result
}

func cloneRpaDesignerStringMap(values map[string]string) map[string]string {
	result := make(map[string]string, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}

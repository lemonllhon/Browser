package validator

import (
	"fmt"
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

func TestValidateCurrentTemplates(t *testing.T) {
	templates, err := sharedrpa.LoadWorkflowTemplates()
	if err != nil {
		t.Fatal(err)
	}
	for _, template := range templates.Templates {
		t.Run(template.Key, func(t *testing.T) {
			ids := map[string]string{}
			nodes := make([]sharedrpa.WorkflowNode, 0, len(template.Nodes))
			for _, node := range template.Nodes {
				id := "template-" + node.Ref
				ids[node.Ref] = id
				nodes = append(nodes, sharedrpa.WorkflowNode{ID: id, Type: node.Type, Label: node.Label, X: node.X, Y: node.Y, Config: deepCloneMap(node.Config)})
			}
			edges := make([]sharedrpa.WorkflowEdge, 0, len(template.Edges))
			for index, edge := range template.Edges {
				edges = append(edges, sharedrpa.WorkflowEdge{
					ID: fmt.Sprintf("template-edge-%d", index), Source: ids[edge.SourceRef], Target: ids[edge.TargetRef],
					Label: edge.Label, Condition: edge.Condition, EdgeType: edge.EdgeType,
					PathStrategy: edge.PathStrategy, Description: edge.Description,
				})
			}
			definition := sharedrpa.WorkflowDefinition{
				SchemaVersion: template.SchemaVersion, Nodes: nodes, Edges: edges,
				Variables: cloneTemplateStringMap(template.Variables), Settings: cloneTemplateStringMap(template.Settings),
			}
			report, err := ValidateDefinition(ValidationContext{AllowedReservedVariableDefinitions: map[string]bool{"__dataColumns": true}}, definition)
			if err != nil {
				t.Fatal(err)
			}
			if !report.ApplyEnabled {
				t.Fatalf("canonical template rejected: %+v", report.Findings)
			}
		})
	}
}

func cloneTemplateStringMap(values map[string]string) map[string]string {
	result := make(map[string]string, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}

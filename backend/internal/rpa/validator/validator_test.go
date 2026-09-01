package validator

import (
	"fmt"
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

func TestValidateCatalogFields(t *testing.T) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	delay := catalogNodeByType(t, catalog, "delay")
	valid := graphDefinition(
		[]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), {ID: "delay-1", Type: "delay", Label: "Delay", Config: cloneConfig(delay.LegacyDefaultConfig)}},
		[]sharedrpa.WorkflowEdge{graphEdge("start", "trigger", "delay-1", "normal")},
	)
	report, err := ValidateDefinition(ValidationContext{Catalog: &catalog}, valid)
	if err != nil {
		t.Fatal(err)
	}
	if !report.ApplyEnabled || len(report.Findings) != 0 {
		t.Fatalf("valid catalog config rejected: %+v", report.Findings)
	}
	for _, nodeType := range []string{"export-data", "while-loop"} {
		catalogNode := catalogNodeByType(t, catalog, nodeType)
		findings := validateNodeConfig(sharedrpa.WorkflowNode{ID: nodeType, Type: nodeType, Config: cloneConfig(catalogNode.LegacyDefaultConfig)}, catalogNode)
		if len(findings) != 0 {
			t.Fatalf("canonical %s defaults rejected: %+v", nodeType, findings)
		}
	}

	tests := []struct {
		name string
		node sharedrpa.WorkflowNode
		code string
	}{
		{name: "unknown node", node: sharedrpa.WorkflowNode{ID: "unknown", Type: "missing", Config: map[string]any{}}, code: "unknown_node"},
		{name: "compat alias rejected", node: sharedrpa.WorkflowNode{ID: "alias", Type: "go-forward", Config: map[string]any{}}, code: "unknown_node"},
		{name: "AI ineligible", node: sharedrpa.WorkflowNode{ID: "cookie", Type: "cookie", Config: cloneConfig(catalogNodeByType(t, catalog, "cookie").DefaultConfig)}, code: "ai_ineligible_node"},
		{name: "unknown field", node: sharedrpa.WorkflowNode{ID: "delay", Type: "delay", Config: map[string]any{"time": 1, "opaque": true}}, code: "unknown_config_field"},
		{name: "invalid type", node: sharedrpa.WorkflowNode{ID: "delay", Type: "delay", Config: map[string]any{"time": "100"}}, code: "invalid_config_type"},
		{name: "invalid option", node: sharedrpa.WorkflowNode{ID: "click", Type: "event-click", Config: map[string]any{"clickMode": "unknown"}}, code: "invalid_config_value"},
		{name: "required field", node: sharedrpa.WorkflowNode{ID: "execute-workflow", Type: "execute-workflow", Config: map[string]any{}}, code: "required_config_field"},
		{name: "invalid structured JSON", node: sharedrpa.WorkflowNode{ID: "get-text", Type: "get-text", Config: map[string]any{"listCapture": "not-an-object"}}, code: "invalid_config_value"},
		{name: "invalid dynamic budget", node: sharedrpa.WorkflowNode{ID: "get-text", Type: "get-text", Config: map[string]any{"dynamicCapture": map[string]any{"maxCombinations": map[string]any{"invalid": true}}}}, code: "invalid_config_value"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			report, err := ValidateDefinition(ValidationContext{Catalog: &catalog}, definitionWithNode(test.node))
			if err != nil {
				t.Fatal(err)
			}
			if !hasFindingCode(report, test.code) {
				t.Fatalf("findings = %+v; want code %q", report.Findings, test.code)
			}
		})
	}
}

func TestValidationReportsRemainBounded(t *testing.T) {
	findings := make([]sharedrpa.ValidationFinding, 1100)
	for index := range findings {
		findings[index] = finding("test_finding", "error", fmt.Sprintf("finding-%04d", index))
	}
	report := reportFromFindings(findings)
	if len(report.Findings) != 1024 || len(report.BlockingReasons) != 256 || !hasFindingCode(report, "findings_truncated") {
		t.Fatalf("report limits not enforced: findings=%d reasons=%d", len(report.Findings), len(report.BlockingReasons))
	}
	if err := validateContractSchema("validation-report.v1.schema.json", report); err != nil {
		t.Fatal(err)
	}
}

func TestOversizedDefinitionStopsAfterLimitFinding(t *testing.T) {
	definition := largeChainDefinition(501)
	report, err := ValidateDefinition(ValidationContext{}, definition)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Findings) != 1 || report.Findings[0].Code != "definition_limits_exceeded" {
		t.Fatalf("oversized definition continued validation: %+v", report.Findings)
	}
}

func TestValidateAllEligibleAIDefaults(t *testing.T) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, catalogNode := range catalog.Nodes {
		if !catalogNode.AI.Eligible {
			continue
		}
		findings := validateNodeConfig(sharedrpa.WorkflowNode{ID: catalogNode.Type, Type: catalogNode.Type, Config: cloneConfig(catalogNode.AIDefaultConfig)}, catalogNode)
		for _, finding := range findings {
			if finding.Code != "required_config_field" {
				t.Fatalf("AI default for %q is invalid: %+v", catalogNode.Type, findings)
			}
		}
		for _, assignment := range catalogNode.SelectorAssignments {
			if assignment.AIWritable != nil && !*assignment.AIWritable {
				continue
			}
			for _, path := range selectorContractPaths(assignment, catalogNode.AIDefaultConfig) {
				if value, present := valueAtConfigPath(catalogNode.AIDefaultConfig, path); present && nonEmptyJSONValue(value) {
					t.Fatalf("AI default for %q contains raw selector at %q", catalogNode.Type, path)
				}
			}
		}
	}
}

func definitionWithNode(node sharedrpa.WorkflowNode) sharedrpa.WorkflowDefinition {
	return sharedrpa.WorkflowDefinition{
		SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{node}, Edges: []sharedrpa.WorkflowEdge{},
		Variables: map[string]string{}, Settings: map[string]string{},
	}
}

func catalogNodeByType(t *testing.T, catalog sharedrpa.NodeCatalog, nodeType string) sharedrpa.CatalogNode {
	t.Helper()
	for _, node := range catalog.Nodes {
		if node.Type == nodeType {
			return node
		}
	}
	t.Fatalf("catalog node %q not found", nodeType)
	return sharedrpa.CatalogNode{}
}

func cloneConfig(value map[string]any) map[string]any {
	result := make(map[string]any, len(value))
	for key, item := range value {
		result[key] = item
	}
	return result
}

func hasFindingCode(report sharedrpa.ValidationReport, code string) bool {
	for _, item := range report.Findings {
		if item.Code == code {
			return true
		}
	}
	return false
}

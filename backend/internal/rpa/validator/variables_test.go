package validator

import (
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

func TestValidateVariablesAndEligibility(t *testing.T) {
	valid := graphDefinition(
		[]sharedrpa.WorkflowNode{
			graphNode("trigger", "trigger", nil),
			graphNode("delay", "delay", map[string]any{"time": 1, "description": "{{variables.email}} / {{variables.__table}}"}),
		},
		[]sharedrpa.WorkflowEdge{graphEdge("start", "trigger", "delay", "normal")},
	)
	valid.Variables["email"] = "user@example.com"
	assertNoVariableFinding(t, valid)

	undefined := valid
	undefined.Nodes = append([]sharedrpa.WorkflowNode(nil), valid.Nodes...)
	undefined.Nodes[1].Config = map[string]any{"time": 1, "description": "{{variables.missing}}"}
	assertVariableFinding(t, undefined, "undefined_variable")

	unknownReserved := valid
	unknownReserved.Nodes = append([]sharedrpa.WorkflowNode(nil), valid.Nodes...)
	unknownReserved.Nodes[1].Config = map[string]any{"time": 1, "description": "{{variables.__unknown}}"}
	assertVariableFinding(t, unknownReserved, "unknown_reserved_variable")

	reservedDefinition := valid
	reservedDefinition.Variables = map[string]string{"__table": "forbidden"}
	assertVariableFinding(t, reservedDefinition, "reserved_variable_definition")

	produced := graphDefinition(
		[]sharedrpa.WorkflowNode{
			graphNode("trigger", "trigger", nil),
			graphNode("random", "random-generator", map[string]any{"variableName": "generated"}),
			graphNode("delay", "delay", map[string]any{"time": 1, "description": "{{variables.generated}}"}),
		},
		[]sharedrpa.WorkflowEdge{graphEdge("one", "trigger", "random", "normal"), graphEdge("two", "random", "delay", "normal")},
	)
	assertNoVariableFinding(t, produced)

	reservedOutput := produced
	reservedOutput.Nodes = append([]sharedrpa.WorkflowNode(nil), produced.Nodes...)
	reservedOutput.Nodes[1].Config = map[string]any{"variableName": "__credentials"}
	assertVariableFinding(t, reservedOutput, "reserved_variable_output")
	nestedReserved := graphDefinition(
		[]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), graphNode("forms", "forms", map[string]any{"formFields": []any{map[string]any{"variableName": "__table"}}})},
		[]sharedrpa.WorkflowEdge{graphEdge("start", "trigger", "forms", "normal")},
	)
	assertVariableFinding(t, nestedReserved, "reserved_variable_output")
	loopReserved := graphDefinition(
		[]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), graphNode("loop", "loop-data", map[string]any{"loopId": "__credentials"}), graphNode("exit", "delay", nil)},
		[]sharedrpa.WorkflowEdge{graphEdge("start", "trigger", "loop", "normal"), graphEdge("body", "loop", "loop", "condition-true"), graphEdge("exit", "loop", "exit", "condition-false")},
	)
	assertVariableFinding(t, loopReserved, "reserved_variable_output")
	insertReserved := graphDefinition(
		[]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), graphNode("insert", "insert-data", map[string]any{"dataList": []any{map[string]any{"type": "variable", "name": "__credentials", "value": "x"}}})},
		[]sharedrpa.WorkflowEdge{graphEdge("start", "trigger", "insert", "normal")},
	)
	assertVariableFinding(t, insertReserved, "reserved_variable_output")
}

func TestValidateTextSplitArrayReferences(t *testing.T) {
	definition := graphDefinition(
		[]sharedrpa.WorkflowNode{
			graphNode("trigger", "trigger", nil),
			graphNode("split", "text-split", map[string]any{"text": "01234567", "variableName": "codeDigits"}),
			graphNode("delay", "text-split", map[string]any{"text": "{{variables.codeDigits.0}} / {{variables.codeDigits.length}}", "variableName": "again"}),
		},
		[]sharedrpa.WorkflowEdge{graphEdge("a", "trigger", "split", "normal"), graphEdge("b", "split", "delay", "normal")},
	)
	report, err := ValidateDefinition(ValidationContext{}, definition)
	if err != nil || !report.ApplyEnabled {
		t.Fatalf("split workflow failed validation: %v, %+v", err, report)
	}
}

func assertNoVariableFinding(t *testing.T, definition sharedrpa.WorkflowDefinition) {
	t.Helper()
	report, err := ValidateDefinition(ValidationContext{}, definition)
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"reserved_variable_definition", "reserved_variable_output", "unknown_reserved_variable", "undefined_variable"} {
		if hasFindingCode(report, code) {
			t.Fatalf("unexpected %s finding: %+v", code, report.Findings)
		}
	}
}

func assertVariableFinding(t *testing.T, definition sharedrpa.WorkflowDefinition, code string) {
	t.Helper()
	report, err := ValidateDefinition(ValidationContext{}, definition)
	if err != nil {
		t.Fatal(err)
	}
	if !hasFindingCode(report, code) {
		t.Fatalf("findings = %+v; want %q", report.Findings, code)
	}
}

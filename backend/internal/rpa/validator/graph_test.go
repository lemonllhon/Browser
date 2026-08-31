package validator

import (
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

func TestValidateGraphReachability(t *testing.T) {
	valid := graphDefinition(
		[]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), graphNode("delay", "delay", map[string]any{"time": 1})},
		[]sharedrpa.WorkflowEdge{graphEdge("start", "trigger", "delay", "normal")},
	)
	assertNoGraphFinding(t, valid)

	tests := []struct {
		name       string
		definition sharedrpa.WorkflowDefinition
		code       string
	}{
		{name: "duplicate node", definition: graphDefinition([]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), graphNode("trigger", "delay", nil)}, nil), code: "duplicate_node_id"},
		{name: "dangling edge", definition: graphDefinition([]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil)}, []sharedrpa.WorkflowEdge{graphEdge("bad", "trigger", "missing", "normal")}), code: "dangling_edge"},
		{name: "unreachable", definition: graphDefinition([]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), graphNode("orphan", "delay", nil)}, nil), code: "unreachable_node"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) { assertGraphFinding(t, test.definition, test.code) })
	}
}

func TestValidateBranches(t *testing.T) {
	conditions := graphNode("conditions", "conditions", nil)
	valid := graphDefinition(
		[]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), conditions, graphNode("yes", "delay", nil), graphNode("no", "delay", nil)},
		[]sharedrpa.WorkflowEdge{
			graphEdge("start", "trigger", "conditions", "normal"),
			graphEdge("yes", "conditions", "yes", "condition-true"),
			graphEdge("no", "conditions", "no", "condition-false"),
		},
	)
	assertNoGraphFinding(t, valid)

	missingFalse := valid
	missingFalse.Edges = missingFalse.Edges[:2]
	assertGraphFinding(t, missingFalse, "missing_output_port")

	click := graphDefinition(
		[]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), graphNode("click", "event-click", map[string]any{"clickMode": "single"}), graphNode("next", "delay", nil)},
		[]sharedrpa.WorkflowEdge{graphEdge("start", "trigger", "click", "normal"), graphEdge("next", "click", "next", "normal")},
	)
	assertNoGraphFinding(t, click)
	click.Nodes[1].Config["clickMode"] = "loop-targets"
	assertGraphFinding(t, click, "missing_output_port")
}

func TestValidateLoops(t *testing.T) {
	valid := validLoopDefinition()
	assertNoGraphFinding(t, valid)

	missingExit := valid
	missingExit.Edges = missingExit.Edges[:3]
	assertGraphFinding(t, missingExit, "missing_loop_exit")

	externalBodyEntry := valid
	externalBodyEntry.Edges[0] = graphEdge("bad-entry", "trigger", "body", "normal")
	assertGraphFinding(t, externalBodyEntry, "invalid_loop_entry")

	twoControllers := graphDefinition(
		[]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), graphNode("repeat", "repeat-task", nil), graphNode("while", "while-loop", nil), graphNode("exit", "delay", nil)},
		[]sharedrpa.WorkflowEdge{
			graphEdge("start", "trigger", "repeat", "normal"),
			graphEdge("to-while", "repeat", "while", "condition-true"),
			graphEdge("to-repeat", "while", "repeat", "condition-true"),
			graphEdge("repeat-exit", "repeat", "exit", "condition-false"),
			graphEdge("while-exit", "while", "exit", "condition-false"),
		},
	)
	assertGraphFinding(t, twoControllers, "invalid_loop_controller")
}

func validLoopDefinition() sharedrpa.WorkflowDefinition {
	return graphDefinition(
		[]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), graphNode("repeat", "repeat-task", nil), graphNode("body", "delay", nil), graphNode("exit", "delay", nil)},
		[]sharedrpa.WorkflowEdge{
			graphEdge("start", "trigger", "repeat", "normal"),
			graphEdge("body", "repeat", "body", "condition-true"),
			graphEdge("back", "body", "repeat", "normal"),
			graphEdge("exit", "repeat", "exit", "condition-false"),
		},
	)
}

func graphDefinition(nodes []sharedrpa.WorkflowNode, edges []sharedrpa.WorkflowEdge) sharedrpa.WorkflowDefinition {
	if edges == nil {
		edges = []sharedrpa.WorkflowEdge{}
	}
	return sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: nodes, Edges: edges, Variables: map[string]string{}, Settings: map[string]string{}}
}

func graphNode(id, nodeType string, config map[string]any) sharedrpa.WorkflowNode {
	if config == nil {
		config = map[string]any{}
	}
	return sharedrpa.WorkflowNode{ID: id, Type: nodeType, Label: id, Config: config}
}

func graphEdge(id, source, target, edgeType string) sharedrpa.WorkflowEdge {
	return sharedrpa.WorkflowEdge{ID: id, Source: source, Target: target, EdgeType: edgeType, PathStrategy: "bezier"}
}

func assertNoGraphFinding(t *testing.T, definition sharedrpa.WorkflowDefinition) {
	t.Helper()
	report, err := ValidateDefinition(ValidationContext{}, definition)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range report.Findings {
		if item.Code == "duplicate_node_id" || item.Code == "dangling_edge" || item.Code == "unreachable_node" || item.Code == "missing_output_port" || item.Code == "output_port_cardinality" || item.Code == "inactive_output_port" || item.Code == "invalid_loop_controller" || item.Code == "invalid_loop_entry" || item.Code == "invalid_loop_back_edge" || item.Code == "missing_loop_exit" {
			t.Fatalf("unexpected graph finding: %+v", item)
		}
	}
}

func assertGraphFinding(t *testing.T, definition sharedrpa.WorkflowDefinition, code string) {
	t.Helper()
	report, err := ValidateDefinition(ValidationContext{}, definition)
	if err != nil {
		t.Fatal(err)
	}
	if !hasFindingCode(report, code) {
		t.Fatalf("findings = %+v; want %q", report.Findings, code)
	}
}

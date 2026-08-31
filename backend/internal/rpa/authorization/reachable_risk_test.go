package authorization

import (
	"reflect"
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

func TestReachableRiskProjectionRespectsStartAndSingleNodeScope(t *testing.T) {
	definition := sharedrpa.WorkflowDefinition{
		SchemaVersion: 1,
		Nodes: []sharedrpa.WorkflowNode{
			{ID: "trigger", Type: "trigger", Config: map[string]any{}},
			{ID: "first", Type: "delay", Config: map[string]any{}},
			{ID: "second", Type: "notification", Config: map[string]any{}},
			{ID: "unreachable", Type: "notification", Config: map[string]any{}},
		},
		Edges:     []sharedrpa.WorkflowEdge{{Source: "trigger", Target: "first"}, {Source: "first", Target: "second"}},
		Variables: map[string]string{}, Settings: map[string]string{},
	}
	projection, err := projectReachable("workflow", "root", definition, InteractiveRunFromNode, "first")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(projection.NodeIDs, []string{"first", "second"}) {
		t.Fatalf("from-node projection = %v", projection.NodeIDs)
	}
	single, err := projectReachable("workflow", "root", definition, InteractiveRunSingleNode, "first")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(single.NodeIDs, []string{"first"}) {
		t.Fatalf("single-node projection = %v", single.NodeIDs)
	}
}

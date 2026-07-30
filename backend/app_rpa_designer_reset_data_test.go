package backend

import "testing"

func TestRpaDesignerEntryResetNodeIDRequiresTriggerOnlyNormalSuccessor(t *testing.T) {
	definition := rpaDesignerWorkflowDefinition{
		Nodes: []rpaDesignerWorkflowNode{
			{ID: "trigger-1", Type: "trigger"},
			{ID: "reset-1", Type: "reset-browser-data"},
			{ID: "tab-1", Type: "new-tab"},
		},
		Edges: []rpaDesignerWorkflowEdge{
			{Source: "trigger-1", Target: "reset-1", EdgeType: "normal"},
			{Source: "reset-1", Target: "tab-1", EdgeType: "normal"},
		},
	}
	if got := rpaDesignerEntryResetNodeID(definition); got != "reset-1" {
		t.Fatalf("expected entry reset node, got %q", got)
	}

	definition.Edges = append(definition.Edges, rpaDesignerWorkflowEdge{Source: "trigger-1", Target: "tab-1", EdgeType: "normal"})
	if got := rpaDesignerEntryResetNodeID(definition); got != "" {
		t.Fatalf("expected branched trigger to disable preflight reset, got %q", got)
	}

	definition.Edges = definition.Edges[:2]
	definition.Edges[0].EdgeType = "condition-true"
	if got := rpaDesignerEntryResetNodeID(definition); got != "" {
		t.Fatalf("expected non-normal trigger edge to disable preflight reset, got %q", got)
	}
}

func TestRpaDesignerDeleteDataClearAllPreservesNoPersistentAccountPoolMutation(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"name":    "value",
			"__table": []map[string]interface{}{{"name": "value"}},
		},
		LastOutput: map[string]interface{}{},
	}

	output, err := rpaDesignerRunDeleteData(map[string]any{"clearAllData": true}, runCtx)
	if err != nil {
		t.Fatalf("clear all data failed: %v", err)
	}
	if _, ok := runCtx.Variables["name"]; ok {
		t.Fatal("expected user variable to be removed")
	}
	if rows := len(rpaDesignerRunTable(runCtx)); rows != 0 {
		t.Fatalf("expected table to be empty, got %d rows", rows)
	}
	if stringFromAny(output["operation"]) == "delete-account-pool" {
		t.Fatal("delete data must never delete the email account pool")
	}
}

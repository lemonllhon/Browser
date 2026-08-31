package backend

import (
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

func TestRepairGenerationUsesRealFailedStepAndOneHopNeighbors(t *testing.T) {
	run := &RpaDesignerRunResult{Status: "failed", Steps: []RpaDesignerStepLog{
		{StepID: "success", NodeID: "start", Status: "success"},
		{StepID: "failed", NodeID: "target", Status: "failed"},
	}}
	step, ok := failedRepairStep(run, "failed")
	if !ok || step.NodeID != "target" {
		t.Fatalf("step=%+v ok=%t", step, ok)
	}
	definition := sharedrpa.WorkflowDefinition{
		SchemaVersion: 1,
		Nodes:         []sharedrpa.WorkflowNode{{ID: "start"}, {ID: "target"}, {ID: "next"}, {ID: "other"}},
		Edges: []sharedrpa.WorkflowEdge{
			{ID: "a", Source: "start", Target: "target"},
			{ID: "b", Source: "target", Target: "next"},
			{ID: "c", Source: "other", Target: "next"},
		},
	}
	neighbors := repairNeighborNodeIDs(definition, "target")
	if len(neighbors) != 2 || neighbors[0] != "next" || neighbors[1] != "start" {
		t.Fatalf("neighbors=%v", neighbors)
	}
}

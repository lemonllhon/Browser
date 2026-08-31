package repair

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRepairEvidenceExcludesRuntimeSelectorsAndPrivateState(t *testing.T) {
	evidence, err := BuildSanitizedEvidence(FailedStepInput{
		RunID: "run", StepID: "step", NodeID: "node", NodeType: "event-click", ErrorCode: "selector_missing",
		Input: map[string]any{
			"config":    map[string]any{"selector": "#raw-selector-canary", "selectorBinding": map[string]any{"selected": "#raw-selector-canary"}},
			"variables": map[string]any{"token": "private-variable-canary"},
		},
		Output: map[string]any{"selectorRepair": map[string]any{"selector": "#repair-selector-canary"}, "status": "failed"},
	}, CategorySelectorMissing, FailureChainID("run", "step"))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(evidence)
	if err != nil {
		t.Fatal(err)
	}
	for _, canary := range []string{"raw-selector-canary", "repair-selector-canary", "private-variable-canary"} {
		if strings.Contains(string(encoded), canary) {
			t.Fatalf("repair evidence retained private canary %q", canary)
		}
	}
	if evidence.RedactionCount < 3 {
		t.Fatalf("redaction count = %d", evidence.RedactionCount)
	}
}

func TestRepairFailureClassificationDoesNotInferSelectorFailureFromNodeShape(t *testing.T) {
	category := ClassifyFailure(FailedStepInput{NodeType: "event-click", ErrorMessage: "opaque runtime failure"}, true)
	if category != CategoryRuntime {
		t.Fatalf("category = %s", category)
	}
}

func TestRepairGraphProjectionDoesNotExposeNativeSelectorValues(t *testing.T) {
	definition := repairTestDefinition()
	definition.Nodes[1].Config["selector"] = "#native-selector-canary"
	scope := RepairScope{AllowedNodeIDs: []string{"delay"}, WritablePaths: map[string][]string{"delay": {"/config/time", "/config/selector"}}}
	encoded, err := json.Marshal(repairGraphProjection(definition, scope))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "native-selector-canary") {
		t.Fatal("repair graph exposed native selector")
	}
	if !strings.Contains(string(encoded), "/config/time") {
		t.Fatal("repair graph removed safe writable value")
	}
}

package validator

import (
	"fmt"
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

func TestValidatePatchAtomicity(t *testing.T) {
	base := patchBaseDefinition()
	baseHash, _ := sharedrpa.DefinitionHash(base)
	delayHash, _ := sharedrpa.NodeHash(base.Nodes[1])
	absentHash, _ := sharedrpa.ValueHash(nil, false)
	patch := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.UpdateNodeOperation{OperationBase: opBase("update", "updateNode"), NodeID: "delay", ExpectedNodeHash: delayHash, Set: map[string]any{"/config/time": 2}, Unset: []string{}},
		sharedrpa.AddNodeOperation{OperationBase: opBase("add", "addNode"), ClientRef: "new-delay", NodeType: "delay", Label: "New Delay", Config: map[string]any{"time": 3}, X: 500, Y: 100},
		sharedrpa.AddEdgeOperation{OperationBase: opBase("edge", "addEdge"), ClientRef: "new-edge", SourceRef: "delay", TargetRef: "new-delay", EdgeType: "normal", PathStrategy: "bezier"},
		sharedrpa.SetVariableOperation{OperationBase: opBase("set", "setVariable"), Name: "temporary", ExpectedValueHash: absentHash, Value: "value"},
		sharedrpa.RemoveVariableOperation{OperationBase: opBase("remove", "removeVariable"), Name: "temporary", ExpectedValueHash: absentHash},
	})
	evaluation, err := ValidatePatch(ValidationContext{}, base, patch)
	if err != nil {
		t.Fatal(err)
	}
	if !evaluation.Report.ApplyEnabled {
		t.Fatalf("valid patch rejected: %+v", evaluation.Report.Findings)
	}
	if evaluation.IDMap["new-delay"] == "" || evaluation.IDMap["new-edge"] == "" {
		t.Fatalf("ID map incomplete: %+v", evaluation.IDMap)
	}
	if len(evaluation.Definition.Nodes) != 3 || len(evaluation.Definition.Edges) != 2 {
		t.Fatalf("unexpected patched graph size")
	}
	if _, exists := evaluation.Definition.Variables["temporary"]; exists {
		t.Fatal("declared operation order was not preserved")
	}
	if base.Nodes[1].Config["time"] != 1 || len(base.Nodes) != 2 {
		t.Fatal("base definition was mutated")
	}

	stale := patch
	stale.Operations = append([]sharedrpa.PatchOperation(nil), patch.Operations...)
	stale.Operations[0] = sharedrpa.UpdateNodeOperation{OperationBase: opBase("update", "updateNode"), NodeID: "delay", ExpectedNodeHash: "stale", Set: map[string]any{"/config/time": 9}, Unset: []string{}}
	staleEvaluation, err := ValidatePatch(ValidationContext{}, base, stale)
	if err != nil {
		t.Fatal(err)
	}
	if !hasFindingCode(staleEvaluation.Report, "node_hash_mismatch") {
		t.Fatalf("stale precondition accepted: %+v", staleEvaluation.Report.Findings)
	}
	if fmt.Sprint(staleEvaluation.Definition.Nodes[1].Config["time"]) != "1" {
		t.Fatal("invalid patch produced a partial definition")
	}
}

func TestValidatePatchHashes(t *testing.T) {
	base := patchBaseDefinition()
	baseHash, _ := sharedrpa.DefinitionHash(base)
	baseExecutionHash, _ := sharedrpa.ExecutionHash(base)
	move := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.MoveNodeOperation{OperationBase: opBase("move", "moveNode"), NodeID: "delay", ExpectedX: 300, ExpectedY: 100, X: 700, Y: 300},
	})
	moved, err := ValidatePatch(ValidationContext{}, base, move)
	if err != nil {
		t.Fatal(err)
	}
	if !moved.Report.ApplyEnabled {
		t.Fatalf("move patch rejected: %+v", moved.Report.Findings)
	}
	if moved.DefinitionHash == baseHash {
		t.Fatal("layout move did not change definition hash")
	}
	if moved.ExecutionHash != baseExecutionHash {
		t.Fatal("layout move changed execution hash")
	}

	delayHash, _ := sharedrpa.NodeHash(base.Nodes[1])
	semantic := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.UpdateNodeOperation{OperationBase: opBase("update", "updateNode"), NodeID: "delay", ExpectedNodeHash: delayHash, Set: map[string]any{"/config/time": 99}, Unset: []string{}},
	})
	updated, err := ValidatePatch(ValidationContext{}, base, semantic)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.Report.ApplyEnabled {
		t.Fatalf("semantic patch rejected: %+v", updated.Report.Findings)
	}
	if updated.ExecutionHash == baseExecutionHash {
		t.Fatal("semantic patch did not change execution hash")
	}
}

func TestOptionalElementTargetsMatchDesignerModes(t *testing.T) {
	base := patchBaseDefinition()
	baseHash, _ := sharedrpa.DefinitionHash(base)
	for _, tc := range []struct {
		name, nodeType, boundRole, wantError string
		config                               map[string]any
	}{
		{"key in focused element", "press-key", "", "", map[string]any{"keys": "Enter"}},
		{"key on observed element", "press-key", "key-target", "", map[string]any{"keys": "Enter"}},
		{"main frame", "switch-to", "", "", map[string]any{"windowType": "main-window"}},
		{"observed iframe", "switch-to", "frame-target", "", map[string]any{"windowType": "iframe"}},
		{"iframe needs selector", "switch-to", "", "required_config_field", map[string]any{"windowType": "iframe"}},
		{"raw optional target", "press-key", "", "raw_selector_not_allowed", map[string]any{"keys": "Enter", "selector": "#guessed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			patch := validPatch(baseHash, []sharedrpa.PatchOperation{
				sharedrpa.AddNodeOperation{OperationBase: opBase("add", "addNode"), ClientRef: "new", NodeType: tc.nodeType, Label: "Action", Config: tc.config},
				sharedrpa.AddEdgeOperation{OperationBase: opBase("edge", "addEdge"), ClientRef: "to-new", SourceRef: "delay", TargetRef: "new", EdgeType: "normal", PathStrategy: "bezier"},
			})
			ctx := ValidationContext{}
			if tc.boundRole != "" {
				patch.ElementAssignments = []sharedrpa.ElementAssignment{{OperationID: "add", ClientRef: "new", ConfigPath: "/config/selector", Role: tc.boundRole, ElementRef: "observed"}}
				patch.ReferencedElementRefs = []string{"observed"}
				ctx.AssignmentResolver = func(candidate sharedrpa.WorkflowDefinition, _ sharedrpa.WorkflowPatch, refs map[string]string) ([]AssignmentResolution, error) {
					config := deepCloneMap(candidate.Nodes[2].Config)
					config["selector"] = "#from-observation"
					return []AssignmentResolution{{NodeID: refs["new"], Config: config}}, nil
				}
			}
			result, err := ValidatePatch(ctx, base, patch)
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantError != "" {
				if result.Report.ApplyEnabled || !hasFindingCode(result.Report, tc.wantError) {
					t.Fatalf("wanted %s, got %+v", tc.wantError, result.Report)
				}
			} else if !result.Report.ApplyEnabled || (tc.boundRole != "" && result.Definition.Nodes[2].Config["selector"] != "#from-observation") {
				t.Fatalf("unexpected evaluation: %+v", result)
			}
		})
	}
}

func TestSevenPowerfulNodesAllowAIOperationMatrix(t *testing.T) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	configs := map[string]map[string]any{
		"email":             {"mode": "generate", "provider": "outlook-pool"},
		"cookie":            {"type": "get", "name": "session"},
		"reset-browser-data": {"description": "reset before test"},
		"javascript-code":   {"code": "automaNextBlock()"},
		"create-element":    {"html": "<div>Ready</div>", "insertAt": "after"},
		"blocks-group":      {"name": "AI group", "blocks": []any{}},
		"block-package":     {"name": "AI package", "packageId": "package-1"},
	}
	for nodeType, config := range configs {
		t.Run(nodeType, func(t *testing.T) {
			base := graphDefinition(
				[]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), graphNode("target", nodeType, config)},
				[]sharedrpa.WorkflowEdge{graphEdge("edge", "trigger", "target", "normal")},
			)
			nodes := map[string]sharedrpa.WorkflowNode{"trigger": base.Nodes[0], "target": base.Nodes[1]}
			edges := map[string]sharedrpa.WorkflowEdge{"edge": base.Edges[0]}
			addFindings := validateOperationPrecondition(sharedrpa.AddNodeOperation{OperationBase: opBase("add", "addNode"), ClientRef: "new", NodeType: nodeType, Config: config}, base, nodes, edges, catalog, map[string]string{}, map[string]string{})
			if hasFindingCode(reportFromFindings(addFindings), "ai_ineligible_node") {
				t.Fatalf("addNode remained AI-ineligible: %+v", addFindings)
			}
			target := nodes["target"]
			targetHash := mustNodeHash(t, target)
			for _, operation := range []sharedrpa.PatchOperation{
				sharedrpa.UpdateNodeOperation{OperationBase: opBase("update", "updateNode"), NodeID: "target", ExpectedNodeHash: targetHash, Set: map[string]any{"/label": "Updated"}},
				sharedrpa.MoveNodeOperation{OperationBase: opBase("move", "moveNode"), NodeID: "target", ExpectedX: target.X, ExpectedY: target.Y, X: target.X + 1, Y: target.Y + 1},
				sharedrpa.RemoveNodeOperation{OperationBase: opBase("remove", "removeNode"), NodeID: "target", ExpectedNodeHash: targetHash, IncidentEdgeIDs: []string{"edge"}},
			} {
				findings := validateOperationPrecondition(operation, base, nodes, edges, catalog, map[string]string{}, map[string]string{})
				if hasFindingCode(reportFromFindings(findings), "ai_ineligible_node_operation") {
					t.Fatalf("%s remained AI-ineligible: %+v", operation.OperationKind(), findings)
				}
			}
			edgeHash, _ := sharedrpa.EdgeHash(base.Edges[0])
			for _, operation := range []sharedrpa.PatchOperation{
				sharedrpa.UpdateEdgeOperation{OperationBase: opBase("edge-update", "updateEdge"), EdgeID: "edge", ExpectedEdgeHash: edgeHash, Set: map[string]any{"label": "next"}},
				sharedrpa.RemoveEdgeOperation{OperationBase: opBase("edge-remove", "removeEdge"), EdgeID: "edge", ExpectedEdgeHash: edgeHash},
			} {
				findings := validateOperationPrecondition(operation, base, nodes, edges, catalog, map[string]string{}, map[string]string{})
				if hasFindingCode(reportFromFindings(findings), "ai_ineligible_edge_operation") {
					t.Fatalf("%s remained AI-ineligible: %+v", operation.OperationKind(), findings)
				}
			}
		})
	}
}

func TestValidatePatchPreservesUntouchedManualNodes(t *testing.T) {
	base := graphDefinition(
		[]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), graphNode("cookie", "cookie", map[string]any{"type": "get"})},
		[]sharedrpa.WorkflowEdge{graphEdge("start", "trigger", "cookie", "normal")},
	)
	baseHash, _ := sharedrpa.DefinitionHash(base)
	patch := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.MoveNodeOperation{OperationBase: opBase("move", "moveNode"), NodeID: "trigger", ExpectedX: 0, ExpectedY: 0, X: 20, Y: 30},
	})
	evaluation, err := ValidatePatch(ValidationContext{}, base, patch)
	if err != nil || !evaluation.Report.ApplyEnabled {
		t.Fatalf("untouched manual node blocked unrelated patch: %+v %v", evaluation.Report.Findings, err)
	}
	cookieHash, _ := sharedrpa.NodeHash(base.Nodes[1])
	touched := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.UpdateNodeOperation{OperationBase: opBase("touch", "updateNode"), NodeID: "cookie", ExpectedNodeHash: cookieHash, Set: map[string]any{"/config/value": "literal-secret"}, Unset: []string{}},
	})
	blocked, err := ValidatePatch(ValidationContext{}, base, touched)
	if err != nil {
		t.Fatal(err)
	}
	if !hasFindingCode(blocked.Report, "config_path_not_writable") {
		t.Fatalf("sensitive cookie modification accepted: %+v", blocked.Report.Findings)
	}
	edgeHash, _ := sharedrpa.EdgeHash(base.Edges[0])
	edgeTouched := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.UpdateEdgeOperation{OperationBase: opBase("edge", "updateEdge"), EdgeID: "start", ExpectedEdgeHash: edgeHash, Set: map[string]any{"label": "changed"}},
	})
	edgeUpdated, err := ValidatePatch(ValidationContext{}, base, edgeTouched)
	if err != nil || !edgeUpdated.Report.ApplyEnabled {
		t.Fatalf("eligible node edge modification rejected: %+v %v", edgeUpdated.Report.Findings, err)
	}
}

func TestValidatePatchGrandfathersUnchangedLegacyFindings(t *testing.T) {
	base := patchBaseDefinition()
	base.Nodes = append(base.Nodes, graphNode("orphan", "delay", map[string]any{"time": 1}))
	base.Variables["__dataColumns"] = "[]"
	baseHash, _ := sharedrpa.DefinitionHash(base)
	patch := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.MoveNodeOperation{OperationBase: opBase("move", "moveNode"), NodeID: "delay", ExpectedX: 300, ExpectedY: 100, X: 320, Y: 100},
	})
	evaluation, err := ValidatePatch(ValidationContext{}, base, patch)
	if err != nil || !evaluation.Report.ApplyEnabled {
		t.Fatalf("unchanged legacy findings blocked patch: %+v %v", evaluation.Report.Findings, err)
	}
}

func TestValidatePatchPlacementFollowsCanvasSelection(t *testing.T) {
	base := patchBaseDefinition()
	baseHash, _ := sharedrpa.DefinitionHash(base)
	detached := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.AddNodeOperation{OperationBase: opBase("first", "addNode"), ClientRef: "first", NodeType: "delay", Label: "First", Config: map[string]any{"time": 1}, X: 600, Y: 300},
		sharedrpa.AddNodeOperation{OperationBase: opBase("second", "addNode"), ClientRef: "second", NodeType: "delay", Label: "Second", Config: map[string]any{"time": 1}, X: 900, Y: 300},
		sharedrpa.AddEdgeOperation{OperationBase: opBase("chain", "addEdge"), ClientRef: "chain", SourceRef: "first", TargetRef: "second", EdgeType: "normal", PathStrategy: "bezier"},
	})
	evaluation, err := ValidatePatch(ValidationContext{PatchPlacement: "detached"}, base, detached)
	if err != nil || !evaluation.Report.ApplyEnabled {
		t.Fatalf("detached segment rejected: %+v %v", evaluation.Report.Findings, err)
	}

	anchored := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.AddNodeOperation{OperationBase: opBase("new", "addNode"), ClientRef: "new", NodeType: "delay", Label: "New", Config: map[string]any{"time": 1}, X: 600, Y: 100},
		sharedrpa.AddEdgeOperation{OperationBase: opBase("attach", "addEdge"), ClientRef: "attach", SourceRef: "delay", TargetRef: "new", EdgeType: "normal", PathStrategy: "bezier"},
	})
	evaluation, err = ValidatePatch(ValidationContext{PatchPlacement: "after-selected", SelectedAnchorNodeIDs: []string{"delay"}}, base, anchored)
	if err != nil || !evaluation.Report.ApplyEnabled {
		t.Fatalf("selected anchor rejected: %+v %v", evaluation.Report.Findings, err)
	}

	blocked, err := ValidatePatch(ValidationContext{PatchPlacement: "detached"}, base, anchored)
	if err != nil || !hasFindingCode(blocked.Report, "detached_segment_connected") {
		t.Fatalf("detached segment attached to existing graph: %+v %v", blocked.Report.Findings, err)
	}
	for _, requested := range []sharedrpa.WorkflowPatch{anchored, detached} {
		result, err := ValidatePatch(ValidationContext{PatchPlacement: "auto"}, base, requested)
		if err != nil || !result.Report.ApplyEnabled {
			t.Fatalf("requested placement rejected: %+v %v", result.Report.Findings, err)
		}
	}

	split := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.AddNodeOperation{OperationBase: opBase("left", "addNode"), ClientRef: "left", NodeType: "delay", Label: "Left", Config: map[string]any{"time": 1}, X: 600, Y: 300},
		sharedrpa.AddNodeOperation{OperationBase: opBase("right", "addNode"), ClientRef: "right", NodeType: "delay", Label: "Right", Config: map[string]any{"time": 1}, X: 900, Y: 300},
	})
	blocked, err = ValidatePatch(ValidationContext{PatchPlacement: "detached"}, base, split)
	if err != nil || !hasFindingCode(blocked.Report, "invalid_detached_segment") {
		t.Fatalf("multiple detached segments accepted: %+v %v", blocked.Report.Findings, err)
	}
}

func TestValidatePatchRejectsPickerOwnedMetadata(t *testing.T) {
	base := patchBaseDefinition()
	baseHash, _ := sharedrpa.DefinitionHash(base)
	patch := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.AddNodeOperation{OperationBase: opBase("click", "addNode"), ClientRef: "click", NodeType: "event-click", Label: "Click", Config: map[string]any{
			"multiClicks": []any{map[string]any{"selector": "", "selectorAction": map[string]any{"requiresCoordinateClick": true, "clickPoint": map[string]any{"x": 10, "y": 20}}}},
		}},
	})
	evaluation, err := ValidatePatch(ValidationContext{}, base, patch)
	if err != nil {
		t.Fatal(err)
	}
	if !hasFindingCode(evaluation.Report, "picker_owned_config") {
		t.Fatalf("picker-owned coordinate metadata accepted: %+v", evaluation.Report.Findings)
	}
}

func TestValidatePatchRejectsAmbiguousBaseTargets(t *testing.T) {
	base := patchBaseDefinition()
	base.Nodes = append(base.Nodes, sharedrpa.WorkflowNode{ID: "delay", Type: "delay", Label: "Duplicate", X: 500, Y: 100, Config: map[string]any{"time": 2}})
	base.Edges = append(base.Edges, graphEdge("start", "trigger", "delay", "normal"))
	baseHash, _ := sharedrpa.DefinitionHash(base)
	patch := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.MoveNodeOperation{OperationBase: opBase("node", "moveNode"), NodeID: "delay", ExpectedX: 300, ExpectedY: 100, X: 320, Y: 100},
		sharedrpa.RemoveEdgeOperation{OperationBase: opBase("edge", "removeEdge"), EdgeID: "start", ExpectedEdgeHash: "irrelevant"},
	})
	evaluation, err := ValidatePatch(ValidationContext{}, base, patch)
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"ambiguous_node_target", "ambiguous_edge_target"} {
		if !hasFindingCode(evaluation.Report, code) {
			t.Fatalf("ambiguous target %q accepted: %+v", code, evaluation.Report.Findings)
		}
	}
}

func patchBaseDefinition() sharedrpa.WorkflowDefinition {
	return graphDefinition(
		[]sharedrpa.WorkflowNode{
			{ID: "trigger", Type: "trigger", Label: "Trigger", X: 50, Y: 100, Config: map[string]any{}},
			{ID: "delay", Type: "delay", Label: "Delay", X: 300, Y: 100, Config: map[string]any{"time": 1}},
		},
		[]sharedrpa.WorkflowEdge{graphEdge("start", "trigger", "delay", "normal")},
	)
}

func validPatch(baseHash string, operations []sharedrpa.PatchOperation) sharedrpa.WorkflowPatch {
	return sharedrpa.WorkflowPatch{
		SchemaVersion: 1, CatalogVersion: 1, PatchID: "patch-1", SessionID: "session-1",
		BaseDefinitionHash: baseHash, CatalogHash: sharedrpa.CatalogHash(), Operations: operations,
		ElementAssignments: []sharedrpa.ElementAssignment{}, ReferencedElementRefs: []string{}, UnresolvedRequirements: []string{},
		Rationale: "test", RiskSummary: sharedrpa.PatchRiskSummary{MinimumRisk: "low", Effects: []string{}},
		Provider: sharedrpa.PatchProvider{ProviderID: "provider", ModelID: "model", Protocol: "responses"}, GeneratedAt: "2026-08-30T00:00:00Z",
	}
}

func opBase(id, kind string) sharedrpa.OperationBase {
	return sharedrpa.OperationBase{OpID: id, Kind: kind}
}

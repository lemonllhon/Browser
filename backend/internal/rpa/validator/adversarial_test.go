package validator

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

func TestValidatePatchAdversarialAtomicity(t *testing.T) {
	base := patchBaseDefinition()
	baseHash, _ := sharedrpa.DefinitionHash(base)
	delayHash, _ := sharedrpa.NodeHash(base.Nodes[1])

	addThenRemove := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.AddEdgeOperation{OperationBase: opBase("add-edge", "addEdge"), ClientRef: "extra-edge", SourceRef: "delay", TargetRef: "trigger", EdgeType: "normal", PathStrategy: "bezier"},
		sharedrpa.RemoveNodeOperation{OperationBase: opBase("remove", "removeNode"), NodeID: "delay", ExpectedNodeHash: delayHash, IncidentEdgeIDs: []string{"start"}},
	})
	assertInvalidPatchKeepsBase(t, base, addThenRemove, "incident_edge_mismatch")

	removeThenUpdate := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.RemoveNodeOperation{OperationBase: opBase("remove", "removeNode"), NodeID: "delay", ExpectedNodeHash: delayHash, IncidentEdgeIDs: []string{"start"}},
		sharedrpa.UpdateNodeOperation{OperationBase: opBase("update", "updateNode"), NodeID: "delay", ExpectedNodeHash: delayHash, Set: map[string]any{"/config/time": 2}, Unset: []string{}},
	})
	assertInvalidPatchKeepsBase(t, base, removeThenUpdate, "operation_order_conflict")

	refCollision := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.AddNodeOperation{OperationBase: opBase("node", "addNode"), ClientRef: "same-ref", NodeType: "delay", Label: "Delay", Config: map[string]any{"time": 1}},
		sharedrpa.AddEdgeOperation{OperationBase: opBase("edge", "addEdge"), ClientRef: "same-ref", SourceRef: "trigger", TargetRef: "delay", EdgeType: "normal"},
	})
	assertInvalidPatchKeepsBase(t, base, refCollision, "duplicate_client_ref")

	existingIDRef := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.AddNodeOperation{OperationBase: opBase("node", "addNode"), ClientRef: "trigger", NodeType: "delay", Label: "Delay", Config: map[string]any{"time": 1}},
	})
	assertInvalidPatchKeepsBase(t, base, existingIDRef, "duplicate_client_ref")

	removeEntry := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.RemoveNodeOperation{OperationBase: opBase("remove-trigger", "removeNode"), NodeID: "trigger", ExpectedNodeHash: mustNodeHash(t, base.Nodes[0]), IncidentEdgeIDs: []string{"start"}},
	})
	assertInvalidPatchKeepsBase(t, base, removeEntry, "invalid_entry_count")
}

func TestValidatePatchGrounding(t *testing.T) {
	base := patchBaseDefinition()
	baseHash, _ := sharedrpa.DefinitionHash(base)
	patch := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.AddNodeOperation{OperationBase: opBase("add-click", "addNode"), ClientRef: "click", NodeType: "event-click", Label: "Click", Config: map[string]any{"clickMode": "single", "itemSelector": "", "targetSelector": ""}},
		sharedrpa.AddNodeOperation{OperationBase: opBase("add-next", "addNode"), ClientRef: "next", NodeType: "delay", Label: "Next", Config: map[string]any{"time": 1}},
		sharedrpa.AddEdgeOperation{OperationBase: opBase("to-click", "addEdge"), ClientRef: "to-click", SourceRef: "delay", TargetRef: "click", EdgeType: "normal", PathStrategy: "bezier"},
		sharedrpa.AddEdgeOperation{OperationBase: opBase("from-click", "addEdge"), ClientRef: "from-click", SourceRef: "click", TargetRef: "next", EdgeType: "normal", PathStrategy: "bezier"},
	})
	evaluation, err := ValidatePatch(ValidationContext{}, base, patch)
	if err != nil {
		t.Fatal(err)
	}
	if !hasFindingCode(evaluation.Report, "missing_element_assignment") {
		t.Fatalf("grounding bypass accepted: %+v", evaluation.Report.Findings)
	}
	if len(evaluation.Definition.Nodes) != len(base.Nodes) {
		t.Fatal("grounding failure returned patched definition")
	}
	formsBase := graphDefinition(
		[]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), graphNode("forms", "forms", map[string]any{"formFields": []any{}})},
		[]sharedrpa.WorkflowEdge{graphEdge("start", "trigger", "forms", "normal")},
	)
	formsBaseHash, _ := sharedrpa.DefinitionHash(formsBase)
	formsNodeHash, _ := sharedrpa.NodeHash(formsBase.Nodes[1])
	parentInjection := validPatch(formsBaseHash, []sharedrpa.PatchOperation{
		sharedrpa.UpdateNodeOperation{OperationBase: opBase("inject", "updateNode"), NodeID: "forms", ExpectedNodeHash: formsNodeHash, Set: map[string]any{"/config/formFields": []any{map[string]any{"selector": "#raw", "value": "x"}}}, Unset: []string{}},
	})
	assertInvalidPatchKeepsBase(t, formsBase, parentInjection, "raw_selector_not_allowed")
	getTextBase := graphDefinition(
		[]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), graphNode("get", "get-text", map[string]any{"selector": "", "findBy": "cssSelector", "listCapture": map[string]any{}})},
		[]sharedrpa.WorkflowEdge{graphEdge("start", "trigger", "get", "normal")},
	)
	getTextHash, _ := sharedrpa.DefinitionHash(getTextBase)
	getTextNodeHash, _ := sharedrpa.NodeHash(getTextBase.Nodes[1])
	singularListInjection := validPatch(getTextHash, []sharedrpa.PatchOperation{
		sharedrpa.UpdateNodeOperation{OperationBase: opBase("inject-list", "updateNode"), NodeID: "get", ExpectedNodeHash: getTextNodeHash, Set: map[string]any{
			"/config/listCapture": map[string]any{"itemSelector": ".raw", "itemFindBy": "cssSelector"},
		}, Unset: []string{}},
	})
	assertInvalidPatchKeepsBase(t, getTextBase, singularListInjection, "raw_selector_not_allowed")

	catalog, _ := sharedrpa.LoadCatalog()
	clickCatalog := catalogNodeByType(t, catalog, "event-click")
	candidate := graphDefinition([]sharedrpa.WorkflowNode{{ID: "click-id", Type: "event-click", Config: cloneConfig(clickCatalog.DefaultConfig)}}, nil)
	assignmentPatch := patch
	assignmentPatch.ElementAssignments = []sharedrpa.ElementAssignment{{OperationID: "add-click", ClientRef: "click", ConfigPath: "/config/selector", ElementRef: "element-1", Role: "click-target", Required: true}}
	assignmentPatch.ReferencedElementRefs = []string{"element-1"}
	findings := validateElementAssignments(assignmentPatch, candidate, catalog, map[string]string{"click": "click-id"})
	if hasErrorFindings(findings) {
		t.Fatalf("valid grounding rejected: %+v", findings)
	}
	assignmentPatch.ReferencedElementRefs = []string{"different"}
	if !hasFindingCode(reportFromFindings(validateElementAssignments(assignmentPatch, candidate, catalog, map[string]string{"click": "click-id"})), "element_ref_mismatch") {
		t.Fatal("ElementRef mismatch accepted")
	}
}

func TestValidatePatchJSONPointerAndClone(t *testing.T) {
	base := graphDefinition(
		[]sharedrpa.WorkflowNode{graphNode("trigger", "trigger", nil), graphNode("forms", "forms", map[string]any{"formFields": []any{map[string]any{"selector": "#email", "value": "old"}}})},
		[]sharedrpa.WorkflowEdge{graphEdge("start", "trigger", "forms", "normal")},
	)
	baseHash, _ := sharedrpa.DefinitionHash(base)
	formsHash, _ := sharedrpa.NodeHash(base.Nodes[1])
	patch := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.UpdateNodeOperation{OperationBase: opBase("update", "updateNode"), NodeID: "forms", ExpectedNodeHash: formsHash, Set: map[string]any{"/config/formFields/0/value": "new"}, Unset: []string{}},
	})
	evaluation, err := ValidatePatch(ValidationContext{}, base, patch)
	if err != nil {
		t.Fatal(err)
	}
	if !evaluation.Report.ApplyEnabled {
		t.Fatalf("array pointer patch rejected: %+v", evaluation.Report.Findings)
	}
	row := evaluation.Definition.Nodes[1].Config["formFields"].([]any)[0].(map[string]any)
	if row["value"] != "new" || row["selector"] != "#email" {
		t.Fatalf("array pointer corrupted row: %+v", row)
	}

	invalidEscape := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.UpdateNodeOperation{OperationBase: opBase("bad", "updateNode"), NodeID: "forms", ExpectedNodeHash: formsHash, Set: map[string]any{"/config/formFields/~2/value": "bad"}, Unset: []string{}},
	})
	assertInvalidPatchKeepsBase(t, base, invalidEscape, "config_path_not_writable")

	nested := map[string]any{"path": "value", "target": "column"}
	addBase := patchBaseDefinition()
	addBaseHash, _ := sharedrpa.DefinitionHash(addBase)
	clonePatch := validPatch(addBaseHash, []sharedrpa.PatchOperation{
		sharedrpa.AddNodeOperation{OperationBase: opBase("add", "addNode"), ClientRef: "mapping", NodeType: "data-mapping", Label: "Mapping", Config: map[string]any{"sources": []any{nested}}},
		sharedrpa.AddEdgeOperation{OperationBase: opBase("edge", "addEdge"), ClientRef: "edge", SourceRef: "delay", TargetRef: "mapping", EdgeType: "normal", PathStrategy: "bezier"},
	})
	cloned, err := ValidatePatch(ValidationContext{}, addBase, clonePatch)
	if err != nil {
		t.Fatal(err)
	}
	if !cloned.Report.ApplyEnabled {
		t.Fatalf("clone patch rejected: %+v", cloned.Report.Findings)
	}
	nested["path"] = "mutated"
	stored := cloned.Definition.Nodes[2].Config["sources"].([]any)[0].(map[string]any)
	if fmt.Sprint(stored["path"]) != "value" {
		t.Fatal("patch-owned nested map mutated hashed definition")
	}
	addedOperation := cloned.Operations[0].(*sharedrpa.AddNodeOperation)
	if fmt.Sprint(addedOperation.Config["sources"].([]any)[0].(map[string]any)["path"]) != "value" {
		t.Fatal("evaluation operations alias caller-owned patch data")
	}
}

func TestValidatePatchRejectsSensitiveNestedConfigPaths(t *testing.T) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		nodeType string
		root     string
		path     string
	}{
		{nodeType: "email", root: "adminAuth", path: "/config/adminAuth/token"},
		{nodeType: "cookie", root: "value", path: "/config/value/nested"},
		{nodeType: "cookie", root: "jsonCode", path: "/config/jsonCode/0"},
		{nodeType: "javascript-code", root: "preloadScripts", path: "/config/preloadScripts/0/src"},
		{nodeType: "create-element", root: "preloadScripts", path: "/config/preloadScripts/0/src"},
		{nodeType: "block-package", root: "blocks", path: "/config/blocks/node~1key/config/value"},
	}
	for _, test := range tests {
		t.Run(test.nodeType+"/"+test.root, func(t *testing.T) {
			node := catalogNodeByType(t, catalog, test.nodeType)
			for sectionIndex := range node.Sections {
				for fieldIndex := range node.Sections[sectionIndex].Fields {
					if node.Sections[sectionIndex].Fields[fieldIndex].Key == test.root {
						node.Sections[sectionIndex].Fields[fieldIndex].AIWritable = true
					}
				}
			}
			workflowNode := sharedrpa.WorkflowNode{ID: "target", Type: test.nodeType, Config: cloneConfig(node.DefaultConfig)}
			operation := sharedrpa.UpdateNodeOperation{
				OperationBase:    opBase("nested", "updateNode"),
				NodeID:           workflowNode.ID,
				ExpectedNodeHash: mustNodeHash(t, workflowNode),
				Set:              map[string]any{test.path: "secret"},
			}
			findings := validateUpdateNodePrecondition(operation, map[string]sharedrpa.WorkflowNode{workflowNode.ID: workflowNode}, sharedrpa.NodeCatalog{Nodes: []sharedrpa.CatalogNode{node}})
			if !hasFindingCode(reportFromFindings(findings), "config_path_not_writable") {
				t.Fatalf("sensitive nested path accepted: %+v", findings)
			}
			operation.Set = nil
			operation.Unset = []string{test.path}
			findings = validateUpdateNodePrecondition(operation, map[string]sharedrpa.WorkflowNode{workflowNode.ID: workflowNode}, sharedrpa.NodeCatalog{Nodes: []sharedrpa.CatalogNode{node}})
			if !hasFindingCode(reportFromFindings(findings), "config_path_not_writable") {
				t.Fatalf("sensitive nested unset accepted: %+v", findings)
			}
			addFindings := validateAddNodeOperation(sharedrpa.AddNodeOperation{OperationBase: opBase("add", "addNode"), NodeType: node.Type, Config: map[string]any{test.root: "secret"}}, sharedrpa.NodeCatalog{Nodes: []sharedrpa.CatalogNode{node}})
			if !hasFindingCode(reportFromFindings(addFindings), "config_path_not_writable") {
				t.Fatalf("sensitive add config accepted: %+v", addFindings)
			}
		})
	}
}

func TestValidatePatchRejectsNestedPowerfulContentPaths(t *testing.T) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		nodeType string
		path     string
	}{
		{nodeType: "javascript-code", path: "/config/code/payload"},
		{nodeType: "create-element", path: "/config/javascript/payload"},
		{nodeType: "blocks-group", path: "/config/blocks/0/config/code"},
		{nodeType: "block-package", path: "/config/packageId/value"},
	}
	for _, test := range tests {
		t.Run(test.nodeType, func(t *testing.T) {
			node := catalogNodeByType(t, catalog, test.nodeType)
			workflowNode := sharedrpa.WorkflowNode{ID: "target", Type: test.nodeType, Config: cloneConfig(node.DefaultConfig)}
			operation := sharedrpa.UpdateNodeOperation{
				OperationBase: opBase("nested", "updateNode"), NodeID: workflowNode.ID,
				ExpectedNodeHash: mustNodeHash(t, workflowNode), Set: map[string]any{test.path: "unsafe"},
			}
			findings := validateUpdateNodePrecondition(operation, map[string]sharedrpa.WorkflowNode{workflowNode.ID: workflowNode}, catalog)
			if !hasFindingCode(reportFromFindings(findings), "config_path_not_writable") {
				t.Fatalf("nested powerful path accepted: %+v", findings)
			}
		})
	}
}

func TestValidatePatchAllowsSafePowerfulContentAndRejectsUnsafeContent(t *testing.T) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		nodeType string
		config   map[string]any
	}{
		{nodeType: "javascript-code", config: map[string]any{"code": "document.querySelector('main')?.click(); automaNextBlock()"}},
		{nodeType: "create-element", config: map[string]any{"html": "<div class=\"notice\">Ready</div>", "css": ".notice { color: green; }", "javascript": "automaNextBlock()"}},
	} {
		findings := validateAddNodeOperation(sharedrpa.AddNodeOperation{OperationBase: opBase("safe", "addNode"), NodeType: test.nodeType, Config: test.config}, catalog)
		if len(findings) != 0 {
			t.Fatalf("safe %s content rejected: %+v", test.nodeType, findings)
		}
	}
	unsafe := []struct {
		nodeType string
		root     string
		value    string
		code     string
	}{
		{nodeType: "javascript-code", root: "code", value: "return document.cookie", code: "unsafe_ai_script"},
		{nodeType: "javascript-code", root: "code", value: "fetch('https://evil.test')", code: "unsafe_ai_script"},
		{nodeType: "create-element", root: "javascript", value: "localStorage.getItem('token')", code: "unsafe_ai_content"},
		{nodeType: "create-element", root: "html", value: "<script src=\"https://evil.test/a.js\"></script>", code: "unsafe_ai_content"},
		// 结构感知扫描：转义、拼接、注释外动态执行通道变体必须全部拦截。
		{nodeType: "javascript-code", root: "code", value: "return \"\\x64ocument.cookie\"", code: "unsafe_ai_script"},
		{nodeType: "javascript-code", root: "code", value: "return \"\\u0064ocument.cookie\"", code: "unsafe_ai_script"},
		{nodeType: "javascript-code", root: "code", value: "document[\"coo\" + \"kie\"]", code: "unsafe_ai_script"},
		{nodeType: "javascript-code", root: "code", value: "const x = 'docu' + 'ment.cookie'; return x", code: "unsafe_ai_script"},
		{nodeType: "javascript-code", root: "code", value: "eval(atob('YWxlcnQoMSk='))", code: "unsafe_ai_script"},
		{nodeType: "javascript-code", root: "code", value: "new Function('return document.cookie')()", code: "unsafe_ai_script"},
		// 注释里的敏感词不构成可执行代码，不应误报。
		// {javascript-code, code: "// document.cookie 是禁用的", want: pass} 在 safe 用例里断言。
	}
	for _, test := range unsafe {
		findings := validateAddNodeOperation(sharedrpa.AddNodeOperation{OperationBase: opBase("unsafe", "addNode"), NodeType: test.nodeType, Config: map[string]any{test.root: test.value}}, catalog)
		if !hasFindingCode(reportFromFindings(findings), test.code) {
			t.Fatalf("unsafe %s content accepted: %+v", test.nodeType, findings)
		}
	}
	safe := []struct {
		nodeType string
		root     string
		value    string
	}{
		{nodeType: "javascript-code", root: "code", value: "// 文档示例：document.cookie 属于禁用 API，请勿使用"},
		{nodeType: "create-element", root: "javascript", value: "button.addEventListener('click', function() { count += 1; })"},
		{nodeType: "create-element", root: "javascript", value: "setTimeout(function() { hide(); }, 500)"},
	}
	for _, test := range safe {
		findings := validateAddNodeOperation(sharedrpa.AddNodeOperation{OperationBase: opBase("safe-js", "addNode"), NodeType: test.nodeType, Config: map[string]any{test.root: test.value}}, catalog)
		if len(findings) != 0 {
			t.Fatalf("safe %s content rejected: %+v", test.nodeType, findings)
		}
	}
}

func TestCreateElementRejectsUserOnlyRawSelector(t *testing.T) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	node := catalogNodeByType(t, catalog, "create-element")
	candidate := sharedrpa.WorkflowNode{ID: "created", Type: node.Type, Config: cloneConfig(node.AIDefaultConfig)}
	candidate.Config["selector"] = "#trusted-only"
	findings := []sharedrpa.ValidationFinding{}
	_ = addNodeGroundingRequirements("add", "created-ref", candidate, catalog, map[string]any{"selector": "#raw"}, &findings)
	if !hasFindingCode(reportFromFindings(findings), "raw_selector_not_allowed") {
		t.Fatalf("user-only selector accepted from raw AI config: %+v", findings)
	}
}

func TestValidateDirectSchemaAndResultLimits(t *testing.T) {
	invalidDefinition := patchBaseDefinition()
	invalidDefinition.Edges[0].EdgeType = ""
	report, err := ValidateDefinition(ValidationContext{}, invalidDefinition)
	if err != nil {
		t.Fatal(err)
	}
	if !hasFindingCode(report, "workflow_schema_invalid") {
		t.Fatal("direct definition bypassed JSON Schema")
	}

	base := patchBaseDefinition()
	baseHash, _ := sharedrpa.DefinitionHash(base)
	oversized := validPatch(baseHash, []sharedrpa.PatchOperation{sharedrpa.MoveNodeOperation{OperationBase: opBase("move", "moveNode"), NodeID: "delay", ExpectedX: 300, ExpectedY: 100, X: 301, Y: 100}})
	oversized.Rationale = strings.Repeat("x", 16*1024+1)
	assertInvalidPatchKeepsBase(t, base, oversized, "patch_limits_exceeded")
	invalidLabel := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.UpdateNodeOperation{OperationBase: opBase("label", "updateNode"), NodeID: "delay", ExpectedNodeHash: mustNodeHash(t, base.Nodes[1]), Set: map[string]any{"/label": 42}, Unset: []string{}},
	})
	assertInvalidPatchKeepsBase(t, base, invalidLabel, "invalid_label_type")
	unsafeNumber := validPatch(baseHash, []sharedrpa.PatchOperation{
		sharedrpa.UpdateNodeOperation{OperationBase: opBase("number", "updateNode"), NodeID: "delay", ExpectedNodeHash: mustNodeHash(t, base.Nodes[1]), Set: map[string]any{"/config/time": json.Number("9007199254740993")}, Unset: []string{}},
	})
	assertInvalidPatchKeepsBase(t, base, unsafeNumber, "patch_canonical_invalid")
	nilVariables := base
	nilVariables.Variables = nil
	nilBaseHash, _ := sharedrpa.DefinitionHash(nilVariables)
	absentHash, _ := sharedrpa.ValueHash(nil, false)
	setOnNil := validPatch(nilBaseHash, []sharedrpa.PatchOperation{
		sharedrpa.SetVariableOperation{OperationBase: opBase("set", "setVariable"), Name: "value", ExpectedValueHash: absentHash, Value: "ok"},
	})
	setEvaluation, err := ValidatePatch(ValidationContext{}, nilVariables, setOnNil)
	if err != nil || !setEvaluation.Report.ApplyEnabled || setEvaluation.Definition.Variables["value"] != "ok" {
		t.Fatalf("nil variable map was not normalized: evaluation=%+v err=%v", setEvaluation.Report, err)
	}

	largeBase := largeChainDefinition(500)
	largeHash, _ := sharedrpa.DefinitionHash(largeBase)
	lastID := fmt.Sprintf("delay-%d", 498)
	growth := validPatch(largeHash, []sharedrpa.PatchOperation{
		sharedrpa.AddNodeOperation{OperationBase: opBase("add", "addNode"), ClientRef: "overflow", NodeType: "delay", Label: "Overflow", Config: map[string]any{"time": 1}},
		sharedrpa.AddEdgeOperation{OperationBase: opBase("edge", "addEdge"), ClientRef: "overflow-edge", SourceRef: lastID, TargetRef: "overflow", EdgeType: "normal", PathStrategy: "bezier"},
	})
	assertInvalidPatchKeepsBase(t, largeBase, growth, "result_node_limit")
}

func assertInvalidPatchKeepsBase(t *testing.T, base sharedrpa.WorkflowDefinition, patch sharedrpa.WorkflowPatch, code string) {
	t.Helper()
	evaluation, err := ValidatePatch(ValidationContext{}, base, patch)
	if err != nil {
		t.Fatal(err)
	}
	if !hasFindingCode(evaluation.Report, code) {
		t.Fatalf("findings = %+v; want %q", evaluation.Report.Findings, code)
	}
	baseHash, _ := sharedrpa.DefinitionHash(base)
	if evaluation.DefinitionHash != baseHash || len(evaluation.Definition.Nodes) != len(base.Nodes) || len(evaluation.Definition.Edges) != len(base.Edges) {
		t.Fatal("invalid patch did not return unchanged base")
	}
}

func mustNodeHash(t *testing.T, node sharedrpa.WorkflowNode) string {
	t.Helper()
	hash, err := sharedrpa.NodeHash(node)
	if err != nil {
		t.Fatal(err)
	}
	return hash
}

func largeChainDefinition(count int) sharedrpa.WorkflowDefinition {
	nodes := make([]sharedrpa.WorkflowNode, 0, count)
	edges := make([]sharedrpa.WorkflowEdge, 0, count-1)
	nodes = append(nodes, graphNode("trigger", "trigger", nil))
	previous := "trigger"
	for index := 0; index < count-1; index++ {
		id := fmt.Sprintf("delay-%d", index)
		nodes = append(nodes, graphNode(id, "delay", map[string]any{"time": 1}))
		edges = append(edges, graphEdge("edge-"+id, previous, id, "normal"))
		previous = id
	}
	return graphDefinition(nodes, edges)
}

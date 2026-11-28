package rpa

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
)

func TestNodeCatalogSchema(t *testing.T) {
	schema := mustCompileSchema(t, "node-catalog.v1.schema.json")
	validateSchemaJSON(t, schema, CatalogBytes())
	catalog := mustCatalog(t)
	if catalog.Version != CatalogVersion {
		t.Fatalf("catalog version = %d; want %d", catalog.Version, CatalogVersion)
	}
	seen := map[string]bool{}
	entryTypes := []string{}
	loopTypes := []string{}
	type aiSafetyPolicy struct {
		writableFields []string
		repairPaths    []string
	}
	aiSafetyPolicies := map[string]aiSafetyPolicy{
		"email": {
			writableFields: []string{"aliasPoolSize", "aliasPrefix", "aliasRandomLength", "checkMethod", "codeExtractionSource", "codeRegex", "codeVariableName", "description", "detailLimit", "disableBlock", "emailTimeBufferMs", "emailVariableName", "localPartPrefix", "lookupMode", "mailLimit", "mode", "outlookAddressMode", "pollIntervalMs", "poolStrategy", "provider", "sender", "sessionKey", "sourceEmailVariableName", "subjectKeyword", "timeoutMs", "useRandomSubdomain"},
			repairPaths:    []string{"/config/timeoutMs"},
		},
		"cookie": {
			writableFields: []string{"assignVariable", "dataColumn", "description", "disableBlock", "domain", "expirationDate", "getAll", "httpOnly", "name", "path", "sameSite", "saveData", "secure", "session", "type", "url", "variableName"},
		},
		"reset-browser-data": {
			writableFields: []string{"description", "disableBlock"},
		},
		"javascript-code": {
			writableFields: []string{"code", "context", "description", "disableBlock", "everyNewTab", "runBeforeLoad", "timeout"},
			repairPaths:    []string{"/config/timeout"},
		},
		"create-element": {
			writableFields: []string{"css", "description", "disableBlock", "html", "insertAt", "javascript", "runBeforeLoad", "waitForSelector", "waitSelectorTimeout"},
			repairPaths:    []string{"/config/waitForSelector", "/config/waitSelectorTimeout"},
		},
		"blocks-group": {
			writableFields: []string{"blocks", "disableBlock", "name", "packageId"},
		},
		"block-package": {
			writableFields: []string{"disableBlock", "name", "packageId"},
		},
	}
	for _, node := range catalog.Nodes {
		if seen[node.Type] {
			t.Fatalf("duplicate catalog node type %q", node.Type)
		}
		seen[node.Type] = true
		if node.RunnerHandler == "" || len(node.Ports) == 0 {
			t.Fatalf("node %q lacks runner or port metadata", node.Type)
		}
		if node.DefaultConfig == nil || node.LegacyDefaultConfig == nil {
			t.Fatalf("node %q lacks creation or legacy defaults", node.Type)
		}
		if node.Entry {
			entryTypes = append(entryTypes, node.Type)
		}
		if node.LoopController {
			loopTypes = append(loopTypes, node.Type)
		}
		writablePaths := map[string]bool{}
		writableFields := []string{}
		declaredFields := map[string]bool{}
		for _, section := range node.Sections {
			for _, field := range section.Fields {
				declaredFields[field.Key] = true
				if field.Key == "selectorAction" && field.AIWritable {
					t.Fatalf("node %q picker-owned selectorAction is AI writable", node.Type)
				}
				if field.AIWritable {
					writablePaths["/config/"+field.Key] = true
					writableFields = append(writableFields, field.Key)
				}
				if field.VisibleCondition != nil && field.VisibleCondition["op"] == "custom" && field.AIWritable {
					t.Fatalf("node %q field %q has custom visibility but is AI writable", node.Type, field.Key)
				}
			}
		}
		for key := range node.DefaultConfig {
			if !declaredFields[key] {
				t.Fatalf("node %q creation default %q has no field contract", node.Type, key)
			}
		}
		for key := range node.LegacyDefaultConfig {
			if !declaredFields[key] {
				t.Fatalf("node %q legacy default %q has no field contract", node.Type, key)
			}
		}
		for _, assignment := range node.SelectorAssignments {
			if assignment.AIWritable != nil && !*assignment.AIWritable {
				continue
			}
			for _, path := range []string{assignment.SelectorPath, assignment.SelectorPathPattern, assignment.FindByPath, assignment.FindByPathPattern} {
				if path != "" {
					writablePaths[path] = true
					parts := strings.Split(strings.Trim(path, "/"), "/")
					if len(parts) < 2 || !declaredFields[parts[1]] {
						t.Fatalf("node %q selector path %q has no root field contract", node.Type, path)
					}
				}
			}
		}
		for _, path := range node.RepairPolicy.WritablePaths {
			if !writablePaths[path] {
				t.Fatalf("node %q repair path %q is not AI writable", node.Type, path)
			}
		}
		if policy, ok := aiSafetyPolicies[node.Type]; ok {
			sort.Strings(writableFields)
			if !node.AI.Eligible || node.AI.MinimumRisk != "high" {
				t.Fatalf("node %q AI policy = %+v; want eligible with high minimum risk", node.Type, node.AI)
			}
			if !reflect.DeepEqual(writableFields, policy.writableFields) {
				t.Fatalf("node %q AI writable fields = %v; want %v", node.Type, writableFields, policy.writableFields)
			}
			if node.RepairPolicy.Eligible != (len(policy.repairPaths) > 0) {
				t.Fatalf("node %q repair eligibility = %t; want %t", node.Type, node.RepairPolicy.Eligible, len(policy.repairPaths) > 0)
			}
			if !slices.Equal(node.RepairPolicy.WritablePaths, policy.repairPaths) || !slices.Equal(node.RepairPolicy.ResumeSafePaths, policy.repairPaths) {
				t.Fatalf("node %q repair paths = writable %v, resume-safe %v; want %v", node.Type, node.RepairPolicy.WritablePaths, node.RepairPolicy.ResumeSafePaths, policy.repairPaths)
			}
		}
		for _, port := range node.Ports {
			if port.MinEdges < 0 || port.MaxEdges < port.MinEdges {
				t.Fatalf("node %q has invalid port cardinality %+v", node.Type, port)
			}
		}
		switch node.Type {
		case "close-tab":
			assertContains(t, node.Aliases, "close-tab-window", "close-tab alias")
		case "javascript-code":
			assertContains(t, node.Aliases, "javascript", "javascript-code alias")
		case "switch-to":
			assertContains(t, node.Aliases, "switch-frame", "switch-to alias")
			assertContains(t, node.RuntimeStateKeys, "__lemonRpaFrameSelector", "switch-to runtime state")
		case "save-assets":
			assertContains(t, node.Aliases, "save-resource", "save-assets alias")
		case "loop-breakpoint":
			assertContains(t, node.Aliases, "BlockLoopBreakpoint", "loop-breakpoint alias")
		case "press-key":
			if node.AI.MinimumRisk != "medium" || len(node.SelectorAssignments) != 1 || node.SelectorAssignments[0].Required {
				t.Fatalf("press-key must support an optional target at medium risk")
			}
		case "trigger-event":
			if node.AI.MinimumRisk != "medium" || len(node.AI.RiskRules) == 0 {
				t.Fatalf("trigger-event semantic risk escalation is missing")
			}
		case "event-click":
			selectorActionWritable := false
			for _, port := range node.Ports {
				if len(port.RequiredWhen) == 0 {
					t.Fatalf("event-click port %q lacks conditional cardinality", port.EdgeType)
				}
				if port.EdgeType == "normal" {
					values := fmt.Sprint(port.RequiredWhen["values"])
					for _, mode := range []string{"single", "multi-clicks", "long-press", "collect-targets"} {
						if !strings.Contains(values, mode) {
							t.Fatalf("event-click normal port excludes mode %q", mode)
						}
					}
				}
			}
			for _, section := range node.Sections {
				for _, field := range section.Fields {
					if field.Key == "selectorAction" {
						selectorActionWritable = field.AIWritable
					}
				}
			}
			if selectorActionWritable {
				t.Fatal("event-click picker-owned selectorAction is AI writable")
			}
		case "get-text":
			selectors := map[string]bool{}
			for _, assignment := range node.SelectorAssignments {
				selectors[assignment.SelectorPath] = true
				selectors[assignment.SelectorPathPattern] = true
			}
			for _, path := range []string{
				"/config/listCapture/itemSelector",
				"/config/listCapture/fields/*/selector",
				"/config/listCaptures/*/fields/*/fallbackSelector",
				"/config/detailFields/*/fallbackSelector",
				"/config/dynamicCapture/captureFields/*/fallbackSelector",
			} {
				if !selectors[path] {
					t.Fatalf("get-text runner selector path %q lacks grounding contract", path)
				}
			}
		case "take-screenshot":
			for _, section := range node.Sections {
				for _, field := range section.Fields {
					if field.Key == "selector" && field.AIWritable {
						t.Fatal("take-screenshot selector field is AI writable")
					}
				}
			}
		}
		if (node.Type == "data-mapping" || node.Type == "sort-data") && !slices.Contains(node.RuntimeStateKeys, "__table") {
			t.Fatalf("node %q lacks __table runtime state", node.Type)
		}
	}
	templates, err := LoadWorkflowTemplates()
	if err != nil {
		t.Fatal(err)
	}
	for _, template := range templates.Templates {
		for _, templateNode := range template.Nodes {
			node, ok := catalogNodeForTest(catalog, templateNode.Type)
			if !ok {
				t.Fatalf("template %q references unknown node %q", template.Key, templateNode.Type)
			}
			fields := map[string]bool{}
			for _, section := range node.Sections {
				for _, field := range section.Fields {
					fields[field.Key] = true
				}
			}
			for key := range templateNode.Config {
				if !fields[key] {
					t.Fatalf("template %q node %q config %q has no field contract", template.Key, templateNode.Ref, key)
				}
			}
		}
	}
	if !reflect.DeepEqual(entryTypes, []string{"trigger"}) {
		t.Fatalf("entry types = %v; want [trigger]", entryTypes)
	}
	sort.Strings(loopTypes)
	wantLoops := []string{"event-click", "loop-data", "loop-elements", "repeat-task", "while-loop"}
	if !reflect.DeepEqual(loopTypes, wantLoops) {
		t.Fatalf("loop controller types = %v; want %v", loopTypes, wantLoops)
	}
	for _, key := range []string{"__credentials", "__dataColumns"} {
		assertContains(t, catalog.ReservedRuntimeKeys, key, "reserved runtime key")
	}
}

func catalogNodeForTest(catalog NodeCatalog, nodeType string) (CatalogNode, bool) {
	for _, node := range catalog.Nodes {
		if node.Type == nodeType {
			return node, true
		}
	}
	return CatalogNode{}, false
}

func TestCatalog(t *testing.T) {
	if len(mustCatalog(t).Nodes) != 62 {
		t.Fatal("canonical catalog is incomplete")
	}
}

func TestSchemas(t *testing.T) {
	for _, name := range schemaAssetNames {
		mustCompileSchema(t, name)
	}
}

func TestCatalogGroupGeneral16(t *testing.T) { assertCatalogGroupCount(t, "General", 16) }
func TestCatalogGroupBrowser15(t *testing.T) { assertCatalogGroupCount(t, "Browser", 15) }
func TestCatalogGroupWeb14(t *testing.T)     { assertCatalogGroupCount(t, "Web", 14) }
func TestCatalogGroupControl7(t *testing.T)  { assertCatalogGroupCount(t, "Control", 7) }

func TestCatalogGroupData9AndTotal62(t *testing.T) {
	assertCatalogGroupCount(t, "Data", 9)
	if count := len(mustCatalog(t).Nodes); count != 62 {
		t.Fatalf("catalog has %d nodes; want 62", count)
	}
}

func TestCatalogGroupAI1(t *testing.T) { assertCatalogGroupCount(t, "AI", 1) }

func TestSharedTemplateBlueprints4(t *testing.T) {
	schema := mustCompileSchema(t, "workflow-templates.v1.schema.json")
	validateSchemaJSON(t, schema, WorkflowTemplatesBytes())
	templates, err := LoadWorkflowTemplates()
	if err != nil {
		t.Fatal(err)
	}
	if len(templates.Templates) != 4 {
		t.Fatalf("template count = %d; want 4", len(templates.Templates))
	}
	wantRefs := map[string][]string{
		"ecommerce-list-detail": {"trigger", "listTab", "scrollLoop", "scroll", "listContent", "collectTargets", "targetLoop", "detailTab", "detailFields", "skuCapture", "mergeDetail", "closeDetail", "exportData"},
		"generic-list-capture":  {"trigger", "scroll", "listContent", "exportData"},
		"sku-price-capture":     {"trigger", "detailFields", "skuCapture", "mergeDetail", "exportData"},
		"table-export":          {"trigger", "exportData"},
	}
	for _, template := range templates.Templates {
		refs := map[string]bool{}
		orderedRefs := []string{}
		for _, node := range template.Nodes {
			if refs[node.Ref] {
				t.Fatalf("template %q duplicates ref %q", template.Key, node.Ref)
			}
			refs[node.Ref] = true
			orderedRefs = append(orderedRefs, node.Ref)
		}
		if !reflect.DeepEqual(orderedRefs, wantRefs[template.Key]) {
			t.Fatalf("template %q refs = %v; want %v", template.Key, orderedRefs, wantRefs[template.Key])
		}
		for _, edge := range template.Edges {
			if !refs[edge.SourceRef] || !refs[edge.TargetRef] {
				t.Fatalf("template %q has dangling logical edge %q -> %q", template.Key, edge.SourceRef, edge.TargetRef)
			}
		}
	}
}

func TestWorkflowDefinitionSchema(t *testing.T) {
	raw := readTestData(t, "valid-workflow.json")
	schema := mustCompileSchema(t, "workflow-definition.v1.schema.json")
	validateSchemaJSON(t, schema, raw)
	definition, err := ParseDefinitionJSON(raw, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if len(definition.Nodes) != 2 || len(definition.Edges) != 1 {
		t.Fatalf("unexpected fixture graph size: %d nodes, %d edges", len(definition.Nodes), len(definition.Edges))
	}
	if _, err := ParseDefinitionJSON(readTestData(t, "invalid-workflow-duplicate-key.json"), DefaultLimits()); err == nil || !strings.Contains(err.Error(), "duplicate JSON key") {
		t.Fatalf("duplicate keys were not rejected: %v", err)
	}
	for _, name := range []string{"invalid-workflow-unknown-field.json", "invalid-workflow-node-type.json"} {
		value := decodeTestJSON(t, readTestData(t, name))
		if err := schema.Validate(value); err == nil {
			t.Fatalf("workflow schema accepted invalid fixture %s", name)
		}
	}
	limits := DefaultLimits()
	limits.MaxDepth = 1
	if _, err := ParseDefinitionJSON([]byte(`{"schemaVersion":1,"nodes":[],"edges":[],"variables":{"deep":"ok"},"settings":{}}`), limits); err == nil {
		t.Fatal("depth limit was not enforced")
	}
	limits = DefaultLimits()
	limits.MaxBytes = len(raw) - 1
	if _, err := ParseDefinitionJSON(raw, limits); err == nil {
		t.Fatal("byte limit was not enforced")
	}
	limits = DefaultLimits()
	limits.MaxNodes = 1
	if _, err := ParseDefinitionJSON(raw, limits); err == nil {
		t.Fatal("node limit was not enforced")
	}
	limits = DefaultLimits()
	limits.MaxEdges = 1
	twoEdges := []byte(`{"schemaVersion":1,"nodes":[],"edges":[{"id":"a","source":"x","target":"y"},{"id":"b","source":"x","target":"z"}],"variables":{},"settings":{}}`)
	if _, err := ParseDefinitionJSON(twoEdges, limits); err == nil {
		t.Fatal("edge limit was not enforced")
	}
	limits = DefaultLimits()
	limits.MaxStringBytes = 3
	if _, err := ParseDefinitionJSON(raw, limits); err == nil {
		t.Fatal("string limit was not enforced")
	}
}

func TestWorkflowPatchSchemaOperations(t *testing.T) {
	schema := mustCompileSchema(t, "workflow-patch.v1.schema.json")
	hash := strings.Repeat("0", 64)
	operations := []map[string]any{
		{"opId": "1", "kind": "addNode", "clientRef": "new-node", "nodeType": "delay", "label": "Delay", "config": map[string]any{"time": 1}, "x": 1, "y": 2},
		{"opId": "2", "kind": "updateNode", "nodeId": "node-1", "expectedNodeHash": hash, "set": map[string]any{"/config/time": 2}, "unset": []any{}},
		{"opId": "3", "kind": "moveNode", "nodeId": "node-1", "expectedX": 1, "expectedY": 2, "x": 3, "y": 4},
		{"opId": "4", "kind": "removeNode", "nodeId": "node-1", "expectedNodeHash": hash, "incidentEdgeIds": []any{}},
		{"opId": "5", "kind": "addEdge", "clientRef": "new-edge", "sourceRef": "node-1", "targetRef": "new-node", "edgeType": "normal"},
		{"opId": "6", "kind": "updateEdge", "edgeId": "edge-1", "expectedEdgeHash": hash, "set": map[string]any{"label": "next"}},
		{"opId": "7", "kind": "removeEdge", "edgeId": "edge-1", "expectedEdgeHash": hash},
		{"opId": "8", "kind": "setVariable", "name": "value", "expectedValueHash": hash, "value": "next"},
		{"opId": "9", "kind": "removeVariable", "name": "value", "expectedValueHash": hash},
	}
	for _, operation := range operations {
		patch := map[string]any{
			"schemaVersion": 1, "catalogVersion": 1, "patchId": "patch-1", "sessionId": "session-1",
			"baseDefinitionHash": hash, "catalogHash": CatalogHash(),
			"operations": []any{operation}, "elementAssignments": []any{}, "referencedElementRefs": []any{},
			"unresolvedRequirements": []any{}, "rationale": "test operation",
			"riskSummary": map[string]any{"minimumRisk": "low", "actionCount": 0, "effects": []any{}},
			"provider":    map[string]any{"providerId": "provider-1", "modelId": "model-1", "protocol": "responses"},
			"generatedAt": "2026-08-30T00:00:00Z",
		}
		data, err := json.Marshal(patch)
		if err != nil {
			t.Fatal(err)
		}
		validateSchemaJSON(t, schema, data)
		var decoded WorkflowPatch
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatal(err)
		}
		if len(decoded.Operations) != 1 || decoded.Operations[0].OperationKind() != operation["kind"] {
			t.Fatalf("operation decode mismatch for %q", operation["kind"])
		}
	}
	chatPatch := map[string]any{
		"schemaVersion": 1, "catalogVersion": 1, "patchId": "patch-chat", "sessionId": "session-1",
		"baseDefinitionHash": hash, "catalogHash": CatalogHash(),
		"operations": []any{operations[0]}, "elementAssignments": []any{}, "referencedElementRefs": []any{},
		"unresolvedRequirements": []any{}, "rationale": "chat protocol",
		"riskSummary": map[string]any{"minimumRisk": "low", "actionCount": 0, "effects": []any{}},
		"provider":    map[string]any{"providerId": "provider-1", "modelId": "model-1", "protocol": "chat_completions"},
		"generatedAt": "2026-08-30T00:00:00Z",
	}
	chatData, err := json.Marshal(chatPatch)
	if err != nil {
		t.Fatal(err)
	}
	validateSchemaJSON(t, schema, chatData)
	if err := json.Unmarshal([]byte(`{"schemaVersion":1,"schemaVersion":1}`), &WorkflowPatch{}); err == nil || !strings.Contains(err.Error(), "duplicate JSON key") {
		t.Fatalf("patch duplicate keys were not rejected: %v", err)
	}
	invalidPathPatch := map[string]any{
		"schemaVersion": 1, "catalogVersion": 1, "patchId": "patch-1", "sessionId": "session-1",
		"baseDefinitionHash": hash, "catalogHash": CatalogHash(),
		"operations":         []any{map[string]any{"opId": "bad", "kind": "updateNode", "nodeId": "node-1", "expectedNodeHash": hash, "set": map[string]any{"/labelAnything": "bad"}, "unset": []any{}}},
		"elementAssignments": []any{}, "referencedElementRefs": []any{}, "unresolvedRequirements": []any{}, "rationale": "invalid",
		"riskSummary": map[string]any{"minimumRisk": "low", "actionCount": 0, "effects": []any{}},
		"provider":    map[string]any{"providerId": "provider-1", "modelId": "model-1", "protocol": "responses"},
		"generatedAt": "2026-08-30T00:00:00Z",
	}
	if err := schema.Validate(invalidPathPatch); err == nil {
		t.Fatal("workflow patch schema accepted an invalid update path")
	}
	unknownFieldPatch := cloneMap(invalidPathPatch)
	unknownFieldPatch["operations"] = []any{map[string]any{"opId": "bad", "kind": "removeEdge", "edgeId": "edge-1", "expectedEdgeHash": hash, "unknown": true}}
	data, err := json.Marshal(unknownFieldPatch)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &WorkflowPatch{}); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("patch unknown operation fields were not rejected: %v", err)
	}
	largeNumberPatch := cloneMap(invalidPathPatch)
	largeNumberPatch["operations"] = []any{map[string]any{
		"opId": "large", "kind": "addNode", "clientRef": "large-node", "nodeType": "delay",
		"label": "Large", "config": map[string]any{"integer": json.Number("9007199254740993")}, "x": 0, "y": 0,
	}}
	data, err = json.Marshal(largeNumberPatch)
	if err != nil {
		t.Fatal(err)
	}
	var decoded WorkflowPatch
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	addNode, ok := decoded.Operations[0].(*AddNodeOperation)
	if !ok {
		t.Fatalf("large-number operation type = %T", decoded.Operations[0])
	}
	if number, ok := addNode.Config["integer"].(json.Number); !ok || number.String() != "9007199254740993" {
		t.Fatalf("large integer lost precision: %#v", addNode.Config["integer"])
	}
}

func TestPageContextSchema(t *testing.T) {
	schema := mustCompileSchema(t, "page-context.v1.schema.json")
	hash := strings.Repeat("a", 64)
	value := map[string]any{
		"schemaVersion": 1, "kind": "untrusted-page-data", "snapshotId": "snapshot-1",
		"profileId": "profile-1", "targetId": "target-1", "url": "https://example.com",
		"title": "Example", "capturedAt": "2026-08-30T00:00:00Z", "domSignature": hash,
		"textSummary": "Example", "classification": "public",
		"unresolvedCapabilities": []any{},
		"elements": []any{map[string]any{
			"elementRef": "element-1", "tag": "button", "role": "button", "name": "Submit", "nameHash": hash,
			"state": map[string]any{"disabled": false}, "attributes": map[string]any{"type": "submit"},
			"selectorCandidates": []any{map[string]any{"kind": "cssSelector", "selector": "#submit", "score": 1, "stability": "high"}},
			"framePath":          []any{map[string]any{"selector": "iframe#checkout"}}, "shadowPath": []any{},
		}},
		"redaction": map[string]any{"redactedCount": 0, "truncatedCount": 0, "serializedBytes": 100},
	}
	validateSchemaValue(t, schema, value)
}

func TestSelectorBindingSchema(t *testing.T) {
	schema := mustCompileSchema(t, "selector-binding.v1.schema.json")
	hash := strings.Repeat("b", 64)
	value := map[string]any{
		"schemaVersion": 1, "source": "user-pick", "pagePattern": "https://example.com/*",
		"selected":  map[string]any{"kind": "cssSelector", "selector": "#submit", "score": 1, "stability": "high"},
		"fallbacks": []any{}, "framePath": []any{}, "shadowPath": []any{},
		"capturedAt": "2026-08-30T00:00:00Z", "matchingVersion": 1,
		"fingerprint": map[string]any{"tag": "button", "role": "button", "nameHash": hash, "stableAttributesHash": hash, "coarsePathHash": hash},
	}
	validateSchemaValue(t, schema, value)
}

func TestValidationAndErrorSchemas(t *testing.T) {
	report := map[string]any{
		"schemaVersion": 1, "status": "error", "applyEnabled": false,
		"findings":        []any{map[string]any{"code": "unknown_node", "severity": "error", "message": "Unknown node"}},
		"blockingReasons": []any{"Unknown node"},
	}
	validateSchemaValue(t, mustCompileSchema(t, "validation-report.v1.schema.json"), report)
	errorValue := map[string]any{"schemaVersion": 1, "code": "workflow_stale", "message": "Workflow changed", "retriable": true}
	validateSchemaValue(t, mustCompileSchema(t, "assistant-error.v1.schema.json"), errorValue)
}

func TestContractTypesAndAssets(t *testing.T) {
	if CatalogHash() == "" || len(SchemaHashes()) != len(schemaAssetNames) {
		t.Fatal("embedded contract hashes are incomplete")
	}
	for _, name := range schemaAssetNames {
		if _, err := SchemaBytes(name); err != nil {
			t.Fatal(err)
		}
	}
	definition := WorkflowDefinition{SchemaVersion: 1, Nodes: []WorkflowNode{}, Edges: []WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{}}
	if _, err := DefinitionHash(definition); err != nil {
		t.Fatal(err)
	}
	catalog, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	catalog.Nodes[0].DefaultConfig["mutated"] = true
	reloaded, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, mutated := reloaded.Nodes[0].DefaultConfig["mutated"]; mutated {
		t.Fatal("catalog loader exposed mutable cached state")
	}
	encodedCatalog, err := json.Marshal(reloaded)
	if err != nil {
		t.Fatal(err)
	}
	validateSchemaJSON(t, mustCompileSchema(t, "node-catalog.v1.schema.json"), encodedCatalog)
	templates, err := LoadWorkflowTemplates()
	if err != nil {
		t.Fatal(err)
	}
	templates.Templates[0].Nodes[0].Config["mutated"] = true
	reloadedTemplates, err := LoadWorkflowTemplates()
	if err != nil {
		t.Fatal(err)
	}
	if _, mutated := reloadedTemplates.Templates[0].Nodes[0].Config["mutated"]; mutated {
		t.Fatal("template loader exposed mutable cached state")
	}
}

func TestFixtureManifestFiveFamilies(t *testing.T) {
	path := filepath.Join("..", "..", "qa", "rpa-assistant", "fixtures.v1.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		SchemaVersion  int    `json:"schemaVersion"`
		FixtureVersion string `json:"fixtureVersion"`
		Families       []struct {
			ID                string   `json:"id"`
			ExpectedEffects   []string `json:"expectedEffects"`
			ProhibitedEffects []string `json:"prohibitedEffects"`
		} `json:"families"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.SchemaVersion != 1 || manifest.FixtureVersion != "1.0.0" || len(manifest.Families) != 5 {
		t.Fatalf("invalid fixture manifest envelope: %+v", manifest)
	}
	seen := map[string]bool{}
	for _, family := range manifest.Families {
		if family.ID == "" || seen[family.ID] || len(family.ExpectedEffects) == 0 || len(family.ProhibitedEffects) == 0 {
			t.Fatalf("invalid fixture family: %+v", family)
		}
		seen[family.ID] = true
	}
	wantIDs := []string{"dynamic-wait-popup", "iframe-shadow-state", "multi-control-form", "pagination-export", "search-open-extract"}
	actualIDs := make([]string, 0, len(seen))
	for id := range seen {
		actualIDs = append(actualIDs, id)
	}
	sort.Strings(actualIDs)
	if !reflect.DeepEqual(actualIDs, wantIDs) {
		t.Fatalf("fixture IDs = %v; want %v", actualIDs, wantIDs)
	}
}

func assertCatalogGroupCount(t *testing.T, englishGroup string, want int) {
	t.Helper()
	groups := map[string]string{"General": "通用", "Browser": "浏览器", "Web": "Web 点击互动", "Control": "控制流", "Data": "数据", "AI": "AI"}
	group := groups[englishGroup]
	count := 0
	for _, node := range mustCatalog(t).Nodes {
		if node.Group == group {
			count++
		}
	}
	if count != want {
		t.Fatalf("catalog group %s has %d nodes; want %d", englishGroup, count, want)
	}
}

func mustCatalog(t *testing.T) NodeCatalog {
	t.Helper()
	catalog, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func readTestData(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func validateSchemaJSON(t *testing.T, schema interface{ Validate(any) error }, raw []byte) {
	t.Helper()
	validateSchemaValue(t, schema, decodeTestJSON(t, raw))
}

func decodeTestJSON(t *testing.T, raw []byte) any {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func validateSchemaValue(t *testing.T, schema interface{ Validate(any) error }, value any) {
	t.Helper()
	if err := schema.Validate(value); err != nil {
		t.Fatal(err)
	}
}

func cloneMap(value map[string]any) map[string]any {
	copy := make(map[string]any, len(value))
	for key, item := range value {
		copy[key] = item
	}
	return copy
}

func assertContains(t *testing.T, values []string, expected, label string) {
	t.Helper()
	if !slices.Contains(values, expected) {
		t.Fatalf("%s missing %q in %v", label, expected, values)
	}
}

func mustCompileSchema(t *testing.T, name string) interface{ Validate(any) error } {
	t.Helper()
	schema, err := CompileSchema(name)
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func TestSMSCatalogContractAndCredentialBoundary(t *testing.T) {
	catalog := mustCatalog(t)
	var found bool
	for _, node := range catalog.Nodes {
		if node.Type != "sms-verification" {
			continue
		}
		found = true
		if node.RunnerHandler != "smsVerification" || node.DefaultConfig["autoCancelOnTimeout"] != false {
			t.Fatal("invalid SMS defaults")
		}
		for _, field := range []string{"apiKey", "token", "key", "amount", "quantity"} {
			if _, exists := node.DefaultConfig[field]; exists {
				t.Fatalf("unsafe SMS field %s", field)
			}
		}
		if !reflect.DeepEqual(node.RepairPolicy.WritablePaths, []string{"/config/timeoutMs", "/config/pollIntervalMs"}) {
			t.Fatal("SMS repair can change purchase conditions")
		}
	}
	if !found {
		t.Fatal("SMS catalog node missing")
	}
	for _, field := range []string{"apiKey", "api_key", "token", "key", "authorization"} {
		raw := fmt.Sprintf(`{"schemaVersion":1,"nodes":[{"id":"sms","type":"sms-verification","label":"SMS","x":0,"y":0,"config":{"%s":"secret-canary"}}],"edges":[],"variables":{},"settings":{}}`, field)
		if _, err := ParseDefinitionJSON([]byte(raw), DefaultLimits()); err == nil || !strings.Contains(err.Error(), "requires credentialRef") || strings.Contains(err.Error(), "secret-canary") {
			t.Fatalf("plaintext credential was accepted or disclosed: %v", err)
		}
	}
}

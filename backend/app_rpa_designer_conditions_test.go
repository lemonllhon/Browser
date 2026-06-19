package backend

import (
	"ant-chrome/backend/internal/database"
	"ant-chrome/backend/internal/rpa"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestRpaDesignerEvaluateConditionGroupsValueComparison(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{"total": 12},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	conditions := []any{
		map[string]any{
			"id": "or-1",
			"conditions": []any{
				map[string]any{
					"id": "and-1",
					"items": []any{
						map[string]any{"category": "value", "type": "value", "data": map[string]any{"value": "{{variables.total}}"}},
						map[string]any{"category": "compare", "type": "gte"},
						map[string]any{"category": "value", "type": "value", "data": map[string]any{"value": "number::10"}},
					},
				},
			},
		},
	}

	result, err := app.rpaDesignerEvaluateConditionGroups(context.Background(), nil, conditions, runCtx)
	if err != nil {
		t.Fatalf("evaluate condition groups failed: %v", err)
	}
	if !result.Match {
		t.Fatalf("expected condition group to match, details=%v", result.Details)
	}
}

func TestNormalizeRpaDesignerStorageBuildsAllVariables(t *testing.T) {
	storage := normalizeRpaDesignerStorage(map[string]interface{}{
		"variables": map[string]interface{}{
			"orderId": "A-100",
			"__skip":  "internal",
		},
		"table": []interface{}{
			map[string]interface{}{"sku": "SKU-1"},
		},
		"loops":       map[string]interface{}{"loop-a": map[string]interface{}{"index": 1}},
		"globalData":  map[string]interface{}{"tenant": "demo"},
		"credentials": map[string]interface{}{"apiToken": "secret"},
		"dataColumns": []interface{}{
			map[string]interface{}{"name": "sku"},
		},
	})

	variables := anyMapFromAny(storage["variables"])
	if variables["orderId"] != "A-100" {
		t.Fatalf("variables not preserved: %#v", variables)
	}
	if _, ok := variables["__skip"]; ok {
		t.Fatalf("internal variable should not be editable user variable: %#v", variables)
	}
	allVariables := anyMapFromAny(storage["allVariables"])
	if allVariables["orderId"] != "A-100" {
		t.Fatalf("allVariables missing user variable: %#v", allVariables)
	}
	if _, ok := allVariables["__table"].([]interface{}); !ok {
		t.Fatalf("allVariables missing __table: %#v", allVariables)
	}
	if _, ok := allVariables["__loops"].(map[string]interface{}); !ok {
		t.Fatalf("allVariables missing __loops: %#v", allVariables)
	}
	if globalData, ok := allVariables["__globalData"].(map[string]interface{}); !ok || globalData["tenant"] != "demo" {
		t.Fatalf("allVariables missing __globalData: %#v", allVariables)
	}
	if credentials, ok := allVariables["__credentials"].(map[string]interface{}); !ok || credentials["apiToken"] != "secret" {
		t.Fatalf("allVariables missing __credentials: %#v", allVariables)
	}
	if _, ok := allVariables["__dataColumns"].([]interface{}); !ok {
		t.Fatalf("allVariables missing __dataColumns: %#v", allVariables)
	}

	restored := rpaDesignerVariablesFromStorage(storage)
	if restored["orderId"] != "A-100" {
		t.Fatalf("restored variables missing user variable: %#v", restored)
	}
	if _, ok := restored["__table"].([]interface{}); !ok {
		t.Fatalf("restored variables missing __table: %#v", restored)
	}
	if globalData, ok := restored["__globalData"].(map[string]interface{}); !ok || globalData["tenant"] != "demo" {
		t.Fatalf("restored variables missing __globalData: %#v", restored)
	}
}

func TestRpaDesignerProtectStorageEncryptsAndRestoresCredentials(t *testing.T) {
	app := &App{}
	storage := normalizeRpaDesignerStorage(map[string]interface{}{
		"variables": map[string]interface{}{
			"orderId": "A-100",
		},
		"credentials": map[string]interface{}{
			"apiToken": "secret-token",
			"account": map[string]interface{}{
				"password": "secret-password",
			},
		},
	})

	protected := app.rpaDesignerProtectStorage("workflow-credentials", storage)
	protectedJSON, err := json.Marshal(protected)
	if err != nil {
		t.Fatalf("marshal protected storage: %v", err)
	}
	protectedText := string(protectedJSON)
	if strings.Contains(protectedText, "secret-token") || strings.Contains(protectedText, "secret-password") {
		t.Fatalf("protected storage leaked credential values: %s", protectedText)
	}
	if _, ok := protected["protectedCredentials"].(map[string]interface{}); !ok {
		t.Fatalf("protected storage missing encrypted credential payload: %#v", protected)
	}

	restored := app.rpaDesignerUnprotectStorage("workflow-credentials", protected)
	credentials := anyMapFromAny(restored["credentials"])
	if credentials["apiToken"] != "secret-token" {
		t.Fatalf("credential was not restored: %#v", credentials)
	}
	account := anyMapFromAny(credentials["account"])
	if account["password"] != "secret-password" {
		t.Fatalf("nested credential was not restored: %#v", credentials)
	}

	sanitized := rpaDesignerSanitizeCredentialValue(map[string]interface{}{
		"variables": map[string]interface{}{
			"__credentials": credentials,
		},
		"credentials": credentials,
	})
	sanitizedJSON, err := json.Marshal(sanitized)
	if err != nil {
		t.Fatalf("marshal sanitized storage: %v", err)
	}
	sanitizedText := string(sanitizedJSON)
	if strings.Contains(sanitizedText, "secret-token") || strings.Contains(sanitizedText, "secret-password") {
		t.Fatalf("sanitized value leaked credential values: %s", sanitizedText)
	}
	if !strings.Contains(sanitizedText, `"protected":true`) {
		t.Fatalf("sanitized value should include protected marker: %s", sanitizedText)
	}
}

func TestRpaDesignerEvaluateConditionsWithRetryMatchesFirstSuccessfulPath(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{"status": "ready"},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	config := map[string]any{
		"conditions": []any{
			map[string]any{
				"id":   "path-a",
				"name": "Path A",
				"conditions": []any{
					map[string]any{
						"id": "or-1",
						"conditions": []any{
							map[string]any{
								"id": "and-1",
								"items": []any{
									map[string]any{"category": "value", "type": "value", "data": map[string]any{"value": "{{variables.status}}"}},
									map[string]any{"category": "compare", "type": "eq"},
									map[string]any{"category": "value", "type": "value", "data": map[string]any{"value": "blocked"}},
								},
							},
						},
					},
				},
			},
			map[string]any{
				"id":   "path-b",
				"name": "Path B",
				"conditions": []any{
					map[string]any{
						"id": "or-2",
						"conditions": []any{
							map[string]any{
								"id": "and-2",
								"items": []any{
									map[string]any{"category": "value", "type": "value", "data": map[string]any{"value": "{{variables.status}}"}},
									map[string]any{"category": "compare", "type": "eq"},
									map[string]any{"category": "value", "type": "value", "data": map[string]any{"value": "ready"}},
								},
							},
						},
					},
				},
			},
		},
	}

	result, err := app.rpaDesignerEvaluateConditionsWithRetry(context.Background(), nil, config, runCtx)
	if err != nil {
		t.Fatalf("evaluate conditions failed: %v", err)
	}
	if !result.Match || result.PathID != "path-b" || result.PathIndex != 1 {
		t.Fatalf("expected path-b match, got match=%v path=%s index=%d", result.Match, result.PathID, result.PathIndex)
	}
	if result.Attempts != 1 {
		t.Fatalf("expected one attempt, got %d", result.Attempts)
	}
}

func TestRpaDesignerEvaluateConditionsWithRetryCountsAttempts(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{"ready": false},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	config := map[string]any{
		"retryConditions": true,
		"retryCount":      2,
		"retryTimeout":    0,
		"conditions": []any{
			map[string]any{
				"id": "path-a",
				"conditions": []any{
					map[string]any{
						"id": "or-1",
						"conditions": []any{
							map[string]any{
								"id": "and-1",
								"items": []any{
									map[string]any{"category": "value", "type": "value", "data": map[string]any{"value": "{{variables.ready}}"}},
									map[string]any{"category": "compare", "type": "itr"},
								},
							},
						},
					},
				},
			},
		},
	}

	result, err := app.rpaDesignerEvaluateConditionsWithRetry(context.Background(), nil, config, runCtx)
	if err != nil {
		t.Fatalf("evaluate conditions failed: %v", err)
	}
	if result.Match {
		t.Fatalf("expected no match")
	}
	if result.Attempts != 3 {
		t.Fatalf("expected initial attempt plus two retries, got %d", result.Attempts)
	}
}

func TestRpaDesignerEvaluateLegacyConditionPath(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{"text": "hello world"},
		LastOK:     true,
	}

	ok, _, err := app.rpaDesignerEvaluateLegacyConditionPath(context.Background(), nil, map[string]any{
		"id":           "legacy-a",
		"type":         "()",
		"compareValue": "{{last.text}}",
		"value":        "world",
	}, runCtx)
	if err != nil {
		t.Fatalf("legacy condition failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected legacy condition to match")
	}
}

func TestRpaDesignerNextEdgeUsesFallbackForFalseBranch(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		LastOutput: map[string]interface{}{"conditionMet": false},
	}
	edge, ok := app.rpaDesignerNextEdge(context.Background(), rpaDesignerTargetSession{}, []rpaDesignerWorkflowEdge{
		{ID: "normal", EdgeType: "normal", Target: "next"},
		{ID: "fallback", EdgeType: "fallback", Target: "fallback-node"},
	}, runCtx)
	if !ok {
		t.Fatalf("expected next edge")
	}
	if edge.ID != "fallback" {
		t.Fatalf("expected fallback edge, got %s", edge.ID)
	}
}

func TestRpaDesignerParseKeySequenceWithModifiers(t *testing.T) {
	stroke, ok := rpaDesignerParseKeySequence("Ctrl+Shift+K")
	if !ok {
		t.Fatalf("expected key sequence to parse")
	}
	if stroke.Key != "K" || stroke.Code != "KeyK" || stroke.KeyCode != 75 {
		t.Fatalf("unexpected key definition: %+v", stroke)
	}
	if stroke.Modifiers != 10 {
		t.Fatalf("expected ctrl+shift modifiers, got %d", stroke.Modifiers)
	}
	if stroke.Text != "" {
		t.Fatalf("expected no text for ctrl shortcut, got %q", stroke.Text)
	}
}

func TestRpaDesignerDecodeDataURL(t *testing.T) {
	output, err := rpaDesignerDecodeDataURL("data:text/plain;base64,aGVsbG8=")
	if err != nil {
		t.Fatalf("decode data url failed: %v", err)
	}
	if output["contentType"] != "text/plain" {
		t.Fatalf("unexpected content type: %v", output["contentType"])
	}
	if output["bytes"] != 5 {
		t.Fatalf("expected 5 bytes, got %v", output["bytes"])
	}
	if output["dataBase64"] != "aGVsbG8=" {
		t.Fatalf("unexpected base64 payload: %v", output["dataBase64"])
	}
}

func TestRpaDesignerURLMatchesFilterSupportsAutomaPatterns(t *testing.T) {
	if !rpaDesignerURLMatchesFilter("https://example.com/report/1", "https://example.com/*") {
		t.Fatalf("expected wildcard match pattern to match")
	}
	if !rpaDesignerURLMatchesFilter("https://sub.example.com/report", "https://*.example.com/*") {
		t.Fatalf("expected subdomain wildcard to match")
	}
	if rpaDesignerURLMatchesFilter("https://example.org/report", "https://example.com/*") {
		t.Fatalf("did not expect unrelated host to match")
	}
	if !rpaDesignerURLMatchesFilter("https://anything.test/", "<all_urls>") {
		t.Fatalf("expected <all_urls> to match")
	}
}

func TestRpaDesignerSafeFilenameStripsPathAndInvalidChars(t *testing.T) {
	got := rpaDesignerSafeFilename(`..\report:today?.csv`)
	if got != "report_today_.csv" {
		t.Fatalf("unexpected safe filename %q", got)
	}
}

func TestRpaDesignerDataRunnerVariableOperations(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	_, err := rpaDesignerRunInsertData(map[string]any{
		"dataList": []any{
			map[string]any{"type": "variable", "name": "items", "value": `["a","b","c"]`},
			map[string]any{"type": "table", "name": "name", "value": "Alice"},
			map[string]any{"type": "table", "name": "score", "value": "number::2"},
		},
	}, runCtx)
	if err != nil {
		t.Fatalf("insert data failed: %v", err)
	}
	if len(rpaDesignerRunTable(runCtx)) != 1 {
		t.Fatalf("expected one table row")
	}
	if _, err := rpaDesignerRunIncreaseVariable(map[string]any{"variableName": "score", "increaseBy": 3}, runCtx); err != nil {
		t.Fatalf("increase variable failed: %v", err)
	}
	if runCtx.Variables["score"] != float64(3) {
		t.Fatalf("expected score to be 3, got %#v", runCtx.Variables["score"])
	}
	output, err := rpaDesignerRunSliceVariable(map[string]any{"variableName": "items", "startIdxEnabled": true, "startIndex": 1, "endIdxEnabled": true, "endIndex": 3}, runCtx)
	if err != nil {
		t.Fatalf("slice variable failed: %v", err)
	}
	sliced, ok := output["value"].([]interface{})
	if !ok || len(sliced) != 2 || sliced[0] != "b" || sliced[1] != "c" {
		t.Fatalf("unexpected slice output: %#v", output["value"])
	}
}

func TestRpaDesignerLoopDataNumbersAndBreakpoint(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	node := rpaDesignerWorkflowNode{
		ID:   "loop-node",
		Type: "loop-data",
		Config: map[string]any{
			"loopId":      "numbers",
			"loopThrough": "numbers",
			"fromNumber":  1,
			"toNumber":    2,
		},
	}
	first, err := app.rpaDesignerRunLoopData(context.Background(), nil, node, runCtx)
	if err != nil {
		t.Fatalf("loop data first failed: %v", err)
	}
	if !boolFromAny(first["conditionMet"]) || first["value"] != 1 {
		t.Fatalf("unexpected first loop output: %#v", first)
	}
	breakpoint, err := app.rpaDesignerRunLoopBreakpoint(context.Background(), map[string]any{"loopId": "numbers"}, runCtx)
	if err != nil {
		t.Fatalf("loop breakpoint failed: %v", err)
	}
	if !boolFromAny(breakpoint["conditionMet"]) {
		t.Fatalf("expected loop breakpoint to continue: %#v", breakpoint)
	}
	second, err := app.rpaDesignerRunLoopData(context.Background(), nil, node, runCtx)
	if err != nil {
		t.Fatalf("loop data second failed: %v", err)
	}
	if !boolFromAny(second["conditionMet"]) || second["value"] != 2 {
		t.Fatalf("unexpected second loop output: %#v", second)
	}
	done, err := app.rpaDesignerRunLoopBreakpoint(context.Background(), map[string]any{"loopId": "numbers"}, runCtx)
	if err != nil {
		t.Fatalf("loop breakpoint done failed: %v", err)
	}
	if boolFromAny(done["conditionMet"]) {
		t.Fatalf("expected loop breakpoint to stop: %#v", done)
	}
}

func TestRpaDesignerRegexVariableReplace(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{"title": "Order 123"},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	output, err := rpaDesignerRunRegexVariable(map[string]any{
		"variableName": "title",
		"method":       "replace",
		"expression":   `\d+`,
		"replaceVal":   "456",
		"flag":         []any{"g"},
	}, runCtx)
	if err != nil {
		t.Fatalf("regex variable failed: %v", err)
	}
	if output["value"] != "Order 456" || runCtx.Variables["title"] != "Order 456" {
		t.Fatalf("unexpected regex output: %#v variables=%#v", output, runCtx.Variables)
	}
}

func TestRpaDesignerExportDataJSONAndCSV(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{"items": []interface{}{map[string]interface{}{"name": "Alice", "score": 7}}},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	jsonOutput, err := rpaDesignerRunExportData(map[string]any{
		"dataToExport": "variable",
		"variableName": "items",
		"type":         "json",
		"name":         "items",
	}, runCtx)
	if err != nil {
		t.Fatalf("json export failed: %v", err)
	}
	if jsonOutput["filename"] != "items.json" || !strings.Contains(stringFromAny(jsonOutput["data"]), `"name": "Alice"`) {
		t.Fatalf("unexpected json export output: %#v", jsonOutput)
	}

	csvOutput, err := rpaDesignerRunExportData(map[string]any{
		"dataToExport": "variable",
		"variableName": "items",
		"type":         "csv",
		"name":         "items",
		"addBOMHeader": false,
	}, runCtx)
	if err != nil {
		t.Fatalf("csv export failed: %v", err)
	}
	csvText := stringFromAny(csvOutput["data"])
	if csvOutput["filename"] != "items.csv" || !strings.Contains(csvText, "name,score") || !strings.Contains(csvText, "Alice,7") {
		t.Fatalf("unexpected csv export output: %#v", csvOutput)
	}
}

func TestRpaDesignerClipboardAndParameterPromptUseRuntimeVariables(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	if _, err := app.rpaDesignerRunClipboard(context.Background(), &rpaDesignerTargetSession{}, map[string]any{
		"type":       "insert",
		"dataToCopy": "hello",
	}, runCtx); err != nil {
		t.Fatalf("clipboard insert failed: %v", err)
	}
	clipboardOutput, err := app.rpaDesignerRunClipboard(context.Background(), &rpaDesignerTargetSession{}, map[string]any{
		"type":           "get",
		"assignVariable": true,
		"variableName":   "copied",
	}, runCtx)
	if err != nil {
		t.Fatalf("clipboard get failed: %v", err)
	}
	if clipboardOutput["value"] != "hello" || clipboardOutput["variable:copied"] != "hello" {
		t.Fatalf("unexpected clipboard output: %#v", clipboardOutput)
	}

	paramOutput, err := rpaDesignerRunParameterPrompt(context.Background(), map[string]any{
		"parameters": []any{
			map[string]any{"name": "count", "defaultValue": "number::3"},
			map[string]any{"name": "enabled", "defaultValue": "boolean::true"},
		},
	}, runCtx)
	if err != nil {
		t.Fatalf("parameter prompt failed: %v", err)
	}
	if runCtx.Variables["count"] != float64(3) || runCtx.Variables["enabled"] != true {
		t.Fatalf("unexpected parameter variables: output=%#v variables=%#v", paramOutput, runCtx.Variables)
	}
}

func TestRpaDesignerBlocksGroupRunsInlineNodes(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{"previous": true},
		LastOK:     true,
	}
	node := rpaDesignerWorkflowNode{
		ID:   "group",
		Type: "blocks-group",
		Config: map[string]any{
			"blocks": []any{
				map[string]any{"itemId": "note-1", "id": "note", "data": map[string]any{}},
				map[string]any{"itemId": "delay-1", "id": "delay", "data": map[string]any{"time": 1}},
			},
		},
	}
	output, err := app.rpaDesignerRunBlocksGroup(context.Background(), &rpaDesignerTargetSession{}, node, runCtx)
	if err != nil {
		t.Fatalf("blocks group failed: %v", err)
	}
	if output["groupSteps"] != 2 {
		t.Fatalf("expected two group steps, got %#v", output)
	}
}

func TestRpaDesignerBlocksGroupRunsPackageDefinition(t *testing.T) {
	db, err := database.NewDB(filepath.Join(t.TempDir(), "rpa-designer-package-test.db"))
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	if err := db.Migrate(); err != nil {
		t.Fatalf("migrate db: %v", err)
	}
	dao := rpa.NewSQLiteDAO(db.GetConn())
	workflow, err := dao.CreateWorkflow(rpa.WorkflowInput{
		Name:           "package workflow",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[],"edges":[],"variables":{},"settings":{}}`,
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	pkg, err := dao.SaveDesignerPackage(rpa.DesignerPackageInput{
		WorkflowID:     workflow.WorkflowID,
		Name:           "登录模块",
		PackageType:    "blocks-group",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[{"id":"note-1","type":"note","label":"注释","config":{}},{"id":"delay-1","type":"delay","label":"延迟","config":{"time":1}}],"edges":[{"id":"edge-1","source":"note-1","target":"delay-1","edgeType":"normal"}],"variables":{},"settings":{}}`,
	})
	if err != nil {
		t.Fatalf("save package: %v", err)
	}
	app := &App{rpaDAO: dao}
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
		WorkflowID: workflow.WorkflowID,
	}
	node := rpaDesignerWorkflowNode{
		ID:   "group",
		Type: "blocks-group",
		Config: map[string]any{
			"packageId": pkg.PackageID,
		},
	}
	output, err := app.rpaDesignerRunBlocksGroup(context.Background(), &rpaDesignerTargetSession{}, node, runCtx)
	if err != nil {
		t.Fatalf("blocks group package failed: %v", err)
	}
	if output["source"] != "package" || output["packageId"] != pkg.PackageID || output["groupSteps"] != 2 {
		t.Fatalf("unexpected package output: %#v", output)
	}

	node.Type = "block-package"
	output, err = app.rpaDesignerRunBlocksGroup(context.Background(), &rpaDesignerTargetSession{}, node, runCtx)
	if err != nil {
		t.Fatalf("block package failed: %v", err)
	}
	if output["source"] != "package" || output["packageId"] != pkg.PackageID {
		t.Fatalf("unexpected block package output: %#v", output)
	}
}

func TestRpaDesignerWorkflowStateStopsCurrentRun(t *testing.T) {
	output, err := rpaDesignerRunWorkflowState(map[string]any{"type": "stop-current"}, &rpaDesignerRunContext{})
	if err != nil {
		t.Fatalf("workflow state failed: %v", err)
	}
	if !boolFromAny(output["stopWorkflow"]) {
		t.Fatalf("expected workflow state to stop current workflow: %#v", output)
	}
}

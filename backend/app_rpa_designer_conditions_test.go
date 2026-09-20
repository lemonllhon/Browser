package backend

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"trace-browser/backend/internal/database"
	"trace-browser/backend/internal/rpa"
	"trace-browser/backend/internal/transport/protoipc"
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

func TestRpaDesignerWorkflowCallConfigMapsAutomaExecWorkflowOptions(t *testing.T) {
	config := rpaDesignerWorkflowCallConfig(map[string]any{
		"id":      "workflow-child",
		"refKey":  "child-result",
		"data":    map[string]any{"sku": "SKU-1"},
		"ignored": "",
	})

	if got := stringFromAny(config["workflowId"]); got != "workflow-child" {
		t.Fatalf("expected workflowId from id, got %q", got)
	}
	if got := stringFromAny(config["executeId"]); got != "child-result" {
		t.Fatalf("expected executeId from refKey, got %q", got)
	}
	if data := anyMapFromAny(config["data"]); data["sku"] != "SKU-1" {
		t.Fatalf("expected data payload to be preserved, got %#v", config["data"])
	}
}

func TestRpaDesignerMapListAcceptsTypedMapSlice(t *testing.T) {
	calls := rpaDesignerMapList([]map[string]any{
		{"workflowId": "workflow-a"},
		{"workflowId": "workflow-b"},
	})

	if len(calls) != 2 || stringFromAny(calls[1]["workflowId"]) != "workflow-b" {
		t.Fatalf("expected typed workflow call slice to be preserved, got %#v", calls)
	}
}

func TestRpaDesignerJavaScriptCodeExpressionSupportsAutomaFetchResourceObject(t *testing.T) {
	script := rpaDesignerJavaScriptCodeExpression(map[string]any{
		"code": "return automaFetch('json', { url: 'https://example.test/api', method: 'POST' })",
	})

	for _, needle := range []string{
		"automaFetch resource.url is required",
		"const response = await fetch(url, request)",
		`validType.has(type)`,
	} {
		if !strings.Contains(script, needle) {
			t.Fatalf("javascript code expression missing %q", needle)
		}
	}
}

func TestRpaDesignerJavaScriptCodeExpressionUsesAutomaRefDataAndNextBlockSemantics(t *testing.T) {
	script := rpaDesignerJavaScriptCodeExpression(map[string]any{
		"code": "automaNextBlock({ ok: true }, false); return automaRefData('last', '$last.total')",
	})

	for _, needle := range []string{
		"function findData",
		`textPath.startsWith("$last")`,
		"nextPayloads: nextCalls.map((item) => item.data)",
		"nextBlocks: nextCalls",
		"insert: insert !== false",
		"workflow: refData.workflow",
		"globalData: refData.globalData",
	} {
		if !strings.Contains(script, needle) {
			t.Fatalf("javascript code expression missing %q", needle)
		}
	}
}

func TestRpaDesignerJavaScriptRefDataIncludesAutomaReferenceDomains(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		WorkflowID: "workflow-main",
		Variables: map[string]interface{}{
			"keyword":       "phone",
			"__globalData":  map[string]interface{}{"tenant": "cn"},
			"__dataColumns": []interface{}{"name", "price"},
			"__table":       []interface{}{map[string]interface{}{"name": "item-a"}},
			"__workflows":   map[string]interface{}{"child": map[string]interface{}{"ok": true}},
		},
		LastOutput: map[string]interface{}{"total": 2},
	}

	refData := rpaDesignerJavaScriptRefData(runCtx)
	if stringFromAny(anyMapFromAny(refData["workflow"])["workflowId"]) != "workflow-main" {
		t.Fatalf("workflow refData missing workflow id: %#v", refData["workflow"])
	}
	if anyMapFromAny(refData["globalData"])["tenant"] != "cn" {
		t.Fatalf("globalData refData missing tenant: %#v", refData["globalData"])
	}
	if len(anySliceFromAny(refData["dataColumns"])) != 2 {
		t.Fatalf("dataColumns refData missing columns: %#v", refData["dataColumns"])
	}
	if len(rpaDesignerTableFromAny(refData["table"])) != 1 {
		t.Fatalf("table refData missing rows: %#v", refData["table"])
	}
	if anyMapFromAny(refData["workflows"])["child"] == nil {
		t.Fatalf("workflows refData missing child result: %#v", refData["workflows"])
	}
}

func TestRpaDesignerCreateElementExpressionIncludesAutomaHelpers(t *testing.T) {
	script := rpaDesignerCreateElementExpression(map[string]any{
		"selector":   "body",
		"javascript": "automaSetVariable('created', true); automaExecWorkflow({ id: 'child' })",
		"__refData":  map[string]any{"variables": map[string]any{"seed": "ok"}},
	})

	for _, needle := range []string{
		"function automaSetVariable",
		"function automaRefData",
		"function automaExecWorkflow",
		"assignedVariables",
		"workflowCalls",
		`Function("target", "config", "automaSetVariable", "automaRefData", "automaExecWorkflow", javascript)`,
		"Trace Designer 会在当前创建元素节点结束后执行该子 workflow",
	} {
		if !strings.Contains(script, needle) {
			t.Fatalf("create element expression missing %q", needle)
		}
	}
}

func TestRpaDesignerChildWorkflowVariablesAcceptAutomaExecWorkflowPayload(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"tenant":       "parent",
			"__globalData": map[string]interface{}{"region": "us"},
		},
	}
	vars := rpaDesignerChildWorkflowVariables(map[string]any{
		"variables":           map[string]any{"orderId": "A-100"},
		"data":                map[string]any{"sku": "SKU-1"},
		"globalData":          map[string]any{"region": "cn", "locale": "zh-CN"},
		"insertAllGlobalData": true,
	}, runCtx)

	if vars["orderId"] != "A-100" || vars["sku"] != "SKU-1" {
		t.Fatalf("expected variables/data payload to be merged, got %#v", vars)
	}
	globalData := anyMapFromAny(vars["__globalData"])
	if globalData["region"] != "cn" || globalData["locale"] != "zh-CN" {
		t.Fatalf("expected explicit globalData to override parent values, got %#v", globalData)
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
		"loops": map[string]interface{}{"loop-a": map[string]interface{}{"index": 1}},
		"clickTargetPools": map[string]interface{}{
			"items": map[string]interface{}{
				"index":   1,
				"targets": []interface{}{map[string]interface{}{"status": "pending", "href": "https://item.taobao.com/item.htm?id=100"}},
			},
		},
		"detailResults": []interface{}{
			map[string]interface{}{
				"itemId": "100",
				"skus":   []interface{}{map[string]interface{}{"price": "19.8", "disabled": false}},
			},
		},
		"lastSkus": []interface{}{
			map[string]interface{}{"price": "19.8", "disabled": false},
		},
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
	if clickTargetPools, ok := allVariables["__clickTargetPools"].(map[string]interface{}); !ok || len(clickTargetPools) != 1 {
		t.Fatalf("allVariables missing __clickTargetPools: %#v", allVariables)
	}
	if detailResults, ok := allVariables["__detailResults"].([]interface{}); !ok || len(detailResults) != 1 {
		t.Fatalf("allVariables missing __detailResults: %#v", allVariables)
	}
	if lastSkus, ok := allVariables["__lastSkus"].([]interface{}); !ok || len(lastSkus) != 1 {
		t.Fatalf("allVariables missing __lastSkus: %#v", allVariables)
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
	if clickTargetPools, ok := restored["__clickTargetPools"].(map[string]interface{}); !ok || len(clickTargetPools) != 1 {
		t.Fatalf("restored variables missing __clickTargetPools: %#v", restored)
	}
	if detailResults, ok := restored["__detailResults"].([]interface{}); !ok || len(detailResults) != 1 {
		t.Fatalf("restored variables missing __detailResults: %#v", restored)
	}
	if lastSkus, ok := restored["__lastSkus"].([]interface{}); !ok || len(lastSkus) != 1 {
		t.Fatalf("restored variables missing __lastSkus: %#v", restored)
	}
	if globalData, ok := restored["__globalData"].(map[string]interface{}); !ok || globalData["tenant"] != "demo" {
		t.Fatalf("restored variables missing __globalData: %#v", restored)
	}
}

func TestRpaDesignerFrameOffsetSynthesizesSelectorCoordinates(t *testing.T) {
	result := &RpaElementSelectorResult{
		Picked:          true,
		FrameURL:        "https://pay.example.test/form",
		PageURL:         "https://pay.example.test/form",
		PageTitle:       "Frame",
		CoordinateSpace: "target-viewport",
		BoundingRect: map[string]any{
			"x":       10.0,
			"y":       20.0,
			"left":    10.0,
			"top":     20.0,
			"right":   50.0,
			"bottom":  70.0,
			"centerX": 30.0,
			"centerY": 45.0,
		},
		SelectorCandidates: []map[string]any{
			{
				"selector": ".pay",
				"rects": []any{
					map[string]any{
						"left":    12.0,
						"top":     22.0,
						"right":   42.0,
						"bottom":  62.0,
						"centerX": 27.0,
						"centerY": 42.0,
					},
				},
				"selectorAction": map[string]any{
					"clickPoint": map[string]any{"x": 27.0, "y": 42.0},
				},
			},
		},
		SelectorAction: map[string]any{
			"clickPoint": map[string]any{"x": 30.0, "y": 45.0},
		},
	}
	offset := rpaDesignerFrameViewportOffset{
		Matched:       true,
		X:             100,
		Y:             200,
		Width:         640,
		Height:        480,
		ParentScrollX: 5,
		ParentScrollY: 7,
		FrameID:       "frame-1",
		FrameURL:      "https://pay.example.test/form",
		ParentURL:     "https://shop.example.test/checkout",
		ParentTitle:   "Checkout",
		Selector:      "iframe[name=\"pay\"]",
		Src:           "https://pay.example.test/form",
		Source:        "test",
	}

	rpaDesignerApplyFrameOffsetToSelectorResult(result, offset)

	if result.CoordinateSpace != "top-page-viewport" {
		t.Fatalf("coordinate space not synthesized: %#v", result.CoordinateSpace)
	}
	if result.PageURL != "https://shop.example.test/checkout" || result.PageTitle != "Checkout" {
		t.Fatalf("parent page metadata not applied: url=%s title=%s", result.PageURL, result.PageTitle)
	}
	if got := floatFromAny(result.BoundingRect["left"]); got != 110 {
		t.Fatalf("expected synthesized left 110, got %v", got)
	}
	if got := floatFromAny(result.BoundingRect["pageX"]); got != 115 {
		t.Fatalf("expected synthesized pageX 115, got %v", got)
	}
	if got := stringFromAny(result.BoundingRect["coordinateSpace"]); got != "top-page-viewport" {
		t.Fatalf("bounding rect missing coordinate space: %#v", result.BoundingRect)
	}
	if len(result.FramePath) != 1 || stringFromAny(result.FramePath[0]["selector"]) != "iframe[name=\"pay\"]" {
		t.Fatalf("frame path not synthesized: %#v", result.FramePath)
	}
	rects := anyMapSliceFromAny(result.SelectorCandidates[0]["rects"])
	if len(rects) != 1 || floatFromAny(rects[0]["left"]) != 112 {
		t.Fatalf("candidate rects not offset: %#v", rects)
	}
	action := anyMapFromAny(result.SelectorAction)
	clickPoint := anyMapFromAny(action["clickPoint"])
	if floatFromAny(clickPoint["x"]) != 130 || floatFromAny(clickPoint["pageX"]) != 135 {
		t.Fatalf("selector action click point not offset: %#v", clickPoint)
	}
}

func TestRpaDesignerExecutionConfigUsesSelectorTargetProvenance(t *testing.T) {
	config := map[string]any{
		"selector": ".pay",
		"lastSelectorPick": map[string]any{
			"target": map[string]any{
				"targetId":  "iframe-target-1",
				"targetUrl": "https://pay.example.test/form",
			},
		},
	}

	if got := rpaDesignerSelectorTargetIDFromConfig(config); got != "iframe-target-1" {
		t.Fatalf("unexpected target id: %q", got)
	}
	if got := rpaDesignerSelectorTargetURLFromConfig(config); got != "https://pay.example.test/form" {
		t.Fatalf("unexpected target url: %q", got)
	}
	if !rpaDesignerConfigHasFrameContext(config) {
		t.Fatalf("selector target should be treated as frame-aware context")
	}
}

func TestRpaDesignerTargetURLCandidatesIncludeFramePathFallback(t *testing.T) {
	config := map[string]any{
		"selectorTarget": map[string]any{
			"targetUrl": "https://pay.example.test/form#step-1",
			"pageUrl":   "https://shop.example.test/checkout",
		},
		"framePath": []map[string]any{
			{"selector": "iframe[name='pay']", "frameUrl": "https://pay.example.test/form#step-2"},
			{"selector": "iframe[name='inner']", "src": "https://inner.example.test/card"},
		},
	}

	candidates := rpaDesignerSelectorTargetURLCandidatesFromConfig(config)
	if len(candidates) < 3 {
		t.Fatalf("expected target and frame path URL candidates, got %#v", candidates)
	}
	if candidates[0] != "https://pay.example.test/form#step-1" {
		t.Fatalf("target URL should stay first, got %#v", candidates)
	}
	if candidates[1] != "https://shop.example.test/checkout" {
		t.Fatalf("page URL should be preserved after target URL, got %#v", candidates)
	}
	if candidates[2] != "https://pay.example.test/form#step-2" {
		t.Fatalf("frame path URL should be used as fallback, got %#v", candidates)
	}
}

func TestRpaDesignerFindTargetByURLCandidatesHandlesStaleTargetId(t *testing.T) {
	targets := []windowSyncTarget{
		{Id: "page-1", Type: "page", Url: "https://shop.example.test/checkout"},
		{Id: "iframe-new", Type: "iframe", Url: "https://pay.example.test/form#step-2", BrowserSession: true},
	}
	candidates := []string{"https://pay.example.test/form#step-1"}

	target, matchedURL, ok := rpaDesignerFindTargetByURLCandidates(targets, candidates)
	if !ok {
		t.Fatalf("expected URL fallback to match target")
	}
	if target.Id != "iframe-new" || matchedURL != "https://pay.example.test/form#step-1" {
		t.Fatalf("unexpected fallback target=%#v matchedURL=%s", target, matchedURL)
	}
}

func TestRpaDesignerApplySelectorProbeMatchUsesCandidateFallback(t *testing.T) {
	config := map[string]any{
		"selector": "#old-pay-button",
		"findBy":   "cssSelector",
	}
	output := map[string]interface{}{
		"ok":             true,
		"found":          true,
		"selector":       "[data-testid='pay']",
		"findBy":         "cssSelector",
		"fallbackUsed":   true,
		"source":         "candidate",
		"candidateIndex": 2,
		"candidateLabel": "data-testid",
		"framePath": []any{
			map[string]any{"selector": "iframe[name='checkout']", "frameUrl": "https://pay.example.test/frame"},
		},
		"shadowPath": []any{
			map[string]any{"hostSelector": "payment-widget"},
		},
		"selectorAction": map[string]any{"actionHint": "click"},
	}

	rpaDesignerApplySelectorProbeMatch(config, output)

	if got := stringFromAny(config["selector"]); got != "[data-testid='pay']" {
		t.Fatalf("selector was not updated from fallback: %#v", config)
	}
	if got := stringFromAny(config["selectorFallbackOriginal"]); got != "#old-pay-button" {
		t.Fatalf("original selector not preserved: %#v", config)
	}
	if !boolFromAny(config["selectorFallbackUsed"]) || intFromAny(config["selectorFallbackIndex"]) != 2 {
		t.Fatalf("fallback metadata missing: %#v", config)
	}
	if len(anyMapSliceFromAny(config["framePath"])) != 1 || len(anyMapSliceFromAny(config["shadowPath"])) != 1 {
		t.Fatalf("fallback path metadata not applied: %#v", config)
	}
	if stringFromAny(anyMapFromAny(config["selectorAction"])["actionHint"]) != "click" {
		t.Fatalf("selector action not applied: %#v", config)
	}
}

func TestRpaDesignerApplySelectorProbeMatchClearsStaleFramePath(t *testing.T) {
	config := map[string]any{
		"selector":  "#old",
		"findBy":    "cssSelector",
		"framePath": []map[string]any{{"selector": "iframe[name='stale']"}},
	}
	output := map[string]interface{}{
		"ok":             true,
		"found":          true,
		"selector":       "[data-testid='top-level']",
		"findBy":         "cssSelector",
		"fallbackUsed":   true,
		"source":         "lastSelectorRepairPick",
		"candidateIndex": -1,
		"framePath":      []any{},
		"shadowPath":     []any{},
	}

	rpaDesignerApplySelectorProbeMatch(config, output)

	if got := len(anyMapSliceFromAny(config["framePath"])); got != 0 {
		t.Fatalf("stale frame path should be cleared by top-level fallback, got %#v", config["framePath"])
	}
	if got := len(anyMapSliceFromAny(config["shadowPath"])); got != 0 {
		t.Fatalf("stale shadow path should be cleared by top-level fallback, got %#v", config["shadowPath"])
	}
	if stringFromAny(config["selectorFallbackSource"]) != "lastSelectorRepairPick" {
		t.Fatalf("fallback source not preserved: %#v", config)
	}
}

func TestRpaDesignerAttachFrameAwareOutputAddsSelectorFallbackSummary(t *testing.T) {
	config := map[string]any{
		"selector":                 "[data-testid='pay']",
		"findBy":                   "cssSelector",
		"selectorFallbackUsed":     true,
		"selectorFallbackOriginal": "#old-pay-button",
		"selectorFallbackSource":   "candidate",
		"selectorFallbackIndex":    1,
		"selectorFallbackLabel":    "data-testid",
		"framePath":                []map[string]any{{"selector": "iframe[name='checkout']"}},
	}
	output := rpaDesignerAttachFrameAwareOutput(map[string]interface{}{"ok": true}, map[string]interface{}{
		"frameAware":    true,
		"targetMatched": "target-url",
		"__execConfig":  config,
	})
	frameAware := anyMapFromAny(output["frameAware"])
	if _, leaked := frameAware["__execConfig"]; leaked {
		t.Fatalf("internal exec config leaked into frameAware output: %#v", frameAware)
	}
	fallback := anyMapFromAny(frameAware["selectorFallback"])
	if !boolFromAny(fallback["used"]) || stringFromAny(fallback["originalSelector"]) != "#old-pay-button" {
		t.Fatalf("selector fallback summary missing: %#v", frameAware)
	}
	if intFromAny(fallback["framePathDepth"]) != 1 {
		t.Fatalf("fallback frame depth missing: %#v", fallback)
	}
}

func TestRpaDesignerConfigForResolvedIframeTargetTrimsParentFramePath(t *testing.T) {
	config := map[string]any{
		"selector": "#pay",
		"framePath": []map[string]any{
			{"selector": "iframe[src*='pay']", "source": "cdp-frame-owner", "coordinateSpace": "top-page-viewport"},
			{"selector": "iframe[name='inner']"},
		},
		"selectorCandidates": []map[string]any{
			{
				"selector": ".candidate",
				"framePath": []map[string]any{
					{"selector": "iframe[src*='pay']", "source": "cdp-frame-owner", "coordinateSpace": "top-page-viewport"},
					{"selector": "iframe[name='inner']"},
				},
			},
		},
		"lastSelectorPick": map[string]any{
			"framePath": []map[string]any{
				{"selector": "iframe[src*='pay']", "source": "runtime-iframe-scan", "coordinateSpace": "top-page-viewport"},
				{"selector": "iframe[name='inner']"},
			},
		},
		"lastSelectorRepair": map[string]any{
			"pick": map[string]any{
				"framePath": []map[string]any{
					{"selector": "iframe[src*='pay']", "source": "cdp-frame-owner", "coordinateSpace": "top-page-viewport"},
					{"selector": "iframe[name='inner-repair']"},
				},
			},
		},
		"selectorRepairHistory": []map[string]any{
			{
				"pick": map[string]any{
					"framePath": []map[string]any{
						{"selector": "iframe[src*='pay']", "source": "cdp-frame-owner", "coordinateSpace": "top-page-viewport"},
						{"selector": "iframe[name='inner-history']"},
					},
				},
			},
		},
	}

	trimmed := rpaDesignerConfigForResolvedTarget(config, windowSyncTarget{Type: "iframe"})
	framePath := anyMapSliceFromAny(trimmed["framePath"])
	if len(framePath) != 1 || stringFromAny(framePath[0]["selector"]) != "iframe[name='inner']" {
		t.Fatalf("top-level iframe segment was not trimmed: %#v", framePath)
	}
	nested := anyMapFromAny(trimmed["lastSelectorPick"])
	nestedPath := anyMapSliceFromAny(nested["framePath"])
	if len(nestedPath) != 1 || stringFromAny(nestedPath[0]["selector"]) != "iframe[name='inner']" {
		t.Fatalf("nested iframe segment was not trimmed: %#v", nestedPath)
	}
	candidates := anyMapSliceFromAny(trimmed["selectorCandidates"])
	candidatePath := anyMapSliceFromAny(candidates[0]["framePath"])
	if len(candidatePath) != 1 || stringFromAny(candidatePath[0]["selector"]) != "iframe[name='inner']" {
		t.Fatalf("candidate frame path was not trimmed: %#v", candidatePath)
	}
	repairPick := anyMapFromAny(anyMapFromAny(trimmed["lastSelectorRepair"])["pick"])
	repairPath := anyMapSliceFromAny(repairPick["framePath"])
	if len(repairPath) != 1 || stringFromAny(repairPath[0]["selector"]) != "iframe[name='inner-repair']" {
		t.Fatalf("repair pick frame path was not trimmed: %#v", repairPath)
	}
	history := anyMapSliceFromAny(trimmed["selectorRepairHistory"])
	historyPick := anyMapFromAny(history[0]["pick"])
	historyPath := anyMapSliceFromAny(historyPick["framePath"])
	if len(historyPath) != 1 || stringFromAny(historyPath[0]["selector"]) != "iframe[name='inner-history']" {
		t.Fatalf("repair history frame path was not trimmed: %#v", historyPath)
	}
}

func TestRpaDesignerDOMHelpersIncludeFrameAndShadowResolvers(t *testing.T) {
	script := rpaDesignerDOMHelpersScript()
	for _, needle := range []string{"function rootContext", "framePath", "shadowPath", "findFrameElement", "host.shadowRoot", "segmentNumber", "bestScore", "lastSelectorRepair.pick", "selectorRepairHistory"} {
		if !strings.Contains(script, needle) {
			t.Fatalf("DOM helper missing %q", needle)
		}
	}
}

func TestRpaDesignerSelectorProbeExpressionIncludesCandidateFallback(t *testing.T) {
	script := rpaDesignerSelectorProbeExpression(map[string]any{
		"selector": "#old",
		"selectorCandidates": []map[string]any{
			{"kind": "cssSelector", "selector": "[data-testid='new']"},
		},
	})
	for _, needle := range []string{"selectorProbeConfigs", "fallbackUsed", "candidateLabel", "rootContext", "selectorRepairHistory", "lastSelectorRepairPick", "hasOwnProperty.call(candidate, \"framePath\")", "__framePathOverride", "matchedFramePath", "selectorRepairHistoryPickCandidates"} {
		if !strings.Contains(script, needle) {
			t.Fatalf("selector probe expression missing %q", needle)
		}
	}
}

func TestRpaDesignerSelectorContextUsesRepairHistoryForTargetFallback(t *testing.T) {
	config := map[string]any{
		"selector": "#old",
		"lastSelectorRepair": map[string]any{
			"pick": map[string]any{
				"selector": "#repair",
				"target": map[string]any{
					"targetId":  "repair-target",
					"targetUrl": "https://pay.example.test/repaired#step-1",
				},
				"framePath": []map[string]any{
					{"selector": "iframe[name='pay']", "frameUrl": "https://pay.example.test/repaired#step-2"},
				},
			},
		},
		"selectorRepairHistory": []map[string]any{
			{
				"pick": map[string]any{
					"selector": "#history",
					"target": map[string]any{
						"targetUrl": "https://pay.example.test/history",
					},
					"selectorCandidates": []map[string]any{
						{
							"selector": "[data-testid='history']",
							"framePath": []map[string]any{
								{"selector": "iframe[name='history']", "frameUrl": "https://history.example.test/frame"},
							},
						},
					},
				},
			},
		},
	}

	if got := rpaDesignerSelectorTargetIDFromConfig(config); got != "repair-target" {
		t.Fatalf("repair target id should be used, got %q", got)
	}
	if got := rpaDesignerSelectorTargetSourceFromConfig(config); got != "lastSelectorRepairPick" {
		t.Fatalf("repair pick should be reported as target source, got %q", got)
	}
	candidates := rpaDesignerSelectorTargetURLCandidatesFromConfig(config)
	for _, want := range []string{
		"https://pay.example.test/repaired#step-1",
		"https://pay.example.test/repaired#step-2",
		"https://pay.example.test/history",
		"https://history.example.test/frame",
	} {
		if !stringSliceContains(candidates, want) {
			t.Fatalf("missing URL candidate %s in %#v", want, candidates)
		}
	}
	if !rpaDesignerConfigHasFrameContext(config) {
		t.Fatalf("repair path should be treated as frame-aware context")
	}
}

func TestRpaDesignerFrameOffsetDecoratesRecorderEvent(t *testing.T) {
	event := map[string]any{
		"type":      "click",
		"framePath": []any{map[string]any{"inaccessible": true}},
	}
	offset := rpaDesignerFrameViewportOffset{
		Matched:   true,
		X:         80,
		Y:         120,
		FrameID:   "frame-rec",
		FrameURL:  "https://frame.example.test",
		Selector:  "#frame",
		Source:    "test",
		ParentURL: "https://parent.example.test",
	}

	rpaDesignerDecorateRecorderEventFrame(event, offset)

	if stringFromAny(event["coordinateSpace"]) != "top-page-viewport" {
		t.Fatalf("recorder event missing coordinate space: %#v", event)
	}
	framePath := anyMapSliceFromAny(event["framePath"])
	if len(framePath) != 1 || stringFromAny(framePath[0]["selector"]) != "#frame" {
		t.Fatalf("recorder frame path not synthesized: %#v", framePath)
	}
	frameOffset := anyMapFromAny(event["frameOffset"])
	if floatFromAny(frameOffset["x"]) != 80 || stringFromAny(frameOffset["frameId"]) != "frame-rec" {
		t.Fatalf("recorder frame offset not attached: %#v", frameOffset)
	}
}

func TestRpaDesignerFrameOffsetHelpers(t *testing.T) {
	if !rpaDesignerSameFrameURL("https://example.test/pay#step1", "https://example.test/pay#step2") {
		t.Fatalf("expected frame URL comparison to ignore hash")
	}
	x, y, width, height, ok := rpaDesignerRectFromBoxModel(map[string]any{
		"content": []any{10.0, 20.0, 110.0, 20.0, 110.0, 70.0, 10.0, 70.0},
	})
	if !ok || x != 10 || y != 20 || width != 100 || height != 50 {
		t.Fatalf("unexpected box model rect: x=%v y=%v width=%v height=%v ok=%v", x, y, width, height, ok)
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

func TestRpaDesignerNextEdgeUsesConditionFalseForFalseBranch(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		LastOutput: map[string]interface{}{"conditionMet": false},
	}
	edge, ok := app.rpaDesignerNextEdge(context.Background(), rpaDesignerTargetSession{}, []rpaDesignerWorkflowEdge{
		{ID: "normal", EdgeType: "normal", Target: "next"},
		{ID: "fallback", EdgeType: "fallback", Target: "fallback-node"},
		{ID: "false", EdgeType: "condition-false", Target: "false-node"},
	}, runCtx)
	if !ok {
		t.Fatalf("expected next edge")
	}
	if edge.ID != "false" {
		t.Fatalf("expected condition-false edge, got %s", edge.ID)
	}
}

func TestRpaDesignerNextEdgeDoesNotUseFallbackForFalseBranch(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		LastOutput: map[string]interface{}{"conditionMet": false},
	}
	_, ok := app.rpaDesignerNextEdge(context.Background(), rpaDesignerTargetSession{}, []rpaDesignerWorkflowEdge{
		{ID: "fallback", EdgeType: "fallback", Target: "fallback-node"},
	}, runCtx)
	if ok {
		t.Fatalf("fallback edge should be reserved for failed nodes, not condition false")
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

func TestRpaDesignerParseKeySequenceExtendedKeyboard(t *testing.T) {
	cases := []struct {
		sequence string
		key      string
		code     string
		keyCode  int
		text     string
	}{
		{sequence: "F13", key: "F13", code: "F13", keyCode: 124, text: ""},
		{sequence: "NumpadEnter", key: "Enter", code: "NumpadEnter", keyCode: 13, text: "\r"},
		{sequence: "Ctrl+NumpadAdd", key: "+", code: "NumpadAdd", keyCode: 107, text: ""},
		{sequence: "Ctrl+Slash", key: "/", code: "Slash", keyCode: 191, text: ""},
		{sequence: "Shift+Slash", key: "?", code: "Slash", keyCode: 191, text: "?"},
		{sequence: "ContextMenu", key: "ContextMenu", code: "ContextMenu", keyCode: 93, text: ""},
	}
	for _, item := range cases {
		stroke, ok := rpaDesignerParseKeySequence(item.sequence)
		if !ok {
			t.Fatalf("expected %s to parse", item.sequence)
		}
		if stroke.Key != item.key || stroke.Code != item.code || stroke.KeyCode != item.keyCode || stroke.Text != item.text {
			t.Fatalf("unexpected %s stroke: %+v", item.sequence, stroke)
		}
	}
}

func TestRpaDesignerParseKeySequenceUsesRecordedPhysicalFields(t *testing.T) {
	config := map[string]any{
		"keys":        "Ctrl+UnknownPhysicalKey",
		"code":        "NumpadAdd",
		"keyCode":     107,
		"keyLocation": 3,
		"rawKey":      "+",
	}
	stroke, ok := rpaDesignerParseKeySequenceWithConfig(config, "Ctrl+UnknownPhysicalKey")
	if !ok {
		t.Fatalf("expected recorded key config to parse")
	}
	if stroke.Key != "+" || stroke.Code != "NumpadAdd" || stroke.KeyCode != 107 || stroke.Location != 3 {
		t.Fatalf("unexpected recorded stroke: %+v", stroke)
	}
	if stroke.Text != "" {
		t.Fatalf("expected ctrl shortcut to suppress text, got %q", stroke.Text)
	}
}

func TestRpaDesignerSelectorRepairHint(t *testing.T) {
	node := rpaDesignerWorkflowNode{
		ID:    "node-1",
		Type:  "event-click",
		Label: "点击提交",
		Config: map[string]any{
			"selector": "#submit",
			"findBy":   "cssSelector",
		},
	}
	hint := rpaDesignerSelectorRepairHint(node, fmt.Errorf("等待元素超时"), "https://example.com/form")
	if hint["selector"] != "#submit" || hint["selectorKey"] != "selector" || hint["pageUrl"] != "https://example.com/form" {
		t.Fatalf("unexpected selector repair hint: %+v", hint)
	}
}

func TestRpaDesignerClickTargetPoolMergeDedupesByItemIDAndURL(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	pool, newCount, duplicateCount := rpaDesignerMergeClickTargets(runCtx, "items", "click-1", []map[string]interface{}{
		{"href": "https://item.taobao.com/item.htm?id=100&skuId=200&spm=abc", "text": "商品 A"},
		{"href": "https://item.taobao.com/item.htm?id=100&skuId=200&spm=def", "text": "商品 A 重复"},
		{"href": "https://item.taobao.com/item.htm?id=101&skuId=201", "text": "商品 B"},
	})
	if newCount != 2 || duplicateCount != 1 {
		t.Fatalf("expected 2 new and 1 duplicate, got new=%d duplicate=%d", newCount, duplicateCount)
	}
	targets := anySliceFromAny(pool["targets"])
	if len(targets) != 2 {
		t.Fatalf("expected 2 targets, got %d", len(targets))
	}
	first := anyMapFromAny(targets[0])
	if first["itemId"] != "100" || first["skuId"] != "200" {
		t.Fatalf("expected item and sku ids to be extracted, got %+v", first)
	}
	if first["status"] != "pending" {
		t.Fatalf("new click targets should start as pending, got %+v", first)
	}
	if first["normalizedUrl"] != "https://item.taobao.com/item.htm?id=100&skuId=200" {
		t.Fatalf("unexpected normalized url: %v", first["normalizedUrl"])
	}
	pools := rpaDesignerClickTargetPools(runCtx)
	if _, ok := pools["items"]; !ok {
		t.Fatalf("expected click target pool to be stored in variables")
	}
}

func TestRpaDesignerClickLoopTargetsEmptyPoolUsesFalseBranch(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	output, err := app.rpaDesignerRunClickLoopTargets(context.Background(), &rpaDesignerTargetSession{}, rpaDesignerWorkflowNode{
		ID:   "click-loop-1",
		Type: "event-click",
		Config: map[string]any{
			"clickMode": "loop-targets",
			"poolId":    "items",
		},
	}, runCtx)
	if err != nil {
		t.Fatalf("loop targets failed: %v", err)
	}
	if output["branch"] != "false" || output["conditionMet"] != false || output["poolDone"] != true {
		t.Fatalf("expected empty pool to use false branch, got %+v", output)
	}
}

func TestRpaDesignerClickLoopTargetConfigAddsFallbacks(t *testing.T) {
	config := map[string]any{
		"targetSelector":            "a[href]",
		"targetFindBy":              "cssSelector",
		"retryMissingTargetByUrl":   true,
		"waitNewTab":                true,
		"waitNewTabTimeout":         3000,
		"unrelatedConfigShouldCopy": "yes",
	}
	current := map[string]any{
		"selector":       "div.item:nth-of-type(1)",
		"targetSelector": "div.item:nth-of-type(1) > a",
		"detailUrl":      "https://item.taobao.com/item.htm?id=100",
	}
	clickConfig := rpaDesignerClickLoopTargetConfig(config, current)
	if clickConfig["selector"] != "div.item:nth-of-type(1) > a" || clickConfig["itemSelector"] != "div.item:nth-of-type(1)" || clickConfig["nestedTargetSelector"] != "a[href]" {
		t.Fatalf("loop click config should keep target, item and nested fallback selectors: %#v", clickConfig)
	}
	if clickConfig["directUrl"] != "https://item.taobao.com/item.htm?id=100" || clickConfig["unrelatedConfigShouldCopy"] != "yes" {
		t.Fatalf("loop click config should keep direct url and original config: %#v", clickConfig)
	}

	noURLConfig := rpaDesignerClickLoopTargetConfig(map[string]any{"retryMissingTargetByUrl": false}, current)
	if _, ok := noURLConfig["directUrl"]; ok {
		t.Fatalf("directUrl should not be set when retryMissingTargetByUrl is false: %#v", noURLConfig)
	}
}

func TestRpaDesignerClickCollectPlaceholderItemSelector(t *testing.T) {
	placeholders := []string{"", ".rpa-list-item", " .rpa-list-item ", ".rpa-list-item, .list-item, li, [class*=\"item\"]", ".element", "html", "body"}
	for _, selector := range placeholders {
		if !rpaDesignerClickCollectItemSelectorIsPlaceholder(selector) {
			t.Fatalf("expected placeholder selector %q", selector)
		}
		if !rpaDesignerClickCollectShouldWaitTarget(selector, "a[href]") {
			t.Fatalf("expected collect-targets to wait target selector for placeholder %q", selector)
		}
	}
	if rpaDesignerClickCollectItemSelectorIsPlaceholder(".goods-card") {
		t.Fatalf("real list selector should not be treated as placeholder")
	}
	if rpaDesignerClickCollectShouldWaitTarget(".goods-card", "a[href]") {
		t.Fatalf("real list selector should wait the list item first")
	}
}

func TestRpaDesignerClickTargetItemID(t *testing.T) {
	cases := map[string]string{
		"https://item.taobao.com/item.htm?id=930160229835&skuId=5815359193104": "930160229835",
		"https://item.jd.com/100037861490.html":                                "100037861490",
		"https://mobile.yangkeduo.com/goods.html?goods_id=123456789":           "123456789",
		"https://detail.1688.com/offer/987654321.html":                         "987654321",
	}
	for rawURL, expected := range cases {
		if actual := rpaDesignerClickTargetItemID(rawURL); actual != expected {
			t.Fatalf("unexpected item id for %s: got %q want %q", rawURL, actual, expected)
		}
	}
}

func TestRpaDesignerClickFailureStrategyAndPoolStats(t *testing.T) {
	if rpaDesignerClickFailureStrategy(map[string]any{"failureStrategy": "skip"}) != "skip" {
		t.Fatalf("expected skip strategy")
	}
	if rpaDesignerClickFailureStrategy(map[string]any{"failureStrategy": "stop"}) != "stop" {
		t.Fatalf("expected stop strategy")
	}
	stats := rpaDesignerClickPoolStats([]interface{}{
		map[string]interface{}{"status": "pending"},
		map[string]interface{}{"status": "running"},
		map[string]interface{}{"status": "done"},
		map[string]interface{}{"status": "failed"},
		map[string]interface{}{"status": "skipped"},
		map[string]interface{}{},
	})
	if stats["total"] != 6 || stats["pending"] != 2 || stats["running"] != 1 || stats["done"] != 1 || stats["failed"] != 1 || stats["skipped"] != 1 {
		t.Fatalf("unexpected click pool stats: %#v", stats)
	}
}

func TestRpaDesignerEventClickLoopTargetsUsesControlFlow(t *testing.T) {
	if rpaDesignerWorkflowNodeUsesControlFlow(rpaDesignerWorkflowNode{Type: "event-click", Config: map[string]any{"clickMode": "single"}}) {
		t.Fatalf("single event-click should not use control-flow ports")
	}
	if !rpaDesignerWorkflowNodeUsesControlFlow(rpaDesignerWorkflowNode{Type: "event-click", Config: map[string]any{"clickMode": "loop-targets"}}) {
		t.Fatalf("loop-targets event-click should use control-flow ports")
	}
}

func TestRpaDesignerLinkedScrollNodeAcceptsCollectTargets(t *testing.T) {
	scroll := rpaDesignerWorkflowNode{ID: "scroll-1", Type: "element-scroll", Config: map[string]any{"scrollStrategy": "continuous"}}
	collect := rpaDesignerWorkflowNode{ID: "collect-1", Type: "event-click", Label: "采集详情对象", Config: map[string]any{"clickMode": "collect-targets", "poolId": "items"}}
	loop := rpaDesignerWorkflowNode{ID: "loop-1", Type: "event-click", Config: map[string]any{"clickMode": "loop-targets", "poolId": "items"}}
	nodes := map[string]rpaDesignerWorkflowNode{
		scroll.ID:  scroll,
		collect.ID: collect,
		loop.ID:    loop,
	}
	linked, ok := rpaDesignerLinkedGetContentNode(scroll, map[string][]rpaDesignerWorkflowEdge{
		scroll.ID: {{Source: scroll.ID, Target: collect.ID}},
	}, nodes)
	if !ok || linked.ID != collect.ID {
		t.Fatalf("expected scroll to link collect-targets node, ok=%v linked=%+v", ok, linked)
	}
	wrapped := rpaDesignerNodeWithLinkedGetContent(scroll, linked)
	nodeID, nodeLabel, nodeType, linkedConfig, linkedOK := rpaDesignerLinkedGetContentFromScrollConfig(wrapped.Config)
	if !linkedOK || nodeID != collect.ID || nodeLabel != "采集详情对象" || nodeType != "event-click" || rpaDesignerClickMode(linkedConfig) != "collect-targets" {
		t.Fatalf("unexpected linked collect config: ok=%v id=%q label=%q type=%q config=%#v", linkedOK, nodeID, nodeLabel, nodeType, linkedConfig)
	}

	_, loopOK := rpaDesignerLinkedGetContentNode(scroll, map[string][]rpaDesignerWorkflowEdge{
		scroll.ID: {{Source: scroll.ID, Target: loop.ID}},
	}, nodes)
	if loopOK {
		t.Fatalf("loop-targets should not be absorbed as a scroll linked collect node")
	}
}

func TestRpaDesignerNormalizeElementScrollConfig(t *testing.T) {
	continuous := rpaDesignerNormalizeElementScrollConfig(map[string]any{"scrollStrategy": "continuous"})
	if continuous["scrollStrategy"] != "continuous" || !boolFromAny(continuous["continuousScroll"]) || !rpaDesignerConfigUsesContinuousScroll(continuous) {
		t.Fatalf("continuous strategy should enable continuous scroll: %#v", continuous)
	}
	legacy := rpaDesignerNormalizeElementScrollConfig(map[string]any{"continuousScroll": true})
	if legacy["scrollStrategy"] != "continuous" || !rpaDesignerConfigUsesContinuousScroll(legacy) {
		t.Fatalf("legacy continuousScroll should normalize to continuous strategy: %#v", legacy)
	}
	controlled := rpaDesignerNormalizeElementScrollConfig(map[string]any{"scrollStrategy": "controlled", "continuousScroll": true})
	if controlled["scrollStrategy"] != "controlled" || boolFromAny(controlled["continuousScroll"]) || rpaDesignerConfigUsesContinuousScroll(controlled) {
		t.Fatalf("controlled strategy should not self-run continuous scroll: %#v", controlled)
	}
}

func TestRpaDesignerScrollExpressionIncludesStopLimits(t *testing.T) {
	expression := rpaDesignerScrollExpression(map[string]any{
		"scrollStrategy": "continuous",
		"maxIdleScrolls": 3,
		"maxScrollSteps": 5,
	})
	expectedSnippets := []string{
		"maxIdleScrolls",
		"maxScrollSteps",
		"stopReason",
		"stable-boundary",
		"max-steps",
	}
	for _, snippet := range expectedSnippets {
		if !strings.Contains(expression, snippet) {
			t.Fatalf("scroll expression missing %q", snippet)
		}
	}
}

func TestRpaDesignerApplyLinkedClickTargetsCaptureOutput(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	rpaDesignerMergeClickTargets(runCtx, "items", "collect-1", []map[string]interface{}{
		{"href": "https://item.taobao.com/item.htm?id=100&skuId=200", "text": "商品 A"},
		{"href": "https://item.taobao.com/item.htm?id=101&skuId=201", "text": "商品 B"},
	})
	output := map[string]interface{}{"ok": true}
	rpaDesignerApplyLinkedClickTargetsCaptureOutput(output, "collect-1", "采集详情对象", map[string]any{"poolId": "items"}, []map[string]interface{}{
		{"ok": true, "poolId": "items", "count": 2, "targetCount": 2, "newTargets": 2, "duplicateCount": 0},
	}, nil, runCtx)
	linked := anyMapFromAny(output["linkedClickTargets"])
	if !boolFromAny(linked["captured"]) || linked["mode"] != "click-targets" || linked["targetCount"] != 2 || linked["newTargetCount"] != 2 {
		t.Fatalf("unexpected linked click target summary: %#v", linked)
	}
	if !rpaDesignerLinkedGetContentCaptured(output, "collect-1") {
		t.Fatalf("linked collect output should allow runner to skip the already captured collect node: %#v", output)
	}
	pools := anyMapFromAny(output["variable:__clickTargetPools"])
	pool := anyMapFromAny(pools["items"])
	if len(anySliceFromAny(pool["targets"])) != 2 || output["clickTargetCount"] != 2 {
		t.Fatalf("expected click target pool to be exposed on output: %#v", output)
	}
}

func TestRpaDesignerTargetURLMatchesClickURLByItemAndSku(t *testing.T) {
	targetURL := "https://item.taobao.com/item.htm?id=958884259769&skuId=5890468825867&spm=target"
	clickURL := "https://item.taobao.com/item.htm?spm=list&id=958884259769&skuId=5890468825867&xxc=home"
	if !rpaDesignerTargetURLMatchesClickURL(targetURL, clickURL) {
		t.Fatalf("expected taobao detail urls with same item and sku to match")
	}
}

func TestRpaDesignerFindTabTargetUsesLastDetailTarget(t *testing.T) {
	targets := []windowSyncTarget{
		{Id: "source", Url: "https://s.taobao.com/search?q=test", Title: "列表"},
		{Id: "detail", Url: "https://item.taobao.com/item.htm?id=100&skuId=200&spm=abc", Title: "详情"},
	}
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"__lastClickTarget": map[string]interface{}{"detailUrl": "https://item.taobao.com/item.htm?id=100&skuId=200"},
		},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	target, index, err := rpaDesignerFindTabTarget(targets, 0, map[string]any{"findTabBy": "last-detail-target"}, runCtx)
	if err != nil {
		t.Fatalf("find tab failed: %v", err)
	}
	if target.Id != "detail" || index != 1 {
		t.Fatalf("expected detail target, got index=%d target=%+v", index, target)
	}
}

func TestRpaDesignerGetTextCaptureModeDetectsDetailAndDynamic(t *testing.T) {
	if mode := rpaDesignerGetTextCaptureMode(map[string]any{"detailFields": []any{map[string]any{"name": "price", "selector": ".price"}}}); mode != "detail-fields" {
		t.Fatalf("expected detail-fields mode, got %q", mode)
	}
	if mode := rpaDesignerGetTextCaptureMode(map[string]any{"dynamicCapture": map[string]any{"actionGroups": []any{}, "captureFields": []any{map[string]any{"name": "price"}}}}); mode != "dynamic" {
		t.Fatalf("expected dynamic mode, got %q", mode)
	}
	if mode := rpaDesignerGetTextCaptureMode(map[string]any{"captureMode": "text"}); mode != "" {
		t.Fatalf("expected ordinary text mode, got %q", mode)
	}
	if mode := rpaDesignerGetTextCaptureMode(map[string]any{
		"captureMode": "text",
		"dynamicCapture": map[string]any{
			"actionGroups":              []any{},
			"captureFields":             []any{},
			"waitAfterActionMs":         500,
			"waitForChangeSelector":     "",
			"waitForChangeMode":         "text-change",
			"waitForChangeTimeoutMs":    3000,
			"requireChangeConfirmation": false,
		},
	}); mode != "" {
		t.Fatalf("explicit text mode should ignore default dynamicCapture shell, got %q", mode)
	}
	if mode := rpaDesignerGetTextCaptureMode(map[string]any{
		"dynamicCapture": map[string]any{
			"actionGroups":  []any{},
			"captureFields": []any{},
		},
	}); mode != "" {
		t.Fatalf("empty dynamicCapture shell should not infer dynamic mode, got %q", mode)
	}
}

func TestRpaDesignerRenderConfigMapTemplatesUsesRuntimeContext(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"__lastClickTarget": map[string]interface{}{
				"href":   "https://item.taobao.com/item.htm?id=100",
				"itemId": "100",
			},
			"jsonPath": "C:/tmp/items.json",
		},
		LastOutput: map[string]interface{}{
			"currentTarget": map[string]interface{}{
				"href":     "https://item.taobao.com/item.htm?id=200",
				"selector": ".item:nth-child(2)",
			},
		},
		LastOK: true,
	}
	config := rpaDesignerRenderConfigMapTemplates(map[string]any{
		"url":      "{{last.currentTarget.href}}",
		"selector": "{{last.currentTarget.selector}}",
		"dataList": []any{
			map[string]any{"type": "variable", "name": "targetHref", "value": "{{variables.__lastClickTarget.href}}"},
			map[string]any{"type": "variable", "name": "file", "filePath": "{{variables.jsonPath}}"},
		},
	}, runCtx)
	if config["url"] != "https://item.taobao.com/item.htm?id=200" || config["selector"] != ".item:nth-child(2)" {
		t.Fatalf("top-level template config was not rendered: %#v", config)
	}
	rows := anySliceFromAny(config["dataList"])
	if len(rows) != 2 {
		t.Fatalf("expected nested dataList rows: %#v", config["dataList"])
	}
	first := anyMapFromAny(rows[0])
	second := anyMapFromAny(rows[1])
	if first["value"] != "https://item.taobao.com/item.htm?id=100" || second["filePath"] != "C:/tmp/items.json" {
		t.Fatalf("nested template config was not rendered: %#v", rows)
	}
}

func TestRpaDesignerDynamicCaptureExpressionSupportsAdvancedWaitModes(t *testing.T) {
	expression := rpaDesignerDynamicCaptureExpression(map[string]any{
		"dynamicCapture": map[string]any{
			"waitForChangeMode":      "attribute-change",
			"waitForChangeSelector":  ".price",
			"waitForChangeAttribute": "data-price",
			"captureFields":          []any{map[string]any{"name": "price", "selector": ".price"}},
		},
	})
	expectedSnippets := []string{
		"waitForChangeAttribute",
		"attribute-change",
		"url-change",
		"selector-appear",
		"selector-disappear",
		"waitSatisfied",
		"changeSnapshot",
	}
	for _, snippet := range expectedSnippets {
		if !strings.Contains(expression, snippet) {
			t.Fatalf("dynamic capture expression missing %q", snippet)
		}
	}
}

func TestRpaDesignerDynamicCaptureDefaultTimeoutIsCapped(t *testing.T) {
	timeout := rpaDesignerDynamicCaptureCommandTimeout(map[string]any{
		"dynamicCapture": map[string]any{
			"maxCombinations":        200,
			"waitAfterActionMs":      600,
			"waitForChangeTimeoutMs": 3000,
		},
	})
	if timeout > 60*time.Second {
		t.Fatalf("default dynamic capture timeout should be capped, got %s", timeout)
	}
	if timeout < 15*time.Second {
		t.Fatalf("default dynamic capture timeout should allow a practical budget, got %s", timeout)
	}
}

func TestRpaDesignerDynamicCaptureExpressionHasRuntimeGuards(t *testing.T) {
	expression := rpaDesignerDynamicCaptureExpression(map[string]any{
		"dynamicCapture": map[string]any{
			"actionGroups": []any{
				map[string]any{"name": "颜色", "optionSelector": "[class*=\"sku\"] [title]"},
				map[string]any{"name": "尺码", "optionSelector": "[class*=\"sku\"] [title]"},
			},
			"captureFields": []any{map[string]any{"name": "price", "selector": ".price"}},
		},
	})
	expectedSnippets := []string{
		"runtimeBudgetMs",
		"function budgetReached",
		"function pageGuard",
		"详情页处于登录/验证/风控跳转状态",
		"function inferredGroupRoots",
		"looksLikeGroupLabel",
		"dynamicCaptureGroupAliases",
		"尺码",
		"dynamicCaptureOptionClickElement",
		"valueItem",
		"budgetExhausted",
		"adaptiveChangeWait",
		"effectiveChangeTimeoutMs",
		"betweenOptionWaitMs",
	}
	for _, snippet := range expectedSnippets {
		if !strings.Contains(expression, snippet) {
			t.Fatalf("dynamic capture expression missing runtime guard %q", snippet)
		}
	}
}

func TestRpaDesignerNormalizeDynamicPriceText(t *testing.T) {
	cases := map[string]string{
		"平台加补后￥36.45优惠前￥42.6": "￥36.45",
		"到手价 ¥ 19.8 起":        "￥19.8",
		"price 88.00":         "88.00",
	}
	for input, expected := range cases {
		if actual := rpaDesignerNormalizeDynamicPriceText(input); actual != expected {
			t.Fatalf("expected %q => %q, got %q", input, expected, actual)
		}
	}
}

func TestRpaDesignerDynamicCaptureExpressionMarksDisabledCombinations(t *testing.T) {
	expression := rpaDesignerDynamicCaptureExpression(map[string]any{
		"dynamicCapture": map[string]any{
			"actionGroups": []any{
				map[string]any{"name": "颜色", "optionSelector": ".color", "disabledSelector": ".disabled"},
				map[string]any{"name": "尺寸", "optionSelector": ".size", "disabledSelector": ".disabled"},
			},
			"captureFields": []any{map[string]any{"name": "price", "selector": ".price"}},
		},
	})
	expectedSnippets := []string{
		"disabledInitial",
		"disabled: true",
		"__disabledReason",
		"disabledCount",
		"fieldResult = failed ?",
	}
	for _, snippet := range expectedSnippets {
		if !strings.Contains(expression, snippet) {
			t.Fatalf("dynamic capture expression missing disabled handling %q", snippet)
		}
	}
}

func TestRpaDesignerDynamicCaptureExpressionBuildsCartesianProduct(t *testing.T) {
	expression := rpaDesignerDynamicCaptureExpression(map[string]any{
		"dynamicCapture": map[string]any{
			"maxCombinations": 8,
			"actionGroups": []any{
				map[string]any{"name": "颜色", "key": "color", "optionSelector": ".color"},
				map[string]any{"name": "尺寸", "key": "size", "optionSelector": ".size"},
			},
			"captureFields": []any{map[string]any{"name": "price", "selector": ".price"}},
		},
	})
	expectedSnippets := []string{
		"function cartesian(optionGroups)",
		"optionGroups.forEach(group =>",
		"next.push(combo.concat([option]))",
		"return combos.slice(0, maxCombinations)",
		"combinationCount: combos.length",
	}
	for _, snippet := range expectedSnippets {
		if !strings.Contains(expression, snippet) {
			t.Fatalf("dynamic capture expression missing cartesian handling %q", snippet)
		}
	}
}

func TestRpaDesignerDynamicCaptureExpressionTracksRequiredFieldMissing(t *testing.T) {
	expression := rpaDesignerDynamicCaptureExpression(map[string]any{
		"dynamicCapture": map[string]any{
			"actionGroups": []any{map[string]any{"name": "颜色", "optionSelector": ".color"}},
			"captureFields": []any{
				map[string]any{"name": "price", "selector": ".price", "required": true},
				map[string]any{"name": "stockStatus", "selector": ".stock", "required": false},
			},
		},
	})
	expectedSnippets := []string{
		"if (empty && field.required) missingFields.push(name)",
		"row.__missingFields = fieldResult.missingFields",
		"missingRequiredFields",
		"comboLogs.flatMap",
	}
	for _, snippet := range expectedSnippets {
		if !strings.Contains(expression, snippet) {
			t.Fatalf("dynamic capture expression missing required-field tracking %q", snippet)
		}
	}
}

func TestRpaDesignerMergeDynamicRowsAddsTargetAndDetailFields(t *testing.T) {
	rows := []map[string]interface{}{
		{"color": "深蓝色", "size": "XS", "price": "19.8"},
	}
	currentTarget := map[string]interface{}{
		"itemId":    "958884259769",
		"detailUrl": "https://item.taobao.com/item.htm?id=958884259769",
		"title":     "列表标题",
		"rowIndex":  3,
	}
	details := map[string]interface{}{
		"shopName":    "淡淡裤",
		"detailTitle": "牛仔短裤",
		"price":       "基础价不覆盖 SKU 价格",
	}
	merged := rpaDesignerMergeDynamicRows(rows, currentTarget, details)
	if len(merged) != 1 {
		t.Fatalf("expected one merged row")
	}
	row := merged[0]
	if row["itemId"] != "958884259769" || row["shopName"] != "淡淡裤" || row["sourceRowIndex"] != 3 {
		t.Fatalf("target/detail fields were not merged: %+v", row)
	}
	if row["price"] != "19.8" {
		t.Fatalf("SKU row should override parent price, got %v", row["price"])
	}
}

func TestRpaDesignerAppendDetailResultStoresWorkflowResults(t *testing.T) {
	runCtx := &rpaDesignerRunContext{Variables: map[string]interface{}{}}
	result := rpaDesignerBuildDetailResult(runCtx, map[string]interface{}{"shopName": "店铺"}, []map[string]interface{}{{"price": "1.0"}})
	results := rpaDesignerAppendDetailResult(runCtx, result)
	if len(results) != 1 {
		t.Fatalf("expected one detail result, got %d", len(results))
	}
	stored := anySliceFromAny(runCtx.Variables["__detailResults"])
	if len(stored) != 1 {
		t.Fatalf("expected stored detail result")
	}
}

func TestRpaDesignerInsertDataAppendsMergedDetailResult(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"__lastClickTarget": map[string]interface{}{
				"itemId":    "958884259769",
				"detailUrl": "https://item.taobao.com/item.htm?id=958884259769",
				"title":     "列表标题",
				"rowIndex":  2,
			},
			"__lastDetail": map[string]interface{}{
				"shopName":    "淡淡裤",
				"detailTitle": "牛仔短裤",
			},
			"__lastSkus": []map[string]interface{}{
				{"颜色分类": "深蓝色", "尺寸": "XS", "price": "19.8"},
			},
		},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	output, err := rpaDesignerRunInsertData(map[string]any{
		"appendDetailResult": true,
		"detailMerge": map[string]any{
			"details": map[string]any{"category": "服装"},
		},
		"dataList": []any{
			map[string]any{"type": "table", "name": "note", "value": "详情采集完成"},
		},
	}, runCtx)
	if err != nil {
		t.Fatalf("insert detail merge failed: %v", err)
	}
	if !boolFromAny(output["detailMerged"]) {
		t.Fatalf("expected detail merge output: %#v", output)
	}
	results := anySliceFromAny(runCtx.Variables["__detailResults"])
	if len(results) != 1 {
		t.Fatalf("expected one detail result, got %#v", runCtx.Variables["__detailResults"])
	}
	normalized := rpaDesignerNormalizeDetailResult(results[0])
	if normalized["itemId"] != "958884259769" || normalized["shopName"] != "淡淡裤" || normalized["category"] != "服装" || normalized["note"] != "详情采集完成" {
		t.Fatalf("detail result should merge target, detail and inserted fields: %#v", normalized)
	}
	skus := rpaDesignerRowsFromAny(normalized["skus"])
	if len(skus) != 1 || skus[0]["price"] != "19.8" || skus[0]["尺寸"] != "XS" {
		t.Fatalf("detail result should keep last skus: %#v", normalized["skus"])
	}
}

func TestRpaDesignerInsertDataDetailMergeKeepsParentWithoutSkus(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"__lastClickTarget": map[string]interface{}{
				"itemId":    "100",
				"detailUrl": "https://item.taobao.com/item.htm?id=100",
				"title":     "无规格商品",
			},
			"__lastDetail": map[string]interface{}{
				"shopName":    "示例店铺",
				"detailTitle": "单规格商品",
			},
		},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	_, err := rpaDesignerRunInsertData(map[string]any{
		"appendDetailResult": true,
		"dataList": []any{
			map[string]any{"type": "table", "name": "basePrice", "value": "9.9"},
		},
	}, runCtx)
	if err != nil {
		t.Fatalf("insert detail merge without skus failed: %v", err)
	}
	results := anySliceFromAny(runCtx.Variables["__detailResults"])
	if len(results) != 1 {
		t.Fatalf("expected one parent-only detail result, got %#v", runCtx.Variables["__detailResults"])
	}
	normalized := rpaDesignerNormalizeDetailResult(results[0])
	if normalized["itemId"] != "100" || normalized["shopName"] != "示例店铺" || normalized["basePrice"] != "9.9" {
		t.Fatalf("parent-only detail result lost fields: %#v", normalized)
	}
	if skus := rpaDesignerRowsFromAny(normalized["skus"]); len(skus) != 0 {
		t.Fatalf("expected empty skus for parent-only result, got %#v", skus)
	}
}

func TestRpaDesignerDataMappingReadsDetailResultsFlatSource(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"__detailResults": []interface{}{
				map[string]interface{}{
					"target": map[string]interface{}{
						"itemId":    "958884259769",
						"detailUrl": "https://item.taobao.com/item.htm?id=958884259769",
					},
					"details": map[string]interface{}{
						"shopName":    "淡淡裤",
						"detailTitle": "牛仔短裤",
					},
					"skus": []interface{}{
						map[string]interface{}{"颜色分类": "深蓝色", "尺寸": "XS", "price": "19.8"},
						map[string]interface{}{"颜色分类": "三分灰", "尺寸": "S", "price": "27.8"},
					},
				},
			},
		},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	output, err := rpaDesignerRunDataMapping(map[string]any{
		"dataSource":     "detail-results-flat",
		"assignVariable": true,
		"variableName":   "skuRows",
		"sources": []any{
			map[string]any{"name": "shopName", "destinations": []any{map[string]any{"name": "店铺名"}}},
			map[string]any{"name": "detailTitle", "destinations": []any{map[string]any{"name": "商品名"}}},
			map[string]any{"name": "颜色分类", "destinations": []any{map[string]any{"name": "颜色"}}},
			map[string]any{"name": "尺寸", "destinations": []any{map[string]any{"name": "尺码"}}},
			map[string]any{"name": "price", "destinations": []any{map[string]any{"name": "价格"}}},
		},
	}, runCtx)
	if err != nil {
		t.Fatalf("data mapping detail-results-flat failed: %v", err)
	}
	rows := anySliceFromAny(output["value"])
	if len(rows) != 2 {
		t.Fatalf("expected two flattened sku rows, got %#v", output["value"])
	}
	first := anyMapFromAny(rows[0])
	if first["店铺名"] != "淡淡裤" || first["商品名"] != "牛仔短裤" || first["颜色"] != "深蓝色" || first["尺码"] != "XS" || first["价格"] != "19.8" {
		t.Fatalf("unexpected mapped first row: %#v", first)
	}
	stored := anySliceFromAny(runCtx.Variables["skuRows"])
	if len(stored) != 2 {
		t.Fatalf("expected mapped rows assigned to variable, got %#v", runCtx.Variables["skuRows"])
	}
}

func TestRpaDesignerDataMappingReadsNestedPaths(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"__detailResults": []interface{}{
				map[string]interface{}{
					"target": map[string]interface{}{
						"itemId":    "958884259769",
						"detailUrl": "https://item.taobao.com/item.htm?id=958884259769",
					},
					"details": map[string]interface{}{
						"shopName":    "淡淡裤",
						"detailTitle": "牛仔短裤",
					},
					"skus": []interface{}{
						map[string]interface{}{"颜色分类": "深蓝色", "尺寸": "XS", "price": "19.8"},
					},
				},
			},
		},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	output, err := rpaDesignerRunDataMapping(map[string]any{
		"dataSource":     "detail-results",
		"assignVariable": true,
		"variableName":   "detailSummary",
		"sources": []any{
			map[string]any{"path": "itemId", "outputName": "商品ID"},
			map[string]any{"path": "shopName", "outputName": "店铺名"},
			map[string]any{"path": "detailTitle", "destinations": []any{map[string]any{"name": "商品名"}}},
			map[string]any{"path": "skus.0.price", "outputName": "首个SKU价格"},
		},
	}, runCtx)
	if err != nil {
		t.Fatalf("data mapping nested paths failed: %v", err)
	}
	row := anyMapFromAny(output["value"])
	if row["商品ID"] != "958884259769" || row["店铺名"] != "淡淡裤" || row["商品名"] != "牛仔短裤" || row["首个SKU价格"] != "19.8" {
		t.Fatalf("unexpected nested mapping row: %#v", row)
	}
	stored := anyMapFromAny(runCtx.Variables["detailSummary"])
	if stored["商品ID"] != "958884259769" || stored["首个SKU价格"] != "19.8" {
		t.Fatalf("expected nested mapping assigned to variable, got %#v", runCtx.Variables["detailSummary"])
	}
}

func TestRpaDesignerDataMappingReadsVariableNestedPaths(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"rawDetails": []interface{}{
				map[string]interface{}{
					"target":  map[string]interface{}{"itemId": "100"},
					"details": map[string]interface{}{"shopName": "示例店铺"},
				},
			},
		},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	output, err := rpaDesignerRunDataMapping(map[string]any{
		"dataSource":     "variable",
		"varSourceName":  "rawDetails",
		"assignVariable": true,
		"variableName":   "mappedDetails",
		"sources": []any{
			map[string]any{"path": "target.itemId", "outputName": "商品ID"},
			map[string]any{"path": "details.shopName", "outputName": "店铺名"},
		},
	}, runCtx)
	if err != nil {
		t.Fatalf("data mapping variable nested paths failed: %v", err)
	}
	first := anyMapFromAny(output["value"])
	if first["商品ID"] != "100" || first["店铺名"] != "示例店铺" {
		t.Fatalf("unexpected variable nested mapping row: %#v", first)
	}
}

func TestRpaDesignerDataPathGetSupportsMapSlices(t *testing.T) {
	value := map[string]interface{}{
		"skus": []map[string]interface{}{
			{"price": "19.8"},
		},
	}
	got, ok := rpaDesignerDataPathGet(value, "skus.0.price")
	if !ok || got != "19.8" {
		t.Fatalf("expected skus.0.price from map slice, got %#v ok=%v", got, ok)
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

func TestRpaDesignerInsertDataImportsAutomaFileActions(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "items.json")
	csvPath := filepath.Join(dir, "items.csv")
	csvArrayPath := filepath.Join(dir, "items-array.csv")
	xlsxPath := filepath.Join(dir, "items.xlsx")

	if err := os.WriteFile(jsonPath, []byte(`[{"sku":"A-1","qty":2}]`), 0644); err != nil {
		t.Fatalf("write json fixture failed: %v", err)
	}
	if err := os.WriteFile(csvPath, []byte("sku,qty\nA-1,2\nB-2,3\n"), 0644); err != nil {
		t.Fatalf("write csv fixture failed: %v", err)
	}
	if err := os.WriteFile(csvArrayPath, []byte("A-1,2\nB-2,3\n"), 0644); err != nil {
		t.Fatalf("write csv array fixture failed: %v", err)
	}
	if err := writeRpaDesignerTestXLSX(xlsxPath); err != nil {
		t.Fatalf("write xlsx fixture failed: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/csv")
		_, _ = fmt.Fprint(w, "name,score\nAlice,9\n")
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{"jsonPath": jsonPath},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	_, err := rpaDesignerRunInsertData(map[string]any{
		"dataList": []any{
			map[string]any{"type": "variable", "name": "jsonItems", "isFile": true, "filePath": "{{variables.jsonPath}}"},
			map[string]any{"type": "variable", "name": "csvObjects", "isFile": true, "filePath": csvPath, "action": "json-header"},
			map[string]any{"type": "variable", "name": "csvRows", "isFile": true, "filePath": csvArrayPath, "action": "json"},
			map[string]any{"type": "variable", "name": "plainText", "isFile": true, "filePath": csvArrayPath, "action": "default"},
			map[string]any{"type": "variable", "name": "base64Text", "isFile": true, "filePath": csvArrayPath, "action": "base64"},
			map[string]any{"type": "variable", "name": "urlCsv", "isFile": true, "filePath": server.URL, "action": "json-header"},
			map[string]any{"type": "variable", "name": "dataUrlCsv", "isFile": true, "filePath": "data:text/csv;base64,bmFtZSxzY29yZQpCb2IsOAo=", "action": "json-header"},
			map[string]any{"type": "variable", "name": "xlsxObjects", "isFile": true, "filePath": xlsxPath, "action": "json-header", "xlsSheet": "Data", "xlsRange": "A1:C3"},
			map[string]any{"type": "variable", "name": "xlsxRows", "isFile": true, "filePath": xlsxPath, "action": "json", "xlsSheet": "Data", "xlsRange": "A2:B3"},
		},
	}, runCtx)
	if err != nil {
		t.Fatalf("insert data file imports failed: %v", err)
	}

	jsonItems, ok := runCtx.Variables["jsonItems"].([]interface{})
	if !ok || len(jsonItems) != 1 {
		t.Fatalf("expected jsonItems array, got %#v", runCtx.Variables["jsonItems"])
	}
	jsonRow := anyMapFromAny(jsonItems[0])
	if jsonRow["sku"] != "A-1" || jsonRow["qty"] != float64(2) {
		t.Fatalf("unexpected json row: %#v", jsonRow)
	}

	csvObjects, ok := runCtx.Variables["csvObjects"].([]interface{})
	if !ok || len(csvObjects) != 2 {
		t.Fatalf("expected csvObjects array, got %#v", runCtx.Variables["csvObjects"])
	}
	csvObject := anyMapFromAny(csvObjects[0])
	if csvObject["sku"] != "A-1" || csvObject["qty"] != "2" {
		t.Fatalf("unexpected csv object row: %#v", csvObject)
	}

	csvRows, ok := runCtx.Variables["csvRows"].([]interface{})
	if !ok || len(csvRows) != 2 {
		t.Fatalf("expected csvRows array, got %#v", runCtx.Variables["csvRows"])
	}
	firstRow, ok := csvRows[0].([]interface{})
	if !ok || len(firstRow) != 2 || firstRow[0] != "A-1" || firstRow[1] != "2" {
		t.Fatalf("unexpected csv array row: %#v", csvRows[0])
	}

	if text := stringFromAny(runCtx.Variables["plainText"]); !strings.Contains(text, "A-1,2") {
		t.Fatalf("expected plain file text, got %#v", runCtx.Variables["plainText"])
	}
	if encoded := stringFromAny(runCtx.Variables["base64Text"]); encoded != "QS0xLDIKQi0yLDMK" {
		t.Fatalf("unexpected base64 import: %q", encoded)
	}
	urlRows, ok := runCtx.Variables["urlCsv"].([]interface{})
	if !ok || len(urlRows) != 1 || anyMapFromAny(urlRows[0])["name"] != "Alice" {
		t.Fatalf("unexpected url csv import: %#v", runCtx.Variables["urlCsv"])
	}
	dataURLRows, ok := runCtx.Variables["dataUrlCsv"].([]interface{})
	if !ok || len(dataURLRows) != 1 || anyMapFromAny(dataURLRows[0])["name"] != "Bob" {
		t.Fatalf("unexpected data URL csv import: %#v", runCtx.Variables["dataUrlCsv"])
	}
	xlsxObjects, ok := runCtx.Variables["xlsxObjects"].([]interface{})
	if !ok || len(xlsxObjects) != 2 {
		t.Fatalf("expected xlsxObjects array, got %#v", runCtx.Variables["xlsxObjects"])
	}
	xlsxObject := anyMapFromAny(xlsxObjects[0])
	if xlsxObject["sku"] != "A-1" || xlsxObject["qty"] != float64(2) || xlsxObject["note"] != "hello" {
		t.Fatalf("unexpected xlsx object row: %#v", xlsxObject)
	}
	xlsxRows, ok := runCtx.Variables["xlsxRows"].([]interface{})
	if !ok || len(xlsxRows) != 2 {
		t.Fatalf("expected xlsxRows array, got %#v", runCtx.Variables["xlsxRows"])
	}
	xlsxFirstRow, ok := xlsxRows[0].([]interface{})
	if !ok || len(xlsxFirstRow) != 2 || xlsxFirstRow[0] != "A-1" || xlsxFirstRow[1] != float64(2) {
		t.Fatalf("unexpected xlsx array row: %#v", xlsxRows[0])
	}
}

func writeRpaDesignerTestXLSX(path string) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	writer := zip.NewWriter(file)
	defer writer.Close()
	add := func(name string, text string) error {
		entry, err := writer.Create(name)
		if err != nil {
			return err
		}
		_, err = entry.Write([]byte(text))
		return err
	}
	if err := add("[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
  <Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/worksheets/sheet2.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/>
</Types>`); err != nil {
		return err
	}
	if err := add("xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>
    <sheet name="Sheet1" sheetId="1" r:id="rId1"/>
    <sheet name="Data" sheetId="2" r:id="rId2"/>
  </sheets>
</workbook>`); err != nil {
		return err
	}
	if err := add("xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/>
</Relationships>`); err != nil {
		return err
	}
	if err := add("xl/sharedStrings.xml", `<?xml version="1.0" encoding="UTF-8"?>
<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <si><t>sku</t></si>
  <si><t>qty</t></si>
  <si><t>note</t></si>
  <si><t>A-1</t></si>
  <si><t>B-2</t></si>
  <si><t>bye</t></si>
</sst>`); err != nil {
		return err
	}
	if err := add("xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData><row r="1"><c r="A1" t="s"><v>0</v></c></row></sheetData>
</worksheet>`); err != nil {
		return err
	}
	return add("xl/worksheets/sheet2.xml", `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData>
    <row r="1">
      <c r="A1" t="s"><v>0</v></c>
      <c r="B1" t="s"><v>1</v></c>
      <c r="C1" t="s"><v>2</v></c>
    </row>
    <row r="2">
      <c r="A2" t="s"><v>3</v></c>
      <c r="B2"><v>2</v></c>
      <c r="C2" t="inlineStr"><is><t>hello</t></is></c>
    </row>
    <row r="3">
      <c r="A3" t="s"><v>4</v></c>
      <c r="B3"><v>3.5</v></c>
      <c r="C3" t="s"><v>5</v></c>
    </row>
  </sheetData>
</worksheet>`)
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
	firstData := anyMapFromAny(first["data"])
	if firstData["data"] != 1 || intFromAny(firstData["$index"]) != 0 {
		t.Fatalf("expected Automa loopData payload on first loop: %#v", first["data"])
	}
	refData := rpaDesignerJavaScriptRefData(runCtx)
	loopRef := anyMapFromAny(anyMapFromAny(refData["loopData"])["numbers"])
	if loopRef["data"] != 1 || intFromAny(loopRef["$index"]) != 0 {
		t.Fatalf("expected loopData refData after first loop: %#v", refData["loopData"])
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
	secondRef := anyMapFromAny(anyMapFromAny(rpaDesignerJavaScriptRefData(runCtx)["loopData"])["numbers"])
	if secondRef["data"] != 2 || intFromAny(secondRef["$index"]) != 1 {
		t.Fatalf("expected loopData refData after second loop: %#v", secondRef)
	}
	done, err := app.rpaDesignerRunLoopBreakpoint(context.Background(), map[string]any{"loopId": "numbers"}, runCtx)
	if err != nil {
		t.Fatalf("loop breakpoint done failed: %v", err)
	}
	if boolFromAny(done["conditionMet"]) {
		t.Fatalf("expected loop breakpoint to stop: %#v", done)
	}
	if !boolFromAny(done["completed"]) || stringFromAny(done["branch"]) != "false" {
		t.Fatalf("expected completed false branch metadata: %#v", done)
	}

	again, err := app.rpaDesignerRunLoopData(context.Background(), nil, node, runCtx)
	if err != nil {
		t.Fatalf("loop data restart failed: %v", err)
	}
	if !boolFromAny(again["conditionMet"]) || again["value"] != 1 {
		t.Fatalf("expected loop state to restart after completion: %#v", again)
	}
	forced, err := app.rpaDesignerRunLoopBreakpoint(context.Background(), map[string]any{"loopId": "numbers", "clearLoop": true}, runCtx)
	if err != nil {
		t.Fatalf("forced loop breakpoint failed: %v", err)
	}
	if boolFromAny(forced["conditionMet"]) || stringFromAny(forced["branch"]) != "false" || !boolFromAny(forced["forcedBreak"]) {
		t.Fatalf("clearLoop should force the false/end branch: %#v", forced)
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
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{"items": []interface{}{map[string]interface{}{"name": "Alice", "score": 7}}},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
		Settings:   map[string]interface{}{"downloadSaveMode": "workflow-downloads"},
	}
	jsonOutput, err := app.rpaDesignerRunExportData(context.Background(), nil, map[string]any{
		"dataToExport": "variable",
		"variableName": "items",
		"type":         "json",
		"name":         "items",
	}, runCtx)
	if err != nil {
		t.Fatalf("json export failed: %v", err)
	}
	jsonPath := stringFromAny(jsonOutput["filePath"])
	if !boolFromAny(jsonOutput["saved"]) || !strings.HasSuffix(stringFromAny(jsonOutput["filename"]), ".json") || !strings.Contains(stringFromAny(jsonOutput["data"]), `"name": "Alice"`) || jsonPath == "" {
		t.Fatalf("unexpected json export output: %#v", jsonOutput)
	}
	t.Cleanup(func() { _ = os.Remove(jsonPath) })
	jsonFile, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read json export file: %v", err)
	}
	if !strings.Contains(string(jsonFile), `"name": "Alice"`) {
		t.Fatalf("json export file content mismatch: %s", string(jsonFile))
	}

	fallbackOutput, err := app.rpaDesignerRunExportData(context.Background(), nil, map[string]any{
		"dataToExport": "data-columns",
		"variableName": "items",
		"type":         "json",
		"name":         "items-fallback",
	}, runCtx)
	if err != nil {
		t.Fatalf("fallback export failed: %v", err)
	}
	fallbackPath := stringFromAny(fallbackOutput["filePath"])
	if fallbackOutput["source"] != "variable:fallback" || !strings.Contains(stringFromAny(fallbackOutput["data"]), `"name": "Alice"`) || fallbackPath == "" {
		t.Fatalf("table export should fall back to variable when table is empty: %#v", fallbackOutput)
	}
	t.Cleanup(func() { _ = os.Remove(fallbackPath) })

	customExportDir := t.TempDir()
	runCtx.Settings = map[string]interface{}{"downloadSaveMode": "browser-default"}
	csvOutput, err := app.rpaDesignerRunExportData(context.Background(), nil, map[string]any{
		"dataToExport": "variable",
		"variableName": "items",
		"type":         "csv",
		"name":         "items",
		"exportDir":    customExportDir,
		"addBOMHeader": false,
	}, runCtx)
	if err != nil {
		t.Fatalf("csv export failed: %v", err)
	}
	csvText := stringFromAny(csvOutput["data"])
	csvPath := stringFromAny(csvOutput["filePath"])
	if !boolFromAny(csvOutput["saved"]) || !strings.HasSuffix(stringFromAny(csvOutput["filename"]), ".csv") || !strings.Contains(csvText, "name,score") || !strings.Contains(csvText, "Alice,7") || csvPath == "" {
		t.Fatalf("unexpected csv export output: %#v", csvOutput)
	}
	if filepath.Clean(filepath.Dir(csvPath)) != filepath.Clean(customExportDir) {
		t.Fatalf("csv export should use custom exportDir: path=%q exportDir=%q output=%#v", csvPath, customExportDir, csvOutput)
	}
	if filepath.Clean(filepath.Dir(csvPath)) != filepath.Clean(stringFromAny(csvOutput["downloadDir"])) {
		t.Fatalf("downloadDir should match exported file dir: output=%#v", csvOutput)
	}
	csvFile, err := os.ReadFile(csvPath)
	if err != nil {
		t.Fatalf("read csv export file: %v", err)
	}
	if !strings.Contains(string(csvFile), "Alice,7") {
		t.Fatalf("csv export file content mismatch: %s", string(csvFile))
	}

	userDownloadDir := t.TempDir()
	runCtx.Settings = map[string]interface{}{
		"downloadSaveMode":  "user-directory",
		"downloadDirectory": userDownloadDir,
	}
	userDirOutput, err := app.rpaDesignerRunExportData(context.Background(), nil, map[string]any{
		"dataToExport": "variable",
		"variableName": "items",
		"type":         "json",
		"name":         "items-user-dir",
	}, runCtx)
	if err != nil {
		t.Fatalf("user directory export failed: %v", err)
	}
	userDirPath := stringFromAny(userDirOutput["filePath"])
	if !boolFromAny(userDirOutput["saved"]) || filepath.Clean(filepath.Dir(userDirPath)) != filepath.Clean(userDownloadDir) {
		t.Fatalf("user directory export should use settings downloadDirectory: output=%#v", userDirOutput)
	}

	runCtx.Settings = map[string]interface{}{"downloadSaveMode": "user-directory"}
	missingDirOutput, err := app.rpaDesignerRunExportData(context.Background(), nil, map[string]any{
		"dataToExport": "variable",
		"variableName": "items",
		"type":         "json",
		"name":         "items-missing-dir",
	}, runCtx)
	if err == nil || boolFromAny(missingDirOutput["saved"]) {
		t.Fatalf("user directory export without directory should fail without saving: output=%#v err=%v", missingDirOutput, err)
	}
}

func TestRpaDesignerExportDetailResultsNestedJSONAndFlatCSV(t *testing.T) {
	app := &App{}
	exportDir := t.TempDir()
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"__detailResults": []interface{}{
				map[string]interface{}{
					"target": map[string]interface{}{
						"itemId":    "958884259769",
						"detailUrl": "https://item.taobao.com/item.htm?id=958884259769",
						"title":     "列表标题",
					},
					"details": map[string]interface{}{
						"shopName":    "淡淡裤",
						"detailTitle": "牛仔短裤",
						"basePrice":   "19.8",
					},
					"skus": []interface{}{
						map[string]interface{}{"颜色分类": "深蓝色", "尺寸": "XS", "price": "19.8", "stockStatus": "有货"},
						map[string]interface{}{"颜色分类": "三分灰", "尺寸": "S", "price": "27.8", "stockStatus": "有货"},
					},
				},
			},
		},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
		Settings:   map[string]interface{}{"downloadSaveMode": "browser-default"},
	}
	jsonOutput, err := app.rpaDesignerRunExportData(context.Background(), nil, map[string]any{
		"dataToExport": "detail-results",
		"type":         "json",
		"name":         "detail-results",
		"exportDir":    exportDir,
	}, runCtx)
	if err != nil {
		t.Fatalf("detail json export failed: %v", err)
	}
	jsonText := stringFromAny(jsonOutput["data"])
	if !strings.Contains(jsonText, `"shopName": "淡淡裤"`) || !strings.Contains(jsonText, `"skus": [`) || !strings.Contains(jsonText, `"颜色分类": "深蓝色"`) {
		t.Fatalf("detail json should keep nested skus: %s", jsonText)
	}

	csvOutput, err := app.rpaDesignerRunExportData(context.Background(), nil, map[string]any{
		"dataToExport": "detail-results",
		"type":         "csv",
		"name":         "detail-results",
		"exportDir":    exportDir,
		"addBOMHeader": false,
	}, runCtx)
	if err != nil {
		t.Fatalf("detail csv export failed: %v", err)
	}
	csvText := stringFromAny(csvOutput["data"])
	if !strings.Contains(csvText, "shopName") || !strings.Contains(csvText, "detailTitle") || !strings.Contains(csvText, "颜色分类") || !strings.Contains(csvText, "尺寸") || !strings.Contains(csvText, "price") {
		t.Fatalf("detail csv should include parent and sku headers: %s", csvText)
	}
	if !strings.Contains(csvText, "淡淡裤") || !strings.Contains(csvText, "深蓝色") || !strings.Contains(csvText, "三分灰") || !strings.Contains(csvText, "27.8") {
		t.Fatalf("detail csv should flatten one row per sku: %s", csvText)
	}

	previewOutput, err := app.rpaDesignerRunExportData(context.Background(), nil, map[string]any{
		"dataToExport": "detail-results",
		"type":         "csv",
		"name":         "detail-results-preview",
		"previewOnly":  true,
		"addBOMHeader": false,
		"fieldMappings": []any{
			map[string]any{"source": "shopName", "target": "店铺名", "enabled": true},
			map[string]any{"source": "detailTitle", "target": "商品名", "enabled": true},
			map[string]any{"source": "price", "target": "SKU价格", "enabled": true},
			map[string]any{"source": "stockStatus", "target": "库存状态", "enabled": false},
		},
		"fieldOrder":  []any{"itemId", "店铺名", "商品名", "颜色分类", "尺寸", "SKU价格"},
		"previewRows": 1,
	}, runCtx)
	if err != nil {
		t.Fatalf("detail preview export failed: %v", err)
	}
	if boolFromAny(previewOutput["saved"]) || stringFromAny(previewOutput["filePath"]) != "" {
		t.Fatalf("previewOnly should not save files: %#v", previewOutput)
	}
	previewCSV := stringFromAny(previewOutput["data"])
	firstLine := strings.Split(previewCSV, "\n")[0]
	if !strings.HasPrefix(firstLine, "itemId,店铺名,商品名,颜色分类,尺寸,SKU价格") {
		t.Fatalf("field order or mappings not applied: %q csv=%s", firstLine, previewCSV)
	}
	if strings.Contains(previewCSV, "stockStatus") || strings.Contains(previewCSV, "库存状态") {
		t.Fatalf("disabled export field should be excluded: %s", previewCSV)
	}
	preview := anyMapFromAny(previewOutput["preview"])
	headers := rpaDesignerStringSliceFromAny(preview["headers"])
	if len(headers) < 6 || headers[1] != "店铺名" || headers[5] != "SKU价格" {
		t.Fatalf("preview headers should use mapped ordered fields: %#v", preview)
	}

	plainOutput, err := app.rpaDesignerRunExportData(context.Background(), nil, map[string]any{
		"dataToExport": "detail-results",
		"type":         "plain-text",
		"name":         "detail-results-text",
		"previewOnly":  true,
		"fieldMappings": []any{
			map[string]any{"source": "shopName", "target": "店铺名", "enabled": true},
			map[string]any{"source": "detailTitle", "target": "商品名", "enabled": true},
			map[string]any{"source": "price", "target": "SKU价格", "enabled": true},
		},
		"textTemplate": "第{{rowNumber}}行 {{店铺名}} {{商品名}} {{颜色分类}}/{{尺寸}} {{SKU价格}} {{detailUrl}}",
		"rowSeparator": "\\n---\\n",
	}, runCtx)
	if err != nil {
		t.Fatalf("detail plain text template export failed: %v", err)
	}
	plainText := stringFromAny(plainOutput["data"])
	if !strings.Contains(plainText, "第1行 淡淡裤 牛仔短裤 深蓝色/XS 19.8 https://item.taobao.com/item.htm?id=958884259769") ||
		!strings.Contains(plainText, "\n---\n第2行 淡淡裤 牛仔短裤 三分灰/S 27.8") {
		t.Fatalf("plain text template should render mapped flattened detail rows: %q", plainText)
	}
	plainPreview := anyMapFromAny(plainOutput["preview"])
	if stringFromAny(plainPreview["text"]) != plainText || plainPreview["rowCount"] != 2 {
		t.Fatalf("plain preview should include rendered text and row count: %#v", plainPreview)
	}
}

func TestRpaDesignerNotificationEmitsSystemNotificationEvent(t *testing.T) {
	app := &App{}
	var eventName string
	var notification map[string]interface{}
	app.setProtoEventSink(func(name string, payload []byte) {
		eventName = name
		response, err := protoipc.DecodeRpaDesignerJSONResponse(payload)
		if err != nil {
			t.Fatalf("decode notification event: %v", err)
		}
		if err := json.Unmarshal([]byte(response.ResultJSON), &notification); err != nil {
			t.Fatalf("decode notification json: %v", err)
		}
	})
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{"name": "Alice"},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
		RunID:      "run-1",
		WorkflowID: "workflow-1",
	}
	output, err := app.rpaDesignerRunNotification(map[string]any{
		"title":   "Hello {{variables.name}}",
		"message": "导出完成",
	}, runCtx)
	if err != nil {
		t.Fatalf("notification failed: %v", err)
	}
	if eventName != protoipc.EventRpaDesignerNotification || notification["title"] != "Hello Alice" || notification["message"] != "导出完成" {
		t.Fatalf("unexpected notification event name=%q notification=%#v", eventName, notification)
	}
	if !boolFromAny(output["systemNotification"]) || len(rpaDesignerNotificationList(runCtx)) != 1 {
		t.Fatalf("unexpected notification output=%#v variables=%#v", output, runCtx.Variables)
	}
}

func TestRpaDesignerRunHTTPExtractsJSONAndSavesData(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if r.Header.Get("X-Token") != "abc" {
			t.Fatalf("header template was not rendered: %q", r.Header.Get("X-Token"))
		}
		var payload map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if payload["count"] != "2" {
			t.Fatalf("body template was not rendered: %#v", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"name":"Alice","score":7},{"name":"Bob","score":8}],"meta":{"total":2}}`))
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{"token": "abc", "count": 2},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	output, err := rpaDesignerRunHTTP(context.Background(), map[string]any{
		"url":            server.URL,
		"method":         "POST",
		"contentType":    "json",
		"body":           `{"count":"{{variables.count}}"}`,
		"headers":        []any{map[string]any{"name": "X-Token", "value": "{{variables.token}}"}},
		"responseType":   "json",
		"dataPath":       "items",
		"assignVariable": true,
		"variableName":   "items",
		"saveData":       true,
		"dataColumn":     "$assignColumns",
	}, runCtx)
	if err != nil {
		t.Fatalf("http runner failed: %v output=%#v", err, output)
	}
	items := anySliceFromAny(output["value"])
	if len(items) != 2 {
		t.Fatalf("expected extracted items, got %#v", output["value"])
	}
	if len(rpaDesignerRunTable(runCtx)) != 2 || output["tableRows"] != 2 {
		t.Fatalf("expected response rows saved to table: output=%#v table=%#v", output, rpaDesignerRunTable(runCtx))
	}
	if len(anySliceFromAny(output["variable:items"])) != 2 {
		t.Fatalf("expected extracted items variable: output=%#v", output)
	}
}

func TestRpaDesignerRunHTTPFormBodyAndResponsePath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			t.Fatalf("unexpected content type: %s", r.Header.Get("Content-Type"))
		}
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		if r.Form.Get("q") != "phone" || r.Form.Get("page") != "2" {
			t.Fatalf("unexpected form body: %#v", r.Form)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{"query": "phone"},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
	}
	output, err := rpaDesignerRunHTTP(context.Background(), map[string]any{
		"url":            server.URL,
		"method":         "POST",
		"contentType":    "form",
		"body":           `{"q":"{{variables.query}}","page":2}`,
		"responseType":   "json",
		"dataPath":       "$response.status",
		"assignVariable": true,
		"variableName":   "status",
	}, runCtx)
	if err != nil {
		t.Fatalf("http form runner failed: %v output=%#v", err, output)
	}
	if output["value"] != 200.0 && output["value"] != 200 {
		t.Fatalf("expected $response.status extraction, got %#v", output["value"])
	}
	if output["variable:status"] != output["value"] {
		t.Fatalf("expected status variable output to be assigned: %#v", output)
	}
}

func TestRpaDesignerRunHTTPMultipartAutomaFileArray(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "local.txt")
	if err := os.WriteFile(filePath, []byte("local-data"), 0644); err != nil {
		t.Fatalf("write upload fixture failed: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/asset.txt" {
			_, _ = w.Write([]byte("remote-data"))
			return
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			t.Fatalf("unexpected content type: %s", r.Header.Get("Content-Type"))
		}
		if err := r.ParseMultipartForm(4 << 20); err != nil {
			t.Fatalf("parse multipart form: %v", err)
		}
		assertFile := func(field string, filename string, expected string) {
			t.Helper()
			files := r.MultipartForm.File[field]
			if len(files) != 1 {
				t.Fatalf("expected one multipart file for %s, got %#v", field, files)
			}
			if files[0].Filename != filename {
				t.Fatalf("unexpected filename for %s: %q", field, files[0].Filename)
			}
			opened, err := files[0].Open()
			if err != nil {
				t.Fatalf("open multipart file %s: %v", field, err)
			}
			defer opened.Close()
			body, err := io.ReadAll(opened)
			if err != nil {
				t.Fatalf("read multipart file %s: %v", field, err)
			}
			if string(body) != expected {
				t.Fatalf("unexpected multipart file %s body: %q", field, string(body))
			}
		}
		assertFile("upload", "custom.txt", "local-data")
		assertFile("remote", "asset.txt", "remote-data")
		assertFile("note", "blob", "plain note")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	bodyData, _ := json.Marshal([][]string{
		{"upload", filepath.ToSlash(filePath), "custom.txt"},
		{"remote", server.URL + "/asset.txt"},
		{"note", "plain note"},
	})
	output, err := rpaDesignerRunHTTP(context.Background(), map[string]any{
		"url":          server.URL + "/upload",
		"method":       "POST",
		"contentType":  "form-data",
		"body":         string(bodyData),
		"responseType": "json",
	}, &rpaDesignerRunContext{Variables: map[string]interface{}{}, LastOutput: map[string]interface{}{}, LastOK: true})
	if err != nil {
		t.Fatalf("http multipart runner failed: %v output=%#v", err, output)
	}
	if !boolFromAny(anyMapFromAny(output["data"])["ok"]) {
		t.Fatalf("expected json ok response, got %#v", output["data"])
	}
}

func TestRpaDesignerRunHTTPMultipartObjectFieldsRemainSupported(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("parse multipart fields: %v", err)
		}
		if r.MultipartForm.Value["name"][0] != "Alice" || r.MultipartForm.Value["score"][0] != "7" {
			t.Fatalf("unexpected multipart fields: %#v", r.MultipartForm.Value)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	output, err := rpaDesignerRunHTTP(context.Background(), map[string]any{
		"url":          server.URL,
		"method":       "POST",
		"contentType":  "form-data",
		"body":         `{"name":"Alice","score":7}`,
		"responseType": "json",
	}, &rpaDesignerRunContext{Variables: map[string]interface{}{}, LastOutput: map[string]interface{}{}, LastOK: true})
	if err != nil {
		t.Fatalf("http multipart fields failed: %v output=%#v", err, output)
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
	runCtx.Variables["title"] = "from variable"
	variableClipboard, err := app.rpaDesignerRunClipboard(context.Background(), &rpaDesignerTargetSession{}, map[string]any{
		"type":               "insert",
		"copySource":         "variable",
		"sourceVariableName": "title",
	}, runCtx)
	if err != nil {
		t.Fatalf("clipboard variable insert failed: %v", err)
	}
	if variableClipboard["value"] != "from variable" || runCtx.Variables["__clipboard"] != "from variable" || variableClipboard["source"] != "variable" {
		t.Fatalf("unexpected clipboard variable insert output: %#v variables=%#v", variableClipboard, runCtx.Variables)
	}
	runCtx.Variables["__table"] = []interface{}{
		map[string]interface{}{"copied_text": "first row"},
		map[string]interface{}{"copied_text": "last row"},
	}
	columnClipboard, err := app.rpaDesignerRunClipboard(context.Background(), &rpaDesignerTargetSession{}, map[string]any{
		"type":             "insert",
		"copySource":       "table-column",
		"sourceDataColumn": "copied_text",
	}, runCtx)
	if err != nil {
		t.Fatalf("clipboard table column insert failed: %v", err)
	}
	if columnClipboard["value"] != "last row" || runCtx.Variables["__clipboard"] != "last row" || intFromAny(columnClipboard["rowIndex"]) != 1 {
		t.Fatalf("unexpected clipboard table column insert output: %#v variables=%#v", columnClipboard, runCtx.Variables)
	}

	paramOutput, err := (&App{}).rpaDesignerRunParameterPrompt(context.Background(), map[string]any{
		"timeout": 50,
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
		DefinitionJSON: `{"schemaVersion":1,"nodes":[{"id":"note-1","type":"note","label":"注释","x":0,"y":0,"config":{}},{"id":"delay-1","type":"delay","label":"延迟","x":180,"y":0,"config":{"time":1}}],"edges":[{"id":"edge-1","source":"note-1","target":"delay-1","label":"","condition":"","edgeType":"normal","pathStrategy":"bezier","description":""}],"variables":{},"settings":{}}`,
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
	output, err := (&App{}).rpaDesignerRunWorkflowState(context.Background(), map[string]any{"type": "stop-current"}, &rpaDesignerRunContext{})
	if err != nil {
		t.Fatalf("workflow state failed: %v", err)
	}
	if !boolFromAny(output["stopWorkflow"]) {
		t.Fatalf("expected workflow state to stop current workflow: %#v", output)
	}
}

func TestRpaElementSelectorListModeScriptAndWireFields(t *testing.T) {
	contextJSON := `{"itemSelector":".item","listId":"items","fields":[{"relativeSelector":".title"}]}`
	script := rpaElementSelectorInjectionScript("list-field", contextJSON)
	for _, expected := range []string{"list-field", ".item", "__lemon-rpa-list-root", "__lemon-rpa-list-field", "__lemon-rpa-list-candidate", "relativeSelector", "listData"} {
		if !strings.Contains(script, expected) {
			t.Fatalf("selector list script missing %q", expected)
		}
	}
	if strings.Contains(script, "%!") {
		t.Fatalf("selector list script contains fmt formatting error: %s", script[:minInt(len(script), 500)])
	}
	if !strings.Contains(script, "drawListBoxes(detected.items, 'root');") {
		t.Fatalf("selector list root pick should keep list rows in blue root state")
	}
	clearDefinition := strings.Index(script, "function clearListBoxes()")
	stopDefinition := strings.Index(script, "window.__lemonRpaSelectorStop = function()")
	if clearDefinition < 0 || stopDefinition < 0 || clearDefinition > stopDefinition {
		t.Fatalf("selector list cleanup helper is outside stop callback scope")
	}

	request := protoipc.RpaDesignerProfileRequest{ProfileID: "profile-1", SelectorMode: "list-field", SelectorContext: contextJSON}
	decodedRequest, err := protoipc.DecodeRpaDesignerProfileRequest(protoipc.EncodeRpaDesignerProfileRequest(request))
	if err != nil {
		t.Fatalf("decode selector request: %v", err)
	}
	if decodedRequest.SelectorMode != request.SelectorMode || decodedRequest.SelectorContext != request.SelectorContext {
		t.Fatalf("selector request list fields lost: %#v", decodedRequest)
	}

	result := protoipc.RpaElementSelectorResult{Picked: true, ListDataJSON: `{"mode":"list-root","itemCount":5}`}
	decodedResult, err := protoipc.DecodeRpaElementSelectorResult(protoipc.EncodeRpaElementSelectorResult(result))
	if err != nil {
		t.Fatalf("decode selector result: %v", err)
	}
	if decodedResult.ListDataJSON != result.ListDataJSON {
		t.Fatalf("selector result list data lost: %#v", decodedResult)
	}
}

func TestRpaElementSelectorTurnstileCoordinateClickSupport(t *testing.T) {
	script := rpaElementSelectorInjectionScript("single", "")
	for _, expected := range []string{
		"selectorElementAtEventPoint",
		"elementsFromPoint",
		"selectorPageRootElement",
		"onPointerDown",
		"turnstileInfo",
		"directTurnstileResponseInput",
		"explicitTurnstileHost",
		"turnstileHostElement",
		"turnstileHostSelector",
		"turnstileDetected",
		"selectorActionAtPointer",
		"targetOffsetX",
		"source: 'selector-pointer'",
		"iframeCaptureShields",
		"refreshIframeCaptureShields",
		"turnstileHostForResponse",
		"appendTurnstileCaptureShields",
		"__lemon-rpa-turnstile-shield",
		"__lemon-rpa-iframe-shield",
		"requiresCoordinateClick",
		"cloudflare-turnstile-host",
		"isTurnstileBox",
		"Math.min(Math.max(26, rect.width * 0.13), 46)",
		"actionHint: turnstile.detected ? 'coordinate-click'",
		"selectorInteractiveFormTarget",
		"formControlIsVisible",
		"siblingLabel",
	} {
		if !strings.Contains(script, expected) {
			t.Fatalf("selector script missing Turnstile coordinate-click support %q", expected)
		}
	}
	stableSelector := `tag + ':has(> input[name="cf-turnstile-response"])'`
	dynamicSelector := `const idCandidate = tag + ':has(> #'`
	if stableIndex, dynamicIndex := strings.Index(script, stableSelector), strings.Index(script, dynamicSelector); stableIndex < 0 || dynamicIndex < 0 || stableIndex > dynamicIndex {
		t.Fatalf("Turnstile selector should prefer the stable response name before the dynamic widget id")
	}

	clickScript := rpaDesignerClickExpression(map[string]any{
		"selector":       "div:has(> input[name=\"cf-turnstile-response\"])",
		"findBy":         "cssSelector",
		"selectorAction": map[string]any{"requiresCoordinateClick": true, "targetKind": "cloudflare-turnstile-host", "clickPoint": map[string]any{"x": 120, "y": 240}},
	})
	for _, expected := range []string{"coordinateClickRequired", "selectorPick", "isTurnstileTarget", "visibleTurnstileElement", "findTurnstileHost", "configuredTargetOffset", "targetOffsetX", "resolvedSelector", "cf-turnstile-response", "Math.min(Math.max(26, rect.width * 0.13), 46)", "turnstileHostResolved", "turnstileLocatorStrategy", "dynamic-turnstile-host", "当前验证组件尚未出现或不可见", "cdp-coordinate-click"} {
		if !strings.Contains(clickScript, expected) {
			t.Fatalf("click script missing coordinate fallback %q", expected)
		}
	}
	for _, expected := range []string{"visibleResponses", "pendingResponses", "hostForResponse", "input.value", "cf-turnstile-response", "challenges.cloudflare.com"} {
		if !strings.Contains(rpaDesignerTurnstileHostReadyExpression, expected) {
			t.Fatalf("turnstile host readiness expression missing current-widget check %q", expected)
		}
	}

	output := map[string]interface{}{"requiresCoordinateClick": true, "clickPoint": map[string]interface{}{"x": 12.5, "y": 33.25}}
	if !rpaDesignerClickOutputRequiresCoordinateClick(output, map[string]any{}) {
		t.Fatalf("coordinate click output should be detected")
	}
	if x, y, ok := rpaDesignerClickOutputPoint(output, map[string]any{}); !ok || x != 12.5 || y != 33.25 {
		t.Fatalf("unexpected coordinate click point: %v, %v, %v", x, y, ok)
	}
	if !rpaDesignerIsCloudflareTurnstileURL("https://challenges.cloudflare.com/cdn-cgi/challenge-platform/iframe") {
		t.Fatalf("Cloudflare Turnstile iframe URL should be detected")
	}
	if rpaDesignerIsCloudflareTurnstileURL("https://accounts.x.ai/sign-up") {
		t.Fatalf("ordinary page URL should not be detected as Turnstile")
	}
}

func TestRpaElementSelectorClickTargetCapturesSubmitButtonOnPointerDown(t *testing.T) {
	script := rpaElementSelectorInjectionScript("single", `{"purpose":"click-target"}`)
	for _, expected := range []string{
		"selectorSemanticTarget",
		"el.closest('button, a[href]",
		"const label = el.closest('label')",
		"label.control || label.querySelector('input:not([type=\"hidden\"]), select, textarea, button')",
		"suppressFollowupActivation",
		"doc.addEventListener('submit', block, true)",
		"event.stopImmediatePropagation",
		"clickTargetPick",
		"? (actualEventTarget(event) || selectorElementAtEventPoint(event))",
		"onClick(event, target)",
	} {
		if !strings.Contains(script, expected) {
			t.Fatalf("selector click-target script missing %q", expected)
		}
	}
}

func TestRpaDesignerFormsSupportsCheckableControls(t *testing.T) {
	formsScript := rpaDesignerFormsExpression(map[string]any{
		"selector": "input[name=choice]",
		"findBy":   "cssSelector",
		"type":     "radio",
		"selected": true,
	})
	for _, expected := range []string{
		"function isCheckable(item)",
		"menuitemcheckbox",
		"function checkedState(item)",
		"function setCheckedState(item, desired, configuredType)",
		"item.click()",
		"原生单选框不能取消整个分组",
		"clickMethod: checkResult.clicked ? \"dom-click\" : \"none\"",
		"dispatchInputEvents(item, desired)",
		"[role='menuitemradio']",
		"setFormValue(el, option.value)",
	} {
		if !strings.Contains(formsScript, expected) {
			t.Fatalf("forms script missing checkable control support %q", expected)
		}
	}

	selectorScript := rpaElementSelectorInjectionScript("form-controls", "")
	for _, expected := range []string{
		"menuitemcheckbox",
		"menuitemradio",
		"role === 'switch'",
		"checked:",
		"suggestedType",
	} {
		if !strings.Contains(selectorScript, expected) {
			t.Fatalf("form selector script missing checkable metadata %q", expected)
		}
	}
}

func TestRpaDesignerSelectorScriptSignatureTracksModeAndContext(t *testing.T) {
	base := &rpaDesignerTargetSession{SelectorMode: "list-root", SelectorContext: ""}
	field := &rpaDesignerTargetSession{SelectorMode: "list-field", SelectorContext: `{"itemSelector":".item"}`}
	fieldWithMoreContext := &rpaDesignerTargetSession{SelectorMode: "list-field", SelectorContext: `{"itemSelector":".item","fields":[{"relativeSelector":".title"}]}`}

	if rpaDesignerSelectorScriptSignature(base) == rpaDesignerSelectorScriptSignature(field) {
		t.Fatalf("selector signature must change when switching from list root to list field")
	}
	if rpaDesignerSelectorScriptSignature(field) == rpaDesignerSelectorScriptSignature(fieldWithMoreContext) {
		t.Fatalf("selector signature must change when list field context changes")
	}
	if got := rpaDesignerSelectorScriptSignature(nil); got != "" {
		t.Fatalf("nil selector signature = %q, want empty", got)
	}
}

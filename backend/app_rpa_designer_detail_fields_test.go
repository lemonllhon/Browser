package backend

import (
	"strings"
	"testing"
	"time"
)

func TestRpaDesignerDetailFieldShouldWait(t *testing.T) {
	config := map[string]any{}
	if !rpaDesignerDetailFieldShouldWait(map[string]any{"required": true}, config) {
		t.Fatalf("required detail field should wait by default")
	}
	if rpaDesignerDetailFieldShouldWait(map[string]any{"required": true}, map[string]any{"waitForDetailFields": false}) {
		t.Fatalf("node-level waitForDetailFields=false should disable default waiting")
	}
	if !rpaDesignerDetailFieldShouldWait(map[string]any{"waitForSelector": true}, map[string]any{"waitForDetailFields": false}) {
		t.Fatalf("field-level waitForSelector=true should override node-level disabled waiting")
	}
	if rpaDesignerDetailFieldShouldWait(map[string]any{"waitForSelector": false, "required": true}, config) {
		t.Fatalf("field-level waitForSelector=false should disable waiting")
	}
}

func TestRpaDesignerDetailFieldsCommandTimeout(t *testing.T) {
	config := map[string]any{
		"detailFieldWaitTimeoutMs": 8000,
		"detailFields": []map[string]interface{}{
			{"name": "商品名", "selector": "h1", "required": true},
			{"name": "价格", "selector": ".price", "waitForSelector": true},
			{"name": "店铺", "selector": ".shop", "required": false},
		},
	}
	got := rpaDesignerDetailFieldsCommandTimeout(config)
	want := 26 * time.Second
	if got != want {
		t.Fatalf("unexpected detail-fields timeout: got %s want %s", got, want)
	}
}

func TestRpaDesignerDetailFieldsExpressionCapsOptionalWait(t *testing.T) {
	expression := rpaDesignerDetailFieldsExpression(map[string]any{
		"detailFieldWaitTimeoutMs": 15000,
		"detailFields": []map[string]any{
			{"name": "分类", "selector": ".category", "required": false, "waitForSelector": true},
		},
	})
	for _, expected := range []string{
		"optionalDetailFieldWaitTimeoutMs",
		"capOptionalDetailFieldWait",
		"!(field && field.required)",
		"Math.min(timeout, optionalTimeoutMs)",
	} {
		if !strings.Contains(expression, expected) {
			t.Fatalf("detail-fields expression should contain optional wait guard %q", expected)
		}
	}
}

func TestRpaDesignerRecoverClickTargetsFromRunContextRows(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"items": []interface{}{
				map[string]interface{}{
					"详情链接": "https://item.taobao.com/item.htm?id=958884259769&skuId=5890468825867&foo=ignored",
					"商品名":  "测试商品",
					"价格":   "19.8",
				},
			},
		},
		LastOutput: map[string]interface{}{},
	}

	targets := rpaDesignerRecoverClickTargetsFromRunContext(map[string]any{"maxTargets": 10}, runCtx, "taobaoitems")
	if len(targets) != 1 {
		t.Fatalf("expected one recovered target, got %d: %#v", len(targets), targets)
	}
	target := targets[0]
	if target["itemId"] != "958884259769" {
		t.Fatalf("unexpected itemId: %#v", target["itemId"])
	}
	if target["skuId"] != "5890468825867" {
		t.Fatalf("unexpected skuId: %#v", target["skuId"])
	}
	if target["title"] != "测试商品" || target["price"] != "19.8" {
		t.Fatalf("unexpected title/price: %#v", target)
	}
	if target["normalizedUrl"] != "https://item.taobao.com/item.htm?id=958884259769&skuId=5890468825867" {
		t.Fatalf("unexpected normalized url: %#v", target["normalizedUrl"])
	}
}

func TestRpaDesignerClickLoopTargetURLPrefersPoolTarget(t *testing.T) {
	current := map[string]interface{}{
		"detailUrl":     "https://item.taobao.com/item.htm?id=1",
		"normalizedUrl": "https://item.taobao.com/item.htm?id=1&skuId=pool",
		"href":          "https://item.taobao.com/item.htm?id=1&from=pool",
	}
	clickOutput := map[string]interface{}{
		"href": "https://item.taobao.com/item.htm?id=wrong",
	}
	if got := rpaDesignerClickLoopTargetURL(current, clickOutput); got != "https://item.taobao.com/item.htm?id=1" {
		t.Fatalf("loop target should prefer pool URL over click output, got %q", got)
	}
	delete(current, "detailUrl")
	if got := rpaDesignerClickLoopTargetURL(current, clickOutput); got != "https://item.taobao.com/item.htm?id=1&skuId=pool" {
		t.Fatalf("loop target should fall back to normalized pool URL, got %q", got)
	}
}

func TestRpaDesignerClickDetailTargetWaitTimeoutCapsFallbackCreate(t *testing.T) {
	timeout := rpaDesignerClickDetailTargetWaitTimeout(map[string]any{
		"waitNewTabTimeout":          15000,
		"fallbackCreateDetailTarget": true,
	})
	if timeout != 2500*time.Millisecond {
		t.Fatalf("fallback direct create should cap target wait, got %s", timeout)
	}
	timeout = rpaDesignerClickDetailTargetWaitTimeout(map[string]any{
		"waitNewTabTimeout":          15000,
		"fallbackCreateDetailTarget": false,
	})
	if timeout != 15*time.Second {
		t.Fatalf("without fallback create target wait should respect config, got %s", timeout)
	}
}

func TestRpaDesignerLongDetailLoopExtendsDefaultRunnerTimeout(t *testing.T) {
	definition := rpaDesignerWorkflowDefinition{
		Nodes: []rpaDesignerWorkflowNode{
			{ID: "click", Type: "event-click", Config: map[string]any{"clickMode": "loop-targets"}},
			{ID: "sku", Type: "get-text", Config: map[string]any{"captureMode": "dynamic"}},
			{ID: "export", Type: "export-data", Config: map[string]any{}},
		},
	}
	if got := rpaDesignerResolvedRunnerTimeoutMs(map[string]interface{}{"runnerTimeoutMs": 120000}, definition); got != 600000 {
		t.Fatalf("long detail loop should auto-extend default timeout, got %d", got)
	}
	if got := rpaDesignerResolvedRunnerTimeoutMs(map[string]interface{}{"runnerTimeoutMs": 90000}, definition); got != 90000 {
		t.Fatalf("explicit non-default timeout should be respected, got %d", got)
	}
}

func TestRpaDesignerCompactStepLogSummarizesLargeVariables(t *testing.T) {
	rows := []interface{}{}
	for index := 0; index < 20; index++ {
		rows = append(rows, map[string]interface{}{"index": index, "name": "商品"})
	}
	step := RpaDesignerStepLog{
		Input: map[string]interface{}{
			"variables": map[string]interface{}{
				"__table": rows,
			},
		},
		Output: map[string]interface{}{
			"variable:__table": rows,
			"rows":             rows,
		},
	}
	compacted := rpaDesignerCompactStepLog(step)
	inputVars := anyMapFromAny(compacted.Input["variables"])
	tableSummary := anyMapFromAny(inputVars["__table"])
	if tableSummary["type"] != "array" || intFromAny(tableSummary["count"]) != 20 {
		t.Fatalf("expected input __table summary, got %#v", tableSummary)
	}
	outputTable := anyMapFromAny(compacted.Output["variable:__table"])
	if outputTable["type"] != "array" || intFromAny(outputTable["count"]) != 20 {
		t.Fatalf("expected output variable summary, got %#v", outputTable)
	}
	outputRows := anyMapFromAny(compacted.Output["rows"])
	if outputRows["type"] != "array" || intFromAny(outputRows["count"]) != 20 {
		t.Fatalf("expected output rows summary, got %#v", outputRows)
	}
}

func TestRpaDesignerDynamicCaptureLongLoopBudget(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"__lastClickTarget": map[string]interface{}{"poolId": "items", "detailUrl": "https://item.taobao.com/item.htm?id=1"},
			"__clickTargetPools": map[string]interface{}{
				"items": map[string]interface{}{
					"index": 1,
					"targets": []interface{}{
						map[string]interface{}{"detailUrl": "https://item.taobao.com/item.htm?id=1"},
						map[string]interface{}{"detailUrl": "https://item.taobao.com/item.htm?id=2"},
					},
				},
			},
		},
	}
	config := rpaDesignerDynamicCaptureConfigForRun(map[string]any{
		"dynamicCapture": map[string]any{"maxCombinations": 200},
	}, runCtx)
	dynamic := anyMapFromAny(config["dynamicCapture"])
	if intFromAny(dynamic["runtimeBudgetMs"]) != 18000 || intFromAny(dynamic["timeoutMs"]) != 22000 {
		t.Fatalf("expected long loop dynamic budget, got %#v", dynamic)
	}
	if config["longLoopDynamicBudget"] != true {
		t.Fatalf("expected long loop budget marker, got %#v", config)
	}
}

func TestRpaDesignerClickCollectAllowEmptyStrategy(t *testing.T) {
	if !rpaDesignerClickCollectAllowEmpty(map[string]any{}) {
		t.Fatalf("collect-targets should continue on empty targets by default")
	}
	if rpaDesignerClickCollectAllowEmpty(map[string]any{"emptyTargetStrategy": "fail"}) {
		t.Fatalf("emptyTargetStrategy=fail should stop on empty targets")
	}
	if !rpaDesignerClickCollectAllowEmpty(map[string]any{"allowEmptyTargets": true}) {
		t.Fatalf("allowEmptyTargets=true should continue on empty targets")
	}
}

func TestRpaDesignerListCaptureWaitSelectorSkipsPlaceholder(t *testing.T) {
	listCapture := map[string]any{
		"itemSelector": ".rpa-list-item",
		"itemFindBy":   "cssSelector",
		"fields": []interface{}{
			map[string]interface{}{"relativeSelector": `a[href*="item.taobao.com"]`, "findBy": "cssSelector"},
		},
	}

	selector, findBy := rpaDesignerListCaptureWaitSelector(listCapture, map[string]any{"findBy": "cssSelector"})
	if selector != `a[href*="item.taobao.com"]` {
		t.Fatalf("expected field selector fallback, got %q", selector)
	}
	if findBy != "cssSelector" {
		t.Fatalf("unexpected findBy: %q", findBy)
	}
}

func TestRpaDesignerDetailResultKeepsListFieldAliases(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"__lastClickTarget": map[string]interface{}{
				"title":     "列表商品名",
				"price":     "19.8",
				"sales":     "1000+人付款",
				"shop":      "测试店铺",
				"detailUrl": "https://item.taobao.com/item.htm?id=958884259769",
				"rowIndex":  3,
			},
		},
		LastOutput: map[string]interface{}{},
	}
	result := rpaDesignerBuildDetailResult(runCtx, map[string]interface{}{
		"详情商品名": "详情商品名",
	}, []map[string]interface{}{
		{"颜色分类": "红色", "价格": "29.9"},
	})
	normalized := rpaDesignerNormalizeDetailResult(result)
	for key, want := range map[string]interface{}{
		"listTitle":      "列表商品名",
		"listPrice":      "19.8",
		"listSales":      "1000+人付款",
		"listShop":       "测试店铺",
		"detailUrl":      "https://item.taobao.com/item.htm?id=958884259769",
		"sourceRowIndex": 3,
		"详情商品名":          "详情商品名",
	} {
		if got := normalized[key]; got != want {
			t.Fatalf("unexpected normalized %s: got %#v want %#v; full=%#v", key, got, want, normalized)
		}
	}
	flat := rpaDesignerFlattenDetailResultsForCSV([]interface{}{result})
	if len(flat) != 1 {
		t.Fatalf("expected one flat row, got %d: %#v", len(flat), flat)
	}
	if flat[0]["listPrice"] != "19.8" || flat[0]["价格"] != "29.9" {
		t.Fatalf("expected list price and sku price to coexist, got %#v", flat[0])
	}
}

func TestRpaDesignerDynamicCaptureDiagnostics(t *testing.T) {
	output := map[string]interface{}{
		"rows": []map[string]interface{}{
			{"颜色分类": "红色", "价格": "19.8"},
			{"颜色分类": "蓝色", "价格": "29.8"},
			{"颜色分类": "灰色", "disabled": true},
		},
		"comboLogs": []map[string]any{
			{
				"wait": map[string]any{"changed": true, "mode": "text-change", "before": map[string]any{"value": "19.8"}, "after": map[string]any{"value": "29.8"}},
				"fields": []map[string]any{
					{"name": "价格", "matchedSelector": ".tb-price", "matchedFindBy": "cssSelector", "fallbackUsed": false, "fallbackIndex": -1, "targetCount": 1},
				},
			},
			{
				"wait": map[string]any{"changed": false, "timedOut": true, "mode": "text-change", "before": map[string]any{"value": "19.8"}, "after": map[string]any{"value": "19.8"}},
				"fields": []map[string]any{
					{"name": "价格", "matchedSelector": "[data-price]", "matchedFindBy": "cssSelector", "fallbackUsed": true, "fallbackIndex": 0, "targetCount": 1},
				},
			},
			{
				"disabled": true,
				"wait":     map[string]any{"changed": false, "skipped": true, "mode": "text-change"},
				"fields": []map[string]any{
					{"name": "价格", "matchedSelector": ".tb-price", "matchedFindBy": "cssSelector", "fallbackUsed": false, "fallbackIndex": -1, "targetCount": 0},
				},
			},
		},
	}

	rows := rpaDesignerApplyDynamicCaptureDiagnostics(output, map[string]any{
		"dynamicCapture": map[string]any{"requireChangeConfirmation": true},
	})
	if len(rows) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(rows))
	}
	if rows[0]["__changeConfirmed"] != true {
		t.Fatalf("first row should be change-confirmed: %#v", rows[0])
	}
	if rows[1]["__changeConfirmed"] != false || rows[1]["__changeTimedOut"] != true {
		t.Fatalf("second row should carry timed-out change diagnostics: %#v", rows[1])
	}
	if warning := stringFromAny(rows[1]["__changeWarning"]); !strings.Contains(warning, "等待变化超时") {
		t.Fatalf("expected timeout warning, got %q", warning)
	}
	if rows[1]["__priceSourceSelector"] != "[data-price]" || rows[1]["__priceSourceFallbackUsed"] != true {
		t.Fatalf("expected price fallback source diagnostics, got %#v", rows[1])
	}
	if rows[2]["__changeWarning"] != nil {
		t.Fatalf("disabled row should not warn about unconfirmed change: %#v", rows[2])
	}
	diagnostics := anyMapFromAny(output["dynamicDiagnostics"])
	for key, want := range map[string]int{
		"combinationCount":     3,
		"confirmedChangeCount": 1,
		"unchangedCount":       1,
		"timedOutChangeCount":  1,
		"disabledCount":        1,
		"fieldFallbackUses":    1,
		"priceFallbackUses":    1,
		"warningCount":         1,
	} {
		if got := intFromAny(diagnostics[key]); got != want {
			t.Fatalf("unexpected diagnostics %s: got %d want %d; full=%#v", key, got, want, diagnostics)
		}
	}
	if warnings := anySliceFromAny(output["warnings"]); len(warnings) != 1 {
		t.Fatalf("expected one output warning, got %#v", output["warnings"])
	}
}

func TestRpaDesignerClickExpressionsUseRealisticClick(t *testing.T) {
	clickExpression := rpaDesignerClickExpression(map[string]any{"selector": "a", "findBy": "cssSelector"})
	for _, expected := range []string{"function rpaDesignerRealisticClick", "const clickResult = rpaDesignerRealisticClick(el)", "clickMethod"} {
		if !strings.Contains(clickExpression, expected) {
			t.Fatalf("click expression should contain %q", expected)
		}
	}

	dynamicExpression := rpaDesignerDynamicCaptureExpression(map[string]any{
		"dynamicCapture": map[string]any{
			"actionGroups": []map[string]any{{"name": "颜色", "selector": ".sku"}},
			"captureFields": []map[string]any{
				{"name": "价格", "selector": ".price"},
			},
		},
	})
	for _, expected := range []string{"function rpaDesignerRealisticClick", "const clickResult = rpaDesignerRealisticClick(el)", "method: clickResult.method"} {
		if !strings.Contains(dynamicExpression, expected) {
			t.Fatalf("dynamic expression should contain %q", expected)
		}
	}
}

func TestRpaDesignerDynamicCapturePreviewExpressionScansConfiguredSelectors(t *testing.T) {
	expression := rpaDesignerDynamicCapturePreviewExpression(map[string]any{
		"dynamicCapture": map[string]any{
			"waitForChangeSelector": ".price",
			"actionGroups": []map[string]any{
				{"name": "颜色", "optionSelector": ".sku-color button"},
			},
			"captureFields": []map[string]any{
				{"name": "价格", "selector": ".price", "fallbackSelector": "[data-price]"},
			},
		},
	})
	for _, expected := range []string{
		"captureMode: \"dynamic-preview\"",
		"function scanGroup",
		"function scanFieldCandidate",
		"fieldSelectorCandidates(field)",
		"waitTarget",
		"sampleValues",
	} {
		if !strings.Contains(expression, expected) {
			t.Fatalf("dynamic preview expression should contain %q", expected)
		}
	}
}

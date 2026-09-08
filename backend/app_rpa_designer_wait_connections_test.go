package backend

import (
	"context"
	"strings"
	"testing"
)

func TestRpaDesignerRunWaitConnectionsRecordsArrivals(t *testing.T) {
	runCtx := &rpaDesignerRunContext{RunID: "run-wc", WorkflowID: "wf-wc", Variables: map[string]interface{}{}}
	node := rpaDesignerWorkflowNode{ID: "join", Type: "wait-connections", Config: map[string]any{}}

	runCtx.LastNodeID = "branch-a"
	first, err := rpaDesignerRunWaitConnections(context.Background(), node, runCtx)
	if err != nil {
		t.Fatalf("首次到达失败: %v", err)
	}
	second, err := rpaDesignerRunWaitConnections(context.Background(), node, runCtx)
	if err != nil {
		t.Fatalf("二次到达失败: %v", err)
	}

	arrivals, ok := second["arrivedFlows"].([]interface{})
	if !ok || len(arrivals) != 2 {
		t.Fatalf("期望累计 2 次到达，实际=%#v", second["arrivedFlows"])
	}
	firstArrival := arrivals[0].(map[string]interface{})
	if firstArrival["fromNodeID"] != "branch-a" {
		t.Fatalf("期望首次到达来自 branch-a，实际=%v", firstArrival["fromNodeID"])
	}
	if first["matched"] != true || second["matched"] != true {
		t.Fatalf("非 specificFlow 时应视为命中，实际=%v/%v", first["matched"], second["matched"])
	}
}

func TestRpaDesignerRunWaitConnectionsMatchesSpecificFlow(t *testing.T) {
	runCtx := &rpaDesignerRunContext{RunID: "run-wc", WorkflowID: "wf-wc", Variables: map[string]interface{}{}}
	node := rpaDesignerWorkflowNode{ID: "join", Type: "wait-connections", Config: map[string]any{
		"specificFlow": true,
		"flowBlockId":  "branch-b",
	}}

	runCtx.LastNodeID = "branch-a"
	missed, err := rpaDesignerRunWaitConnections(context.Background(), node, runCtx)
	if err != nil {
		t.Fatalf("specificFlow 未命中路径失败: %v", err)
	}
	if missed["matched"] != false {
		t.Fatalf("branch-a 不应命中 branch-b，实际=%v", missed["matched"])
	}
	if !strings.Contains(missed["message"].(string), "branch-b") {
		t.Fatalf("未命中提示应包含目标分支，实际=%v", missed["message"])
	}

	runCtx.LastNodeID = "branch-b"
	hit, err := rpaDesignerRunWaitConnections(context.Background(), node, runCtx)
	if err != nil {
		t.Fatalf("specificFlow 命中路径失败: %v", err)
	}
	if hit["matched"] != true {
		t.Fatalf("branch-b 应命中，实际=%v", hit["matched"])
	}
	expected, ok := hit["expectedFlows"].([]string)
	if !ok || len(expected) != 1 || expected[0] != "branch-b" {
		t.Fatalf("期望 expectedFlows=[branch-b]，实际=%#v", hit["expectedFlows"])
	}
	state := runCtx.Variables["__waitConnections"].(map[string]interface{})["join"].(map[string]interface{})
	arrivals := state["arrivals"].([]interface{})
	if len(arrivals) != 2 {
		t.Fatalf("到达记录应累计到运行变量，实际=%d", len(arrivals))
	}
}

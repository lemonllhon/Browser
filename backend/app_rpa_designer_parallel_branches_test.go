package backend

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// diamondDefinition 构造 canonical 菱形图：
// start(note) 扇出到两条分支（A=delay、B=webhook），双入边汇合到 wait-connections。
func diamondDefinition(webhookURL string) rpaDesignerWorkflowDefinition {
	return rpaDesignerWorkflowDefinition{
		Nodes: []rpaDesignerWorkflowNode{
			{ID: "start", Type: "note"},
			{ID: "branchA1", Type: "delay", Config: map[string]any{"time": 450}},
			{ID: "branchB1", Type: "webhook", Config: map[string]any{
				"url": webhookURL, "assignVariable": true, "variableName": "branchResponse",
			}},
			{ID: "join", Type: "wait-connections"},
		},
		Edges: []rpaDesignerWorkflowEdge{
			{ID: "e1", Source: "start", Target: "branchA1"},
			{ID: "e2", Source: "start", Target: "branchB1"},
			{ID: "e3", Source: "branchA1", Target: "join"},
			{ID: "e4", Source: "branchB1", Target: "join"},
		},
	}
}

func TestRpaDesignerParallelBranchesRunConcurrentlyAndJoin(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = fmt.Fprint(w, `{"done":true}`)
	}))
	defer srv.Close()

	definition := diamondDefinition(srv.URL)
	runCtx := &rpaDesignerRunContext{RunID: "run-parallel", WorkflowID: "wf-parallel", Variables: map[string]interface{}{}}
	app := &App{}

	startedAt := time.Now()
	steps, err := app.rpaDesignerRunInlineDefinition(context.Background(), &rpaDesignerTargetSession{}, definition, runCtx, "start", 100)
	elapsed := time.Since(startedAt)

	if err != nil {
		t.Fatalf("并行分支运行失败: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("期望 webhook 分支被真实执行一次，实际命中=%d", hits.Load())
	}
	if elapsed >= 850*time.Millisecond {
		t.Fatalf("期望双 450ms 分支并行执行（<850ms），实际耗时=%s", elapsed)
	}
	if runCtx.Variables["branchResponse"] == nil {
		t.Fatalf("期望分支变量被合并回主运行，实际=%#v", runCtx.Variables)
	}

	joinExecutions := 0
	for _, step := range steps {
		if step.NodeType == "wait-connections" {
			joinExecutions++
		}
	}
	if joinExecutions != 1 {
		t.Fatalf("期望汇合节点恰好执行一次，实际=%d（steps=%d）", joinExecutions, len(steps))
	}

	state, ok := runCtx.Variables["__waitConnections"].(map[string]interface{})
	if !ok {
		t.Fatalf("期望 __waitConnections 状态存在，实际=%#v", runCtx.Variables["__waitConnections"])
	}
	entry, ok := state["join"].(map[string]interface{})
	if !ok {
		t.Fatalf("期望 join 到达记录存在，实际=%#v", state)
	}
	arrivals, ok := entry["arrivals"].([]interface{})
	if !ok || len(arrivals) < 2 {
		t.Fatalf("期望 join 至少记录 2 次到达，实际=%#v", entry["arrivals"])
	}
}

func TestRpaDesignerParallelBranchesPropagateFailureAndCancelSiblings(t *testing.T) {
	definition := diamondDefinition("http://127.0.0.1:1/")
	runCtx := &rpaDesignerRunContext{RunID: "run-fail", WorkflowID: "wf-fail", Variables: map[string]interface{}{}}
	app := &App{}

	startedAt := time.Now()
	steps, err := app.rpaDesignerRunInlineDefinition(context.Background(), &rpaDesignerTargetSession{}, definition, runCtx, "start", 100)
	elapsed := time.Since(startedAt)

	if err == nil {
		t.Fatal("期望失败分支让整次运行失败")
	}
	if elapsed >= 400*time.Millisecond {
		t.Fatalf("期望失败分支取消兄弟分支的延迟等待，实际耗时=%s", elapsed)
	}
	for _, step := range steps {
		if step.NodeType == "wait-connections" {
			t.Fatal("分支失败后不应再执行汇合节点")
		}
	}
}

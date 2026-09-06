package rpa

import (
	"path/filepath"
	"testing"
	"time"

	"trace-browser/backend/internal/database"
)

func newAIDAOForTest(t *testing.T) *SQLiteDAO {
	t.Helper()
	db, err := database.NewDB(filepath.Join(t.TempDir(), "rpa-ai-test.db"))
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return NewSQLiteDAO(db.GetConn())
}

func TestRecordAndListAIAgentRuns(t *testing.T) {
	dao := newAIDAOForTest(t)
	run := AIAgentRun{
		RunID: "designer-run-1-ai-node-1", WorkflowID: "wf-1", NodeID: "node-1", Kind: "node",
		Objective: "完成登录", Status: "success", StopReason: "objective_completed",
		Summary: "已提交登录表单", StepCount: 3, MaxSteps: 20, DurationMs: 4200,
		StartedAt: time.Now().Format(time.RFC3339Nano),
	}
	if err := dao.RecordAIAgentRun(run); err != nil {
		t.Fatalf("record run: %v", err)
	}
	// 同 runId 再写一次应覆盖而非新增。
	run.Summary = "更新后的摘要"
	if err := dao.RecordAIAgentRun(run); err != nil {
		t.Fatalf("re-record run: %v", err)
	}
	takeover := run
	takeover.RunID = "designer-run-1-ai-takeover-2"
	takeover.Kind = "takeover"
	takeover.WorkflowID = "wf-2"
	if err := dao.RecordAIAgentRun(takeover); err != nil {
		t.Fatalf("record takeover: %v", err)
	}
	runs, err := dao.ListAIAgentRuns("wf-1", 10)
	if err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs) != 1 || runs[0].Summary != "更新后的摘要" || runs[0].Kind != "node" {
		t.Fatalf("unexpected runs: %+v", runs)
	}
	all, err := dao.ListAIAgentRuns("", 10)
	if err != nil {
		t.Fatalf("list all runs: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 runs across workflows, got %d", len(all))
	}
}

func TestRecordAIAgentStepsIdempotent(t *testing.T) {
	dao := newAIDAOForTest(t)
	run := AIAgentRun{RunID: "run-steps-1", WorkflowID: "wf-1", Status: "success", Kind: "node"}
	if err := dao.RecordAIAgentRun(run); err != nil {
		t.Fatalf("record run: %v", err)
	}
	steps := []AIAgentStep{
		{RunID: run.RunID, StepIndex: 1, Tool: "wait", OK: true, Summary: "等待元素出现", DurationMs: 320},
		{RunID: run.RunID, StepIndex: 2, Tool: "click", OK: false, Error: "element not found", Result: map[string]any{"selector": "#x"}},
	}
	if err := dao.RecordAIAgentSteps(run.RunID, steps); err != nil {
		t.Fatalf("record steps: %v", err)
	}
	// 重复写入应替换旧记录而不是追加。
	if err := dao.RecordAIAgentSteps(run.RunID, steps); err != nil {
		t.Fatalf("re-record steps: %v", err)
	}
	loaded, err := dao.GetAIAgentRunSteps(run.RunID)
	if err != nil {
		t.Fatalf("get steps: %v", err)
	}
	if len(loaded) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(loaded))
	}
	if loaded[1].OK || loaded[1].Error != "element not found" || loaded[1].Result["selector"] != "#x" {
		t.Fatalf("unexpected step: %+v", loaded[1])
	}
}

func TestRecordAndListAIFailureChains(t *testing.T) {
	dao := newAIDAOForTest(t)
	chain := AIFailureChain{
		RunID: "designer-run-9", WorkflowID: "wf-3", NodeID: "click-1", NodeType: "click",
		Classification: "element-not-found",
		Bundle:         map[string]any{"failedNode": map[string]any{"id": "click-1"}, "error": "找不到元素"},
		Outcome:        "success", Summary: "AI 页面接管成功",
	}
	if err := dao.RecordAIFailureChain(chain); err != nil {
		t.Fatalf("record chain: %v", err)
	}
	loaded, err := dao.ListAIFailureChains("wf-3", 10)
	if err != nil {
		t.Fatalf("list chains: %v", err)
	}
	if len(loaded) != 1 || loaded[0].Classification != "element-not-found" || loaded[0].Outcome != "success" {
		t.Fatalf("unexpected chains: %+v", loaded)
	}
	if loaded[0].Bundle["error"] != "找不到元素" {
		t.Fatalf("bundle round trip failed: %+v", loaded[0].Bundle)
	}
	other, err := dao.ListAIFailureChains("wf-other", 10)
	if err != nil {
		t.Fatalf("list other chains: %v", err)
	}
	if len(other) != 0 {
		t.Fatalf("expected no chains for other workflow, got %d", len(other))
	}
}

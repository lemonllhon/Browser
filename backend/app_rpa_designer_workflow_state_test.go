package backend

import (
	"context"
	"testing"
)

type fakeRpaDesignerActiveRun struct {
	runID     string
	workflow  string
	cancelled bool
}

func registerFakeRpaDesignerActiveRuns(t *testing.T, runs []*fakeRpaDesignerActiveRun) func() {
	t.Helper()

	rpaDesignerActiveRuns.mu.Lock()
	for _, run := range runs {
		run := run
		rpaDesignerActiveRuns.runs[run.runID] = rpaDesignerActiveRun{
			Cancel:     func() { run.cancelled = true },
			WorkflowID: run.workflow,
		}
	}
	rpaDesignerActiveRuns.mu.Unlock()
	return func() {
		rpaDesignerActiveRuns.mu.Lock()
		for _, run := range runs {
			delete(rpaDesignerActiveRuns.runs, run.runID)
		}
		rpaDesignerActiveRuns.mu.Unlock()
	}
}

func TestRpaDesignerRunWorkflowStateStopAllCancelsOtherRuns(t *testing.T) {
	current := &fakeRpaDesignerActiveRun{runID: "run-a", workflow: "wf-a"}
	otherB := &fakeRpaDesignerActiveRun{runID: "run-b", workflow: "wf-b"}
	otherC := &fakeRpaDesignerActiveRun{runID: "run-c", workflow: "wf-c"}
	cleanup := registerFakeRpaDesignerActiveRuns(t, []*fakeRpaDesignerActiveRun{current, otherB, otherC})
	defer cleanup()

	runCtx := &rpaDesignerRunContext{RunID: "run-a", WorkflowID: "wf-a", Variables: map[string]interface{}{}}
	output, err := (&App{}).rpaDesignerRunWorkflowState(context.Background(), map[string]any{"type": "stop-all", "exceptCurrent": true}, runCtx)
	if err != nil {
		t.Fatalf("stop-all 失败: %v", err)
	}
	if _, ok := output["stopWorkflow"]; ok {
		t.Fatalf("exceptCurrent=true 不应停止当前运行，输出=%v", output["stopWorkflow"])
	}
	if !otherB.cancelled || !otherC.cancelled {
		t.Fatalf("期望其他运行被取消，b=%v c=%v", otherB.cancelled, otherC.cancelled)
	}
	if current.cancelled {
		t.Fatal("当前运行不应被自我取消")
	}
	stopped, ok := output["stoppedOtherRuns"].([]string)
	if !ok || len(stopped) != 2 {
		t.Fatalf("期望 stoppedOtherRuns 记录 2 个运行，实际=%#v", output["stoppedOtherRuns"])
	}
}

func TestRpaDesignerRunWorkflowStateStopAllIncludesCurrentWhenNotExcepted(t *testing.T) {
	current := &fakeRpaDesignerActiveRun{runID: "run-a", workflow: "wf-a"}
	otherB := &fakeRpaDesignerActiveRun{runID: "run-b", workflow: "wf-b"}
	cleanup := registerFakeRpaDesignerActiveRuns(t, []*fakeRpaDesignerActiveRun{current, otherB})
	defer cleanup()

	runCtx := &rpaDesignerRunContext{RunID: "run-a", WorkflowID: "wf-a", Variables: map[string]interface{}{}}
	output, err := (&App{}).rpaDesignerRunWorkflowState(context.Background(), map[string]any{"type": "stop-all"}, runCtx)
	if err != nil {
		t.Fatalf("stop-all 失败: %v", err)
	}
	if output["stopWorkflow"] != true {
		t.Fatalf("exceptCurrent 缺省时应停止当前运行，实际=%v", output["stopWorkflow"])
	}
	if !otherB.cancelled {
		t.Fatal("其他运行应被取消")
	}
	if current.cancelled {
		t.Fatal("当前运行通过 stopWorkflow 语义停止，不应自我取消")
	}
}

func TestRpaDesignerRunWorkflowStateStopSpecificCancelsMatchedRuns(t *testing.T) {
	current := &fakeRpaDesignerActiveRun{runID: "run-a", workflow: "wf-a"}
	otherB := &fakeRpaDesignerActiveRun{runID: "run-b", workflow: "wf-b"}
	otherC := &fakeRpaDesignerActiveRun{runID: "run-c", workflow: "wf-c"}
	cleanup := registerFakeRpaDesignerActiveRuns(t, []*fakeRpaDesignerActiveRun{current, otherB, otherC})
	defer cleanup()

	runCtx := &rpaDesignerRunContext{RunID: "run-a", WorkflowID: "wf-a", Variables: map[string]interface{}{}}
	output, err := (&App{}).rpaDesignerRunWorkflowState(context.Background(), map[string]any{"type": "stop-specific", "workflowsToStop": []any{"wf-b"}}, runCtx)
	if err != nil {
		t.Fatalf("stop-specific 失败: %v", err)
	}
	if _, ok := output["stopWorkflow"]; ok {
		t.Fatal("目标不包含当前工作流时不应停止当前运行")
	}
	if !otherB.cancelled {
		t.Fatal("匹配的工作流应被取消")
	}
	if otherC.cancelled || current.cancelled {
		t.Fatalf("未匹配的运行不应被取消，c=%v current=%v", otherC.cancelled, current.cancelled)
	}
}

func TestRpaDesignerRunWorkflowStateStopSpecificStopsCurrentWhenTargeted(t *testing.T) {
	current := &fakeRpaDesignerActiveRun{runID: "run-a", workflow: "wf-a"}
	otherB := &fakeRpaDesignerActiveRun{runID: "run-b", workflow: "wf-b"}
	cleanup := registerFakeRpaDesignerActiveRuns(t, []*fakeRpaDesignerActiveRun{current, otherB})
	defer cleanup()

	runCtx := &rpaDesignerRunContext{RunID: "run-a", WorkflowID: "wf-a", Variables: map[string]interface{}{}}
	output, err := (&App{}).rpaDesignerRunWorkflowState(context.Background(), map[string]any{"type": "stop-specific", "workflowsToStop": []any{"wf-a"}}, runCtx)
	if err != nil {
		t.Fatalf("stop-specific 失败: %v", err)
	}
	if output["stopWorkflow"] != true {
		t.Fatal("当前工作流在目标列表时应停止当前运行")
	}
	if otherB.cancelled {
		t.Fatal("其他运行不在目标列表时不应被取消")
	}
	if current.cancelled {
		t.Fatal("当前运行不应被自我取消")
	}
}

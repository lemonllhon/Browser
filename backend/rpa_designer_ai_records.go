package backend

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"trace-browser/backend/internal/rpa"
	"trace-browser/backend/internal/rpaassistant/agent"
)

// AI 接管运行记录落库：ai-agent 节点与失败接管共用。
// 记录失败不影响运行本身（审计数据，静默降级）。

func (a *App) recordAIAgentLoopRun(kind string, designerRunID, workflowID, nodeID, objective string, maxSteps int, startedAt time.Time, result *agent.Result) {
	if a == nil || result == nil {
		return
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return
	}
	recordID := fmt.Sprintf("%s-ai-%s-%d", designerRunID, nodeID, time.Now().UnixNano())
	endedAt := time.Now()
	run := rpa.AIAgentRun{
		RunID: recordID, WorkflowID: workflowID, NodeID: nodeID, Kind: kind,
		Objective: objective, Status: result.Status, StopReason: result.StopReason,
		Summary: result.Summary, StepCount: result.StepCount, MaxSteps: maxSteps,
		DurationMs: endedAt.Sub(startedAt).Milliseconds(),
		StartedAt:  startedAt.Format(time.RFC3339Nano), EndedAt: endedAt.Format(time.RFC3339Nano),
	}
	if err := dao.RecordAIAgentRun(run); err != nil {
		return
	}
	steps := make([]rpa.AIAgentStep, 0, len(result.ToolResults))
	for _, toolResult := range result.ToolResults {
		steps = append(steps, rpa.AIAgentStep{
			RunID: recordID, StepIndex: toolResult.Step, Tool: toolResult.Tool, OK: toolResult.OK,
			Summary: toolResult.Summary, Error: toolResult.Error, DurationMs: toolResult.Duration,
			Result: toolResult.Data,
		})
	}
	if len(steps) > 0 {
		_ = dao.RecordAIAgentSteps(recordID, steps)
	}
}

func (a *App) recordAIFailureChain(bundle *rpaDesignerFailureBundle, outcome rpaDesignerTakeoverOutcome) {
	if a == nil || bundle == nil {
		return
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return
	}
	chain := rpa.AIFailureChain{
		RunID: bundle.RunID, WorkflowID: bundle.WorkflowID,
		NodeID: bundle.FailedNode.ID, NodeType: bundle.FailedNode.Type,
		Classification: bundle.Classification, Bundle: bundleToMap(bundle),
		Outcome: outcome.Status, Summary: outcome.Summary,
	}
	_ = dao.RecordAIFailureChain(chain)
}

func bundleToMap(bundle *rpaDesignerFailureBundle) map[string]any {
	if bundle == nil {
		return map[string]any{}
	}
	encoded, err := json.Marshal(bundle)
	if err != nil {
		return map[string]any{}
	}
	decoded := map[string]any{}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		return map[string]any{}
	}
	return decoded
}

// RpaDesignerAIAgentRunsInput Agent 运行记录列表查询输入。
type RpaDesignerAIAgentRunsInput struct {
	WorkflowID string `json:"workflowId"`
	Limit      int    `json:"limit"`
}

// RpaDesignerAIAgentRunDetailInput Agent 运行明细查询输入。
type RpaDesignerAIAgentRunDetailInput struct {
	RunID string `json:"runId"`
}

// RpaDesignerAIAgentRunDetail Agent 运行记录 + 步骤明细。
type RpaDesignerAIAgentRunDetail struct {
	Run   rpa.AIAgentRun    `json:"run"`
	Steps []rpa.AIAgentStep `json:"steps"`
}

// RpaDesignerAIAgentRunsList 列出工作流最近的 AI Agent 运行记录（节点接管 + 失败接管）。
func (a *App) RpaDesignerAIAgentRunsList(input RpaDesignerAIAgentRunsInput) ([]rpa.AIAgentRun, error) {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	return dao.ListAIAgentRuns(strings.TrimSpace(input.WorkflowID), input.Limit)
}

// RpaDesignerAIAgentRunDetail 读取一次 AI Agent 运行的步骤明细。
func (a *App) RpaDesignerAIAgentRunDetail(input RpaDesignerAIAgentRunDetailInput) (*RpaDesignerAIAgentRunDetail, error) {
	runID := strings.TrimSpace(input.RunID)
	if runID == "" {
		return nil, fmt.Errorf("运行记录 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	steps, err := dao.GetAIAgentRunSteps(runID)
	if err != nil {
		return nil, err
	}
	return &RpaDesignerAIAgentRunDetail{Run: rpa.AIAgentRun{RunID: runID}, Steps: steps}, nil
}

// RpaDesignerAIFailureChains 列出工作流最近的失败接管链记录。
func (a *App) RpaDesignerAIFailureChains(input RpaDesignerAIAgentRunsInput) ([]rpa.AIFailureChain, error) {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	return dao.ListAIFailureChains(strings.TrimSpace(input.WorkflowID), input.Limit)
}

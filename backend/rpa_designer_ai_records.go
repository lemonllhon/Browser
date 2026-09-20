package backend

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"trace-browser/backend/internal/rpa"
	"trace-browser/backend/internal/rpaassistant/agent"
	sharedrpa "trace-browser/shared/rpa"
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
		Objective: rpa.RedactAIAuditText(objective), Status: result.Status, StopReason: rpa.RedactAIAuditText(result.StopReason),
		Summary: rpa.RedactAIAuditText(result.Summary), StepCount: result.StepCount, MaxSteps: maxSteps,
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
			Summary: rpa.RedactAIAuditText(toolResult.Summary), Error: rpa.RedactAIAuditText(toolResult.Error), DurationMs: toolResult.Duration,
			Result: rpa.RedactAIAuditMap(toolResult.Data), Params: rpa.RedactAIAuditMap(toolResult.Params),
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
		Classification: bundle.Classification, Bundle: rpa.RedactAIAuditMap(bundleToMap(bundle)),
		Outcome: outcome.Status, Summary: rpa.RedactAIAuditText(outcome.Summary),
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
	RunID      string `json:"runId"`
	WorkflowID string `json:"workflowId"`
}

// RpaDesignerAIAgentRunDetail Agent 运行记录 + 步骤明细。
type RpaDesignerAIAgentRunDetail struct {
	Run   rpa.AIAgentRun    `json:"run"`
	Steps []rpa.AIAgentStep `json:"steps"`
}

// RpaDesignerAIAgentRunsList 列出工作流最近的 AI Agent 运行记录（节点接管 + 失败接管）。
func (a *App) RpaDesignerAIAgentRunsList(input RpaDesignerAIAgentRunsInput) ([]rpa.AIAgentRun, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	return dao.ListAIAgentRuns(workflowID, input.Limit)
}

// RpaDesignerAIAgentRunDetail 读取一次 AI Agent 运行的步骤明细。
func (a *App) RpaDesignerAIAgentRunDetail(input RpaDesignerAIAgentRunDetailInput) (*RpaDesignerAIAgentRunDetail, error) {
	runID := strings.TrimSpace(input.RunID)
	workflowID := strings.TrimSpace(input.WorkflowID)
	if runID == "" || workflowID == "" {
		return nil, fmt.Errorf("运行记录 ID 与工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	run, err := dao.GetAIAgentRun(runID, workflowID)
	if err != nil {
		return nil, err
	}
	steps, err := dao.GetAIAgentRunStepsForWorkflow(runID, workflowID)
	if err != nil {
		return nil, err
	}
	return &RpaDesignerAIAgentRunDetail{Run: *run, Steps: steps}, nil
}

// RpaDesignerAIFailureChains 列出工作流最近的失败接管链记录。
func (a *App) RpaDesignerAIFailureChains(input RpaDesignerAIAgentRunsInput) ([]rpa.AIFailureChain, error) {
	workflowID := strings.TrimSpace(input.WorkflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	return dao.ListAIFailureChains(workflowID, input.Limit)
}

// RpaDesignerAIAgentSolidifyInput 轨迹固化输入。
type RpaDesignerAIAgentSolidifyInput struct {
	RunID       string  `json:"runId"`
	WorkflowID  string  `json:"workflowId"`
	AfterNodeID string  `json:"afterNodeId"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
}

// RpaDesignerAIAgentSolidifyResult 固化产生的节点与连线（已按 Catalog 节点类型映射）。
type RpaDesignerAIAgentSolidifyResult struct {
	Nodes []rpaDesignerWorkflowNode `json:"nodes"`
	Edges []rpaDesignerWorkflowEdge `json:"edges"`
	Count int                       `json:"count"`
}

// RpaDesignerAIAgentSolidifyTrace 把一次成功的 AI 接管轨迹固化为普通节点序列。
// 每个成功的工具步骤按 rpaDesignerAgentToolNodeType 映射为真实 Catalog 节点，
// 顺序连线；提供 AfterNodeID 时从该节点接入。返回的节点由前端进入正常的
// 编辑/undo/保存流程，AI 不直接写工作流。
func (a *App) RpaDesignerAIAgentSolidifyTrace(input RpaDesignerAIAgentSolidifyInput) (*RpaDesignerAIAgentSolidifyResult, error) {
	runID := strings.TrimSpace(input.RunID)
	workflowID := strings.TrimSpace(input.WorkflowID)
	if runID == "" || workflowID == "" {
		return nil, fmt.Errorf("运行记录 ID 与工作流 ID 不能为空")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	steps, err := dao.GetAIAgentRunStepsForWorkflow(runID, workflowID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixNano()
	result := &RpaDesignerAIAgentSolidifyResult{Nodes: []rpaDesignerWorkflowNode{}, Edges: []rpaDesignerWorkflowEdge{}}
	var previousID string
	for index, step := range steps {
		if !step.OK {
			continue
		}
		nodeType, config := rpaDesignerAgentToolNodeType(step.Tool, step.Params)
		catalog, catalogErr := sharedrpa.LoadCatalog()
		if catalogErr != nil {
			return nil, catalogErr
		}
		known := false
		for _, catalogNode := range catalog.Nodes {
			if catalogNode.Type == nodeType {
				known = true
				break
			}
		}
		if !known {
			continue
		}
		nodeID := fmt.Sprintf("ai-solidify-%d-%d", now, index)
		node := rpaDesignerWorkflowNode{
			ID:     nodeID,
			Type:   nodeType,
			Label:  fmt.Sprintf("AI 固化 %s #%d", step.Tool, step.StepIndex),
			X:      input.X + float64(len(result.Nodes))*240,
			Y:      input.Y,
			Config: config,
		}
		result.Nodes = append(result.Nodes, node)
		source := previousID
		if source == "" && strings.TrimSpace(input.AfterNodeID) != "" {
			source = strings.TrimSpace(input.AfterNodeID)
		}
		if source != "" {
			result.Edges = append(result.Edges, rpaDesignerWorkflowEdge{
				ID: fmt.Sprintf("ai-solidify-edge-%d-%d", now, index), Source: source, Target: nodeID, EdgeType: "normal",
			})
		}
		previousID = nodeID
	}
	result.Count = len(result.Nodes)
	if result.Count == 0 {
		return nil, fmt.Errorf("该轨迹没有可固化的成功步骤")
	}
	return result, nil
}

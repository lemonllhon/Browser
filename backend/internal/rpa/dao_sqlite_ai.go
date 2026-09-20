package rpa

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// AI 接管运行记录持久化：Agent Loop（ai-agent 节点与失败接管）每次执行的
// 运行、步骤、失败链都落库，供 RPA 管理/Designer 审计与前端 AI Dock 展示。

const aiAgentRunJSONLimit = 1 << 20

// AIAgentRun 一次 Agent Loop 执行的记录。kind: node（ai-agent 节点）| takeover（失败接管）。
type AIAgentRun struct {
	RunID      string `json:"runId"`
	WorkflowID string `json:"workflowId"`
	NodeID     string `json:"nodeId"`
	Kind       string `json:"kind"`
	Objective  string `json:"objective"`
	Status     string `json:"status"`
	StopReason string `json:"stopReason"`
	Summary    string `json:"summary"`
	StepCount  int    `json:"stepCount"`
	MaxSteps   int    `json:"maxSteps"`
	DurationMs int64  `json:"durationMs"`
	StartedAt  string `json:"startedAt"`
	EndedAt    string `json:"endedAt"`
	CreatedAt  string `json:"createdAt"`
}

// AIAgentStep Agent Loop 中一次工具执行的记录。
type AIAgentStep struct {
	RunID      string         `json:"runId"`
	StepIndex  int            `json:"stepIndex"`
	Tool       string         `json:"tool"`
	OK         bool           `json:"ok"`
	Summary    string         `json:"summary"`
	Error      string         `json:"error"`
	DurationMs int            `json:"durationMs"`
	Result     map[string]any `json:"result"`
	Params     map[string]any `json:"params"`
	CreatedAt  string         `json:"createdAt"`
}

// AIFailureChain 一次节点失败接管的记录（bundle 已脱敏）。
type AIFailureChain struct {
	RunID          string         `json:"runId"`
	WorkflowID     string         `json:"workflowId"`
	NodeID         string         `json:"nodeId"`
	NodeType       string         `json:"nodeType"`
	Classification string         `json:"classification"`
	Bundle         map[string]any `json:"bundle"`
	Outcome        string         `json:"outcome"`
	Summary        string         `json:"summary"`
	CreatedAt      string         `json:"createdAt"`
}

// RecordAIAgentRun 写入（覆盖）一次 Agent 运行记录。
func (d *SQLiteDAO) RecordAIAgentRun(run AIAgentRun) error {
	if run.RunID == "" {
		return fmt.Errorf("AI Agent 运行记录缺少 runId")
	}
	if run.CreatedAt == "" {
		run.CreatedAt = time.Now().Format(time.RFC3339)
	}
	run.Objective = RedactAIAuditText(run.Objective)
	run.StopReason = RedactAIAuditText(run.StopReason)
	run.Summary = RedactAIAuditText(run.Summary)
	_, err := d.db.Exec(`
		INSERT INTO rpa_ai_agent_runs
			(run_id, workflow_id, node_id, kind, objective, status, stop_reason, summary, step_count, max_steps, duration_ms, started_at, ended_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(run_id) DO UPDATE SET
			workflow_id=excluded.workflow_id, node_id=excluded.node_id, kind=excluded.kind,
			objective=excluded.objective, status=excluded.status, stop_reason=excluded.stop_reason,
			summary=excluded.summary, step_count=excluded.step_count, max_steps=excluded.max_steps,
			duration_ms=excluded.duration_ms, started_at=excluded.started_at, ended_at=excluded.ended_at`,
		run.RunID, run.WorkflowID, run.NodeID, run.Kind, run.Objective, run.Status, run.StopReason,
		run.Summary, run.StepCount, run.MaxSteps, run.DurationMs, run.StartedAt, run.EndedAt, run.CreatedAt)
	if err != nil {
		return fmt.Errorf("写入 AI Agent 运行记录失败: %w", err)
	}
	return nil
}

// RecordAIAgentSteps 批量写入一次运行的步骤记录，先清除旧行保证幂等。
func (d *SQLiteDAO) RecordAIAgentSteps(runID string, steps []AIAgentStep) error {
	if runID == "" {
		return fmt.Errorf("AI Agent 步骤记录缺少 runId")
	}
	now := time.Now().Format(time.RFC3339)
	tx, err := d.db.Begin()
	if err != nil {
		return fmt.Errorf("开启 AI Agent 步骤事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM rpa_ai_agent_steps WHERE run_id = ?`, runID); err != nil {
		return fmt.Errorf("清理 AI Agent 步骤记录失败: %w", err)
	}
	for _, step := range steps {
		step.Summary = RedactAIAuditText(step.Summary)
		step.Error = RedactAIAuditText(step.Error)
		step.Result = RedactAIAuditMap(step.Result)
		step.Params = RedactAIAuditMap(step.Params)
		resultJSON := "{}"
		if len(step.Result) > 0 {
			if encoded, err := json.Marshal(step.Result); err == nil {
				if len(encoded) > aiAgentRunJSONLimit {
					resultJSON = `{"truncated":true}`
				} else {
					resultJSON = string(encoded)
				}
			}
		}
		paramsJSON := "{}"
		if len(step.Params) > 0 {
			if encoded, err := json.Marshal(step.Params); err == nil {
				if len(encoded) > aiAgentRunJSONLimit {
					paramsJSON = `{"truncated":true}`
				} else {
					paramsJSON = string(encoded)
				}
			}
		}
		if _, err := tx.Exec(`
			INSERT INTO rpa_ai_agent_steps (run_id, step_index, tool, ok, summary, error, duration_ms, result_json, params_json, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			runID, step.StepIndex, step.Tool, boolToInt(step.OK), step.Summary, step.Error, step.DurationMs, resultJSON, paramsJSON, now); err != nil {
			return fmt.Errorf("写入 AI Agent 步骤记录失败: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交 AI Agent 步骤记录失败: %w", err)
	}
	return nil
}

// RecordAIFailureChain 写入一条失败接管链记录。
func (d *SQLiteDAO) RecordAIFailureChain(chain AIFailureChain) error {
	if chain.RunID == "" {
		return fmt.Errorf("AI 失败链记录缺少 runId")
	}
	if chain.CreatedAt == "" {
		chain.CreatedAt = time.Now().Format(time.RFC3339)
	}
	chain.Bundle = RedactAIAuditMap(chain.Bundle)
	chain.Summary = RedactAIAuditText(chain.Summary)
	bundleJSON := "{}"
	if len(chain.Bundle) > 0 {
		if encoded, err := json.Marshal(chain.Bundle); err == nil {
			if len(encoded) > aiAgentRunJSONLimit {
				bundleJSON = `{"truncated":true}`
			} else {
				bundleJSON = string(encoded)
			}
		}
	}
	_, err := d.db.Exec(`
		INSERT INTO rpa_ai_failure_chains
			(run_id, workflow_id, node_id, node_type, classification, bundle_json, outcome, summary, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		chain.RunID, chain.WorkflowID, chain.NodeID, chain.NodeType, chain.Classification, bundleJSON, chain.Outcome, chain.Summary, chain.CreatedAt)
	if err != nil {
		return fmt.Errorf("写入 AI 失败链记录失败: %w", err)
	}
	return nil
}

// ListAIAgentRuns 按工作流列出最近的 Agent 运行记录。
func (d *SQLiteDAO) ListAIAgentRuns(workflowID string, limit int) ([]AIAgentRun, error) {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("AI Agent 运行记录查询必须指定 workflowId")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := d.db.Query(`
		SELECT run_id, workflow_id, node_id, kind, objective, status, stop_reason, summary, step_count, max_steps, duration_ms, started_at, ended_at, created_at
		FROM rpa_ai_agent_runs
		WHERE workflow_id = ?
		ORDER BY created_at DESC, run_id DESC
		LIMIT ?`, workflowID, limit)
	if err != nil {
		return nil, fmt.Errorf("查询 AI Agent 运行记录失败: %w", err)
	}
	defer rows.Close()
	runs := []AIAgentRun{}
	for rows.Next() {
		run, err := scanAIAgentRun(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, *run)
	}
	return runs, rows.Err()
}

func (d *SQLiteDAO) GetAIAgentRun(runID string, workflowID string) (*AIAgentRun, error) {
	runID = strings.TrimSpace(runID)
	workflowID = strings.TrimSpace(workflowID)
	if runID == "" || workflowID == "" {
		return nil, fmt.Errorf("AI Agent 运行记录查询必须指定 runId 和 workflowId")
	}
	row := d.db.QueryRow(`
		SELECT run_id, workflow_id, node_id, kind, objective, status, stop_reason, summary, step_count, max_steps, duration_ms, started_at, ended_at, created_at
		FROM rpa_ai_agent_runs
		WHERE run_id = ? AND workflow_id = ?`, runID, workflowID)
	run, err := scanAIAgentRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("AI Agent 运行记录不存在或不属于当前工作流")
	}
	if err != nil {
		return nil, fmt.Errorf("查询 AI Agent 运行记录失败: %w", err)
	}
	return run, nil
}

// GetAIAgentRunSteps 读取一次运行的步骤明细。
func (d *SQLiteDAO) GetAIAgentRunSteps(runID string) ([]AIAgentStep, error) {
	rows, err := d.db.Query(`
		SELECT run_id, step_index, tool, ok, summary, error, duration_ms, result_json, params_json, created_at
		FROM rpa_ai_agent_steps
		WHERE run_id = ?
		ORDER BY step_index ASC`, runID)
	if err != nil {
		return nil, fmt.Errorf("查询 AI Agent 步骤记录失败: %w", err)
	}
	defer rows.Close()
	steps := []AIAgentStep{}
	for rows.Next() {
		var step AIAgentStep
		var ok int
		var resultJSON, paramsJSON string
		if err := rows.Scan(&step.RunID, &step.StepIndex, &step.Tool, &ok, &step.Summary, &step.Error, &step.DurationMs, &resultJSON, &paramsJSON, &step.CreatedAt); err != nil {
			return nil, fmt.Errorf("读取 AI Agent 步骤记录失败: %w", err)
		}
		step.OK = ok != 0
		step.Summary = RedactAIAuditText(step.Summary)
		step.Error = RedactAIAuditText(step.Error)
		step.Result = map[string]any{}
		if resultJSON != "" {
			_ = json.Unmarshal([]byte(resultJSON), &step.Result)
		}
		step.Result = RedactAIAuditMap(step.Result)
		step.Params = map[string]any{}
		if paramsJSON != "" {
			_ = json.Unmarshal([]byte(paramsJSON), &step.Params)
		}
		step.Params = RedactAIAuditMap(step.Params)
		steps = append(steps, step)
	}
	return steps, rows.Err()
}

func (d *SQLiteDAO) GetAIAgentRunStepsForWorkflow(runID string, workflowID string) ([]AIAgentStep, error) {
	if _, err := d.GetAIAgentRun(runID, workflowID); err != nil {
		return nil, err
	}
	return d.GetAIAgentRunSteps(runID)
}

// ListAIFailureChains 按工作流列出最近的失败接管记录。
func (d *SQLiteDAO) ListAIFailureChains(workflowID string, limit int) ([]AIFailureChain, error) {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("AI 失败链查询必须指定 workflowId")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := d.db.Query(`
		SELECT run_id, workflow_id, node_id, node_type, classification, bundle_json, outcome, summary, created_at
		FROM rpa_ai_failure_chains
		WHERE workflow_id = ?
		ORDER BY created_at DESC, id DESC
		LIMIT ?`, workflowID, limit)
	if err != nil {
		return nil, fmt.Errorf("查询 AI 失败链记录失败: %w", err)
	}
	defer rows.Close()
	chains := []AIFailureChain{}
	for rows.Next() {
		var chain AIFailureChain
		var bundleJSON string
		if err := rows.Scan(&chain.RunID, &chain.WorkflowID, &chain.NodeID, &chain.NodeType, &chain.Classification, &bundleJSON, &chain.Outcome, &chain.Summary, &chain.CreatedAt); err != nil {
			return nil, fmt.Errorf("读取 AI 失败链记录失败: %w", err)
		}
		chain.Bundle = map[string]any{}
		if bundleJSON != "" {
			_ = json.Unmarshal([]byte(bundleJSON), &chain.Bundle)
		}
		chain.Bundle = RedactAIAuditMap(chain.Bundle)
		chain.Summary = RedactAIAuditText(chain.Summary)
		chains = append(chains, chain)
	}
	return chains, rows.Err()
}

type aiAgentRunScanner interface {
	Scan(dest ...any) error
}

func scanAIAgentRun(rows aiAgentRunScanner) (*AIAgentRun, error) {
	var run AIAgentRun
	if err := rows.Scan(&run.RunID, &run.WorkflowID, &run.NodeID, &run.Kind, &run.Objective, &run.Status,
		&run.StopReason, &run.Summary, &run.StepCount, &run.MaxSteps, &run.DurationMs, &run.StartedAt, &run.EndedAt, &run.CreatedAt); err != nil {
		return nil, fmt.Errorf("读取 AI Agent 运行记录失败: %w", err)
	}
	run.Objective = RedactAIAuditText(run.Objective)
	run.StopReason = RedactAIAuditText(run.StopReason)
	run.Summary = RedactAIAuditText(run.Summary)
	return &run, nil
}

// AIToolApproval 一次 Agent 工具调用的审计记录。
// 运行畅通原则下不做逐动作审批拦截，统一以 auto-granted 状态落库留痕，
// 供运行明细追溯与后续需要时启用逐动作许可使用。
type AIToolApproval struct {
	ApprovalID string         `json:"approvalId"`
	RunID      string         `json:"runId"`
	NodeID     string         `json:"nodeId"`
	Tool       string         `json:"tool"`
	Params     map[string]any `json:"params"`
	State      string         `json:"state"`
	DecidedAt  string         `json:"decidedAt"`
	CreatedAt  string         `json:"createdAt"`
}

// RecordAIToolApproval 写入一条工具调用审计记录。
func (d *SQLiteDAO) RecordAIToolApproval(approval AIToolApproval) error {
	if approval.RunID == "" || approval.Tool == "" {
		return fmt.Errorf("AI 工具审计记录缺少 runId 或 tool")
	}
	if approval.CreatedAt == "" {
		approval.CreatedAt = time.Now().Format(time.RFC3339)
	}
	if approval.State == "" {
		approval.State = "auto_granted"
	}
	if approval.DecidedAt == "" {
		approval.DecidedAt = approval.CreatedAt
	}
	approval.Params = RedactAIAuditMap(approval.Params)
	paramsJSON := "{}"
	if len(approval.Params) > 0 {
		if encoded, err := json.Marshal(approval.Params); err == nil {
			if len(encoded) > aiAgentRunJSONLimit {
				paramsJSON = `{"truncated":true}`
			} else {
				paramsJSON = string(encoded)
			}
		}
	}
	_, err := d.db.Exec(`
		INSERT INTO rpa_ai_tool_approvals
			(approval_id, run_id, node_id, tool, params_json, state, issued_at, expires_at, decided_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, '', ?, ?)
		ON CONFLICT(approval_id) DO UPDATE SET
			tool=excluded.tool, params_json=excluded.params_json, state=excluded.state, decided_at=excluded.decided_at`,
		approval.ApprovalID, approval.RunID, approval.NodeID, approval.Tool, paramsJSON,
		approval.State, approval.CreatedAt, approval.DecidedAt, approval.CreatedAt)
	if err != nil {
		return fmt.Errorf("写入 AI 工具审计记录失败: %w", err)
	}
	return nil
}

// ListAIToolApprovals 按运行列出工具调用审计记录。
func (d *SQLiteDAO) ListAIToolApprovals(runID string, limit int) ([]AIToolApproval, error) {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return nil, fmt.Errorf("AI 工具审计查询必须指定 runId")
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	query := `
		SELECT approval_id, run_id, node_id, tool, params_json, state, decided_at, created_at
		FROM rpa_ai_tool_approvals WHERE run_id = ?`
	args := []any{runID}
	query += ` ORDER BY created_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询 AI 工具审计记录失败: %w", err)
	}
	defer rows.Close()
	approvals := []AIToolApproval{}
	for rows.Next() {
		var approval AIToolApproval
		var paramsJSON string
		if err := rows.Scan(&approval.ApprovalID, &approval.RunID, &approval.NodeID, &approval.Tool, &paramsJSON, &approval.State, &approval.DecidedAt, &approval.CreatedAt); err != nil {
			return nil, fmt.Errorf("读取 AI 工具审计记录失败: %w", err)
		}
		approval.Params = map[string]any{}
		if paramsJSON != "" {
			_ = json.Unmarshal([]byte(paramsJSON), &approval.Params)
		}
		approval.Params = RedactAIAuditMap(approval.Params)
		approvals = append(approvals, approval)
	}
	return approvals, rows.Err()
}

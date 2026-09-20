package rpa

import (
	"database/sql"
	"encoding/json"
	"fmt"
)

// SanitizeStoredAIAuditData rewrites rows created before centralized AI audit
// redaction existed. It is safe to run repeatedly and commits all table
// rewrites together so startup never leaves a partially sanitized audit trail.
func (d *SQLiteDAO) SanitizeStoredAIAuditData() error {
	if d == nil || d.db == nil {
		return fmt.Errorf("AI 审计数据清理缺少数据库连接")
	}
	tx, err := d.db.Begin()
	if err != nil {
		return fmt.Errorf("开启 AI 审计数据清理事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := sanitizeStoredAIAgentRuns(tx); err != nil {
		return err
	}
	if err := sanitizeStoredAIAgentSteps(tx); err != nil {
		return err
	}
	if err := sanitizeStoredAIFailureChains(tx); err != nil {
		return err
	}
	if err := sanitizeStoredAIToolApprovals(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交 AI 审计数据清理失败: %w", err)
	}
	return nil
}

func sanitizeStoredAIAgentRuns(tx *sql.Tx) error {
	type row struct{ id, objective, stopReason, summary string }
	rows, err := tx.Query(`SELECT run_id, objective, stop_reason, summary FROM rpa_ai_agent_runs`)
	if err != nil {
		return fmt.Errorf("读取历史 AI Agent 运行记录失败: %w", err)
	}
	items := []row{}
	for rows.Next() {
		var item row
		if err := rows.Scan(&item.id, &item.objective, &item.stopReason, &item.summary); err != nil {
			_ = rows.Close()
			return fmt.Errorf("扫描历史 AI Agent 运行记录失败: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, item := range items {
		if _, err := tx.Exec(`UPDATE rpa_ai_agent_runs SET objective=?, stop_reason=?, summary=? WHERE run_id=?`,
			RedactAIAuditText(item.objective), RedactAIAuditText(item.stopReason), RedactAIAuditText(item.summary), item.id); err != nil {
			return fmt.Errorf("清理历史 AI Agent 运行记录失败: %w", err)
		}
	}
	return nil
}

func sanitizeStoredAIAgentSteps(tx *sql.Tx) error {
	type row struct {
		id                               int64
		summary, failure, result, params string
	}
	rows, err := tx.Query(`SELECT id, summary, error, result_json, params_json FROM rpa_ai_agent_steps`)
	if err != nil {
		return fmt.Errorf("读取历史 AI Agent 步骤记录失败: %w", err)
	}
	items := []row{}
	for rows.Next() {
		var item row
		if err := rows.Scan(&item.id, &item.summary, &item.failure, &item.result, &item.params); err != nil {
			_ = rows.Close()
			return fmt.Errorf("扫描历史 AI Agent 步骤记录失败: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, item := range items {
		if _, err := tx.Exec(`UPDATE rpa_ai_agent_steps SET summary=?, error=?, result_json=?, params_json=? WHERE id=?`,
			RedactAIAuditText(item.summary), RedactAIAuditText(item.failure), redactStoredAIAuditJSON(item.result), redactStoredAIAuditJSON(item.params), item.id); err != nil {
			return fmt.Errorf("清理历史 AI Agent 步骤记录失败: %w", err)
		}
	}
	return nil
}

func sanitizeStoredAIFailureChains(tx *sql.Tx) error {
	type row struct {
		id              int64
		bundle, summary string
	}
	rows, err := tx.Query(`SELECT id, bundle_json, summary FROM rpa_ai_failure_chains`)
	if err != nil {
		return fmt.Errorf("读取历史 AI 失败链记录失败: %w", err)
	}
	items := []row{}
	for rows.Next() {
		var item row
		if err := rows.Scan(&item.id, &item.bundle, &item.summary); err != nil {
			_ = rows.Close()
			return fmt.Errorf("扫描历史 AI 失败链记录失败: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, item := range items {
		if _, err := tx.Exec(`UPDATE rpa_ai_failure_chains SET bundle_json=?, summary=? WHERE id=?`,
			redactStoredAIAuditJSON(item.bundle), RedactAIAuditText(item.summary), item.id); err != nil {
			return fmt.Errorf("清理历史 AI 失败链记录失败: %w", err)
		}
	}
	return nil
}

func sanitizeStoredAIToolApprovals(tx *sql.Tx) error {
	type row struct{ id, params string }
	rows, err := tx.Query(`SELECT approval_id, params_json FROM rpa_ai_tool_approvals`)
	if err != nil {
		return fmt.Errorf("读取历史 AI 工具审计记录失败: %w", err)
	}
	items := []row{}
	for rows.Next() {
		var item row
		if err := rows.Scan(&item.id, &item.params); err != nil {
			_ = rows.Close()
			return fmt.Errorf("扫描历史 AI 工具审计记录失败: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, item := range items {
		if _, err := tx.Exec(`UPDATE rpa_ai_tool_approvals SET params_json=? WHERE approval_id=?`, redactStoredAIAuditJSON(item.params), item.id); err != nil {
			return fmt.Errorf("清理历史 AI 工具审计记录失败: %w", err)
		}
	}
	return nil
}

func redactStoredAIAuditJSON(raw string) string {
	value := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		value = redactAIAuditJSONMap(raw)
	}
	encoded, err := json.Marshal(RedactAIAuditMap(value))
	if err != nil {
		return `{"redacted":true}`
	}
	if len(encoded) > aiAgentRunJSONLimit {
		return `{"truncated":true}`
	}
	return string(encoded)
}

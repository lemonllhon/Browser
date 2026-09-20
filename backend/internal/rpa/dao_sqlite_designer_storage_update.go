package rpa

import (
	"database/sql"
	"fmt"
)

// UpdateDesignerStorageSnapshot reads and transforms the current snapshot in
// one transaction, preventing a credential-only edit from restoring old data.
func (d *SQLiteDAO) UpdateDesignerStorageSnapshot(input DesignerStorageInput, transform func(string) (string, error)) (*DesignerStorageSnapshot, error) {
	normalized, err := normalizeDesignerStorageInput(input)
	if err != nil {
		return nil, err
	}
	tx, err := d.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("开启 Designer 存储更新事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	raw := "{}"
	if err = tx.QueryRow(`SELECT storage_json FROM rpa_designer_storage WHERE workflow_id=?`, normalized.WorkflowID).Scan(&raw); err != nil && err != sql.ErrNoRows {
		return nil, fmt.Errorf("读取 Designer 存储失败: %w", err)
	}
	if err == sql.ErrNoRows {
		raw = "{}"
	}
	normalized.StorageJSON, err = transform(raw)
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(`INSERT INTO rpa_designer_storage (workflow_id,storage_json,updated_run_id,updated_at) VALUES (?,?,?,?) ON CONFLICT(workflow_id) DO UPDATE SET storage_json=excluded.storage_json,updated_run_id=excluded.updated_run_id,updated_at=excluded.updated_at`, normalized.WorkflowID, normalized.StorageJSON, normalized.UpdatedRunID, normalized.UpdatedAt); err != nil {
		return nil, fmt.Errorf("更新 Designer 存储失败: %w", err)
	}
	if err = saveDesignerStorageVersionWithExecutor(tx, normalized); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交 Designer 存储更新失败: %w", err)
	}
	return d.GetDesignerStorageSnapshot(normalized.WorkflowID)
}

package rpa

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

func (d *SQLiteDAO) ReadRunSnapshot(ctx context.Context, workflowID string) (RunSnapshot, error) {
	if d == nil || d.db == nil {
		return RunSnapshot{}, fmt.Errorf("RPA DAO is unavailable")
	}
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return RunSnapshot{}, fmt.Errorf("RPA workflow ID is required")
	}
	tx, err := d.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return RunSnapshot{}, fmt.Errorf("begin RPA run snapshot: %w", err)
	}
	defer tx.Rollback()

	snapshot := RunSnapshot{
		Settings:  DesignerSettingsRecord{WorkflowID: workflowID, SettingsJSON: "{}"},
		Storage:   DesignerStorageSnapshot{WorkflowID: workflowID, StorageJSON: "{}"},
		Workflows: map[string]Workflow{},
		Packages:  map[string]DesignerPackageRecord{},
	}
	if err := readRunSnapshotWorkflows(ctx, tx, workflowID, &snapshot); err != nil {
		return RunSnapshot{}, err
	}
	if err := readRunSnapshotSettings(ctx, tx, workflowID, &snapshot); err != nil {
		return RunSnapshot{}, err
	}
	if err := readRunSnapshotStorage(ctx, tx, workflowID, &snapshot); err != nil {
		return RunSnapshot{}, err
	}
	if err := readRunSnapshotPackages(ctx, tx, &snapshot); err != nil {
		return RunSnapshot{}, err
	}
	if err := tx.Commit(); err != nil {
		return RunSnapshot{}, fmt.Errorf("commit RPA run snapshot: %w", err)
	}
	return snapshot, nil
}

func readRunSnapshotWorkflows(ctx context.Context, tx *sql.Tx, rootID string, snapshot *RunSnapshot) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT workflow_id, name, remark, definition_json, created_at, updated_at, revision
		FROM rpa_workflows
		ORDER BY workflow_id`)
	if err != nil {
		return fmt.Errorf("read RPA run workflows: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		workflow, scanErr := scanWorkflow(rows)
		if scanErr != nil {
			return fmt.Errorf("scan RPA run workflow: %w", scanErr)
		}
		snapshot.Workflows[workflow.WorkflowID] = *workflow
		if workflow.WorkflowID == rootID {
			copy := *workflow
			snapshot.Workflow = &copy
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate RPA run workflows: %w", err)
	}
	if snapshot.Workflow == nil {
		return fmt.Errorf("RPA workflow does not exist: %s", rootID)
	}
	return nil
}

func readRunSnapshotSettings(ctx context.Context, tx *sql.Tx, workflowID string, snapshot *RunSnapshot) error {
	err := tx.QueryRowContext(ctx, `
		SELECT workflow_id, settings_json, updated_at
		FROM rpa_designer_settings
		WHERE workflow_id = ?`, workflowID).Scan(
		&snapshot.Settings.WorkflowID, &snapshot.Settings.SettingsJSON, &snapshot.Settings.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read Designer run settings: %w", err)
	}
	return nil
}

func readRunSnapshotStorage(ctx context.Context, tx *sql.Tx, workflowID string, snapshot *RunSnapshot) error {
	err := tx.QueryRowContext(ctx, `
		SELECT workflow_id, storage_json, updated_run_id, updated_at
		FROM rpa_designer_storage
		WHERE workflow_id = ?`, workflowID).Scan(
		&snapshot.Storage.WorkflowID, &snapshot.Storage.StorageJSON,
		&snapshot.Storage.UpdatedRunID, &snapshot.Storage.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read Designer run storage: %w", err)
	}
	return nil
}

func readRunSnapshotPackages(ctx context.Context, tx *sql.Tx, snapshot *RunSnapshot) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT package_id, workflow_id, name, description, package_type, definition_json, created_at, updated_at
		FROM rpa_designer_packages
		ORDER BY package_id`)
	if err != nil {
		return fmt.Errorf("read Designer run packages: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		pkg, scanErr := scanDesignerPackage(rows)
		if scanErr != nil {
			return fmt.Errorf("scan Designer run package: %w", scanErr)
		}
		snapshot.Packages[pkg.PackageID] = *pkg
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate Designer run packages: %w", err)
	}
	return nil
}

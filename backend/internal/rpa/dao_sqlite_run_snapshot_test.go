package rpa

import (
	"context"
	"path/filepath"
	"testing"

	"trace-browser/backend/internal/database"
)

func TestRunSnapshotReadsWorkflowSettingsStorageAndPackages(t *testing.T) {
	db, err := database.NewDB(filepath.Join(t.TempDir(), "run-snapshot.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	dao := NewSQLiteDAO(db.GetConn())
	workflow, err := dao.CreateWorkflow(WorkflowInput{Name: "root", DefinitionJSON: `{"schemaVersion":1,"nodes":[],"edges":[],"variables":{},"settings":{}}`})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dao.SaveDesignerSettings(DesignerSettingsInput{WorkflowID: workflow.WorkflowID, SettingsJSON: `{"runnerTimeoutMs":1000}`}); err != nil {
		t.Fatal(err)
	}
	if _, err := dao.SaveDesignerStorageSnapshot(DesignerStorageInput{WorkflowID: workflow.WorkflowID, StorageJSON: `{"variables":{"name":"value"}}`}); err != nil {
		t.Fatal(err)
	}
	pkg, err := dao.SaveDesignerPackage(DesignerPackageInput{WorkflowID: workflow.WorkflowID, Name: "pkg", DefinitionJSON: workflow.DefinitionJSON})
	if err != nil {
		t.Fatal(err)
	}

	snapshot, err := dao.ReadRunSnapshot(context.Background(), workflow.WorkflowID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Workflow == nil || snapshot.Settings.SettingsJSON == "{}" || snapshot.Storage.StorageJSON == "{}" {
		t.Fatalf("run snapshot omitted root values: %#v", snapshot)
	}
	if _, ok := snapshot.Packages[pkg.PackageID]; !ok {
		t.Fatalf("run snapshot omitted package %s", pkg.PackageID)
	}
}

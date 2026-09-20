package rpa

import (
	"strings"
	"testing"
	"time"
)

func TestTaskConfigJSONRoundTripAndValidation(t *testing.T) {
	dao := newTestRpaDAO(t)
	workflow, err := dao.CreateWorkflow(WorkflowInput{Name: "task config", DefinitionJSON: testWorkflowDefinitionJSON()})
	if err != nil {
		t.Fatal(err)
	}
	created, err := dao.CreateTask(TaskInput{
		TaskName: "configured", WorkflowID: workflow.WorkflowID, TaskType: TaskTypeImmediate,
		ProfileIDs: []string{"profile-a"}, ConfigJSON: `{"retry":{"max":2},"flag":true}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.ConfigJSON != `{"retry":{"max":2},"flag":true}` {
		t.Fatalf("created config_json = %s", created.ConfigJSON)
	}
	updated, err := dao.UpdateTask(created.TaskID, TaskInput{
		TaskName: "configured", WorkflowID: workflow.WorkflowID, TaskType: TaskTypeImmediate,
		ProfileIDs: []string{"profile-a"}, ConfigJSON: `{"retry":{"max":4}}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.ConfigJSON != `{"retry":{"max":4}}` {
		t.Fatalf("updated config_json = %s", updated.ConfigJSON)
	}
	if _, err := dao.UpdateTask(created.TaskID, TaskInput{
		TaskName: "configured", WorkflowID: workflow.WorkflowID, TaskType: TaskTypeImmediate,
		ProfileIDs: []string{"profile-a"}, ConfigJSON: `{bad-json`,
	}); err == nil {
		t.Fatal("invalid task config_json was accepted")
	}
}

func TestSaveDesignerRunRollsBackAllWritesWhenStorageVersionFails(t *testing.T) {
	dao := newTestRpaDAO(t)
	workflow, err := dao.CreateWorkflow(WorkflowInput{Name: "atomic run", DefinitionJSON: testWorkflowDefinitionJSON()})
	if err != nil {
		t.Fatal(err)
	}
	installFailingInsertTrigger(t, dao, "fail_run_storage_version", "rpa_designer_storage_versions")
	startedAt := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := dao.SaveDesignerRun(DesignerRunInput{
		RunID: "atomic-run", WorkflowID: workflow.WorkflowID, RunMode: "workflow", Status: RunStatusSuccess,
		StartedAt: startedAt, EndedAt: startedAt, ResultJSON: `{}`, StorageJSON: `{"variables":{"name":"value"}}`,
	}); err == nil {
		t.Fatal("forced storage version failure did not fail the run save")
	}
	assertTableCount(t, dao, "rpa_designer_runs", "run_id", "atomic-run", 0)
	assertTableCount(t, dao, "rpa_designer_storage", "workflow_id", workflow.WorkflowID, 0)
	assertTableCount(t, dao, "rpa_designer_storage_versions", "workflow_id", workflow.WorkflowID, 0)
}

func TestSaveDesignerStorageSnapshotRollsBackCurrentSnapshot(t *testing.T) {
	dao := newTestRpaDAO(t)
	workflow, err := dao.CreateWorkflow(WorkflowInput{Name: "atomic storage", DefinitionJSON: testWorkflowDefinitionJSON()})
	if err != nil {
		t.Fatal(err)
	}
	installFailingInsertTrigger(t, dao, "fail_snapshot_version", "rpa_designer_storage_versions")
	if _, err := dao.SaveDesignerStorageSnapshot(DesignerStorageInput{
		WorkflowID: workflow.WorkflowID, StorageJSON: `{"variables":{"name":"value"}}`, Source: "manual",
	}); err == nil {
		t.Fatal("forced storage version failure did not fail snapshot save")
	}
	assertTableCount(t, dao, "rpa_designer_storage", "workflow_id", workflow.WorkflowID, 0)
	assertTableCount(t, dao, "rpa_designer_storage_versions", "workflow_id", workflow.WorkflowID, 0)
}

func TestRestoreDesignerWorkflowVersionRollsBackWorkflowUpdate(t *testing.T) {
	dao := newTestRpaDAO(t)
	workflow, err := dao.CreateWorkflow(WorkflowInput{Name: "atomic restore", DefinitionJSON: testWorkflowDefinitionJSON("current")})
	if err != nil {
		t.Fatal(err)
	}
	version, err := dao.SaveDesignerWorkflowVersion(DesignerWorkflowVersionInput{
		WorkflowID: workflow.WorkflowID, Name: "restore target", Status: DesignerWorkflowVersionStatusPublished,
		DefinitionJSON: testWorkflowDefinitionJSON("target"),
	})
	if err != nil {
		t.Fatal(err)
	}
	installFailingInsertTrigger(t, dao, "fail_restore_version", "rpa_designer_workflow_versions")
	if _, _, err := dao.RestoreDesignerWorkflowVersion(workflow.WorkflowID, version.VersionID); err == nil {
		t.Fatal("forced restored-version insert failure did not fail restore")
	}
	after, err := dao.GetWorkflow(workflow.WorkflowID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != workflow.Revision || !strings.Contains(after.DefinitionJSON, `"current"`) || strings.Contains(after.DefinitionJSON, `"target"`) {
		t.Fatalf("workflow changed despite restore rollback: %#v", after)
	}
	assertTableCount(t, dao, "rpa_designer_workflow_versions", "workflow_id", workflow.WorkflowID, 1)
}

func installFailingInsertTrigger(t *testing.T, dao *SQLiteDAO, triggerName string, tableName string) {
	t.Helper()
	statement := "CREATE TRIGGER " + triggerName + " BEFORE INSERT ON " + tableName + " BEGIN SELECT RAISE(ABORT, 'forced rollback'); END"
	if _, err := dao.db.Exec(statement); err != nil {
		t.Fatal(err)
	}
}

func assertTableCount(t *testing.T, dao *SQLiteDAO, tableName string, keyName string, keyValue string, want int) {
	t.Helper()
	query := "SELECT COUNT(*) FROM " + tableName + " WHERE " + keyName + " = ?"
	var got int
	if err := dao.db.QueryRow(query, keyValue).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("%s rows for %s = %d; want %d", tableName, keyValue, got, want)
	}
}

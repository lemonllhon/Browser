package rpa

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"trace-browser/backend/internal/database"
)

func TestSQLiteDAOTaskCRUD(t *testing.T) {
	db, err := database.NewDB(filepath.Join(t.TempDir(), "rpa-test.db"))
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	dao := NewSQLiteDAO(db.GetConn())
	workflows, err := dao.ListWorkflows()
	if err != nil {
		t.Fatalf("list workflows: %v", err)
	}
	if len(workflows) != 0 {
		t.Fatalf("expected no seeded workflows, got %d", len(workflows))
	}
	tasks, err := dao.ListTasks()
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	if len(tasks) != 0 {
		t.Fatalf("expected no seeded tasks, got %d", len(tasks))
	}

	workflow, err := dao.CreateWorkflow(WorkflowInput{
		Name:           "订单状态检查",
		Remark:         "真实持久化工作流目录项",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	if workflow.WorkflowID == "" {
		t.Fatalf("expected generated workflow id")
	}

	startTime := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	task, err := dao.CreateTask(TaskInput{
		TaskName:        "每日订单状态检查",
		WorkflowID:      workflow.WorkflowID,
		Remark:          "测试任务",
		TaskType:        TaskTypeLoop,
		StartTime:       startTime,
		ProfileIDs:      []string{"profile-b", "profile-a", "profile-b"},
		InstanceRunMode: InstanceRunModeParallel,
		IntervalValue:   15,
		IntervalUnit:    IntervalUnitMinute,
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if task.TaskID == "" {
		t.Fatalf("expected generated task id")
	}
	if got, want := task.ProfileIDs, []string{"profile-b", "profile-a"}; !sameStrings(got, want) {
		t.Fatalf("profile ids = %#v, want %#v", got, want)
	}
	if !task.Enabled || task.Status != TaskStatusPending {
		t.Fatalf("unexpected task state: enabled=%v status=%s", task.Enabled, task.Status)
	}

	updated, err := dao.UpdateTask(task.TaskID, TaskInput{
		TaskName:        "每日订单状态复查",
		WorkflowID:      workflow.WorkflowID,
		TaskType:        TaskTypeScheduled,
		StartTime:       startTime,
		ProfileIDs:      []string{"profile-a"},
		InstanceRunMode: InstanceRunModeParallel,
		IntervalValue:   0,
		IntervalUnit:    IntervalUnitHour,
	})
	if err != nil {
		t.Fatalf("update task: %v", err)
	}
	if updated.TaskName != "每日订单状态复查" {
		t.Fatalf("task name = %s", updated.TaskName)
	}
	if got, want := updated.ProfileIDs, []string{"profile-a"}; !sameStrings(got, want) {
		t.Fatalf("updated profile ids = %#v, want %#v", got, want)
	}
	if updated.InstanceRunMode != InstanceRunModeSequential {
		t.Fatalf("single profile should force sequential mode, got %s", updated.InstanceRunMode)
	}
	if updated.IntervalValue != 10 {
		t.Fatalf("non-loop interval default = %d, want 10", updated.IntervalValue)
	}

	disabled, err := dao.SetTaskEnabled(task.TaskID, false)
	if err != nil {
		t.Fatalf("disable task: %v", err)
	}
	if disabled.Enabled {
		t.Fatalf("task should be disabled")
	}

	enabled, err := dao.SetTaskEnabled(task.TaskID, true)
	if err != nil {
		t.Fatalf("enable task: %v", err)
	}
	result, err := dao.RecordTaskRunFailure(enabled.TaskID, RunTriggerManual, "runner not ready")
	if err != nil {
		t.Fatalf("record run failure: %v", err)
	}
	if result.Task.Status != TaskStatusFailed || result.Task.RunCount != 1 {
		t.Fatalf("updated task state = status %s run count %d", result.Task.Status, result.Task.RunCount)
	}
	if result.Run.Status != RunStatusFailed || result.Run.Error != "runner not ready" {
		t.Fatalf("run state = status %s error %q", result.Run.Status, result.Run.Error)
	}
	if got, want := len(result.Run.Instances), 1; got != want {
		t.Fatalf("run instance count = %d, want %d", got, want)
	}
	if result.Run.Instances[0].ProfileID != "profile-a" || result.Run.Instances[0].Status != RunStatusFailed {
		t.Fatalf("unexpected run instance: %#v", result.Run.Instances[0])
	}
	runs, err := dao.ListRunsByTask(enabled.TaskID, 20)
	if err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs) != 1 || len(runs[0].Instances) != 1 {
		t.Fatalf("runs = %#v", runs)
	}

	if err := dao.DeleteTask(task.TaskID); err != nil {
		t.Fatalf("delete task: %v", err)
	}
	tasks, err = dao.ListTasks()
	if err != nil {
		t.Fatalf("list tasks after delete: %v", err)
	}
	if len(tasks) != 0 {
		t.Fatalf("expected no tasks after delete, got %d", len(tasks))
	}
}

func TestSQLiteDAOWorkflowUpdateDelete(t *testing.T) {
	dao := newTestRpaDAO(t)
	workflow, err := dao.CreateWorkflow(WorkflowInput{
		Name:           "商品价格采集",
		Remark:         "初始备注",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	updated, err := dao.UpdateWorkflow(workflow.WorkflowID, WorkflowInput{
		Name:           "商品价格采集 V2",
		Remark:         "更新画布定义",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[{"id":"start"}],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("update workflow: %v", err)
	}
	if updated.Name != "商品价格采集 V2" || updated.Remark != "更新画布定义" {
		t.Fatalf("unexpected workflow metadata: %#v", updated)
	}
	if !strings.Contains(updated.DefinitionJSON, `"id":"start"`) {
		t.Fatalf("definition json not updated: %s", updated.DefinitionJSON)
	}

	task, err := dao.CreateTask(TaskInput{
		TaskName:   "引用工作流的任务",
		WorkflowID: workflow.WorkflowID,
		TaskType:   TaskTypeImmediate,
		ProfileIDs: []string{"profile-a"},
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := dao.DeleteWorkflow(workflow.WorkflowID); err == nil || !strings.Contains(err.Error(), "已被任务引用") {
		t.Fatalf("expected referenced workflow delete error, got %v", err)
	}
	if err := dao.DeleteTask(task.TaskID); err != nil {
		t.Fatalf("delete task: %v", err)
	}
	if err := dao.DeleteWorkflow(workflow.WorkflowID); err != nil {
		t.Fatalf("delete workflow: %v", err)
	}
	workflows, err := dao.ListWorkflows()
	if err != nil {
		t.Fatalf("list workflows: %v", err)
	}
	if len(workflows) != 0 {
		t.Fatalf("expected no workflows after delete, got %d", len(workflows))
	}
}

func TestSQLiteDAODesignerWorkflowVersions(t *testing.T) {
	dao := newTestRpaDAO(t)
	workflow, err := dao.CreateWorkflow(WorkflowInput{
		Name:           "版本工作流",
		Remark:         "初始版本",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[{"id":"start"}],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	draft, err := dao.SaveDesignerWorkflowVersion(DesignerWorkflowVersionInput{
		WorkflowID:     workflow.WorkflowID,
		Name:           "草稿 A",
		Remark:         "草稿备注",
		Status:         DesignerWorkflowVersionStatusDraft,
		DefinitionJSON: workflow.DefinitionJSON,
	})
	if err != nil {
		t.Fatalf("save draft version: %v", err)
	}
	if draft.VersionNo != 1 || draft.Status != DesignerWorkflowVersionStatusDraft {
		t.Fatalf("unexpected draft version: %#v", draft)
	}

	published, err := dao.SaveDesignerWorkflowVersion(DesignerWorkflowVersionInput{
		WorkflowID:     workflow.WorkflowID,
		Name:           "发布 A",
		Remark:         "发布备注",
		Status:         DesignerWorkflowVersionStatusPublished,
		DefinitionJSON: `{"schemaVersion":1,"nodes":[{"id":"published"}],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("save published version: %v", err)
	}
	if published.VersionNo != 2 || published.Status != DesignerWorkflowVersionStatusPublished {
		t.Fatalf("unexpected published version: %#v", published)
	}

	versions, err := dao.ListDesignerWorkflowVersions(workflow.WorkflowID, 20)
	if err != nil {
		t.Fatalf("list versions: %v", err)
	}
	if len(versions) != 2 || versions[0].VersionID != published.VersionID || versions[1].VersionID != draft.VersionID {
		t.Fatalf("unexpected versions order: %#v", versions)
	}

	restoredWorkflow, restoredVersion, err := dao.RestoreDesignerWorkflowVersion(workflow.WorkflowID, draft.VersionID)
	if err != nil {
		t.Fatalf("restore version: %v", err)
	}
	if restoredWorkflow.Name != workflow.Name || !strings.Contains(restoredWorkflow.DefinitionJSON, `"id":"start"`) {
		t.Fatalf("workflow was not restored from draft: %#v", restoredWorkflow)
	}
	if restoredVersion.Status != DesignerWorkflowVersionStatusRestored || restoredVersion.SourceVersionID != draft.VersionID {
		t.Fatalf("unexpected restored version: %#v", restoredVersion)
	}

	if err := dao.DeleteDesignerWorkflowVersion(published.VersionID); err != nil {
		t.Fatalf("delete published version: %v", err)
	}
	versions, err = dao.ListDesignerWorkflowVersions(workflow.WorkflowID, 20)
	if err != nil {
		t.Fatalf("list versions after delete: %v", err)
	}
	if len(versions) != 2 {
		t.Fatalf("expected draft + restore versions after delete, got %#v", versions)
	}
}

func TestSQLiteDAODesignerRunStoragePersistence(t *testing.T) {
	dao := newTestRpaDAO(t)
	workflow, err := dao.CreateWorkflow(WorkflowInput{
		Name:           "Designer 持久化测试",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[{"id":"node-a","type":"delay"}],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	startedAt := time.Now().Add(-2 * time.Minute).UTC().Format(time.RFC3339Nano)
	endedAt := time.Now().Add(-90 * time.Second).UTC().Format(time.RFC3339Nano)
	record, err := dao.SaveDesignerRun(DesignerRunInput{
		RunID:       "designer-run-1",
		WorkflowID:  workflow.WorkflowID,
		RunMode:     "workflow",
		StartNodeID: "node-a",
		ProfileID:   "profile-a",
		TargetURL:   "https://example.test/a",
		Status:      RunStatusSuccess,
		StartedAt:   startedAt,
		EndedAt:     endedAt,
		DurationMs:  1234,
		ResultJSON:  `{"runId":"designer-run-1","steps":[{"nodeId":"node-a","status":"success"}],"variables":{"foo":"bar"}}`,
		StorageJSON: `{"variables":{"foo":"bar"},"allVariables":{"foo":"bar","__table":[{"sku":"A1"}]},"table":[{"sku":"A1"}]}`,
	})
	if err != nil {
		t.Fatalf("save designer run: %v", err)
	}
	if record.RunID != "designer-run-1" || record.WorkflowID != workflow.WorkflowID || record.Status != RunStatusSuccess {
		t.Fatalf("unexpected designer run record: %#v", record)
	}
	if !strings.Contains(record.ResultJSON, `"nodeId":"node-a"`) || !strings.Contains(record.StorageJSON, `"foo":"bar"`) {
		t.Fatalf("designer run json was not persisted: result=%s storage=%s", record.ResultJSON, record.StorageJSON)
	}

	secondStartedAt := time.Now().Add(-30 * time.Second).UTC().Format(time.RFC3339Nano)
	secondEndedAt := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := dao.SaveDesignerRun(DesignerRunInput{
		RunID:       "designer-run-2",
		WorkflowID:  workflow.WorkflowID,
		RunMode:     "from-node",
		StartNodeID: "node-a",
		ProfileID:   "profile-a",
		TargetURL:   "https://example.test/b",
		Status:      RunStatusFailed,
		StartedAt:   secondStartedAt,
		EndedAt:     secondEndedAt,
		DurationMs:  77,
		Error:       "node failed",
		ResultJSON:  `{"runId":"designer-run-2","steps":[{"nodeId":"node-a","status":"failed"}]}`,
		StorageJSON: `{"variables":{"foo":"next"},"notifications":[{"message":"failed"}]}`,
	}); err != nil {
		t.Fatalf("save second designer run: %v", err)
	}

	runs, err := dao.ListDesignerRuns(workflow.WorkflowID, 10)
	if err != nil {
		t.Fatalf("list designer runs: %v", err)
	}
	if len(runs) != 2 || runs[0].RunID != "designer-run-2" || runs[1].RunID != "designer-run-1" {
		t.Fatalf("unexpected designer run history order: %#v", runs)
	}
	failedRuns, err := dao.ListDesignerRunsFiltered(DesignerRunListFilter{
		WorkflowID: workflow.WorkflowID,
		Status:     RunStatusFailed,
		Limit:      10,
	})
	if err != nil {
		t.Fatalf("list failed designer runs: %v", err)
	}
	if len(failedRuns) != 1 || failedRuns[0].RunID != "designer-run-2" {
		t.Fatalf("unexpected failed designer runs: %#v", failedRuns)
	}
	keywordRuns, err := dao.ListDesignerRunsFiltered(DesignerRunListFilter{
		WorkflowID: workflow.WorkflowID,
		Keyword:    "example.test/a",
		Limit:      10,
	})
	if err != nil {
		t.Fatalf("list designer runs by keyword: %v", err)
	}
	if len(keywordRuns) != 1 || keywordRuns[0].RunID != "designer-run-1" {
		t.Fatalf("unexpected keyword designer runs: %#v", keywordRuns)
	}

	fetched, err := dao.GetDesignerRun("designer-run-2")
	if err != nil {
		t.Fatalf("get designer run: %v", err)
	}
	if fetched.Error != "node failed" || fetched.RunMode != "from-node" {
		t.Fatalf("unexpected fetched designer run: %#v", fetched)
	}

	largeWorkflow, err := dao.CreateWorkflow(WorkflowInput{
		Name:           "Designer 大日志测试",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[{"id":"node-large","type":"delay"}],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("create oversized workflow: %v", err)
	}
	largeResultJSON := `{"runId":"designer-run-large","steps":[{"nodeId":"node-large","status":"success"}],"payload":"` + strings.Repeat("x", designerRunHistoryInlineJSONLimit+1024) + `"}`
	largeStartedAt := time.Now().Add(2 * time.Minute).UTC()
	if _, err := dao.SaveDesignerRun(DesignerRunInput{
		RunID:       "designer-run-large",
		WorkflowID:  largeWorkflow.WorkflowID,
		RunMode:     "full",
		Status:      RunStatusSuccess,
		StartedAt:   largeStartedAt.Format(time.RFC3339Nano),
		EndedAt:     largeStartedAt.Add(time.Second).Format(time.RFC3339Nano),
		DurationMs:  1000,
		ResultJSON:  largeResultJSON,
		StorageJSON: `{"variables":{}}`,
	}); err != nil {
		t.Fatalf("save oversized designer run: %v", err)
	}
	listedLargeRuns, err := dao.ListDesignerRuns(largeWorkflow.WorkflowID, 1)
	if err != nil {
		t.Fatalf("list oversized designer run: %v", err)
	}
	if len(listedLargeRuns) != 1 || listedLargeRuns[0].RunID != "designer-run-large" {
		t.Fatalf("unexpected oversized designer run list: %#v", listedLargeRuns)
	}
	if strings.Contains(listedLargeRuns[0].ResultJSON, strings.Repeat("x", 256)) || !strings.Contains(listedLargeRuns[0].ResultJSON, `"oversized":true`) {
		t.Fatalf("oversized designer run list returned raw result json: len=%d", len(listedLargeRuns[0].ResultJSON))
	}
	compactLargeRun, oversized, err := dao.GetDesignerRunCompact("designer-run-large", 1024)
	if err != nil {
		t.Fatalf("get compact oversized designer run: %v", err)
	}
	if !oversized || strings.Contains(compactLargeRun.ResultJSON, strings.Repeat("x", 256)) || !strings.Contains(compactLargeRun.ResultJSON, "运行日志过大") {
		t.Fatalf("oversized designer run compact result was not summarized: oversized=%v len=%d", oversized, len(compactLargeRun.ResultJSON))
	}

	snapshot, err := dao.GetDesignerStorageSnapshot(workflow.WorkflowID)
	if err != nil {
		t.Fatalf("get designer storage snapshot: %v", err)
	}
	if snapshot.UpdatedRunID != "designer-run-2" || !strings.Contains(snapshot.StorageJSON, `"foo":"next"`) {
		t.Fatalf("unexpected designer storage snapshot: %#v", snapshot)
	}

	manualSnapshot, err := dao.SaveDesignerStorageSnapshot(DesignerStorageInput{
		WorkflowID:   workflow.WorkflowID,
		StorageJSON:  `{"variables":{"foo":"manual"},"table":[{"sku":"M1"}]}`,
		UpdatedRunID: "manual-edit",
		UpdatedAt:    time.Now().UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		t.Fatalf("save manual designer storage snapshot: %v", err)
	}
	if manualSnapshot.UpdatedRunID != "manual-edit" || !strings.Contains(manualSnapshot.StorageJSON, `"foo":"manual"`) {
		t.Fatalf("unexpected manual designer storage snapshot: %#v", manualSnapshot)
	}

	versions, err := dao.ListDesignerStorageVersions(workflow.WorkflowID, 10)
	if err != nil {
		t.Fatalf("list designer storage versions: %v", err)
	}
	if len(versions) != 3 {
		t.Fatalf("designer storage versions = %d, want 3: %#v", len(versions), versions)
	}
	if versions[0].Source != "manual" || versions[0].SourceID != "manual-edit" {
		t.Fatalf("latest designer storage version should be manual edit: %#v", versions[0])
	}

	restored, err := dao.RestoreDesignerStorageVersion(workflow.WorkflowID, versions[2].VersionID)
	if err != nil {
		t.Fatalf("restore designer storage version: %v", err)
	}
	if !strings.Contains(restored.StorageJSON, `"foo":"bar"`) || !strings.HasPrefix(restored.UpdatedRunID, "restore-") {
		t.Fatalf("unexpected restored designer storage snapshot: %#v", restored)
	}

	deleted, err := dao.PruneDesignerStorageVersions(workflow.WorkflowID, 2)
	if err != nil {
		t.Fatalf("prune designer storage versions: %v", err)
	}
	if deleted != 2 {
		t.Fatalf("deleted storage versions = %d, want 2", deleted)
	}
	remainingVersions, err := dao.ListDesignerStorageVersions(workflow.WorkflowID, 10)
	if err != nil {
		t.Fatalf("list remaining designer storage versions: %v", err)
	}
	if len(remainingVersions) != 2 {
		t.Fatalf("remaining storage versions = %d, want 2: %#v", len(remainingVersions), remainingVersions)
	}
	deletedRuns, err := dao.PruneDesignerRuns(workflow.WorkflowID, 1)
	if err != nil {
		t.Fatalf("prune designer runs: %v", err)
	}
	if deletedRuns != 1 {
		t.Fatalf("deleted designer runs = %d, want 1", deletedRuns)
	}
	remainingRuns, err := dao.ListDesignerRuns(workflow.WorkflowID, 10)
	if err != nil {
		t.Fatalf("list remaining designer runs: %v", err)
	}
	if len(remainingRuns) != 1 || remainingRuns[0].RunID != "designer-run-2" {
		t.Fatalf("remaining designer runs = %#v", remainingRuns)
	}

	settings, err := dao.GetDesignerSettings(workflow.WorkflowID)
	if err != nil {
		t.Fatalf("get empty designer settings: %v", err)
	}
	if settings.WorkflowID != workflow.WorkflowID || settings.SettingsJSON != "{}" {
		t.Fatalf("unexpected empty designer settings: %#v", settings)
	}
	savedSettings, err := dao.SaveDesignerSettings(DesignerSettingsInput{
		WorkflowID:   workflow.WorkflowID,
		SettingsJSON: `{"runnerTimeoutMs":45000,"defaultProfileId":"profile-a","variableRestoreMode":"saved-storage"}`,
	})
	if err != nil {
		t.Fatalf("save designer settings: %v", err)
	}
	if !strings.Contains(savedSettings.SettingsJSON, `"runnerTimeoutMs":45000`) || savedSettings.UpdatedAt == "" {
		t.Fatalf("unexpected saved designer settings: %#v", savedSettings)
	}
	if _, err := dao.SaveDesignerSettings(DesignerSettingsInput{
		WorkflowID:   workflow.WorkflowID,
		SettingsJSON: `{bad-json`,
	}); err == nil {
		t.Fatalf("expected invalid designer settings json error")
	}

	packages, err := dao.ListDesignerPackages(workflow.WorkflowID)
	if err != nil {
		t.Fatalf("list empty designer packages: %v", err)
	}
	if len(packages) != 0 {
		t.Fatalf("expected no designer packages, got %#v", packages)
	}
	pkg, err := dao.SaveDesignerPackage(DesignerPackageInput{
		WorkflowID:     workflow.WorkflowID,
		Name:           "登录模块",
		Description:    "复用登录步骤",
		PackageType:    "blocks-group",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[{"id":"node-a"}],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("save designer package: %v", err)
	}
	if pkg.PackageID == "" || pkg.PackageType != "blocks-group" || !strings.Contains(pkg.DefinitionJSON, `"node-a"`) {
		t.Fatalf("unexpected designer package: %#v", pkg)
	}
	updatedPackage, err := dao.SaveDesignerPackage(DesignerPackageInput{
		PackageID:      pkg.PackageID,
		WorkflowID:     workflow.WorkflowID,
		Name:           "登录模块 V2",
		Description:    "更新复用登录步骤",
		PackageType:    "workflow-fragment",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[{"id":"node-b"}],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("update designer package: %v", err)
	}
	if updatedPackage.Name != "登录模块 V2" || !strings.Contains(updatedPackage.DefinitionJSON, `"node-b"`) {
		t.Fatalf("unexpected updated designer package: %#v", updatedPackage)
	}
	copiedPackage, err := dao.CopyDesignerPackage(pkg.PackageID)
	if err != nil {
		t.Fatalf("copy designer package: %v", err)
	}
	if copiedPackage.PackageID == pkg.PackageID || !strings.Contains(copiedPackage.Name, "副本") {
		t.Fatalf("unexpected copied designer package: %#v", copiedPackage)
	}
	packages, err = dao.ListDesignerPackages(workflow.WorkflowID)
	if err != nil {
		t.Fatalf("list designer packages: %v", err)
	}
	if len(packages) != 2 {
		t.Fatalf("designer package count = %d, want 2: %#v", len(packages), packages)
	}
	if err := dao.DeleteDesignerPackage(pkg.PackageID); err != nil {
		t.Fatalf("delete designer package: %v", err)
	}
	packages, err = dao.ListDesignerPackages(workflow.WorkflowID)
	if err != nil {
		t.Fatalf("list designer packages after delete: %v", err)
	}
	if len(packages) != 1 || packages[0].PackageID != copiedPackage.PackageID {
		t.Fatalf("remaining designer packages = %#v", packages)
	}
	if _, err := dao.SaveDesignerPackage(DesignerPackageInput{
		WorkflowID:     workflow.WorkflowID,
		Name:           "坏包",
		DefinitionJSON: `{bad-json`,
	}); err == nil {
		t.Fatalf("expected invalid designer package json error")
	}

	plans, err := dao.ListDesignerPlans(workflow.WorkflowID)
	if err != nil {
		t.Fatalf("list empty designer plans: %v", err)
	}
	if len(plans) != 0 {
		t.Fatalf("expected no designer plans, got %#v", plans)
	}
	plan, err := dao.SaveDesignerPlan(DesignerPlanInput{
		WorkflowID:  workflow.WorkflowID,
		Name:        "每日巡检",
		Description: "Designer 内部计划草稿",
		PlanStatus:  "ready",
		TriggerType: "specific-day",
		TriggerJSON: `{"days":[1,2,3,4,5],"time":"09:00"}`,
	})
	if err != nil {
		t.Fatalf("save designer plan: %v", err)
	}
	if plan.PlanID == "" || plan.PlanStatus != "ready" || plan.TriggerType != "specific-day" {
		t.Fatalf("unexpected designer plan: %#v", plan)
	}
	readyPlans, err := dao.ListReadyDesignerPlans()
	if err != nil {
		t.Fatalf("list ready designer plans: %v", err)
	}
	if len(readyPlans) != 1 || readyPlans[0].PlanID != plan.PlanID {
		t.Fatalf("ready designer plans = %#v, want only %s", readyPlans, plan.PlanID)
	}
	updatedPlan, err := dao.SaveDesignerPlan(DesignerPlanInput{
		PlanID:      plan.PlanID,
		WorkflowID:  workflow.WorkflowID,
		Name:        "每日巡检 V2",
		PlanStatus:  "disabled",
		TriggerType: "cron-job",
		TriggerJSON: `{"expression":"0 9 * * 1-5"}`,
	})
	if err != nil {
		t.Fatalf("update designer plan: %v", err)
	}
	if updatedPlan.Name != "每日巡检 V2" || updatedPlan.PlanStatus != "disabled" || !strings.Contains(updatedPlan.TriggerJSON, `"expression"`) {
		t.Fatalf("unexpected updated designer plan: %#v", updatedPlan)
	}
	copiedPlan, err := dao.CopyDesignerPlan(plan.PlanID)
	if err != nil {
		t.Fatalf("copy designer plan: %v", err)
	}
	if copiedPlan.PlanID == plan.PlanID || !strings.Contains(copiedPlan.Name, "副本") {
		t.Fatalf("unexpected copied designer plan: %#v", copiedPlan)
	}
	plans, err = dao.ListDesignerPlans(workflow.WorkflowID)
	if err != nil {
		t.Fatalf("list designer plans: %v", err)
	}
	if len(plans) != 2 {
		t.Fatalf("designer plan count = %d, want 2: %#v", len(plans), plans)
	}
	if err := dao.DeleteDesignerPlan(plan.PlanID); err != nil {
		t.Fatalf("delete designer plan: %v", err)
	}
	plans, err = dao.ListDesignerPlans(workflow.WorkflowID)
	if err != nil {
		t.Fatalf("list designer plans after delete: %v", err)
	}
	if len(plans) != 1 || plans[0].PlanID != copiedPlan.PlanID {
		t.Fatalf("remaining designer plans = %#v", plans)
	}
	if _, err := dao.SaveDesignerPlan(DesignerPlanInput{
		WorkflowID:  workflow.WorkflowID,
		Name:        "坏计划",
		TriggerJSON: `{bad-json`,
	}); err == nil {
		t.Fatalf("expected invalid designer plan json error")
	}

	missingSnapshot, err := dao.GetDesignerStorageSnapshot("missing-workflow")
	if err != nil {
		t.Fatalf("get missing designer storage snapshot: %v", err)
	}
	if missingSnapshot.WorkflowID != "missing-workflow" || missingSnapshot.StorageJSON != "{}" {
		t.Fatalf("unexpected missing designer storage snapshot: %#v", missingSnapshot)
	}
}

func TestSQLiteDAODesignerFilteredPrune(t *testing.T) {
	dao := newTestRpaDAO(t)
	workflow, err := dao.CreateWorkflow(WorkflowInput{
		Name:           "Designer 条件清理测试",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	base := time.Date(2026, 6, 20, 1, 0, 0, 0, time.UTC)
	saveRun := func(runID string, status string, offset time.Duration) {
		t.Helper()
		startedAt := base.Add(offset).Format(time.RFC3339Nano)
		endedAt := base.Add(offset + time.Second).Format(time.RFC3339Nano)
		if _, err := dao.SaveDesignerRun(DesignerRunInput{
			RunID:       runID,
			WorkflowID:  workflow.WorkflowID,
			RunMode:     "workflow",
			StartNodeID: "node-a",
			ProfileID:   "profile-a",
			TargetURL:   "https://example.test/" + runID,
			Status:      status,
			StartedAt:   startedAt,
			EndedAt:     endedAt,
			DurationMs:  100,
			ResultJSON:  `{"runId":"` + runID + `"}`,
			StorageJSON: `{"variables":{}}`,
		}); err != nil {
			t.Fatalf("save run %s: %v", runID, err)
		}
	}
	saveRun("success-old", RunStatusSuccess, 0)
	saveRun("failed-old", RunStatusFailed, time.Hour)
	saveRun("failed-new", RunStatusFailed, 48*time.Hour)

	before := base.Add(24 * time.Hour).Format(time.RFC3339Nano)
	oldRuns, err := dao.ListDesignerRunsFiltered(DesignerRunListFilter{
		WorkflowID: workflow.WorkflowID,
		Before:     before,
		Limit:      10,
	})
	if err != nil {
		t.Fatalf("list runs before cutoff: %v", err)
	}
	if len(oldRuns) != 2 {
		t.Fatalf("old runs = %#v, want 2", oldRuns)
	}
	deleted, err := dao.PruneDesignerRunsFiltered(DesignerRunPruneFilter{
		WorkflowID: workflow.WorkflowID,
		Status:     RunStatusSuccess,
		Before:     before,
	})
	if err != nil {
		t.Fatalf("prune success before: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted success runs = %d, want 1", deleted)
	}
	deleted, err = dao.PruneDesignerRunsFiltered(DesignerRunPruneFilter{
		WorkflowID: workflow.WorkflowID,
		Status:     RunStatusFailed,
		Before:     before,
	})
	if err != nil {
		t.Fatalf("prune failed before: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted failed runs = %d, want 1", deleted)
	}
	remainingRuns, err := dao.ListDesignerRuns(workflow.WorkflowID, 10)
	if err != nil {
		t.Fatalf("list remaining runs: %v", err)
	}
	if len(remainingRuns) != 1 || remainingRuns[0].RunID != "failed-new" {
		t.Fatalf("remaining runs = %#v, want only failed-new", remainingRuns)
	}
	saveRun("keyword-delete", RunStatusFailed, 72*time.Hour)
	deleted, err = dao.PruneDesignerRunsFiltered(DesignerRunPruneFilter{
		WorkflowID: workflow.WorkflowID,
		Keyword:    "keyword-delete",
	})
	if err != nil {
		t.Fatalf("prune runs by keyword: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted keyword runs = %d, want 1", deleted)
	}
	deleted, err = dao.PruneDesignerRunsFiltered(DesignerRunPruneFilter{
		WorkflowID: workflow.WorkflowID,
		Keep:       0,
	})
	if err != nil {
		t.Fatalf("clear all designer runs: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("cleared designer runs = %d, want 1", deleted)
	}

	storageWorkflow, err := dao.CreateWorkflow(WorkflowInput{
		Name:           "Designer 存储条件清理测试",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("create storage workflow: %v", err)
	}
	saveVersion := func(source string, sourceID string, offset time.Duration) {
		t.Helper()
		if _, err := dao.SaveDesignerStorageSnapshot(DesignerStorageInput{
			WorkflowID:   storageWorkflow.WorkflowID,
			StorageJSON:  `{"variables":{"source":"` + sourceID + `"}}`,
			UpdatedRunID: sourceID,
			UpdatedAt:    base.Add(offset).Format(time.RFC3339Nano),
			Source:       source,
		}); err != nil {
			t.Fatalf("save storage version %s: %v", sourceID, err)
		}
	}
	saveVersion("manual", "manual-old", 0)
	saveVersion("import", "import-old", time.Hour)
	saveVersion("manual", "manual-new", 48*time.Hour)

	deleted, err = dao.PruneDesignerStorageVersionsFiltered(DesignerStorageVersionPruneFilter{
		WorkflowID: storageWorkflow.WorkflowID,
		Source:     "manual",
		Before:     before,
	})
	if err != nil {
		t.Fatalf("prune manual storage versions: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted manual storage versions = %d, want 1", deleted)
	}
	deleted, err = dao.PruneDesignerStorageVersionsFiltered(DesignerStorageVersionPruneFilter{
		WorkflowID: storageWorkflow.WorkflowID,
		Source:     "import",
		Before:     before,
	})
	if err != nil {
		t.Fatalf("prune import storage versions: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted import storage versions = %d, want 1", deleted)
	}
	remainingVersions, err := dao.ListDesignerStorageVersions(storageWorkflow.WorkflowID, 10)
	if err != nil {
		t.Fatalf("list remaining storage versions: %v", err)
	}
	if len(remainingVersions) != 1 || remainingVersions[0].SourceID != "manual-new" {
		t.Fatalf("remaining storage versions = %#v, want only manual-new", remainingVersions)
	}
	deleted, err = dao.PruneDesignerStorageVersionsFiltered(DesignerStorageVersionPruneFilter{
		WorkflowID: storageWorkflow.WorkflowID,
		Keep:       0,
	})
	if err != nil {
		t.Fatalf("clear all storage versions: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("cleared storage versions = %d, want 1", deleted)
	}
}

func TestTaskRunnerSequentialAggregatesInstanceResults(t *testing.T) {
	dao := newTestRpaDAO(t)
	workflow, err := dao.CreateWorkflow(WorkflowInput{
		Name:           "顺序执行测试",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	task, err := dao.CreateTask(TaskInput{
		TaskName:        "顺序任务",
		WorkflowID:      workflow.WorkflowID,
		TaskType:        TaskTypeImmediate,
		ProfileIDs:      []string{"profile-a", "profile-b"},
		InstanceRunMode: InstanceRunModeSequential,
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	executor := &recordingWorkflowExecutor{
		results: map[string]WorkflowExecutionResult{
			"profile-a": {Status: RunStatusSuccess},
			"profile-b": {Status: RunStatusFailed, Error: "profile-b failed"},
		},
	}
	result, err := NewTaskRunner(dao, executor).RunTask(context.Background(), task.TaskID, RunTriggerManual)
	if err != nil {
		t.Fatalf("run task: %v", err)
	}
	if got, want := executor.order, []string{"profile-a", "profile-b"}; !sameStrings(got, want) {
		t.Fatalf("execution order = %#v, want %#v", got, want)
	}
	if result.Run.Status != RunStatusPartialFailed {
		t.Fatalf("run status = %s, want %s", result.Run.Status, RunStatusPartialFailed)
	}
	if result.Task.Status != TaskStatusFailed || result.Task.RunCount != 1 {
		t.Fatalf("task status/count = %s/%d", result.Task.Status, result.Task.RunCount)
	}
	if got, want := len(result.Run.Instances), 2; got != want {
		t.Fatalf("run instances = %d, want %d", got, want)
	}
	if result.Run.Instances[0].Status != RunStatusSuccess || result.Run.Instances[1].Status != RunStatusFailed {
		t.Fatalf("unexpected instance statuses: %#v", result.Run.Instances)
	}
}

func TestTaskRunnerSequentialStopsAfterFirstFailure(t *testing.T) {
	dao := newTestRpaDAO(t)
	workflow, err := dao.CreateWorkflow(WorkflowInput{Name: "sequential stop", DefinitionJSON: `{"schemaVersion":1,"nodes":[],"edges":[]}`})
	if err != nil {
		t.Fatal(err)
	}
	task, err := dao.CreateTask(TaskInput{
		TaskName: "sequential stop", WorkflowID: workflow.WorkflowID, TaskType: TaskTypeImmediate,
		ProfileIDs: []string{"profile-a", "profile-b"}, InstanceRunMode: InstanceRunModeSequential,
	})
	if err != nil {
		t.Fatal(err)
	}
	executor := &recordingWorkflowExecutor{results: map[string]WorkflowExecutionResult{
		"profile-a": {Status: RunStatusFailed, Error: "first failed"},
		"profile-b": {Status: RunStatusSuccess},
	}}
	result, err := NewTaskRunner(dao, executor).RunTask(context.Background(), task.TaskID, RunTriggerManual)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := executor.order, []string{"profile-a"}; !sameStrings(got, want) {
		t.Fatalf("execution order = %#v; want %#v", got, want)
	}
	if result.Run.Status != RunStatusFailed || result.Run.Instances[1].Status != RunStatusCancelled || result.Run.Instances[1].Error != "sequential predecessor failed" {
		t.Fatalf("sequential stop result = %#v", result.Run)
	}
}

func TestTaskRunnerParallelRunsInstancesConcurrently(t *testing.T) {
	dao := newTestRpaDAO(t)
	workflow, err := dao.CreateWorkflow(WorkflowInput{
		Name:           "并发执行测试",
		DefinitionJSON: `{"schemaVersion":1,"nodes":[],"edges":[]}`,
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	task, err := dao.CreateTask(TaskInput{
		TaskName:        "并发任务",
		WorkflowID:      workflow.WorkflowID,
		TaskType:        TaskTypeImmediate,
		ProfileIDs:      []string{"profile-a", "profile-b", "profile-c"},
		InstanceRunMode: InstanceRunModeParallel,
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	executor := &recordingWorkflowExecutor{delay: 40 * time.Millisecond}
	result, err := NewTaskRunner(dao, executor).RunTask(context.Background(), task.TaskID, RunTriggerManual)
	if err != nil {
		t.Fatalf("run task: %v", err)
	}
	if executor.maxActive < 2 {
		t.Fatalf("expected concurrent execution, max active = %d", executor.maxActive)
	}
	if result.Run.Status != RunStatusSuccess || result.Task.Status != TaskStatusSuccess {
		t.Fatalf("unexpected success state: run=%s task=%s", result.Run.Status, result.Task.Status)
	}
	if got, want := len(result.Run.Instances), 3; got != want {
		t.Fatalf("run instances = %d, want %d", got, want)
	}
}

func TestSQLiteDAOSchedulerPolicyAndState(t *testing.T) {
	dao := newTestRpaDAO(t)
	policy, err := dao.SaveSchedulerPolicy(SchedulerPolicyInput{
		MaxConcurrentTasks:       3,
		MaxConcurrentPlans:       4,
		MaxRetryCount:            2,
		RetryBackoffSeconds:      45,
		MissedWindowGraceSeconds: 600,
		CompensateMissedWindows:  false,
	})
	if err != nil {
		t.Fatalf("save scheduler policy: %v", err)
	}
	if policy.MaxConcurrentTasks != 3 || policy.MaxConcurrentPlans != 4 || policy.MaxRetryCount != 2 {
		t.Fatalf("unexpected policy: %#v", policy)
	}
	if policy.CompensateMissedWindows {
		t.Fatalf("expected missed window compensation to be disabled")
	}

	saved, err := dao.SaveSchedulerState(SchedulerStateInput{
		TargetType:      SchedulerTargetRpaTask,
		TargetID:        "task-1",
		NextRunAt:       time.Now().Add(time.Minute).Format(time.RFC3339Nano),
		Running:         true,
		LastStartedAt:   time.Now().Format(time.RFC3339Nano),
		LastError:       "capacity limited",
		LastErrorAt:     time.Now().Format(time.RFC3339Nano),
		RetryCount:      1,
		LastRunID:       "run-1",
		LastScheduleKey: "schedule-key",
	})
	if err != nil {
		t.Fatalf("save scheduler state: %v", err)
	}
	if saved == nil || !saved.Running || saved.RetryCount != 1 || saved.LastRunID != "run-1" {
		t.Fatalf("unexpected saved scheduler state: %#v", saved)
	}
	states, err := dao.ListSchedulerStates()
	if err != nil {
		t.Fatalf("list scheduler states: %v", err)
	}
	if len(states) != 1 || states[0].TargetID != "task-1" {
		t.Fatalf("unexpected scheduler states: %#v", states)
	}
}

func newTestRpaDAO(t *testing.T) *SQLiteDAO {
	t.Helper()
	db, err := database.NewDB(filepath.Join(t.TempDir(), "rpa-test.db"))
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	if err := db.Migrate(); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return NewSQLiteDAO(db.GetConn())
}

type recordingWorkflowExecutor struct {
	mu        sync.Mutex
	results   map[string]WorkflowExecutionResult
	order     []string
	active    int
	maxActive int
	delay     time.Duration
}

func (e *recordingWorkflowExecutor) ExecuteInstance(ctx context.Context, input WorkflowExecutionInput) WorkflowExecutionResult {
	e.mu.Lock()
	e.active++
	if e.active > e.maxActive {
		e.maxActive = e.active
	}
	e.order = append(e.order, input.Instance.ProfileID)
	e.mu.Unlock()

	if e.delay > 0 {
		timer := time.NewTimer(e.delay)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}

	e.mu.Lock()
	e.active--
	result, ok := e.results[input.Instance.ProfileID]
	e.mu.Unlock()
	if ok {
		return result
	}
	if err := ctx.Err(); err != nil {
		return WorkflowExecutionResult{Status: RunStatusCancelled, Error: err.Error()}
	}
	return WorkflowExecutionResult{Status: RunStatusSuccess}
}

func sameStrings(left []string, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

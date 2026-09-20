package backend

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/database"
	"trace-browser/backend/internal/rpa"
	"trace-browser/backend/internal/transport/protoipc"
)

func newInstanceTemplateTestApp(t *testing.T) *App {
	t.Helper()
	root := t.TempDir()
	db, err := database.NewDB(filepath.Join(root, "templates.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	app := newRuntimeStateTestApp(root)
	app.db = db
	app.markLocalDataReady()
	app.browserMgr.ProfileDAO = browser.NewSQLiteProfileDAO(db.GetConn())
	return app
}

func TestInstanceTemplateIPCAndProfileCreation(t *testing.T) {
	app := newInstanceTemplateTestApp(t)
	ctx := context.Background()
	input := map[string]any{"name": "美国电商", "remark": "自动注册环境", "profile": map[string]any{
		"profileName": "店铺", "userDataDir": "must-not-share", "extensionRequestId": "must-not-reuse", "extensionPlanId": "stale-plan",
		"coreId": "test-core", "tags": []string{"业务"}, "keywords": []string{"key"}, "launchArgs": []string{"--incognito", "--user-data-dir=must-not-share"},
		"fingerprintIntent": map[string]any{"contractVersion": 2, "requestedPlatform": "windows", "requestedProfileMode": "auto", "localeIntent": map[string]string{"lang": "en-US", "timezone": "America/New_York"}},
	}}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	payload, rpcErr := app.handleProtoRpaInstanceTemplate(ctx, protoipc.Envelope{Method: protoipc.MethodRpaInstanceTemplateSave, Payload: protoipc.EncodeRpaInstanceTemplateRequest(protoipc.RpaInstanceTemplateRequest{JSON: string(raw)})})
	if rpcErr != nil {
		t.Fatalf("save: %+v", rpcErr)
	}
	message, err := protoipc.DecodeRpaDesignerJSONResponse(payload)
	if err != nil {
		t.Fatal(err)
	}
	var template rpa.InstanceTemplate
	if err := json.Unmarshal([]byte(message.ResultJSON), &template); err != nil {
		t.Fatal(err)
	}
	var profileInput BrowserProfileInput
	if err := json.Unmarshal(template.Profile, &profileInput); err != nil {
		t.Fatal(err)
	}
	if profileInput.UserDataDir != "" || profileInput.ExtensionRequestID != "" || profileInput.ExtensionPlanID != "" {
		t.Fatalf("instance-specific state persisted: %+v", profileInput)
	}
	if len(app.BrowserProfileList()) != 0 {
		t.Fatal("saving template created an instance")
	}
	first, err := app.createProfileFromRpaTemplate(ctx, template.TemplateID, "每日任务", "attempt-1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := app.createProfileFromRpaTemplate(ctx, template.TemplateID, "每日任务", "attempt-2")
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := app.createProfileFromRpaTemplate(ctx, template.TemplateID, "每日任务", "attempt-1")
	if err != nil {
		t.Fatal(err)
	}
	if first.ProfileId == second.ProfileId || first.UserDataDir == second.UserDataDir || first.FingerprintRootSeed == second.FingerprintRootSeed {
		t.Fatal("template instances share identity, data directory, or fingerprint seed")
	}
	if repeated.ProfileId != first.ProfileId || len(app.BrowserProfileList()) != 2 {
		t.Fatal("repeated creation request was not idempotent")
	}
	for _, profile := range []*BrowserProfile{first, second} {
		if !strings.HasPrefix(profile.ProfileName, "店铺-") || profile.CoreId != "test-core" || profile.FingerprintIntent.LocaleIntent.Lang != "en-US" {
			t.Fatalf("configuration lost: %+v", profile)
		}
		if !stringSliceContains(profile.Tags, "实例模板：美国电商") || !stringSliceContains(profile.Tags, "RPA任务：每日任务") || !stringSliceContains(profile.Tags, "业务") {
			t.Fatalf("source tags missing: %v", profile.Tags)
		}
		if len(profile.LaunchArgs) != 1 || profile.LaunchArgs[0] != "--incognito" {
			t.Fatalf("unsafe directory argument retained: %v", profile.LaunchArgs)
		}
		if _, err := app.browserMgr.ProfileDAO.GetById(profile.ProfileId); err != nil {
			t.Fatalf("profile not persisted: %v", err)
		}
	}
	payload, rpcErr = app.handleProtoRpaInstanceTemplate(ctx, protoipc.Envelope{Method: protoipc.MethodRpaInstanceTemplateList})
	if rpcErr != nil {
		t.Fatalf("list: %+v", rpcErr)
	}
	message, err = protoipc.DecodeRpaDesignerJSONResponse(payload)
	if err != nil {
		t.Fatal(err)
	}
	var templates []rpa.InstanceTemplate
	if err := json.Unmarshal([]byte(message.ResultJSON), &templates); err != nil || len(templates) != 1 || templates[0].TemplateID != template.TemplateID {
		t.Fatalf("reload: %v %v", templates, err)
	}
}

func TestInstanceTemplateCreationHonorsCancellationAndLimit(t *testing.T) {
	app := newInstanceTemplateTestApp(t)
	template, err := app.RpaInstanceTemplateSave("", rpa.InstanceTemplateInput{Name: "test", Profile: json.RawMessage(`{"profileName":"test"}`)})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := app.createProfileFromRpaTemplate(ctx, template.TemplateID, "task", "cancelled"); err == nil {
		t.Fatal("cancelled creation succeeded")
	}
	if len(app.BrowserProfileList()) != 0 {
		t.Fatal("cancelled request created an instance")
	}
	app.config.App.MaxProfileLimit = 1
	if _, err := app.createProfileFromRpaTemplate(context.Background(), template.TemplateID, "task", "first"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.createProfileFromRpaTemplate(context.Background(), template.TemplateID, "task", "second"); err == nil {
		t.Fatal("template bypassed instance limit")
	}
}

func TestTemplatePreparerUsesEachRunInstanceTemplate(t *testing.T) {
	app := newInstanceTemplateTestApp(t)
	first, err := app.RpaInstanceTemplateSave("", rpa.InstanceTemplateInput{Name: "first", Profile: json.RawMessage(`{"profileName":"first"}`)})
	if err != nil {
		t.Fatal(err)
	}
	second, err := app.RpaInstanceTemplateSave("", rpa.InstanceTemplateInput{Name: "second", Profile: json.RawMessage(`{"profileName":"second"}`)})
	if err != nil {
		t.Fatal(err)
	}
	config, err := json.Marshal(map[string]any{"instanceTemplateIds": []string{first.TemplateID, second.TemplateID}})
	if err != nil {
		t.Fatal(err)
	}
	executor := appRpaWorkflowExecutor{app: app}
	for index, template := range []*rpa.InstanceTemplate{first, second} {
		id, err := executor.PrepareTemplateInstance(context.Background(), rpa.WorkflowExecutionInput{
			Task:     rpa.Task{TaskName: "multi", ConfigJSON: string(config)},
			Instance: rpa.RunInstance{RunInstanceID: template.TemplateID, InstanceTemplateID: template.TemplateID, SortOrder: index},
		})
		if err != nil {
			t.Fatal(err)
		}
		profile, err := app.browserMgr.ProfileDAO.GetById(id)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(profile.ProfileName, template.Name+"-") {
			t.Fatalf("wrong template used: %s %s", template.Name, profile.ProfileName)
		}
	}
}

func TestParallelTemplateCreationHonorsInstanceLimit(t *testing.T) {
	app := newInstanceTemplateTestApp(t)
	app.config.App.MaxProfileLimit = 1
	template, err := app.RpaInstanceTemplateSave("", rpa.InstanceTemplateInput{Name: "parallel", Profile: json.RawMessage(`{"profileName":"parallel"}`)})
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	var workers sync.WaitGroup
	for _, requestID := range []string{"parallel-1", "parallel-2"} {
		workers.Add(1)
		go func(id string) {
			defer workers.Done()
			<-start
			_, _ = app.createProfileFromRpaTemplate(context.Background(), template.TemplateID, "task", id)
		}(requestID)
	}
	close(start)
	workers.Wait()
	profiles, err := app.browserMgr.ProfileDAO.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 1 {
		t.Fatalf("parallel creation bypassed quota: %d profiles", len(profiles))
	}
}

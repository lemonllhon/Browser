package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/rpa"
)

func normalizeInstanceTemplateProfile(raw json.RawMessage) (BrowserProfileInput, error) {
	var input BrowserProfileInput
	if len(raw) == 0 || string(raw) == "null" {
		return input, fmt.Errorf("实例模板配置不能为空")
	}
	if err := json.Unmarshal(raw, &input); err != nil {
		return input, fmt.Errorf("实例模板配置无效: %w", err)
	}
	input.ProfileName = strings.TrimSpace(input.ProfileName)
	if input.ProfileName == "" {
		return input, fmt.Errorf("实例名称前缀不能为空")
	}
	input.FingerprintIntent = browser.NormalizeFingerprintIntent(input.FingerprintIntent)
	if err := browser.ValidateFingerprintIntent(input.FingerprintIntent); err != nil {
		return input, err
	}
	// Each use receives its own directory, seed and extension initialization plan.
	input.UserDataDir = ""
	input.ExtensionRequestID = ""
	input.ExtensionPlanID = ""
	input.FingerprintArgs = []string{}
	input.LaunchArgs, _ = sanitizeManagedLaunchArgs(input.LaunchArgs)
	input.Tags = append([]string{}, input.Tags...)
	input.Keywords = append([]string{}, input.Keywords...)
	input.LaunchArgs = append([]string{}, input.LaunchArgs...)
	return input, nil
}

func (a *App) RpaInstanceTemplateSave(id string, input rpa.InstanceTemplateInput) (*rpa.InstanceTemplate, error) {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	profile, err := normalizeInstanceTemplateProfile(input.Profile)
	if err != nil {
		return nil, err
	}
	if err := a.validateProfileGroupID(profile.GroupId); err != nil {
		return nil, err
	}
	if err := a.validateProxyRouteID(profile.ProxyRouteID); err != nil {
		return nil, err
	}
	input.Profile, err = json.Marshal(profile)
	if err != nil {
		return nil, err
	}
	return dao.SaveInstanceTemplate(id, input)
}

func (a *App) createProfileFromRpaTemplate(ctx context.Context, templateID, taskName, requestID string) (*BrowserProfile, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a == nil || a.browserMgr == nil {
		return nil, fmt.Errorf("浏览器管理器尚未初始化")
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	template, err := dao.GetInstanceTemplate(templateID)
	if err != nil {
		return nil, err
	}
	input, err := normalizeInstanceTemplateProfile(template.Profile)
	if err != nil {
		return nil, err
	}
	if requestID == "" {
		requestID = uuid.NewString()
	}
	input.ExtensionRequestID = "rpa-template:" + requestID
	suffix := uuid.NewSHA1(uuid.NameSpaceOID, []byte(requestID)).String()[:8]
	input.ProfileName = fmt.Sprintf("%s-%s-%s", input.ProfileName, time.Now().Format("20060102-150405"), suffix)
	input.Tags = append(input.Tags, "实例模板："+template.Name)
	if taskName != "" {
		input.Tags = append(input.Tags, "RPA任务："+taskName)
	}
	profile, createErr := a.BrowserProfileCreate(input)
	if createErr != nil {
		// Extension initialization may fail after persistence. Keep the real profile
		// visible and bind it to the failed attempt rather than losing its identity.
		profileID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("trace-profile-create:"+input.ExtensionRequestID)).String()
		if saved, err := a.requireProfile(profileID); err == nil {
			profile = saved
			a.emitProfileDataUpdated()
			a.emitGroupDataUpdated()
		}
	}
	return profile, createErr
}

func (e appRpaWorkflowExecutor) PrepareTemplateInstance(ctx context.Context, input rpa.WorkflowExecutionInput) (string, error) {
	templateID := strings.TrimSpace(input.Instance.InstanceTemplateID)
	if templateID == "" {
		return "", fmt.Errorf("实例运行记录未绑定模板")
	}
	profile, err := e.app.createProfileFromRpaTemplate(ctx, templateID, input.Task.TaskName, input.Instance.RunInstanceID)
	if profile == nil {
		return "", err
	}
	return profile.ProfileId, err
}

package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"trace-browser/backend/internal/rpa"
)

type appRpaWorkflowExecutor struct {
	app *App
}

func (e appRpaWorkflowExecutor) ExecuteInstance(ctx context.Context, input rpa.WorkflowExecutionInput) rpa.WorkflowExecutionResult {
	if err := ctx.Err(); err != nil {
		return rpa.WorkflowExecutionResult{Status: rpa.RunStatusCancelled, Error: err.Error()}
	}
	if e.app == nil {
		return rpa.WorkflowExecutionResult{Status: rpa.RunStatusFailed, Error: "应用尚未初始化"}
	}

	profileID := strings.TrimSpace(input.Instance.ProfileID)
	if profileID == "" {
		return rpa.WorkflowExecutionResult{Status: rpa.RunStatusFailed, Error: "绑定实例 ID 为空"}
	}
	definitionJSON := strings.TrimSpace(input.Workflow.DefinitionJSON)
	if definitionJSON == "" {
		return rpa.WorkflowExecutionResult{Status: rpa.RunStatusFailed, Error: "工作流 definition_json 为空"}
	}
	designerRunID := "designer-rpa-task-" + strings.TrimSpace(input.Instance.RunInstanceID)
	if strings.TrimSpace(input.Instance.RunInstanceID) == "" {
		designerRunID = fmt.Sprintf("designer-rpa-task-%d", time.Now().UnixNano())
	}
	taskConfig := map[string]any{}
	if strings.TrimSpace(input.Task.ConfigJSON) != "" {
		_ = json.Unmarshal([]byte(input.Task.ConfigJSON), &taskConfig)
	}
	result, err := e.app.rpaDesignerRunTask(ctx, RpaDesignerRunInput{
		ProfileID:            profileID,
		WorkflowID:           input.Workflow.WorkflowID,
		TargetURL:            rpaWorkflowRunTargetURL(definitionJSON),
		DefinitionJSON:       definitionJSON,
		RunID:                designerRunID,
		SettingsOverrideJSON: rpaDesignerTakeoverOverrideJSONFromMap(taskConfig),
	})
	if err != nil {
		e.app.recordDesignerSchedulerFailure(input.Workflow.WorkflowID, designerRunID, "rpa-task", "", profileID, rpaWorkflowRunTargetURL(definitionJSON), err)
		return rpa.WorkflowExecutionResult{
			Status:         rpa.RunStatusFailed,
			Error:          fmt.Sprintf("Designer 运行 %s 启动失败: %v", designerRunID, err),
			DesignerRunID:  designerRunID,
			DesignerStatus: rpa.RunStatusFailed,
		}
	}
	if result == nil {
		return rpa.WorkflowExecutionResult{
			Status:         rpa.RunStatusFailed,
			Error:          fmt.Sprintf("Designer 运行 %s 未返回结果", designerRunID),
			DesignerRunID:  designerRunID,
			DesignerStatus: rpa.RunStatusFailed,
		}
	}
	base := rpa.WorkflowExecutionResult{
		DesignerRunID:     result.RunID,
		DesignerStatus:    result.Status,
		DesignerStepCount: len(result.Steps),
	}
	switch result.Status {
	case rpa.RunStatusSuccess:
		base.Status = rpa.RunStatusSuccess
		return base
	case rpa.RunStatusCancelled:
		base.Status = rpa.RunStatusCancelled
		base.Error = firstNonEmpty(result.Error, "Designer 运行已取消") + fmt.Sprintf("（Designer Run: %s）", result.RunID)
		return base
	default:
		message := strings.TrimSpace(result.Error)
		if message == "" {
			message = "Designer 工作流执行失败"
		}
		base.Status = rpa.RunStatusFailed
		base.Error = fmt.Sprintf("%s（Designer Run: %s，步骤: %d）", message, result.RunID, len(result.Steps))
		return base
	}
}

func rpaRuntimeTargetForPort(debugPort int) (windowSyncTarget, error) {
	target, err := activeWindowSyncTargetForPort(debugPort)
	if err == nil && rpaDesignerTargetInjectable(target) {
		if err := activateWindowSyncTarget(debugPort, target); err != nil {
			return windowSyncTarget{}, err
		}
		return target, nil
	}

	target, err = rpaDesignerTargetForURL(debugPort, "about:blank")
	if err != nil {
		return windowSyncTarget{}, err
	}
	if !rpaDesignerTargetInjectable(target) {
		return windowSyncTarget{}, fmt.Errorf("未找到可注入的页面 target")
	}
	return target, nil
}

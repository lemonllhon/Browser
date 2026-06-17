package backend

import (
	"ant-chrome/backend/internal/rpa"
	"context"
	"fmt"
	"strings"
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
	profile, err := e.app.BrowserInstanceStartWithParams(profileID, nil, []string{"about:blank"}, true)
	if err != nil {
		return rpa.WorkflowExecutionResult{Status: rpa.RunStatusFailed, Error: fmt.Sprintf("启动绑定实例失败: %v", err)}
	}
	if profile == nil {
		return rpa.WorkflowExecutionResult{Status: rpa.RunStatusFailed, Error: "启动绑定实例失败：未返回实例信息"}
	}

	debugPort := profile.DebugPort
	if debugPort <= 0 {
		port, portErr := e.app.getDebugPort(profileID)
		if portErr != nil {
			return rpa.WorkflowExecutionResult{Status: rpa.RunStatusFailed, Error: portErr.Error()}
		}
		debugPort = port
	}
	target, err := rpaRuntimeTargetForPort(debugPort)
	if err != nil {
		return rpa.WorkflowExecutionResult{Status: rpa.RunStatusFailed, Error: fmt.Sprintf("准备 CDP 页面失败: %v", err)}
	}
	if _, err := cdpEvaluateRpaDesignerScript(target.WebSocketURL, `(() => true)()`); err != nil {
		return rpa.WorkflowExecutionResult{Status: rpa.RunStatusFailed, Error: fmt.Sprintf("CDP 通道验证失败: %v", err)}
	}

	return rpa.WorkflowExecutionResult{
		Status: rpa.RunStatusFailed,
		Error:  "工作流节点执行器尚未接入；已完成绑定实例启动和 CDP 通道验证",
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

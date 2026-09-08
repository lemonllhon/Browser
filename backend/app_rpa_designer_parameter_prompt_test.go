package backend

import (
	"context"
	"strings"
	"testing"
	"time"
)

func waitForRpaDesignerParameterPrompt(t *testing.T) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		rpaDesignerPendingParameterPrompts.mu.Lock()
		for promptID := range rpaDesignerPendingParameterPrompts.pending {
			rpaDesignerPendingParameterPrompts.mu.Unlock()
			return promptID
		}
		rpaDesignerPendingParameterPrompts.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("等待参数提醒注册超时")
	return ""
}

func TestRpaDesignerRunParameterPromptAcceptsInteractiveValues(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{RunID: "run-prompt", WorkflowID: "wf-p", Variables: map[string]interface{}{}}
	config := map[string]any{
		"timeout": 5000,
		"parameters": []any{
			map[string]any{"name": "vcode", "label": "验证码", "defaultValue": "000000"},
		},
	}

	type promptResult struct {
		output map[string]interface{}
		err    error
	}
	done := make(chan promptResult, 1)
	go func() {
		output, err := app.rpaDesignerRunParameterPrompt(context.Background(), config, runCtx)
		done <- promptResult{output: output, err: err}
	}()

	promptID := waitForRpaDesignerParameterPrompt(t)
	if err := app.RpaDesignerParameterPromptResolve(RpaDesignerParameterPromptResolveInput{
		RunID:      "run-prompt",
		PromptID:   promptID,
		ValuesJSON: `{"vcode":"  123456  "}`,
	}); err != nil {
		t.Fatalf("提交参数输入失败: %v", err)
	}

	select {
	case result := <-done:
		if result.err != nil {
			t.Fatalf("parameter-prompt 失败: %v", result.err)
		}
		if result.output["mode"] != "interactive" {
			t.Fatalf("期望 mode=interactive，实际=%v", result.output["mode"])
		}
		assigned, ok := result.output["parameters"].(map[string]interface{})
		if !ok || assigned["vcode"] != "123456" {
			t.Fatalf("期望用户输入覆盖默认值，实际=%#v", result.output["parameters"])
		}
		if runCtx.Variables["vcode"] != "123456" {
			t.Fatalf("期望变量写入用户输入，实际=%v", runCtx.Variables["vcode"])
		}
	case <-time.After(3 * time.Second):
		t.Fatal("parameter-prompt 未在提交后返回")
	}

	rpaDesignerPendingParameterPrompts.mu.Lock()
	remaining := len(rpaDesignerPendingParameterPrompts.pending)
	rpaDesignerPendingParameterPrompts.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("期望提示注册表被清理，剩余=%d", remaining)
	}
}

func TestRpaDesignerRunParameterPromptFallsBackToDefaultsOnTimeout(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{RunID: "run-timeout", WorkflowID: "wf-p", Variables: map[string]interface{}{}}
	config := map[string]any{
		"timeout": 80,
		"parameters": []any{
			map[string]any{"name": "keyword", "defaultValue": "default-keyword"},
		},
	}
	startedAt := time.Now()
	output, err := app.rpaDesignerRunParameterPrompt(context.Background(), config, runCtx)
	if err != nil {
		t.Fatalf("parameter-prompt 超时路径失败: %v", err)
	}
	if output["mode"] != "default-values-timeout" {
		t.Fatalf("期望超时回落默认值，实际 mode=%v", output["mode"])
	}
	assigned := output["parameters"].(map[string]interface{})
	if assigned["keyword"] != "default-keyword" {
		t.Fatalf("期望默认值写入，实际=%#v", assigned)
	}
	if runCtx.Variables["keyword"] != "default-keyword" {
		t.Fatalf("期望默认值写入变量，实际=%v", runCtx.Variables["keyword"])
	}
	if elapsed := time.Since(startedAt); elapsed < 60*time.Millisecond {
		t.Fatalf("期望至少等待 timeout 时长，实际=%s", elapsed)
	}
}

func TestRpaDesignerRunParameterPromptWithoutParametersSkipsInteraction(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{RunID: "run-empty", WorkflowID: "wf-p", Variables: map[string]interface{}{}}
	output, err := app.rpaDesignerRunParameterPrompt(context.Background(), map[string]any{"parameters": []any{}}, runCtx)
	if err != nil {
		t.Fatalf("无参数路径失败: %v", err)
	}
	if output["mode"] != "default-values" {
		t.Fatalf("期望无参数时不交互，实际 mode=%v", output["mode"])
	}
	if !strings.Contains(output["message"].(string), "未配置参数") {
		t.Fatalf("期望提示未配置参数，实际=%v", output["message"])
	}
}

func TestRpaDesignerParameterPromptResolveRejectsUnknownPrompt(t *testing.T) {
	app := &App{}
	if err := app.RpaDesignerParameterPromptResolve(RpaDesignerParameterPromptResolveInput{PromptID: "missing", ValuesJSON: "{}"}); err == nil {
		t.Fatal("期望未知提示 ID 返回错误")
	}
}

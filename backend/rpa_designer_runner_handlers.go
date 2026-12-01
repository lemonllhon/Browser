package backend

import "context"

func rpaDesignerBlocksGroupNodeHandler(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	return app.rpaDesignerRunBlocksGroup(ctx, session, node, runCtx)
}

func rpaDesignerClickNodeHandler(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	return app.rpaDesignerRunClick(ctx, session, node, runCtx)
}

func registerRpaDesignerGeneralHandlers(registry *rpaDesignerRunnerRegistry) {
	mustRegisterRpaDesignerHandlers(registry,
		rpaDesignerRunnerRegistration{NodeType: "trigger", HandlerID: "trigger", Handler: func(_ *App, _ context.Context, _ *rpaDesignerTargetSession, _ rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return map[string]interface{}{"ok": true, "message": "手动试运行触发"}, nil
		}},
		rpaDesignerRunnerRegistration{NodeType: "execute-workflow", HandlerID: "executeWorkflow", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunExecuteWorkflow(ctx, session, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "delay", HandlerID: "delay", Handler: func(_ *App, ctx context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return rpaDesignerRunDelay(ctx, node.Config)
		}},
		rpaDesignerRunnerRegistration{NodeType: "export-data", HandlerID: "exportData", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunExportData(ctx, session, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "webhook", HandlerID: "webhook", Handler: func(_ *App, ctx context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return rpaDesignerRunHTTP(ctx, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "blocks-group", HandlerID: "blocksGroup", ImplementationID: "blocksGroup", Handler: rpaDesignerBlocksGroupNodeHandler},
		rpaDesignerRunnerRegistration{NodeType: "block-package", HandlerID: "blockPackage", ImplementationID: "blocksGroup", Handler: rpaDesignerBlocksGroupNodeHandler},
		rpaDesignerRunnerRegistration{NodeType: "clipboard", HandlerID: "clipboard", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunClipboard(ctx, session, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "email", HandlerID: "email", Handler: func(app *App, ctx context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunEmailNode(ctx, node, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "sms-verification", HandlerID: "smsVerification", Handler: func(app *App, ctx context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunSMSVerification(ctx, node, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "random-generator", HandlerID: "randomGenerator", Handler: func(app *App, ctx context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunRandomGenerator(ctx, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "wait-connections", HandlerID: "waitConnections", Handler: func(_ *App, ctx context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return rpaDesignerRunWaitConnections(ctx, node, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "notification", HandlerID: "notification", Handler: func(app *App, _ context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunNotification(node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "note", HandlerID: "note", Handler: func(_ *App, _ context.Context, _ *rpaDesignerTargetSession, _ rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return map[string]interface{}{"ok": true, "message": "注释节点不执行页面操作"}, nil
		}},
		rpaDesignerRunnerRegistration{NodeType: "workflow-state", HandlerID: "workflowState", Handler: func(app *App, ctx context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunWorkflowState(ctx, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "parameter-prompt", HandlerID: "parameterPrompt", Handler: func(app *App, ctx context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunParameterPrompt(ctx, node.Config, runCtx)
		}},
	)
}

func registerRpaDesignerAIHandlers(registry *rpaDesignerRunnerRegistry) {
	mustRegisterRpaDesignerHandlers(registry,
		rpaDesignerRunnerRegistration{NodeType: "ai-agent", HandlerID: "aiAgent", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunAIAgent(ctx, session, node, runCtx)
		}},
	)
}

func registerRpaDesignerBrowserHandlers(registry *rpaDesignerRunnerRegistry) {
	mustRegisterRpaDesignerHandlers(registry,
		rpaDesignerRunnerRegistration{NodeType: "active-tab", HandlerID: "activeTab", Handler: func(app *App, _ context.Context, session *rpaDesignerTargetSession, _ rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunActiveTab(session)
		}},
		rpaDesignerRunnerRegistration{NodeType: "new-tab", HandlerID: "newTab", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunNewTab(ctx, session, node.Config)
		}},
		rpaDesignerRunnerRegistration{NodeType: "switch-tab", HandlerID: "switchTab", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunSwitchTab(ctx, session, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "new-window", HandlerID: "newWindow", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunNewWindow(ctx, session, node.Config)
		}},
		rpaDesignerRunnerRegistration{NodeType: "go-back", HandlerID: "goBack", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, _ rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunHistoryStep(ctx, session, -1)
		}},
		rpaDesignerRunnerRegistration{NodeType: "forward-page", HandlerID: "forwardPage", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, _ rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunHistoryStep(ctx, session, 1)
		}},
		rpaDesignerRunnerRegistration{NodeType: "close-tab", HandlerID: "closeTab", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunCloseTab(ctx, session, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "take-screenshot", HandlerID: "takeScreenshot", Handler: func(app *App, _ context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunScreenshot(session, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "browser-event", HandlerID: "browserEvent", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunBrowserEvent(ctx, session, node.Config)
		}},
		rpaDesignerRunnerRegistration{NodeType: "handle-dialog", HandlerID: "handleDialog", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunHandleDialog(ctx, session, node.Config)
		}},
		rpaDesignerRunnerRegistration{NodeType: "handle-download", HandlerID: "handleDownload", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunHandleDownload(ctx, session, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "reload-tab", HandlerID: "reloadTab", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, _ rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunReloadTab(ctx, session)
		}},
		rpaDesignerRunnerRegistration{NodeType: "tab-url", HandlerID: "tabUrl", Handler: func(_ *App, _ context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return rpaDesignerRunTabURL(session, node.Config)
		}},
		rpaDesignerRunnerRegistration{NodeType: "cookie", HandlerID: "cookie", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunCookie(ctx, session, node.Config)
		}},
		rpaDesignerRunnerRegistration{NodeType: "reset-browser-data", HandlerID: "resetBrowserData", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunResetBrowserData(ctx, session, node, runCtx)
		}},
	)
}

func registerRpaDesignerWebHandlers(registry *rpaDesignerRunnerRegistry) {
	mustRegisterRpaDesignerHandlers(registry,
		rpaDesignerRunnerRegistration{NodeType: "event-click", HandlerID: "eventClick", ImplementationID: "click", Handler: rpaDesignerClickNodeHandler},
		rpaDesignerRunnerRegistration{NodeType: "get-text", HandlerID: "getText", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunGetText(ctx, session, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "element-scroll", HandlerID: "elementScroll", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunElementScroll(ctx, session, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "link", HandlerID: "link", ImplementationID: "click", Handler: rpaDesignerClickNodeHandler},
		rpaDesignerRunnerRegistration{NodeType: "attribute-value", HandlerID: "attributeValue", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunAttributeValue(ctx, session, node.Config)
		}},
		rpaDesignerRunnerRegistration{NodeType: "forms", HandlerID: "forms", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunForms(ctx, session, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "javascript-code", HandlerID: "javascriptCode", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunJavaScriptCode(ctx, session, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "trigger-event", HandlerID: "triggerEvent", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunTriggerEvent(ctx, session, node.Config)
		}},
		rpaDesignerRunnerRegistration{NodeType: "switch-to", HandlerID: "switchTo", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunSwitchTo(ctx, session, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "upload-file", HandlerID: "uploadFile", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunUploadFile(ctx, session, node.Config)
		}},
		rpaDesignerRunnerRegistration{NodeType: "hover-element", HandlerID: "hoverElement", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunHoverElement(ctx, session, node.Config)
		}},
		rpaDesignerRunnerRegistration{NodeType: "save-assets", HandlerID: "saveAssets", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunSaveAssets(ctx, session, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "press-key", HandlerID: "pressKey", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunPressKey(ctx, session, node.Config)
		}},
		rpaDesignerRunnerRegistration{NodeType: "create-element", HandlerID: "createElement", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunCreateElement(ctx, session, node.Config, runCtx)
		}},
	)
}

func registerRpaDesignerControlAndDataHandlers(registry *rpaDesignerRunnerRegistry) {
	mustRegisterRpaDesignerHandlers(registry,
		rpaDesignerRunnerRegistration{NodeType: "repeat-task", HandlerID: "repeatTask", Handler: func(app *App, ctx context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunRepeatTask(ctx, node, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "conditions", HandlerID: "conditions", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunConditions(ctx, session, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "element-exists", HandlerID: "elementExists", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunElementExists(ctx, session, node.Config)
		}},
		rpaDesignerRunnerRegistration{NodeType: "while-loop", HandlerID: "whileLoop", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunWhileLoop(ctx, session, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "loop-data", HandlerID: "loopData", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunLoopData(ctx, session, node, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "loop-elements", HandlerID: "loopElements", Handler: func(app *App, ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunLoopElements(ctx, session, node, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "loop-breakpoint", HandlerID: "loopBreakpoint", Handler: func(app *App, ctx context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return app.rpaDesignerRunLoopBreakpoint(ctx, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "insert-data", HandlerID: "insertData", Handler: func(_ *App, _ context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return rpaDesignerRunInsertData(node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "delete-data", HandlerID: "deleteData", Handler: func(_ *App, _ context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return rpaDesignerRunDeleteData(node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "log-data", HandlerID: "logData", Handler: func(_ *App, _ context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return rpaDesignerRunLogData(node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "slice-variable", HandlerID: "sliceVariable", Handler: func(_ *App, _ context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return rpaDesignerRunSliceVariable(node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "text-split", HandlerID: "textSplit", Handler: func(_ *App, ctx context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return rpaDesignerRunTextSplit(ctx, node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "increase-variable", HandlerID: "increaseVariable", Handler: func(_ *App, _ context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return rpaDesignerRunIncreaseVariable(node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "regex-variable", HandlerID: "regexVariable", Handler: func(_ *App, _ context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return rpaDesignerRunRegexVariable(node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "data-mapping", HandlerID: "dataMapping", Handler: func(_ *App, _ context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return rpaDesignerRunDataMapping(node.Config, runCtx)
		}},
		rpaDesignerRunnerRegistration{NodeType: "sort-data", HandlerID: "sortData", Handler: func(_ *App, _ context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
			return rpaDesignerRunSortData(node.Config, runCtx)
		}},
	)
}

package backend

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

type rpaDesignerNodeHandler func(
	app *App,
	ctx context.Context,
	session *rpaDesignerTargetSession,
	node rpaDesignerWorkflowNode,
	runCtx *rpaDesignerRunContext,
) (map[string]interface{}, error)

type rpaDesignerRunnerRegistration struct {
	NodeType         string
	HandlerID        string
	ImplementationID string
	Handler          rpaDesignerNodeHandler
}

type rpaDesignerRunnerRegistry struct {
	entries map[string]rpaDesignerRunnerRegistration
}

func newRpaDesignerRunnerRegistry() *rpaDesignerRunnerRegistry {
	return &rpaDesignerRunnerRegistry{entries: map[string]rpaDesignerRunnerRegistration{}}
}

func (registry *rpaDesignerRunnerRegistry) register(registration rpaDesignerRunnerRegistration) error {
	if registry == nil {
		return fmt.Errorf("Designer Runner registry 未初始化")
	}
	registration.NodeType = strings.TrimSpace(registration.NodeType)
	registration.HandlerID = strings.TrimSpace(registration.HandlerID)
	registration.ImplementationID = strings.TrimSpace(registration.ImplementationID)
	if registration.ImplementationID == "" {
		registration.ImplementationID = registration.HandlerID
	}
	if registration.NodeType == "" || registration.HandlerID == "" || registration.Handler == nil {
		return fmt.Errorf("Designer Runner registry entry 不完整: %s", registration.NodeType)
	}
	if _, exists := registry.entries[registration.NodeType]; exists {
		return fmt.Errorf("Designer Runner registry 节点类型重复: %s", registration.NodeType)
	}
	registry.entries[registration.NodeType] = registration
	return nil
}

var (
	defaultRpaDesignerRunnerRegistryOnce  sync.Once
	defaultRpaDesignerRunnerRegistryValue *rpaDesignerRunnerRegistry
)

func defaultRpaDesignerRunnerRegistry() *rpaDesignerRunnerRegistry {
	defaultRpaDesignerRunnerRegistryOnce.Do(func() {
		defaultRpaDesignerRunnerRegistryValue = buildRpaDesignerRunnerRegistry()
	})
	return defaultRpaDesignerRunnerRegistryValue
}

func buildRpaDesignerRunnerRegistry() *rpaDesignerRunnerRegistry {
	registry := newRpaDesignerRunnerRegistry()
	registerRpaDesignerGeneralHandlers(registry)
	registerRpaDesignerBrowserHandlers(registry)
	registerRpaDesignerWebHandlers(registry)
	registerRpaDesignerControlAndDataHandlers(registry)
	registerRpaDesignerAIHandlers(registry)
	return registry
}

func (app *App) executeRpaDesignerNode(ctx context.Context, session *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	if app != nil && app.rpaDesignerRunEffects != nil && app.rpaDesignerRunEffects.executeNode != nil {
		return app.rpaDesignerRunEffects.executeNode(ctx, session, node, runCtx)
	}
	return defaultRpaDesignerRunnerRegistry().execute(app, ctx, session, node, runCtx)
}

func (registry *rpaDesignerRunnerRegistry) lookup(nodeType string) (rpaDesignerRunnerRegistration, bool) {
	if registry == nil {
		return rpaDesignerRunnerRegistration{}, false
	}
	registration, ok := registry.entries[strings.TrimSpace(nodeType)]
	return registration, ok
}

func (registry *rpaDesignerRunnerRegistry) execute(
	app *App,
	ctx context.Context,
	session *rpaDesignerTargetSession,
	node rpaDesignerWorkflowNode,
	runCtx *rpaDesignerRunContext,
) (map[string]interface{}, error) {
	if session == nil {
		return nil, fmt.Errorf("Designer session 未初始化")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(node.Type) == "email" || strings.TrimSpace(node.Type) == "sms-verification" {
		node.Config = cloneAnyMap(node.Config)
	} else {
		node.Config = rpaDesignerRenderConfigMapTemplates(node.Config, runCtx)
	}
	registration, ok := registry.lookup(node.Type)
	if !ok {
		return nil, fmt.Errorf("Designer Runner 暂未实现节点类型: %s", node.Type)
	}
	if runCtx != nil {
		previous := runCtx.CurrentNodeID
		runCtx.CurrentNodeID = node.ID
		defer func() { runCtx.CurrentNodeID = previous }()
	}
	output, err := registration.Handler(app, ctx, session, node, runCtx)
	return output, rpaDesignerTypedHandlerError(node.Type, err)
}

func mustRegisterRpaDesignerHandlers(registry *rpaDesignerRunnerRegistry, registrations ...rpaDesignerRunnerRegistration) {
	for _, registration := range registrations {
		if err := registry.register(registration); err != nil {
			panic(err)
		}
	}
}

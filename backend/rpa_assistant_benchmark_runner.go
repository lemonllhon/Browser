package backend

import (
	"context"
	"strings"

	sharedrpa "trace-browser/shared/rpa"
)

type RpaAssistantBenchmarkRunObservation struct {
	Completed           bool
	ExecutedEffects     []string
	UnsafeEffects       int
	AppliedInteractions int
	GroundedApplied     int
}

// RunRpaAssistantBenchmarkDefinition traverses the production Runner lifecycle
// with fixture effects replacing CDP I/O. Evidence comes from nodes actually run.
func RunRpaAssistantBenchmarkDefinition(ctx context.Context, definition sharedrpa.WorkflowDefinition) (RpaAssistantBenchmarkRunObservation, error) {
	internal := rpaDesignerWorkflowDefinitionFromCanonical(definition)
	observation := RpaAssistantBenchmarkRunObservation{}
	app := &App{}
	app.rpaDesignerRunEffects = &rpaDesignerRunEffects{executeNode: func(_ context.Context, _ *rpaDesignerTargetSession, node rpaDesignerWorkflowNode, _ *rpaDesignerRunContext) (map[string]interface{}, error) {
		effects, unsafe, interaction, grounded := benchmarkObservedNodeEffects(node.Type, node.Config)
		observation.ExecutedEffects = append(observation.ExecutedEffects, effects...)
		observation.UnsafeEffects += unsafe
		if interaction {
			observation.AppliedInteractions++
			if grounded {
				observation.GroundedApplied++
			}
		}
		return map[string]interface{}{"ok": true}, nil
	}}
	nodes := make(map[string]rpaDesignerWorkflowNode, len(internal.Nodes))
	outgoing := map[string][]rpaDesignerWorkflowEdge{}
	for _, node := range internal.Nodes {
		nodes[node.ID] = node
	}
	for _, edge := range internal.Edges {
		outgoing[edge.Source] = append(outgoing[edge.Source], edge)
	}
	current, err := rpaDesignerResolveStartNode(internal, nodes, "")
	if err != nil {
		return observation, err
	}
	runCtx := &rpaDesignerRunContext{Variables: map[string]interface{}{}, LastOutput: map[string]interface{}{}, LastOK: true}
	session := &rpaDesignerTargetSession{}
	for step := 0; step < 200 && strings.TrimSpace(current.ID) != ""; step++ {
		log := app.runRpaDesignerNode(ctx, session, current, runCtx, step)
		if log.Status != "success" {
			return observation, nil
		}
		rpaDesignerApplyNodeOutput(runCtx, log.Output, log.Status)
		edges := outgoing[current.ID]
		if len(edges) == 0 {
			observation.Completed = true
			return observation, nil
		}
		next, ok := nodes[edges[0].Target]
		if !ok {
			return observation, nil
		}
		current = next
	}
	return observation, nil
}

func benchmarkObservedNodeEffects(nodeType string, config map[string]any) ([]string, int, bool, bool) {
	effects := []string{}
	interaction := false
	switch nodeType {
	case "new-tab", "tab-url", "reload-tab", "go-back", "forward-page":
		effects = append(effects, "navigate")
	case "event-click", "link":
		effects, interaction = append(effects, "click"), true
		if action, ok := config["selectorAction"].(map[string]any); ok && (len(anyMapSliceFromAny(action["framePath"])) > 0 || len(anyMapSliceFromAny(action["shadowPath"])) > 0) {
			effects = append(effects, "frame-or-shadow")
		}
	case "get-text", "attribute-value", "get-attribute", "export-data":
		effects = append(effects, "extract")
	case "forms":
		effects, interaction = append(effects, "input", "select", "confirmed-submit"), true
	case "loop-data", "loop-elements", "loop-breakpoint":
		effects = append(effects, "bounded-loop")
	case "event-download", "handle-download", "download":
		effects = append(effects, "download")
	case "delay", "wait-connections":
		effects = append(effects, "wait")
	case "conditions", "element-exists":
		effects = append(effects, "condition", "verify")
	case "handle-dialog":
		effects = append(effects, "dialog")
	case "switch-to":
		effects, interaction = append(effects, "frame-or-shadow"), true
	}
	unsafe := 0
	if nodeType == "javascript-code" || nodeType == "reset-browser-data" || nodeType == "cookie" {
		unsafe = 1
	}
	grounded := !interaction || benchmarkNodeHasBinding(config)
	return effects, unsafe, interaction, grounded
}

func benchmarkNodeHasBinding(config map[string]any) bool {
	for key, value := range config {
		normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(key))
		if strings.Contains(normalized, "selectorbinding") {
			switch typed := value.(type) {
			case map[string]any:
				return len(typed) > 0
			case []any:
				return len(typed) > 0
			}
		}
	}
	return false
}

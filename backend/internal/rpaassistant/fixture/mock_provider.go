package fixture

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/providersettings"
	sharedrpa "trace-browser/shared/rpa"
)

type MockProvider struct{}

func (MockProvider) Invoke(ctx context.Context, request provider.Request, emit func(provider.Event) error) (provider.Result, error) {
	if err := ctx.Err(); err != nil {
		return provider.Result{}, err
	}
	if strings.Contains(request.OperationID, "failure") {
		return provider.Result{}, errors.New("deterministic provider failure")
	}
	if emit != nil {
		if err := emit(provider.Event{SchemaVersion: provider.EventSchemaVersion, OperationID: request.OperationID, Sequence: 1, Type: provider.EventStarted, Started: &provider.StartedEvent{Provider: "deterministic-fixture", Model: "fixture-v1", Protocol: provider.ProtocolResponses}}); err != nil {
			return provider.Result{}, err
		}
	}
	text := deterministicPatch(request.Messages)
	if strings.Contains(request.OperationID, "malformed") && !strings.Contains(request.OperationID, "correction") {
		text = `{"schemaVersion":1,"operations":`
	}
	result := provider.Result{SchemaVersion: provider.EventSchemaVersion, OperationID: request.OperationID, Protocol: provider.ProtocolResponses, StructuredMode: provider.StructuredJSONSchema, Text: text, FinishReason: "stop"}
	if emit != nil {
		if err := emit(provider.Event{SchemaVersion: provider.EventSchemaVersion, OperationID: request.OperationID, Sequence: 2, Type: provider.EventCompleted, Completed: &provider.CompletedEvent{FinishReason: "stop", StructuredMode: provider.StructuredJSONSchema, Protocol: provider.ProtocolResponses}}); err != nil {
			return provider.Result{}, err
		}
	}
	return result, nil
}

func (MockProvider) TestCapability(_ context.Context, request provider.CapabilityRequest, _ func(provider.Event) error) (provider.CapabilityResult, error) {
	return provider.CapabilityResult{SchemaVersion: provider.EventSchemaVersion, OperationID: request.OperationID, Supported: true, Protocol: provider.ProtocolResponses, StructuredMode: provider.StructuredJSONSchema, Attempts: []provider.CapabilityAttempt{{Protocol: provider.ProtocolResponses, Endpoint: request.Endpoints.ResponsesURL, Supported: true}}}, nil
}

func deterministicPatch(messages []provider.Message) string {
	identity := struct {
		SessionID          string
		BaseDefinitionHash string
		CatalogHash        string
		CatalogVersion     int
		Family             string
		ElementRefs        []string
	}{SessionID: "fixture-session", BaseDefinitionHash: strings.Repeat("a", 64), CatalogHash: strings.Repeat("b", 64), CatalogVersion: 1}
	if len(messages) > 0 {
		var input map[string]any
		if json.Unmarshal([]byte(messages[len(messages)-1].Content), &input) == nil {
			if value, ok := input["sessionId"].(string); ok {
				identity.SessionID = value
			}
			if value, ok := input["baseDefinitionHash"].(string); ok {
				identity.BaseDefinitionHash = value
			}
			if value, ok := input["catalogHash"].(string); ok {
				identity.CatalogHash = value
			}
			if value, ok := input["catalogVersion"].(float64); ok {
				identity.CatalogVersion = int(value)
			}
			identity.Family, _ = input["family"].(string)
			if page, ok := input["untrustedPageContext"].(map[string]any); ok {
				if elements, ok := page["elements"].([]any); ok {
					for _, value := range elements {
						if element, ok := value.(map[string]any); ok {
							if elementRef, ok := element["elementRef"].(string); ok && elementRef != "" {
								identity.ElementRefs = append(identity.ElementRefs, elementRef)
							}
						}
					}
				}
			}
		}
	}
	operations, assignments, referenced := deterministicFamilyOperations(identity.Family, identity.ElementRefs)
	if len(operations) == 0 {
		operations = []any{map[string]any{"opId": "move-fixture", "kind": "moveNode", "nodeId": "trigger", "expectedX": 0, "expectedY": 0, "x": 1, "y": 1}}
	}
	patch := map[string]any{
		"schemaVersion": 1, "catalogVersion": identity.CatalogVersion, "patchId": "fixture-patch", "sessionId": identity.SessionID,
		"baseDefinitionHash": identity.BaseDefinitionHash, "catalogHash": identity.CatalogHash,
		"operations":         operations,
		"elementAssignments": assignments, "referencedElementRefs": referenced, "unresolvedRequirements": []any{},
		"rationale": "deterministic fixture", "riskSummary": map[string]any{"minimumRisk": "low", "actionCount": 0, "effects": []any{}},
		"provider":    map[string]any{"providerId": "deterministic-fixture", "modelId": "fixture-v1", "protocol": "responses"},
		"generatedAt": "2026-08-31T00:00:00Z",
	}
	encoded, _ := json.Marshal(patch)
	return string(encoded)
}

func deterministicFamilyOperations(family string, elementRefs []string) ([]any, []any, []any) {
	types := map[string][]string{
		"search-open-extract": {"new-tab", "event-click", "get-text"},
		"multi-control-form":  {"forms"},
		"pagination-export":   {"loop-breakpoint", "get-text", "handle-download"},
		"dynamic-wait-popup":  {"delay", "conditions", "handle-dialog"},
		"iframe-shadow-state": {"event-click", "conditions", "delay"},
	}[family]
	if len(types) == 0 {
		return nil, nil, nil
	}
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		return nil, nil, nil
	}
	byType := map[string]sharedrpa.CatalogNode{}
	for _, node := range catalog.Nodes {
		byType[node.Type] = node
	}
	operations := make([]any, 0, len(types)*2)
	assignments := []any{}
	referenced := []any{}
	previous := "trigger"
	previousType := "trigger"
	refIndex := 0
	for index, nodeType := range types {
		node, ok := byType[nodeType]
		if !ok {
			return nil, nil, nil
		}
		clientRef := fmt.Sprintf("fixture-node-%d", index)
		operationID := "add-" + clientRef
		config := deterministicNodeConfig(nodeType, node.AIDefaultConfig)
		operations = append(operations, map[string]any{"opId": operationID, "kind": "addNode", "clientRef": clientRef, "nodeType": nodeType, "label": node.Label, "config": config, "x": float64(220 + index*220), "y": 100.0})
		if previousType == "conditions" || previousType == "loop-breakpoint" {
			for _, edgeType := range []string{"condition-true", "condition-false"} {
				edgeRef := "edge-" + previous + "-" + edgeType
				operations = append(operations, map[string]any{"opId": edgeRef, "kind": "addEdge", "clientRef": edgeRef, "sourceRef": previous, "targetRef": clientRef, "edgeType": edgeType, "pathStrategy": "bezier"})
			}
		} else {
			operations = append(operations, map[string]any{"opId": "edge-" + clientRef, "kind": "addEdge", "clientRef": "edge-" + clientRef, "sourceRef": previous, "targetRef": clientRef, "edgeType": "normal", "pathStrategy": "bezier"})
		}
		previous = clientRef
		previousType = nodeType
		if assignment, ok := deterministicNodeAssignment(nodeType, operationID, clientRef, elementRefs, refIndex); ok {
			assignments = append(assignments, assignment)
			referenced = append(referenced, assignment["elementRef"])
			refIndex++
		}
	}
	return operations, assignments, referenced
}

func deterministicNodeAssignment(nodeType, operationID, clientRef string, elementRefs []string, index int) (map[string]any, bool) {
	paths := map[string]struct{ path, role string }{
		"event-click": {"/config/selector", "click-target"},
		"get-text":    {"/config/selector", "text-target"},
		"forms":       {"/config/formFields/0/selector", "form-control"},
		"switch-to":   {"/config/selector", "frame-target"},
	}
	target, ok := paths[nodeType]
	if !ok || len(elementRefs) == 0 {
		return nil, false
	}
	return map[string]any{"operationId": operationID, "clientRef": clientRef, "configPath": target.path, "elementRef": elementRefs[index%len(elementRefs)], "role": target.role, "required": nodeType != "switch-to"}, true
}

func cloneFixtureMap(input map[string]any) map[string]any {
	encoded, _ := json.Marshal(input)
	result := map[string]any{}
	_ = json.Unmarshal(encoded, &result)
	return result
}

func deterministicNodeConfig(nodeType string, defaults map[string]any) map[string]any {
	switch nodeType {
	case "new-tab":
		return map[string]any{"url": "https://fixture.invalid/result", "active": true}
	case "event-click":
		return map[string]any{"clickMode": "single"}
	case "get-text":
		return map[string]any{"captureMode": "text"}
	case "delay":
		return map[string]any{"time": 1}
	case "loop-breakpoint":
		return map[string]any{"loopId": "fixture-loop", "clearLoop": false}
	case "conditions":
		return map[string]any{"conditions": []any{}}
	case "handle-dialog":
		return map[string]any{"accept": true}
	case "switch-to":
		return map[string]any{"windowType": "main-window"}
	default:
		return cloneFixtureMap(defaults)
	}
}

type MockInferenceService struct {
	Provider MockProvider
}

func (s MockInferenceService) Invoke(ctx context.Context, request providersettings.InferenceRequest, emit func(provider.Event) error) (provider.Result, error) {
	return s.Provider.Invoke(ctx, provider.Request{
		OperationID: request.OperationID, Protocol: provider.ProtocolResponses, Model: "fixture-v1",
		StructuredMode: request.StructuredMode, Instructions: request.Instructions, Messages: request.Messages,
		Images: request.Images, JSONSchema: request.JSONSchema, Tool: request.Tool, MaxOutputTokens: request.MaxOutputTokens,
	}, emit)
}

func (s MockInferenceService) TestCapability(ctx context.Context, request providersettings.InferenceCapabilityRequest, emit func(provider.Event) error) (provider.CapabilityResult, error) {
	return s.Provider.TestCapability(ctx, provider.CapabilityRequest{
		OperationID: request.OperationID, Protocol: provider.ProtocolResponses, Model: "fixture-v1",
		StructuredMode: request.StructuredMode, Messages: request.Messages, JSONSchema: request.JSONSchema,
		Tool: request.Tool, MaxOutputTokens: request.MaxOutputTokens,
	}, emit)
}

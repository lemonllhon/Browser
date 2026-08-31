package validator

import (
	"encoding/json"
	"strings"
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

func TestValidateLimits(t *testing.T) {
	definition := sharedrpa.WorkflowDefinition{
		SchemaVersion: 1,
		Nodes:         []sharedrpa.WorkflowNode{{ID: "trigger-1", Type: "trigger", Label: "Trigger", Config: map[string]any{}}},
		Edges:         []sharedrpa.WorkflowEdge{}, Variables: map[string]string{}, Settings: map[string]string{},
	}
	definitionJSON, err := json.Marshal(definition)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseDefinitionJSON(definitionJSON, DefaultLimits()); err != nil {
		t.Fatalf("valid definition rejected: %v", err)
	}

	validPatch := patchJSON(t, []map[string]any{addNodeOperation("node-1")}, "valid")
	if _, err := ParsePatchJSON(validPatch, DefaultLimits()); err != nil {
		t.Fatalf("valid patch rejected: %v", err)
	}

	tests := []struct {
		name   string
		limits Limits
		patch  []byte
		match  string
	}{
		{
			name: "bytes", limits: withLimits(func(limits *Limits) { limits.MaxPatchBytes = len(validPatch) - 1 }),
			patch: validPatch, match: "exceeds",
		},
		{
			name: "operations", limits: withLimits(func(limits *Limits) { limits.MaxOperations = 1 }),
			patch: patchJSON(t, []map[string]any{addNodeOperation("node-1"), addNodeOperation("node-2")}, "valid"), match: "operations",
		},
		{
			name: "added nodes", limits: withLimits(func(limits *Limits) { limits.MaxAddedNodes = 1 }),
			patch: patchJSON(t, []map[string]any{addNodeOperation("node-1"), addNodeOperation("node-2")}, "valid"), match: "adds 2 nodes",
		},
		{
			name: "added edges", limits: withLimits(func(limits *Limits) { limits.MaxAddedEdges = 1 }),
			patch: patchJSON(t, []map[string]any{addEdgeOperation("edge-1"), addEdgeOperation("edge-2")}, "valid"), match: "adds 2 edges",
		},
		{
			name: "string", limits: withLimits(func(limits *Limits) { limits.MaxGeneratedStringBytes = 32 }),
			patch: patchJSON(t, []map[string]any{addNodeOperation("node-1")}, strings.Repeat("x", 64)), match: "string exceeds",
		},
		{
			name: "depth", limits: withLimits(func(limits *Limits) { limits.Definition.MaxDepth = 2 }),
			patch: validPatch, match: "depth exceeds",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ParsePatchJSON(test.patch, test.limits)
			if err == nil || !strings.Contains(err.Error(), test.match) {
				t.Fatalf("error = %v; want substring %q", err, test.match)
			}
		})
	}
}

func withLimits(update func(*Limits)) Limits {
	limits := DefaultLimits()
	update(&limits)
	return limits
}

func patchJSON(t *testing.T, operations []map[string]any, rationale string) []byte {
	t.Helper()
	hash := strings.Repeat("0", 64)
	value := map[string]any{
		"schemaVersion": 1, "catalogVersion": 1, "patchId": "patch-1", "sessionId": "session-1",
		"baseDefinitionHash": hash, "catalogHash": hash, "operations": operations,
		"elementAssignments": []any{}, "referencedElementRefs": []any{}, "unresolvedRequirements": []any{},
		"rationale": rationale, "riskSummary": map[string]any{"minimumRisk": "low", "actionCount": 0, "effects": []any{}},
		"provider":    map[string]any{"providerId": "provider-1", "modelId": "model-1", "protocol": "responses"},
		"generatedAt": "2026-08-30T00:00:00Z",
	}
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func addNodeOperation(ref string) map[string]any {
	return map[string]any{"opId": ref, "kind": "addNode", "clientRef": ref, "nodeType": "delay", "label": "Delay", "config": map[string]any{"time": 1}, "x": 0, "y": 0}
}

func addEdgeOperation(ref string) map[string]any {
	return map[string]any{"opId": ref, "kind": "addEdge", "clientRef": ref, "sourceRef": "source", "targetRef": "target", "edgeType": "normal"}
}

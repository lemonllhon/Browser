package backend

import (
	"encoding/json"
	"reflect"
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

func TestRpaDesignerWorkflowAdapter(t *testing.T) {
	canonical := sharedrpa.WorkflowDefinition{
		SchemaVersion: 1,
		Nodes: []sharedrpa.WorkflowNode{{
			ID: "node-1", Type: "delay", Label: "Delay", X: 120.5, Y: 240.25,
			Config: map[string]any{"time": float64(1000), "nested": map[string]any{"enabled": true}},
		}},
		Edges: []sharedrpa.WorkflowEdge{{
			ID: "edge-1", Source: "node-1", Target: "node-2", Label: "Next",
			Condition: "ok", EdgeType: "normal", PathStrategy: "bezier", Description: "Continue",
		}},
		Variables: map[string]string{"input": "value"},
		Settings:  map[string]string{"template": "test"},
	}

	runtime := rpaDesignerWorkflowDefinitionFromCanonical(canonical)
	converted := rpaDesignerWorkflowDefinitionToCanonical(runtime)
	if !reflect.DeepEqual(converted, canonical) {
		t.Fatalf("adapter round trip mismatch\n got: %#v\nwant: %#v", converted, canonical)
	}

	runtime.Nodes[0].Config["time"] = float64(2000)
	runtime.Nodes[0].Config["nested"].(map[string]any)["enabled"] = false
	runtime.Variables["input"] = "changed"
	if canonical.Nodes[0].Config["time"] != float64(1000) || canonical.Nodes[0].Config["nested"].(map[string]any)["enabled"] != true || canonical.Variables["input"] != "value" {
		t.Fatal("adapter shares mutable canonical state")
	}
	converted.Nodes[0].Config["nested"].(map[string]any)["enabled"] = "converted"
	converted.Settings["template"] = "changed"
	if runtime.Nodes[0].Config["nested"].(map[string]any)["enabled"] != false || runtime.Settings["template"] != "test" {
		t.Fatal("adapter shares mutable runtime state")
	}
}

func TestRpaDesignerDefinitionRoundTrip(t *testing.T) {
	raw := `{
  "schemaVersion": 1,
  "nodes": [{"id":" node-1 ","type":"delay","label":" Delay ","x":123.5,"y":456.25,"config":{"time":1000}}],
  "edges": [{"id":"edge-1","source":"node-1","target":"node-2","label":"Next","condition":"ok","edgeType":"normal","pathStrategy":"bezier","description":"Continue"}],
  "variables": {"input":"value"},
  "settings": {"template":"test"}
}`
	runtime, err := parseRpaDesignerWorkflowDefinition(raw)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.Nodes[0].ID != "node-1" || runtime.Nodes[0].Type != "delay" || runtime.Nodes[0].Label != "Delay" {
		t.Fatalf("node normalization changed: %+v", runtime.Nodes[0])
	}
	if runtime.Nodes[0].X != 123.5 || runtime.Nodes[0].Y != 456.25 {
		t.Fatalf("layout was lost: %+v", runtime.Nodes[0])
	}
	encoded, err := json.Marshal(rpaDesignerWorkflowDefinitionToCanonical(runtime))
	if err != nil {
		t.Fatal(err)
	}
	var roundTrip sharedrpa.WorkflowDefinition
	if err := json.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatal(err)
	}
	if roundTrip.Nodes[0].X != 123.5 || roundTrip.Edges[0].Description != "Continue" || roundTrip.Variables["input"] != "value" {
		t.Fatalf("definition round trip mismatch: %+v", roundTrip)
	}
	if _, err := parseRpaDesignerWorkflowDefinition("  "); err == nil {
		t.Fatal("empty legacy definition was accepted")
	}
	legacy := `{"schemaVersion":1,"nodes":[{"id":"node","type":" delay ","config":{}}],"edges":[],"legacyUnknown":true}`
	if _, err := parseRpaDesignerWorkflowDefinition(legacy); err == nil {
		t.Fatal("legacy definition bypassed the explicit migration boundary")
	}
	if _, err := sharedrpa.ParseLegacyDefinitionJSON([]byte(legacy), sharedrpa.DefaultLimits()); err != nil {
		t.Fatalf("explicit legacy reader rejected a migratable draft: %v", err)
	}
}

package grounding

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

func deferredBindingDefinition(source string) sharedrpa.WorkflowDefinition {
	return sharedrpa.WorkflowDefinition{SchemaVersion: 1, Nodes: []sharedrpa.WorkflowNode{{
		ID: "click", Type: "event-click", Config: map[string]any{
			"selector": "#continue", "findBy": "cssSelector",
			"selectorBindings": map[string]any{"/config/selector": map[string]any{
				"schemaVersion": SchemaVersion, "matchingVersion": MatchingVersion, "source": source,
				"pagePattern": "https://example.test/next-page",
				"selected":    map[string]any{"kind": "cssSelector", "selector": "#continue"},
			}},
		},
	}}}
}

func TestVerifyBindingsDefersDOMValidationOnlyWhenRequested(t *testing.T) {
	for _, source := range []string{"user-pick", "ai-element-ref"} {
		t.Run(source, func(t *testing.T) {
			definition := deferredBindingDefinition(source)
			before, _ := json.Marshal(definition)
			// Deferred validation must work without collecting an old page at all.
			service := NewService(nil)
			t.Cleanup(service.Shutdown)
			req := VerifyBindingsRequest{ProfileID: "profile-1", TargetID: "target-1", Definition: definition, DeferDOMValidation: true}
			verification, err := service.VerifyBindings(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			if !verification.Fresh || verification.MaterialChange || verification.DOMSignature != "" || verification.CheckedBindingCount != 1 || len(verification.Results) != 1 || verification.Results[0].Status != "deferred" || verification.Results[0].Score != 0 {
				t.Fatalf("deferred binding was treated as a live DOM match: %+v", verification)
			}
			after, _ := json.Marshal(definition)
			if string(before) != string(after) {
				t.Fatal("deferred validation changed the stored binding")
			}

			liveService := NewService(&queuedCollector{pages: []CollectedPage{samplePage("Old page", "#other")}})
			t.Cleanup(liveService.Shutdown)
			req.DeferDOMValidation = false
			verification, err = liveService.VerifyBindings(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			if verification.Fresh || !verification.MaterialChange || len(verification.Results) != 1 || verification.Results[0].Reason != "page_pattern_mismatch" {
				t.Fatalf("default verification allowed a binding from a different page: %+v", verification)
			}
		})
	}
}

func TestDeferredBindingsRejectInvalidContracts(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		change       func(map[string]any, map[string]any)
	}{
		{"schema-version", "binding_contract", func(_ map[string]any, binding map[string]any) { binding["schemaVersion"] = -1 }},
		{"matching-version", "binding_contract", func(_ map[string]any, binding map[string]any) { binding["matchingVersion"] = -1 }},
		{"malformed", "binding_contract", func(_ map[string]any, binding map[string]any) { binding["selected"] = "invalid" }},
		{"native-selector", "native_selector_mismatch", func(config map[string]any, _ map[string]any) { config["selector"] = "#edited" }},
		{"selector-kind", "native_selector_mismatch", func(config map[string]any, _ map[string]any) { config["findBy"] = "xpath" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			definition := deferredBindingDefinition("user-pick")
			config := definition.Nodes[0].Config
			binding := config["selectorBindings"].(map[string]any)["/config/selector"].(map[string]any)
			tc.change(config, binding)
			service := NewService(nil)
			t.Cleanup(service.Shutdown)
			verification, err := service.VerifyBindings(context.Background(), VerifyBindingsRequest{
				ProfileID: "profile-1", TargetID: "target-1", Definition: definition, DeferDOMValidation: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if verification.Fresh || !verification.MaterialChange || verification.CheckedBindingCount != 1 || len(verification.Results) != 1 || verification.Results[0].Status != "invalid" || verification.Results[0].Reason != tc.reason {
				t.Fatalf("invalid binding contract was accepted: %+v", verification)
			}
		})
	}
}

func TestDeferredBindingVerificationHonorsCancellation(t *testing.T) {
	service := NewService(nil)
	t.Cleanup(service.Shutdown)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := service.VerifyBindings(ctx, VerifyBindingsRequest{
		ProfileID: "profile-1", Definition: deferredBindingDefinition("user-pick"), DeferDOMValidation: true,
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled verification error = %v", err)
	}
}

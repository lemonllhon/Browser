package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"trace-browser/backend/internal/rpaassistant/grounding"
	"trace-browser/backend/internal/transport/protoipc"
)

type rpaAssistantIPCCollector struct {
	calls int
}

func (collector *rpaAssistantIPCCollector) Collect(context.Context, grounding.CaptureRequest) (grounding.CollectedPage, error) {
	collector.calls++
	return grounding.CollectedPage{
		ProfileID: "profile-1", TargetID: "target-1", URL: "https://example.test/products/42?token=query-canary", Title: "Products",
		Elements: []grounding.CollectedElement{{
			Tag: "button", Role: "button", Name: "Buy private.user@example.test",
			Attributes: map[string]string{"data-testid": "buy"}, State: map[string]any{}, CoarsePath: "main > button",
			SelectorCandidates: []grounding.SelectorCandidate{{Kind: "cssSelector", Selector: `[data-testid='buy']`, Score: 1, Stability: "high", MatchCount: 1}},
			FramePath:          []grounding.PathSegment{}, ShadowPath: []grounding.PathSegment{}, SelectorAction: map[string]any{"actionHint": "click"},
		}},
	}, nil
}

func TestRpaAssistantPageContextSummaryHandlers(t *testing.T) {
	collector := &rpaAssistantIPCCollector{}
	service := grounding.NewService(collector)
	app := &App{rpaAssistant: &rpaAssistantRuntime{grounding: service}}
	payload, rpcErr := app.handleProtoRpaAssistantPageContextCapture(context.Background(), protoipc.Envelope{Payload: protoipc.EncodeRpaAssistantPageContextCaptureRequest(protoipc.RpaAssistantPageContextCaptureRequest{ProfileID: "profile-1", TargetID: "target-1"})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	summary, err := protoipc.DecodeRpaAssistantPageContextSummary(payload)
	if err != nil || summary.SnapshotID == "" || summary.ElementCount != 1 || summary.RedactedCount == 0 {
		t.Fatalf("capture summary = %#v, %v", summary, err)
	}
	for _, forbidden := range []string{"private.user@example.test", "elementRef", "selectorCandidates", "query-canary"} {
		if bytes.Contains(payload, []byte(forbidden)) {
			t.Fatalf("summary leaked %q", forbidden)
		}
	}
	refreshPayload, rpcErr := app.handleProtoRpaAssistantPageContextRefresh(context.Background(), protoipc.Envelope{Payload: protoipc.EncodeRpaAssistantPageContextSnapshotRequest(protoipc.RpaAssistantPageContextSnapshotRequest{SnapshotID: summary.SnapshotID})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	refreshed, err := protoipc.DecodeRpaAssistantPageContextSummary(refreshPayload)
	if err != nil || refreshed.SnapshotID == summary.SnapshotID || collector.calls != 2 {
		t.Fatalf("refresh summary = %#v, calls=%d, err=%v", refreshed, collector.calls, err)
	}
	cancelPayload, rpcErr := app.handleProtoRpaAssistantPageContextCancel(context.Background(), protoipc.Envelope{Payload: protoipc.EncodeRpaAssistantPageContextSnapshotRequest(protoipc.RpaAssistantPageContextSnapshotRequest{SnapshotID: refreshed.SnapshotID})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	cancelled, err := protoipc.DecodeRpaAssistantPageContextCancelResponse(cancelPayload)
	if err != nil || !cancelled.Cancelled {
		t.Fatalf("cancel response = %#v, %v", cancelled, err)
	}
}

func TestRpaAssistantUserPickTokenSelectorBindingSaveExport(t *testing.T) {
	collector := &rpaAssistantIPCCollector{}
	service := grounding.NewService(collector)
	app := &App{rpaAssistant: &rpaAssistantRuntime{grounding: service}}
	token, err := service.RegisterUserPick(context.Background(), grounding.UserPickObservation{
		ProfileID: "profile-1", TargetID: "target-1", PageURL: "https://example.test/products/42?token=query-canary",
		Target:     grounding.AssignmentTarget{OperationID: "op-1", NodeID: "click-1", NodeType: "event-click", Config: map[string]any{"selector": ".legacy", "findBy": "cssSelector", "inputValue": "private-input-canary"}},
		Assignment: grounding.ElementAssignment{OperationID: "op-1", NodeID: "click-1", ConfigPath: "/config/selector", BindingRole: "click-target", Required: true},
		Element: grounding.CollectedElement{
			Tag: "button", Role: "button", Name: "Buy private.user@example.test", Attributes: map[string]string{"data-testid": "buy"},
			SelectorCandidates: []grounding.SelectorCandidate{{Kind: "cssSelector", Selector: `[data-testid='buy']`, Score: 1, Stability: "high", MatchCount: 1}},
			FramePath:          []grounding.PathSegment{}, ShadowPath: []grounding.PathSegment{}, CoarsePath: "main > button", SelectorAction: map[string]any{"actionHint": "click"},
		},
	})
	if err != nil || len(token.CandidateIDs) != 1 {
		t.Fatalf("register token = %#v, %v", token, err)
	}
	payload, rpcErr := app.handleProtoRpaAssistantUserPickConsume(context.Background(), protoipc.Envelope{Payload: protoipc.EncodeRpaAssistantUserPickConsumeRequest(protoipc.RpaAssistantUserPickConsumeRequest{Token: token.Token, CandidateID: token.CandidateIDs[0]})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	patch, err := protoipc.DecodeRpaAssistantResolvedSelectorPatch(payload)
	if err != nil || patch.ConfigPath != "/config/selector" {
		t.Fatalf("resolved patch = %#v, %v", patch, err)
	}
	if bytes.Contains(payload, []byte("private-input-canary")) {
		t.Fatal("user pick response exposed backend assignment target config")
	}
	definitionJSON := `{"schemaVersion":1,"nodes":[{"id":"click-1","type":"event-click","label":"Click","x":0,"y":0,"config":` + patch.NativeConfigJSON + `}],"edges":[],"variables":{},"settings":{}}`
	reopened, err := parseRpaDesignerWorkflowDefinition(definitionJSON)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := json.Marshal(reopened)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{token.Token, "private.user@example.test", "query-canary", "elementRef", "boundingRect"} {
		if strings.Contains(string(exported), forbidden) {
			t.Fatalf("saved/exported binding leaked %q: %s", forbidden, exported)
		}
	}
	if !strings.Contains(string(exported), `"source":"user-pick"`) || !strings.Contains(string(exported), `"selector":"[data-testid='buy']"`) {
		t.Fatalf("saved/exported binding missing native data: %s", exported)
	}
	_, secondErr := service.ConsumeUserPick(context.Background(), grounding.ConsumeUserPickRequest{Token: token.Token})
	if !grounding.IsErrorCode(secondErr, grounding.CodeUserPickConsumed) {
		t.Fatalf("second consume = %v", secondErr)
	}
}

func TestRpaDesignerLegacySelectorCompatibility(t *testing.T) {
	raw := `{"schemaVersion":1,"nodes":[{"id":"legacy","type":"event-click","label":"Legacy","x":0,"y":0,"config":{"selector":"#legacy","findBy":"cssSelector","lastSelectorPick":{"text":"legacy-readable","pageUrl":"https://legacy.test/?q=1","boundingRect":{"x":1}}}}],"edges":[],"variables":{},"settings":{}}`
	definition, err := parseRpaDesignerWorkflowDefinition(raw)
	if err != nil {
		t.Fatal(err)
	}
	if definition.Nodes[0].Config["lastSelectorPick"] == nil || definition.Nodes[0].Config["selector"] != "#legacy" {
		t.Fatalf("legacy metadata read changed: %#v", definition.Nodes[0].Config)
	}
}

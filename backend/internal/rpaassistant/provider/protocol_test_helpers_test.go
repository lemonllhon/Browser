package provider

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

var testObjectSchema = []byte(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}`)

func testRequest(endpoint string, protocol Protocol, mode StructuredMode) Request {
	request := Request{
		OperationID:     "provider-op-1",
		Endpoint:        endpoint,
		Protocol:        protocol,
		Model:           "test-model",
		StructuredMode:  mode,
		Messages:        []Message{{Role: RoleUser, Content: "Return one result."}},
		MaxOutputTokens: 128,
		APIKey:          []byte("secret-key"),
	}
	switch mode {
	case StructuredJSONSchema:
		request.JSONSchema = &JSONSchemaDefinition{Name: "result", Schema: testObjectSchema}
	case StructuredFunctionTool:
		request.Tool = &FunctionTool{Name: "submit_patch", Parameters: testObjectSchema}
	}
	return request
}

func invokeForTest(t *testing.T, request Request) (Result, []Event, error) {
	t.Helper()
	events := make([]Event, 0, 8)
	result, err := NewAdapter(HTTPConfig{}).Invoke(context.Background(), request, func(event Event) error {
		events = append(events, event)
		return nil
	})
	return result, events, err
}

func writeSSE(t *testing.T, writer http.ResponseWriter, eventType, data string) {
	t.Helper()
	writer.Header().Set("Content-Type", "text/event-stream")
	if eventType != "" {
		if _, err := fmt.Fprintf(writer, "event: %s\n", eventType); err != nil {
			return
		}
	}
	if _, err := fmt.Fprintf(writer, "data: %s\n\n", data); err != nil {
		return
	}
	if flusher, ok := writer.(http.Flusher); ok {
		flusher.Flush()
	}
}

func assertNormalizedEvents(t *testing.T, operationID string, events []Event) {
	t.Helper()
	if len(events) < 2 || events[0].Type != EventStarted {
		t.Fatalf("events = %#v", events)
	}
	terminals := 0
	for index, event := range events {
		if event.SchemaVersion != EventSchemaVersion || event.OperationID != operationID || event.Sequence != uint64(index+1) {
			t.Fatalf("event[%d] = %#v", index, event)
		}
		switch event.Type {
		case EventCompleted, EventFailed, EventCancelled:
			terminals++
			if index != len(events)-1 {
				t.Fatalf("terminal event at %d of %d", index, len(events))
			}
		}
	}
	if terminals != 1 {
		t.Fatalf("terminal count = %d; events=%#v", terminals, events)
	}
}

func int64Pointer(value int64) *int64 {
	return &value
}

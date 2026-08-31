package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestResponsesJSONSchema(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/v1/responses" {
			t.Errorf("request = %s %s", request.Method, request.URL.Path)
		}
		if got := request.Header.Get("Authorization"); got != "Bearer secret-key" {
			t.Errorf("Authorization = %q", got)
		}
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Error(err)
			return
		}
		if strings.Contains(string(body), "secret-key") {
			t.Error("request body contains API key")
		}
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Error(err)
			return
		}
		text, _ := payload["text"].(map[string]any)
		format, _ := text["format"].(map[string]any)
		if payload["stream"] != true || payload["store"] != false || format["type"] != "json_schema" || format["name"] != "result" || format["strict"] != true {
			t.Errorf("payload = %#v", payload)
		}
		if _, exists := payload["tools"]; exists {
			t.Error("JSON Schema request contains tools")
		}

		writeSSE(t, writer, "response.created", `{"type":"response.created","response":{"status":"in_progress"}}`)
		writeSSE(t, writer, "response.output_text.delta", `{"type":"response.output_text.delta","item_id":"msg_1","output_index":0,"content_index":0,"delta":"{\"ok\":"}`)
		writeSSE(t, writer, "response.output_text.delta", `{"type":"response.output_text.delta","item_id":"msg_1","output_index":0,"content_index":0,"delta":"true}"}`)
		writeSSE(t, writer, "response.completed", `{"type":"response.completed","response":{"status":"completed","output":[{"type":"message","id":"msg_1","content":[{"type":"output_text","text":"{\"ok\":true}"}]}],"usage":{"input_tokens":7,"output_tokens":3,"total_tokens":10}}}`)
	}))
	defer server.Close()

	request := testRequest(server.URL+"/v1/responses", ProtocolResponses, StructuredJSONSchema)
	result, events, err := invokeForTest(t, request)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if result.Text != `{"ok":true}` || result.Protocol != ProtocolResponses || result.ToolCall != nil || result.FinishReason != "completed" {
		t.Fatalf("result = %#v", result)
	}
	if result.Usage == nil || !reflect.DeepEqual(result.Usage, &Usage{InputTokens: int64Pointer(7), OutputTokens: int64Pointer(3), TotalTokens: int64Pointer(10)}) {
		t.Fatalf("usage = %#v", result.Usage)
	}
	assertNormalizedEvents(t, request.OperationID, events)
	wantTypes := []EventType{EventStarted, EventTextDelta, EventTextDelta, EventUsage, EventCompleted}
	gotTypes := make([]EventType, len(events))
	for index := range events {
		gotTypes[index] = events[index].Type
	}
	if !reflect.DeepEqual(gotTypes, wantTypes) {
		t.Fatalf("event types = %q", gotTypes)
	}

	t.Run("completion-only output maps to delta", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writeSSE(t, writer, "response.completed", `{"type":"response.completed","response":{"status":"completed","output":[{"type":"message","id":"msg_1","content":[{"type":"output_text","text":"{\"ok\":true}"}]}]}}`)
		}))
		defer server.Close()

		request := testRequest(server.URL+"/responses", ProtocolResponses, StructuredJSONSchema)
		result, events, err := invokeForTest(t, request)
		if err != nil || result.Text != `{"ok":true}` {
			t.Fatalf("result=%#v err=%v", result, err)
		}
		if len(events) != 3 || events[1].Type != EventTextDelta || events[1].TextDelta.Delta != `{"ok":true}` {
			t.Fatalf("events = %#v", events)
		}
		assertNormalizedEvents(t, request.OperationID, events)
	})

	t.Run("reasoning item may precede final text output", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writeSSE(t, writer, "response.output_text.delta", `{"type":"response.output_text.delta","item_id":"msg_1","output_index":1,"content_index":0,"delta":"{\"ok\":true}"}`)
			writeSSE(t, writer, "response.completed", `{"type":"response.completed","response":{"status":"completed","output":[{"type":"reasoning","id":"reasoning_1"},{"type":"message","id":"msg_1","content":[{"type":"output_text","text":"{\"ok\":true}"}]}]}}`)
		}))
		defer server.Close()

		request := testRequest(server.URL+"/responses", ProtocolResponses, StructuredJSONSchema)
		result, _, err := invokeForTest(t, request)
		if err != nil || result.Text != `{"ok":true}` {
			t.Fatalf("result=%#v err=%v", result, err)
		}
	})
}

func TestResponsesToolCall(t *testing.T) {
	t.Run("single tool", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			body, err := io.ReadAll(request.Body)
			if err != nil {
				t.Error(err)
				return
			}
			var payload map[string]any
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Error(err)
				return
			}
			tools, _ := payload["tools"].([]any)
			if len(tools) != 1 || payload["parallel_tool_calls"] != false {
				t.Errorf("payload = %#v", payload)
			}
			writeSSE(t, writer, "response.function_call_arguments.delta", `{"type":"response.function_call_arguments.delta","item_id":"item_1","call_id":"call_1","name":"submit_patch","output_index":0,"delta":"{\"ok\":"}`)
			writeSSE(t, writer, "response.function_call_arguments.delta", `{"type":"response.function_call_arguments.delta","item_id":"item_1","call_id":"call_1","output_index":0,"delta":"true}"}`)
			writeSSE(t, writer, "response.function_call_arguments.done", `{"type":"response.function_call_arguments.done","item_id":"item_1","call_id":"call_1","name":"submit_patch","arguments":"{\"ok\":true}"}`)
			writeSSE(t, writer, "response.completed", `{"type":"response.completed","response":{"status":"completed","output":[{"type":"function_call","id":"item_1","call_id":"call_1","name":"submit_patch","arguments":"{\"ok\":true}"}]}}`)
		}))
		defer server.Close()

		request := testRequest(server.URL+"/responses", ProtocolResponses, StructuredFunctionTool)
		result, events, err := invokeForTest(t, request)
		if err != nil {
			t.Fatalf("Invoke: %v", err)
		}
		if result.ToolCall == nil || result.ToolCall.ID != "call_1" || result.ToolCall.Name != "submit_patch" || string(result.ToolCall.Arguments) != `{"ok":true}` {
			t.Fatalf("tool call = %#v", result.ToolCall)
		}
		if events[len(events)-2].Type != EventToolArgumentsDelta || events[len(events)-1].Type != EventCompleted {
			t.Fatalf("events = %#v", events)
		}
		assertNormalizedEvents(t, request.OperationID, events)
	})

	t.Run("invalid arguments", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writeSSE(t, writer, "response.function_call_arguments.delta", `{"type":"response.function_call_arguments.delta","item_id":"item_1","call_id":"call_1","name":"submit_patch","output_index":0,"delta":"not-json"}`)
			writeSSE(t, writer, "response.completed", `{"type":"response.completed","response":{"status":"completed","output":[{"type":"function_call","id":"item_1","call_id":"call_1","name":"submit_patch","arguments":"not-json"}]}}`)
		}))
		defer server.Close()

		request := testRequest(server.URL+"/responses", ProtocolResponses, StructuredFunctionTool)
		_, events, err := invokeForTest(t, request)
		if CodeOf(err) != ErrorInvalidToolArguments {
			t.Fatalf("code = %q; err=%v", CodeOf(err), err)
		}
		assertNormalizedEvents(t, request.OperationID, events)
		if events[len(events)-1].Type != EventFailed {
			t.Fatalf("events = %#v", events)
		}
	})

	t.Run("done-only arguments map to delta", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writeSSE(t, writer, "response.function_call_arguments.done", `{"type":"response.function_call_arguments.done","item_id":"item_1","call_id":"call_1","name":"submit_patch","arguments":"{\"ok\":true}"}`)
			writeSSE(t, writer, "response.completed", `{"type":"response.completed","response":{"status":"completed","output":[{"type":"function_call","id":"item_1","call_id":"call_1","name":"submit_patch","arguments":"{\"ok\":true}"}]}}`)
		}))
		defer server.Close()

		request := testRequest(server.URL+"/responses", ProtocolResponses, StructuredFunctionTool)
		result, events, err := invokeForTest(t, request)
		if err != nil || result.ToolCall == nil {
			t.Fatalf("result=%#v err=%v", result, err)
		}
		if len(events) != 3 || events[1].Type != EventToolArgumentsDelta || events[1].ToolArgumentsDelta.Delta != `{"ok":true}` {
			t.Fatalf("events = %#v", events)
		}
		assertNormalizedEvents(t, request.OperationID, events)
	})
}

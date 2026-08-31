package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChatCompletions(t *testing.T) {
	t.Run("JSON Schema and final usage", func(t *testing.T) {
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
			responseFormat, _ := payload["response_format"].(map[string]any)
			if responseFormat["type"] != "json_schema" || payload["stream"] != true {
				t.Errorf("payload = %#v", payload)
			}
			writeSSE(t, writer, "", `{"choices":[{"index":0,"delta":{"content":"{\"ok\":"},"finish_reason":null}]}`)
			writeSSE(t, writer, "", `{"choices":[{"index":0,"delta":{"content":"true}"},"finish_reason":null}]}`)
			writeSSE(t, writer, "", `{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`)
			writeSSE(t, writer, "", `{"choices":[],"usage":{"prompt_tokens":5,"completion_tokens":3,"total_tokens":8}}`)
			writeSSE(t, writer, "", `[DONE]`)
		}))
		defer server.Close()

		request := testRequest(server.URL+"/v1/chat/completions", ProtocolChatCompletions, StructuredJSONSchema)
		result, events, err := invokeForTest(t, request)
		if err != nil {
			t.Fatalf("Invoke: %v", err)
		}
		if result.Text != `{"ok":true}` || result.Usage == nil || result.Usage.InputTokens == nil || *result.Usage.InputTokens != 5 || result.Usage.OutputTokens == nil || *result.Usage.OutputTokens != 3 || result.FinishReason != "stop" {
			t.Fatalf("result = %#v", result)
		}
		if events[len(events)-2].Type != EventUsage || events[len(events)-1].Type != EventCompleted {
			t.Fatalf("events = %#v", events)
		}
		assertNormalizedEvents(t, request.OperationID, events)
	})

	t.Run("single tool and usage absent", func(t *testing.T) {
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
			writeSSE(t, writer, "", `{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"submit_patch","arguments":"{\"ok\":"}}]},"finish_reason":null}]}`)
			writeSSE(t, writer, "", `{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"true}"}}]},"finish_reason":null}]}`)
			writeSSE(t, writer, "", `{"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`)
			writeSSE(t, writer, "", `[DONE]`)
		}))
		defer server.Close()

		request := testRequest(server.URL+"/chat/completions", ProtocolChatCompletions, StructuredFunctionTool)
		result, events, err := invokeForTest(t, request)
		if err != nil {
			t.Fatalf("Invoke: %v", err)
		}
		if result.ToolCall == nil || result.ToolCall.ID != "call_1" || result.ToolCall.Name != "submit_patch" || string(result.ToolCall.Arguments) != `{"ok":true}` || result.Usage != nil {
			t.Fatalf("result = %#v", result)
		}
		for _, event := range events {
			if event.Type == EventUsage {
				t.Fatal("usage event emitted without usage")
			}
		}
		assertNormalizedEvents(t, request.OperationID, events)
	})
}

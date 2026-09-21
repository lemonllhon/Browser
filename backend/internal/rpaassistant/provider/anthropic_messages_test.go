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

func TestAnthropicMessagesJSONSchema(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/anthropic/v1/messages" {
			t.Errorf("request = %s %s", request.Method, request.URL.Path)
		}
		if request.Header.Get("Authorization") != "" || request.Header.Get("x-api-key") != "secret-key" || request.Header.Get("anthropic-version") != "2023-06-01" {
			t.Errorf("headers = %#v", request.Header)
		}
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Error(err)
			return
		}
		var payload map[string]any
		if json.Unmarshal(body, &payload) != nil {
			t.Fatalf("payload = %s", body)
		}
		if payload["stream"] != true || payload["max_tokens"] != float64(128) {
			t.Errorf("payload = %#v", payload)
		}
		system, _ := payload["system"].(string)
		if !strings.Contains(system, "Follow policy") || !strings.Contains(system, "Developer rule") {
			t.Errorf("system = %q", system)
		}
		messages, _ := payload["messages"].([]any)
		tools, _ := payload["tools"].([]any)
		choice, _ := payload["tool_choice"].(map[string]any)
		if len(messages) != 1 || len(tools) != 1 || choice["type"] != "tool" || choice["name"] != "result" {
			t.Errorf("payload = %#v", payload)
		}

		writeSSE(t, writer, "message_start", `{"type":"message_start","message":{"usage":{"input_tokens":7,"output_tokens":0}}}`)
		writeSSE(t, writer, "content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"result","input":{}}}`)
		writeSSE(t, writer, "content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"ok\":"}}`)
		writeSSE(t, writer, "content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"true}"}}`)
		writeSSE(t, writer, "content_block_stop", `{"type":"content_block_stop","index":0}`)
		writeSSE(t, writer, "message_delta", `{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":3}}`)
		writeSSE(t, writer, "message_stop", `{"type":"message_stop"}`)
	}))
	defer server.Close()

	request := testRequest(server.URL+"/anthropic/v1/messages", ProtocolAnthropicMessages, StructuredJSONSchema)
	request.Instructions = "Follow policy"
	request.Messages = []Message{
		{Role: RoleDeveloper, Content: "Developer rule"},
		{Role: RoleUser, Content: "Return JSON"},
	}
	result, events, err := invokeForTest(t, request)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if result.Text != `{"ok":true}` || result.ToolCall != nil || result.Protocol != ProtocolAnthropicMessages || result.FinishReason != "tool_use" {
		t.Fatalf("result = %#v", result)
	}
	if result.Usage == nil || !reflect.DeepEqual(result.Usage, &Usage{InputTokens: int64Pointer(7), OutputTokens: int64Pointer(3), TotalTokens: int64Pointer(10)}) {
		t.Fatalf("usage = %#v", result.Usage)
	}
	assertNormalizedEvents(t, request.OperationID, events)
	if events[0].Started.Provider != "anthropic_compatible" || events[1].Type != EventTextDelta || events[2].Type != EventTextDelta || events[len(events)-1].Completed.Protocol != ProtocolAnthropicMessages {
		t.Fatalf("events = %#v", events)
	}
}

func TestAnthropicMessagesTextAndFunctionTool(t *testing.T) {
	t.Run("text", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writeSSE(t, writer, "message_start", `{"type":"message_start","message":{"usage":{"input_tokens":2,"output_tokens":0}}}`)
			writeSSE(t, writer, "content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
			writeSSE(t, writer, "content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hello"}}`)
			writeSSE(t, writer, "message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`)
			writeSSE(t, writer, "message_stop", `{"type":"message_stop"}`)
		}))
		defer server.Close()

		request := testRequest(server.URL+"/messages", ProtocolAnthropicMessages, StructuredText)
		result, _, err := invokeForTest(t, request)
		if err != nil || result.Text != "hello" || result.FinishReason != "end_turn" {
			t.Fatalf("result=%#v err=%v", result, err)
		}
	})

	t.Run("function tool", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writeSSE(t, writer, "message_start", `{"type":"message_start","message":{"usage":{"input_tokens":2,"output_tokens":0}}}`)
			writeSSE(t, writer, "content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_2","name":"submit_patch","input":{"ok":true}}}`)
			writeSSE(t, writer, "message_delta", `{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":2}}`)
			writeSSE(t, writer, "message_stop", `{"type":"message_stop"}`)
		}))
		defer server.Close()

		request := testRequest(server.URL+"/messages", ProtocolAnthropicMessages, StructuredFunctionTool)
		result, _, err := invokeForTest(t, request)
		if err != nil || result.ToolCall == nil || result.ToolCall.ID != "toolu_2" || result.ToolCall.Name != "submit_patch" || string(result.ToolCall.Arguments) != `{"ok":true}` {
			t.Fatalf("result=%#v err=%v", result, err)
		}
	})
}

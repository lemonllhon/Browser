package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestCapabilitySelection(t *testing.T) {
	fallbackCases := []struct {
		name   string
		status int
		body   string
	}{
		{name: "404", status: http.StatusNotFound},
		{name: "405", status: http.StatusMethodNotAllowed},
		{name: "501", status: http.StatusNotImplemented},
		{name: "allowlisted structured code", status: http.StatusBadRequest, body: `{"error":{"code":"model_not_supported"}}`},
	}
	for _, test := range fallbackCases {
		t.Run("fallback "+test.name, func(t *testing.T) {
			var paths []string
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				paths = append(paths, request.URL.Path)
				switch request.URL.Path {
				case "/responses":
					writer.Header().Set("Content-Type", "application/json")
					writer.WriteHeader(test.status)
					if test.body != "" {
						_, _ = fmt.Fprint(writer, test.body)
					}
				case "/chat/completions":
					writeSSE(t, writer, "", `{"choices":[{"index":0,"delta":{"content":"{\"ok\":true}"},"finish_reason":null}]}`)
					writeSSE(t, writer, "", `{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`)
					writeSSE(t, writer, "", `[DONE]`)
				default:
					http.NotFound(writer, request)
				}
			}))
			defer server.Close()

			request := testCapabilityRequest(server.URL)
			var events []Event
			result, err := NewAdapter(HTTPConfig{}).TestCapability(context.Background(), request, func(event Event) error {
				events = append(events, event)
				return nil
			})
			if err != nil {
				t.Fatalf("TestCapability: %v", err)
			}
			if !result.Supported || result.Protocol != ProtocolChatCompletions || len(result.Attempts) != 2 || result.Attempts[0].Protocol != ProtocolResponses || result.Attempts[0].ErrorCode != ErrorProtocolUnsupported || !result.Attempts[1].Supported {
				t.Fatalf("result = %#v", result)
			}
			if !reflect.DeepEqual(paths, []string{"/responses", "/chat/completions"}) {
				t.Fatalf("paths = %q", paths)
			}
			assertNormalizedEvents(t, request.OperationID, events)
			if events[0].Started.Protocol != ProtocolAutomatic || events[len(events)-1].Completed.Protocol != ProtocolChatCompletions {
				t.Fatalf("events = %#v", events)
			}
		})
	}

	nonFallbackCases := []struct {
		name     string
		status   int
		body     string
		wantCode ErrorCode
	}{
		{name: "generic 400", status: http.StatusBadRequest, body: `{"error":{"code":"invalid_request"}}`, wantCode: ErrorRequestRejected},
		{name: "authentication", status: http.StatusUnauthorized, wantCode: ErrorAuthenticationRejected},
		{name: "rate limit", status: http.StatusTooManyRequests, wantCode: ErrorRateLimited},
		{name: "server", status: http.StatusInternalServerError, wantCode: ErrorServerFailure},
	}
	for _, test := range nonFallbackCases {
		t.Run("no fallback "+test.name, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				requests++
				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(test.status)
				_, _ = fmt.Fprint(writer, test.body)
			}))
			defer server.Close()

			request := testCapabilityRequest(server.URL)
			var events []Event
			result, err := NewAdapter(HTTPConfig{}).TestCapability(context.Background(), request, func(event Event) error {
				events = append(events, event)
				return nil
			})
			if CodeOf(err) != test.wantCode || requests != 1 || len(result.Attempts) != 1 {
				t.Fatalf("code=%q requests=%d result=%#v err=%v", CodeOf(err), requests, result, err)
			}
			assertNormalizedEvents(t, request.OperationID, events)
		})
	}

	t.Run("no switch after stream bytes", func(t *testing.T) {
		var paths []string
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			paths = append(paths, request.URL.Path)
			writeSSE(t, writer, "response.failed", `{"type":"response.failed","response":{"error":{"code":"model_not_supported"}}}`)
		}))
		defer server.Close()

		request := testCapabilityRequest(server.URL)
		result, err := NewAdapter(HTTPConfig{}).TestCapability(context.Background(), request, nil)
		if CodeOf(err) != ErrorProtocolUnsupported || len(result.Attempts) != 1 || !reflect.DeepEqual(paths, []string{"/responses"}) {
			t.Fatalf("code=%q paths=%q result=%#v err=%v", CodeOf(err), paths, result, err)
		}
	})

	t.Run("explicit responses never falls back", func(t *testing.T) {
		var paths []string
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			paths = append(paths, request.URL.Path)
			if request.URL.Path == "/responses" {
				writer.WriteHeader(http.StatusNotFound)
				return
			}
			writeSSE(t, writer, "", `[DONE]`)
		}))
		defer server.Close()

		request := testCapabilityRequest(server.URL)
		request.Protocol = ProtocolResponses
		result, err := NewAdapter(HTTPConfig{}).TestCapability(context.Background(), request, nil)
		if CodeOf(err) != ErrorProtocolUnsupported || len(result.Attempts) != 1 || !reflect.DeepEqual(paths, []string{"/responses"}) {
			t.Fatalf("code=%q paths=%q result=%#v err=%v", CodeOf(err), paths, result, err)
		}
	})

	t.Run("explicit chat starts with chat", func(t *testing.T) {
		var paths []string
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			paths = append(paths, request.URL.Path)
			writeSSE(t, writer, "", `{"choices":[{"index":0,"delta":{"content":"{\"ok\":true}"},"finish_reason":null}]}`)
			writeSSE(t, writer, "", `{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`)
			writeSSE(t, writer, "", `[DONE]`)
		}))
		defer server.Close()

		request := testCapabilityRequest(server.URL)
		request.Protocol = ProtocolChatCompletions
		result, err := NewAdapter(HTTPConfig{}).TestCapability(context.Background(), request, nil)
		if err != nil || result.Protocol != ProtocolChatCompletions || len(result.Attempts) != 1 || !reflect.DeepEqual(paths, []string{"/chat/completions"}) {
			t.Fatalf("paths=%q result=%#v err=%v", paths, result, err)
		}
	})
}

func testCapabilityRequest(serverURL string) CapabilityRequest {
	return CapabilityRequest{
		OperationID:    "capability-op-1",
		Protocol:       ProtocolAutomatic,
		Endpoints:      EndpointSet{ResponsesURL: serverURL + "/responses", ChatCompletionsURL: serverURL + "/chat/completions"},
		Model:          "test-model",
		StructuredMode: StructuredJSONSchema,
		Messages:       []Message{{Role: RoleUser, Content: "Return one result."}},
		JSONSchema:     &JSONSchemaDefinition{Name: "result", Schema: testObjectSchema},
		APIKey:         []byte("secret-key"),
	}
}

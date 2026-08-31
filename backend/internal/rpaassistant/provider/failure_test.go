package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNoRetryAfterBytes(t *testing.T) {
	t.Run("partial Responses stream", func(t *testing.T) {
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			requests.Add(1)
			if request.URL.Path != "/responses" {
				t.Errorf("path = %q", request.URL.Path)
			}
			writeSSE(t, writer, "response.output_text.delta", `{"type":"response.output_text.delta","item_id":"msg_1","output_index":0,"content_index":0,"delta":"partial"}`)
		}))
		defer server.Close()

		request := testRequest(server.URL+"/responses", ProtocolResponses, StructuredText)
		_, events, err := invokeForTest(t, request)
		if CodeOf(err) != ErrorMalformedResponse || requests.Load() != 1 {
			t.Fatalf("code=%q requests=%d err=%v", CodeOf(err), requests.Load(), err)
		}
		assertNormalizedEvents(t, request.OperationID, events)
	})

	t.Run("HTTP failure", func(t *testing.T) {
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			requests.Add(1)
			http.Error(writer, "failed", http.StatusInternalServerError)
		}))
		defer server.Close()

		request := testRequest(server.URL+"/responses", ProtocolResponses, StructuredText)
		_, events, err := invokeForTest(t, request)
		if CodeOf(err) != ErrorServerFailure || requests.Load() != 1 {
			t.Fatalf("code=%q requests=%d err=%v", CodeOf(err), requests.Load(), err)
		}
		assertNormalizedEvents(t, request.OperationID, events)
	})
}

func TestProviderFailureMatrix(t *testing.T) {
	t.Run("cancellation", func(t *testing.T) {
		requestStarted := make(chan struct{})
		releaseServer := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			writer.Header().Set("Content-Type", "text/event-stream")
			writer.WriteHeader(http.StatusOK)
			writer.(http.Flusher).Flush()
			close(requestStarted)
			select {
			case <-request.Context().Done():
			case <-releaseServer:
			}
		}))
		defer server.Close()

		ctx, cancel := context.WithCancel(context.Background())
		request := testRequest(server.URL+"/responses", ProtocolResponses, StructuredText)
		var events []Event
		done := make(chan error, 1)
		go func() {
			_, err := NewAdapter(HTTPConfig{}).Invoke(ctx, request, func(event Event) error {
				events = append(events, event)
				return nil
			})
			done <- err
		}()
		<-requestStarted
		cancel()
		err := <-done
		close(releaseServer)
		if CodeOf(err) != ErrorCancelled {
			t.Fatalf("code = %q; err=%v", CodeOf(err), err)
		}
		assertNormalizedEvents(t, request.OperationID, events)
		if events[len(events)-1].Type != EventCancelled {
			t.Fatalf("events = %#v", events)
		}
	})

	t.Run("idle timeout", func(t *testing.T) {
		releaseServer := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			writer.Header().Set("Content-Type", "text/event-stream")
			writer.WriteHeader(http.StatusOK)
			writer.(http.Flusher).Flush()
			select {
			case <-request.Context().Done():
			case <-releaseServer:
			}
		}))
		defer server.Close()

		request := testRequest(server.URL+"/responses", ProtocolResponses, StructuredText)
		request.Timeout = TimeoutPolicy{Idle: 25 * time.Millisecond, Total: time.Second}
		_, events, err := invokeForTest(t, request)
		close(releaseServer)
		assertProviderFailureResult(t, request, events, err, ErrorProviderTimeout)
	})

	t.Run("total timeout", func(t *testing.T) {
		releaseServer := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			writer.Header().Set("Content-Type", "text/event-stream")
			writer.WriteHeader(http.StatusOK)
			flusher := writer.(http.Flusher)
			flusher.Flush()
			ticker := time.NewTicker(5 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-request.Context().Done():
					return
				case <-releaseServer:
					return
				case <-ticker.C:
					if _, err := fmt.Fprint(writer, ": keepalive\n\n"); err != nil {
						return
					}
					flusher.Flush()
				}
			}
		}))
		defer server.Close()

		request := testRequest(server.URL+"/responses", ProtocolResponses, StructuredText)
		request.Timeout = TimeoutPolicy{Idle: 20 * time.Millisecond, Total: 60 * time.Millisecond}
		_, events, err := invokeForTest(t, request)
		close(releaseServer)
		assertProviderFailureResult(t, request, events, err, ErrorProviderTimeout)
	})

	t.Run("cumulative stream excess", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Content-Type", "text/event-stream")
			chunk := ":" + strings.Repeat("x", 800<<10) + "\n"
			for index := 0; index < 3; index++ {
				if _, err := fmt.Fprint(writer, chunk); err != nil {
					return
				}
			}
		}))
		defer server.Close()

		request := testRequest(server.URL+"/responses", ProtocolResponses, StructuredText)
		assertProviderFailure(t, request, ErrorResponseTooLarge)
	})

	t.Run("malformed SSE payload", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writeSSE(t, writer, "response.output_text.delta", `{bad-json}`)
		}))
		defer server.Close()

		request := testRequest(server.URL+"/responses", ProtocolResponses, StructuredText)
		assertProviderFailure(t, request, ErrorMalformedResponse)
	})

	t.Run("partial Chat response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writeSSE(t, writer, "", `{"choices":[{"index":0,"delta":{"content":"partial"},"finish_reason":"stop"}]}`)
		}))
		defer server.Close()

		request := testRequest(server.URL+"/chat/completions", ProtocolChatCompletions, StructuredText)
		assertProviderFailure(t, request, ErrorMalformedResponse)
	})

	t.Run("multiple choices", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writeSSE(t, writer, "", `{"choices":[{"index":0,"delta":{"content":"one"},"finish_reason":null},{"index":1,"delta":{"content":"two"},"finish_reason":null}]}`)
		}))
		defer server.Close()

		request := testRequest(server.URL+"/chat/completions", ProtocolChatCompletions, StructuredText)
		assertProviderFailure(t, request, ErrorMultipleOutputs)
	})

	t.Run("multiple tool calls", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writeSSE(t, writer, "", `{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"submit_patch","arguments":"{}"}},{"index":1,"id":"call_2","function":{"name":"submit_patch","arguments":"{}"}}]},"finish_reason":null}]}`)
		}))
		defer server.Close()

		request := testRequest(server.URL+"/chat/completions", ProtocolChatCompletions, StructuredFunctionTool)
		assertProviderFailure(t, request, ErrorMultipleOutputs)
	})

	for _, test := range []struct {
		name     string
		status   int
		wantCode ErrorCode
	}{
		{name: "authentication", status: http.StatusUnauthorized, wantCode: ErrorAuthenticationRejected},
		{name: "rate limit", status: http.StatusTooManyRequests, wantCode: ErrorRateLimited},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.Header.Get("Authorization") != "Bearer secret-key" {
					t.Error("authorization header missing")
				}
				writer.WriteHeader(test.status)
			}))
			defer server.Close()

			request := testRequest(server.URL+"/responses", ProtocolResponses, StructuredText)
			assertProviderFailure(t, request, test.wantCode)
		})
	}
}

func assertProviderFailure(t *testing.T, request Request, wantCode ErrorCode) {
	t.Helper()
	_, events, err := invokeForTest(t, request)
	assertProviderFailureResult(t, request, events, err, wantCode)
}

func assertProviderFailureResult(t *testing.T, request Request, events []Event, err error, wantCode ErrorCode) {
	t.Helper()
	if CodeOf(err) != wantCode {
		t.Fatalf("code = %q, want %q; err=%v", CodeOf(err), wantCode, err)
	}
	assertNormalizedEvents(t, request.OperationID, events)
	if events[len(events)-1].Type != EventFailed {
		t.Fatalf("events = %#v", events)
	}
}

package provider

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"
)

func TestSSEParser(t *testing.T) {
	t.Run("multiline comments and CRLF", func(t *testing.T) {
		var events []sseEvent
		body := io.NopCloser(strings.NewReader(": comment\r\nevent: custom\r\ndata: first\r\ndata: second\r\n\r\n"))
		err := parseSSE(context.Background(), body, sseLimits{}, func(event sseEvent) error {
			events = append(events, event)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(events) != 1 || events[0].Type != "custom" || events[0].Data != "first\nsecond" {
			t.Fatalf("events = %#v", events)
		}
	})

	t.Run("malformed", func(t *testing.T) {
		body := io.NopCloser(strings.NewReader("data: bad\x00value\n\n"))
		err := parseSSE(context.Background(), body, sseLimits{}, func(sseEvent) error { return nil })
		if CodeOf(err) != ErrorMalformedResponse {
			t.Fatalf("code = %q; err=%v", CodeOf(err), err)
		}
	})

	t.Run("cumulative limit", func(t *testing.T) {
		body := io.NopCloser(strings.NewReader("data: " + strings.Repeat("x", int(MaxStreamPayloadBytes))))
		err := parseSSE(context.Background(), body, sseLimits{}, func(sseEvent) error { return nil })
		if CodeOf(err) != ErrorResponseTooLarge {
			t.Fatalf("code = %q; err=%v", CodeOf(err), err)
		}
	})

	t.Run("idle", func(t *testing.T) {
		reader, writer := io.Pipe()
		defer writer.Close()
		started := time.Now()
		err := parseSSE(context.Background(), reader, sseLimits{idle: 20 * time.Millisecond}, func(sseEvent) error { return nil })
		if CodeOf(err) != ErrorProviderTimeout || time.Since(started) > time.Second {
			t.Fatalf("code = %q elapsed=%s err=%v", CodeOf(err), time.Since(started), err)
		}
	})
}

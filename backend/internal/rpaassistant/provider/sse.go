package provider

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

const maxSSELineBytes = 1 << 20

var (
	errSSEStop     = errors.New("stop SSE stream")
	errSSETooLarge = errors.New("SSE stream exceeds limit")
)

type sseEvent struct {
	Type string
	Data string
}

type sseLimits struct {
	idle     time.Duration
	maxBytes int64
}

func parseSSE(ctx context.Context, body io.ReadCloser, limits sseLimits, handle func(sseEvent) error) error {
	if limits.idle <= 0 || limits.idle > DefaultStreamIdleTimeout {
		limits.idle = DefaultStreamIdleTimeout
	}
	if limits.maxBytes <= 0 || limits.maxBytes > MaxStreamPayloadBytes {
		limits.maxBytes = MaxStreamPayloadBytes
	}

	activity := make(chan struct{}, 1)
	done := make(chan error, 1)
	reader := &boundedActivityReader{reader: body, remaining: limits.maxBytes, activity: activity}
	go func() {
		done <- decodeSSE(reader, handle)
	}()

	timer := time.NewTimer(limits.idle)
	defer timer.Stop()
	for {
		select {
		case err := <-done:
			if errors.Is(err, errSSEStop) {
				return nil
			}
			if errors.Is(err, errSSETooLarge) {
				return newError(ErrorResponseTooLarge, "Provider stream exceeds the allowed size.", err)
			}
			return err
		case <-activity:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(limits.idle)
		case <-timer.C:
			_ = body.Close()
			<-done
			return newError(ErrorProviderTimeout, "Provider stream exceeded the idle timeout.", context.DeadlineExceeded)
		case <-ctx.Done():
			_ = body.Close()
			<-done
			return ctx.Err()
		}
	}
}

type boundedActivityReader struct {
	reader    io.Reader
	remaining int64
	activity  chan<- struct{}
}

func (r *boundedActivityReader) Read(buffer []byte) (int, error) {
	if r.remaining == 0 {
		var extra [1]byte
		n, err := r.reader.Read(extra[:])
		if n > 0 {
			r.signalActivity()
			return 0, errSSETooLarge
		}
		return 0, err
	}
	if int64(len(buffer)) > r.remaining {
		buffer = buffer[:r.remaining]
	}
	n, err := r.reader.Read(buffer)
	r.remaining -= int64(n)
	if n > 0 {
		r.signalActivity()
	}
	return n, err
}

func (r *boundedActivityReader) signalActivity() {
	select {
	case r.activity <- struct{}{}:
	default:
	}
}

func decodeSSE(reader io.Reader, handle func(sseEvent) error) error {
	buffered := bufio.NewReaderSize(reader, 64<<10)
	var eventType string
	data := make([]string, 0, 1)
	hasData := false
	dispatch := func() error {
		if !hasData {
			eventType = ""
			return nil
		}
		event := sseEvent{Type: eventType, Data: strings.Join(data, "\n")}
		eventType = ""
		data = data[:0]
		hasData = false
		return handle(event)
	}

	for {
		line, err := buffered.ReadString('\n')
		if len(line) > maxSSELineBytes {
			return errSSETooLarge
		}
		if len(line) > 0 {
			line = strings.TrimSuffix(line, "\n")
			line = strings.TrimSuffix(line, "\r")
			if !utf8.ValidString(line) || strings.IndexByte(line, 0) >= 0 {
				return newError(ErrorMalformedResponse, "Provider SSE stream is malformed.", nil)
			}
			if line == "" {
				if dispatchErr := dispatch(); dispatchErr != nil {
					return dispatchErr
				}
			} else if line[0] != ':' {
				field, value, found := strings.Cut(line, ":")
				if found && strings.HasPrefix(value, " ") {
					value = value[1:]
				}
				switch field {
				case "event":
					eventType = value
				case "data":
					hasData = true
					data = append(data, value)
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return dispatch()
			}
			return err
		}
	}
}

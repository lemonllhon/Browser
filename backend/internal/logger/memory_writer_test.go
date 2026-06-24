package logger

import (
	"strconv"
	"testing"
	"time"
)

func TestMemoryWriterDefaultLimit(t *testing.T) {
	if defaultMemoryBufferSize != 50 {
		t.Fatalf("default memory log buffer size = %d, want 50", defaultMemoryBufferSize)
	}
}

func TestMemoryWriterKeepsLatestEntries(t *testing.T) {
	w := &MemoryWriter{
		entries: make([]MemoryLogEntry, 0, defaultMemoryBufferSize),
		maxSize: defaultMemoryBufferSize,
	}

	total := defaultMemoryBufferSize + 1
	for i := 0; i < total; i++ {
		err := w.Write(&LogEntry{
			Timestamp: time.Unix(int64(i), 0),
			Level:     INFO,
			Component: "test",
			Message:   "message-" + strconv.Itoa(i),
		})
		if err != nil {
			t.Fatalf("write log %d: %v", i, err)
		}
	}

	entries := w.GetEntries()
	if len(entries) != defaultMemoryBufferSize {
		t.Fatalf("entry count = %d, want %d", len(entries), defaultMemoryBufferSize)
	}
	if entries[0].Message != "message-1" {
		t.Fatalf("oldest entry = %q, want message-1", entries[0].Message)
	}
	if entries[len(entries)-1].Message != "message-50" {
		t.Fatalf("newest entry = %q, want message-50", entries[len(entries)-1].Message)
	}
}

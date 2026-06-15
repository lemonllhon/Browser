package downloader

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDownloadToFileUsesRanges(t *testing.T) {
	t.Parallel()

	body := bytes.Repeat([]byte("range-download-fixture-"), 512*1024)
	var active int64
	var maxActive int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rangeHeader := r.Header.Get("Range")
		if rangeHeader == "" {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			_, _ = w.Write(body)
			return
		}
		start, end, ok := parseTestRange(rangeHeader, int64(len(body)))
		if !ok {
			http.Error(w, "bad range", http.StatusRequestedRangeNotSatisfiable)
			return
		}
		now := atomic.AddInt64(&active, 1)
		for {
			seen := atomic.LoadInt64(&maxActive)
			if now <= seen || atomic.CompareAndSwapInt64(&maxActive, seen, now) {
				break
			}
		}
		defer atomic.AddInt64(&active, -1)
		if start != 0 || end != 0 {
			time.Sleep(25 * time.Millisecond)
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(body)))
		w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(body[start : end+1])
	}))
	defer server.Close()

	path := tempDownloadPath(t)
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	defer file.Close()

	result, err := DownloadToFile(context.Background(), server.Client(), server.URL, file, Options{
		MaxWorkers:  4,
		MinPartSize: 1,
	})
	if err != nil {
		t.Fatalf("DownloadToFile returned error: %v", err)
	}
	if !result.Parallel {
		t.Fatalf("expected parallel download, got %#v", result)
	}
	if result.Workers != 4 {
		t.Fatalf("expected 4 workers, got %d", result.Workers)
	}
	if got := atomic.LoadInt64(&maxActive); got < 2 {
		t.Fatalf("expected concurrent range requests, max active got %d", got)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read downloaded file: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("downloaded content mismatch")
	}
}

func TestDownloadToFileFallsBackWhenRangeUnsupported(t *testing.T) {
	t.Parallel()

	body := []byte("server ignored range and returned a normal response")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		_, _ = w.Write(body)
	}))
	defer server.Close()

	path := tempDownloadPath(t)
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	defer file.Close()

	result, err := DownloadToFile(context.Background(), server.Client(), server.URL, file, Options{
		MaxWorkers: 4,
	})
	if err != nil {
		t.Fatalf("DownloadToFile returned error: %v", err)
	}
	if result.Parallel {
		t.Fatalf("expected single stream fallback, got %#v", result)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read downloaded file: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("downloaded content mismatch")
	}
}

func parseTestRange(value string, total int64) (int64, int64, bool) {
	value = strings.TrimPrefix(value, "bytes=")
	parts := strings.Split(value, "-")
	if len(parts) != 2 {
		return 0, 0, false
	}
	start, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, 0, false
	}
	end, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, 0, false
	}
	if start < 0 || end < start || end >= total {
		return 0, 0, false
	}
	return start, end, true
}

func tempDownloadPath(t *testing.T) string {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "download-*")
	if err != nil {
		t.Fatalf("create temp path: %v", err)
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		t.Fatalf("close temp path: %v", err)
	}
	return path
}

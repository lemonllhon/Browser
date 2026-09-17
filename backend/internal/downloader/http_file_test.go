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
	"sync"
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

// TestDownloadToFileRetriesFailedChunks 验证某个 chunk 首次请求 500 时，
// 分片内重试能恢复并保证整体内容完整。
func TestDownloadToFileRetriesFailedChunks(t *testing.T) {
	t.Parallel()

	body := bytes.Repeat([]byte("chunk-retry-fixture-"), 256*1024) // 5MB
	var mu sync.Mutex
	failedOnce := false

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rangeHeader := r.Header.Get("Range")
		if rangeHeader == "" {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			_, _ = w.Write(body)
			return
		}
		// 探测请求（bytes=0-0）必须成功；首个业务 chunk 请求返回 500 触发重试
		if rangeHeader != "bytes=0-0" {
			mu.Lock()
			shouldFail := !failedOnce
			failedOnce = true
			mu.Unlock()
			if shouldFail {
				http.Error(w, "transient failure", http.StatusInternalServerError)
				return
			}
		}
		start, end, ok := parseTestRange(rangeHeader, int64(len(body)))
		if !ok {
			http.Error(w, "bad range", http.StatusRequestedRangeNotSatisfiable)
			return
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

	mu.Lock()
	failed := failedOnce
	mu.Unlock()
	if !failed {
		t.Fatalf("expected server to inject a failed chunk request")
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read downloaded file: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("downloaded content mismatch")
	}
}

// TestDownloadToFileServesMoreChunksThanWorkers 验证动态 chunk 队列：
// 2 个 worker 会向服务端发出远多于 worker 数的不同 Range 请求（静态等分只会产生 2 个）。
func TestDownloadToFileServesMoreChunksThanWorkers(t *testing.T) {
	t.Parallel()

	body := make([]byte, 8*1024*1024)
	for i := range body {
		body[i] = byte(i % 251)
	}
	var mu sync.Mutex
	distinctRanges := make(map[string]struct{})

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
		if rangeHeader != "bytes=0-0" {
			mu.Lock()
			distinctRanges[rangeHeader] = struct{}{}
			mu.Unlock()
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
		MaxWorkers:  2,
		MinPartSize: 1,
	})
	if err != nil {
		t.Fatalf("DownloadToFile returned error: %v", err)
	}
	if !result.Parallel {
		t.Fatalf("expected parallel download, got %#v", result)
	}
	if result.Workers != 2 {
		t.Fatalf("expected 2 workers, got %d", result.Workers)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read downloaded file: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("downloaded content mismatch")
	}

	mu.Lock()
	ranges := len(distinctRanges)
	mu.Unlock()
	if ranges < 6 {
		t.Fatalf("expected at least 6 distinct chunk ranges with 2 workers, got %d", ranges)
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

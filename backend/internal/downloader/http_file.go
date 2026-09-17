package downloader

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultMaxWorkers  = 16
	defaultMinPartSize = int64(4 * 1024 * 1024)
	defaultMaxRetries  = 3
	defaultBufferSize  = 256 * 1024
	// 动态 chunk 队列的单块最小字节数，避免块太碎导致请求开销占比过高
	minDynamicChunkSize = int64(1024 * 1024)
	// 停滞看门狗：每 5 秒检查一次聚合进度，超过 stallTimeout 无任何字节进展即判定停滞
	stallCheckInterval = 5 * time.Second
	stallTimeout       = 60 * time.Second
)

type Progress struct {
	Written  int64
	Total    int64
	Parallel bool
	Workers  int
}

type Result struct {
	Written  int64
	Total    int64
	Parallel bool
	Workers  int
}

type Options struct {
	MaxWorkers  int
	MinPartSize int64
	MaxRetries  int
	BufferSize  int
	Headers     http.Header
	Progress    func(Progress)
}

func DownloadToFile(ctx context.Context, client *http.Client, targetURL string, file *os.File, options Options) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	targetURL = strings.TrimSpace(targetURL)
	if targetURL == "" {
		return Result{}, fmt.Errorf("download URL is empty")
	}
	if file == nil {
		return Result{}, fmt.Errorf("target file is nil")
	}
	if client == nil {
		client = http.DefaultClient
	}

	options = normalizeOptions(options)
	total, supportsRange, err := probeRange(ctx, client, targetURL, options.Headers)
	if err != nil {
		return Result{}, err
	}

	workers := chooseWorkers(total, supportsRange, options.MaxWorkers, options.MinPartSize)
	if workers <= 1 {
		return downloadSingle(ctx, client, targetURL, file, total, options)
	}
	return downloadParallel(ctx, client, targetURL, file, total, workers, options)
}

func normalizeOptions(options Options) Options {
	if options.MaxWorkers <= 0 {
		options.MaxWorkers = defaultMaxWorkers
	}
	if options.MinPartSize <= 0 {
		options.MinPartSize = defaultMinPartSize
	}
	if options.MaxRetries <= 0 {
		options.MaxRetries = defaultMaxRetries
	}
	if options.BufferSize <= 0 {
		options.BufferSize = defaultBufferSize
	}
	return options
}

func chooseWorkers(total int64, supportsRange bool, maxWorkers int, minPartSize int64) int {
	if !supportsRange || total <= 0 || maxWorkers <= 1 {
		return 1
	}
	workers := int(math.Ceil(float64(total) / float64(minPartSize)))
	if workers < 1 {
		workers = 1
	}
	if workers > maxWorkers {
		workers = maxWorkers
	}
	return workers
}

func probeRange(ctx context.Context, client *http.Client, targetURL string, headers http.Header) (int64, bool, error) {
	req, err := newDownloadRequest(ctx, http.MethodGet, targetURL, headers)
	if err != nil {
		return 0, false, err
	}
	req.Header.Set("Range", "bytes=0-0")
	resp, err := client.Do(req)
	if err != nil {
		return 0, false, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 32*1024))

	switch {
	case resp.StatusCode == http.StatusPartialContent:
		total := parseContentRangeTotal(resp.Header.Get("Content-Range"))
		if total <= 0 && resp.ContentLength > 0 {
			total = resp.ContentLength
		}
		return total, total > 0, nil
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return resp.ContentLength, false, nil
	default:
		return 0, false, fmt.Errorf("HTTP status %d", resp.StatusCode)
	}
}

func downloadSingle(ctx context.Context, client *http.Client, targetURL string, file *os.File, totalHint int64, options Options) (Result, error) {
	req, err := newDownloadRequest(ctx, http.MethodGet, targetURL, options.Headers)
	if err != nil {
		return Result{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Result{}, fmt.Errorf("HTTP status %d", resp.StatusCode)
	}
	total := totalHint
	if resp.ContentLength > 0 {
		total = resp.ContentLength
	}

	emitProgress(options.Progress, Progress{Total: total, Parallel: false, Workers: 1})
	buf := make([]byte, options.BufferSize)
	var written int64
	lastEmit := time.Time{}
	for {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			wrote, writeErr := file.Write(buf[:n])
			if writeErr != nil {
				return Result{}, writeErr
			}
			if wrote != n {
				return Result{}, io.ErrShortWrite
			}
			written += int64(n)
			if time.Since(lastEmit) >= time.Second {
				emitProgress(options.Progress, Progress{Written: written, Total: total, Parallel: false, Workers: 1})
				lastEmit = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return Result{}, readErr
		}
	}
	if total > 0 && written != total {
		return Result{}, fmt.Errorf("download incomplete: got %d bytes, want %d", written, total)
	}
	emitProgress(options.Progress, Progress{Written: written, Total: total, Parallel: false, Workers: 1})
	return Result{Written: written, Total: total, Parallel: false, Workers: 1}, nil
}

func downloadParallel(ctx context.Context, client *http.Client, targetURL string, file *os.File, total int64, workers int, options Options) (Result, error) {
	if err := file.Truncate(total); err != nil {
		return Result{}, err
	}
	emitProgress(options.Progress, Progress{Total: total, Parallel: true, Workers: workers})

	downloadCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	progressByPart := make([]int64, workers)
	// 动态 chunk 队列：块数约为 worker 数的 4 倍、单块至少 1MB，
	// worker 取完一块再取下一块，慢连接不会拖住其他 worker 的收尾。
	chunkSize := (total + int64(workers*4) - 1) / int64(workers*4)
	if chunkSize < minDynamicChunkSize {
		chunkSize = minDynamicChunkSize
	}
	if chunkSize > total {
		chunkSize = total
	}
	var nextOffset int64
	var progressMu sync.Mutex
	var errOnce sync.Once
	var downloadErr error
	var wg sync.WaitGroup
	lastEmit := time.Time{}
	lastProgressAt := time.Now() // 最近一次任意 worker 的字节进展时间，供停滞看门狗判断

	setErr := func(err error) {
		if err == nil {
			return
		}
		errOnce.Do(func() {
			downloadErr = err
			cancel()
		})
	}
	emitAggregate := func(force bool) {
		progressMu.Lock()
		defer progressMu.Unlock()
		if !force && time.Since(lastEmit) < time.Second {
			return
		}
		var written int64
		for _, value := range progressByPart {
			written += value
		}
		if written > total {
			written = total
		}
		lastEmit = time.Now()
		emitProgress(options.Progress, Progress{Written: written, Total: total, Parallel: true, Workers: workers})
	}
	setPartProgress := func(part int, written int64) {
		progressMu.Lock()
		progressByPart[part] = written
		lastProgressAt = time.Now()
		progressMu.Unlock()
		emitAggregate(false)
	}

	// 停滞看门狗：仅并行路径启用，聚合进度超过 stallTimeout 无任何字节进展即取消全部下载
	workersDone := make(chan struct{})
	watchdogDone := make(chan struct{})
	go func() {
		defer close(watchdogDone)
		ticker := time.NewTicker(stallCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-workersDone:
				return
			case <-downloadCtx.Done():
				return
			case <-ticker.C:
				progressMu.Lock()
				idle := time.Since(lastProgressAt)
				progressMu.Unlock()
				if idle >= stallTimeout {
					setErr(fmt.Errorf("下载停滞：%d 秒无数据进展", int(stallTimeout.Seconds())))
					return
				}
			}
		}
	}()

	for part := 0; part < workers; part++ {
		wg.Add(1)
		go func(part int) {
			defer wg.Done()
			var base int64 // 该 worker 已完成 chunk 的字节基数，用于聚合进度
			for {
				if downloadCtx.Err() != nil {
					return
				}
				// 原子领取下一个 chunk 区间，队列取完即退出，不一次性物化全部分片
				start := atomic.AddInt64(&nextOffset, chunkSize) - chunkSize
				if start >= total {
					return
				}
				end := start + chunkSize - 1
				if end >= total {
					end = total - 1
				}

				chunkLen := end - start + 1
				var written int64
				var lastErr error
				for attempt := 0; attempt <= options.MaxRetries && written < chunkLen; attempt++ {
					if err := downloadCtx.Err(); err != nil {
						return
					}
					if attempt > 0 {
						if err := sleepWithContext(downloadCtx, retryDelay(attempt)); err != nil {
							return
						}
					}
					n, err := downloadPart(downloadCtx, client, targetURL, file, start+written, end, options, func(delta int64) {
						written += delta
						setPartProgress(part, base+written)
					})
					if err == nil {
						if n == 0 && written < chunkLen {
							lastErr = fmt.Errorf("chunk %d-%d made no progress", start, end)
							continue
						}
						continue
					}
					lastErr = err
				}
				if written != chunkLen {
					if lastErr == nil {
						lastErr = fmt.Errorf("chunk %d-%d incomplete: got %d bytes, want %d", start, end, written, chunkLen)
					}
					setErr(lastErr)
					return
				}
				base += chunkLen
				setPartProgress(part, base)
			}
		}(part)
	}

	wg.Wait()
	close(workersDone)
	<-watchdogDone
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if downloadErr != nil {
		return Result{}, downloadErr
	}
	emitAggregate(true)
	return Result{Written: total, Total: total, Parallel: true, Workers: workers}, nil
}

func downloadPart(ctx context.Context, client *http.Client, targetURL string, file *os.File, start int64, end int64, options Options, onBytes func(int64)) (int64, error) {
	req, err := newDownloadRequest(ctx, http.MethodGet, targetURL, options.Headers)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		return 0, fmt.Errorf("range request returned HTTP status %d", resp.StatusCode)
	}

	buf := make([]byte, options.BufferSize)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			wrote, writeErr := file.WriteAt(buf[:n], start+written)
			if writeErr != nil {
				return written, writeErr
			}
			if wrote != n {
				return written, io.ErrShortWrite
			}
			written += int64(n)
			if onBytes != nil {
				onBytes(int64(n))
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return written, readErr
		}
	}

	expected := end - start + 1
	if written != expected {
		return written, fmt.Errorf("range %d-%d incomplete: got %d bytes, want %d", start, end, written, expected)
	}
	return written, nil
}

func newDownloadRequest(ctx context.Context, method string, targetURL string, headers http.Header) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, targetURL, nil)
	if err != nil {
		return nil, err
	}
	for key, values := range headers {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	return req, nil
}

func emitProgress(progress func(Progress), value Progress) {
	if progress != nil {
		progress(value)
	}
}

func parseContentRangeTotal(value string) int64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	idx := strings.LastIndex(value, "/")
	if idx < 0 || idx == len(value)-1 {
		return 0
	}
	total, err := strconv.ParseInt(strings.TrimSpace(value[idx+1:]), 10, 64)
	if err != nil || total < 0 {
		return 0
	}
	return total
}

func retryDelay(attempt int) time.Duration {
	delay := time.Duration(attempt) * 500 * time.Millisecond
	if delay > 2*time.Second {
		return 2 * time.Second
	}
	return delay
}

func sleepWithContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

package backend

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"ant-chrome/backend/internal/downloader"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

type concurrentOfficialUpdateProvider struct {
	delegate updater.Provider
	token    string
	emit     func(phase string, progress int, message string)
}

func (p *concurrentOfficialUpdateProvider) Name() string {
	return p.delegate.Name()
}

func (p *concurrentOfficialUpdateProvider) Check(ctx context.Context, req updater.CheckRequest) (*updater.Release, error) {
	return p.delegate.Check(ctx, req)
}

func (p *concurrentOfficialUpdateProvider) Download(ctx context.Context, rel *updater.Release, dst io.Writer, onProgress func(written, total int64)) error {
	target := officialReleaseDownloadURL(rel)
	if target == "" {
		return p.delegate.Download(ctx, rel, dst, onProgress)
	}

	tempFile, err := os.CreateTemp("", "trace-update-download-*"+officialUpdateTempSuffix(rel))
	if err != nil {
		return err
	}
	tempPath := tempFile.Name()
	defer os.Remove(tempPath)
	defer tempFile.Close()

	headers := http.Header{}
	headers.Set("Accept", "application/octet-stream")
	headers.Set("X-GitHub-Api-Version", "2022-11-28")
	if strings.TrimSpace(p.token) != "" {
		headers.Set("Authorization", "Bearer "+strings.TrimSpace(p.token))
	}

	p.emitProgress("downloading", 0, "正在检测服务器分片下载能力...")
	result, err := downloader.DownloadToFile(ctx, officialUpdateHTTPClient(), target, tempFile, downloader.Options{
		MaxWorkers: 16,
		Headers:    headers,
		Progress: func(progress downloader.Progress) {
			p.emitDownloadProgress(progress)
		},
	})
	if err != nil {
		if ctx.Err() != nil {
			return err
		}
		p.emitProgress("downloading", 0, "分片下载失败，回退官方单流下载: "+err.Error())
		return p.delegate.Download(ctx, rel, dst, onProgress)
	}

	if _, err := tempFile.Seek(0, io.SeekStart); err != nil {
		return err
	}
	p.emitProgress("downloading", 100, "更新包下载完成，正在写入并校验...")
	if _, err := copyWithContext(ctx, dst, tempFile); err != nil {
		return err
	}
	if result.Total > 0 && onProgress != nil {
		onProgress(result.Total, result.Total)
	}
	if result.Total > 0 {
		p.emitProgress("downloading", 100, fmt.Sprintf("更新包已通过 %s 下载完成", updateDownloadMode(result)))
	}
	return nil
}

func officialUpdateHTTPClient() *http.Client {
	client := &http.Client{
		Timeout: 0,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
		},
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 0 && !strings.EqualFold(via[len(via)-1].URL.Host, req.URL.Host) {
			req.Header.Del("Authorization")
		}
		if len(via) >= 10 {
			return fmt.Errorf("stopped after 10 redirects")
		}
		return nil
	}
	return client
}

func (p *concurrentOfficialUpdateProvider) emitDownloadProgress(progress downloader.Progress) {
	percent := 0
	if progress.Total > 0 {
		percent = int(float64(progress.Written) * 100 / float64(progress.Total))
	}
	if progress.Parallel {
		p.emitProgress("downloading", percent, fmt.Sprintf("%d 线程分片下载更新包... %.1f/%.1f MB", progress.Workers, float64(progress.Written)/1024/1024, float64(progress.Total)/1024/1024))
		return
	}
	if progress.Total > 0 {
		p.emitProgress("downloading", percent, fmt.Sprintf("单流下载更新包... %.1f/%.1f MB", float64(progress.Written)/1024/1024, float64(progress.Total)/1024/1024))
		return
	}
	p.emitProgress("downloading", 0, fmt.Sprintf("单流下载更新包... %.1f MB", float64(progress.Written)/1024/1024))
}

func (p *concurrentOfficialUpdateProvider) emitProgress(phase string, progress int, message string) {
	if p.emit != nil {
		p.emit(phase, progress, message)
	}
}

func updateDownloadMode(result downloader.Result) string {
	if result.Parallel {
		return fmt.Sprintf("%d 线程分片", result.Workers)
	}
	return "单流"
}

func officialUpdateTempSuffix(rel *updater.Release) string {
	if rel != nil && strings.TrimSpace(rel.Artifact.Filename) != "" {
		return filepath.Ext(rel.Artifact.Filename)
	}
	return ".download"
}

func copyWithContext(ctx context.Context, dst io.Writer, src io.Reader) (int64, error) {
	buf := make([]byte, 1024*1024)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			wrote, writeErr := dst.Write(buf[:n])
			written += int64(wrote)
			if writeErr != nil {
				return written, writeErr
			}
			if wrote != n {
				return written, io.ErrShortWrite
			}
		}
		if readErr == io.EOF {
			return written, nil
		}
		if readErr != nil {
			return written, readErr
		}
	}
}

package backend

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/downloader"
	"trace-browser/backend/internal/logger"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"golang.org/x/net/http/httpproxy"
)

type concurrentOfficialUpdateProvider struct {
	delegate updater.Provider
	emit     func(phase string, progress int, message string)
	cacheDir string
	tempDir  string
	client   *http.Client
	headers  http.Header
}

func (p *concurrentOfficialUpdateProvider) Name() string {
	return p.delegate.Name()
}

func (p *concurrentOfficialUpdateProvider) Check(ctx context.Context, req updater.CheckRequest) (*updater.Release, error) {
	return p.delegate.Check(ctx, req)
}

func (p *concurrentOfficialUpdateProvider) Download(ctx context.Context, rel *updater.Release, dst io.Writer, onProgress func(written, total int64)) error {
	return p.download(ctx, rel, dst, onProgress)
}

func (p *concurrentOfficialUpdateProvider) downloadToCache(ctx context.Context, rel *updater.Release) (string, error) {
	path := appUpdateCachePath(p.cacheDir, rel)
	if path == "" {
		return "", fmt.Errorf("缺少用于保存官方更新包的 SHA-256 校验信息")
	}
	if err := p.download(ctx, rel, nil, nil); err != nil {
		return "", err
	}
	return path, nil
}

func (p *concurrentOfficialUpdateProvider) download(ctx context.Context, rel *updater.Release, dst io.Writer, onProgress func(written, total int64)) error {
	if cached := findCachedAppUpdate(ctx, p.cacheDir, rel); cached != "" {
		p.emitProgress("verifying", 100, "本地更新包校验通过，正在准备安装...")
		if dst == nil {
			return nil
		}
		file, err := os.Open(cached)
		if err != nil {
			return err
		}
		defer file.Close()
		written, err := copyWithContext(ctx, dst, file)
		if err == nil && onProgress != nil {
			onProgress(written, written)
		}
		return err
	}
	target := officialReleaseDownloadURL(rel)
	if target == "" {
		if dst == nil {
			return fmt.Errorf("官网更新版本缺少下载地址")
		}
		return p.delegate.Download(ctx, rel, dst, onProgress)
	}

	if p.tempDir != "" {
		if err := os.MkdirAll(p.tempDir, 0700); err != nil {
			return err
		}
	}
	tempFile, err := os.CreateTemp(p.tempDir, "trace-update-download-*"+officialUpdateTempSuffix(rel))
	if err != nil {
		return err
	}
	tempPath := tempFile.Name()
	defer os.Remove(tempPath)
	defer tempFile.Close()

	headers := p.headers.Clone()
	if headers == nil {
		headers = http.Header{}
	}
	headers.Set("Accept", "application/octet-stream")

	p.emitProgress("downloading", 0, "正在检测服务器分片下载能力...")
	client := p.client
	if client == nil {
		client = officialUpdateHTTPClient()
	}
	result, err := downloader.DownloadToFile(ctx, client, target, tempFile, downloader.Options{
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
		if err := tempFile.Truncate(0); err != nil {
			return err
		}
		if _, err := tempFile.Seek(0, io.SeekStart); err != nil {
			return err
		}
		if err := p.delegate.Download(ctx, rel, tempFile, onProgress); err != nil {
			return err
		}
	}

	if rel.Verification != nil && strings.EqualFold(rel.Verification.DigestAlgo, "sha256") {
		if err := verifyAppUpdateFile(ctx, tempPath, rel); err != nil {
			return err
		}
	}
	if err := cacheAppUpdateFile(ctx, p.cacheDir, rel, tempPath); err != nil {
		if dst == nil {
			return fmt.Errorf("保存已校验的更新包失败: %w", err)
		}
		logger.New("App").Warn("保存更新包缓存失败", logger.F("error", err.Error()))
	}
	if dst == nil {
		return nil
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

// officialUpdateProxyFunc 构造更新下载的代理解析函数：
// 环境变量代理优先（用户显式设置），其次 Windows 注册表系统代理（Clash 等工具写入），最后直连。
// 环境变量与注册表都在构造时读取一次，避免每个请求重复解析。
func officialUpdateProxyFunc() func(*http.Request) (*url.URL, error) {
	// 与 http.ProxyFromEnvironment 相同的环境变量解析规则（含大小写变体与 NO_PROXY）。
	// 不直接用 http.ProxyFromEnvironment 是因为它在进程内首次调用后缓存环境变量，
	// 这里构造时读取一次即可拿到当前配置。
	envProxy := httpproxy.FromEnvironment().ProxyFunc()
	systemProxy := resolveSystemProxyURL()
	if systemProxy == nil {
		return func(req *http.Request) (*url.URL, error) {
			if officialUpdateRequestSkipsProxy(req) {
				return nil, nil
			}
			return envProxy(req.URL)
		}
	}
	// 只记录 scheme+host，避免把查询串等敏感信息写进日志
	logger.New("App").Info("更新下载使用系统代理: " + systemProxy.Scheme + "://" + systemProxy.Host)
	return func(req *http.Request) (*url.URL, error) {
		if officialUpdateRequestSkipsProxy(req) {
			return nil, nil
		}
		if proxy, err := envProxy(req.URL); err == nil && proxy != nil {
			return proxy, nil
		}
		return systemProxy, nil
	}
}

func officialUpdateRequestSkipsProxy(req *http.Request) bool {
	if req == nil || req.URL == nil {
		return false
	}
	host := req.URL.Hostname()
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func officialUpdateCheckHTTPClient() *http.Client {
	client := officialUpdateHTTPClient()
	client.Timeout = 20 * time.Second
	return client
}

// resolveSystemProxyURL 读取并解析系统代理；未启用或解析失败时返回 nil（后续直连）。
func resolveSystemProxyURL() *url.URL {
	raw, err := browser.ReadSystemProxy()
	if err != nil || raw == "" {
		return nil
	}
	proxyURL, err := url.Parse(raw)
	if err != nil || proxyURL.Host == "" {
		return nil
	}
	return proxyURL
}

func officialUpdateHTTPClient() *http.Client {
	client := &http.Client{
		Timeout: 0, // 大文件流式下载不能整体超时，由 Transport 级超时兜底
		Transport: &http.Transport{
			Proxy:                 officialUpdateProxyFunc(),
			DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			MaxIdleConnsPerHost:   32,
			IdleConnTimeout:       90 * time.Second,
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

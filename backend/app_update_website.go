package backend

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
	updatergithub "github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

type officialWebsiteUpdateProvider struct {
	endpoint         string
	checksumAsset    string
	distributionKind string
	client           *http.Client
}

type officialWebsiteReleaseResponse struct {
	OK          bool                          `json:"ok"`
	Repository  string                        `json:"repository"`
	Version     string                        `json:"version"`
	TagName     string                        `json:"tagName"`
	Name        string                        `json:"name"`
	PublishedAt string                        `json:"publishedAt"`
	Notes       string                        `json:"notes"`
	ReleaseURL  string                        `json:"releaseUrl"`
	Error       string                        `json:"error"`
	Assets      []officialWebsiteReleaseAsset `json:"assets"`
}

type officialWebsiteReleaseAsset struct {
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	ContentType string `json:"contentType"`
	DownloadURL string `json:"downloadUrl"`
}

func newOfficialWebsiteUpdateProvider(endpoint, checksumAsset, distributionKind string) *officialWebsiteUpdateProvider {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		endpoint = OFFICIAL_UPDATE_API_URL
	}
	return &officialWebsiteUpdateProvider{
		endpoint:         endpoint,
		checksumAsset:    strings.TrimSpace(checksumAsset),
		distributionKind: strings.TrimSpace(distributionKind),
		client:           &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *officialWebsiteUpdateProvider) Name() string {
	return "official-website"
}

func (p *officialWebsiteUpdateProvider) Check(ctx context.Context, req updater.CheckRequest) (*updater.Release, error) {
	payload, err := p.fetchRelease(ctx)
	if err != nil {
		return nil, err
	}

	latestVersion := normalizeVersion(firstNonEmpty(payload.Version, payload.TagName, payload.Name))
	if latestVersion == "" {
		return nil, fmt.Errorf("官网更新接口没有返回有效版本号")
	}
	if !appReleaseVersionsDiffer(latestVersion, req.CurrentVersion) {
		return nil, nil
	}

	assets := make([]updatergithub.ReleaseAsset, 0, len(payload.Assets))
	for _, asset := range payload.Assets {
		assetURL := resolveOfficialWebsiteAssetURL(p.endpoint, asset.DownloadURL)
		if strings.TrimSpace(asset.Name) == "" || assetURL == "" {
			continue
		}
		assets = append(assets, updatergithub.ReleaseAsset{
			Name:        asset.Name,
			ContentType: asset.ContentType,
			Size:        asset.Size,
			URL:         assetURL,
		})
	}
	idx := matchOfficialPlatformAssetForDistribution(req, assets, p.distributionKind)
	if idx < 0 || idx >= len(assets) {
		return nil, fmt.Errorf("官网版本 %s 没有找到适用于 %s/%s 的更新包", latestVersion, req.Platform, req.Arch)
	}

	picked := assets[idx]
	releaseURL := firstNonEmpty(payload.ReleaseURL, PROJECT_RELEASE_URL)
	release := &updater.Release{
		Version:     latestVersion,
		Channel:     "stable",
		Name:        firstNonEmpty(payload.Name, payload.TagName, "Trace Browser "+latestVersion),
		Notes:       strings.TrimSpace(payload.Notes),
		PublishedAt: parseOfficialWebsiteTime(payload.PublishedAt),
		Artifact: updater.Artifact{
			Filename: picked.Name,
			Filetype: officialWebsiteFiletype(picked.Name),
			Size:     picked.Size,
			Platform: req.Platform,
			Arch:     req.Arch,
		},
		Metadata: map[string]any{
			"official.website.asset.url":   picked.URL,
			"official.website.release.url": releaseURL,
			"official.website.repository":  payload.Repository,
			"official.website.release.tag": firstNonEmpty(payload.TagName, payload.Version),
		},
	}

	if p.checksumAsset != "" {
		checksumURL := ""
		for _, asset := range assets {
			if strings.EqualFold(strings.TrimSpace(asset.Name), p.checksumAsset) {
				checksumURL = asset.URL
				break
			}
		}
		if checksumURL != "" {
			digest, checksumErr := p.fetchChecksum(ctx, checksumURL, picked.Name)
			if checksumErr != nil {
				return nil, fmt.Errorf("官网更新校验文件读取失败: %w", checksumErr)
			}
			if len(digest) > 0 {
				release.Verification = &updater.Verification{
					DigestAlgo: "sha256",
					Digest:     digest,
				}
			}
		}
	}

	return release, nil
}

func (p *officialWebsiteUpdateProvider) Download(ctx context.Context, release *updater.Release, dst io.Writer, onProgress func(written, total int64)) error {
	if release == nil || release.Metadata == nil {
		return fmt.Errorf("官网更新版本缺少下载元数据")
	}
	target, _ := release.Metadata["official.website.asset.url"].(string)
	if strings.TrimSpace(target) == "" {
		return fmt.Errorf("官网更新版本缺少下载地址")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/octet-stream")
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("官网更新包下载失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("官网更新包下载返回 HTTP %d", resp.StatusCode)
	}

	total := release.Artifact.Size
	if total <= 0 {
		total = resp.ContentLength
	}
	var written int64
	buf := make([]byte, 64*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			count, writeErr := dst.Write(buf[:n])
			written += int64(count)
			if writeErr != nil {
				return writeErr
			}
			if count != n {
				return io.ErrShortWrite
			}
			if onProgress != nil {
				onProgress(written, total)
			}
		}
		if readErr == io.EOF {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

func (p *officialWebsiteUpdateProvider) fetchRelease(ctx context.Context) (officialWebsiteReleaseResponse, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.endpoint, nil)
	if err != nil {
		return officialWebsiteReleaseResponse{}, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "Trace-Browser-Official-Updater")
	response, err := p.client.Do(request)
	if err != nil {
		return officialWebsiteReleaseResponse{}, fmt.Errorf("官网更新接口请求失败: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return officialWebsiteReleaseResponse{}, fmt.Errorf("官网更新接口返回 HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}

	var payload officialWebsiteReleaseResponse
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return officialWebsiteReleaseResponse{}, fmt.Errorf("解析官网更新接口响应失败: %w", err)
	}
	if !payload.OK {
		return officialWebsiteReleaseResponse{}, fmt.Errorf("官网更新接口报告失败: %s", firstNonEmpty(payload.Error, "未知错误"))
	}
	return payload, nil
}

func (p *officialWebsiteUpdateProvider) fetchChecksum(ctx context.Context, checksumURL, targetName string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, checksumURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "text/plain, application/octet-stream")
	request.Header.Set("User-Agent", "Trace-Browser-Official-Updater")
	response, err := p.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("官网校验文件返回 HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return parseOfficialSHA256Checksum(string(body), targetName)
}

func parseOfficialSHA256Checksum(body, targetName string) ([]byte, error) {
	targetName = fileNameFromURL(targetName)
	for _, line := range strings.Split(body, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(strings.TrimPrefix(fields[len(fields)-1], "*"), "./")
		if name != targetName {
			continue
		}
		digest, err := hex.DecodeString(fields[0])
		if err != nil || len(digest) != 32 {
			if err == nil {
				err = fmt.Errorf("摘要长度为 %d 字节", len(digest))
			}
			return nil, fmt.Errorf("官网校验摘要无效: %w", err)
		}
		return digest, nil
	}
	return nil, nil
}

func resolveOfficialWebsiteAssetURL(endpoint, rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	if parsed.IsAbs() {
		return parsed.String()
	}
	base, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return base.ResolveReference(parsed).String()
}

func parseOfficialWebsiteTime(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(value))
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func officialWebsiteFiletype(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if strings.HasSuffix(name, ".tar.gz") {
		return "tar.gz"
	}
	if strings.HasSuffix(name, ".tar.xz") {
		return "tar.xz"
	}
	if index := strings.LastIndex(name, "."); index >= 0 && index+1 < len(name) {
		return name[index+1:]
	}
	return ""
}

package backend

import (
	"trace-browser/backend/internal/cloudsync"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type ProfileTransferShareCreateInput struct {
	ProfileIDs                     []string `json:"profileIds"`
	IncludeCookies                 bool     `json:"includeCookies"`
	IncludePlainCookiesWhenRunning bool     `json:"includePlainCookiesWhenRunning"`
	ExpiresInHours                 int      `json:"expiresInHours"`
	Note                           string   `json:"note"`
}

type ProfileTransferShareCreateResult struct {
	Share         cloudsync.BackupShareItem `json:"share"`
	Backup        cloudsync.BackupItem      `json:"backup"`
	Code          string                    `json:"code"`
	ShareURL      string                    `json:"shareUrl"`
	DirectURL     string                    `json:"directUrl"`
	ExpiresAt     string                    `json:"expiresAt"`
	LocalPath     string                    `json:"localPath"`
	ProfileBackup ProfileBackupActionResult `json:"profileBackup"`
	Message       string                    `json:"message"`
}

type ProfileTransferShareResolveInput struct {
	ShareText string `json:"shareText"`
	ServerURL string `json:"serverURL"`
}

type ProfileTransferShareResolveResult struct {
	Share      cloudsync.BackupShareItem `json:"share"`
	Backup     cloudsync.BackupItem      `json:"backup"`
	ServerURL  string                    `json:"serverURL"`
	Code       string                    `json:"code"`
	ServerTime string                    `json:"serverTime"`
	Message    string                    `json:"message"`
}

type ProfileTransferSharePrepareRestoreInput struct {
	ShareText string `json:"shareText"`
	ServerURL string `json:"serverURL"`
}

type profileTransferShareTarget struct {
	ServerURL string
	Code      string
}

var profileTransferShareURLPattern = regexp.MustCompile(`(?i)(?:trace-browser:[^\s<>"'，。；、]+|https?://[^\s<>"'，。；、]+)`)
var profileTransferShareCodePattern = regexp.MustCompile(`(?i)\bTB-[A-Z0-9]+(?:-[A-Z0-9]+)+\b`)

func (a *App) CloudSyncCreateProfileTransferShare(input ProfileTransferShareCreateInput) (ProfileTransferShareCreateResult, error) {
	if a == nil || a.browserMgr == nil {
		err := fmt.Errorf("浏览器实例服务尚未初始化")
		if a != nil {
			a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, err.Error())
		}
		return ProfileTransferShareCreateResult{}, err
	}
	if len(profileBackupRequestedProfileIDSet(input.ProfileIDs)) == 0 {
		err := fmt.Errorf("请选择要分享的已停止实例")
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, err.Error())
		return ProfileTransferShareCreateResult{}, err
	}

	manager := a.ensureCloudSyncManager()
	status, statusErr := manager.GetStatus()
	if statusErr != nil {
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, statusErr.Error())
		return ProfileTransferShareCreateResult{}, statusErr
	}
	if !status.Authorized {
		err := fmt.Errorf("请先授权登录同步服务后再分享实例")
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, err.Error())
		return ProfileTransferShareCreateResult{}, err
	}
	if !status.CanShareProfileTransfer {
		err := fmt.Errorf("当前账号或设备未开通实例流转分享权限")
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, err.Error())
		return ProfileTransferShareCreateResult{}, err
	}
	ctx, cancel := a.operationContext(10 * time.Minute)
	defer cancel()
	a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "starting", 0, "准备创建实例流转分享...")

	tempDir := a.resolveAppPath(filepath.Join("data", "cloud-sync", "temp"))
	if err := os.MkdirAll(tempDir, 0700); err != nil {
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, fmt.Sprintf("创建临时目录失败: %v", err))
		return ProfileTransferShareCreateResult{}, err
	}
	zipPath := filepath.Join(tempDir, fmt.Sprintf("trace-profile-transfer-%s.zip", time.Now().Format("20060102-150405")))

	exportInput := ProfileBackupExportRequest{
		Scope:                          "custom",
		ProfileIDs:                     input.ProfileIDs,
		IncludeCookies:                 input.IncludeCookies,
		IncludePlainCookiesWhenRunning: input.IncludePlainCookiesWhenRunning,
	}

	a.maintenanceMu.Lock()
	if err := a.refreshConfigCacheFromDiskIfPresent(); err != nil {
		a.maintenanceMu.Unlock()
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, fmt.Sprintf("重载浏览器配置失败: %v", err))
		return ProfileTransferShareCreateResult{}, fmt.Errorf("重载浏览器配置失败: %w", err)
	}
	profiles := a.selectProfilesForBackup(exportInput)
	if len(profiles) == 0 {
		a.maintenanceMu.Unlock()
		err := fmt.Errorf("没有可分享的实例")
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, err.Error())
		return ProfileTransferShareCreateResult{}, err
	}
	if running := runningProfileNames(profiles); len(running) > 0 {
		a.maintenanceMu.Unlock()
		err := fmt.Errorf("流转分享仅支持已停止实例，请先停止：%s", strings.Join(running, "、"))
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, err.Error())
		return ProfileTransferShareCreateResult{}, err
	}
	a.maintenanceMu.Unlock()

	if input.IncludeCookies && input.IncludePlainCookiesWhenRunning {
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "preparing", 4, "正在生成跨平台 Cookie 快照...")
		exportInput.PlainCookiesByProfileID = a.exportPlainCookiesForTransferProfiles(profiles)
		exportInput.IncludePlainCookiesWhenRunning = len(exportInput.PlainCookiesByProfileID) > 0
	}

	a.maintenanceMu.Lock()
	if err := a.refreshConfigCacheFromDiskIfPresent(); err != nil {
		a.maintenanceMu.Unlock()
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, fmt.Sprintf("重载浏览器配置失败: %v", err))
		return ProfileTransferShareCreateResult{}, fmt.Errorf("重载浏览器配置失败: %w", err)
	}
	profiles = a.selectProfilesForBackup(exportInput)
	if len(profiles) == 0 {
		a.maintenanceMu.Unlock()
		err := fmt.Errorf("没有可分享的实例")
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, err.Error())
		return ProfileTransferShareCreateResult{}, err
	}
	if running := runningProfileNames(profiles); len(running) > 0 {
		a.maintenanceMu.Unlock()
		err := fmt.Errorf("生成分享前实例被重新启动，请先停止：%s", strings.Join(running, "、"))
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, err.Error())
		return ProfileTransferShareCreateResult{}, err
	}
	a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "preparing", 6, "正在生成实例流转包...")
	profileResult, err := a.writeProfileBackupZip(zipPath, profiles, exportInput)
	a.maintenanceMu.Unlock()
	if err != nil {
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, fmt.Sprintf("生成实例流转包失败: %v", err))
		return ProfileTransferShareCreateResult{}, err
	}
	defer os.Remove(zipPath)

	name := fmt.Sprintf("实例流转分享 %s", time.Now().Format("2006-01-02 15:04"))
	fields := map[string]string{
		"backupType":     cloudSyncBackupTypeProfileTransfer,
		"packageFormat":  profileBackupFormat,
		"packageVersion": strconv.Itoa(profileBackupVersion),
		"name":           name,
		"description":    fmt.Sprintf("流转分享，包含 %d 个已停止实例", profileResult.ProfileCount),
		"appName":        a.appName(),
		"appVersion":     a.appVersion(),
		"sourceOs":       runtime.GOOS,
		"encrypted":      "false",
	}
	a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "uploading", 62, "实例流转包已生成，正在上传到同步服务...")
	item, err := manager.UploadBackupFile(ctx, zipPath, fields, a.cloudSyncTransferBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "uploading", 62, 88, "正在上传实例流转包"))
	if err != nil {
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, fmt.Sprintf("上传实例流转包失败: %v", err))
		return ProfileTransferShareCreateResult{}, err
	}

	a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "sharing", 90, "正在生成 24 小时一次性授权码...")
	expiresInHours := input.ExpiresInHours
	if expiresInHours <= 0 || expiresInHours > 24 {
		expiresInHours = 24
	}
	share, err := manager.CreateBackupShare(ctx, cloudsync.BackupShareCreateInput{
		BackupID:       item.ID,
		ExpiresInHours: expiresInHours,
		Note:           strings.TrimSpace(input.Note),
	})
	if err != nil {
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, fmt.Sprintf("生成流转分享失败: %v", err))
		return ProfileTransferShareCreateResult{}, err
	}
	shareURL := share.ShareURL
	if status, statusErr := manager.GetStatus(); statusErr == nil {
		if deepLink := buildProfileTransferShareDeepLink(status.ServerURL, share.Code); deepLink != "" {
			shareURL = deepLink
		}
	}
	a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "done", 100, "实例流转分享已生成")
	return ProfileTransferShareCreateResult{
		Share:         share.Share,
		Backup:        share.Backup,
		Code:          share.Code,
		ShareURL:      shareURL,
		DirectURL:     share.DirectURL,
		ExpiresAt:     share.ExpiresAt,
		LocalPath:     zipPath,
		ProfileBackup: profileResult,
		Message:       "实例流转分享已生成",
	}, nil
}

func (a *App) CloudSyncResolveProfileTransferShare(input ProfileTransferShareResolveInput) (ProfileTransferShareResolveResult, error) {
	manager := a.ensureCloudSyncManager()
	ctx, cancel := a.operationContext(45 * time.Second)
	defer cancel()
	target, err := a.resolveProfileTransferShareTarget(input.ShareText, input.ServerURL)
	if err != nil {
		return ProfileTransferShareResolveResult{}, err
	}
	resolved, err := manager.ResolveBackupShare(ctx, cloudsync.BackupShareResolveInput{
		ServerURL: target.ServerURL,
		Code:      target.Code,
	})
	if err != nil {
		return ProfileTransferShareResolveResult{}, profileTransferShareReceiveError(err)
	}
	if err := validateProfileTransferShareState(resolved.Share); err != nil {
		return ProfileTransferShareResolveResult{}, err
	}
	if err := validateProfileTransferShareBackup(resolved.Backup); err != nil {
		return ProfileTransferShareResolveResult{}, err
	}
	return ProfileTransferShareResolveResult{
		Share:      resolved.Share,
		Backup:     resolved.Backup,
		ServerURL:  target.ServerURL,
		Code:       target.Code,
		ServerTime: resolved.ServerTime,
		Message:    "流转分享解析通过",
	}, nil
}

func (a *App) CloudSyncPrepareProfileTransferShareRestore(input ProfileTransferSharePrepareRestoreInput) (ProfileBackupActionResult, error) {
	manager := a.ensureCloudSyncManager()
	ctx, cancel := a.operationContext(5 * time.Minute)
	defer cancel()
	a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "starting", 0, "准备接收实例流转分享...")

	target, err := a.resolveProfileTransferShareTarget(input.ShareText, input.ServerURL)
	if err != nil {
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, err.Error())
		return ProfileBackupActionResult{}, err
	}
	resolved, err := manager.ResolveBackupShare(ctx, cloudsync.BackupShareResolveInput{
		ServerURL: target.ServerURL,
		Code:      target.Code,
	})
	if err != nil {
		receiveErr := profileTransferShareReceiveError(err)
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, receiveErr.Error())
		return ProfileBackupActionResult{}, receiveErr
	}
	if err := validateProfileTransferShareState(resolved.Share); err != nil {
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, err.Error())
		return ProfileBackupActionResult{}, err
	}
	if err := validateProfileTransferShareBackup(resolved.Backup); err != nil {
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, err.Error())
		return ProfileBackupActionResult{}, err
	}
	download, err := manager.DownloadBackupShare(ctx, cloudsync.BackupShareDownloadInput{
		ServerURL: target.ServerURL,
		Code:      target.Code,
	}, a.cloudSyncTransferBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "downloading", 5, 82, "正在下载实例流转包"))
	if err != nil {
		receiveErr := profileTransferShareReceiveError(err)
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, receiveErr.Error())
		return ProfileBackupActionResult{}, receiveErr
	}
	if err := validateProfileTransferShareBackup(download.Backup); err != nil {
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, err.Error())
		return ProfileBackupActionResult{}, err
	}
	a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "verifying", 86, "正在校验实例流转包...")
	if err := verifyCloudSyncBackupChecksum(download.LocalPath, download.Backup.ChecksumSHA256); err != nil {
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, fmt.Sprintf("实例流转包校验失败: %v", err))
		return ProfileBackupActionResult{}, err
	}
	summary, err := readProfileBackupSummary(download.LocalPath)
	if err != nil {
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, fmt.Sprintf("实例流转包校验失败: %v", err))
		return ProfileBackupActionResult{}, err
	}
	profiles, err := readProfileBackupProfileSummaries(download.LocalPath)
	if err != nil {
		a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "error", 100, fmt.Sprintf("实例流转包解析失败: %v", err))
		return ProfileBackupActionResult{}, err
	}
	a.cloudSyncEmitBackupTypeProgress(cloudSyncBackupTypeProfileTransfer, "done", 100, "实例流转包已下载并校验通过")
	return ProfileBackupActionResult{
		Cancelled:          false,
		Message:            "实例流转包已下载并校验通过",
		ZipPath:            download.LocalPath,
		CreatedAt:          summary.CreatedAt,
		ProfileCount:       summary.ProfileCount,
		CookieProfileCount: summary.CookieProfileCount,
		Summary:            summary,
		Profiles:           profiles,
	}, nil
}

func (a *App) resolveProfileTransferShareTarget(shareText string, fallbackServerURL string) (profileTransferShareTarget, error) {
	text := strings.TrimSpace(shareText)
	if text == "" {
		return profileTransferShareTarget{}, fmt.Errorf("请粘贴流转分享链接或授权码")
	}
	var parseErr error
	serverURLFromText := ""
	for _, candidate := range profileTransferShareCandidates(text) {
		target, ok, err := parseProfileTransferShareURL(candidate)
		if err != nil {
			if parseErr == nil {
				parseErr = err
			}
			continue
		}
		if !ok {
			if serverURLFromText == "" {
				serverURLFromText = profileTransferServerURLCandidate(candidate)
			}
			continue
		}
		if strings.TrimSpace(target.ServerURL) == "" {
			target.ServerURL = strings.TrimSpace(fallbackServerURL)
		}
		return normalizeProfileTransferShareTarget(target)
	}
	serverURL := strings.TrimSpace(fallbackServerURL)
	if serverURL == "" {
		serverURL = serverURLFromText
	}
	if serverURL == "" {
		status, _ := a.ensureCloudSyncManager().GetStatus()
		serverURL = strings.TrimSpace(status.ServerURL)
	}
	code := extractProfileTransferShareCode(text)
	if code == "" {
		if parseErr != nil {
			return profileTransferShareTarget{}, parseErr
		}
		code = text
	}
	return normalizeProfileTransferShareTarget(profileTransferShareTarget{
		ServerURL: serverURL,
		Code:      code,
	})
}

func parseProfileTransferShareURL(text string) (profileTransferShareTarget, bool, error) {
	parsed, err := url.Parse(normalizeProfileTransferShareCandidate(text))
	if err != nil || parsed.Scheme == "" {
		return profileTransferShareTarget{}, false, nil
	}
	if strings.EqualFold(parsed.Scheme, "trace-browser") {
		if !isProfileTransferURLAction(parsed) {
			return profileTransferShareTarget{}, false, nil
		}
		query := profileTransferURLValues(parsed)
		return profileTransferShareTarget{
			ServerURL: profileTransferQueryValue(query, "server", "serverURL", "serverUrl", "server_url"),
			Code:      profileTransferQueryValue(query, "code", "shareCode", "share_code", "ticket"),
		}, true, nil
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return profileTransferShareTarget{}, false, nil
	}
	query := profileTransferURLValues(parsed)
	if code := profileTransferQueryValue(query, "code", "shareCode", "share_code", "ticket"); code != "" {
		serverURL := profileTransferQueryValue(query, "server", "serverURL", "serverUrl", "server_url")
		if strings.TrimSpace(serverURL) == "" {
			serverURL = profileTransferURLBase(*parsed, "")
		}
		return profileTransferShareTarget{ServerURL: serverURL, Code: code}, true, nil
	}
	if target, ok, err := parseProfileTransferSharePath(*parsed, parsed.Path); ok || err != nil {
		return target, ok, err
	}
	if target, ok, err := parseProfileTransferShareFragmentPath(*parsed); ok || err != nil {
		return target, ok, err
	}
	return profileTransferShareTarget{}, false, nil
}

func buildProfileTransferShareDeepLink(serverURL string, code string) string {
	code = strings.TrimSpace(code)
	serverURL = strings.TrimSpace(serverURL)
	if code == "" || serverURL == "" {
		return ""
	}
	if normalized, err := cloudsync.NormalizeServerURL(serverURL); err == nil {
		serverURL = normalized
	}
	deepLink := url.URL{Scheme: "trace-browser", Host: "profile-transfer"}
	query := deepLink.Query()
	query.Set("code", code)
	query.Set("server", serverURL)
	deepLink.RawQuery = query.Encode()
	return deepLink.String()
}

func profileTransferShareCandidates(text string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, 4)
	add := func(value string) {
		value = normalizeProfileTransferShareCandidate(value)
		if value == "" {
			return
		}
		if _, ok := seen[value]; ok {
			return
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	add(text)
	for _, match := range profileTransferShareURLPattern.FindAllString(text, -1) {
		add(match)
	}
	for _, line := range strings.FieldsFunc(text, func(r rune) bool {
		return r == '\r' || r == '\n' || r == '\t'
	}) {
		add(line)
	}
	for _, field := range strings.Fields(text) {
		add(field)
	}
	return out
}

func normalizeProfileTransferShareCandidate(value string) string {
	return strings.Trim(strings.TrimSpace(value), " \t\r\n\"'`<>[]{}()（）【】「」『』，,。.;；")
}

func isProfileTransferURLAction(parsed *url.URL) bool {
	if parsed == nil {
		return false
	}
	action := strings.Trim(strings.TrimSpace(parsed.Host+parsed.Path), "/")
	if action == "" && parsed.Opaque != "" {
		action = parsed.Opaque
		if idx := strings.IndexAny(action, "?#"); idx >= 0 {
			action = action[:idx]
		}
		action = strings.Trim(action, "/")
	}
	return strings.EqualFold(action, "profile-transfer")
}

func profileTransferURLValues(parsed *url.URL) url.Values {
	values := url.Values{}
	if parsed == nil {
		return values
	}
	for key, list := range parsed.Query() {
		for _, value := range list {
			values.Add(key, value)
		}
	}
	fragment := strings.TrimSpace(parsed.Fragment)
	if fragment == "" {
		return values
	}
	if fragmentParsed, err := url.Parse(fragment); err == nil {
		for key, list := range fragmentParsed.Query() {
			for _, value := range list {
				values.Add(key, value)
			}
		}
	}
	if idx := strings.Index(fragment, "?"); idx >= 0 && idx+1 < len(fragment) {
		if query, err := url.ParseQuery(fragment[idx+1:]); err == nil {
			for key, list := range query {
				for _, value := range list {
					values.Add(key, value)
				}
			}
		}
	} else if strings.Contains(fragment, "=") {
		if query, err := url.ParseQuery(fragment); err == nil {
			for key, list := range query {
				for _, value := range list {
					values.Add(key, value)
				}
			}
		}
	}
	return values
}

func profileTransferQueryValue(values url.Values, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(values.Get(key)); value != "" {
			return value
		}
	}
	for actualKey, list := range values {
		for _, expectedKey := range keys {
			if !strings.EqualFold(actualKey, expectedKey) {
				continue
			}
			for _, value := range list {
				if trimmed := strings.TrimSpace(value); trimmed != "" {
					return trimmed
				}
			}
		}
	}
	return ""
}

func parseProfileTransferSharePath(parsed url.URL, pathValue string) (profileTransferShareTarget, bool, error) {
	pathValue = strings.TrimSpace(pathValue)
	if pathValue == "" {
		return profileTransferShareTarget{}, false, nil
	}
	markers := []string{
		"/v1/sync/shares/",
		"/sync/shares/",
		"/profile-transfer/",
		"/shares/",
		"/share/",
	}
	lowerPath := strings.ToLower(pathValue)
	for _, marker := range markers {
		idx := strings.Index(lowerPath, marker)
		if idx < 0 {
			continue
		}
		rest := strings.TrimPrefix(pathValue[idx+len(marker):], "/")
		if rest == "" {
			return profileTransferShareTarget{}, true, fmt.Errorf("分享链接缺少授权码")
		}
		codePart := strings.Split(rest, "/")[0]
		code, err := url.PathUnescape(codePart)
		if err != nil {
			return profileTransferShareTarget{}, true, err
		}
		return profileTransferShareTarget{
			ServerURL: profileTransferURLBase(parsed, pathValue[:idx]),
			Code:      code,
		}, true, nil
	}
	return profileTransferShareTarget{}, false, nil
}

func parseProfileTransferShareFragmentPath(parsed url.URL) (profileTransferShareTarget, bool, error) {
	fragment := strings.TrimSpace(parsed.Fragment)
	if fragment == "" {
		return profileTransferShareTarget{}, false, nil
	}
	pathValue := fragment
	if idx := strings.Index(pathValue, "?"); idx >= 0 {
		pathValue = pathValue[:idx]
	}
	pathValue = strings.TrimPrefix(pathValue, "#")
	if !strings.HasPrefix(pathValue, "/") {
		pathValue = "/" + pathValue
	}
	return parseProfileTransferSharePath(parsed, pathValue)
}

func profileTransferURLBase(parsed url.URL, basePath string) string {
	parsed.Path = strings.TrimRight(basePath, "/")
	parsed.RawPath = ""
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return strings.TrimRight(parsed.String(), "/")
}

func profileTransferServerURLCandidate(text string) string {
	parsed, err := url.Parse(normalizeProfileTransferShareCandidate(text))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	return profileTransferURLBase(*parsed, parsed.Path)
}

func extractProfileTransferShareCode(text string) string {
	for _, candidate := range profileTransferShareCandidates(text) {
		if code := profileTransferShareCodePattern.FindString(candidate); code != "" {
			return code
		}
	}
	trimmed := normalizeProfileTransferShareCandidate(text)
	if trimmed == "" || strings.Contains(trimmed, "://") || strings.ContainsAny(trimmed, " \t\r\n") {
		return ""
	}
	return trimmed
}

func normalizeProfileTransferShareTarget(target profileTransferShareTarget) (profileTransferShareTarget, error) {
	serverURL, err := cloudsync.NormalizeServerURL(target.ServerURL)
	if err != nil {
		return profileTransferShareTarget{}, fmt.Errorf("分享链接缺少同步服务地址，请粘贴完整分享链接")
	}
	code := strings.TrimSpace(target.Code)
	if code == "" {
		return profileTransferShareTarget{}, fmt.Errorf("分享链接缺少授权码")
	}
	return profileTransferShareTarget{ServerURL: serverURL, Code: code}, nil
}

func validateProfileTransferShareBackup(backup cloudsync.BackupItem) error {
	if backup.BackupType != "" && backup.BackupType != cloudSyncBackupTypeProfileTransfer {
		return fmt.Errorf("该分享不是实例流转分享")
	}
	if strings.TrimSpace(backup.PackageFormat) != "" && backup.PackageFormat != profileBackupFormat {
		return fmt.Errorf("该分享不是有效的实例备份包")
	}
	if backup.Encrypted {
		return fmt.Errorf("该分享包已加密，无法跨账号接收")
	}
	return nil
}

func validateProfileTransferShareState(share cloudsync.BackupShareItem) error {
	status := normalizeProfileTransferShareStatus(share.EffectiveStatus)
	if status == "" {
		status = normalizeProfileTransferShareStatus(share.Status)
	}
	switch status {
	case "", "active", "ready", "valid", "available", "unused", "pending":
		if strings.TrimSpace(share.RevokedAt) != "" {
			return fmt.Errorf("流转分享已被撤销，请让分享方重新生成分享")
		}
		if strings.TrimSpace(share.UsedAt) != "" {
			return fmt.Errorf("流转分享次数已消耗完，请让分享方重新生成分享")
		}
		if profileTransferShareExpired(share.ExpiresAt) {
			return fmt.Errorf("流转分享已失效%s，请让分享方重新生成分享", profileTransferShareTimeSuffix("，过期时间", share.ExpiresAt))
		}
		return nil
	case "expired", "expire", "timeout", "timed_out":
		return fmt.Errorf("流转分享已失效%s，请让分享方重新生成分享", profileTransferShareTimeSuffix("，过期时间", share.ExpiresAt))
	case "used", "consumed", "downloaded", "exhausted", "limit_exceeded", "download_limit_reached", "max_downloads_reached":
		return fmt.Errorf("流转分享次数已消耗完%s，请让分享方重新生成分享", profileTransferShareTimeSuffix("，使用时间", share.UsedAt))
	case "revoked", "recalled", "cancelled", "canceled", "disabled":
		return fmt.Errorf("流转分享已被撤销%s，请让分享方重新生成分享", profileTransferShareTimeSuffix("，撤销时间", share.RevokedAt))
	case "deleted", "removed":
		return fmt.Errorf("流转分享已删除或不存在，请确认授权码是否正确")
	default:
		if strings.Contains(status, "expire") {
			return fmt.Errorf("流转分享已失效%s，请让分享方重新生成分享", profileTransferShareTimeSuffix("，过期时间", share.ExpiresAt))
		}
		if strings.Contains(status, "used") || strings.Contains(status, "consume") || strings.Contains(status, "limit") || strings.Contains(status, "exhaust") {
			return fmt.Errorf("流转分享次数已消耗完%s，请让分享方重新生成分享", profileTransferShareTimeSuffix("，使用时间", share.UsedAt))
		}
		if strings.Contains(status, "revoke") || strings.Contains(status, "cancel") || strings.Contains(status, "disable") {
			return fmt.Errorf("流转分享已被撤销%s，请让分享方重新生成分享", profileTransferShareTimeSuffix("，撤销时间", share.RevokedAt))
		}
		return fmt.Errorf("流转分享当前不可用（状态：%s），请让分享方重新生成分享", status)
	}
}

func profileTransferShareReceiveError(err error) error {
	if err == nil {
		return nil
	}
	var apiErr *cloudsync.APIError
	if errors.As(err, &apiErr) {
		if message := profileTransferShareUserMessage(apiErr.Message, apiErr.StatusCode); message != "" {
			return errors.New(message)
		}
	}
	if message := profileTransferShareUserMessage(err.Error(), 0); message != "" {
		return errors.New(message)
	}
	return err
}

func profileTransferShareUserMessage(message string, statusCode int) string {
	normalized := strings.ToLower(strings.TrimSpace(message))
	switch {
	case normalized == "" && statusCode == 404:
		return "流转分享不存在或授权码不正确，请确认分享链接是否完整"
	case normalized == "":
		return ""
	case strings.Contains(normalized, "expired") || strings.Contains(normalized, "expire") || strings.Contains(normalized, "过期") || strings.Contains(normalized, "失效"):
		return "流转分享已失效或已过期，请让分享方重新生成分享"
	case strings.Contains(normalized, "already used") ||
		strings.Contains(normalized, "used") ||
		strings.Contains(normalized, "consumed") ||
		strings.Contains(normalized, "download limit") ||
		strings.Contains(normalized, "limit exceeded") ||
		strings.Contains(normalized, "exhausted") ||
		strings.Contains(normalized, "已使用") ||
		strings.Contains(normalized, "次数") ||
		strings.Contains(normalized, "消耗"):
		return "流转分享次数已消耗完，每个分享只能接收一次，请让分享方重新生成分享"
	case strings.Contains(normalized, "revoked") || strings.Contains(normalized, "recalled") || strings.Contains(normalized, "cancel") || strings.Contains(normalized, "撤销") || strings.Contains(normalized, "取消"):
		return "流转分享已被撤销，请让分享方重新生成分享"
	case strings.Contains(normalized, "not found") || strings.Contains(normalized, "404") || strings.Contains(normalized, "不存在"):
		return "流转分享不存在或授权码不正确，请确认分享链接是否完整"
	case strings.Contains(normalized, "invalid") || strings.Contains(normalized, "bad code") || strings.Contains(normalized, "无效"):
		return "流转分享授权码无效，请确认分享链接是否完整"
	default:
		return "sync-server 返回：" + strings.TrimSpace(message)
	}
}

func normalizeProfileTransferShareStatus(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.ReplaceAll(value, "-", "_")
	value = strings.ReplaceAll(value, " ", "_")
	return value
}

func profileTransferShareExpired(value string) bool {
	t, ok := parseProfileTransferShareTime(value)
	return ok && time.Now().After(t)
}

func profileTransferShareTimeSuffix(label string, value string) string {
	t, ok := parseProfileTransferShareTime(value)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%s：%s", label, t.Local().Format("2006-01-02 15:04"))
}

func parseProfileTransferShareTime(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, value); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func (a *App) exportPlainCookiesForTransferProfiles(profiles []BrowserProfile) map[string]string {
	out := make(map[string]string)
	for i, profile := range profiles {
		profileID := strings.TrimSpace(profile.ProfileId)
		if profileID == "" {
			continue
		}
		meta := &profileBackupProgressMeta{
			ProfileID:   profile.ProfileId,
			ProfileName: profile.ProfileName,
			Index:       i + 1,
			Total:       len(profiles),
		}
		a.emitProfileBackupProgress("preparing", 2+int(float64(i)/float64(len(profiles))*3), fmt.Sprintf("正在导出明文 Cookie 快照：%s", profileBackupDisplayName(profile.ProfileName, profile.ProfileId)), meta)
		content, err := a.exportPlainCookiesForTransferProfile(profileID)
		if err != nil || !profileBackupPlainCookieHasEntries(content) {
			continue
		}
		out[profileID] = content
	}
	return out
}

func (a *App) exportPlainCookiesForTransferProfile(profileID string) (string, error) {
	started, err := a.browserInstanceStartInternal(profileID, profileBackupPlainCookieReplayLaunchArgs(), []string{"about:blank"}, true, false, 0)
	if err != nil {
		return "", err
	}
	defer func() {
		_, _ = a.BrowserInstanceStop(profileID)
	}()
	return a.BrowserExportCookies(started.ProfileId)
}

func runningProfileNames(profiles []BrowserProfile) []string {
	out := make([]string, 0)
	for _, profile := range profiles {
		if !profile.Running {
			continue
		}
		name := strings.TrimSpace(profile.ProfileName)
		if name == "" {
			name = strings.TrimSpace(profile.ProfileId)
		}
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

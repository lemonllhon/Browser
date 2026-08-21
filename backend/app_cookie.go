package backend

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"trace-browser/backend/internal/logger"

	"github.com/gorilla/websocket"
)

// ============================================================================
// Cookie 管理 API（通过 CDP）
// ============================================================================

// CookieInfo 表示单条浏览器 Cookie
type CookieInfo struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain"`
	Path     string  `json:"path"`
	Expires  float64 `json:"expires"`
	HttpOnly bool    `json:"httpOnly"`
	Secure   bool    `json:"secure"`
	SameSite string  `json:"sameSite"`
}

// browserCookieJSON is compatible with the cookie array exported by browser
// extensions. The optional fields are pointers so that session cookies can
// keep the same shape as the source format (without an expirationDate).
type browserCookieJSON struct {
	Domain         string   `json:"domain"`
	ExpirationDate *float64 `json:"expirationDate,omitempty"`
	HostOnly       *bool    `json:"hostOnly,omitempty"`
	HttpOnly       bool     `json:"httpOnly"`
	Name           string   `json:"name"`
	Path           string   `json:"path"`
	SameSite       *string  `json:"sameSite"`
	Secure         bool     `json:"secure"`
	Session        bool     `json:"session"`
	StoreID        *string  `json:"storeId"`
	Value          string   `json:"value"`
}

type CookieImportResult struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
}

// cdpTarget 表示 /json 接口返回的调试目标
type cdpTarget struct {
	Id                   string `json:"id"`
	Title                string `json:"title"`
	Url                  string `json:"url"`
	Attached             bool   `json:"attached"`
	WebSocketDebuggerUrl string `json:"webSocketDebuggerUrl"`
	Type                 string `json:"type"`
}

type cdpBrowserVersion struct {
	WebSocketDebuggerUrl string `json:"webSocketDebuggerUrl"`
}

// cdpMessage 是 CDP 协议消息结构
type cdpMessage struct {
	Id        int            `json:"id"`
	Method    string         `json:"method,omitempty"`
	Params    map[string]any `json:"params,omitempty"`
	SessionID string         `json:"sessionId,omitempty"`
}

// cdpResponse 是 CDP 协议响应结构
type cdpResponse struct {
	Id        int            `json:"id"`
	SessionID string         `json:"sessionId,omitempty"`
	Result    map[string]any `json:"result,omitempty"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// cdpCall 向指定 debugPort 发送单次 CDP 命令并返回 result 字段
func cdpCall(debugPort int, method string, params map[string]any) (map[string]any, error) {
	// 1. 获取 WebSocket 调试地址
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/json", debugPort))
	if err != nil {
		return nil, fmt.Errorf("CDP /json 请求失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	var targets []cdpTarget
	if err := json.Unmarshal(body, &targets); err != nil || len(targets) == 0 {
		return nil, fmt.Errorf("CDP targets 解析失败或为空")
	}

	wsURL := ""
	for _, t := range targets {
		if t.Type == "page" && t.WebSocketDebuggerUrl != "" {
			wsURL = t.WebSocketDebuggerUrl
			break
		}
	}
	if wsURL == "" && targets[0].WebSocketDebuggerUrl != "" {
		wsURL = targets[0].WebSocketDebuggerUrl
	}
	if wsURL == "" {
		return nil, fmt.Errorf("未找到可用的 WebSocket 调试地址")
	}

	// 2. 建立 WebSocket 连接
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("WebSocket 连接失败: %w", err)
	}
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	// 3. 发送 CDP 命令
	msg := cdpMessage{Id: 1, Method: method, Params: params}
	if err := conn.WriteJSON(msg); err != nil {
		return nil, fmt.Errorf("CDP 命令发送失败: %w", err)
	}

	// 4. 等待响应
	var cdpResp cdpResponse
	if err := conn.ReadJSON(&cdpResp); err != nil {
		return nil, fmt.Errorf("CDP 响应读取失败: %w", err)
	}
	if cdpResp.Error != nil {
		return nil, fmt.Errorf("CDP 错误: %s", cdpResp.Error.Message)
	}
	return cdpResp.Result, nil
}

func cdpBrowserCall(debugPort int, method string, params map[string]any) error {
	_, err := cdpBrowserCallResult(debugPort, method, params)
	return err
}

func cdpBrowserCallResult(debugPort int, method string, params map[string]any) (map[string]any, error) {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json/version", debugPort))
	if err != nil {
		return nil, fmt.Errorf("CDP /json/version 请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var version cdpBrowserVersion
	if err := json.Unmarshal(body, &version); err != nil {
		return nil, fmt.Errorf("CDP browser target 解析失败: %w", err)
	}
	wsURL := strings.TrimSpace(version.WebSocketDebuggerUrl)
	if wsURL == "" {
		return nil, fmt.Errorf("未找到浏览器级 WebSocket 调试地址")
	}

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("浏览器级 WebSocket 连接失败: %w", err)
	}
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))

	msg := cdpMessage{Id: 1, Method: method, Params: params}
	if err := conn.WriteJSON(msg); err != nil {
		return nil, fmt.Errorf("浏览器级 CDP 命令发送失败: %w", err)
	}

	var cdpResp cdpResponse
	if err := conn.ReadJSON(&cdpResp); err != nil {
		// Browser.close 可能会直接关闭 websocket，视为成功。
		if strings.EqualFold(method, "Browser.close") {
			return nil, nil
		}
		return nil, fmt.Errorf("浏览器级 CDP 响应读取失败: %w", err)
	}
	if cdpResp.Error != nil {
		return nil, fmt.Errorf("浏览器级 CDP 错误: %s", cdpResp.Error.Message)
	}
	return cdpResp.Result, nil
}

// getDebugPort 获取运行中实例的调试端口
func (a *App) getDebugPort(profileId string) (int, error) {
	profileId = strings.TrimSpace(profileId)
	if profileId == "" {
		return 0, fmt.Errorf("profile id is required")
	}
	if a == nil || a.browserMgr == nil {
		return 0, fmt.Errorf("browser manager is not initialized")
	}

	a.refreshBrowserProfileSharedRuntimeOverlay()
	a.browserMgr.Mutex.Lock()
	defer a.browserMgr.Mutex.Unlock()
	profile, exists := a.browserMgr.Profiles[profileId]
	if !exists {
		return 0, fmt.Errorf("profile not found: %s", profileId)
	}
	if !profile.Running {
		return 0, fmt.Errorf("实例未运行")
	}
	if profile.DebugPort == 0 || !profile.DebugReady {
		return 0, fmt.Errorf("实例调试接口尚未就绪，请稍后重试")
	}
	return profile.DebugPort, nil
}

// BrowserGetCookies 通过 CDP 获取实例所有 Cookie
func (a *App) BrowserGetCookies(profileId string) ([]CookieInfo, error) {
	debugPort, err := a.getDebugPort(profileId)
	if err != nil {
		return nil, err
	}

	result, err := cdpCall(debugPort, "Network.getAllCookies", nil)
	if err != nil {
		return nil, err
	}

	cookiesRaw, ok := result["cookies"]
	if !ok {
		return []CookieInfo{}, nil
	}

	// 通过 JSON 二次解析
	data, _ := json.Marshal(cookiesRaw)
	var cookies []CookieInfo
	if err := json.Unmarshal(data, &cookies); err != nil {
		return nil, fmt.Errorf("Cookie 解析失败: %w", err)
	}
	return cookies, nil
}

// BrowserClearCookies 清理实例 Cookie。
// 实例运行且调试接口就绪时通过 CDP 清除 Cookie；实例未运行时清空该实例用户数据目录。
func (a *App) BrowserClearCookies(profileId string) error {
	profileId = strings.TrimSpace(profileId)
	if profileId == "" {
		return fmt.Errorf("profile id is required")
	}
	if a == nil || a.browserMgr == nil {
		return fmt.Errorf("browser manager is not initialized")
	}

	a.refreshBrowserProfileSharedRuntimeOverlay()
	a.browserMgr.Mutex.Lock()
	profile, exists := a.browserMgr.Profiles[profileId]
	if !exists || profile == nil {
		a.browserMgr.Mutex.Unlock()
		return fmt.Errorf("profile not found: %s", profileId)
	}
	snapshot := *profile
	a.browserMgr.Mutex.Unlock()

	if !snapshot.Running {
		if err := a.clearStoppedProfileUserData(&snapshot); err != nil {
			return err
		}
		a.emitBrowserCookiesUpdated(profileId)
		a.emitProfileDataUpdated()
		return nil
	}

	debugPort, err := a.getDebugPort(profileId)
	if err != nil {
		return err
	}
	if _, err := cdpCall(debugPort, "Network.clearBrowserCookies", nil); err != nil {
		return err
	}
	a.emitBrowserCookiesUpdated(profileId)
	return nil
}

func (a *App) clearStoppedProfileUserData(profile *BrowserProfile) error {
	userDataDir, err := a.safeProfileUserDataDir(profile)
	if err != nil {
		return err
	}
	if userDataDir == "" {
		return nil
	}
	if err := os.MkdirAll(userDataDir, 0755); err != nil {
		return fmt.Errorf("创建实例用户数据目录失败: %w", err)
	}
	entries, err := os.ReadDir(userDataDir)
	if err != nil {
		return fmt.Errorf("读取实例用户数据目录失败: %w", err)
	}
	for _, entry := range entries {
		target := filepath.Join(userDataDir, entry.Name())
		if err := os.RemoveAll(target); err != nil {
			return fmt.Errorf("清理实例用户数据失败: %w", err)
		}
	}
	if err := a.resetStoppedProfileFingerprint(profile.ProfileId); err != nil {
		return fmt.Errorf("重置实例指纹失败: %w", err)
	}
	logger.New("Browser").Info("未运行实例用户数据目录已清空并重置指纹", logger.F("profile_id", profile.ProfileId), logger.F("path", userDataDir))
	return nil
}

func (a *App) resetStoppedProfileFingerprint(profileId string) error {
	if a == nil || a.browserMgr == nil {
		return fmt.Errorf("browser manager is not initialized")
	}
	if err := a.refreshConfigCacheFromDiskIfPresent(); err != nil {
		return fmt.Errorf("重载浏览器配置失败: %w", err)
	}
	a.refreshBrowserProfileConfigCacheFromStore()
	defaultArgs := []string{}
	if a.config != nil {
		defaultArgs = append(defaultArgs, a.config.Browser.DefaultFingerprintArgs...)
	} else if a.browserMgr.Config != nil {
		defaultArgs = append(defaultArgs, a.browserMgr.Config.Browser.DefaultFingerprintArgs...)
	}
	nextArgs := regenerateFingerprintArgsFromConfig(defaultArgs)

	a.browserMgr.Mutex.Lock()
	defer a.browserMgr.Mutex.Unlock()
	profile, ok := a.browserMgr.Profiles[profileId]
	if !ok || profile == nil {
		return fmt.Errorf("profile not found: %s", profileId)
	}
	// 清空用户数据只重置指纹身份。实例已明确选择的地区国家属于用户配置，
	// 必须连同其语言和时区联动保留；原本未指定地区时继续使用默认/自动逻辑。
	nextArgs = preserveExplicitFingerprintRegion(nextArgs, profile.FingerprintArgs)
	profile.FingerprintArgs = nextArgs
	profile.UpdatedAt = time.Now().Format(time.RFC3339)
	if a.browserMgr.ProfileDAO != nil {
		if err := a.browserMgr.ProfileDAO.Upsert(profile); err != nil {
			return err
		}
		return nil
	}
	if err := a.browserMgr.SaveProfiles(); err != nil {
		return err
	}
	return nil
}

func parseNetscapeCookies(text string) ([]CookieInfo, int, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	cookies := make([]CookieInfo, 0)
	skipped := 0
	for idx, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(raw, "\t")
		if len(parts) < 7 {
			parts = strings.Fields(raw)
		}
		if len(parts) < 7 {
			skipped++
			continue
		}

		expires := float64(0)
		if parts[4] != "" {
			var parsed int64
			if _, err := fmt.Sscanf(parts[4], "%d", &parsed); err != nil {
				return nil, skipped, fmt.Errorf("第 %d 行过期时间无效", idx+1)
			}
			expires = float64(parsed)
		}

		domain := strings.TrimSpace(parts[0])
		path := strings.TrimSpace(parts[2])
		name := strings.TrimSpace(parts[5])
		value := strings.Join(parts[6:], "\t")
		if domain == "" || path == "" || name == "" {
			skipped++
			continue
		}

		cookies = append(cookies, CookieInfo{
			Name:    name,
			Value:   value,
			Domain:  domain,
			Path:    path,
			Expires: expires,
			Secure:  strings.EqualFold(parts[3], "TRUE"),
		})
	}
	return cookies, skipped, nil
}

func parseBrowserCookieJSON(text string) ([]CookieInfo, int, error) {
	var source []browserCookieJSON
	if err := json.Unmarshal([]byte(text), &source); err != nil {
		var wrapper struct {
			Cookies []browserCookieJSON `json:"cookies"`
		}
		if wrapperErr := json.Unmarshal([]byte(text), &wrapper); wrapperErr == nil && wrapper.Cookies != nil {
			source = wrapper.Cookies
		} else {
			return nil, 0, fmt.Errorf("JSON Cookie 解析失败: %w", err)
		}
	}

	cookies := make([]CookieInfo, 0, len(source))
	skipped := 0
	for _, item := range source {
		domain := strings.TrimSpace(item.Domain)
		name := strings.TrimSpace(item.Name)
		if domain == "" || name == "" {
			skipped++
			continue
		}

		if item.HostOnly != nil {
			if *item.HostOnly {
				domain = strings.TrimPrefix(domain, ".")
			} else if !strings.HasPrefix(domain, ".") {
				domain = "." + domain
			}
		}

		sameSite, err := normalizeCookieSameSite(item.SameSite)
		if err != nil {
			skipped++
			continue
		}

		expires := float64(0)
		if !item.Session && item.ExpirationDate != nil {
			expires = *item.ExpirationDate
		}
		cookies = append(cookies, CookieInfo{
			Name:     name,
			Value:    item.Value,
			Domain:   domain,
			Path:     strings.TrimSpace(item.Path),
			Expires:  expires,
			HttpOnly: item.HttpOnly,
			Secure:   item.Secure,
			SameSite: sameSite,
		})
		if cookies[len(cookies)-1].Path == "" {
			cookies[len(cookies)-1].Path = "/"
		}
	}
	return cookies, skipped, nil
}

func normalizeCookieSameSite(value *string) (string, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return "", nil
	}
	switch strings.ToLower(strings.TrimSpace(*value)) {
	case "lax":
		return "Lax", nil
	case "strict":
		return "Strict", nil
	case "none", "no_restriction":
		return "None", nil
	default:
		return "", fmt.Errorf("不支持的 SameSite 值 %q", *value)
	}
}

func parseBrowserCookies(text string) ([]CookieInfo, int, error) {
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, "{") {
		return parseBrowserCookieJSON(trimmed)
	}
	return parseNetscapeCookies(text)
}

// BrowserImportCookies 导入 Netscape 或浏览器扩展 JSON 格式 Cookie 文本
func (a *App) BrowserImportCookies(profileId string, content string) (CookieImportResult, error) {
	debugPort, err := a.getDebugPort(profileId)
	if err != nil {
		return CookieImportResult{}, err
	}
	cookies, skipped, err := parseBrowserCookies(content)
	if err != nil {
		return CookieImportResult{}, err
	}
	if len(cookies) == 0 {
		return CookieImportResult{Skipped: skipped}, fmt.Errorf("未解析到可导入的 Cookie")
	}

	payload := make([]map[string]any, 0, len(cookies))
	now := float64(time.Now().Unix())
	for _, c := range cookies {
		item := map[string]any{
			"name":     c.Name,
			"value":    c.Value,
			"domain":   c.Domain,
			"path":     c.Path,
			"secure":   c.Secure,
			"httpOnly": c.HttpOnly,
		}
		if c.SameSite != "" {
			item["sameSite"] = c.SameSite
		}
		if c.Expires > now {
			item["expires"] = c.Expires
		}
		payload = append(payload, item)
	}

	if _, err := cdpCall(debugPort, "Network.setCookies", map[string]any{"cookies": payload}); err != nil {
		return CookieImportResult{}, err
	}
	a.emitBrowserCookiesUpdated(profileId)
	return CookieImportResult{Imported: len(payload), Skipped: skipped}, nil
}

func exportBrowserCookiesJSON(cookies []CookieInfo) (string, error) {
	items := make([]browserCookieJSON, 0, len(cookies))
	for _, cookie := range cookies {
		item := browserCookieJSON{
			Domain:   cookie.Domain,
			HostOnly: boolPtr(!strings.HasPrefix(cookie.Domain, ".")),
			HttpOnly: cookie.HttpOnly,
			Name:     cookie.Name,
			Path:     cookie.Path,
			Secure:   cookie.Secure,
			Session:  cookie.Expires <= 0,
			StoreID:  nil,
			Value:    cookie.Value,
		}
		if item.Path == "" {
			item.Path = "/"
		}
		if cookie.Expires > 0 {
			expirationDate := cookie.Expires
			item.ExpirationDate = &expirationDate
		}
		if sameSite := browserCookieJSONSameSite(cookie.SameSite); sameSite != "" {
			item.SameSite = &sameSite
		}
		items = append(items, item)
	}

	data, err := json.MarshalIndent(items, "", "    ")
	if err != nil {
		return "", fmt.Errorf("JSON Cookie 序列化失败: %w", err)
	}
	return string(data) + "\n", nil
}

func boolPtr(value bool) *bool {
	return &value
}

func browserCookieJSONSameSite(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "lax":
		return "lax"
	case "strict":
		return "strict"
	case "none", "no_restriction":
		return "no_restriction"
	default:
		return ""
	}
}

// BrowserExportCookies 导出 Netscape 格式 Cookie 字符串
func (a *App) BrowserExportCookies(profileId string) (string, error) {
	cookies, err := a.BrowserGetCookies(profileId)
	if err != nil {
		return "", err
	}

	var sb strings.Builder
	sb.WriteString("# Netscape HTTP Cookie File\n")
	sb.WriteString("# Generated by BrowserManager\n\n")

	for _, c := range cookies {
		includeSubdomains := "FALSE"
		if strings.HasPrefix(c.Domain, ".") {
			includeSubdomains = "TRUE"
		}
		secure := "FALSE"
		if c.Secure {
			secure = "TRUE"
		}
		expires := int64(c.Expires)
		if expires < 0 {
			expires = 0
		}
		sb.WriteString(fmt.Sprintf("%s\t%s\t%s\t%s\t%d\t%s\t%s\n",
			c.Domain, includeSubdomains, c.Path, secure, expires, c.Name, c.Value))
	}
	return sb.String(), nil
}

// BrowserExportCookiesJSON 导出浏览器扩展兼容的 JSON Cookie 数组。
func (a *App) BrowserExportCookiesJSON(profileId string) (string, error) {
	cookies, err := a.BrowserGetCookies(profileId)
	if err != nil {
		return "", err
	}
	return exportBrowserCookiesJSON(cookies)
}

func (a *App) ensureCookieExportAllowedBySync() error {
	if a == nil {
		return nil
	}
	status, err := a.ensureCloudSyncManager().GetStatus()
	if err != nil {
		return nil
	}
	if status.Configured && status.Authorized && !status.CanShareProfileTransfer {
		return fmt.Errorf("当前账号或设备未开通实例流转分享权限，无法导出 Cookie")
	}
	return nil
}

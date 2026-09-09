package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Lemon-mail（Xi-Mail，cloud-mail 二次开发版）邮箱服务来源。
//
// 单凭据链路（admin 邮箱 + 密码）：
//  1. 登录   POST {baseUrl}/api/login            {email, password} → data.token
//  2. 生成   POST {baseUrl}/api/user/add         {email, type: roleId, password}（每个地址一个独立用户）
//  3. 收件   GET  {baseUrl}/api/allEmail/list    ?accountEmail=<完整地址>&size=N（admin 权限全库查，code 字段为服务端解析的验证码）
//
// 配置来源：Designer 设置 lemonMailJson（节点 config 同名键可覆盖）。

func rpaDesignerMergedLemonMailConfig(runCtx *rpaDesignerRunContext, config map[string]any) map[string]any {
	out := map[string]any{}
	for _, value := range []any{
		rpaDesignerSettingAny(runCtx, "lemonMail"),
		rpaDesignerSettingAny(runCtx, "lemonMailJson"),
	} {
		for key, item := range rpaDesignerEmailAPIConfigFromAny(value) {
			out[key] = item
		}
	}
	for _, key := range []string{"lemonMailJson", "lemonMail"} {
		for name, item := range rpaDesignerEmailAPIConfigFromAny(config[key]) {
			if item == nil {
				continue
			}
			if text, ok := item.(string); ok && strings.TrimSpace(text) == "" {
				continue
			}
			out[name] = item
		}
	}
	for _, key := range []string{"baseUrl", "adminEmail", "adminPassword", "domain", "emailPassword", "roleId", "mailLimit", "timeoutMs", "pollIntervalMs"} {
		if item, exists := config[key]; exists && item != nil {
			if text, ok := item.(string); ok && strings.TrimSpace(text) == "" {
				continue
			}
			out[key] = item
		}
	}
	return out
}

func rpaDesignerLemonMailConfigMeaningful(service map[string]any) bool {
	if service == nil {
		return false
	}
	return strings.TrimSpace(firstNonEmptyString(service["baseUrl"], service["lemonMailBaseUrl"])) != "" &&
		strings.TrimSpace(firstNonEmptyString(service["adminEmail"], service["lemonMailAdminEmail"])) != ""
}

func rpaDesignerLemonMailValidate(service map[string]any) error {
	if strings.TrimSpace(firstNonEmptyString(service["baseUrl"], service["lemonMailBaseUrl"])) == "" {
		return fmt.Errorf("Lemon Mail 服务地址 baseUrl 为空或格式无效")
	}
	if strings.TrimSpace(firstNonEmptyString(service["adminEmail"], service["lemonMailAdminEmail"])) == "" {
		return fmt.Errorf("Lemon Mail 缺少管理员登录邮箱 adminEmail")
	}
	if strings.TrimSpace(firstNonEmptyString(service["adminPassword"], service["lemonMailAdminPassword"])) == "" {
		return fmt.Errorf("Lemon Mail 缺少管理员登录密码 adminPassword")
	}
	return nil
}

// rpaDesignerLemonMailRequest 执行一次 Lemon-mail API 调用并解包 result 信封（{code, message, data}）。
func rpaDesignerLemonMailRequest(ctx context.Context, service map[string]any, method, path string, payload any, query url.Values, token string) (map[string]any, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(firstNonEmptyString(service["baseUrl"], service["lemonMailBaseUrl"])), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("Lemon Mail baseUrl 为空")
	}
	endpoint := baseURL + "/" + strings.TrimLeft(path, "/")
	if query != nil && len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	var body io.Reader
	if payload != nil {
		body = strings.NewReader(rpaDesignerMarshalJSON(payload, "{}"))
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if strings.TrimSpace(token) != "" {
		req.Header.Set("Authorization", token)
	}
	client := &http.Client{Timeout: time.Duration(rpaDesignerConfigInt(service, "httpTimeoutMs", 30000)) * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("Lemon Mail 响应解析失败（HTTP %d）: %w", resp.StatusCode, err)
	}
	if envelope.Code != 0 && envelope.Code != 200 {
		return nil, fmt.Errorf("Lemon Mail %s %s 失败: %s", method, path, envelope.Message)
	}
	decoded := map[string]any{}
	if len(envelope.Data) > 0 {
		_ = json.Unmarshal(envelope.Data, &decoded)
	}
	return decoded, nil
}

// rpaDesignerLemonMailLogin 登录换取 JWT token。
func rpaDesignerLemonMailLogin(ctx context.Context, service map[string]any) (string, error) {
	decoded, err := rpaDesignerLemonMailRequest(ctx, service, http.MethodPost, "/api/login", map[string]any{
		"email":    strings.TrimSpace(firstNonEmptyString(service["adminEmail"], service["lemonMailAdminEmail"])),
		"password": firstNonEmptyString(service["adminPassword"], service["lemonMailAdminPassword"]),
	}, nil, "")
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(stringFromAny(decoded["token"]))
	if token == "" {
		return "", fmt.Errorf("Lemon Mail 登录成功但未返回 token")
	}
	return token, nil
}

// rpaDesignerLemonMailDomain 解析生成域名：配置 domain 优先，其次 adminEmail 的域名。
func rpaDesignerLemonMailDomain(service map[string]any) string {
	domain := strings.TrimSpace(firstNonEmptyString(service["domain"], service["lemonMailDomain"]))
	if domain != "" {
		return strings.TrimPrefix(strings.TrimPrefix(domain, "@"), ".")
	}
	adminEmail := strings.TrimSpace(firstNonEmptyString(service["adminEmail"], service["lemonMailAdminEmail"]))
	if index := strings.LastIndex(adminEmail, "@"); index >= 0 && index < len(adminEmail)-1 {
		return adminEmail[index+1:]
	}
	return ""
}

// rpaDesignerLemonMailCreate 生成一个新邮箱地址并在服务端注册（POST /api/user/add）。
func (a *App) rpaDesignerLemonMailCreate(ctx context.Context, service map[string]any, config map[string]any) (string, error) {
	if err := rpaDesignerLemonMailValidate(service); err != nil {
		return "", err
	}
	domain := rpaDesignerLemonMailDomain(service)
	if domain == "" {
		return "", fmt.Errorf("Lemon Mail 缺少生成域名 domain（或在 adminEmail 中可推导）")
	}
	localPrefix := strings.TrimSpace(firstNonEmptyString(config["localPartPrefix"], service["localPartPrefix"], "trace"))
	address := rpaDesignerRandomEmailAddress(localPrefix, domain)
	emailPassword := firstNonEmptyString(config["emailPassword"], service["emailPassword"], service["adminPassword"])
	roleId := rpaDesignerConfigInt(service, "roleId", rpaDesignerConfigInt(config, "roleId", 1))
	token, err := rpaDesignerLemonMailLogin(ctx, service)
	if err != nil {
		return "", err
	}
	if _, err := rpaDesignerLemonMailRequest(ctx, service, http.MethodPost, "/api/user/add", map[string]any{
		"email":    address,
		"type":     roleId,
		"password": emailPassword,
	}, nil, token); err != nil {
		// 地址已存在时换一个再试一次（随机碰撞）。
		if strings.Contains(err.Error(), "已被注册") || strings.Contains(err.Error(), "isRegAccount") {
			address = rpaDesignerRandomEmailAddress(localPrefix, domain)
			if _, err := rpaDesignerLemonMailRequest(ctx, service, http.MethodPost, "/api/user/add", map[string]any{
				"email": address, "type": roleId, "password": emailPassword,
			}, nil, token); err != nil {
				return "", err
			}
			return address, nil
		}
		return "", err
	}
	return address, nil
}

// rpaDesignerLemonMailListMessages 拉取目标地址的最新邮件，映射为通用消息形态。
func rpaDesignerLemonMailListMessages(ctx context.Context, service map[string]any, token, targetEmail string, config map[string]any) ([]interface{}, error) {
	query := url.Values{}
	query.Set("accountEmail", targetEmail)
	query.Set("size", fmt.Sprintf("%d", rpaDesignerConfigInt(config, "mailLimit", rpaDesignerConfigInt(service, "mailLimit", 20))))
	decoded, err := rpaDesignerLemonMailRequest(ctx, service, http.MethodGet, "/api/allEmail/list", nil, query, token)
	if err != nil {
		return nil, err
	}
	rawList, _ := decoded["list"].([]interface{})
	messages := make([]interface{}, 0, len(rawList))
	for _, item := range rawList {
		mapped := anyMapFromAny(item)
		// 归一为通用提取器认识的字段形态（sender/subject/text/code/time）。
		normalized := map[string]any{
			"sender":  firstNonEmptyString(mapped["sendEmail"], mapped["name"]),
			"subject": mapped["subject"],
			"text":    firstNonEmptyString(mapped["text"], mapped["content"]),
			"code":    mapped["code"],
			"time":    mapped["createTime"],
		}
		messages = append(messages, normalized)
	}
	return messages, nil
}

// rpaDesignerLemonMailWaitForCode 轮询 allEmail/list 直到提取到验证码或超时。
func (a *App) rpaDesignerLemonMailWaitForCode(ctx context.Context, service map[string]any, config map[string]any, session map[string]interface{}) (string, any, error) {
	if err := rpaDesignerLemonMailValidate(service); err != nil {
		return "", nil, err
	}
	targetEmail := rpaDesignerNormalizeEmailAddress(firstNonEmptyString(config["targetEmail"], session["address"], session["email"]))
	if targetEmail == "" {
		return "", nil, fmt.Errorf("Lemon Mail 查信需要目标邮箱地址")
	}
	token, err := rpaDesignerLemonMailLogin(ctx, service)
	if err != nil {
		return "", nil, err
	}
	timeoutMS := rpaDesignerConfigInt(config, "timeoutMs", rpaDesignerConfigInt(service, "timeoutMs", 120000))
	if timeoutMS <= 0 {
		timeoutMS = 120000
	}
	intervalMS := rpaDesignerConfigInt(config, "pollIntervalMs", rpaDesignerConfigInt(service, "pollIntervalMs", 5000))
	if intervalMS < 500 {
		intervalMS = 500
	}
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	var lastErr error
	for {
		if err := ctx.Err(); err != nil {
			return "", nil, err
		}
		messages, err := rpaDesignerLemonMailListMessages(ctx, service, token, targetEmail, config)
		if err == nil {
			if code, message := rpaDesignerExtractEmailCode(map[string]any{"messages": messages}, config, service); code != "" {
				return code, message, nil
			}
		} else {
			lastErr = err
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return "", nil, fmt.Errorf("Lemon Mail 等待验证码超时: %w", lastErr)
			}
			return "", nil, fmt.Errorf("Lemon Mail 等待验证码超时，未从邮箱 %s 中提取到验证码", targetEmail)
		}
		if err := rpaDesignerSleep(ctx, intervalMS); err != nil {
			return "", nil, err
		}
	}
}

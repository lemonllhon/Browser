package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Lemon Mail / Cloud Mail 服务来源。
//
// 管理员和普通用户共用同一条逻辑，只操作当前登录账号的 mailbox：
//   1. 登录     POST /api/login
//   2. 读取域名 GET  /api/setting/query
//   3. 建邮箱   POST /api/account/add（不创建独立 user）
//   4. 收件     GET  /api/email/list?accountId=...&type=0
//
// 配置使用 loginEmail/loginPassword。旧 adminEmail/adminPassword 仅兼容读取，
// 不写入默认模板、运行输出或错误详情。

func rpaDesignerMergedLemonMailConfig(runCtx *rpaDesignerRunContext, config map[string]any) map[string]any {
	out := map[string]any{}
	// Lemon Mail 配置属于 Email 节点；不从 Designer 全局 settings 读取。
	// runCtx 参数保留是为了兼容既有调用签名，生成阶段不使用全局配置。
	_ = runCtx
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
	for _, key := range []string{"baseUrl", "loginEmail", "loginPassword", "adminEmail", "adminPassword", "domains", "domain", "domainStrategy", "localPartMode", "localPartPrefix", "randomLength", "mailLimit", "timeoutMs", "pollIntervalMs", "accountId"} {
		if item, exists := config[key]; exists && item != nil {
			if text, ok := item.(string); ok && strings.TrimSpace(text) == "" {
				continue
			}
			out[key] = item
		}
	}
	return out
}

func rpaDesignerLemonMailLoginEmail(service map[string]any) string {
	return strings.TrimSpace(firstNonEmptyString(service["loginEmail"], service["adminEmail"], service["lemonMailAdminEmail"]))
}

func rpaDesignerLemonMailLoginPassword(service map[string]any) string {
	return firstNonEmptyString(service["loginPassword"], service["adminPassword"], service["lemonMailAdminPassword"])
}

func rpaDesignerLemonMailString(value any) string {
	if value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case int:
		return strconv.Itoa(typed)
	case int32:
		return strconv.FormatInt(int64(typed), 10)
	case int64:
		return strconv.FormatInt(typed, 10)
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case json.Number:
		return typed.String()
	default:
		return strings.TrimSpace(fmt.Sprint(value))
	}
}

func rpaDesignerLemonMailConfigMeaningful(service map[string]any) bool {
	return service != nil && strings.TrimSpace(firstNonEmptyString(service["baseUrl"], service["lemonMailBaseUrl"])) != "" && rpaDesignerLemonMailLoginEmail(service) != ""
}

func rpaDesignerLemonMailValidate(service map[string]any) error {
	if strings.TrimSpace(firstNonEmptyString(service["baseUrl"], service["lemonMailBaseUrl"])) == "" {
		return fmt.Errorf("Lemon Mail 服务地址 baseUrl 为空或格式无效")
	}
	if rpaDesignerLemonMailLoginEmail(service) == "" {
		return fmt.Errorf("Lemon Mail 缺少登录邮箱 loginEmail")
	}
	if rpaDesignerLemonMailLoginPassword(service) == "" {
		return fmt.Errorf("Lemon Mail 缺少登录密码 loginPassword")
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
		"email":    rpaDesignerLemonMailLoginEmail(service),
		"password": rpaDesignerLemonMailLoginPassword(service),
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

// rpaDesignerLemonMailDomainState 返回持久化域名状态：可用域名、用户选择域名、默认域名。
// availableDomains 来自最近一次登录测试；domains 为空时默认全选可用域名。
func rpaDesignerLemonMailDomainState(service map[string]any) (available, selected []string, defaultDomain string) {
	collect := func(value any) []string {
		result := []string{}
		appendDomain := func(item any) {
			text := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(stringFromAny(item)), "@"), ".")
			if text == "" {
				return
			}
			for _, existing := range result {
				if strings.EqualFold(existing, text) {
					return
				}
			}
			result = append(result, text)
		}
		switch typed := value.(type) {
		case []any:
			for _, item := range typed {
				appendDomain(item)
			}
		case []string:
			for _, item := range typed {
				appendDomain(item)
			}
		case string:
			for _, item := range strings.Split(typed, ",") {
				appendDomain(item)
			}
		}
		return result
	}
	available = collect(service["availableDomains"])
	if len(available) == 0 {
		available = collect(service["domains"])
	}
	selected = collect(service["domains"])
	if len(selected) == 0 {
		selected = append([]string{}, available...)
	}
	allowed := map[string]bool{}
	for _, domain := range available {
		allowed[strings.ToLower(domain)] = true
	}
	filtered := selected[:0]
	for _, domain := range selected {
		if len(available) == 0 || allowed[strings.ToLower(domain)] {
			filtered = append(filtered, domain)
		}
	}
	selected = filtered
	defaultDomain = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(stringFromAny(service["defaultDomain"])), "@"), ".")
	if defaultDomain == "" || !containsDomain(selected, defaultDomain) {
		if len(selected) > 0 {
			defaultDomain = selected[0]
		}
	}
	return available, selected, defaultDomain
}

func containsDomain(domains []string, target string) bool {
	for _, domain := range domains {
		if strings.EqualFold(domain, target) {
			return true
		}
	}
	return false
}

// rpaDesignerLemonMailDomains 返回用户实际选中的生成域名；兼容旧单值 domain。
func rpaDesignerLemonMailDomains(service map[string]any) []string {
	_, selected, _ := rpaDesignerLemonMailDomainState(service)
	if len(selected) > 0 {
		return selected
	}
	return []string{}
}

func rpaDesignerLemonMailDomain(service map[string]any) string {
	_, domains, defaultDomain := rpaDesignerLemonMailDomainState(service)
	if defaultDomain != "" {
		return defaultDomain
	}
	if len(domains) > 0 {
		return domains[0]
	}
	loginEmail := rpaDesignerLemonMailLoginEmail(service)
	if index := strings.LastIndex(loginEmail, "@"); index >= 0 {
		return loginEmail[index+1:]
	}
	return ""
}

func rpaDesignerLemonMailSelectDomain(service, config map[string]any) string {
	_, domains, defaultDomain := rpaDesignerLemonMailDomainState(config)
	if len(domains) == 0 {
		_, domains, defaultDomain = rpaDesignerLemonMailDomainState(service)
	}
	if len(domains) == 0 {
		return ""
	}
	strategy := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["domainStrategy"], service["domainStrategy"], "random")))
	if strategy == "default" || strategy == "fixed" {
		return defaultDomain
	}
	if strategy == "round-robin" {
		index := rpaDesignerConfigInt(config, "domainIndex", rpaDesignerConfigInt(service, "domainIndex", 0))
		return domains[index%len(domains)]
	}
	return domains[secureRandomIndex(len(domains))]
}

func rpaDesignerLemonMailLocalPart(service, config map[string]any) string {
	mode := strings.ToLower(strings.TrimSpace(firstNonEmptyString(config["localPartMode"], service["localPartMode"], "prefix-random")))
	prefix := strings.Trim(strings.ToLower(firstNonEmptyString(config["localPartPrefix"], service["localPartPrefix"], "trace")), ".-_ ")
	if prefix == "" {
		prefix = "trace"
	}
	length := rpaDesignerConfigInt(config, "randomLength", rpaDesignerConfigInt(service, "randomLength", 8))
	if length < 1 {
		length = 1
	}
	if length > 32 {
		length = 32
	}
	randomPart := rpaDesignerRandomAlphaNumeric(length)
	switch mode {
	case "fixed":
		return prefix
	case "random":
		return randomPart
	default:
		return prefix + "-" + randomPart
	}
}

// rpaDesignerLemonMailFetchDomains 登录后读取服务端 domainList，返回去重后的域名。
func rpaDesignerLemonMailFetchDomains(ctx context.Context, service map[string]any) ([]string, error) {
	if err := rpaDesignerLemonMailValidate(service); err != nil {
		return nil, err
	}
	token, err := rpaDesignerLemonMailLogin(ctx, service)
	if err != nil {
		return nil, err
	}
	decoded, err := rpaDesignerLemonMailRequest(ctx, service, http.MethodGet, "/api/setting/query", nil, nil, token)
	if err != nil {
		return nil, err
	}
	result := []string{}
	appendDomain := func(value any) {
		text := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(stringFromAny(value)), "@"), ".")
		if text == "" {
			return
		}
		for _, existing := range result {
			if strings.EqualFold(existing, text) {
				return
			}
		}
		result = append(result, text)
	}
	if values, ok := decoded["domainList"].([]any); ok {
		for _, value := range values {
			appendDomain(value)
		}
	}
	if text := strings.TrimSpace(stringFromAny(decoded["domainList"])); text != "" {
		for _, value := range strings.Split(text, ",") {
			appendDomain(value)
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("Lemon Mail 登录成功但未返回可用域名")
	}
	return result, nil
}

// parseRpaDesignerJSONWithHashComments 支持字符串外的 # 整行/行尾注释。
// 字符串内的 #（URL fragment、密码、邮箱地址等）保持不变。
func parseRpaDesignerJSONWithHashComments(raw string) (map[string]any, error) {
	var builder strings.Builder
	inString, escaped, comment := false, false, false
	for _, char := range raw {
		if comment {
			if char == '\n' {
				comment = false
				builder.WriteRune(char)
			}
			continue
		}
		if inString {
			builder.WriteRune(char)
			if escaped {
				escaped = false
				continue
			}
			if char == '\\' {
				escaped = true
				continue
			}
			if char == '"' {
				inString = false
			}
			continue
		}
		if char == '"' {
			inString = true
			builder.WriteRune(char)
			continue
		}
		if char == '#' {
			comment = true
			continue
		}
		builder.WriteRune(char)
	}
	decoded := map[string]any{}
	if err := json.Unmarshal([]byte(builder.String()), &decoded); err != nil {
		return nil, err
	}
	return decoded, nil
}

// rpaDesignerLemonMailCreateMailbox 在当前登录用户下创建 mailbox，不创建独立 user。
func (a *App) rpaDesignerLemonMailCreateMailbox(ctx context.Context, service, config map[string]any) (string, string, error) {
	if err := rpaDesignerLemonMailValidate(service); err != nil {
		return "", "", err
	}
	domain := rpaDesignerLemonMailSelectDomain(service, config)
	if domain == "" {
		return "", "", fmt.Errorf("Lemon Mail 缺少可用域名，请先登录读取并选择域名")
	}
	address := rpaDesignerLemonMailLocalPart(service, config) + "@" + domain
	token, err := rpaDesignerLemonMailLogin(ctx, service)
	if err != nil {
		return "", "", err
	}
	decoded, err := rpaDesignerLemonMailRequest(ctx, service, http.MethodPost, "/api/account/add", map[string]any{"email": address}, nil, token)
	if err != nil {
		return "", "", err
	}
	accountID := rpaDesignerLemonMailString(decoded["accountId"])
	if accountID == "" {
		accountID = rpaDesignerLemonMailString(decoded["id"])
	}
	if account := anyMapFromAny(decoded["account"]); len(account) > 0 {
		if value := rpaDesignerLemonMailString(account["accountId"]); value != "" {
			accountID = value
		}
		if value := rpaDesignerLemonMailString(account["id"]); value != "" && accountID == "" {
			accountID = value
		}
	}
	if accountID == "" {
		// Lemon Mail 某些版本仅返回成功信封；通过当前用户的 /account/list 按邮箱回查。
		accounts, listErr := rpaDesignerLemonMailRequest(ctx, service, http.MethodGet, "/api/account/list", nil, url.Values{"size": {"100"}}, token)
		if listErr == nil {
			for _, row := range rpaDesignerLemonMailAccountList(accounts) {
				if strings.EqualFold(rpaDesignerLemonMailString(row["email"]), address) {
					accountID = rpaDesignerLemonMailString(row["accountId"])
					if accountID == "" {
						accountID = rpaDesignerLemonMailString(row["id"])
					}
					break
				}
			}
		}
	}
	if accountID == "" {
		return "", "", fmt.Errorf("Lemon Mail 创建邮箱成功但未返回当前用户 accountId")
	}
	return address, accountID, nil
}

func rpaDesignerLemonMailAccountList(decoded map[string]any) []map[string]any {
	for _, key := range []string{"data", "list", "accounts"} {
		if values, ok := decoded[key].([]any); ok {
			result := make([]map[string]any, 0, len(values))
			for _, value := range values {
				if item := anyMapFromAny(value); len(item) > 0 {
					result = append(result, item)
				}
			}
			return result
		}
	}
	return nil
}

// rpaDesignerLemonMailCreate 保留单值调用兼容，内部仍使用统一当前用户逻辑。
func (a *App) rpaDesignerLemonMailCreate(ctx context.Context, service, config map[string]any) (string, error) {
	address, _, err := a.rpaDesignerLemonMailCreateMailbox(ctx, service, config)
	return address, err
}

// rpaDesignerLemonMailListMessages 查询当前登录用户自己的 mailbox。
// accountId 由 account/add 的返回值保存在本轮 email session 中。
func rpaDesignerLemonMailListMessages(ctx context.Context, service map[string]any, token, targetEmail string, config map[string]any) ([]interface{}, error) {
	accountID := rpaDesignerLemonMailString(config["accountId"])
	if accountID == "" {
		accountID = rpaDesignerLemonMailString(service["accountId"])
	}
	if accountID == "" {
		return nil, fmt.Errorf("Lemon Mail 收件缺少当前用户邮箱 accountId")
	}
	query := url.Values{}
	query.Set("accountId", accountID)
	query.Set("size", fmt.Sprintf("%d", rpaDesignerConfigInt(config, "mailLimit", rpaDesignerConfigInt(service, "mailLimit", 20))))
	query.Set("type", "0")
	decoded, err := rpaDesignerLemonMailRequest(ctx, service, http.MethodGet, "/api/email/list", nil, query, token)
	if err != nil {
		return nil, err
	}
	return rpaDesignerLemonMailMessagesFromResponse(decoded), nil
}

func rpaDesignerLemonMailMessagesFromResponse(decoded map[string]any) []interface{} {
	rawList, _ := decoded["list"].([]interface{})
	messages := make([]interface{}, 0, len(rawList))
	for _, item := range rawList {
		mapped := anyMapFromAny(item)
		messages = append(messages, map[string]any{
			"sender":  firstNonEmptyString(mapped["sendEmail"], mapped["name"]),
			"subject": mapped["subject"],
			"text":    firstNonEmptyString(mapped["text"], mapped["content"]),
			"code":    mapped["code"],
			"time":    mapped["createTime"],
		})
	}
	return messages
}

// rpaDesignerLemonMailWaitForCode 轮询 /api/email/list 直到提取验证码或超时。
func (a *App) rpaDesignerLemonMailWaitForCode(ctx context.Context, service map[string]any, config map[string]any, session map[string]interface{}) (string, any, error) {
	if err := rpaDesignerLemonMailValidate(service); err != nil {
		return "", nil, err
	}
	if accountID := strings.TrimSpace(firstNonEmptyString(config["accountId"], session["accountId"], service["accountId"])); accountID != "" {
		config = cloneAnyMap(config)
		config["accountId"] = accountID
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

package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"trace-browser/backend/internal/rpa"
)

type RpaDesignerSMSQueryInput struct {
	WorkflowID, NodeConfigJSON, Action string
	Refresh                            bool
}
type RpaDesignerSMSCredentialInput struct{ WorkflowID, Provider, Ref, Secret string }
type RpaDesignerSMSQueryResult struct {
	Provider             string          `json:"provider"`
	Action               string          `json:"action"`
	CredentialRefs       []string        `json:"credentialRefs"`
	CredentialConfigured bool            `json:"credentialConfigured"`
	Capabilities         map[string]bool `json:"capabilities"`
	Result               any             `json:"result,omitempty"`
	Connected            bool            `json:"connected"`
	Summary              string          `json:"summary,omitempty"`
	CheckedAt            string          `json:"checkedAt,omitempty"`
	Cached               bool            `json:"cached,omitempty"`
}

type smsDirectoryCacheEntry struct {
	result    any
	checkedAt string
	expires   time.Time
}

var smsEditorDirectoryCache sync.Map

func (a *App) RpaDesignerSMSQuery(ctx context.Context, input RpaDesignerSMSQueryInput) (*RpaDesignerSMSQueryResult, error) {
	return a.rpaDesignerSMSQueryWithClient(ctx, input, nil)
}
func (a *App) rpaDesignerSMSQueryWithClient(ctx context.Context, input RpaDesignerSMSQueryInput, httpClient *http.Client) (*RpaDesignerSMSQueryResult, error) {
	// This editor API is read-only. In particular, config.mode cannot request a purchase.
	switch input.Action {
	case "metadata", "get-countries", "get-services", "get-offers", "get-balance", "test-connection":
	default:
		return nil, smsError("config", "短信配置面板只允许查询和连接测试")
	}
	if len(input.NodeConfigJSON) > 64*1024 {
		return nil, smsError("config", "短信配置超过大小限制")
	}
	config := map[string]any{}
	if input.NodeConfigJSON != "" && json.Unmarshal([]byte(input.NodeConfigJSON), &config) != nil {
		return nil, smsError("config", "短信配置 JSON 无效")
	}
	for key, value := range config {
		switch strings.ToLower(key) {
		case "apikey", "api_key", "token", "key", "authorization":
			return nil, smsError("sms_invalid_credentials", "请使用受保护凭据，不能在节点配置中保存密钥")
		}
		if strings.Contains(strings.ToLower(stringFromAny(value)), "__credentials") {
			return nil, smsError("sms_invalid_credentials", "配置模板不能读取凭据")
		}
	}
	provider := rpaDesignerConfigString(config, "provider", "hero-sms")
	variables := map[string]any{}
	if input.WorkflowID != "" {
		var err error
		variables, err = a.rpaDesignerInitialStorageVariables(input.WorkflowID)
		if err != nil {
			return nil, smsError("sms_invalid_credentials", "读取此工作流的短信凭据失败")
		}
	}
	run := &rpaDesignerRunContext{WorkflowID: input.WorkflowID, Variables: variables}
	ref := strings.TrimSpace(stringFromAny(config["credentialRef"]))
	key, credentialErr := rpaDesignerSMSCredentialForProvider(run, ref, provider)
	client, err := newRpaDesignerSMSProvider(provider, key, httpClient)
	if err != nil {
		return nil, err
	}
	caps := client.capabilities()
	response := &RpaDesignerSMSQueryResult{Provider: provider, Action: input.Action, CredentialConfigured: credentialErr == nil, CredentialRefs: smsCredentialRefs(variables, provider), Capabilities: map[string]bool{"countries": caps.Countries, "services": caps.Services, "offers": caps.Offers, "balance": caps.Balance, "resend": caps.Resend, "finish": caps.Finish, "finishConfirmation": caps.FinishConfirmation}}
	if input.Action == "metadata" {
		return response, nil
	}
	if !smsPublicDirectory(provider, input.Action) && credentialErr != nil {
		return nil, credentialErr
	}
	config = rpaDesignerRenderConfigMapTemplates(config, run)
	for _, value := range config {
		if text := smsScalarString(value); key != "" && strings.Contains(text, key) {
			return nil, smsError("sms_invalid_credentials", "凭据不能出现在普通配置字段中")
		}
	}
	if input.Action == "test-connection" {
		result, err := client.testConnection(ctx)
		if err != nil {
			return nil, err
		}
		response.Result = result
		response.Connected = true
		response.CheckedAt = time.Now().UTC().Format(time.RFC3339Nano)
		response.Summary = "已通过服务商认证"
		return response, nil
	}
	cacheKey := provider + ":" + input.Action
	if provider == "smspool" && input.Action == "get-services" {
		cacheKey += ":" + smsScalarString(config["country"])
	}
	cacheable := httpClient == nil && smsPublicDirectory(provider, input.Action)
	if cacheable && !input.Refresh {
		if cached, ok := smsEditorDirectoryCache.Load(cacheKey); ok {
			entry := cached.(smsDirectoryCacheEntry)
			if time.Now().Before(entry.expires) {
				response.Result = entry.result
				response.CheckedAt = entry.checkedAt
				response.Cached = true
				return response, nil
			}
			smsEditorDirectoryCache.Delete(cacheKey)
		}
	}
	output, err := client.diagnostic(ctx, input.Action, config)
	if err != nil {
		return nil, err
	}
	response.Result = output["result"]
	response.CheckedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if cacheable {
		count := 0
		smsEditorDirectoryCache.Range(func(k, v any) bool {
			if time.Now().After(v.(smsDirectoryCacheEntry).expires) {
				smsEditorDirectoryCache.Delete(k)
			} else {
				count++
			}
			return true
		})
		if count < 256 {
			smsEditorDirectoryCache.Store(cacheKey, smsDirectoryCacheEntry{result: response.Result, checkedAt: response.CheckedAt, expires: time.Now().Add(10 * time.Minute)})
		}
	}
	return response, nil
}

func smsCredentialFamily(provider string) string {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if strings.HasPrefix(provider, "smsotps-") {
		return "smsotps"
	}
	return provider
}
func smsCredentialRefs(variables map[string]any, provider string) []string {
	refs := []string{}
	run := &rpaDesignerRunContext{Variables: variables}
	for ref := range anyMapFromAny(variables["__credentials"]) {
		if _, err := rpaDesignerSMSCredentialForProvider(run, ref, provider); err == nil {
			refs = append(refs, ref)
		}
	}
	sort.Strings(refs)
	return refs
}

func (p *rpaDesignerSMSProvider) testConnection(ctx context.Context) (any, error) {
	if p.capabilities().Balance {
		output, err := p.diagnostic(ctx, "get-balance", nil)
		if err != nil {
			return nil, err
		}
		result := anyMapFromAny(output["result"])
		if nested, ok := result["data"].(map[string]any); ok {
			result = nested
		}
		number, err := strconv.ParseFloat(smsScalarString(result["balance"]), 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
			return nil, p.failure("test-connection", "sms_provider_error", "余额响应格式无效，不能确认连接成功", 0)
		}
		return result, nil
	}
	// Hero's documented authenticated activation listing is a read-only health
	// check. Order data is discarded; the editor never receives phone numbers.
	if p.name == "hero-sms" {
		data, err := p.request(ctx, "test-connection", http.MethodGet, "/activations", nil, nil)
		if err != nil {
			return nil, err
		}
		var raw any
		if json.Unmarshal(data, &raw) != nil {
			return nil, p.failure("test-connection", "sms_provider_error", "认证检查响应格式无效", 0)
		}
		valid := false
		switch item := raw.(type) {
		case []any:
			valid = true
		case map[string]any:
			_, valid = item["data"]
		}
		if !valid {
			return nil, p.failure("test-connection", "sms_provider_error", "认证检查响应格式无效", 0)
		}
		return map[string]any{"authenticated": true, "balanceSupported": false}, nil
	}
	return nil, p.failure("test-connection", "sms_capability_not_supported", "服务商没有可用的只读连接测试接口", 0)
}

func (a *App) RpaDesignerSMSCredentialSave(input RpaDesignerSMSCredentialInput) (map[string]any, error) {
	workflowID, ref, secret := strings.TrimSpace(input.WorkflowID), strings.TrimSpace(input.Ref), strings.TrimSpace(input.Secret)
	if workflowID == "" {
		return nil, smsError("config", "请先保存工作流，再保存短信凭据")
	}
	if ref == "" || len(ref) > 128 || strings.ContainsAny(ref, "\r\n\t") || ref == secret {
		return nil, smsError("config", "请输入独立的凭据名称，不要把密钥作为名称")
	}
	if len(secret) > 16384 {
		return nil, smsError("sms_invalid_credentials", "密钥超过大小限制")
	}
	if _, err := rpaDesignerSMSCredential(&rpaDesignerRunContext{Variables: map[string]any{"__credentials": map[string]any{ref: secret}}}, ref); err != nil {
		return nil, err
	}
	if _, err := newRpaDesignerSMSProvider(input.Provider, secret, nil); err != nil {
		return nil, err
	}
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, smsError("sms_invalid_credentials", "短信凭据存储不可用")
	}
	_, err = dao.UpdateDesignerStorageSnapshot(rpa.DesignerStorageInput{WorkflowID: workflowID, StorageJSON: "{}", UpdatedRunID: fmt.Sprintf("sms-credential-%d", time.Now().UnixNano()), UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano), Source: "manual"}, func(raw string) (string, error) {
		storage := map[string]any{}
		if json.Unmarshal([]byte(raw), &storage) != nil {
			return "", smsError("sms_invalid_credentials", "已有存储内容无效，无法更新凭据")
		}
		if protected := anyMapFromAny(storage["protectedCredentials"]); len(protected) > 0 {
			if _, err := rpaDesignerDecryptLocalPayload(workflowID, protected); err != nil {
				return "", smsError("sms_invalid_credentials", "无法解密已有凭据，未覆盖原存储")
			}
		}
		storage = a.rpaDesignerUnprotectStorage(workflowID, storage)
		credentials := cloneAnyMap(anyMapFromAny(storage["credentials"]))
		credentials[ref] = map[string]any{"apiKey": secret, "provider": smsCredentialFamily(input.Provider)}
		storage["credentials"] = credentials
		protected := a.rpaDesignerProtectStorage(workflowID, storage)
		if len(anyMapFromAny(protected["protectedCredentials"])) == 0 {
			return "", smsError("sms_invalid_credentials", "凭据加密失败")
		}
		encoded, err := json.Marshal(protected)
		if err != nil {
			return "", smsError("sms_invalid_credentials", "凭据保存失败")
		}
		return string(encoded), nil
	})
	if err != nil {
		return nil, smsError("sms_invalid_credentials", "保存短信凭据失败，原存储未被覆盖")
	}
	return map[string]any{"ref": ref, "configured": true, "protected": true}, nil
}

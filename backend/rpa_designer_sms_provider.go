package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Errors deliberately contain only locally defined codes, never provider bodies or URLs.
type rpaDesignerSMSError struct {
	Code, Provider, Action, Message string
	HTTPStatus                      int
	Temporary                       bool
}

func (e *rpaDesignerSMSError) Error() string {
	return fmt.Sprintf("%s: %s (provider=%s action=%s http=%d)", e.Code, e.Message, e.Provider, e.Action, e.HTTPStatus)
}
func (e *rpaDesignerSMSError) RPAErrorCode() string { return e.Code }
func smsError(code, message string) *rpaDesignerSMSError {
	return &rpaDesignerSMSError{Code: code, Message: message}
}

type rpaDesignerSMSCapabilities struct{ Finish, FinishConfirmation, Resend, Balance, Offers, Countries, Services bool }
type rpaDesignerSMSProvider struct {
	name, key string
	client    *http.Client
}
type rpaDesignerSMSActivation struct {
	ID, Phone, Status, Pool string
	Price                   any
}
type rpaDesignerSMSVerification struct{ Code, Status, ReceivedAt string }

func newRpaDesignerSMSProvider(name, key string, client *http.Client) (*rpaDesignerSMSProvider, error) {
	switch name {
	case "hero-sms", "smsotps-a", "smsotps-b", "smsotps-d", "grizzly", "smspool":
	default:
		return nil, smsError("sms_capability_not_supported", "不支持的短信服务商")
	}
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		// Grizzly purchases use GET: a fresh connection prevents net/http from
		// transparently retrying a purchase on a stale reused connection.
		transport.DisableKeepAlives = true
		client = &http.Client{Transport: transport}
	}
	copyClient := *client
	copyClient.Timeout = 20 * time.Second
	copyClient.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	return &rpaDesignerSMSProvider{name: name, key: key, client: &copyClient}, nil
}
func (p *rpaDesignerSMSProvider) capabilities() rpaDesignerSMSCapabilities {
	switch p.name {
	case "hero-sms":
		return rpaDesignerSMSCapabilities{Finish: true, Offers: true, Countries: true, Services: true}
	case "grizzly":
		return rpaDesignerSMSCapabilities{Finish: true, Resend: true, Balance: true, Offers: true, Countries: true, Services: true}
	default:
		return rpaDesignerSMSCapabilities{FinishConfirmation: true, Resend: true, Balance: true, Offers: true, Countries: true, Services: true}
	}
}
func (p *rpaDesignerSMSProvider) failure(action, code, message string, status int) *rpaDesignerSMSError {
	return &rpaDesignerSMSError{Code: code, Provider: p.name, Action: action, Message: message, HTTPStatus: status, Temporary: status == 429 || status >= 500}
}

// request does exactly one application request; neither purchase nor lifecycle
// mutations are retried. No raw error, response, or URL crosses this boundary.
func (p *rpaDesignerSMSProvider) request(ctx context.Context, action, method, path string, query url.Values, body any) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	base := "https://hero-sms.com/api/v1"
	publicDirectory := smsPublicDirectory(p.name, action)
	if p.name == "hero-sms" && publicDirectory {
		base = "https://hero-sms.com/stubs/handler_api.php"
		path = ""
	}
	if strings.HasPrefix(p.name, "smsotps-") {
		base = "https://api.smsotps.com/api"
		if publicDirectory {
			base = "https://smsotps.com"
		}
	}
	if p.name == "smspool" {
		base = "https://api.smspool.net"
	}
	if p.name == "grizzly" {
		base = "https://api.grizzlysms.com/stubs/handler_api.php"
		path = ""
	}
	if query == nil {
		query = url.Values{}
	}
	if p.name == "grizzly" {
		query.Set("api_key", p.key)
	}
	address := base + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	var reader io.Reader
	contentType := "application/json"
	if p.name == "smspool" && method == http.MethodPost {
		form := url.Values{"key": {p.key}}
		for key, value := range anyMapFromAny(body) {
			form.Set(key, smsScalarString(value))
		}
		reader = strings.NewReader(form.Encode())
		contentType = "application/x-www-form-urlencoded"
	} else if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, p.failure(action, "sms_provider_error", "请求参数无效", 0)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, reader)
	if err != nil {
		return nil, p.failure(action, "sms_provider_error", "请求参数无效", 0)
	}
	// Disable automatic replay of POST bodies, including future transport changes.
	req.GetBody = nil
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", contentType)
	if p.name == "hero-sms" && !publicDirectory {
		req.Header.Set("Authorization", "ApiKey "+p.key)
	}
	if strings.HasPrefix(p.name, "smsotps-") && !publicDirectory {
		req.Header.Set("X-API-KEY", p.key)
	}
	if p.name == "smspool" && !publicDirectory {
		req.Header.Set("Authorization", "Bearer "+p.key)
	}
	response, err := p.client.Do(req)
	if err != nil {
		if action == "acquire-number" {
			return nil, p.failure(action, "sms_order_outcome_unknown", "下单结果未知，请在供应商控制台核对，禁止自动重新购买", 0)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		failure := p.failure(action, "sms_provider_error", "短信服务连接失败", 0)
		var network net.Error
		failure.Temporary = (errors.As(err, &network) && (network.Timeout() || network.Temporary())) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
		return nil, failure
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		if action == "acquire-number" {
			return nil, p.failure(action, "sms_order_outcome_unknown", "下单响应不完整，请在供应商控制台核对", response.StatusCode)
		}
		return nil, p.failure(action, "sms_provider_error", "短信服务响应不完整或超过大小限制", response.StatusCode)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		code := "sms_provider_error"
		switch response.StatusCode {
		case 401, 403:
			code = "sms_invalid_credentials"
		case 402:
			code = "sms_insufficient_balance"
		case 404:
			code = "sms_activation_not_found"
		case 429:
			code = "sms_rate_limited"
		}
		if businessCode := smsProviderBusinessError(data); businessCode != "" && businessCode != "sms_provider_error" {
			code = businessCode
		}
		if action == "acquire-number" && (response.StatusCode >= 500 || response.StatusCode == 408) {
			code = "sms_order_outcome_unknown"
		}
		return nil, p.failure(action, code, "短信服务请求失败", response.StatusCode)
	}
	if code := smsProviderBusinessError(data); code != "" {
		return nil, p.failure(action, code, "短信服务拒绝请求", response.StatusCode)
	}
	return data, nil
}

func smsProviderBusinessError(data []byte) string {
	text := strings.TrimSpace(string(data))
	var root map[string]any
	if json.Unmarshal(data, &root) == nil {
		text = smsFirstScalar(root["error_code"], root["type"], root["error"], root["message"])
		if success, ok := root["success"].(bool); ok && !success && text == "" {
			return "sms_provider_error"
		}
		if code, ok := root["error"].(map[string]any); ok {
			text = smsFirstScalar(code["code"], code["message"])
		}
	}
	switch strings.ToUpper(strings.TrimSpace(text)) {
	case "BAD_KEY", "NO_KEY", "INVALID_API_KEY", "UNAUTHORIZED", "INVALID API KEY":
		return "sms_invalid_credentials"
	case "NO_BALANCE", "INSUFFICIENT_BALANCE", "INSUFFICIENT BALANCE", "BALANCE_ERROR":
		return "sms_insufficient_balance"
	case "NO_NUMBERS", "NO NUMBERS AVAILABLE", "OUT_OF_STOCK", "PRICE_NOT_FOUND":
		return "sms_no_numbers"
	case "NO_ACTIVATION", "ORDER_NOT_FOUND":
		return "sms_activation_not_found"
	case "RATE_LIMITED", "TOO_MANY_REQUESTS":
		return "sms_rate_limited"
	case "BAD_ACTION", "BAD_STATUS", "BAD_SERVICE", "BAD_COUNTRY", "SERVICE_UNAVAILABLE_REGION", "ERROR_SQL":
		return "sms_provider_error"
	}
	if root != nil {
		if success, exists := root["success"]; exists && smsScalarString(success) == "0" {
			return "sms_provider_error"
		}
		if success, ok := root["success"].(bool); ok && !success {
			return "sms_provider_error"
		}
		if root["error"] != nil && root["error"] != false && root["error"] != "" {
			return "sms_provider_error"
		}
		if strings.EqualFold(smsScalarString(root["status"]), "error") {
			return "sms_provider_error"
		}
	}
	return ""
}

func smsResponseObject(data []byte) map[string]any {
	var value any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if decoder.Decode(&value) != nil {
		return nil
	}
	for i := 0; i < 5; i++ {
		switch item := value.(type) {
		case []any:
			if len(item) != 1 {
				return nil
			}
			value = item[0]
		case map[string]any:
			if nested, ok := item["data"]; ok && nested != nil {
				value = nested
				continue
			}
			if nested, ok := item["activations"]; ok {
				value = nested
				continue
			}
			return item
		default:
			return nil
		}
	}
	return nil
}

var smsActivationIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,160}$`)
var smsPhonePattern = regexp.MustCompile(`^\+?[0-9]{6,20}$`)
var smsCodePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 -]{0,31}$`)

func (p *rpaDesignerSMSProvider) acquire(ctx context.Context, config map[string]any) (rpaDesignerSMSActivation, error) {
	if err := smsValidatePrice(config, "maxPrice"); err != nil {
		return rpaDesignerSMSActivation{}, err
	}
	if p.name == "grizzly" {
		if err := smsValidatePrice(config, "minPrice"); err != nil {
			return rpaDesignerSMSActivation{}, err
		}
	}
	if operator := strings.TrimSpace(smsScalarString(config["operator"])); (p.name == "smsotps-d" || p.name == "grizzly") && operator != "" && operator != "any" {
		return rpaDesignerSMSActivation{}, smsError("sms_capability_not_supported", "此服务商的申请接口不支持指定运营商，请留空或使用其供应商筛选字段")
	}
	service, country := smsScalarString(config["service"]), smsScalarString(config["country"])
	if strings.TrimSpace(service) == "" || (p.name != "grizzly" && strings.TrimSpace(country) == "") {
		return rpaDesignerSMSActivation{}, smsError("config", "获取手机号需要服务代码和国家代码")
	}
	if p.name == "smspool" {
		return p.smsPoolAcquire(ctx, config)
	}
	var data []byte
	var err error
	switch p.name {
	case "hero-sms":
		body := map[string]any{"amount": 1, "country": country, "service": service, "verificationType": "sms"}
		smsCopyCondition(body, config, "operator", "operator", false)
		smsCopyCondition(body, config, "maxPrice", "maxPrice", true)
		data, err = p.request(ctx, "acquire-number", http.MethodPost, "/activations", nil, body)
	case "grizzly":
		q := url.Values{"action": {"getNumber"}, "service": {service}, "country": {country}}
		for _, key := range []string{"maxPrice", "minPrice", "providerIds", "exceptProviderIds", "phoneException"} {
			if v := strings.TrimSpace(smsScalarString(config[key])); v != "" && v != "0" {
				q.Set(key, v)
			}
		}
		data, err = p.request(ctx, "acquire-number", http.MethodGet, "", q, nil)
	default:
		countryID, parseErr := strconv.Atoi(country)
		if parseErr != nil || countryID < 0 {
			return rpaDesignerSMSActivation{}, smsError("config", "SMSOTPs 国家代码必须为非负整数")
		}
		body := map[string]any{"provider": "provider_" + strings.TrimPrefix(p.name, "smsotps-"), "service": service, "country": countryID}
		priceField := "max_price"
		if p.name == "smsotps-d" {
			priceField = "maxPrice"
		} else {
			smsCopyCondition(body, config, "operator", "operator", false)
		}
		smsCopyCondition(body, config, "maxPrice", priceField, true)
		data, err = p.request(ctx, "acquire-number", http.MethodPost, "/order-number", nil, body)
	}
	if err != nil {
		return rpaDesignerSMSActivation{}, err
	}
	result := rpaDesignerSMSActivation{Status: "active"}
	if p.name == "grizzly" {
		parts := strings.Split(strings.TrimSpace(string(data)), ":")
		if len(parts) == 3 && parts[0] == "ACCESS_NUMBER" {
			result.ID = parts[1]
			result.Phone = parts[2]
		}
	} else {
		item := smsResponseObject(data)
		result.ID = smsFirstScalar(item["id"], item["activationId"], item["order_id"])
		result.Phone = smsFirstScalar(item["phoneNumber"], item["number"], item["phone"])
		result.Price = firstNonEmptyAny(item["price"], item["cost"])
	}
	if !smsActivationIDPattern.MatchString(result.ID) || !smsPhonePattern.MatchString(result.Phone) || strings.Contains(result.ID, p.key) || strings.Contains(result.Phone, p.key) {
		return rpaDesignerSMSActivation{}, p.failure("acquire-number", "sms_order_outcome_unknown", "下单响应无法确认单个激活，请在供应商控制台核对", 0)
	}
	// Prices are numeric only. Provider text must never become runtime output.
	if result.Price != nil {
		var number json.Number
		if json.Unmarshal([]byte(smsScalarString(result.Price)), &number) != nil {
			result.Price = nil
		}
	}
	return result, nil
}
func smsCopyCondition(dst, src map[string]any, source, target string, numeric bool) {
	value := strings.TrimSpace(smsScalarString(src[source]))
	if value == "" || (numeric && value == "0") {
		return
	}
	if numeric {
		dst[target] = json.Number(value)
	} else {
		dst[target] = src[source]
	}
}

func (p *rpaDesignerSMSProvider) poll(ctx context.Context, id string) (rpaDesignerSMSVerification, error) {
	if p.name == "smspool" {
		return p.smsPoolPoll(ctx, id)
	}
	var data []byte
	var err error
	switch p.name {
	case "hero-sms":
		data, err = p.request(ctx, "receive-code", http.MethodGet, "/activations/"+id+"/otp/last", nil, nil)
	case "grizzly":
		data, err = p.request(ctx, "receive-code", http.MethodGet, "", url.Values{"action": {"getStatus"}, "id": {id}}, nil)
	default:
		data, err = p.request(ctx, "receive-code", http.MethodGet, "/number-status/"+id, nil, nil)
	}
	if err != nil {
		return rpaDesignerSMSVerification{}, err
	}
	result := rpaDesignerSMSVerification{Status: "waiting_code"}
	item := smsResponseObject(data)
	text := strings.Trim(strings.TrimSpace(string(data)), `"`)
	if item != nil {
		text = smsFirstScalar(item["status"])
		result.Code = smsFirstScalar(item["smsCode"], item["sms_code"])
		result.ReceivedAt = smsScalarString(item["receivedAt"])
	}
	switch {
	case strings.HasPrefix(text, "STATUS_OK:"):
		result.Code = strings.TrimPrefix(text, "STATUS_OK:")
	case text == "STATUS_CANCEL" || strings.EqualFold(text, "cancelled") || strings.EqualFold(text, "canceled"):
		result.Status = "cancelled"
	case text == "STATUS_WAIT_CODE" || text == "STATUS_WAIT_RESEND" || strings.HasPrefix(text, "STATUS_WAIT_RETRY:"):
		result.Code = "" // WAIT_RETRY contains the old code; never reuse it.
	case item == nil && p.name != "hero-sms":
		return result, p.failure("receive-code", "sms_provider_error", "无法识别短信状态响应", 0)
	}
	if result.Status == "cancelled" {
		result.Code = ""
		return result, nil
	}
	if p.name == "hero-sms" && !json.Valid(data) {
		return result, p.failure("receive-code", "sms_provider_error", "无法识别短信状态响应", 0)
	}
	if result.Code != "" {
		if !smsCodePattern.MatchString(result.Code) || strings.Contains(result.Code, p.key) {
			return result, p.failure("receive-code", "sms_provider_error", "验证码响应格式无效", 0)
		}
		result.Status = "code_received"
	}
	if _, err := time.Parse(time.RFC3339Nano, result.ReceivedAt); err != nil {
		result.ReceivedAt = ""
	}
	return result, nil
}

func (p *rpaDesignerSMSProvider) mutate(ctx context.Context, action, id string) error {
	caps := p.capabilities()
	if (action == "finish" && !caps.Finish) || (action == "resend-code" && !caps.Resend) {
		return p.failure(action, "sms_capability_not_supported", "服务商不支持此远端动作", 0)
	}
	if p.name == "smspool" {
		if action != "cancel" {
			return p.failure(action, "sms_capability_not_supported", "此服务商没有对应的远端状态接口", 0)
		}
		data, err := p.request(ctx, action, http.MethodPost, "/sms/cancel", nil, map[string]any{"orderid": id})
		if err != nil {
			return err
		}
		return p.smsPoolSuccess(action, data)
	}
	var data []byte
	var err error
	switch p.name {
	case "hero-sms":
		method, path := http.MethodPost, "/activations/"+id+"/finish"
		if action == "cancel" {
			method = http.MethodDelete
			path = "/activations/" + id
		}
		data, err = p.request(ctx, action, method, path, nil, nil)
	case "grizzly":
		status := map[string]string{"ready": "1", "resend-code": "3", "finish": "6", "cancel": "8"}[action]
		data, err = p.request(ctx, action, http.MethodGet, "", url.Values{"action": {"setStatus"}, "id": {id}, "status": {status}}, nil)
		if err == nil {
			text := strings.TrimSpace(string(data))
			expected := map[string]string{"ready": "ACCESS_READY", "resend-code": "ACCESS_RETRY_GET", "finish": "ACCESS_ACTIVATION", "cancel": "ACCESS_CANCEL"}[action]
			if text != expected {
				err = p.failure(action, "sms_provider_error", "激活状态变更未确认", 0)
			}
		}
	default:
		path := "/resend-sms/" + id
		if action == "cancel" {
			path = "/cancel-number/" + id
		}
		data, err = p.request(ctx, action, http.MethodPost, path, nil, nil)
		if err == nil && smsResponseObject(data) == nil {
			err = p.failure(action, "sms_provider_error", "激活状态变更未确认", 0)
		}
	}
	return err
}

// Diagnostics return a narrow projection; full provider payloads may contain keys or SMS text.
func (p *rpaDesignerSMSProvider) diagnostic(ctx context.Context, action string, config map[string]any) (map[string]any, error) {
	if action == "get-offers" {
		if err := smsValidatePrice(config, "maxPrice"); err != nil {
			return nil, err
		}
	}
	if action == "get-countries" {
		return p.ListCountries(ctx)
	}
	if action == "get-services" {
		return p.ListServices(ctx, smsScalarString(config["country"]))
	}
	caps := p.capabilities()
	if (action == "get-balance" && !caps.Balance) || (action == "get-offers" && !caps.Offers) {
		return nil, p.failure(action, "sms_capability_not_supported", "当前适配器尚无已核验的此查询接口", 0)
	}
	var data []byte
	var err error
	if p.name == "smspool" {
		return p.smsPoolDiagnostic(ctx, action, config)
	}
	if p.name == "grizzly" {
		query := url.Values{"action": {"getBalance"}}
		if action == "get-offers" {
			query.Set("action", "getPrices")
			query.Set("service", smsScalarString(config["service"]))
			query.Set("country", smsScalarString(config["country"]))
		}
		data, err = p.request(ctx, action, http.MethodGet, "", query, nil)
	} else {
		path := "/balance"
		var query url.Values
		if action == "get-offers" {
			if p.name == "hero-sms" {
				path = "/activations/offers/sms"
				query = url.Values{"service": {smsScalarString(config["service"])}, "country": {smsScalarString(config["country"])}}
			} else {
				path = "/p_" + strings.TrimPrefix(p.name, "smsotps-") + "/offers/" + url.PathEscape(smsScalarString(config["service"])) + "/" + url.PathEscape(smsScalarString(config["country"]))
			}
		}
		data, err = p.request(ctx, action, http.MethodGet, path, query, nil)
	}
	if err != nil {
		return nil, err
	}
	var raw any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if action == "get-balance" && p.name == "grizzly" {
		raw = map[string]any{"balance": strings.TrimPrefix(strings.TrimSpace(string(data)), "ACCESS_BALANCE:")}
	} else if decoder.Decode(&raw) != nil {
		return nil, p.failure(action, "sms_provider_error", "无法识别查询响应", 0)
	}
	return map[string]any{"ok": true, "provider": p.name, "mode": action, "result": smsDiagnosticProjection(rpaDesignerSMSRedactValue(raw, []string{p.key}), 0)}, nil
}
func smsDiagnosticProjection(value any, depth int) any {
	if depth > 6 {
		return nil
	}
	switch item := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for key, v := range item {
			switch key {
			case "operator", "name", "localName", "currency", "service", "service_name", "country", "country_name", "short_name", "pool":
				out[key] = smsDiagnosticLabel(v)
			case "data", "offers", "balance", "price", "cost", "count", "quantity", "available", "stock":
				out[key] = smsDiagnosticProjection(v, depth+1)
			default:
				if smsDiagnosticMapKeyPattern.MatchString(key) {
					out[key] = smsDiagnosticProjection(v, depth+1)
				}
			}
		}
		return out
	case []any:
		out := []any{}
		for i, v := range item {
			if i >= smsDirectoryLimit {
				break
			}
			out = append(out, smsDiagnosticProjection(v, depth+1))
		}
		return out
	case json.Number, float64, bool:
		return item
	case string:
		var number json.Number
		if json.Unmarshal([]byte(item), &number) == nil {
			return number
		}
	}
	return nil
}

func smsScalarString(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	default:
		return ""
	}
}
func smsFirstScalar(values ...any) string {
	for _, value := range values {
		if text := strings.TrimSpace(smsScalarString(value)); text != "" {
			return text
		}
	}
	return ""
}

var smsDiagnosticMapKeyPattern = regexp.MustCompile(`^[0-9]{1,6}$|^[a-z]{2,3}$`)

func smsDiagnosticLabel(value any) string {
	text := strings.TrimSpace(smsScalarString(value))
	if len(text) > 256 {
		text = text[:256]
	}
	return text
}

func smsValidatePrice(config map[string]any, key string) error {
	text := strings.TrimSpace(smsScalarString(config[key]))
	if text == "" {
		return nil
	}
	number, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsInf(number, 0) || math.IsNaN(number) || number < 0 || !json.Valid([]byte(text)) {
		return smsError("config", "短信价格条件必须是有限的非负数")
	}
	return nil
}

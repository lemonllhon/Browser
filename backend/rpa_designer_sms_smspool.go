package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

// Contract: the official SMSPool Postman collection at
// https://api.smspool.net/resources/postman.json (retrieved 2026-09-21).
// /sms/activate is deliberately not a finish operation: it makes an order
// available for resends and removes refund eligibility.
func (p *rpaDesignerSMSProvider) smsPoolAcquire(ctx context.Context, config map[string]any) (rpaDesignerSMSActivation, error) {
	body := map[string]any{"country": config["country"], "service": config["service"], "quantity": 1, "activation_type": "SMS", "create_token": 0}
	smsCopyCondition(body, config, "pool", "pool", false)
	smsCopyCondition(body, config, "maxPrice", "max_price", true)
	if carrier := strings.TrimSpace(smsScalarString(config["operator"])); carrier != "" && carrier != "any" {
		if carrier != "1" && carrier != "2" {
			return rpaDesignerSMSActivation{}, smsError("config", "SMSPool carrier 仅支持 1 或 2；任意运营商请留空")
		}
		body["carrier"] = carrier
	}
	data, err := p.request(ctx, "acquire-number", http.MethodPost, "/purchase/sms", nil, body)
	if err != nil {
		return rpaDesignerSMSActivation{}, err
	}
	item := smsResponseObject(data)
	result := rpaDesignerSMSActivation{ID: smsScalarString(item["order_id"]), Phone: smsScalarString(item["number"]), Status: "active", Pool: smsScalarString(item["pool"]), Price: item["cost"]}
	if result.Phone == "" {
		result.Phone = smsScalarString(item["cc"]) + smsScalarString(item["phonenumber"])
	}
	if smsScalarString(item["success"]) != "1" || !smsActivationIDPattern.MatchString(result.ID) || !smsPhonePattern.MatchString(result.Phone) || strings.Contains(result.ID, p.key) || strings.Contains(result.Phone, p.key) {
		return rpaDesignerSMSActivation{}, p.failure("acquire-number", "sms_order_outcome_unknown", "下单响应无法确认单个激活，请在供应商控制台核对", 0)
	}
	var number json.Number
	if json.Unmarshal([]byte(smsScalarString(result.Price)), &number) != nil {
		result.Price = nil
	}
	return result, nil
}

func (p *rpaDesignerSMSProvider) smsPoolPoll(ctx context.Context, id string) (rpaDesignerSMSVerification, error) {
	data, err := p.request(ctx, "receive-code", http.MethodPost, "/sms/check", nil, map[string]any{"orderid": id})
	if err != nil {
		return rpaDesignerSMSVerification{}, err
	}
	item := smsResponseObject(data)
	switch smsScalarString(item["status"]) {
	case "1":
		return rpaDesignerSMSVerification{Status: "waiting_code"}, nil
	case "6":
		return rpaDesignerSMSVerification{Status: "cancelled"}, nil
	case "3":
		code := smsScalarString(item["sms"])
		if !smsCodePattern.MatchString(code) || strings.Contains(code, p.key) {
			return rpaDesignerSMSVerification{}, p.failure("receive-code", "sms_provider_error", "验证码响应格式无效", 0)
		}
		return rpaDesignerSMSVerification{Code: code, Status: "code_received"}, nil
	default:
		return rpaDesignerSMSVerification{}, p.failure("receive-code", "sms_provider_error", "无法识别短信订单状态", 0)
	}
}

func (p *rpaDesignerSMSProvider) smsPoolSuccess(action string, data []byte) error {
	if smsScalarString(smsResponseObject(data)["success"]) != "1" {
		return p.failure(action, "sms_provider_error", "服务商未确认此操作成功", 0)
	}
	return nil
}

// SMSPool resends can return a replacement order ID. Callers must switch future
// polling and cancellation to that ID, while retaining the same phone session.
func (p *rpaDesignerSMSProvider) resend(ctx context.Context, id string) (string, error) {
	if !p.capabilities().Resend {
		return "", p.failure("resend-code", "sms_capability_not_supported", "服务商不支持请求重发", 0)
	}
	if p.name != "smspool" {
		return id, p.mutate(ctx, "resend-code", id)
	}
	data, err := p.request(ctx, "resend-code", http.MethodPost, "/sms/resend", nil, map[string]any{"orderid": id})
	if err != nil {
		return "", err
	}
	if err = p.smsPoolSuccess("resend-code", data); err != nil {
		return "", err
	}
	newID := smsScalarString(smsResponseObject(data)["order_id"])
	if newID == "" {
		return id, nil
	}
	if !smsActivationIDPattern.MatchString(newID) || strings.Contains(newID, p.key) {
		return "", p.failure("resend-code", "sms_provider_error", "重发结果的订单 ID 无法确认，请在供应商控制台核对", 0)
	}
	return newID, nil
}

func (p *rpaDesignerSMSProvider) smsPoolDiagnostic(ctx context.Context, action string, config map[string]any) (map[string]any, error) {
	path := "/request/balance"
	body := map[string]any{}
	if action == "get-offers" {
		path = "/request/pricing"
		for _, field := range []string{"country", "service", "pool"} {
			smsCopyCondition(body, config, field, field, false)
		}
		smsCopyCondition(body, config, "maxPrice", "max_price", true)
	}
	data, err := p.request(ctx, action, http.MethodPost, path, nil, body)
	if err != nil {
		return nil, err
	}
	var raw any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if decoder.Decode(&raw) != nil {
		return nil, p.failure(action, "sms_provider_error", "无法识别查询响应", 0)
	}
	result := smsDiagnosticProjection(rpaDesignerSMSRedactValue(raw, []string{p.key}), 0)
	return map[string]any{"ok": true, "provider": p.name, "mode": action, "result": result}, nil
}

// Some providers complete orders automatically. Explicit provider finish may
// confirm an already terminal remote order, but cannot force an active one to
// complete. A received code alone (e.g. STATUS_OK) is not proof of completion.
func (p *rpaDesignerSMSProvider) confirmFinished(ctx context.Context, id string) (bool, error) {
	var data []byte
	var err error
	if p.name == "smspool" {
		data, err = p.request(ctx, "finish", http.MethodPost, "/sms/check", nil, map[string]any{"orderid": id})
	} else if strings.HasPrefix(p.name, "smsotps-") {
		data, err = p.request(ctx, "finish", http.MethodGet, "/number-status/"+id, nil, nil)
	} else {
		return false, p.failure("finish", "sms_capability_not_supported", "服务商不支持完成状态确认", 0)
	}
	if err != nil {
		return false, err
	}
	item := smsResponseObject(data)
	status := strings.ToLower(strings.TrimSpace(smsScalarString(item["status"])))
	if status == "" {
		if p.name == "smsotps-d" && strings.HasPrefix(strings.Trim(strings.TrimSpace(string(data)), `"`), "STATUS_") {
			return false, nil
		}
		return false, p.failure("finish", "sms_provider_error", "无法识别远端完成状态", 0)
	}
	if p.name == "smspool" {
		return status == "3", nil
	}
	return status == "completed", nil
}

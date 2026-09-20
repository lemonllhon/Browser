package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

const smsDirectoryLimit = 10000

var smsDirectoryIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,160}$`)

// SMSOTPs publishes static lookup files at its site root. SMSPool also
// documents public GET directories. These requests never carry credentials.
func smsPublicDirectory(provider, action string) bool {
	return (action == "get-countries" || action == "get-services") && (strings.HasPrefix(provider, "smsotps-") || provider == "smspool" || provider == "hero-sms")
}

func (p *rpaDesignerSMSProvider) ListCountries(ctx context.Context) (map[string]any, error) {
	return p.directory(ctx, "get-countries", "")
}
func (p *rpaDesignerSMSProvider) ListServices(ctx context.Context, country string) (map[string]any, error) {
	return p.directory(ctx, "get-services", country)
}

func (p *rpaDesignerSMSProvider) directory(ctx context.Context, action, country string) (map[string]any, error) {
	caps := p.capabilities()
	if (action == "get-countries" && !caps.Countries) || (action == "get-services" && !caps.Services) {
		return nil, p.failure(action, "sms_capability_not_supported", "当前服务商的目录接口尚未核验", 0)
	}
	kind := "countries"
	if action == "get-services" {
		kind = "services"
	}
	var query url.Values
	var path string
	switch p.name {
	case "grizzly", "hero-sms":
		method := "getCountries"
		if kind == "services" {
			method = "getServicesList"
		}
		query = url.Values{"action": {method}}
	case "smspool":
		path = "/country/retrieve_all"
		if kind == "services" {
			path = "/service/retrieve_all"
			if strings.TrimSpace(country) != "" {
				query = url.Values{"country": {country}}
			}
		}
	default:
		path = "/provider_" + strings.TrimPrefix(p.name, "smsotps-") + "_" + kind + ".json"
	}
	data, err := p.request(ctx, action, http.MethodGet, path, query, nil)
	if err != nil {
		return nil, err
	}
	items, err := smsNormalizeDirectory(data, kind, p.key)
	if err != nil {
		return nil, p.failure(action, "sms_provider_error", "无法识别目录响应或目录超过大小限制", 0)
	}
	return map[string]any{"ok": true, "provider": p.name, "mode": action, "result": map[string]any{kind: items, "count": len(items)}}, nil
}

func smsNormalizeDirectory(data []byte, kind, credential string) ([]map[string]any, error) {
	var raw any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if !json.Valid(data) || decoder.Decode(&raw) != nil {
		return nil, smsError("sms_provider_error", "目录响应不是有效 JSON")
	}
	raw = rpaDesignerSMSRedactValue(raw, []string{credential})
	for i := 0; i < 3; i++ {
		object, ok := raw.(map[string]any)
		if !ok {
			break
		}
		if value, exists := object[kind]; exists {
			raw = value
			continue
		}
		if value, exists := object["data"]; exists {
			raw = value
			continue
		}
		break
	}
	items := []map[string]any{}
	appendItem := func(fallbackID string, value any) {
		object := anyMapFromAny(value)
		id := smsFirstScalar(object["id"], object["ID"], object["code"], object["country_id"], object["service_id"], fallbackID)
		name := smsFirstScalar(object["name"], object["eng"], object["english"], object["title"], object["rus"], object["chn"])
		if name == "" {
			name, _ = value.(string)
		}
		if !smsDirectoryIDPattern.MatchString(id) || strings.TrimSpace(name) == "" {
			return
		}
		item := map[string]any{"id": id, "name": smsDiagnosticLabel(name)}
		if localName := smsScalarString(object["chn"]); localName != "" {
			item["localName"] = smsDiagnosticLabel(localName)
		}
		if code := smsFirstScalar(object["short_name"], object["code"]); code != "" {
			item["code"] = smsDiagnosticLabel(code)
		}
		if operators, ok := object["operators"].([]any); ok {
			names := []string{}
			for _, value := range operators {
				if name := smsDiagnosticLabel(value); name != "" {
					names = append(names, name)
				}
				if len(names) >= 256 {
					break
				}
			}
			item["operators"] = names
		}
		items = append(items, item)
	}
	switch value := raw.(type) {
	case []any:
		if len(value) > smsDirectoryLimit {
			return nil, smsError("sms_provider_error", "目录过大")
		}
		for _, item := range value {
			appendItem("", item)
		}
		if len(value) > 0 && len(items) == 0 {
			return nil, smsError("sms_provider_error", "目录缺少 ID 或名称")
		}
	case map[string]any:
		if len(value) > smsDirectoryLimit {
			return nil, smsError("sms_provider_error", "目录过大")
		}
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			switch key {
			case "status", "success", "message", "error":
				continue
			}
			appendItem(key, value[key])
		}
		if len(value) > 0 && len(items) == 0 {
			return nil, smsError("sms_provider_error", "目录缺少 ID 或名称")
		}
	default:
		return nil, smsError("sms_provider_error", "目录响应类型无效")
	}
	return items, nil
}

package backend

import "strings"

// Collect exact runtime values as well as custom output names. This protects
// alphanumeric OTPs and keys that pattern-only redaction cannot recognize.
func rpaDesignerSMSLogSecrets(variables map[string]any) []string {
	values := []string{}
	var collect func(any)
	collect = func(value any) {
		switch v := value.(type) {
		case string:
			if v != "" {
				values = append(values, v)
			}
		case map[string]any:
			for _, child := range v {
				collect(child)
			}
		}
	}
	collect(variables["__credentials"])
	for _, raw := range anyMapFromAny(variables["__smsSessions"]) {
		session := anyMapFromAny(raw)
		for _, field := range []string{"phoneNumber", "code", "previousCode"} {
			collect(session[field])
		}
		for name, field := range anyMapFromAny(session["outputBindings"]) {
			if field == "phoneNumber" || field == "code" {
				collect(variables[name])
			}
		}
		for _, field := range []string{"phoneVariableName", "codeVariableName"} {
			if name := stringFromAny(session[field]); name != "" {
				collect(variables[name])
			}
		}
	}
	return values
}
func rpaDesignerSMSRedactValue(value any, secrets []string) any {
	switch v := value.(type) {
	case string:
		for _, secret := range secrets {
			if secret != "" {
				v = strings.ReplaceAll(v, secret, "[REDACTED]")
			}
		}
		return v
	case map[string]any:
		out := map[string]any{}
		for key, child := range v {
			if key == "__credentials" || key == "credentials" || strings.EqualFold(key, "apiKey") || strings.EqualFold(key, "api_key") || strings.EqualFold(key, "authorization") {
				out[key] = map[string]any{"protected": true}
				continue
			}
			out[stringFromAny(rpaDesignerSMSRedactValue(key, secrets))] = rpaDesignerSMSRedactValue(child, secrets)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, child := range v {
			out[i] = rpaDesignerSMSRedactValue(child, secrets)
		}
		return out
	case []map[string]any:
		out := make([]map[string]any, len(v))
		for i, child := range v {
			out[i] = anyMapFromAny(rpaDesignerSMSRedactValue(child, secrets))
		}
		return out
	case []string:
		out := make([]string, len(v))
		for i, child := range v {
			out[i] = stringFromAny(rpaDesignerSMSRedactValue(child, secrets))
		}
		return out
	default:
		return value
	}
}

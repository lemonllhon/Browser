package rpa

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

const AIAuditRedacted = "[REDACTED]"

var (
	aiEmailPattern  = regexp.MustCompile(`(?i)\b[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}\b`)
	aiPhonePattern  = regexp.MustCompile(`\+?\d[\d\s().-]{7,}\d`)
	aiOTPPattern    = regexp.MustCompile(`\b\d{4,8}\b`)
	aiBearerPattern = regexp.MustCompile(`(?i)\b(Bearer|ApiKey)\s+[A-Za-z0-9._~+/=-]+`)
	aiURLPattern    = regexp.MustCompile(`https?://[^\s"'<>]+`)
)

// RedactAIAuditMap returns a detached projection safe for AI provider turns,
// SQLite audit rows, IPC details, and trace solidification.
func RedactAIAuditMap(input map[string]any) map[string]any {
	if input == nil {
		return map[string]any{}
	}
	redacted, _ := redactAIAuditValue("", input).(map[string]any)
	if redacted == nil {
		return map[string]any{}
	}
	return redacted
}

func RedactAIAuditText(input string) string {
	text := aiBearerPattern.ReplaceAllString(input, "$1 "+AIAuditRedacted)
	text = aiEmailPattern.ReplaceAllString(text, AIAuditRedacted)
	text = aiPhonePattern.ReplaceAllString(text, AIAuditRedacted)
	text = aiOTPPattern.ReplaceAllString(text, AIAuditRedacted)
	text = aiURLPattern.ReplaceAllStringFunc(text, redactAIAuditURL)
	return text
}

func redactAIAuditValue(key string, value any) any {
	normalizedKey := normalizeAIAuditKey(key)
	if aiAuditSecretKey(normalizedKey) || aiAuditContentKey(normalizedKey) {
		return AIAuditRedacted
	}
	switch typed := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(typed))
		for childKey, child := range typed {
			result[childKey] = redactAIAuditValue(childKey, child)
		}
		return result
	case []any:
		result := make([]any, len(typed))
		for index, child := range typed {
			result[index] = redactAIAuditValue(key, child)
		}
		return result
	case []string:
		result := make([]string, len(typed))
		for index, child := range typed {
			result[index] = RedactAIAuditText(child)
		}
		return result
	case string:
		if aiAuditURLKey(normalizedKey) {
			return redactAIAuditURL(typed)
		}
		return RedactAIAuditText(typed)
	default:
		return value
	}
}

func normalizeAIAuditKey(key string) string {
	replacer := strings.NewReplacer("_", "", "-", "", ".", "", " ", "")
	return strings.ToLower(replacer.Replace(strings.TrimSpace(key)))
}

func aiAuditSecretKey(key string) bool {
	for _, token := range []string{"password", "passwd", "secret", "token", "authorization", "cookie", "credential", "apikey", "accesskey", "sessionkey", "otp", "smscode", "emailcode", "phonenumber", "smssessions", "lastsmssession"} {
		if strings.Contains(key, token) {
			return true
		}
	}
	return false
}

func aiAuditContentKey(key string) bool {
	switch key {
	case "code", "previouscode", "smstext", "fulltext", "value", "values", "actual", "expected", "text", "texts", "html", "body", "content", "innertext", "textcontent", "pagetext", "rawhtml", "sms", "messagebody":
		return true
	default:
		return false
	}
}

func aiAuditURLKey(key string) bool {
	return key == "url" || key == "href" || strings.HasSuffix(key, "url")
}

func redactAIAuditURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return RedactAIAuditTextWithoutURL(raw)
	}
	parsed.User = nil
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String()
}

func RedactAIAuditTextWithoutURL(input string) string {
	text := aiBearerPattern.ReplaceAllString(input, "$1 "+AIAuditRedacted)
	text = aiEmailPattern.ReplaceAllString(text, AIAuditRedacted)
	text = aiPhonePattern.ReplaceAllString(text, AIAuditRedacted)
	return aiOTPPattern.ReplaceAllString(text, AIAuditRedacted)
}

func redactAIAuditJSONMap(raw string) map[string]any {
	return map[string]any{"redacted": true, "reason": fmt.Sprintf("invalid audit JSON (%d bytes)", len(raw))}
}

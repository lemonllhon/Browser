package backend

import (
	"sort"
	"strings"
	"unicode/utf8"

	"trace-browser/backend/internal/rpaassistant/grounding"
)

func sanitizedRpaAssistantAuditPayload(value any) any {
	redacted, _ := grounding.RedactValue(value, grounding.Policy{}, nil)
	return projectRpaAssistantAuditValue(redacted, 0)
}

func redactedRpaAssistantAuditText(value string) string {
	redacted, _ := grounding.RedactValue(value, grounding.Policy{}, nil)
	text, _ := redacted.(string)
	text = strings.ToValidUTF8(text, "")
	const limit = 16 * 1024
	if len(text) <= limit {
		return text
	}
	text = text[:limit]
	for !utf8.ValidString(text) {
		text = text[:len(text)-1]
	}
	return text
}

func projectRpaAssistantAuditValue(value any, depth int) any {
	if depth >= 6 {
		return nil
	}
	switch typed := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		if len(keys) > 64 {
			keys = keys[:64]
		}
		result := make(map[string]any, len(keys))
		for _, key := range keys {
			if forbiddenRpaAssistantAuditKey(key) {
				continue
			}
			result[key] = projectRpaAssistantAuditValue(typed[key], depth+1)
		}
		return result
	case []any:
		if len(typed) > 64 {
			typed = typed[:64]
		}
		result := make([]any, 0, len(typed))
		for _, child := range typed {
			result = append(result, projectRpaAssistantAuditValue(child, depth+1))
		}
		return result
	case string:
		if len(typed) > 2048 {
			return typed[:2048]
		}
		return typed
	default:
		return typed
	}
}

func forbiddenRpaAssistantAuditKey(key string) bool {
	normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.TrimSpace(key)))
	for _, fragment := range []string{
		"pagecontext", "pagesnapshot", "snapshotid", "elementref", "screenshot", "selectorbinding",
		"nativeselector", "rawselector", "cookie", "localstorage", "sessionstorage", "credential",
		"apikey", "password", "formvalue", "rawlog", "checkpointpayload", "variables",
	} {
		if strings.Contains(normalized, fragment) {
			return true
		}
	}
	return normalized == "selector" || normalized == "url" || normalized == "title" || normalized == "profileid" || normalized == "targetid"
}

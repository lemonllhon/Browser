package grounding

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

var redactionPatterns = []struct {
	name       string
	expression *regexp.Regexp
}{
	{name: "email", expression: regexp.MustCompile(`(?i)\b[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}\b`)},
	{name: "phone", expression: regexp.MustCompile(`(?:\+?\d[\d\s().\-]{7,}\d)`)},
	{name: "token", expression: regexp.MustCompile(`(?i)\b(?:bearer\s+)?(?:sk|pk|api|token|secret|session|auth)[-_:= ]?[a-z0-9_\-]{8,}\b`)},
	{name: "otp", expression: regexp.MustCompile(`(?i)\b(?:otp|one[- ]?time|verification|code|验证码|校验码)[:：\s-]*\d{4,8}\b`)},
	{name: "account", expression: regexp.MustCompile(`(?i)\b(?:account|acct|order|invoice|customer|user)[-_:# ]?[a-z0-9]{5,}\b`)},
	{name: "windows-path", expression: regexp.MustCompile(`(?i)\b[a-z]:\\(?:[^\\\s]+\\)*[^\\\s]+`)},
	{name: "unix-path", expression: regexp.MustCompile(`(?:^|\s)/(?:home|users|var|tmp|private|etc)/[^\s]+`)},
	{name: "file-name", expression: regexp.MustCompile(`(?i)\b[^\s/\\]+\.(?:pdf|docx?|xlsx?|csv|txt|zip|png|jpe?g)\b`)},
	{name: "html", expression: regexp.MustCompile(`<[^>]{1,512}>`)},
}

func redactText(value string, policy Policy, extraTerms []string) (string, int) {
	value = strings.ToValidUTF8(value, "")
	count := 0
	for _, pattern := range redactionPatterns {
		value = pattern.expression.ReplaceAllStringFunc(value, func(string) string {
			count++
			return "[redacted:" + pattern.name + "]"
		})
	}
	terms := append(append([]string(nil), policy.SensitiveTerms...), extraTerms...)
	sort.Slice(terms, func(i, j int) bool {
		if len(terms[i]) != len(terms[j]) {
			return len(terms[i]) > len(terms[j])
		}
		return terms[i] < terms[j]
	})
	for _, term := range terms {
		term = strings.TrimSpace(term)
		if term == "" {
			continue
		}
		expression := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(term))
		value = expression.ReplaceAllStringFunc(value, func(string) string {
			count++
			return "[redacted:configured]"
		})
	}
	return value, count
}

func looksSensitive(value string, terms []string) bool {
	if strings.TrimSpace(value) == "" {
		return false
	}
	for _, pattern := range redactionPatterns {
		if pattern.expression.MatchString(value) {
			return true
		}
	}
	lower := strings.ToLower(value)
	for _, term := range terms {
		term = strings.ToLower(strings.TrimSpace(term))
		if term != "" && strings.Contains(lower, term) {
			return true
		}
	}
	if strings.Contains(value, "?") && strings.Contains(value, "=") {
		return true
	}
	if strings.Contains(value, "://") && strings.Contains(strings.SplitN(value, "://", 2)[1], "@") {
		return true
	}
	return highEntropy(value)
}

func RedactValue(value any, policy Policy, sensitiveTerms []string) (any, int) {
	switch typed := value.(type) {
	case string:
		redacted, count := redactText(typed, policy, sensitiveTerms)
		return redacted, count
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		result := make(map[string]any, len(typed))
		count := 0
		for _, key := range keys {
			lower := strings.ToLower(strings.TrimSpace(key))
			if forbiddenObservationKey(lower) {
				count++
				continue
			}
			redacted, nestedCount := RedactValue(typed[key], policy, sensitiveTerms)
			result[key] = redacted
			count += nestedCount
		}
		return result, count
	case []any:
		result := make([]any, len(typed))
		count := 0
		for index := range typed {
			result[index], count = redactNested(typed[index], result[index], count, policy, sensitiveTerms)
		}
		return result, count
	default:
		return value, 0
	}
}

func redactNested(input, output any, count int, policy Policy, terms []string) (any, int) {
	redacted, nestedCount := RedactValue(input, policy, terms)
	return redacted, count + nestedCount
}

func forbiddenObservationKey(key string) bool {
	for _, forbidden := range []string{"value", "password", "cookie", "storage", "headers", "authorization", "html", "outerhtml", "innerhtml", "filepath", "filename", "screenshotdata"} {
		if key == forbidden || strings.HasSuffix(key, forbidden) {
			return true
		}
	}
	return false
}

func redactSnapshot(snapshot PageContextSnapshot, policy Policy, sensitiveTerms []string) PageContextSnapshot {
	policy = policy.normalized()
	redacted := cloneSnapshot(snapshot)
	count := 0
	canonicalURL, _ := canonicalPageURL(redacted.URL)
	redactedURL, patternErr := pagePattern(canonicalURL, sensitiveTerms)
	if patternErr == nil {
		redacted.URL = redactedURL
		if redactedURL != canonicalURL {
			count++
		}
	} else {
		redacted.URL = canonicalURL
	}
	redacted.Title, count = redactText(redacted.Title, policy, sensitiveTerms)
	redacted.Title = truncateUTF8(redacted.Title, 512)
	text, textCount := redactText(redacted.TextSummary, policy, sensitiveTerms)
	redacted.TextSummary = truncateUTF8(text, policy.MaxTextBytes)
	count += textCount
	for index := range redacted.Elements {
		element := &redacted.Elements[index]
		element.NameHash = hashString(normalizedName(element.Name))
		name, nameCount := redactText(element.Name, policy, sensitiveTerms)
		element.Name = truncateUTF8(name, policy.MaxNameBytes)
		count += nameCount
		attributes := map[string]string{}
		attributeNames := make([]string, 0, len(element.Attributes))
		for name := range element.Attributes {
			attributeNames = append(attributeNames, name)
		}
		sort.Strings(attributeNames)
		for _, name := range attributeNames {
			value := element.Attributes[name]
			if !policy.isStableAttribute(name, value) {
				count++
				continue
			}
			clean, attributeCount := redactText(value, policy, sensitiveTerms)
			count += attributeCount
			if attributeCount == 0 {
				attributes[strings.ToLower(name)] = truncateUTF8(clean, policy.MaxAttributeBytes)
			}
		}
		element.Attributes = attributes
		state, stateCount := RedactValue(element.State, policy, sensitiveTerms)
		element.State, _ = state.(map[string]any)
		if element.State == nil {
			element.State = map[string]any{}
		}
		count += stateCount
		candidates := make([]SelectorCandidate, 0, len(element.SelectorCandidates))
		for _, candidate := range element.SelectorCandidates {
			if validateSelectorCandidate(candidate, policy) == nil {
				candidates = append(candidates, candidate)
			} else {
				count++
			}
		}
		if len(candidates) > 16 {
			count += len(candidates) - 16
			candidates = candidates[:16]
		}
		element.SelectorCandidates = candidates
		element.FramePath, count = redactPath(element.FramePath, policy, sensitiveTerms, count)
		element.ShadowPath, count = redactPath(element.ShadowPath, policy, sensitiveTerms, count)
	}
	redacted.Redaction.RedactedCount += count
	if count > 0 {
		redacted.Classification = "sensitive"
	} else if redacted.Classification == "" {
		redacted.Classification = "public"
	}
	return redacted
}

func redactPath(path []PathSegment, policy Policy, terms []string, count int) ([]PathSegment, int) {
	if len(path) > 16 {
		count += len(path) - 16
		path = path[:16]
	}
	result := make([]PathSegment, 0, len(path))
	for _, segment := range path {
		value, nestedCount := RedactValue(map[string]any(segment), policy, terms)
		count += nestedCount
		clean, _ := value.(map[string]any)
		for key, item := range clean {
			if strings.Contains(strings.ToLower(key), "url") || strings.EqualFold(key, "src") {
				if text, ok := item.(string); ok {
					canonical, err := canonicalPageURL(text)
					if err != nil {
						delete(clean, key)
						count++
					} else {
						clean[key] = canonical
					}
				}
			}
		}
		result = append(result, PathSegment(clean))
	}
	return result, count
}

func contextForProvider(snapshot PageContextSnapshot, request ContextRequest, policy Policy) (UntrustedPageContext, error) {
	policy = policy.normalized()
	contextSnapshot := redactSnapshot(snapshot, policy, request.SensitiveTerms)
	contextSnapshot.Kind = ContextKind
	contextSnapshot.SchemaVersion = SchemaVersion
	if len(request.RelevantElementRefs) > 0 {
		allowed := make(map[string]struct{}, len(request.RelevantElementRefs))
		for _, ref := range request.RelevantElementRefs {
			allowed[ref] = struct{}{}
		}
		filtered := make([]ElementRecord, 0, len(contextSnapshot.Elements))
		for _, element := range contextSnapshot.Elements {
			if _, ok := allowed[element.ElementRef]; ok {
				filtered = append(filtered, element)
			}
		}
		contextSnapshot.Redaction.TruncatedCount += len(contextSnapshot.Elements) - len(filtered)
		contextSnapshot.Elements = filtered
	}
	maxElements := policy.MaxElements
	if request.MaxElements > 0 && request.MaxElements < maxElements {
		maxElements = request.MaxElements
	}
	sort.SliceStable(contextSnapshot.Elements, func(i, j int) bool {
		left := elementRelevance(contextSnapshot.Elements[i])
		right := elementRelevance(contextSnapshot.Elements[j])
		if left != right {
			return left > right
		}
		if contextSnapshot.Elements[i].Order != contextSnapshot.Elements[j].Order {
			return contextSnapshot.Elements[i].Order < contextSnapshot.Elements[j].Order
		}
		return contextSnapshot.Elements[i].ElementRef < contextSnapshot.Elements[j].ElementRef
	})
	if len(contextSnapshot.Elements) > maxElements {
		contextSnapshot.Redaction.TruncatedCount += len(contextSnapshot.Elements) - maxElements
		contextSnapshot.Elements = contextSnapshot.Elements[:maxElements]
	}
	if err := enforceContextLimit(&contextSnapshot, policy.MaxContextBytes); err != nil {
		return UntrustedPageContext{}, err
	}
	return UntrustedPageContext(contextSnapshot), nil
}

func enforceContextLimit(snapshot *PageContextSnapshot, limit int) error {
	if snapshot == nil {
		return invalidRequest("page context is nil")
	}
	if limit <= 0 || limit > DefaultContextLimit {
		limit = DefaultContextLimit
	}
	snapshot.Redaction.SerializedBytes = 0
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		return newError(CodeContextLimit, "page context could not be serialized", false, err)
	}
	if len(encoded) > limit && snapshot.TextSummary != "" {
		snapshot.TextSummary = ""
		snapshot.Redaction.TruncatedCount++
		encoded, err = json.Marshal(snapshot)
	}
	for err == nil && len(encoded) > limit && len(snapshot.Elements) > 0 {
		snapshot.Elements = snapshot.Elements[:len(snapshot.Elements)-1]
		snapshot.Redaction.TruncatedCount++
		encoded, err = json.Marshal(snapshot)
	}
	if err != nil {
		return newError(CodeContextLimit, "page context could not be serialized", false, err)
	}
	if len(encoded) > limit {
		return newError(CodeContextLimit, fmt.Sprintf("page context metadata exceeds %d bytes", limit), false, nil)
	}
	for attempt := 0; attempt < 4; attempt++ {
		snapshot.Redaction.SerializedBytes = len(encoded)
		encoded, err = json.Marshal(snapshot)
		if err != nil {
			return newError(CodeContextLimit, "page context could not be serialized", false, err)
		}
		if snapshot.Redaction.SerializedBytes == len(encoded) {
			break
		}
	}
	if len(encoded) > limit {
		return newError(CodeContextLimit, fmt.Sprintf("page context exceeds %d bytes", limit), false, nil)
	}
	snapshot.Redaction.SerializedBytes = len(encoded)
	return nil
}

func elementRelevance(element ElementRecord) float64 {
	best := 0.0
	for _, candidate := range element.SelectorCandidates {
		if candidate.Score > best {
			best = candidate.Score
		}
	}
	if element.Role == "button" || element.Role == "link" || element.Role == "textbox" {
		best += 0.1
	}
	return best
}

func truncateUTF8(value string, maxBytes int) string {
	if maxBytes <= 0 || len(value) <= maxBytes {
		return value
	}
	value = value[:maxBytes]
	for !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}

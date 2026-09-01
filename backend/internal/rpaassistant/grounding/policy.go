package grounding

import (
	"encoding/base64"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

type Policy struct {
	MaxContextBytes   int
	MaxElements       int
	MaxTextBytes      int
	MaxNameBytes      int
	MaxAttributeBytes int
	SensitiveTerms    []string
	StableAttributes  map[string]struct{}
}

func DefaultPolicy() Policy {
	stableAttributes := map[string]struct{}{}
	for _, name := range []string{"id", "name", "type", "role", "aria-label", "title", "alt", "placeholder", "href", "data-testid", "data-test", "data-qa", "data-cy"} {
		stableAttributes[name] = struct{}{}
	}
	return Policy{
		MaxContextBytes:   DefaultContextLimit,
		MaxElements:       512,
		MaxTextBytes:      32768,
		MaxNameBytes:      512,
		MaxAttributeBytes: 512,
		StableAttributes:  stableAttributes,
	}
}

func (p Policy) normalized() Policy {
	defaults := DefaultPolicy()
	if p.MaxContextBytes <= 0 || p.MaxContextBytes > DefaultContextLimit {
		p.MaxContextBytes = defaults.MaxContextBytes
	}
	if p.MaxElements <= 0 || p.MaxElements > defaults.MaxElements {
		p.MaxElements = defaults.MaxElements
	}
	if p.MaxTextBytes <= 0 || p.MaxTextBytes > defaults.MaxTextBytes {
		p.MaxTextBytes = defaults.MaxTextBytes
	}
	if p.MaxNameBytes <= 0 || p.MaxNameBytes > defaults.MaxNameBytes {
		p.MaxNameBytes = defaults.MaxNameBytes
	}
	if p.MaxAttributeBytes <= 0 || p.MaxAttributeBytes > defaults.MaxAttributeBytes {
		p.MaxAttributeBytes = defaults.MaxAttributeBytes
	}
	if len(p.StableAttributes) == 0 {
		p.StableAttributes = defaults.StableAttributes
	}
	return p
}

func (p Policy) isStableAttribute(name, value string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if _, allowed := p.StableAttributes[name]; !allowed {
		return false
	}
	value = strings.TrimSpace(value)
	if value == "" || len(value) > p.normalized().MaxAttributeBytes {
		return false
	}
	if name == "id" && !stableToken(value) {
		return false
	}
	return !looksSensitive(value, p.SensitiveTerms)
}

var (
	cssAttributePattern   = regexp.MustCompile(`(?i)\[\s*([a-z_:][a-z0-9_:.\-]*)`)
	xpathAttributePattern = regexp.MustCompile(`(?i)@([a-z_:][a-z0-9_:.\-]*)`)
	quotedValuePattern    = regexp.MustCompile(`["']([^"']{4,})["']`)
	selectorTokenPattern  = regexp.MustCompile(`[a-zA-Z0-9_-]{20,}`)
	dynamicTokenPattern   = regexp.MustCompile(`(?i)(?:^|[-_])[a-f0-9]{8,}(?:$|[-_])|\d{6,}`)
	uuidPattern           = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	numericSegmentPattern = regexp.MustCompile(`^\d+$`)
	staticSlugPattern     = regexp.MustCompile(`^[\pL\pN][\pL\pN._~-]{0,63}$`)
)

func stableToken(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 96 || dynamicTokenPattern.MatchString(value) || highEntropy(value) {
		return false
	}
	digitCount := 0
	for _, character := range value {
		if unicode.IsDigit(character) {
			digitCount++
		}
	}
	return digitCount < 6
}

func validateSelectorCandidate(candidate SelectorCandidate, policy Policy) error {
	policy = policy.normalized()
	selector := strings.TrimSpace(candidate.Selector)
	if selector == "" || len(selector) > 4096 {
		return newError(CodeSelectorPrivacy, "selector is empty or exceeds the selector limit", false, nil)
	}
	if candidate.Kind != "cssSelector" && candidate.Kind != "xpath" {
		return newError(CodeSelectorPrivacy, "selector kind is not supported", false, nil)
	}
	lower := strings.ToLower(selector)
	if strings.Contains(lower, "text()") || strings.Contains(lower, "normalize-space(") || strings.Contains(lower, "document.") || strings.Contains(lower, "javascript:") {
		return newError(CodeSelectorPrivacy, "selector contains text or executable page data", false, nil)
	}
	for _, match := range cssAttributePattern.FindAllStringSubmatch(selector, -1) {
		if _, allowed := policy.StableAttributes[strings.ToLower(match[1])]; !allowed {
			return newError(CodeSelectorPrivacy, "selector uses a non-allowlisted attribute", false, nil)
		}
	}
	for _, match := range xpathAttributePattern.FindAllStringSubmatch(selector, -1) {
		if _, allowed := policy.StableAttributes[strings.ToLower(match[1])]; !allowed {
			return newError(CodeSelectorPrivacy, "selector uses a non-allowlisted attribute", false, nil)
		}
	}
	for _, match := range quotedValuePattern.FindAllStringSubmatch(selector, -1) {
		if looksSensitive(match[1], policy.SensitiveTerms) {
			return newError(CodeSelectorPrivacy, "selector contains sensitive page data", false, nil)
		}
	}
	if selectorContainsSensitiveLiteral(selector, policy.SensitiveTerms) {
		return newError(CodeSelectorPrivacy, "selector contains sensitive page data", false, nil)
	}
	return nil
}

func selectorContainsSensitiveLiteral(selector string, terms []string) bool {
	lower := strings.ToLower(selector)
	if strings.Contains(selector, "?") && strings.Contains(selector, "=") {
		return true
	}
	if strings.Contains(selector, "://") && strings.Contains(strings.SplitN(selector, "://", 2)[1], "@") {
		return true
	}
	for _, pattern := range redactionPatterns {
		switch pattern.name {
		case "phone", "html":
			continue
		}
		if pattern.expression.MatchString(selector) {
			return true
		}
	}
	for _, term := range terms {
		term = strings.ToLower(strings.TrimSpace(term))
		if term != "" && strings.Contains(lower, term) {
			return true
		}
	}
	for _, token := range selectorTokenPattern.FindAllString(selector, -1) {
		if highEntropy(token) {
			return true
		}
	}
	return false
}

func canonicalPageURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if strings.EqualFold(raw, "about:blank") {
		return "about:blank", nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", newError(CodeNavigationChanged, "page URL is invalid", true, err)
	}
	if parsed.User != nil {
		return "", newError(CodeSelectorPrivacy, "page URL contains embedded credentials", false, nil)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", newError(CodeSelectorPrivacy, "page URL scheme is not eligible for grounding", false, nil)
	}
	parsed.Scheme = scheme
	parsed.Host = strings.ToLower(parsed.Host)
	parsed.RawQuery = ""
	parsed.Fragment = ""
	parsed.RawFragment = ""
	parsed.ForceQuery = false
	if parsed.Path == "" {
		parsed.Path = "/"
	} else {
		parsed.Path = path.Clean(parsed.Path)
		if !strings.HasPrefix(parsed.Path, "/") {
			parsed.Path = "/" + parsed.Path
		}
	}
	return parsed.String(), nil
}

func PageURLGroundable(raw string) bool {
	_, err := canonicalPageURL(raw)
	return err == nil
}

func canonicalURLForComparison(raw string) string {
	canonical, _ := canonicalPageURL(raw)
	return canonical
}

func pagePattern(raw string, sensitiveTerms []string) (string, error) {
	canonical, err := canonicalPageURL(raw)
	if err != nil {
		return "", err
	}
	parsed, err := url.Parse(canonical)
	if err != nil {
		return "", newError(CodeSelectorPrivacy, "page URL could not be normalized", false, err)
	}
	segments := strings.Split(strings.TrimPrefix(parsed.EscapedPath(), "/"), "/")
	for index, escaped := range segments {
		segment, unescapeErr := url.PathUnescape(escaped)
		if unescapeErr != nil || dynamicPathSegment(segment, sensitiveTerms) {
			segments[index] = "{dynamic}"
			continue
		}
		segments[index] = url.PathEscape(strings.ToLower(segment))
	}
	patternPath := "/" + strings.Join(segments, "/")
	if patternPath == "/" || patternPath == "/." {
		patternPath = "/"
	}
	pattern := parsed.Scheme + "://" + parsed.Host + patternPath
	for len(pattern) > 256 && len(segments) > 0 {
		segments = segments[:len(segments)-1]
		pattern = parsed.Scheme + "://" + parsed.Host + "/" + strings.Join(segments, "/")
	}
	if len(pattern) > 256 {
		return "", newError(CodeSelectorPrivacy, "page pattern exceeds the persistence limit", false, nil)
	}
	return pattern, nil
}

func dynamicPathSegment(segment string, sensitiveTerms []string) bool {
	segment = strings.TrimSpace(segment)
	if segment == "" {
		return false
	}
	if numericSegmentPattern.MatchString(segment) || uuidPattern.MatchString(segment) || !staticSlugPattern.MatchString(segment) {
		return true
	}
	if strings.Contains(segment, "@") || looksSensitive(segment, sensitiveTerms) || highEntropy(segment) {
		return true
	}
	lower := strings.ToLower(segment)
	for _, extension := range []string{".pdf", ".doc", ".docx", ".xls", ".xlsx", ".csv", ".txt", ".zip", ".png", ".jpg", ".jpeg"} {
		if strings.HasSuffix(lower, extension) {
			return true
		}
	}
	return false
}

func highEntropy(value string) bool {
	value = strings.TrimSpace(value)
	if len(value) < 20 || strings.Contains(value, " ") {
		return false
	}
	classes := 0
	if strings.IndexFunc(value, unicode.IsLower) >= 0 {
		classes++
	}
	if strings.IndexFunc(value, unicode.IsUpper) >= 0 {
		classes++
	}
	if strings.IndexFunc(value, unicode.IsDigit) >= 0 {
		classes++
	}
	if strings.IndexFunc(value, func(character rune) bool { return !unicode.IsLetter(character) && !unicode.IsDigit(character) }) >= 0 {
		classes++
	}
	if classes >= 3 {
		return true
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(value, "="))
	return err == nil && len(decoded) >= 12
}

func stableAttributeNames(policy Policy) []string {
	names := make([]string, 0, len(policy.StableAttributes))
	for name := range policy.StableAttributes {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

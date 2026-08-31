package repair

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"trace-browser/backend/internal/rpaassistant/grounding"
)

type FailedStepInput struct {
	RunID              string
	StepID             string
	NodeID             string
	NodeType           string
	Status             string
	ErrorCode          string
	ErrorMessage       string
	Input              map[string]any
	Output             map[string]any
	DurationMS         int64
	PageURL            string
	NeighborNodeIDs    []string
	PriorRepairResults []string
	SnapshotID         string
	ContextCategories  []string
	ContextBytes       int
	RedactionCount     int
	CapturedAt         time.Time
}

func ClassifyFailure(input FailedStepInput, repairEligible bool) FailureCategory {
	if strings.EqualFold(strings.TrimSpace(input.Status), "cancelled") {
		return CategoryCancellation
	}
	switch strings.TrimSpace(input.ErrorCode) {
	case "selector_missing":
		return CategorySelectorMissing
	case "selector_ambiguous":
		return CategorySelectorAmbiguous
	case "selector_stale", "binding_stale", "context_stale":
		return CategorySelectorStale
	case "timeout":
		return CategoryTimeout
	case "navigation", "target_changed":
		return CategoryNavigation
	case "assertion", "condition":
		return CategoryAssertion
	case "input", "config":
		return CategoryInputConfig
	case "policy", "policy_prohibited":
		return CategoryPolicy
	case "cancelled":
		return CategoryCancellation
	case "unsupported":
		return CategoryUnsupported
	}
	if repairEligible {
		return CategoryRuntime
	}
	return CategoryUnsupported
}

func BuildSanitizedEvidence(input FailedStepInput, category FailureCategory, chainID string) (SanitizedEvidence, error) {
	policy := grounding.Policy{}
	errorValue, redactions := grounding.RedactValue(input.ErrorMessage, policy, nil)
	errorSummary, _ := errorValue.(string)
	errorSummary = truncateEvidenceText(errorSummary, 1024)
	inputSummary, inputRedactions := boundedSummary(input.Input, policy)
	outputSummary, outputRedactions := boundedSummary(input.Output, policy)
	redactions += inputRedactions + outputRedactions
	contextCategories := boundedStrings(input.ContextCategories, 16, 64)
	neighbors := boundedStrings(input.NeighborNodeIDs, 8, 128)
	prior := boundedStrings(input.PriorRepairResults, MaxAttempts, 256)
	capturedAt := input.CapturedAt.UTC()
	if capturedAt.IsZero() {
		capturedAt = time.Now().UTC()
	}
	return SanitizedEvidence{
		SchemaVersion: SchemaVersion, FailureChainID: strings.TrimSpace(chainID), RunID: strings.TrimSpace(input.RunID),
		StepID: strings.TrimSpace(input.StepID), NodeID: strings.TrimSpace(input.NodeID), NodeType: strings.TrimSpace(input.NodeType),
		Category: category, ErrorCode: boundedCode(input.ErrorCode), ErrorSummary: errorSummary,
		InputSummary: inputSummary, OutputSummary: outputSummary, DurationMS: input.DurationMS,
		PageOrigin: pageOrigin(input.PageURL), NeighborNodeIDs: neighbors, PriorRepairResults: prior,
		ContextSnapshotID: strings.TrimSpace(input.SnapshotID), ContextCategories: contextCategories,
		ContextBytes: input.ContextBytes, RedactionCount: input.RedactionCount + redactions, CapturedAt: capturedAt,
	}, nil
}

func boundedSummary(value map[string]any, policy grounding.Policy) (any, int) {
	sanitized, removed := sanitizeEvidenceValue(value, 0)
	redacted, count := grounding.RedactValue(sanitized, policy, nil)
	count += removed
	encoded, err := json.Marshal(redacted)
	if err == nil && len(encoded) <= 4096 {
		return redacted, count
	}
	hash := sha256.Sum256(encoded)
	return map[string]any{
		"kind": "redacted_summary", "truncated": true, "bytes": len(encoded), "sha256": hex.EncodeToString(hash[:]),
	}, count
}

func sanitizeEvidenceValue(value any, depth int) (any, int) {
	if depth >= 6 {
		return nil, 1
	}
	switch typed := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		if len(keys) > 32 {
			keys = keys[:32]
		}
		result := make(map[string]any, len(keys))
		removed := len(typed) - len(keys)
		for _, key := range keys {
			if forbiddenEvidenceKey(key) {
				removed++
				continue
			}
			child, childRemoved := sanitizeEvidenceValue(typed[key], depth+1)
			removed += childRemoved
			result[key] = child
		}
		return result, removed
	case []any:
		limit := len(typed)
		if limit > 32 {
			limit = 32
		}
		result := make([]any, 0, limit)
		removed := len(typed) - limit
		for _, child := range typed[:limit] {
			clean, childRemoved := sanitizeEvidenceValue(child, depth+1)
			removed += childRemoved
			result = append(result, clean)
		}
		return result, removed
	case string:
		return truncateEvidenceText(typed, 1024), 0
	default:
		return typed, 0
	}
}

func forbiddenEvidenceKey(key string) bool {
	normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.TrimSpace(key)))
	for _, fragment := range []string{
		"selector", "elementref", "pagecontext", "pagesnapshot", "screenshot", "cookie",
		"localstorage", "sessionstorage", "credential", "apikey", "password", "formvalue",
		"rawlog", "checkpoint", "variables", "authorization", "bearer",
	} {
		if strings.Contains(normalized, fragment) {
			return true
		}
	}
	return false
}

func boundedStrings(values []string, limit, maxBytes int) []string {
	result := make([]string, 0, minInt(len(values), limit))
	seen := map[string]bool{}
	for _, value := range values {
		value = truncateEvidenceText(strings.TrimSpace(value), maxBytes)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
		if len(result) == limit {
			break
		}
	}
	return result
}

func boundedCode(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if len(value) > 128 {
		value = value[:128]
	}
	return value
}

func pageOrigin(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	return strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host)
}

func truncateEvidenceText(value string, maxBytes int) string {
	value = strings.ToValidUTF8(value, "")
	if maxBytes <= 0 || len(value) <= maxBytes {
		return value
	}
	value = value[:maxBytes]
	for !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}

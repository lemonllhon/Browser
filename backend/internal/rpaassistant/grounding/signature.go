package grounding

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"unicode"
)

func normalizedName(value string) string {
	value = strings.ToValidUTF8(value, "")
	value = strings.Join(strings.Fields(strings.ToLower(value)), " ")
	return strings.Map(func(character rune) rune {
		if unicode.IsControl(character) {
			return -1
		}
		return character
	}, value)
}

func hashString(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func stableAttributesHash(attributes map[string]string, policy Policy) string {
	policy = policy.normalized()
	normalized := make(map[string]string, len(attributes))
	for key, value := range attributes {
		if policy.isStableAttribute(key, value) {
			normalized[strings.ToLower(key)] = value
		}
	}
	keys := make([]string, 0, len(normalized))
	for key := range normalized {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+normalized[key])
	}
	return hashString(strings.Join(parts, "\x00"))
}

func fingerprintForElement(element ElementRecord, policy Policy) SelectorFingerprint {
	coarsePathHash := element.CoarsePathHash
	if coarsePathHash == "" {
		coarsePathHash = hashString(element.CoarsePath)
	}
	return SelectorFingerprint{
		Tag:                  strings.ToLower(strings.TrimSpace(element.Tag)),
		Role:                 strings.ToLower(strings.TrimSpace(element.Role)),
		NameHash:             element.NameHash,
		StableAttributesHash: stableAttributesHash(element.Attributes, policy),
		CoarsePathHash:       coarsePathHash,
	}
}

func DOMSignature(snapshot PageContextSnapshot, policy Policy) string {
	type signatureElement struct {
		TargetID    string              `json:"targetId"`
		FramePath   []PathSegment       `json:"framePath"`
		Fingerprint SelectorFingerprint `json:"fingerprint"`
	}
	elements := make([]signatureElement, 0, len(snapshot.Elements))
	for _, element := range snapshot.Elements {
		elements = append(elements, signatureElement{
			TargetID:    element.TargetID,
			FramePath:   clonePath(element.FramePath),
			Fingerprint: fingerprintForElement(element, policy),
		})
	}
	sort.SliceStable(elements, func(i, j int) bool {
		left, _ := json.Marshal(elements[i])
		right, _ := json.Marshal(elements[j])
		return string(left) < string(right)
	})
	payload := struct {
		Version   int                `json:"version"`
		TargetID  string             `json:"targetId"`
		URL       string             `json:"url"`
		FrameTree []PathSegment      `json:"frameTree"`
		Elements  []signatureElement `json:"elements"`
	}{Version: MatchingVersion, TargetID: snapshot.TargetID, URL: snapshot.CanonicalURL, FrameTree: clonePath(snapshot.FrameTree), Elements: elements}
	encoded, _ := json.Marshal(payload)
	return hashString(string(encoded))
}

func MaterialChange(previous, current PageContextSnapshot, requiredRefs []string, policy Policy) FreshnessResult {
	result := FreshnessResult{Fresh: true}
	if previous.TargetID != current.TargetID {
		result.Reasons = append(result.Reasons, "target_changed")
	}
	if previous.TargetGeneration != "" && previous.TargetGeneration != current.TargetGeneration {
		result.Reasons = append(result.Reasons, "target_generation_changed")
	}
	if previous.CanonicalURL != current.CanonicalURL {
		result.Reasons = append(result.Reasons, "navigation_changed")
	}
	if !pathsEqual(previous.FrameTree, current.FrameTree) {
		result.Reasons = append(result.Reasons, "frame_tree_changed")
	}
	previousSet := fingerprintCounts(previous.Elements, policy)
	currentSet := fingerprintCounts(current.Elements, policy)
	common := 0
	for fingerprint, previousCount := range previousSet {
		currentCount := currentSet[fingerprint]
		if currentCount < previousCount {
			common += currentCount
		} else {
			common += previousCount
		}
	}
	denominator := len(previous.Elements)
	if len(current.Elements) > denominator {
		denominator = len(current.Elements)
	}
	if denominator > 0 {
		result.ChangeRatio = roundScore(1 - float64(common)/float64(denominator))
	}
	if result.ChangeRatio > 0.30+1e-9 {
		result.Reasons = append(result.Reasons, "interactive_set_changed")
	}
	for _, ref := range requiredRefs {
		expected, ok := elementByRef(previous.Elements, ref)
		if !ok {
			result.Reasons = append(result.Reasons, "required_element_missing")
			continue
		}
		expectation := expectationFromElement(expected, policy)
		if _, err := MatchV1(expectation, current.Elements, policy); err != nil {
			result.Reasons = append(result.Reasons, "required_element_changed")
		}
	}
	result.Material = len(result.Reasons) > 0
	result.Fresh = !result.Material
	return result
}

func fingerprintCounts(elements []ElementRecord, policy Policy) map[string]int {
	result := make(map[string]int, len(elements))
	for _, element := range elements {
		fingerprint := fingerprintForElement(element, policy)
		encoded, _ := json.Marshal(struct {
			TargetID    string              `json:"targetId"`
			FramePath   []PathSegment       `json:"framePath"`
			Fingerprint SelectorFingerprint `json:"fingerprint"`
		}{element.TargetID, element.FramePath, fingerprint})
		result[string(encoded)]++
	}
	return result
}

func elementByRef(elements []ElementRecord, ref string) (ElementRecord, bool) {
	for _, element := range elements {
		if element.ElementRef == ref {
			return element, true
		}
	}
	return ElementRecord{}, false
}

func pathsEqual(left, right []PathSegment) bool {
	if len(left) == 0 && len(right) == 0 {
		return true
	}
	leftJSON, _ := json.Marshal(left)
	rightJSON, _ := json.Marshal(right)
	return string(leftJSON) == string(rightJSON)
}

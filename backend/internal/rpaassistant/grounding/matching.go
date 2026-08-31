package grounding

import (
	"encoding/json"
	"math"
	"sort"
	"strings"
)

const (
	selectorWeight     = 0.35
	attributesWeight   = 0.25
	tagRoleWeight      = 0.15
	nameWeight         = 0.15
	framePathWeight    = 0.10
	minimumMatchScore  = 0.85
	minimumMatchMargin = 0.10
)

type scoredElement struct {
	element ElementRecord
	score   float64
}

func MatchV1(expected MatchExpectation, candidates []ElementRecord, policy Policy) (MatchResult, error) {
	eligible := make([]scoredElement, 0, len(candidates))
	targetSeen := false
	frameSeen := false
	shadowSeen := false
	for _, candidate := range candidates {
		if strings.TrimSpace(expected.TargetID) != "" && candidate.TargetID != expected.TargetID {
			continue
		}
		targetSeen = true
		if !pathsEqual(expected.FramePath, candidate.FramePath) {
			continue
		}
		frameSeen = true
		if !pathsEqual(expected.ShadowPath, candidate.ShadowPath) {
			continue
		}
		shadowSeen = true
		eligible = append(eligible, scoredElement{element: candidate, score: matchScore(expected, candidate, policy)})
	}
	if !targetSeen {
		return MatchResult{}, newError(CodeTargetChanged, "grounded target no longer exists", true, nil)
	}
	if !frameSeen {
		return MatchResult{}, newError(CodeTargetChanged, "grounded frame no longer exists", true, nil)
	}
	if !shadowSeen {
		return MatchResult{}, newError(CodeBoundaryUnresolved, "grounded shadow boundary no longer exists", true, nil)
	}
	if len(eligible) == 0 {
		return MatchResult{}, newError(CodeElementNotFound, "grounded element no longer exists", true, nil)
	}
	sort.SliceStable(eligible, func(i, j int) bool {
		if eligible[i].score != eligible[j].score {
			return eligible[i].score > eligible[j].score
		}
		return eligible[i].element.ElementRef < eligible[j].element.ElementRef
	})
	best := eligible[0]
	secondScore := 0.0
	if len(eligible) > 1 {
		secondScore = eligible[1].score
	}
	margin := best.score - secondScore
	if best.score+1e-9 < minimumMatchScore {
		return MatchResult{}, newError(CodeMatchBelowThreshold, "element match score is below 0.85", true, nil)
	}
	if len(eligible) > 1 && margin+1e-9 < minimumMatchMargin {
		return MatchResult{}, newError(CodeElementAmbiguous, "element match margin is below 0.10", true, nil)
	}
	return MatchResult{Element: cloneElement(best.element), Score: roundScore(best.score), Margin: roundScore(margin)}, nil
}

func matchScore(expected MatchExpectation, candidate ElementRecord, policy Policy) float64 {
	fingerprint := fingerprintForElement(candidate, policy)
	selectorScore := preferredSelectorQuality(expected.Selected, candidate.SelectorCandidates)
	attributeScore := boolScore(expected.Fingerprint.StableAttributesHash != "" && expected.Fingerprint.StableAttributesHash == fingerprint.StableAttributesHash)
	tagScore := boolScore(strings.EqualFold(expected.Fingerprint.Tag, fingerprint.Tag))
	roleScore := boolScore(strings.EqualFold(expected.Fingerprint.Role, fingerprint.Role))
	nameScore := boolScore(expected.Fingerprint.NameHash != "" && expected.Fingerprint.NameHash == fingerprint.NameHash)
	coarseScore := boolScore(expected.Fingerprint.CoarsePathHash != "" && expected.Fingerprint.CoarsePathHash == fingerprint.CoarsePathHash)
	frameScore := boolScore(pathsEqual(expected.FramePath, candidate.FramePath))
	return selectorWeight*selectorScore + attributesWeight*attributeScore + tagRoleWeight*((tagScore+roleScore)/2) + nameWeight*nameScore + framePathWeight*((frameScore+coarseScore)/2)
}

func preferredSelectorQuality(expected SelectorCandidate, candidates []SelectorCandidate) float64 {
	best := 0.0
	for _, candidate := range candidates {
		if candidate.MatchCount != 1 {
			continue
		}
		quality := 0.0
		switch candidate.Stability {
		case "high":
			quality = 1
		case "medium":
			quality = 0.5
		case "low":
			quality = 0
		}
		if expected.Selector != "" && candidate.Kind == expected.Kind && candidate.Selector == expected.Selector && quality < 1 {
			quality = math.Min(1, quality+0.25)
		}
		if quality > best {
			best = quality
		}
	}
	return best
}

func expectationFromElement(element ElementRecord, policy Policy) MatchExpectation {
	selected := SelectorCandidate{}
	for _, candidate := range element.SelectorCandidates {
		if candidate.MatchCount == 1 && (selected.Selector == "" || candidate.Score > selected.Score) {
			selected = candidate
		}
	}
	return MatchExpectation{
		TargetID:    element.TargetID,
		Selected:    selected,
		FramePath:   clonePath(element.FramePath),
		ShadowPath:  clonePath(element.ShadowPath),
		Fingerprint: fingerprintForElement(element, policy),
	}
}

func expectationFromBinding(targetID string, binding SelectorBinding) MatchExpectation {
	return MatchExpectation{
		TargetID:    targetID,
		Selected:    binding.Selected,
		FramePath:   clonePath(binding.FramePath),
		ShadowPath:  clonePath(binding.ShadowPath),
		Fingerprint: binding.Fingerprint,
	}
}

func boolScore(value bool) float64 {
	if value {
		return 1
	}
	return 0
}

func roundScore(value float64) float64 {
	return math.Round(value*1000000) / 1000000
}

func decodeBinding(value any) (SelectorBinding, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return SelectorBinding{}, err
	}
	var binding SelectorBinding
	if err := json.Unmarshal(encoded, &binding); err != nil {
		return SelectorBinding{}, err
	}
	return binding, nil
}

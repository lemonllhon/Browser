package backend

import (
	"fmt"
	"net/url"
	"strings"
	"sync"

	"trace-browser/backend/internal/rpaassistant/grounding"
)

type aiAgentGroundingState struct {
	mu             sync.RWMutex
	available      bool
	origin         string
	selectorsByRef map[string]grounding.SelectorCandidate
	allowed        map[string]bool
}

func newAIAgentGroundingState() *aiAgentGroundingState {
	return &aiAgentGroundingState{
		selectorsByRef: map[string]grounding.SelectorCandidate{},
		allowed:        map[string]bool{},
	}
}

func (s *aiAgentGroundingState) update(summary grounding.SnapshotSummary, page grounding.UntrustedPageContext) {
	if s == nil {
		return
	}
	byRef := map[string]grounding.SelectorCandidate{}
	allowed := map[string]bool{}
	for _, element := range page.Elements {
		best := grounding.SelectorCandidate{}
		for _, candidate := range element.SelectorCandidates {
			if strings.TrimSpace(candidate.Selector) == "" {
				continue
			}
			allowed[candidate.Kind+"\x00"+candidate.Selector] = true
			if best.Selector == "" || candidate.Score > best.Score {
				best = candidate
			}
		}
		if strings.TrimSpace(element.ElementRef) != "" && best.Selector != "" {
			byRef[element.ElementRef] = best
		}
	}
	s.mu.Lock()
	s.available = true
	s.origin = aiAgentURLOrigin(summary.URL)
	s.selectorsByRef = byRef
	s.allowed = allowed
	s.mu.Unlock()
}

func (s *aiAgentGroundingState) safeElements(page grounding.UntrustedPageContext) []map[string]any {
	result := make([]map[string]any, 0, len(page.Elements))
	for _, element := range page.Elements {
		result = append(result, map[string]any{
			"elementRef": element.ElementRef,
			"tag":        element.Tag,
			"role":       element.Role,
			"name":       element.Name,
			"state":      element.State,
		})
	}
	return result
}

func (s *aiAgentGroundingState) resolve(ref string) (grounding.SelectorCandidate, bool) {
	if s == nil {
		return grounding.SelectorCandidate{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	candidate, ok := s.selectorsByRef[strings.TrimSpace(ref)]
	return candidate, ok
}

func (s *aiAgentGroundingState) admits(kind, selector string) bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.available && s.allowed[strings.TrimSpace(kind)+"\x00"+strings.TrimSpace(selector)]
}

func (s *aiAgentGroundingState) targetOrigin() string {
	if s == nil {
		return ""
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.origin
}

func (s *aiAgentGroundingState) groundedToolParams(tool string, input map[string]any) (map[string]any, error) {
	params := cloneAnyMap(input)
	groundSelector := func(target map[string]any, required bool) error {
		findBy := strings.TrimSpace(firstNonEmpty(stringFromAny(target["findBy"]), "cssSelector"))
		selector := strings.TrimSpace(stringFromAny(target["selector"]))
		if ref := strings.TrimSpace(stringFromAny(target["elementRef"])); ref != "" {
			candidate, ok := s.resolve(ref)
			if !ok {
				return fmt.Errorf("grounding elementRef %q is stale or unavailable", ref)
			}
			selector = candidate.Selector
			findBy = candidate.Kind
			target["selector"] = selector
			target["findBy"] = findBy
			delete(target, "elementRef")
		}
		if selector == "" {
			if required {
				return fmt.Errorf("grounding elementRef is required")
			}
			return nil
		}
		if !s.admits(findBy, selector) {
			return fmt.Errorf("selector was not admitted by the latest grounding snapshot")
		}
		return nil
	}

	switch tool {
	case "click", "get-text":
		if err := groundSelector(params, true); err != nil {
			return nil, err
		}
	case "scroll":
		if strings.TrimSpace(stringFromAny(params["elementRef"])) != "" || strings.TrimSpace(stringFromAny(params["selector"])) != "" {
			if err := groundSelector(params, true); err != nil {
				return nil, err
			}
		}
	case "forms":
		if rawFields, ok := params["formFields"].([]any); ok && len(rawFields) > 0 {
			fields := make([]any, 0, len(rawFields))
			for _, rawField := range rawFields {
				field, ok := rawField.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("formFields must contain objects")
				}
				field = cloneAnyMap(field)
				if err := groundSelector(field, true); err != nil {
					return nil, err
				}
				fields = append(fields, field)
			}
			params["formFields"] = fields
		} else if err := groundSelector(params, true); err != nil {
			return nil, err
		}
	}
	return params, nil
}

func aiAgentURLOrigin(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	return strings.ToLower(parsed.Scheme + "://" + parsed.Host)
}

func (s *aiAgentGroundingState) admitsNavigation(raw string) bool {
	want := aiAgentURLOrigin(raw)
	return want != "" && want == s.targetOrigin()
}

package grounding

import (
	"context"
	"sort"
	"strings"

	sharedrpa "trace-browser/shared/rpa"
)

func (s *Service) ResolveAssignments(ctx context.Context, req ResolveAssignmentsRequest) (ResolvedAssignments, error) {
	if err := s.requireCollector(); err != nil {
		return ResolvedAssignments{}, err
	}
	if err := s.requireCatalog(); err != nil {
		return ResolvedAssignments{}, err
	}
	if err := ctx.Err(); err != nil {
		return ResolvedAssignments{}, err
	}
	snapshot, err := s.store.Get(strings.TrimSpace(req.SnapshotID))
	if err != nil {
		return ResolvedAssignments{}, err
	}
	if len(req.Assignments) == 0 || len(req.Targets) == 0 {
		return ResolvedAssignments{}, invalidRequest("at least one assignment and target are required")
	}
	current, err := s.collectCurrent(ctx, snapshot.ProfileID, snapshot.TargetID)
	if err != nil {
		return ResolvedAssignments{}, err
	}
	requiredRefs := make([]string, 0, len(req.Assignments))
	for _, assignment := range req.Assignments {
		if assignment.Required {
			requiredRefs = append(requiredRefs, assignment.ElementRef)
		}
	}
	freshness := MaterialChange(snapshot, current, requiredRefs, s.policy)
	if freshness.Material {
		s.store.RevokeSnapshot(snapshot.SnapshotID)
		return ResolvedAssignments{}, freshnessError(freshness)
	}
	if req.Source == "" {
		req.Source = "ai-element-ref"
	}
	return s.applyAssignments(snapshot, current, req)
}

func (s *Service) RegisterUserPick(ctx context.Context, req UserPickObservation) (UserPickToken, error) {
	if err := s.requireCatalog(); err != nil {
		return UserPickToken{}, err
	}
	if err := ctx.Err(); err != nil {
		return UserPickToken{}, err
	}
	req.ProfileID = strings.TrimSpace(req.ProfileID)
	req.TargetID = strings.TrimSpace(req.TargetID)
	if req.ProfileID == "" || req.TargetID == "" || strings.TrimSpace(req.PageURL) == "" {
		return UserPickToken{}, invalidRequest("user pick profile, target, and page URL are required")
	}
	if _, err := canonicalPageURL(req.PageURL); err != nil {
		return UserPickToken{}, err
	}
	if strings.TrimSpace(req.Target.NodeType) == "" || strings.TrimSpace(req.Assignment.ConfigPath) == "" {
		return UserPickToken{}, invalidRequest("user pick node type and config path are required")
	}
	contract, _, err := s.assignmentContract(req.Target, req.Assignment, true)
	if err != nil {
		return UserPickToken{}, err
	}
	if req.HostCoordinate != nil {
		if contract.SelectorActionPath == "" {
			return UserPickToken{}, newError(CodeBoundaryUnresolved, "coordinate strategy has no catalog action path", false, nil)
		}
		strategy, action, strategyErr := normalizeHostCoordinateStrategy(*req.HostCoordinate, s.policy)
		if strategyErr != nil {
			return UserPickToken{}, strategyErr
		}
		req.HostCoordinate = &strategy
		req.Element.FramePath = clonePath(strategy.FramePath)
		req.Element.ShadowPath = clonePath(strategy.ShadowPath)
		req.Element.SelectorAction = action
		req.Element.SelectorCandidates = []SelectorCandidate{{
			Kind: "cssSelector", Selector: strategy.HostSelector, Score: 1, Stability: "high", MatchCount: 1,
		}}
	}
	if len(req.Element.SelectorCandidates) == 0 {
		return UserPickToken{}, newError(CodeElementNotFound, "user pick has no selector candidates", false, nil)
	}
	candidateIDs := make([]string, len(req.Element.SelectorCandidates))
	for index := range req.Element.SelectorCandidates {
		candidateID, err := s.store.NewID("candidate")
		if err != nil {
			return UserPickToken{}, newError(CodeUserPickNotFound, "user pick candidate ID could not be created", true, err)
		}
		req.Element.SelectorCandidates[index].CandidateID = candidateID
		candidateIDs[index] = candidateID
	}
	ref, err := s.store.NewID("element")
	if err != nil {
		return UserPickToken{}, newError(CodeUserPickNotFound, "user pick element reference could not be created", true, err)
	}
	req.Assignment.ElementRef = ref
	req.Element.TargetID = req.TargetID
	token, err := s.store.RegisterUserPick(req)
	token.CandidateIDs = candidateIDs
	return token, err
}

func (s *Service) ConsumeUserPick(ctx context.Context, req ConsumeUserPickRequest) (ResolvedAssignments, error) {
	if err := s.requireCollector(); err != nil {
		return ResolvedAssignments{}, err
	}
	if err := s.requireCatalog(); err != nil {
		return ResolvedAssignments{}, err
	}
	if err := ctx.Err(); err != nil {
		return ResolvedAssignments{}, err
	}
	observation, err := s.store.ClaimUserPick(req.Token, req.CandidateID)
	if err != nil {
		return ResolvedAssignments{}, err
	}
	resolved, err := s.consumeUserPickObservation(ctx, req, observation)
	if err != nil {
		s.store.RestoreUserPick(req.Token, observation)
	}
	return resolved, err
}

func (s *Service) consumeUserPickObservation(ctx context.Context, req ConsumeUserPickRequest, observation UserPickObservation) (ResolvedAssignments, error) {
	if candidateID := strings.TrimSpace(req.CandidateID); candidateID != "" {
		candidate, ok := userPickCandidateByID(observation.Element.SelectorCandidates, candidateID)
		if !ok {
			return ResolvedAssignments{}, invalidRequest("user pick candidate ID is not scoped to the token")
		}
		observation.Assignment.PreferredCandidate = &candidate
	}
	canonicalURL, err := canonicalPageURL(observation.PageURL)
	if err != nil {
		return ResolvedAssignments{}, err
	}
	element := elementFromCollected(observation.Element, observation.Assignment.ElementRef, 0, observation.TargetID)
	previous := PageContextSnapshot{
		SchemaVersion: SchemaVersion, Kind: ContextKind, SnapshotID: "user-pick",
		ProfileID: observation.ProfileID, TargetID: observation.TargetID, URL: canonicalURL,
		CanonicalURL: canonicalURL, CapturedAt: s.store.clock.Now().UTC(), Elements: []ElementRecord{element},
	}
	current, err := s.collectCurrent(ctx, observation.ProfileID, observation.TargetID)
	if err != nil {
		return ResolvedAssignments{}, err
	}
	if current.CanonicalURL != previous.CanonicalURL {
		return ResolvedAssignments{}, newError(CodeNavigationChanged, "page navigated after the user pick", true, nil)
	}
	if observation.TargetGeneration != "" && observation.TargetGeneration != current.TargetGeneration {
		return ResolvedAssignments{}, newError(CodeTargetChanged, "page target lifecycle changed after the user pick", true, nil)
	}
	if observation.HostCoordinate != nil {
		return s.resolveHostCoordinatePick(ctx, observation, current)
	}
	return s.resolveUserPick(ctx, observation, current)
}

func (s *Service) VerifyBindings(ctx context.Context, req VerifyBindingsRequest) (BindingVerification, error) {
	if err := ctx.Err(); err != nil {
		return BindingVerification{}, err
	}
	if err := s.requireCatalog(); err != nil {
		return BindingVerification{}, err
	}
	if !req.DeferDOMValidation && strings.TrimSpace(req.ProfileID) == "" {
		return BindingVerification{}, invalidRequest("profile ID is required")
	}
	if !definitionHasSelectorBindings(req.Definition, s.catalog) {
		return legacyBindingVerification(req.Definition, s.catalog), nil
	}
	var current PageContextSnapshot
	if !req.DeferDOMValidation {
		if err := s.requireCollector(); err != nil {
			return BindingVerification{}, err
		}
		var err error
		current, err = s.collectCurrent(ctx, req.ProfileID, req.TargetID)
		if err != nil {
			return BindingVerification{}, err
		}
	}
	verification := BindingVerification{Fresh: true, DOMSignature: current.DOMSignature, Results: []BindingResult{}}
	for _, node := range req.Definition.Nodes {
		catalogNode, ok := catalogNodeByType(s.catalog, node.Type)
		if !ok {
			return BindingVerification{}, newError(CodeCatalogMismatch, "workflow node type is absent from the catalog", false, nil)
		}
		for _, contract := range catalogNode.SelectorAssignments {
			for _, configPath := range concreteSelectorPaths(contract, node.Config) {
				nativeSelector, _ := valueAtConfigPath(node.Config, configPath)
				bindingValue, bound := bindingAtPath(node.Config, contract.BindingPath, configPath)
				if !bound {
					if strings.TrimSpace(stringValue(nativeSelector)) != "" {
						verification.LegacySelectorCount++
						verification.Results = append(verification.Results, BindingResult{NodeID: node.ID, ConfigPath: configPath, BindingRole: contract.Role, Status: "legacy-unbound"})
					}
					continue
				}
				verification.CheckedBindingCount++
				result := BindingResult{NodeID: node.ID, ConfigPath: configPath, BindingRole: contract.Role, Status: "valid"}
				binding, decodeErr := decodeBinding(bindingValue)
				if decodeErr != nil || binding.SchemaVersion != SchemaVersion || binding.MatchingVersion != MatchingVersion {
					result.Status, result.Reason = "invalid", "binding_contract"
					verification.markBindingFailure(result)
					continue
				}
				findByPath := concreteCompanionPath(contract.FindByPath, contract.FindByPathPattern, contract, configPath)
				findByValue, _ := valueAtConfigPath(node.Config, findByPath)
				if strings.TrimSpace(stringValue(nativeSelector)) != binding.Selected.Selector || (findByPath != "" && strings.TrimSpace(stringValue(findByValue)) != binding.Selected.Kind) {
					result.Status, result.Reason = "invalid", "native_selector_mismatch"
					verification.markBindingFailure(result)
					continue
				}
				if req.DeferDOMValidation {
					result.Status, result.Reason = "deferred", "runtime_resolution"
					verification.Results = append(verification.Results, result)
					continue
				}
				if !pagePatternMatches(binding.PagePattern, current.CanonicalURL) {
					result.Status, result.Reason = "stale", "page_pattern_mismatch"
					verification.markBindingFailure(result)
					continue
				}
				if binding.Source == "user-pick" {
					matched, matchErr := s.resolveUserPickBinding(ctx, req.ProfileID, req.TargetID, current.TargetGeneration, binding)
					if matchErr != nil {
						result.Status, result.Reason = "stale", groundingErrorReason(matchErr)
						verification.markBindingFailure(result)
						continue
					}
					result.Score = 1
					result.Tag = strings.ToLower(strings.TrimSpace(matched.Tag))
					result.Role = strings.ToLower(strings.TrimSpace(matched.Role))
					result.Semantic = bindingRiskSemantic(matched)
					verification.Results = append(verification.Results, result)
					continue
				}
				match, matchErr := MatchV1(expectationFromBinding(current.TargetID, binding), current.Elements, s.policy)
				if matchErr != nil {
					result.Status, result.Reason = "stale", groundingErrorReason(matchErr)
					verification.markBindingFailure(result)
					continue
				}
				result.Score = match.Score
				result.Tag = strings.ToLower(strings.TrimSpace(match.Element.Tag))
				result.Role = strings.ToLower(strings.TrimSpace(match.Element.Role))
				result.Semantic = bindingRiskSemantic(match.Element)
				verification.Results = append(verification.Results, result)
			}
		}
	}
	return verification, nil
}

func definitionHasSelectorBindings(definition sharedrpa.WorkflowDefinition, catalog sharedrpa.NodeCatalog) bool {
	for _, node := range definition.Nodes {
		catalogNode, ok := catalogNodeByType(catalog, node.Type)
		if !ok {
			return true
		}
		for _, contract := range catalogNode.SelectorAssignments {
			for _, configPath := range concreteSelectorPaths(contract, node.Config) {
				if _, bound := bindingAtPath(node.Config, contract.BindingPath, configPath); bound {
					return true
				}
			}
		}
	}
	return false
}

func legacyBindingVerification(definition sharedrpa.WorkflowDefinition, catalog sharedrpa.NodeCatalog) BindingVerification {
	verification := BindingVerification{Fresh: true, Results: []BindingResult{}}
	for _, node := range definition.Nodes {
		catalogNode, ok := catalogNodeByType(catalog, node.Type)
		if !ok {
			verification.Fresh = false
			verification.MaterialChange = true
			continue
		}
		for _, contract := range catalogNode.SelectorAssignments {
			for _, configPath := range concreteSelectorPaths(contract, node.Config) {
				nativeSelector, _ := valueAtConfigPath(node.Config, configPath)
				if strings.TrimSpace(stringValue(nativeSelector)) == "" {
					continue
				}
				verification.LegacySelectorCount++
				verification.Results = append(verification.Results, BindingResult{
					NodeID: node.ID, ConfigPath: configPath, BindingRole: contract.Role, Status: "legacy-unbound",
				})
			}
		}
	}
	return verification
}

func bindingRiskSemantic(element ElementRecord) string {
	role := strings.ToLower(strings.TrimSpace(element.Role))
	tag := strings.ToLower(strings.TrimSpace(element.Tag))
	inputType := strings.ToLower(strings.TrimSpace(element.Attributes["type"]))
	name := strings.ToLower(strings.TrimSpace(element.Name))
	joined := strings.Join([]string{name, role, tag, inputType, strings.ToLower(element.Attributes["aria-label"])}, " ")
	for _, keyword := range []string{"captcha", "turnstile", "security check", "安全验证", "验证码"} {
		if strings.Contains(joined, keyword) {
			return "security-control"
		}
	}
	for _, keyword := range []string{"delete", "remove", "destroy", "删除", "移除"} {
		if strings.Contains(joined, keyword) {
			return "delete"
		}
	}
	for _, keyword := range []string{"purchase", "buy now", "pay now", "place order", "购买", "支付", "提交订单"} {
		if strings.Contains(joined, keyword) {
			return "purchase"
		}
	}
	if inputType == "submit" || strings.Contains(joined, "submit") || strings.Contains(joined, "确认提交") {
		return "submit"
	}
	if role != "" {
		return role
	}
	return tag
}

func (v *BindingVerification) markBindingFailure(result BindingResult) {
	v.Fresh = false
	v.MaterialChange = true
	v.Results = append(v.Results, result)
}

func (s *Service) collectCurrent(ctx context.Context, profileID, targetID string) (PageContextSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return PageContextSnapshot{}, err
	}
	page, err := s.collector.Collect(ctx, CaptureRequest{ProfileID: profileID, TargetID: targetID})
	if err != nil {
		s.store.RevokeTarget(profileID, targetID)
		return PageContextSnapshot{}, newError(CodeCollectorUnavailable, "current page could not be collected", true, err)
	}
	current, err := s.snapshotFromCollection(page, false)
	if err != nil {
		return PageContextSnapshot{}, err
	}
	if current.ProfileID != profileID || (targetID != "" && current.TargetID != targetID) {
		s.store.RevokeTarget(profileID, targetID)
		return PageContextSnapshot{}, newError(CodeTargetChanged, "page target changed during grounding", true, nil)
	}
	return current, nil
}

type pendingAssignment struct {
	targetIndex int
	assignment  ElementAssignment
	contract    sharedrpa.SelectorAssignment
	findByPath  string
	actionPath  string
	matched     ElementRecord
	selected    SelectorCandidate
	fallbacks   []SelectorCandidate
	binding     SelectorBinding
	action      map[string]any
}

func (s *Service) applyAssignments(previous, current PageContextSnapshot, req ResolveAssignmentsRequest) (ResolvedAssignments, error) {
	if req.Source != "ai-element-ref" && req.Source != "user-pick" {
		return ResolvedAssignments{}, invalidRequest("assignment source is not supported")
	}
	clonedTargets := make([]AssignmentTarget, len(req.Targets))
	for index, target := range req.Targets {
		clonedTargets[index] = target
		clonedTargets[index].Config = cloneAnyMap(target.Config)
	}
	targetIndexes := map[string]int{}
	for index, target := range clonedTargets {
		key, err := assignmentTargetKey(target.OperationID, target.NodeID, target.ClientRef)
		if err != nil {
			return ResolvedAssignments{}, err
		}
		if _, duplicate := targetIndexes[key]; duplicate {
			return ResolvedAssignments{}, invalidRequest("assignment target is duplicated")
		}
		targetIndexes[key] = index
	}
	seenAssignments := map[string]struct{}{}
	pending := make([]pendingAssignment, 0, len(req.Assignments))
	for _, assignment := range req.Assignments {
		key, err := assignmentTargetKey(assignment.OperationID, assignment.NodeID, assignment.ClientRef)
		if err != nil {
			return ResolvedAssignments{}, err
		}
		targetIndex, ok := targetIndexes[key]
		if !ok {
			return ResolvedAssignments{}, invalidRequest("assignment target does not belong to the request")
		}
		assignmentKey := key + "\x00" + assignment.ConfigPath
		if _, duplicate := seenAssignments[assignmentKey]; duplicate {
			return ResolvedAssignments{}, invalidRequest("assignment path is duplicated")
		}
		seenAssignments[assignmentKey] = struct{}{}
		contract, captures, err := s.assignmentContract(clonedTargets[targetIndex], assignment, req.Source == "user-pick")
		if err != nil {
			return ResolvedAssignments{}, err
		}
		if strings.TrimSpace(assignment.ElementRef) == "" {
			if assignment.Required {
				return ResolvedAssignments{}, newError(CodeElementNotFound, "required assignment has no element reference", false, nil)
			}
			continue
		}
		expected, ok := elementByRef(previous.Elements, assignment.ElementRef)
		if !ok {
			return ResolvedAssignments{}, newError(CodeElementNotFound, "element reference is not in the snapshot", true, nil)
		}
		match, err := MatchV1(expectationFromElement(expected, s.policy), current.Elements, s.policy)
		if err != nil {
			return ResolvedAssignments{}, err
		}
		candidates := match.Element.SelectorCandidates
		if assignment.PreferredCandidate != nil {
			candidates = matchingPreferredCandidates(candidates, *assignment.PreferredCandidate)
		}
		selected, fallbacks, err := admittedCandidates(candidates, s.policy)
		if err != nil {
			return ResolvedAssignments{}, err
		}
		pattern, err := pagePattern(current.CanonicalURL, s.policy.SensitiveTerms)
		if err != nil {
			return ResolvedAssignments{}, err
		}
		binding := SelectorBinding{
			SchemaVersion: SchemaVersion, Source: req.Source, PagePattern: pattern,
			Selected: persistedCandidate(selected), Fallbacks: persistedCandidates(fallbacks),
			FramePath: clonePath(match.Element.FramePath), ShadowPath: clonePath(match.Element.ShadowPath),
			CapturedAt: current.CapturedAt, MatchingVersion: MatchingVersion,
			Fingerprint: fingerprintForElement(match.Element, s.policy),
		}
		findByPath := substituteContractPath(contract.FindByPath, contract.FindByPathPattern, captures)
		actionPath := substituteContractPath(contract.SelectorActionPath, contract.SelectorActionPath, captures)
		pending = append(pending, pendingAssignment{
			targetIndex: targetIndex, assignment: assignment, contract: contract,
			findByPath: findByPath, actionPath: actionPath, matched: match.Element,
			selected: selected, fallbacks: fallbacks, binding: binding,
			action: selectorActionFor(match.Element, selected, fallbacks, s.policy),
		})
	}
	if req.Source != "user-pick" {
		if err := ensureRequiredAssignments(clonedTargets, req.Assignments, s.catalog); err != nil {
			return ResolvedAssignments{}, err
		}
	}
	actions := map[int]map[string]map[string]map[string]any{}
	resolvedBindings := make([]ResolvedElementBinding, 0, len(pending))
	for _, item := range pending {
		target := &clonedTargets[item.targetIndex]
		if err := setConfigPath(target.Config, item.assignment.ConfigPath, item.selected.Selector); err != nil {
			return ResolvedAssignments{}, err
		}
		if item.findByPath != "" {
			if err := setConfigPath(target.Config, item.findByPath, item.selected.Kind); err != nil {
				return ResolvedAssignments{}, err
			}
		}
		if err := setBindingAtPath(target.Config, item.contract.BindingPath, item.assignment.ConfigPath, item.binding); err != nil {
			return ResolvedAssignments{}, err
		}
		if item.actionPath != "" {
			if actions[item.targetIndex] == nil {
				actions[item.targetIndex] = map[string]map[string]map[string]any{}
			}
			if actions[item.targetIndex][item.actionPath] == nil {
				actions[item.targetIndex][item.actionPath] = map[string]map[string]any{}
			}
			actions[item.targetIndex][item.actionPath][item.assignment.ConfigPath] = item.action
		}
		nativePatch := map[string]any{}
		if err := setConfigPath(nativePatch, item.assignment.ConfigPath, item.selected.Selector); err != nil {
			return ResolvedAssignments{}, err
		}
		if item.findByPath != "" {
			if err := setConfigPath(nativePatch, item.findByPath, item.selected.Kind); err != nil {
				return ResolvedAssignments{}, err
			}
		}
		if err := setBindingAtPath(nativePatch, item.contract.BindingPath, item.assignment.ConfigPath, item.binding); err != nil {
			return ResolvedAssignments{}, err
		}
		if item.actionPath != "" {
			if err := setConfigPath(nativePatch, item.actionPath, item.action); err != nil {
				return ResolvedAssignments{}, err
			}
			if err := setSelectorBoundaryPaths(nativePatch, item.actionPath, item.matched.FramePath, item.matched.ShadowPath, item.action); err != nil {
				return ResolvedAssignments{}, err
			}
		}
		resolvedBindings = append(resolvedBindings, ResolvedElementBinding{
			OperationID: item.assignment.OperationID, NodeID: item.assignment.NodeID,
			ClientRef: item.assignment.ClientRef, ConfigPath: item.assignment.ConfigPath,
			Role: item.assignment.BindingRole, NativeSelector: item.selected.Selector,
			FindBy: item.selected.Kind, Binding: item.binding, NativeConfigPatch: nativePatch,
		})
	}
	for targetIndex, byPath := range actions {
		for actionPath, bySelectorPath := range byPath {
			var value map[string]any
			if len(bySelectorPath) == 1 {
				for _, action := range bySelectorPath {
					value = action
				}
			} else {
				values := make(map[string]any, len(bySelectorPath))
				for selectorPath, action := range bySelectorPath {
					values[selectorPath] = action
				}
				value = map[string]any{"bySelectorPath": values}
			}
			if err := setConfigPath(clonedTargets[targetIndex].Config, actionPath, value); err != nil {
				return ResolvedAssignments{}, err
			}
		}
	}
	result := ResolvedAssignments{Targets: make([]ResolvedTarget, len(clonedTargets)), Bindings: resolvedBindings}
	for index, target := range clonedTargets {
		result.Targets[index] = ResolvedTarget{
			OperationID: target.OperationID, NodeID: target.NodeID, ClientRef: target.ClientRef,
			NodeType: target.NodeType, Config: target.Config,
		}
	}
	return result, nil
}

func userPickCandidateByID(candidates []SelectorCandidate, candidateID string) (SelectorCandidate, bool) {
	for _, candidate := range candidates {
		if candidate.CandidateID == candidateID {
			return candidate, true
		}
	}
	return SelectorCandidate{}, false
}

func matchingPreferredCandidates(candidates []SelectorCandidate, preferred SelectorCandidate) []SelectorCandidate {
	for _, candidate := range candidates {
		if candidate.Kind == preferred.Kind && candidate.Selector == preferred.Selector {
			return []SelectorCandidate{candidate}
		}
	}
	return nil
}

func (s *Service) assignmentContract(target AssignmentTarget, assignment ElementAssignment, manual bool) (sharedrpa.SelectorAssignment, []string, error) {
	if target.OperationID != assignment.OperationID || target.NodeID != assignment.NodeID || target.ClientRef != assignment.ClientRef {
		return sharedrpa.SelectorAssignment{}, nil, invalidRequest("assignment target identity does not match")
	}
	catalogNode, ok := catalogNodeByType(s.catalog, target.NodeType)
	if !ok {
		return sharedrpa.SelectorAssignment{}, nil, newError(CodeCatalogMismatch, "assignment node type is absent from the catalog", false, nil)
	}
	for _, contract := range catalogNode.SelectorAssignments {
		if !manual && contract.AIWritable != nil && !*contract.AIWritable {
			continue
		}
		pattern := contract.SelectorPath
		if pattern == "" {
			pattern = contract.SelectorPathPattern
		}
		captures, matched := matchPathPattern(pattern, assignment.ConfigPath)
		if !matched {
			continue
		}
		if contract.Role != assignment.BindingRole || contract.Required != assignment.Required {
			return sharedrpa.SelectorAssignment{}, nil, newError(CodeCatalogMismatch, "assignment role or required flag conflicts with the catalog", false, nil)
		}
		if _, err := configPathSegments(assignment.ConfigPath); err != nil {
			return sharedrpa.SelectorAssignment{}, nil, err
		}
		return contract, captures, nil
	}
	return sharedrpa.SelectorAssignment{}, nil, newError(CodeCatalogMismatch, "assignment path is not AI-writable for the node type", false, nil)
}

func admittedCandidates(candidates []SelectorCandidate, policy Policy) (SelectorCandidate, []SelectorCandidate, error) {
	eligible := make([]SelectorCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.MatchCount != 1 || stabilityRank(candidate.Stability) == 0 {
			continue
		}
		if err := validateSelectorCandidate(candidate, policy); err != nil {
			continue
		}
		eligible = append(eligible, candidate)
	}
	if len(eligible) == 0 {
		return SelectorCandidate{}, nil, newError(CodeSelectorPrivacy, "element has no unique privacy-safe selector", false, nil)
	}
	sort.SliceStable(eligible, func(i, j int) bool {
		if stabilityRank(eligible[i].Stability) != stabilityRank(eligible[j].Stability) {
			return stabilityRank(eligible[i].Stability) > stabilityRank(eligible[j].Stability)
		}
		if eligible[i].Score != eligible[j].Score {
			return eligible[i].Score > eligible[j].Score
		}
		return eligible[i].Selector < eligible[j].Selector
	})
	selected := eligible[0]
	fallbacks := eligible[1:]
	if len(fallbacks) > 15 {
		fallbacks = fallbacks[:15]
	}
	return selected, fallbacks, nil
}

func persistedCandidate(candidate SelectorCandidate) SelectorCandidate {
	candidate.MatchCount = 0
	return candidate
}

func persistedCandidates(candidates []SelectorCandidate) []SelectorCandidate {
	result := make([]SelectorCandidate, len(candidates))
	for index := range candidates {
		result[index] = persistedCandidate(candidates[index])
	}
	return result
}

func selectorActionFor(element ElementRecord, selected SelectorCandidate, fallbacks []SelectorCandidate, policy Policy) map[string]any {
	action := safeSelectorAction(element.SelectorAction, policy)
	if len(action) == 0 {
		action["actionHint"] = "inspect"
	}
	candidates := append([]SelectorCandidate{persistedCandidate(selected)}, persistedCandidates(fallbacks)...)
	candidateValues := make([]any, 0, len(candidates))
	for _, candidate := range candidates {
		candidateValues = append(candidateValues, map[string]any{
			"selector": candidate.Selector, "findBy": candidate.Kind,
			"score": candidate.Score, "stability": candidate.Stability,
			"framePath": clonePath(element.FramePath), "shadowPath": clonePath(element.ShadowPath),
		})
	}
	action["selectorCandidates"] = candidateValues
	action["framePath"] = clonePath(element.FramePath)
	action["shadowPath"] = clonePath(element.ShadowPath)
	return action
}

func safeSelectorAction(input map[string]any, policy Policy) map[string]any {
	action := map[string]any{}
	hint := strings.ToLower(strings.TrimSpace(stringValue(input["actionHint"])))
	switch hint {
	case "click", "fill", "inspect", "coordinate-click":
		action["actionHint"] = hint
	}
	for _, key := range []string{"targetKind", "locatorStrategy"} {
		value := truncateUTF8(strings.TrimSpace(stringValue(input[key])), 64)
		if value != "" && !looksSensitive(value, policy.SensitiveTerms) {
			action[key] = value
		}
	}
	for _, key := range []string{"requiresCoordinateClick", "dynamicHost", "needsFrameSwitch"} {
		if value, ok := input[key].(bool); ok {
			action[key] = value
		}
	}
	for _, key := range []string{"hostSelector", "responseSelector"} {
		value := strings.TrimSpace(stringValue(input[key]))
		if value == "" {
			continue
		}
		candidate := SelectorCandidate{Kind: "cssSelector", Selector: value, Stability: "high"}
		if validateSelectorCandidate(candidate, policy) == nil {
			action[key] = value
		}
	}
	if point, ok := input["clickPoint"].(map[string]any); ok {
		x, xOK := finiteCoordinate(point["x"])
		y, yOK := finiteCoordinate(point["y"])
		if xOK && yOK {
			action["clickPoint"] = map[string]any{"x": x, "y": y}
		}
	}
	return action
}

func normalizeHostCoordinateStrategy(input HostCoordinateStrategy, policy Policy) (HostCoordinateStrategy, map[string]any, error) {
	input.HostSelector = strings.TrimSpace(input.HostSelector)
	if err := validateSelectorCandidate(SelectorCandidate{Kind: "cssSelector", Selector: input.HostSelector}, policy); err != nil {
		return HostCoordinateStrategy{}, nil, err
	}
	input.ResponseSelector = strings.TrimSpace(input.ResponseSelector)
	if input.ResponseSelector != "" {
		if err := validateSelectorCandidate(SelectorCandidate{Kind: "cssSelector", Selector: input.ResponseSelector}, policy); err != nil {
			return HostCoordinateStrategy{}, nil, err
		}
	}
	if input.ClickPoint == nil {
		return HostCoordinateStrategy{}, nil, newError(CodeBoundaryUnresolved, "coordinate strategy has no host click point", false, nil)
	}
	x, xOK := finiteCoordinate(input.ClickPoint.X)
	y, yOK := finiteCoordinate(input.ClickPoint.Y)
	if !xOK || !yOK {
		return HostCoordinateStrategy{}, nil, newError(CodeBoundaryUnresolved, "coordinate strategy host click point is invalid", false, nil)
	}
	input.ClickPoint = &CoordinatePoint{X: x, Y: y}
	input.LocatorStrategy = truncateUTF8(strings.TrimSpace(input.LocatorStrategy), 64)
	input.TargetKind = truncateUTF8(strings.TrimSpace(input.TargetKind), 64)
	framePath, err := sanitizeBoundaryPath(input.FramePath, policy)
	if err != nil {
		return HostCoordinateStrategy{}, nil, err
	}
	shadowPath, err := sanitizeBoundaryPath(input.ShadowPath, policy)
	if err != nil {
		return HostCoordinateStrategy{}, nil, err
	}
	input.FramePath = framePath
	input.ShadowPath = shadowPath
	actionInput := map[string]any{
		"actionHint":              "coordinate-click",
		"requiresCoordinateClick": true,
		"dynamicHost":             input.DynamicHost,
		"needsFrameSwitch":        input.NeedsFrameSwitch,
		"locatorStrategy":         input.LocatorStrategy,
		"targetKind":              input.TargetKind,
		"hostSelector":            input.HostSelector,
		"clickPoint":              map[string]any{"x": x, "y": y},
	}
	if input.ResponseSelector != "" {
		actionInput["responseSelector"] = input.ResponseSelector
	}
	action := safeSelectorAction(actionInput, policy)
	if action["hostSelector"] != input.HostSelector || action["actionHint"] != "coordinate-click" {
		return HostCoordinateStrategy{}, nil, newError(CodeSelectorPrivacy, "coordinate strategy did not pass backend sanitization", false, nil)
	}
	return input, action, nil
}

func sanitizeBoundaryPath(path []PathSegment, policy Policy) ([]PathSegment, error) {
	if len(path) > 16 {
		path = path[:16]
	}
	result := make([]PathSegment, 0, len(path))
	for _, segment := range path {
		clean := PathSegment{}
		for _, key := range []string{"selector", "hostSelector"} {
			selector := strings.TrimSpace(stringValue(segment[key]))
			if selector == "" {
				continue
			}
			if err := validateSelectorCandidate(SelectorCandidate{Kind: "cssSelector", Selector: selector}, policy); err != nil {
				return nil, err
			}
			clean[key] = selector
		}
		if mode := strings.ToLower(strings.TrimSpace(stringValue(segment["mode"]))); mode == "open" || mode == "closed" {
			clean["mode"] = mode
		}
		if frameURL := strings.TrimSpace(stringValue(segment["frameUrl"])); frameURL != "" {
			canonical, err := canonicalPageURL(frameURL)
			if err != nil {
				return nil, err
			}
			clean["frameUrl"] = canonical
		}
		if len(clean) > 0 {
			result = append(result, clean)
		}
	}
	return result, nil
}

func (s *Service) resolveHostCoordinatePick(ctx context.Context, observation UserPickObservation, current PageContextSnapshot) (ResolvedAssignments, error) {
	resolver, ok := s.collector.(HostCoordinateResolver)
	if !ok {
		return ResolvedAssignments{}, newError(CodeBoundaryUnresolved, "coordinate host resolver is unavailable", true, nil)
	}
	collected, err := resolver.ResolveHostCoordinate(ctx, ResolveHostCoordinateRequest{
		ProfileID: observation.ProfileID, TargetID: observation.TargetID, TargetGeneration: observation.TargetGeneration,
		Strategy: *observation.HostCoordinate,
	})
	if err != nil {
		return ResolvedAssignments{}, newError(CodeBoundaryUnresolved, "coordinate host could not be resolved", true, err)
	}
	strategy, action, err := normalizeHostCoordinateStrategy(*observation.HostCoordinate, s.policy)
	if err != nil {
		return ResolvedAssignments{}, err
	}
	collected.FramePath = clonePath(strategy.FramePath)
	collected.ShadowPath = clonePath(strategy.ShadowPath)
	collected.SelectorAction = action
	collected.SelectorCandidates = []SelectorCandidate{{
		Kind: "cssSelector", Selector: strategy.HostSelector, Score: 1, Stability: "high", MatchCount: 1,
	}}
	element := elementFromCollected(collected, observation.Assignment.ElementRef, 0, observation.TargetID)
	element.NameHash = hashString(normalizedName(element.Name))
	element.CoarsePathHash = hashString(element.CoarsePath)
	previous := current
	previous.SnapshotID = "user-pick-coordinate"
	previous.Elements = []ElementRecord{element}
	current.Elements = []ElementRecord{cloneElement(element)}
	preferred := element.SelectorCandidates[0]
	observation.Assignment.PreferredCandidate = &preferred
	request := ResolveAssignmentsRequest{
		SnapshotID: previous.SnapshotID, Source: "user-pick",
		Targets: []AssignmentTarget{observation.Target}, Assignments: []ElementAssignment{observation.Assignment},
	}
	return s.applyAssignments(previous, current, request)
}

func (s *Service) resolveUserPick(ctx context.Context, observation UserPickObservation, current PageContextSnapshot) (ResolvedAssignments, error) {
	resolver, ok := s.collector.(UserPickResolver)
	if !ok {
		canonicalURL, err := canonicalPageURL(observation.PageURL)
		if err != nil {
			return ResolvedAssignments{}, err
		}
		previous := PageContextSnapshot{
			SchemaVersion: SchemaVersion, Kind: ContextKind, SnapshotID: "user-pick-legacy",
			ProfileID: observation.ProfileID, TargetID: observation.TargetID, URL: canonicalURL,
			CanonicalURL: canonicalURL, TargetGeneration: observation.TargetGeneration, CapturedAt: s.store.clock.Now().UTC(),
			Elements: []ElementRecord{elementFromCollected(observation.Element, observation.Assignment.ElementRef, 0, observation.TargetID)},
		}
		return s.applyAssignments(previous, current, ResolveAssignmentsRequest{
			SnapshotID: previous.SnapshotID, Source: "user-pick",
			Targets: []AssignmentTarget{observation.Target}, Assignments: []ElementAssignment{observation.Assignment},
		})
	}
	candidate := bestUserPickCandidate(observation.Element.SelectorCandidates, observation.Assignment.PreferredCandidate)
	if candidate.Selector == "" {
		return ResolvedAssignments{}, newError(CodeElementNotFound, "user pick has no selected selector", false, nil)
	}
	if err := validateSelectorCandidate(candidate, s.policy); err != nil {
		return ResolvedAssignments{}, err
	}
	collected, err := resolver.ResolveUserPick(ctx, ResolveUserPickRequest{
		ProfileID: observation.ProfileID, TargetID: observation.TargetID, DocumentTargetID: observation.DocumentTargetID,
		TargetGeneration: observation.TargetGeneration, Candidate: candidate,
		FramePath: clonePath(observation.Element.FramePath), ShadowPath: clonePath(observation.Element.ShadowPath),
	})
	if err != nil {
		return ResolvedAssignments{}, newError(CodeElementNotFound, "manually picked selector no longer matches the page", true, err)
	}
	collected.SelectorCandidates = []SelectorCandidate{{
		Kind: candidate.Kind, Selector: candidate.Selector, Score: candidate.Score, Stability: candidate.Stability, MatchCount: 1,
	}}
	if collected.SelectorCandidates[0].Score <= 0 {
		collected.SelectorCandidates[0].Score = 1
	}
	if stabilityRank(collected.SelectorCandidates[0].Stability) == 0 {
		collected.SelectorCandidates[0].Stability = "high"
	}
	collected.FramePath = clonePath(observation.Element.FramePath)
	collected.ShadowPath = clonePath(observation.Element.ShadowPath)
	collected.SelectorAction = cloneAnyMap(observation.Element.SelectorAction)
	element := elementFromCollected(collected, observation.Assignment.ElementRef, 0, observation.TargetID)
	previous := current
	previous.SnapshotID = "user-pick-manual"
	previous.Elements = []ElementRecord{element}
	current.Elements = []ElementRecord{cloneElement(element)}
	preferred := element.SelectorCandidates[0]
	observation.Assignment.PreferredCandidate = &preferred
	return s.applyAssignments(previous, current, ResolveAssignmentsRequest{
		SnapshotID: previous.SnapshotID, Source: "user-pick",
		Targets: []AssignmentTarget{observation.Target}, Assignments: []ElementAssignment{observation.Assignment},
	})
}

func (s *Service) resolveUserPickBinding(ctx context.Context, profileID, targetID, targetGeneration string, binding SelectorBinding) (ElementRecord, error) {
	resolver, ok := s.collector.(UserPickResolver)
	if !ok {
		return ElementRecord{}, newError(CodeCollectorUnavailable, "manual selector resolver is unavailable", true, nil)
	}
	if err := validateSelectorCandidate(binding.Selected, s.policy); err != nil {
		return ElementRecord{}, err
	}
	collected, err := resolver.ResolveUserPick(ctx, ResolveUserPickRequest{
		ProfileID: profileID, TargetID: targetID, TargetGeneration: targetGeneration,
		Candidate: binding.Selected, FramePath: clonePath(binding.FramePath), ShadowPath: clonePath(binding.ShadowPath),
	})
	if err != nil {
		return ElementRecord{}, newError(CodeElementNotFound, "manual selector no longer matches the page", true, err)
	}
	return elementFromCollected(collected, "verified-user-pick", 0, targetID), nil
}

func bestUserPickCandidate(candidates []SelectorCandidate, preferred *SelectorCandidate) SelectorCandidate {
	if preferred != nil {
		for _, candidate := range candidates {
			if candidate.Kind == preferred.Kind && candidate.Selector == preferred.Selector {
				return candidate
			}
		}
	}
	best := SelectorCandidate{}
	for _, candidate := range candidates {
		if strings.TrimSpace(candidate.Selector) == "" || candidate.MatchCount == 0 {
			continue
		}
		if best.Selector == "" || stabilityRank(candidate.Stability) > stabilityRank(best.Stability) ||
			(stabilityRank(candidate.Stability) == stabilityRank(best.Stability) && candidate.Score > best.Score) {
			best = candidate
		}
	}
	return best
}

func setSelectorBoundaryPaths(config map[string]any, actionPath string, framePath, shadowPath []PathSegment, action map[string]any) error {
	separator := strings.LastIndex(actionPath, "/")
	if separator < len("/config") {
		return invalidRequest("selector action path is invalid")
	}
	parent := actionPath[:separator]
	for key, value := range map[string]any{
		"framePath":            clonePath(framePath),
		"shadowPath":           clonePath(shadowPath),
		"selectorCandidates":   cloneAny(action["selectorCandidates"]),
		"__framePathOverride":  true,
		"__shadowPathOverride": true,
	} {
		if err := setConfigPath(config, parent+"/"+key, value); err != nil {
			return err
		}
	}
	return nil
}

func finiteCoordinate(value any) (float64, bool) {
	var number float64
	switch typed := value.(type) {
	case float64:
		number = typed
	case float32:
		number = float64(typed)
	case int:
		number = float64(typed)
	case int64:
		number = float64(typed)
	default:
		return 0, false
	}
	if number < 0 || number > 1000000 || number != number {
		return 0, false
	}
	return number, true
}

func freshnessError(result FreshnessResult) error {
	for _, reason := range result.Reasons {
		switch reason {
		case "target_changed", "target_generation_changed", "frame_tree_changed":
			return newError(CodeTargetChanged, "page target or frame tree changed", true, nil)
		case "navigation_changed":
			return newError(CodeNavigationChanged, "page navigated after capture", true, nil)
		}
	}
	return newError(CodeDOMMaterialChange, "page changed materially after capture", true, nil)
}

func groundingErrorReason(err error) string {
	groundingErr, ok := err.(*Error)
	if ok {
		return string(groundingErr.Code)
	}
	return "match_failed"
}

func elementFromCollected(collected CollectedElement, ref string, order int, defaultTargetID string) ElementRecord {
	targetID := collected.TargetID
	if targetID == "" {
		targetID = defaultTargetID
	}
	element := ElementRecord{
		ElementRef: ref, Tag: strings.ToLower(strings.TrimSpace(collected.Tag)),
		Role: strings.ToLower(strings.TrimSpace(collected.Role)), Name: collected.Name,
		State: cloneAnyMap(collected.State), Attributes: cloneStringMap(collected.Attributes),
		SelectorCandidates: normalizeCandidates(collected.SelectorCandidates),
		FramePath:          clonePath(collected.FramePath), ShadowPath: clonePath(collected.ShadowPath),
		BoundingRect: collected.BoundingRect, TargetID: targetID, CoarsePath: collected.CoarsePath,
		Order: order, SelectorAction: cloneAnyMap(collected.SelectorAction),
	}
	element.NameHash = hashString(normalizedName(element.Name))
	element.CoarsePathHash = hashString(element.CoarsePath)
	return element
}

package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"trace-browser/backend/internal/rpaassistant/grounding"
)

type rpaAssistantGroundingCollector struct {
	app *App
}

func newRpaAssistantGroundingService(app *App) *grounding.Service {
	return grounding.NewService(&rpaAssistantGroundingCollector{app: app})
}

func (a *App) rpaAssistantGroundingService() (*grounding.Service, error) {
	if a == nil || a.rpaAssistant == nil || a.rpaAssistant.grounding == nil {
		return nil, fmt.Errorf("RPA assistant grounding is unavailable")
	}
	return a.rpaAssistant.grounding, nil
}

func (a *App) RpaAssistantPageContextCapture(ctx context.Context, req grounding.CaptureRequest) (grounding.SnapshotSummary, error) {
	service, err := a.rpaAssistantGroundingService()
	if err != nil {
		return grounding.SnapshotSummary{}, err
	}
	return service.Capture(ctx, req)
}

func (a *App) RpaAssistantPageContextRefresh(ctx context.Context, snapshotID string) (grounding.SnapshotSummary, error) {
	service, err := a.rpaAssistantGroundingService()
	if err != nil {
		return grounding.SnapshotSummary{}, err
	}
	return service.Refresh(ctx, snapshotID)
}

func (a *App) RpaAssistantPageContextCancel(snapshotID string) (bool, error) {
	service, err := a.rpaAssistantGroundingService()
	if err != nil {
		return false, err
	}
	return service.Cancel(snapshotID), nil
}

func (a *App) RpaAssistantConsumeUserPick(ctx context.Context, req grounding.ConsumeUserPickRequest) (grounding.ResolvedAssignments, error) {
	service, err := a.rpaAssistantGroundingService()
	if err != nil {
		return grounding.ResolvedAssignments{}, err
	}
	return service.ConsumeUserPick(ctx, req)
}

func (c *rpaAssistantGroundingCollector) Collect(ctx context.Context, req grounding.CaptureRequest) (grounding.CollectedPage, error) {
	if c == nil || c.app == nil {
		return grounding.CollectedPage{}, fmt.Errorf("grounding collector app is unavailable")
	}
	if err := ctx.Err(); err != nil {
		return grounding.CollectedPage{}, err
	}
	session, err := c.app.rpaDesignerSessionForProfile(req.ProfileID)
	if err != nil {
		return grounding.CollectedPage{}, err
	}
	targets, err := rpaDesignerDiscoverInjectableTargets(&session, true)
	if err != nil {
		return grounding.CollectedPage{}, err
	}
	root, err := groundingRootTarget(session.Target, targets, req.TargetID)
	if strings.TrimSpace(req.TargetID) == "" {
		if active, activeErr := activeWindowSyncTargetForPort(session.DebugPort); activeErr == nil && groundingPageTargetEligible(active) {
			root, err = active, nil
		}
	}
	if err != nil {
		return grounding.CollectedPage{}, err
	}
	page := grounding.CollectedPage{
		ProfileID: req.ProfileID, TargetID: root.Id, URL: root.Url, Title: root.Title,
		Elements: []grounding.CollectedElement{}, FrameTree: []grounding.PathSegment{},
		UnresolvedCapabilities: []string{}, TargetGeneration: groundingTargetGeneration(session, root),
	}
	orderedTargets := groundingTargetsForRoot(session.DebugPort, root, targets)
	textParts := []string{}
	for _, target := range orderedTargets {
		if err := ctx.Err(); err != nil {
			return grounding.CollectedPage{}, err
		}
		document, collectErr := collectGroundingDocument(ctx, session.DebugPort, target)
		if collectErr != nil {
			if target.Id == root.Id {
				return grounding.CollectedPage{}, collectErr
			}
			page.UnresolvedCapabilities = append(page.UnresolvedCapabilities, "inaccessible-oopif")
			continue
		}
		framePrefix := groundingFramePrefix(session.DebugPort, root, target)
		for index := range document.Elements {
			document.Elements[index].TargetID = root.Id
			if len(framePrefix) > 0 {
				document.Elements[index].FramePath = append(cloneGroundingPath(framePrefix), document.Elements[index].FramePath...)
			}
			page.Elements = append(page.Elements, document.Elements[index])
		}
		if strings.TrimSpace(document.TextSummary) != "" {
			textParts = append(textParts, document.TextSummary)
		}
		page.UnresolvedCapabilities = append(page.UnresolvedCapabilities, document.UnresolvedCapabilities...)
		page.FrameTree = append(page.FrameTree, grounding.PathSegment{
			"type":      strings.ToLower(strings.TrimSpace(target.Type)),
			"framePath": cloneGroundingPath(framePrefix),
		})
		if target.Id == root.Id {
			page.URL = document.URL
			page.Title = document.Title
			page.Viewport = document.Viewport
		}
	}
	page.TextSummary = strings.Join(textParts, " ")
	page.UnresolvedCapabilities = uniqueGroundingCapabilities(page.UnresolvedCapabilities)
	sort.SliceStable(page.FrameTree, func(i, j int) bool {
		left, _ := json.Marshal(page.FrameTree[i])
		right, _ := json.Marshal(page.FrameTree[j])
		return string(left) < string(right)
	})
	if err := ctx.Err(); err != nil {
		return grounding.CollectedPage{}, err
	}
	if !groundingSessionMatchesRequest(session, req.TargetID) {
		return grounding.CollectedPage{}, fmt.Errorf("grounding session changed during collection")
	}
	return page, nil
}

func groundingSessionMatchesRequest(session rpaDesignerTargetSession, requestedTargetID string) bool {
	current, ok := currentRpaDesignerSession(session.ProfileID)
	if !ok || current.LifecycleGeneration != session.LifecycleGeneration || current.DebugPort != session.DebugPort {
		return false
	}
	return strings.TrimSpace(requestedTargetID) != "" || current.Target.Id == session.Target.Id
}

func groundingTargetGeneration(session rpaDesignerTargetSession, target windowSyncTarget) string {
	return fmt.Sprintf("%d:%d:%s:%s", session.LifecycleGeneration, session.DebugPort, strings.TrimSpace(target.Id), strings.TrimSpace(target.WebSocketURL))
}

func groundingRootTarget(current windowSyncTarget, targets []windowSyncTarget, requestedID string) (windowSyncTarget, error) {
	requestedID = strings.TrimSpace(requestedID)
	if requestedID != "" {
		for _, target := range targets {
			if target.Id == requestedID && groundingPageTargetEligible(target) {
				return target, nil
			}
		}
		return windowSyncTarget{}, fmt.Errorf("grounding target %s is unavailable", requestedID)
	}
	for _, target := range targets {
		if target.Id == current.Id && groundingPageTargetEligible(target) {
			return target, nil
		}
	}
	for _, target := range targets {
		if groundingPageTargetEligible(target) {
			return target, nil
		}
	}
	return windowSyncTarget{}, fmt.Errorf("grounding page target is unavailable")
}

func groundingPageTargetEligible(target windowSyncTarget) bool {
	return strings.EqualFold(strings.TrimSpace(target.Type), "page") && grounding.PageURLGroundable(target.Url)
}

func groundingTargetsForRoot(debugPort int, root windowSyncTarget, targets []windowSyncTarget) []windowSyncTarget {
	result := []windowSyncTarget{root}
	for _, target := range targets {
		if target.Id == root.Id || !rpaDesignerTargetTypeIsIframe(target.Type) {
			continue
		}
		if _, ok := rpaDesignerFrameViewportOffsetFromPageTarget(debugPort, root, target.Id, target.Url); ok {
			result = append(result, target)
		}
	}
	sort.SliceStable(result[1:], func(i, j int) bool {
		left := result[i+1]
		right := result[j+1]
		if left.Url != right.Url {
			return left.Url < right.Url
		}
		return left.Id < right.Id
	})
	return result
}

func collectGroundingDocument(ctx context.Context, debugPort int, target windowSyncTarget) (grounding.CollectedDocument, error) {
	timeout := 5 * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return grounding.CollectedDocument{}, context.DeadlineExceeded
		}
		if remaining < timeout {
			timeout = remaining
		}
	}
	value, err := rpaDesignerEvaluateValueOnTargetWithTimeout(debugPort, target, grounding.CollectorScript(), false, timeout)
	if err != nil {
		return grounding.CollectedDocument{}, err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return grounding.CollectedDocument{}, fmt.Errorf("encode grounding result: %w", err)
	}
	var document grounding.CollectedDocument
	if err := json.Unmarshal(encoded, &document); err != nil {
		return grounding.CollectedDocument{}, fmt.Errorf("decode grounding result: %w", err)
	}
	return document, nil
}

func (c *rpaAssistantGroundingCollector) ResolveHostCoordinate(ctx context.Context, req grounding.ResolveHostCoordinateRequest) (grounding.CollectedElement, error) {
	if c == nil || c.app == nil {
		return grounding.CollectedElement{}, fmt.Errorf("grounding coordinate resolver app is unavailable")
	}
	session, err := c.app.rpaDesignerSessionForProfile(req.ProfileID)
	if err != nil {
		return grounding.CollectedElement{}, err
	}
	targets, err := rpaDesignerDiscoverInjectableTargets(&session, true)
	if err != nil {
		return grounding.CollectedElement{}, err
	}
	target, err := groundingRootTarget(session.Target, targets, req.TargetID)
	if err != nil {
		return grounding.CollectedElement{}, err
	}
	if req.TargetGeneration != "" && req.TargetGeneration != groundingTargetGeneration(session, target) {
		return grounding.CollectedElement{}, fmt.Errorf("grounding target generation changed before coordinate resolution")
	}
	selectorJSON, err := json.Marshal(req.Strategy.HostSelector)
	if err != nil {
		return grounding.CollectedElement{}, err
	}
	expression := fmt.Sprintf(`(() => {
  const selector = %s;
  let matches;
  try { matches = Array.from(document.querySelectorAll(selector)); } catch (_) { return { matchCount: 0 }; }
  if (matches.length !== 1) return { matchCount: matches.length };
  const element = matches[0];
  const style = getComputedStyle(element);
  const rect = element.getBoundingClientRect();
  if (element.hidden || style.display === "none" || style.visibility === "hidden" || Number(style.opacity) === 0 || rect.width <= 0 || rect.height <= 0) return { matchCount: 0 };
  const attributes = {};
  for (const name of ["id", "name", "type", "role", "aria-label", "title", "alt", "data-testid", "data-test", "data-qa", "data-cy"]) {
    const value = String(element.getAttribute(name) || "").trim();
    if (value) attributes[name] = value.slice(0, 512);
  }
  return {
    matchCount: 1,
    tag: String(element.localName || "").slice(0, 64),
    role: String(element.getAttribute("role") || "").slice(0, 128),
    name: String(element.getAttribute("aria-label") || element.getAttribute("title") || element.getAttribute("alt") || "").slice(0, 512),
    attributes,
    boundingRect: { x: rect.x, y: rect.y, width: rect.width, height: rect.height }
  };
})()`, string(selectorJSON))
	value, err := rpaDesignerEvaluateValueOnTargetWithTimeout(session.DebugPort, target, expression, false, 5*time.Second)
	if err != nil {
		return grounding.CollectedElement{}, err
	}
	result := anyMapFromAny(value)
	if intFromAny(result["matchCount"]) != 1 {
		return grounding.CollectedElement{}, fmt.Errorf("coordinate host selector did not resolve exactly once")
	}
	currentSession, ok := currentRpaDesignerSession(session.ProfileID)
	if !ok || currentSession.LifecycleGeneration != session.LifecycleGeneration || currentSession.Target.Id != session.Target.Id {
		return grounding.CollectedElement{}, fmt.Errorf("grounding session changed during coordinate resolution")
	}
	if req.TargetGeneration != "" && req.TargetGeneration != groundingTargetGeneration(currentSession, currentSession.Target) {
		return grounding.CollectedElement{}, fmt.Errorf("grounding target generation changed during coordinate resolution")
	}
	return grounding.CollectedElement{
		Tag: stringFromAny(result["tag"]), Role: stringFromAny(result["role"]), Name: stringFromAny(result["name"]),
		Attributes: stringMapFromAny(result["attributes"]), State: map[string]any{},
		BoundingRect: groundingRectFromPick(anyMapFromAny(result["boundingRect"])), CoarsePath: req.Strategy.HostSelector,
		TargetID: target.Id,
	}, nil
}

func (c *rpaAssistantGroundingCollector) ResolveUserPick(ctx context.Context, req grounding.ResolveUserPickRequest) (grounding.CollectedElement, error) {
	if c == nil || c.app == nil {
		return grounding.CollectedElement{}, fmt.Errorf("grounding manual selector resolver app is unavailable")
	}
	session, err := c.app.rpaDesignerSessionForProfile(req.ProfileID)
	if err != nil {
		return grounding.CollectedElement{}, err
	}
	targets, err := rpaDesignerDiscoverInjectableTargets(&session, true)
	if err != nil {
		return grounding.CollectedElement{}, err
	}
	root, err := groundingRootTarget(session.Target, targets, req.TargetID)
	if err != nil {
		return grounding.CollectedElement{}, err
	}
	if req.TargetGeneration != "" && req.TargetGeneration != groundingTargetGeneration(session, root) {
		return grounding.CollectedElement{}, fmt.Errorf("grounding target generation changed before manual selector resolution")
	}
	candidateJSON, err := json.Marshal(req.Candidate)
	if err != nil {
		return grounding.CollectedElement{}, err
	}
	shadowJSON, err := json.Marshal(req.ShadowPath)
	if err != nil {
		return grounding.CollectedElement{}, err
	}
	frameJSON, err := json.Marshal(req.FramePath)
	if err != nil {
		return grounding.CollectedElement{}, err
	}
	expression := fmt.Sprintf(`(() => {
  const candidate = %s;
  const shadowPath = %s;
  const framePath = %s;
  let root = document;
  if (framePath.length > 0) {
    let frameDocument = document;
    let resolved = true;
    for (const segment of framePath) {
      const frameSelector = String(segment.selector || "").trim();
      let frame = null;
      try { frame = frameSelector ? frameDocument.querySelector(frameSelector) : null; } catch (_) {}
      if (!frame || !frame.contentDocument) { resolved = false; break; }
      frameDocument = frame.contentDocument;
    }
    if (resolved) root = frameDocument;
  }
  for (const segment of shadowPath) {
    const hostSelector = String(segment.hostSelector || "").trim();
    if (!hostSelector || !root.querySelector) return { matchCount: 0 };
    const host = root.querySelector(hostSelector);
    if (!host || !host.shadowRoot) return { matchCount: 0 };
    root = host.shadowRoot;
  }
  let matches = [];
  try {
    if (candidate.kind === "xpath") {
      const snapshot = document.evaluate(candidate.selector, root, null, XPathResult.ORDERED_NODE_SNAPSHOT_TYPE, null);
      for (let index = 0; index < snapshot.snapshotLength; index += 1) {
        const item = snapshot.snapshotItem(index);
        if (item && item.nodeType === 1) matches.push(item);
      }
    } else {
      matches = Array.from(root.querySelectorAll(candidate.selector));
    }
  } catch (_) { return { matchCount: 0 }; }
  if (matches.length === 0) return { matchCount: 0 };
  const element = matches[0];
  const rect = element.getBoundingClientRect();
  const attributes = {};
  for (const name of ["id", "name", "type", "role", "aria-label", "title", "alt", "placeholder", "data-testid", "data-test", "data-qa", "data-cy"]) {
    const value = String(element.getAttribute(name) || "").trim();
    if (value) attributes[name] = value.slice(0, 512);
  }
  const role = String(element.getAttribute("role") || ({button:"button",a:"link",select:"combobox",textarea:"textbox"})[String(element.localName || "")] || "").slice(0, 128);
  const name = String(element.getAttribute("aria-label") || element.getAttribute("title") || element.getAttribute("alt") || element.getAttribute("placeholder") || element.innerText || element.textContent || "").replace(/\s+/g, " ").trim().slice(0, 512);
  return {
    matchCount: matches.length,
    tag: String(element.localName || "").slice(0, 64), role, name, attributes,
    boundingRect: { x: rect.x, y: rect.y, width: rect.width, height: rect.height }
  };
})()`, string(candidateJSON), string(shadowJSON), string(frameJSON))
	ordered := groundingTargetsForRoot(session.DebugPort, root, targets)
	if len(req.FramePath) > 0 && len(ordered) > 1 {
		ordered = append(append([]windowSyncTarget{}, ordered[1:]...), ordered[0])
	}
	if requested := strings.TrimSpace(req.DocumentTargetID); requested != "" {
		for index, target := range ordered {
			if target.Id == requested {
				reordered := []windowSyncTarget{target}
				reordered = append(reordered, ordered[:index]...)
				reordered = append(reordered, ordered[index+1:]...)
				ordered = reordered
				break
			}
		}
	}
	for _, target := range ordered {
		value, evaluateErr := rpaDesignerEvaluateValueOnTargetWithTimeout(session.DebugPort, target, expression, false, 5*time.Second)
		if evaluateErr != nil {
			continue
		}
		result := anyMapFromAny(value)
		if intFromAny(result["matchCount"]) <= 0 {
			continue
		}
		if !rpaDesignerSessionIsCurrent(session) {
			return grounding.CollectedElement{}, fmt.Errorf("grounding session changed during manual selector resolution")
		}
		return grounding.CollectedElement{
			Tag: stringFromAny(result["tag"]), Role: stringFromAny(result["role"]), Name: stringFromAny(result["name"]),
			Attributes: stringMapFromAny(result["attributes"]), State: map[string]any{},
			BoundingRect: groundingRectFromPick(anyMapFromAny(result["boundingRect"])), CoarsePath: req.Candidate.Selector,
			TargetID: root.Id,
		}, nil
	}
	return grounding.CollectedElement{}, fmt.Errorf("manual selector did not match any current element")
}

func groundingFramePrefix(debugPort int, root, target windowSyncTarget) []grounding.PathSegment {
	if target.Id == root.Id {
		return nil
	}
	offset, ok := rpaDesignerFrameViewportOffsetFromPageTarget(debugPort, root, target.Id, target.Url)
	if !ok {
		return nil
	}
	segment := grounding.PathSegment{}
	if strings.TrimSpace(offset.Selector) != "" {
		segment["selector"] = strings.TrimSpace(offset.Selector)
	}
	if strings.TrimSpace(offset.FrameURL) != "" {
		segment["frameUrl"] = strings.TrimSpace(offset.FrameURL)
	}
	if len(segment) == 0 {
		return nil
	}
	return []grounding.PathSegment{segment}
}

func cloneGroundingPath(path []grounding.PathSegment) []grounding.PathSegment {
	clone := make([]grounding.PathSegment, len(path))
	for index, segment := range path {
		clone[index] = grounding.PathSegment{}
		for key, value := range segment {
			clone[index][key] = value
		}
	}
	return clone
}

func uniqueGroundingCapabilities(values []string) []string {
	seen := map[string]struct{}{}
	result := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	if len(result) > 64 {
		result = result[:64]
	}
	return result
}

type rpaAssistantUserPickScope struct {
	OperationID string         `json:"operationId"`
	NodeID      string         `json:"nodeId"`
	ClientRef   string         `json:"clientRef"`
	NodeType    string         `json:"nodeType"`
	ConfigPath  string         `json:"configPath"`
	BindingRole string         `json:"bindingRole"`
	Required    bool           `json:"required"`
	Config      map[string]any `json:"config"`
}

func (a *App) registerRpaAssistantUserPick(ctx context.Context, session rpaDesignerTargetSession, result *RpaElementSelectorResult) {
	if result == nil || !result.Picked {
		return
	}
	var contextValue struct {
		Grounding rpaAssistantUserPickScope `json:"grounding"`
	}
	if json.Unmarshal([]byte(session.SelectorContext), &contextValue) != nil || contextValue.Grounding.ConfigPath == "" {
		return
	}
	service, err := a.rpaAssistantGroundingService()
	if err != nil {
		return
	}
	scope := contextValue.Grounding
	appendRpaAssistantPickCandidates(result)
	hostCoordinate := groundingHostCoordinateStrategyFromPick(result)
	if rpaDesignerSelectorUsesCoordinateStrategy(result) && hostCoordinate == nil {
		return
	}
	root, pageURL, ok := rpaAssistantUserPickPage(session, result)
	if !ok {
		return
	}
	func() {
		rpaDesignerSessions.mu.Lock()
		defer rpaDesignerSessions.mu.Unlock()
		if !rpaDesignerSessionIsCurrentLocked(session) {
			return
		}
		token, err := service.RegisterUserPick(ctx, grounding.UserPickObservation{
			ProfileID: session.ProfileID, TargetID: root.Id, DocumentTargetID: result.TargetID,
			TargetGeneration: groundingTargetGeneration(session, root), PageURL: pageURL,
			Target: grounding.AssignmentTarget{
				OperationID: scope.OperationID, NodeID: scope.NodeID, ClientRef: scope.ClientRef,
				NodeType: scope.NodeType, Config: scope.Config,
			},
			Assignment: grounding.ElementAssignment{
				OperationID: scope.OperationID, NodeID: scope.NodeID, ClientRef: scope.ClientRef,
				ConfigPath: scope.ConfigPath, BindingRole: scope.BindingRole, Required: scope.Required,
			},
			Element: groundingCollectedElementFromPick(result, root.Id), HostCoordinate: hostCoordinate,
		})
		if err != nil {
			return
		}
		result.UserPickToken = token.Token
		result.UserPickExpiresAt = token.ExpiresAt.UTC().Format(time.RFC3339Nano)
		result.SafeCandidateIDs = token.CandidateIDs
	}()
}

// Page picks report the document URL at the moment of the click. Session/CDP
// metadata may still name the previous SPA route; using it would make a fresh
// pick fail the navigation check. An iframe's URL must not replace its root URL.
func rpaAssistantUserPickPage(session rpaDesignerTargetSession, result *RpaElementSelectorResult) (windowSyncTarget, string, bool) {
	root := session.Target
	if result.TargetID != "" && result.TargetID != root.Id && strings.EqualFold(result.TargetType, "page") {
		found := false
		for _, target := range session.SelectorTargets {
			if target.TargetID == result.TargetID && strings.EqualFold(target.TargetType, "page") {
				root = windowSyncTarget{
					Id: target.TargetID, Type: target.TargetType, Url: target.URL, Title: target.Title,
					WebSocketURL: target.WebSocketURL, BrowserSession: target.BrowserSession,
				}
				found = true
				break
			}
		}
		if !found {
			return windowSyncTarget{}, "", false
		}
	}
	pageURL := root.Url
	if result.TargetID == root.Id {
		pageURL = firstNonEmptyString(result.PageURL, result.TargetURL, root.Url)
	}
	return root, pageURL, true
}

func appendRpaAssistantPickCandidates(result *RpaElementSelectorResult) {
	if result == nil {
		return
	}
	seen := map[string]struct{}{}
	for _, candidate := range result.SelectorCandidates {
		seen[firstNonEmptyString(candidate["kind"], candidate["findBy"])+"\x00"+strings.TrimSpace(stringFromAny(candidate["selector"]))] = struct{}{}
	}
	add := func(kind, selector string, count int) {
		kind, selector = strings.TrimSpace(kind), strings.TrimSpace(selector)
		if kind == "" || selector == "" || count <= 0 {
			return
		}
		key := kind + "\x00" + selector
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		result.SelectorCandidates = append(result.SelectorCandidates, map[string]any{
			"kind": kind, "selector": selector, "score": 100, "stability": "high", "count": count,
		})
	}
	list := anyMapFromAny(result.ListData)
	add("cssSelector", stringFromAny(list["itemSelector"]), intFromAnyWithDefault(list["itemCount"], 1))
	add("cssSelector", stringFromAny(list["relativeSelector"]), intFromAnyWithDefault(list["fieldCount"], 1))
	add("cssSelector", stringFromAny(list["rootSelector"]), 1)
	for _, key := range []string{"clickable", "scroll"} {
		appendNestedPickSelectors(list[key], add)
	}
	for _, value := range anyMapSliceFromAny(list["formControls"]) {
		add("cssSelector", stringFromAny(value["selector"]), 1)
		add("xpath", stringFromAny(value["xpath"]), 1)
	}
	for _, value := range anyMapSliceFromAny(list["descendantAttributeOptions"]) {
		child := strings.TrimSpace(stringFromAny(value["childSelector"]))
		if result.CSSSelector != "" && child != "" {
			child = strings.TrimPrefix(strings.TrimPrefix(child, ":scope > "), ":scope ")
			add("cssSelector", strings.TrimSpace(result.CSSSelector+" "+child), 1)
		}
		appendEcommercePickCandidate(stringFromAny(value["preview"]), add)
	}
	appendEcommercePickCandidate(result.Attributes["href"], add)
	for _, value := range result.FramePath {
		add("cssSelector", firstNonEmptyString(value["selector"], value["hostSelector"]), 1)
	}
}

func appendEcommercePickCandidate(href string, add func(string, string, int)) {
	href = strings.ToLower(strings.TrimSpace(href))
	switch {
	case strings.Contains(href, "item.taobao.com/item.htm"), strings.Contains(href, "detail.tmall.com/item.htm"):
		add("cssSelector", `a[href*="item.taobao.com/item.htm"], a[href*="detail.tmall.com/item.htm"]`, 1)
	case strings.Contains(href, "item.jd.com/"):
		add("cssSelector", `a[href*="item.jd.com/"]`, 1)
	case strings.Contains(href, "detail.1688.com/offer/"):
		add("cssSelector", `a[href*="detail.1688.com/offer/"]`, 1)
	case strings.Contains(href, "yangkeduo.com/goods.html"), strings.Contains(href, "pinduoduo.com/goods.html"):
		add("cssSelector", `a[href*="yangkeduo.com/goods.html"], a[href*="pinduoduo.com/goods.html"]`, 1)
	}
}

func appendNestedPickSelectors(value any, add func(string, string, int)) {
	switch typed := value.(type) {
	case map[string]any:
		add(firstNonEmptyString(typed["findBy"], "cssSelector"), stringFromAny(typed["selector"]), intFromAnyWithDefault(typed["count"], 1))
		for _, child := range typed {
			appendNestedPickSelectors(child, add)
		}
	case []any:
		for _, child := range typed {
			appendNestedPickSelectors(child, add)
		}
	}
}

func groundingHostCoordinateStrategyFromPick(result *RpaElementSelectorResult) *grounding.HostCoordinateStrategy {
	if !rpaDesignerSelectorUsesCoordinateStrategy(result) {
		return nil
	}
	action := anyMapFromAny(result.SelectorAction)
	point := anyMapFromAny(action["clickPoint"])
	x, xOK := rpaDesignerNumberFromAny(point["x"])
	y, yOK := rpaDesignerNumberFromAny(point["y"])
	if !xOK || !yOK {
		x, xOK = rpaDesignerNumberFromAny(result.BoundingRect["centerX"])
		y, yOK = rpaDesignerNumberFromAny(result.BoundingRect["centerY"])
	}
	if !xOK || !yOK {
		return nil
	}
	hostSelector := firstNonEmptyString(action["hostSelector"], action["recommendedSelector"], result.CSSSelector)
	if strings.TrimSpace(hostSelector) == "" {
		return nil
	}
	return &grounding.HostCoordinateStrategy{
		HostSelector: hostSelector, ResponseSelector: stringFromAny(action["responseSelector"]),
		LocatorStrategy: stringFromAny(action["locatorStrategy"]), TargetKind: stringFromAny(action["targetKind"]),
		FramePath: groundingPathFromPick(result.FramePath), ShadowPath: groundingPathFromPick(result.ShadowPath),
		ClickPoint: &grounding.CoordinatePoint{X: x, Y: y}, DynamicHost: boolFromAny(action["dynamicHost"]),
		NeedsFrameSwitch: boolFromAny(action["needsFrameSwitch"]),
	}
}

func groundingCollectedElementFromPick(result *RpaElementSelectorResult, targetID string) grounding.CollectedElement {
	candidates := make([]grounding.SelectorCandidate, 0, len(result.SelectorCandidates)+2)
	for _, value := range result.SelectorCandidates {
		selector := strings.TrimSpace(stringFromAny(value["selector"]))
		if selector == "" {
			continue
		}
		score := floatFromAny(value["score"])
		if score > 1 {
			score /= 100
		}
		candidates = append(candidates, grounding.SelectorCandidate{
			Kind: firstNonEmptyString(value["kind"], value["findBy"]), Selector: selector,
			Score: score, Stability: stringFromAny(value["stability"]), MatchCount: intFromAnyWithDefault(value["count"], 1),
		})
	}
	candidates = appendGroundingPickCandidate(candidates, "cssSelector", result.CSSSelector)
	candidates = appendGroundingPickCandidate(candidates, "xpath", result.XPath)
	return grounding.CollectedElement{
		Tag: result.TagName, Role: groundingRoleFromPick(result), Name: groundingNameFromPick(result),
		State: map[string]any{}, Attributes: result.Attributes, SelectorCandidates: candidates,
		FramePath: groundingPathFromPick(result.FramePath), ShadowPath: groundingPathFromPick(result.ShadowPath),
		BoundingRect: groundingRectFromPick(result.BoundingRect), CoarsePath: result.CSSSelector,
		SelectorAction: result.SelectorAction, TargetID: targetID,
	}
}

func groundingRoleFromPick(result *RpaElementSelectorResult) string {
	role := strings.TrimSpace(result.Attributes["role"])
	if role != "" {
		return role
	}
	tag := strings.ToLower(strings.TrimSpace(result.TagName))
	switch tag {
	case "a":
		if strings.TrimSpace(result.Attributes["href"]) != "" {
			return "link"
		}
	case "button", "summary":
		return "button"
	case "select":
		return "combobox"
	case "textarea":
		return "textbox"
	case "input":
		switch strings.ToLower(strings.TrimSpace(result.Attributes["type"])) {
		case "checkbox":
			return "checkbox"
		case "radio":
			return "radio"
		case "button", "submit", "reset":
			return "button"
		default:
			return "textbox"
		}
	}
	return ""
}

func groundingNameFromPick(result *RpaElementSelectorResult) string {
	form := anyMapFromAny(result.ListData["form"])
	name := firstNonEmptyString(
		result.Attributes["aria-label"], form["labelText"], result.Attributes["alt"],
		result.Attributes["title"], result.Attributes["placeholder"],
	)
	if name == "" && strings.EqualFold(strings.TrimSpace(result.TagName), "input") {
		name = strings.TrimSpace(result.Attributes["name"])
	}
	return firstNonEmptyString(name, result.Text)
}

func appendGroundingPickCandidate(candidates []grounding.SelectorCandidate, kind, selector string) []grounding.SelectorCandidate {
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return candidates
	}
	for _, candidate := range candidates {
		if candidate.Kind == kind && candidate.Selector == selector {
			return candidates
		}
	}
	return append(candidates, grounding.SelectorCandidate{Kind: kind, Selector: selector, Score: 1, Stability: "high", MatchCount: 1})
}

func groundingPathFromPick(path []map[string]any) []grounding.PathSegment {
	result := make([]grounding.PathSegment, len(path))
	for index := range path {
		result[index] = grounding.PathSegment(path[index])
	}
	return result
}

func groundingRectFromPick(value map[string]any) *grounding.Rect {
	if len(value) == 0 {
		return nil
	}
	return &grounding.Rect{X: floatFromAny(value["x"]), Y: floatFromAny(value["y"]), Width: floatFromAny(value["width"]), Height: floatFromAny(value["height"])}
}

func rpaDesignerSelectorUsesCoordinateStrategy(result *RpaElementSelectorResult) bool {
	action := result.SelectorAction
	targetKind := strings.ToLower(strings.TrimSpace(stringFromAny(action["targetKind"])))
	return boolFromAny(action["requiresCoordinateClick"]) || boolFromAny(action["dynamicHost"]) ||
		stringFromAny(action["actionHint"]) == "coordinate-click" || strings.HasPrefix(targetKind, "cloudflare-turnstile")
}

func rpaDesignerSelectorRuntimeContext(raw string) string {
	var value map[string]any
	if json.Unmarshal([]byte(raw), &value) != nil {
		return raw
	}
	delete(value, "grounding")
	if len(value) == 0 {
		return ""
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(encoded)
}

func (a *App) revokeRpaAssistantGroundingProfile(profileID string) {
	if a == nil || a.rpaAssistant == nil || a.rpaAssistant.grounding == nil {
		return
	}
	a.rpaAssistant.grounding.RevokeProfile(profileID)
	if a.rpaAssistant.screenshots != nil {
		a.rpaAssistant.screenshots.RevokeTarget(profileID, "")
	}
	if a.rpaAssistant.generation != nil {
		a.rpaAssistant.generation.TargetChanged(profileID, "")
	}
	if a.rpaAssistant.checkpoints != nil {
		a.rpaAssistant.checkpoints.RevokeProfile(profileID)
	}
}

func (a *App) revokeRpaAssistantGroundingTarget(profileID, targetID string) {
	if a == nil || a.rpaAssistant == nil || a.rpaAssistant.grounding == nil {
		return
	}
	a.rpaAssistant.grounding.RevokeTarget(profileID, targetID)
	if a.rpaAssistant.screenshots != nil {
		a.rpaAssistant.screenshots.RevokeTarget(profileID, targetID)
	}
	if a.rpaAssistant.generation != nil {
		a.rpaAssistant.generation.TargetChanged(profileID, targetID)
	}
	if a.rpaAssistant.checkpoints != nil {
		a.rpaAssistant.checkpoints.RevokeTarget(targetID)
	}
}

func (a *App) revokeRpaAssistantUserPicks(profileID, targetID string) {
	if a == nil || a.rpaAssistant == nil || a.rpaAssistant.grounding == nil {
		return
	}
	a.rpaAssistant.grounding.RevokeUserPicks(profileID, targetID)
}

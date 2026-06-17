package backend

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

type RpaDesignerSessionStartInput struct {
	ProfileID string `json:"profileId"`
	TargetURL string `json:"targetUrl"`
}

type RpaDesignerProfileInput struct {
	ProfileID string `json:"profileId"`
}

type RpaDesignerWindowOpenInput struct {
	WorkflowID string `json:"workflowId"`
}

type RpaDesignerWindowAdapter interface {
	OpenRpaDesignerWindow(workflowID string) error
}

type RpaDesignerSessionInfo struct {
	ProfileID      string `json:"profileId"`
	ProfileName    string `json:"profileName"`
	DebugPort      int    `json:"debugPort"`
	TargetID       string `json:"targetId"`
	TargetURL      string `json:"targetUrl"`
	Title          string `json:"title"`
	Connected      bool   `json:"connected"`
	SelectorActive bool   `json:"selectorActive"`
}

type RpaElementSelectorResult struct {
	Picked       bool              `json:"picked"`
	TagName      string            `json:"tagName"`
	Text         string            `json:"text"`
	CSSSelector  string            `json:"cssSelector"`
	XPath        string            `json:"xpath"`
	Attributes   map[string]string `json:"attributes"`
	FrameURL     string            `json:"frameUrl"`
	PageURL      string            `json:"pageUrl"`
	PageTitle    string            `json:"pageTitle"`
	BoundingRect map[string]any    `json:"boundingRect"`
}

type rpaDesignerTargetSession struct {
	ProfileID      string
	ProfileName    string
	DebugPort      int
	Target         windowSyncTarget
	TargetURL      string
	SelectorActive bool
}

var rpaDesignerSessions = struct {
	mu       sync.Mutex
	sessions map[string]rpaDesignerTargetSession
}{
	sessions: make(map[string]rpaDesignerTargetSession),
}

func (a *App) SetRpaDesignerWindowAdapter(adapter RpaDesignerWindowAdapter) {
	if a == nil {
		return
	}
	a.rpaDesignerWindowMu.Lock()
	a.rpaDesignerWindowAdapter = adapter
	a.rpaDesignerWindowMu.Unlock()
}

func (a *App) RpaDesignerWindowOpen(input RpaDesignerWindowOpenInput) error {
	if a == nil {
		return fmt.Errorf("应用尚未初始化")
	}
	a.rpaDesignerWindowMu.RLock()
	adapter := a.rpaDesignerWindowAdapter
	a.rpaDesignerWindowMu.RUnlock()
	if adapter == nil {
		return fmt.Errorf("Lemon-like Designer 窗口适配器尚未初始化")
	}
	return adapter.OpenRpaDesignerWindow(input.WorkflowID)
}

func (a *App) RpaDesignerSessionStart(input RpaDesignerSessionStartInput) (*RpaDesignerSessionInfo, error) {
	profileID := strings.TrimSpace(input.ProfileID)
	if profileID == "" {
		return nil, fmt.Errorf("请选择用于 Lemon-like Designer 的专用实例")
	}
	targetURL := normalizeRpaDesignerURL(input.TargetURL)

	profile, err := a.BrowserInstanceStartWithParams(profileID, nil, []string{targetURL}, true)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, fmt.Errorf("实例启动失败：未返回实例信息")
	}
	debugPort := profile.DebugPort
	if debugPort <= 0 {
		port, portErr := a.getDebugPort(profileID)
		if portErr != nil {
			return nil, portErr
		}
		debugPort = port
	}

	target, err := rpaDesignerTargetForURL(debugPort, targetURL)
	if err != nil {
		return nil, err
	}

	session := rpaDesignerTargetSession{
		ProfileID:      profileID,
		ProfileName:    profile.ProfileName,
		DebugPort:      debugPort,
		Target:         target,
		TargetURL:      targetURL,
		SelectorActive: false,
	}
	storeRpaDesignerSession(session)
	return rpaDesignerSessionInfo(session), nil
}

func (a *App) RpaDesignerSelectorStart(input RpaDesignerProfileInput) (*RpaDesignerSessionInfo, error) {
	session, err := a.rpaDesignerSessionForProfile(input.ProfileID)
	if err != nil {
		return nil, err
	}
	session, err = a.ensureRpaDesignerInjectableTarget(session)
	if err != nil {
		return nil, err
	}
	if _, err := cdpEvaluateRpaDesignerScript(session.Target.WebSocketURL, rpaElementSelectorInjectionScript()); err != nil {
		invalidatePageWebSocketTargets(session.DebugPort)
		refreshed, refreshErr := a.ensureRpaDesignerInjectableTarget(session)
		if refreshErr != nil {
			return nil, fmt.Errorf("选择器脚本注入失败，且刷新目标页失败：%v；原始错误：%w", refreshErr, err)
		}
		session = refreshed
		if _, retryErr := cdpEvaluateRpaDesignerScript(session.Target.WebSocketURL, rpaElementSelectorInjectionScript()); retryErr != nil {
			return nil, fmt.Errorf("选择器脚本注入失败（target=%s）：%w", session.Target.Url, retryErr)
		}
	}
	session.SelectorActive = true
	storeRpaDesignerSession(session)
	return rpaDesignerSessionInfo(session), nil
}

func (a *App) RpaDesignerSelectorResultGet(input RpaDesignerProfileInput) (*RpaElementSelectorResult, error) {
	session, err := a.rpaDesignerSessionForProfile(input.ProfileID)
	if err != nil {
		return nil, err
	}
	result, err := cdpCallWebSocket(session.Target.WebSocketURL, "Runtime.evaluate", map[string]any{
		"expression":    `window.__lemonRpaSelectorResult || { picked: false }`,
		"awaitPromise":  false,
		"returnByValue": true,
	})
	if err != nil {
		return nil, err
	}
	value, _ := runtimeEvaluateValue(result).(map[string]any)
	return rpaElementSelectorResultFromMap(value), nil
}

func (a *App) RpaDesignerSelectorStop(input RpaDesignerProfileInput) (*RpaDesignerSessionInfo, error) {
	session, err := a.rpaDesignerSessionForProfile(input.ProfileID)
	if err != nil {
		return nil, err
	}
	_, _ = cdpCallWebSocket(session.Target.WebSocketURL, "Runtime.evaluate", map[string]any{
		"expression":    `window.__lemonRpaSelectorStop && window.__lemonRpaSelectorStop(); true`,
		"awaitPromise":  false,
		"returnByValue": true,
	})
	session.SelectorActive = false
	storeRpaDesignerSession(session)
	return rpaDesignerSessionInfo(session), nil
}

func (a *App) rpaDesignerSessionForProfile(profileID string) (rpaDesignerTargetSession, error) {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return rpaDesignerTargetSession{}, fmt.Errorf("缺少实例 ID")
	}
	rpaDesignerSessions.mu.Lock()
	session, ok := rpaDesignerSessions.sessions[profileID]
	rpaDesignerSessions.mu.Unlock()
	if ok && session.DebugPort > 0 && strings.TrimSpace(session.Target.WebSocketURL) != "" {
		return session, nil
	}

	debugPort, err := a.getDebugPort(profileID)
	if err != nil {
		return rpaDesignerTargetSession{}, err
	}
	target, err := activeWindowSyncTargetForPort(debugPort)
	if err != nil {
		return rpaDesignerTargetSession{}, err
	}
	session = rpaDesignerTargetSession{
		ProfileID: profileID,
		DebugPort: debugPort,
		Target:    target,
		TargetURL: target.Url,
	}
	storeRpaDesignerSession(session)
	return session, nil
}

func storeRpaDesignerSession(session rpaDesignerTargetSession) {
	rpaDesignerSessions.mu.Lock()
	defer rpaDesignerSessions.mu.Unlock()
	rpaDesignerSessions.sessions[session.ProfileID] = session
}

func rpaDesignerSessionInfo(session rpaDesignerTargetSession) *RpaDesignerSessionInfo {
	return &RpaDesignerSessionInfo{
		ProfileID:      session.ProfileID,
		ProfileName:    session.ProfileName,
		DebugPort:      session.DebugPort,
		TargetID:       session.Target.Id,
		TargetURL:      session.Target.Url,
		Title:          session.Target.Title,
		Connected:      session.DebugPort > 0 && strings.TrimSpace(session.Target.WebSocketURL) != "",
		SelectorActive: session.SelectorActive,
	}
}

func rpaDesignerTargetForURL(debugPort int, targetURL string) (windowSyncTarget, error) {
	var lastErr error
	for attempt := 0; attempt < 6; attempt++ {
		targets, err := pageWebSocketTargets(debugPort)
		if err != nil {
			lastErr = err
		} else {
			if target := findWindowSyncTargetByURL(targets, targetURL); strings.TrimSpace(target.Id) != "" {
				if err := activateWindowSyncTarget(debugPort, target); err != nil {
					return windowSyncTarget{}, err
				}
				return target, nil
			}
		}
		invalidatePageWebSocketTargets(debugPort)
		time.Sleep(150 * time.Millisecond)
	}

	target, err := createWindowSyncTarget(debugPort, targetURL)
	if err != nil {
		if lastErr != nil {
			return windowSyncTarget{}, lastErr
		}
		return windowSyncTarget{}, err
	}
	if err := activateWindowSyncTarget(debugPort, target); err != nil {
		return windowSyncTarget{}, err
	}
	return target, nil
}

func (a *App) ensureRpaDesignerInjectableTarget(session rpaDesignerTargetSession) (rpaDesignerTargetSession, error) {
	if session.DebugPort <= 0 {
		return session, fmt.Errorf("CDP debug port 无效")
	}
	if rpaDesignerTargetInjectable(session.Target) && strings.TrimSpace(session.Target.WebSocketURL) != "" {
		storeRpaDesignerSession(session)
		return session, nil
	}

	targetURL := strings.TrimSpace(session.TargetURL)
	if targetURL == "" || !rpaDesignerURLInjectable(targetURL) {
		targetURL = "about:blank"
	}
	target, err := rpaDesignerTargetForURL(session.DebugPort, targetURL)
	if err != nil {
		return session, err
	}
	if !rpaDesignerTargetInjectable(target) {
		target, err = createWindowSyncTarget(session.DebugPort, "about:blank")
		if err != nil {
			return session, err
		}
		if err := activateWindowSyncTarget(session.DebugPort, target); err != nil {
			return session, err
		}
	}
	session.Target = target
	session.TargetURL = targetURL
	storeRpaDesignerSession(session)
	return session, nil
}

func cdpEvaluateRpaDesignerScript(wsURL string, expression string) (map[string]any, error) {
	result, err := cdpCallWebSocket(wsURL, "Runtime.evaluate", map[string]any{
		"expression":    expression,
		"awaitPromise":  false,
		"returnByValue": true,
	})
	if err != nil {
		return nil, err
	}
	if details, ok := result["exceptionDetails"]; ok {
		return nil, fmt.Errorf("页面脚本执行异常：%s", rpaDesignerExceptionDetailsText(details))
	}
	return result, nil
}

func rpaDesignerExceptionDetailsText(details any) string {
	raw, ok := details.(map[string]any)
	if !ok {
		data, _ := json.Marshal(details)
		return string(data)
	}
	if exception, ok := raw["exception"].(map[string]any); ok {
		if description := strings.TrimSpace(stringFromAny(exception["description"])); description != "" {
			return description
		}
		if text := strings.TrimSpace(stringFromAny(exception["value"])); text != "" {
			return text
		}
	}
	if text := strings.TrimSpace(stringFromAny(raw["text"])); text != "" {
		return text
	}
	data, _ := json.Marshal(raw)
	return string(data)
}

func rpaDesignerTargetInjectable(target windowSyncTarget) bool {
	return strings.TrimSpace(target.Id) != "" &&
		strings.TrimSpace(target.WebSocketURL) != "" &&
		rpaDesignerURLInjectable(target.Url)
}

func rpaDesignerURLInjectable(rawURL string) bool {
	value := strings.TrimSpace(strings.ToLower(rawURL))
	if value == "" {
		return false
	}
	blockedPrefixes := []string{
		"chrome://",
		"edge://",
		"brave://",
		"vivaldi://",
		"opera://",
		"devtools://",
		"chrome-extension://",
		"chrome-search://",
	}
	for _, prefix := range blockedPrefixes {
		if strings.HasPrefix(value, prefix) {
			return false
		}
	}
	return true
}

func normalizeRpaDesignerURL(rawURL string) string {
	value := strings.TrimSpace(rawURL)
	if value == "" {
		return "about:blank"
	}
	if strings.Contains(value, "://") || strings.HasPrefix(value, "about:") {
		return value
	}
	return "https://" + value
}

func runtimeEvaluateValue(result map[string]any) any {
	if result == nil {
		return nil
	}
	remote, ok := result["result"].(map[string]any)
	if !ok {
		return nil
	}
	return remote["value"]
}

func rpaElementSelectorResultFromMap(value map[string]any) *RpaElementSelectorResult {
	if value == nil {
		return &RpaElementSelectorResult{Picked: false}
	}
	return &RpaElementSelectorResult{
		Picked:       boolFromAny(value["picked"]),
		TagName:      stringFromAny(value["tagName"]),
		Text:         stringFromAny(value["text"]),
		CSSSelector:  stringFromAny(value["cssSelector"]),
		XPath:        stringFromAny(value["xpath"]),
		Attributes:   stringMapFromAny(value["attributes"]),
		FrameURL:     stringFromAny(value["frameUrl"]),
		PageURL:      stringFromAny(value["pageUrl"]),
		PageTitle:    stringFromAny(value["pageTitle"]),
		BoundingRect: anyMapFromAny(value["boundingRect"]),
	}
}

func stringFromAny(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}

func boolFromAny(value any) bool {
	if result, ok := value.(bool); ok {
		return result
	}
	return false
}

func stringMapFromAny(value any) map[string]string {
	out := make(map[string]string)
	raw, ok := value.(map[string]any)
	if !ok {
		return out
	}
	for key, val := range raw {
		if text, ok := val.(string); ok {
			out[key] = text
		}
	}
	return out
}

func anyMapFromAny(value any) map[string]any {
	raw, ok := value.(map[string]any)
	if !ok {
		return map[string]any{}
	}
	return raw
}

func rpaElementSelectorInjectionScript() string {
	return `(() => {
  if (window.__lemonRpaSelectorStop) window.__lemonRpaSelectorStop();
  window.__lemonRpaSelectorResult = { picked: false };

  const style = document.createElement('style');
  style.id = '__lemon-rpa-selector-style';
  style.textContent = [
    '#__lemon-rpa-selector-box {',
    'position: fixed;',
    'z-index: 2147483647;',
    'pointer-events: none;',
    'border: 2px solid #22c55e;',
    'background: rgba(34, 197, 94, 0.12);',
    'box-shadow: 0 0 0 99999px rgba(15, 23, 42, 0.16);',
    'border-radius: 4px;',
    'display: none;',
    '}',
    '#__lemon-rpa-selector-tip {',
    'position: fixed;',
    'z-index: 2147483647;',
    'pointer-events: none;',
    'max-width: 420px;',
    'padding: 6px 8px;',
    'border-radius: 6px;',
    'background: #0f172a;',
    'color: #f8fafc;',
    'font: 12px/1.4 -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;',
    'display: none;',
    '}'
  ].join('\n');
  document.documentElement.appendChild(style);

  const box = document.createElement('div');
  box.id = '__lemon-rpa-selector-box';
  const tip = document.createElement('div');
  tip.id = '__lemon-rpa-selector-tip';
  document.documentElement.appendChild(box);
  document.documentElement.appendChild(tip);

  const cssEscape = window.CSS && CSS.escape ? CSS.escape.bind(CSS) : (value) => String(value).replace(/[^a-zA-Z0-9_-]/g, '\\$&');

  function textOf(el) {
    return (el.innerText || el.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 160);
  }

  function nthOfType(el) {
    let index = 1;
    let node = el;
    while ((node = node.previousElementSibling)) {
      if (node.tagName === el.tagName) index += 1;
    }
    return index;
  }

  function cssSelector(el) {
    if (!el || el.nodeType !== 1) return '';
    if (el.id) return '#' + cssEscape(el.id);
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1 && node !== document.documentElement) {
      let part = node.tagName.toLowerCase();
      const stableAttrs = ['data-testid', 'data-test', 'data-cy', 'name', 'aria-label', 'placeholder', 'type'];
      for (const attr of stableAttrs) {
        const value = node.getAttribute(attr);
        if (value) {
          part += '[' + attr + '="' + String(value).replace(/"/g, '\\"') + '"]';
          break;
        }
      }
      if (node.classList && node.classList.length > 0 && !part.includes('[')) {
        part += '.' + Array.from(node.classList).slice(0, 2).map(cssEscape).join('.');
      }
      const parent = node.parentElement;
      if (parent) {
        const same = Array.from(parent.children).filter(child => child.tagName === node.tagName);
        if (same.length > 1) part += ':nth-of-type(' + nthOfType(node) + ')';
      }
      parts.unshift(part);
      const candidate = parts.join(' > ');
      try {
        if (document.querySelectorAll(candidate).length === 1) return candidate;
      } catch (_) {}
      node = parent;
    }
    return parts.join(' > ');
  }

  function xpath(el) {
    if (!el || el.nodeType !== 1) return '';
    if (el.id) return '//*[@id="' + el.id.replace(/"/g, '\\"') + '"]';
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1) {
      parts.unshift(node.tagName.toLowerCase() + '[' + nthOfType(node) + ']');
      node = node.parentElement;
    }
    return '/' + parts.join('/');
  }

  function attributesOf(el) {
    const out = {};
    if (!el || !el.attributes) return out;
    for (const attr of Array.from(el.attributes)) {
      if (['id', 'class', 'name', 'type', 'href', 'src', 'role', 'aria-label', 'placeholder', 'data-testid', 'data-test', 'data-cy'].includes(attr.name)) {
        out[attr.name] = attr.value;
      }
    }
    return out;
  }

  function moveOverlay(el) {
    if (!el || el === box || el === tip || el === style) return;
    const rect = el.getBoundingClientRect();
    box.style.display = 'block';
    box.style.left = rect.left + 'px';
    box.style.top = rect.top + 'px';
    box.style.width = Math.max(rect.width, 1) + 'px';
    box.style.height = Math.max(rect.height, 1) + 'px';
    tip.style.display = 'block';
    tip.style.left = Math.min(rect.left, window.innerWidth - 430) + 'px';
    tip.style.top = Math.max(8, rect.top - 34) + 'px';
    tip.textContent = el.tagName.toLowerCase() + (el.id ? '#' + el.id : '') + '  ' + textOf(el);
  }

  function onMouseOver(event) {
    moveOverlay(event.target);
  }

  function onClick(event) {
    const el = event.target;
    if (!el || el === box || el === tip || el === style) return;
    event.preventDefault();
    event.stopPropagation();
    const rect = el.getBoundingClientRect();
    window.__lemonRpaSelectorResult = {
      picked: true,
      tagName: el.tagName.toLowerCase(),
      text: textOf(el),
      cssSelector: cssSelector(el),
      xpath: xpath(el),
      attributes: attributesOf(el),
      frameUrl: window.location.href,
      pageUrl: window.location.href,
      pageTitle: document.title || '',
      boundingRect: {
        x: rect.x,
        y: rect.y,
        width: rect.width,
        height: rect.height,
        top: rect.top,
        left: rect.left,
        right: rect.right,
        bottom: rect.bottom
      }
    };
    window.__lemonRpaSelectorStop();
  }

  window.__lemonRpaSelectorStop = function() {
    document.removeEventListener('mouseover', onMouseOver, true);
    document.removeEventListener('click', onClick, true);
    box.remove();
    tip.remove();
    style.remove();
    window.__lemonRpaSelectorStop = null;
  };

  document.addEventListener('mouseover', onMouseOver, true);
  document.addEventListener('click', onClick, true);
  return true;
})()`
}

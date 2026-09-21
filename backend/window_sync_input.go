package backend

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Each selector is scoped to the document or the preceding open shadow root.
// Resolve the original control instead of depending on matching screen layouts.
type windowSyncInputTarget struct {
	Path []string `json:"path"`
	Tag  string   `json:"tag"`
	Type string   `json:"type,omitempty"`
}

func applyWindowSyncInputEvent(wsURL string, event windowSyncEvent) error {
	result, err := cdpCallWebSocketOnce(wsURL, "Runtime.evaluate", map[string]any{
		"expression":    windowSyncInputExpression(event),
		"awaitPromise":  false,
		"returnByValue": true,
	})
	if err != nil {
		return err
	}
	if result["exceptionDetails"] != nil {
		return fmt.Errorf("页面输入同步脚本执行失败")
	}
	remote, _ := result["result"].(map[string]any)
	value, _ := remote["value"].(map[string]any)
	ok, _ := value["ok"].(bool)
	if ok {
		return nil
	}
	reason, _ := value["error"].(string)
	if strings.TrimSpace(reason) == "" {
		reason = "当前标签页没有可填充的焦点输入框"
	}
	return fmt.Errorf("%s", reason)
}

func windowSyncInputExpression(event windowSyncEvent) string {
	payload, _ := json.Marshal(event)
	return fmt.Sprintf(`(() => {
  const event = %s;
  const value = event.value;
  const target = event.inputTarget;
  let el;
  if (target) {
    let root = document;
    for (const selector of target.path || []) {
      if (!root) return { ok: false, error: "未找到对应输入框" };
      const matches = root.querySelectorAll(selector);
      if (matches.length !== 1) return { ok: false, error: "未找到唯一对应输入框" };
      el = matches[0];
      root = el.shadowRoot;
    }
    if (!el || el.localName !== target.tag || (target.type && el.type !== target.type)) {
      return { ok: false, error: "对应输入框的类型已变化" };
    }
  } else {
    el = document.activeElement;
    while (el && el.shadowRoot && el.shadowRoot.activeElement) el = el.shadowRoot.activeElement;
  }
  if (!el || el === document.body || el === document.documentElement) {
    return { ok: false, error: "当前标签页没有聚焦输入框" };
  }
  const tag = String(el.tagName || "").toLowerCase();
  const editable = !!el.isContentEditable;
  const canSetValue = "value" in el && (tag === "input" || tag === "textarea" || tag === "select");
  if (!canSetValue && !editable) return { ok: false, error: "当前焦点不是输入框" };
  if (el.disabled || el.readOnly) return { ok: false, error: "当前输入框不可编辑" };
  try { el.focus({ preventScroll: true }); } catch (_) {}
  const setSelection = () => {
    try {
      if (typeof el.setSelectionRange === "function") {
        const start = Number.isInteger(event.selectionStart) ? event.selectionStart : value.length;
        const end = Number.isInteger(event.selectionEnd) ? event.selectionEnd : start;
        el.setSelectionRange(start, end, event.selectionDirection || "none");
      }
    } catch (_) {}
  };
  if (event.type !== "input") {
    if (Number.isInteger(event.selectionStart)) setSelection();
    return { ok: true };
  }
  const changed = (editable ? el.textContent : el.value) !== value;
  if (editable) {
    if (changed) el.textContent = value;
    try {
      const range = document.createRange();
      range.selectNodeContents(el);
      range.collapse(false);
      const selection = window.getSelection();
      if (selection) {
        selection.removeAllRanges();
        selection.addRange(range);
      }
    } catch (_) {}
  } else {
    if (changed) {
      // Bypass framework-owned value trackers so React/Vue receive the change.
      const view = el.ownerDocument.defaultView;
      const prototype = tag === "textarea" ? view.HTMLTextAreaElement.prototype
        : tag === "select" ? view.HTMLSelectElement.prototype : view.HTMLInputElement.prototype;
      const setter = Object.getOwnPropertyDescriptor(prototype, "value")?.set;
      if (setter) setter.call(el, value);
      else el.value = value;
    }
    setSelection();
  }
  // A preceding key event may already have applied the same edit. Do not fire
  // a second input notification, or prematurely commit live text with change.
  if (changed || !target) {
    el.dispatchEvent(new InputEvent("input", { bubbles: true, composed: true, inputType: event.inputType || "insertText", data: value }));
    if (!target || tag === "select") el.dispatchEvent(new Event("change", { bubbles: true }));
  }
  return { ok: true };
})()`, string(payload))
}

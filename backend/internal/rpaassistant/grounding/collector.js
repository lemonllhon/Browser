(() => {
  "use strict";

  const MAX_ELEMENTS = 512;
  const MAX_TEXT = 32768;
  const MAX_NAME = 512;
  const MAX_ATTRIBUTE = 512;
  const stableAttributes = ["id", "name", "type", "role", "aria-label", "title", "alt", "data-testid", "data-test", "data-qa", "data-cy"];
  const interactiveSelector = [
    "a[href]", "button", "input:not([type='hidden'])", "select", "textarea", "summary",
    "[role='button']", "[role='link']", "[role='checkbox']", "[role='radio']", "[role='tab']",
    "[role='menuitem']", "[role='option']", "[role='switch']", "[contenteditable='true']", "[tabindex]"
  ].join(",");
  const unresolved = new Set();
  const elements = [];
  const collectedElements = new WeakSet();
  const visibleText = [];

  function bounded(value, limit) {
    const text = String(value == null ? "" : value).replace(/[\u0000-\u001f\u007f]/g, " ").replace(/\s+/g, " ").trim();
    return text.length > limit ? text.slice(0, limit) : text;
  }

  function visible(element) {
    if (!element || element.nodeType !== 1) return false;
    const style = element.ownerDocument.defaultView.getComputedStyle(element);
    if (style.display === "none" || style.visibility === "hidden" || Number(style.opacity) === 0) return false;
    const rect = element.getBoundingClientRect();
    return rect.width > 0 && rect.height > 0;
  }

  function visibleTextNode(node, boundary) {
    let current = node.parentElement;
    while (current) {
      const style = current.ownerDocument.defaultView.getComputedStyle(current);
      if (current.hidden || current.getAttribute("aria-hidden") === "true" || style.display === "none" || style.visibility === "hidden" || Number(style.opacity) === 0 || !visible(current)) return false;
      if (current === boundary) break;
      current = current.parentElement;
    }
    return Boolean(current);
  }

  function visibleDescendantText(element) {
    const parts = [];
    const walker = element.ownerDocument.createTreeWalker(element, NodeFilter.SHOW_TEXT, {
      acceptNode(node) {
        if (!visibleTextNode(node, element)) return NodeFilter.FILTER_REJECT;
        return bounded(node.nodeValue, 256) ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_REJECT;
      }
    });
    while (walker.nextNode() && parts.join(" ").length < MAX_NAME) parts.push(bounded(walker.currentNode.nodeValue, 256));
    return bounded(parts.join(" "), MAX_NAME);
  }

  function stableToken(value) {
    const text = bounded(value, 96);
    if (!text || /(?:^|[-_])[a-f0-9]{8,}(?:$|[-_])|\d{6,}/i.test(text)) return false;
    return !(/[a-z]/.test(text) && /[A-Z]/.test(text) && /\d/.test(text) && /[^a-z0-9]/i.test(text) && text.length >= 20);
  }

  function cssEscape(value) {
    if (globalThis.CSS && typeof globalThis.CSS.escape === "function") return globalThis.CSS.escape(value);
    return String(value).replace(/[^a-z0-9_-]/gi, character => `\\${character}`);
  }

  function segmentFor(element) {
    const tag = element.localName || "element";
    const testID = stableAttributes.slice(7).map(name => [name, element.getAttribute(name)]).find(([, value]) => stableToken(value));
    if (testID) return `${tag}[${testID[0]}="${cssEscape(testID[1])}"]`;
    if (stableToken(element.id)) return `${tag}#${cssEscape(element.id)}`;
    const siblings = element.parentElement ? Array.from(element.parentElement.children).filter(item => item.localName === tag) : [];
    const index = Math.max(1, siblings.indexOf(element) + 1);
    return siblings.length > 1 ? `${tag}:nth-of-type(${index})` : tag;
  }

  function coarsePath(element) {
    const segments = [];
    let current = element;
    while (current && current.nodeType === 1 && segments.length < 8) {
      segments.unshift(segmentFor(current));
      const root = current.getRootNode();
      current = current.parentElement || (root && root.nodeType === 11 && root.host ? root.host : null);
    }
    return segments.join(" > ");
  }

  function framePathFor(documentValue) {
    const path = [];
    let current = documentValue;
    for (let depth = 0; depth < 16; depth += 1) {
      const view = current && current.defaultView;
      if (!view || view === view.top) break;
      try {
        const frame = view.frameElement;
        if (!frame) break;
        path.unshift({ selector: segmentFor(frame), frameUrl: bounded(current.location.origin + current.location.pathname, 1024) });
        current = frame.ownerDocument;
      } catch (_) {
        unresolved.add("inaccessible-cross-origin-frame");
        break;
      }
    }
    return path;
  }

  function shadowPathFor(element) {
    const path = [];
    let current = element;
    while (current && path.length < 16) {
      const root = current.getRootNode();
      if (!root || root.nodeType !== 11 || !root.host) break;
      path.unshift({ hostSelector: segmentFor(root.host), mode: "open" });
      current = root.host;
    }
    return path;
  }

  function roleFor(element) {
    const explicit = bounded(element.getAttribute("role"), 128);
    if (explicit) return explicit;
    const tag = element.localName;
    if (tag === "a" && element.hasAttribute("href")) return "link";
    if (tag === "button" || tag === "summary") return "button";
    if (tag === "select") return "combobox";
    if (tag === "textarea") return "textbox";
    if (tag === "input") {
      const type = String(element.getAttribute("type") || "text").toLowerCase();
      if (type === "checkbox") return "checkbox";
      if (type === "radio") return "radio";
      if (type === "button" || type === "submit" || type === "reset") return "button";
      return "textbox";
    }
    return "";
  }

  function accessibleName(element) {
    const labelledBy = bounded(element.getAttribute("aria-labelledby"), 256);
    if (labelledBy) {
      const labels = labelledBy.split(/\s+/).map(id => element.ownerDocument.getElementById(id)).filter(Boolean).map(label => visibleDescendantText(label)).filter(Boolean);
      if (labels.length) return bounded(labels.join(" "), MAX_NAME);
    }
    const aria = bounded(element.getAttribute("aria-label"), MAX_NAME);
    if (aria) return aria;
    if (element.labels && element.labels.length) return bounded(Array.from(element.labels).map(label => visibleDescendantText(label)).filter(Boolean).join(" "), MAX_NAME);
    for (const name of ["alt", "title", "placeholder"]) {
      const value = bounded(element.getAttribute(name), MAX_NAME);
      if (value) return value;
    }
    if (element.localName === "input") return bounded(element.getAttribute("name"), MAX_NAME);
    return visibleDescendantText(element);
  }

  function candidate(documentValue, kind, selector, score, stability, root) {
    if (!selector) return null;
    let matchCount = 0;
    try {
      if (kind === "cssSelector") matchCount = root.querySelectorAll(selector).length;
      else matchCount = documentValue.evaluate(selector, root, null, XPathResult.ORDERED_NODE_SNAPSHOT_TYPE, null).snapshotLength;
    } catch (_) {
      return null;
    }
    return { kind, selector: bounded(selector, 4096), score, stability, matchCount };
  }

  function candidatesFor(element) {
    const documentValue = element.ownerDocument;
    const root = element.getRootNode();
    const tag = element.localName || "*";
    const candidates = [];
    for (const name of ["data-testid", "data-test", "data-qa", "data-cy"]) {
      const value = element.getAttribute(name);
      if (stableToken(value)) candidates.push(candidate(documentValue, "cssSelector", `${tag}[${name}="${cssEscape(value)}"]`, 1, "high", root));
    }
    if (stableToken(element.id)) candidates.push(candidate(documentValue, "cssSelector", `#${cssEscape(element.id)}`, 0.98, "high", root));
    const name = element.getAttribute("name");
    if (stableToken(name)) candidates.push(candidate(documentValue, "cssSelector", `${tag}[name="${cssEscape(name)}"]`, 0.92, "high", root));
    const type = element.getAttribute("type");
    if (stableToken(type)) candidates.push(candidate(documentValue, "cssSelector", `${tag}[type="${cssEscape(type)}"]`, 0.72, "medium", root));
    candidates.push(candidate(documentValue, "cssSelector", coarsePath(element), 0.55, "low", root));
    return candidates.filter(Boolean).slice(0, 16);
  }

  function stateFor(element) {
    return {
      disabled: Boolean(element.disabled || element.getAttribute("aria-disabled") === "true"),
      checked: Boolean(element.checked || element.getAttribute("aria-checked") === "true"),
      selected: Boolean(element.selected || element.getAttribute("aria-selected") === "true"),
      expanded: element.getAttribute("aria-expanded") === "true"
    };
  }

  function attributesFor(element) {
    const result = {};
    for (const name of stableAttributes) {
      const value = bounded(element.getAttribute(name), MAX_ATTRIBUTE);
      if (value && (name !== "id" || stableToken(value))) result[name] = value;
    }
    return result;
  }

  function collectElement(element) {
    if (elements.length >= MAX_ELEMENTS || collectedElements.has(element) || !visible(element)) return;
    collectedElements.add(element);
    const rect = element.getBoundingClientRect();
    const role = roleFor(element);
    elements.push({
      tag: bounded(element.localName, 64),
      role,
      name: accessibleName(element),
      state: stateFor(element),
      attributes: attributesFor(element),
      selectorCandidates: candidatesFor(element),
      framePath: framePathFor(element.ownerDocument),
      shadowPath: shadowPathFor(element),
      boundingRect: { x: rect.x, y: rect.y, width: rect.width, height: rect.height },
      coarsePath: coarsePath(element),
      selectorAction: { actionHint: role === "textbox" ? "fill" : role === "button" || role === "link" ? "click" : "inspect" }
    });
  }

  function semanticNonInteractive(element) {
    if (element.matches(interactiveSelector)) return false;
    if (/^(h[1-6]|p|pre|blockquote|label|img|figure|figcaption|li|dt|dd|th|td|caption|iframe|frame|video|audio|canvas|svg|main|article|section)$/i.test(element.localName)) return true;
    if (element.localName.includes("-") || bounded(element.getAttribute("role"), 128) || bounded(element.getAttribute("aria-label"), MAX_NAME)) return true;
    if (stableToken(element.id) || stableAttributes.slice(7).some(name => stableToken(element.getAttribute(name)))) return true;
    return Array.from(element.childNodes).some(node => node.nodeType === 3 && visibleTextNode(node, element) && bounded(node.nodeValue, 256));
  }

  function collectText(root) {
    if (visibleText.join(" ").length >= MAX_TEXT) return;
    const documentValue = root.ownerDocument || root;
    const walker = documentValue.createTreeWalker(root, NodeFilter.SHOW_TEXT, {
      acceptNode(node) {
        const parent = node.parentElement;
        if (!parent || /^(script|style|noscript|input|textarea|select|option)$/i.test(parent.localName) || !visible(parent)) return NodeFilter.FILTER_REJECT;
        return bounded(node.nodeValue, 256) ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_REJECT;
      }
    });
    while (walker.nextNode() && visibleText.join(" ").length < MAX_TEXT) visibleText.push(bounded(walker.currentNode.nodeValue, 256));
  }

  function traverseRoot(root) {
    collectText(root);
    for (const element of root.querySelectorAll(interactiveSelector)) collectElement(element);
    for (const element of root.querySelectorAll("*")) {
      if (elements.length >= MAX_ELEMENTS) break;
      if (semanticNonInteractive(element)) collectElement(element);
    }
    for (const host of root.querySelectorAll("*")) {
      if (host.shadowRoot) traverseRoot(host.shadowRoot);
      else if (host.localName.includes("-")) unresolved.add("closed-or-inaccessible-shadow");
    }
    for (const frame of root.querySelectorAll("iframe,frame")) {
      try {
        if (frame.contentDocument) traverseRoot(frame.contentDocument);
        else unresolved.add("inaccessible-cross-origin-frame");
      } catch (_) {
        unresolved.add("inaccessible-cross-origin-frame");
      }
    }
  }

  traverseRoot(document);
  return {
    url: location.origin + location.pathname,
    title: bounded(document.title, 512),
    textSummary: bounded(visibleText.join(" "), MAX_TEXT),
    viewport: { width: innerWidth, height: innerHeight, deviceScaleFactor: devicePixelRatio || 1 },
    elements,
    unresolvedCapabilities: Array.from(unresolved).sort().slice(0, 64)
  };
})()

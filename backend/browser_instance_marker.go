package backend

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"trace-browser/backend/internal/logger"
)

type browserInstanceIdentity struct {
	ProfileId string
	Marker    string
	Index     int
	DebugPort int
}

func (a *App) browserInstanceIdentityLocked(profile *BrowserProfile) browserInstanceIdentity {
	if profile == nil {
		return browserInstanceIdentity{}
	}
	index := a.browserInstanceDisplayIndexLocked(profile.ProfileId)
	name := browserInstanceMarkerName(profile.ProfileName, profile.ProfileId)
	return browserInstanceIdentity{
		ProfileId: profile.ProfileId,
		Marker:    fmt.Sprintf("[Trace #%02d] %s", index, name),
		Index:     index,
		DebugPort: profile.DebugPort,
	}
}

func (a *App) browserInstanceIdentityForProfileID(profileId string) (browserInstanceIdentity, bool) {
	if a == nil || a.browserMgr == nil {
		return browserInstanceIdentity{}, false
	}
	profileId = strings.TrimSpace(profileId)
	if profileId == "" {
		return browserInstanceIdentity{}, false
	}
	a.browserMgr.Mutex.Lock()
	defer a.browserMgr.Mutex.Unlock()
	profile, ok := a.browserMgr.Profiles[profileId]
	if !ok || profile == nil {
		return browserInstanceIdentity{}, false
	}
	return a.browserInstanceIdentityLocked(profile), true
}

func (a *App) browserInstanceIdentityMap() map[string]browserInstanceIdentity {
	out := make(map[string]browserInstanceIdentity)
	if a == nil || a.browserMgr == nil {
		return out
	}
	runtimeIndexes := a.browserInstanceRuntimeMarkerIndexMap()
	a.browserMgr.Mutex.Lock()
	defer a.browserMgr.Mutex.Unlock()
	indexes := a.browserInstanceDisplayIndexMapLocked()
	for profileId, profile := range a.browserMgr.Profiles {
		if profile == nil {
			continue
		}
		index := runtimeIndexes[profileId]
		if index <= 0 {
			index = indexes[profileId]
		}
		if index <= 0 {
			index = 1
		}
		name := browserInstanceMarkerName(profile.ProfileName, profile.ProfileId)
		out[profileId] = browserInstanceIdentity{
			ProfileId: profile.ProfileId,
			Marker:    fmt.Sprintf("[Trace #%02d] %s", index, name),
			Index:     index,
			DebugPort: profile.DebugPort,
		}
	}
	return out
}

func (a *App) browserInstanceDisplayIndexLocked(profileId string) int {
	if index := a.browserInstanceRuntimeMarkerIndex(profileId); index > 0 {
		return index
	}
	indexes := a.browserInstanceDisplayIndexMapLocked()
	if index := indexes[profileId]; index > 0 {
		return index
	}
	return 1
}

func (a *App) browserInstanceRuntimeMarkerIndex(profileId string) int {
	if a == nil {
		return 0
	}
	profileId = strings.TrimSpace(profileId)
	if profileId == "" {
		return 0
	}
	a.instanceMarkerMu.Lock()
	defer a.instanceMarkerMu.Unlock()
	if a.instanceMarkers == nil {
		return 0
	}
	return a.instanceMarkers[profileId]
}

func (a *App) browserInstanceRuntimeMarkerIndexMap() map[string]int {
	out := make(map[string]int)
	if a == nil {
		return out
	}
	a.instanceMarkerMu.Lock()
	defer a.instanceMarkerMu.Unlock()
	for profileId, index := range a.instanceMarkers {
		profileId = strings.TrimSpace(profileId)
		if profileId != "" && index > 0 {
			out[profileId] = index
		}
	}
	return out
}

func (a *App) setBrowserInstanceRuntimeMarkerIndex(profileId string, index int) {
	if a == nil {
		return
	}
	profileId = strings.TrimSpace(profileId)
	a.instanceMarkerMu.Lock()
	defer a.instanceMarkerMu.Unlock()
	if profileId == "" || index <= 0 {
		if a.instanceMarkers != nil {
			delete(a.instanceMarkers, profileId)
		}
		return
	}
	if a.instanceMarkers == nil {
		a.instanceMarkers = make(map[string]int)
	}
	a.instanceMarkers[profileId] = index
}

func (a *App) clearBrowserInstanceRuntimeMarkerIndex(profileId string) {
	if a == nil {
		return
	}
	profileId = strings.TrimSpace(profileId)
	if profileId == "" {
		return
	}
	a.instanceMarkerMu.Lock()
	defer a.instanceMarkerMu.Unlock()
	if a.instanceMarkers != nil {
		delete(a.instanceMarkers, profileId)
	}
}

func (a *App) browserInstanceDisplayIndexMapLocked() map[string]int {
	out := make(map[string]int)
	if a == nil || a.browserMgr == nil || len(a.browserMgr.Profiles) == 0 {
		return out
	}
	type profileOrderItem struct {
		id        string
		name      string
		createdAt string
	}
	items := make([]profileOrderItem, 0, len(a.browserMgr.Profiles))
	for _, profile := range a.browserMgr.Profiles {
		if profile == nil || strings.TrimSpace(profile.ProfileId) == "" {
			continue
		}
		items = append(items, profileOrderItem{
			id:        profile.ProfileId,
			name:      strings.ToLower(strings.TrimSpace(profile.ProfileName)),
			createdAt: strings.TrimSpace(profile.CreatedAt),
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].name != items[j].name {
			return items[i].name < items[j].name
		}
		if items[i].createdAt != items[j].createdAt {
			return items[i].createdAt < items[j].createdAt
		}
		return items[i].id < items[j].id
	})
	for i, item := range items {
		out[item.id] = i + 1
	}
	return out
}

func browserInstanceMarkerName(profileName string, profileId string) string {
	name := strings.Join(strings.Fields(strings.TrimSpace(profileName)), " ")
	if name == "" {
		name = shortBrowserProfileID(profileId)
	}
	name = strings.ReplaceAll(name, "|", "/")
	runes := []rune(name)
	if len(runes) > 28 {
		name = string(runes[:28])
	}
	if strings.TrimSpace(name) == "" {
		return "Instance"
	}
	return name
}

func shortBrowserProfileID(profileId string) string {
	value := strings.TrimSpace(profileId)
	if value == "" {
		return "Instance"
	}
	if len(value) <= 8 {
		return value
	}
	return value[:8]
}

func (a *App) applyBrowserInstanceIdentityMarker(identity browserInstanceIdentity) {
	if strings.TrimSpace(identity.ProfileId) == "" || strings.TrimSpace(identity.Marker) == "" {
		return
	}

	log := logger.New("Browser")
	script := browserInstanceMarkerScript(identity.Marker)

	delays := []time.Duration{0, 700 * time.Millisecond, 2 * time.Second}
	titleApplied := identity.DebugPort <= 0
	var lastTitleErr error
	for _, delay := range delays {
		if delay > 0 {
			time.Sleep(delay)
		}
		if !titleApplied && identity.DebugPort > 0 {
			if err := applyBrowserInstanceTitleMarkerToPort(identity.DebugPort, script); err != nil {
				lastTitleErr = err
			} else {
				titleApplied = true
			}
		}
		if titleApplied {
			return
		}
	}

	if lastTitleErr != nil {
		log.Warn("实例窗口标题标识应用失败",
			logger.F("profile_id", identity.ProfileId),
			logger.F("debug_port", identity.DebugPort),
			logger.F("error", lastTitleErr.Error()),
		)
	}
}

func applyBrowserInstanceTitleMarkerToPort(debugPort int, script string) error {
	if debugPort <= 0 {
		return fmt.Errorf("debug port is required")
	}
	targets, err := pageWebSocketTargets(debugPort)
	if err != nil {
		return err
	}
	applied := 0
	var lastErr error
	for _, target := range targets {
		wsURL := strings.TrimSpace(target.WebSocketURL)
		if wsURL == "" {
			continue
		}
		_, _ = cdpCallWebSocket(wsURL, "Page.enable", nil)
		_, _ = cdpCallWebSocket(wsURL, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": script})
		if _, err := cdpCallWebSocket(wsURL, "Runtime.evaluate", map[string]any{
			"expression":   script,
			"awaitPromise": false,
		}); err != nil {
			lastErr = err
			continue
		}
		applied++
	}
	if applied == 0 {
		if lastErr != nil {
			return lastErr
		}
		return fmt.Errorf("未找到可标记的浏览器页面")
	}
	return nil
}

func browserInstanceMarkerScript(marker string) string {
	markerJSON, _ := json.Marshal(marker)
	return fmt.Sprintf(`(() => {
  const marker = %s;
  if (!marker) return;
  window.__traceBrowserInstanceMarker = marker;
  if (window.__traceBrowserInstanceMarkerInstalled) {
    if (typeof window.__traceBrowserApplyInstanceMarker === "function") {
      window.__traceBrowserApplyInstanceMarker();
    }
    return;
  }
  window.__traceBrowserInstanceMarkerInstalled = true;
  let applying = false;
  const markerPattern = /^\[Trace #\d{1,3}\]\s+[^|]{0,80}\s+\|\s*/;
  const cleanTitle = (value) => String(value || "").replace(markerPattern, "").trim();
  window.__traceBrowserApplyInstanceMarker = () => {
    if (applying || !document) return;
    const currentMarker = window.__traceBrowserInstanceMarker || marker;
    const prefix = currentMarker + " | ";
    const clean = cleanTitle(document.title);
    const next = prefix + (clean || "New Tab");
    if (document.title === next) return;
    applying = true;
    try {
      document.title = next;
    } finally {
      setTimeout(() => { applying = false; }, 0);
    }
  };
  const installObserver = () => {
    try {
      let title = document.querySelector("title");
      if (!title && document.head) {
        title = document.createElement("title");
        document.head.appendChild(title);
      }
      if (title) {
        const observer = new MutationObserver(() => {
          if (!applying) window.__traceBrowserApplyInstanceMarker();
        });
        observer.observe(title, { childList: true, subtree: true, characterData: true });
      }
    } catch (_) {}
  };
  installObserver();
  window.__traceBrowserApplyInstanceMarker();
  window.addEventListener("pageshow", window.__traceBrowserApplyInstanceMarker, true);
  setInterval(window.__traceBrowserApplyInstanceMarker, 1500);
})();`, string(markerJSON))
}

export const PROXY_GLOBAL_AUTO_REFRESH_KEY = 'browser:proxyPool:globalAutoRefreshEnabled:v1'
export const PROXY_GLOBAL_REFRESH_INTERVAL_KEY = 'browser:proxyPool:globalRefreshIntervalM:v1'
const PROXY_GLOBAL_REFRESH_CHANGED_EVENT = 'browser:proxyPool:globalRefreshConfigChanged'
export const DEFAULT_PROXY_REFRESH_INTERVAL_M = 60
export const MIN_PROXY_REFRESH_INTERVAL_M = 60
export const MAX_PROXY_REFRESH_INTERVAL_M = 24 * 60

function dispatchGlobalRefreshConfigChanged() {
  window.dispatchEvent(new Event(PROXY_GLOBAL_REFRESH_CHANGED_EVENT))
}

export function parseTimestampMs(value: string): number {
  const v = (value || '').trim()
  if (!v) return 0
  const t = Date.parse(v)
  return Number.isFinite(t) ? t : 0
}

export function normalizeRefreshIntervalM(value: number): number {
  if (!Number.isFinite(value)) return 0
  if (value <= 0) return 0
  if (value < MIN_PROXY_REFRESH_INTERVAL_M) return MIN_PROXY_REFRESH_INTERVAL_M
  if (value > MAX_PROXY_REFRESH_INTERVAL_M) return MAX_PROXY_REFRESH_INTERVAL_M
  return Math.round(value)
}

export function readGlobalRefreshConfig(): { enabled: boolean; intervalM: number } {
  try {
    const rawEnabled = localStorage.getItem(PROXY_GLOBAL_AUTO_REFRESH_KEY)
    const rawInterval = localStorage.getItem(PROXY_GLOBAL_REFRESH_INTERVAL_KEY)
    const enabled = rawEnabled === '1'
    const interval = normalizeRefreshIntervalM(Number(rawInterval || 0))
    return {
      enabled,
      intervalM: interval > 0 ? interval : DEFAULT_PROXY_REFRESH_INTERVAL_M,
    }
  } catch {
    return { enabled: false, intervalM: DEFAULT_PROXY_REFRESH_INTERVAL_M }
  }
}

export function writeGlobalRefreshConfig(enabled: boolean, intervalM: number) {
  try {
    localStorage.setItem(PROXY_GLOBAL_AUTO_REFRESH_KEY, enabled ? '1' : '0')
    localStorage.setItem(PROXY_GLOBAL_REFRESH_INTERVAL_KEY, String(intervalM))
    dispatchGlobalRefreshConfigChanged()
  } catch {
    // ignore write failures
  }
}

export function onGlobalRefreshConfigChanged(listener: () => void) {
  const handleStorage = (event: StorageEvent) => {
    if (event.key === PROXY_GLOBAL_AUTO_REFRESH_KEY || event.key === PROXY_GLOBAL_REFRESH_INTERVAL_KEY) {
      listener()
    }
  }
  window.addEventListener('storage', handleStorage)
  window.addEventListener(PROXY_GLOBAL_REFRESH_CHANGED_EVENT, listener)
  return () => {
    window.removeEventListener('storage', handleStorage)
    window.removeEventListener(PROXY_GLOBAL_REFRESH_CHANGED_EVENT, listener)
  }
}

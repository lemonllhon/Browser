export const APP_UPDATE_OPEN_PENDING_EVENT = 'trace:app-update:open-pending'

const DEFERRED_UPDATE_RELEASES_STORAGE_KEY = 'trace_app_update_deferred_releases'
const MAX_REMEMBERED_RELEASES = 20
const deferredUpdateReleaseFallback = new Set<string>()

export function appUpdateReleaseKey(version?: string, releaseUrl?: string) {
  return String(version || '').trim() || String(releaseUrl || '').trim() || 'unknown-release'
}

function loadDeferredUpdateReleases() {
  if (typeof window === 'undefined') return [] as string[]
  try {
    const parsed = JSON.parse(window.localStorage.getItem(DEFERRED_UPDATE_RELEASES_STORAGE_KEY) || '[]')
    const stored = Array.isArray(parsed) ? parsed.filter(item => typeof item === 'string' && item.trim()) : []
    return Array.from(new Set([...stored, ...deferredUpdateReleaseFallback]))
  } catch {
    return Array.from(deferredUpdateReleaseFallback)
  }
}

export function hasDeferredAppUpdate(releaseKey: string) {
  return loadDeferredUpdateReleases().includes(releaseKey)
}

export function rememberDeferredAppUpdate(releaseKey: string) {
  if (typeof window === 'undefined' || !releaseKey) return
  deferredUpdateReleaseFallback.add(releaseKey)
  const releases = loadDeferredUpdateReleases().filter(item => item !== releaseKey)
  releases.push(releaseKey)
  try {
    window.localStorage.setItem(
      DEFERRED_UPDATE_RELEASES_STORAGE_KEY,
      JSON.stringify(releases.slice(-MAX_REMEMBERED_RELEASES)),
    )
  } catch {
    // localStorage 不可用时仍允许本次关闭，不阻断更新流程。
  }
}

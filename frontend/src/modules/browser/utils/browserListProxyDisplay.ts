import type { BrowserProfile, BrowserProxy } from '../types'

export const getBrowserProfileEffectiveProxyId = (profile: BrowserProfile) => {
  if (profile.autoProxySwitchEnabled) {
    return profile.autoProxySwitchLastProxyId || ''
  }
  return profile.proxyId || ''
}

export const browserProfileHasProxyAssignment = (profile: BrowserProfile) => {
  if (profile.autoProxySwitchEnabled) return true
  return Boolean(profile.proxyId || profile.proxyConfig)
}

export const getBrowserProfileProxyDisplayName = (
  profile: BrowserProfile,
  proxies: BrowserProxy[],
) => {
  if (profile.autoProxySwitchEnabled) {
    const proxyId = getBrowserProfileEffectiveProxyId(profile)
    const proxy = proxies.find(item => item.proxyId === proxyId)
    const mode = profile.autoProxySwitchMode === 'manual' ? '手动' : '定时'
    const group = profile.autoProxySwitchGroupName || '全部'
    return `切换(${mode}/${group})：${proxy?.proxyName || proxyId || '待启动随机'}`
  }

  const proxyId = getBrowserProfileEffectiveProxyId(profile)
  const proxy = proxies.find(item => item.proxyId === proxyId)
  return proxy ? proxy.proxyName : proxyId || profile.proxyConfig || '-'
}

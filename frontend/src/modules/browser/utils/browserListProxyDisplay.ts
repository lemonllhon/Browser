import type { BrowserProfile, BrowserProxy, BrowserProxyRoute } from '../types'

export const getBrowserProfileEffectiveProxyId = (profile: BrowserProfile) => {
  if (profile.autoProxySwitchEnabled) {
    return profile.autoProxySwitchLastProxyId || ''
  }
  return profile.proxyId || ''
}

export const browserProfileHasProxyAssignment = (profile: BrowserProfile) => {
  if (profile.proxyRouteId) return true
  if (profile.autoProxySwitchEnabled) return true
  const config = profile.proxyConfig?.trim().toLowerCase()
  return Boolean(profile.proxyId || (config && config !== 'direct://'))
}

export const getBrowserProfileProxyDisplayName = (
  profile: BrowserProfile,
  proxies: BrowserProxy[],
  proxyRoutes: BrowserProxyRoute[] = [],
) => {
  if (profile.proxyRouteId) {
    const route = proxyRoutes.find(item => item.routeId === profile.proxyRouteId)
    return `${route?.mode === 'chain' ? '前置链式' : route?.mode === 'hybrid' ? '混合模式' : '路由分流'}: ${route?.routeName || '代理路由'}`
  }
  if (profile.autoProxySwitchEnabled) {
    const proxyId = getBrowserProfileEffectiveProxyId(profile)
    const proxy = proxies.find(item => item.proxyId === proxyId)
    const mode = profile.autoProxySwitchMode === 'manual' ? '手动' : '定时'
    const group = profile.autoProxySwitchGroupName || '全部'
    return `切换(${mode}/${group})：${proxy?.proxyName || proxyId || '待启动随机'}`
  }

  const proxyId = getBrowserProfileEffectiveProxyId(profile)
  const proxy = proxies.find(item => item.proxyId === proxyId)
  if (proxy) return proxy.proxyName
  if (proxyId) return proxyId
  return browserProfileHasProxyAssignment(profile) ? profile.proxyConfig : '-'
}

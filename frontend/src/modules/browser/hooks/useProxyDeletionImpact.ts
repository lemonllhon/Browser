import { useEffect, useState } from 'react'
import { fetchBrowserProfiles, fetchBrowserProxyRoutes } from '../api'

// Read dependencies when a deletion dialog opens, rather than relying on the
// instance list having been visited earlier in the session.
export function useProxyDeletionImpact(proxyIDsJSON: string, routeID = ''): string {
  const [impact, setImpact] = useState('')
  useEffect(() => {
    if (!proxyIDsJSON && !routeID) { setImpact(''); return }
    let active = true
    setImpact('正在读取关联实例…')
    const ids = new Set<string>(proxyIDsJSON ? JSON.parse(proxyIDsJSON) as string[] : [])
    Promise.all([fetchBrowserProfiles(), ids.size ? fetchBrowserProxyRoutes() : Promise.resolve([])])
      .then(([profiles, routes]) => {
        if (!active) return
        const routeIDs = new Set(routeID ? [routeID] : [])
        for (const route of routes) {
          const references = [route.defaultProxyId, route.chain?.finalProxyId, ...(route.chain?.frontProxyIds || []),
            ...route.rules.flatMap(rule => [rule.proxyId, ...(rule.proxyIds || [])])]
          if (references.some(id => id && ids.has(id))) routeIDs.add(route.routeId)
        }
        const affected = profiles.filter(profile => ids.has(profile.proxyId) || ids.has(profile.autoProxySwitchLastProxyId || '') || routeIDs.has(profile.proxyRouteId || ''))
        const names = affected.slice(0, 5).map(profile => profile.profileName || profile.profileId).join('、')
        setImpact(`直接关联的实例：${affected.length} 个${names ? `（${names}${affected.length > 5 ? '…' : ''}）` : ''}。`)
      })
      .catch(() => { if (active) setImpact('无法读取关联实例，请检查实例的节点和路由绑定。') })
    return () => { active = false }
  }, [proxyIDsJSON, routeID])
  return impact
}

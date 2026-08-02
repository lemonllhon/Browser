import type { BrowserProxyRoute, BrowserProxyRouteRule } from '../types'

export const PROXY_ROUTE_TRANSFER_FORMAT = 'trace-browser-proxy-routes'
export const PROXY_ROUTE_TRANSFER_VERSION = 1

export interface ProxyRouteImportMergeResult {
  routes: BrowserProxyRoute[]
  added: number
  replaced: number
}

type UnknownRecord = Record<string, unknown>

function isRecord(value: unknown): value is UnknownRecord {
  return !!value && typeof value === 'object' && !Array.isArray(value)
}

function valueFor(record: UnknownRecord, ...keys: string[]): unknown {
  for (const key of keys) {
    if (Object.prototype.hasOwnProperty.call(record, key)) return record[key]
  }
  return undefined
}

function textFor(record: UnknownRecord, ...keys: string[]): string {
  const value = valueFor(record, ...keys)
  return typeof value === 'string' ? value.trim() : ''
}

function boolFor(record: UnknownRecord, fallback: boolean, ...keys: string[]): boolean {
  const value = valueFor(record, ...keys)
  if (typeof value === 'boolean') return value
  if (value === 0 || value === '0' || value === 'false') return false
  if (value === 1 || value === '1' || value === 'true') return true
  return fallback
}

function newTransferID(prefix: 'route' | 'rule'): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `${prefix}-${Date.now()}-${Math.random().toString(16).slice(2)}`
}

function normalizeTargetType(value: string, label: string): BrowserProxyRoute['defaultTargetType'] {
  const normalized = value.trim().toLowerCase()
  if (normalized === 'proxy_id' || normalized === 'country' || normalized === 'direct') return normalized
  throw new Error(`${label}的目标类型无效：${value || '空'}`)
}

function stringList(value: unknown): string[] {
  if (!Array.isArray(value)) return []
  return Array.from(new Set(value
    .filter((item): item is string => typeof item === 'string')
    .map(item => item.trim())
    .filter(Boolean)))
}

function normalizeImportedRule(value: unknown, routeIndex: number, ruleIndex: number): BrowserProxyRouteRule {
  if (!isRecord(value)) throw new Error(`第 ${routeIndex + 1} 条路由的第 ${ruleIndex + 1} 条规则格式无效`)
  const label = `第 ${routeIndex + 1} 条路由的第 ${ruleIndex + 1} 条规则`
  const pattern = textFor(value, 'pattern')
  if (!pattern) throw new Error(`${label}缺少域名模式`)
  const targetType = normalizeTargetType(textFor(value, 'targetType', 'target_type'), label)
  const proxyId = textFor(value, 'proxyId', 'proxy_id')
  const proxyIds = stringList(valueFor(value, 'proxyIds', 'proxy_ids'))
  if (proxyIds.length === 0 && proxyId) proxyIds.push(proxyId)
  const country = textFor(value, 'country')
  const fallbackCountry = textFor(value, 'fallbackCountry', 'fallback_country')
  if (targetType === 'proxy_id' && proxyIds.length === 0) throw new Error(`${label}没有指定代理节点`)
  if (targetType === 'country' && !country) throw new Error(`${label}没有指定国家/地区`)
  return {
    ruleId: textFor(value, 'ruleId', 'rule_id') || newTransferID('rule'),
    pattern,
    targetType,
    proxyId: targetType === 'proxy_id' ? proxyIds[0] : '',
    proxyIds: targetType === 'proxy_id' ? proxyIds : [],
    country: targetType === 'country' ? country : '',
    fallbackCountry: targetType === 'proxy_id' ? fallbackCountry : '',
    enabled: boolFor(value, true, 'enabled'),
  }
}

function normalizeImportedRoute(value: unknown, index: number): BrowserProxyRoute {
  if (!isRecord(value)) throw new Error(`第 ${index + 1} 条代理路由格式无效`)
  const routeName = textFor(value, 'routeName', 'route_name')
  if (!routeName) throw new Error(`第 ${index + 1} 条代理路由缺少路由名称`)
  const defaultTargetType = normalizeTargetType(textFor(value, 'defaultTargetType', 'default_target_type'), `第 ${index + 1} 条代理路由`)
  const defaultProxyId = textFor(value, 'defaultProxyId', 'default_proxy_id')
  const defaultCountry = textFor(value, 'defaultCountry', 'default_country')
  if (defaultTargetType === 'proxy_id' && !defaultProxyId) throw new Error(`第 ${index + 1} 条代理路由的默认策略没有指定代理节点`)
  if (defaultTargetType === 'country' && !defaultCountry) throw new Error(`第 ${index + 1} 条代理路由的默认策略没有指定国家/地区`)
  const rawRules = valueFor(value, 'rules')
  if (rawRules !== undefined && !Array.isArray(rawRules)) throw new Error(`第 ${index + 1} 条代理路由的网站规则格式无效`)
  const rules = (Array.isArray(rawRules) ? rawRules : []).map((rule, ruleIndex) => normalizeImportedRule(rule, index, ruleIndex))
  return {
    routeId: textFor(value, 'routeId', 'route_id') || newTransferID('route'),
    routeName,
    enabled: boolFor(value, true, 'enabled'),
    defaultTargetType,
    defaultProxyId: defaultTargetType === 'proxy_id' ? defaultProxyId : '',
    defaultCountry: defaultTargetType === 'country' ? defaultCountry : '',
    defaultFallbackCountry: defaultTargetType === 'proxy_id' ? textFor(value, 'defaultFallbackCountry', 'default_fallback_country') : '',
    rules,
    createdAt: textFor(value, 'createdAt', 'created_at') || undefined,
    updatedAt: textFor(value, 'updatedAt', 'updated_at') || undefined,
  }
}

function extractRouteArray(value: unknown): unknown[] {
  if (Array.isArray(value)) return value
  if (!isRecord(value)) throw new Error('导入文件必须是代理路由 JSON')
  const format = textFor(value, 'format')
  if (format && format !== PROXY_ROUTE_TRANSFER_FORMAT) throw new Error(`不支持的导入文件格式：${format}`)
  const versionValue = valueFor(value, 'version')
  if (typeof versionValue === 'number' && versionValue > PROXY_ROUTE_TRANSFER_VERSION) {
    throw new Error(`导入文件版本 ${versionValue} 高于当前支持的版本 ${PROXY_ROUTE_TRANSFER_VERSION}`)
  }
  const directRoutes = valueFor(value, 'routes', 'proxyRoutes', 'proxy_routes')
  if (Array.isArray(directRoutes)) return directRoutes
  const browser = valueFor(value, 'browser')
  if (isRecord(browser)) {
    const browserRoutes = valueFor(browser, 'proxyRoutes', 'proxy_routes')
    if (Array.isArray(browserRoutes)) return browserRoutes
  }
  throw new Error('导入文件中没有 routes 代理路由数组')
}

export function parseProxyRouteImport(content: string): BrowserProxyRoute[] {
  let parsed: unknown
  try {
    parsed = JSON.parse(content)
  } catch {
    throw new Error('导入文件不是有效 JSON')
  }
  const routes = extractRouteArray(parsed).map(normalizeImportedRoute)
  if (routes.length === 0) throw new Error('导入文件中没有可用的代理路由')
  const seen = new Set<string>()
  routes.forEach(route => {
    const key = route.routeId.trim().toLowerCase()
    if (seen.has(key)) throw new Error(`导入文件存在重复代理路由 ID：${route.routeId}`)
    seen.add(key)
  })
  return routes
}

export function mergeProxyRouteImport(existing: BrowserProxyRoute[], imported: BrowserProxyRoute[]): ProxyRouteImportMergeResult {
  const routes: BrowserProxyRoute[] = existing.map(route => ({ ...route, rules: route.rules.map(rule => ({ ...rule, proxyIds: [...(rule.proxyIds || [])] })) }))
  const indexes = new Map(routes.map((route, index) => [route.routeId.trim().toLowerCase(), index]))
  let added = 0
  let replaced = 0
  imported.forEach(route => {
    const key = route.routeId.trim().toLowerCase()
    const existingIndex = indexes.get(key)
    if (existingIndex === undefined) {
      indexes.set(key, routes.length)
      routes.push(route)
      added += 1
    } else {
      routes[existingIndex] = route
      replaced += 1
    }
  })
  return { routes, added, replaced }
}

export function collectMissingProxyRouteIDs(routes: BrowserProxyRoute[], availableProxyIDs: Set<string>): string[] {
  const available = new Set(Array.from(availableProxyIDs, id => id.trim().toLowerCase()))
  const missing = new Set<string>()
  routes.forEach(route => {
    if (route.defaultTargetType === 'proxy_id' && route.defaultProxyId && !available.has(route.defaultProxyId.trim().toLowerCase())) {
      missing.add(route.defaultProxyId)
    }
    route.rules.forEach(rule => {
      if (rule.targetType !== 'proxy_id') return
      const ids = rule.proxyIds?.length ? rule.proxyIds : rule.proxyId ? [rule.proxyId] : []
      ids.forEach(id => {
        if (!available.has(id.trim().toLowerCase())) missing.add(id)
      })
    })
  })
  return Array.from(missing).sort((left, right) => left.localeCompare(right))
}

export function serializeProxyRoutes(routes: BrowserProxyRoute[]): string {
  return JSON.stringify({
    format: PROXY_ROUTE_TRANSFER_FORMAT,
    version: PROXY_ROUTE_TRANSFER_VERSION,
    exportedAt: new Date().toISOString(),
    routes,
  }, null, 2)
}

export function proxyRouteExportFilename(now = new Date()): string {
  const stamp = [
    now.getFullYear(),
    String(now.getMonth() + 1).padStart(2, '0'),
    String(now.getDate()).padStart(2, '0'),
    '-',
    String(now.getHours()).padStart(2, '0'),
    String(now.getMinutes()).padStart(2, '0'),
    String(now.getSeconds()).padStart(2, '0'),
  ].join('')
  return `trace-browser-proxy-routes-${stamp}.json`
}

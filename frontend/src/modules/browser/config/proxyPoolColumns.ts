export type ProxyPoolColumnOption = {
  key: string
  label: string
  locked?: boolean
}

export const PROXY_COLUMNS_STORAGE_KEY = 'browser:proxyPoolColumns:v2'
export const PROXY_SOURCE_COLUMNS_STORAGE_KEY = 'browser:proxyPoolSourceColumns:v1'
export const PROXY_ROUTE_COLUMNS_STORAGE_KEY = 'browser:proxyPoolRouteColumns:v1'
export const DEFAULT_PROXY_COLUMN_KEYS = ['checkbox', 'proxyName', 'type', 'server', 'port', 'latency', 'probePath', 'ipHealth', 'actions']
export const DEFAULT_PROXY_SOURCE_COLUMN_KEYS = ['sourceUrl', 'proxyCount', 'sourceGroupName', 'sourceNamePrefix', 'sourceFilterJson', 'probePath', 'fetchPath', 'sourceRefreshIntervalM', 'sourceLastRefreshAt', 'actions']
export const DEFAULT_PROXY_ROUTE_COLUMN_KEYS = ['routeName', 'enabled', 'rules', 'defaultTargetType', 'health', 'actions']

export const PROXY_COLUMN_OPTIONS: ProxyPoolColumnOption[] = [
  { key: 'checkbox', label: '选择', locked: true },
  { key: 'proxyName', label: '代理名称' },
  { key: 'groupName', label: '分组' },
  { key: 'source', label: '来源' },
  { key: 'type', label: '类型' },
  { key: 'server', label: '服务器' },
  { key: 'port', label: '端口' },
  { key: 'latency', label: '延迟' },
  { key: 'probePath', label: '检测路径' },
  { key: 'ipHealth', label: 'IP健康' },
  { key: 'actions', label: '操作', locked: true },
]

export const PROXY_SOURCE_COLUMN_OPTIONS: ProxyPoolColumnOption[] = [
  { key: 'sourceUrl', label: '订阅' },
  { key: 'proxyCount', label: '节点数' },
  { key: 'sourceGroupName', label: '分组' },
  { key: 'sourceNamePrefix', label: '名称前缀' },
  { key: 'sourceFilterJson', label: '刷新筛选' },
  { key: 'probePath', label: '检测路径' },
  { key: 'fetchPath', label: 'URL 拉取路径' },
  { key: 'sourceRefreshIntervalM', label: '刷新策略' },
  { key: 'sourceLastRefreshAt', label: '最近刷新' },
  { key: 'actions', label: '操作', locked: true },
]

export const PROXY_ROUTE_COLUMN_OPTIONS: ProxyPoolColumnOption[] = [
  { key: 'routeName', label: '路由名称' },
  { key: 'enabled', label: '状态' },
  { key: 'rules', label: '域名规则 / 作用范围' },
  { key: 'defaultTargetType', label: '策略 / 链路' },
  { key: 'health', label: '健康状态' },
  { key: 'actions', label: '操作', locked: true },
]

export function getLockedProxyColumnKeys(options: ProxyPoolColumnOption[] = PROXY_COLUMN_OPTIONS) {
  return options.filter(item => item.locked).map(item => item.key)
}

export function normalizeProxyColumnKeys(
  keys: string[],
  options: ProxyPoolColumnOption[] = PROXY_COLUMN_OPTIONS,
  defaults: string[] = DEFAULT_PROXY_COLUMN_KEYS,
) {
  const allowed = new Set(options.map(item => item.key))
  const valid = keys.filter((key): key is string => typeof key === 'string' && allowed.has(key))
  if (valid.length === 0) {
    return defaults
  }
  return Array.from(new Set([...getLockedProxyColumnKeys(options), ...valid]))
}

function readStoredColumnKeys(storageKey: string, options: ProxyPoolColumnOption[], defaults: string[]) {
  try {
    const parsed = JSON.parse(localStorage.getItem(storageKey) || '[]')
    if (Array.isArray(parsed)) {
      return normalizeProxyColumnKeys(parsed, options, defaults)
    }
  } catch { /* ignore */ }
  return defaults
}

function writeStoredColumnKeys(storageKey: string, keys: string[], options: ProxyPoolColumnOption[], defaults: string[]) {
  localStorage.setItem(storageKey, JSON.stringify(normalizeProxyColumnKeys(keys, options, defaults)))
}

export function readStoredProxyColumnKeys() {
  return readStoredColumnKeys(PROXY_COLUMNS_STORAGE_KEY, PROXY_COLUMN_OPTIONS, DEFAULT_PROXY_COLUMN_KEYS)
}

export function writeStoredProxyColumnKeys(keys: string[]) {
  writeStoredColumnKeys(PROXY_COLUMNS_STORAGE_KEY, keys, PROXY_COLUMN_OPTIONS, DEFAULT_PROXY_COLUMN_KEYS)
}

export function readStoredProxySourceColumnKeys() {
  return readStoredColumnKeys(PROXY_SOURCE_COLUMNS_STORAGE_KEY, PROXY_SOURCE_COLUMN_OPTIONS, DEFAULT_PROXY_SOURCE_COLUMN_KEYS)
}

export function writeStoredProxySourceColumnKeys(keys: string[]) {
  writeStoredColumnKeys(PROXY_SOURCE_COLUMNS_STORAGE_KEY, keys, PROXY_SOURCE_COLUMN_OPTIONS, DEFAULT_PROXY_SOURCE_COLUMN_KEYS)
}

export function readStoredProxyRouteColumnKeys() {
  return readStoredColumnKeys(PROXY_ROUTE_COLUMNS_STORAGE_KEY, PROXY_ROUTE_COLUMN_OPTIONS, DEFAULT_PROXY_ROUTE_COLUMN_KEYS)
}

export function writeStoredProxyRouteColumnKeys(keys: string[]) {
  writeStoredColumnKeys(PROXY_ROUTE_COLUMNS_STORAGE_KEY, keys, PROXY_ROUTE_COLUMN_OPTIONS, DEFAULT_PROXY_ROUTE_COLUMN_KEYS)
}

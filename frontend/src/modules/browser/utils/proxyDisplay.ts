import yaml from 'js-yaml'
import { isProtoJSONObject } from '../../../shared/ipc/json'
import type { BrowserProxy, ProxyIPHealthResult } from '../types'
import type { ClashProxy } from './clashProxyImport'
import type { ImportCandidate } from './directProxyImport'

export const BUILTIN_PROXY_IDS = new Set(['__direct__', '__local__'])

const BUILTIN_PROXIES: BrowserProxy[] = [
  { proxyId: '__direct__', proxyName: '直连（不走代理）', proxyConfig: 'direct://' },
  { proxyId: '__local__', proxyName: '应用代理', proxyConfig: 'http://127.0.0.1:7890' },
]

export function resolveProxyIPHealth(proxy: Pick<BrowserProxy, 'lastIPHealthJson'>, fallback?: ProxyIPHealthResult | null): ProxyIPHealthResult | null {
  // When a fresh probe is supplied, it must win even when it failed. Falling
  // back to the persisted successful result here makes a dead node look like
  // it still belongs to the old country in the route editor.
  if (fallback !== undefined && fallback !== null) return fallback
  const raw = proxy.lastIPHealthJson?.trim()
  if (!raw) return null
  try {
    const parsed = JSON.parse(raw) as ProxyIPHealthResult
    return parsed && typeof parsed === 'object' ? parsed : null
  } catch {
    return null
  }
}

export function parseProxyIPHealth(proxy: Pick<BrowserProxy, 'lastIPHealthJson'>, fallback?: ProxyIPHealthResult | null): ProxyIPHealthResult | null {
  const result = resolveProxyIPHealth(proxy, fallback)
  return result?.ok ? result : null
}

export function hasSuccessfulProxyHealth(proxy: Pick<BrowserProxy, 'lastIPHealthJson'>): boolean {
	const result = resolveProxyIPHealth(proxy)
	return result?.ok === true
}

export function proxyHealthLocationLabel(result: ProxyIPHealthResult | null | undefined): string {
  if (!result?.ok) return ''
  return [result.country, result.region, result.city]
    .map(value => String(value || '').trim())
    .filter(Boolean)
    .join(' / ')
}

export function proxyHealthIPTypeLabel(result: ProxyIPHealthResult): string {
	if (proxyHealthHasIPPureRisk(result)) {
		if (result.isBroadcast) return '广播'
		return result.isResidential ? '住宅' : '机房'
	}
	const ipapi = proxyHealthProviderData(result, 'ipapiis')
	if (ipapi && typeof ipapi.is_datacenter === 'boolean') {
		return ipapi.is_datacenter ? '机房' : '非机房'
	}
	return '类型待补'
}

function proxyHealthProviderData(result: ProxyIPHealthResult, providerName: string) {
	const supplement = result.rawData?.riskSupplement
	if (!isProtoJSONObject(supplement) || !isProtoJSONObject(supplement.providers)) return null
	const provider = supplement.providers[providerName]
	if (!isProtoJSONObject(provider) || provider.status !== 'passed' || !isProtoJSONObject(provider.data)) return null
	return provider.data
}

export function proxyHealthHasIPPureRisk(result: ProxyIPHealthResult): boolean {
	const supplement = result.rawData?.riskSupplement
	if (isProtoJSONObject(supplement)) {
		const providers = supplement.providers
		if (isProtoJSONObject(providers)) {
			const ippure = providers.ippure
			return isProtoJSONObject(ippure) && ippure.status === 'passed'
		}
	}
	return result.source.toLowerCase().includes('ippure')
}

export function proxyHealthRiskScoreLabel(result: ProxyIPHealthResult): string {
	if (!proxyHealthHasIPPureRisk(result)) return '待评分'
	return String(result.fraudScore)
}

export function proxyHealthRiskStatusLabel(result: ProxyIPHealthResult): string {
	if (result.rawData?.transportSecurity === 'http-fallback') return 'HTTP回退'
	const supplement = result.rawData?.riskSupplement
	if (!isProtoJSONObject(supplement) || !isProtoJSONObject(supplement.summary)) {
		return proxyHealthHasIPPureRisk(result) ? 'IPPure' : '补充排队中'
	}
	const summary = supplement.summary
	if (summary.typeStatus === 'disputed') return '类型分歧'
	if (summary.riskScoreStatus === 'provider_specific') return '评分各源独立'
	if (result.rawData?.riskSupplementStatus === 'partial') return '部分补充'
	if (result.rawData?.riskSupplementStatus === 'failed') return '补充待重试'
	if (result.rawData?.riskSupplementStatus === 'passed') return '补充完成'
	if (summary.riskScoreStatus === 'not_comparable') return '待评分'
	return proxyHealthHasIPPureRisk(result) ? 'IPPure' : '部分补充'
}

export function proxyHealthCountryCode(result: ProxyIPHealthResult): string {
  const keys = ['countryCode', 'country_code', 'countryCode2', 'country_code2', 'countryIsoCode', 'country_iso_code']
  for (const key of keys) {
    const value = result.rawData?.[key]
    if (typeof value === 'string' || typeof value === 'number') {
      const normalized = String(value).trim()
      if (normalized) return normalized.toUpperCase()
    }
  }
  return ''
}

export function formatProxyNodeLabel(proxy: BrowserProxy, health?: ProxyIPHealthResult | null): string {
  const name = proxy.proxyName?.trim() || proxy.proxyId
  if (proxy.proxyConfig.trim().toLowerCase() === 'direct://') {
    return `${name} · 本地 IP`
  }
  const result = parseProxyIPHealth(proxy, health)
  const location = proxyHealthLocationLabel(result) || '地区未检测'
  return `${name} · ${location}`
}

export function formatProxyNodeTooltip(proxy: BrowserProxy, health?: ProxyIPHealthResult | null): string {
  const name = proxy.proxyName?.trim() || proxy.proxyId
  if (proxy.proxyConfig.trim().toLowerCase() === 'direct://') {
    return `${name} · 本地 IP`
  }
  const result = parseProxyIPHealth(proxy, health)
  const location = proxyHealthLocationLabel(result) || '地区未检测'
  const ip = result?.ip?.trim() || 'IP 未检测'
  return `${name} · ${location} · ${ip}\n${formatProxyAvailabilityTooltip(proxy)}`
}

export interface ProxyDisplayInfo {
  proxyId: string
  proxyName: string
  proxyConfig: string
  groupName: string
  sourceId: string
  sourceUrl: string
  sourceFilterJson: string
  sourceAutoRefresh: boolean
  sourceRefreshIntervalM: number
  sourceLastRefreshAt: string
  probePolicyJson?: string
  lastProbeMetaJson?: string
  allowAutoProbeFront?: boolean
  type: string
  server: string
  port: number
  latencyMs?: number
}

export function isBuiltinProxy(proxy: Pick<BrowserProxy, 'proxyId' | 'proxyConfig'>): boolean {
  return BUILTIN_PROXY_IDS.has(proxy.proxyId) || proxy.proxyConfig.trim() === 'direct://'
}

export function ensureBuiltinProxies(proxies: BrowserProxy[]): BrowserProxy[] {
  const result = [...proxies]
  for (const builtin of BUILTIN_PROXIES) {
    const existingIndex = result.findIndex(p => p.proxyId === builtin.proxyId)
    if (existingIndex >= 0) {
      if (builtin.proxyId === '__local__' && result[existingIndex].proxyName.trim() === '本地代理') {
        result[existingIndex] = { ...result[existingIndex], proxyName: builtin.proxyName }
      }
    } else {
      result.unshift(builtin)
    }
  }
  return result
}

export function parseProxyInfo(proxyConfig: string): { type: string; server: string; port: number } {
  const cfg = proxyConfig.trim()
  if (cfg === 'direct://') return { type: 'direct', server: '-', port: 0 }
  const urlMatch = cfg.match(/^([a-zA-Z0-9+\-]+):\/\//)
  if (urlMatch) {
    const scheme = urlMatch[1].toLowerCase()
    try {
      const u = new URL(cfg)
      return { type: scheme, server: u.hostname, port: parseInt(u.port) || 0 }
    } catch {
      return { type: scheme, server: '-', port: 0 }
    }
  }
  try {
    const parsed = yaml.load(cfg) as ClashProxy[] | ClashProxy
    const proxy = Array.isArray(parsed) ? parsed[0] : parsed
    return { type: proxy?.type || '-', server: proxy?.server || '-', port: proxy?.port || 0 }
  } catch {
    return { type: '-', server: '-', port: 0 }
  }
}

export function toDisplayList(proxies: BrowserProxy[]): ProxyDisplayInfo[] {
  return proxies.map(p => {
    const info = parseProxyInfo(p.proxyConfig)
    return {
      proxyId: p.proxyId,
      proxyName: p.proxyName,
      proxyConfig: p.proxyConfig,
      groupName: p.groupName || '',
      sourceId: p.sourceId || '',
      sourceUrl: p.sourceUrl || '',
      sourceFilterJson: p.sourceFilterJson || '',
      sourceAutoRefresh: !!p.sourceAutoRefresh,
      sourceRefreshIntervalM: Math.max(0, Number(p.sourceRefreshIntervalM || 0)),
      sourceLastRefreshAt: p.sourceLastRefreshAt || '',
      probePolicyJson: p.probePolicyJson || '{"mode":"inherit"}',
      lastProbeMetaJson: p.lastProbeMetaJson || '',
      allowAutoProbeFront: p.allowAutoProbeFront !== false,
      ...info,
    }
  })
}

export function buildImportPreview(candidates: ImportCandidate[], groupName: string): ProxyDisplayInfo[] {
  return candidates.map((candidate, index) => {
    const info = parseProxyInfo(candidate.proxyConfig)
    return {
      proxyId: `preview-${index}`,
      proxyName: candidate.proxyName,
      proxyConfig: candidate.proxyConfig,
      groupName,
      sourceId: '',
      sourceUrl: '',
      sourceFilterJson: '',
      sourceAutoRefresh: false,
      sourceRefreshIntervalM: 0,
      sourceLastRefreshAt: '',
      probePolicyJson: '{"mode":"direct"}',
      lastProbeMetaJson: '',
      allowAutoProbeFront: true,
      type: info.type || '-',
      server: info.server || '-',
      port: info.port || 0,
    }
  })
}

// Configured nodes remain selectable before periodic maintenance finishes.
export function isProxyLaunchSelectable(proxy: Pick<BrowserProxy, 'proxyId' | 'proxyConfig'>): boolean {
  return !!proxy.proxyId?.trim() && !!proxy.proxyConfig?.trim()
}
export function formatProxyAvailabilityLabel(proxy: Pick<BrowserProxy, 'launchStatus'>): string {
  switch (proxy.launchStatus) {
    case 'ready': return '近期可用'
    case 'history': return '历史可用，启动时复验'
    case 'cooldown': return '近期连接失败，稍后可重试'
    default: return '启动时快速验证'
  }
}
export function formatProxyLaunchLabel(proxy: BrowserProxy): string {
  if (BUILTIN_PROXY_IDS.has(proxy.proxyId)) return formatProxyNodeLabel(proxy)
  return `${formatProxyNodeLabel(proxy)} · ${formatProxyAvailabilityLabel(proxy)}`
}

export function formatProxyAvailabilityTooltip(proxy: Pick<BrowserProxy, 'launchStatus' | 'launchCheckedAt'>): string {
  const time = proxy.launchCheckedAt ? new Date(proxy.launchCheckedAt) : null
  const checked = time && Number.isFinite(time.getTime()) ? `；最近确认：${time.toLocaleString('zh-CN')}` : ''
  return `直接使用节点：${formatProxyAvailabilityLabel(proxy)}${checked}。IP 与地区信息由健康检测更新。`
}

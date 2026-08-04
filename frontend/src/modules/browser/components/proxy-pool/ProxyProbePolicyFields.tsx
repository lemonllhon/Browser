import { useMemo } from 'react'
import { FormItem } from '../../../../shared/components'
import type { BrowserProxy, BrowserProxyProbePolicy, ProxyIPHealthResult } from '../../types'
import { proxyHealthCountryCode, resolveProxyIPHealth } from '../../utils/proxyDisplay'
import { ProxyMultiSelect, ProxySelect } from '../BrowserThemeControls'
import type { ProxySelectOption } from '../BrowserThemeControls'

interface ProxyProbePolicyFieldsProps {
  label?: string
  policy: BrowserProxyProbePolicy
  candidates: BrowserProxy[]
  ipHealthResults?: Record<string, ProxyIPHealthResult>
  allowInherit?: boolean
  onChange: (policy: BrowserProxyProbePolicy) => void
}

type HealthyLocationOption = {
  value: string
  label: string
  kind: 'country' | 'region'
  healthyCount: number
}

function addHealthyLocationOption(
  options: Map<string, HealthyLocationOption>,
  value: string,
  label: string,
  kind: HealthyLocationOption['kind'],
) {
  const normalized = value.trim()
  if (!normalized) return
  const key = normalized.toLocaleLowerCase()
  const existing = options.get(key)
  if (existing) {
    existing.healthyCount += 1
    return
  }
  options.set(key, { value: normalized, label: label.trim() || normalized, kind, healthyCount: 1 })
}

export function normalizeProbePolicyForUI(policy?: Partial<BrowserProxyProbePolicy>, fallback: 'inherit' | 'direct' = 'direct'): BrowserProxyProbePolicy {
  return {
    mode: policy?.mode === 'inherit' || policy?.mode === 'direct' || policy?.mode === 'chain' ? policy.mode : fallback,
    frontTargetType: policy?.frontTargetType === 'proxy_id' || policy?.frontTargetType === 'country' ? policy.frontTargetType : 'auto',
    frontProxyIds: Array.isArray(policy?.frontProxyIds) ? policy.frontProxyIds.filter(Boolean) : [],
    frontCountry: policy?.frontCountry || '',
    allowAutoFallback: true,
    autoPoolScope: policy?.autoPoolScope === 'group' ? 'group' : 'all_healthy',
  }
}

export function parseProbePolicyForUI(raw: string | undefined, fallback: 'inherit' | 'direct' = 'direct') {
  try {
    return normalizeProbePolicyForUI(JSON.parse(raw || '{}'), fallback)
  } catch {
    return normalizeProbePolicyForUI(undefined, fallback)
  }
}

export function ProxyProbePolicyFields({
  label = '节点检测方式',
  policy,
  candidates,
  ipHealthResults = {},
  allowInherit = false,
  onChange,
}: ProxyProbePolicyFieldsProps) {
  const chain = policy.mode === 'chain'
  const healthyLocationOptions = useMemo(() => {
    const options = new Map<string, HealthyLocationOption>()
    candidates.forEach(candidate => {
      if (candidate.proxyConfig.trim().toLowerCase() === 'direct://' || candidate.allowAutoProbeFront === false) return
      const latestResult = Object.prototype.hasOwnProperty.call(ipHealthResults, candidate.proxyId)
        ? ipHealthResults[candidate.proxyId]
        : undefined
      const health = resolveProxyIPHealth(candidate, latestResult)
      if (!health?.ok) return
      const countryCode = proxyHealthCountryCode(health)
      const country = health.country.trim()
      const region = health.region.trim()
      const countryValue = countryCode || country
      const countryLabel = country && countryCode && country.toLocaleLowerCase() !== countryCode.toLocaleLowerCase()
        ? `${country} (${countryCode})`
        : country || countryCode
      if (countryValue) addHealthyLocationOption(options, countryValue, countryLabel, 'country')
      if (region) {
        const regionValue = countryValue ? `${countryValue} / ${region}` : region
        const regionLabel = countryLabel ? `${countryLabel} / ${region}` : region
        addHealthyLocationOption(options, regionValue, regionLabel, 'region')
      }
    })
    return Array.from(options.values()).sort((left, right) => {
      if (left.kind !== right.kind) return left.kind === 'country' ? -1 : 1
      return left.label.localeCompare(right.label)
    })
  }, [candidates, ipHealthResults])
  const selectedLocation = (policy.frontCountry || '').trim()
  const selectedLocationHealthy = !selectedLocation || healthyLocationOptions.some(option => option.value.toLocaleLowerCase() === selectedLocation.toLocaleLowerCase())
  const locationSelectOptions: ProxySelectOption[] = [
    {
      value: '',
      label: healthyLocationOptions.length > 0 ? '请选择健康前置国家/地区' : '暂无健康前置国家/地区',
      disabled: healthyLocationOptions.length > 0,
    },
    ...(!selectedLocationHealthy ? [{
      value: selectedLocation,
      label: selectedLocation,
      meta: '当前无健康候选',
      metaTone: 'error' as const,
    }] : []),
    ...healthyLocationOptions.map(option => ({
      value: option.value,
      label: `${option.kind === 'country' ? '国家' : '地区'} · ${option.label}`,
      meta: `${option.healthyCount} 个健康前置`,
      metaTone: 'success' as const,
    })),
  ]
  return (
    <div className="space-y-3 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-3">
      <FormItem label={label}>
        <ProxySelect
          value={policy.mode}
          onChange={value => onChange(normalizeProbePolicyForUI({ ...policy, mode: value as BrowserProxyProbePolicy['mode'] }, allowInherit ? 'inherit' : 'direct'))}
          options={[
            ...(allowInherit ? [{ value: 'inherit', label: '继承订阅或导入资源' }] : []),
            { value: 'direct', label: '直接检测' },
            { value: 'chain', label: '通过前置代理检测' },
          ]}
        />
      </FormItem>
      {chain && (
        <>
          <FormItem label="前置选择">
            <ProxySelect
              value={policy.frontTargetType || 'auto'}
              onChange={value => onChange({ ...policy, frontTargetType: value as BrowserProxyProbePolicy['frontTargetType'], allowAutoFallback: true })}
              options={[
                { value: 'auto', label: '自动选择健康前置' },
                { value: 'proxy_id', label: '优先指定节点' },
                { value: 'country', label: '优先指定国家和地区' },
              ]}
            />
          </FormItem>
          {policy.frontTargetType === 'proxy_id' && (
            <FormItem label="优先前置节点（可多选）">
              <ProxyMultiSelect
                value={policy.frontProxyIds || []}
                onChange={frontProxyIds => onChange({ ...policy, frontProxyIds, allowAutoFallback: true })}
                options={candidates.filter(item => item.proxyConfig !== 'direct://').map(item => {
                  const latestResult = Object.prototype.hasOwnProperty.call(ipHealthResults, item.proxyId)
                    ? ipHealthResults[item.proxyId]
                    : undefined
                  const health = resolveProxyIPHealth(item, latestResult)
                  return {
                    value: item.proxyId,
                    label: item.proxyName,
                    title: item.proxyName,
                    keywords: `${item.proxyId} ${item.proxyConfig}`,
                    meta: health?.ok ? '健康' : health ? '检测失败' : '未检查',
                    metaTone: health?.ok ? 'success' as const : health ? 'error' as const : 'warning' as const,
                  }
                })}
                placeholder="输入名称、服务器或节点 ID 搜索"
                emptyText="暂无匹配的可用前置节点"
              />
            </FormItem>
          )}
          {policy.frontTargetType === 'country' && (
            <FormItem label="优先国家和地区">
              <ProxySelect
                value={policy.frontCountry || ''}
                error={!selectedLocationHealthy}
                disabled={healthyLocationOptions.length === 0 && !selectedLocation}
                onChange={frontCountry => onChange({ ...policy, frontCountry, allowAutoFallback: true })}
                options={locationSelectOptions}
                searchable
                searchPlaceholder="搜索健康国家或地区"
                emptyText="暂无匹配的健康国家/地区"
              />
              {healthyLocationOptions.length === 0 ? (
                <p className="mt-1 text-xs text-[var(--color-warning)]">暂无 IP 健康检查通过的前置国家/地区，请先对可作为前置的节点执行 IP 健康检查。</p>
              ) : !selectedLocationHealthy ? (
                <p className="mt-1 text-xs text-[var(--color-error)]">已选国家/地区当前没有健康前置候选，请从最新候选中重新选择。</p>
              ) : (
                <p className="mt-1 text-xs text-[var(--color-text-muted)]">候选项来自最新 IP 健康检查结果；节点健康或地区变化后会自动更新。</p>
              )}
            </FormItem>
          )}
          <p className="text-xs leading-5 text-[var(--color-text-muted)]">
            未指定前置时将自动选择健康前置；指定候选失效时也会自动切换到其他健康且协议兼容的前置节点，不会降级为直连。
          </p>
        </>
      )}
    </div>
  )
}

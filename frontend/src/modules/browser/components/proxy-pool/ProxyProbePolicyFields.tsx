import { FormItem, Input, Select } from '../../../../shared/components'
import type { BrowserProxy, BrowserProxyProbePolicy } from '../../types'

interface ProxyProbePolicyFieldsProps {
  label?: string
  policy: BrowserProxyProbePolicy
  candidates: BrowserProxy[]
  allowInherit?: boolean
  onChange: (policy: BrowserProxyProbePolicy) => void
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

export function ProxyProbePolicyFields({ label = '节点检测方式', policy, candidates, allowInherit = false, onChange }: ProxyProbePolicyFieldsProps) {
  const chain = policy.mode === 'chain'
  return (
    <div className="space-y-3 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-3">
      <FormItem label={label}>
        <Select
          value={policy.mode}
          onChange={event => onChange(normalizeProbePolicyForUI({ ...policy, mode: event.target.value as BrowserProxyProbePolicy['mode'] }, allowInherit ? 'inherit' : 'direct'))}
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
            <Select
              value={policy.frontTargetType || 'auto'}
              onChange={event => onChange({ ...policy, frontTargetType: event.target.value as BrowserProxyProbePolicy['frontTargetType'], allowAutoFallback: true })}
              options={[
                { value: 'auto', label: '自动选择健康前置' },
                { value: 'proxy_id', label: '优先指定节点' },
                { value: 'country', label: '优先指定国家和地区' },
              ]}
            />
          </FormItem>
          {policy.frontTargetType === 'proxy_id' && (
            <FormItem label="优先前置节点（可多选）">
              <select
                multiple
                value={policy.frontProxyIds || []}
                onChange={event => onChange({ ...policy, frontProxyIds: Array.from(event.currentTarget.selectedOptions).map(option => option.value), allowAutoFallback: true })}
                className="min-h-28 w-full rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-primary)] px-3 py-2 text-sm text-[var(--color-text-primary)] focus:border-[var(--color-primary)] focus:outline-none"
              >
                {candidates.filter(item => item.proxyConfig !== 'direct://').map(item => (
                  <option key={item.proxyId} value={item.proxyId}>{item.proxyName}</option>
                ))}
              </select>
            </FormItem>
          )}
          {policy.frontTargetType === 'country' && (
            <FormItem label="优先国家和地区">
              <Input value={policy.frontCountry || ''} onChange={event => onChange({ ...policy, frontCountry: event.target.value, allowAutoFallback: true })} placeholder="例如：US, United States, Singapore" />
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

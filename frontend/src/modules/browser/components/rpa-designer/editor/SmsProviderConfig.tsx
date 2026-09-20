import { useEffect, useMemo, useRef, useState } from 'react'
import { CheckCircle2, KeyRound, RefreshCw, Save } from 'lucide-react'
import { Button, FormItem, Input } from '../../../../../shared/components'
import { queryRpaDesignerSMS, saveRpaDesignerSMSCredential, type RpaSMSQueryResult } from '../../../../../shared/backend/client'
import { RpaSelect as Select } from '../ui/RpaSelect'
import { configToText, recordFromUnknown } from '../model/configValue'
import { errorToMessage } from '../model/errors'
import type { WorkflowNodeConfig } from '../model/types'
import { rpaCatalogNodeFor } from '../../../rpa/nodeCatalog'
import { smsDirectoryItems, smsDirectoryOptions, smsOffers, type SmsDirectoryItem, type SmsOffer } from './smsConfigModel'

export const smsProviderConfigKeys = ['mode', 'provider', 'credentialRef', 'country', 'service', 'operator', 'pool', 'maxPrice']
const providers = rpaCatalogNodeFor('sms-verification')!.sections.flatMap(section => section.fields.flatMap(field => field.key === 'provider' ? field.options.map(option => ({ value: String(option.value), label: String(option.label) })) : []))
const modes = rpaCatalogNodeFor('sms-verification')!.sections.flatMap(section => section.fields.flatMap(field => field.key === 'mode' ? field.options.map(option => ({ value: String(option.value), label: String(option.label) })) : []))

export function SmsProviderConfig({ workflowId, config, onChange }: { workflowId: string; config: WorkflowNodeConfig; onChange: (key: string, value: unknown) => void }) {
  const provider = configToText(config.provider) || 'hero-sms'
  const credentialRef = configToText(config.credentialRef)
  const country = configToText(config.country)
  const service = configToText(config.service)
  const operator = configToText(config.operator)
  const pool = configToText(config.pool)
  const mode = configToText(config.mode) || 'acquire-number'
  const needsCriteria = ['acquire-number', 'get-offers', 'get-countries', 'get-services'].includes(mode)
  const [countries, setCountries] = useState<SmsDirectoryItem[]>([])
  const [services, setServices] = useState<SmsDirectoryItem[]>([])
  const [countryLoading, setCountryLoading] = useState(false)
  const [serviceLoading, setServiceLoading] = useState(false)
  const [countryError, setCountryError] = useState('')
  const [serviceError, setServiceError] = useState('')
  const [metadata, setMetadata] = useState<RpaSMSQueryResult | null>(null)
  const [metadataError, setMetadataError] = useState('')
  const [revision, setRevision] = useState(0)
  const [offers, setOffers] = useState<SmsOffer[]>([])
  const [offerLoading, setOfferLoading] = useState(false)
  const [offerError, setOfferError] = useState('')
  const [offerRevision, setOfferRevision] = useState(0)
  const [connection, setConnection] = useState<RpaSMSQueryResult | null>(null)
  const [connectionError, setConnectionError] = useState('')
  const [connecting, setConnecting] = useState(false)
  const [editingCredential, setEditingCredential] = useState(false)
  const [credentialName, setCredentialName] = useState(`${provider}-main`)
  const [secret, setSecret] = useState('')
  const [saving, setSaving] = useState(false)
  const [saveError, setSaveError] = useState('')
  const scope = `${workflowId}|${provider}|${credentialRef}|${revision}`
  const currentScope = useRef(scope)
  currentScope.current = scope
  const currentConfig = useRef(config)
  currentConfig.current = config

  useEffect(() => { setSecret(''); setSaveError(''); setEditingCredential(false); setCredentialName(`${provider}-main`); setSaving(false) }, [workflowId, provider])
  useEffect(() => {
    let cancelled = false
    setMetadata(null); setMetadataError(''); setConnection(null); setConnectionError(''); setConnecting(false)
    void queryRpaDesignerSMS(workflowId, { provider, credentialRef }, 'metadata').then(result => { if (!cancelled) setMetadata(result) }).catch(error => { if (!cancelled) setMetadataError(errorToMessage(error, '读取凭据配置失败')) })
    return () => { cancelled = true }
  }, [workflowId, provider, credentialRef, revision])

  useEffect(() => {
    let cancelled = false
    setCountries([]); setCountryError('')
    if (!needsCriteria) { setCountryLoading(false); return }
    setCountryLoading(true)
    void queryRpaDesignerSMS(workflowId, { provider, credentialRef }, 'get-countries', revision > 0)
      .then(result => { if (!cancelled) setCountries(smsDirectoryItems(result.result, 'countries')) })
      .catch(error => { if (!cancelled) setCountryError(errorToMessage(error, '国家列表加载失败')) })
      .finally(() => { if (!cancelled) setCountryLoading(false) })
    return () => { cancelled = true }
  }, [workflowId, provider, provider === 'grizzly' ? credentialRef : '', needsCriteria, revision])

  useEffect(() => {
    let cancelled = false
    setServices([]); setServiceError('')
    if (!needsCriteria) { setServiceLoading(false); return }
    setServiceLoading(true)
    void queryRpaDesignerSMS(workflowId, { provider, credentialRef, country }, 'get-services', revision > 0)
      .then(result => { if (!cancelled) setServices(smsDirectoryItems(result.result, 'services')) })
      .catch(error => { if (!cancelled) setServiceError(errorToMessage(error, '服务列表加载失败')) })
      .finally(() => { if (!cancelled) setServiceLoading(false) })
    return () => { cancelled = true }
  }, [workflowId, provider, provider === 'grizzly' ? credentialRef : '', provider === 'smspool' ? country : '', needsCriteria, revision])

  useEffect(() => {
    let cancelled = false
    setOffers([]); setOfferError(''); setOfferLoading(false)
    if (!needsCriteria || !country || !service || !metadata?.credentialConfigured) return
    setOfferLoading(true)
    const timer = window.setTimeout(() => {
      void queryRpaDesignerSMS(workflowId, { ...currentConfig.current, provider, credentialRef, country, service }, 'get-offers')
        .then(result => { if (!cancelled) setOffers(smsOffers(result.result)) })
        .catch(error => { if (!cancelled) setOfferError(errorToMessage(error, '报价查询失败')) })
        .finally(() => { if (!cancelled) setOfferLoading(false) })
    }, 250)
    return () => { cancelled = true; window.clearTimeout(timer) }
  }, [workflowId, provider, credentialRef, country, service, metadata?.credentialConfigured, needsCriteria, offerRevision, pool, config.maxPrice])

  const countryOptions = useMemo(() => smsDirectoryOptions(countries, country), [countries, country])
  const serviceOptions = useMemo(() => smsDirectoryOptions(services, service), [services, service])
  const operators = useMemo(() => {
    const values = new Set([...(countries.find(item => item.id === country)?.operators || []), ...offers.map(offer => offer.operator)].filter(value => value && value !== 'any'))
    if (provider === 'smspool') { values.clear(); values.add('1'); values.add('2') }
    if (operator && operator !== 'any') values.add(operator)
    return [{ value: '', label: '任意运营商' }, ...Array.from(values).map(value => ({ value, label: value }))]
  }, [countries, country, offers, operator, provider])
  const poolOptions = useMemo(() => {
    const values = new Set(offers.map(offer => offer.pool).filter(Boolean)); if (pool) values.add(pool)
    return [{ value: '', label: '任意号码池' }, ...Array.from(values).map(value => ({ value, label: `号码池 ${value}` }))]
  }, [offers, pool])
  const refs = metadata?.credentialRefs || []
  const credentialOptions = [{ value: '', label: '选择已保存的凭据' }, ...Array.from(new Set([...refs, credentialRef].filter(Boolean))).map(value => ({ value, label: value }))]

  const changeProvider = (value: string) => {
    onChange('provider', value)
    for (const key of ['credentialRef', 'country', 'service', 'operator', 'pool']) onChange(key, '')
  }
  const saveCredential = async () => {
    const startedScope = currentScope.current
    setSaving(true); setSaveError('')
    try {
      const result = await saveRpaDesignerSMSCredential(workflowId, provider, credentialName.trim(), secret)
      if (currentScope.current !== startedScope) return
      setSecret(''); setEditingCredential(false); onChange('credentialRef', result.ref); setRevision(value => value + 1)
    } catch (error) { if (currentScope.current === startedScope) setSaveError(errorToMessage(error, '保存凭据失败')) }
    finally { if (currentScope.current.startsWith(`${workflowId}|${provider}|`)) setSaving(false) }
  }
  const testConnection = async () => {
    const startedScope = currentScope.current
    setConnecting(true); setConnection(null); setConnectionError('')
    try {
      const result = await queryRpaDesignerSMS(workflowId, { provider, credentialRef }, 'test-connection')
      if (currentScope.current === startedScope) setConnection(result)
    } catch (error) { if (currentScope.current === startedScope) setConnectionError(errorToMessage(error, '连接测试失败')) }
    finally { if (currentScope.current === startedScope) setConnecting(false) }
  }
  const balance = recordFromUnknown(connection?.result).balance
  return (
    <section className="space-y-4 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4" aria-label="短信服务配置">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div><div className="text-sm font-semibold">短信服务配置</div><div className="mt-1 text-xs text-[var(--color-text-muted)]">选择国家和服务，无需查找或手填代码。</div></div>
        {needsCriteria ? <Button size="sm" variant="secondary" onClick={() => setRevision(value => value + 1)} disabled={countryLoading || serviceLoading}><RefreshCw className="h-3.5 w-3.5" />重新加载目录</Button> : null}
      </div>
      {!needsCriteria && mode !== 'get-balance' ? <div className="text-xs text-[var(--color-text-muted)]">接收、取消和完成动作默认继承上游会话，无需重复配置；显式指定激活 ID 时可在这里选择对应服务商与凭据。</div> : null}
      <div className="grid gap-3 md:grid-cols-2">
        <FormItem label="动作"><Select ariaLabel="短信动作" value={mode} options={modes.map(option => ({ ...option, disabled: option.value === 'get-balance' && metadata?.capabilities.balance === false || option.value === 'resend-code' && metadata?.capabilities.resend === false }))} onChange={event => onChange('mode', event.target.value)} /></FormItem>
        <FormItem label="短信服务商"><Select ariaLabel="短信服务商" value={provider} options={providers} onChange={event => changeProvider(event.target.value)} /></FormItem>
        <FormItem label="受保护凭据"><Select ariaLabel="受保护凭据" value={credentialRef} options={credentialOptions} searchable onChange={event => onChange('credentialRef', event.target.value)} /></FormItem>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <Button size="sm" variant="secondary" onClick={() => { setEditingCredential(value => !value); setCredentialName(credentialRef || `${provider}-main`); setSecret(''); setSaveError('') }}><KeyRound className="h-3.5 w-3.5" />添加 / 更新凭据</Button>
        <Button size="sm" onClick={() => void testConnection()} disabled={connecting || !metadata?.credentialConfigured}>{connecting ? '正在测试…' : metadata?.capabilities.balance === false ? '测试连接' : '测试连接与余额'}</Button>
        {connection?.connected ? <span role="status" className="inline-flex items-center gap-1 text-xs text-[var(--color-success)]"><CheckCircle2 className="h-3.5 w-3.5" />连接成功{balance !== undefined && balance !== null ? ` · 余额 ${String(balance)}` : ''}</span> : null}
      </div>
      {metadataError || connectionError ? <div role="alert" className="text-xs text-[var(--color-error)]">{metadataError || connectionError}</div> : null}
      {editingCredential ? (
        <div className="space-y-3 rounded-md border border-[var(--color-border-muted)] p-3">
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="凭据名称"><Input aria-label="凭据名称" value={credentialName} onChange={event => setCredentialName(event.target.value)} placeholder={`${provider}-main`} /></FormItem>
            <FormItem label="API Key"><Input aria-label="SMS API Key" type="password" autoComplete="new-password" value={secret} onChange={event => setSecret(event.target.value)} placeholder="粘贴服务商 API Key" /></FormItem>
          </div>
          <div className="text-xs text-[var(--color-text-muted)]">密钥保存到当前工作流的受保护存储，节点仅保存凭据名称。</div>
          {!workflowId ? <div className="text-xs text-[var(--color-warning)]">请先保存工作流。</div> : null}
          {saveError ? <div role="alert" className="text-xs text-[var(--color-error)]">{saveError}</div> : null}
          <Button size="sm" onClick={() => void saveCredential()} disabled={saving || !workflowId || !credentialName.trim() || !secret.trim()}><Save className="h-3.5 w-3.5" />{saving ? '正在保存…' : '保存并使用'}</Button>
        </div>
      ) : null}
      {needsCriteria ? <>
        <div className="grid gap-3 md:grid-cols-2">
          <FormItem label="国家 / 地区" error={countryError || undefined} hint={countryLoading ? '正在加载服务商国家列表…' : `已加载 ${countries.length} 个国家 / 地区`}>
            <Select ariaLabel="国家 / 地区" searchable searchPlaceholder="搜索国家名称或代码" value={country} options={countryOptions} disabled={countryLoading} placeholder="搜索并选择国家" onChange={event => { onChange('country', event.target.value); onChange('operator', ''); onChange('pool', '') }} />
          </FormItem>
          <FormItem label="服务" error={serviceError || undefined} hint={serviceLoading ? '正在加载服务列表…' : `已加载 ${services.length} 个服务`}>
            <Select ariaLabel="短信服务" searchable searchPlaceholder="搜索服务名称" value={service} options={serviceOptions} disabled={serviceLoading} placeholder="搜索并选择服务" onChange={event => { onChange('service', event.target.value); onChange('operator', ''); onChange('pool', '') }} />
          </FormItem>
          <FormItem label="运营商"><Select ariaLabel="运营商" value={operator === 'any' ? '' : operator} options={operators} searchable onChange={event => onChange('operator', event.target.value)} /></FormItem>
          {provider === 'smspool' ? <FormItem label="号码池"><Select ariaLabel="号码池" value={pool} options={poolOptions} searchable onChange={event => onChange('pool', event.target.value)} /></FormItem> : null}
          <FormItem label="最高价格" hint="按服务商账户币种，0 表示不限价；也可选择下方报价设置上限。"><Input aria-label="最高价格" type="number" min="0" step="0.0001" value={configToText(config.maxPrice || 0)} onChange={event => onChange('maxPrice', event.target.value === '' ? 0 : Number(event.target.value))} /></FormItem>
        </div>
        <div className="space-y-2 rounded-md border border-[var(--color-border-muted)] p-3">
          <div className="flex items-center justify-between gap-2"><span className="text-sm font-medium">可用报价</span><Button size="sm" variant="secondary" onClick={() => setOfferRevision(value => value + 1)} disabled={offerLoading || !country || !service || !metadata?.credentialConfigured}>{offerLoading ? '查询中…' : '刷新报价'}</Button></div>
          {!metadata?.credentialConfigured ? <div className="text-xs text-[var(--color-text-muted)]">保存或选择有效凭据后，可以查询当前报价。</div> : !country || !service ? <div className="text-xs text-[var(--color-text-muted)]">选择国家和服务后自动查询报价。</div> : null}
          {offerError ? <div role="alert" className="text-xs text-[var(--color-error)]">{offerError}</div> : null}
          {!offerLoading && !offerError && country && service && metadata?.credentialConfigured && offers.length === 0 ? <div className="text-xs text-[var(--color-text-muted)]">暂无可用报价，请更换条件或稍后重试。</div> : null}
          {offers.slice(0,20).map((offer,index) => <div key={`${offer.price}-${offer.operator}-${offer.pool}-${index}`} className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--color-border-muted)] pt-2 text-xs">
            <span>{offer.price}{offer.currency ? ` ${offer.currency}` : ''} · {offer.operator || '任意运营商'}{offer.pool ? ` · 号码池 ${offer.pool}` : ''}{offer.available !== undefined ? ` · 库存 ${offer.available}` : ''}</span>
            <Button size="sm" variant="secondary" disabled={offer.available === 0} onClick={() => { onChange('maxPrice', offer.price); if (provider !== 'smspool') onChange('operator', offer.operator === 'any' ? '' : offer.operator); if (provider === 'smspool') onChange('pool', offer.pool) }}>使用此报价</Button>
          </div>)}
          {offers.length > 20 ? <div className="text-xs text-[var(--color-text-muted)]">共 {offers.length} 条报价，显示价格最低的 20 条。</div> : null}
        </div>
        <div className="text-xs text-[var(--color-text-muted)]">目录、连接测试和报价查询不会申请号码。保存配置后，通过工作流运行获取手机号节点；每次仅申请一个号码。</div>
      </> : null}
    </section>
  )
}

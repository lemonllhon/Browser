import { useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { Button, Checkbox, FormItem, Modal, Select, toast } from '../../../shared/components'
import { extensionLifecycle, prepareGroupExtensionPlan, type ExtensionDecision, type ExtensionInitPlan } from '../../../shared/ipc/extensionLifecycle'
import { ProtoIpcError } from '../../../shared/ipc/transport'

const dateLabel = (value: string) => value ? new Date(value).toLocaleString() : '尚无已关闭来源'

export function ExtensionPlanEditor({ plan, decisions, onChange }: { plan: ExtensionInitPlan; decisions: Record<string, ExtensionDecision>; onChange: (id: string, decision: ExtensionDecision) => void }) {
  return <div className="space-y-3">
    <p className="text-sm">{plan.profileName && `实例：${plan.profileName} · `}目标分组：{plan.groupName || '未分组'}</p>
    {!plan.items.length && <p className="text-sm text-[var(--color-text-muted)]">该分组尚未分配插件。本次初始化会完成，后续启动不会自动补同步。</p>}
    {plan.items.map(item => <div key={item.extensionId} className="rounded-lg border border-[var(--color-border-default)] p-3 space-y-2">
      <div className="flex items-center justify-between gap-3"><strong className="text-sm">{item.name} <span className="font-normal">{item.version}</span></strong>
        <Select aria-label={`${item.name}的数据来源`} value={decisions[item.extensionId] ?? item.decision ?? 'keep'} onChange={event => onChange(item.extensionId, event.target.value as ExtensionDecision)} options={[
          ...(item.status === 'conflict' || item.status === 'identical' || item.status === 'empty-current' ? [{ value: 'keep', label: `保留${item.currentGroupName || '当前实例'}的数据（推荐）` }] : []),
          ...(item.status === 'unavailable' ? [] : [{ value: 'use-group', label: item.status === 'no-source' ? '安装插件，使用空数据' : `使用${plan.groupName || '目标分组'}的数据` }]),
          ...(item.restoreSnapshotId ? [{ value: 'restore', label: '恢复本实例该分组的历史数据' }] : []),
          { value: 'skip', label: '跳过此插件' },
        ]} />
      </div>
      <p className="text-xs text-[var(--color-text-muted)]">来源：{item.sourceProfileName || '插件库（没有历史数据）'} · {dateLabel(item.closedAt)}</p>
      <p className="text-xs text-[var(--color-text-muted)] break-all">插件 ID：{item.chromeId}</p>
      {item.status === 'conflict' && <p className="text-xs text-amber-600">实例已有此插件或其保留数据。选择分组数据会使用来源插件及其 ID，并先备份现有数据；插件启用状态沿用原设置。旧版独享插件的 ID 可能因安装目录不同而不同，无需重新导入。</p>}
      {item.sourceConflict && <p className="text-xs text-amber-600">分组有并发产生的数据版本；当前使用已选定版本，可在插件分组管理中切换来源。</p>}
      {item.status === 'fallback-source' && <p className="text-xs text-amber-600">最新来源文件不可用，本次使用该插件的上一份完整版本。</p>}
      {item.status === 'unavailable' && <p className="text-xs text-amber-600">此插件已从插件库删除，本次跳过。</p>}
    </div>)}
  </div>
}

function defaultDecisions(plan: ExtensionInitPlan): Record<string, ExtensionDecision> {
  return Object.fromEntries(plan.items.map(item => [item.extensionId, item.decision || (item.status === 'conflict' ? 'keep' : 'use-group')])) as Record<string, ExtensionDecision>
}

export function GroupExtensionInitOption({ groupId, value, onChange, onPlanChange, disabled, className = '' }: { groupId: string; value: boolean; onChange: (value: boolean) => void; onPlanChange?: (id: string) => void; disabled?: boolean; className?: string }) {
  const [plan, setPlan] = useState<ExtensionInitPlan | null>(null)
  const [decisions, setDecisions] = useState<Record<string, ExtensionDecision>>({})
  const [busy, setBusy] = useState(false)
  const previewVersion = useRef(0)
  useEffect(() => { previewVersion.current++; setBusy(false); setPlan(null); onPlanChange?.('') }, [groupId])
  const preview = async () => {
    const version = ++previewVersion.current
    setBusy(true)
    try { const next = await prepareGroupExtensionPlan(groupId); if (version === previewVersion.current) { setPlan(next); setDecisions(defaultDecisions(next)) } }
    catch (error) { toast.error(error instanceof Error ? error.message : '读取插件来源失败') }
    finally { if (version === previewVersion.current) setBusy(false) }
  }
  const save = async () => {
    if (!plan) return
    setBusy(true)
    try { await extensionLifecycle({ action: 'resolve', planId: plan.id, decisions }); onPlanChange?.(plan.id); setPlan(null) }
    catch (error) { toast.error(error instanceof Error ? error.message : '保存插件选择失败') }
    finally { setBusy(false) }
  }
  return <FormItem label="分组插件初始化" className={className}>
    <div className="space-y-2">
      <Checkbox label="同步分组最新插件及数据（仅一次）" checked={value} onChange={onChange} disabled={disabled || !groupId} />
      <p className="text-xs leading-5 text-[var(--color-text-muted)]">首次启动前使用已关闭实例的分组数据；没有来源时安装空数据插件。之后各实例独立保存，不随启动重复同步。</p>
      {value && groupId && <Button size="sm" variant="secondary" loading={busy} onClick={preview} disabled={disabled}>查看来源／选择插件</Button>}
    </div>
    <Modal open={!!plan} onClose={() => { if (!busy) setPlan(null) }} title="本次插件初始化来源" width="780px" footer={<><Button variant="secondary" onClick={() => setPlan(null)} disabled={busy}>取消</Button><Button onClick={save} loading={busy}>使用此版本与选择</Button></>}>
      {plan && <ExtensionPlanEditor plan={plan} decisions={decisions} onChange={(id, decision) => setDecisions(current => ({ ...current, [id]: decision }))} />}
    </Modal>
  </FormItem>
}

function InitializationPrompt({ profileId, done }: { profileId: string; done: (error?: Error) => void }) {
  const [plan, setPlan] = useState<ExtensionInitPlan | null>(null)
  const [decisions, setDecisions] = useState<Record<string, ExtensionDecision>>({})
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const load = async () => {
    setBusy(true); setError('')
    try {
      const result = await extensionLifecycle({ action: 'pending', profileId })
      if (!result.plan) throw new Error('插件计划不存在')
      setPlan(result.plan); setDecisions(defaultDecisions(result.plan))
    } catch (error) { setError(error instanceof Error ? error.message : '加载失败') }
    finally { setBusy(false) }
  }
  useEffect(() => { void load() }, [profileId])
  const apply = async () => {
    if (!plan) return
    setBusy(true); setError('')
    try {
      if (plan.id) await extensionLifecycle({ action: 'resolve', planId: plan.id, decisions })
      await extensionLifecycle({ action: 'apply', profileId }); done()
    } catch (error) { setError(error instanceof Error ? error.message : '初始化失败') }
    finally { setBusy(false) }
  }
  return <Modal open onClose={() => { if (!busy) done(new Error('已取消启动，插件选择待处理')) }} title="启动前选择插件数据" width="780px" footer={<><Button variant="secondary" onClick={() => done(new Error('已取消启动，插件选择待处理'))} disabled={busy}>暂不启动</Button><Button variant="secondary" onClick={load} disabled={busy}>刷新计划</Button><Button onClick={apply} loading={busy} disabled={!plan || plan.status === 'waiting-stop'}>保存选择并继续启动</Button></>}>
    <p className="text-sm mb-4">换组已生效。本次选择只处理待初始化插件，以后的启动会保留实例自身数据。</p>
    {error && <p role="alert" className="mb-3 text-sm text-red-500">{error}</p>}
    {plan?.status === 'waiting-stop' ? <p>实例仍在运行，关闭后再处理。</p> : plan && <ExtensionPlanEditor plan={plan} decisions={decisions} onChange={(id, decision) => setDecisions(current => ({ ...current, [id]: decision }))} />}
  </Modal>
}

const prompts = new Map<string, Promise<void>>()
let promptQueue = Promise.resolve()
function promptInitialization(profileId: string): Promise<void> {
  const existing = prompts.get(profileId); if (existing) return existing
  const task = promptQueue.catch(() => {}).then(() => new Promise<void>((resolve, reject) => {
    const host = document.createElement('div'); document.body.appendChild(host); const root = createRoot(host)
    root.render(<InitializationPrompt profileId={profileId} done={error => { window.setTimeout(() => { root.unmount(); host.remove() }, 0); if (error) reject(error); else resolve() }} />)
  })).finally(() => prompts.delete(profileId))
  prompts.set(profileId, task); promptQueue = task.catch(() => {}); return task
}

export async function withExtensionInitialization<T>(launch: () => Promise<T>): Promise<T> {
  try { return await launch() }
  catch (error) {
    const message = error instanceof ProtoIpcError ? `${error.message} ${error.details}` : String(error instanceof Error ? error.message : error)
    const match = message.match(/extension-initialization-pending:([A-Za-z0-9_-]+)/)
    if (!match) throw error
    await promptInitialization(match[1]); return launch()
  }
}

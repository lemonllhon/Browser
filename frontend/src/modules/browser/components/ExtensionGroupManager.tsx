import { useEffect, useId, useState } from 'react'
import { HelpCircle } from 'lucide-react'
import { Button, Checkbox, FormItem, Modal, Select } from '../../../shared/components'
import { extensionLifecycle, type ExtensionSnapshotInfo } from '../../../shared/ipc/extensionLifecycle'
import { refreshBrowserSharedData, useBrowserSharedData } from '../stores/browserSharedDataStore'

function ExtensionFieldLabel({ label, help }: { label: string; help: string }) {
  const helpId = useId()
  return <span className="relative inline-flex items-center gap-1.5">
    {label}
    <span className="group inline-flex items-center">
      <button type="button" aria-label={`查看${label}说明`} aria-describedby={helpId} className="inline-flex h-4 w-4 items-center justify-center rounded-full text-[var(--color-text-muted)] hover:text-[var(--color-accent)] focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]">
        <HelpCircle className="h-3.5 w-3.5" aria-hidden="true" />
      </button>
      <span id={helpId} role="tooltip" className="absolute left-0 top-full z-50 hidden w-80 max-w-[calc(90vw-3rem)] pt-2 group-hover:block group-focus-within:block">
        <span className="block rounded-lg border border-[var(--color-border-strong)] bg-[var(--color-bg-elevated)] p-3 text-left text-xs font-normal leading-5 text-[var(--color-text-secondary)] shadow-lg">{help}</span>
      </span>
    </span>
  </span>
}

export function ExtensionGroupManager({ open, onClose, extensionId: initialExtensionId = '', groupId: initialGroupId = '' }: { open: boolean; onClose: () => void; extensionId?: string; groupId?: string }) {
  const { groups, extensions, profiles } = useBrowserSharedData(['groups', 'extensions', 'profiles'])
  const [selectedExtensionId, setSelectedExtensionId] = useState(initialExtensionId)
  const extensionId = initialExtensionId || selectedExtensionId
  const currentExtension = extensions.find(item => item.extensionId === extensionId)
  const [groupId, setGroupId] = useState(initialGroupId)
  const [assigned, setAssigned] = useState<string[]>([])
  const [assignmentsLoading, setAssignmentsLoading] = useState(false)
  const [versions, setVersions] = useState<ExtensionSnapshotInfo[]>([])
  const [headId, setHeadId] = useState('')
  const [conflicts, setConflicts] = useState<string[]>([])
  const [sourceId, setSourceId] = useState('')
  const [selected, setSelected] = useState<string[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const groupProfiles = profiles.filter(profile => profile.groupId === groupId)
  const stopped = (groupId ? groupProfiles : profiles).filter(profile => !profile.running)
  useEffect(() => { if (open) { setSelectedExtensionId(initialExtensionId); setGroupId(initialGroupId); setSourceId(''); setSelected([]); setError(''); setNotice('') } }, [open, initialExtensionId, initialGroupId])
  useEffect(() => {
    if (!open || !extensionId) { setAssigned([]); return }
    let active = true
    setAssigned([]); setAssignmentsLoading(true)
    extensionLifecycle({ action: 'groups', extensionId }).then(result => { if (active) setAssigned(result.ids) }).catch(error => { if (active) setError(String(error)) }).finally(() => { if (active) setAssignmentsLoading(false) })
    return () => { active = false }
  }, [open, extensionId])
  useEffect(() => {
    setVersions([]); setHeadId(''); setConflicts([]); setSourceId(''); setSelected([])
    if (!open || !extensionId || !groupId) return
    let active = true
    extensionLifecycle({ action: 'versions', extensionId, groupId }).then(result => { if (active) { setVersions(result.snapshots); setHeadId(result.headId); setConflicts(result.conflictIds) } }).catch(error => { if (active) setError(String(error)) })
    return () => { active = false }
  }, [open, extensionId, groupId])
  const refresh = async () => {
    await refreshBrowserSharedData(['extensions', 'groups', 'profiles'], { silent: true })
    if (extensionId) setAssigned((await extensionLifecycle({ action: 'groups', extensionId })).ids)
    if (extensionId && groupId) { const result = await extensionLifecycle({ action: 'versions', extensionId, groupId }); setVersions(result.snapshots); setHeadId(result.headId); setConflicts(result.conflictIds) }
  }
  const run = async (action: () => Promise<unknown>, message: string) => {
    setBusy(true); setError(''); setNotice('')
    try { await action(); await refresh(); setNotice(message) }
    catch (error) { setError(error instanceof Error ? error.message : '插件分组操作失败') }
    finally { setBusy(false) }
  }
  return <Modal open={open} onClose={() => { if (!busy) onClose() }} title="插件与组织分组" width="940px" footer={<Button variant="secondary" onClick={onClose} disabled={busy}>关闭</Button>}>
    <div className="space-y-5">
      <p className="text-sm text-[var(--color-text-muted)]">一个插件可分配给多个组织分组，各分组独立保存数据版本。修改分组分配只影响后续初始化；已有实例需要明确选择后才会处理。</p>
      {error && <p role="alert" className="text-sm text-red-500">{error}</p>}
      {notice && <p role="status" className="text-sm text-[var(--color-accent)]">{notice}</p>}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        <FormItem label="插件">
          {initialExtensionId ? <div className="flex min-h-[36px] items-center gap-2 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] px-3 py-1.5 text-sm">
            <span className="min-w-0 break-words font-medium text-[var(--color-text-primary)]">{currentExtension?.name || initialExtensionId}</span>
            {currentExtension?.version && <span className="shrink-0 text-xs text-[var(--color-text-muted)]">{currentExtension.version}</span>}
          </div> : <Select value={extensionId} onChange={event => setSelectedExtensionId(event.target.value)} disabled={busy} options={[{ value: '', label: '请选择插件' }, ...extensions.map(item => ({ value: item.extensionId, label: `${item.name} ${item.version}` }))]} />}
        </FormItem>
        <FormItem label={<ExtensionFieldLabel label="数据所属分组" help="选择当前要管理哪一个组织分组的插件数据。下方的来源实例、数据版本和当前来源随此选择切换。同一个插件在不同分组中分别保存数据；切换这里不会改变插件的分组分配，也不会移动实例。" />}><Select value={groupId} onChange={event => setGroupId(event.target.value)} disabled={busy} options={[{ value: '', label: '请选择组织分组' }, ...groups.map(item => ({ value: item.groupId, label: item.groupName }))]} /></FormItem>
      </div>
      {extensionId && <section className="rounded-lg border border-[var(--color-border-default)] p-3 space-y-3">
        <h3 className="text-sm font-medium"><ExtensionFieldLabel label="分配到组织分组" help="决定哪些组织分组可以在插件初始化时使用此插件，可同时勾选多个分组。点击“保存分组分配”后生效。这里设置插件与分组的关联；具体使用哪个数据版本，由“数据所属分组”下的来源设置决定。保存分配不会立即安装、卸载或覆盖已有实例的插件数据。" /></h3>
        <div className="flex flex-wrap gap-4">{groups.map(group => <Checkbox key={group.groupId} label={group.groupName} checked={assigned.includes(group.groupId)} disabled={busy || assignmentsLoading} onChange={checked => setAssigned(current => checked ? [...current, group.groupId] : current.filter(id => id !== group.groupId))} />)}</div>
        {!groups.length && <p className="text-sm text-[var(--color-text-muted)]">请先在组织管理中创建分组。</p>}
        <Button size="sm" disabled={assignmentsLoading} onClick={() => run(() => extensionLifecycle({ action: 'set-groups', extensionId, groupIds: assigned }), '插件分组已保存，已有实例数据保持原状。')} loading={busy}>保存分组分配</Button>
      </section>}
      <section className="rounded-lg border border-[var(--color-border-default)] p-3 space-y-3">
        <h3 className="text-sm font-medium"><ExtensionFieldLabel label="从已停止实例采集" help="选择当前数据所属分组内已停止的实例，把此插件的程序和现有数据保存为该组来源，供后续一次性初始化使用。采集前需先保存插件对该组的分配；采集不会立即覆盖其他实例。“采集此插件并设为来源”只采集当前插件；“收录此实例全部插件及数据”会处理来源实例的所有插件。" /></h3>
        <Select aria-label="插件数据来源实例" value={sourceId} onChange={event => setSourceId(event.target.value)} disabled={busy} options={[{ value: '', label: '选择已停止的来源实例' }, ...stopped.map(profile => ({ value: profile.profileId, label: profile.profileName }))]} />
        <p className="text-xs text-[var(--color-text-muted)]">采集会将此实例当前插件数据设为分组来源。收录可把浏览器内直接安装的插件加入插件库，并分配到当前分组。</p>
        <div className="flex flex-wrap gap-2">
          <Button size="sm" disabled={busy || !sourceId || !extensionId || !groupId || !assigned.includes(groupId)} onClick={() => run(() => extensionLifecycle({ action: 'capture', profileId: sourceId, extensionId, groupId }), '已将当前插件数据设为分组来源。')}>采集此插件并设为来源</Button>
          <Button size="sm" variant="secondary" disabled={busy || !sourceId} onClick={() => run(() => extensionLifecycle({ action: 'collect', profileId: sourceId, groupId }), groupId ? '已收录实例插件，并设为当前分组来源。' : '已收录到插件库，可继续分配分组。')}>收录此实例全部插件及数据</Button>
        </div>
      </section>
      {extensionId && groupId && <section className="space-y-3">
        <h3 className="text-sm font-medium">分组数据版本</h3>
        {!!conflicts.length && <p className="text-xs text-amber-600">有 {conflicts.length} 个实例从旧版本产生了不同数据，尚未覆盖当前来源。请按来源实例选择要保留的版本。</p>}
        {!versions.length && <p className="text-xs text-[var(--color-text-muted)]">暂无已关闭实例的数据。新实例会安装插件并使用空数据，之后不会自动补同步。</p>}
        <div className="max-h-56 overflow-auto space-y-2">{versions.map(version => <div key={version.id} className="flex items-center justify-between gap-3 rounded border border-[var(--color-border-default)] p-2">
          <div className="text-xs"><p>{version.profileName || '插件库'} · {version.version} {headId === version.id ? ' · 当前来源' : conflicts.includes(version.id) ? ' · 待选择版本' : ''}</p><p className="text-[var(--color-text-muted)]">{version.closedAt ? new Date(version.closedAt).toLocaleString() : '无数据'} · {version.hasData ? '含插件数据' : '空数据'}</p></div>
          <Button size="sm" variant="secondary" disabled={busy || headId === version.id} onClick={() => run(() => extensionLifecycle({ action: 'select', extensionId, groupId, snapshotId: version.id }), '分组来源已更新，仅供后续初始化使用。')}>设为来源</Button>
        </div>)}</div>
      </section>}
      {groupId && <section className="rounded-lg border border-[var(--color-border-default)] p-3 space-y-3">
        <h3 className="text-sm font-medium">对已有实例应用当前分组插件</h3>
        <p className="text-xs text-[var(--color-text-muted)]">保留旧插件，补充当前分组插件；同一插件存在不同数据时，在下次启动前选择来源。运行中的实例会等本次关闭后处理。</p>
        <div className="max-h-40 overflow-auto space-y-2">{groupProfiles.map(profile => <Checkbox key={profile.profileId} label={`${profile.profileName}${profile.running ? '（运行中，下次启动处理）' : ''}`} disabled={busy} checked={selected.includes(profile.profileId)} onChange={checked => setSelected(current => checked ? [...current, profile.profileId] : current.filter(id => id !== profile.profileId))} />)}</div>
        <div className="flex flex-wrap gap-2"><Button size="sm" disabled={busy || !selected.length} onClick={() => run(() => extensionLifecycle({ action: 'schedule', profileIds: selected, groupId, sync: true }), '已登记一次性初始化，下次启动前处理。')}>为所选实例登记初始化</Button><Button size="sm" variant="secondary" disabled={busy || !selected.length} onClick={() => run(() => extensionLifecycle({ action: 'schedule', profileIds: selected, groupId, sync: false }), '已取消尚未执行的初始化，实例现有数据保留。')}>取消待处理初始化</Button></div>
      </section>}
    </div>
  </Modal>
}

import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ArrowLeft, Copy, Layers, Pencil, Plus, RefreshCw, Trash2 } from 'lucide-react'
import { Badge, Button, Card, ConfirmModal, Input, Table, toast } from '../../../shared/components'
import type { TableColumn } from '../../../shared/components/Table'
import { createExtensionRequestId } from '../../../shared/ipc/extensionLifecycle'
import { createProfileFromRpaInstanceTemplate, deleteRpaInstanceTemplate, listRpaInstanceTemplates, saveRpaInstanceTemplate, type RpaInstanceTemplate } from '../../../shared/ipc/rpaInstanceTemplates'
import { refreshBrowserSharedData, useBrowserSharedData } from '../stores/browserSharedDataStore'

const errorMessage = (error: unknown) => error instanceof Error ? error.message : String(error)

export function InstanceTemplateManagementPage() {
  const navigate = useNavigate()
  const [templates, setTemplates] = useState<RpaInstanceTemplate[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [search, setSearch] = useState('')
  const [busy, setBusy] = useState('')
  const [deleteTarget, setDeleteTarget] = useState<RpaInstanceTemplate | null>(null)
  const requestIds = useRef(new Map<string, string>())
  const { cores, groups } = useBrowserSharedData(['cores', 'groups'])

  async function load() {
    setLoading(true)
    setError('')
    try { setTemplates(await listRpaInstanceTemplates()) }
    catch (error) { setError(errorMessage(error)) }
    finally { setLoading(false) }
  }
  useEffect(() => { void load() }, [])

  async function copy(template: RpaInstanceTemplate) {
    setBusy(template.templateId)
    try {
      const created = await saveRpaInstanceTemplate('', { name: `${template.name}（副本）`, remark: template.remark, profile: template.profile })
      setTemplates(current => [created, ...current])
      toast.success('实例模板已复制')
    } catch (error) { toast.error(errorMessage(error)) }
    finally { setBusy('') }
  }

  async function create(template: RpaInstanceTemplate) {
    setBusy(template.templateId)
    try {
      const requestId = requestIds.current.get(template.templateId) || createExtensionRequestId()
      requestIds.current.set(template.templateId, requestId)
      await createProfileFromRpaInstanceTemplate(template.templateId, requestId)
      requestIds.current.delete(template.templateId)
      await refreshBrowserSharedData(['profiles', 'groups', 'tags'], { silent: true })
      toast.success('实例已创建，可在实例列表中启动或绑定 RPA 任务')
      navigate('/browser/list')
    } catch (error) { toast.error(errorMessage(error)) }
    finally { setBusy('') }
  }

  async function remove(template: RpaInstanceTemplate) {
    setBusy(template.templateId)
    try {
      await deleteRpaInstanceTemplate(template.templateId)
      setTemplates(current => current.filter(item => item.templateId !== template.templateId))
      setDeleteTarget(null)
      toast.success('实例模板已删除')
    } catch (error) { toast.error(errorMessage(error)) }
    finally { setBusy('') }
  }

  const columns: TableColumn<RpaInstanceTemplate>[] = [
    { key: 'name', title: '模板名称', minWidth: 180, render: (_, item) => <div><span className="font-medium text-[var(--color-text-primary)]">{item.name}</span><p className="mt-1 text-xs text-[var(--color-text-muted)]">{item.remark || '暂无备注'}</p></div> },
    { key: 'profileName', title: '实例名称前缀', render: (_, item) => item.profile.profileName },
    { key: 'coreId', title: '内核 / 分组', render: (_, item) => <div><p>{cores.find(core => core.coreId === item.profile.coreId)?.coreName || (item.profile.coreId ? '内核已缺失' : '默认内核')}</p><p className="mt-1 text-xs text-[var(--color-text-muted)]">{groups.find(group => group.groupId === item.profile.groupId)?.groupName || (item.profile.groupId ? '分组已缺失' : '未分组')}</p></div> },
    { key: 'tags', title: '标签', render: (_, item) => <div className="flex flex-wrap gap-1">{item.profile.tags.map(tag => <Badge key={tag}>{tag}</Badge>)}</div> },
    { key: 'updatedAt', title: '更新时间', render: (_, item) => new Date(item.updatedAt).toLocaleString('zh-CN', { hour12: false }) },
    { key: 'actions', title: '操作', minWidth: 260, render: (_, item) => <div className="flex items-center gap-1">
      <Button size="sm" variant="secondary" disabled={!!busy} onClick={() => void create(item)} loading={busy === item.templateId}><Plus className="h-4 w-4" />创建实例</Button>
      <Button size="sm" variant="ghost" disabled={!!busy} title="编辑模板" onClick={() => navigate(`/browser/rpa/instance-templates/${item.templateId}`)}><Pencil className="h-4 w-4" /></Button>
      <Button size="sm" variant="ghost" disabled={!!busy} title="复制模板" onClick={() => void copy(item)}><Copy className="h-4 w-4" /></Button>
      <Button size="sm" variant="ghost" disabled={!!busy} title="删除模板" onClick={() => setDeleteTarget(item)}><Trash2 className="h-4 w-4" /></Button>
    </div> },
  ]
  const keyword = search.trim().toLocaleLowerCase()
  const filtered = templates.filter(item => [item.name, item.remark, item.profile.profileName, ...item.profile.tags].join(' ').toLocaleLowerCase().includes(keyword))

  return <div className="space-y-5 animate-fade-in">
    <div className="flex flex-wrap items-start justify-between gap-4">
      <div><h1 className="flex items-center gap-2 text-xl font-semibold text-[var(--color-text-primary)]"><Layers className="h-5 w-5" />实例模板</h1><p className="mt-1 text-sm text-[var(--color-text-muted)]">保存实例的新建配置，供 RPA 自动创建或手动创建实例使用。</p></div>
      <div className="flex gap-2"><Button size="sm" variant="secondary" onClick={() => navigate('/browser/rpa')}><ArrowLeft className="h-4 w-4" />返回 RPA</Button><Button size="sm" variant="secondary" onClick={() => navigate('/browser/list')}>实例列表</Button><Button size="sm" onClick={() => navigate('/browser/rpa/instance-templates/new')}><Plus className="h-4 w-4" />新建实例模板</Button></div>
    </div>
    <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] p-4 text-sm text-[var(--color-text-secondary)]">每次使用模板都会生成独立的数据目录与指纹种子。RPA 任务支持多选模板，每轮按每个模板各创建一个实例，执行后保留在实例列表中；修改模板会用于之后的新建实例。</div>
    <Card>
      <div className="mb-4 flex items-center justify-between gap-3"><Input value={search} onChange={event => setSearch(event.target.value)} placeholder="搜索模板名称、备注或标签" /><Button size="sm" variant="secondary" onClick={() => void load()} loading={loading}><RefreshCw className="h-4 w-4" />刷新</Button></div>
      {error && <p role="alert" className="mb-4 text-sm text-[var(--color-error)]">{error}</p>}
      <Table columns={columns} data={filtered} rowKey="templateId" loading={loading} emptyText={keyword ? '没有匹配的实例模板' : '暂无实例模板，点击“新建实例模板”开始配置'} />
    </Card>
    <ConfirmModal open={!!deleteTarget} onClose={() => { if (!busy) setDeleteTarget(null) }} onConfirm={() => { if (deleteTarget) void remove(deleteTarget) }} title="删除实例模板" content={`确定删除「${deleteTarget?.name || ''}」？已创建的实例会保留。被 RPA 任务引用的模板需要先解除绑定。`} confirmText="删除" danger />
  </div>
}

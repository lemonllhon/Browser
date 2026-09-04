import { useEffect, useMemo, useRef, useState, type ChangeEvent as ReactChangeEvent, type FormEvent } from 'react'
import { Blocks, Clock, Copy, Download, GitBranch, Package, Pencil, RefreshCw, Save, Trash2, UploadCloud } from 'lucide-react'
import { Badge, Button, ConfirmModal, FormItem, Input, Modal, Textarea, toast } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import {
  copyRpaDesignerPackage,
  deleteRpaDesignerPackage,
  listRpaDesignerPackages,
  saveRpaDesignerPackage,
} from '../../../../../shared/backend/client'
import type { ProtoRpaDesignerPackage } from '../../../../../shared/ipc/rpaDesigner'
import { downloadJsonFile, sanitizeFileSegment } from '../model/download'
import { errorToMessage } from '../model/errors'
import type { WorkflowDefinition } from '../model/types'
import { formatDesignerDateTime } from '../logs/runModel'
import { formatStorageBytes } from '../storage/storageModel'
import { EmptyDashboardState, MetricPanel } from '../ui/DesignerPrimitives'
import type { DesignerPackageForm } from './types'
import {
  createDesignerPackageForm,
  definitionJsonWithDesignerPackageMeta,
  designerPackageBadgeVariant,
  designerPackageExportPayload,
  designerPackageMetaFromDefinition,
  designerPackageReuseScopeText,
  designerPackagesFromImportFile,
  designerPackageTypeOptions,
  designerPackageTypeText,
  normalizeDesignerPackageReuseScope,
  normalizeDesignerPackageType,
  packageMetaFromForm,
  packageReuseScopeOptions,
  uniqueDesignerPackageName,
  upsertDesignerPackage,
} from './packageModel'

export function PackagesPanel({
  workflowId,
  definition,
  parseDefinition,
  stringifyDefinition,
}: {
  workflowId: string
  definition: WorkflowDefinition
  parseDefinition: (value: string) => WorkflowDefinition
  stringifyDefinition: (definition: WorkflowDefinition) => string
}) {
  const [packages, setPackages] = useState<ProtoRpaDesignerPackage[]>([])
  const [loading, setLoading] = useState(false)
  const [busy, setBusy] = useState('')
  const [modalOpen, setModalOpen] = useState(false)
  const [form, setForm] = useState<DesignerPackageForm>(() => createDesignerPackageForm('', stringifyDefinition(definition)))
  const [deleteTarget, setDeleteTarget] = useState<ProtoRpaDesignerPackage | null>(null)
  const packageImportInputRef = useRef<HTMLInputElement | null>(null)
  const currentDefinitionJson = useMemo(() => stringifyDefinition(definition), [definition, stringifyDefinition])
  const totalNodeCount = packages.reduce((total, item) => total + item.nodeCount, 0)
  const totalEdgeCount = packages.reduce((total, item) => total + item.edgeCount, 0)
  const latestUpdatedAt = packages.reduce((latest, item) => {
    if (!item.updatedAt) return latest
    if (!latest) return item.updatedAt
    return new Date(item.updatedAt).getTime() > new Date(latest).getTime() ? item.updatedAt : latest
  }, '')

  useEffect(() => {
    if (!workflowId) {
      setPackages([])
      setLoading(false)
      return
    }
    let cancelled = false
    async function loadPackages() {
      setLoading(true)
      try {
        const next = await listRpaDesignerPackages(workflowId)
        if (!cancelled) setPackages(next)
      } catch (error) {
        if (!cancelled) toast.error(errorToMessage(error, '加载 Designer 包失败'))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void loadPackages()
    return () => {
      cancelled = true
    }
  }, [workflowId])

  async function refreshPackages(showToast = false) {
    if (!workflowId) {
      setPackages([])
      return
    }
    setLoading(true)
    try {
      const next = await listRpaDesignerPackages(workflowId)
      setPackages(next)
      if (showToast) toast.success('包列表已刷新')
    } catch (error) {
      toast.error(errorToMessage(error, '刷新 Designer 包失败'))
    } finally {
      setLoading(false)
    }
  }

  function openCreateModal() {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    setForm(createDesignerPackageForm('', currentDefinitionJson))
    setModalOpen(true)
  }

  function openEditModal(item: ProtoRpaDesignerPackage) {
    const packageMeta = designerPackageMetaFromDefinition(item.definitionJson)
    setForm({
      packageId: item.packageId,
      name: item.name,
      description: item.description,
      packageType: normalizeDesignerPackageType(item.packageType),
      packageVersion: packageMeta.version,
      dependenciesText: packageMeta.dependencies.join('\n'),
      reuseScope: packageMeta.reuseScope,
      definitionJson: item.definitionJson || currentDefinitionJson,
    })
    setModalOpen(true)
  }

  async function savePackage(nextForm: DesignerPackageForm) {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    const name = nextForm.name.trim()
    if (!name) {
      toast.warning('请填写包名称')
      return
    }
    setBusy('save')
    try {
      const saved = await saveRpaDesignerPackage({
        packageId: nextForm.packageId || undefined,
        workflowId,
        name,
        description: nextForm.description.trim(),
        packageType: nextForm.packageType,
        definitionJson: definitionJsonWithDesignerPackageMeta(nextForm.definitionJson || currentDefinitionJson, packageMetaFromForm(nextForm), parseDefinition),
      })
      setPackages(current => upsertDesignerPackage(current, saved))
      setModalOpen(false)
      toast.success(nextForm.packageId ? '包信息已保存' : '当前流程已保存为包')
    } catch (error) {
      toast.error(errorToMessage(error, '保存 Designer 包失败'))
    } finally {
      setBusy('')
    }
  }

  async function updatePackageDefinition(item: ProtoRpaDesignerPackage) {
    if (!workflowId) return
    setBusy(`update:${item.packageId}`)
    try {
      const packageMeta = {
        ...designerPackageMetaFromDefinition(item.definitionJson),
        updatedAt: new Date().toISOString(),
      }
      const saved = await saveRpaDesignerPackage({
        packageId: item.packageId,
        workflowId,
        name: item.name,
        description: item.description,
        packageType: normalizeDesignerPackageType(item.packageType),
        definitionJson: definitionJsonWithDesignerPackageMeta(currentDefinitionJson, packageMeta, parseDefinition),
      })
      setPackages(current => upsertDesignerPackage(current, saved))
      toast.success('包内容已更新为当前画布')
    } catch (error) {
      toast.error(errorToMessage(error, '更新 Designer 包失败'))
    } finally {
      setBusy('')
    }
  }

  async function copyPackage(item: ProtoRpaDesignerPackage) {
    setBusy(`copy:${item.packageId}`)
    try {
      const copied = await copyRpaDesignerPackage(item.packageId)
      setPackages(current => upsertDesignerPackage(current, copied))
      toast.success('包已复制')
    } catch (error) {
      toast.error(errorToMessage(error, '复制 Designer 包失败'))
    } finally {
      setBusy('')
    }
  }

  async function deletePackage() {
    if (!deleteTarget) return
    setBusy(`delete:${deleteTarget.packageId}`)
    try {
      await deleteRpaDesignerPackage(deleteTarget.packageId)
      setPackages(current => current.filter(item => item.packageId !== deleteTarget.packageId))
      setDeleteTarget(null)
      toast.success('包已删除')
    } catch (error) {
      toast.error(errorToMessage(error, '删除 Designer 包失败'))
    } finally {
      setBusy('')
    }
  }

  function exportPackage(item: ProtoRpaDesignerPackage) {
    downloadJsonFile(`designer-package-${sanitizeFileSegment(item.name || item.packageId)}.json`, designerPackageExportPayload(workflowId, [item], 'trace-rpa-designer-package'))
    toast.success('包 JSON 已导出')
  }

  function exportAllPackages() {
    if (packages.length === 0) {
      toast.warning('暂无可导出的包')
      return
    }
    downloadJsonFile(`designer-packages-${sanitizeFileSegment(workflowId)}.json`, designerPackageExportPayload(workflowId, packages, 'trace-rpa-designer-packages'))
    toast.success('包列表 JSON 已导出')
  }

  async function importPackagesFile(event: ReactChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    setBusy('import')
    try {
      const parsed = JSON.parse(await file.text()) as unknown
      const importedItems = designerPackagesFromImportFile(parsed)
      if (importedItems.length === 0) {
        toast.warning('导入文件中没有可用包')
        return
      }
      const names = new Set(packages.map(item => item.name.trim()).filter(Boolean))
      const savedItems: ProtoRpaDesignerPackage[] = []
      for (const item of importedItems) {
        const name = uniqueDesignerPackageName(item.name, names)
        names.add(name)
        const saved = await saveRpaDesignerPackage({
          workflowId,
          name,
          description: item.description,
          packageType: item.packageType,
          definitionJson: definitionJsonWithDesignerPackageMeta(item.definitionJson, item.packageMeta, parseDefinition),
        })
        savedItems.push(saved)
      }
      setPackages(current => savedItems.reduce((nextPackages, item) => upsertDesignerPackage(nextPackages, item), current))
      toast.success(`已导入 ${savedItems.length} 个包`)
    } catch (error) {
      toast.error(errorToMessage(error, '导入 Designer 包失败'))
    } finally {
      setBusy('')
    }
  }

  if (!workflowId) {
    return <EmptyDashboardState icon={<Package className="h-5 w-5" />} title="请选择工作流" description="打开一个工作流后，可保存当前流程为可复用包。" />
  }

  if (loading && packages.length === 0) {
    return <EmptyDashboardState icon={<RefreshCw className="h-5 w-5 animate-spin" />} title="正在加载包" description="正在读取当前工作流的 Designer 包。" />
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">Designer 包</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">
            {packages.length > 0 ? `当前工作流已有 ${packages.length} 个包` : '保存当前流程后可在后续模块组、节点包中复用'}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <input
            ref={packageImportInputRef}
            type="file"
            accept="application/json,.json"
            className="hidden"
            onChange={event => void importPackagesFile(event)}
          />
          <Button size="sm" variant="secondary" onClick={() => void refreshPackages(true)} loading={loading}>
            {!loading ? <RefreshCw className="h-3.5 w-3.5" /> : null}
            刷新
          </Button>
          <Button size="sm" variant="secondary" onClick={exportAllPackages} disabled={packages.length === 0 || busy === 'import'}>
            <Download className="h-3.5 w-3.5" />
            导出全部
          </Button>
          <Button size="sm" variant="secondary" onClick={() => packageImportInputRef.current?.click()} loading={busy === 'import'}>
            {busy !== 'import' ? <UploadCloud className="h-3.5 w-3.5" /> : null}
            导入 JSON
          </Button>
          <Button size="sm" onClick={openCreateModal} disabled={!workflowId}>
            <Package className="h-3.5 w-3.5" />
            保存当前流程为包
          </Button>
        </div>
      </div>

      <div className="grid gap-3 md:grid-cols-4">
        <MetricPanel label="包数量" value={String(packages.length)} hint="当前工作流" icon={<Package className="h-4 w-4" />} />
        <MetricPanel label="节点总数" value={String(totalNodeCount)} hint="包内 workflow nodes" icon={<Blocks className="h-4 w-4" />} />
        <MetricPanel label="连线总数" value={String(totalEdgeCount)} hint="包内 workflow edges" icon={<GitBranch className="h-4 w-4" />} />
        <MetricPanel label="最近更新" value={latestUpdatedAt ? formatDesignerDateTime(latestUpdatedAt).slice(0, 10) : '-'} hint={latestUpdatedAt ? formatDesignerDateTime(latestUpdatedAt) : '暂无记录'} icon={<Clock className="h-4 w-4" />} />
      </div>

      <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)]">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-4 py-3">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">包列表</div>
            <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{packages.length} 条记录</div>
          </div>
        </div>
        {packages.length === 0 ? (
          <div className="px-4 py-6">
            <EmptyDashboardState icon={<Package className="h-5 w-5" />} title="暂无包" description="点击上方按钮把当前流程保存为包。" />
          </div>
        ) : (
          <div className="divide-y divide-[var(--color-border-muted)]">
            {packages.map(item => {
              const packageMeta = designerPackageMetaFromDefinition(item.definitionJson)
              return (
              <div key={item.packageId} className="grid gap-3 px-4 py-3 xl:grid-cols-[minmax(220px,1fr)_minmax(180px,0.5fr)_minmax(160px,0.45fr)_auto]">
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="truncate text-sm font-medium text-[var(--color-text-primary)]" title={item.name}>{item.name}</span>
                    <Badge variant={designerPackageBadgeVariant(item.packageType)}>{designerPackageTypeText(item.packageType)}</Badge>
                    <Badge variant="info">v{packageMeta.version}</Badge>
                  </div>
                  <div className="mt-1 truncate font-mono text-[11px] text-[var(--color-text-muted)]">{item.packageId}</div>
                  {item.description ? <div className="mt-1 line-clamp-2 text-xs text-[var(--color-text-secondary)]">{item.description}</div> : null}
                </div>
                <div className="text-xs text-[var(--color-text-muted)]">
                  <div>{item.nodeCount} 节点 / {item.edgeCount} 连线</div>
                  <div className="mt-1 font-mono">{formatStorageBytes(item.definitionJson.length)}</div>
                  <div className="mt-1">{packageMeta.dependencies.length} 个依赖 / {designerPackageReuseScopeText(packageMeta.reuseScope)}</div>
                </div>
                <div className="text-xs text-[var(--color-text-muted)]">
                  <div>更新：{formatDesignerDateTime(item.updatedAt)}</div>
                  <div className="mt-1">创建：{formatDesignerDateTime(item.createdAt)}</div>
                </div>
                <div className="flex flex-wrap items-center justify-end gap-2">
                  <Button size="sm" variant="secondary" onClick={() => void updatePackageDefinition(item)} loading={busy === `update:${item.packageId}`}>
                    {busy !== `update:${item.packageId}` ? <Save className="h-3.5 w-3.5" /> : null}
                    更新
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => openEditModal(item)}>
                    <Pencil className="h-3.5 w-3.5" />
                    编辑
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => void copyPackage(item)} loading={busy === `copy:${item.packageId}`}>
                    {busy !== `copy:${item.packageId}` ? <Copy className="h-3.5 w-3.5" /> : null}
                    复制
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => exportPackage(item)}>
                    <Download className="h-3.5 w-3.5" />
                    导出
                  </Button>
                  <Button size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => setDeleteTarget(item)} disabled={busy === `delete:${item.packageId}`}>
                    <Trash2 className="h-3.5 w-3.5" />
                    删除
                  </Button>
                </div>
              </div>
              )
            })}
          </div>
        )}
      </div>

      <PackageSaveModal
        open={modalOpen}
        form={form}
        saving={busy === 'save'}
        onClose={() => setModalOpen(false)}
        onChange={setForm}
        onSubmit={savePackage}
      />

      <ConfirmModal
        open={Boolean(deleteTarget)}
        onClose={() => setDeleteTarget(null)}
        onConfirm={() => void deletePackage()}
        title="删除包"
        content={deleteTarget ? `确定删除「${deleteTarget.name}」吗？` : ''}
        confirmText="删除"
        danger
      />
    </div>
  )
}

export function PackageSaveModal({
  open,
  form,
  saving,
  onClose,
  onChange,
  onSubmit,
}: {
  open: boolean
  form: DesignerPackageForm
  saving: boolean
  onClose: () => void
  onChange: (form: DesignerPackageForm) => void
  onSubmit: (form: DesignerPackageForm) => Promise<void>
}) {
  const [error, setError] = useState('')

  useEffect(() => {
    if (open) setError('')
  }, [open, form.packageId])

  function patchForm(patch: Partial<DesignerPackageForm>) {
    onChange({ ...form, ...patch })
    setError('')
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!form.name.trim()) {
      setError('请填写包名称')
      return
    }
    await onSubmit(form)
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={form.packageId ? '编辑包' : '保存当前流程为包'}
      width="560px"
      footer={
        <>
          <Button type="button" variant="secondary" onClick={onClose} disabled={saving}>取消</Button>
          <Button type="submit" form="rpa-designer-package-form" loading={saving}>保存</Button>
        </>
      }
    >
      <form id="rpa-designer-package-form" className="space-y-4" onSubmit={handleSubmit}>
        {error ? (
          <div className="rounded-lg border border-[var(--color-error)]/30 bg-[var(--color-error)]/10 px-3 py-2 text-sm text-[var(--color-error)]">
            {error}
          </div>
        ) : null}
        <FormItem label="包名称" required>
          <Input value={form.name} onChange={event => patchForm({ name: event.target.value })} placeholder="例如：登录校验模块" />
        </FormItem>
        <FormItem label="类型">
          <Select value={form.packageType} onChange={event => patchForm({ packageType: normalizeDesignerPackageType(event.target.value) })} options={designerPackageTypeOptions} />
        </FormItem>
        <div className="grid gap-3 md:grid-cols-2">
          <FormItem label="版本">
            <Input value={form.packageVersion} onChange={event => patchForm({ packageVersion: event.target.value })} placeholder="例如 1.0.0" />
          </FormItem>
          <FormItem label="复用范围">
            <Select value={form.reuseScope} onChange={event => patchForm({ reuseScope: normalizeDesignerPackageReuseScope(event.target.value) })} options={packageReuseScopeOptions} />
          </FormItem>
        </div>
        <FormItem label="依赖包 ID">
          <Textarea value={form.dependenciesText} onChange={event => patchForm({ dependenciesText: event.target.value })} rows={3} placeholder="每行一个依赖包 ID；运行时仍限制当前工作流引用" />
        </FormItem>
        <FormItem label="备注">
          <Textarea value={form.description} onChange={event => patchForm({ description: event.target.value })} rows={3} placeholder="记录包的业务用途或复用范围" />
        </FormItem>
      </form>
    </Modal>
  )
}

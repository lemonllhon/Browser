import { useEffect, useMemo, useRef, useState, type ChangeEvent as ReactChangeEvent } from 'react'
import { Bell, Braces, Database, Download, FileText, Globe2, Key, Link2, MousePointer2, Plus, RefreshCw, Repeat2, RotateCw, Save, Table2, Trash2, UploadCloud, Variable, Workflow } from 'lucide-react'
import { Button, FormItem, Input, Textarea, toast } from '../../../../../shared/components'
import {
  listRpaDesignerStorageVersions,
  pruneRpaDesignerStorageVersions,
  restoreRpaDesignerStorageVersion,
  saveRpaDesignerStorageSnapshot,
} from '../../../../../shared/backend/client'
import type {
  ProtoRpaDesignerRunResult,
  ProtoRpaDesignerStorageSnapshot,
  ProtoRpaDesignerStorageVersionItem,
  ProtoRpaDesignerStorageVersionPruneFilter,
} from '../../../../../shared/ipc/rpaDesigner'
import { arrayFromUnknown, recordFromUnknown, stringFromUnknown } from '../model/configValue'
import { downloadJsonFile, sanitizeFileSegment } from '../model/download'
import { errorToMessage } from '../model/errors'
import { makeShortID } from '../model/ids'
import type { StorageVariableRow, WorkflowDefinition } from '../model/types'
import { formatDesignerDateTime, formatLogJson } from '../logs/runModel'
import { EmptyDashboardState, MetricPanel } from '../ui/DesignerPrimitives'
import {
  formatStorageEditableJson,
  maskStorageCredentials,
  normalizeStorageImportPayload,
  parseStorageJsonText,
  parseStorageJsonTextSafe,
  resolveDesignerStorage,
  storageEditorItemCount,
  storageFromImportFile,
  storageVariableRowsFromRecord,
  storageVariablesFromRows,
  storageVersionSourceText,
  summarizeClickTargetPools,
  summarizeDetailResults,
  summarizeSkuRows,
} from './storageModel'
import { StorageVersionPanel } from './StorageVersionPanel'

type DesignerStorageDetailKey = 'definitionVariables' | 'variables' | 'allVariables' | 'table' | 'loops' | 'clickTargetPools' | 'detailResults' | 'lastSkus' | 'workflows' | 'notifications' | 'waitConnections' | 'globalData' | 'credentials' | 'dataColumns'

export function StoragePanel({
  definition,
  workflowId,
  run,
  snapshot,
  loading,
  storageVersionRetention,
  onRefresh,
  onSaved,
}: {
  definition: WorkflowDefinition
  workflowId: string
  run: ProtoRpaDesignerRunResult | null
  snapshot: ProtoRpaDesignerStorageSnapshot | null
  loading: boolean
  storageVersionRetention: number
  onRefresh: () => void
  onSaved: (snapshot: ProtoRpaDesignerStorageSnapshot) => void
}) {
  const storage = useMemo(() => resolveDesignerStorage(snapshot, run), [snapshot, run])
  const storageSeed = useMemo(() => {
    const rawVariables = recordFromUnknown(storage.variables)
    const rawAllVariables = recordFromUnknown(storage.allVariables)
    return {
      variables: Object.keys(rawVariables).length > 0 ? rawVariables : definition.variables as Record<string, unknown>,
      allVariables: rawAllVariables,
      table: arrayFromUnknown(storage.table),
      loops: recordFromUnknown(storage.loops),
      clickTargetPools: Object.keys(recordFromUnknown(storage.clickTargetPools)).length > 0 ? recordFromUnknown(storage.clickTargetPools) : recordFromUnknown(rawAllVariables.__clickTargetPools),
      detailResults: arrayFromUnknown(storage.detailResults).length > 0 ? arrayFromUnknown(storage.detailResults) : arrayFromUnknown(rawAllVariables.__detailResults),
      lastSkus: arrayFromUnknown(storage.lastSkus).length > 0 ? arrayFromUnknown(storage.lastSkus) : arrayFromUnknown(rawAllVariables.__lastSkus),
      workflows: recordFromUnknown(storage.workflows),
      notifications: arrayFromUnknown(storage.notifications),
      waitConnections: recordFromUnknown(storage.waitConnections),
      globalData: recordFromUnknown(storage.globalData),
      credentials: recordFromUnknown(storage.credentials),
      dataColumns: arrayFromUnknown(storage.dataColumns),
    }
  }, [definition.variables, storage])
  const variables = storageSeed.variables
  const allVariables = storageSeed.allVariables
  const table = storageSeed.table
  const loops = storageSeed.loops
  const clickTargetPools = storageSeed.clickTargetPools
  const detailResults = storageSeed.detailResults
  const lastSkus = storageSeed.lastSkus
  const workflows = storageSeed.workflows
  const notifications = storageSeed.notifications
  const waitConnections = storageSeed.waitConnections
  const globalData = storageSeed.globalData
  const credentials = storageSeed.credentials
  const dataColumns = storageSeed.dataColumns
  const hasStorage = Boolean(snapshot?.updatedRunId || run?.variables)
  const [variableRows, setVariableRows] = useState<StorageVariableRow[]>([])
  const [tableJson, setTableJson] = useState('[]')
  const [loopsJson, setLoopsJson] = useState('{}')
  const [clickTargetPoolsJson, setClickTargetPoolsJson] = useState('{}')
  const [detailResultsJson, setDetailResultsJson] = useState('[]')
  const [lastSkusJson, setLastSkusJson] = useState('[]')
  const [workflowsJson, setWorkflowsJson] = useState('{}')
  const [notificationsJson, setNotificationsJson] = useState('[]')
  const [waitConnectionsJson, setWaitConnectionsJson] = useState('{}')
  const [globalDataJson, setGlobalDataJson] = useState('{}')
  const [credentialsJson, setCredentialsJson] = useState('{}')
  const [dataColumnsJson, setDataColumnsJson] = useState('[]')
  const [storageDirty, setStorageDirty] = useState(false)
  const [storageSaving, setStorageSaving] = useState(false)
  const [storageError, setStorageError] = useState('')
  const [storageVersions, setStorageVersions] = useState<ProtoRpaDesignerStorageVersionItem[]>([])
  const [storageVersionsLoading, setStorageVersionsLoading] = useState(false)
  const [storageVersionBusy, setStorageVersionBusy] = useState('')
  const [selectedStorageDetailKey, setSelectedStorageDetailKey] = useState<DesignerStorageDetailKey | ''>('')
  const storageImportInputRef = useRef<HTMLInputElement | null>(null)
  const [storageSaveSource, setStorageSaveSource] = useState<'manual' | 'import'>('manual')
  const [storageImporting, setStorageImporting] = useState(false)
  const storageMetricCounts = useMemo(() => ({
    variables: variableRows.filter(row => row.key.trim()).length,
    table: storageEditorItemCount(tableJson, 'array'),
    loops: storageEditorItemCount(loopsJson, 'object'),
    clickTargetPools: storageEditorItemCount(clickTargetPoolsJson, 'object'),
    detailResults: storageEditorItemCount(detailResultsJson, 'array'),
    lastSkus: storageEditorItemCount(lastSkusJson, 'array'),
    workflows: storageEditorItemCount(workflowsJson, 'object'),
    notifications: storageEditorItemCount(notificationsJson, 'array'),
    waitConnections: storageEditorItemCount(waitConnectionsJson, 'object'),
    globalData: storageEditorItemCount(globalDataJson, 'object'),
    credentials: storageEditorItemCount(credentialsJson, 'object'),
    dataColumns: storageEditorItemCount(dataColumnsJson, 'array'),
  }), [clickTargetPoolsJson, credentialsJson, dataColumnsJson, detailResultsJson, globalDataJson, lastSkusJson, loopsJson, notificationsJson, tableJson, variableRows, waitConnectionsJson, workflowsJson])
  const clickTargetPoolSummary = useMemo(() => summarizeClickTargetPools(parseStorageJsonTextSafe(clickTargetPoolsJson, 'object')), [clickTargetPoolsJson])
  const detailResultsSummary = useMemo(() => summarizeDetailResults(parseStorageJsonTextSafe(detailResultsJson, 'array')), [detailResultsJson])
  const lastSkusSummary = useMemo(() => summarizeSkuRows(parseStorageJsonTextSafe(lastSkusJson, 'array')), [lastSkusJson])
  const storageDetails = useMemo(() => ({
    definitionVariables: { title: '定义变量', description: 'workflow definition.variables', value: definition.variables || {} },
    variables: { title: '运行变量', description: '当前运行变量，不含内部 __table 等专用区域', value: variables },
    allVariables: { title: '全部变量', description: '运行上下文中的全部变量视图', value: allVariables },
    table: { title: '表格行', description: 'variables.__table', value: table },
    loops: { title: '循环状态', description: 'variables.__loops', value: loops },
    clickTargetPools: { title: '点击对象池', description: 'variables.__clickTargetPools，列表详情循环点击对象', value: clickTargetPools },
    detailResults: { title: '详情结果', description: 'variables.__detailResults，商品父级 + skus 子数组', value: detailResults },
    lastSkus: { title: 'SKU 结果', description: 'variables.__lastSkus，当前商品规格明细行', value: lastSkus },
    workflows: { title: '子流程结果', description: 'variables.__workflows', value: workflows },
    notifications: { title: '通知记录', description: 'variables.__notifications', value: notifications },
    waitConnections: { title: '等待连接', description: 'variables.__waitConnections', value: waitConnections },
    globalData: { title: '全局数据', description: 'variables.__globalData', value: globalData },
    credentials: { title: '凭据', description: 'variables.__credentials（展示时脱敏）', value: maskStorageCredentials(credentials) },
    dataColumns: { title: '数据列', description: 'variables.__dataColumns', value: dataColumns },
  }), [allVariables, clickTargetPools, credentials, dataColumns, definition.variables, detailResults, globalData, lastSkus, loops, notifications, table, variables, waitConnections, workflows])
  const selectedStorageDetail = selectedStorageDetailKey ? storageDetails[selectedStorageDetailKey] : null

  async function loadStorageVersions(showToast = false) {
    if (!workflowId) {
      setStorageVersions([])
      return
    }
    setStorageVersionsLoading(true)
    try {
      const versions = await listRpaDesignerStorageVersions(workflowId, 50)
      setStorageVersions(versions)
      if (showToast) toast.success('存储版本已刷新')
    } catch (error) {
      toast.error(errorToMessage(error, '加载存储版本失败'))
    } finally {
      setStorageVersionsLoading(false)
    }
  }

  function resetEditor() {
    setVariableRows(storageVariableRowsFromRecord(variables))
    setTableJson(formatStorageEditableJson(table))
    setLoopsJson(formatStorageEditableJson(loops))
    setClickTargetPoolsJson(formatStorageEditableJson(clickTargetPools))
    setDetailResultsJson(formatStorageEditableJson(detailResults))
    setLastSkusJson(formatStorageEditableJson(lastSkus))
    setWorkflowsJson(formatStorageEditableJson(workflows))
    setNotificationsJson(formatStorageEditableJson(notifications))
    setWaitConnectionsJson(formatStorageEditableJson(waitConnections))
    setGlobalDataJson(formatStorageEditableJson(globalData))
    setCredentialsJson(formatStorageEditableJson(credentials))
    setDataColumnsJson(formatStorageEditableJson(dataColumns))
    setStorageDirty(false)
    setStorageSaveSource('manual')
    setStorageError('')
  }

  useEffect(() => {
    resetEditor()
  }, [storageSeed])

  useEffect(() => {
    void loadStorageVersions()
  }, [workflowId])

  function updateVariableRow(rowId: string, patch: Partial<StorageVariableRow>) {
    setVariableRows(rows => rows.map(row => row.id === rowId ? { ...row, ...patch } : row))
    setStorageDirty(true)
    setStorageSaveSource('manual')
    setStorageError('')
  }

  function addVariableRow() {
    setVariableRows(rows => [...rows, { id: makeShortID('storage-var'), key: '', valueText: '""' }])
    setStorageDirty(true)
    setStorageSaveSource('manual')
    setStorageError('')
  }

  function deleteVariableRow(rowId: string) {
    setVariableRows(rows => rows.filter(row => row.id !== rowId))
    setStorageDirty(true)
    setStorageSaveSource('manual')
    setStorageError('')
  }

  function updateJsonEditor(setter: (value: string) => void, value: string) {
    setter(value)
    setStorageDirty(true)
    setStorageSaveSource('manual')
    setStorageError('')
  }

  function markStorageEditorDirty() {
    setStorageDirty(true)
    setStorageSaveSource('manual')
    setStorageError('')
  }

  function toggleStorageDetail(key: DesignerStorageDetailKey) {
    setSelectedStorageDetailKey(current => current === key ? '' : key)
  }

  function clearStorageSection(key: DesignerStorageDetailKey, confirm = true) {
    if (key === 'definitionVariables' || key === 'allVariables') {
      toast.warning(`${storageDetails[key].title} 是只读视图，不能在存储页清空`)
      return
    }
    if (confirm && !window.confirm(`确定清空「${storageDetails[key].title}」吗？保存存储后会写入当前工作流。`)) return
    switch (key) {
      case 'variables':
        setVariableRows([])
        break
      case 'table':
        setTableJson('[]')
        break
      case 'loops':
        setLoopsJson('{}')
        break
      case 'clickTargetPools':
        setClickTargetPoolsJson('{}')
        break
      case 'detailResults':
        setDetailResultsJson('[]')
        break
      case 'lastSkus':
        setLastSkusJson('[]')
        break
      case 'workflows':
        setWorkflowsJson('{}')
        break
      case 'notifications':
        setNotificationsJson('[]')
        break
      case 'waitConnections':
        setWaitConnectionsJson('{}')
        break
      case 'globalData':
        setGlobalDataJson('{}')
        break
      case 'credentials':
        setCredentialsJson('{}')
        break
      case 'dataColumns':
        setDataColumnsJson('[]')
        break
    }
    markStorageEditorDirty()
  }

  function clearSelectedStorageSection() {
    if (!selectedStorageDetailKey) {
      toast.warning('请先选择一个可编辑的存储卡片，或直接清空全部')
      return
    }
    clearStorageSection(selectedStorageDetailKey)
  }

  function clearAllStorageSections() {
    if (!window.confirm('确定清空当前工作流的所有可编辑存储数据吗？保存存储后会写入空存储。')) return
    setVariableRows([])
    setTableJson('[]')
    setLoopsJson('{}')
    setClickTargetPoolsJson('{}')
    setDetailResultsJson('[]')
    setLastSkusJson('[]')
    setWorkflowsJson('{}')
    setNotificationsJson('[]')
    setWaitConnectionsJson('{}')
    setGlobalDataJson('{}')
    setCredentialsJson('{}')
    setDataColumnsJson('[]')
    setSelectedStorageDetailKey('')
    markStorageEditorDirty()
  }

  function buildStorageFromEditor(): Record<string, unknown> {
    return {
      variables: storageVariablesFromRows(variableRows),
      table: parseStorageJsonText(tableJson, '数据表', 'array'),
      loops: parseStorageJsonText(loopsJson, '循环状态', 'object'),
      clickTargetPools: parseStorageJsonText(clickTargetPoolsJson, '点击对象池', 'object'),
      detailResults: parseStorageJsonText(detailResultsJson, '详情结果', 'array'),
      lastSkus: parseStorageJsonText(lastSkusJson, 'SKU 结果', 'array'),
      workflows: parseStorageJsonText(workflowsJson, '子流程结果', 'object'),
      notifications: parseStorageJsonText(notificationsJson, '通知记录', 'array'),
      waitConnections: parseStorageJsonText(waitConnectionsJson, '等待连接', 'object'),
      globalData: parseStorageJsonText(globalDataJson, '全局数据', 'object'),
      credentials: parseStorageJsonText(credentialsJson, '凭据', 'object'),
      dataColumns: parseStorageJsonText(dataColumnsJson, '数据列', 'array'),
    }
  }

  function applyStorageToEditor(nextStorage: Record<string, unknown>, source: 'manual' | 'import') {
    const normalized = normalizeStorageImportPayload(nextStorage)
    setVariableRows(storageVariableRowsFromRecord(recordFromUnknown(normalized.variables)))
    setTableJson(formatStorageEditableJson(arrayFromUnknown(normalized.table)))
    setLoopsJson(formatStorageEditableJson(recordFromUnknown(normalized.loops)))
    setClickTargetPoolsJson(formatStorageEditableJson(recordFromUnknown(normalized.clickTargetPools)))
    setDetailResultsJson(formatStorageEditableJson(arrayFromUnknown(normalized.detailResults)))
    setLastSkusJson(formatStorageEditableJson(arrayFromUnknown(normalized.lastSkus)))
    setWorkflowsJson(formatStorageEditableJson(recordFromUnknown(normalized.workflows)))
    setNotificationsJson(formatStorageEditableJson(arrayFromUnknown(normalized.notifications)))
    setWaitConnectionsJson(formatStorageEditableJson(recordFromUnknown(normalized.waitConnections)))
    setGlobalDataJson(formatStorageEditableJson(recordFromUnknown(normalized.globalData)))
    setCredentialsJson(formatStorageEditableJson(recordFromUnknown(normalized.credentials)))
    setDataColumnsJson(formatStorageEditableJson(arrayFromUnknown(normalized.dataColumns)))
    setStorageDirty(true)
    setStorageSaveSource(source)
    setStorageError('')
  }

  function exportStorage() {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    try {
      const nextStorage = buildStorageFromEditor()
      downloadJsonFile(`designer-storage-${sanitizeFileSegment(workflowId)}.json`, {
        schemaVersion: 1,
        kind: 'trace-rpa-designer-storage',
        workflowId,
        exportedAt: new Date().toISOString(),
        storage: nextStorage,
      })
      toast.success('Designer 存储已导出')
    } catch (error) {
      const message = errorToMessage(error, '导出 Designer 存储失败')
      setStorageError(message)
      toast.error(message)
    }
  }

  async function importStorageFile(event: ReactChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    setStorageImporting(true)
    try {
      const text = await file.text()
      const parsed = JSON.parse(text) as unknown
      applyStorageToEditor(storageFromImportFile(parsed), 'import')
      toast.success('存储文件已载入，请确认后保存')
    } catch (error) {
      const message = errorToMessage(error, '导入 Designer 存储失败')
      setStorageError(message)
      toast.error(message)
    } finally {
      setStorageImporting(false)
    }
  }

  async function saveStorage() {
    if (!workflowId) {
      toast.error('请先打开一个工作流')
      return
    }
    setStorageSaving(true)
    setStorageError('')
    try {
      const nextStorage = buildStorageFromEditor()
      const saved = await saveRpaDesignerStorageSnapshot(workflowId, nextStorage, storageSaveSource)
      onSaved(saved)
      setStorageDirty(false)
      setStorageSaveSource('manual')
      void loadStorageVersions()
      toast.success('Designer 存储已保存')
    } catch (error) {
      const message = errorToMessage(error, '保存 Designer 存储失败')
      setStorageError(message)
      toast.error(message)
    } finally {
      setStorageSaving(false)
    }
  }

  async function restoreStorageVersion(versionId: string) {
    if (!workflowId || !versionId) return
    setStorageVersionBusy(`restore:${versionId}`)
    try {
      const restored = await restoreRpaDesignerStorageVersion(workflowId, versionId)
      onSaved(restored)
      setStorageDirty(false)
      await loadStorageVersions()
      toast.success('存储版本已回滚')
    } catch (error) {
      toast.error(errorToMessage(error, '回滚存储版本失败'))
    } finally {
      setStorageVersionBusy('')
    }
  }

  async function pruneStorageVersions(filter: ProtoRpaDesignerStorageVersionPruneFilter = {}) {
    if (!workflowId) return
    const source = filter.source && filter.source !== 'all' ? filter.source : ''
    const before = stringFromUnknown(filter.before)
    const clearAll = filter.keep === 0 && !source && !before
    if (clearAll && !window.confirm('确定彻底删除当前工作流的所有存储版本吗？此操作不受存储版本保留数量限制，且无法撤销。')) return
    const conditional = Boolean(source || before)
    setStorageVersionBusy(conditional ? 'advanced-prune' : 'prune')
    try {
      const deleted = await pruneRpaDesignerStorageVersions(workflowId, { keep: clearAll ? 0 : storageVersionRetention, source, before })
      await loadStorageVersions()
      const conditionText = [
        source ? `来源：${storageVersionSourceText(source)}` : '',
        before ? `早于：${formatDesignerDateTime(before)}` : '',
      ].filter(Boolean).join(' / ')
      toast.success(
        conditional
          ? (deleted > 0 ? `已按条件清理 ${deleted} 条存储版本（${conditionText}）` : `没有符合条件的存储版本（${conditionText}）`)
          : (deleted > 0 ? `已清空 ${deleted} 条存储版本` : '没有可清空的存储版本'),
      )
    } catch (error) {
      toast.error(errorToMessage(error, '清理存储版本失败'))
    } finally {
      setStorageVersionBusy('')
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">Designer 存储</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">
            {snapshot?.updatedAt ? `最新快照：${formatDesignerDateTime(snapshot.updatedAt)} / ${snapshot.updatedRunId || '-'}` : '运行 workflow 或手动保存后会生成可持久化快照'}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <input
            ref={storageImportInputRef}
            type="file"
            accept="application/json,.json"
            className="hidden"
            onChange={event => void importStorageFile(event)}
          />
          <Button size="sm" variant="secondary" onClick={exportStorage} disabled={!workflowId || storageSaving || storageImporting}>
            <Download className="h-3.5 w-3.5" />
            导出 JSON
          </Button>
          <Button size="sm" variant="secondary" onClick={() => storageImportInputRef.current?.click()} loading={storageImporting} disabled={!workflowId || storageSaving}>
            {!storageImporting ? <UploadCloud className="h-3.5 w-3.5" /> : null}
            导入 JSON
          </Button>
          <Button size="sm" variant="secondary" onClick={resetEditor} disabled={!storageDirty || storageSaving}>
            <RotateCw className="h-3.5 w-3.5" />
            重置
          </Button>
          <Button size="sm" variant="secondary" onClick={onRefresh} loading={loading} disabled={storageSaving}>
            {!loading ? <RefreshCw className="h-3.5 w-3.5" /> : null}
            刷新
          </Button>
          <Button
            size="sm"
            variant="secondary"
            onClick={clearSelectedStorageSection}
            disabled={!selectedStorageDetailKey || selectedStorageDetailKey === 'definitionVariables' || selectedStorageDetailKey === 'allVariables' || storageSaving}
            title={selectedStorageDetail ? `清空 ${selectedStorageDetail.title}` : '选择卡片后清空当前存储区'}
          >
            <Trash2 className="h-3.5 w-3.5" />
            清空当前
          </Button>
          <Button size="sm" variant="danger" onClick={clearAllStorageSections} disabled={storageSaving}>
            <Trash2 className="h-3.5 w-3.5" />
            清空全部
          </Button>
          <Button size="sm" onClick={() => void saveStorage()} loading={storageSaving} disabled={!storageDirty || !workflowId}>
            {!storageSaving ? <Save className="h-3.5 w-3.5" /> : null}
            保存存储
          </Button>
        </div>
      </div>

      <div className="grid gap-3 md:grid-cols-3 xl:grid-cols-6">
        <MetricPanel label="定义变量" value={String(Object.keys(definition.variables || {}).length)} hint="workflow variables" icon={<Database className="h-4 w-4" />} active={selectedStorageDetailKey === 'definitionVariables'} onClick={() => toggleStorageDetail('definitionVariables')} />
        <MetricPanel label="运行变量" value={String(storageMetricCounts.variables)} hint={`${Object.keys(allVariables).length} total`} icon={<Variable className="h-4 w-4" />} active={selectedStorageDetailKey === 'variables'} onClick={() => toggleStorageDetail('variables')} />
        <MetricPanel label="表格行" value={String(storageMetricCounts.table)} hint="variables.__table" icon={<Table2 className="h-4 w-4" />} active={selectedStorageDetailKey === 'table'} onClick={() => toggleStorageDetail('table')} />
        <MetricPanel label="循环状态" value={String(storageMetricCounts.loops)} hint="variables.__loops" icon={<Repeat2 className="h-4 w-4" />} active={selectedStorageDetailKey === 'loops'} onClick={() => toggleStorageDetail('loops')} />
        <MetricPanel label="点击对象池" value={String(clickTargetPoolSummary.totalTargets)} hint={`${clickTargetPoolSummary.poolCount} 池 / 当前 ${clickTargetPoolSummary.currentIndex}/${clickTargetPoolSummary.totalTargets} / 失败 ${clickTargetPoolSummary.failed}`} icon={<MousePointer2 className="h-4 w-4" />} active={selectedStorageDetailKey === 'clickTargetPools'} onClick={() => toggleStorageDetail('clickTargetPools')} />
        <MetricPanel label="详情结果" value={String(detailResultsSummary.itemCount)} hint={`${detailResultsSummary.skuCount} SKU / 禁用 ${detailResultsSummary.disabledCount}`} icon={<FileText className="h-4 w-4" />} active={selectedStorageDetailKey === 'detailResults'} onClick={() => toggleStorageDetail('detailResults')} />
        <MetricPanel label="SKU 结果" value={String(lastSkusSummary.rowCount)} hint={`禁用 ${lastSkusSummary.disabledCount} / 字段 ${lastSkusSummary.fieldCount}`} icon={<Table2 className="h-4 w-4" />} active={selectedStorageDetailKey === 'lastSkus'} onClick={() => toggleStorageDetail('lastSkus')} />
        <MetricPanel label="子流程" value={String(storageMetricCounts.workflows)} hint="variables.__workflows" icon={<Workflow className="h-4 w-4" />} active={selectedStorageDetailKey === 'workflows'} onClick={() => toggleStorageDetail('workflows')} />
        <MetricPanel label="通知记录" value={String(storageMetricCounts.notifications)} hint="variables.__notifications" icon={<Bell className="h-4 w-4" />} active={selectedStorageDetailKey === 'notifications'} onClick={() => toggleStorageDetail('notifications')} />
        <MetricPanel label="等待连接" value={String(storageMetricCounts.waitConnections)} hint="variables.__waitConnections" icon={<Link2 className="h-4 w-4" />} active={selectedStorageDetailKey === 'waitConnections'} onClick={() => toggleStorageDetail('waitConnections')} />
        <MetricPanel label="全局数据" value={String(storageMetricCounts.globalData)} hint="variables.__globalData" icon={<Globe2 className="h-4 w-4" />} active={selectedStorageDetailKey === 'globalData'} onClick={() => toggleStorageDetail('globalData')} />
        <MetricPanel label="凭据" value={String(storageMetricCounts.credentials)} hint="variables.__credentials" icon={<Key className="h-4 w-4" />} active={selectedStorageDetailKey === 'credentials'} onClick={() => toggleStorageDetail('credentials')} />
        <MetricPanel label="数据列" value={String(storageMetricCounts.dataColumns)} hint="data columns" icon={<Braces className="h-4 w-4" />} active={selectedStorageDetailKey === 'dataColumns'} onClick={() => toggleStorageDetail('dataColumns')} />
      </div>

      <StorageEditorPanel
        selectedKey={selectedStorageDetailKey}
        selectedDetail={selectedStorageDetail}
        variableRows={variableRows}
        tableJson={tableJson}
        loopsJson={loopsJson}
        clickTargetPoolsJson={clickTargetPoolsJson}
        detailResultsJson={detailResultsJson}
        lastSkusJson={lastSkusJson}
        workflowsJson={workflowsJson}
        notificationsJson={notificationsJson}
        waitConnectionsJson={waitConnectionsJson}
        globalDataJson={globalDataJson}
        credentialsJson={credentialsJson}
        dataColumnsJson={dataColumnsJson}
        onAddVariable={addVariableRow}
        onDeleteVariable={deleteVariableRow}
        onChangeVariable={updateVariableRow}
        onChangeJson={updateJsonEditor}
        setTableJson={setTableJson}
        setLoopsJson={setLoopsJson}
        setClickTargetPoolsJson={setClickTargetPoolsJson}
        setDetailResultsJson={setDetailResultsJson}
        setLastSkusJson={setLastSkusJson}
        setWorkflowsJson={setWorkflowsJson}
        setNotificationsJson={setNotificationsJson}
        setWaitConnectionsJson={setWaitConnectionsJson}
        setGlobalDataJson={setGlobalDataJson}
        setCredentialsJson={setCredentialsJson}
        setDataColumnsJson={setDataColumnsJson}
      />

      <StorageVersionPanel
        versions={storageVersions}
        loading={storageVersionsLoading}
        busy={storageVersionBusy}
        retention={storageVersionRetention}
        onRefresh={() => void loadStorageVersions(true)}
        onRestore={versionId => void restoreStorageVersion(versionId)}
        onPrune={filter => void pruneStorageVersions(filter)}
      />

      {storageError ? (
        <div className="rounded-md border border-[var(--color-error)]/30 bg-[var(--color-error)]/10 px-3 py-2 text-xs text-[var(--color-error)]">
          {storageError}
        </div>
      ) : null}

      {!hasStorage ? (
        <EmptyDashboardState icon={<Database className="h-5 w-5" />} title="暂无持久化快照" description="可以先编辑并保存变量/表格作为初始存储；下一次试运行会从这里读取。" />
      ) : null}
    </div>
  )
}

function StorageEditorPanel({
  selectedKey,
  selectedDetail,
  variableRows,
  tableJson,
  loopsJson,
  clickTargetPoolsJson,
  detailResultsJson,
  lastSkusJson,
  workflowsJson,
  notificationsJson,
  waitConnectionsJson,
  globalDataJson,
  credentialsJson,
  dataColumnsJson,
  onAddVariable,
  onDeleteVariable,
  onChangeVariable,
  onChangeJson,
  setTableJson,
  setLoopsJson,
  setClickTargetPoolsJson,
  setDetailResultsJson,
  setLastSkusJson,
  setWorkflowsJson,
  setNotificationsJson,
  setWaitConnectionsJson,
  setGlobalDataJson,
  setCredentialsJson,
  setDataColumnsJson,
}: {
  selectedKey: DesignerStorageDetailKey | ''
  selectedDetail: { title: string; description: string; value: unknown } | null
  variableRows: StorageVariableRow[]
  tableJson: string
  loopsJson: string
  clickTargetPoolsJson: string
  detailResultsJson: string
  lastSkusJson: string
  workflowsJson: string
  notificationsJson: string
  waitConnectionsJson: string
  globalDataJson: string
  credentialsJson: string
  dataColumnsJson: string
  onAddVariable: () => void
  onDeleteVariable: (rowId: string) => void
  onChangeVariable: (rowId: string, patch: Partial<StorageVariableRow>) => void
  onChangeJson: (setter: (value: string) => void, value: string) => void
  setTableJson: (value: string) => void
  setLoopsJson: (value: string) => void
  setClickTargetPoolsJson: (value: string) => void
  setDetailResultsJson: (value: string) => void
  setLastSkusJson: (value: string) => void
  setWorkflowsJson: (value: string) => void
  setNotificationsJson: (value: string) => void
  setWaitConnectionsJson: (value: string) => void
  setGlobalDataJson: (value: string) => void
  setCredentialsJson: (value: string) => void
  setDataColumnsJson: (value: string) => void
}) {
  const variableEditor = (
    <StorageVariableEditor rows={variableRows} onAdd={onAddVariable} onDelete={onDeleteVariable} onChange={onChangeVariable} />
  )
  const editors = {
    table: <StorageEditableJsonPanel title="数据表" description="数组 JSON，写入 variables.__table" value={tableJson} onChange={value => onChangeJson(setTableJson, value)} />,
    loops: <StorageEditableJsonPanel title="循环状态" description="对象 JSON，写入 variables.__loops" value={loopsJson} onChange={value => onChangeJson(setLoopsJson, value)} />,
    clickTargetPools: <StorageEditableJsonPanel title="点击对象池" description="对象 JSON，写入 variables.__clickTargetPools；用于详情页循环点击调试" value={clickTargetPoolsJson} onChange={value => onChangeJson(setClickTargetPoolsJson, value)} />,
    detailResults: <StorageEditableJsonPanel title="详情结果" description="数组 JSON，写入 variables.__detailResults；商品父级字段和 skus 子数组" value={detailResultsJson} onChange={value => onChangeJson(setDetailResultsJson, value)} />,
    lastSkus: <StorageEditableJsonPanel title="SKU 结果" description="数组 JSON，写入 variables.__lastSkus；当前商品规格组合明细" value={lastSkusJson} onChange={value => onChangeJson(setLastSkusJson, value)} />,
    workflows: <StorageEditableJsonPanel title="子流程结果" description="对象 JSON，写入 variables.__workflows" value={workflowsJson} onChange={value => onChangeJson(setWorkflowsJson, value)} />,
    notifications: <StorageEditableJsonPanel title="通知记录" description="数组 JSON，写入 variables.__notifications" value={notificationsJson} onChange={value => onChangeJson(setNotificationsJson, value)} />,
    waitConnections: <StorageEditableJsonPanel title="等待连接" description="对象 JSON，写入 variables.__waitConnections" value={waitConnectionsJson} onChange={value => onChangeJson(setWaitConnectionsJson, value)} />,
    globalData: <StorageEditableJsonPanel title="全局数据" description="对象 JSON，写入 variables.__globalData" value={globalDataJson} onChange={value => onChangeJson(setGlobalDataJson, value)} />,
    credentials: <StorageEditableJsonPanel title="凭据" description="对象 JSON，写入 variables.__credentials；保存时本地加密，运行历史脱敏落库" value={credentialsJson} onChange={value => onChangeJson(setCredentialsJson, value)} />,
    dataColumns: <StorageEditableJsonPanel title="数据列" description="数组 JSON，写入 variables.__dataColumns" value={dataColumnsJson} onChange={value => onChangeJson(setDataColumnsJson, value)} />,
  }

  if (selectedKey === 'definitionVariables' || selectedKey === 'allVariables') {
    return selectedDetail ? <StorageJsonPanel title={selectedDetail.title} description={`${selectedDetail.description}（只读视图）`} value={selectedDetail.value} /> : null
  }

  if (selectedKey === 'variables') return variableEditor
  if (selectedKey && selectedKey in editors) return editors[selectedKey as keyof typeof editors]

  return (
    <div className="space-y-3">
      <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-4 py-3">
        <div className="text-sm font-semibold text-[var(--color-text-primary)]">全部存储</div>
        <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">未选择卡片时显示所有可编辑存储区；点击上方卡片可只编辑对应区域。</div>
      </div>
      <div className="grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        {variableEditor}
        <div className="space-y-3">
          {editors.table}
          {editors.loops}
          {editors.clickTargetPools}
          {editors.detailResults}
          {editors.lastSkus}
          {editors.workflows}
          {editors.globalData}
          {editors.credentials}
          {editors.dataColumns}
          {editors.notifications}
          {editors.waitConnections}
        </div>
      </div>
    </div>
  )
}

function StorageVariableEditor({
  rows,
  onAdd,
  onDelete,
  onChange,
}: {
  rows: StorageVariableRow[]
  onAdd: () => void
  onDelete: (rowId: string) => void
  onChange: (rowId: string, patch: Partial<StorageVariableRow>) => void
}) {
  return (
    <div className="min-w-0 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)]">
      <div className="flex items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-4 py-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">变量</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">保存后作为下一次试运行的初始变量</div>
        </div>
        <Button size="sm" variant="secondary" onClick={onAdd}>
          <Plus className="h-3.5 w-3.5" />
          添加变量
        </Button>
      </div>
      <div className="max-h-[540px] space-y-3 overflow-auto px-4 py-3">
        {rows.length === 0 ? (
          <div className="rounded-md bg-[var(--color-bg-secondary)] px-3 py-6 text-center text-xs text-[var(--color-text-muted)]">暂无变量</div>
        ) : rows.map(row => (
          <div key={row.id} className="grid gap-2 rounded-md border border-[var(--color-border-muted)] p-3 lg:grid-cols-[minmax(120px,0.45fr)_minmax(0,1fr)_40px]">
            <FormItem label="变量名">
              <Input value={row.key} placeholder="例如 orderId" onChange={event => onChange(row.id, { key: event.target.value })} />
            </FormItem>
            <FormItem label="值（JSON）">
              <Textarea className="min-h-[72px] font-mono text-xs" value={row.valueText} placeholder={`"文本"、123、true、{"key":"value"}`} onChange={event => onChange(row.id, { valueText: event.target.value })} />
            </FormItem>
            <Button size="sm" variant="ghost" className="self-end text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => onDelete(row.id)} title="删除变量">
              <Trash2 className="h-3.5 w-3.5" />
            </Button>
          </div>
        ))}
      </div>
    </div>
  )
}

function StorageEditableJsonPanel({
  title,
  description,
  value,
  onChange,
}: {
  title: string
  description: string
  value: string
  onChange: (value: string) => void
}) {
  return (
    <div className="min-w-0 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)]">
      <div className="border-b border-[var(--color-border-muted)] px-4 py-3">
        <div className="text-sm font-semibold text-[var(--color-text-primary)]">{title}</div>
        <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{description}</div>
      </div>
      <Textarea className="min-h-[112px] rounded-none border-0 bg-transparent font-mono text-xs focus:border-transparent focus:ring-0" value={value} onChange={event => onChange(event.target.value)} spellCheck={false} />
    </div>
  )
}

export function StorageJsonPanel({ title, value, description = '' }: { title: string; value: unknown; description?: string }) {
  return (
    <div className="min-w-0 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)]">
      <div className="border-b border-[var(--color-border-muted)] px-4 py-3">
        <div className="text-sm font-semibold text-[var(--color-text-primary)]">{title}</div>
        {description ? <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{description}</div> : null}
      </div>
      <pre className="max-h-56 overflow-auto whitespace-pre-wrap break-words px-4 py-3 font-mono text-[11px] leading-5 text-[var(--color-text-secondary)]">
        {formatLogJson(value)}
      </pre>
    </div>
  )
}

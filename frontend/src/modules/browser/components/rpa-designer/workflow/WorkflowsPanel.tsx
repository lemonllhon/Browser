import { useEffect, useRef, useState, type ChangeEvent as ReactChangeEvent } from 'react'
import {
  ArrowLeftRight,
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  CircleDot,
  Copy,
  Download,
  Eraser,
  Eye,
  History,
  Pencil,
  Plus,
  RefreshCw,
  RotateCw,
  Sparkles,
  Square,
  Trash2,
  Workflow,
} from 'lucide-react'
import { Badge, Button } from '../../../../../shared/components'
import type {
  ProtoRpaDesignerRecorderEvent,
  ProtoRpaDesignerRunResult,
  ProtoRpaDesignerStorageSnapshot,
  ProtoRpaDesignerWorkflowVersionItem,
  ProtoRpaElementSelectorResult,
  ProtoRpaWorkflow,
} from '../../../../../shared/backend/client'
import { DesignerCanvas, type DesignerCanvasProps } from '../canvas/DesignerCanvas'
import {
  designerWorkflowVersionBadgeVariant,
  designerWorkflowVersionStatusText,
  formatDesignerDateTime,
} from '../logs/runModel'
import type { DefinitionChangeHandler, WorkflowDefinition } from '../model/types'
import { EmptyDashboardState } from '../ui/DesignerPrimitives'
import { WorkflowDetailModal } from './WorkflowDetailModal'
import { WorkflowTransferModal } from './WorkflowTransferModal'
import type { RecorderState } from './types'

export function WorkflowsPanel({
  workflows,
  loading,
  activeWorkflow,
  definition,
  designerRun,
  designerStorage,
  workflowVersions,
  workflowVersionsLoading,
  selectedNodeId,
  connectSourceId,
  runtimeProfileId,
  onAddSelectorHistory,
  actionBusy,
  onOpenWorkflow,
  onCreate,
  onDuplicate,
  onDelete,
  onApplyEcommerceTemplate,
  onExportWorkflow,
  onExportAllWorkflows,
  onExportDesignerBundle,
  onImportWorkflows,
  onImportDesignerBundle,
  onRefreshWorkflowVersions,
  onSaveWorkflowDraftVersion,
  onPublishWorkflowVersion,
  onRestoreWorkflowVersion,
  onCopyWorkflowVersion,
  onDeleteWorkflowVersion,
  onDefinitionChange,
  onUndo,
  onRedo,
  onSelectNode,
  onSelectedNodeIdsChange,
  onConnectSourceChange,
  onRunNode,
  workflowImportBusy,
  recorder,
  recorderBusy,
  onStartRecorder,
  onStopRecorder,
  onRefreshRecorder,
  onClearRecorder,
  onAppendRecorderEvents,
  bundleBusy,
  blockTemplates,
  blockEditLayouts,
  blockTemplateFor,
  normalizeBlockType,
  controlFlowBlockTypes,
  assistantPreview,
  assistantStatus,
  focusedAssistantChangeId,
  recordedEventId,
  workflowNodeDraftFromRecordedEvent,
  recorderEventTypeText,
  recorderEventTargetText,
  parseWorkflowDefinition,
  createStarterDefinition,
}: {
  workflows: ProtoRpaWorkflow[]
  loading: boolean
  activeWorkflow: ProtoRpaWorkflow | null
  definition: WorkflowDefinition
  designerRun: ProtoRpaDesignerRunResult | null
  designerStorage: ProtoRpaDesignerStorageSnapshot | null
  workflowVersions: ProtoRpaDesignerWorkflowVersionItem[]
  workflowVersionsLoading: boolean
  selectedNodeId: string
  connectSourceId: string
  runtimeProfileId?: string
  onAddSelectorHistory?: (items: ProtoRpaElementSelectorResult[]) => void
  actionBusy: string
  onOpenWorkflow: (workflow: ProtoRpaWorkflow) => void
  onCreate: () => void
  onDuplicate: (workflow: ProtoRpaWorkflow) => void
  onDelete: (workflow: ProtoRpaWorkflow) => void
  onApplyEcommerceTemplate: () => void
  onExportWorkflow: (workflow: ProtoRpaWorkflow) => void
  onExportAllWorkflows: () => void
  onExportDesignerBundle: () => void
  onImportWorkflows: (file: File) => Promise<void>
  onImportDesignerBundle: (file: File) => Promise<void>
  onRefreshWorkflowVersions: () => void
  onSaveWorkflowDraftVersion: () => void
  onPublishWorkflowVersion: () => void
  onRestoreWorkflowVersion: (version: ProtoRpaDesignerWorkflowVersionItem) => void
  onCopyWorkflowVersion: (version: ProtoRpaDesignerWorkflowVersionItem) => void
  onDeleteWorkflowVersion: (version: ProtoRpaDesignerWorkflowVersionItem) => void
  onDefinitionChange: DefinitionChangeHandler
  onUndo: () => void
  onRedo: () => void
  onSelectNode: (nodeId: string) => void
  onSelectedNodeIdsChange: (nodeIds: string[]) => void
  onConnectSourceChange: (nodeId: string) => void
  onRunNode: (nodeId: string) => void
  workflowImportBusy: boolean
  recorder: RecorderState
  recorderBusy: boolean
  onStartRecorder: () => void
  onStopRecorder: () => void
  onRefreshRecorder: () => void
  onClearRecorder: () => void
  onAppendRecorderEvents: () => void
  bundleBusy: boolean
  blockTemplates: DesignerCanvasProps['blockTemplates']
  blockEditLayouts: DesignerCanvasProps['blockEditLayouts']
  blockTemplateFor: DesignerCanvasProps['blockTemplateFor']
  normalizeBlockType: DesignerCanvasProps['normalizeBlockType']
  controlFlowBlockTypes: DesignerCanvasProps['controlFlowBlockTypes']
  assistantPreview?: DesignerCanvasProps['assistantPreview']
  assistantStatus?: DesignerCanvasProps['assistantStatus']
  focusedAssistantChangeId?: string
  recordedEventId: (event: ProtoRpaDesignerRecorderEvent, index: number) => string
  workflowNodeDraftFromRecordedEvent: (event: ProtoRpaDesignerRecorderEvent) => unknown
  recorderEventTypeText: (type: string) => string
  recorderEventTargetText: (event: ProtoRpaDesignerRecorderEvent) => string
  parseWorkflowDefinition: (value: string) => WorkflowDefinition
  createStarterDefinition: () => WorkflowDefinition
}) {
  const [workflowListCollapsed, setWorkflowListCollapsed] = useState(false)
  const workspaceHeightClass = activeWorkflow ? 'h-[calc(100vh-230px)] min-h-[660px]' : 'h-[640px]'

  useEffect(() => {
    setWorkflowListCollapsed(false)
  }, [activeWorkflow?.workflowId])

  if (loading) {
    return <EmptyDashboardState icon={<RefreshCw className="h-5 w-5 animate-spin" />} title="正在加载工作流" description="正在读取 SQLite 中的 RPA 工作流目录。" />
  }

  return (
    <div className={['flex min-h-0 flex-col gap-2 overflow-hidden', workspaceHeightClass].join(' ')}>
      {activeWorkflow ? (
        <div className="grid shrink-0 gap-2 xl:grid-cols-2">
          <RecorderWorkflowPanel
            recorder={recorder}
            busy={recorderBusy}
            compact
            onStart={onStartRecorder}
            onStop={onStopRecorder}
            onRefresh={onRefreshRecorder}
            onClear={onClearRecorder}
            onAppend={onAppendRecorderEvents}
            recordedEventId={recordedEventId}
            workflowNodeDraftFromRecordedEvent={workflowNodeDraftFromRecordedEvent}
            recorderEventTypeText={recorderEventTypeText}
            recorderEventTargetText={recorderEventTargetText}
          />
          <WorkflowVersionPanel
            versions={workflowVersions}
            loading={workflowVersionsLoading}
            actionBusy={actionBusy}
            compact
            onRefresh={onRefreshWorkflowVersions}
            onSaveDraft={onSaveWorkflowDraftVersion}
            onPublish={onPublishWorkflowVersion}
            onRestore={onRestoreWorkflowVersion}
            onCopy={onCopyWorkflowVersion}
            onDelete={onDeleteWorkflowVersion}
          />
        </div>
      ) : null}
      <div className={[
        'grid min-h-0 flex-1 items-stretch gap-2',
        workflowListCollapsed
          ? 'lg:grid-cols-[64px_minmax(0,1fr)]'
          : 'lg:grid-cols-[218px_minmax(0,1fr)]',
      ].join(' ')}>
        <WorkflowListPanel
          workflows={workflows}
          activeWorkflow={activeWorkflow}
          collapsed={workflowListCollapsed}
          onToggleCollapsed={() => setWorkflowListCollapsed(current => !current)}
          actionBusy={actionBusy}
          onOpenWorkflow={onOpenWorkflow}
          onCreate={onCreate}
          onDuplicate={onDuplicate}
          onDelete={onDelete}
          onApplyEcommerceTemplate={onApplyEcommerceTemplate}
          onExportWorkflow={onExportWorkflow}
          onExportAllWorkflows={onExportAllWorkflows}
          onExportDesignerBundle={onExportDesignerBundle}
          onImportWorkflows={onImportWorkflows}
          onImportDesignerBundle={onImportDesignerBundle}
          importBusy={workflowImportBusy}
          bundleBusy={bundleBusy}
          parseWorkflowDefinition={parseWorkflowDefinition}
          createStarterDefinition={createStarterDefinition}
        />
        <DesignerCanvas
          workflow={activeWorkflow}
          definition={definition}
          designerRun={designerRun}
          designerStorage={designerStorage}
          selectedNodeId={selectedNodeId}
          connectSourceId={connectSourceId}
          runtimeProfileId={runtimeProfileId}
          blockTemplates={blockTemplates}
          blockEditLayouts={blockEditLayouts}
          blockTemplateFor={blockTemplateFor}
          normalizeBlockType={normalizeBlockType}
          controlFlowBlockTypes={controlFlowBlockTypes}
          assistantPreview={assistantPreview}
          assistantStatus={assistantStatus}
          focusedAssistantChangeId={focusedAssistantChangeId}
          onAddSelectorHistory={onAddSelectorHistory}
          onDefinitionChange={onDefinitionChange}
          onUndo={onUndo}
          onRedo={onRedo}
          onSelectNode={onSelectNode}
          onSelectedNodeIdsChange={onSelectedNodeIdsChange}
          onConnectSourceChange={onConnectSourceChange}
          onRunNode={onRunNode}
          onCanvasInteraction={() => setWorkflowListCollapsed(true)}
        />
      </div>
    </div>
  )
}

export function RecorderWorkflowPanel({
  recorder,
  busy,
  compact = false,
  onStart,
  onStop,
  onRefresh,
  onClear,
  onAppend,
  recordedEventId,
  workflowNodeDraftFromRecordedEvent,
  recorderEventTypeText,
  recorderEventTargetText,
}: {
  recorder: RecorderState
  busy: boolean
  compact?: boolean
  onStart: () => void
  onStop: () => void
  onRefresh: () => void
  onClear: () => void
  onAppend: () => void
  recordedEventId: (event: ProtoRpaDesignerRecorderEvent, index: number) => string
  workflowNodeDraftFromRecordedEvent: (event: ProtoRpaDesignerRecorderEvent) => unknown
  recorderEventTypeText: (type: string) => string
  recorderEventTargetText: (event: ProtoRpaDesignerRecorderEvent) => string
}) {
  const appliedIds = new Set(recorder.appliedEventIds)
  const appendableEvents = recorder.events.filter((event, index) => !appliedIds.has(recordedEventId(event, index)) && workflowNodeDraftFromRecordedEvent(event))
  const recentEvents = recorder.events.slice(-5).reverse()
  const statusVariant = recorder.active ? 'info' : recorder.restoreRequested ? 'warning' : recorder.events.length > 0 ? 'success' : 'default'
  const statusText = recorder.active ? '录制中' : recorder.restoreRequested ? '待恢复' : recorder.events.length > 0 ? '已停止' : '未录制'
  const hasRecorderDraft = recorder.active || recorder.restoreRequested || recorder.events.length > 0 || recorder.appliedEventIds.length > 0

  return (
    <div className={['rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3', compact ? 'py-2' : 'py-3'].join(' ')}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <Badge variant={statusVariant} dot={recorder.active || recorder.restoreRequested}>
            {statusText}
          </Badge>
          <span className="text-sm font-medium text-[var(--color-text-primary)]">浏览操作录制</span>
          <span className="text-xs text-[var(--color-text-muted)]">{recorder.events.length} 条事件 / {appendableEvents.length} 个可追加节点</span>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="secondary" onClick={onRefresh} disabled={!recorder.profileId || busy}>
            <RefreshCw className="h-3.5 w-3.5" />
            同步
          </Button>
          <Button size="sm" variant="ghost" onClick={onClear} disabled={!hasRecorderDraft || busy} title="清空当前录制事件和可追加节点">
            <Eraser className="h-3.5 w-3.5" />
            清空录制
          </Button>
          {recorder.active ? (
            <Button size="sm" variant="danger" onClick={onStop} loading={busy}>
              {!busy ? <Square className="h-3.5 w-3.5" /> : null}
              停止录制
            </Button>
          ) : (
            <Button size="sm" variant="secondary" onClick={onStart} loading={busy}>
              {!busy ? <CircleDot className="h-3.5 w-3.5" /> : null}
              {recorder.restoreRequested ? '恢复录制' : '开始录制'}
            </Button>
          )}
          <Button size="sm" onClick={onAppend} disabled={appendableEvents.length === 0}>
            <Plus className="h-3.5 w-3.5" />
            追加到画布
          </Button>
        </div>
      </div>
      {!compact && recentEvents.length > 0 ? (
        <div className="mt-3 grid gap-2 lg:grid-cols-5">
          {recentEvents.map((event, index) => (
            <div key={event.id || `${event.type}-${index}`} className="min-w-0 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-2">
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-xs font-medium text-[var(--color-text-primary)]">{recorderEventTypeText(event.type)}</span>
                <Badge variant={workflowNodeDraftFromRecordedEvent(event) ? 'success' : 'default'} size="sm">
                  {workflowNodeDraftFromRecordedEvent(event) ? '可追加' : '记录'}
                </Badge>
              </div>
              <div className="mt-1 truncate text-[11px] text-[var(--color-text-muted)]" title={event.text || event.selector || event.url}>
                {event.text || event.selector || event.url || '-'}
              </div>
              <div className="mt-1 truncate text-[10px] text-[var(--color-text-muted)]" title={event.targetUrl || event.url}>
                {recorderEventTargetText(event)}
              </div>
            </div>
          ))}
        </div>
      ) : null}
    </div>
  )
}

export function WorkflowVersionPanel({
  versions,
  loading,
  actionBusy,
  compact = false,
  onRefresh,
  onSaveDraft,
  onPublish,
  onRestore,
  onCopy,
  onDelete,
}: {
  versions: ProtoRpaDesignerWorkflowVersionItem[]
  loading: boolean
  actionBusy: string
  compact?: boolean
  onRefresh: () => void
  onSaveDraft: () => void
  onPublish: () => void
  onRestore: (version: ProtoRpaDesignerWorkflowVersionItem) => void
  onCopy: (version: ProtoRpaDesignerWorkflowVersionItem) => void
  onDelete: (version: ProtoRpaDesignerWorkflowVersionItem) => void
}) {
  const recentVersions = versions.slice(0, 4)

  return (
    <div className={['rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3', compact ? 'py-2' : 'py-3'].join(' ')}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <Badge variant={versions.some(item => item.status === 'published') ? 'success' : versions.length > 0 ? 'info' : 'default'} dot={loading}>
            {loading ? '读取中' : `${versions.length} 个版本`}
          </Badge>
          <span className="text-sm font-medium text-[var(--color-text-primary)]">工作流版本</span>
          <span className="text-xs text-[var(--color-text-muted)]">草稿 / 发布 / 回滚快照</span>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="secondary" onClick={onRefresh} loading={loading}>
            {!loading ? <RefreshCw className="h-3.5 w-3.5" /> : null}
            刷新
          </Button>
          <Button size="sm" variant="secondary" onClick={onSaveDraft} loading={actionBusy === 'workflow-version:draft'}>
            {actionBusy !== 'workflow-version:draft' ? <History className="h-3.5 w-3.5" /> : null}
            保存草稿
          </Button>
          <Button size="sm" onClick={onPublish} loading={actionBusy === 'workflow-version:publish'}>
            {actionBusy !== 'workflow-version:publish' ? <CheckCircle2 className="h-3.5 w-3.5" /> : null}
            发布版本
          </Button>
        </div>
      </div>

      {!compact && recentVersions.length > 0 ? (
        <div className="mt-3 grid gap-2 xl:grid-cols-2 2xl:grid-cols-4">
          {recentVersions.map(version => (
            <div key={version.versionId} className="min-w-0 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2.5 py-2">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5">
                    <Badge size="sm" variant={designerWorkflowVersionBadgeVariant(version.status)}>
                      {designerWorkflowVersionStatusText(version.status)}
                    </Badge>
                    <span className="text-[11px] text-[var(--color-text-muted)]">v{version.versionNo}</span>
                  </div>
                  <div className="mt-1 truncate text-xs font-medium text-[var(--color-text-primary)]" title={version.name}>
                    {version.name || `版本 v${version.versionNo}`}
                  </div>
                </div>
                <button
                  type="button"
                  className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-[var(--color-text-muted)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]"
                  title={[
                    `版本 ID: ${version.versionId}`,
                    `备注: ${version.remark || '-'}`,
                    `节点: ${version.nodeCount}`,
                    `连线: ${version.edgeCount}`,
                    `创建时间: ${formatDesignerDateTime(version.createdAt)}`,
                  ].join('\n')}
                >
                  <Eye className="h-3.5 w-3.5" />
                </button>
              </div>
              <div className="mt-1 text-[11px] text-[var(--color-text-muted)]">
                {formatDesignerDateTime(version.createdAt)} / {version.nodeCount} 节点 / {version.edgeCount} 连线
              </div>
              <div className="mt-2 flex flex-wrap items-center gap-1">
                <Button size="sm" variant="ghost" className="px-1.5" onClick={() => onRestore(version)} loading={actionBusy === `workflow-version:restore:${version.versionId}`}>
                  {actionBusy !== `workflow-version:restore:${version.versionId}` ? <RotateCw className="h-3.5 w-3.5" /> : null}
                  回滚
                </Button>
                <Button size="sm" variant="ghost" className="px-1.5" onClick={() => onCopy(version)} loading={actionBusy === `workflow-version:copy:${version.versionId}`}>
                  {actionBusy !== `workflow-version:copy:${version.versionId}` ? <Copy className="h-3.5 w-3.5" /> : null}
                  复制
                </Button>
                <Button size="sm" variant="ghost" className="px-1.5 text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => onDelete(version)} loading={actionBusy === `workflow-version:delete:${version.versionId}`}>
                  {actionBusy !== `workflow-version:delete:${version.versionId}` ? <Trash2 className="h-3.5 w-3.5" /> : null}
                  删除
                </Button>
              </div>
            </div>
          ))}
        </div>
      ) : !compact ? (
        <div className="mt-3 rounded-md border border-dashed border-[var(--color-border-muted)] px-3 py-3 text-xs text-[var(--color-text-muted)]">
          暂无版本快照。可先保存草稿版本，确认流程稳定后再发布版本。
        </div>
      ) : null}
    </div>
  )
}

export function WorkflowListPanel({
  workflows,
  activeWorkflow,
  collapsed,
  onToggleCollapsed,
  actionBusy,
  onOpenWorkflow,
  onCreate,
  onDuplicate,
  onDelete,
  onApplyEcommerceTemplate,
  onExportWorkflow,
  onExportAllWorkflows,
  onExportDesignerBundle,
  onImportWorkflows,
  onImportDesignerBundle,
  importBusy,
  bundleBusy,
  parseWorkflowDefinition,
  createStarterDefinition,
}: {
  workflows: ProtoRpaWorkflow[]
  activeWorkflow: ProtoRpaWorkflow | null
  collapsed: boolean
  onToggleCollapsed: () => void
  actionBusy: string
  onOpenWorkflow: (workflow: ProtoRpaWorkflow) => void
  onCreate: () => void
  onDuplicate: (workflow: ProtoRpaWorkflow) => void
  onDelete: (workflow: ProtoRpaWorkflow) => void
  onApplyEcommerceTemplate: () => void
  onExportWorkflow: (workflow: ProtoRpaWorkflow) => void
  onExportAllWorkflows: () => void
  onExportDesignerBundle: () => void
  onImportWorkflows: (file: File) => Promise<void>
  onImportDesignerBundle: (file: File) => Promise<void>
  importBusy: boolean
  bundleBusy: boolean
  parseWorkflowDefinition: (value: string) => WorkflowDefinition
  createStarterDefinition: () => WorkflowDefinition
}) {
  const workflowImportInputRef = useRef<HTMLInputElement | null>(null)
  const bundleImportInputRef = useRef<HTMLInputElement | null>(null)
  const [transferModalOpen, setTransferModalOpen] = useState(false)
  const [detailWorkflow, setDetailWorkflow] = useState<ProtoRpaWorkflow | null>(null)

  async function handleWorkflowImport(event: ReactChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    await onImportWorkflows(file)
    setTransferModalOpen(false)
  }

  async function handleBundleImport(event: ReactChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    await onImportDesignerBundle(file)
    setTransferModalOpen(false)
  }

  const transferModal = (
    <WorkflowTransferModal
      open={transferModalOpen}
      hasWorkflows={workflows.length > 0}
      importBusy={importBusy}
      bundleBusy={bundleBusy}
      onClose={() => setTransferModalOpen(false)}
      onExportAllWorkflows={() => {
        onExportAllWorkflows()
        setTransferModalOpen(false)
      }}
      onExportDesignerBundle={() => {
        onExportDesignerBundle()
        setTransferModalOpen(false)
      }}
      onImportWorkflows={() => workflowImportInputRef.current?.click()}
      onImportDesignerBundle={() => bundleImportInputRef.current?.click()}
    />
  )

  if (workflows.length === 0) {
    return (
      <>
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-5">
          <EmptyDashboardState icon={<Workflow className="h-5 w-5" />} title="暂无工作流" description="创建一个工作流后即可进入画布。" />
          <input
            ref={workflowImportInputRef}
            type="file"
            accept="application/json,.json"
            className="hidden"
            onChange={event => void handleWorkflowImport(event)}
          />
          <input
            ref={bundleImportInputRef}
            type="file"
            accept="application/json,.json"
            className="hidden"
            onChange={event => void handleBundleImport(event)}
          />
          <div className="mt-4 grid gap-2">
            <Button className="w-full" onClick={onCreate}>
              <Plus className="h-4 w-4" />
              新建工作流
            </Button>
            <Button className="w-full" variant="secondary" onClick={() => setTransferModalOpen(true)} loading={importBusy || bundleBusy}>
              {!(importBusy || bundleBusy) ? <ArrowLeftRight className="h-4 w-4" /> : null}
              导入与导出
            </Button>
          </div>
        </div>
        {transferModal}
      </>
    )
  }

  if (collapsed) {
    return (
      <>
        <div className="flex h-full min-h-0 min-w-0 flex-col items-center overflow-hidden rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-1.5 py-2 shadow-sm">
          <input
            ref={workflowImportInputRef}
            type="file"
            accept="application/json,.json"
            className="hidden"
            onChange={event => void handleWorkflowImport(event)}
          />
          <input
            ref={bundleImportInputRef}
            type="file"
            accept="application/json,.json"
            className="hidden"
            onChange={event => void handleBundleImport(event)}
          />
          <button
            type="button"
            className="group flex h-9 w-10 items-center justify-center rounded-md bg-[var(--color-bg-secondary)] text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-accent-muted)] hover:text-[var(--color-accent)]"
            onClick={onToggleCollapsed}
            title="展开工作流目录"
            aria-label="展开工作流目录"
          >
            <ChevronRight className="h-4 w-4" />
          </button>
          <span className="mt-3 flex h-8 w-10 items-center justify-center rounded-md text-[var(--color-text-muted)]" title={`${workflows.length} 个 workflow`}>
            <Workflow className="h-4 w-4" />
          </span>
          <span className="mt-2 rounded-full bg-[var(--color-accent-muted)] px-1.5 py-0.5 text-[10px] font-semibold leading-none text-[var(--color-accent)]">
            {workflows.length}
          </span>
          {activeWorkflow ? <span className="mt-2 h-2 w-2 rounded-full bg-[var(--color-accent)] shadow-sm" title="当前已打开工作流" /> : null}
        </div>
        {transferModal}
        <WorkflowDetailModal workflow={detailWorkflow} onClose={() => setDetailWorkflow(null)} parseDefinition={parseWorkflowDefinition} createEmptyDefinition={createStarterDefinition} />
      </>
    )
  }

  return (
    <div className="flex h-full min-h-0 min-w-0 flex-col overflow-hidden rounded-lg border border-[var(--color-border-muted)]">
      <input
        ref={workflowImportInputRef}
        type="file"
        accept="application/json,.json"
        className="hidden"
        onChange={event => void handleWorkflowImport(event)}
      />
      <input
        ref={bundleImportInputRef}
        type="file"
        accept="application/json,.json"
        className="hidden"
        onChange={event => void handleBundleImport(event)}
      />
      <div className="shrink-0 border-b border-[var(--color-border-muted)] px-3 py-2">
        <div className="flex min-w-0 items-center justify-between gap-2">
          <div className="min-w-0">
            <div className="whitespace-nowrap text-[13px] font-semibold leading-5 text-[var(--color-text-primary)]">工作流目录</div>
            <div className="text-[11px] leading-4 text-[var(--color-text-muted)]">{workflows.length} 个 workflow</div>
          </div>
          <button
            type="button"
            className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-accent)]"
            onClick={onToggleCollapsed}
            title="收起工作流目录"
            aria-label="收起工作流目录"
          >
            <ChevronLeft className="h-3.5 w-3.5" />
          </button>
        </div>
        <div className="grid grid-cols-3 gap-0.5">
          <Button size="sm" variant="ghost" className="h-6 min-w-0 px-1.5 text-[11px]" onClick={() => setTransferModalOpen(true)} loading={importBusy || bundleBusy}>
            {!(importBusy || bundleBusy) ? <ArrowLeftRight className="h-3.5 w-3.5" /> : null}
            导入导出
          </Button>
          <Button
            size="sm"
            variant="ghost"
            className="h-6 min-w-0 px-1.5 text-[11px]"
            onClick={onApplyEcommerceTemplate}
            disabled={!activeWorkflow}
            title={activeWorkflow ? '打开 RPA 模板库' : '请先打开一个工作流'}
          >
            <Sparkles className="h-3.5 w-3.5" />
            模板
          </Button>
          <Button size="sm" variant="ghost" className="h-6 min-w-0 px-1.5 text-[11px]" onClick={onCreate}>
            <Plus className="h-3.5 w-3.5" />
            新建
          </Button>
        </div>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden p-2">
        {workflows.map(workflow => {
          const active = activeWorkflow?.workflowId === workflow.workflowId
          return (
            <div
              key={workflow.workflowId}
              className={[
                'mb-1 min-w-0 rounded-lg border px-2 py-1.5 transition-colors',
                active
                  ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)]'
                  : 'border-[var(--color-border-muted)] hover:bg-[var(--color-bg-muted)]',
              ].join(' ')}
            >
              <div className="flex items-center gap-2">
                <button type="button" className="min-w-0 flex-1 text-left" onClick={() => onOpenWorkflow(workflow)}>
                  <span className="block truncate text-[13px] font-semibold leading-5 text-[var(--color-text-primary)]" title={workflow.name}>{workflow.name}</span>
                  <span className="block truncate text-[10px] leading-4 text-[var(--color-text-muted)]">{formatDesignerDateTime(workflow.updatedAt)}</span>
                </button>
                <button
                  type="button"
                  className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-text-primary)]"
                  title="查看工作流详情"
                  aria-label={`查看 ${workflow.name} 的工作流详情`}
                  onClick={() => setDetailWorkflow(workflow)}
                >
                  <Eye className="h-3.5 w-3.5" />
                </button>
              </div>
              <div className="mt-0.5 flex items-center justify-start gap-px">
                <button
                  type="button"
                  className="flex h-5 w-5 items-center justify-center rounded text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-text-primary)]"
                  onClick={() => onOpenWorkflow(workflow)}
                  title="打开"
                  aria-label={`打开 ${workflow.name}`}
                >
                  <Pencil className="h-3 w-3" />
                </button>
                <button
                  type="button"
                  className="flex h-5 w-5 items-center justify-center rounded text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-text-primary)] disabled:cursor-not-allowed disabled:opacity-50"
                  onClick={() => onDuplicate(workflow)}
                  disabled={actionBusy === `duplicate:${workflow.workflowId}`}
                  title="复制"
                  aria-label={`复制 ${workflow.name}`}
                >
                  {actionBusy !== `duplicate:${workflow.workflowId}` ? <Copy className="h-3 w-3" /> : <RefreshCw className="h-3 w-3 animate-spin" />}
                </button>
                <button
                  type="button"
                  className="flex h-5 w-5 items-center justify-center rounded text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-text-primary)]"
                  onClick={() => onExportWorkflow(workflow)}
                  title="导出 Trace 工作流"
                  aria-label={`导出 ${workflow.name}`}
                >
                  <Download className="h-3 w-3" />
                </button>
                <button
                  type="button"
                  className="flex h-5 w-5 items-center justify-center rounded text-[var(--color-error)] transition-colors hover:bg-[var(--color-error-muted)] hover:text-[var(--color-error)]"
                  onClick={() => onDelete(workflow)}
                  title="删除"
                  aria-label={`删除 ${workflow.name}`}
                >
                  <Eraser className="h-3 w-3" />
                </button>
              </div>
            </div>
          )
        })}
      </div>
      {transferModal}
      <WorkflowDetailModal workflow={detailWorkflow} onClose={() => setDetailWorkflow(null)} parseDefinition={parseWorkflowDefinition} createEmptyDefinition={createStarterDefinition} />
    </div>
  )
}

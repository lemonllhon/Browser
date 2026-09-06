import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { AlertTriangle, CheckCircle2, Clock, Copy, Download, GitBranch, Pencil, Play, Plus, RefreshCw, Repeat2, Trash2, UploadCloud } from 'lucide-react'
import { Badge, Button, ConfirmModal, FormItem, Input, Modal, Textarea, toast } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import { RpaDatePicker, RpaTimePicker } from '../ui/RpaDateTimeControls'
import {
  copyRpaDesignerPlan,
  deleteRpaDesignerPlan,
  getRpaSchedulerSnapshot,
  listRpaDesignerPlans,
  runRpaDesignerPlanNow,
  saveRpaDesignerPlan,
  type ProtoRpaSchedulerTargetState,
} from '../../../../../shared/backend/client'
import type { ProtoRpaDesignerPlan } from '../../../../../shared/ipc/rpaDesigner'
import { configArray, configToText } from '../model/configValue'
import { errorToMessage } from '../model/errors'
import type { DefinitionChangeHandler, SaveWorkflowDefinitionHandler, WorkflowDefinition, WorkflowNodeConfig, WorkflowTriggerItem } from '../model/types'
import { formatDesignerDateTime } from '../logs/runModel'
import { numberInputValue } from '../settings/settingsModel'
import { planTriggerTakeoverOverride } from './planModel'
import { StorageJsonPanel } from '../storage/StoragePanel'
import { EmptyDashboardState, FlowLine, MetricPanel } from '../ui/DesignerPrimitives'
import type { DesignerPlanForm, DesignerPlanStatus } from './types'
import {
  createDesignerPlanForm,
  designerPlanInputFromWorkflowTrigger,
  designerPlanFormFromRecord,
  designerPlanNextRunText,
  designerPlanPreviewFromForm,
  designerPlanPreviewText,
  designerPlanStatusBadgeVariant,
  designerPlanStatusText,
  designerPlanTriggerBadgeVariant,
  designerPlanTriggerFromForm,
  designerPlanTriggerText,
  normalizeDesignerPlanStatus,
  toggleDesignerPlanDay,
  upsertDesignerPlan,
  upsertDesignerPlanTriggerIntoDefinition,
} from './planModel'
import {
  createDesignerPlanTriggerDefaults,
  designerPlanTriggerOptions,
  isDesignerPlanTriggerType,
  normalizeDesignerPlanTriggerType,
  normalizeWorkflowTrigger,
  schedulerStatesForDesignerPlans,
  syncDesignerPlansToTriggerDefinition,
  weekDays,
} from './planSupport'

const designerPlanStatusOptions: Array<{ value: DesignerPlanStatus; label: string }> = [
  { value: 'draft', label: '草稿' },
  { value: 'ready', label: '已准备' },
  { value: 'disabled', label: '已禁用' },
]

const booleanOptions = [{ value: 'false', label: '否' }, { value: 'true', label: '是' }]

export function PlansPanel({
  workflowId,
  definition,
  triggerDefaultConfig,
  onDefinitionChange,
  onSaveDefinition,
}: {
  workflowId: string
  definition: WorkflowDefinition
  triggerDefaultConfig: WorkflowNodeConfig
  onDefinitionChange: DefinitionChangeHandler
  onSaveDefinition: SaveWorkflowDefinitionHandler
}) {
  const [plans, setPlans] = useState<ProtoRpaDesignerPlan[]>([])
  const [schedulerStates, setSchedulerStates] = useState<Record<string, ProtoRpaSchedulerTargetState>>({})
  const [loading, setLoading] = useState(false)
  const [busy, setBusy] = useState('')
  const [modalOpen, setModalOpen] = useState(false)
  const [form, setForm] = useState<DesignerPlanForm>(() => createDesignerPlanForm())
  const [deleteTarget, setDeleteTarget] = useState<ProtoRpaDesignerPlan | null>(null)
  const [selectedPlanId, setSelectedPlanId] = useState('')
  const triggerNode = useMemo(() => definition.nodes.find(node => node.type === 'trigger') || null, [definition.nodes])
  const workflowTriggers = useMemo(() => configArray<WorkflowTriggerItem>(triggerNode?.config.triggers).map(normalizeWorkflowTrigger), [triggerNode])
  const compatibleWorkflowTriggerCount = workflowTriggers.filter(trigger => isDesignerPlanTriggerType(trigger.type)).length
  const syncedPlanIds = useMemo(() => new Set(workflowTriggers.map(trigger => configToText(trigger.data?.designerPlanId)).filter(Boolean)), [workflowTriggers])
  const readyCount = plans.filter(plan => plan.planStatus === 'ready').length
  const disabledCount = plans.filter(plan => plan.planStatus === 'disabled').length
  const intervalCount = plans.filter(plan => plan.triggerType === 'interval').length
  const runningCount = plans.filter(plan => schedulerStates[plan.planId]?.running).length
  const errorCount = plans.filter(plan => schedulerStates[plan.planId]?.lastError).length
  const selectedPlan = useMemo(() => plans.find(plan => plan.planId === selectedPlanId) || plans[0] || null, [plans, selectedPlanId])
  const selectedPlanSchedulerState = selectedPlan ? schedulerStates[selectedPlan.planId] : undefined
  useEffect(() => {
    if (!workflowId) {
      setPlans([])
      setSelectedPlanId('')
      setLoading(false)
      return
    }
    let cancelled = false
    async function loadPlans() {
      setLoading(true)
      try {
        const [next, scheduler] = await Promise.all([
          listRpaDesignerPlans(workflowId),
          getRpaSchedulerSnapshot(),
        ])
        if (!cancelled) {
          setPlans(next)
          setSchedulerStates(schedulerStatesForDesignerPlans(scheduler.states))
          setSelectedPlanId(current => next.some(plan => plan.planId === current) ? current : next[0]?.planId || '')
        }
      } catch (error) {
        if (!cancelled) toast.error(errorToMessage(error, '加载 Designer 计划失败'))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void loadPlans()
    return () => {
      cancelled = true
    }
  }, [workflowId])

  useEffect(() => {
    if (plans.length === 0) {
      if (selectedPlanId) setSelectedPlanId('')
      return
    }
    if (!selectedPlanId || !plans.some(plan => plan.planId === selectedPlanId)) {
      setSelectedPlanId(plans[0].planId)
    }
  }, [plans, selectedPlanId])

  async function refreshPlans(showToast = false) {
    if (!workflowId) {
      setPlans([])
      return
    }
    setLoading(true)
    try {
      const [next, scheduler] = await Promise.all([
        listRpaDesignerPlans(workflowId),
        getRpaSchedulerSnapshot(),
      ])
      setPlans(next)
      setSchedulerStates(schedulerStatesForDesignerPlans(scheduler.states))
      setSelectedPlanId(current => next.some(plan => plan.planId === current) ? current : next[0]?.planId || '')
      if (showToast) toast.success('计划列表已刷新')
    } catch (error) {
      toast.error(errorToMessage(error, '刷新 Designer 计划失败'))
    } finally {
      setLoading(false)
    }
  }

  function openCreateModal() {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    setForm(createDesignerPlanForm())
    setModalOpen(true)
  }

  function openEditModal(plan: ProtoRpaDesignerPlan) {
    setForm(designerPlanFormFromRecord(plan))
    setModalOpen(true)
  }

  async function savePlan(nextForm: DesignerPlanForm) {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    const name = nextForm.name.trim()
    if (!name) {
      toast.warning('请填写计划名称')
      return
    }
    setBusy('save')
    try {
      const saved = await saveRpaDesignerPlan({
        planId: nextForm.planId || undefined,
        workflowId,
        name,
        description: nextForm.description.trim(),
        planStatus: nextForm.planStatus,
        triggerType: nextForm.triggerType,
        trigger: designerPlanTriggerFromForm(nextForm),
      })
      setPlans(current => upsertDesignerPlan(current, saved))
      setSelectedPlanId(saved.planId)
      setModalOpen(false)
      toast.success(nextForm.planId ? '计划已保存' : '计划草稿已创建')
    } catch (error) {
      toast.error(errorToMessage(error, '保存 Designer 计划失败'))
    } finally {
      setBusy('')
    }
  }

  async function copyPlan(plan: ProtoRpaDesignerPlan) {
    setBusy(`copy:${plan.planId}`)
    try {
      const copied = await copyRpaDesignerPlan(plan.planId)
      setPlans(current => upsertDesignerPlan(current, copied))
      setSelectedPlanId(copied.planId)
      toast.success('计划已复制')
    } catch (error) {
      toast.error(errorToMessage(error, '复制 Designer 计划失败'))
    } finally {
      setBusy('')
    }
  }

  async function runPlanNow(plan: ProtoRpaDesignerPlan) {
    if (plan.planStatus === 'disabled') {
      toast.warning('已禁用计划不能触发')
      return
    }
    setBusy(`run:${plan.planId}`)
    try {
      const result = await runRpaDesignerPlanNow(plan.planId)
      if (result.plan?.planId) {
        setPlans(current => upsertDesignerPlan(current, result.plan))
      }
      if (result.state?.targetId) {
        setSchedulerStates(current => ({ ...current, [result.state.targetId]: result.state }))
      }
      toast.success('Designer 计划已手动触发')
    } catch (error) {
      toast.error(errorToMessage(error, '手动触发 Designer 计划失败'))
    } finally {
      setBusy('')
    }
  }

  async function deletePlan() {
    if (!deleteTarget) return
    setBusy(`delete:${deleteTarget.planId}`)
    try {
      await deleteRpaDesignerPlan(deleteTarget.planId)
      setPlans(current => current.filter(item => item.planId !== deleteTarget.planId))
      if (selectedPlanId === deleteTarget.planId) setSelectedPlanId('')
      setDeleteTarget(null)
      toast.success('计划已删除')
    } catch (error) {
      toast.error(errorToMessage(error, '删除 Designer 计划失败'))
    } finally {
      setBusy('')
    }
  }

  async function syncPlanToTriggerNode(plan: ProtoRpaDesignerPlan) {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    if (plan.planStatus === 'disabled') {
      toast.warning('已禁用计划不会写入触发器节点')
      return
    }
    setBusy(`sync:${plan.planId}`)
    try {
      const nextDefinition = upsertDesignerPlanTriggerIntoDefinition(definition, plan, triggerDefaultConfig)
      onDefinitionChange(() => nextDefinition)
      await onSaveDefinition(nextDefinition, `计划「${plan.name}」已同步到触发器节点`)
    } catch (error) {
      toast.error(errorToMessage(error, '同步计划到触发器节点失败'))
    } finally {
      setBusy('')
    }
  }

  async function syncAllPlansToTriggerNode() {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    const activePlans = plans.filter(plan => plan.planStatus !== 'disabled')
    if (activePlans.length === 0) {
      toast.warning('没有可同步的未禁用计划')
      return
    }
    setBusy('sync-all')
    try {
      const nextDefinition = syncDesignerPlansToTriggerDefinition(definition, activePlans, triggerDefaultConfig)
      onDefinitionChange(() => nextDefinition)
      await onSaveDefinition(nextDefinition, `已同步 ${activePlans.length} 个计划到触发器节点`)
    } catch (error) {
      toast.error(errorToMessage(error, '同步全部计划到触发器节点失败'))
    } finally {
      setBusy('')
    }
  }

  async function importPlansFromTriggerNode() {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    const importableTriggers = workflowTriggers.filter(trigger => isDesignerPlanTriggerType(trigger.type))
    if (importableTriggers.length === 0) {
      toast.warning('触发器节点中没有可导入的计划触发器')
      return
    }
    setBusy('import-triggers')
    try {
      const savedPlans: ProtoRpaDesignerPlan[] = []
      for (let index = 0; index < importableTriggers.length; index += 1) {
        const input = designerPlanInputFromWorkflowTrigger(workflowId, importableTriggers[index], index, plans)
        if (!input) continue
        const saved = await saveRpaDesignerPlan(input)
        savedPlans.push(saved)
      }
      setPlans(current => savedPlans.reduce((next, plan) => upsertDesignerPlan(next, plan), current))
      toast.success(savedPlans.length > 0 ? `已从触发器节点导入 ${savedPlans.length} 个计划` : '没有可导入的计划触发器')
    } catch (error) {
      toast.error(errorToMessage(error, '从触发器节点导入计划失败'))
    } finally {
      setBusy('')
    }
  }

  if (!workflowId) {
    return <EmptyDashboardState icon={<Clock className="h-5 w-5" />} title="请选择工作流" description="打开一个工作流后，可维护该流程的 Designer 内部计划草稿。" />
  }

  if (loading && plans.length === 0) {
    return <EmptyDashboardState icon={<RefreshCw className="h-5 w-5 animate-spin" />} title="正在加载计划" description="正在读取当前工作流的 Designer 计划草稿。" />
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">Designer 计划</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">
            已准备计划会进入系统调度并按当前工作流设置执行；草稿仅保存预览，禁用计划不会触发。
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="secondary" onClick={() => void refreshPlans(true)} loading={loading}>
            {!loading ? <RefreshCw className="h-3.5 w-3.5" /> : null}
            刷新
          </Button>
          <Button size="sm" variant="secondary" onClick={() => void importPlansFromTriggerNode()} loading={busy === 'import-triggers'} disabled={compatibleWorkflowTriggerCount === 0}>
            {busy !== 'import-triggers' ? <Download className="h-3.5 w-3.5" /> : null}
            从触发器导入
          </Button>
          <Button size="sm" variant="secondary" onClick={() => void syncAllPlansToTriggerNode()} loading={busy === 'sync-all'} disabled={plans.filter(plan => plan.planStatus !== 'disabled').length === 0}>
            {busy !== 'sync-all' ? <UploadCloud className="h-3.5 w-3.5" /> : null}
            同步到触发器
          </Button>
          <Button size="sm" onClick={openCreateModal} disabled={!workflowId}>
            <Plus className="h-3.5 w-3.5" />
            新建计划
          </Button>
        </div>
      </div>

      <div className="grid gap-3 md:grid-cols-6">
        <MetricPanel label="计划数量" value={String(plans.length)} hint="当前工作流草稿" icon={<Clock className="h-4 w-4" />} />
        <MetricPanel label="已准备" value={String(readyCount)} hint="进入系统调度" icon={<CheckCircle2 className="h-4 w-4" />} />
        <MetricPanel label="间隔计划" value={String(intervalCount)} hint={`${disabledCount} 个已禁用`} icon={<Repeat2 className="h-4 w-4" />} />
        <MetricPanel label="运行中" value={String(runningCount)} hint="系统调度状态" icon={<Play className="h-4 w-4" />} />
        <MetricPanel label="调度错误" value={String(errorCount)} hint="最近错误" icon={<AlertTriangle className="h-4 w-4" />} />
        <MetricPanel label="触发器同步" value={String(compatibleWorkflowTriggerCount)} hint={triggerNode ? `${syncedPlanIds.size} 个来自计划` : '未找到触发器节点'} icon={<GitBranch className="h-4 w-4" />} />
      </div>

      {selectedPlan ? (
        <DesignerPlanDetailPanel plan={selectedPlan} schedulerState={selectedPlanSchedulerState} />
      ) : null}

      <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)]">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-4 py-3">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">计划列表</div>
            <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{plans.length} 条记录</div>
          </div>
        </div>
        {plans.length === 0 ? (
          <div className="px-4 py-6">
            <EmptyDashboardState icon={<Clock className="h-5 w-5" />} title="暂无计划" description="点击上方按钮创建 Designer 计划；设为已准备后会进入系统调度。" />
          </div>
        ) : (
          <div className="divide-y divide-[var(--color-border-muted)]">
            {plans.map(plan => {
              const schedulerState = schedulerStates[plan.planId]
              const selected = plan.planId === selectedPlan?.planId
              return (
              <div
                key={plan.planId}
                role="button"
                tabIndex={0}
                className={['grid cursor-pointer gap-3 px-4 py-3 transition-colors hover:bg-[var(--color-bg-muted)] xl:grid-cols-[minmax(220px,1fr)_minmax(240px,0.8fr)_minmax(180px,0.5fr)_auto]', selected ? 'bg-[var(--color-accent-muted)]' : ''].join(' ')}
                onClick={() => setSelectedPlanId(plan.planId)}
                onKeyDown={event => {
                  if (event.key !== 'Enter' && event.key !== ' ') return
                  event.preventDefault()
                  setSelectedPlanId(plan.planId)
                }}
              >
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="truncate text-sm font-medium text-[var(--color-text-primary)]" title={plan.name}>{plan.name}</span>
                    <Badge variant={designerPlanStatusBadgeVariant(plan.planStatus)}>{designerPlanStatusText(plan.planStatus)}</Badge>
                    <Badge variant={designerPlanTriggerBadgeVariant(plan.triggerType)}>{designerPlanTriggerText(plan.triggerType)}</Badge>
                    {(() => {
                      const mode = planTriggerTakeoverOverride(plan.trigger)
                      const label = mode === 'on' ? '失败 AI 接管：开' : mode === 'off' ? '失败 AI 接管：关' : '失败 AI 接管：跟随'
                      return <span title="失败时由 AI 接管（覆盖工作流设置）" className="inline-flex"><Badge variant={mode === 'on' ? 'warning' : mode === 'off' ? 'default' : 'info'}>{label}</Badge></span>
                    })()}
                    {schedulerState?.running ? <Badge variant="info" dot>运行中</Badge> : null}
                  </div>
                  <div className="mt-1 truncate font-mono text-[11px] text-[var(--color-text-muted)]">{plan.planId}</div>
                  {plan.description ? <div className="mt-1 line-clamp-2 text-xs text-[var(--color-text-secondary)]">{plan.description}</div> : null}
                </div>
                <div className="min-w-0">
                  <div className="text-xs font-medium text-[var(--color-text-primary)]">触发器预览</div>
                  <div className="mt-1 line-clamp-2 text-xs text-[var(--color-text-secondary)]">{plan.previewText || designerPlanPreviewText(plan.triggerType, plan.trigger)}</div>
                  <div className="mt-2 text-xs font-medium text-[var(--color-text-primary)]">下一次运行</div>
                  <div className="mt-1 line-clamp-2 text-xs text-[var(--color-text-secondary)]">
                    {schedulerState?.nextRunAt ? formatDesignerDateTime(schedulerState.nextRunAt) : designerPlanNextRunText(plan.triggerType, plan.trigger, plan.planStatus)}
                  </div>
                  {schedulerState?.lastError ? (
                    <div className="mt-2 flex min-w-0 items-center gap-1 text-xs text-[var(--color-warning)]" title={schedulerState.lastError}>
                      <AlertTriangle className="h-3 w-3 shrink-0" />
                      <span className="truncate">{schedulerState.lastError}</span>
                    </div>
                  ) : null}
                </div>
                <div className="text-xs text-[var(--color-text-muted)]">
                  <div>更新：{formatDesignerDateTime(plan.updatedAt)}</div>
                  <div className="mt-1">创建：{formatDesignerDateTime(plan.createdAt)}</div>
                  <div className="mt-1">最近完成：{formatDesignerDateTime(schedulerState?.lastFinishedAt || '')}</div>
                  {schedulerState?.retryCount ? <div className="mt-1 text-[var(--color-warning)]">重试中：{schedulerState.retryCount}</div> : null}
                </div>
                <div className="flex flex-wrap items-center justify-end gap-2">
                  <Button size="sm" variant="ghost" onClick={() => void runPlanNow(plan)} loading={busy === `run:${plan.planId}`} disabled={plan.planStatus === 'disabled' || schedulerState?.running}>
                    {busy !== `run:${plan.planId}` ? <Play className="h-3.5 w-3.5" /> : null}
                    触发
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => openEditModal(plan)}>
                    <Pencil className="h-3.5 w-3.5" />
                    编辑
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => void copyPlan(plan)} loading={busy === `copy:${plan.planId}`}>
                    {busy !== `copy:${plan.planId}` ? <Copy className="h-3.5 w-3.5" /> : null}
                    复制
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => void syncPlanToTriggerNode(plan)} loading={busy === `sync:${plan.planId}`} disabled={plan.planStatus === 'disabled'}>
                    {busy !== `sync:${plan.planId}` ? <UploadCloud className="h-3.5 w-3.5" /> : null}
                    写入触发器
                  </Button>
                  <Button size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => setDeleteTarget(plan)} disabled={busy === `delete:${plan.planId}`}>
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

      <PlanSaveModal
        open={modalOpen}
        form={form}
        saving={busy === 'save'}
        onClose={() => setModalOpen(false)}
        onChange={setForm}
        onSubmit={savePlan}
      />

      <ConfirmModal
        open={Boolean(deleteTarget)}
        onClose={() => setDeleteTarget(null)}
        onConfirm={() => void deletePlan()}
        title="删除计划"
        content={deleteTarget ? `确定删除「${deleteTarget.name}」吗？` : ''}
        confirmText="删除"
        danger
      />
    </div>
  )
}

export function DesignerPlanDetailPanel({ plan, schedulerState }: { plan: ProtoRpaDesignerPlan; schedulerState?: ProtoRpaSchedulerTargetState }) {
  const detailPayload = {
    plan: {
      planId: plan.planId,
      workflowId: plan.workflowId,
      name: plan.name,
      description: plan.description,
      status: plan.planStatus,
      triggerType: plan.triggerType,
      preview: plan.previewText || designerPlanPreviewText(plan.triggerType, plan.trigger),
      nextRun: schedulerState?.nextRunAt || designerPlanNextRunText(plan.triggerType, plan.trigger, plan.planStatus),
      createdAt: plan.createdAt,
      updatedAt: plan.updatedAt,
    },
    trigger: plan.trigger,
    scheduler: schedulerState || {},
  }

  return (
    <div className="grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
      <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-4 py-3">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-sm font-semibold text-[var(--color-text-primary)]">{plan.name}</span>
          <Badge variant={designerPlanStatusBadgeVariant(plan.planStatus)}>{designerPlanStatusText(plan.planStatus)}</Badge>
          <Badge variant={designerPlanTriggerBadgeVariant(plan.triggerType)}>{designerPlanTriggerText(plan.triggerType)}</Badge>
          {schedulerState?.running ? <Badge variant="info" dot>运行中</Badge> : null}
        </div>
        <div className="mt-2 grid gap-2 text-xs text-[var(--color-text-secondary)] md:grid-cols-2">
          <FlowLine label="计划 ID" value={plan.planId} />
          <FlowLine label="下一次运行" value={schedulerState?.nextRunAt ? formatDesignerDateTime(schedulerState.nextRunAt) : designerPlanNextRunText(plan.triggerType, plan.trigger, plan.planStatus)} />
          <FlowLine label="最近开始" value={formatDesignerDateTime(schedulerState?.lastStartedAt || '')} />
          <FlowLine label="最近完成" value={formatDesignerDateTime(schedulerState?.lastFinishedAt || '')} />
          <FlowLine label="重试次数" value={String(schedulerState?.retryCount || 0)} />
          <FlowLine label="运行状态" value={schedulerState?.running ? '运行中' : '空闲'} />
        </div>
        {plan.description ? <div className="mt-3 rounded-md bg-[var(--color-bg-surface)] px-3 py-2 text-xs text-[var(--color-text-secondary)]">{plan.description}</div> : null}
        {schedulerState?.lastError ? (
          <div className="mt-3 rounded-md border border-[var(--color-warning)]/30 bg-[var(--color-warning)]/10 px-3 py-2 text-xs text-[var(--color-warning)]">
            {schedulerState.lastError}
          </div>
        ) : null}
      </div>
      <StorageJsonPanel title="计划详情" description="当前选中计划的 trigger、scheduler 和原始字段" value={detailPayload} />
    </div>
  )
}

export function PlanSaveModal({
  open,
  form,
  saving,
  onClose,
  onChange,
  onSubmit,
}: {
  open: boolean
  form: DesignerPlanForm
  saving: boolean
  onClose: () => void
  onChange: (form: DesignerPlanForm) => void
  onSubmit: (form: DesignerPlanForm) => Promise<void>
}) {
  const [error, setError] = useState('')

  useEffect(() => {
    if (open) setError('')
  }, [open, form.planId])

  function patchForm(patch: Partial<DesignerPlanForm>) {
    onChange({ ...form, ...patch })
    setError('')
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!form.name.trim()) {
      setError('请填写计划名称')
      return
    }
    if (form.triggerType === 'cron-job' && !form.expression.trim()) {
      setError('请填写 Cron 表达式')
      return
    }
    if (form.triggerType === 'date' && !form.date.trim()) {
      setError('请选择执行日期')
      return
    }
    if (form.triggerType === 'specific-day' && form.days.length === 0) {
      setError('请至少选择一个星期')
      return
    }
    await onSubmit(form)
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={form.planId ? '编辑计划' : '新建计划'}
      width="620px"
      footer={
        <>
          <Button type="button" variant="secondary" onClick={onClose} disabled={saving}>取消</Button>
          <Button type="submit" form="rpa-designer-plan-form" loading={saving}>保存</Button>
        </>
      }
    >
      <form id="rpa-designer-plan-form" className="space-y-4" onSubmit={handleSubmit}>
        {error ? (
          <div className="rounded-lg border border-[var(--color-error)]/30 bg-[var(--color-error)]/10 px-3 py-2 text-sm text-[var(--color-error)]">
            {error}
          </div>
        ) : null}
        <div className="grid gap-3 md:grid-cols-2">
          <FormItem label="计划名称" required>
            <Input value={form.name} onChange={event => patchForm({ name: event.target.value })} placeholder="例如：工作日上午巡检" />
          </FormItem>
          <FormItem label="草稿状态">
            <Select value={form.planStatus} onChange={event => patchForm({ planStatus: normalizeDesignerPlanStatus(event.target.value) })} options={designerPlanStatusOptions} />
          </FormItem>
          <FormItem label="触发类型">
            <Select value={form.triggerType} onChange={event => patchForm({ ...createDesignerPlanTriggerDefaults(normalizeDesignerPlanTriggerType(event.target.value)), triggerType: normalizeDesignerPlanTriggerType(event.target.value) })} options={designerPlanTriggerOptions} />
          </FormItem>
          {form.triggerType === 'interval' ? (
            <FormItem label="固定延迟">
              <Select value={form.fixedDelay ? 'true' : 'false'} onChange={event => patchForm({ fixedDelay: event.target.value === 'true' })} options={booleanOptions} />
            </FormItem>
          ) : null}
          <FormItem label="失败时由 AI 接管" hint="覆盖工作流设置中的同名开关；默认表示跟随工作流设置">
            <Select
              value={form.aiTakeoverOverride}
              onChange={event => patchForm({ aiTakeoverOverride: event.target.value as 'default' | 'on' | 'off' })}
              options={[
                { value: 'default', label: '跟随工作流设置' },
                { value: 'on', label: '开启（覆盖）' },
                { value: 'off', label: '关闭（覆盖）' },
              ]}
            />
          </FormItem>
        </div>

        {form.triggerType === 'interval' ? (
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="间隔秒数">
              <Input type="number" min={1} step={1} value={String(form.interval)} onChange={event => patchForm({ interval: numberInputValue(event.target.value, 60) })} />
            </FormItem>
            <FormItem label="首次延迟秒数">
              <Input type="number" min={0} step={1} value={String(form.delay)} onChange={event => patchForm({ delay: numberInputValue(event.target.value, 0) })} />
            </FormItem>
          </div>
        ) : null}

        {form.triggerType === 'cron-job' ? (
          <FormItem label="Cron 表达式" required>
            <Input value={form.expression} onChange={event => patchForm({ expression: event.target.value })} placeholder="例如：0 9 * * 1-5" />
          </FormItem>
        ) : null}

        {form.triggerType === 'date' ? (
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="执行日期" required>
              <RpaDatePicker value={form.date} onChange={event => patchForm({ date: event.target.value })} />
            </FormItem>
            <FormItem label="执行时间">
              <RpaTimePicker value={form.time} onChange={event => patchForm({ time: event.target.value })} />
            </FormItem>
          </div>
        ) : null}

        {form.triggerType === 'specific-day' ? (
          <div className="space-y-3">
            <FormItem label="执行星期" required>
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                {weekDays.map(day => {
                  const active = form.days.includes(day.value)
                  return (
                    <button
                      key={day.value}
                      type="button"
                      className={[
                        'rounded-md border px-3 py-2 text-sm transition-colors',
                        active ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] text-[var(--color-accent)]' : 'border-[var(--color-border-muted)] text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
                      ].join(' ')}
                      onClick={() => patchForm({ days: toggleDesignerPlanDay(form.days, day.value) })}
                    >
                      {day.label}
                    </button>
                  )
                })}
              </div>
            </FormItem>
            <FormItem label="执行时间">
              <RpaTimePicker value={form.time} onChange={event => patchForm({ time: event.target.value })} />
            </FormItem>
          </div>
        ) : null}

        <FormItem label="触发器预览">
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-sm text-[var(--color-text-secondary)]">
            {designerPlanPreviewFromForm(form)}
          </div>
        </FormItem>

        <FormItem label="下一次运行预览">
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-sm text-[var(--color-text-secondary)]">
            {designerPlanNextRunText(form.triggerType, designerPlanTriggerFromForm(form), form.planStatus)}
          </div>
        </FormItem>

        <FormItem label="备注">
          <Textarea value={form.description} onChange={event => patchForm({ description: event.target.value })} rows={3} placeholder="记录计划用途、业务窗口或后续调度注意事项" />
        </FormItem>
      </form>
    </Modal>
  )
}

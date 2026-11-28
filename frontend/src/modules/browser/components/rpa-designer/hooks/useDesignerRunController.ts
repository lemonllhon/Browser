import { useCallback, useEffect, useRef, useState, type Dispatch, type SetStateAction } from 'react'
import {
  cancelRpaDesignerRun,
  getRpaDesignerRunHistory,
  getRpaDesignerStorageSnapshot,
  listRpaDesignerRunHistory,
  onRpaDesignerRunEvent,
  pruneRpaDesignerRunHistory,
  startRpaDesignerSession,
} from '../../../../../shared/backend/client'
import type {
  ProtoRpaDesignerResumeContext,
  ProtoRpaDesignerRunHistoryItem,
  ProtoRpaDesignerInteractiveRunMode,
  ProtoRpaDesignerRunPruneFilter,
  ProtoRpaDesignerRunResult,
  ProtoRpaDesignerRunStatus,
  ProtoRpaDesignerStorageSnapshot,
} from '../../../../../shared/ipc/rpaDesigner'
import { stringFromUnknown } from '../model/configValue'
import { errorToMessage } from '../model/errors'
import type { WorkflowDefinition } from '../model/types'
import {
  createDesignerRunId,
  designerRunCompleteText,
  designerRunStatusText,
  elapsedMs,
  formatDesignerDateTime,
  isDesignerRunFinalEvent,
  isDesignerRunFinalStatus,
  localDateTimeInputToISOString,
  mergeDesignerRunEvent,
} from '../logs/runModel'
import { toast } from '../../../../../shared/components'
import { useRpaDesignerTrialRun } from '../../../rpa/useRpaDesignerTrialRun'

export type RunDesignerOptions = {
  resumeContext?: ProtoRpaDesignerResumeContext
  targetUrl?: string
  repairCheckpoint?: { checkpointId: string; checkpointDigest: string; stateDigest: string }
	definitionOverride?: WorkflowDefinition
}

type Options = {
  workflowId: string
  definition: WorkflowDefinition
  stringifyDefinition: (definition: WorkflowDefinition) => string
  profileId: string
  targetUrl: string
  actionBusy: string
  setActionBusy: Dispatch<SetStateAction<string>>
  onSelectNode: (nodeId: string) => void
  onOpenLogs: () => void
}

export function useDesignerRunController({
  workflowId,
  definition,
  stringifyDefinition,
  profileId,
  targetUrl,
  actionBusy,
  setActionBusy,
  onSelectNode,
  onOpenLogs,
}: Options) {
  const [run, setRun] = useState<ProtoRpaDesignerRunResult | null>(null)
  const [logFocusRequest, setLogFocusRequest] = useState(0)
  const [history, setHistory] = useState<ProtoRpaDesignerRunHistoryItem[]>([])
  const [historyStatusFilter, setHistoryStatusFilter] = useState<ProtoRpaDesignerRunStatus | 'all'>('all')
  const [historyKeyword, setHistoryKeyword] = useState('')
  const [historyBefore, setHistoryBefore] = useState('')
  const [historyLoading, setHistoryLoading] = useState(false)
  const [storage, setStorage] = useState<ProtoRpaDesignerStorageSnapshot | null>(null)
  const [storageLoading, setStorageLoading] = useState(false)
  const [cancelling, setCancelling] = useState(false)
  const activeRunIdRef = useRef('')
  const runStartInFlightRef = useRef(false)
  const definitionJson = stringifyDefinition(definition)
  const trial = useRpaDesignerTrialRun({ contextKey: [workflowId, profileId, targetUrl, definitionJson].join('\u0000') })

  useEffect(() => onRpaDesignerRunEvent(event => {
    if (!event.runId) return
    const activeRunId = activeRunIdRef.current
    if (activeRunId && event.runId !== activeRunId) return
    setRun(current => mergeDesignerRunEvent(current, event))
    if (event.step?.nodeId && (event.step.status === 'failed' || event.step.status === 'paused' || event.step.status === 'cancelled')) {
      onSelectNode(event.step.nodeId)
    }
    if (isDesignerRunFinalEvent(event.eventType) || (event.eventType !== 'step' && isDesignerRunFinalStatus(event.status))) {
      activeRunIdRef.current = ''
      setCancelling(false)
    }
  }), [onSelectNode])

  const loadHistory = useCallback(async (
    requestedWorkflowId = workflowId,
    showToast = false,
    filters: { status?: ProtoRpaDesignerRunStatus | 'all'; keyword?: string; before?: string } = {},
  ) => {
    if (!requestedWorkflowId) {
      setHistory([])
      return
    }
    const status = filters.status ?? historyStatusFilter
    const keyword = filters.keyword ?? historyKeyword
    const before = filters.before ?? localDateTimeInputToISOString(historyBefore)
    setHistoryLoading(true)
    try {
      setHistory(await listRpaDesignerRunHistory(requestedWorkflowId, { limit: 30, status, keyword, before }))
      if (showToast) toast.success('运行历史已刷新')
    } catch (error) {
      toast.error(errorToMessage(error, '加载 Designer 运行历史失败'))
    } finally {
      setHistoryLoading(false)
    }
  }, [historyBefore, historyKeyword, historyStatusFilter, workflowId])

  const loadStorage = useCallback(async (requestedWorkflowId = workflowId, showToast = false) => {
    if (!requestedWorkflowId) {
      setStorage(null)
      return
    }
    setStorageLoading(true)
    try {
      setStorage(await getRpaDesignerStorageSnapshot(requestedWorkflowId))
      if (showToast) toast.success('存储快照已刷新')
    } catch (error) {
      toast.error(errorToMessage(error, '加载 Designer 存储快照失败'))
    } finally {
      setStorageLoading(false)
    }
  }, [workflowId])

  const reset = useCallback(() => {
    activeRunIdRef.current = ''
    setRun(null)
    setHistory([])
    setStorage(null)
    setCancelling(false)
  }, [])

  const pruneHistory = useCallback(async (filter: ProtoRpaDesignerRunPruneFilter = {}) => {
    if (!workflowId) return
    const status = filter.status && filter.status !== 'all' ? filter.status : ''
    const before = stringFromUnknown(filter.before)
    const keyword = stringFromUnknown(filter.keyword)
    const clearAll = !status && !before && !keyword
    if (clearAll && !window.confirm('确定彻底删除当前工作流的所有运行日志和步骤日志吗？此操作不受日志保留数量限制，且无法撤销。')) return
    const conditional = Boolean(status || before || keyword)
    setActionBusy(conditional ? 'run-history:advanced-prune' : 'run-history:prune')
    try {
      const deleted = await pruneRpaDesignerRunHistory(workflowId, { keep: 0, status, before: clearAll ? '' : before, keyword })
      const conditionText = [
        status ? `状态：${designerRunStatusText(status)}` : '',
        before ? `早于：${formatDesignerDateTime(before)}` : '',
        keyword ? `搜索：${keyword}` : '',
      ].filter(Boolean).join(' / ')
      toast.success(conditional
        ? (deleted > 0 ? `已按条件删除 ${deleted} 条日志（${conditionText}）` : `没有符合条件的日志（${conditionText}）`)
        : (deleted > 0 ? `已清空 ${deleted} 条日志` : '没有可清空的日志'))
      if (clearAll) setRun(null)
      await loadHistory(workflowId)
    } catch (error) {
      toast.error(errorToMessage(error, '清理 Designer 运行历史失败'))
    } finally {
      setActionBusy('')
    }
  }, [loadHistory, setActionBusy, workflowId])

  const openHistoryRun = useCallback(async (runId: string) => {
    if (!runId) return
    setActionBusy(`history:${runId}`)
    try {
      const loaded = await getRpaDesignerRunHistory(runId)
      if (loaded) {
        setRun(loaded)
        onOpenLogs()
        setLogFocusRequest(request => request + 1)
        if (loaded.steps.length === 0) toast.warning('已打开运行详情，但这次运行没有返回步骤日志')
      } else {
        toast.warning('没有读取到这次运行详情')
      }
    } catch (error) {
      toast.error(errorToMessage(error, '读取 Designer 运行详情失败'))
    } finally {
      setActionBusy('')
    }
  }, [onOpenLogs, setActionBusy])

  const connect = useCallback(async () => {
    if (!profileId) {
      toast.warning('请选择 Designer 试运行实例')
      return false
    }
    setActionBusy('designer-connect')
    try {
      await startRpaDesignerSession({ profileId, targetUrl })
      toast.success('Designer 目标页面已连接')
      return true
    } catch (error) {
      toast.error(errorToMessage(error, '连接 Designer 目标页面失败'))
      return false
    } finally {
      setActionBusy('')
    }
  }, [profileId, setActionBusy, targetUrl])

  const runWorkflow = useCallback(async (runMode: ProtoRpaDesignerInteractiveRunMode = 'workflow', startNodeId = '', options: RunDesignerOptions = {}) => {
    if (actionBusy === 'designer-connect') return
    if (!workflowId) {
      toast.warning('请先创建或打开一个工作流')
      return
    }
    if ((runMode === 'from-node' || runMode === 'single-node') && !startNodeId) {
      toast.warning('请先选择要运行的节点')
      return
    }
    if (!profileId) {
      toast.warning('请选择 Designer 试运行实例')
      return
    }
    if (runStartInFlightRef.current) return
    runStartInFlightRef.current = true
    const runId = createDesignerRunId()
    const startedAt = new Date().toISOString()
    const effectiveTargetUrl = options.targetUrl || targetUrl
    activeRunIdRef.current = runId
    setCancelling(false)
    setRun({
      runId,
      status: 'running',
      runMode,
      startNodeId,
      profileId,
      targetUrl: effectiveTargetUrl,
      startedAt,
      endedAt: '',
      durationMs: 0,
      steps: [],
      variables: options.resumeContext?.variables || {},
    })
    setActionBusy('designer-run')
    try {
      const result = await trial.run({
        profileId,
        workflowId,
        targetUrl: effectiveTargetUrl,
		definitionJson: options.definitionOverride ? stringifyDefinition(options.definitionOverride) : definitionJson,
        startNodeId,
        runMode,
        runId,
        resumeContextJson: options.resumeContext ? JSON.stringify(options.resumeContext) : '',
        repairCheckpointId: options.repairCheckpoint?.checkpointId,
        repairCheckpointDigest: options.repairCheckpoint?.checkpointDigest,
        repairStateDigest: options.repairCheckpoint?.stateDigest,
      })
      if (!result) {
        activeRunIdRef.current = ''
        setRun(null)
        return
      }
      setRun(result)
      activeRunIdRef.current = ''
      const failedStep = result.steps.find(step => step.status === 'failed')
      const pausedStep = result.steps.find(step => step.status === 'paused')
      const cancelledStep = result.steps.find(step => step.status === 'cancelled')
      const focusedStep = failedStep || pausedStep || cancelledStep
      if (focusedStep?.nodeId) onSelectNode(focusedStep.nodeId)
      if (result.status === 'success') toast.success(options.repairCheckpoint ? '已从修复节点继续运行完成' : options.resumeContext ? '已从断点继续运行完成' : designerRunCompleteText(runMode))
      else if (result.status === 'paused') toast.warning(result.error || String(pausedStep?.output?.['reason'] || '') || 'Designer 已在断点暂停')
      else if (result.status === 'cancelled') toast.warning('Designer 运行已取消')
      else toast.error(result.error || failedStep?.error || 'Designer 试运行失败')
      void loadHistory(workflowId)
      void loadStorage(workflowId)
      return result
    } catch (error) {
      activeRunIdRef.current = ''
      setRun(current => current?.runId === runId ? {
        ...current,
        status: 'failed',
        endedAt: new Date().toISOString(),
        durationMs: elapsedMs(current.startedAt),
        error: errorToMessage(error, 'Designer 试运行失败'),
      } : current)
      toast.error(errorToMessage(error, 'Designer 试运行失败'))
    } finally {
      runStartInFlightRef.current = false
      setCancelling(false)
      setActionBusy('')
    }
	}, [actionBusy, definitionJson, loadHistory, loadStorage, onSelectNode, profileId, setActionBusy, stringifyDefinition, targetUrl, trial, workflowId])

  const cancel = useCallback(async () => {
    if (trial.approval) {
      setCancelling(true)
      await trial.cancel()
      setCancelling(false)
      return
    }
    const runId = activeRunIdRef.current || run?.runId || ''
    if (!runId) {
      toast.warning('没有正在运行的 Designer 任务')
      return
    }
    setCancelling(true)
    try {
      await cancelRpaDesignerRun(runId)
      toast.info('已发送停止请求')
    } catch (error) {
      setCancelling(false)
      toast.error(errorToMessage(error, '停止 Designer 运行失败'))
    }
  }, [run?.runId, trial])

  const resume = useCallback(() => {
    const resumeContext = run?.pauseContext
    if (!resumeContext?.currentNodeId) {
      toast.warning('没有可继续的暂停上下文')
      return
    }
    void runWorkflow('from-node', resumeContext.currentNodeId, {
      resumeContext,
      targetUrl: run?.targetUrl || targetUrl,
    })
  }, [run?.pauseContext, run?.targetUrl, runWorkflow, targetUrl])

  return {
    run,
    setRun,
    logFocusRequest,
    history,
    historyStatusFilter,
    setHistoryStatusFilter,
    historyKeyword,
    setHistoryKeyword,
    historyBefore,
    setHistoryBefore,
    historyLoading,
    storage,
    setStorage,
    storageLoading,
    cancelling,
    running: actionBusy === 'designer-run' || run?.status === 'running',
    paused: run?.status === 'paused' && Boolean(run.pauseContext?.currentNodeId),
    loadHistory,
    loadStorage,
    reset,
    pruneHistory,
    openHistoryRun,
    connect,
    runWorkflow,
    cancel,
    resume,
    trialApproval: trial.approval,
    confirmTrial: trial.confirm,
    cancelTrial: trial.cancel,
  }
}

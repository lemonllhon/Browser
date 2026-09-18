import { useEffect, useMemo, useRef, useState } from 'react'
import {
  getRpaElementSelectorResult,
  consumeRpaAssistantUserPick,
  startRpaDesignerSession,
  startRpaElementSelector,
  stopRpaElementSelector,
  type ProtoRpaElementSelectorResult,
  type RpaAssistantResolvedSelectorPatch,
} from '../../../../../../shared/backend/client'
import { toast } from '../../../../../../shared/components'
import { useBrowserSharedData } from '../../../../stores/browserSharedDataStore'
import { selectorFormControlTypeFromConfig } from '../../editor/fieldModel'
import {
  arrayFromUnknown,
  configToText,
  numberFromUnknown,
  recordFromUnknown,
  stringFromUnknown,
} from '../../model/configValue'
import { errorToMessage } from '../../model/errors'
import type { DefinitionChangeHandler, WorkflowNode } from '../../model/types'
import { selectorAdapterInsightForNode, selectorWriteTargetsForNode } from '../adapterRegistry'
import { createClickFormActions } from '../actions/createClickFormActions'
import { createControlFlowActions } from '../actions/createControlFlowActions'
import { createTargetActions } from '../actions/createTargetActions'
import { selectorFormControlType } from '../elementModel'
import {
  clickNodeListSelector,
  cloneSelectorListCaptureDraft,
  createSelectorListCaptureDraft,
  getTextNodeListSelector,
} from '../listCaptureModel'
import {
  appendSelectorHistory,
  selectorApplyConfigPatch,
} from '../provenanceModel'
import type {
  ElementSelectorState,
  ElementSelectorStatePatch,
  SelectorListCaptureDraft,
  SelectorValueKind,
} from '../types'
import { selectorResultIsUsable } from '../viewModel'
import { resolveAndCommitUserPickBatch } from '../userPickBatch'
import {
  selectorConditionGroupConfigPath,
  selectorConditionPathConfigPath,
} from '../conditionModel'
import {
  createManualPickGroundingScope,
  nextFormFieldSelectorConfigPath,
  selectorCandidateID,
  selectorConfigPath,
} from '../../../../rpa/selectorAssignments'
import { useSelectorListCapture } from './useSelectorListCapture'

type UseElementSelectorControllerParams = {
  selectedNode: WorkflowNode | null
  selectedNodeLabel: string
  selectorState: ElementSelectorState
  onSelectorStateChange: (patch: ElementSelectorStatePatch) => void
  onDefinitionChange: DefinitionChangeHandler
  onResolvedSelectorAssignment?: (patch: RpaAssistantResolvedSelectorPatch | RpaAssistantResolvedSelectorPatch[], configPatch?: Record<string, unknown>) => void
}

type SelectorResultHandlers = {
  patchListCapture: (patch: Partial<SelectorListCaptureDraft> | ((current: SelectorListCaptureDraft) => Partial<SelectorListCaptureDraft>)) => void
  applyClickListItemToNode: (selector: string, kind: SelectorValueKind, result: ProtoRpaElementSelectorResult, message?: string) => void
  applyClickTargetToNode: (result: ProtoRpaElementSelectorResult, message?: string) => void
  applyLoopElementsListSelectorToNode: (selector: string, kind: SelectorValueKind, result: ProtoRpaElementSelectorResult, patch?: Record<string, unknown>, message?: string) => void
  applyLoopDataElementsSelectorToNode: (selector: string, kind: SelectorValueKind, result: ProtoRpaElementSelectorResult, patch?: Record<string, unknown>, message?: string) => void
}

function useElementSelectorController({
  selectedNode,
  selectedNodeLabel,
  selectorState,
  onSelectorStateChange,
  onDefinitionChange,
  onResolvedSelectorAssignment,
}: UseElementSelectorControllerParams) {
const { profiles, loading } = useBrowserSharedData(['profiles'])

const { profileId, targetUrl, selectorStartDelayMs, session, result, formControls, history, repair, listCapture, listCaptureHistory, autoStartRequest } = selectorState

const [busyAction, setBusyAction] = useState<'connect' | 'start' | 'stop' | 'refresh' | null>(null)

const [selectorDelayRemainingMs, setSelectorDelayRemainingMs] = useState(0)

const selectorTargets = useMemo(() => selectorWriteTargetsForNode(selectedNode), [selectedNode])

const [selectedTargetKey, setSelectedTargetKey] = useState('')

const selectedTarget = selectorTargets.find(item => item.key === selectedTargetKey) || selectorTargets[0] || null

const handledAutoStartRequestRef = useRef('')

const selectorDelayTimerRef = useRef<number | null>(null)

const selectorDelayResolveRef = useRef<((completed: boolean) => void) | null>(null)

const selectorPanelUnmountedRef = useRef(false)

const selectorResultHandlersRef = useRef<Partial<SelectorResultHandlers>>({})

const profileOptions = useMemo(() => [
    { value: '', label: profiles.length > 0 ? '选择 RPA 专用实例' : '暂无实例' },
    ...profiles.map(profile => ({
      value: profile.profileId,
      label: `${profile.profileName || profile.profileId}${profile.running ? ' / 运行中' : ' / 可启动'}`,
    })),
  ], [profiles])

const selectedProfile = useMemo(
    () => profiles.find(profile => profile.profileId === profileId) || null,
    [profiles, profileId],
  )

const selectedClickMode = selectedNode?.type === 'event-click' ? configToText(selectedNode.config.clickMode || 'single') || 'single' : ''

const singlePickerDisabled = selectedClickMode === 'collect-targets'

const listPickerDisabled = selectedNode?.type === 'event-click' && ['single', 'multi-clicks', 'long-press'].includes(selectedClickMode)

const selectedNodeListSelector = useMemo(() => getTextNodeListSelector(selectedNode), [selectedNode])

const selectedClickNodeListSelector = useMemo(() => clickNodeListSelector(selectedNode), [selectedNode])

const connected = !!session?.connected

const selectorActive = !!session?.selectorActive

const selectorResult = selectorResultIsUsable(result) ? result : null

const selectorAdapterInsight = useMemo(
    () => selectorAdapterInsightForNode(selectedNode, selectorResult, selectorTargets),
    [selectedNode, selectorResult, selectorTargets],
  )

const readLatestSelectorResult = async (emptyMessage: string) => {
    if (selectorResult) return selectorResult
    const activeProfileId = session?.profileId || profileId
    if (!activeProfileId) {
      toast.warning('请先选择 RPA 专用实例并完成一次元素拾取')
      return null
    }
    try {
      setBusyAction('refresh')
      const nextResult = await getRpaElementSelectorResult(activeProfileId)
      const usableResult = selectorResultIsUsable(nextResult)
      onSelectorStateChange(current => ({
        result: usableResult ? nextResult : current.result,
        history: usableResult ? appendSelectorHistory(current.history, nextResult) : current.history,
        ...(usableResult && current.session ? { session: { ...current.session, selectorActive: false } } : {}),
      }))
      if (!usableResult) {
        toast.warning(emptyMessage)
        return null
      }
      return nextResult
    } catch (error) {
      const message = errorToMessage(error, '读取最近拾取结果失败')
      if (message.includes('实例未运行') || message.includes('debug port') || message.includes('CDP')) {
        onSelectorStateChange({ session: null, result: null, formControls: [] })
      }
      toast.error(message)
      return null
    } finally {
      setBusyAction(null)
    }
  }

useEffect(() => {
    const recommendedKey = selectorAdapterInsight?.recommendedTargetKey
    setSelectedTargetKey(current => {
      if (recommendedKey && selectorTargets.some(target => target.key === recommendedKey)) return recommendedKey
      if (current && selectorTargets.some(target => target.key === current)) return current
      return selectorTargets[0]?.key || ''
    })
  }, [selectorTargets, selectorAdapterInsight?.recommendedTargetKey])

useEffect(() => {
    if (!session?.selectorActive || !session.profileId) return
    const timer = window.setInterval(() => {
      void refreshSelectorResult(session.profileId, true)
    }, 1000)
    return () => window.clearInterval(timer)
  }, [session?.selectorActive, session?.profileId])

useEffect(() => {
    selectorPanelUnmountedRef.current = false
    return () => {
      selectorPanelUnmountedRef.current = true
      if (selectorDelayTimerRef.current !== null) {
        window.clearInterval(selectorDelayTimerRef.current)
        selectorDelayTimerRef.current = null
      }
      selectorDelayResolveRef.current?.(false)
      selectorDelayResolveRef.current = null
    }
  }, [])

const connectDesignerSession = async () => {
    if (!profileId) {
      toast.warning('请选择 RPA 专用实例')
      return null
    }
    const info = await startRpaDesignerSession({ profileId, targetUrl })
    onSelectorStateChange({ session: info })
    return info
  }

const ensureSelectorSession = async () => {
    if (session?.connected && session.profileId === profileId) return session
    const info = await connectDesignerSession()
    if (!info) return null
    if (!info.connected || !info.profileId) {
      throw new Error('专用实例连接未完成，请稍后重试')
    }
    return info
  }

const handleConnect = async () => {
    try {
      setBusyAction('connect')
      const info = await connectDesignerSession()
      if (info?.connected) toast.success('专用实例已连接')
    } catch (error) {
      toast.error(errorToMessage(error, '专用实例连接失败'))
    } finally {
      setBusyAction(null)
    }
  }

const waitForSelectorStartDelay = async () => {
    const delayMs = Math.max(0, Math.min(600000, numberFromUnknown(selectorStartDelayMs, 0)))
    if (delayMs <= 0 || selectorPanelUnmountedRef.current) return !selectorPanelUnmountedRef.current

    if (selectorDelayTimerRef.current !== null) {
      window.clearInterval(selectorDelayTimerRef.current)
      selectorDelayTimerRef.current = null
    }
    selectorDelayResolveRef.current?.(false)

    const deadline = Date.now() + delayMs
    setSelectorDelayRemainingMs(delayMs)
    toast.info(`将在 ${Math.ceil(delayMs / 1000)} 秒后开始拾取，请保持目标内容展开`)

    return await new Promise<boolean>(resolve => {
      selectorDelayResolveRef.current = resolve
      const tick = () => {
        const remaining = Math.max(0, deadline - Date.now())
        setSelectorDelayRemainingMs(remaining)
        if (remaining <= 0) {
          if (selectorDelayTimerRef.current !== null) {
            window.clearInterval(selectorDelayTimerRef.current)
            selectorDelayTimerRef.current = null
          }
          selectorDelayResolveRef.current = null
          resolve(true)
        }
      }
      selectorDelayTimerRef.current = window.setInterval(tick, 100)
      tick()
    })
  }

const handleStartSelector = async (mode: 'single' | 'list-root' | 'list-field' = 'single', listRootDraft?: SelectorListCaptureDraft) => {
    if (selectedClickMode === 'collect-targets' && mode === 'single') {
      toast.info('采集点击对象模式请先拾取列表项；确定列表范围后再拾取列表内点击目标')
      return
    }
    if (listPickerDisabled && mode === 'list-root') {
      toast.info('单元素点击和多元素点击请使用“开始拾取”，不需要列表拾取')
      return
    }
    try {
      setBusyAction('start')
      const currentSession = await ensureSelectorSession()
      if (!currentSession?.profileId) return
      if (!await waitForSelectorStartDelay()) return
      let fieldModeItemSelector = selectedNode?.type === 'event-click'
        ? (selectedClickNodeListSelector?.selector || '')
        : listCapture.itemSelector.trim()
      let fieldModeFindBy = selectedNode?.type === 'event-click'
        ? (selectedClickNodeListSelector?.kind || 'cssSelector')
        : listCapture.itemFindBy
      if (mode === 'list-field' && !fieldModeItemSelector) {
        if (selectedNode?.type === 'event-click' && selectedClickNodeListSelector?.kind === 'cssSelector') {
          fieldModeItemSelector = selectedClickNodeListSelector.selector
          fieldModeFindBy = selectedClickNodeListSelector.kind
        } else if (selectedNodeListSelector?.kind === 'cssSelector') {
          fieldModeItemSelector = selectedNodeListSelector.selector
          fieldModeFindBy = selectedNodeListSelector.kind
          selectorResultHandlersRef.current.patchListCapture?.({ itemSelector: selectedNodeListSelector.selector, itemFindBy: selectedNodeListSelector.kind })
        } else {
          toast.warning('请先完成列表拾取，或选择一个已填写 CSS selector 的「获取内容 / 点击元素」节点')
          return
        }
      }
      if (mode === 'list-field' && fieldModeFindBy !== 'cssSelector') {
        toast.warning('字段识别需要 CSS Selector 作为列表项选择器；XPath 可以运行采集，但不能用于页面可视化字段识别')
        return
      }
      const selectorContextValue: Record<string, unknown> = mode === 'list-field'
        ? {
            itemSelector: fieldModeItemSelector,
            listId: selectedNode?.type === 'event-click' ? 'clickTargets' : (listCapture.listId.trim() || 'items'),
            fields: selectedNode?.type === 'event-click'
              ? [{ relativeSelector: stringFromUnknown(selectedNode.config.targetSelector) || 'a[href], button, [role="button"]' }]
              : listCapture.fields.map(field => ({ relativeSelector: field.relativeSelector })),
          }
        : mode === 'list-root' && selectedNode?.type === 'forms'
          ? { purpose: 'form-controls' }
        : mode === 'single' && selectedNode?.type === 'event-click'
          ? { purpose: 'click-target' }
        : {}
      const listIndex = listCaptureHistory.length + (listRootDraft ? 1 : 0)
      const configPath = manualPickConfigPath(selectedNode, selectedTarget, mode, listIndex, listCapture.fields.length)
      if (selectedNode && configPath) {
        try {
          selectorContextValue.grounding = createManualPickGroundingScope(selectedNode, configPath, createManualPickOperationID())
        } catch {
          // Catalog-less utility actions remain display-only until their owning contract declares a selector path.
        }
      }
      const selectorContext = Object.keys(selectorContextValue).length > 0 ? JSON.stringify(selectorContextValue) : ''
      const info = await startRpaElementSelector(currentSession.profileId, mode, selectorContext)
      onSelectorStateChange({ session: info, result: null, formControls: [] })
      if (mode === 'list-root') {
        if (selectedNode?.type === 'event-click') {
          toast.info('点击元素列表识别已启动，请点击任意一条可重复的列表项')
        } else if (selectedNode?.type === 'loop-elements') {
          toast.info('循环元素列表识别已启动，请点击任意一条可重复的列表项')
        } else if (selectedNode?.type === 'loop-data') {
          toast.info('循环数据的元素列表识别已启动，请点击任意一条可重复的列表项')
        } else {
          selectorResultHandlersRef.current.patchListCapture?.(listRootDraft ? cloneSelectorListCaptureDraft(listRootDraft) : { ...createSelectorListCaptureDraft(), listId: listCapture.listId || 'items', variableName: listCapture.variableName || 'items' })
          toast.info('列表识别已启动，请点击任意一条列表项')
        }
      } else if (mode === 'list-field') {
        toast.info(selectedNode?.type === 'event-click' ? '点击目标识别已启动，请在蓝色虚线列表范围内点击可点击元素' : '字段识别已启动，请在蓝色虚线列表范围内点击字段')
      } else {
        toast.info('元素拾取已启动')
      }
    } catch (error) {
      toast.error(errorToMessage(error, '启动元素拾取失败'))
    } finally {
      setBusyAction(null)
      setSelectorDelayRemainingMs(0)
    }
  }

useEffect(() => {
    if (!autoStartRequest || handledAutoStartRequestRef.current === autoStartRequest.id) return
    if (!profileId) {
      toast.warning('请先选择 RPA 专用实例')
      onSelectorStateChange(current => current.autoStartRequest?.id === autoStartRequest.id ? { autoStartRequest: null } : {})
      return
    }
    if (selectorActive || busyAction) return
    handledAutoStartRequestRef.current = autoStartRequest.id
    void handleStartSelector(autoStartRequest.mode).finally(() => {
      onSelectorStateChange(current => current.autoStartRequest?.id === autoStartRequest.id ? { autoStartRequest: null } : {})
    })
  }, [autoStartRequest, busyAction, profileId, selectorActive])

const handleStopSelector = async () => {
    const activeProfileId = session?.profileId || profileId
    if (!activeProfileId) return
    try {
      setBusyAction('stop')
      const info = await stopRpaElementSelector(activeProfileId)
      onSelectorStateChange({ session: info, result: null, formControls: [] })
      toast.success('元素拾取已停止')
    } catch (error) {
      toast.error(errorToMessage(error, '停止元素拾取失败'))
    } finally {
      setBusyAction(null)
    }
  }

const refreshSelectorResult = async (activeProfileId = session?.profileId || profileId, silent = false) => {
    if (!activeProfileId) return
    try {
      if (!silent) setBusyAction('refresh')
      const nextResult = await getRpaElementSelectorResult(activeProfileId)
      const usableResult = selectorResultIsUsable(nextResult)
      const listMode = stringFromUnknown(nextResult.listData?.mode)
      const detectedFormControls = listMode === 'form-controls' ? arrayFromUnknown(nextResult.listData?.formControls) : []
      onSelectorStateChange(current => ({
        // List results are consumed by the backend; later empty polls are not a new pick.
        // Retain the root selector and its token together with the detected controls.
        result: usableResult ? nextResult : current.result,
        formControls: listMode === 'form-controls' ? detectedFormControls : current.formControls,
        history: usableResult ? appendSelectorHistory(current.history, nextResult) : current.history,
      }))
      if (usableResult) {
        if (listMode === 'form-controls' && selectedNode?.type === 'forms') {
          const count = detectedFormControls.length
          toast.success(count > 0 ? `已识别 ${count} 个表单控件，请选择要回填的控件` : '没有识别到可回填的表单控件，请重新点击表单容器或控件')
        } else if (listMode === 'list-root') {
          const itemSelector = stringFromUnknown(nextResult.listData?.itemSelector) || nextResult.cssSelector
          if (selectedNode?.type === 'event-click') {
            selectorResultHandlersRef.current.applyClickListItemToNode?.(itemSelector, 'cssSelector', nextResult, `已识别 ${numberFromUnknown(nextResult.listData?.itemCount, 0)} 条列表项，并写入点击元素的列表项选择器`)
          } else if (selectedNode?.type === 'loop-elements') {
            selectorResultHandlersRef.current.applyLoopElementsListSelectorToNode?.(itemSelector, 'cssSelector', nextResult, {}, `已识别 ${numberFromUnknown(nextResult.listData?.itemCount, 0)} 条循环元素，并写入循环元素选择器`)
          } else if (selectedNode?.type === 'loop-data') {
            selectorResultHandlersRef.current.applyLoopDataElementsSelectorToNode?.(itemSelector, 'cssSelector', nextResult, {}, `已识别 ${numberFromUnknown(nextResult.listData?.itemCount, 0)} 条元素数据，并写入循环数据节点`)
          } else {
            selectorResultHandlersRef.current.patchListCapture?.({
              itemSelector,
              itemFindBy: 'cssSelector',
              itemCount: numberFromUnknown(nextResult.listData?.itemCount, 0),
              phase: 'naming',
              pendingField: null,
              groundingResult: nextResult,
            })
            toast.success(`已识别 ${numberFromUnknown(nextResult.listData?.itemCount, 0)} 条列表项，请填写列表 ID`)
          }
        } else if (listMode === 'list-field') {
          if (selectedNode?.type === 'event-click') {
            selectorResultHandlersRef.current.applyClickTargetToNode?.(nextResult, `已识别 ${numberFromUnknown(nextResult.listData?.fieldCount, 0)} 个同列点击目标，并写入点击目标选择器`)
          } else {
            selectorResultHandlersRef.current.patchListCapture?.({ phase: 'field-review', pendingField: nextResult })
            toast.success(`已识别 ${numberFromUnknown(nextResult.listData?.fieldCount, 0)} 个同列字段，请确认字段配置`)
          }
        }
        if (!listMode) onSelectorStateChange({ session: session ? { ...session, selectorActive: false } : session })
        if (silent && !listMode) toast.success('已拾取页面元素')
      }
    } catch (error) {
      const message = errorToMessage(error, '获取拾取结果失败')
      if (message.includes('实例未运行') || message.includes('debug port') || message.includes('CDP')) {
        onSelectorStateChange({ session: null, result: null, formControls: [] })
      }
      if (!silent) toast.error(message)
    } finally {
      if (!silent) setBusyAction(null)
    }
  }

const handleCopy = async (value: string, label: string) => {
    if (!value) return
    try {
      await navigator.clipboard.writeText(value)
      toast.success(`${label} 已复制`)
    } catch {
      toast.error('复制失败')
    }
  }

const resolveUserPickPatch = async ({ result: pickResult, configPath, kind, selector }: {
  result: ProtoRpaElementSelectorResult
  configPath: string
  kind: SelectorValueKind
  selector: string
}): Promise<RpaAssistantResolvedSelectorPatch | null> => {
    if (!selectedNode) return null
    if (!pickResult.userPickToken || !onResolvedSelectorAssignment) {
      toast.error('当前拾取结果没有可用的后端绑定令牌，请重新开始拾取')
      return null
    }
    try {
      const candidateId = selectorCandidateID(pickResult.selectorCandidates, kind, selector)
      const patch = await consumeRpaAssistantUserPick(pickResult.userPickToken, candidateId)
      if (patch.nodeId !== selectedNode.id || patch.configPath !== configPath) throw new Error('拾取令牌与当前 selector 字段不匹配')
      return patch
    } catch (error) {
      const code = error && typeof error === 'object' && 'code' in error ? String(error.code) : ''
      toast.error(code === 'navigation_changed'
        ? '拾取后页面地址已改变，请在当前页面重新拾取后回填'
        : errorToMessage(error, '后端无法解析当前拾取结果，请重新拾取'))
      return null
    }
  }

const applyUserPickPatch = async (input: {
  result: ProtoRpaElementSelectorResult
  configPath: string
  kind: SelectorValueKind
  selector: string
  configPatch: Record<string, unknown>
}): Promise<boolean> => {
    const patch = await resolveUserPickPatch(input)
    if (!patch || !onResolvedSelectorAssignment) return false
    onResolvedSelectorAssignment(patch, input.configPatch)
    return true
  }

const applyUserPickPatches = async (inputs: Array<{
  result: ProtoRpaElementSelectorResult
  configPath: string
  kind: SelectorValueKind
  selector: string
  configPatch: Record<string, unknown>
}>): Promise<boolean> => {
    if (!onResolvedSelectorAssignment || inputs.length === 0) return false
    return resolveAndCommitUserPickBatch(inputs, resolveUserPickPatch, resolved => {
      onResolvedSelectorAssignment(resolved, inputs[0].configPatch)
    })
  }

const actionContext = {
  selectedNode,
  selectedNodeLabel,
  onDefinitionChange,
  onSelectorStateChange,
  readLatestSelectorResult,
  applyUserPickPatch,
}
const clickFormActions = createClickFormActions(actionContext)
const controlFlowActions = createControlFlowActions(actionContext)
const targetActions = createTargetActions(actionContext)
const listCaptureController = useSelectorListCapture({
  selectedNode,
  selectedNodeLabel,
  selectorResult,
  selectedNodeListSelector,
  listCapture,
  listCaptureHistory,
  session,
  onSelectorStateChange,
  applyUserPickPatches,
  handleStartSelector,
  handleStopSelector,
})
selectorResultHandlersRef.current = {
  patchListCapture: listCaptureController.patchListCapture,
  applyClickListItemToNode: clickFormActions.applyClickListItemToNode,
  applyClickTargetToNode: clickFormActions.applyClickTargetToNode,
  applyLoopElementsListSelectorToNode: controlFlowActions.applyLoopElementsListSelectorToNode,
  applyLoopDataElementsSelectorToNode: targetActions.applyLoopDataElementsSelectorToNode,
}

const handleApplySelector = async (kind: SelectorValueKind, overrideSelector = '') => {
    if (!selectedNode || !selectorResult) {
      toast.warning('请先选择节点并拾取元素')
      return
    }
    if (selectedNode.type === 'event-click' && configToText(selectedNode.config.clickMode || 'single') === 'multi-clicks') {
      void clickFormActions.applyPickedAsMultiClick(overrideSelector, kind)
      return
    }
    if (selectedNode.type === 'forms') {
      void clickFormActions.applyFormsToNode({
        formAction: 'set',
        type: selectorFormControlType(selectorResult, selectorFormControlTypeFromConfig(selectedNode.config.type)),
      })
      return
    }
    const target = selectorTargets.find(item => item.key === selectedTargetKey) || selectorTargets[0]
    if (!target) {
      toast.warning('当前节点没有可回填的 selector 字段')
      return
    }
    const selectorValue = overrideSelector || (kind === 'xpath' ? selectorResult.xpath : selectorResult.cssSelector)
    if (!selectorValue) {
      toast.warning(kind === 'xpath' ? '当前结果没有 XPath' : '当前结果没有 CSS Selector')
      return
    }

    const configPatch = selectorApplyConfigPatch(selectedNode, target, kind, selectorValue, selectorResult, repair)
    const applied = await applyUserPickPatch({
      result: selectorResult,
      configPath: manualPickConfigPath(selectedNode, target, 'single', listCaptureHistory.length, listCapture.fields.length),
      kind,
      selector: selectorValue,
      configPatch,
    })
    if (!applied) return
    if (repair) onSelectorStateChange({ repair: null })
    toast.success(repair ? `已修复并回填到「${selectedNodeLabel || selectedNode.label || selectedNode.type}」` : `已回填到「${selectedNodeLabel || selectedNode.label || selectedNode.type}」`)
  }

return {
  selectedNode,
  selectedNodeLabel,
  onSelectorStateChange,
  profileId,
  targetUrl,
  selectorStartDelayMs,
  session,
  result,
  formControls,
  history,
  repair,
  listCapture,
  listCaptureHistory,
  loading,
  busyAction,
  selectorDelayRemainingMs,
  profileOptions,
  selectedProfile,
  singlePickerDisabled,
  listPickerDisabled,
  selectedClickNodeListSelector,
  connected,
  selectorActive,
  selectorResult,
  selectorAdapterInsight,
  selectorTargets,
  selectedTarget,
  setSelectedTargetKey,
  handleConnect,
  handleStartSelector,
  handleStopSelector,
  refreshSelectorResult,
  handleCopy,
  handleApplySelector,
  ...clickFormActions,
  ...controlFlowActions,
  ...targetActions,
  ...listCaptureController,
}
}

export { useElementSelectorController }

function manualPickConfigPath(
  node: WorkflowNode | null,
  target: { key: string; keyPath?: Array<string | number> } | null,
  mode: 'single' | 'list-root' | 'list-field',
  listIndex: number,
  fieldIndex: number,
): string {
  if (!node) return ''
  if (node.type === 'event-click' && mode === 'list-root') return '/config/itemSelector'
  if (node.type === 'event-click' && mode === 'list-field') return '/config/targetSelector'
  if (node.type === 'event-click' && mode === 'single' && configToText(node.config.clickMode) === 'multi-clicks') {
    return `/config/multiClicks/${arrayFromUnknown(node.config.multiClicks).length}/selector`
  }
  if (node.type === 'forms' && mode === 'list-root') return '/config/formPickerRoot/selector'
  if (node.type === 'forms') return nextFormFieldSelectorConfigPath(node.config)
  if (node.type === 'javascript-code') return '/config/selectorJavascript/selector'
  if (node.type === 'conditions') {
    return selectorConditionPathConfigPath(node.config.conditions, stringFromUnknown(node.config.conditionInsertMode) || 'append-first')
  }
  if (node.type === 'while-loop') {
    return selectorConditionGroupConfigPath(node.config.conditions, stringFromUnknown(node.config.conditionInsertMode) || 'append-first')
  }
  if (node.type === 'get-text' && mode === 'list-root') return `/config/listCaptures/${listIndex}/itemSelector`
  if (node.type === 'get-text' && mode === 'list-field') return `/config/listCaptures/${listIndex}/fields/${fieldIndex}/relativeSelector`
  if (target?.key.startsWith('dynamicCapture.actionGroups.append.')) {
    const dynamic = recordFromUnknown(node.config.dynamicCapture)
    return `/config/dynamicCapture/actionGroups/${arrayFromUnknown(dynamic.actionGroups).length}/optionSelector`
  }
  if (target?.key.startsWith('dynamicCapture.captureFields.append.')) {
    const dynamic = recordFromUnknown(node.config.dynamicCapture)
    return `/config/dynamicCapture/captureFields/${arrayFromUnknown(dynamic.captureFields).length}/selector`
  }
  return target ? selectorConfigPath(target.key, target.keyPath) : ''
}

function createManualPickOperationID(): string {
  return globalThis.crypto?.randomUUID?.() || `manual-pick-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`
}

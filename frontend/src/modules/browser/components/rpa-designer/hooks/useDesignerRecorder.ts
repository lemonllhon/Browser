import { useCallback, useEffect, useRef, useState, type Dispatch, type MutableRefObject, type SetStateAction } from 'react'
import {
  getRpaDesignerRecorderResult,
  startRpaDesignerRecorder,
  stopRpaDesignerRecorder,
} from '../../../../../shared/backend/client'
import { toast } from '../../../../../shared/components'
import { cloneConfig } from '../model/configValue'
import { errorToMessage } from '../model/errors'
import type { DefinitionChangeHandler, WorkflowDefinition } from '../model/types'
import {
  appendRecordedEventsToDefinition,
  loadStoredRecorderState,
  mergeRecorderEvents,
  saveStoredRecorderState,
} from '../workflow/recorderModel'
import type { RecorderState } from '../workflow/types'

type RecorderProfile = {
  profileId: string
  running: boolean
}

type Options = {
  workflowId: string
  profiles: RecorderProfile[]
  resolvedProfileId: string
  definitionRef: MutableRefObject<WorkflowDefinition>
  updateDefinition: DefinitionChangeHandler
  setActionBusy: Dispatch<SetStateAction<string>>
  onSelectNode: (nodeId: string) => void
  onOpenWorkflows: () => void
}

const emptyRecorderState = (): RecorderState => ({
  profileId: '',
  session: null,
  active: false,
  restoreRequested: false,
  events: [],
  appliedEventIds: [],
})

export function useDesignerRecorder({
  workflowId,
  profiles,
  resolvedProfileId,
  definitionRef,
  updateDefinition,
  setActionBusy,
  onSelectNode,
  onOpenWorkflows,
}: Options) {
  const [recorder, setRecorder] = useState<RecorderState>(emptyRecorderState)
  const [loadedWorkflowId, setLoadedWorkflowId] = useState('')
  const recoveryKeyRef = useRef('')
  const autoStopNoticeRef = useRef('')

  const finishLocally = useCallback((profileId: string, message = '') => {
    setRecorder(current => {
      if (profileId && current.profileId && current.profileId !== profileId) return current
      return {
        ...current,
        active: false,
        restoreRequested: false,
        session: current.session ? { ...current.session, recorderActive: false } : current.session,
      }
    })
    if (message) {
      const noticeKey = `${profileId}:${message}`
      if (autoStopNoticeRef.current !== noticeKey) {
        autoStopNoticeRef.current = noticeKey
        toast.info(message)
      }
    }
  }, [])

  useEffect(() => {
    if (!workflowId) {
      setRecorder(emptyRecorderState())
      setLoadedWorkflowId('')
      recoveryKeyRef.current = ''
      return
    }
    setRecorder(loadStoredRecorderState(workflowId, resolvedProfileId || profiles[0]?.profileId || ''))
    setLoadedWorkflowId(workflowId)
    recoveryKeyRef.current = ''
  }, [workflowId])

  useEffect(() => {
    if (!recorder.profileId && resolvedProfileId) {
      setRecorder(current => ({ ...current, profileId: resolvedProfileId }))
    }
  }, [recorder.profileId, resolvedProfileId])

  useEffect(() => {
    if (!recorder.active || !recorder.profileId || profiles.length === 0) return
    const profile = profiles.find(item => item.profileId === recorder.profileId)
    if (profile?.running) return
    finishLocally(recorder.profileId, '录制已自动结束：对应实例浏览器已关闭或连接中断')
  }, [finishLocally, profiles, recorder.active, recorder.profileId])

  useEffect(() => {
    if (!recorder.active || !recorder.profileId) return
    let cancelled = false
    async function pullRecorderEvents() {
      try {
        const result = await getRpaDesignerRecorderResult(recorder.profileId)
        if (cancelled) return
        setRecorder(current => current.profileId === recorder.profileId ? {
          ...current,
          active: result.active,
          restoreRequested: false,
          events: mergeRecorderEvents(current.events, result.events),
          session: current.session ? { ...current.session, recorderActive: result.active } : current.session,
        } : current)
      } catch {
        if (!cancelled) {
          finishLocally(recorder.profileId, '录制已自动结束：实例浏览器已关闭或连接中断')
        }
      }
    }
    const timer = window.setInterval(() => void pullRecorderEvents(), 1200)
    void pullRecorderEvents()
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [finishLocally, recorder.active, recorder.profileId])

  useEffect(() => {
    if (!workflowId || loadedWorkflowId !== workflowId) return
    saveStoredRecorderState(workflowId, recorder)
  }, [loadedWorkflowId, recorder, workflowId])

  useEffect(() => {
    if (!workflowId || loadedWorkflowId !== workflowId) return
    const profileId = recorder.profileId || resolvedProfileId
    if (!profileId || recorder.active) return
    const shouldRestoreScript = recorder.restoreRequested
    const profile = profiles.find(item => item.profileId === profileId)
    if (shouldRestoreScript && profile && !profile.running) return
    const recoveryKey = `${workflowId}:${profileId}:${shouldRestoreScript ? 'restore' : 'probe'}:${profile?.running ? 'running' : 'unknown'}`
    if (recoveryKeyRef.current === recoveryKey) return
    recoveryKeyRef.current = recoveryKey
    let cancelled = false

    async function recoverRecorderSession() {
      try {
        const result = await getRpaDesignerRecorderResult(profileId)
        if (cancelled) return
        if (result.active) {
          setRecorder(current => {
            if (current.profileId && current.profileId !== profileId) return current
            return {
              ...current,
              profileId,
              active: true,
              restoreRequested: false,
              events: mergeRecorderEvents(current.events, result.events),
              session: current.session ? { ...current.session, recorderActive: true } : current.session,
            }
          })
          toast.success('已恢复正在运行的录制会话')
          return
        }
        if (!shouldRestoreScript) return
        const session = await startRpaDesignerRecorder(profileId)
        if (cancelled) return
        setRecorder(current => {
          if (current.profileId && current.profileId !== profileId) return current
          return {
            ...current,
            profileId,
            active: true,
            restoreRequested: false,
            session: { ...session, recorderActive: true },
          }
        })
        toast.success('已重新注入录制脚本，并保留当前录制草稿')
      } catch {
        // Silent probe keeps an unavailable browser from interrupting workflow editing.
      }
    }

    void recoverRecorderSession()
    return () => {
      cancelled = true
    }
  }, [loadedWorkflowId, profiles, recorder.active, recorder.profileId, recorder.restoreRequested, resolvedProfileId, workflowId])

  const start = useCallback(async () => {
    if (!workflowId) {
      toast.warning('请先创建或打开一个工作流')
      return
    }
    const profileId = resolvedProfileId || recorder.profileId
    if (!profileId) {
      toast.warning('请选择录制实例')
      return
    }
    setActionBusy('recorder-start')
    try {
      const session = await startRpaDesignerRecorder(profileId)
      autoStopNoticeRef.current = ''
      setRecorder(current => ({
        profileId,
        session,
        active: true,
        restoreRequested: false,
        events: current.restoreRequested ? current.events : [],
        appliedEventIds: current.restoreRequested ? current.appliedEventIds : [],
      }))
      toast.success('录制器已启动，请在实例页面中操作')
    } catch (error) {
      toast.error(errorToMessage(error, '启动录制器失败'))
    } finally {
      setActionBusy('')
    }
  }, [recorder.profileId, resolvedProfileId, setActionBusy, workflowId])

  const refresh = useCallback(async (showToast = false) => {
    const profileId = recorder.profileId || resolvedProfileId
    if (!profileId) return
    try {
      const result = await getRpaDesignerRecorderResult(profileId)
      setRecorder(current => ({
        ...current,
        profileId,
        active: result.active,
        restoreRequested: result.active ? false : current.restoreRequested,
        events: mergeRecorderEvents(current.events, result.events),
        session: current.session ? { ...current.session, recorderActive: result.active } : current.session,
      }))
      if (showToast) toast.success(`已同步 ${result.events.length} 条录制事件`)
    } catch (error) {
      toast.error(errorToMessage(error, '刷新录制事件失败'))
    }
  }, [recorder.profileId, resolvedProfileId])

  const stop = useCallback(async () => {
    const profileId = recorder.profileId || resolvedProfileId
    if (!profileId) {
      toast.warning('没有可停止的录制实例')
      return
    }
    setActionBusy('recorder-stop')
    try {
      const result = await stopRpaDesignerRecorder(profileId)
      setRecorder(current => ({
        ...current,
        profileId,
        active: false,
        restoreRequested: false,
        events: mergeRecorderEvents(current.events, result.events),
        session: current.session ? { ...current.session, recorderActive: false } : current.session,
      }))
      toast.success(`录制已停止，收集 ${result.events.length} 条事件`)
    } catch (error) {
      toast.error(errorToMessage(error, '停止录制器失败'))
    } finally {
      setActionBusy('')
    }
  }, [recorder.profileId, resolvedProfileId, setActionBusy])

  const clear = useCallback(async () => {
    const hasRecorderDraft = recorder.active || recorder.restoreRequested || recorder.events.length > 0 || recorder.appliedEventIds.length > 0
    if (!hasRecorderDraft) {
      toast.info('暂无可清空的录制内容')
      return
    }
    const profileId = recorder.profileId || resolvedProfileId
    setActionBusy('recorder-clear')
    let stopFailed = false
    try {
      if (recorder.active && profileId) {
        try {
          await stopRpaDesignerRecorder(profileId)
        } catch {
          stopFailed = true
        }
      }
      autoStopNoticeRef.current = ''
      setRecorder(current => ({
        ...current,
        active: false,
        restoreRequested: false,
        events: [],
        appliedEventIds: [],
        session: current.session ? { ...current.session, recorderActive: false } : current.session,
      }))
      toast.success(stopFailed ? '录制内容已清空；实例连接已失效' : '录制内容已清空')
    } finally {
      setActionBusy('')
    }
  }, [recorder, resolvedProfileId, setActionBusy])

  const appendEvents = useCallback(() => {
    if (!workflowId) {
      toast.warning('请先创建或打开一个工作流')
      return
    }
    const result = appendRecordedEventsToDefinition(definitionRef.current, recorder.events, new Set(recorder.appliedEventIds))
    if (result.addedCount === 0) {
      toast.warning('没有新的可追加录制事件')
      return
    }
    const before = cloneConfig(definitionRef.current)
    updateDefinition(() => result.definition, { historySnapshot: before, forceHistory: true })
    if (result.lastNodeId) onSelectNode(result.lastNodeId)
    setRecorder(current => ({
      ...current,
      appliedEventIds: Array.from(new Set([...current.appliedEventIds, ...result.appliedEventIds])),
    }))
    onOpenWorkflows()
    toast.success(`已追加 ${result.addedCount} 个录制节点到画布`)
  }, [definitionRef, onOpenWorkflows, onSelectNode, recorder.appliedEventIds, recorder.events, updateDefinition, workflowId])

  return {
    recorder,
    start,
    refresh,
    stop,
    clear,
    appendEvents,
  }
}

import { useCallback, useEffect, useRef, useState } from 'react'

import {
  issueRpaDesignerTrialPermit,
  preflightRpaDesignerRun,
  revokeRpaDesignerTrialPermit,
  runRpaDesignerWorkflow,
  RpaDesignerTrialError,
  type ProtoRpaDesignerRunInput,
  type ProtoRpaDesignerRunResult,
  type RpaDesignerRunPreflight,
} from '../../../shared/backend/client'
import { ProtoIpcError } from '../../../shared/ipc/transport'

export type RpaDesignerTrialApproval = {
  preflight: RpaDesignerRunPreflight
  request: Readonly<ProtoRpaDesignerRunInput>
  pending: boolean
  error: RpaDesignerTrialError | null
}

type Options = {
  contextKey: string
  execute?: (input: ProtoRpaDesignerRunInput) => Promise<ProtoRpaDesignerRunResult>
}

type PendingDecision = {
  token: number
  contextKey: string
  resolve: (result: ProtoRpaDesignerRunResult | null) => void
  reject: (error: unknown) => void
}

export function useRpaDesignerTrialRun({ contextKey, execute = runRpaDesignerWorkflow }: Options) {
  const [approval, setApproval] = useState<RpaDesignerTrialApproval | null>(null)
  const pendingRef = useRef<PendingDecision | null>(null)
  const issuedPermitRef = useRef('')
  const submittedRef = useRef(false)
  const confirmingRef = useRef(false)
  const tokenRef = useRef(0)
  const runFlightRef = useRef<Promise<ProtoRpaDesignerRunResult | null> | null>(null)
  const contextKeyRef = useRef(contextKey)
  contextKeyRef.current = contextKey

  const revokeUnsubmitted = useCallback(async () => {
    const permitId = issuedPermitRef.current
    if (!permitId || submittedRef.current) return
    issuedPermitRef.current = ''
    try {
      await revokeRpaDesignerTrialPermit(permitId)
    } catch {
      // Permit remains bounded by backend TTL when local teardown cannot reach IPC.
    }
  }, [])

  const cancel = useCallback(async () => {
    if (submittedRef.current) return
    tokenRef.current += 1
    const pending = pendingRef.current
    pendingRef.current = null
    await revokeUnsubmitted()
    submittedRef.current = false
    confirmingRef.current = false
    setApproval(null)
    pending?.resolve(null)
  }, [revokeUnsubmitted])

  useEffect(() => {
    const pending = pendingRef.current
    if (pending && pending.contextKey !== contextKey) void cancel()
  }, [cancel, contextKey])

  useEffect(() => () => {
    tokenRef.current += 1
    const pending = pendingRef.current
    pendingRef.current = null
    pending?.resolve(null)
    void revokeUnsubmitted()
  }, [revokeUnsubmitted])

  const run = useCallback((input: ProtoRpaDesignerRunInput): Promise<ProtoRpaDesignerRunResult | null> => {
    if (runFlightRef.current) return runFlightRef.current
    tokenRef.current += 1
    const token = tokenRef.current
    const flight = (async () => {
      const snapshot = immutableRunRequest(input)
      const preflight = await preflightRpaDesignerRun(snapshot)
      if (tokenRef.current !== token || contextKeyRef.current !== contextKey) return null
      if (preflight.riskLevel === 'prohibited') {
        throw new RpaDesignerTrialError('policy_prohibited', '当前运行包含禁止执行的操作')
      }
      if (preflight.riskLevel !== 'high') {
        return execute(snapshot)
      }
      return new Promise<ProtoRpaDesignerRunResult | null>((resolve, reject) => {
        pendingRef.current = { token, contextKey, resolve, reject }
        issuedPermitRef.current = ''
        submittedRef.current = false
        setApproval({ preflight, request: snapshot, pending: false, error: null })
      })
    })()
    runFlightRef.current = flight
    const clearFlight = () => {
      if (runFlightRef.current === flight) runFlightRef.current = null
    }
    void flight.then(clearFlight, clearFlight)
    return flight
  }, [contextKey, execute])

  const confirm = useCallback(async () => {
    const pending = pendingRef.current
    const currentApproval = approval
    if (!pending || !currentApproval || currentApproval.pending || confirmingRef.current) return
    confirmingRef.current = true
    setApproval(current => current ? { ...current, pending: true, error: null } : null)
    let permitId = ''
    try {
      const permit = await issueRpaDesignerTrialPermit(currentApproval.preflight.preflightId)
      permitId = permit.permitId
      issuedPermitRef.current = permitId
    } catch (error) {
      if (pendingRef.current?.token !== pending.token) return
      const typed = toTrialError(error)
      setApproval(current => current ? { ...current, pending: false, error: typed } : null)
      confirmingRef.current = false
      return
    }

    if (pendingRef.current?.token !== pending.token || pending.contextKey !== contextKey) {
      await revokeUnsubmitted()
      confirmingRef.current = false
      return
    }
    submittedRef.current = true
    setApproval(null)
    try {
      const result = await execute({ ...currentApproval.request, trialPermitId: permitId })
      pendingRef.current = null
      issuedPermitRef.current = ''
      setApproval(null)
      pending.resolve(result)
    } catch (error) {
      submittedRef.current = false
      void revokeUnsubmitted()
      pendingRef.current = null
      setApproval(null)
      pending.reject(toTrialError(error))
    } finally {
      submittedRef.current = false
      confirmingRef.current = false
    }
  }, [approval, contextKey, execute, revokeUnsubmitted])

  return { run, approval, confirm, cancel }
}

function immutableRunRequest(input: ProtoRpaDesignerRunInput): Readonly<ProtoRpaDesignerRunInput> {
  const snapshot = JSON.parse(JSON.stringify(input)) as ProtoRpaDesignerRunInput
  return Object.freeze(snapshot)
}

function toTrialError(error: unknown): RpaDesignerTrialError {
  if (error instanceof RpaDesignerTrialError) return error
  if (error instanceof ProtoIpcError) return new RpaDesignerTrialError(error.code, error.message)
  if (error instanceof Error) return new RpaDesignerTrialError('trial_request_failed', error.message, true)
  return new RpaDesignerTrialError('trial_request_failed', 'Designer trial request failed', true)
}

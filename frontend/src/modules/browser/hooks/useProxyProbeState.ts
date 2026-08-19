import { useCallback, useEffect, useRef, useState } from 'react'
import { toast } from '../../../shared/components'
import { browserProxyBatchCheckIPHealth, browserProxyBatchTestSpeed, browserProxyCheckIPHealth, browserProxyGetManualIPHealthResult, browserProxyTestSpeed, onBrowserProxyIPHealthResult, onBrowserProxySpeedResult } from '../api'
import type { ProxyLatencyProbeResult } from '../api'
import type { ProxyIPHealthResult } from '../types'
import { readIPHealthCache, readLatencyCache, toLatencyValue, writeIPHealthCache, writeLatencyCache } from '../utils/proxyProbeCache'
import { createProbeEventQueue } from '../utils/probeEventQueue'
import type { ProxyDisplayInfo } from '../utils/proxyDisplay'
import { proxyHealthHasIPPureRisk } from '../utils/proxyDisplay'

const PROBE_CHUNK_SIZE = 25
const SPEED_PROBE_CONCURRENCY = 5
const IP_HEALTH_PROBE_CONCURRENCY = 5
const LOCAL_APPLICATION_PROXY_ID = '__local__'
const SINGLE_IP_HEALTH_WATCHDOG_MS = 45_000
const RISK_SUPPLEMENT_KEYS = ['riskSupplement', 'riskSupplementStatus', 'riskSupplementCheckedAt', 'riskSupplementNextRetryAt', 'riskSupplementError', 'riskSupplementSource', 'riskSupplementHistory', 'riskSupplementLastAttempt', 'riskSupplementLastAttemptAt', 'riskSupplementLastAttemptStatus', 'riskSupplementStale'] as const

let manualIPHealthRunSequence = 0

function nextManualIPHealthRunID(proxyId: string): string {
  manualIPHealthRunSequence += 1
  return `ui-health-${Date.now()}-${manualIPHealthRunSequence.toString(36)}-${proxyId.slice(-8)}`
}

function mergeIPHealthResult(current: ProxyIPHealthResult | undefined, incoming: ProxyIPHealthResult): ProxyIPHealthResult {
  if (!current || !current.ok || !incoming.ok || !current.ip || current.ip.toLowerCase() !== incoming.ip.toLowerCase()) {
    return incoming
  }
  if (current.rawData?.riskSupplementCheckedAt === undefined || incoming.rawData?.riskSupplementCheckedAt !== undefined) {
    return incoming
  }

  const rawData = { ...incoming.rawData }
  RISK_SUPPLEMENT_KEYS.forEach(key => {
    const value = current.rawData?.[key]
    if (value !== undefined) rawData[key] = value
  })
  const enriched = proxyHealthHasIPPureRisk(current)
  return {
    ...incoming,
    // risk-aggregate is metadata, never a replacement for the authoritative
    // endpoint that proved connectivity and the exit IP.
    source: incoming.source,
    fraudScore: enriched ? current.fraudScore : incoming.fraudScore,
    isResidential: enriched ? current.isResidential : incoming.isResidential,
    isBroadcast: enriched ? current.isBroadcast : incoming.isBroadcast,
    rawData,
    updatedAt: current.updatedAt || incoming.updatedAt,
  }
}

export function useProxyProbeState() {
  const [latencyMap, setLatencyMap] = useState<Record<string, number>>(readLatencyCache)
  const [testingAll, setTestingAll] = useState(false)
  const [ipHealthMap, setIPHealthMap] = useState<Record<string, ProxyIPHealthResult>>(readIPHealthCache)
  const [checkingIPHealthIds, setCheckingIPHealthIds] = useState<Set<string>>(new Set())
  const [ipHealthProgressMap, setIPHealthProgressMap] = useState<Record<string, string>>({})
  const [checkingAllIPHealth, setCheckingAllIPHealth] = useState(false)
  const [ipHealthDetailOpen, setIPHealthDetailOpen] = useState(false)
  const [currentIPHealthDetail, setCurrentIPHealthDetail] = useState<ProxyIPHealthResult | null>(null)
  const manualHealthIdsRef = useRef<Set<string>>(new Set())
  const manualHealthRunIDsRef = useRef<Map<string, string>>(new Map())
  const manualHealthWatchdogsRef = useRef<Map<string, ReturnType<typeof setTimeout>>>(new Map())

const clearManualHealthWatchdog = (proxyId: string) => {
    const timer = manualHealthWatchdogsRef.current.get(proxyId)
    if (timer !== undefined) clearTimeout(timer)
    manualHealthWatchdogsRef.current.delete(proxyId)
  }

  const finishManualHealthProbe = (proxyId: string, runID: string) => {
    if (manualHealthRunIDsRef.current.get(proxyId) !== runID) return false
    manualHealthRunIDsRef.current.delete(proxyId)
    manualHealthIdsRef.current.delete(proxyId)
    manualHealthWatchdogsRef.current.delete(proxyId)
    setIPHealthProgressMap(prev => {
      const next = { ...prev }
      delete next[proxyId]
      return next
    })
    setCheckingIPHealthIds(prev => {
      const next = new Set(prev)
      next.delete(proxyId)
      return next
    })
    return true
  }

  const armManualHealthWatchdog = (proxyId: string, runID: string, proxyName: string) => {
    clearManualHealthWatchdog(proxyId)
    manualHealthWatchdogsRef.current.set(proxyId, setTimeout(() => {
      if (manualHealthRunIDsRef.current.get(proxyId) !== runID) return
      void (async () => {
        let result: ProxyIPHealthResult | null = null
        try {
          const found = await browserProxyGetManualIPHealthResult(proxyId, runID)
          if (found && found.status !== 'queued' && found.status !== 'progress') result = found
        } catch {
          // 查询失败按真实超时处理
        }
        if (!finishManualHealthProbe(proxyId, runID)) return
        if (result) {
          setIPHealthMap(prev => ({ ...prev, [proxyId]: mergeIPHealthResult(prev[proxyId], result) }))
          setCurrentIPHealthDetail(current => current?.proxyId === proxyId ? mergeIPHealthResult(current, result) : current)
          if (!result.ok) toast.error(result.error || `${proxyName} IP 健康检测失败`)
          return
        }
        toast.error(`${proxyName} 获取出口 IP 超时，请重试`)
      })()
    }, SINGLE_IP_HEALTH_WATCHDOG_MS))
  }

  useEffect(() => {
    writeLatencyCache(latencyMap)
  }, [latencyMap])

  useEffect(() => {
    writeIPHealthCache(ipHealthMap)
  }, [ipHealthMap])

  useEffect(() => {
    const eventQueue = createProbeEventQueue<ProxyLatencyProbeResult>(
      result => result.proxyId,
      results => {
        setLatencyMap(prev => {
          const next = { ...prev }
          results.forEach(result => {
            if (!result?.proxyId) return
            next[result.proxyId] = result.status === 'progress'
              ? -1
              : toLatencyValue(result.ok, result.latencyMs, result.error)
          })
          return next
        })
      },
    )
    const off = onBrowserProxySpeedResult(result => {
      if (result?.proxyId) eventQueue.push(result)
    })
    return () => {
      off()
      eventQueue.dispose()
    }
  }, [])

  useEffect(() => {
    const off = onBrowserProxyIPHealthResult(result => {
      if (!result?.proxyId) return
      const supplementOnly = result.rawData?.riskSupplementOnlyUpdate === true
      const expectedRunID = manualHealthRunIDsRef.current.get(result.proxyId)
      if (!supplementOnly && expectedRunID && result.probeRunId !== expectedRunID) return
      if (result.status === 'progress') {
        setIPHealthProgressMap(prev => ({ ...prev, [result.proxyId]: result.failureStage || 'queued' }))
        setCheckingIPHealthIds(prev => new Set(prev).add(result.proxyId))
        return
      }
      setIPHealthMap(prev => ({ ...prev, [result.proxyId]: mergeIPHealthResult(prev[result.proxyId], result) }))
      setCurrentIPHealthDetail(current => current?.proxyId === result.proxyId ? mergeIPHealthResult(current, result) : current)
      if (supplementOnly) return
      clearManualHealthWatchdog(result.proxyId)
      manualHealthRunIDsRef.current.delete(result.proxyId)
      const manuallyRequested = manualHealthIdsRef.current.delete(result.proxyId)
      setIPHealthProgressMap(prev => {
        const next = { ...prev }
        delete next[result.proxyId]
        return next
      })
      setCheckingIPHealthIds(prev => {
        const next = new Set(prev)
        next.delete(result.proxyId)
        return next
      })
      if (manuallyRequested && !result.ok) {
        toast.error(result.error || 'IP 健康检测失败')
      }
    })
    return () => {
      off()
      manualHealthWatchdogsRef.current.forEach(timer => clearTimeout(timer))
      manualHealthWatchdogsRef.current.clear()
    }
  }, [])

  const pruneProbeCaches = (validIds: Set<string>) => {
    setLatencyMap(prev => {
      let changed = false
      const next: Record<string, number> = {}
      Object.entries(prev).forEach(([proxyId, latency]) => {
        if (validIds.has(proxyId)) {
          next[proxyId] = latency
        } else {
          changed = true
        }
      })
      return changed ? next : prev
    })

    setIPHealthMap(prev => {
      let changed = false
      const next: Record<string, ProxyIPHealthResult> = {}
      Object.entries(prev).forEach(([proxyId, health]) => {
        if (validIds.has(proxyId)) {
          next[proxyId] = health
        } else {
          changed = true
        }
      })
      return changed ? next : prev
    })

    setIPHealthProgressMap(prev => {
      const next = Object.fromEntries(Object.entries(prev).filter(([proxyId]) => validIds.has(proxyId)))
      return Object.keys(next).length === Object.keys(prev).length ? prev : next
    })
    setCheckingIPHealthIds(prev => {
      const next = new Set(Array.from(prev).filter(proxyId => validIds.has(proxyId)))
      return next.size === prev.size ? prev : next
    })
    manualHealthIdsRef.current.forEach(proxyId => {
      if (!validIds.has(proxyId)) manualHealthIdsRef.current.delete(proxyId)
    })
    manualHealthRunIDsRef.current.forEach((_runID, proxyId) => {
      if (!validIds.has(proxyId)) {
        manualHealthRunIDsRef.current.delete(proxyId)
        clearManualHealthWatchdog(proxyId)
      }
    })
  }

  const removeProbeResults = (deleteIds: Set<string>) => {
    setLatencyMap(prev => {
      const next = { ...prev }
      deleteIds.forEach(id => { delete next[id] })
      return next
    })
    setIPHealthMap(prev => {
      const next = { ...prev }
      deleteIds.forEach(id => { delete next[id] })
      return next
    })
    setIPHealthProgressMap(prev => {
      const next = { ...prev }
      deleteIds.forEach(id => { delete next[id] })
      return next
    })
    setCheckingIPHealthIds(prev => {
      const next = new Set(prev)
      deleteIds.forEach(id => next.delete(id))
      return next
    })
    deleteIds.forEach(id => {
      manualHealthIdsRef.current.delete(id)
      manualHealthRunIDsRef.current.delete(id)
      clearManualHealthWatchdog(id)
    })
  }

  const handleTestOne = async (record: ProxyDisplayInfo) => {
    if (record.proxyConfig === 'direct://') {
      toast.info('直连模式无需测延迟')
      return
    }
    setLatencyMap(prev => ({ ...prev, [record.proxyId]: -1 }))
    try {
      const result = await browserProxyTestSpeed(record.proxyId)
      const val = toLatencyValue(result.ok, result.latencyMs, result.error)
      setLatencyMap(prev => ({ ...prev, [record.proxyId]: val }))
    } catch (error: unknown) {
      setLatencyMap(prev => {
        const next = { ...prev }
        delete next[record.proxyId]
        return next
      })
      toast.error(error instanceof Error ? error.message : `${record.proxyName} 测延迟失败`)
    }
  }

  const handleTestAll = async (testable: ProxyDisplayInfo[], trigger = 'manual') => {
    testable = testable.filter(proxy => proxy.proxyId !== LOCAL_APPLICATION_PROXY_ID)
    if (testable.length === 0) return []
    setTestingAll(true)

    try {
      const proxyIds = testable.map(p => p.proxyId)
      const allResults: ProxyLatencyProbeResult[] = []
      for (let start = 0; start < proxyIds.length; start += PROBE_CHUNK_SIZE) {
        const chunkIds = proxyIds.slice(start, start + PROBE_CHUNK_SIZE)
        const results = await browserProxyBatchTestSpeed(chunkIds, SPEED_PROBE_CONCURRENCY, trigger)
        allResults.push(...results)
        setLatencyMap(prev => {
          const next = { ...prev }
          results.forEach(result => {
            next[result.proxyId] = toLatencyValue(result.ok, result.latencyMs, result.error)
          })
          return next
        })
      }
      return allResults
    } finally {
      setLatencyMap(prev => {
        const next = { ...prev }
        testable.forEach(proxy => {
          if (next[proxy.proxyId] === -1) delete next[proxy.proxyId]
        })
        return next
      })
      setTestingAll(false)
    }
  }

  const handleCheckOneIPHealth = async (record: ProxyDisplayInfo) => {
    if (record.proxyConfig === 'direct://') {
      toast.info('直连模式无需检测')
      return
    }
    if (checkingIPHealthIds.has(record.proxyId)) {
      toast.info(`${record.proxyName} 正在检测中，请稍候`)
      return
    }

    setCheckingIPHealthIds(prev => new Set(prev).add(record.proxyId))
    setIPHealthProgressMap(prev => ({ ...prev, [record.proxyId]: 'queued' }))
    manualHealthIdsRef.current.add(record.proxyId)
    const runID = nextManualIPHealthRunID(record.proxyId)
    manualHealthRunIDsRef.current.set(record.proxyId, runID)
    armManualHealthWatchdog(record.proxyId, runID, record.proxyName)
    let queued = false
    try {
      const result = await browserProxyCheckIPHealth(record.proxyId, runID)
      if (result.status === 'queued') {
        if (result.probeRunId && result.probeRunId !== runID) {
          manualHealthRunIDsRef.current.set(record.proxyId, result.probeRunId)
          armManualHealthWatchdog(record.proxyId, result.probeRunId, record.proxyName)
        }
        queued = true
        return
      }
      if (result.probeRunId && manualHealthRunIDsRef.current.get(record.proxyId) !== result.probeRunId) return
      manualHealthIdsRef.current.delete(record.proxyId)
      manualHealthRunIDsRef.current.delete(record.proxyId)
      clearManualHealthWatchdog(record.proxyId)
      setIPHealthMap(prev => ({ ...prev, [record.proxyId]: mergeIPHealthResult(prev[record.proxyId], result) }))
      if (!result.ok) {
        toast.error(result.error || `${record.proxyName} 检测失败`)
      }
    } catch (error: unknown) {
      manualHealthIdsRef.current.delete(record.proxyId)
      manualHealthRunIDsRef.current.delete(record.proxyId)
      clearManualHealthWatchdog(record.proxyId)
      toast.error(error instanceof Error ? error.message : `${record.proxyName} IP 健康检测失败`)
    } finally {
      if (!queued) {
        setIPHealthProgressMap(prev => {
          const next = { ...prev }
          delete next[record.proxyId]
          return next
        })
        setCheckingIPHealthIds(prev => {
          const next = new Set(prev)
          next.delete(record.proxyId)
          return next
        })
      }
    }
  }

  const handleCheckAllIPHealth = async (testable: ProxyDisplayInfo[], notify = true, trigger = 'manual') => {
    testable = testable.filter(proxy => proxy.proxyId !== LOCAL_APPLICATION_PROXY_ID)
    if (testable.length === 0) return []
    setCheckingAllIPHealth(true)

    const ids = testable.map(p => p.proxyId)
    const idSet = new Set(ids)

    try {
      const allResults: ProxyIPHealthResult[] = []
      for (let start = 0; start < ids.length; start += PROBE_CHUNK_SIZE) {
        const chunkIds = ids.slice(start, start + PROBE_CHUNK_SIZE)
        const results = await browserProxyBatchCheckIPHealth(chunkIds, IP_HEALTH_PROBE_CONCURRENCY, trigger)
        allResults.push(...results)
        setIPHealthMap(prev => {
          const next = { ...prev }
          results.forEach(result => {
            if (result?.proxyId && idSet.has(result.proxyId)) {
              next[result.proxyId] = mergeIPHealthResult(prev[result.proxyId], result)
            }
          })
          return next
        })
        setCheckingIPHealthIds(prev => {
          const next = new Set(prev)
          chunkIds.forEach(id => next.delete(id))
          return next
        })
        setIPHealthProgressMap(prev => {
          const next = { ...prev }
          chunkIds.forEach(id => { delete next[id] })
          return next
        })
      }
      const failed = allResults.filter(r => !r.ok).length
      if (notify && failed > 0) {
        toast.info(`IP 健康检测完成：成功 ${allResults.length - failed}，失败 ${failed}`)
      } else if (notify) {
        toast.success(`IP 健康检测完成：共 ${allResults.length} 条`)
      }
      return allResults
    } finally {
      setIPHealthProgressMap(prev => {
        const next = { ...prev }
        ids.forEach(id => { delete next[id] })
        return next
      })
      setCheckingIPHealthIds(prev => {
        const next = new Set(prev)
        ids.forEach(id => next.delete(id))
        return next
      })
      setCheckingAllIPHealth(false)
    }
  }

  const openIPHealthDetail = (proxyId: string) => {
    const result = ipHealthMap[proxyId]
    if (!result) return
    setCurrentIPHealthDetail(result)
    setIPHealthDetailOpen(true)
  }

  const openIPHealthDetailResult = (result: ProxyIPHealthResult | undefined) => {
    if (!result) return
    setCurrentIPHealthDetail(result)
    setIPHealthDetailOpen(true)
  }

  const syncOpenIPHealthDetailResult = useCallback((result: ProxyIPHealthResult | undefined) => {
    if (!result) return
    setCurrentIPHealthDetail(current => current?.proxyId === result.proxyId ? mergeIPHealthResult(current, result) : current)
  }, [])

  return {
    latencyMap,
    setLatencyMap,
    testingAll,
    ipHealthMap,
    setIPHealthMap,
    checkingIPHealthIds,
    ipHealthProgressMap,
    checkingAllIPHealth,
    ipHealthDetailOpen,
    currentIPHealthDetail,
    closeIPHealthDetail: () => setIPHealthDetailOpen(false),
    pruneProbeCaches,
    removeProbeResults,
    handleTestOne,
    handleTestAll,
    handleCheckOneIPHealth,
    handleCheckAllIPHealth,
    openIPHealthDetail,
    openIPHealthDetailResult,
    syncOpenIPHealthDetailResult,
  }
}

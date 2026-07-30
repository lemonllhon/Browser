import { useEffect, useState } from 'react'
import { toast } from '../../../shared/components'
import { browserProxyBatchCheckIPHealth, browserProxyBatchTestSpeed, browserProxyCheckIPHealth, browserProxyTestSpeed } from '../api'
import type { ProxyIPHealthResult } from '../types'
import { readIPHealthCache, readLatencyCache, toLatencyValue, writeIPHealthCache, writeLatencyCache } from '../utils/proxyProbeCache'
import type { ProxyDisplayInfo } from '../utils/proxyDisplay'

const PROBE_CHUNK_SIZE = 250
const SPEED_PROBE_CONCURRENCY = 6
const IP_HEALTH_PROBE_CONCURRENCY = 4

export function useProxyProbeState() {
  const [latencyMap, setLatencyMap] = useState<Record<string, number>>(readLatencyCache)
  const [testingAll, setTestingAll] = useState(false)
  const [ipHealthMap, setIPHealthMap] = useState<Record<string, ProxyIPHealthResult>>(readIPHealthCache)
  const [checkingIPHealthIds, setCheckingIPHealthIds] = useState<Set<string>>(new Set())
  const [checkingAllIPHealth, setCheckingAllIPHealth] = useState(false)
  const [ipHealthDetailOpen, setIPHealthDetailOpen] = useState(false)
  const [currentIPHealthDetail, setCurrentIPHealthDetail] = useState<ProxyIPHealthResult | null>(null)

  useEffect(() => {
    writeLatencyCache(latencyMap)
  }, [latencyMap])

  useEffect(() => {
    writeIPHealthCache(ipHealthMap)
  }, [ipHealthMap])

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
  }

  const handleTestOne = async (record: ProxyDisplayInfo) => {
    if (record.proxyConfig === 'direct://') {
      toast.info('直连模式无需测速')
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
      toast.error(error instanceof Error ? error.message : `${record.proxyName} 测速失败`)
    }
  }

  const handleTestAll = async (testable: ProxyDisplayInfo[]) => {
    if (testable.length === 0) return []
    setTestingAll(true)
    const init: Record<string, number> = {}
    testable.forEach(p => { init[p.proxyId] = -1 })
    setLatencyMap(prev => ({ ...prev, ...init }))

    try {
      const proxyIds = testable.map(p => p.proxyId)
      const allResults: { proxyId: string; ok: boolean; latencyMs: number; error: string }[] = []
      for (let start = 0; start < proxyIds.length; start += PROBE_CHUNK_SIZE) {
        const results = await browserProxyBatchTestSpeed(proxyIds.slice(start, start + PROBE_CHUNK_SIZE), SPEED_PROBE_CONCURRENCY)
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
    if (checkingIPHealthIds.has(record.proxyId)) return

    setCheckingIPHealthIds(prev => new Set(prev).add(record.proxyId))
    try {
      const result = await browserProxyCheckIPHealth(record.proxyId)
      setIPHealthMap(prev => ({ ...prev, [record.proxyId]: result }))
      if (!result.ok) {
        toast.error(result.error || `${record.proxyName} 检测失败`)
      }
    } catch (error: unknown) {
      toast.error(error instanceof Error ? error.message : `${record.proxyName} IP 健康检测失败`)
    } finally {
      setCheckingIPHealthIds(prev => {
        const next = new Set(prev)
        next.delete(record.proxyId)
        return next
      })
    }
  }

  const handleCheckAllIPHealth = async (testable: ProxyDisplayInfo[], notify = true) => {
    if (testable.length === 0) return []
    setCheckingAllIPHealth(true)

    const ids = testable.map(p => p.proxyId)
    const idSet = new Set(ids)
    setCheckingIPHealthIds(prev => new Set([...Array.from(prev), ...ids]))

    try {
      const allResults: ProxyIPHealthResult[] = []
      for (let start = 0; start < ids.length; start += PROBE_CHUNK_SIZE) {
        const results = await browserProxyBatchCheckIPHealth(ids.slice(start, start + PROBE_CHUNK_SIZE), IP_HEALTH_PROBE_CONCURRENCY)
        allResults.push(...results)
        setIPHealthMap(prev => {
          const next = { ...prev }
          results.forEach(result => {
            if (result?.proxyId && idSet.has(result.proxyId)) {
              next[result.proxyId] = result
            }
          })
          return next
        })
        const completedIds = new Set(results.map(result => result?.proxyId).filter((id): id is string => Boolean(id)))
        setCheckingIPHealthIds(prev => {
          const next = new Set(prev)
          completedIds.forEach(id => next.delete(id))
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

  return {
    latencyMap,
    setLatencyMap,
    testingAll,
    ipHealthMap,
    setIPHealthMap,
    checkingIPHealthIds,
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
  }
}

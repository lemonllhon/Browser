import { useEffect, useRef, useState } from 'react'
import { toast } from '../../../shared/components'
import { browserProxyPreviewBatchCheckIPHealth, browserProxyPreviewBatchTestSpeed, onBrowserProxyPreviewIPHealthResult, onBrowserProxyPreviewSpeedResult } from '../api'
import type { ProxyIPHealthResult } from '../types'
import { toLatencyValue } from '../utils/proxyProbeCache'
import { createProbeEventQueue } from '../utils/probeEventQueue'
import type { ProxyDisplayInfo } from '../utils/proxyDisplay'

const PROBE_CHUNK_SIZE = 25
const SPEED_PROBE_CONCURRENCY = 5
const IP_HEALTH_PROBE_CONCURRENCY = 5

function preferPreviewHealth(current: ProxyIPHealthResult | undefined, incoming: ProxyIPHealthResult): ProxyIPHealthResult {
  const currentSupplement = String(current?.rawData?.riskSupplementStatus || '')
  const incomingSupplement = String(incoming.rawData?.riskSupplementStatus || '')
  if (currentSupplement && !incomingSupplement) return current as ProxyIPHealthResult
  return incoming
}

export function useProxyPreviewProbeState() {
  const [previewLatencyMap, setPreviewLatencyMap] = useState<Record<string, number>>({})
  const [previewIPHealthMap, setPreviewIPHealthMap] = useState<Record<string, ProxyIPHealthResult>>({})
  const [previewCheckingIPHealthIds, setPreviewCheckingIPHealthIds] = useState<Set<string>>(new Set())
  const [previewIPHealthProgressMap, setPreviewIPHealthProgressMap] = useState<Record<string, string>>({})
  const [previewTestingAll, setPreviewTestingAll] = useState(false)
  const [previewCheckingAllIPHealth, setPreviewCheckingAllIPHealth] = useState(false)
  const previewHealthEventIdsRef = useRef<Set<string>>(new Set())

  // IPPure enrichment is intentionally asynchronous and serialized. Keep the
  // preview listener alive after the authoritative batch request returns so a
  // later supplement event can update the same table row immediately.
  useEffect(() => {
    const off = onBrowserProxyPreviewIPHealthResult(data => {
      if (!data?.proxyId || !previewHealthEventIdsRef.current.has(data.proxyId)) return
      if (data.status === 'progress') {
        setPreviewIPHealthProgressMap(prev => ({ ...prev, [data.proxyId]: data.failureStage || 'queued' }))
        setPreviewCheckingIPHealthIds(prev => new Set(prev).add(data.proxyId))
        return
      }
      setPreviewIPHealthMap(prev => ({ ...prev, [data.proxyId]: preferPreviewHealth(prev[data.proxyId], data) }))
      if (data.rawData?.riskSupplementOnlyUpdate === true) return
      setPreviewIPHealthProgressMap(prev => {
        const next = { ...prev }
        delete next[data.proxyId]
        return next
      })
      setPreviewCheckingIPHealthIds(prev => {
        const next = new Set(prev)
        next.delete(data.proxyId)
        return next
      })
    })
    return off
  }, [])

  const resetPreviewProbeState = () => {
    setPreviewLatencyMap({})
    setPreviewIPHealthMap({})
    setPreviewCheckingIPHealthIds(new Set())
    setPreviewIPHealthProgressMap({})
    setPreviewTestingAll(false)
    setPreviewCheckingAllIPHealth(false)
    previewHealthEventIdsRef.current.clear()
  }

  const removePreviewProbeResults = (removeIds: Set<string>) => {
    setPreviewLatencyMap(prev => {
      const next = { ...prev }
      removeIds.forEach(id => { delete next[id] })
      return next
    })
    setPreviewIPHealthMap(prev => {
      const next = { ...prev }
      removeIds.forEach(id => { delete next[id] })
      return next
    })
    setPreviewCheckingIPHealthIds(prev => {
      const next = new Set(prev)
      removeIds.forEach(id => next.delete(id))
      return next
    })
    setPreviewIPHealthProgressMap(prev => {
      const next = { ...prev }
      removeIds.forEach(id => { delete next[id] })
      return next
    })
    removeIds.forEach(id => previewHealthEventIdsRef.current.delete(id))
  }

  const handlePreviewTestAll = async (testable: ProxyDisplayInfo[]) => {
    if (testable.length === 0) {
      toast.info('当前筛选没有可测延迟的代理')
      return
    }
    setPreviewTestingAll(true)
    const idSet = new Set(testable.map(p => p.proxyId))

    const eventQueue = createProbeEventQueue<{
      proxyId: string
      ok: boolean
      latencyMs: number
      error: string
    }>(
      data => data.proxyId,
      items => {
        setPreviewLatencyMap(prev => {
          const next = { ...prev }
          items.forEach(data => {
            if (data?.proxyId) {
              next[data.proxyId] = toLatencyValue(data.ok, data.latencyMs, data.error)
            }
          })
          return next
        })
      },
    )
    const off = onBrowserProxyPreviewSpeedResult(data => {
      if (!data?.proxyId || !idSet.has(data.proxyId)) return
      eventQueue.push(data)
    })

    try {
      const allItems = testable.map(p => ({ proxyId: p.proxyId, proxyConfig: p.proxyConfig, probePolicyJson: p.probePolicyJson }))
      const allResults: { proxyId: string; ok: boolean; latencyMs: number; error: string }[] = []
      for (let start = 0; start < allItems.length; start += PROBE_CHUNK_SIZE) {
        const chunk = allItems.slice(start, start + PROBE_CHUNK_SIZE)
        setPreviewLatencyMap(prev => {
          const next = { ...prev }
          chunk.forEach(item => { next[item.proxyId] = -1 })
          return next
        })
        const results = await browserProxyPreviewBatchTestSpeed(chunk, SPEED_PROBE_CONCURRENCY)
        allResults.push(...results)
        setPreviewLatencyMap(prev => {
          const next = { ...prev }
          results.forEach(result => {
            if (result?.proxyId) {
              next[result.proxyId] = toLatencyValue(result.ok, result.latencyMs, result.error)
            }
          })
          return next
        })
      }
      const failed = allResults.filter(result => !result.ok).length
      if (failed > 0) {
        toast.info(`预览测延迟完成：可用 ${allResults.length - failed}，异常 ${failed}`)
      } else {
        toast.success(`预览测延迟完成：共 ${allResults.length} 条`)
      }
    } finally {
      eventQueue.flush()
      eventQueue.dispose()
      off()
      setPreviewTestingAll(false)
    }
  }

  const handlePreviewCheckIPHealth = async (testable: ProxyDisplayInfo[]) => {
    if (testable.length === 0) {
      toast.info('当前筛选没有可检测的代理')
      return
    }
    setPreviewCheckingAllIPHealth(true)
    const ids = testable.map(p => p.proxyId)
    ids.forEach(id => previewHealthEventIdsRef.current.add(id))

    try {
      const allItems = testable.map(p => ({ proxyId: p.proxyId, proxyConfig: p.proxyConfig, probePolicyJson: p.probePolicyJson }))
      const allResults: ProxyIPHealthResult[] = []
      for (let start = 0; start < allItems.length; start += PROBE_CHUNK_SIZE) {
        const chunk = allItems.slice(start, start + PROBE_CHUNK_SIZE)
        const chunkIds = chunk.map(item => item.proxyId)
        setPreviewCheckingIPHealthIds(prev => new Set([...Array.from(prev), ...chunkIds]))
        setPreviewIPHealthProgressMap(prev => {
          const next = { ...prev }
          chunkIds.forEach(proxyId => { next[proxyId] = 'queued' })
          return next
        })
        const results = await browserProxyPreviewBatchCheckIPHealth(chunk, IP_HEALTH_PROBE_CONCURRENCY)
        allResults.push(...results)
        setPreviewIPHealthMap(prev => {
          const next = { ...prev }
          results.forEach(result => {
            if (result?.proxyId) {
              next[result.proxyId] = preferPreviewHealth(next[result.proxyId], result)
            }
          })
          return next
        })
        setPreviewCheckingIPHealthIds(prev => {
          const next = new Set(prev)
          chunkIds.forEach(id => next.delete(id))
          return next
        })
        setPreviewIPHealthProgressMap(prev => {
          const next = { ...prev }
          chunkIds.forEach(id => { delete next[id] })
          return next
        })
      }
      const failed = allResults.filter(result => !result.ok).length
      if (failed > 0) {
        toast.info(`预览 IP 健康检测完成：成功 ${allResults.length - failed}，失败 ${failed}`)
      } else {
        toast.success(`预览 IP 健康检测完成：共 ${allResults.length} 条`)
      }
    } finally {
      setPreviewIPHealthProgressMap(prev => {
        const next = { ...prev }
        ids.forEach(id => { delete next[id] })
        return next
      })
      setPreviewCheckingIPHealthIds(prev => {
        const next = new Set(prev)
        ids.forEach(id => next.delete(id))
        return next
      })
      setPreviewCheckingAllIPHealth(false)
    }
  }

  return {
    previewLatencyMap,
    setPreviewLatencyMap,
    previewIPHealthMap,
    setPreviewIPHealthMap,
    previewCheckingIPHealthIds,
    previewIPHealthProgressMap,
    previewTestingAll,
    previewCheckingAllIPHealth,
    resetPreviewProbeState,
    removePreviewProbeResults,
    handlePreviewTestAll,
    handlePreviewCheckIPHealth,
  }
}

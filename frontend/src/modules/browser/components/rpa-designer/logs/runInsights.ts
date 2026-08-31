import type { ProtoRpaDesignerStepLog } from '../../../../../shared/ipc/rpaDesigner'
import {
  arrayFromUnknown,
  configToBool,
  numberFromUnknown,
  recordFromUnknown,
  stringFromUnknown,
} from '../model/configValue'

export type RunInsightItem = {
  label: string
  value: string
  badge?: 'default' | 'success' | 'error' | 'warning' | 'info'
}

export function designerStepOutputInsightItems(step: ProtoRpaDesignerStepLog): RunInsightItem[] {
  const output = recordFromUnknown(step.output)
  const input = recordFromUnknown(step.input)
  const config = recordFromUnknown(input.config)
  const items: RunInsightItem[] = []
  if (step.nodeType === 'element-scroll' || output.stopReason !== undefined || output.iterations !== undefined || output.linkedMode !== undefined) {
    const strategy = designerScrollStrategyText(stringFromUnknown(output.strategy))
    const iterations = numberFromUnknown(output.iterations, -1)
    const reachedEnd = configToBool(output.reachedEnd)
    const hasMoreScroll = configToBool(output.hasMoreScroll)
    const timedOut = configToBool(output.timedOut)
    const stopReason = stringFromUnknown(output.stopReason)
    const stopText = designerScrollStopReasonText(stopReason, { reachedEnd, timedOut, hasMoreScroll })
    const scrollParts = [
      strategy,
      iterations >= 0 ? `${iterations} 次` : '',
      `后续${hasMoreScroll ? '仍可滚动' : '已无更多滚动'}`,
    ].filter(Boolean)
    items.push({ label: '滚动', value: scrollParts.join(' / '), badge: hasMoreScroll ? 'info' : 'default' })
    if (stopText) {
      items.push({ label: '停止原因', value: stopText, badge: timedOut ? 'warning' : stopReason === 'max-steps' ? 'info' : 'success' })
    }
    const maxIdle = numberFromUnknown(output.maxIdle, -1)
    const maxSteps = numberFromUnknown(output.maxSteps, -1)
    const timeoutMs = numberFromUnknown(output.timeoutMs, -1)
    const limitParts = [
      maxIdle >= 0 ? `空转 ${maxIdle === 0 ? '不限制' : `${maxIdle} 次`}` : '',
      maxSteps >= 0 ? `步数 ${maxSteps === 0 ? '不限制' : `${maxSteps} 次`}` : '',
      timeoutMs >= 0 ? `超时 ${timeoutMs === 0 ? '不限制' : `${timeoutMs}ms`}` : '',
    ].filter(Boolean)
    if (limitParts.length > 0) items.push({ label: '限制', value: limitParts.join(' / ') })
  }

  const linkedClick = recordFromUnknown(output.linkedClickTargets)
  if (Object.keys(linkedClick).length > 0 || output.clickTargetCount !== undefined || output.newClickTargets !== undefined) {
    const poolId = stringFromUnknown(linkedClick.poolId || output.clickTargetPoolId)
    const total = numberFromUnknown(linkedClick.targetCount ?? output.clickTargetCount, 0)
    const added = numberFromUnknown(linkedClick.newTargetCount ?? output.newClickTargets, 0)
    const duplicate = numberFromUnknown(linkedClick.duplicateCount ?? output.duplicateClickTargets, 0)
    items.push({
      label: '对象池',
      value: `${poolId || '默认池'} / 总数 ${total} / 新增 ${added} / 重复 ${duplicate}`,
      badge: added > 0 ? 'success' : 'default',
    })
  }

  const linkedGetContent = recordFromUnknown(output.linkedGetContent)
  if (stringFromUnknown(linkedGetContent.mode) === 'list') {
    items.push({
      label: '列表采集',
      value: `行数 ${numberFromUnknown(linkedGetContent.count ?? output.count, 0)} / 采集 ${numberFromUnknown(output.captureCount, 0)} 次`,
      badge: numberFromUnknown(linkedGetContent.count ?? output.count, 0) > 0 ? 'success' : 'default',
    })
  } else if (stringFromUnknown(linkedGetContent.mode) === 'text') {
    items.push({
      label: '内容采集',
      value: `文本 ${numberFromUnknown(linkedGetContent.count ?? output.count, 0)} 条 / 采集 ${numberFromUnknown(output.captureCount, 0)} 次`,
      badge: numberFromUnknown(linkedGetContent.count ?? output.count, 0) > 0 ? 'success' : 'default',
    })
  }

  const outputMode = stringFromUnknown(output.mode)
  if (outputMode === 'loop-targets' || (step.nodeType === 'event-click' && output.poolId !== undefined && output.index !== undefined && output.count !== undefined)) {
    const poolId = designerInsightValueText(output.poolId) || '默认池'
    const count = numberFromUnknown(output.count, 0)
    const index = numberFromUnknown(output.index, 0)
    const poolDone = configToBool(output.poolDone) || configToBool(output.completed)
    const itemId = designerInsightValueText(output.itemId) || designerInsightValueText(recordFromUnknown(output.currentTarget).itemId)
    const progressText = poolDone ? `已完成 ${count}/${count}` : `当前 ${Math.min(Math.max(index, 0), Math.max(count, index))}/${count}`
    items.push({
      label: '详情对象',
      value: `${poolId} / ${progressText}${itemId ? ` / itemId ${itemId}` : ''}`,
      badge: poolDone ? 'info' : 'success',
    })

    const detailUrl = designerInsightValueText(output.detailUrl) || designerInsightValueText(output.href) || designerInsightValueText(recordFromUnknown(output.currentTarget).detailUrl) || designerInsightValueText(recordFromUnknown(output.currentTarget).href)
    if (detailUrl) items.push({ label: '详情页', value: detailUrl })

    const branch = stringFromUnknown(output.branch)
    const branchLabel = designerInsightValueText(output.branchLabel)
    if (branch || branchLabel) {
      items.push({
        label: '分支',
        value: `${designerControlBranchText(branch)}${branchLabel ? ` / ${branchLabel}` : ''}`,
        badge: branch === 'false' ? 'info' : 'success',
      })
    }

    const poolStatsText = designerPoolStatsText(output.poolStats)
    if (poolStatsText) items.push({ label: '对象池状态', value: poolStatsText })

    const skippedCount = numberFromUnknown(output.skippedCount, 0)
    const attempts = numberFromUnknown(output.attempts, 0)
    const failureParts = [
      attempts > 0 ? `尝试 ${attempts} 次` : '',
      skippedCount > 0 ? `跳过 ${skippedCount} 个` : '',
      `策略 ${designerClickFailureStrategyText(config)}`,
    ].filter(Boolean)
    if (failureParts.length > 0 && (attempts > 1 || skippedCount > 0 || stringFromUnknown(config.failureStrategy))) {
      items.push({ label: '失败处理', value: failureParts.join(' / '), badge: skippedCount > 0 ? 'warning' : 'default' })
    }
  }

  const skus = arrayFromUnknown(output.skus).length > 0 ? arrayFromUnknown(output.skus) : arrayFromUnknown(output.rows)
  if (step.nodeType === 'get-text' && (stringFromUnknown(output.captureMode) === 'dynamic' || skus.length > 0)) {
    const skuSummary = designerSkuInsightSummary(skus)
    items.push({
      label: 'SKU 组合',
      value: `${skuSummary.rowCount} 组 / 禁用 ${skuSummary.disabledCount}${skuSummary.fieldText ? ` / 字段 ${skuSummary.fieldText}` : ''}`,
      badge: skuSummary.rowCount > 0 ? 'success' : 'default',
    })
    if (skuSummary.sampleText) items.push({ label: 'SKU 示例', value: skuSummary.sampleText })
    const missingRequiredText = designerMissingRequiredFieldsText(output)
    if (missingRequiredText) items.push({ label: '必填缺失', value: missingRequiredText, badge: 'warning' })
    const dynamicDiagnostics = designerDynamicDiagnosticsText(output.dynamicDiagnostics)
    if (dynamicDiagnostics.text) items.push({ label: '联动诊断', value: dynamicDiagnostics.text, badge: dynamicDiagnostics.badge })
  }

  const detailResult = recordFromUnknown(output.detailResult)
  if (Object.keys(detailResult).length > 0) {
    const detailSummary = designerDetailResultInsightSummary(detailResult)
    if (detailSummary) items.push({ label: '详情结果', value: detailSummary, badge: 'success' })
  }
  const detailResultCount = numberFromUnknown(output.detailResultCount, -1)
  if (detailResultCount >= 0) {
    items.push({ label: '详情结果总数', value: `${detailResultCount} 条`, badge: detailResultCount > 0 ? 'success' : 'default' })
  }

  if (step.error && items.length > 0) {
    items.push({ label: '错误原因', value: step.error, badge: 'error' })
  }

  return items
}

export function designerStepOutputInsightText(step: ProtoRpaDesignerStepLog): string {
  return designerStepOutputInsightItems(step).map(item => `${item.label}: ${item.value}`).join('；')
}

function designerInsightValueText(value: unknown): string {
  if (typeof value === 'string') return value.trim()
  if (typeof value === 'number' || typeof value === 'boolean') return String(value)
  return ''
}

function designerControlBranchText(value: string): string {
  if (value === 'true') return '真分支'
  if (value === 'false') return '假分支'
  return value || '未标记'
}

function designerClickFailureStrategyText(config: Record<string, unknown>): string {
  const value = stringFromUnknown(config.failureStrategy || config.onFailure || config.failedAction)
  if (value === 'skip' || value === 'skip-and-continue' || value === 'continue') return '跳过并继续'
  return '失败停止'
}

function designerPoolStatsText(value: unknown): string {
  const stats = recordFromUnknown(value)
  if (Object.keys(stats).length === 0) return ''
  const total = numberFromUnknown(stats.total, -1)
  const pending = numberFromUnknown(stats.pending, -1)
  const running = numberFromUnknown(stats.running, -1)
  const done = numberFromUnknown(stats.done, -1)
  const failed = numberFromUnknown(stats.failed, -1)
  const skipped = numberFromUnknown(stats.skipped, -1)
  return [
    total >= 0 ? `总 ${total}` : '',
    pending >= 0 ? `待 ${pending}` : '',
    running >= 0 ? `运行 ${running}` : '',
    done >= 0 ? `完成 ${done}` : '',
    failed >= 0 ? `失败 ${failed}` : '',
    skipped >= 0 ? `跳过 ${skipped}` : '',
  ].filter(Boolean).join(' / ')
}

function designerSkuInsightSummary(rowsValue: unknown[]): { rowCount: number; disabledCount: number; fieldText: string; sampleText: string } {
  const metadataKeys = new Set(['itemId', 'skuId', 'detailUrl', 'href', 'sourceUrl', 'sourceTargetId', 'detailTargetId', 'selector', 'targetSelector', 'normalizedUrl', 'text', 'title'])
  const fieldKeys: string[] = []
  const seen = new Set<string>()
  let disabledCount = 0
  let sample: Record<string, unknown> = {}
  rowsValue.forEach(rowValue => {
    const row = recordFromUnknown(rowValue)
    if (configToBool(row.disabled)) disabledCount += 1
    if (Object.keys(sample).length === 0 && !configToBool(row.disabled)) sample = row
    Object.keys(row).forEach(key => {
      if (key.startsWith('__') || metadataKeys.has(key) || seen.has(key)) return
      seen.add(key)
      fieldKeys.push(key)
    })
  })
  if (Object.keys(sample).length === 0 && rowsValue.length > 0) sample = recordFromUnknown(rowsValue[0])
  const sampleText = fieldKeys
    .slice(0, 4)
    .map(key => {
      const value = designerInsightValueText(sample[key])
      return value ? `${key}=${value}` : ''
    })
    .filter(Boolean)
    .join(' / ')
  return { rowCount: rowsValue.length, disabledCount, fieldText: fieldKeys.slice(0, 6).join('、'), sampleText }
}

function designerDynamicDiagnosticsText(value: unknown): { text: string; badge: 'default' | 'success' | 'error' | 'warning' | 'info' } {
  const diagnostics = recordFromUnknown(value)
  if (Object.keys(diagnostics).length === 0) return { text: '', badge: 'default' }
  const total = numberFromUnknown(diagnostics.combinationCount, -1)
  const confirmed = numberFromUnknown(diagnostics.confirmedChangeCount, 0)
  const unchanged = numberFromUnknown(diagnostics.unchangedCount, 0)
  const timedOut = numberFromUnknown(diagnostics.timedOutChangeCount, 0)
  const skipped = numberFromUnknown(diagnostics.skippedChangeCount, 0)
  const fieldFallbacks = numberFromUnknown(diagnostics.fieldFallbackUses, 0)
  const priceFallbacks = numberFromUnknown(diagnostics.priceFallbackUses, 0)
  const warnings = numberFromUnknown(diagnostics.warningCount, 0)
  const parts = [
    total >= 0 ? `变化确认 ${confirmed}/${total}` : `变化确认 ${confirmed}`,
    unchanged > 0 ? `未确认 ${unchanged}` : '',
    timedOut > 0 ? `超时 ${timedOut}` : '',
    skipped > 0 ? `跳过检测 ${skipped}` : '',
    fieldFallbacks > 0 ? `备用字段 ${fieldFallbacks}` : '',
    priceFallbacks > 0 ? `价格备用 ${priceFallbacks}` : '',
  ].filter(Boolean)
  return { text: parts.join(' / '), badge: warnings > 0 || timedOut > 0 || unchanged > 0 ? 'warning' : 'success' }
}

function designerMissingRequiredFieldsText(output: Record<string, unknown>): string {
  const direct = arrayFromUnknown(output.missingRequiredFields).map(designerInsightValueText).filter(Boolean)
  const fromRows = arrayFromUnknown(output.rows).flatMap(row => arrayFromUnknown(recordFromUnknown(row).__missingFields)).map(designerInsightValueText).filter(Boolean)
  const fromLogs = arrayFromUnknown(output.comboLogs).flatMap(log => arrayFromUnknown(recordFromUnknown(log).missingFields)).map(designerInsightValueText).filter(Boolean)
  return uniqueTextValues([...direct, ...fromRows, ...fromLogs]).slice(0, 8).join('、')
}

function designerDetailResultInsightSummary(value: Record<string, unknown>): string {
  const target = recordFromUnknown(value.target)
  const details = recordFromUnknown(value.details)
  const skus = arrayFromUnknown(value.skus)
  const itemId = designerInsightValueText(value.itemId) || designerInsightValueText(target.itemId) || designerInsightValueText(details.itemId)
  const title = designerInsightValueText(value.title) || designerInsightValueText(details.title) || designerInsightValueText(details.productName) || designerInsightValueText(details['商品名'])
  const shop = designerInsightValueText(value.shopName) || designerInsightValueText(details.shopName) || designerInsightValueText(details['店铺名'])
  const detailUrl = designerInsightValueText(value.detailUrl) || designerInsightValueText(target.detailUrl) || designerInsightValueText(target.href)
  return [itemId ? `itemId ${itemId}` : '', title ? `商品 ${title}` : '', shop ? `店铺 ${shop}` : '', `SKU ${skus.length}`, detailUrl ? `URL ${detailUrl}` : ''].filter(Boolean).join(' / ')
}

function designerScrollStrategyText(value: string): string {
  if (value === 'continuous') return '持续滚动'
  if (value === 'controlled') return '受控制流控制'
  if (value === 'single') return '单次滚动'
  return value || '滚动'
}

function designerScrollStopReasonText(value: string, state: { reachedEnd: boolean; timedOut: boolean; hasMoreScroll: boolean }): string {
  if (value === 'timeout' || state.timedOut) return '达到保护超时'
  if (value === 'stable-boundary') return '连续空转且已到滚动边界'
  if (value === 'max-steps') return '达到最大滚动步数'
  if (!state.hasMoreScroll && state.reachedEnd) return '已到滚动边界'
  return value || ''
}

export function frameAwareMatchedText(value: string): string {
  if (value === 'current-target-id') return '当前 targetId'
  if (value === 'current-target-url') return '当前 URL'
  if (value === 'target-id') return '命中 targetId'
  if (value === 'target-url') return 'URL 兜底'
  if (value === 'not-found') return '未命中'
  if (value === 'current') return '当前页面'
  return value || '当前页面'
}

export function frameAwareMatchedBadgeVariant(value: string): 'default' | 'success' | 'error' | 'warning' | 'info' {
  if (['target-id', 'target-url', 'current-target-id', 'current-target-url'].includes(value)) return 'success'
  if (value === 'not-found') return 'warning'
  if (value === 'current') return 'default'
  return 'info'
}

function uniqueTextValues(values: string[]): string[] {
  const seen = new Set<string>()
  return values.filter(value => {
    const text = value.trim()
    if (!text || seen.has(text)) return false
    seen.add(text)
    return true
  })
}

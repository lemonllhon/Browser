import type {
  ProtoRpaElementSelectorPathSegment,
  ProtoRpaElementSelectorResult,
} from '../../../../../shared/backend/client'
import {
  arrayFromUnknown,
  configToText,
  recordFromUnknown,
  stringFromUnknown,
} from '../model/configValue'
import type { SelectorValueKind } from './types'

function hasNonPlaceholderSelector(value: unknown): boolean {
  const text = configToText(value).trim()
  if (!text) return false
  return !['.rpa-list-item', '.element', 'html', 'body'].includes(text)
}

function formatRectValue(value: number | string | boolean | null | undefined): string {
  if (typeof value === 'number') return Number.isInteger(value) ? String(value) : value.toFixed(2)
  if (value === null || value === undefined) return ''
  return String(value)
}

function selectorKindText(value: SelectorValueKind): string {
  return value === 'xpath' ? 'XPath' : 'CSS Selector'
}

function selectorResultIsUsable(result: ProtoRpaElementSelectorResult | null | undefined): result is ProtoRpaElementSelectorResult {
  if (!result) return false
  if (result.picked) return true
  if (stringFromUnknown(result.cssSelector).trim() || stringFromUnknown(result.xpath).trim()) return true
  const listData = recordFromUnknown(result.listData)
  return Boolean(
    stringFromUnknown(listData.itemSelector).trim()
      || stringFromUnknown(listData.relativeSelector).trim()
      || stringFromUnknown(listData.selector).trim()
      || arrayFromUnknown(listData.formControls).length > 0,
  )
}

function selectorStabilityFromScore(score: number): 'high' | 'medium' | 'low' {
  if (score >= 86) return 'high'
  if (score >= 62) return 'medium'
  return 'low'
}

function selectorStabilityText(value: string): string {
  if (value === 'high') return '高稳定'
  if (value === 'medium') return '中稳定'
  if (value === 'low') return '低稳定'
  return value || '未评分'
}

function selectorStabilityBadgeVariant(value: string): 'default' | 'success' | 'error' | 'warning' | 'info' {
  if (value === 'high') return 'success'
  if (value === 'medium') return 'warning'
  if (value === 'low') return 'error'
  return 'default'
}

function selectorPathSegmentSummary(segment: ProtoRpaElementSelectorPathSegment): string {
  const selector = formatRectValue(segment.selector || segment.hostSelector || '')
  const hostSelector = formatRectValue(segment.hostSelector || '')
  const tagName = formatRectValue(segment.tagName || '')
  const src = formatRectValue(segment.src || '')
  const frameUrl = formatRectValue(segment.frameUrl || '')
  const mode = formatRectValue(segment.mode || '')
  const parts = [
    tagName ? `标签: ${tagName}` : '',
    hostSelector ? `Host: ${hostSelector}` : '',
    selector ? `Selector: ${selector}` : '',
    src ? `src: ${src}` : '',
    frameUrl ? `URL: ${frameUrl}` : '',
    mode ? `mode: ${mode}` : '',
  ].filter(Boolean)
  return parts.join(' / ') || '-'
}

function selectorActionKeyText(key: string): string {
  const labels: Record<string, string> = {
    findBy: '查找方式',
    recommendedSelector: '推荐选择器',
    needsFrameSwitch: '需要切换框架',
    needsShadowPierce: '需要穿透 Shadow',
    requiresCoordinateClick: '需要坐标点击',
    targetKind: '目标类型',
    actionHint: '动作提示',
    actionReason: '动作说明',
    stabilityScore: '稳定性分数',
    locatorStrategy: '定位策略',
    dynamicHost: '动态宿主',
    recomputeClickPoint: '运行时重算坐标',
    hostSelector: '宿主选择器',
  }
  return labels[key] || key
}

function selectorRectSummary(rect: Record<string, number | string>): string {
  const index = formatRectValue(rect.index ?? '')
  const left = formatRectValue(rect.left ?? rect.x ?? '')
  const top = formatRectValue(rect.top ?? rect.y ?? '')
  const pageX = formatRectValue(rect.pageX ?? '')
  const pageY = formatRectValue(rect.pageY ?? '')
  const width = formatRectValue(rect.width ?? '')
  const height = formatRectValue(rect.height ?? '')
  const text = String(rect.text || '').trim()
  const prefix = index ? `#${index} ` : ''
  const position = `视口(${left}, ${top}) / 页面(${pageX || '-'}, ${pageY || '-'}) / ${width} x ${height}`
  return text ? `${prefix}${position} / ${text}` : `${prefix}${position}`
}

export {
  formatRectValue,
  hasNonPlaceholderSelector,
  selectorActionKeyText,
  selectorKindText,
  selectorPathSegmentSummary,
  selectorRectSummary,
  selectorResultIsUsable,
  selectorStabilityBadgeVariant,
  selectorStabilityFromScore,
  selectorStabilityText,
}

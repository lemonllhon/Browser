import type { ProtoRpaDesignerDynamicCapturePreview, ProtoRpaElementSelectorResult } from '../../../../../shared/ipc/rpaDesigner'
import {
  cloneConfig,
  configArray,
  configToBool,
  configToText,
  isPlainObject,
  numberFromUnknown,
  recordFromUnknown,
} from '../model/configValue'
import type { WorkflowNode, WorkflowNodeConfig } from '../model/types'

export type DynamicCapturePreview = {
  groups: Array<{ name: string; key: string; selector: string; count: number; known: boolean; optional: boolean; values: string[] }>
  captureFieldCount: number
  estimatedCombinations: number
  effectiveCombinations: number
  estimateKnown: boolean
  maxCombinations: number
  capped: boolean
  sampleCombos: string[]
  priceSources: Array<{ name: string; required: boolean; source: string; selectors: Array<{ label: string; selector: string; kind: 'primary' | 'fallback'; index: number }> }>
  warnings: string[]
}

type DynamicCaptureSelectorWriteTarget = {
  key: string
  label: string
  keyPath?: Array<string | number>
  findByPath?: Array<string | number>
  hint?: string
  apply?: (params: {
    node: WorkflowNode
    findBy: 'cssSelector' | 'xpath'
    selectorValue: string
    result: ProtoRpaElementSelectorResult
  }) => WorkflowNodeConfig
}

export function dynamicCaptureRecordFromValue(value: unknown): WorkflowNodeConfig {
  if (typeof value === 'string' && value.trim()) {
    try {
      return recordFromUnknown(JSON.parse(value))
    } catch {
      return {}
    }
  }
  return { ...recordFromUnknown(value) }
}

export function dynamicCaptureScanValuePreview(value: unknown): string {
  if (Array.isArray(value)) return value.map(item => configToText(item)).filter(Boolean).join(' / ')
  if (isPlainObject(value)) return JSON.stringify(value)
  return configToText(value)
}

export function dynamicCaptureFieldScanHitSelectors(field: Record<string, unknown>): string[] {
  const out: string[] = []
  const seen = new Set<string>()
  configArray<unknown>(field.selectors).forEach(item => {
    const selectorRecord = recordFromUnknown(item)
    if (numberFromUnknown(selectorRecord.count, 0) <= 0) return
    configArray<unknown>(selectorRecord.sampleSelectors).forEach(value => {
      const selector = configToText(value).trim()
      if (!selector || selector.startsWith('/') || selector.startsWith('(') || seen.has(selector)) return
      seen.add(selector)
      out.push(selector)
    })
  })
  return out
}

export function dynamicCaptureSelectorHistoryFromPageScan(scan: ProtoRpaDesignerDynamicCapturePreview): ProtoRpaElementSelectorResult[] {
  const pageUrl = configToText(scan.pageUrl)
  const pageTitle = configToText(scan.title)
  const out: ProtoRpaElementSelectorResult[] = []
  const push = (item: Partial<ProtoRpaElementSelectorResult> & { cssSelector: string }) => {
    const cssSelector = configToText(item.cssSelector).trim()
    if (!cssSelector) return
    out.push({
      picked: true,
      tagName: item.tagName || 'scan-hit',
      text: item.text || cssSelector,
      cssSelector,
      xpath: item.xpath || '',
      attributes: item.attributes || {},
      frameUrl: item.frameUrl || '',
      pageUrl: item.pageUrl || pageUrl,
      pageTitle: item.pageTitle || pageTitle,
      targetId: item.targetId || '',
      targetUrl: item.targetUrl || pageUrl,
      targetTitle: item.targetTitle || pageTitle,
      targetType: item.targetType || 'page',
      coordinateSpace: item.coordinateSpace || 'viewport',
      boundingRect: item.boundingRect || {},
      selectorCandidates: item.selectorCandidates || [{
        kind: 'cssSelector',
        label: '动态扫描 CSS',
        selector: cssSelector,
        count: 1,
        rects: [],
        score: 70,
        stability: 'medium',
        framePath: [],
        shadowPath: [],
        selectorAction: { findBy: 'cssSelector', recommendedSelector: cssSelector, actionHint: 'dynamic-scan' },
      }],
      framePath: item.framePath || [],
      shadowPath: item.shadowPath || [],
      selectorAction: item.selectorAction || { findBy: 'cssSelector', recommendedSelector: cssSelector, actionHint: 'dynamic-scan' },
      stabilityScore: item.stabilityScore || 70,
      listData: item.listData || { mode: 'dynamic-scan' },
    })
  }

  configArray<unknown>(scan.groups).forEach((groupValue, groupIndex) => {
    const group = recordFromUnknown(groupValue)
    const groupName = configToText(group.name || `规格组 ${groupIndex + 1}`)
    configArray<unknown>(group.samples).forEach((sampleValue, sampleIndex) => {
      const sample = recordFromUnknown(sampleValue)
      const cssSelector = configToText(sample.selector)
      if (!cssSelector) return
      const value = configToText(sample.value || sample.text || `选项 ${sampleIndex + 1}`)
      const xpath = configToText(sample.xpath)
      push({
        tagName: 'option',
        text: `${groupName} / ${value}`,
        cssSelector,
        xpath,
        selectorCandidates: [
          {
            kind: 'cssSelector',
            label: `${groupName} 选项 CSS`,
            selector: cssSelector,
            count: 1,
            rects: [],
            score: 76,
            stability: 'medium',
            framePath: [],
            shadowPath: [],
            selectorAction: { findBy: 'cssSelector', recommendedSelector: cssSelector, actionHint: 'dynamic-scan-option' },
          },
          ...(xpath ? [{
            kind: 'xpath',
            label: `${groupName} 选项 XPath`,
            selector: xpath,
            count: 1,
            rects: [],
            score: 66,
            stability: 'medium',
            framePath: [],
            shadowPath: [],
            selectorAction: { findBy: 'xpath', recommendedSelector: xpath, actionHint: 'dynamic-scan-option' },
          }] : []),
        ],
        selectorAction: { findBy: 'cssSelector', recommendedSelector: cssSelector, actionHint: 'dynamic-scan-option' },
        stabilityScore: 76,
        listData: { mode: 'dynamic-scan', scanType: 'action-group-option', groupName, value },
      })
    })
  })

  configArray<unknown>(scan.fields).forEach((fieldValue, fieldIndex) => {
    const field = recordFromUnknown(fieldValue)
    const fieldName = configToText(field.name || `字段 ${fieldIndex + 1}`)
    configArray<unknown>(field.selectors).forEach(selectorValue => {
      const selectorRecord = recordFromUnknown(selectorValue)
      if (numberFromUnknown(selectorRecord.count, 0) <= 0) return
      const sampleValues = configArray<unknown>(selectorRecord.sampleValues).map(value => dynamicCaptureScanValuePreview(value)).filter(Boolean)
      configArray<unknown>(selectorRecord.sampleSelectors).forEach((selectorValue, selectorIndex) => {
        const cssSelector = configToText(selectorValue)
        if (!cssSelector) return
        push({
          tagName: 'field',
          text: `${fieldName} / ${sampleValues[selectorIndex] || sampleValues[0] || cssSelector}`,
          cssSelector,
          selectorCandidates: [{
            kind: 'cssSelector',
            label: `${fieldName} 实测 CSS`,
            selector: cssSelector,
            count: numberFromUnknown(selectorRecord.count, 1),
            rects: [],
            score: 74,
            stability: 'medium',
            framePath: [],
            shadowPath: [],
            selectorAction: { findBy: 'cssSelector', recommendedSelector: cssSelector, actionHint: 'dynamic-scan-field' },
          }],
          selectorAction: { findBy: 'cssSelector', recommendedSelector: cssSelector, actionHint: 'dynamic-scan-field' },
          stabilityScore: 74,
          listData: { mode: 'dynamic-scan', scanType: 'capture-field', fieldName, selectorSource: configToText(selectorRecord.source) },
        })
      })
    })
  })

  const seen = new Set<string>()
  return out.filter(item => {
    const key = `${item.pageUrl}|${item.cssSelector}|${item.xpath}`
    if (seen.has(key)) return false
    seen.add(key)
    return true
  }).slice(0, 20)
}

export function dynamicCaptureScanConfigSignature(config: WorkflowNodeConfig): string {
  const actionGroups = configArray<unknown>(config.actionGroups).map(group => {
    const row = recordFromUnknown(group)
    return {
      enabled: row.enabled !== false,
      groupSelector: configToText(row.groupSelector),
      groupFindBy: configToText(row.groupFindBy || row.findBy || 'cssSelector'),
      optionSelector: configToText(row.optionSelector || row.selector),
      optionFindBy: configToText(row.optionFindBy || row.findBy || 'cssSelector'),
      valueAttribute: configToText(row.valueAttribute || row.attributeName),
      disabledSelector: configToText(row.disabledSelector),
      disabledTextPattern: configToText(row.disabledTextPattern || row.disabledTextRegex),
      includeHidden: configToBool(row.includeHidden),
      optional: configToBool(row.optional),
    }
  })
  const captureFields = configArray<unknown>(config.captureFields).map(field => {
    const row = recordFromUnknown(field)
    return {
      enabled: row.enabled !== false,
      selector: configToText(row.selector || row.relativeSelector),
      findBy: configToText(row.findBy || 'cssSelector'),
      fallbackSelector: dynamicCaptureFallbackSelectorList(row),
      source: configToText(row.source || row.type || 'text'),
      multiple: configToBool(row.multiple || row.elementMultiple),
      attributeChildSelector: configToText(row.attributeChildSelector || row.childSelector),
      attributeName: configToText(row.attributeName || row.attribute),
      elementValue: configToText(row.elementValue || row.valueType),
      elementValues: configArray<unknown>(row.elementValues).map(item => configToText(item)).filter(Boolean),
      required: configToBool(row.required),
    }
  })
  return JSON.stringify({
    actionGroups,
    captureFields,
    waitForChangeMode: configToText(config.waitForChangeMode || 'text-change'),
    waitForChangeSelector: configToText(config.waitForChangeSelector),
    waitForChangeFindBy: configToText(config.waitForChangeFindBy || 'cssSelector'),
    waitForChangeAttribute: configToText(config.waitForChangeAttribute || config.waitForChangeAttr),
    useTextContent: configToBool(config.useTextContent),
  })
}

export function buildDynamicCapturePreview(config: WorkflowNodeConfig, actionGroups: Array<Record<string, unknown>>, captureFields: Array<Record<string, unknown>>): DynamicCapturePreview {
  const maxCombinations = Math.max(1, numberFromUnknown(config.maxCombinations, 200))
  const groups = actionGroups
    .filter(group => group.enabled !== false)
    .map((group, index) => dynamicCapturePreviewGroup(group, index))
  const estimateKnown = groups.every(group => group.known) || groups.length === 0
  const estimatedCombinations = groups.length === 0
    ? 1
    : groups.reduce((total, group) => total * Math.max(group.count, 0), 1)
  const effectiveCombinations = estimateKnown ? Math.min(estimatedCombinations, maxCombinations) : 0
  const capped = estimateKnown && estimatedCombinations > maxCombinations
  const sampleCombos = dynamicCaptureSampleCombinations(groups, 6)
  const priceSources = dynamicCapturePriceSourcePreview(captureFields)
  const warnings: string[] = []
  if (groups.some(group => !group.known)) warnings.push('部分规格组缺少预览选项或预估数量，组合数量需要运行时确认。')
  if (capped) warnings.push(`预估组合 ${estimatedCombinations} 组，运行时会受最大组合数 ${maxCombinations} 限制。`)
  if (captureFields.filter(field => field.enabled !== false).length === 0) warnings.push('尚未配置采集字段，运行后不会形成可导出的 SKU 行。')
  if (priceSources.length === 0 && captureFields.length > 0) warnings.push('未识别到价格字段；可将字段名设置为价格、售价或 price。')
  return {
    groups,
    captureFieldCount: captureFields.filter(field => field.enabled !== false).length,
    estimatedCombinations,
    effectiveCombinations,
    estimateKnown,
    maxCombinations,
    capped,
    sampleCombos,
    priceSources,
    warnings,
  }
}

export function dynamicCapturePreviewGroup(group: Record<string, unknown>, index: number): DynamicCapturePreview['groups'][number] {
  const name = configToText(group.name || group.key || `规格组 ${index + 1}`) || `规格组 ${index + 1}`
  const values = dynamicCapturePreviewValues(group)
  const explicitCount = numberFromUnknown(group.previewOptionCount || group.estimatedOptionCount || group.optionCount, values.length || 0)
  const count = Math.max(values.length, explicitCount)
  const known = count > 0
  const displayValues = values.length > 0
    ? values.slice(0, 6)
    : known
      ? Array.from({ length: Math.min(count, 6) }, (_, valueIndex) => `${name}${valueIndex + 1}`)
      : []
  return {
    name,
    key: configToText(group.key || group.dataColumn || name),
    selector: configToText(group.optionSelector || group.selector),
    count,
    known,
    optional: configToBool(group.optional),
    values: displayValues,
  }
}

export function dynamicCapturePreviewValues(group: Record<string, unknown>): string[] {
  const raw = group.previewOptions || group.sampleOptions || group.exampleOptions || group.optionsPreview
  if (Array.isArray(raw)) {
    return raw.map(item => configToText(item)).filter(Boolean)
  }
  return configToText(raw)
    .split(/[\r\n,，|]+/)
    .map(item => item.trim())
    .filter(Boolean)
}

export function dynamicCaptureSampleCombinations(groups: DynamicCapturePreview['groups'], limit: number): string[] {
  if (groups.length === 0) return ['当前页面字段采集']
  if (groups.some(group => group.values.length === 0)) return []
  const out: string[] = []
  const walk = (index: number, parts: string[]) => {
    if (out.length >= limit) return
    if (index >= groups.length) {
      out.push(parts.join(' / '))
      return
    }
    const group = groups[index]
    group.values.slice(0, 4).forEach(value => {
      walk(index + 1, [...parts, `${group.name}=${value}`])
    })
  }
  walk(0, [])
  return out.slice(0, limit)
}

export function dynamicCapturePriceSourcePreview(captureFields: Array<Record<string, unknown>>): DynamicCapturePreview['priceSources'] {
  const enabledFields = captureFields.filter(field => field.enabled !== false)
  const priceFields = enabledFields.filter(field => dynamicCaptureFieldLooksLikePrice(field))
  return priceFields.slice(0, 4).map(field => {
    const name = configToText(field.name || field.dataColumn || field.key || '价格')
    const selectors: DynamicCapturePreview['priceSources'][number]['selectors'] = []
    const primary = configToText(field.selector || field.relativeSelector)
    if (primary) selectors.push({ label: '主选择器', selector: primary, kind: 'primary', index: -1 })
    dynamicCaptureFallbackSelectorList(field).forEach((selector, index) => {
      selectors.push({ label: `备用 ${index + 1}`, selector, kind: 'fallback', index })
    })
    return {
      name,
      required: configToBool(field.required),
      source: configToText(field.source || field.type || field.valueType || 'text'),
      selectors,
    }
  })
}

export function dynamicCaptureFieldLooksLikePrice(field: Record<string, unknown>): boolean {
  const text = [
    field.name,
    field.dataColumn,
    field.key,
    field.selector,
    field.relativeSelector,
    field.fallbackSelector,
  ].map(item => configToText(item).toLowerCase()).join(' ')
  return ['价格', '售价', '现价', '金额', '券后', '到手价', 'price', 'amount', 'data-price'].some(token => text.includes(token.toLowerCase()))
}

export function dynamicCaptureFallbackSelectorList(field: Record<string, unknown>): string[] {
  const out: string[] = []
  const add = (value: unknown) => {
    if (typeof value === 'string') {
      value.split(/\r\n|\r|\n/).map(item => item.trim()).filter(Boolean).forEach(item => out.push(item))
      return
    }
    const record = recordFromUnknown(value)
    const selector = configToText(record.selector || record.relativeSelector || record.value)
    if (selector) out.push(selector)
  }
  configArray<unknown>(field.fallbackSelectors).forEach(add)
  configArray<unknown>(field.alternativeSelectors).forEach(add)
  add(field.fallbackSelector)
  add(field.alternativeSelector)
  return Array.from(new Set(out))
}

export function dynamicCaptureSelectorWriteTargets(node: WorkflowNode): DynamicCaptureSelectorWriteTarget[] {
  const config = dynamicCaptureRecordFromValue(node.config.dynamicCapture)
  const actionGroups = configArray<unknown>(config.actionGroups).map(group => recordFromUnknown(group))
  const captureFields = configArray<unknown>(config.captureFields).map(field => recordFromUnknown(field))
  const targets: DynamicCaptureSelectorWriteTarget[] = []

  targets.push(
    dynamicCaptureAppendGroupWriteTarget('auto', '新增规格组：选项选择器', '没有预先添加规格组时，可直接用当前拾取结果创建一组可点击规格。'),
    dynamicCaptureAppendGroupWriteTarget('color', '新增颜色分类规格组', '用于颜色、颜色分类等可点击选项；运行时会自动收窄到颜色容器。'),
    dynamicCaptureAppendGroupWriteTarget('size', '新增尺码/尺寸规格组', '用于尺码、尺寸、大小、规格等可点击选项；运行时会自动匹配“尺码/尺寸”容器。'),
  )
  actionGroups.forEach((group, index) => {
    const name = configToText(group.name || group.key || `规格组 ${index + 1}`)
    targets.push(
      {
        key: `dynamicCapture.actionGroups.${index}.groupSelector`,
        label: `${name}：组范围选择器`,
        keyPath: ['dynamicCapture', 'actionGroups', index, 'groupSelector'],
        findByPath: ['dynamicCapture', 'actionGroups', index, 'groupFindBy'],
        hint: '可选。用于把颜色、尺寸等选项限制在某个容器内。',
      },
      {
        key: `dynamicCapture.actionGroups.${index}.optionSelector`,
        label: `${name}：选项选择器`,
        keyPath: ['dynamicCapture', 'actionGroups', index, 'optionSelector'],
        findByPath: ['dynamicCapture', 'actionGroups', index, 'optionFindBy'],
        hint: '规格按钮 selector，例如颜色按钮或尺寸按钮。',
      },
      {
        key: `dynamicCapture.actionGroups.${index}.disabledSelector`,
        label: `${name}：禁用选项选择器`,
        keyPath: ['dynamicCapture', 'actionGroups', index, 'disabledSelector'],
        findByPath: ['dynamicCapture', 'actionGroups', index, 'optionFindBy'],
        hint: '用于识别不可选规格，例如 disabled、售罄、置灰选项。',
      },
    )
  })

  captureFields.forEach((field, index) => {
    const name = configToText(field.name || field.dataColumn || field.key || `字段 ${index + 1}`)
    targets.push({
      key: `dynamicCapture.captureFields.${index}.selector`,
      label: `${name}：字段选择器`,
      keyPath: ['dynamicCapture', 'captureFields', index, 'selector'],
      findByPath: ['dynamicCapture', 'captureFields', index, 'findBy'],
      hint: '用于采集价格、库存、SKU ID、图片等详情字段。',
    })
  })

  targets.push(
    dynamicCaptureAppendFieldWriteTarget('price', '新增价格字段', '价格字段通常用于 SKU 组合后的价格。'),
    dynamicCaptureAppendFieldWriteTarget('stockStatus', '新增库存字段', '库存字段通常用于记录有货、缺货、售罄等状态。'),
  )
  targets.push({
    key: 'dynamicCapture.waitForChangeSelector',
    label: '联动等待变化选择器',
    keyPath: ['dynamicCapture', 'waitForChangeSelector'],
    findByPath: ['dynamicCapture', 'waitForChangeFindBy'],
    hint: '用于点击规格后等待价格、库存或图片区域变化。',
  })

  return targets
}

export function dynamicCaptureAppendGroupWriteTarget(kind: 'auto' | 'color' | 'size', label: string, hint: string): DynamicCaptureSelectorWriteTarget {
  return {
    key: `dynamicCapture.actionGroups.append.${kind}.optionSelector`,
    label,
    hint,
    apply: ({ node: sourceNode, findBy, selectorValue, result }) => {
      const nextConfig = cloneConfig(sourceNode.config)
      const dynamicConfig = dynamicCaptureRecordFromValue(sourceNode.config.dynamicCapture)
      const nextGroups = configArray<unknown>(dynamicConfig.actionGroups).map(group => recordFromUnknown(group))
      const index = nextGroups.length + 1
      const inferred = dynamicCaptureInferGroupIdentity(kind, result, index)
      nextGroups.push({
        enabled: true,
        name: inferred.name,
        key: inferred.key,
        groupFindBy: findBy,
        groupSelector: '',
        optionFindBy: findBy,
        optionSelector: selectorValue,
        valueAttribute: dynamicCaptureInferValueAttribute(result),
        disabledSelector: '.disabled, .disable, .sold-out, .soldout, .no-stock, .out-of-stock, .unavailable, [aria-disabled="true"], [disabled], [data-disabled="true"], [data-unavailable="true"]',
        disabledTextPattern: '售罄|缺货|无货|不可选|sold\\s*out|out\\s*of\\s*stock|unavailable',
        includeHidden: false,
        optional: false,
      })
      nextConfig.dynamicCapture = { ...dynamicConfig, actionGroups: nextGroups }
      return nextConfig
    },
  }
}

export function dynamicCaptureInferGroupIdentity(kind: 'auto' | 'color' | 'size', result: ProtoRpaElementSelectorResult, index: number): { name: string; key: string } {
  if (kind === 'color') return { name: '颜色分类', key: '颜色分类' }
  if (kind === 'size') return { name: '尺寸', key: '尺寸' }
  void result
  return { name: `规格组 ${index}`, key: `option${index}` }
}

export function dynamicCaptureInferValueAttribute(result: ProtoRpaElementSelectorResult): string {
  void result
  return ''
}

export function dynamicCaptureAppendFieldWriteTarget(name: string, label: string, hint: string): DynamicCaptureSelectorWriteTarget {
  return {
    key: `dynamicCapture.captureFields.append.${name}`,
    label,
    hint,
    apply: ({ node, findBy, selectorValue }) => {
      const nextConfig = cloneConfig(node.config)
      const dynamicConfig = dynamicCaptureRecordFromValue(node.config.dynamicCapture)
      const nextFields = configArray<unknown>(dynamicConfig.captureFields).map(field => recordFromUnknown(field))
      const existingIndex = nextFields.findIndex(field => configToText(field.name || field.dataColumn || field.key).trim() === name)
      const patch = {
        enabled: true,
        name,
        selector: selectorValue,
        findBy,
        source: 'text',
        multiple: false,
        required: false,
      }
      if (existingIndex >= 0) {
        nextFields[existingIndex] = { ...nextFields[existingIndex], ...patch }
      } else {
        nextFields.push(patch)
      }
      nextConfig.dynamicCapture = { ...dynamicConfig, captureFields: nextFields }
      return nextConfig
    },
  }
}

import type { ProtoRpaElementSelectorResult } from '../../../../../shared/backend/client'
import { configArray, stringFromUnknown } from '../model/configValue'
import type { WorkflowNode } from '../model/types'
import type { SelectorAttributeValueOption } from './types'

function selectorFieldSourceForUI(source: unknown): 'text' | 'attribute' {
  return source === 'attribute' || source === 'element' ? 'attribute' : 'text'
}

function selectorElementAttributeName(value: string): string {
  const normalized = value.trim()
  if (normalized.startsWith('child:')) {
    const nested = selectorChildElementValue(normalized).valueType
    return nested.startsWith('attr:') ? nested.slice(5).trim() : ''
  }
  return normalized.startsWith('attr:') ? normalized.slice(5).trim() : ''
}

function selectorElementValueFallbackLabel(value: string): string {
  const normalized = value.trim()
  if (normalized.startsWith('child:')) {
    const child = selectorChildElementValue(normalized)
    return `${child.selector || '下级标签'} · ${selectorElementValueFallbackLabel(child.valueType)}`
  }
  if (normalized.startsWith('attr:')) return selectorElementAttributeName(normalized)
  const labels: Record<string, string> = {
    text: '文本 text',
    innerText: 'innerText',
    textContent: 'textContent',
    attributes: '全部属性对象',
    allAttributes: '全部属性对象',
    object: '完整元素对象',
    html: '外层 HTML outerHTML',
    outerHTML: '外层 HTML outerHTML',
    innerHtml: '内部 HTML innerHTML',
    innerHTML: '内部 HTML innerHTML',
    cssSelector: 'CSS Selector',
    xpath: 'XPath',
  }
  return labels[normalized] || normalized
}

function normalizeSelectorElementValue(value: unknown, attributes: Record<string, unknown> = {}, fallbackAttribute = ''): string {
  const raw = stringFromUnknown(value).trim()
  const directValues = new Set(['text', 'innerText', 'textContent', 'html', 'outerHTML', 'innerHtml', 'innerHTML', 'object', 'attributes', 'allAttributes', 'cssSelector', 'xpath'])
  if (raw.startsWith('child:')) return raw
  if (directValues.has(raw)) return raw
  if (raw.startsWith('attr:') && raw.slice(5).trim()) return `attr:${raw.slice(5).trim()}`
  if (raw && Object.prototype.hasOwnProperty.call(attributes, raw)) return `attr:${raw}`
  const fallback = fallbackAttribute.trim()
  if (fallback) return `attr:${fallback}`
  return 'text'
}

function normalizeSelectorElementValues(value: unknown, attributes: Record<string, unknown> = {}, fallbackAttribute = ''): string[] {
  const rawValues = Array.isArray(value) ? value : [value]
  const normalized = rawValues
    .map(item => normalizeSelectorElementValue(item, attributes, fallbackAttribute))
    .filter(Boolean)
  return Array.from(new Set(normalized))
}

function defaultSelectorElementValues(result: ProtoRpaElementSelectorResult | null): string[] {
  const attributes = result?.attributes || {}
  const tagName = stringFromUnknown(result?.tagName).toLowerCase()
  const preferred = tagName === 'a'
    ? ['href', 'title', 'target', 'aria-label']
    : tagName === 'img'
      ? ['src', 'alt', 'title']
      : ['value', 'href', 'src', 'title', 'alt', 'aria-label']
  const found = preferred.find(name => stringFromUnknown(attributes[name]).trim())
  if (found) return [`attr:${found}`]
  const firstAttribute = Object.keys(attributes).find(name => stringFromUnknown(attributes[name]).trim())
  return [firstAttribute ? `attr:${firstAttribute}` : 'text']
}

function attributeNodeConfiguredElementValues(node: WorkflowNode, attributes: Record<string, unknown>): string[] {
  const elementValues = configArray<string>(node.config.elementValues).filter(value => stringFromUnknown(value))
  if (elementValues.length > 0) return normalizeSelectorElementValues(elementValues, attributes)
  const elementValue = stringFromUnknown(node.config.elementValue)
  if (elementValue) return normalizeSelectorElementValues(elementValue, attributes)
  const attributeName = stringFromUnknown(node.config.attributeName)
  if (attributeName) return normalizeSelectorElementValues(attributeName, attributes, attributeName)
  return []
}

function selectorElementValuePreview(value: string, attributes: Record<string, unknown>, result?: ProtoRpaElementSelectorResult | null): string {
  const normalized = normalizeSelectorElementValue(value, attributes)
  const savedPreview = stringFromUnknown(attributes[normalized])
  if (normalized.startsWith('child:')) {
    const option = selectorDescendantAttributeOptions(result).find(item => item.value === normalized)
    return option?.preview || savedPreview
  }
  if (normalized.startsWith('attr:')) return stringFromUnknown(attributes[selectorElementAttributeName(normalized)])
  if (normalized === 'text') return stringFromUnknown(result?.text) || savedPreview
  if (normalized === 'innerText') return stringFromUnknown(attributes.innerText) || stringFromUnknown(result?.text) || savedPreview
  if (normalized === 'textContent') return stringFromUnknown(attributes.textContent) || stringFromUnknown(result?.text) || savedPreview
  if (normalized === 'attributes' || normalized === 'allAttributes') return savedPreview || selectorPreviewText(attributes)
  if (normalized === 'object') {
    if (savedPreview) return savedPreview
    const tagName = stringFromUnknown(result?.tagName) || 'element'
    const text = stringFromUnknown(result?.text)
    return text ? `${tagName}: ${text}` : tagName
  }
  if (normalized === 'html' || normalized === 'outerHTML') return stringFromUnknown(result?.listData?.elementHtml) || savedPreview || stringFromUnknown(attributes.outerHTML)
  if (normalized === 'innerHtml' || normalized === 'innerHTML') return stringFromUnknown(result?.listData?.elementInnerHtml) || savedPreview || stringFromUnknown(attributes.innerHTML)
  if (normalized === 'cssSelector') return stringFromUnknown(result?.cssSelector) || savedPreview
  if (normalized === 'xpath') return stringFromUnknown(result?.xpath) || savedPreview
  return stringFromUnknown(attributes[normalized])
}

function selectorElementValuePreviewMap(result: ProtoRpaElementSelectorResult): Record<string, string> {
  const attributes = result.attributes || {}
  const values = selectorElementValueOptions(attributes, [], result).map(option => option.value)
  return Object.fromEntries(values.map(value => [value, selectorElementValuePreview(value, attributes, result)]))
}

function selectorChildElementValue(value: string): { selector: string; valueType: string } {
  const raw = value.trim()
  if (!raw.startsWith('child:')) return { selector: '', valueType: raw }
  const separatorIndex = raw.indexOf('|')
  if (separatorIndex < 0) return { selector: '', valueType: raw }
  const encodedSelector = raw.slice(6, separatorIndex)
  const valueType = raw.slice(separatorIndex + 1) || 'text'
  try {
    return { selector: decodeURIComponent(encodedSelector), valueType }
  } catch {
    return { selector: encodedSelector, valueType }
  }
}

function selectorDescendantAttributeOptions(result?: ProtoRpaElementSelectorResult | null): SelectorAttributeValueOption[] {
  const raw = result?.listData?.descendantAttributeOptions
  if (!Array.isArray(raw)) return []
  return raw
    .map(item => {
      const record = item && typeof item === 'object' ? item as Record<string, unknown> : {}
      const value = stringFromUnknown(record.value)
      if (!value) return null
      return {
        value,
        label: stringFromUnknown(record.label) || selectorElementValueFallbackLabel(value),
        preview: stringFromUnknown(record.preview),
      }
    })
    .filter((item): item is SelectorAttributeValueOption => Boolean(item))
}

function selectorPreviewText(value: unknown): string {
  if (typeof value === 'string') return value
  try {
    return JSON.stringify(value)
  } catch {
    return stringFromUnknown(value)
  }
}

function selectorElementValueOptions(attributes: Record<string, unknown>, currentValues: unknown = [], result?: ProtoRpaElementSelectorResult | null): SelectorAttributeValueOption[] {
  const options: SelectorAttributeValueOption[] = [
    { value: 'text', label: '文本 text', preview: selectorElementValuePreview('text', attributes, result) },
    { value: 'innerText', label: 'innerText', preview: selectorElementValuePreview('innerText', attributes, result) },
    { value: 'textContent', label: 'textContent', preview: selectorElementValuePreview('textContent', attributes, result) },
    { value: 'attributes', label: '全部属性对象', preview: selectorElementValuePreview('attributes', attributes, result) },
    { value: 'object', label: '完整元素对象', preview: selectorElementValuePreview('object', attributes, result) },
    { value: 'html', label: '外层 HTML outerHTML', preview: selectorElementValuePreview('html', attributes, result) },
    { value: 'innerHtml', label: '内部 HTML innerHTML', preview: selectorElementValuePreview('innerHtml', attributes, result) },
    { value: 'cssSelector', label: 'CSS Selector', preview: selectorElementValuePreview('cssSelector', attributes, result) },
    { value: 'xpath', label: 'XPath', preview: selectorElementValuePreview('xpath', attributes, result) },
  ]
  const seen = new Set(options.map(option => option.value))
  Object.entries(attributes).forEach(([name, value]) => {
    const key = name.startsWith('attr:') || name.startsWith('child:') || ['text', 'innerText', 'textContent', 'attributes', 'allAttributes', 'object', 'html', 'outerHTML', 'innerHtml', 'innerHTML', 'cssSelector', 'xpath'].includes(name)
      ? name
      : `attr:${name}`
    if (!name || seen.has(key)) return
    seen.add(key)
    const preview = stringFromUnknown(value).trim()
    options.push({ value: key, label: name === key ? selectorElementValueFallbackLabel(key) : name, preview })
  })
  selectorDescendantAttributeOptions(result).forEach(option => {
    if (seen.has(option.value)) return
    seen.add(option.value)
    options.push(option)
  })
  normalizeSelectorElementValues(currentValues, attributes).forEach(normalizedCurrent => {
    if (!normalizedCurrent || seen.has(normalizedCurrent)) return
    seen.add(normalizedCurrent)
    const attrName = selectorElementAttributeName(normalizedCurrent)
    options.push({
      value: normalizedCurrent,
      label: attrName || selectorElementValueFallbackLabel(normalizedCurrent),
      preview: selectorElementValuePreview(normalizedCurrent, attributes, result),
    })
  })
  return options
}

export {
  attributeNodeConfiguredElementValues,
  defaultSelectorElementValues,
  normalizeSelectorElementValue,
  normalizeSelectorElementValues,
  selectorChildElementValue,
  selectorDescendantAttributeOptions,
  selectorElementAttributeName,
  selectorElementValueFallbackLabel,
  selectorElementValueOptions,
  selectorElementValuePreview,
  selectorElementValuePreviewMap,
  selectorFieldSourceForUI,
  selectorPreviewText,
}

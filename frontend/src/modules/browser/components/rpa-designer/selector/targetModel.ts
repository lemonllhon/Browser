import type { ProtoRpaElementSelectorResult } from '../../../../../shared/backend/client'
import type { ConfigFieldOption } from '../editor/types'
import {
  arrayFromUnknown,
  configToBool,
  numberFromUnknown,
  recordFromUnknown,
  stringFromUnknown,
} from '../model/configValue'
import type { WorkflowNodeConfig } from '../model/types'
import {
  selectorChildElementValue,
  selectorDescendantAttributeOptions,
} from './attributeModel'
import type {
  SelectorFrameCandidate,
  SelectorLinkCandidate,
  SelectorResourceCandidate,
  SelectorUploadCandidate,
} from './types'

function selectorAbsoluteUrl(rawHref: unknown, baseUrl: unknown = ''): string {
  const hrefText = stringFromUnknown(rawHref).trim()
  if (!hrefText) return ''
  try {
    const fallbackBase = typeof window !== 'undefined' ? window.location.href : 'https://trace.local/'
    return new URL(hrefText, stringFromUnknown(baseUrl) || fallbackBase).href
  } catch {
    return hrefText
  }
}

function selectorSiteKey(host: string): string {
  const parts = host.toLowerCase().split('.').filter(Boolean)
  if (parts.length <= 2) return parts.join('.')
  const last = parts[parts.length - 1]
  const second = parts[parts.length - 2]
  if (last.length === 2 && ['com', 'net', 'org', 'gov', 'edu', 'co'].includes(second) && parts.length >= 3) {
    return parts.slice(-3).join('.')
  }
  return parts.slice(-2).join('.')
}

function selectorLinkUrlDiagnostic(rawHref: unknown, baseUrl: unknown = '', ecommerceDetail = false): Pick<SelectorLinkCandidate, 'normalizedUrl' | 'pageHost' | 'targetHost' | 'domainRelation' | 'riskHint' | 'ecommerceDetail'> {
  const normalizedUrl = selectorAbsoluteUrl(rawHref, baseUrl)
  if (!normalizedUrl) {
    return { normalizedUrl: '', pageHost: '', targetHost: '', domainRelation: 'empty', riskHint: '没有可打开的 URL', ecommerceDetail }
  }
  try {
    const fallbackBase = typeof window !== 'undefined' ? window.location.href : 'https://trace.local/'
    const page = new URL(stringFromUnknown(baseUrl) || fallbackBase)
    const target = new URL(normalizedUrl, page.href)
    const pageHost = page.hostname.toLowerCase()
    const targetHost = target.hostname.toLowerCase()
    let domainRelation: SelectorLinkCandidate['domainRelation'] = 'cross-site'
    if (targetHost === pageHost) domainRelation = 'same-host'
    else if (selectorSiteKey(targetHost) && selectorSiteKey(targetHost) === selectorSiteKey(pageHost)) domainRelation = 'same-site'
    let riskHint = '跨站链接，运行前确认是否需要登录态、跳转验证或跨域详情页处理'
    if (domainRelation === 'same-host') riskHint = '同域链接，通常可直接打开'
    if (domainRelation === 'same-site') riskHint = '同站不同子域，适合电商搜索页进入详情页'
    if (ecommerceDetail) riskHint = '电商详情链接，建议新标签页打开后切换到详情页采集'
    return { normalizedUrl: target.href, pageHost, targetHost, domainRelation, riskHint, ecommerceDetail }
  } catch {
    return { normalizedUrl, pageHost: '', targetHost: '', domainRelation: 'invalid', riskHint: 'URL 无法解析，运行时可能需要手动修正', ecommerceDetail }
  }
}

function selectorLinkDomainRelationText(relation: SelectorLinkCandidate['domainRelation']): string {
  switch (relation) {
    case 'same-host': return '同域'
    case 'same-site': return '同站跨子域'
    case 'cross-site': return '跨站'
    case 'invalid': return 'URL 异常'
    case 'empty': return '无 URL'
    default: return '-'
  }
}

function selectorEcommerceDetailLinkSelector(rawHref: unknown, baseUrl: unknown = ''): { selector: string; label: string } | null {
  const hrefText = stringFromUnknown(rawHref).trim()
  if (!hrefText) return null
  let parsed: URL
  try {
    const fallbackBase = typeof window !== 'undefined' ? window.location.href : 'https://trace.local/'
    parsed = new URL(hrefText, stringFromUnknown(baseUrl) || fallbackBase)
  } catch {
    return null
  }
  const host = parsed.hostname.toLowerCase()
  const path = parsed.pathname.toLowerCase()
  if (host.endsWith('item.taobao.com') && path.includes('/item.htm')) {
    return { selector: 'a[href*="item.taobao.com/item.htm"], a[href*="detail.tmall.com/item.htm"]', label: '淘宝/天猫详情链接' }
  }
  if (host.endsWith('detail.tmall.com') && path.includes('/item.htm')) {
    return { selector: 'a[href*="item.taobao.com/item.htm"], a[href*="detail.tmall.com/item.htm"]', label: '淘宝/天猫详情链接' }
  }
  if (host.endsWith('item.jd.com')) {
    return { selector: 'a[href*="item.jd.com/"]', label: '京东商品详情链接' }
  }
  if (host.endsWith('detail.1688.com') && path.includes('/offer/')) {
    return { selector: 'a[href*="detail.1688.com/offer/"]', label: '1688 商品详情链接' }
  }
  if ((host.endsWith('yangkeduo.com') || host.endsWith('pinduoduo.com')) && path.includes('/goods.html')) {
    return { selector: 'a[href*="yangkeduo.com/goods.html"], a[href*="pinduoduo.com/goods.html"]', label: '拼多多商品详情链接' }
  }
  return null
}

function selectorLinkCandidates(result: ProtoRpaElementSelectorResult): SelectorLinkCandidate[] {
  const attributes = result.attributes || {}
  const tagName = stringFromUnknown(result.tagName).toLowerCase()
  const role = stringFromUnknown(attributes.role).toLowerCase()
  const out: SelectorLinkCandidate[] = []
  const seen = new Set<string>()
  const pageUrl = stringFromUnknown(result.pageUrl || result.frameUrl || result.targetUrl)
  const push = (candidate: SelectorLinkCandidate) => {
    const diagnostics = selectorLinkUrlDiagnostic(candidate.href, pageUrl, candidate.ecommerceDetail || candidate.source === 'ecommerce')
    candidate = { ...candidate, ...diagnostics }
    const key = `${candidate.findBy}\n${candidate.selector}\n${candidate.href}`
    if (!candidate.selector || seen.has(key)) return
    seen.add(key)
    out.push(candidate)
  }
  const currentHref = stringFromUnknown(attributes.href || attributes['data-href'] || attributes.to)
  const currentText = stringFromUnknown(result.text)
  const currentSelector = result.cssSelector || result.xpath
  const pushEcommerceCandidate = (href: string, text: string, id: string) => {
    const ecommerce = selectorEcommerceDetailLinkSelector(href, pageUrl)
    if (!ecommerce) return
    push({
      id,
      label: `${ecommerce.label} · 自动泛化`,
      selector: ecommerce.selector,
      findBy: 'cssSelector',
      href,
      normalizedUrl: '',
      pageHost: '',
      targetHost: '',
      domainRelation: 'empty',
      riskHint: '',
      ecommerceDetail: true,
      text,
      source: 'ecommerce',
    })
  }
  pushEcommerceCandidate(currentHref, currentText, 'ecommerce:picked')
  if (currentSelector && (tagName === 'a' || role === 'link' || currentHref || selectorResultLooksClickable(result))) {
    push({
      id: 'picked',
      label: `${tagName || '当前元素'}${currentHref ? ` · ${currentHref.slice(0, 48)}` : currentText ? ` · ${currentText.slice(0, 48)}` : ''}`,
      selector: currentSelector,
      findBy: result.cssSelector ? 'cssSelector' : 'xpath',
      href: currentHref,
      normalizedUrl: '',
      pageHost: '',
      targetHost: '',
      domainRelation: 'empty',
      riskHint: '',
      ecommerceDetail: Boolean(selectorEcommerceDetailLinkSelector(currentHref, pageUrl)),
      text: currentText,
      source: 'picked',
    })
  }
  if (result.cssSelector) {
    selectorDescendantAttributeOptions(result).forEach((option, index) => {
      const child = selectorChildElementValue(option.value)
      if (!child.selector || child.valueType !== 'attr:href') return
      const selector = combineParentChildCssSelector(result.cssSelector, child.selector)
      pushEcommerceCandidate(option.preview, option.label.replace(/\s*·\s*href$/, ''), `ecommerce:child:${index}`)
      push({
        id: `child:${index}`,
        label: `${option.label.replace(/\s*·\s*href$/, '')} · ${option.preview || 'href'}`,
        selector,
        findBy: 'cssSelector',
        href: option.preview,
        normalizedUrl: '',
        pageHost: '',
        targetHost: '',
        domainRelation: 'empty',
        riskHint: '',
        ecommerceDetail: Boolean(selectorEcommerceDetailLinkSelector(option.preview, pageUrl)),
        text: option.label.replace(/\s*·\s*href$/, ''),
        source: 'child',
      })
    })
  }
  return out.slice(0, 80)
}

function combineParentChildCssSelector(parentSelector: string, childSelector: string): string {
  const parent = parentSelector.trim()
  let child = childSelector.trim()
  if (!parent) return child
  if (!child || child === ':scope') return parent
  child = child.replace(/^:scope\s*>\s*/, '').replace(/^:scope\s+/, '')
  return child ? `${parent} ${child}` : parent
}

function selectorTriggerEventRecommendation(result: ProtoRpaElementSelectorResult): Record<string, string> {
  const tagName = stringFromUnknown(result.tagName).toLowerCase()
  const attributes = result.attributes || {}
  const type = stringFromUnknown(attributes.type).toLowerCase()
  const role = stringFromUnknown(attributes.role).toLowerCase()
  if (tagName === 'input' || tagName === 'textarea' || stringFromUnknown(attributes.contenteditable) === 'true') {
    if (['checkbox', 'radio', 'file'].includes(type)) return { eventName: 'change', eventType: 'input-event', reason: `${type || tagName} 值变化` }
    return { eventName: 'input', eventType: 'input-event', reason: '文本输入控件' }
  }
  if (tagName === 'select' || role === 'combobox') return { eventName: 'change', eventType: 'input-event', reason: '下拉选择变化' }
  if (['button', 'a', 'summary'].includes(tagName) || ['button', 'link', 'tab', 'menuitem'].includes(role)) return { eventName: 'click', eventType: 'mouse-event', reason: '可点击元素' }
  if (role === 'menu' || role === 'tooltip' || stringFromUnknown(attributes['aria-haspopup'])) return { eventName: 'mouseenter', eventType: 'mouse-event', reason: '菜单或弹层触发' }
  return { eventName: 'click', eventType: 'mouse-event', reason: '默认点击事件' }
}

function selectorTriggerEventTypeForName(eventName: string): string {
  const lower = eventName.toLowerCase()
  if (['click', 'dblclick', 'mouseup', 'mousedown', 'mouseenter', 'mouseleave', 'mouseover', 'mouseout', 'mousemove'].includes(lower)) return 'mouse-event'
  if (['input', 'change'].includes(lower)) return 'input-event'
  if (['keydown', 'keyup', 'keypress'].includes(lower)) return 'keyboard-event'
  if (lower === 'wheel') return 'wheel-event'
  return ''
}

function selectorTriggerDefaultParams(eventName: string): WorkflowNodeConfig {
  const eventType = selectorTriggerEventTypeForName(eventName)
  if (eventType === 'keyboard-event') return { bubbles: true, cancelable: true, key: 'Enter' }
  if (eventType === 'mouse-event') return { bubbles: true, cancelable: true }
  if (eventType === 'input-event') return { bubbles: true, cancelable: false }
  return { bubbles: true, cancelable: true }
}

function selectorTriggerEventNameOptions(): ConfigFieldOption[] {
  return ['click', 'dblclick', 'mouseenter', 'mouseover', 'input', 'change', 'keydown', 'keyup', 'focus', 'blur', 'wheel'].map(value => ({ value, label: value }))
}

function selectorFrameCandidates(result: ProtoRpaElementSelectorResult): SelectorFrameCandidate[] {
  const out: SelectorFrameCandidate[] = []
  const seen = new Set<string>()
  const push = (candidate: SelectorFrameCandidate) => {
    if (!candidate.selector || seen.has(candidate.selector)) return
    seen.add(candidate.selector)
    out.push(candidate)
  }
  const tagName = stringFromUnknown(result.tagName).toLowerCase()
  if ((tagName === 'iframe' || tagName === 'frame') && result.cssSelector) {
    const attributes = result.attributes || {}
    push({
      id: 'picked-frame',
      label: `当前 ${tagName}${stringFromUnknown(attributes.src) ? ` · ${stringFromUnknown(attributes.src).slice(0, 56)}` : ''}`,
      selector: result.cssSelector,
      src: stringFromUnknown(attributes.src),
      frameUrl: result.frameUrl || result.pageUrl || '',
      source: 'picked',
    })
  }
  ;(result.framePath || []).forEach((segment, index) => {
    const record = recordFromUnknown(segment)
    const selector = stringFromUnknown(record.selector || record.hostSelector)
    if (!selector) return
    push({
      id: `frame-path:${index}`,
      label: `Frame 路径 ${index + 1}${stringFromUnknown(record.src) ? ` · ${stringFromUnknown(record.src).slice(0, 56)}` : ''}`,
      selector,
      src: stringFromUnknown(record.src),
      frameUrl: stringFromUnknown(record.frameUrl),
      source: 'path',
    })
  })
  return out
}

function selectorUploadCandidates(result: ProtoRpaElementSelectorResult): SelectorUploadCandidate[] {
  const out: SelectorUploadCandidate[] = []
  const seen = new Set<string>()
  const push = (candidate: SelectorUploadCandidate) => {
    if (!candidate.selector || seen.has(candidate.selector)) return
    seen.add(candidate.selector)
    out.push(candidate)
  }
  const attributes = result.attributes || {}
  const tagName = stringFromUnknown(result.tagName).toLowerCase()
  const type = stringFromUnknown(attributes.type).toLowerCase()
  if (tagName === 'input' && type === 'file' && (result.cssSelector || result.xpath)) {
    push({
      id: 'picked-file',
      label: `当前 input[type=file]${stringFromUnknown(attributes.accept) ? ` · ${stringFromUnknown(attributes.accept)}` : ''}`,
      selector: result.cssSelector || result.xpath,
      findBy: result.cssSelector ? 'cssSelector' : 'xpath',
      accept: stringFromUnknown(attributes.accept),
      multiple: configToBool(attributes.multiple) || Object.prototype.hasOwnProperty.call(attributes, 'multiple'),
      hidden: selectorUploadLooksHidden(attributes, result.boundingRect || {}),
      source: 'picked',
    })
  }
  if (result.cssSelector) {
    const childTypeOptions = selectorDescendantAttributeOptions(result).filter(option => {
      const child = selectorChildElementValue(option.value)
      return child.valueType === 'attr:type' && option.preview.toLowerCase() === 'file'
    })
    childTypeOptions.forEach((option, index) => {
      const child = selectorChildElementValue(option.value)
      const selector = combineParentChildCssSelector(result.cssSelector, child.selector)
      push({
        id: `child-file:${index}`,
        label: `${child.selector} · input[type=file]`,
        selector,
        findBy: 'cssSelector',
        accept: '',
        multiple: false,
        hidden: false,
        source: 'child',
      })
    })
  }
  return out
}

function selectorUploadLooksHidden(attributes: Record<string, unknown>, rect: Record<string, unknown>): boolean {
  if (Object.prototype.hasOwnProperty.call(attributes, 'hidden')) return true
  const style = stringFromUnknown(attributes.style).toLowerCase()
  return style.includes('display:none') || style.includes('display: none') || style.includes('visibility:hidden') || numberFromUnknown(rect.width, 1) <= 1 || numberFromUnknown(rect.height, 1) <= 1
}

function selectorResourceCandidates(result: ProtoRpaElementSelectorResult): SelectorResourceCandidate[] {
  const out: SelectorResourceCandidate[] = []
  const seen = new Set<string>()
  const push = (candidate: SelectorResourceCandidate) => {
    const key = `${candidate.selector}\n${candidate.url}`
    if (!candidate.selector || seen.has(key)) return
    seen.add(key)
    out.push(candidate)
  }
  const attributes = result.attributes || {}
  const tagName = stringFromUnknown(result.tagName).toLowerCase()
  const direct = selectorResourceUrlFromAttributes(attributes)
  const background = selectorBackgroundImageUrl(attributes)
  const currentUrl = direct.url || background
  if (currentUrl && (result.cssSelector || result.xpath)) {
    push({
      id: 'picked-resource',
      label: `当前 ${tagName || '元素'} · ${direct.kind || 'background'} · ${currentUrl.slice(0, 64)}`,
      selector: result.cssSelector || result.xpath,
      findBy: result.cssSelector ? 'cssSelector' : 'xpath',
      url: currentUrl,
      resourceKind: direct.kind || 'background-image',
      source: 'picked',
    })
  }
  if (result.cssSelector) {
    selectorDescendantAttributeOptions(result).forEach((option, index) => {
      const child = selectorChildElementValue(option.value)
      if (!child.selector || !['attr:src', 'attr:href', 'attr:poster'].includes(child.valueType)) return
      push({
        id: `child-resource:${index}`,
        label: `${child.selector} · ${child.valueType.replace('attr:', '')} · ${option.preview || 'resource'}`,
        selector: combineParentChildCssSelector(result.cssSelector, child.selector),
        findBy: 'cssSelector',
        url: option.preview,
        resourceKind: child.valueType.replace('attr:', ''),
        source: 'child',
      })
    })
  }
  return out.slice(0, 80)
}

function selectorResourceUrlFromAttributes(attributes: Record<string, unknown>): { url: string; kind: string } {
  for (const key of ['currentSrc', 'src', 'href', 'poster']) {
    const value = stringFromUnknown(attributes[key])
    if (value) return { url: value, kind: key }
  }
  return { url: '', kind: '' }
}

function selectorBackgroundImageUrl(attributes: Record<string, unknown>): string {
  const style = stringFromUnknown(attributes.style)
  const match = /background(?:-image)?\s*:\s*url\((['"]?)(.*?)\1\)/i.exec(style)
  return match?.[2] || ''
}

function selectorPressKeyPreview(result: ProtoRpaElementSelectorResult): WorkflowNodeConfig {
  const attributes = result.attributes || {}
  const tagName = stringFromUnknown(result.tagName).toLowerCase()
  const role = stringFromUnknown(attributes.role).toLowerCase()
  const contentEditable = stringFromUnknown(attributes.contenteditable).toLowerCase() === 'true'
  const focusable = ['input', 'textarea', 'select', 'button', 'a'].includes(tagName) || contentEditable || Object.prototype.hasOwnProperty.call(attributes, 'tabindex') || ['textbox', 'button', 'combobox', 'searchbox'].includes(role)
  const kind = contentEditable ? 'contenteditable' : tagName === 'input' ? `input/${stringFromUnknown(attributes.type) || 'text'}` : tagName || role || 'element'
  return {
    focusable,
    kind,
    suggestion: focusable ? '可直接作为按键目标' : '建议拾取内部可聚焦元素，或先用点击/触发事件聚焦',
    tagName,
    role,
    text: result.text || '',
  }
}

function selectorResultRequiresCoordinateClick(result: ProtoRpaElementSelectorResult | null | undefined): boolean {
  if (!result) return false
  const action = recordFromUnknown(result.selectorAction)
  return configToBool(action.requiresCoordinateClick)
    || configToBool(action.dynamicHost)
    || stringFromUnknown(action.actionHint).toLowerCase() === 'coordinate-click'
    || stringFromUnknown(action.targetKind).toLowerCase().startsWith('cloudflare-turnstile')
}

function selectorTurnstileStableSelector(result: ProtoRpaElementSelectorResult | null | undefined): string {
  if (!result) return ''
  const action = recordFromUnknown(result.selectorAction)
  const targetKind = stringFromUnknown(action.targetKind).toLowerCase()
  const signal = [
    targetKind,
    stringFromUnknown(action.locatorStrategy),
    stringFromUnknown(action.hostSelector),
    stringFromUnknown(action.recommendedSelector),
    stringFromUnknown(result.cssSelector),
    stringFromUnknown(result.frameUrl),
  ].join(' ').toLowerCase()
  if (!targetKind.startsWith('cloudflare-turnstile') && !configToBool(action.dynamicHost) && !signal.includes('turnstile') && !signal.includes('challenges.cloudflare.com') && !signal.includes('cf-chl-widget')) return ''
  const hostSelector = stringFromUnknown(action.hostSelector)
  if (hostSelector && /cf-turnstile-response|data-sitekey|turnstile/i.test(hostSelector) && !/cf-chl-widget-[a-z0-9_-]+/i.test(hostSelector)) return hostSelector
  const recommended = stringFromUnknown(action.recommendedSelector)
  if (recommended && /cf-turnstile-response|data-sitekey|turnstile/i.test(recommended) && !/cf-chl-widget-[a-z0-9_-]+/i.test(recommended)) return recommended
  return 'div:has(> input[name="cf-turnstile-response"])'
}

function selectorResultLooksClickable(result: ProtoRpaElementSelectorResult): boolean {
  const tagName = stringFromUnknown(result.tagName).toLowerCase()
  const attributes = recordFromUnknown(result.attributes)
  const role = stringFromUnknown(attributes.role).toLowerCase()
  if (['a', 'button', 'summary', 'option', 'select'].includes(tagName)) return true
  if (tagName === 'input' && ['button', 'submit', 'radio', 'checkbox'].includes(stringFromUnknown(attributes.type).toLowerCase())) return true
  if (role === 'button' || role === 'link' || role === 'menuitem' || role === 'tab') return true
  if (stringFromUnknown(attributes.href) || stringFromUnknown(attributes.onclick) || stringFromUnknown(attributes['data-click']) || stringFromUnknown(attributes['data-href'])) return true
  return Boolean(selectorRecommendedClickableCandidate(result))
}

function selectorClickableCandidates(result: ProtoRpaElementSelectorResult | null | undefined): WorkflowNodeConfig[] {
  if (!result) return []
  const clickable = recordFromUnknown(result.listData?.clickable)
  return arrayFromUnknown(clickable.candidates)
    .map(item => recordFromUnknown(item))
    .filter(item => stringFromUnknown(item.selector))
}

function selectorRecommendedClickableCandidate(result: ProtoRpaElementSelectorResult | null | undefined): WorkflowNodeConfig | null {
  if (!result) return null
  const clickable = recordFromUnknown(result.listData?.clickable)
  const recommended = recordFromUnknown(clickable.recommended)
  if (stringFromUnknown(recommended.selector)) return recommended
  return selectorClickableCandidates(result)[0] || null
}

export {
  combineParentChildCssSelector,
  selectorAbsoluteUrl,
  selectorBackgroundImageUrl,
  selectorClickableCandidates,
  selectorEcommerceDetailLinkSelector,
  selectorFrameCandidates,
  selectorLinkCandidates,
  selectorLinkDomainRelationText,
  selectorLinkUrlDiagnostic,
  selectorPressKeyPreview,
  selectorRecommendedClickableCandidate,
  selectorResourceCandidates,
  selectorResourceUrlFromAttributes,
  selectorResultLooksClickable,
  selectorResultRequiresCoordinateClick,
  selectorSiteKey,
  selectorTriggerDefaultParams,
  selectorTriggerEventNameOptions,
  selectorTriggerEventRecommendation,
  selectorTriggerEventTypeForName,
  selectorTurnstileStableSelector,
  selectorUploadCandidates,
  selectorUploadLooksHidden,
}

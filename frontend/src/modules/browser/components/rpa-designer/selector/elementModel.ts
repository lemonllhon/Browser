import type { ProtoRpaElementSelectorResult } from '../../../../../shared/backend/client'
import { selectorFormControlTypeFromConfig } from '../editor/fieldModel'
import {
  arrayFromUnknown,
  configToBool,
  numberFromUnknown,
  recordFromUnknown,
  stringFromUnknown,
} from '../model/configValue'
import { normalizeSelectorListId } from './listCaptureModel'
import type { SelectorFormControlType, SelectorScrollTargetMode } from './types'

function selectorFormMetadata(result: ProtoRpaElementSelectorResult | null): Record<string, unknown> {
  if (!result) return {}
  return recordFromUnknown(recordFromUnknown(result.listData).form)
}

function selectorFormControls(result: ProtoRpaElementSelectorResult | null): unknown[] {
  if (!result) return []
  return arrayFromUnknown(recordFromUnknown(result.listData).formControls)
}

function selectorFormControlKey(control: unknown, index: number): string {
  const record = recordFromUnknown(control)
  return `${stringFromUnknown(record.selector) || stringFromUnknown(record.xpath) || stringFromUnknown(record.relativeSelector)}:${index}`
}

function selectorFormMetaText(meta: Record<string, unknown>, key: string): string {
  return stringFromUnknown(meta[key])
}

function selectorFormControlType(result: ProtoRpaElementSelectorResult | null, fallback: SelectorFormControlType = 'text-field'): SelectorFormControlType {
  const meta = result ? selectorFormMetadata(result) : {}
  const suggested = selectorFormControlTypeFromConfig(meta.suggestedType)
  if (suggested !== 'text-field') return suggested
  const tagName = (selectorFormMetaText(meta, 'tagName') || stringFromUnknown(result?.tagName)).toLowerCase()
  const inputType = selectorFormMetaText(meta, 'inputType').toLowerCase()
  const role = selectorFormMetaText(meta, 'role').toLowerCase()
  if (tagName === 'select' || role === 'combobox') return 'select'
  if (inputType === 'checkbox' || role === 'checkbox' || role === 'switch' || role === 'menuitemcheckbox') return 'checkbox'
  if (inputType === 'radio' || role === 'radio' || role === 'menuitemradio') return 'radio'
  if (tagName === 'textarea' || tagName === 'input' || configToBool(meta.contentEditable)) return 'text-field'
  return fallback
}

function selectorFormIsControl(meta: Record<string, unknown>, result: ProtoRpaElementSelectorResult | null): boolean {
  if (configToBool(meta.isFormControl)) return true
  const tagName = (selectorFormMetaText(meta, 'tagName') || stringFromUnknown(result?.tagName)).toLowerCase()
  return ['input', 'select', 'textarea', 'button'].includes(tagName) || configToBool(meta.contentEditable)
}

function selectorFormIsEditable(meta: Record<string, unknown>): boolean {
  if (Object.keys(meta).length === 0) return true
  return !configToBool(meta.disabled) && !configToBool(meta.readOnly)
}

function selectorFormChecked(meta: Record<string, unknown>): boolean {
  return configToBool(meta.checked)
}

function selectorFormCurrentValue(meta: Record<string, unknown>, result: ProtoRpaElementSelectorResult | null): unknown {
  if (Object.prototype.hasOwnProperty.call(meta, 'currentValue')) return meta.currentValue
  if (Object.prototype.hasOwnProperty.call(meta, 'checked')) return configToBool(meta.checked)
  return result?.text || ''
}

function selectorFormSuggestedValue(meta: Record<string, unknown>): string {
  const current = selectorFormCurrentValue(meta, null)
  return typeof current === 'boolean' ? '' : stringFromUnknown(current)
}

function selectorFormDefaultDataColumn(result: ProtoRpaElementSelectorResult): string {
  const meta = selectorFormMetadata(result)
  return normalizeSelectorListId(selectorFormMetaText(meta, 'name') || selectorFormMetaText(meta, 'placeholder') || selectorFormMetaText(meta, 'labelText') || 'formValue') || 'formValue'
}

function selectorFormOptions(meta: Record<string, unknown>): Array<{ index: number; value: string; text: string; selected: boolean; disabled: boolean }> {
  return arrayFromUnknown(meta.options).map((item, index) => {
    const record = recordFromUnknown(item)
    return {
      index: numberFromUnknown(record.index, index + 1),
      value: stringFromUnknown(record.value),
      text: stringFromUnknown(record.text),
      selected: configToBool(record.selected),
      disabled: configToBool(record.disabled),
    }
  })
}

function selectorFormStatusText(meta: Record<string, unknown>, result: ProtoRpaElementSelectorResult | null): string {
  if (!result) return '请先在实例页面拾取一个表单控件；也可以回填最近一次拾取结果。'
  if (!selectorFormIsControl(meta, result)) return '当前元素不一定是表单控件；如果页面使用自定义组件，可以先回填 selector，再用触发器事件或点击元素配合。'
  const tagName = selectorFormMetaText(meta, 'tagName') || stringFromUnknown(result.tagName)
  const type = selectorFormMetaText(meta, 'inputType') || selectorFormControlType(result)
  const state = selectorFormIsEditable(meta) ? '可编辑' : '禁用或只读'
  return `已识别 ${tagName}${type ? ` / ${type}` : ''}，当前状态：${state}。`
}

function selectorScrollMetadata(result: ProtoRpaElementSelectorResult | null): Record<string, unknown> {
  if (!result) return {}
  return recordFromUnknown(recordFromUnknown(result.listData).scroll)
}

function selectorScrollTargetModeFromConfig(value: unknown): SelectorScrollTargetMode {
  const text = stringFromUnknown(value).trim()
  if (text === 'picked' || text === 'nearest-parent' || text === 'page') return text
  if (text === 'element') return 'picked'
  return 'page'
}

function selectorScrollSelectedInfo(meta: Record<string, unknown>): Record<string, unknown> {
  return recordFromUnknown(meta.selected)
}

function selectorScrollNearestScrollableFromMeta(meta: Record<string, unknown>): Record<string, unknown> {
  return recordFromUnknown(meta.nearestScrollable)
}

function selectorScrollNearestScrollable(result: ProtoRpaElementSelectorResult): Record<string, unknown> {
  return selectorScrollNearestScrollableFromMeta(selectorScrollMetadata(result))
}

function selectorScrollPageInfo(meta: Record<string, unknown>): Record<string, unknown> {
  return recordFromUnknown(meta.page)
}

function selectorScrollRecommendedTarget(meta: Record<string, unknown>): SelectorScrollTargetMode {
  const recommended = selectorScrollTargetModeFromConfig(meta.recommendedTarget)
  if (recommended !== 'page') return recommended
  const selected = selectorScrollSelectedInfo(meta)
  const nearest = selectorScrollNearestScrollableFromMeta(meta)
  const page = selectorScrollPageInfo(meta)
  if (configToBool(selected.canScroll)) return 'picked'
  if (stringFromUnknown(nearest.selector) && configToBool(nearest.canScroll)) return 'nearest-parent'
  if (configToBool(page.canScroll)) return 'page'
  return 'page'
}

function selectorScrollTargetLabel(mode: SelectorScrollTargetMode): string {
  if (mode === 'picked') return '当前拾取元素'
  if (mode === 'nearest-parent') return '最近可滚动父级'
  return '整个页面'
}

function selectorScrollHintText(mode: SelectorScrollTargetMode, meta: Record<string, unknown>): string {
  if (mode === 'page') {
    const page = selectorScrollPageInfo(meta)
    return configToBool(page.canScroll)
      ? '将按页面窗口执行滚动，不需要 selector。适合淘宝、搜索页等整页懒加载。'
      : '当前页面预览没有明显滚动空间；仍可回填页面滚动，运行时以实际页面高度为准。'
  }
  if (mode === 'nearest-parent') {
    const nearest = selectorScrollNearestScrollableFromMeta(meta)
    const selector = stringFromUnknown(nearest.selector)
    return selector
      ? `将使用最近可滚动父级：${selector}。适合表格、弹层、内嵌列表容器。`
      : '未识别到可滚动父级；请改用当前拾取元素或整个页面。'
  }
  const selected = selectorScrollSelectedInfo(meta)
  return configToBool(selected.canScroll)
    ? '将直接滚动当前拾取元素。适合拾取到真正带滚动条的容器。'
    : '当前拾取元素本身不明显可滚；如果它只是列表项或内部文字，建议使用“最近可滚动父级”。'
}

export {
  selectorFormChecked,
  selectorFormControlKey,
  selectorFormControls,
  selectorFormControlType,
  selectorFormCurrentValue,
  selectorFormDefaultDataColumn,
  selectorFormIsControl,
  selectorFormIsEditable,
  selectorFormMetadata,
  selectorFormMetaText,
  selectorFormOptions,
  selectorFormStatusText,
  selectorFormSuggestedValue,
  selectorScrollHintText,
  selectorScrollMetadata,
  selectorScrollNearestScrollable,
  selectorScrollNearestScrollableFromMeta,
  selectorScrollPageInfo,
  selectorScrollRecommendedTarget,
  selectorScrollSelectedInfo,
  selectorScrollTargetLabel,
  selectorScrollTargetModeFromConfig,
}

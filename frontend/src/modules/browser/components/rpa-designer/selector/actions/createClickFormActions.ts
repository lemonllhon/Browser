import type { ProtoRpaElementSelectorResult } from '../../../../../../shared/backend/client'
import { toast } from '../../../../../../shared/components'
import {
  defaultFormField,
  defaultMultiClickStep,
  normalizeFormSelectOptionBy,
  selectorCandidateKind,
  selectorFormControlTypeFromConfig,
} from '../../editor/fieldModel'
import {
  configArray,
  configToBool,
  configToText,
  isPlainObject,
  numberFromUnknown,
  recordFromUnknown,
  stringFromUnknown,
} from '../../model/configValue'
import { makeShortID } from '../../model/ids'
import type { WorkflowNode, WorkflowNodeConfig } from '../../model/types'
import {
  normalizeSelectorElementValues,
  selectorElementAttributeName,
} from '../attributeModel'
import {
  selectorFormControlType,
} from '../elementModel'
import {
  selectorApplyConfigPatch,
  safeSelectorActionSnapshot,
  safeSelectorPathSnapshot,
} from '../provenanceModel'
import {
  selectorLinkCandidates,
  selectorRecommendedClickableCandidate,
  selectorResultLooksClickable,
  selectorResultRequiresCoordinateClick,
  selectorTurnstileStableSelector,
} from '../targetModel'
import type { SelectorValueKind, SelectorWriteTarget } from '../types'
import type { SelectorActionContext } from './types'
import { selectorConfigPath } from '../../../../rpa/selectorAssignments'

function createClickFormActions({
  selectedNode,
  selectedNodeLabel,
  onDefinitionChange,
  onSelectorStateChange,
  readLatestSelectorResult,
  applyUserPickPatch,
}: SelectorActionContext) {
function clickCollectBasePatch(node: WorkflowNode): WorkflowNodeConfig {
    const waitSelectorTimeout = numberFromUnknown(node.config.waitSelectorTimeout, 15000)
    return {
      clickMode: 'collect-targets',
      poolId: stringFromUnknown(node.config.poolId) || 'clickTargets',
      waitForSelector: true,
      waitSelectorTimeout: waitSelectorTimeout > 0 ? waitSelectorTimeout : 15000,
      recoverTargetsFromContext: true,
      emptyTargetStrategy: 'continue',
    }
  }

async function applyClickSelectorPatch(target: SelectorWriteTarget, kind: SelectorValueKind, selectorValue: string, sourceResult: ProtoRpaElementSelectorResult, successMessage: string) {
    if (!selectedNode || selectedNode.type !== 'event-click') {
      toast.warning('请先选择一个「点击元素」节点')
      return
    }
    if (!selectorValue.trim()) {
      toast.warning('当前拾取结果没有可回填的选择器')
      return
    }
    const applied = await applyUserPickPatch({
      result: sourceResult,
      configPath: selectorConfigPath(target.key, target.keyPath),
      kind,
      selector: selectorValue,
      configPatch: selectorApplyConfigPatch(selectedNode, target, kind, selectorValue, sourceResult, null),
    })
    if (applied) toast.success(successMessage)
  }

async function applyClickSingleToNode() {
    if (!selectedNode || selectedNode.type !== 'event-click') {
      toast.warning('请先选择点击元素节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先完成一次元素拾取，再回填到点击元素')
    if (!currentResult) {
      return
    }
    const coordinateClick = selectorResultRequiresCoordinateClick(currentResult)
    const turnstileSelector = coordinateClick ? selectorTurnstileStableSelector(currentResult) : ''
    const proxyCandidate = coordinateClick ? null : selectorRecommendedClickableCandidate(currentResult)
    const proxySelector = stringFromUnknown(proxyCandidate?.selector)
    const selectorValue = turnstileSelector || proxySelector || currentResult.cssSelector || currentResult.xpath
    const kind: SelectorValueKind = turnstileSelector || proxySelector ? 'cssSelector' : (currentResult.cssSelector ? 'cssSelector' : 'xpath')
    const currentClickMode = configToText(selectedNode.config.clickMode || 'single').toLowerCase()
    await applyClickSelectorPatch(
      {
        key: 'selector',
        label: currentClickMode === 'long-press' ? '持续按压目标选择器' : '单个点击选择器',
        findByKey: 'findBy',
        patch: { clickMode: currentClickMode === 'long-press' ? 'long-press' : 'single', waitForSelector: true },
      },
      kind,
      selectorValue,
      currentResult,
      currentClickMode === 'long-press'
        ? '已写入持续按压目标，保留持续按压模式'
        : turnstileSelector ? '已回填 Cloudflare 验证组件；运行时会重新定位当前验证框和点击位置'
        : proxySelector && numberFromUnknown(proxyCandidate?.distance, 0) > 0 ? '已识别父级点击代理，并写入单个点击选择器' : '已写入点击元素的单个点击选择器',
    )
  }

function applyClickListItemToNode(selectorValue: string, kind: SelectorValueKind, sourceResult: ProtoRpaElementSelectorResult, successMessage = '已写入点击元素的列表项选择器') {
    if (!selectedNode || selectedNode.type !== 'event-click') return
    void applyClickSelectorPatch(
      { key: 'itemSelector', label: '列表项选择器', findByKey: 'itemFindBy', patch: clickCollectBasePatch(selectedNode) },
      kind,
      selectorValue,
      sourceResult,
      successMessage,
    )
  }

async function applyPickedAsClickListItem() {
    const currentResult = await readLatestSelectorResult('请先拾取一个列表项')
    if (!currentResult) {
      return
    }
    const selectorValue = stringFromUnknown(currentResult.listData?.itemSelector) || currentResult.cssSelector || currentResult.xpath
    const kind: SelectorValueKind = selectorValue === currentResult.xpath ? 'xpath' : 'cssSelector'
    applyClickListItemToNode(selectorValue, kind, currentResult)
  }

function applyClickTargetToNode(sourceResult: ProtoRpaElementSelectorResult, successMessage = '已写入点击元素的列表点击目标选择器') {
    if (!selectedNode || selectedNode.type !== 'event-click') return
    const relativeSelector = stringFromUnknown(sourceResult.listData?.relativeSelector)
    const ecommerceCandidate = selectorLinkCandidates(sourceResult).find(candidate => candidate.source === 'ecommerce')
    const coordinateClick = selectorResultRequiresCoordinateClick(sourceResult)
    const proxyCandidate = coordinateClick ? null : selectorRecommendedClickableCandidate(sourceResult)
    const proxySelector = stringFromUnknown(proxyCandidate?.selector)
    const targetSelector = relativeSelector || ecommerceCandidate?.selector || proxySelector || sourceResult.cssSelector || sourceResult.xpath
    const kind: SelectorValueKind = relativeSelector || ecommerceCandidate || proxySelector ? 'cssSelector' : (targetSelector === sourceResult.xpath ? 'xpath' : 'cssSelector')
    const looksClickable = selectorResultLooksClickable(sourceResult) || Boolean(proxySelector) || coordinateClick
    void applyClickSelectorPatch(
      { key: 'targetSelector', label: '列表点击目标选择器', findByKey: 'targetFindBy', patch: clickCollectBasePatch(selectedNode) },
      kind,
      targetSelector,
      sourceResult,
      coordinateClick ? '已写入坐标点击目标，运行时使用浏览器鼠标事件' : ecommerceCandidate && !relativeSelector ? '已识别电商详情链接，并写入可复用的点击目标选择器' : proxySelector && numberFromUnknown(proxyCandidate?.distance, 0) > 0 ? '已识别父级点击代理，并写入列表点击目标选择器' : successMessage,
    )
    if (!looksClickable) toast.warning('当前元素不像标准链接或按钮；已写入选择器，运行前建议确认它可点击。')
  }

async function applyPickedAsClickTarget() {
    const currentResult = await readLatestSelectorResult('请先在列表项内拾取一个可点击元素')
    if (!currentResult) {
      return
    }
    applyClickTargetToNode(currentResult)
  }

function updateMultiClickSteps(steps: WorkflowNodeConfig[]) {
    if (!selectedNode || selectedNode.type !== 'event-click') return
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.map(node => node.id === selectedNode.id ? {
        ...node,
        config: { ...node.config, clickMode: 'multi-clicks', multiClicks: steps },
      } : node),
    }))
  }

async function applyPickedAsMultiClick(overrideSelector = '', overrideKind?: SelectorValueKind) {
    if (!selectedNode || selectedNode.type !== 'event-click') {
      toast.warning('请先选择多元素点击节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先使用“开始拾取”选择一个点击元素')
    if (!currentResult) return
    const coordinateClick = selectorResultRequiresCoordinateClick(currentResult)
    const turnstileSelector = coordinateClick ? selectorTurnstileStableSelector(currentResult) : ''
    const proxyCandidate = coordinateClick ? null : selectorRecommendedClickableCandidate(currentResult)
    const proxySelector = stringFromUnknown(proxyCandidate?.selector)
    const selectorValue = overrideSelector || turnstileSelector || proxySelector || currentResult.cssSelector || currentResult.xpath
    if (!selectorValue) {
      toast.warning('当前拾取结果没有可回填的选择器')
      return
    }
    const kind = overrideKind || (turnstileSelector || proxySelector ? 'cssSelector' : (currentResult.cssSelector ? 'cssSelector' : 'xpath'))
    const existing = configArray<unknown>(selectedNode.config.multiClicks).map(item => isPlainObject(item) ? { ...defaultMultiClickStep, ...item } : { ...defaultMultiClickStep })
    const stepIndex = existing.length + 1
    const nextSteps = [...existing, {
      ...defaultMultiClickStep,
      id: makeShortID('multi-click'),
      label: `点击步骤 ${stepIndex}`,
      selector: selectorValue,
      findBy: kind,
      selectorAction: coordinateClick ? safeSelectorActionSnapshot(currentResult.selectorAction) : undefined,
    }]
    const applied = await applyUserPickPatch({
      result: currentResult,
      configPath: `/config/multiClicks/${existing.length}/selector`,
      kind,
      selector: selectorValue,
      configPatch: { clickMode: 'multi-clicks', multiClicks: nextSteps },
    })
    if (applied) toast.success(`已添加多元素点击步骤 ${stepIndex}，可继续“开始拾取”添加下一个元素`)
  }

async function applyAttributeValueToNode(elementValues: string[]) {
    if (!selectedNode || selectedNode.type !== 'attribute-value') {
      toast.warning('请先选择一个「属性值」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先拾取一个元素，再回填到属性值节点')
    if (!currentResult) return
    const selectorValue = currentResult.cssSelector || currentResult.xpath
    if (!selectorValue) {
      toast.warning('当前拾取结果没有可回填的选择器')
      return
    }
    const normalizedValues = normalizeSelectorElementValues(
      elementValues,
      currentResult.attributes || {},
      stringFromUnknown(selectedNode.config.attributeName || selectedNode.config.elementValue),
    )
    if (normalizedValues.length === 0) {
      toast.warning('请选择至少一个属性内容，例如 href、text 或完整元素对象')
      return
    }
    const primaryValue = normalizedValues[0] || 'text'
    const kind: SelectorValueKind = currentResult.cssSelector ? 'cssSelector' : 'xpath'
    const attributeName = selectorElementAttributeName(primaryValue) || primaryValue
    const applied = await applyUserPickPatch({
      result: currentResult,
      configPath: '/config/selector',
      kind,
      selector: selectorValue,
      configPatch: {
        action: 'get', selector: selectorValue, findBy: kind, waitForSelector: true,
        attributeName, elementValue: primaryValue, elementValues: normalizedValues,
        elementMultiple: normalizedValues.length > 1,
      },
    })
    if (applied) toast.success(`已回填 ${normalizedValues.length} 个属性内容到「${selectedNodeLabel || selectedNode.label || selectedNode.type}」`)
  }

function formFieldListFromNode(node: WorkflowNode): WorkflowNodeConfig[] {
    const explicit = configArray<unknown>(node.config.formFields)
    if (explicit.length > 0) {
      return explicit.map(item => isPlainObject(item) ? { ...defaultFormField, ...item } : { ...defaultFormField })
    }
    if (!stringFromUnknown(node.config.selector).trim()) return []
    return [{
      ...defaultFormField,
      selector: stringFromUnknown(node.config.selector),
      findBy: selectorCandidateKind(stringFromUnknown(node.config.findBy) || 'cssSelector'),
      type: selectorFormControlTypeFromConfig(node.config.type),
      valueSource: stringFromUnknown(node.config.valueSource) || 'text',
      value: stringFromUnknown(node.config.value),
      valueVariableName: stringFromUnknown(node.config.valueVariableName),
      emailSessionKey: stringFromUnknown(node.config.emailSessionKey),
      smsSessionKey: stringFromUnknown(node.config.smsSessionKey),
      groupName: stringFromUnknown(node.config.groupName),
      selected: node.config.selected === undefined ? true : configToBool(node.config.selected),
      clearValue: node.config.clearValue === undefined ? true : configToBool(node.config.clearValue),
      splitValueAcrossElements: configToBool(node.config.splitValueAcrossElements),
      selectOptionBy: normalizeFormSelectOptionBy(node.config.selectOptionBy),
      optionPosition: stringFromUnknown(node.config.optionPosition) || '1',
      variableName: stringFromUnknown(node.config.variableName),
    }]
  }

function formFieldFromDetectedControl(control: Record<string, unknown>, index: number): WorkflowNodeConfig | null {
    const selector = stringFromUnknown(control.selector).trim()
    if (!selector) return null
    const type = selectorFormControlTypeFromConfig(control.suggestedType || control.controlType || control.type)
    return {
      ...defaultFormField,
      id: stringFromUnknown(control.id) || makeShortID('form-field'),
      label: `${type === 'select' ? '下拉框' : type === 'checkbox' ? '复选框' : type === 'radio' ? '单选框' : '输入框'} ${index + 1}`,
      selector,
      findBy: selectorCandidateKind(stringFromUnknown(control.findBy) || 'cssSelector'),
      type,
      groupName: stringFromUnknown(control.name),
      value: '',
      selected: true,
      optionPosition: '1',
    }
  }

async function applyFormsControlListToNode(controls: unknown[], sourceResult: ProtoRpaElementSelectorResult) {
    if (!selectedNode || selectedNode.type !== 'forms') return
    const detected = controls.map((item, index) => formFieldFromDetectedControl(recordFromUnknown(item), index)).filter((item): item is WorkflowNodeConfig => Boolean(item))
    if (detected.length === 0) {
      toast.warning('没有识别到可配置的表单控件，请在表单容器或控件集合上重新列表拾取')
      return
    }
    const rootSelector = stringFromUnknown(sourceResult.listData?.rootSelector) || sourceResult.cssSelector || sourceResult.xpath
    if (!rootSelector) {
      toast.warning('当前表单列表没有可回填的根选择器，请重新拾取')
      return
    }
    const existing = new Map(formFieldListFromNode(selectedNode).map(field => [stringFromUnknown(field.selector), field]))
    const formFields = detected.map(field => ({ ...field, ...(existing.get(stringFromUnknown(field.selector)) || {}), selector: field.selector }))
    const kind: SelectorValueKind = rootSelector === sourceResult.xpath ? 'xpath' : 'cssSelector'
    const applied = await applyUserPickPatch({
      result: sourceResult,
      configPath: '/config/formPickerRoot/selector',
      kind,
      selector: rootSelector,
      configPatch: { formFields },
    })
    if (!applied) return
    onSelectorStateChange({ result: sourceResult, formControls: controls })
    toast.success(`已回填 ${formFields.length} 个表单控件`)
  }

async function applyFormsToNode(formPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'forms') {
      toast.warning('请先选择一个「表单」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先拾取一个表单控件，再回填到表单节点')
    if (!currentResult) return
    if (stringFromUnknown(currentResult.listData?.mode) === 'form-controls') {
      toast.info('当前是表单列表拾取结果，请在“已识别表单控件”列表中选择控件后点击“回填选中控件”；单个控件请重新点击“开始拾取”')
      return
    }
    const selectorValue = currentResult.cssSelector || currentResult.xpath
    if (!selectorValue) {
      toast.warning('当前拾取结果没有可回填的选择器')
      return
    }
    const kind: SelectorValueKind = currentResult.cssSelector ? 'cssSelector' : 'xpath'
    const inferredType = selectorFormControlType(currentResult, selectorFormControlTypeFromConfig(selectedNode.config.type))
    const action = stringFromUnknown(formPatch.formAction) === 'get' ? 'get' : 'set'
    const normalizedSelectBy = normalizeFormSelectOptionBy(formPatch.selectOptionBy ?? selectedNode.config.selectOptionBy)
    const dataColumn = stringFromUnknown(selectedNode.config.dataColumn) || 'formValue'
    const fieldType = selectorFormControlTypeFromConfig(formPatch.type) || inferredType
    const nextField: WorkflowNodeConfig = {
      ...defaultFormField,
      ...formPatch,
      id: makeShortID('form-field'),
      label: fieldType === 'select' ? '下拉框' : fieldType === 'checkbox' ? '复选框' : fieldType === 'radio' ? '单选框' : '输入框',
      selector: selectorValue,
      findBy: kind,
      type: fieldType,
      getValue: action === 'get',
      waitForSelector: true,
      waitSelectorTimeout: numberFromUnknown(selectedNode.config.waitSelectorTimeout, 5000) || 5000,
    }
    delete nextField.formAction
    if (action === 'get') {
      nextField.saveData = true
      nextField.dataColumn = dataColumn
    } else {
      nextField.selectOptionBy = normalizedSelectBy
      if (selectorFormControlTypeFromConfig(nextField.type) !== 'select') {
        nextField.optionPosition = selectedNode.config.optionPosition || '1'
      }
    }
    if ((currentResult.framePath || []).length > 0) nextField.framePath = safeSelectorPathSnapshot(currentResult.framePath)
    if ((currentResult.shadowPath || []).length > 0) nextField.shadowPath = safeSelectorPathSnapshot(currentResult.shadowPath)
    const safeAction = safeSelectorActionSnapshot(currentResult.selectorAction)
    if (Object.keys(safeAction).length > 0) nextField.selectorAction = safeAction
    const current = formFieldListFromNode(selectedNode).filter(field => stringFromUnknown(field.selector).trim())
    current.push(nextField)
    const applied = await applyUserPickPatch({
      result: currentResult,
      configPath: `/config/formFields/${current.length - 1}/selector`,
      kind,
      selector: selectorValue,
      configPatch: { formFields: current },
    })
    if (applied) toast.success(action === 'get' ? '已追加表单读取控件' : '已追加表单写入控件')
  }

  return {
    applyAttributeValueToNode,
    applyClickListItemToNode,
    applyClickSingleToNode,
    applyClickTargetToNode,
    applyFormsControlListToNode,
    applyFormsToNode,
    applyPickedAsClickListItem,
    applyPickedAsClickTarget,
    applyPickedAsMultiClick,
    updateMultiClickSteps,
  }
}

export { createClickFormActions }

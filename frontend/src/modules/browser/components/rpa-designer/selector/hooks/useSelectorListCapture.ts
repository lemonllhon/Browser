import { useState } from 'react'
import type {
  ProtoRpaDesignerSessionInfo,
  ProtoRpaElementSelectorResult,
} from '../../../../../../shared/backend/client'
import { toast } from '../../../../../../shared/components'
import { stringFromUnknown } from '../../model/configValue'
import { makeShortID } from '../../model/ids'
import type { WorkflowNode } from '../../model/types'
import type { SelectorUserPickPatch } from '../actions/types'
import {
  normalizeSelectorElementValues,
  selectorElementAttributeName,
  selectorElementValuePreviewMap,
} from '../attributeModel'
import {
  cloneSelectorListCaptureDraft,
  createSelectorListCaptureDraft,
  deriveRelativeSelector,
  nextSelectorListGroupName,
  normalizeSelectorListId,
  selectorListCaptureApplyConfigs,
  selectorListCaptureHasContent,
  selectorListFieldName,
  uniqueSelectorListFieldName,
  upsertSelectorListGroup,
} from '../listCaptureModel'
import type {
  ElementSelectorStatePatch,
  SelectorListCaptureDraft,
  SelectorListCaptureFieldDraft,
  SelectorListCaptureFieldSource,
  SelectorListCaptureSavedGroup,
  SelectorValueKind,
} from '../types'
import { selectorKindText } from '../viewModel'

type UseSelectorListCaptureParams = {
  selectedNode: WorkflowNode | null
  selectedNodeLabel: string
  selectorResult: ProtoRpaElementSelectorResult | null
  selectedNodeListSelector: { selector: string; kind: SelectorValueKind } | null
  listCapture: SelectorListCaptureDraft
  listCaptureHistory: SelectorListCaptureSavedGroup[]
  session: ProtoRpaDesignerSessionInfo | null
  onSelectorStateChange: (patch: ElementSelectorStatePatch) => void
  applyUserPickPatches: (patches: SelectorUserPickPatch[]) => Promise<boolean>
  handleStartSelector: (mode?: 'single' | 'list-root' | 'list-field', listRootDraft?: SelectorListCaptureDraft) => Promise<void>
  handleStopSelector: () => Promise<void>
}

function useSelectorListCapture({
  selectedNode,
  selectedNodeLabel,
  selectorResult,
  selectedNodeListSelector,
  listCapture,
  listCaptureHistory,
  session,
  onSelectorStateChange,
  applyUserPickPatches,
  handleStartSelector,
  handleStopSelector,
}: UseSelectorListCaptureParams) {
  const [nextListModalOpen, setNextListModalOpen] = useState(false)
  const [currentListGroupName, setCurrentListGroupName] = useState('')
  const [nextListGroupName, setNextListGroupName] = useState('')

function patchListCapture(patch: Partial<SelectorListCaptureDraft> | ((current: SelectorListCaptureDraft) => Partial<SelectorListCaptureDraft>)) {
    onSelectorStateChange(current => {
      const nextPatch = typeof patch === 'function' ? patch(current.listCapture) : patch
      return { listCapture: { ...current.listCapture, ...nextPatch } }
    })
  }

function saveDetectedListId() {
    const listId = normalizeSelectorListId(listCapture.listId)
    if (!listId) {
      toast.warning('请填写列表 ID，例如 items')
      return
    }
    patchListCapture({ listId, variableName: listCapture.variableName.trim() || listId, phase: 'fields' })
    toast.success(`列表「${listId}」已保存，请继续选择子字段`)
  }

function confirmDetectedListField(name: string, source: SelectorListCaptureFieldSource, elementValues: string[]) {
    const pending = listCapture.pendingField
    if (!pending) return
    const fieldName = uniqueSelectorListFieldName(
      normalizeSelectorListId(name) || selectorListFieldName(pending, listCapture.fields.length),
      listCapture.fields,
    )
    const selector = pending.cssSelector
    const detectedItemSelector = stringFromUnknown(pending.listData?.itemSelector)
    const itemSelector = listCapture.itemSelector.trim() || detectedItemSelector
    const relativeSelector = stringFromUnknown(pending.listData?.relativeSelector) || deriveRelativeSelector(itemSelector, selector)
    if (!relativeSelector) {
      toast.warning('没有识别到字段相对选择器，请重新选择字段')
      return
    }
    const normalizedSource: SelectorListCaptureFieldSource = source === 'element' ? 'attribute' : source
    const normalizedElementValues = normalizedSource === 'attribute'
      ? normalizeSelectorElementValues(elementValues, pending.attributes)
      : []
    if (normalizedSource === 'attribute' && normalizedElementValues.length === 0) {
      toast.warning('请选择至少一个属性内容，例如 href、text 或完整元素对象')
      return
    }
    const primaryElementValue = normalizedElementValues[0] || ''
    const field: SelectorListCaptureFieldDraft = {
      id: makeShortID('field'),
      name: fieldName,
      dataColumn: fieldName,
      selector,
      relativeSelector,
      findBy: 'cssSelector',
      source: normalizedSource,
      attributeName: selectorElementAttributeName(primaryElementValue),
      elementValue: primaryElementValue,
      elementValues: normalizedElementValues,
      elementMultiple: normalizedElementValues.length > 1,
      attributeChildSelector: '',
      attributePreview: selectorElementValuePreviewMap(pending),
      groundingResult: pending,
    }
    patchListCapture(current => ({
      itemSelector: current.itemSelector || itemSelector,
      fields: [...current.fields, field],
      pendingField: null,
      phase: 'fields',
    }))
    toast.success(`字段「${fieldName}」已加入列表采集`)
  }

function usePickedAsList(kind: SelectorValueKind = 'cssSelector') {
    const selector = selectorResult
      ? (kind === 'xpath'
          ? selectorResult.xpath
          : (stringFromUnknown(selectorResult.listData?.itemSelector) || selectorResult.cssSelector))
      : ''
    if (!selector) {
      if (selectedNodeListSelector?.selector) {
        patchListCapture({ itemSelector: selectedNodeListSelector.selector, itemFindBy: selectedNodeListSelector.kind })
        toast.success(`已使用当前「获取内容」节点的 ${selectorKindText(selectedNodeListSelector.kind)} 作为列表项选择器`)
        return
      }
      toast.warning('请先点击「列表拾取」选择一条列表项，或选择一个已填写 selector 的「获取内容」节点')
      return
    }
    patchListCapture({ itemSelector: selector, itemFindBy: kind, groundingResult: selectorResult })
    toast.success('已设置列表项选择器')
  }

function addPickedListField(kind: SelectorValueKind = 'cssSelector') {
    if (!selectorResult) {
      toast.warning('请先拾取列表里的字段元素')
      return
    }
    const selector = kind === 'xpath' ? selectorResult.xpath : selectorResult.cssSelector
    if (!selector) {
      toast.warning(kind === 'xpath' ? '当前结果没有 XPath' : '当前结果没有 CSS Selector')
      return
    }
    const fallbackName = uniqueSelectorListFieldName(selectorListFieldName(selectorResult, listCapture.fields.length), listCapture.fields)
    const field: SelectorListCaptureFieldDraft = {
      id: makeShortID('field'),
      name: fallbackName,
      dataColumn: fallbackName,
      selector,
      relativeSelector: deriveRelativeSelector(listCapture.itemSelector, selector),
      findBy: kind,
      source: 'text',
      attributeName: '',
      elementValue: '',
      elementValues: [],
      elementMultiple: false,
      attributeChildSelector: '',
      attributePreview: {},
      groundingResult: selectorResult,
    }
    patchListCapture(current => ({ fields: [...current.fields, field] }))
    toast.success(`已添加字段：${fallbackName}`)
  }

function updateListField(fieldId: string, patch: Partial<SelectorListCaptureFieldDraft>) {
    patchListCapture({ fields: listCapture.fields.map(field => field.id === fieldId ? { ...field, ...patch } : field) })
  }

function deleteListField(fieldId: string) {
    patchListCapture({ fields: listCapture.fields.filter(field => field.id !== fieldId) })
  }

function openNextListModal() {
    const currentName = listCapture.listId.trim() || listCapture.variableName.trim() || `列表${listCaptureHistory.length + 1}`
    setCurrentListGroupName(currentName)
    setNextListGroupName(nextSelectorListGroupName(listCaptureHistory, currentName))
    setNextListModalOpen(true)
  }

function saveCurrentListToHistory(name = listCapture.listId || listCapture.variableName || 'items') {
    if (!selectorListCaptureHasContent(listCapture)) {
      toast.warning('当前列表还没有列表项或字段，无法保存到列表拾取管理')
      return
    }
    const savedName = name.trim() || listCapture.listId || 'items'
    onSelectorStateChange(current => ({
      listCaptureHistory: upsertSelectorListGroup(current.listCaptureHistory, current.listCapture, savedName, selectedNode, selectedNodeLabel),
    }))
    toast.success(`已保存列表「${savedName}」`)
  }

async function confirmConfigureNextList() {
    const nextListId = normalizeSelectorListId(nextListGroupName) || nextSelectorListGroupName(listCaptureHistory, currentListGroupName)
    const nextDraft = createSelectorListCaptureDraft(nextListId)
    const currentName = currentListGroupName.trim() || listCapture.listId || 'items'
    onSelectorStateChange(current => ({
      listCapture: cloneSelectorListCaptureDraft(nextDraft),
      result: null,
      listCaptureHistory: selectorListCaptureHasContent(current.listCapture)
        ? upsertSelectorListGroup(current.listCaptureHistory, current.listCapture, currentName, selectedNode, selectedNodeLabel)
        : current.listCaptureHistory,
    }))
    setNextListModalOpen(false)
    await handleStartSelector('list-root', nextDraft)
  }

function loadSavedListGroup(groupId: string) {
    const group = listCaptureHistory.find(item => item.id === groupId)
    if (!group) return
    onSelectorStateChange({ listCapture: cloneSelectorListCaptureDraft(group.capture), result: null })
    toast.success(`已载入列表「${group.name}」，可以继续编辑或回填到当前节点`)
  }

function renameSavedListGroup(groupId: string, name: string) {
    onSelectorStateChange(current => ({
      listCaptureHistory: current.listCaptureHistory.map(item => {
        if (item.id !== groupId) return item
        const listId = normalizeSelectorListId(name) || item.capture.listId || 'items'
        return {
          ...item,
          name,
          capture: {
            ...cloneSelectorListCaptureDraft(item.capture),
            listId,
            variableName: item.capture.variableName || listId,
          },
          updatedAt: new Date().toISOString(),
        }
      }),
    }))
  }

function deleteSavedListGroup(groupId: string) {
    onSelectorStateChange(current => ({
      listCaptureHistory: current.listCaptureHistory.filter(item => item.id !== groupId),
    }))
    toast.success('已删除列表组')
  }

async function applyListCaptureToNode() {
    if (!selectedNode) {
      toast.warning('请先回到工作流画布，选择或新建一个「获取内容」节点后再回填列表采集')
      return
    }
    if (selectedNode.type !== 'get-text') {
      toast.warning(`当前选中的是「${selectedNodeLabel || selectedNode.label || selectedNode.type}」，列表采集只能回填到「获取内容」节点，请切换节点后再试`)
      return
    }
    const captureConfigs = selectorListCaptureApplyConfigs(
      listCaptureHistory,
      listCapture,
      selectedNodeListSelector?.selector || '',
      selectedNodeListSelector?.kind || listCapture.itemFindBy,
    )
    if (captureConfigs.length === 0) {
      toast.warning('请先完成至少一组列表拾取，并保存一个列表字段，例如标题、价格或链接')
      return
    }
    const primaryCapture = captureConfigs[0]
    const primaryVariableName = stringFromUnknown(primaryCapture.variableName) || stringFromUnknown(primaryCapture.listId) || 'items'
    const shouldSaveData = captureConfigs.some(config => {
      const outputMode = stringFromUnknown(config.outputMode) || 'table'
      return outputMode === 'table' || outputMode === 'both'
    })
    const shouldAssignVariable = captureConfigs.some(config => {
      const outputMode = stringFromUnknown(config.outputMode) || 'table'
      return outputMode === 'variable' || outputMode === 'both'
    })
    const configPatch = {
      multiple: true,
      saveData: shouldSaveData,
      assignVariable: shouldAssignVariable,
      variableName: primaryVariableName,
      dataColumn: '$assignColumns',
      listCaptures: captureConfigs,
    }
    const drafts = [...listCaptureHistory.map(group => group.capture), listCapture]
    const assignments: SelectorUserPickPatch[] = []
    captureConfigs.forEach((capture, captureIndex) => {
      const listID = stringFromUnknown(capture.listId)
      const draft = drafts.find(item => item.listId === listID)
      if (!draft?.groundingResult) return
      assignments.push({
        result: draft.groundingResult,
        configPath: `/config/listCaptures/${captureIndex}/itemSelector`,
        kind: draft.itemFindBy,
        selector: stringFromUnknown(capture.itemSelector),
        configPatch,
      })
      const captureFields = Array.isArray(capture.fields) ? capture.fields as Record<string, unknown>[] : []
      draft.fields.forEach((field, fieldIndex) => {
        if (!field.groundingResult) return
        const relativeSelector = stringFromUnknown(captureFields[fieldIndex]?.relativeSelector)
        const selector = relativeSelector || field.selector
        assignments.push({
          result: field.groundingResult,
          configPath: `/config/listCaptures/${captureIndex}/fields/${fieldIndex}/${relativeSelector ? 'relativeSelector' : 'selector'}`,
          kind: field.findBy,
          selector,
          configPatch,
        })
      })
    })
    const expectedAssignments = captureConfigs.reduce((count, capture) => count + 1 + (Array.isArray(capture.fields) ? capture.fields.length : 0), 0)
    if (assignments.length !== expectedAssignments) {
      toast.error('列表拾取结果缺少后端绑定令牌，请重新拾取列表和字段')
      return
    }
    if (!await applyUserPickPatches(assignments)) return
    toast.success(`已回填 ${captureConfigs.length} 组列表采集到获取内容节点`)
    if (session?.selectorActive) void handleStopSelector()
  }

  return {
    addPickedListField,
    applyListCaptureToNode,
    confirmConfigureNextList,
    confirmDetectedListField,
    currentListGroupName,
    deleteListField,
    deleteSavedListGroup,
    loadSavedListGroup,
    nextListGroupName,
    nextListModalOpen,
    openNextListModal,
    patchListCapture,
    renameSavedListGroup,
    saveCurrentListToHistory,
    saveDetectedListId,
    setCurrentListGroupName,
    setNextListGroupName,
    setNextListModalOpen,
    updateListField,
    usePickedAsList,
  }
}

export { useSelectorListCapture }

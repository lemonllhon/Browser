import type { ProtoRpaElementSelectorResult } from '../../../../../../shared/backend/client'
import { toast } from '../../../../../../shared/components'
import {
  configToBool,
  numberFromUnknown,
  stringFromUnknown,
} from '../../model/configValue'
import type { WorkflowNodeConfig } from '../../model/types'
import {
  mergeSelectorConditionIntoGroups,
  mergeSelectorConditionIntoPaths,
  selectorConditionRuleFromPick,
  selectorConditionGroupConfigPath,
  selectorConditionPathConfigPath,
  selectorElementExistsModeFromConfig,
  selectorElementExistsModeLabel,
  selectorJavascriptMergeCode,
  selectorJavascriptSnippetFromPick,
  selectorJavascriptSnippetKindFromConfig,
} from '../conditionModel'
import {
  selectorScrollNearestScrollable,
  selectorScrollTargetModeFromConfig,
} from '../elementModel'
import {
  safeSelectorActionSnapshot,
  safeSelectorPathSnapshot,
} from '../provenanceModel'
import type { SelectorValueKind } from '../types'
import type { SelectorActionContext } from './types'

function createControlFlowActions({
  selectedNode,
  onDefinitionChange,
  readLatestSelectorResult,
  applyUserPickPatch,
}: SelectorActionContext) {
async function applyElementScrollToNode(scrollPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'element-scroll') {
      toast.warning('请先选择一个「滚动元素」节点')
      return
    }
    const targetMode = selectorScrollTargetModeFromConfig(scrollPatch.scrollSelectorMode)
    let currentResult: ProtoRpaElementSelectorResult | null = null
    let selectorValue = ''
    let findBy: SelectorValueKind = 'cssSelector'
    if (targetMode !== 'page') {
      currentResult = await readLatestSelectorResult('请先拾取一个滚动容器或其内部元素，再回填到滚动元素节点')
      if (!currentResult) return
      if (targetMode === 'nearest-parent') {
        const nearest = selectorScrollNearestScrollable(currentResult)
        selectorValue = stringFromUnknown(nearest.selector)
        findBy = 'cssSelector'
        if (!selectorValue) {
          toast.warning('没有识别到最近可滚动父级，请改用“当前拾取元素”或“整个页面”')
          return
        }
      } else {
        selectorValue = currentResult.cssSelector || currentResult.xpath
        findBy = currentResult.cssSelector ? 'cssSelector' : 'xpath'
      }
      if (!selectorValue) {
        toast.warning('当前拾取结果没有可回填的选择器')
        return
      }
    }

    const nextPatch: WorkflowNodeConfig = {
      scrollTarget: targetMode === 'page' ? 'page' : 'element',
      scrollStrategy: stringFromUnknown(scrollPatch.scrollStrategy) || 'single',
      continuousScroll: stringFromUnknown(scrollPatch.scrollStrategy) === 'continuous',
      selector: targetMode === 'page' ? '' : selectorValue,
      findBy,
      waitForSelector: targetMode !== 'page',
      waitSelectorTimeout: numberFromUnknown(selectedNode.config.waitSelectorTimeout, 5000) || 5000,
      scrollIntoView: targetMode !== 'page' ? configToBool(scrollPatch.scrollIntoView) : false,
      scrollX: numberFromUnknown(scrollPatch.scrollX, numberFromUnknown(selectedNode.config.scrollX, 0)),
      scrollY: numberFromUnknown(scrollPatch.scrollY, numberFromUnknown(selectedNode.config.scrollY, 800)),
      scrollWait: numberFromUnknown(scrollPatch.scrollWait, numberFromUnknown(selectedNode.config.scrollWait, 500)),
      maxIdleScrolls: numberFromUnknown(scrollPatch.maxIdleScrolls, numberFromUnknown(selectedNode.config.maxIdleScrolls, 2)),
      maxScrollSteps: numberFromUnknown(scrollPatch.maxScrollSteps, numberFromUnknown(selectedNode.config.maxScrollSteps, 1000)),
      scrollSelectorMode: targetMode,
    }
    if (currentResult) {
      if ((currentResult.framePath || []).length > 0) nextPatch.framePath = safeSelectorPathSnapshot(currentResult.framePath)
      if ((currentResult.shadowPath || []).length > 0) nextPatch.shadowPath = safeSelectorPathSnapshot(currentResult.shadowPath)
      const safeAction = safeSelectorActionSnapshot(currentResult.selectorAction)
      if (Object.keys(safeAction).length > 0) nextPatch.selectorAction = safeAction
    }

    if (!currentResult) {
      onDefinitionChange(current => ({
        ...current,
        nodes: current.nodes.map(node => node.id === selectedNode.id ? { ...node, config: { ...node.config, ...nextPatch } } : node),
      }))
      toast.success('已配置为整个页面滚动')
      return
    }
    const applied = await applyUserPickPatch({ result: currentResult, configPath: '/config/selector', kind: findBy, selector: selectorValue, configPatch: nextPatch })
    if (applied) toast.success(targetMode === 'nearest-parent' ? '已回填最近可滚动父级' : '已回填当前拾取元素为滚动目标')
  }

async function applyElementExistsToNode(existsPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'element-exists') {
      toast.warning('请先选择一个「元素存在」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先拾取一个要判断的元素，再回填到元素存在节点')
    if (!currentResult) return
    const selectorValue = currentResult.cssSelector || currentResult.xpath
    if (!selectorValue) {
      toast.warning('当前拾取结果没有可回填的选择器')
      return
    }
    const kind: SelectorValueKind = currentResult.cssSelector ? 'cssSelector' : 'xpath'
    const mode = selectorElementExistsModeFromConfig(existsPatch.existsMode)
    const nextPatch: WorkflowNodeConfig = {
      ...existsPatch,
      selector: selectorValue,
      findBy: kind,
      existsMode: mode,
    }
    if ((currentResult.framePath || []).length > 0) nextPatch.framePath = safeSelectorPathSnapshot(currentResult.framePath)
    if ((currentResult.shadowPath || []).length > 0) nextPatch.shadowPath = safeSelectorPathSnapshot(currentResult.shadowPath)
    const safeAction = safeSelectorActionSnapshot(currentResult.selectorAction)
    if (Object.keys(safeAction).length > 0) nextPatch.selectorAction = safeAction
    const applied = await applyUserPickPatch({ result: currentResult, configPath: '/config/selector', kind, selector: selectorValue, configPatch: nextPatch })
    if (applied) toast.success(`已回填元素判断：${selectorElementExistsModeLabel(mode)}`)
  }

async function applyConditionsToNode(conditionPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'conditions') {
      toast.warning('请先选择一个「条件」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先拾取要作为条件判断的元素')
    if (!currentResult) return
    const selectorValue = currentResult.cssSelector || currentResult.xpath
    if (!selectorValue) {
      toast.warning('当前拾取结果没有可回填的选择器')
      return
    }
    const kind: SelectorValueKind = currentResult.cssSelector ? 'cssSelector' : 'xpath'
    const mode = selectorElementExistsModeFromConfig(conditionPatch.existsMode || conditionPatch.conditionMode)
    const rule = selectorConditionRuleFromPick(mode, kind, selectorValue, currentResult, conditionPatch)
    const insertMode = stringFromUnknown(conditionPatch.conditionInsertMode) || 'append-first'
    const configPatch: WorkflowNodeConfig = {
          conditions: mergeSelectorConditionIntoPaths(selectedNode.config.conditions, rule, insertMode),
          selectorConditionMode: mode,
          ...((currentResult.framePath || []).length > 0 ? { framePath: safeSelectorPathSnapshot(currentResult.framePath) } : {}),
          ...((currentResult.shadowPath || []).length > 0 ? { shadowPath: safeSelectorPathSnapshot(currentResult.shadowPath) } : {}),
          ...(Object.keys(safeSelectorActionSnapshot(currentResult.selectorAction)).length > 0 ? { selectorAction: safeSelectorActionSnapshot(currentResult.selectorAction) } : {}),
    }
    const configPath = selectorConditionPathConfigPath(selectedNode.config.conditions, insertMode)
    if (await applyUserPickPatch({ result: currentResult, configPath, kind, selector: selectorValue, configPatch })) toast.success(`已写入条件节点：${selectorElementExistsModeLabel(mode)}`)
  }

async function applyWhileLoopConditionToNode(conditionPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'while-loop') {
      toast.warning('请先选择一个「While 循环」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先拾取要作为 While 循环条件的元素')
    if (!currentResult) return
    const selectorValue = currentResult.cssSelector || currentResult.xpath
    if (!selectorValue) {
      toast.warning('当前拾取结果没有可回填的选择器')
      return
    }
    const kind: SelectorValueKind = currentResult.cssSelector ? 'cssSelector' : 'xpath'
    const mode = selectorElementExistsModeFromConfig(conditionPatch.existsMode || conditionPatch.conditionMode)
    const rule = selectorConditionRuleFromPick(mode, kind, selectorValue, currentResult, conditionPatch)
    const insertMode = stringFromUnknown(conditionPatch.conditionInsertMode) || 'append-first'
    const configPatch: WorkflowNodeConfig = {
          conditions: mergeSelectorConditionIntoGroups(selectedNode.config.conditions, rule, insertMode),
          selectorConditionMode: mode,
          ...((currentResult.framePath || []).length > 0 ? { framePath: safeSelectorPathSnapshot(currentResult.framePath) } : {}),
          ...((currentResult.shadowPath || []).length > 0 ? { shadowPath: safeSelectorPathSnapshot(currentResult.shadowPath) } : {}),
          ...(Object.keys(safeSelectorActionSnapshot(currentResult.selectorAction)).length > 0 ? { selectorAction: safeSelectorActionSnapshot(currentResult.selectorAction) } : {}),
    }
    const configPath = selectorConditionGroupConfigPath(selectedNode.config.conditions, insertMode)
    if (await applyUserPickPatch({ result: currentResult, configPath, kind, selector: selectorValue, configPatch })) toast.success(`已写入 While 循环条件：${selectorElementExistsModeLabel(mode)}`)
  }

async function applyJavascriptCodeToNode(jsPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'javascript-code') {
      toast.warning('请先选择一个「JavaScript 代码」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先拾取要生成 JavaScript 片段的元素')
    if (!currentResult) return
    const selectorValue = currentResult.cssSelector || currentResult.xpath
    if (!selectorValue) {
      toast.warning('当前拾取结果没有可回填的选择器')
      return
    }
    const kind: SelectorValueKind = currentResult.cssSelector ? 'cssSelector' : 'xpath'
    const snippet = selectorJavascriptSnippetFromPick(
      selectorJavascriptSnippetKindFromConfig(jsPatch.snippetKind), kind, selectorValue, currentResult, jsPatch,
    )
    const configPatch: WorkflowNodeConfig = {
      ...jsPatch,
      code: selectorJavascriptMergeCode(selectedNode.config.code, snippet, stringFromUnknown(jsPatch.codeInsertMode) || 'append'),
      selectorJavascriptPreview: {
        tagName: currentResult.tagName || '', text: currentResult.text || '', attributes: currentResult.attributes || {},
      },
    }
    if (await applyUserPickPatch({
      result: currentResult,
      configPath: '/config/selectorJavascript/selector',
      kind,
      selector: selectorValue,
      configPatch,
    })) toast.success('已写入 JavaScript 元素片段')
  }

async function applyLoopElementsListSelectorToNode(selectorValue: string, kind: SelectorValueKind, sourceResult: ProtoRpaElementSelectorResult, loopPatch: WorkflowNodeConfig = {}, successMessage = '已写入循环元素选择器') {
    if (!selectedNode || selectedNode.type !== 'loop-elements') return
    if (!selectorValue.trim()) {
      toast.warning('当前拾取结果没有可回填的循环元素选择器')
      return
    }
    const configPatch: WorkflowNodeConfig = {
          ...loopPatch,
          selector: selectorValue,
          findBy: kind,
          loopId: stringFromUnknown(loopPatch.loopId) || stringFromUnknown(selectedNode.config.loopId) || 'items',
          waitForSelector: true,
          waitSelectorTimeout: numberFromUnknown(selectedNode.config.waitSelectorTimeout, 5000) || 5000,
          ...((sourceResult.framePath || []).length > 0 ? { framePath: safeSelectorPathSnapshot(sourceResult.framePath) } : {}),
          ...((sourceResult.shadowPath || []).length > 0 ? { shadowPath: safeSelectorPathSnapshot(sourceResult.shadowPath) } : {}),
          ...(Object.keys(safeSelectorActionSnapshot(sourceResult.selectorAction)).length > 0 ? { selectorAction: safeSelectorActionSnapshot(sourceResult.selectorAction) } : {}),
    }
    const applied = await applyUserPickPatch({ result: sourceResult, configPath: '/config/selector', kind, selector: selectorValue, configPatch })
    if (applied) toast.success(successMessage)
  }

async function applyPickedAsLoopElementsList(loopPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'loop-elements') {
      toast.warning('请先选择一个「循环元素」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先完成一次列表或元素拾取，再回填到循环元素节点')
    if (!currentResult) return
    const selectorValue = stringFromUnknown(currentResult.listData?.itemSelector) || currentResult.cssSelector || currentResult.xpath
    const kind: SelectorValueKind = selectorValue === currentResult.xpath ? 'xpath' : 'cssSelector'
    await applyLoopElementsListSelectorToNode(selectorValue, kind, currentResult, loopPatch)
  }

async function applyPickedAsLoopElementsAction(loopPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'loop-elements') {
      toast.warning('请先选择一个「循环元素」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先拾取“加载更多”按钮或动作元素')
    if (!currentResult) return
    const selectorValue = currentResult.cssSelector || currentResult.xpath
    if (!selectorValue) {
      toast.warning('当前拾取结果没有可回填的动作元素选择器')
      return
    }
    const kind: SelectorValueKind = currentResult.cssSelector ? 'cssSelector' : 'xpath'
    const configPatch: WorkflowNodeConfig = {
          ...loopPatch,
          loadMoreAction: 'click',
          actionElSelector: selectorValue,
          findBy: kind,
    }
    const applied = await applyUserPickPatch({ result: currentResult, configPath: '/config/actionElSelector', kind, selector: selectorValue, configPatch })
    if (applied) toast.success('已写入加载更多动作元素')
  }

  return {
    applyConditionsToNode,
    applyElementExistsToNode,
    applyElementScrollToNode,
    applyJavascriptCodeToNode,
    applyLoopElementsListSelectorToNode,
    applyPickedAsLoopElementsAction,
    applyPickedAsLoopElementsList,
    applyWhileLoopConditionToNode,
  }
}

export { createControlFlowActions }

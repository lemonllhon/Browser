import type { ProtoRpaElementSelectorResult } from '../../../../../../shared/backend/client'
import { toast } from '../../../../../../shared/components'
import {
  configToBool,
  numberFromUnknown,
  stringFromUnknown,
} from '../../model/configValue'
import type { WorkflowNodeConfig } from '../../model/types'
import {
  safeSelectorActionSnapshot,
  safeSelectorPathSnapshot,
} from '../provenanceModel'
import {
  selectorFrameCandidates,
  selectorLinkCandidates,
  selectorResourceCandidates,
  selectorTriggerDefaultParams,
  selectorTriggerEventRecommendation,
  selectorUploadCandidates,
} from '../targetModel'
import type { SelectorValueKind } from '../types'
import type { SelectorActionContext } from './types'

function createTargetActions({
  selectedNode,
  onDefinitionChange,
  readLatestSelectorResult,
  applyUserPickPatch,
}: SelectorActionContext) {
async function applyLinkToNode(linkPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'link') {
      toast.warning('请先选择一个「链接」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先拾取一个链接或包含链接的元素')
    if (!currentResult) return
    const candidates = selectorLinkCandidates(currentResult)
    const candidateId = stringFromUnknown(linkPatch.linkCandidateId)
    const candidate = candidates.find(item => item.id === candidateId) || candidates[0]
    if (!candidate?.selector) {
      toast.warning('没有识别到可回填的链接 selector，请直接拾取 a[href] 元素')
      return
    }
    const configPatch: WorkflowNodeConfig = {
          selector: candidate.selector,
          findBy: candidate.findBy,
          waitForSelector: true,
          openInNewTab: configToBool(linkPatch.openInNewTab),
          ...((currentResult.framePath || []).length > 0 ? { framePath: safeSelectorPathSnapshot(currentResult.framePath) } : {}),
          ...((currentResult.shadowPath || []).length > 0 ? { shadowPath: safeSelectorPathSnapshot(currentResult.shadowPath) } : {}),
          ...(Object.keys(safeSelectorActionSnapshot(currentResult.selectorAction)).length > 0 ? { selectorAction: safeSelectorActionSnapshot(currentResult.selectorAction) } : {}),
    }
    if (await applyUserPickPatch({ result: currentResult, configPath: '/config/selector', kind: candidate.findBy, selector: candidate.selector, configPatch })) toast.success('已回填链接节点')
  }

async function applyTriggerEventToNode(eventPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'trigger-event') {
      toast.warning('请先选择一个「触发器事件」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先拾取一个要触发事件的元素')
    if (!currentResult) return
    const selectorValue = currentResult.cssSelector || currentResult.xpath
    if (!selectorValue) {
      toast.warning('当前拾取结果没有可回填的选择器')
      return
    }
    const kind: SelectorValueKind = currentResult.cssSelector ? 'cssSelector' : 'xpath'
    const recommendation = selectorTriggerEventRecommendation(currentResult)
    const eventName = stringFromUnknown(eventPatch.eventName) || recommendation.eventName
    const eventType = stringFromUnknown(eventPatch.eventType) || recommendation.eventType
    const configPatch: WorkflowNodeConfig = {
          selector: selectorValue,
          findBy: kind,
          waitForSelector: true,
          eventName,
          eventType,
          eventParams: eventPatch.eventParams || selectorTriggerDefaultParams(eventName),
          ...((currentResult.framePath || []).length > 0 ? { framePath: safeSelectorPathSnapshot(currentResult.framePath) } : {}),
          ...((currentResult.shadowPath || []).length > 0 ? { shadowPath: safeSelectorPathSnapshot(currentResult.shadowPath) } : {}),
          ...(Object.keys(safeSelectorActionSnapshot(currentResult.selectorAction)).length > 0 ? { selectorAction: safeSelectorActionSnapshot(currentResult.selectorAction) } : {}),
    }
    if (await applyUserPickPatch({ result: currentResult, configPath: '/config/selector', kind, selector: selectorValue, configPatch })) toast.success(`已回填触发事件：${eventName}`)
  }

async function applySwitchToNode(framePatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'switch-to') {
      toast.warning('请先选择一个「切换框架」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先拾取 iframe/frame 元素，或拾取 iframe 内元素以读取 Frame 路径')
    if (!currentResult) return
    const candidates = selectorFrameCandidates(currentResult)
    const candidateId = stringFromUnknown(framePatch.frameCandidateId)
    const candidate = candidates.find(item => item.id === candidateId) || candidates[0]
    if (!candidate?.selector) {
      toast.warning('没有识别到 iframe/frame 选择器，请直接拾取 iframe 元素')
      return
    }
    const configPatch: WorkflowNodeConfig = {
          windowType: 'iframe',
          selector: candidate.selector,
          findBy: 'cssSelector',
    }
    if (await applyUserPickPatch({ result: currentResult, configPath: '/config/selector', kind: 'cssSelector', selector: candidate.selector, configPatch })) toast.success('已回填 iframe 切换配置')
  }

async function applyUploadFileToNode(uploadPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'upload-file') {
      toast.warning('请先选择一个「上传文件」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先拾取 input[type=file] 或包含文件上传控件的元素')
    if (!currentResult) return
    const candidates = selectorUploadCandidates(currentResult)
    const candidateId = stringFromUnknown(uploadPatch.uploadCandidateId)
    const candidate = candidates.find(item => item.id === candidateId) || candidates[0]
    if (!candidate?.selector) {
      toast.warning('没有识别到 input[type=file]，请直接拾取文件 input 或其父容器')
      return
    }
    const configPatch: WorkflowNodeConfig = {
          selector: candidate.selector,
          findBy: candidate.findBy,
          waitForSelector: true,
    }
    if (await applyUserPickPatch({ result: currentResult, configPath: '/config/selector', kind: candidate.findBy, selector: candidate.selector, configPatch })) toast.success('已回填文件上传控件')
  }

async function applyHoverElementToNode(hoverPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'hover-element') {
      toast.warning('请先选择一个「悬停元素」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先拾取悬停目标或悬停后出现的元素')
    if (!currentResult) return
    const selectorValue = currentResult.cssSelector || currentResult.xpath
    if (!selectorValue) {
      toast.warning('当前拾取结果没有可回填的选择器')
      return
    }
    const kind: SelectorValueKind = currentResult.cssSelector ? 'cssSelector' : 'xpath'
    const target = stringFromUnknown(hoverPatch.hoverWriteTarget) === 'wait-after' ? 'wait-after' : 'target'
    const configPatch: WorkflowNodeConfig = target === 'wait-after' ? {
          waitAfterSelector: selectorValue,
          waitAfterFindBy: kind,
          waitAfterTimeout: numberFromUnknown(hoverPatch.waitAfterTimeout, numberFromUnknown(selectedNode.config.waitAfterTimeout, 3000)),
          waitAfterRequired: configToBool(hoverPatch.waitAfterRequired),
        } : {
          selector: selectorValue,
          findBy: kind,
          waitForSelector: true,
        }
    const configPath = target === 'wait-after' ? '/config/waitAfterSelector' : '/config/selector'
    if (await applyUserPickPatch({ result: currentResult, configPath, kind, selector: selectorValue, configPatch })) toast.success(target === 'wait-after' ? '已回填悬停后等待元素' : '已回填悬停目标元素')
  }

async function applySaveAssetsToNode(assetPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'save-assets') {
      toast.warning('请先选择一个「保存资源」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先拾取图片、链接、视频或包含资源的元素')
    if (!currentResult) return
    const candidates = selectorResourceCandidates(currentResult)
    const candidateId = stringFromUnknown(assetPatch.resourceCandidateId)
    const candidate = candidates.find(item => item.id === candidateId) || candidates[0]
    if (!candidate?.selector) {
      toast.warning('没有识别到可保存的资源元素，请直接拾取 img、a[href]、video 或 source')
      return
    }
    const configPatch: WorkflowNodeConfig = {
          type: 'element',
          selector: candidate.selector,
          findBy: candidate.findBy,
          waitForSelector: true,
    }
    if (await applyUserPickPatch({ result: currentResult, configPath: '/config/selector', kind: candidate.findBy, selector: candidate.selector, configPatch })) toast.success('已回填保存资源配置')
  }

async function applyPressKeyToNode(keyPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'press-key') {
      toast.warning('请先选择一个「按键」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先拾取要接收按键的元素')
    if (!currentResult) return
    const selectorValue = currentResult.cssSelector || currentResult.xpath
    if (!selectorValue) {
      toast.warning('当前拾取结果没有可回填的选择器')
      return
    }
    const kind: SelectorValueKind = currentResult.cssSelector ? 'cssSelector' : 'xpath'
    const configPatch: WorkflowNodeConfig = {
          selector: selectorValue,
          action: stringFromUnknown(keyPatch.action) || stringFromUnknown(selectedNode.config.action) || 'press-key',
          keys: stringFromUnknown(keyPatch.keys) || stringFromUnknown(selectedNode.config.keys) || 'Enter',
          focusBeforePress: true,
    }
    if (await applyUserPickPatch({ result: currentResult, configPath: '/config/selector', kind, selector: selectorValue, configPatch })) toast.success('已回填按键目标元素')
  }

async function applyLoopDataElementsSelectorToNode(selectorValue: string, kind: SelectorValueKind, sourceResult: ProtoRpaElementSelectorResult, loopPatch: WorkflowNodeConfig = {}, successMessage = '已写入循环数据元素选择器') {
    if (!selectedNode || selectedNode.type !== 'loop-data') return
    if (!selectorValue.trim()) {
      toast.warning('当前拾取结果没有可回填的元素选择器')
      return
    }
    const configPatch: WorkflowNodeConfig = {
          ...loopPatch,
          loopThrough: 'elements',
          elementSelector: selectorValue,
          findBy: kind,
          loopId: stringFromUnknown(loopPatch.loopId) || stringFromUnknown(selectedNode.config.loopId) || 'items',
          waitForSelector: true,
          waitSelectorTimeout: numberFromUnknown(selectedNode.config.waitSelectorTimeout, 5000) || 5000,
    }
    if (await applyUserPickPatch({ result: sourceResult, configPath: '/config/elementSelector', kind, selector: selectorValue, configPatch })) toast.success(successMessage)
  }

async function applyPickedAsLoopDataElements(loopPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'loop-data') {
      toast.warning('请先选择一个「循环数据」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先完成一次列表或元素拾取，再回填到循环数据节点')
    if (!currentResult) return
    const selectorValue = stringFromUnknown(currentResult.listData?.itemSelector) || currentResult.cssSelector || currentResult.xpath
    const kind: SelectorValueKind = selectorValue === currentResult.xpath ? 'xpath' : 'cssSelector'
    await applyLoopDataElementsSelectorToNode(selectorValue, kind, currentResult, loopPatch)
  }

async function applyScreenshotToNode(screenshotPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'take-screenshot') {
      toast.warning('请先选择一个「截屏」节点')
      return
    }
    const mode = stringFromUnknown(screenshotPatch.screenshotMode) === 'full-page' ? 'full-page' : 'element'
    let currentResult: ProtoRpaElementSelectorResult | null = null
    let selectorValue = ''
    if (mode === 'element') {
      currentResult = await readLatestSelectorResult('请先拾取要截图的元素')
      if (!currentResult) return
      selectorValue = currentResult.cssSelector || currentResult.xpath
      if (!selectorValue) {
        toast.warning('当前拾取结果没有可回填的选择器')
        return
      }
    }
    const configPatch: WorkflowNodeConfig = {
          selector: mode === 'element' ? selectorValue : '',
          fullPage: mode === 'full-page',
          captureActiveTab: mode === 'full-page',
    }
    if (!currentResult) {
      onDefinitionChange(current => ({ ...current, nodes: current.nodes.map(node => node.id === selectedNode.id ? { ...node, config: { ...node.config, ...configPatch } } : node) }))
      toast.success('已配置为全页截图')
      return
    }
    const kind: SelectorValueKind = currentResult.cssSelector ? 'cssSelector' : 'xpath'
    if (await applyUserPickPatch({ result: currentResult, configPath: '/config/selector', kind, selector: selectorValue, configPatch })) toast.success('已回填元素截图配置')
  }

async function applyCreateElementToNode(createPatch: WorkflowNodeConfig) {
    if (!selectedNode || selectedNode.type !== 'create-element') {
      toast.warning('请先选择一个「创建元素」节点')
      return
    }
    const currentResult = await readLatestSelectorResult('请先拾取要作为插入锚点的元素')
    if (!currentResult) return
    const selectorValue = currentResult.cssSelector || currentResult.xpath
    if (!selectorValue) {
      toast.warning('当前拾取结果没有可回填的选择器')
      return
    }
    const kind: SelectorValueKind = currentResult.cssSelector ? 'cssSelector' : 'xpath'
    const configPatch: WorkflowNodeConfig = {
          selector: selectorValue,
          findBy: kind,
          insertAt: stringFromUnknown(createPatch.insertAt) || stringFromUnknown(selectedNode.config.insertAt) || 'after',
          waitForSelector: true,
    }
    if (await applyUserPickPatch({ result: currentResult, configPath: '/config/selector', kind, selector: selectorValue, configPatch })) toast.success('已回填创建元素插入锚点')
  }

  return {
    applyCreateElementToNode,
    applyHoverElementToNode,
    applyLinkToNode,
    applyLoopDataElementsSelectorToNode,
    applyPickedAsLoopDataElements,
    applyPressKeyToNode,
    applySaveAssetsToNode,
    applyScreenshotToNode,
    applySwitchToNode,
    applyTriggerEventToNode,
    applyUploadFileToNode,
  }
}

export { createTargetActions }

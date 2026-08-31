import { arrayFromUnknown, configToText, recordFromUnknown } from '../model/configValue'
import type { WorkflowDefinition, WorkflowEdgeType, WorkflowValidationCheck, WorkflowValidationReport, WorkflowValidationStatus } from '../model/types'
import { hasNonPlaceholderSelector } from '../selector'

function ecommerceValidationOverallStatus(checks: WorkflowValidationCheck[]): WorkflowValidationStatus {
  if (checks.some(check => check.status === 'error')) return 'error'
  if (checks.some(check => check.status === 'warning')) return 'warning'
  return 'pass'
}

function hasWorkflowEdge(definition: WorkflowDefinition, sourceId: string, targetId: string, edgeType?: WorkflowEdgeType): boolean {
  return definition.edges.some(edge => edge.source === sourceId && edge.target === targetId && (!edgeType || edge.edgeType === edgeType))
}

function createCheck(id: string, title: string, description: string, status: WorkflowValidationStatus, action: string): WorkflowValidationCheck {
  return { id, title, description, status, action }
}

export function createEcommerceWorkflowValidationReport(definition: WorkflowDefinition): WorkflowValidationReport {
  const nodes = definition.nodes
  const getTextNodes = nodes.filter(node => node.type === 'get-text')
  const eventClickNodes = nodes.filter(node => node.type === 'event-click')
  const scrollNode = nodes.find(node => node.type === 'element-scroll')
  const repeatNode = nodes.find(node => node.type === 'repeat-task')
  const listGetTextNode = getTextNodes.find(node => configToText(node.config.captureMode || 'text') === 'text' && (recordFromUnknown(node.config.listCapture).itemSelector || arrayFromUnknown(node.config.listCaptures).length > 0))
  const detailGetTextNode = getTextNodes.find(node => configToText(node.config.captureMode) === 'detail-fields')
  const dynamicGetTextNode = getTextNodes.find(node => configToText(node.config.captureMode) === 'dynamic')
  const collectClickNode = eventClickNodes.find(node => configToText(node.config.clickMode) === 'collect-targets')
  const loopClickNode = eventClickNodes.find(node => configToText(node.config.clickMode) === 'loop-targets')
  const detailTabNode = nodes.find(node => node.type === 'switch-tab' && configToText(node.config.findTabBy) === 'last-detail-target')
  const closeDetailNode = nodes.find(node => node.type === 'close-tab' && configToText(node.config.closeTarget) === 'last-detail-target')
  const exportDetailNode = nodes.find(node => node.type === 'export-data' && configToText(node.config.dataToExport) === 'detail-results')
  const dynamicConfig = recordFromUnknown(dynamicGetTextNode?.config.dynamicCapture)
  const actionGroups = arrayFromUnknown(dynamicConfig.actionGroups)
  const captureFields = arrayFromUnknown(dynamicConfig.captureFields)
  const listCapture = recordFromUnknown(listGetTextNode?.config.listCapture)
  const checks: WorkflowValidationCheck[] = [
    createCheck(
      'scroll-loop',
      '滚动补充链路',
      repeatNode && scrollNode ? '已找到重复任务和滚动元素节点。' : '缺少 repeat-task 或 element-scroll，长列表懒加载时可能只采集首屏。',
      repeatNode && scrollNode ? 'pass' : 'warning',
      '从模板库应用“电商列表到详情采集”或“通用列表采集”，或手动补充 repeat-task + element-scroll。',
    ),
    createCheck(
      'list-capture',
      '列表字段采集',
      listGetTextNode ? '已找到列表采集 get-text 节点。' : '缺少列表采集节点，无法把滚动后的外层字段写入 __table。',
      listGetTextNode ? 'pass' : 'error',
      '添加“获取内容”节点并配置列表采集，或用元素选择器列表拾取回填。',
    ),
    createCheck(
      'list-selector',
      '列表项 selector',
      hasNonPlaceholderSelector(listCapture.itemSelector || listGetTextNode?.config.selector) ? '列表项 selector 已配置。' : '列表项 selector 为空或仍是默认占位，真实页面运行前需要回填。',
      hasNonPlaceholderSelector(listCapture.itemSelector || listGetTextNode?.config.selector) ? 'pass' : 'warning',
      '在元素选择器中进行列表拾取，或在电商采集向导里对“列表项选择器”执行拾取并回填。',
    ),
    createCheck(
      'target-pool',
      '详情点击对象池',
      collectClickNode && loopClickNode ? '已找到 collect-targets 和 loop-targets 两个点击模式。' : '缺少采集对象池或循环对象池节点，无法稳定逐个进入详情页。',
      collectClickNode && loopClickNode ? 'pass' : 'error',
      '补充“点击元素 collect-targets”和“点击元素 loop-targets”，并使用同一个对象池 ID。',
    ),
    createCheck(
      'target-selector',
      '详情点击目标 selector',
      hasNonPlaceholderSelector(collectClickNode?.config.targetSelector) ? '详情点击目标 selector 已配置。' : '详情点击目标 selector 为空或仍是默认，需要确认能定位商品详情链接。',
      hasNonPlaceholderSelector(collectClickNode?.config.targetSelector) ? 'pass' : 'warning',
      '在列表字段里拾取商品标题/详情链接，并回填到 collect-targets 的 targetSelector。',
    ),
    createCheck(
      'control-flow-edges',
      '真/假分支连线',
      repeatNode && scrollNode && loopClickNode && exportDetailNode && hasWorkflowEdge(definition, repeatNode.id, scrollNode.id, 'condition-true') && hasWorkflowEdge(definition, repeatNode.id, loopClickNode.id, 'condition-false') && hasWorkflowEdge(definition, loopClickNode.id, exportDetailNode.id, 'condition-false')
        ? '滚动循环和对象池循环的关键真/假分支已连接。'
        : '滚动结束、对象池循环和导出之间的真/假分支不完整。',
      repeatNode && scrollNode && loopClickNode && exportDetailNode && hasWorkflowEdge(definition, repeatNode.id, scrollNode.id, 'condition-true') && hasWorkflowEdge(definition, repeatNode.id, loopClickNode.id, 'condition-false') && hasWorkflowEdge(definition, loopClickNode.id, exportDetailNode.id, 'condition-false') ? 'pass' : 'warning',
      '确认 repeat-task 真分支进入滚动、假分支进入 loop-targets；loop-targets 假分支进入导出。',
    ),
    createCheck(
      'detail-tab',
      '详情页切换和回源',
      detailTabNode && closeDetailNode ? '已找到上次详情页切换和关闭详情回源节点。' : '缺少切换到上次详情页或关闭详情回源节点。',
      detailTabNode && closeDetailNode ? 'pass' : 'error',
      '添加 switch-tab(last-detail-target) 和 close-tab(last-detail-target + source-target)。',
    ),
    createCheck(
      'detail-fields',
      '详情基础字段',
      detailGetTextNode ? '已找到 detail-fields 详情字段节点。' : '缺少详情字段采集节点，店铺名/商品名/分类等父级字段无法稳定合并。',
      detailGetTextNode ? 'pass' : 'warning',
      '添加“获取内容 detail-fields”，并用元素选择器回填店铺名、商品名、基础价格、分类。',
    ),
    createCheck(
      'dynamic-sku',
      'SKU 规格价格采集',
      dynamicGetTextNode && actionGroups.length > 0 && captureFields.length > 0 ? '已配置 dynamicCapture 规格组和采集字段。' : 'dynamicCapture 缺少规格组或采集字段。',
      dynamicGetTextNode && actionGroups.length > 0 && captureFields.length > 0 ? 'pass' : 'warning',
      '在“获取内容 dynamic”中配置颜色/尺寸规格组，以及价格/库存采集字段。',
    ),
    createCheck(
      'export-detail-results',
      '详情结果导出',
      exportDetailNode ? '已找到商品详情结果导出节点。' : '缺少 detail-results 导出节点。',
      exportDetailNode ? 'pass' : 'error',
      '添加 export-data，并把数据源设为“商品详情结果”。',
    ),
  ]
  const status = ecommerceValidationOverallStatus(checks)
  const errorCount = checks.filter(check => check.status === 'error').length
  const warningCount = checks.filter(check => check.status === 'warning').length
  return {
    status,
    summary: status === 'pass'
      ? '当前工作流具备电商列表到详情采集的关键静态结构，可以进入真实页面回填和试运行。'
      : `发现 ${errorCount} 个必须修复项、${warningCount} 个需要确认项。建议处理后再进行真实 Taobao 闭环验证。`,
    checks,
  }
}

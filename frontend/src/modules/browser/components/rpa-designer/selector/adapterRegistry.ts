import type { ProtoRpaElementSelectorResult } from '../../../../../shared/backend/client'
import { dynamicCaptureSelectorWriteTargets } from '../editor/dynamicCaptureModel'
import {
  configToText,
  numberFromUnknown,
  recordFromUnknown,
  stringFromUnknown,
} from '../model/configValue'
import type { WorkflowNode, WorkflowNodeConfig } from '../model/types'
import {
  selectorFormControlType,
  selectorFormControls,
  selectorFormIsControl,
  selectorFormMetadata,
  selectorFormStatusText,
  selectorScrollHintText,
  selectorScrollMetadata,
  selectorScrollRecommendedTarget,
  selectorScrollTargetLabel,
} from './elementModel'
import {
  selectorFrameCandidates,
  selectorLinkCandidates,
  selectorRecommendedClickableCandidate,
  selectorResourceCandidates,
  selectorResultLooksClickable,
  selectorUploadCandidates,
} from './targetModel'
import type { SelectorAdapterInsight, SelectorWriteTarget } from './types'
import { selectorRectSummary } from './viewModel'

function selectorAdapterConfidenceText(value: SelectorAdapterInsight['confidence']): string {
  if (value === 'high') return '高匹配'
  if (value === 'medium') return '可用'
  return '需确认'
}

function selectorAdapterInsightForNode(
  node: WorkflowNode | null,
  result: ProtoRpaElementSelectorResult | null,
  targets: SelectorWriteTarget[],
): SelectorAdapterInsight | null {
  if (!node || !result) return null
  const targetKeys = new Set(targets.map(target => target.key))
  const targetWith = (needle: string) => targets.find(target => `${target.key} ${target.label}`.toLowerCase().includes(needle.toLowerCase()))?.key
  const targetByKey = (...keys: string[]) => keys.find(key => targetKeys.has(key))
  const listData = recordFromUnknown(result.listData)
  const listMode = stringFromUnknown(listData.mode)
  const attributes = recordFromUnknown(result.attributes)
  const tagName = stringFromUnknown(result.tagName || attributes.tagName).toLowerCase()
  const href = stringFromUnknown(attributes.href)
  const src = stringFromUnknown(attributes.src || attributes.currentSrc)
  const role = stringFromUnknown(attributes.role).toLowerCase()
  const text = stringFromUnknown(result.text).trim()
  const stability = numberFromUnknown(result.stabilityScore, 0)
  const warnings: string[] = []
  if (stability > 0 && stability < 62) warnings.push('当前 selector 稳定性偏低，建议优先使用带业务属性、href、data-* 或列表范围内的相对 selector。')
  if ((result.framePath || []).length > 0) warnings.push('当前元素位于 iframe 中，运行前需要确认切换框架节点或节点 framePath 能覆盖该页面。')
  if ((result.shadowPath || []).length > 0) warnings.push('当前元素位于 Shadow DOM 中，运行时会依赖 Shadow 路径，页面结构变化时需要回归验证。')

  const makeInsight = (partial: Omit<SelectorAdapterInsight, 'warnings'> & { warnings?: string[] }): SelectorAdapterInsight => ({
    ...partial,
    actions: partial.actions.filter(Boolean),
    warnings: [...warnings, ...(partial.warnings || [])].filter(Boolean),
  })

  if (node.type === 'event-click') {
    const clickMode = configToText(node.config.clickMode || 'single') || 'single'
    const proxy = selectorRecommendedClickableCandidate(result)
    const proxyDistance = numberFromUnknown(proxy?.distance, 0)
    const proxySelector = stringFromUnknown(proxy?.selector)
    const looksClickable = selectorResultLooksClickable(result)
    const recommendedTargetKey = listMode === 'list-root'
      ? targetByKey('itemSelector')
      : listMode === 'list-field'
        ? targetByKey('targetSelector')
        : clickMode === 'collect-targets'
          ? targetByKey('targetSelector', 'itemSelector')
          : targetByKey('selector')
    return makeInsight({
      recommendedTargetKey,
      primary: listMode === 'list-root'
        ? '当前拾取结果是列表范围，建议写入「列表项选择器」，后续再识别列表内点击目标。'
        : listMode === 'list-field'
          ? '当前拾取结果是列表内同列目标，建议写入「列表点击目标选择器」，用于生成可循环点击的对象池。'
          : proxyDistance > 0
            ? '当前元素本身可能不是点击承载点，已识别父级或子级可点击代理，回填时建议使用代理 selector。'
            : looksClickable
              ? '当前拾取结果看起来可点击，可作为单次点击或列表点击目标。'
              : '当前拾取结果不是标准可点击元素，仍可回填，但建议试运行验证页面事件是否触发。',
      detail: proxySelector ? `推荐点击代理：${proxySelector}` : href ? `链接地址：${href}` : '',
      actions: [
        listMode === 'list-root' ? '识别列表项' : '',
        listMode === 'list-field' ? '写入点击目标' : '',
        clickMode === 'collect-targets' ? '生成点击对象池' : '单个点击',
        proxyDistance > 0 ? '使用可点击代理' : '',
        href ? '可提取详情 URL' : '',
      ],
      warnings: looksClickable || proxySelector ? [] : ['若页面使用 div 绑定点击事件，建议开启真实鼠标事件并用单节点试运行确认。'],
      confidence: looksClickable || proxySelector || listMode ? 'high' : 'medium',
    })
  }

  if (node.type === 'get-text') {
    const captureMode = configToText(node.config.captureMode || 'text')
    if (captureMode === 'dynamic') {
      const priceLike = /￥|¥|\bprice\b|价格|到手|优惠/.test(text)
      const recommendedTargetKey = priceLike
        ? targetWith('价格') || targetWith('price') || targetByKey('dynamicCapture.captureFields.append.price')
        : targetWith('选项') || targetByKey('dynamicCapture.actionGroups.append.auto.optionSelector')
      return makeInsight({
        recommendedTargetKey,
        primary: priceLike ? '当前文本像价格区域，建议写入动态采集字段或新增价格字段。' : '当前元素可作为动态规格选项、规格组范围或联动等待变化区域。',
        detail: text ? `预览文本：${text.slice(0, 80)}` : '',
        actions: ['规格组选项', '价格/库存字段', '联动等待变化', '扫描当前实例验证命中'],
        warnings: priceLike ? [] : ['如果这是颜色/尺码外层容器，优先写入组范围；如果是单个按钮，优先写入选项选择器。'],
        confidence: priceLike || looksLikeOptionElement(tagName, role, attributes) ? 'high' : 'medium',
      })
    }
    return makeInsight({
      recommendedTargetKey: targetByKey('selector'),
      primary: listMode === 'list-root'
        ? '当前拾取结果是列表范围，建议使用下方列表采集面板命名列表并继续识别字段。'
        : listMode === 'list-field'
          ? '当前拾取结果是列表字段，建议在列表采集面板中确认字段名称、输出到变量或表格列。'
          : '当前元素可作为获取内容的主选择器；需要列表采集时建议使用专属列表拾取流程。',
      detail: text ? `文本预览：${text.slice(0, 100)}` : '',
      actions: [listMode ? '列表采集' : '读取文本', '读取属性', '写入变量/表格列'],
      warnings: [],
      confidence: text || listMode ? 'high' : 'medium',
    })
  }

  if (node.type === 'attribute-value') {
    const attrNames = Object.keys(attributes).filter(key => stringFromUnknown(attributes[key]).trim()).slice(0, 5)
    return makeInsight({
      recommendedTargetKey: targetByKey('selector'),
      primary: attrNames.length > 0 ? '当前元素包含可读取属性，可回填到属性值节点并选择一个或多个属性内容。' : '当前元素可读取文本、HTML、CSS Selector、XPath 或完整元素对象。',
      detail: attrNames.length > 0 ? `可用属性：${attrNames.join('、')}` : '',
      actions: ['多属性数组', '下级标签属性', '文本/HTML/元素对象'],
      warnings: attrNames.length > 0 ? [] : ['未发现明显 href/src/title 等属性，若要取链接或图片请尝试拾取内部 a/img/source 节点。'],
      confidence: attrNames.length > 0 ? 'high' : 'medium',
    })
  }

  if (node.type === 'forms') {
    const meta = selectorFormMetadata(result)
    const isControl = selectorFormIsControl(meta, result)
    const controlCount = selectorFormControls(result).length
    if (listMode === 'form-controls' || controlCount > 0) {
      return makeInsight({
        recommendedTargetKey: '',
        primary: controlCount > 0 ? `已识别 ${controlCount} 个表单控件，当前元素是它们的表单范围。` : '已拾取表单范围，但没有识别到可回填的表单控件。',
        detail: '请在“已识别表单控件”列表中选择控件，再点击“回填选中控件”。',
        actions: ['选择表单控件', '批量回填', '逐项设置输入值'],
        warnings: controlCount > 0 ? [] : ['请重新拾取包含输入框的表单容器，或使用“开始拾取”选择单个控件。'],
        confidence: controlCount > 0 ? 'high' : 'low',
      })
    }
    return makeInsight({
      recommendedTargetKey: targetByKey('selector'),
      primary: selectorFormStatusText(meta, result),
      detail: isControl ? `控件类型：${selectorFormControlType(result)}` : '',
      actions: ['写入表单值', '读取当前值', '触发 input/change'],
      warnings: isControl ? [] : ['当前元素不像原生表单控件；自定义下拉或日期组件可能需要点击元素、触发器事件配合。'],
      confidence: isControl ? 'high' : 'low',
    })
  }

  if (node.type === 'element-scroll') {
    const meta = selectorScrollMetadata(result)
    const recommended = selectorScrollRecommendedTarget(meta)
    return makeInsight({
      recommendedTargetKey: targetByKey('selector'),
      primary: `建议滚动目标：${selectorScrollTargetLabel(recommended)}。`,
      detail: selectorScrollHintText(recommended, meta),
      actions: ['持续滚动', '滚动后联动获取内容', '等待懒加载渲染'],
      warnings: recommended === 'page' && tagName && tagName !== 'body' && tagName !== 'html' ? ['当前元素本身不一定可滚动；如页面是整页懒加载，建议使用“整个页面”。'] : [],
      confidence: recommended === 'page' ? 'medium' : 'high',
    })
  }

  if (node.type === 'element-exists' || node.type === 'conditions' || node.type === 'while-loop') {
    return makeInsight({
      recommendedTargetKey: targetByKey('selector'),
      primary: node.type === 'while-loop' ? '当前拾取结果可生成 While 循环条件。' : node.type === 'conditions' ? '当前拾取结果可生成条件分支。' : '当前拾取结果可作为元素存在判断目标。',
      detail: text ? `可用于文本匹配：${text.slice(0, 80)}` : '',
      actions: ['存在/可见判断', '文本匹配', '属性匹配', '数量判断'],
      warnings: [],
      confidence: 'high',
    })
  }

  if (node.type === 'loop-elements' || node.type === 'loop-data') {
    const recommendedTargetKey = listMode === 'list-root' ? targetByKey('elementSelector') : targetByKey('actionElSelector', 'selector', 'elementSelector')
    return makeInsight({
      recommendedTargetKey,
      primary: listMode === 'list-root' ? '当前拾取结果是列表范围，建议写入循环元素选择器。' : '当前拾取结果可作为循环列表或加载更多动作元素。',
      detail: listMode === 'list-root' ? `识别数量：${numberFromUnknown(listData.itemCount, 0)} 项` : '',
      actions: ['循环当前元素', '加载更多按钮', '真分支为当前项', '假分支为遍历结束'],
      warnings: listMode === 'list-root' ? [] : ['如果要循环一组元素，建议先使用“列表拾取”获得稳定列表范围。'],
      confidence: listMode === 'list-root' ? 'high' : 'medium',
    })
  }

  if (node.type === 'link') {
    const candidates = selectorLinkCandidates(result)
    const firstUrl = candidates[0]?.normalizedUrl || href
    return makeInsight({
      recommendedTargetKey: targetByKey('selector'),
      primary: firstUrl ? '当前元素或其子级包含链接，可写入链接节点并保留 URL 诊断。' : '当前元素没有明显 href，链接节点仍可回填 selector，但运行时可能无法解析 URL。',
      detail: firstUrl ? `链接预览：${firstUrl}` : '',
      actions: ['读取 href', '新标签页打开', '电商详情链接识别'],
      warnings: firstUrl ? [] : ['如要打开详情页，请优先拾取 a[href] 或包含 a[href] 的商品卡片。'],
      confidence: firstUrl ? 'high' : 'low',
    })
  }

  if (node.type === 'switch-to') {
    const frames = selectorFrameCandidates(result)
    return makeInsight({
      recommendedTargetKey: targetByKey('selector'),
      primary: frames.length > 0 ? '当前拾取结果可定位 iframe/frame，适合写入切换框架节点。' : '当前元素不是明显 iframe；如果来自 framePath，可根据路径选择需要切换的框架。',
      detail: frames[0]?.src || frames[0]?.frameUrl || '',
      actions: ['切换 iframe', '保存 framePath', '跨域诊断'],
      warnings: frames.length > 0 ? [] : ['未识别到 iframe 候选，运行时可能无法通过该 selector 切换框架。'],
      confidence: frames.length > 0 ? 'high' : 'low',
    })
  }

  if (node.type === 'upload-file') {
    const candidates = selectorUploadCandidates(result)
    return makeInsight({
      recommendedTargetKey: targetByKey('selector'),
      primary: candidates.length > 0 ? '已识别文件上传控件，可回填 input[type=file] 或其子级候选。' : '当前元素不像文件上传控件，请尝试拾取 input[type=file] 或上传按钮附近区域。',
      detail: candidates[0]?.accept ? `accept：${candidates[0].accept}` : '',
      actions: ['选择文件 input', '检查 accept', '支持 multiple'],
      warnings: candidates.length > 0 ? [] : ['自定义上传按钮通常需要找到隐藏的 file input，单纯点击按钮不能完成文件赋值。'],
      confidence: candidates.length > 0 ? 'high' : 'low',
    })
  }

  if (node.type === 'save-assets') {
    const candidates = selectorResourceCandidates(result)
    const firstUrl = candidates[0]?.url || src || href
    return makeInsight({
      recommendedTargetKey: targetByKey('selector'),
      primary: firstUrl ? '当前元素或子级包含可保存资源 URL。' : '当前元素没有明显 src/href/background-image 资源。',
      detail: firstUrl ? `资源预览：${firstUrl}` : '',
      actions: ['保存图片/链接资源', '识别子级资源', '批量资源候选'],
      warnings: firstUrl ? [] : ['如要保存图片，请尝试拾取 img/source/video 或含 background-image 的元素。'],
      confidence: firstUrl ? 'high' : 'low',
    })
  }

  if (node.type === 'hover-element') {
    return makeInsight({
      recommendedTargetKey: targetByKey('selector'),
      primary: '当前元素可作为悬停目标；悬停后出现的菜单或弹层可继续拾取为等待元素。',
      detail: text ? `悬停目标文本：${text.slice(0, 80)}` : '',
      actions: ['悬停目标', '悬停后等待元素', '菜单二次点击'],
      warnings: [],
      confidence: 'medium',
    })
  }

  if (node.type === 'trigger-event') {
    return makeInsight({
      recommendedTargetKey: targetByKey('selector'),
      primary: looksLikeOptionElement(tagName, role, attributes) || selectorResultLooksClickable(result) ? '当前元素适合触发 click/change/input 等事件。' : '当前元素可写入事件触发目标，请根据页面行为选择事件类型。',
      detail: tagName ? `标签：${tagName}${role ? ` / role=${role}` : ''}` : '',
      actions: ['click', 'input/change', 'mouseenter', 'keydown'],
      warnings: [],
      confidence: 'medium',
    })
  }

  if (node.type === 'press-key') {
    const focusable = ['input', 'textarea', 'select', 'button', 'a'].includes(tagName) || attributes.tabindex !== undefined || role === 'textbox'
    return makeInsight({
      recommendedTargetKey: targetByKey('selector'),
      primary: focusable ? '当前元素看起来可聚焦，可作为按键目标。' : '当前元素不一定可聚焦，运行时可能需要先点击或改用可聚焦子元素。',
      detail: tagName ? `标签：${tagName}` : '',
      actions: ['聚焦后按键', '组合键', '输入框快捷键'],
      warnings: focusable ? [] : ['非可聚焦元素可能收不到键盘事件，建议拾取 input/textarea/contenteditable 或带 tabindex 的元素。'],
      confidence: focusable ? 'high' : 'low',
    })
  }

  if (node.type === 'take-screenshot') {
    return makeInsight({
      recommendedTargetKey: targetByKey('selector'),
      primary: '当前元素可作为元素截图范围；如果要截完整页面，请在截图节点配置中选择全页截图。',
      detail: result.boundingRect ? `范围：${selectorRectSummary(recordFromUnknown(result.boundingRect) as Record<string, number | string>)}` : '',
      actions: ['元素截图', '全页截图', '保存文件名'],
      warnings: [],
      confidence: 'medium',
    })
  }

  if (targets.length > 0) {
    return makeInsight({
      recommendedTargetKey: targets[0].key,
      primary: `当前拾取结果可回填到「${targets[0].label}」。`,
      detail: text ? `文本预览：${text.slice(0, 80)}` : '',
      actions: targets.slice(0, 4).map(target => target.label),
      warnings: [],
      confidence: 'medium',
    })
  }

  return null
}

function looksLikeOptionElement(tagName: string, role: string, attributes: Record<string, unknown>): boolean {
  if (['button', 'option', 'select', 'input', 'a'].includes(tagName)) return true
  if (['button', 'option', 'radio', 'checkbox', 'tab', 'link'].includes(role)) return true
  return ['aria-selected', 'aria-checked', 'data-value', 'data-sku', 'data-id', 'title'].some(key => stringFromUnknown(attributes[key]).trim())
}

function selectorWriteTargetsForNode(node: WorkflowNode | null): SelectorWriteTarget[] {
  if (!node) return []
  const targets: SelectorWriteTarget[] = []
  if (node.type === 'event-click') {
    const waitSelectorTimeout = numberFromUnknown(node.config.waitSelectorTimeout, 15000)
    const collectPatch = {
      clickMode: 'collect-targets',
      poolId: stringFromUnknown(node.config.poolId) || 'clickTargets',
      waitForSelector: true,
      waitSelectorTimeout: waitSelectorTimeout > 0 ? waitSelectorTimeout : 15000,
      recoverTargetsFromContext: true,
      emptyTargetStrategy: 'continue',
    }
    targets.push(
      {
        key: 'selector',
        label: '单个点击选择器',
        findByKey: 'findBy',
        patch: { clickMode: 'single', waitForSelector: true },
        hint: '用于单个元素点击；回填后点击模式会切到 single。',
      },
      {
        key: 'itemSelector',
        label: '列表项选择器',
        findByKey: 'itemFindBy',
        patch: collectPatch,
        hint: '用于采集一组可点击对象；建议先用“识别列表项”获得稳定列表范围。',
      },
      {
        key: 'targetSelector',
        label: '列表点击目标选择器',
        findByKey: 'targetFindBy',
        patch: collectPatch,
        hint: '用于定位每个列表项内部真正要点击的 a/button/可点击元素；回填后点击模式会切到 collect-targets。',
      },
    )
    return targets
  }
  if (node.type === 'forms') {
    targets.push({
      key: 'selector',
      label: '单个表单控件选择器',
      findByKey: 'findBy',
      patch: { waitForSelector: true },
      hint: '单个拾取会追加一个表单控件；列表拾取请在“已识别表单控件”中选择后回填。',
    })
    return targets
  }
  const isDynamicGetText = node.type === 'get-text' && configToText(node.config.captureMode || '').trim() === 'dynamic'
  if (isDynamicGetText) {
    targets.push(...dynamicCaptureSelectorWriteTargets(node))
  }
  const findByKey = 'findBy' in node.config ? 'findBy' : undefined
  const selectorPatch: Record<string, WorkflowNodeConfig> = {
    'take-screenshot': { type: 'element' },
    'save-assets': { type: 'element' },
    'switch-to': { windowType: 'iframe' },
  }
  const selectorLabels: Record<string, string> = {
    'take-screenshot': '截图元素选择器',
    'save-assets': '资源元素选择器',
    'switch-to': 'iframe 选择器',
    'press-key': '目标元素',
    'create-element': '目标选择器',
  }

  if ('selector' in node.config) {
    targets.push({
      key: 'selector',
      label: selectorLabels[node.type] || '主选择器',
      findByKey,
      patch: selectorPatch[node.type],
    })
  }
  if (node.type === 'hover-element' && 'waitAfterSelector' in node.config) {
    targets.push({
      key: 'waitAfterSelector',
      label: '悬停后等待元素',
      findByKey: 'waitAfterFindBy',
      hint: '用于等待悬停后出现的菜单、弹层或提示元素。',
    })
  }
  if ('elementSelector' in node.config) {
    targets.push({
      key: 'elementSelector',
      label: '循环元素选择器',
      findByKey,
      patch: node.type === 'loop-data' ? { loopThrough: 'elements' } : undefined,
    })
  }
  if ('actionElSelector' in node.config) {
    targets.push({ key: 'actionElSelector', label: '加载更多动作元素', findByKey, patch: { loadMoreAction: 'click' } })
  }

  return targets
}

export {
  looksLikeOptionElement,
  selectorAdapterConfidenceText,
  selectorAdapterInsightForNode,
  selectorWriteTargetsForNode,
}

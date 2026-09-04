import { useEffect, useState } from 'react'
import { MousePointer2, Save, Table2 } from 'lucide-react'
import { Badge, Button, FormItem, Input } from '../../../../../../shared/components'
import { RpaSelect as Select } from '../../ui/RpaSelect'
import type { ProtoRpaElementSelectorResult } from '../../../../../../shared/backend/client'
import { booleanOptions } from '../../editor/fieldModel'
import {
  configToBool,
  numberFromUnknown,
  recordFromUnknown,
  stringFromUnknown,
} from '../../model/configValue'
import type { WorkflowNode, WorkflowNodeConfig } from '../../model/types'
import { selectorElementExistsMatchCount, selectorElementExistsPreview } from '../conditionModel'
import { selectorPressKeyPreview } from '../targetModel'
import { SelectorInfoTile } from './SelectorPrimitives'

function SelectorPressKeyPanel({
  selectedNode,
  result,
  busy,
  onPickElement,
  onApplyToNode,
}: {
  selectedNode: WorkflowNode
  result: ProtoRpaElementSelectorResult | null
  busy: boolean
  onPickElement: () => void
  onApplyToNode: (patch: WorkflowNodeConfig) => void | Promise<void>
}) {
  const preview = result ? selectorPressKeyPreview(result) : recordFromUnknown(selectedNode.config.pressKeyPreview)
  const selector = stringFromUnknown(selectedNode.config.selector)
  const [keys, setKeys] = useState(stringFromUnknown(selectedNode.config.keys) || 'Enter')
  const [action, setAction] = useState(stringFromUnknown(selectedNode.config.action) || 'press-key')

  useEffect(() => {
    setKeys(stringFromUnknown(selectedNode.config.keys) || 'Enter')
    setAction(stringFromUnknown(selectedNode.config.action) || 'press-key')
  }, [selectedNode.id, result?.cssSelector, result?.xpath])

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">按键目标拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">识别输入框、textarea、contenteditable、按钮等可聚焦元素，并回填按键目标 selector。</div>
        </div>
        <Badge variant={configToBool(preview.focusable) ? 'success' : 'warning'}>{configToBool(preview.focusable) ? '可聚焦' : '可能不可聚焦'}</Badge>
      </div>
      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <SelectorInfoTile label="目标 selector" value={selector || '-'} />
          <SelectorInfoTile label="元素类型" value={stringFromUnknown(preview.kind) || '-'} />
          <SelectorInfoTile label="建议" value={stringFromUnknown(preview.suggestion) || '-'} />
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy}>
              <MousePointer2 className="h-3.5 w-3.5" />
              拾取按键目标
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode({ keys, action })} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              回填按键配置
            </Button>
          </div>
        </div>
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="动作">
              <Select value={action} onChange={event => setAction(event.target.value)} options={[
                { value: 'press-key', label: '按单个键' },
                { value: 'multiple-keys', label: '按组合/多个键' },
              ]} />
            </FormItem>
            <FormItem label="按键">
              <Input value={keys} onChange={event => setKeys(event.target.value)} placeholder="Enter / Ctrl+A" />
            </FormItem>
          </div>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            运行时会先 focus 目标元素再发送按键。若目标是自定义组件外壳，建议拾取内部 input/textarea/contenteditable。
          </div>
        </div>
      </div>
    </div>
  )
}

function SelectorLoopDataPanel({
  selectedNode,
  result,
  busy,
  onPickList,
  onApplyToNode,
}: {
  selectedNode: WorkflowNode
  result: ProtoRpaElementSelectorResult | null
  busy: boolean
  onPickList: () => void
  onApplyToNode: (patch: WorkflowNodeConfig) => void | Promise<void>
}) {
  const preview = recordFromUnknown(selectedNode.config.elementLoopPreview)
  const selector = stringFromUnknown(selectedNode.config.elementSelector)
  const listData = recordFromUnknown(result?.listData)
  const pickedCount = numberFromUnknown(listData.itemCount, selectorElementExistsMatchCount(result))
  const [loopId, setLoopId] = useState(stringFromUnknown(selectedNode.config.loopId) || 'items')
  const [maxLoop, setMaxLoop] = useState(stringFromUnknown(selectedNode.config.maxLoop) || '0')
  const [reverseLoop, setReverseLoop] = useState(configToBool(selectedNode.config.reverseLoop))

  useEffect(() => {
    setLoopId(stringFromUnknown(selectedNode.config.loopId) || 'items')
    setMaxLoop(stringFromUnknown(selectedNode.config.maxLoop) || '0')
    setReverseLoop(configToBool(selectedNode.config.reverseLoop))
  }, [selectedNode.id, result?.cssSelector, result?.xpath])

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">循环数据元素拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">把列表识别结果写入 loopThrough=elements，用页面元素作为循环数据源。</div>
        </div>
        <Badge variant={selector ? 'success' : 'warning'}>{selector ? '元素循环' : '未配置'}</Badge>
      </div>
      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <SelectorInfoTile label="元素 selector" value={selector || '-'} />
          <SelectorInfoTile label="已配置数量" value={String(numberFromUnknown(preview.itemCount, 0) || '-')} />
          <SelectorInfoTile label="当前拾取数量" value={String(pickedCount || '-')} />
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickList} disabled={busy}>
              <Table2 className="h-3.5 w-3.5" />
              识别元素列表
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode({ loopId, maxLoop, reverseLoop })} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              回填元素循环
            </Button>
          </div>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            运行时每轮会把当前元素作为循环上下文。后续与获取内容、点击元素配合时，可基于当前行/当前元素提取子内容。
          </div>
        </div>
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="Loop ID">
              <Input value={loopId} onChange={event => setLoopId(event.target.value)} />
            </FormItem>
            <FormItem label="最大循环次数">
              <Input value={maxLoop} onChange={event => setMaxLoop(event.target.value)} placeholder="0 表示不限制" />
            </FormItem>
          </div>
          <FormItem label="反向循环">
            <Select value={reverseLoop ? 'true' : 'false'} onChange={event => setReverseLoop(event.target.value === 'true')} options={booleanOptions} />
          </FormItem>
        </div>
      </div>
    </div>
  )
}

function SelectorScreenshotPanel({
  selectedNode,
  result,
  busy,
  onPickElement,
  onApplyToNode,
}: {
  selectedNode: WorkflowNode
  result: ProtoRpaElementSelectorResult | null
  busy: boolean
  onPickElement: () => void
  onApplyToNode: (patch: WorkflowNodeConfig) => void | Promise<void>
}) {
  const preview = result ? selectorElementExistsPreview(result) : recordFromUnknown(selectedNode.config.screenshotPreview)
  const [mode, setMode] = useState(configToBool(selectedNode.config.fullPage) ? 'full-page' : 'element')
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">截图范围拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">支持全页截图和元素截图，元素模式会回填 selector 并保存尺寸预览。</div>
        </div>
        <Badge variant={mode === 'full-page' ? 'info' : 'success'}>{mode === 'full-page' ? '全页截图' : '元素截图'}</Badge>
      </div>
      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <SelectorInfoTile label="元素 selector" value={stringFromUnknown(selectedNode.config.selector) || '-'} />
          <SelectorInfoTile label="元素尺寸" value={`${numberFromUnknown(recordFromUnknown(result?.boundingRect || {}).width, numberFromUnknown(recordFromUnknown(preview.boundingRect).width, 0)) || '-'} x ${numberFromUnknown(recordFromUnknown(result?.boundingRect || {}).height, numberFromUnknown(recordFromUnknown(preview.boundingRect).height, 0)) || '-'}`} />
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy || mode === 'full-page'}>
              <MousePointer2 className="h-3.5 w-3.5" />
              拾取截图元素
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode({ screenshotMode: mode })} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              回填截图配置
            </Button>
          </div>
        </div>
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <FormItem label="截图模式">
            <Select value={mode} onChange={event => setMode(event.target.value)} options={[
              { value: 'element', label: '元素截图' },
              { value: 'full-page', label: '全页截图' },
            ]} />
          </FormItem>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            元素截图适合验证码区域、商品图、表格区域；全页截图不需要 selector，会截取当前页面完整高度。
          </div>
        </div>
      </div>
    </div>
  )
}

function SelectorCreateElementPanel({
  selectedNode,
  result,
  busy,
  onPickElement,
  onApplyToNode,
}: {
  selectedNode: WorkflowNode
  result: ProtoRpaElementSelectorResult | null
  busy: boolean
  onPickElement: () => void
  onApplyToNode: (patch: WorkflowNodeConfig) => void | Promise<void>
}) {
  const preview = result ? selectorElementExistsPreview(result) : recordFromUnknown(selectedNode.config.createElementPreview)
  const selector = stringFromUnknown(selectedNode.config.selector)
  const [insertAt, setInsertAt] = useState(stringFromUnknown(selectedNode.config.insertAt) || 'after')
  useEffect(() => {
    setInsertAt(stringFromUnknown(selectedNode.config.insertAt) || 'after')
  }, [selectedNode.id, result?.cssSelector, result?.xpath])
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">创建元素插入锚点拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">拾取要插入前后、替换或作为相邻节点的目标元素，并保存稳定性预览。</div>
        </div>
        <Badge variant={selector ? 'success' : 'warning'}>{selector ? '已配置锚点' : '未配置'}</Badge>
      </div>
      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <SelectorInfoTile label="锚点 selector" value={selector || '-'} />
          <SelectorInfoTile label="标签" value={stringFromUnknown(preview.tagName) || '-'} />
          <SelectorInfoTile label="匹配数量" value={String(numberFromUnknown(preview.count, 0) || '-')} />
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy}>
              <MousePointer2 className="h-3.5 w-3.5" />
              拾取插入锚点
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode({ insertAt })} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              回填创建元素配置
            </Button>
          </div>
        </div>
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <FormItem label="插入方式">
            <Select value={insertAt} onChange={event => setInsertAt(event.target.value)} options={[
              { value: 'before', label: '插入到目标前' },
              { value: 'after', label: '插入到目标后' },
              { value: 'prev-sibling', label: '作为前一个兄弟节点' },
              { value: 'next-sibling', label: '作为后一个兄弟节点' },
              { value: 'replace', label: '替换目标元素' },
            ]} />
          </FormItem>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            如果匹配数量大于 1，运行时可能插入到第一个匹配元素附近；建议优先选择唯一稳定的 id、data-testid 或结构清晰的锚点。
          </div>
        </div>
      </div>
    </div>
  )
}

export {
  SelectorCreateElementPanel,
  SelectorLoopDataPanel,
  SelectorPressKeyPanel,
  SelectorScreenshotPanel,
}

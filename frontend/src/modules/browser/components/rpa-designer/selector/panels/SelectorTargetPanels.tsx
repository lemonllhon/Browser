import { useEffect, useState } from 'react'
import { MousePointer2, Save } from 'lucide-react'
import { Badge, Button, FormItem, Input } from '../../../../../../shared/components'
import { RpaSelect as Select } from '../../ui/RpaSelect'
import type {
  ProtoRpaElementSelectorPathSegment,
  ProtoRpaElementSelectorResult,
} from '../../../../../../shared/backend/client'
import { booleanOptions, millisecondsSummary } from '../../editor/fieldModel'
import {
  configArray,
  configToBool,
  numberFromUnknown,
  recordFromUnknown,
  stringFromUnknown,
} from '../../model/configValue'
import type { WorkflowNode, WorkflowNodeConfig } from '../../model/types'
import {
  selectorFrameCandidates,
  selectorResourceCandidates,
  selectorUploadCandidates,
} from '../targetModel'
import { SelectorInfoTile } from './SelectorPrimitives'

function SelectorSwitchToPanel({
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
  const configuredPreview = recordFromUnknown(selectedNode.config.framePreview)
  const candidates = result ? selectorFrameCandidates(result) : []
  const selector = stringFromUnknown(selectedNode.config.selector)
  const [candidateId, setCandidateId] = useState(candidates[0]?.id || 'picked-frame')
  const selectedCandidate = candidates.find(item => item.id === candidateId) || candidates[0] || null
  const framePath = result?.framePath || configArray<ProtoRpaElementSelectorPathSegment>(configuredPreview.framePath)

  useEffect(() => {
    const nextCandidates = result ? selectorFrameCandidates(result) : []
    setCandidateId(nextCandidates[0]?.id || 'picked-frame')
  }, [result?.cssSelector, result?.xpath, selectedNode.id])

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">切换框架拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">校验 iframe/frame，支持从当前 iframe 或拾取结果的 Frame 路径回填。</div>
        </div>
        <Badge variant={selector ? 'success' : 'warning'}>{selector ? 'iframe 已配置' : '未配置'}</Badge>
      </div>

      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div>
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">iframe selector</div>
            <Input className="mt-2" value={selector} readOnly placeholder="拾取后写入 selector" />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy}>
              <MousePointer2 className="h-3.5 w-3.5" />
              拾取 iframe
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode({ frameCandidateId: candidateId })} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              回填框架配置
            </Button>
          </div>
          <div className="grid gap-2 text-xs sm:grid-cols-2">
            <SelectorInfoTile label="当前标签" value={stringFromUnknown(result?.tagName) || '-'} />
            <SelectorInfoTile label="Frame 层级" value={String(framePath.length)} />
            <SelectorInfoTile label="候选数量" value={String(candidates.length || '-')} />
            <SelectorInfoTile label="来源" value={selectedCandidate?.source === 'path' ? 'Frame 路径' : '当前拾取'} />
          </div>
        </div>

        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <FormItem label="iframe 候选">
            {candidates.length > 0 ? (
              <Select value={selectedCandidate?.id || candidateId} onChange={event => setCandidateId(event.target.value)} options={candidates.map(item => ({ value: item.id, label: item.label }))} />
            ) : (
              <Input value="" readOnly placeholder="请先拾取 iframe 或 iframe 内元素" />
            )}
          </FormItem>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3 text-xs leading-5 text-[var(--color-text-muted)]">
            <div className="font-medium text-[var(--color-text-secondary)]">Frame 预览</div>
            <div className="mt-2 break-all">selector：{selectedCandidate?.selector || selector || '-'}</div>
            <div className="mt-1 break-all">src：{selectedCandidate?.src || stringFromUnknown(configuredPreview.src) || '-'}</div>
            <div className="mt-1 break-all">frameUrl：{selectedCandidate?.frameUrl || stringFromUnknown(configuredPreview.frameUrl) || '-'}</div>
          </div>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            如果你已经在 iframe 内部拾取了元素，可以选择 Frame 路径候选；如果页面跨域导致无法进入 iframe，请先拾取 iframe 标签本身。
          </div>
        </div>
      </div>
    </div>
  )
}

function SelectorUploadFilePanel({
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
  const configuredPreview = recordFromUnknown(selectedNode.config.uploadPreview)
  const candidates = result ? selectorUploadCandidates(result) : []
  const selector = stringFromUnknown(selectedNode.config.selector)
  const [candidateId, setCandidateId] = useState(candidates[0]?.id || 'picked-file')
  const selectedCandidate = candidates.find(item => item.id === candidateId) || candidates[0] || null

  useEffect(() => {
    const nextCandidates = result ? selectorUploadCandidates(result) : []
    setCandidateId(nextCandidates[0]?.id || 'picked-file')
  }, [result?.cssSelector, result?.xpath, selectedNode.id])

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">上传文件控件拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">校验 input[type=file]，支持从父容器下钻到子级文件 input。</div>
        </div>
        <Badge variant={selector ? 'success' : 'warning'}>{selector ? '已配置' : '未配置'}</Badge>
      </div>

      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div>
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">上传控件 selector</div>
            <Input className="mt-2" value={selector} readOnly placeholder="拾取后写入 selector" />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy}>
              <MousePointer2 className="h-3.5 w-3.5" />
              拾取上传控件
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode({ uploadCandidateId: candidateId })} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              回填上传配置
            </Button>
          </div>
          <div className="grid gap-2 text-xs sm:grid-cols-2">
            <SelectorInfoTile label="候选数量" value={String(candidates.length || '-')} />
            <SelectorInfoTile label="accept" value={selectedCandidate?.accept || stringFromUnknown(configuredPreview.accept) || '-'} />
            <SelectorInfoTile label="multiple" value={String(selectedCandidate?.multiple ?? configToBool(configuredPreview.multiple))} />
            <SelectorInfoTile label="隐藏控件" value={String(selectedCandidate?.hidden ?? configToBool(configuredPreview.hidden))} />
          </div>
        </div>

        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <FormItem label="上传控件候选">
            {candidates.length > 0 ? (
              <Select value={selectedCandidate?.id || candidateId} onChange={event => setCandidateId(event.target.value)} options={candidates.map(item => ({ value: item.id, label: item.label }))} />
            ) : (
              <Input value="" readOnly placeholder="请先拾取 input[type=file] 或包含它的容器" />
            )}
          </FormItem>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3 text-xs leading-5 text-[var(--color-text-muted)]">
            <div className="font-medium text-[var(--color-text-secondary)]">预览</div>
            <div className="mt-2 break-all">selector：{selectedCandidate?.selector || selector || '-'}</div>
            <div className="mt-1">accept：{selectedCandidate?.accept || stringFromUnknown(configuredPreview.accept) || '-'}</div>
            <div className="mt-1">multiple：{String(selectedCandidate?.multiple ?? configToBool(configuredPreview.multiple))}</div>
          </div>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            如果页面只有 label 或按钮代理上传，优先拾取它内部或关联的真实 input[type=file]。当前运行器会查找目标本身或目标内部的 file input。
          </div>
        </div>
      </div>
    </div>
  )
}

function SelectorHoverElementPanel({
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
  const selector = stringFromUnknown(selectedNode.config.selector)
  const waitAfterSelector = stringFromUnknown(selectedNode.config.waitAfterSelector)
  const [writeTarget, setWriteTarget] = useState<'target' | 'wait-after'>('target')
  const [waitAfterTimeout, setWaitAfterTimeout] = useState(String(numberFromUnknown(selectedNode.config.waitAfterTimeout, 3000)))
  const [waitAfterRequired, setWaitAfterRequired] = useState(selectedNode.config.waitAfterRequired === undefined ? true : configToBool(selectedNode.config.waitAfterRequired))
  const attributes = result?.attributes || {}
  const role = stringFromUnknown(attributes.role)
  const hasPopup = stringFromUnknown(attributes['aria-haspopup'])

  useEffect(() => {
    setWaitAfterTimeout(String(numberFromUnknown(selectedNode.config.waitAfterTimeout, 3000)))
    setWaitAfterRequired(selectedNode.config.waitAfterRequired === undefined ? true : configToBool(selectedNode.config.waitAfterRequired))
  }, [selectedNode.id, result?.cssSelector, result?.xpath])

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">悬停元素拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">可分别回填悬停目标，以及悬停后应等待出现的菜单、弹层或 tooltip。</div>
        </div>
        <Badge variant={waitAfterSelector ? 'info' : selector ? 'success' : 'warning'}>{waitAfterSelector ? '含等待元素' : selector ? '已配置目标' : '未配置'}</Badge>
      </div>

      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <SelectorInfoTile label="悬停目标" value={selector || '-'} />
          <SelectorInfoTile label="等待元素" value={waitAfterSelector || '-'} />
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy}>
              <MousePointer2 className="h-3.5 w-3.5" />
              开始拾取
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode({ hoverWriteTarget: writeTarget, waitAfterTimeout, waitAfterRequired })} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              回填悬停配置
            </Button>
          </div>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            {hasPopup || role.includes('menu') ? '当前元素像菜单/弹层触发器，建议回填为悬停目标后，再拾取弹出的面板作为等待元素。' : '如果悬停后会出现下拉菜单或提示层，请先回填悬停目标，再在页面弹出后拾取等待元素。'}
          </div>
        </div>

        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <FormItem label="本次回填到">
            <Select value={writeTarget} onChange={event => setWriteTarget(event.target.value as 'target' | 'wait-after')} options={[
              { value: 'target', label: '悬停目标 selector' },
              { value: 'wait-after', label: '悬停后等待元素' },
            ]} />
          </FormItem>
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="等待超时毫秒">
              <div className="space-y-1">
                <Input value={waitAfterTimeout} onChange={event => setWaitAfterTimeout(event.target.value)} />
                <div className="text-xs leading-4 text-[var(--color-text-muted)]">{millisecondsSummary(waitAfterTimeout)}</div>
              </div>
            </FormItem>
            <FormItem label="等待失败终止">
              <Select value={waitAfterRequired ? 'true' : 'false'} onChange={event => setWaitAfterRequired(event.target.value === 'true')} options={booleanOptions} />
            </FormItem>
          </div>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3 text-xs leading-5 text-[var(--color-text-muted)]">
            <div className="font-medium text-[var(--color-text-secondary)]">当前拾取预览</div>
            <div className="mt-2 break-all">selector：{result?.cssSelector || result?.xpath || '-'}</div>
            <div className="mt-1">标签：{result?.tagName || '-'}</div>
            <div className="mt-1 break-words">文本：{result?.text || '-'}</div>
          </div>
        </div>
      </div>
    </div>
  )
}

function SelectorSaveAssetsPanel({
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
  const configuredPreview = recordFromUnknown(selectedNode.config.resourcePreview)
  const candidates = result ? selectorResourceCandidates(result) : []
  const selector = stringFromUnknown(selectedNode.config.selector)
  const [candidateId, setCandidateId] = useState(candidates[0]?.id || 'picked-resource')
  const selectedCandidate = candidates.find(item => item.id === candidateId) || candidates[0] || null

  useEffect(() => {
    const nextCandidates = result ? selectorResourceCandidates(result) : []
    setCandidateId(nextCandidates[0]?.id || 'picked-resource')
  }, [result?.cssSelector, result?.xpath, selectedNode.id])

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">保存资源拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">识别图片、链接、视频、source 和 background-image 资源，并回填资源元素 selector。</div>
        </div>
        <Badge variant={selector ? 'success' : 'warning'}>{selector ? '已配置' : '未配置'}</Badge>
      </div>

      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <SelectorInfoTile label="资源 selector" value={selector || '-'} />
          <SelectorInfoTile label="候选数量" value={String(candidates.length || '-')} />
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy}>
              <MousePointer2 className="h-3.5 w-3.5" />
              拾取资源元素
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode({ resourceCandidateId: candidateId })} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              回填资源配置
            </Button>
          </div>
        </div>

        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <FormItem label="资源候选">
            {candidates.length > 0 ? (
              <Select value={selectedCandidate?.id || candidateId} onChange={event => setCandidateId(event.target.value)} options={candidates.map(item => ({ value: item.id, label: item.label }))} />
            ) : (
              <Input value="" readOnly placeholder="请先拾取资源元素或包含资源的容器" />
            )}
          </FormItem>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3 text-xs leading-5 text-[var(--color-text-muted)]">
            <div className="font-medium text-[var(--color-text-secondary)]">资源预览</div>
            <div className="mt-2 break-all">url：{selectedCandidate?.url || stringFromUnknown(configuredPreview.url) || '-'}</div>
            <div className="mt-1">类型：{selectedCandidate?.resourceKind || stringFromUnknown(configuredPreview.kind) || '-'}</div>
            <div className="mt-1 break-all">selector：{selectedCandidate?.selector || selector || '-'}</div>
          </div>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            如果拾取的是商品卡片或图片容器，请在候选里选择内部 img/source/a 资源；背景图会从 style 的 background-image 中识别。
          </div>
        </div>
      </div>
    </div>
  )
}

export {
  SelectorHoverElementPanel,
  SelectorSaveAssetsPanel,
  SelectorSwitchToPanel,
  SelectorUploadFilePanel,
}

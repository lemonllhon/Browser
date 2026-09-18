import { AlertTriangle, CheckCircle2, Code2, MousePointer2 } from 'lucide-react'
import { Badge, Button, FormItem } from '../../../../../../shared/components'
import { RpaSelect as Select } from '../../ui/RpaSelect'
import type { ProtoRpaElementSelectorResult } from '../../../../../../shared/backend/client'
import type { WorkflowNode } from '../../model/types'
import { selectorAdapterConfidenceText } from '../adapterRegistry'
import { selectorFormControls } from '../elementModel'
import type {
  SelectorAdapterInsight,
  SelectorRepairCandidate,
  SelectorValueKind,
  SelectorWriteTarget,
} from '../types'
import {
  formatRectValue,
  selectorStabilityBadgeVariant,
  selectorStabilityFromScore,
  selectorStabilityText,
} from '../viewModel'
import {
  KeyValueList,
  SelectorActionPanel,
  SelectorCandidateList,
  SelectorCopyLine,
  SelectorPathPanel,
} from './SelectorPrimitives'

function SelectorResultPanel({
  result,
  selectedNode,
  selectedNodeLabel,
  repair,
  targets,
  selectedTargetKey,
  insight,
  onTargetChange,
  onCopy,
  onApplySelector,
}: {
  result: ProtoRpaElementSelectorResult | null
  selectedNode: WorkflowNode | null
  selectedNodeLabel: string
  repair: SelectorRepairCandidate | null
  targets: SelectorWriteTarget[]
  selectedTargetKey: string
  insight: SelectorAdapterInsight | null
  onTargetChange: (key: string) => void
  onCopy: (value: string, label: string) => Promise<void>
  onApplySelector: (kind: SelectorValueKind, selector?: string) => void
}) {
  if (!result) {
    return (
      <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-8 text-center">
        <MousePointer2 className="mx-auto h-8 w-8 text-[var(--color-accent)]" />
        <h3 className="mt-3 text-sm font-semibold text-[var(--color-text-primary)]">等待拾取结果</h3>
        <p className="mt-2 text-sm text-[var(--color-text-muted)]">CSS、XPath、文本和属性会在这里回填。</p>
      </div>
    )
  }

  const attributeEntries = Object.entries(result.attributes || {})
  const rectEntries = Object.entries(result.boundingRect || {})

  return (
    <div className="space-y-3 rounded-lg border border-[var(--color-border-default)] p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">{result.tagName || 'element'}</div>
            <Badge variant={selectorStabilityBadgeVariant(selectorStabilityFromScore(result.stabilityScore))}>
              {selectorStabilityText(selectorStabilityFromScore(result.stabilityScore))} {result.stabilityScore || 0}
            </Badge>
          </div>
          <div className="mt-1 max-w-full truncate text-xs text-[var(--color-text-muted)]" title={result.pageUrl}>
            {result.pageTitle || result.pageUrl || '-'}
          </div>
          {result.targetId || result.coordinateSpace ? (
            <div className="mt-1 max-w-full truncate text-[11px] text-[var(--color-text-muted)]" title={result.targetUrl || result.pageUrl}>
              {result.targetType || 'page'} / {result.coordinateSpace || 'page-viewport'}{result.targetTitle ? ` / ${result.targetTitle}` : ''}
            </div>
          ) : null}
        </div>
        <Badge variant="success">已拾取</Badge>
      </div>

      <SelectorWriteBackPanel
        result={result}
        selectedNode={selectedNode}
        selectedNodeLabel={selectedNodeLabel}
        repair={repair}
        targets={targets}
        selectedTargetKey={selectedTargetKey}
        insight={insight}
        onTargetChange={onTargetChange}
        onApplySelector={onApplySelector}
      />

      <SelectorCopyLine label="CSS Selector" value={result.cssSelector} onCopy={onCopy} />
      <SelectorCopyLine label="XPath" value={result.xpath} onCopy={onCopy} />
      <SelectorPathPanel title="Frame 路径" emptyText="主页面" segments={result.framePath || []} />
      <SelectorPathPanel title="Shadow DOM 路径" emptyText="未进入 Shadow DOM" segments={result.shadowPath || []} />
      <SelectorActionPanel action={result.selectorAction || {}} />
      <SelectorCandidateList candidates={result.selectorCandidates || []} onCopy={onCopy} onApplySelector={onApplySelector} />

      <div className="rounded-lg bg-[var(--color-bg-surface)] p-3">
        <div className="text-xs font-medium text-[var(--color-text-secondary)]">文本</div>
        <div className="mt-1 max-h-24 overflow-auto whitespace-pre-wrap break-words text-xs leading-5 text-[var(--color-text-primary)]">
          {result.text || '-'}
        </div>
      </div>

      <div className="grid gap-3 lg:grid-cols-2">
        <KeyValueList title="属性" entries={attributeEntries} />
        <KeyValueList title="位置" entries={rectEntries.map(([key, value]) => [key, formatRectValue(value)] as [string, string])} />
      </div>
    </div>
  )
}

function SelectorWriteBackPanel({
  result,
  selectedNode,
  selectedNodeLabel,
  repair,
  targets,
  selectedTargetKey,
  insight,
  onTargetChange,
  onApplySelector,
}: {
  result: ProtoRpaElementSelectorResult
  selectedNode: WorkflowNode | null
  selectedNodeLabel: string
  repair: SelectorRepairCandidate | null
  targets: SelectorWriteTarget[]
  selectedTargetKey: string
  insight: SelectorAdapterInsight | null
  onTargetChange: (key: string) => void
  onApplySelector: (kind: SelectorValueKind, selector?: string) => void
}) {
  const selectedTarget = targets.find(target => target.key === selectedTargetKey) || targets[0] || null
  const targetOptions = targets.map(target => ({ value: target.key, label: target.label }))
  const recommendedTarget = insight?.recommendedTargetKey ? targets.find(target => target.key === insight.recommendedTargetKey) : null
  const isFormList = selectedNode?.type === 'forms' && (result.listData?.mode === 'form-controls' || selectorFormControls(result).length > 0)

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="text-xs font-medium text-[var(--color-text-secondary)]">回填到当前节点</div>
          <div className="mt-1 truncate text-sm font-semibold text-[var(--color-text-primary)]">
            {selectedNode ? `${selectedNodeLabel || selectedNode.label || selectedNode.type} / ${selectedNode.type}` : '未选择节点'}
          </div>
        </div>
        {selectedNode && selectedTarget ? <Badge variant="info">{isFormList ? '表单控件列表' : selectedTarget.label}</Badge> : <Badge variant="warning">待选择</Badge>}
      </div>

      {selectedNode && selectedTarget ? (
        <div className="mt-3 space-y-3">
          {repair ? (
            <div className="rounded-md border border-[var(--color-warning)]/30 bg-[var(--color-warning)]/10 px-3 py-2 text-xs leading-5 text-[var(--color-text-secondary)]">
              <div className="font-medium text-[var(--color-text-primary)]">正在修复失败步骤：{repair.nodeLabel || repair.nodeId}</div>
              <div className="mt-1 truncate" title={repair.selector}>原选择器：{repair.findBy} / {repair.selectorKey} / {repair.selector}</div>
            </div>
          ) : null}
          {insight ? (
            <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--color-text-primary)]">
                    <CheckCircle2 className="h-3.5 w-3.5 text-[var(--color-success)]" />
                    节点适配建议
                  </div>
                  <div className="mt-1 text-xs leading-5 text-[var(--color-text-secondary)]">{insight.primary}</div>
                  {insight.detail ? <div className="mt-1 text-[11px] leading-5 text-[var(--color-text-muted)]">{insight.detail}</div> : null}
                </div>
                {recommendedTarget ? <Badge variant="info">推荐：{recommendedTarget.label}</Badge> : <Badge variant="default">{selectorAdapterConfidenceText(insight.confidence)}</Badge>}
              </div>
              {insight.actions.length > 0 ? (
                <div className="mt-2 flex flex-wrap gap-1.5">
                  {insight.actions.slice(0, 4).map(action => (
                    <span key={action} className="rounded border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-0.5 text-[11px] text-[var(--color-text-secondary)]">
                      {action}
                    </span>
                  ))}
                </div>
              ) : null}
              {insight.warnings.length > 0 ? (
                <div className="mt-2 space-y-1">
                  {insight.warnings.slice(0, 3).map(warning => (
                    <div key={warning} className="flex gap-1.5 text-[11px] leading-5 text-[var(--color-warning)]">
                      <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                      <span>{warning}</span>
                    </div>
                  ))}
                </div>
              ) : null}
            </div>
          ) : null}
          {targets.length > 1 ? (
            <FormItem label="写入字段">
              <Select value={selectedTarget.key} onChange={event => onTargetChange(event.target.value)} options={targetOptions} />
            </FormItem>
          ) : null}
          {selectedTarget.hint ? (
            <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
              {selectedTarget.hint}
            </div>
          ) : null}
          <div className="grid gap-2 sm:grid-cols-2">
            <Button size="sm" variant="secondary" onClick={() => onApplySelector('cssSelector')} disabled={!result.cssSelector}>
              <MousePointer2 className="h-3.5 w-3.5" />
              回填 CSS Selector
            </Button>
            <Button size="sm" variant="secondary" onClick={() => onApplySelector('xpath')} disabled={!result.xpath}>
              <Code2 className="h-3.5 w-3.5" />
              回填 XPath
            </Button>
          </div>
          <div className="text-xs leading-5 text-[var(--color-text-muted)]">
            回填后会更新当前选择的配置字段；选择 XPath 时会同步写入对应查找方式。
          </div>
        </div>
      ) : (
        <div className="mt-3 rounded-md border border-dashed border-[var(--color-border-default)] px-3 py-3 text-xs leading-5 text-[var(--color-text-muted)]">
          请先回到工作流画布选择一个带选择器配置的节点，例如点击元素、获取内容、表单、悬停元素、上传文件、元素存在或循环元素。
        </div>
      )}
    </div>
  )
}

export { SelectorResultPanel, SelectorWriteBackPanel }

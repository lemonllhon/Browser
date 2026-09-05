import { Bot, Camera, Play, RotateCw, Square } from 'lucide-react'
import { Badge, Button, Switch } from '../../../shared/components'
import type { RpaRepairState } from './useRpaRepair'
import { AssistantImagePicker } from './AssistantImagePicker'
import type { RpaAssistantAttachmentsController } from './useRpaAssistantAttachments'

const CATEGORY_TEXT: Record<string, string> = {
  selector_missing: '选择器缺失', selector_ambiguous: '选择器歧义', selector_stale: '选择器失效', timeout: '超时',
  navigation: '导航失败', assertion_condition: '断言或条件失败', input_config: '输入或配置错误',
  provider_independent_runtime: '运行时失败', policy: '策略拒绝', cancellation: '已取消', unsupported: '不支持修复',
}

export function RepairFailureView({ state, imagePolicy = 'ask', attachments, onStart, onRetry, onCancel, onScreenshotChange, onFullRerun, onResume }: {
  state: RpaRepairState
  imagePolicy?: 'ask' | 'always' | 'never'
  attachments?: RpaAssistantAttachmentsController
  onStart: () => void
	onRetry?: () => void
  onCancel: () => void
  onScreenshotChange: (enabled: boolean) => void
  onFullRerun: () => void
  onResume: () => void
}) {
  if (state.phase === 'idle') return null
  const preview = state.preview
  return (
    <div className="mt-2 space-y-3 border-l-2 border-[var(--color-accent)] pl-3" data-rpa-repair-view="true">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs font-semibold text-[var(--color-text-primary)]"><Bot className="h-3.5 w-3.5" />AI 修复</div>
        {preview ? <Badge variant={preview.exhausted ? 'error' : 'info'}>{preview.attemptsUsed}/{preview.attemptsMaximum}</Badge> : null}
      </div>
      {state.phase === 'previewing' ? <p className="text-xs text-[var(--color-text-muted)]">正在生成后端修复范围</p> : null}
      {preview ? (
        <>
          <div className="flex flex-wrap gap-2 text-xs"><Badge variant="warning">{CATEGORY_TEXT[preview.category] || preview.category}</Badge><span className="text-[var(--color-text-muted)]">范围只读 · {preview.scope.allowedNodeIds.length} 节点 · {preview.scope.allowedEdgeIds.length} 连线</span></div>
          <div className="space-y-1 text-xs text-[var(--color-text-secondary)]">
            <div className="break-all font-mono text-[11px] text-[var(--color-text-muted)]">{preview.scope.scopeId}</div>
			<div>节点：{preview.scope.allowedNodeIds.join(', ') || '-'}</div>
			<div>连线：{preview.scope.allowedEdgeIds.join(', ') || '-'}</div>
			<div>操作：{preview.scope.operationKinds.join(', ') || '-'}</div>
			<div>附着边界：{preview.scope.attachmentBoundaries.map(item => `${item.sourceNodeId}->${item.targetNodeId}${item.edgeId ? ` (${item.edgeId})` : ''}`).join(', ') || '-'}</div>
            <div>可写路径：{Object.values(preview.scope.writablePaths).flat().join(', ') || '-'}</div>
			<div>新节点路径：{Object.entries(preview.scope.allowedNewNodePaths).map(([type, paths]) => `${type}: ${paths.join(', ')}`).join(' / ') || '-'}</div>
            <div>证据：{preview.evidence.categories.join(' / ')}</div>
            <div>{preview.evidence.contextBytes} bytes · {preview.evidence.redactionCount} 处脱敏</div>
          </div>
          {state.phase === 'ready' && !preview.exhausted && attachments ? <AssistantImagePicker attachments={attachments} disabled={imagePolicy === 'never'} maximum={4 - (preview.screenshotAvailable !== false && (imagePolicy === 'always' || imagePolicy === 'ask' && state.includeScreenshot) ? 1 : 0)} /> : null}
          {state.phase === 'ready' && !preview.exhausted ? <div className="flex flex-wrap items-center justify-between gap-2"><div className="flex items-center gap-2 text-xs text-[var(--color-text-secondary)]"><Camera className="h-3.5 w-3.5" />{preview.screenshotAvailable === false ? '当前截图不可用' : imagePolicy === 'always' ? '截图将自动授权' : imagePolicy === 'never' ? '截图发送已关闭' : '本次截图授权'}<Switch ariaLabel="本次修复允许截图" checked={preview.screenshotAvailable !== false && (imagePolicy === 'always' || imagePolicy === 'ask' && state.includeScreenshot)} disabled={preview.screenshotAvailable === false || imagePolicy !== 'ask'} onChange={onScreenshotChange} /></div><Button size="sm" onClick={onStart}><Bot className="h-3.5 w-3.5" />生成修复</Button></div> : null}
          {preview.exhausted ? <p className="text-xs text-[var(--color-error)]">AI 修复次数已用尽，请使用手动选择器或编辑工作流。</p> : null}
        </>
      ) : null}
      {state.phase === 'repairing' ? <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--color-text-secondary)]"><span>正在生成第 {(preview?.attemptsUsed || 0) + 1} 次修复；此时取消会消耗本次机会。</span><Button size="sm" variant="danger" onClick={onCancel}><Square className="h-3.5 w-3.5" />取消</Button></div> : null}
      {state.phase === 'admission' ? <p className="text-xs text-[var(--color-text-secondary)]">修复草稿已进入现有预览；应用后仍需显式选择运行方式。</p> : null}
      {state.phase === 'applied' ? <div className="space-y-2"><p className="text-xs text-[var(--color-text-secondary)]">修复已应用但尚未运行。请选择完整重跑，或在 checkpoint 安全时从失败节点继续。</p><div className="flex flex-wrap gap-2"><Button size="sm" onClick={onFullRerun}><Play className="h-3.5 w-3.5" />完整重跑</Button>{state.recovery?.resumeSafe ? <Button size="sm" variant="secondary" onClick={onResume}><RotateCw className="h-3.5 w-3.5" />从安全 checkpoint 继续</Button> : null}</div>{state.recovery && !state.recovery.resumeSafe && state.recovery.resumeReasons.length > 0 ? <p className="text-xs text-[var(--color-warning)]">Checkpoint 不可安全恢复：{state.recovery.resumeReasons.join('；')}</p> : null}</div> : null}
      {state.phase === 'cancelled' ? <div className="flex flex-wrap items-center justify-between gap-2"><p className="text-xs text-[var(--color-warning)]">修复已取消，本次机会已消耗。</p>{preview && !preview.exhausted ? <Button size="sm" variant="secondary" onClick={onRetry || onStart}><Bot className="h-3.5 w-3.5" />刷新范围</Button> : null}</div> : null}
      {state.phase === 'error' ? <div className="space-y-2"><p className="break-words text-xs text-[var(--color-error)]">{state.error}</p>{preview && !preview.exhausted ? <Button size="sm" variant="secondary" onClick={onRetry || onStart}><Bot className="h-3.5 w-3.5" />刷新范围</Button> : null}</div> : null}
    </div>
  )
}

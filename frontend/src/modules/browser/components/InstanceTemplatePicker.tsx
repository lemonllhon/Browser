import { Badge, Button } from '../../../shared/components'
import type { RpaInstanceTemplate } from '../../../shared/ipc/rpaInstanceTemplates'

type Props = {
  templates: RpaInstanceTemplate[]
  selectedIds: string[]
  onChange: (ids: string[]) => void
  onManage: () => void
}

export function InstanceTemplatePicker({ templates, selectedIds, onChange, onManage }: Props) {
  const missingIds = selectedIds.filter(id => !templates.some(template => template.templateId === id))
  function toggle(id: string) {
    onChange(selectedIds.includes(id) ? selectedIds.filter(value => value !== id) : [...selectedIds, id])
  }
  return <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)]" role="group" aria-label="实例模板列表">
    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-muted)] px-3 py-2">
      <span className="text-xs text-[var(--color-text-muted)]">已选 {selectedIds.length} 个模板，每个模板新建 1 个实例</span>
      <div className="flex items-center gap-2">
        <Button type="button" size="sm" variant="ghost" onClick={() => onChange([])} disabled={!selectedIds.length}>清空</Button>
        <Button type="button" size="sm" variant="secondary" onClick={() => onChange(templates.map(item => item.templateId))} disabled={!templates.length}>全选</Button>
      </div>
    </div>
    <div className="max-h-48 overflow-y-auto p-2">
      {templates.length === 0 && <p className="px-2 py-6 text-center text-sm text-[var(--color-text-muted)]">暂无实例模板，请先创建。</p>}
      <div className="grid gap-2 md:grid-cols-2">
        {templates.map(template => {
          const order = selectedIds.indexOf(template.templateId)
          return <label key={template.templateId} className="flex cursor-pointer items-center gap-3 rounded-lg border border-[var(--color-border-muted)] px-3 py-2 hover:bg-[var(--color-bg-muted)]">
            <input type="checkbox" aria-label={`选择模板 ${template.name}`} checked={order >= 0} onChange={() => toggle(template.templateId)} className="h-4 w-4 rounded border-[var(--color-border-default)]" />
            <span className="min-w-0 flex-1"><span className="block truncate text-sm text-[var(--color-text-primary)]">{template.name}</span><span className="block truncate text-xs text-[var(--color-text-muted)]">{template.remark || template.profile.profileName || '使用模板配置新建实例'}</span></span>
            {order >= 0 && <Badge variant="info" size="sm">{order + 1}</Badge>}
          </label>
        })}
        {missingIds.map(id => <label key={id} className="flex items-center gap-3 rounded-lg border border-[var(--color-warning)] px-3 py-2 text-xs text-[var(--color-warning)]">
          <input type="checkbox" aria-label={`移除缺失模板 ${id}`} checked onChange={() => toggle(id)} />模板已缺失，请取消选择：{id}
        </label>)}
      </div>
    </div>
    <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--color-border-muted)] px-3 py-2">
      <span className="text-xs text-[var(--color-text-muted)]">顺序运行时按勾选顺序执行，创建配置使用模板的最新保存版本。</span>
      <Button type="button" size="sm" variant="ghost" onClick={onManage}>管理实例模板</Button>
    </div>
  </div>
}

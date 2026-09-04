import { type KeyboardEvent as ReactKeyboardEvent } from 'react'
import { Code2, GitBranch, Plus, Trash2 } from 'lucide-react'
import { Button, FormItem, Input, Textarea } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import { configToText } from '../model/configValue'
import { makeShortID } from '../model/ids'
import { ReferenceInputField } from './EditorPrimitives'
import { booleanOptions, selectorFindOptions } from './fieldModel'
import { displayText } from './display'
import type { ConfigEditorContext } from './types'
import {
  conditionCompareOptions,
  conditionDraftPathsFromValue,
  conditionGroupsFromDraft,
  conditionPathsFromDraft,
  createConditionDraftGroup,
  createConditionDraftPath,
  createConditionDraftRule,
  type ConditionBuilderScope,
  type ConditionDraftGroup,
  type ConditionDraftPath,
  type ConditionDraftRule,
} from './conditionModel'

const conditionModeOptions = [
  { value: 'compare', label: '值比较' },
  { value: 'element', label: '元素状态' },
  { value: 'data-exists', label: '数据存在' },
  { value: 'code', label: '代码返回' },
]
const conditionLeftSourceOptions = [
  { value: 'value', label: '固定值 / 模板' },
  { value: 'variable', label: '变量' },
  { value: 'last', label: '上一步输出' },
  { value: 'element-text', label: '元素文本' },
  { value: 'element-attribute', label: '元素属性' },
  { value: 'element-count', label: '元素数量' },
]
const conditionElementTypeOptions = [
  { value: 'element#exists', label: '元素存在' },
  { value: 'element#notExists', label: '元素不存在' },
  { value: 'element#visible', label: '元素可见' },
  { value: 'element#visibleScreen', label: '元素在屏幕内可见' },
  { value: 'element#invisible', label: '元素不可见' },
  { value: 'element#text', label: '元素文本' },
  { value: 'element#attribute', label: '元素属性' },
]

export function CodeConfigField({
  value,
  language,
  rows,
  placeholder,
  error,
  onChange,
}: {
  value: unknown
  language: string
  rows: number
  placeholder?: string
  error?: boolean
  onChange: (value: string) => void
}) {
  const text = configToText(value)
  const lineCount = text ? text.split(/\r\n|\r|\n/).length : 1

  function handleKeyDown(event: ReactKeyboardEvent<HTMLTextAreaElement>) {
    if (event.key !== 'Tab') return
    event.preventDefault()
    const target = event.currentTarget
    const start = target.selectionStart
    const end = target.selectionEnd
    const nextValue = `${text.slice(0, start)}  ${text.slice(end)}`
    onChange(nextValue)
    window.requestAnimationFrame(() => {
      target.selectionStart = start + 2
      target.selectionEnd = start + 2
    })
  }

  return (
    <div className="overflow-hidden rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)]">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2">
        <div className="flex items-center gap-2 text-xs text-[var(--color-text-secondary)]">
          <Code2 className="h-3.5 w-3.5" />
          <span className="font-mono uppercase">{language}</span>
        </div>
        <div className="text-[11px] text-[var(--color-text-muted)]">{lineCount} 行 / {text.length} 字符</div>
      </div>
      <Textarea
        value={text}
        rows={rows}
        placeholder={placeholder ? displayText(placeholder) : undefined}
        error={error}
        spellCheck={false}
        className="rounded-none border-0 font-mono text-xs leading-5 focus:border-transparent focus:ring-0"
        onKeyDown={handleKeyDown}
        onChange={event => onChange(event.target.value)}
      />
    </div>
  )
}

export function ConditionBuilderField({
  value,
  scope,
  editorContext,
  onChange,
}: {
  value: unknown
  scope: ConditionBuilderScope
  editorContext: ConfigEditorContext
  onChange: (value: unknown) => void
}) {
  const paths = conditionDraftPathsFromValue(value, scope)

  function save(nextPaths: ConditionDraftPath[]) {
    onChange(scope === 'groups' ? conditionGroupsFromDraft(nextPaths[0]?.groups || []) : conditionPathsFromDraft(nextPaths))
  }

  function updatePath(pathIndex: number, patch: Partial<ConditionDraftPath>) {
    save(paths.map((path, index) => index === pathIndex ? { ...path, ...patch } : path))
  }

  function addPath() {
    save([...paths, createConditionDraftPath(`路径 ${paths.length + 1}`)])
  }

  function deletePath(pathIndex: number) {
    const next = paths.filter((_, index) => index !== pathIndex)
    save(next.length > 0 ? next : [createConditionDraftPath('默认路径')])
  }

  function updateGroups(pathIndex: number, groups: ConditionDraftGroup[]) {
    updatePath(pathIndex, { groups })
  }

  return (
    <div className="space-y-3">
      {paths.map((path, pathIndex) => (
        <div key={path.id} className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          {scope === 'paths' ? (
            <div className="mb-3 flex flex-wrap items-end justify-between gap-2">
              <div className="grid min-w-0 flex-1 items-end gap-2 md:grid-cols-[140px_minmax(0,1fr)]">
                <FormItem label="路径 ID">
                  <Input value={path.id} onChange={event => updatePath(pathIndex, { id: event.target.value || makeShortID('path') })} />
                </FormItem>
                <FormItem label="路径名称">
                  <Input value={path.name} onChange={event => updatePath(pathIndex, { name: event.target.value })} />
                </FormItem>
              </div>
              <Button size="sm" variant="ghost" className="h-9 text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deletePath(pathIndex)}>
                <Trash2 className="h-3.5 w-3.5" />
                删除路径
              </Button>
            </div>
          ) : null}
          <ConditionGroupEditor
            groups={path.groups}
            editorContext={editorContext}
            onChange={groups => updateGroups(pathIndex, groups)}
          />
        </div>
      ))}
      {scope === 'paths' ? (
        <Button size="sm" variant="secondary" onClick={addPath}>
          <GitBranch className="h-3.5 w-3.5" />
          添加条件路径
        </Button>
      ) : null}
    </div>
  )
}

function ConditionGroupEditor({
  groups,
  editorContext,
  onChange,
}: {
  groups: ConditionDraftGroup[]
  editorContext: ConfigEditorContext
  onChange: (groups: ConditionDraftGroup[]) => void
}) {
  const normalizedGroups = groups.length > 0 ? groups : [createConditionDraftGroup()]

  function updateGroup(index: number, patch: Partial<ConditionDraftGroup>) {
    onChange(normalizedGroups.map((group, groupIndex) => groupIndex === index ? { ...group, ...patch } : group))
  }

  function addGroup() {
    onChange([...normalizedGroups, createConditionDraftGroup()])
  }

  function deleteGroup(index: number) {
    const next = normalizedGroups.filter((_, groupIndex) => groupIndex !== index)
    onChange(next.length > 0 ? next : [createConditionDraftGroup()])
  }

  return (
    <div className="space-y-3">
      {normalizedGroups.map((group, groupIndex) => {
        const rules = group.rules.length > 0 ? group.rules : [createConditionDraftRule()]
        return (
          <div key={group.id} className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
            <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
              <div className="text-xs font-medium text-[var(--color-text-secondary)]">OR 分组 {groupIndex + 1} / 组内条件全部满足</div>
              <Button size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteGroup(groupIndex)}>
                <Trash2 className="h-3.5 w-3.5" />
                删除分组
              </Button>
            </div>
            <div className="space-y-2">
              {rules.map((rule, ruleIndex) => (
                <ConditionRuleEditor
                  key={rule.id}
                  rule={rule}
                  editorContext={editorContext}
                  onChange={nextRule => updateGroup(groupIndex, { rules: rules.map((item, index) => index === ruleIndex ? nextRule : item) })}
                  onDelete={() => updateGroup(groupIndex, { rules: rules.filter((_, index) => index !== ruleIndex) })}
                />
              ))}
            </div>
            <Button size="sm" variant="secondary" className="mt-2" onClick={() => updateGroup(groupIndex, { rules: [...rules, createConditionDraftRule()] })}>
              <Plus className="h-3.5 w-3.5" />
              添加 AND 条件
            </Button>
          </div>
        )
      })}
      <Button size="sm" variant="secondary" onClick={addGroup}>
        <Plus className="h-3.5 w-3.5" />
        添加 OR 分组
      </Button>
    </div>
  )
}

function ConditionRuleEditor({
  rule,
  editorContext,
  onChange,
  onDelete,
}: {
  rule: ConditionDraftRule
  editorContext: ConfigEditorContext
  onChange: (rule: ConditionDraftRule) => void
  onDelete: () => void
}) {
  const compareNeedsRight = !['itr', 'ifl'].includes(rule.operator)
  return (
    <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <Select className="w-40" value={rule.mode} onChange={event => onChange({ ...rule, mode: event.target.value })} options={conditionModeOptions} />
        <Button size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={onDelete}>
          <Trash2 className="h-3.5 w-3.5" />
          删除
        </Button>
      </div>
      {rule.mode === 'compare' ? (
        <div className="grid items-start gap-3 md:grid-cols-[150px_minmax(0,1fr)]">
          <FormItem label="左值来源">
            <Select value={rule.leftSource} onChange={event => onChange({ ...rule, leftSource: event.target.value })} options={conditionLeftSourceOptions} />
          </FormItem>
          <ConditionLeftValueEditor rule={rule} editorContext={editorContext} onChange={onChange} />
          <FormItem label="比较符">
            <Select value={rule.operator} onChange={event => onChange({ ...rule, operator: event.target.value })} options={conditionCompareOptions} />
          </FormItem>
          {compareNeedsRight ? (
            <FormItem label="右值">
              <Input value={rule.rightValue} placeholder='文本、数字、{{variables.name}}' onChange={event => onChange({ ...rule, rightValue: event.target.value })} />
            </FormItem>
          ) : (
            <div className="self-end rounded-md bg-[var(--color-bg-secondary)] px-3 py-2 text-xs text-[var(--color-text-muted)]">该比较符不需要右值</div>
          )}
        </div>
      ) : null}
      {rule.mode === 'element' ? (
        <div className="grid items-end gap-3 md:grid-cols-2">
          <FormItem label="元素条件">
            <Select value={rule.elementType} onChange={event => onChange({ ...rule, elementType: event.target.value })} options={conditionElementTypeOptions} />
          </FormItem>
          <FormItem label="查找方式">
            <Select value={rule.findBy} onChange={event => onChange({ ...rule, findBy: event.target.value })} options={selectorFindOptions} />
          </FormItem>
          <FormItem label="选择器" className="md:col-span-2">
            <Textarea rows={2} value={rule.selector} placeholder=".item 或 //div" onChange={event => onChange({ ...rule, selector: event.target.value })} />
          </FormItem>
          {rule.elementType === 'element#attribute' ? (
            <FormItem label="属性名">
              <Input value={rule.attrName} placeholder="href" onChange={event => onChange({ ...rule, attrName: event.target.value })} />
            </FormItem>
          ) : null}
          {rule.elementType === 'element#text' ? (
            <FormItem label="使用 textContent">
              <Select value={rule.useTextContent ? 'true' : 'false'} onChange={event => onChange({ ...rule, useTextContent: event.target.value === 'true' })} options={booleanOptions} />
            </FormItem>
          ) : null}
        </div>
      ) : null}
      {rule.mode === 'data-exists' ? (
        <FormItem label="数据路径">
          <Input value={rule.dataPath} placeholder="variables.name / last.value / table.0.name" onChange={event => onChange({ ...rule, dataPath: event.target.value })} />
        </FormItem>
      ) : null}
      {rule.mode === 'code' ? (
        <FormItem label="JavaScript 条件">
          <CodeConfigField value={rule.code} language="javascript" rows={6} placeholder="return variables.count > 0" onChange={next => onChange({ ...rule, code: next })} />
        </FormItem>
      ) : null}
    </div>
  )
}

function ConditionLeftValueEditor({
  rule,
  editorContext,
  onChange,
}: {
  rule: ConditionDraftRule
  editorContext: ConfigEditorContext
  onChange: (rule: ConditionDraftRule) => void
}) {
  if (rule.leftSource === 'variable') {
    return (
      <FormItem label="变量">
        <ReferenceInputField value={rule.leftValue} options={editorContext.variableNames} emptyText="暂无变量" onChange={next => onChange({ ...rule, leftValue: next })} />
      </FormItem>
    )
  }
  if (rule.leftSource === 'element-text' || rule.leftSource === 'element-attribute' || rule.leftSource === 'element-count') {
    return (
      <div className="grid items-end gap-2 md:grid-cols-[120px_minmax(0,1fr)]">
        <FormItem label="查找方式">
          <Select value={rule.findBy} onChange={event => onChange({ ...rule, findBy: event.target.value })} options={selectorFindOptions} />
        </FormItem>
        <FormItem label="元素选择器">
          <Input value={rule.selector} onChange={event => onChange({ ...rule, selector: event.target.value })} />
        </FormItem>
        {rule.leftSource === 'element-attribute' ? (
          <FormItem label="属性名">
            <Input value={rule.attrName} placeholder="href" onChange={event => onChange({ ...rule, attrName: event.target.value })} />
          </FormItem>
        ) : null}
        {rule.leftSource === 'element-count' ? (
          <div className="self-end rounded-md bg-[var(--color-bg-secondary)] px-3 py-2 text-xs text-[var(--color-text-muted)]">
            会读取匹配到的元素数量，通常配合“大于等于”判断列表是否加载完成。
          </div>
        ) : null}
      </div>
    )
  }
  return (
    <FormItem label={rule.leftSource === 'last' ? '上一步输出路径' : '左值'}>
      <Input value={rule.leftValue} placeholder={rule.leftSource === 'last' ? 'value 或 {{last.value}}' : '文本、数字或模板'} onChange={event => onChange({ ...rule, leftValue: event.target.value })} />
    </FormItem>
  )
}

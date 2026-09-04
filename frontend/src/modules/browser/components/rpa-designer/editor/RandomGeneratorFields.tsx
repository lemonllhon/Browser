import { Plus, Trash2 } from 'lucide-react'
import { Button, FormItem, Input } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import { RpaDatePicker } from '../ui/RpaDateTimeControls'
import { configArray, configToBool, configToText, isPlainObject } from '../model/configValue'
import type { WorkflowNodeConfig } from '../model/types'
import { displayOptions } from './display'
import {
  booleanOptions,
  defaultRandomGeneratorOutput,
  generatorTypeOptions,
  randomGeneratorAdditionalContentPositionOptions,
  randomGeneratorDateOrderOptions,
  randomGeneratorDateSeparatorOptions,
} from './fieldModel'
import type { ConfigEditorContext } from './types'

export function RandomGeneratorOutputsField({
  value,
  editorContext: _editorContext,
  onChange,
}: {
  value: unknown
  editorContext: ConfigEditorContext
  onChange: (value: WorkflowNodeConfig[]) => void
}) {
  const rows = configArray<unknown>(value).map(item => isPlainObject(item) ? { ...defaultRandomGeneratorOutput, ...item } : { ...defaultRandomGeneratorOutput })

  function updateRow(index: number, key: string, nextValue: unknown) {
    onChange(rows.map((row, rowIndex) => rowIndex === index ? { ...row, [key]: nextValue } : row))
  }

  function deleteRow(index: number) {
    onChange(rows.filter((_, rowIndex) => rowIndex !== index))
  }

  function addRow() {
    const usedNames = new Set(rows.map(row => configToText(row.variableName).trim()).filter(Boolean))
    let variableName = `generatedValue${rows.length + 1}`
    let suffix = rows.length + 1
    while (usedNames.has(variableName)) {
      suffix += 1
      variableName = `generatedValue${suffix}`
    }
    onChange([...rows, { ...defaultRandomGeneratorOutput, variableName }])
  }

  return (
    <div className="space-y-2">
      {rows.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无输出变量，请添加一项生成规则。
        </div>
      ) : rows.map((row, index) => (
        <div key={index} className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="mb-3 flex items-center justify-between gap-2">
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">输出 {index + 1}</div>
            <Button size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteRow(index)}>
              <Trash2 className="h-3.5 w-3.5" />
              删除
            </Button>
          </div>
          <div className="grid items-end gap-3 md:grid-cols-2">
            <FormItem label="输出变量名" required hint="后续节点使用 {{variables.变量名}}">
              <Input value={configToText(row.variableName)} placeholder="例如 username" onChange={event => updateRow(index, 'variableName', event.target.value)} />
            </FormItem>
            <FormItem label="生成类型">
              <Select value={configToText(row.generatorType || 'random-words')} onChange={event => updateRow(index, 'generatorType', event.target.value)} options={displayOptions(generatorTypeOptions)} />
            </FormItem>
          </div>
          <div className="mt-3 rounded-lg bg-[var(--color-bg-secondary)] p-3">
            <RandomGeneratorOutputRules row={row} onChange={(key, nextValue) => updateRow(index, key, nextValue)} />
          </div>
        </div>
      ))}
      <Button size="sm" variant="secondary" onClick={addRow}>
        <Plus className="h-3.5 w-3.5" />
        添加输出变量
      </Button>
    </div>
  )
}

export function RandomGeneratorOutputRules({
  row,
  onChange,
}: {
  row: WorkflowNodeConfig
  onChange: (key: string, value: unknown) => void
}) {
  const generatorType = configToText(row.generatorType || 'random-words')
  const additionalContentFields = (
    <div className="mt-3 grid min-w-0 items-end gap-3 border-t border-[var(--color-border-muted)] pt-3 md:col-span-2 md:grid-cols-[minmax(0,1fr)_minmax(180px,1fr)]">
      <div className="md:col-span-2 text-xs text-[var(--color-text-muted)]">固定内容会拼接到随机结果，可选择放在开头或结尾。</div>
      <FormItem label="附加内容" className="min-w-0">
        <Input value={configToText(row.additionalContent)} placeholder="例如 xxx" onChange={event => onChange('additionalContent', event.target.value)} />
      </FormItem>
      <FormItem label="附加位置" className="min-w-0">
        <Select value={configToText(row.additionalContentPosition || 'suffix')} onChange={event => onChange('additionalContentPosition', event.target.value)} options={displayOptions(randomGeneratorAdditionalContentPositionOptions)} />
      </FormItem>
    </div>
  )
  const booleanField = (key: string, label: string, hint?: string) => (
    <FormItem label={label} hint={hint}>
      <Select value={configToBool(row[key]) ? 'true' : 'false'} onChange={event => onChange(key, event.target.value === 'true')} options={booleanOptions} />
    </FormItem>
  )
  const numberField = (key: string, label: string, min?: number, max?: number) => (
    <FormItem label={label}>
      <Input type="number" min={min} max={max} value={configToText(row[key])} onChange={event => onChange(key, Number(event.target.value))} />
    </FormItem>
  )

  if (generatorType === 'random-date') {
    return (
      <div className="grid items-end gap-3 md:grid-cols-2">
        <FormItem label="开始日期" required hint="包含当天">
          <RpaDatePicker value={configToText(row.dateStart || '2020-01-01')} onChange={event => onChange('dateStart', event.target.value)} />
        </FormItem>
        <FormItem label="结束日期" required hint="包含当天">
          <RpaDatePicker value={configToText(row.dateEnd || '2030-12-31')} onChange={event => onChange('dateEnd', event.target.value)} />
        </FormItem>
        <FormItem label="日期顺序">
          <Select value={configToText(row.dateOrder || 'ymd')} onChange={event => onChange('dateOrder', event.target.value)} options={displayOptions(randomGeneratorDateOrderOptions)} />
        </FormItem>
        <FormItem label="日期分隔符">
          <Select value={configToText(row.dateSeparator === undefined ? '-' : row.dateSeparator)} onChange={event => onChange('dateSeparator', event.target.value)} options={displayOptions(randomGeneratorDateSeparatorOptions)} />
        </FormItem>
        {additionalContentFields}
      </div>
    )
  }

  if (generatorType === 'random-number') {
    return (
      <div className="grid items-end gap-3 md:grid-cols-2">
        <FormItem label="最小值" required>
          <Input type="number" step="any" value={configToText(row.numberMin === undefined ? 0 : row.numberMin)} onChange={event => onChange('numberMin', Number(event.target.value))} />
        </FormItem>
        <FormItem label="最大值" required>
          <Input type="number" step="any" value={configToText(row.numberMax === undefined ? 100 : row.numberMax)} onChange={event => onChange('numberMax', Number(event.target.value))} />
        </FormItem>
        <FormItem label="小数位数" hint="0 表示生成整数">
          <Input type="number" min={0} max={8} step={1} value={configToText(row.numberDecimals === undefined ? 0 : row.numberDecimals)} onChange={event => onChange('numberDecimals', Number(event.target.value))} />
        </FormItem>
        {additionalContentFields}
      </div>
    )
  }

  if (generatorType === 'password-phrase') {
    return (
      <div className="grid items-end gap-3 md:grid-cols-2">
        {numberField('wordCount', '单词个数', 3, 20)}
        <FormItem label="单词分隔符">
          <Input value={configToText(row.wordSeparator)} placeholder="-" onChange={event => onChange('wordSeparator', event.target.value)} />
        </FormItem>
        {booleanField('capitalizeWords', '首字母大写')}
        {booleanField('includeNumbers', '包含数字')}
        {configToBool(row.includeNumbers) ? numberField('wordNumberLength', '数字长度', 1, 8) : null}
        {additionalContentFields}
      </div>
    )
  }

  if (generatorType === 'password') {
    return (
      <div className="grid items-end gap-3 md:grid-cols-2">
        {numberField('length', '密码长度', 5, 128)}
        {booleanField('includeUppercase', '包含大写字母 A-Z')}
        {booleanField('includeLowercase', '包含小写字母 a-z')}
        {booleanField('includeDigits', '包含阿拉伯数字 0-9')}
        {booleanField('includeSpecial', '包含特殊符号')}
        {configToBool(row.includeSpecial) ? (
          <FormItem label="特殊符号集合">
            <Input value={configToText(row.specialCharacters)} placeholder="!@#$%^&*" onChange={event => onChange('specialCharacters', event.target.value)} />
          </FormItem>
        ) : null}
        {configToBool(row.includeDigits) ? numberField('minDigits', '数字最少个数', 0, 128) : null}
        {configToBool(row.includeSpecial) ? numberField('minSpecial', '符号最少个数', 0, 128) : null}
        {booleanField('avoidAmbiguous', '避免易混淆字符', '排除 0、1、I、l、O 等字符')}
        {additionalContentFields}
      </div>
    )
  }

  return (
    <div className="grid items-end gap-3 md:grid-cols-2">
      {booleanField('capitalizeWords', '首字母大写')}
      {booleanField('includeNumbers', '包含数字')}
      {configToBool(row.includeNumbers) ? numberField('wordNumberLength', '数字长度', 1, 8) : null}
      {additionalContentFields}
    </div>
  )
}

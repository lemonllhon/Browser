import { numberFromUnknown, stringFromUnknown } from '../model/configValue'
import type { WorkflowNodeConfig } from '../model/types'

type SelectorValueKind = 'cssSelector' | 'xpath'
type SelectorFormControlType = 'text-field' | 'select' | 'checkbox' | 'radio'

export const booleanOptions = [
  { value: 'false', label: '否' },
  { value: 'true', label: '是' },
]

export const generatorTypeOptions = [
  { value: 'random-words', label: '随机单词' },
  { value: 'password-phrase', label: '密码短语' },
  { value: 'password', label: '随机密码' },
  { value: 'random-date', label: '随机日期' },
  { value: 'random-number', label: '随机数字' },
]

export const randomGeneratorAdditionalContentPositionOptions = [
  { value: 'prefix', label: '开头' },
  { value: 'suffix', label: '结尾' },
]

export const randomGeneratorDateOrderOptions = [
  { value: 'ymd', label: '年-月-日' },
  { value: 'mdy', label: '月-日-年' },
  { value: 'dmy', label: '日-月-年' },
]

export const randomGeneratorDateSeparatorOptions = [
  { value: '-', label: '短横线（-）' },
  { value: '/', label: '斜线（/）' },
  { value: '.', label: '点号（.）' },
  { value: '', label: '无分隔符' },
]

export const defaultRandomGeneratorOutput = {
  variableName: 'generatedValue',
  generatorType: 'random-words',
  additionalContent: '',
  additionalContentPosition: 'suffix',
  capitalizeWords: true,
  includeNumbers: true,
  wordNumberLength: 4,
  wordCount: 6,
  wordSeparator: '-',
  length: 16,
  includeUppercase: true,
  includeLowercase: true,
  includeDigits: true,
  includeSpecial: false,
  specialCharacters: '!@#$%^&*',
  minDigits: 1,
  minSpecial: 0,
  avoidAmbiguous: false,
  dateStart: '2020-01-01',
  dateEnd: '2030-12-31',
  dateOrder: 'ymd',
  dateSeparator: '-',
  numberMin: 0,
  numberMax: 100,
  numberDecimals: 0,
}

export const formValueSourceOptions = [
  { value: 'text', label: '手动输入文本' },
  { value: 'email-address', label: '邮箱节点生成的邮箱' },
  { value: 'email-code', label: '邮箱节点接收的验证码' },
  { value: 'sms-number', label: '手机验证码节点获取的手机号' },
  { value: 'sms-code', label: '手机验证码节点接收的验证码' },
  { value: 'variable', label: '指定变量' },
]

export const formControlTypeOptions = [
  { value: 'text-field', label: '文本输入 / textarea' },
  { value: 'select', label: '下拉选择' },
  { value: 'checkbox', label: '复选框' },
  { value: 'radio', label: '单选框' },
]

export const defaultFormField: WorkflowNodeConfig = {
  id: 'form-field-1',
  label: '表单控件 1',
  selector: '',
  findBy: 'cssSelector',
  type: 'text-field',
  valueSource: 'text',
  value: '',
  valueVariableName: '',
  emailSessionKey: '',
  smsSessionKey: '',
  selected: true,
  groupName: '',
  clearValue: true,
  splitValueAcrossElements: false,
  selectOptionBy: 'value',
  optionPosition: '1',
  variableName: '',
}

export const defaultMultiClickStep: WorkflowNodeConfig = {
  id: 'multi-click-1',
  label: '点击步骤 1',
  selector: '',
  findBy: 'cssSelector',
  delayMs: 500,
  waitForSelector: true,
  waitSelectorTimeout: 5000,
}

export const selectorFindOptions = [
  { value: 'cssSelector', label: 'CSS Selector' },
  { value: 'xpath', label: 'XPath' },
]

export function pressDurationSummary(value: unknown): string {
  const milliseconds = Math.max(0, numberFromUnknown(value, 0))
  const minutes = Number((milliseconds / 60000).toFixed(4))
  const seconds = Number((milliseconds / 1000).toFixed(3))
  return `≈ ${minutes} 分钟（${seconds} 秒）`
}

export function millisecondsSummary(value: unknown): string {
  return pressDurationSummary(value)
}

export function selectorFormControlTypeFromConfig(value: unknown): SelectorFormControlType {
  const text = stringFromUnknown(value).trim()
  if (text === 'select' || text === 'checkbox' || text === 'radio') return text
  return 'text-field'
}

export function normalizeFormSelectOptionBy(value: unknown): 'value' | 'text' | 'first' | 'last' | 'position' {
  const text = stringFromUnknown(value).trim()
  if (text === 'text') return 'text'
  if (text === 'first' || text === 'first-option') return 'first'
  if (text === 'last' || text === 'last-option') return 'last'
  if (text === 'position' || text === 'custom-position') return 'position'
  return 'value'
}

export function appendTemplateToken(value: string, token: string): string {
  const text = value || ''
  if (!text.trim()) return token
  if (text.includes(token)) return text
  const needsSpace = !/\s$/.test(text) && !/[./?&=#:[({'"-]$/.test(text)
  return `${text}${needsSpace ? ' ' : ''}${token}`
}

export function uniqueTextValues(values: string[]): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  values.forEach(value => {
    const text = value.trim()
    if (!text || seen.has(text)) return
    seen.add(text)
    out.push(text)
  })
  return out.sort((left, right) => left.localeCompare(right, 'zh-CN'))
}

export function selectorCandidateKind(value: string): SelectorValueKind {
  return value === 'xpath' ? 'xpath' : 'cssSelector'
}

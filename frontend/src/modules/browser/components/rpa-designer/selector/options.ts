import type { ConfigFieldDefinition } from '../editor/types'
import { selectorFindOptions } from '../editor/fieldModel'
import {
  configFieldVisibleBool,
  configFieldVisibleEquals,
  configFieldVisibleHasObject,
  configFieldVisibleNotEquals,
  configFieldsAll,
} from '../editor/visibility'

const selectorBaseFields: ConfigFieldDefinition[] = [
  { key: 'findBy', label: '查找方式', kind: 'select', options: selectorFindOptions },
  { key: 'selector', label: '选择器', kind: 'textarea', placeholder: '.element 或 //element', rows: 2, span: 'full', required: true },
  { key: 'waitForSelector', label: '等待元素出现', kind: 'boolean' },
  { key: 'waitSelectorTimeout', label: '等待超时毫秒', kind: 'number', min: 0, visible: configFieldVisibleBool('waitForSelector') },
  { key: 'multiple', label: '匹配多个元素', kind: 'boolean' },
  { key: 'markEl', label: '标记元素', kind: 'boolean', visible: configFieldVisibleEquals('findBy', 'cssSelector') },
  { key: 'selectorAction', label: 'Selector Action', kind: 'selector-action', span: 'full', visible: configFieldVisibleHasObject('selectorAction') },
]

const elementScrollSelectorFields: ConfigFieldDefinition[] = selectorBaseFields
  .filter(field => field.key !== 'multiple')
  .map(field => ({
    ...field,
    required: field.key === 'selector' ? false : field.required,
    visible: field.visible
      ? configFieldsAll(configFieldVisibleNotEquals('scrollTarget', 'page'), field.visible)
      : configFieldVisibleNotEquals('scrollTarget', 'page'),
  }))

const domEventOptions = [
  { value: 'click', label: '点击' },
  { value: 'dblclick', label: '双击' },
  { value: 'mouseup', label: '鼠标抬起' },
  { value: 'mousedown', label: '鼠标按下' },
  { value: 'mouseenter', label: '鼠标进入' },
  { value: 'mouseleave', label: '鼠标离开' },
  { value: 'mouseover', label: '鼠标悬停进入' },
  { value: 'mouseout', label: '鼠标悬停离开' },
  { value: 'mousemove', label: '鼠标移动' },
  { value: 'focus', label: '获得焦点' },
  { value: 'blur', label: '失去焦点' },
  { value: 'input', label: '输入' },
  { value: 'change', label: '变更' },
  { value: 'keydown', label: '按键按下' },
  { value: 'keyup', label: '按键抬起' },
  { value: 'submit', label: '提交' },
  { value: 'wheel', label: '滚轮' },
]

export { domEventOptions, elementScrollSelectorFields, selectorBaseFields }

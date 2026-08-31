import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { toast } from '../../../../../shared/components'
import type { WorkflowNode, WorkflowTriggerItem } from '../model/types'
import { TriggerBlockEditor, WorkflowParametersField, WorkflowTriggerForm } from './TriggerEditor'

function trigger(type: string, data: WorkflowTriggerItem['data']): WorkflowTriggerItem {
  return { id: `trigger-${type}`, type, data }
}

describe('TriggerEditor', () => {
  it('keeps only-one trigger types from being added twice', () => {
    const info = vi.spyOn(toast, 'info').mockImplementation(() => undefined)
    const onUpdateConfig = vi.fn()
    const node: WorkflowNode = {
      id: 'trigger-node',
      type: 'trigger',
      label: '触发器',
      x: 0,
      y: 0,
      config: {
        triggers: [trigger('on-startup', null)],
        parameters: [],
      },
    }
    const { container } = render(<TriggerBlockEditor node={node} onUpdateConfig={onUpdateConfig} />)

    fireEvent.change(container.querySelector('select')!, { target: { value: 'on-startup' } })
    fireEvent.click(screen.getByRole('button', { name: '添加触发器' }))

    expect(onUpdateConfig).not.toHaveBeenCalled()
    expect(info).toHaveBeenCalledWith('该触发类型只能添加一次')
  })

  it('preserves specific-day schedule fields', () => {
    const onChange = vi.fn()
    const { container } = render(
      <WorkflowTriggerForm
        trigger={trigger('specific-day', { days: [1], time: '09:30' })}
        onChange={onChange}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: '周二' }))
    expect(onChange).toHaveBeenLastCalledWith({
      days: [
        { id: 1, times: ['00:00'] },
        { id: 2, times: ['09:30'] },
      ],
    })

    fireEvent.change(container.querySelector('input[type="time"]')!, { target: { value: '10:15' } })
    expect(onChange).toHaveBeenLastCalledWith({ time: '10:15' })
  })

  it('preserves context types and keyboard shortcut fields', () => {
    const contextChange = vi.fn()
    const { unmount } = render(
      <WorkflowTriggerForm
        trigger={trigger('context-menu', { contextMenuName: 'Tools', contextTypes: ['page'] })}
        onChange={contextChange}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: '图片' }))
    expect(contextChange).toHaveBeenCalledWith({ contextTypes: ['page', 'image'] })
    unmount()

    const shortcutChange = vi.fn()
    const { container } = render(
      <WorkflowTriggerForm
        trigger={trigger('keyboard-shortcut', { shortcut: 'Ctrl+K', activeInInput: false })}
        onChange={shortcutChange}
      />,
    )
    fireEvent.change(screen.getByPlaceholderText('Ctrl+Shift+K'), { target: { value: 'Ctrl+Shift+P' } })
    expect(shortcutChange).toHaveBeenLastCalledWith({ shortcut: 'Ctrl+Shift+P' })
    fireEvent.change(container.querySelector('select')!, { target: { value: 'true' } })
    expect(shortcutChange).toHaveBeenLastCalledWith({ activeInInput: true })
  })

  it('keeps parameter add and type-change shapes', () => {
    const addChange = vi.fn()
    const { unmount } = render(<WorkflowParametersField value={[]} onChange={addChange} />)
    fireEvent.click(screen.getByRole('button', { name: '添加参数' }))
    expect(addChange).toHaveBeenCalledWith([{
      name: 'param',
      type: 'string',
      description: '',
      defaultValue: '',
      placeholder: '文本',
      data: { required: false, masks: [], useMask: false, unmaskValue: false },
    }])
    unmount()

    const typeChange = vi.fn()
    const { container } = render(
      <WorkflowParametersField
        value={[{
          name: 'accept',
          type: 'string',
          description: '',
          defaultValue: 'yes',
          placeholder: '文本',
          data: { required: true, masks: ['x'], useMask: true, unmaskValue: true },
        }]}
        onChange={typeChange}
      />,
    )
    fireEvent.change(container.querySelector('select')!, { target: { value: 'checkbox' } })
    expect(typeChange).toHaveBeenCalledWith([{
      name: 'accept',
      type: 'checkbox',
      description: '',
      defaultValue: false,
      placeholder: '文本',
      data: { required: false },
    }])
  })
})

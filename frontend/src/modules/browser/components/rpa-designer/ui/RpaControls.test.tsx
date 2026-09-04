import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { RpaSelect } from './RpaSelect'
import { RpaDatePicker, RpaDateTimePicker, RpaTimePicker } from './RpaDateTimeControls'

describe('RpaSelect', () => {
  it('renders a themed combobox instead of a native select and emits values on pick', () => {
    const onChange = vi.fn()
    const { container } = render(
      <RpaSelect
        value="a"
        options={[
          { value: 'a', label: '选项甲' },
          { value: 'b', label: '选项乙' },
        ]}
        onChange={onChange}
      />,
    )

    expect(container.querySelector('select')).toBeNull()
    fireEvent.click(screen.getByRole('combobox'))
    expect(screen.getByRole('listbox')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('option', { name: /选项乙/ }))
    expect(onChange).toHaveBeenCalled()
    expect(onChange.mock.calls[0][0].target.value).toBe('b')
  })
})

describe('RpaDatePicker', () => {
  it('renders a themed trigger and emits yyyy-mm-dd from the calendar', () => {
    const onChange = vi.fn()
    const { container } = render(<RpaDatePicker value="2026-09-04" onChange={onChange} />)

    expect(container.querySelector('input[type="date"]')).toBeNull()
    fireEvent.click(screen.getByRole('combobox'))
    fireEvent.click(screen.getByRole('button', { name: '10' }))
    expect(onChange.mock.calls[0][0].target.value).toBe('2026-09-10')
  })
})

function clickPickerOption(text: string, index = 0) {
  const popup = document.querySelector('[data-rpa-picker-popup]')!
  const matches = Array.from(popup.querySelectorAll('button')).filter(button => button.textContent === text)
  fireEvent.click(matches[index])
}

describe('RpaTimePicker', () => {
  it('renders a themed trigger and emits hh:mm without seconds by default', () => {
    const onChange = vi.fn()
    const { container } = render(<RpaTimePicker value="09:30" onChange={onChange} />)

    expect(container.querySelector('input[type="time"]')).toBeNull()
    fireEvent.click(screen.getByRole('combobox'))
    clickPickerOption('10')
    clickPickerOption('15', 1)
    const calls = onChange.mock.calls.map(call => call[0].target.value)
    expect(calls[calls.length - 1]).toBe('10:15')
  })
})

describe('RpaDateTimePicker', () => {
  it('renders a themed trigger and keeps datetime-local value format', () => {
    const onChange = vi.fn()
    const { container } = render(<RpaDateTimePicker value="2026-09-04T08:30" onChange={onChange} />)

    expect(container.querySelector('input[type="datetime-local"]')).toBeNull()
    fireEvent.click(screen.getByRole('combobox'))
    clickPickerOption('12')
    expect(onChange.mock.calls[0][0].target.value).toBe('2026-09-12T08:30')
  })
})

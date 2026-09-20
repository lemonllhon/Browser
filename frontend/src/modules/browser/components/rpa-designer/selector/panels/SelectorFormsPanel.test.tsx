import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { SelectorFormsPanel } from './SelectorFormsPanel'

// Exercise the actual controlled form, including restoration and the apply payload.
describe('SMS forms picker', () => {
  it.each(['sms-number', 'sms-code'])('restores and saves %s with an independent session key', valueSource => {
    const apply = vi.fn()
    render(<SelectorFormsPanel
      selectedNode={{ id: 'form', type: 'forms', label: '', x: 0, y: 0, config: { selector: '#otp', valueSource, smsSessionKey: 'initial-sms', emailSessionKey: 'email-only' } }}
      result={null} formControls={[]} busy={false}
      onPickElement={() => {}} onPickList={() => {}} onApplyControlList={() => {}} onApplyToNode={apply}
    />)
    const session = screen.getByDisplayValue('initial-sms')
    fireEvent.change(session, { target: { value: 'selected-sms' } })
    fireEvent.click(screen.getByRole('button', { name: '回填表单配置' }))
    expect(apply).toHaveBeenCalledWith(expect.objectContaining({ valueSource, smsSessionKey: 'selected-sms', emailSessionKey: 'email-only' }))
  })
})

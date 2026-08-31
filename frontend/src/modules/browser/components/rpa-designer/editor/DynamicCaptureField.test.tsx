import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { previewRpaDesignerDynamicCapture } from '../../../../../shared/backend/client'
import { DynamicCaptureConfigField } from './DynamicCaptureField'

vi.mock('../../../../../shared/backend/client', () => ({
  previewRpaDesignerDynamicCapture: vi.fn(),
}))

afterEach(() => {
  vi.clearAllTimers()
  vi.useRealTimers()
})

describe('DynamicCaptureConfigField', () => {
  it('cancels a pending auto-rescan when the scan signature changes again', async () => {
    vi.useFakeTimers()
    const preview = vi.mocked(previewRpaDesignerDynamicCapture)
    preview.mockResolvedValue({ ok: true, groups: [], fields: [] })
    const onChange = vi.fn()
    const initialValue = {
      actionGroups: [{ optionSelector: '.initial' }],
      captureFields: [{ name: 'price', selector: '.price' }],
    }
    const { rerender } = render(
      <DynamicCaptureConfigField value={initialValue} runtimeProfileId="profile-1" onChange={onChange} />,
    )

    fireEvent.click(screen.getByRole('button', { name: '扫描当前实例' }))
    await act(async () => {
      await Promise.resolve()
    })
    expect(preview).toHaveBeenCalledTimes(1)

    fireEvent.click(screen.getByRole('button', { name: '自动重扫' }))
    rerender(
      <DynamicCaptureConfigField
        value={{ ...initialValue, actionGroups: [{ optionSelector: '.stale' }] }}
        runtimeProfileId="profile-1"
        onChange={onChange}
      />,
    )
    act(() => {
      vi.advanceTimersByTime(899)
    })
    rerender(
      <DynamicCaptureConfigField
        value={{ ...initialValue, actionGroups: [{ optionSelector: '.latest' }] }}
        runtimeProfileId="profile-1"
        onChange={onChange}
      />,
    )
    act(() => {
      vi.advanceTimersByTime(899)
    })
    expect(preview).toHaveBeenCalledTimes(1)

    await act(async () => {
      vi.advanceTimersByTime(1)
      await Promise.resolve()
    })
    expect(preview).toHaveBeenCalledTimes(2)
    expect(JSON.parse(preview.mock.calls[1][1])).toMatchObject({
      actionGroups: [{ optionSelector: '.latest' }],
    })
  })
})

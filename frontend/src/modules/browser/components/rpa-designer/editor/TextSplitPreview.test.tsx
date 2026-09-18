import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { previewRpaDesignerTextSplit } from '../../../../../shared/backend/client'
import { TextSplitPreview } from './TextSplitPreview'

vi.mock('../../../../../shared/backend/client', () => ({ previewRpaDesignerTextSplit: vi.fn() }))

beforeEach(() => { vi.useFakeTimers(); vi.mocked(previewRpaDesignerTextSplit).mockReset() })
afterEach(() => { vi.useRealTimers() })

describe('text split preview', () => {
  it('shows backend items with reusable array, index and count references', async () => {
    vi.mocked(previewRpaDesignerTextSplit).mockResolvedValue({ items: ['0', '1'], count: 2, truncated: false })
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    render(<TextSplitPreview config={{ mode: 'characters', text: '{{variables.emailCode}}', variableName: 'codeDigits' }} onChange={vi.fn()} />)
    fireEvent.change(screen.getByLabelText(/示例文本/), { target: { value: '01' } })
    await act(async () => { await vi.advanceTimersByTimeAsync(300) })
    expect(previewRpaDesignerTextSplit).toHaveBeenCalledWith(expect.objectContaining({ inputSource: 'text', text: '01', mode: 'characters' }))
    expect(screen.getByText(/共 2 项/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '{{variables.codeDigits.0}}' }))
    expect(writeText).toHaveBeenLastCalledWith('{{variables.codeDigits.0}}')
    fireEvent.click(screen.getByRole('button', { name: /数量：/ }))
    expect(writeText).toHaveBeenLastCalledWith('{{variables.codeDigits.length}}')
    fireEvent.click(screen.getByRole('button', { name: '{{variables.codeDigits}}' }))
    expect(writeText).toHaveBeenLastCalledWith('{{variables.codeDigits}}')
  })

  it('applies a common regex preset and reports backend validation errors', async () => {
    vi.mocked(previewRpaDesignerTextSplit).mockRejectedValue(new Error('正则表达式无效'))
    const onChange = vi.fn()
    render(<TextSplitPreview config={{ mode: 'regex-split', pattern: '[', variableName: 'parts' }} onChange={onChange} />)
    await act(async () => { await vi.advanceTimersByTimeAsync(300) })
    expect(screen.getByRole('alert')).toHaveTextContent('正则表达式无效')
    fireEvent.click(screen.getByRole('button', { name: '多种分隔符' }))
    expect(onChange).toHaveBeenCalledWith('mode', 'regex-split')
    expect(onChange).toHaveBeenCalledWith('pattern', '[,;\\s]+')
    expect(screen.getByLabelText(/示例文本/)).toHaveValue('apple,banana;cherry orange')
  })
})

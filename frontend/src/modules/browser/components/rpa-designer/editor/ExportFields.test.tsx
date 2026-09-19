import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { ExportPreviewField } from './ExportFields'

describe('export preview', () => {
  it('shows an object as JSON with its original shape rather than key/value rows', () => {
    const account = { name: '张三', age: 28, isStudent: false, skills: ['Go'], spouse: null }
    render(<ExportPreviewField config={{ type: 'json', dataToExport: 'variable', previewRows: 1 }} previewContext={{ storage: { variables: account }, run: null }} />)
    fireEvent.click(screen.getByRole('button', { name: '打开预览' }))
    expect(JSON.parse(screen.getByLabelText('JSON 导出预览').textContent!)).toEqual(account)
  })

  it('limits array previews without changing the top-level array shape', () => {
    render(<ExportPreviewField config={{ type: 'json', dataToExport: 'variable', variableName: 'accounts', previewRows: 1 }} previewContext={{ storage: { variables: { accounts: [{ name: '张三' }, { name: '李四' }] } }, run: null }} />)
    fireEvent.click(screen.getByRole('button', { name: '打开预览' }))
    expect(JSON.parse(screen.getByLabelText('JSON 导出预览').textContent!)).toEqual([{ name: '张三' }])
  })
})

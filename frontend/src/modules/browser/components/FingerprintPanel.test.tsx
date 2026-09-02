import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { defaultFingerprintIntent } from '../utils/fingerprintSerializer'
import { FingerprintPanel } from './FingerprintPanel'

describe('FingerprintPanel manual mode', () => {
  it('renders catalog constraints as selects and keeps only the font allow-list editable', () => {
    const intent = defaultFingerprintIntent()
    intent.requestedProfileMode = 'manual'
    render(<FingerprintPanel value={intent} onChange={vi.fn()} />)

    for (const label of ['平台版本画像', '目标架构', '浏览器品牌目录约束', 'WebGL Vendor 目录约束', 'WebGL Renderer 目录约束', '逻辑屏幕', 'DPR', '色深', 'CPU 并发数', '内存', '触摸点数', '媒体设备']) {
      expect(screen.getByRole('combobox', { name: `选择${label}` })).toBeInTheDocument()
    }
    expect(screen.getByPlaceholderText('逗号分隔的字体名称')).toBeInTheDocument()
    expect(screen.queryByPlaceholderText('x64 / arm64')).not.toBeInTheDocument()
  })
})

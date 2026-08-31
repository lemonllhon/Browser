import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

describe('frontend test harness', () => {
  it('renders controls with an accessible name', () => {
    render(<button type="button">打开工作流</button>)

    expect(screen.getByRole('button', { name: '打开工作流' })).toBeVisible()
  })
})

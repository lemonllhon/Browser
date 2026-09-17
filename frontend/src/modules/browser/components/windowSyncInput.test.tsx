import source from '../../../../../backend/window_sync_actions.go?raw'
import { useState } from 'react'
import { act, fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

// Execute the actual JS sent by the Go CDP bridge, against a controlled React input.
const template = source.match(/func batchInputWindowSyncExpression\(text string\)[\s\S]*?return fmt.Sprintf\(`([\s\S]*?)`, string\(payload\)\)/)?.[1]
function fillThroughCDP(text: string) {
  if (!template) throw new Error('batch input expression not found')
  return new Function(`return ${template.replace('%s', JSON.stringify(text))}`)() as { ok: boolean }
}

function ControlledInput() {
  const [text, setText] = useState('旧值')
  const [count, setCount] = useState(0)
  return <><input aria-label="受控输入" value={text} onChange={event => setText(event.target.value)} /><output>{text}</output><button onClick={() => setCount(count + 1)}>重绘 {count}</button></>
}

describe('CDP text synchronization', () => {
  it('updates framework state so the value survives the next render', () => {
    render(<ControlledInput />)
    const input = screen.getByRole('textbox')
    input.focus()
    act(() => { expect(fillThroughCDP('新值 🪟')).toEqual({ ok: true }) })
    expect(screen.getByRole('status')).toHaveTextContent('新值 🪟')
    fireEvent.click(screen.getByRole('button'))
    expect(input).toHaveValue('新值 🪟')
  })

  it('reports readonly controls without silently mutating them', () => {
    render(<input aria-label="只读输入" value="保留" readOnly />)
    screen.getByRole('textbox').focus()
    expect(fillThroughCDP('不能写入').ok).toBe(false)
    expect(screen.getByRole('textbox')).toHaveValue('保留')
  })

  it('does not echo a master batch edit into the followers live input stream', () => {
    const injection = source.match(/func windowSyncInjectionScript\(target windowSyncTarget\)[\s\S]*?return fmt.Sprintf\(`([\s\S]*?)`, target.Id/)?.[1]
    if (!injection) throw new Error('input capture expression not found')
    const args = ['master', 'https://master.test', '__traceWindowSyncEvent']
    const script = injection.replace(/%q/g, () => JSON.stringify(args.shift())).replace('%d', '0')
    const received = vi.fn()
    vi.stubGlobal('__traceWindowSyncEvent', received)
    try {
      new Function(script)()
      render(<ControlledInput />)
      screen.getByRole('textbox').focus()
      act(() => { expect(fillThroughCDP('主控专用文本').ok).toBe(true) })
      expect(received).not.toHaveBeenCalled()
    } finally {
      vi.unstubAllGlobals()
    }
  })
})

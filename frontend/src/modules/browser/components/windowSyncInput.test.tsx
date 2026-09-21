import source from '../../../../../backend/window_sync_actions.go?raw'
import inputSource from '../../../../../backend/window_sync_input.go?raw'
import { useState } from 'react'
import { act, fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

// Execute the actual JS sent by the Go CDP bridge, against a controlled React input.
const template = inputSource.match(/return fmt.Sprintf\(`([\s\S]*?)`, string\(payload\)\)/)?.[1]
function replayThroughCDP(event: Record<string, unknown>) {
  if (!template) throw new Error('input expression not found')
  return new Function(`return ${template.replace('%s', JSON.stringify(event))}`)() as { ok: boolean; error?: string }
}
function fillThroughCDP(text: string) {
  return replayThroughCDP({ type: 'input', value: text })
}
const inputTarget = { path: ['#query'], tag: 'input', type: 'text' }

function ControlledInput() {
  const [text, setText] = useState('旧值')
  const [count, setCount] = useState(0)
  return <><input id="query" aria-label="受控输入" value={text} onChange={event => setText(event.target.value)} /><output>{text}</output><button onClick={() => setCount(count + 1)}>重绘 {count}</button></>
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

describe('live window input synchronization', () => {
  it('addresses the matching control even when another input is focused', () => {
    render(<><input aria-label="其他输入" defaultValue="保留" /><ControlledInput /></>)
    const other = screen.getByRole('textbox', { name: '其他输入' })
    const input = screen.getByRole('textbox', { name: '受控输入' }) as HTMLInputElement
    other.focus()
    act(() => {
      expect(replayThroughCDP({ type: 'input', inputTarget, value: '中文🪟abc', selectionStart: 4, selectionEnd: 4 }).ok).toBe(true)
    })
    expect(other).toHaveValue('保留')
    expect(input).toHaveFocus()
    expect(input.selectionStart).toBe(4)
    expect(screen.getByRole('status')).toHaveTextContent('中文🪟abc')
    fireEvent.click(screen.getByRole('button'))
    expect(input).toHaveValue('中文🪟abc')
  })

  it('restores focus and selection before an editing key without replacing the value', () => {
    render(<input id="query" defaultValue="abcdef" />)
    const input = screen.getByRole('textbox') as HTMLInputElement
    expect(replayThroughCDP({ type: 'keyDown', inputTarget, selectionStart: 1, selectionEnd: 4, selectionDirection: 'backward' }).ok).toBe(true)
    expect(input).toHaveFocus()
    expect(input).toHaveValue('abcdef')
    expect([input.selectionStart, input.selectionEnd, input.selectionDirection]).toEqual([1, 4, 'backward'])
  })

  it('preserves empty text and a caret at zero', () => {
    render(<input id="query" defaultValue="abcdef" />)
    const input = screen.getByRole('textbox') as HTMLInputElement
    expect(replayThroughCDP({ type: 'input', inputTarget, value: '', selectionStart: 0, selectionEnd: 0 }).ok).toBe(true)
    expect(input).toHaveValue('')
    expect(input.selectionStart).toBe(0)
  })

  it('does not send a duplicate input event or commit live text with change', () => {
    render(<input id="query" defaultValue="a" />)
    const input = screen.getByRole('textbox')
    const onInput = vi.fn(), onChange = vi.fn()
    input.addEventListener('input', onInput)
    input.addEventListener('change', onChange)
    const event = { type: 'input', inputTarget, value: 'ab', selectionStart: 2, selectionEnd: 2 }
    expect(replayThroughCDP(event).ok).toBe(true)
    expect(replayThroughCDP(event).ok).toBe(true)
    expect(onInput).toHaveBeenCalledTimes(1)
    expect(onChange).not.toHaveBeenCalled()
  })

  it('does not overwrite a focused field when the matching target is missing', () => {
    render(<input aria-label="其他输入" defaultValue="保留" />)
    const input = screen.getByRole('textbox')
    input.focus()
    expect(replayThroughCDP({ type: 'input', inputTarget, value: '错误文本' }).ok).toBe(false)
    expect(input).toHaveValue('保留')
  })

  it('rejects ambiguous, replaced, and readonly target controls', () => {
    const { rerender } = render(<><input id="query" defaultValue="one" /><input id="query" defaultValue="two" /></>)
    expect(replayThroughCDP({ type: 'input', inputTarget, value: 'wrong' }).ok).toBe(false)
    rerender(<input id="query" type="password" defaultValue="secret" />)
    expect(replayThroughCDP({ type: 'input', inputTarget, value: 'wrong' }).ok).toBe(false)
    rerender(<input key="readonly" id="query" readOnly value="保留" />)
    expect(replayThroughCDP({ type: 'input', inputTarget, value: 'wrong' }).ok).toBe(false)
    expect(screen.getByRole('textbox')).toHaveValue('保留')
  })

  it('resolves inputs inside an open shadow root', () => {
    render(<div id="host" />)
    const root = document.querySelector('#host')!.attachShadow({ mode: 'open' })
    root.innerHTML = '<input id="query" value="old">'
    expect(replayThroughCDP({ type: 'input', inputTarget: { ...inputTarget, path: ['#host', '#query'] }, value: 'shadow', selectionStart: 2, selectionEnd: 2 }).ok).toBe(true)
    const input = root.querySelector('input')!
    expect(input.value).toBe('shadow')
    expect(root.activeElement).toBe(input)
    expect(input.selectionStart).toBe(2)
  })

  it('updates a multiline textarea without moving its selection to the end', () => {
    render(<textarea id="notes" />)
    expect(replayThroughCDP({ type: 'input', inputTarget: { path: ['#notes'], tag: 'textarea', type: 'textarea' }, value: '第一行\n第二行', selectionStart: 0, selectionEnd: 3 }).ok).toBe(true)
    const input = screen.getByRole('textbox') as HTMLTextAreaElement
    expect(input.value).toBe('第一行\n第二行')
    expect([input.selectionStart, input.selectionEnd]).toEqual([0, 3])
  })
})

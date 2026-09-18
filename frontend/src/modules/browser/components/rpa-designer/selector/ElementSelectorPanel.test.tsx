import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useState, type ComponentProps } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  getRpaElementSelectorResult,
  consumeRpaAssistantUserPick,
  startRpaDesignerSession,
  startRpaElementSelector,
} from '../../../../../shared/backend/client'
import type { DefinitionChangeHandler, WorkflowNode } from '../model/types'
import { ElementSelectorPanel } from './ElementSelectorPanel'
import { createSelectorListCaptureDraft } from './listCaptureModel'
import type { ElementSelectorState, ElementSelectorStatePatch } from './types'

vi.mock('../../../../../shared/backend/client', () => ({
  getRpaElementSelectorResult: vi.fn(),
  startRpaDesignerSession: vi.fn(),
  startRpaElementSelector: vi.fn(),
  stopRpaElementSelector: vi.fn(),
  consumeRpaAssistantUserPick: vi.fn(),
}))

vi.mock('../../../stores/browserSharedDataStore', () => ({
  useBrowserSharedData: () => ({
    profiles: [{ profileId: 'profile-1', profileName: 'Profile 1', running: true }],
    loading: { profiles: false },
  }),
}))

const session = {
  profileId: 'profile-1',
  profileName: 'Profile 1',
  debugPort: 9222,
  targetId: 'target-1',
  targetUrl: 'about:blank',
  title: 'Page',
  connected: true,
  selectorActive: false,
  recorderActive: false,
}

const pickedResult = {
  picked: true,
  tagName: 'button',
  text: 'Submit',
  cssSelector: '.submit',
  xpath: '//button',
  attributes: { role: 'button' },
  frameUrl: '',
  pageUrl: 'https://example.test/form',
  pageTitle: 'Form',
  targetId: 'target-1',
  targetUrl: 'https://example.test/form',
  targetTitle: 'Form',
  targetType: 'page',
  coordinateSpace: 'page-viewport',
  boundingRect: { x: 10, y: 20, width: 100, height: 40 },
  selectorCandidates: [],
  framePath: [{ selector: 'iframe.form' }],
  shadowPath: [{ hostSelector: 'form-shell', mode: 'open' }],
  selectorAction: { needsFrameSwitch: true },
  stabilityScore: 90,
  listData: {},
  userPickToken: 'pick_opaque',
  userPickExpiresAt: '2026-08-31T00:05:00Z',
  safeCandidateIds: ['candidate_opaque'],
}

function state(patch: Partial<ElementSelectorState> = {}): ElementSelectorState {
  return {
    profileId: 'profile-1',
    targetUrl: 'about:blank',
    selectorStartDelayMs: 0,
    session: null,
    result: null,
    formControls: [],
    history: [],
    repair: null,
    listCapture: createSelectorListCaptureDraft(),
    listCaptureHistory: [],
    autoStartRequest: null,
    ...patch,
  }
}

function Harness({
  initialState,
  node,
  onDefinitionChange,
  onResolvedSelectorAssignment,
}: {
  initialState: ElementSelectorState
  node: WorkflowNode
  onDefinitionChange: DefinitionChangeHandler
  onResolvedSelectorAssignment?: ComponentProps<typeof ElementSelectorPanel>['onResolvedSelectorAssignment']
}) {
  const [selectorState, setSelectorState] = useState(initialState)
  const patchState = (patch: ElementSelectorStatePatch) => {
    setSelectorState(current => ({ ...current, ...(typeof patch === 'function' ? patch(current) : patch) }))
  }
  return (
    <ElementSelectorPanel
      selectedNode={node}
      selectedNodeLabel={node.label}
      selectorState={selectorState}
      onSelectorStateChange={patchState}
      onDefinitionChange={onDefinitionChange}
      onResolvedSelectorAssignment={onResolvedSelectorAssignment}
    />
  )
}

const node: WorkflowNode = {
  id: 'node-1',
  type: 'event-click',
  label: 'Submit button',
  x: 0,
  y: 0,
  config: { clickMode: 'single', selector: '', findBy: 'cssSelector', waitForSelector: true },
}

beforeEach(() => {
  vi.mocked(startRpaDesignerSession).mockReset().mockResolvedValue(session)
  vi.mocked(startRpaElementSelector).mockReset().mockResolvedValue({ ...session, selectorActive: true })
  vi.mocked(getRpaElementSelectorResult).mockReset().mockResolvedValue(pickedResult)
  vi.mocked(consumeRpaAssistantUserPick).mockReset().mockResolvedValue({
    operationId: 'pick-op-1', nodeId: 'node-1', clientRef: '', nodeType: 'event-click', configPath: '/config/selector',
    nativeConfig: { selector: '.submit', findBy: 'cssSelector', selectorBindings: { '/config/selector': { source: 'user-pick', selected: { kind: 'cssSelector', selector: '.submit' } } } },
  })
})

describe('ElementSelectorPanel', () => {
  it('starts a forms list pick and shows all eight fieldset inputs before generic selector details', async () => {
    const formControls = Array.from({ length: 8 }, (_, index) => ({
      selector: `#launch-code-${index}`, labelText: `验证码第 ${index + 1} 位`,
      tagName: 'input', inputType: 'number', suggestedType: 'text-field', name: 'launch_code[]', currentValue: '',
    }))
    vi.mocked(getRpaElementSelectorResult).mockResolvedValue({
      ...pickedResult, tagName: 'fieldset', cssSelector: 'fieldset', xpath: '//fieldset',
      listData: {
        mode: 'form-controls', rootSelector: 'fieldset', controlCount: 8, formControls,
        form: { tagName: 'fieldset', isFormControl: false },
      },
    })
    render(<Harness
      initialState={state({ session })}
      node={{ ...node, type: 'forms', label: '表单', config: { formFields: [] } }}
      onDefinitionChange={vi.fn()}
    />)
    fireEvent.click(screen.getByRole('button', { name: '列表拾取' }))
    await waitFor(() => expect(startRpaElementSelector).toHaveBeenCalledTimes(1))
    const [profileId, mode, context] = vi.mocked(startRpaElementSelector).mock.calls[0]
    expect(profileId).toBe('profile-1')
    expect(mode).toBe('list-root')
    expect(JSON.parse(String(context))).toMatchObject({
      purpose: 'form-controls', grounding: { nodeType: 'forms', configPath: '/config/formPickerRoot/selector' },
    })
    await waitFor(() => expect(screen.getByRole('button', { name: '读取结果' })).toBeEnabled())
    fireEvent.click(screen.getByRole('button', { name: '读取结果' }))
    const controlsHeading = await screen.findByText('已识别表单控件')
    expect(screen.getByText('已选 8 / 8')).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: /验证码第 \d 位/ })).toHaveLength(8)
    expect(screen.getByRole('button', { name: '回填选中控件' })).toBeEnabled()
    expect(screen.getByText('表单控件列表')).toBeInTheDocument()
    expect(screen.queryByText('可能不是表单控件')).not.toBeInTheDocument()
    expect(screen.queryByText(/当前元素不像原生表单控件/)).not.toBeInTheDocument()
    expect(controlsHeading.compareDocumentPosition(screen.getByText('回填到当前节点')) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('explains an empty form list instead of silently hiding the detection result', () => {
    render(<Harness
      initialState={state({ result: {
        ...pickedResult, tagName: 'fieldset', listData: { mode: 'form-controls', formControls: [] },
      } })}
      node={{ ...node, type: 'forms', config: { formFields: [] } }}
      onDefinitionChange={vi.fn()}
    />)
    expect(screen.getByRole('status')).toHaveTextContent('当前表单范围内没有识别到可回填的控件')
    expect(screen.queryByText(/当前元素不像原生表单控件/)).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '回填选中控件' })).not.toBeInTheDocument()
  })

  it('auto-starts a wizard request with the exact selector IPC sequence', async () => {
    render(<Harness
      initialState={state({ autoStartRequest: { id: 'wizard-1', mode: 'single', source: 'ecommerce-wizard', label: 'Title' } })}
      node={{ ...node, type: 'get-text', label: 'Title', config: { selector: '', findBy: 'cssSelector' } }}
      onDefinitionChange={vi.fn()}
    />)

    await waitFor(() => expect(startRpaElementSelector).toHaveBeenCalledTimes(1))
    expect(startRpaDesignerSession).toHaveBeenCalledWith({ profileId: 'profile-1', targetUrl: 'about:blank' })
    const selectorContext = JSON.parse(String(vi.mocked(startRpaElementSelector).mock.calls[0][2]))
    expect(selectorContext.grounding).toMatchObject({ nodeId: 'node-1', nodeType: 'get-text', configPath: '/config/selector' })
    expect(await screen.findByText('等待页面点击')).toBeInTheDocument()
  })

  it('polls the active profile and consumes a completed selector result', async () => {
    vi.useFakeTimers()
    render(<Harness
      initialState={state({ session: { ...session, selectorActive: true } })}
      node={node}
      onDefinitionChange={vi.fn()}
    />)

    await act(async () => {
      vi.advanceTimersByTime(1000)
      await Promise.resolve()
    })
    expect(getRpaElementSelectorResult).toHaveBeenCalledWith('profile-1')
    vi.useRealTimers()
  })

  it('retains the form root and token across empty polls before applying selected controls', async () => {
    const formControls = [
      { selector: '#email', labelText: 'Email', suggestedType: 'text-field' },
      { selector: '#password', labelText: 'Password', suggestedType: 'text-field' },
      { selector: '#login', labelText: 'Username', suggestedType: 'text-field' },
      { selector: '#copilot', labelText: 'Copilot', suggestedType: 'checkbox' },
      { selector: '#marketing', labelText: 'Marketing', suggestedType: 'checkbox' },
    ]
    const formResult = {
      ...pickedResult, tagName: 'form', cssSelector: '#signup', xpath: '//form',
      listData: { mode: 'form-controls', rootSelector: '#signup', formControls },
      selectorCandidates: [{ candidateId: 'form-candidate', kind: 'cssSelector', selector: '#signup', label: 'Form', score: 100, stability: 'high', count: 1, rects: [], framePath: [], shadowPath: [], selectorAction: {} }],
    }
    vi.mocked(getRpaElementSelectorResult).mockResolvedValue({
      ...pickedResult, picked: false, cssSelector: '', xpath: '', listData: {}, userPickToken: '',
    }).mockResolvedValueOnce(formResult)
    vi.mocked(consumeRpaAssistantUserPick).mockResolvedValue({
      operationId: 'form-pick', nodeId: 'node-1', clientRef: '', nodeType: 'forms', configPath: '/config/formPickerRoot/selector',
      nativeConfig: {
        formPickerRoot: { selector: '#signup', findBy: 'cssSelector' },
        selectorBindings: { '/config/formPickerRoot/selector': { source: 'user-pick', selected: { selector: '#signup', kind: 'cssSelector' } } },
      },
    })
    const onResolvedSelectorAssignment = vi.fn()
    const onDefinitionChange = vi.fn()
    vi.useFakeTimers()
    try {
      render(<Harness
        initialState={state({ session: { ...session, selectorActive: true } })}
        node={{ ...node, type: 'forms', label: 'Form', config: { formFields: [] } }}
        onDefinitionChange={onDefinitionChange}
        onResolvedSelectorAssignment={onResolvedSelectorAssignment}
      />)
      for (let poll = 0; poll < 3; poll += 1) {
        await act(async () => { await vi.advanceTimersByTimeAsync(1000) })
      }
      expect(getRpaElementSelectorResult).toHaveBeenCalledTimes(3)
      expect(screen.queryByText('等待拾取结果')).not.toBeInTheDocument()
      fireEvent.click(screen.getByRole('button', { name: /Copilot/ }))
      fireEvent.click(screen.getByRole('button', { name: /Marketing/ }))
      await act(async () => { fireEvent.click(screen.getByRole('button', { name: '回填选中控件' })) })
      expect(consumeRpaAssistantUserPick).toHaveBeenCalledWith('pick_opaque', 'form-candidate')
      expect(onResolvedSelectorAssignment).toHaveBeenCalledTimes(1)
      expect(onResolvedSelectorAssignment.mock.calls[0][0]).toMatchObject({ configPath: '/config/formPickerRoot/selector' })
      expect(onResolvedSelectorAssignment.mock.calls[0][1].formFields.map((field: { selector: string }) => field.selector)).toEqual(['#email', '#password', '#login'])
      expect(onDefinitionChange).not.toHaveBeenCalled()
    } finally {
      vi.useRealTimers()
    }
  })

  it('consumes the one-use backend token before applying a selector patch', async () => {
    const onDefinitionChange = vi.fn<Parameters<DefinitionChangeHandler>, ReturnType<DefinitionChangeHandler>>()
    const onResolvedSelectorAssignment = vi.fn()
    render(<Harness initialState={state({ result: pickedResult })} node={node} onDefinitionChange={onDefinitionChange} onResolvedSelectorAssignment={onResolvedSelectorAssignment} />)

    fireEvent.click(screen.getByRole('button', { name: '回填 CSS Selector' }))
    await waitFor(() => expect(onResolvedSelectorAssignment).toHaveBeenCalledTimes(1))
    expect(consumeRpaAssistantUserPick).toHaveBeenCalledWith('pick_opaque', '')
    expect(onResolvedSelectorAssignment.mock.calls[0][0]).toMatchObject({ nodeId: 'node-1', configPath: '/config/selector' })
    expect(onDefinitionChange).not.toHaveBeenCalled()
    expect(getRpaElementSelectorResult).not.toHaveBeenCalled()
  })

  it('routes coordinate host strategies through backend resolution', async () => {
    const coordinateResult = {
      ...pickedResult,
      selectorAction: {
        actionHint: 'coordinate-click', requiresCoordinateClick: true, dynamicHost: true,
        hostSelector: '.submit', clickPoint: { x: 20, y: 30 },
      },
    }
    const onDefinitionChange = vi.fn<Parameters<DefinitionChangeHandler>, ReturnType<DefinitionChangeHandler>>()
    const onResolvedSelectorAssignment = vi.fn()
    render(<Harness initialState={state({ result: coordinateResult })} node={node} onDefinitionChange={onDefinitionChange} onResolvedSelectorAssignment={onResolvedSelectorAssignment} />)

    fireEvent.click(screen.getByRole('button', { name: '回填 CSS Selector' }))
    await waitFor(() => expect(consumeRpaAssistantUserPick).toHaveBeenCalledTimes(1))
    expect(onResolvedSelectorAssignment).toHaveBeenCalledTimes(1)
    expect(onDefinitionChange).not.toHaveBeenCalled()
  })
})

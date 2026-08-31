import { renderHook, waitFor } from '@testing-library/react'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import type { BrowserProfile } from '../../../../types'
import { createSelectorListCaptureDraft } from '../listCaptureModel'
import type { ElementSelectorState } from '../types'
import { useElementSelectorStateSync } from './useElementSelectorStateSync'

const profile = {
  profileId: 'profile-2',
  profileName: 'Profile 2',
  running: true,
} as BrowserProfile

describe('useElementSelectorStateSync', () => {
  it('clears stale session results when the selected profile changes', async () => {
    const initialState: ElementSelectorState = {
      profileId: 'profile-2',
      targetUrl: 'about:blank',
      selectorStartDelayMs: 0,
      session: {
        profileId: 'profile-1',
        profileName: 'Profile 1',
        debugPort: 9222,
        targetId: 'target-1',
        targetUrl: 'about:blank',
        title: '',
        connected: true,
        selectorActive: false,
        recorderActive: false,
      },
      result: { picked: true, cssSelector: '.old' } as ElementSelectorState['result'],
      formControls: [{ selector: '#old' }],
      history: [{ picked: true, cssSelector: '.old' } as ElementSelectorState['history'][number]],
      repair: null,
      listCapture: createSelectorListCaptureDraft(),
      listCaptureHistory: [],
      autoStartRequest: null,
    }

    const { result } = renderHook(() => {
      const [selectorState, setSelectorState] = useState(initialState)
      useElementSelectorStateSync({
        profiles: [profile],
        resolvedRunProfileId: 'profile-2',
        selectorState,
        setSelectorState,
      })
      return selectorState
    })

    await waitFor(() => expect(result.current.session).toBeNull())
    expect(result.current.result).toBeNull()
    expect(result.current.formControls).toEqual([])
    expect(result.current.history).toEqual([])
  })
})

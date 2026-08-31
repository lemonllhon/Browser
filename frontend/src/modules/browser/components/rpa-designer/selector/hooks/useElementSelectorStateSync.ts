import { type Dispatch, type SetStateAction, useEffect, useRef } from 'react'
import type { BrowserProfile } from '../../../../types'
import type { ElementSelectorState } from '../types'

type UseElementSelectorStateSyncParams = {
  profiles: BrowserProfile[]
  resolvedRunProfileId: string
  selectorState: ElementSelectorState
  setSelectorState: Dispatch<SetStateAction<ElementSelectorState>>
}

export function useElementSelectorStateSync({
  profiles,
  resolvedRunProfileId,
  selectorState,
  setSelectorState,
}: UseElementSelectorStateSyncParams) {
  const previousResolvedRunProfileIdRef = useRef('')

  useEffect(() => {
    const preferredProfileId = resolvedRunProfileId || profiles[0]?.profileId || ''
    if (!preferredProfileId) return
    const previousProfileId = previousResolvedRunProfileIdRef.current
    previousResolvedRunProfileIdRef.current = resolvedRunProfileId
    if (!selectorState.profileId) {
      setSelectorState(current => ({ ...current, profileId: preferredProfileId }))
      return
    }
    const canFollowRunProfile = !selectorState.session?.connected && !selectorState.session?.selectorActive
    if (canFollowRunProfile && previousProfileId && selectorState.profileId === previousProfileId && preferredProfileId !== previousProfileId) {
      setSelectorState(current => ({ ...current, profileId: preferredProfileId }))
    }
  }, [selectorState.profileId, selectorState.session?.connected, selectorState.session?.selectorActive, profiles, resolvedRunProfileId, setSelectorState])

  useEffect(() => {
    if (!selectorState.session || selectorState.session.profileId === selectorState.profileId) return
    setSelectorState(current => ({ ...current, session: null, result: null, formControls: [], history: [] }))
  }, [selectorState.profileId, selectorState.session, setSelectorState])

  useEffect(() => {
    if (!selectorState.session?.profileId) return
    const profile = profiles.find(item => item.profileId === selectorState.session?.profileId)
    if (!profile || profile.running) return
    setSelectorState(current => ({ ...current, session: null, result: null, formControls: [], history: [] }))
  }, [selectorState.session?.profileId, profiles, setSelectorState])
}

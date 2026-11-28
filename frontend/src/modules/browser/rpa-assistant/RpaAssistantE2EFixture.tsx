import { useCallback, useEffect, useRef, useState } from 'react'
import type { WorkflowDefinition } from '../components/rpa-designer/model/types'
import type { RpaAssistantCommitResult, RpaAssistantGenerationEvent, RpaAssistantPatchAdmission } from '../../../shared/backend/client'
import { ThemeProvider } from '../../../shared/theme'
import { CanvasGhostDiff } from './CanvasGhostDiff'
import { RpaAssistantDock } from './RpaAssistantDock'
import { useRpaAssistant, type RpaAssistantTransport } from './useRpaAssistant'
import { RepairFailureView } from './RepairFailureView'
import { AssistantSessionList, type AssistantSessionAPI } from './AssistantSessionList'
import { AIProviderSettingsSection } from '../../settings/AIProviderSettingsSection'
import type { AIProviderApi } from '../../settings/aiProviderApi'

const baseDefinition: WorkflowDefinition = {
  schemaVersion: 1,
  nodes: [{ id: 'trigger-1', type: 'trigger', label: 'Start', x: 100, y: 160, config: {} }],
  edges: [],
  variables: {},
  settings: {},
}

export function RpaAssistantE2EFixture() {
  const scenario = new URLSearchParams(window.location.search).get('assistantState') || 'patch'
  const [definition, setDefinition] = useState(baseDefinition)
  const [fixtureCancelled, setFixtureCancelled] = useState(false)
  const definitionRef = useRef(definition)
  const lockRef = useRef('')
  const releaseMutationLock = useCallback((token: string) => {
    if (lockRef.current === token) lockRef.current = ''
  }, [])
  const transportRef = useRef(createFixtureTransport(scenario, () => setFixtureCancelled(true)))
  useEffect(() => { definitionRef.current = definition }, [definition])
  const assistant = useRpaAssistant({
    workflowId: 'fixture-workflow',
    definitionRef,
    profileId: 'fixture-profile',
    selectedNodeIds: ['trigger-1'],
    updateDefinition: (updater, options) => {
      if (lockRef.current && options?.mutationBypassToken !== lockRef.current) return
      setDefinition(current => updater(current))
    },
    acquireMutationLock: () => {
      if (lockRef.current) return null
      lockRef.current = 'fixture-lock'
      return lockRef.current
    },
    releaseMutationLock,
    transport: transportRef.current,
    attachmentAPI: {},
  })

  useEffect(() => {
    assistant.open()
    assistant.setPrompt('Search products and extract title and price.')
  }, [])

  const preview = assistant.state.admission?.preview || null
  if (scenario === 'repair') return <ThemeProvider><main className="min-h-screen bg-[var(--color-bg-primary)] p-4"><div className="mx-auto max-w-2xl border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] p-4"><RepairFailureView state={fixtureRepairState()} onStart={() => {}} onCancel={() => {}} onScreenshotChange={() => {}} onFullRerun={() => {}} onResume={() => {}} /></div></main></ThemeProvider>
  if (scenario === 'sessions') return <ThemeProvider><main className="h-screen bg-[var(--color-bg-primary)] p-3"><aside className="ml-auto flex h-full w-[400px] flex-col border border-[var(--color-border-default)] bg-[var(--color-bg-surface)]"><AssistantSessionList api={fixtureSessionAPI} onOpenSettings={() => {}} onOpenRun={() => {}} /></aside></main></ThemeProvider>
  if (scenario === 'settings') return <ThemeProvider><main className="min-h-screen bg-[var(--color-bg-primary)] p-3"><AIProviderSettingsSection api={fixtureSettingsAPI} /></main></ThemeProvider>
  return (
    <ThemeProvider>
      <main className="h-screen overflow-hidden bg-[var(--color-bg-primary)] p-3 text-[var(--color-text-primary)]" data-rpa-assistant-fixture={scenario}>
        <div className="flex h-full min-w-0">
          {fixtureCancelled && assistant.state.status !== 'cancelled' ? <div className="fixed bottom-3 left-3 z-50 text-xs">Cancelled</div> : null}
          <section className="relative min-w-0 flex-1 overflow-auto border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)]" data-testid="fixture-canvas">
            <div className="absolute left-3 top-3 z-30 text-xs text-[var(--color-text-muted)]">Fixture workflow</div>
            <div className="relative h-[900px] w-[1320px] bg-[radial-gradient(circle_at_1px_1px,var(--color-border-muted)_1px,transparent_0)] [background-size:24px_24px]">
              <CanvasGhostDiff preview={preview} offsetX={0} offsetY={0} width={1320} height={900} focusedChangeId={assistant.focusedChangeId} />
              {definition.nodes.map(node => (
                <div key={node.id} className="absolute flex h-[108px] w-[218px] items-center rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] px-3 text-sm shadow-sm" style={{ left: node.x, top: node.y }}>{node.label}</div>
              ))}
            </div>
          </section>
          <RpaAssistantDock assistant={assistant} selectedNodeCount={1} screenshotMetadata={assistant.state.context?.screenshot || null} onOpenSettings={() => {}} onTrialRun={() => {}} onOpenRun={() => {}} />
        </div>
      </main>
    </ThemeProvider>
  )
}

function fixtureRepairState() {
  return { phase: 'applied' as const, runId: 'run', stepId: 'step', nodeId: 'delay', sessionId: 'session', requestId: 'request', admissionId: 'admission', includeScreenshot: false, error: '', recovery: { defaultRecovery: 'full_rerun' as const, resumeSafe: true, resumeReasons: [], checkpointId: 'checkpoint', checkpointDigest: 'a'.repeat(64), stateDigest: 'b'.repeat(64) }, preview: { schemaVersion: 1, eligible: true, category: 'timeout' as const, attemptsUsed: 1, attemptsMaximum: 2, exhausted: false, resumeAvailable: true, defaultRecovery: 'full_rerun' as const, snapshotId: 'snapshot', evidence: { errorCode: 'timeout', categories: ['typed-error', 'redacted-page-context'], durationMs: 900, pageOrigin: 'https://fixture.invalid', contextBytes: 2048, redactionCount: 3, neighborNodeCount: 1 }, scope: { schemaVersion: 1, scopeId: 'scope-opaque', digest: 'c'.repeat(64), failureChainId: 'chain', workflowId: 'workflow', baseDefinitionHash: 'd'.repeat(64), executionHash: 'e'.repeat(64), catalogVersion: 1, catalogHash: 'f'.repeat(64), failedRunId: 'run', failedStepId: 'step', failedNodeId: 'delay', category: 'timeout' as const, allowedNodeIds: ['delay'], allowedEdgeIds: ['edge'], attachmentBoundaries: [{ sourceNodeId: 'trigger', targetNodeId: 'delay', edgeId: 'edge' }], operationKinds: ['updateNode'], writablePaths: { delay: ['/config/delay'] }, allowedNewNodeTypes: [], allowedNewNodePaths: {}, evidenceDigest: '1'.repeat(64), issuedAt: '2026-08-31T00:00:00Z', expiresAt: '2026-09-01T00:00:00Z' } } }
}

const fixtureSession = { sessionId: 'session', workflowId: 'workflow', runId: 'run', runAvailable: true, status: 'active', redactedUserText: 'Repair controlled fixture', redactedAssistantText: 'Scoped repair admitted.', decision: 'committed', provider: 'fixture', model: 'fixture-v1', protocol: 'responses', usage: { inputTokens: 420, outputTokens: 80, totalTokens: 500 }, definitionHash: 'a'.repeat(64), eventCount: 2, sizeBytes: 256, createdAt: '2026-08-31T00:00:00Z', updatedAt: '2026-08-31T00:00:00Z', expiresAt: '2026-09-30T00:00:00Z', events: [] }
const fixtureSessionAPI: AssistantSessionAPI = { list: async () => ({ sessions: [fixtureSession] }), load: async () => fixtureSession, clear: async () => ({ deletedSessions: 1, deletedEvents: 2, physicalErasureComplete: true, code: 'cleared' }), settings: async () => fixtureProviderSnapshot() }
const fixtureSettingsAPI: AIProviderApi = { getSettings: async () => fixtureProviderSnapshot(), saveMetadata: async input => ({ ...fixtureProviderSnapshot(), ...input, revision: 2 }), replaceKey: async () => fixtureProviderSnapshot(), deleteKey: async () => fixtureProviderSnapshot(), startDiscovery: async input => input.requestId || 'request', cancelDiscovery: async () => true, startCapabilityTest: async (_revision, _mode, requestId) => requestId, cancelCapabilityTest: async () => true, onOperation: () => () => {}, openSecretStoreHelp: async () => {}, clearSessions: async () => ({ deletedSessions: 1, deletedEvents: 2, physicalErasureComplete: true, code: 'cleared' }), purgeForDowngrade: async () => ({ code: 'purged', credentialDeleted: true, physicalErasureComplete: true, privateDirectoryRemoved: true, downgradeAllowed: true }) }
function fixtureProviderSnapshot() { return { revision: 1, serviceUrl: 'https://fixture.invalid/v1', protocol: 'responses' as const, model: 'fixture-v1', endpoints: { modelsUrl: 'https://fixture.invalid/v1/models', responsesUrl: 'https://fixture.invalid/v1/responses', chatCompletionsUrl: 'https://fixture.invalid/v1/chat/completions', messagesUrl: 'https://fixture.invalid/v1/messages' }, screenshotPolicy: 'ask' as const, conversationRetentionEnabled: true, conversationRetentionDays: 30, capability: null, keyState: 'available' as const, keyMask: '********', keyCleanupPending: false } }

function createFixtureTransport(scenario: string, onCancelled: () => void): RpaAssistantTransport {
  let listener: ((event: RpaAssistantGenerationEvent) => void) | null = null
  let sequence = 0
  let admission: RpaAssistantPatchAdmission | null = null
  let startInput: Parameters<RpaAssistantTransport['start']>[0] | null = null
  const emit = (type: RpaAssistantGenerationEvent['type'], stage: string, payload: Record<string, unknown>, terminal = false) => {
    if (!listener || !startInput) return
    listener({ schemaVersion: 1, sessionId: startInput.sessionId, requestId: startInput.requestId, sequence: ++sequence, type, stage, terminal, payload })
  }
  return {
    providerConfigured: async () => scenario !== 'unconfigured',
    imagePolicy: async () => 'ask',
    captureContext: async profileId => ({
      snapshotId: 'fixture-snapshot', profileId, targetId: 'fixture-target', url: 'https://fixture.invalid/search', title: 'Product search',
      capturedAt: new Date().toISOString(), domSignature: 'fixture-dom', elementCount: 12, classification: 'public',
      redactedCount: 3, truncatedCount: 0, serializedBytes: 2048, unresolvedCapabilities: [], screenshot: null,
    }),
    start: async input => {
      startInput = input
      admission = fixtureAdmission(input.baseDefinitionHash, input.sessionId, input.requestId, input.workflowId)
      if (scenario === 'context') return
      if (scenario === 'clarification') {
        emit('clarification', 'required', { round: 1, questions: [{ questionId: 'output', prompt: 'Which output format?', answerKind: 'single_choice', options: ['CSV', 'JSON'], blockingReason: 'Export format is required.' }] })
        emit('completed', 'clarification_required', { result: 'clarification_required' }, true)
        return
      }
      if (scenario === 'validation-failure') {
        emit('validation', 'complete', { preview: { ...admission.preview, applyEnabled: false, blockingReasons: ['Generated graph has an invalid branch.'], validation: { ...admission.preview.validation, status: 'error', applyEnabled: false, blockingReasons: ['Generated graph has an invalid branch.'] } } })
        emit('failed', 'failed', { code: 'patch_validation_failed', message: 'Generated graph has an invalid branch.', retriable: false }, true)
        return
      }
      if (scenario === 'stale') {
        emit('failed', 'failed', { code: 'workflow_stale', message: 'Workflow changed.', retriable: false }, true)
        return
      }
      if (scenario === 'cancelled' || scenario === 'generating') {
        emit('generation', 'requesting_patch', {})
        return
      }
      emit('admission', 'ready', { admission })
      emit('completed', 'patch_ready', { result: 'patch_ready', admission }, true)
    },
    clarify: async () => {},
    cancel: async () => {
      await Promise.resolve()
      emit('cancelled', 'cancelled', { code: 'cancelled', message: 'Assistant request was cancelled.' }, true)
      onCancelled()
      return true
    },
    subscribe: (_sessionId, callback) => { listener = callback; return () => { listener = null } },
    commit: async (_admissionId, workflowId, current) => {
      if (scenario === 'applying') return new Promise<RpaAssistantCommitResult<WorkflowDefinition>>(() => {})
      const next: WorkflowDefinition = { ...current, nodes: [...current.nodes, { id: 'node-fixed-1', type: 'get-text', label: 'Extract title', x: 420, y: 160, config: {} }] }
      return { schemaVersion: 1, admissionId: admission?.admissionId || '', workflowId, definition: next, definitionHash: 'b'.repeat(64), executionHash: 'c'.repeat(64), idMap: { title: 'node-fixed-1' }, validation: admission!.preview.validation, risk: admission!.preview.risk, committedAt: new Date().toISOString() }
    },
    recover: async () => { throw new Error('No committed fixture result.') },
    revokeAdmission: async () => true,
    closeSession: async () => {},
    issueImages: async () => { throw new Error('No image fixture.') },
    revokeImages: async () => true,
  }
}

function fixtureAdmission(baseDefinitionHash: string, sessionId: string, requestId: string, workflowId: string): RpaAssistantPatchAdmission {
  return {
    schemaVersion: 1,
    admissionId: 'admission-fixture-00000001',
    sessionId,
    requestId,
    workflowId,
    state: 'active',
    createdAt: new Date().toISOString(),
    expiresAt: new Date(Date.now() + 600_000).toISOString(),
    baseDefinitionHash,
    definitionHash: 'b'.repeat(64),
    executionHash: 'c'.repeat(64),
    snapshotId: 'fixture-snapshot',
    catalogHash: 'd'.repeat(64),
    catalogVersion: 1,
    promptVersion: 'workflow-generation.v1',
    providerVersion: 'fixture/model/responses',
    preview: {
      nodes: [{ id: 'node-fixed-1', kind: 'added', after: { id: 'node-fixed-1', type: 'get-text', label: 'Extract title', x: 420, y: 160 } }],
      edges: [{ id: 'edge-fixed-1', kind: 'added', after: { id: 'edge-fixed-1', source: 'trigger-1', target: 'node-fixed-1', label: '', condition: '', edgeType: 'normal', pathStrategy: 'bezier', description: '', sourceX: 318, sourceY: 214, targetX: 420, targetY: 214 } }],
      unresolvedRequirements: [],
      validation: { schemaVersion: 1, status: 'pass', findings: [], applyEnabled: true, blockingReasons: [] },
      risk: { level: 'low', findings: [], actionIds: [] },
      idMap: { title: 'node-fixed-1' },
      applyEnabled: true,
      blockingReasons: [],
    },
  }
}

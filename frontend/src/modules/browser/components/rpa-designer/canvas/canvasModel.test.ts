import { Square } from 'lucide-react'
import { describe, expect, it } from 'vitest'
import type { WorkflowDefinition } from '../model/types'
import {
  groupBlockTemplatesForLibrary,
  normalizeBlockLibraryPinnedState,
  updateWorkflowNodeConfigWithRuntimeRenames,
} from './canvasModel'
import type { BlockTemplate } from './types'

function block(type: string, label: string, group: BlockTemplate['group']): BlockTemplate {
  return {
    type,
    label,
    group,
    icon: Square,
    description: `${label} description`,
    defaultConfig: {},
    automaCategory: group,
    automaId: type,
    docsUrl: '',
    editComponent: `Edit${label}`,
    runnerHandler: type,
    registryStatus: 'aligned',
  }
}

describe('canvas model', () => {
  it('filters persisted preferences and sorts pinned then favorite blocks', () => {
    const registry = [block('delay', 'Delay', '通用'), block('note', 'Note', '通用'), block('click', 'Click', 'Web 点击互动')]
    const pinnedState = normalizeBlockLibraryPinnedState(
      { favorites: ['delay', 'missing'], pinned: ['note', 'missing'] },
      new Set(registry.map(item => item.type)),
    )
    expect(pinnedState).toEqual({ favorites: ['delay'], pinned: ['note'] })
    expect(groupBlockTemplatesForLibrary(registry, '', pinnedState)[0].blocks.map(item => item.type)).toEqual(['note', 'delay'])
    expect(groupBlockTemplatesForLibrary(registry, 'click', pinnedState)).toMatchObject([{ group: 'Web 点击互动', blocks: [{ type: 'click' }] }])
  })

  it('renames runtime references only in downstream nodes', () => {
    const definition: WorkflowDefinition = {
      schemaVersion: 1,
      nodes: [
        { id: 'email', type: 'email', label: 'Email', x: 0, y: 0, config: { emailVariableName: 'oldEmail' } },
        { id: 'next', type: 'forms', label: 'Next', x: 1, y: 1, config: { value: '{{variables.oldEmail}}', sourceEmailVariableName: 'oldEmail' } },
        { id: 'other', type: 'forms', label: 'Other', x: 2, y: 2, config: { value: '{{variables.oldEmail}}' } },
      ],
      edges: [{ id: 'edge', source: 'email', target: 'next' }],
      variables: {},
      settings: {},
    }
    const updated = updateWorkflowNodeConfigWithRuntimeRenames(definition, 'email', 'emailVariableName', 'newEmail')
    expect(updated.nodes[0].config.emailVariableName).toBe('newEmail')
    expect(updated.nodes[1].config).toEqual({ value: '{{variables.newEmail}}', sourceEmailVariableName: 'newEmail' })
    expect(updated.nodes[2]).toBe(definition.nodes[2])
  })
})

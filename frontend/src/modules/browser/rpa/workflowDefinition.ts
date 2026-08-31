import type { WorkflowDefinition } from './types'

export function stringifyWorkflowDefinition(definition: WorkflowDefinition): string {
  return JSON.stringify({
    schemaVersion: 1,
    nodes: definition.nodes,
    edges: definition.edges,
    variables: definition.variables || {},
    settings: definition.settings || {},
  })
}

export function parseWorkflowDefinitionEnvelope(value: string): WorkflowDefinition {
  const parsed = JSON.parse(value) as Partial<WorkflowDefinition>
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error('Workflow definition must be an object')
  }
  const variables = stringRecord(parsed.variables)
  const settings = stringRecord(parsed.settings)
  return {
    schemaVersion: Number(parsed.schemaVersion) || 1,
    nodes: Array.isArray(parsed.nodes) ? parsed.nodes : [],
    edges: Array.isArray(parsed.edges) ? parsed.edges : [],
    variables,
    settings,
  }
}

function stringRecord(value: unknown): Record<string, string> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return {}
  return Object.fromEntries(Object.entries(value).filter((entry): entry is [string, string] => typeof entry[1] === 'string'))
}

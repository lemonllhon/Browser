import type { BlockTemplate } from '../canvas/types'
import { cloneConfig } from './configValue'
import type { BlockGroupKey, RpaBlockType, WorkflowNodeConfig } from './types'
import {
  normalizeRpaCatalogNodeType,
  rpaCatalogNodeFor,
  rpaNodeCatalog,
} from '../../../rpa/nodeCatalog'
import { rpaNodeIcon } from '../../../rpa/nodeIcons'
import { rpaNodeViewFor } from '../../../rpa/nodeViewRegistry'
import { normalizeLegacyBlockType } from '../workflow/automaImport'

export const blockTemplates: BlockTemplate[] = rpaNodeCatalog.nodes.map(node => {
  const view = rpaNodeViewFor(node.type)
  return {
    type: node.type,
    label: node.label,
    group: node.group as BlockGroupKey,
    icon: rpaNodeIcon(view?.iconKey || node.type),
    description: node.description,
    defaultConfig: cloneConfig(node.defaultConfig) as WorkflowNodeConfig,
    automaCategory: node.automaCategory,
    automaId: node.automaId,
    docsUrl: node.docsUrl,
    editComponent: view?.editorId || 'EditBlock',
    runnerHandler: node.runnerHandler,
    registryStatus: node.registryStatus === 'compat' ? 'compat' : 'aligned',
  }
})

export function blockTemplateFor(type: RpaBlockType): BlockTemplate {
  return blockTemplates.find(template => template.type === normalizeBlockType(type)) || blockTemplates[0]
}

export function normalizeBlockType(value: unknown): RpaBlockType {
  const rawType = typeof value === 'string' ? value : ''
  const legacyType = normalizeLegacyBlockType(rawType)
  return (normalizeRpaCatalogNodeType(legacyType) || 'new-tab') as RpaBlockType
}

export function catalogDefaultConfigFor(type: RpaBlockType): WorkflowNodeConfig {
  return cloneConfig(rpaCatalogNodeFor(normalizeBlockType(type))?.defaultConfig || {}) as WorkflowNodeConfig
}

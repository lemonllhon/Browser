import { downloadJsonFile } from './download'
import { cloneConfig } from './configValue'
import { makeNodeID } from './ids'
import type { RpaBlockType } from './types'
import { rpaNodeCatalog } from '../../../rpa/nodeCatalog'
import { instantiateWorkflowTemplate, workflowTemplateBlueprints } from '../../../rpa/workflowTemplates'
import { rpaNodeViewFor } from '../../../rpa/nodeViewRegistry'

export const controlFlowBlockTypes = new Set(rpaNodeCatalog.nodes.filter(node => node.controlFlow).map(node => node.type))

export function downloadRpaDesignerNodeSchemaManifest() {
  downloadJsonFile('trace-rpa-designer-node-schema.json', createRpaDesignerNodeSchemaManifest())
}

export function createRpaDesignerNodeSchemaManifest() {
  const nodes = rpaNodeCatalog.nodes.map(node => ({
    type: node.type,
    label: node.label,
    group: node.group,
    description: node.description,
    automaCategory: node.automaCategory,
    automaId: node.automaId,
    docsUrl: node.docsUrl,
    editComponent: rpaNodeViewFor(node.type)?.editorId || 'EditBlock',
    runnerHandler: node.runnerHandler,
    registryStatus: node.registryStatus,
    defaultConfig: cloneConfig(node.legacyDefaultConfig),
    creationDefaultConfig: cloneConfig(node.defaultConfig),
    sections: cloneConfig(node.sections
      .map(section => ({ ...section, fields: section.fields.filter(field => !('uiHidden' in field) || !field.uiHidden) }))
      .filter(section => section.fields.length > 0)),
    runnerSemantics: {
      handler: node.runnerHandler,
      outputPorts: node.ports.map(port => ({
        edgeType: port.edgeType,
        label: port.label,
        condition: port.condition,
      })),
      runtimeStateKeys: [...node.runtimeStateKeys],
      controlFlow: node.controlFlow,
      disableBlockSupported: Object.prototype.hasOwnProperty.call(node.legacyDefaultConfig, 'disableBlock'),
    },
  }))
  return {
    schemaVersion: 1,
    kind: 'trace-rpa-designer-node-schema',
    exportedAt: new Date().toISOString(),
    nodeCount: nodes.length,
    templateCount: workflowTemplateBlueprints.length,
    nodes,
    templates: workflowTemplateBlueprints.map(template => {
      const definition = instantiateWorkflowTemplate(template.key, type => makeNodeID(type as RpaBlockType))
      return {
        key: template.key,
        title: template.title,
        category: template.category,
        description: template.description,
        tags: [...template.tags],
        kind: template.kind,
        nodeCount: definition.nodes.length,
        edgeCount: definition.edges.length,
        definition,
      }
    }),
  }
}

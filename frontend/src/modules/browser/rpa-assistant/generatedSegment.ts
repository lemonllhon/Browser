import type { WorkflowDefinition } from '../components/rpa-designer/model/types'

export type GeneratedSegment = {
	admissionId: string
	nodeIds: string[]
	firstNodeId: string
	lastNodeIds: string[]
	definition: WorkflowDefinition
	continuationRequired: boolean
}

export function generatedSegment(admissionId: string, before: WorkflowDefinition, after: WorkflowDefinition, continuationRequired = false, changedNodeIds: string[] = []): GeneratedSegment | null {
	const existing = new Set(before.nodes.map(node => node.id))
	const ids = changedNodeIds.length > 0 ? changedNodeIds : after.nodes.filter(node => !existing.has(node.id)).map(node => node.id)
	return generatedSegmentFromNodeIds(admissionId, after, ids, continuationRequired)
}

export function extendGeneratedSegment(segment: GeneratedSegment, previousNodeIds: string[], definition: WorkflowDefinition): GeneratedSegment {
	return generatedSegmentFromNodeIds(segment.admissionId, definition, [...previousNodeIds, ...segment.nodeIds], segment.continuationRequired) || segment
}

function generatedSegmentFromNodeIds(admissionId: string, definition: WorkflowDefinition, ids: string[], continuationRequired: boolean): GeneratedSegment | null {
	const nodeIds = new Set(ids)
	const added = definition.nodes.filter(node => nodeIds.has(node.id))
	if (added.length === 0) return null
	const internalEdges = definition.edges.filter(edge => nodeIds.has(edge.source) && nodeIds.has(edge.target))
	const incoming = new Set(internalEdges.map(edge => edge.target))
	const outgoing = new Set(internalEdges.map(edge => edge.source))
	const ordered = [...added].sort((left, right) => left.x - right.x || left.y - right.y || left.id.localeCompare(right.id))
	return {
		admissionId,
		nodeIds: ordered.map(node => node.id),
		firstNodeId: ordered.find(node => !incoming.has(node.id))?.id || ordered[0].id,
		lastNodeIds: ordered.filter(node => !outgoing.has(node.id)).map(node => node.id),
		definition,
		continuationRequired,
	}
}

export function generatedSegmentRunDefinition(segment: GeneratedSegment, definition: WorkflowDefinition = segment.definition): WorkflowDefinition {
	const nodeIds = new Set(segment.nodeIds)
	return {
		...definition,
		edges: definition.edges.filter(edge => !nodeIds.has(edge.source) || nodeIds.has(edge.target)),
	}
}

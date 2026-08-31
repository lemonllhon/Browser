import type { ProtoRpaDesignerPackage } from '../../../../../shared/ipc/rpaDesigner'
import { arrayFromUnknown, recordFromUnknown, stringFromUnknown } from '../model/configValue'
import type { WorkflowDefinition } from '../model/types'
import type {
  DesignerPackageForm,
  DesignerPackageImportItem,
  DesignerPackageMeta,
  DesignerPackageReuseScope,
  DesignerPackageType,
} from './types'

export const designerPackageTypeOptions: Array<{ value: DesignerPackageType; label: string }> = [
  { value: 'workflow-fragment', label: '工作流片段' },
  { value: 'blocks-group', label: '模块组' },
  { value: 'block-package', label: '节点包' },
]

export const packageReuseScopeOptions = [
  { value: 'current-workflow', label: '仅当前工作流' },
  { value: 'export-import', label: '通过导入导出复用' },
]

export function createDesignerPackageForm(packageId: string, definitionJson: string): DesignerPackageForm {
  const packageMeta = designerPackageMetaFromDefinition(definitionJson)
  return {
    packageId,
    name: '',
    description: '',
    packageType: 'workflow-fragment',
    packageVersion: packageMeta.version,
    dependenciesText: packageMeta.dependencies.join('\n'),
    reuseScope: packageMeta.reuseScope,
    definitionJson,
  }
}

export function upsertDesignerPackage(packages: ProtoRpaDesignerPackage[], next: ProtoRpaDesignerPackage): ProtoRpaDesignerPackage[] {
  const merged = [next, ...packages.filter(item => item.packageId !== next.packageId)]
  return merged.sort((left, right) => new Date(right.updatedAt || right.createdAt).getTime() - new Date(left.updatedAt || left.createdAt).getTime())
}

export function normalizeDesignerPackageType(value: string): DesignerPackageType {
  return designerPackageTypeOptions.some(option => option.value === value) ? value as DesignerPackageType : 'workflow-fragment'
}

export function normalizeDesignerPackageReuseScope(value: string): DesignerPackageReuseScope {
  return packageReuseScopeOptions.some(option => option.value === value) ? value as DesignerPackageReuseScope : 'current-workflow'
}

export function designerPackageReuseScopeText(value: string): string {
  if (value === 'export-import') return '导入导出复用'
  return '当前工作流'
}

export function packageMetaFromForm(form: DesignerPackageForm): DesignerPackageMeta {
  return {
    version: stringFromUnknown(form.packageVersion) || '1.0.0',
    dependencies: form.dependenciesText
      .split(/\r?\n|,/)
      .map(item => item.trim())
      .filter(Boolean),
    reuseScope: normalizeDesignerPackageReuseScope(form.reuseScope),
  }
}

export function designerPackageMetaFromDefinition(definitionJson: string): DesignerPackageMeta {
  try {
    const parsed = recordFromUnknown(JSON.parse(definitionJson || '{}'))
    return normalizeDesignerPackageMeta(parsed.packageMeta)
  } catch {
    return normalizeDesignerPackageMeta(undefined)
  }
}

export function normalizeDesignerPackageMeta(value: unknown): DesignerPackageMeta {
  const record = recordFromUnknown(value)
  const dependencies = arrayFromUnknown(record.dependencies)
    .map(item => stringFromUnknown(item))
    .filter(Boolean)
  return {
    version: stringFromUnknown(record.version) || '1.0.0',
    dependencies,
    reuseScope: normalizeDesignerPackageReuseScope(stringFromUnknown(record.reuseScope)),
  }
}

export function definitionJsonWithDesignerPackageMeta(definitionJson: string, meta: DesignerPackageMeta & { updatedAt?: string }, parseDefinition: (value: string) => WorkflowDefinition): string {
  let parsed: Record<string, unknown>
  try {
    parsed = recordFromUnknown(JSON.parse(definitionJson || '{}'))
  } catch {
    parsed = recordFromUnknown(parseDefinition(definitionJson))
  }
  return JSON.stringify({
    ...parsed,
    packageMeta: {
      version: stringFromUnknown(meta.version) || '1.0.0',
      dependencies: Array.isArray(meta.dependencies) ? meta.dependencies.map(item => stringFromUnknown(item)).filter(Boolean) : [],
      reuseScope: normalizeDesignerPackageReuseScope(meta.reuseScope),
      updatedAt: meta.updatedAt || new Date().toISOString(),
    },
  })
}

export function designerPackageExportPayload(workflowId: string, packages: ProtoRpaDesignerPackage[], kind: 'trace-rpa-designer-package' | 'trace-rpa-designer-packages') {
  const items = packages.map(item => ({
    packageId: item.packageId,
    workflowId: item.workflowId,
    name: item.name,
    description: item.description,
    packageType: normalizeDesignerPackageType(item.packageType),
    packageMeta: designerPackageMetaFromDefinition(item.definitionJson),
    definitionJson: item.definitionJson,
    nodeCount: item.nodeCount,
    edgeCount: item.edgeCount,
    createdAt: item.createdAt,
    updatedAt: item.updatedAt,
  }))
  const base = {
    schemaVersion: 1,
    kind,
    workflowId,
    exportedAt: new Date().toISOString(),
  }
  return kind === 'trace-rpa-designer-package'
    ? { ...base, package: items[0] || null }
    : { ...base, packages: items }
}

export function designerPackagesFromImportFile(value: unknown): DesignerPackageImportItem[] {
  if (Array.isArray(value)) return value.map(normalizeDesignerPackageImportItem)
  const root = recordFromUnknown(value)
  if (Object.keys(root).length === 0) throw new Error('导入文件必须是 JSON 对象或包数组')
  if (Array.isArray(root.packages)) return root.packages.map(normalizeDesignerPackageImportItem)
  const packageRecord = root.package && typeof root.package === 'object' && !Array.isArray(root.package)
    ? root.package
    : root
  return [normalizeDesignerPackageImportItem(packageRecord)]
}

export function normalizeDesignerPackageImportItem(value: unknown): DesignerPackageImportItem {
  const record = recordFromUnknown(value)
  const name = stringFromUnknown(record.name) || '导入包'
  const definitionJson = definitionJsonFromPackageImport(record)
  const packageMeta = record.packageMeta || record.meta
    ? normalizeDesignerPackageMeta(record.packageMeta || record.meta)
    : designerPackageMetaFromDefinition(definitionJson)
  return {
    sourcePackageId: stringFromUnknown(record.packageId),
    name,
    description: stringFromUnknown(record.description),
    packageType: normalizeDesignerPackageType(stringFromUnknown(record.packageType)),
    packageMeta,
    definitionJson,
  }
}

export function definitionJsonFromPackageImport(record: Record<string, unknown>): string {
  const definitionJson = typeof record.definitionJson === 'string' ? record.definitionJson.trim() : ''
  if (definitionJson) {
    validateDesignerPackageDefinition(definitionJson)
    return definitionJson
  }
  const definition = record.definition || record.workflowDefinition
  if (definition && typeof definition === 'object' && !Array.isArray(definition)) {
    const text = JSON.stringify(definition)
    validateDesignerPackageDefinition(text)
    return text
  }
  throw new Error('导入包缺少 definitionJson 或 definition')
}

export function validateDesignerPackageDefinition(definitionJson: string) {
  let parsed: unknown
  try {
    parsed = JSON.parse(definitionJson)
  } catch {
    throw new Error('导入包的 definitionJson 不是合法 JSON')
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error('导入包的 definitionJson 必须是对象 JSON')
  }
}

export function uniqueDesignerPackageName(baseName: string, usedNames: Set<string>): string {
  const base = baseName.trim() || '导入包'
  if (!usedNames.has(base)) return base
  const imported = `${base} 导入`
  if (!usedNames.has(imported)) return imported
  for (let index = 2; index < 1000; index += 1) {
    const candidate = `${imported} ${index}`
    if (!usedNames.has(candidate)) return candidate
  }
  return `${imported} ${Date.now()}`
}

export function designerPackageTypeText(value: string): string {
  return designerPackageTypeOptions.find(option => option.value === value)?.label || '工作流片段'
}

export function designerPackageBadgeVariant(value: string): 'default' | 'success' | 'error' | 'warning' | 'info' {
  if (value === 'blocks-group') return 'info'
  if (value === 'block-package') return 'warning'
  return 'default'
}

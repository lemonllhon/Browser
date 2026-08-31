export type DesignerPackageType = 'workflow-fragment' | 'blocks-group' | 'block-package'

export type DesignerPackageReuseScope = 'current-workflow' | 'export-import'

export type DesignerPackageForm = {
  packageId: string
  name: string
  description: string
  packageType: DesignerPackageType
  packageVersion: string
  dependenciesText: string
  reuseScope: DesignerPackageReuseScope
  definitionJson: string
}

export type DesignerPackageImportItem = {
  sourcePackageId?: string
  name: string
  description: string
  packageType: DesignerPackageType
  packageMeta: DesignerPackageMeta
  definitionJson: string
}

export type DesignerPackageMeta = {
  version: string
  dependencies: string[]
  reuseScope: DesignerPackageReuseScope
}

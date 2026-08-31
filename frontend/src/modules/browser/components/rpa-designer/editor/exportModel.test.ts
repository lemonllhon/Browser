import { describe, expect, it } from 'vitest'
import {
  buildDesignerExportPreview,
  designerExportCsvRows,
  designerExportPlainText,
  designerExportSourceText,
  designerExportTypeText,
  exportFieldMappingRowsFromValue,
  exportFieldMappingsConfigFromRows,
} from './exportModel'

describe('export editor model', () => {
  it('normalizes and serializes field mappings without changing config fields', () => {
    const rows = exportFieldMappingRowsFromValue([
      { id: 'price-row', from: 'price', to: '售价', include: true },
      { key: 'secret', label: '私密', export: false },
    ])

    expect(rows).toEqual([
      { id: 'price-row', source: 'price', target: '售价', enabled: true },
      { id: 'export-field-2-secret', source: 'secret', target: '私密', enabled: false },
    ])
    expect(exportFieldMappingsConfigFromRows(rows)).toEqual([
      { id: 'price-row', source: 'price', target: '售价', enabled: true },
      { id: 'export-field-2-secret', source: 'secret', target: '私密', enabled: false },
    ])
    expect(exportFieldMappingRowsFromValue('name => 名称\nprice=售价')).toEqual([
      { id: 'export-field-1-name', source: 'name', target: '名称', enabled: true },
      { id: 'export-field-2-price', source: 'price', target: '售价', enabled: true },
    ])
  })

  it('builds the mapped, excluded, ordered, and row-limited CSV preview', () => {
    const preview = buildDesignerExportPreview({
      type: 'csv',
      dataToExport: 'data-columns',
      previewRows: 1,
      fieldMappings: [
        { source: 'price', target: 'Price', enabled: true },
        { source: 'secret', target: '', enabled: false },
      ],
      fieldOrder: ['price', 'name'],
    }, {
      storage: {
        table: [
          { name: 'A', price: 10, secret: 'x' },
          { name: 'B', price: 20, secret: 'y' },
        ],
      },
      run: null,
    })

    expect(preview).toMatchObject({
      type: 'csv',
      source: 'data-columns',
      previewRows: 1,
      rowCount: 2,
      headers: ['Price', 'name'],
      rows: [['10', 'A']],
      items: [{ Price: '10', name: 'A' }],
      empty: false,
    })
    expect(preview.payload).toEqual([
      { name: 'A', Price: 10 },
      { name: 'B', Price: 20 },
    ])
    expect(designerExportSourceText(preview.source)).toBe('数据列')
    expect(designerExportTypeText(preview.type)).toBe('CSV')
  })

  it('keeps CSV scalar fallback and configured header ordering', () => {
    expect(designerExportCsvRows(['first', 2, false], {})).toEqual([
      ['value'],
      ['first'],
      ['2'],
      ['false'],
    ])
    expect(designerExportCsvRows([{ b: 2, a: 1 }, { b: 4, a: 3 }], { fieldOrder: ['b'] })).toEqual([
      ['b', 'a'],
      ['2', '1'],
      ['4', '3'],
    ])
  })

  it('renders plain text templates with row metadata, paths, and escaped separators', () => {
    expect(designerExportPlainText([
      { name: 'A', meta: { code: 'X' } },
      { name: 'B', meta: { code: 'Y' } },
    ], {
      textTemplate: '{{rowNumber}}:{{item.name}}/{{meta.code}}/{{missing}}',
      rowSeparator: '\\n--\\t',
    })).toBe('1:A/X/\n--\t2:B/Y/')

    expect(designerExportPlainText(['A', { value: 2 }])).toBe('A\n{"value":2}')
  })
})

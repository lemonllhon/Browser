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
  it('exports all user variables when the variable name is empty and preserves JSON records', () => {
    const userVariables = { name: '张三', age: 28, isStudent: false, skills: ['Go', 'SQL'], address: { city: '北京' }, spouse: null }
    const preview = buildDesignerExportPreview({ type: 'json', dataToExport: 'variable', variableName: '  ', previewRows: 1 }, {
      storage: { variables: userVariables, allVariables: { ...userVariables, __table: [{ internal: true }], __credentials: { private: true } } },
      run: null,
    })
    expect(preview.payload).toEqual(userVariables)
    expect(preview.items).toEqual([userVariables])
    expect(preview.rowCount).toBe(1)
    expect(preview.empty).toBe(false)
  })

  it('preserves full named variables, including arrays, null, false, and zero', () => {
    const variables = { account: { name: '张三', age: 28 }, accounts: [{ name: '张三' }, { name: '李四' }], nullable: null, flag: false, count: 0 }
    for (const [variableName, value] of Object.entries(variables)) {
      const preview = buildDesignerExportPreview({ type: 'json', dataToExport: 'variable', variableName, previewRows: 1 }, {
        storage: { allVariables: variables, variables: { nullable: 'stale value' } }, run: null,
      })
      expect(preview.payload).toEqual(value)
      expect(preview.items).toEqual(Array.isArray(value) ? value.slice(0, 1) : [value])
      expect(preview.rowCount).toBe(Array.isArray(value) ? value.length : 1)
      expect(preview.empty).toBe(false)
    }
  })

  it('exports a variable object as one CSV record with configured columns and nested values', () => {
    const preview = buildDesignerExportPreview({
      type: 'csv', dataToExport: 'variable', variableName: '', fieldOrder: ['name', 'age', 'isStudent'],
    }, {
      storage: { allVariables: { name: '张三', age: 28, isStudent: false, skills: ['Go', 'SQL'], spouse: null, __table: ['internal'] } },
      run: null,
    })
    expect(preview.headers).toEqual(['name', 'age', 'isStudent', 'skills', 'spouse'])
    expect(preview.rows).toEqual([['张三', '28', 'false', '["Go","SQL"]', '']])
    expect(preview.rowCount).toBe(1)
    expect(designerExportCsvRows({ name: '张三' }, { dataToExport: 'variable' })).toEqual([['name'], ['张三']])
  })

  it('preserves variable fields named details, target, and skus as nested CSV values', () => {
    const account = { name: '张三', details: { level: 'premium' }, target: { name: 'group A' }, skus: [{ code: 'A' }, { code: 'B' }] }
    const preview = buildDesignerExportPreview({
      type: 'csv', dataToExport: 'variable', variableName: 'account', fieldOrder: ['name', 'details', 'target', 'skus'],
    }, { storage: { variables: { account } }, run: null })
    expect(preview.headers).toEqual(['name', 'details', 'target', 'skus'])
    expect(preview.rows).toEqual([['张三', '{"level":"premium"}', '{"name":"group A"}', '[{"code":"A"},{"code":"B"}]']])
    expect(preview.rowCount).toBe(1)
    expect(preview.payload).toEqual(account)
  })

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

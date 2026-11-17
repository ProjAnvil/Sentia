// xlsxTable.spec.ts (PRD multiformat spec §8): the pure SheetJS workbook → sheet-table mapping
// XlsxPreview renders — header extraction (first row), blank-row dropping, empty-header
// fallback labels (A/B/…), the 2000-row render cap, and multi-sheet tab order. Node env: the
// conversion never touches the DOM (mounting XlsxPreview would drag the whole xlsx chunk).
import { describe, expect, it } from 'vitest'
import * as XLSX from 'xlsx'
import { columnLabel, sheetToTable, workbookToSheets } from '../xlsxTable'

function wbFromAoa(sheets: Record<string, unknown[][]>): XLSX.WorkBook {
  const wb = XLSX.utils.book_new()
  for (const [name, aoa] of Object.entries(sheets)) {
    XLSX.utils.book_append_sheet(wb, XLSX.utils.aoa_to_sheet(aoa), name)
  }
  return wb
}

describe('xlsxTable', () => {
  it('columnLabel: 0→A, 25→Z, 26→AA, 702→AAA (spreadsheet naming)', () => {
    expect(columnLabel(0)).toBe('A')
    expect(columnLabel(1)).toBe('B')
    expect(columnLabel(25)).toBe('Z')
    expect(columnLabel(26)).toBe('AA')
    expect(columnLabel(702)).toBe('AAA')
  })

  it('first row becomes the header, the rest are body rows', () => {
    const t = sheetToTable(XLSX.utils.aoa_to_sheet([
      ['字段', '类型', '说明'],
      ['id', 'int', '主键'],
      ['name', 'string', '名称'],
    ]))
    expect(t.header).toEqual(['字段', '类型', '说明'])
    expect(t.rows).toEqual([['id', 'int', '主键'], ['name', 'string', '名称']])
  })

  it('empty header cells fall back to column labels; blank rows are dropped; gaps keep alignment', () => {
    const t = sheetToTable(XLSX.utils.aoa_to_sheet([
      ['只有第一列有表头', '', undefined],
      ['r1c1', 'r1c2', 'r1c3'],
      ['', '', ''],
      ['r3c1', '', 'r3c3'],
    ]))
    expect(t.header).toEqual(['只有第一列有表头', 'B', 'C'])
    expect(t.rows).toEqual([['r1c1', 'r1c2', 'r1c3'], ['r3c1', '', 'r3c3']])
  })

  it('caps body rows at maxRows (default 2000 — the product parse limit)', () => {
    const aoa: unknown[][] = [['h']]
    for (let i = 0; i < 2500; i++) aoa.push([`v${i}`])
    const t = sheetToTable(XLSX.utils.aoa_to_sheet(aoa))
    expect(t.rows).toHaveLength(2000)
    expect(t.rows[0]).toEqual(['v0'])
    expect(t.rows[1999]).toEqual(['v1999'])

    const small = sheetToTable(XLSX.utils.aoa_to_sheet(aoa), 2)
    expect(small.rows).toEqual([['v0'], ['v1']])
  })

  it('workbookToSheets preserves the workbook tab order and names', () => {
    const sheets = workbookToSheets(wbFromAoa({
      汇总: [['k', 'v'], ['a', 1]],
      '明细 2': [['x'], [9]],
    }))
    expect(sheets.map((s) => s.name)).toEqual(['汇总', '明细 2'])
    expect(sheets[0].header).toEqual(['k', 'v'])
    expect(sheets[0].rows).toEqual([['a', 1]])
    expect(sheets[1].header).toEqual(['x'])
    expect(sheets[1].rows).toEqual([[9]])
  })

  it('an empty worksheet yields empty header/rows, not a crash', () => {
    const sheets = workbookToSheets(wbFromAoa({ empty: [[]] }))
    expect(sheets).toEqual([{ name: 'empty', header: [], rows: [] }])
  })
})

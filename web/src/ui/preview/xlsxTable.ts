// xlsxTable.ts (PRD multiformat spec §8): pure SheetJS-workbook → sheet-table conversion for
// XlsxPreview. Kept module-level (not inside the SFC) so the data mapping is unit-testable
// without mounting the component — the xlsx chunk only loads in the browser preview path.
// Conventions mirror the backend parse (prddoc xlsx): first row is the header, blank rows
// dropped, 2000-row render cap (the product's own limit — preview never out-parses the index).
import * as XLSX from 'xlsx'

export interface SheetTable {
  /** worksheet name (tab label) */
  name: string
  /** header cells; an empty header cell falls back to the spreadsheet column label (A, B, …) */
  header: string[]
  /** body rows (header stripped), each already capped */
  rows: unknown[][]
}

export const SHEET_RENDER_ROW_CAP = 2000

// 0 → A, 1 → B … 25 → Z, 26 → AA (spreadsheet column naming, matches what users see in Excel)
export function columnLabel(i: number): string {
  let n = i
  let out = ''
  do {
    out = String.fromCharCode(65 + (n % 26)) + out
    n = Math.floor(n / 26) - 1
  } while (n >= 0)
  return out
}

function cellText(v: unknown): string {
  return v === null || v === undefined ? '' : String(v)
}

export function sheetToTable(ws: XLSX.WorkSheet, maxRows: number = SHEET_RENDER_ROW_CAP): Omit<SheetTable, 'name'> {
  // header:1 → array-of-arrays; defval keeps sparse rows aligned. blankrows alone doesn't
  // drop rows that defval filled with '' — fully-empty rows are filtered explicitly (same
  // reading as the backend's markdown table emission), then the render cap applies.
  const aoa = XLSX.utils.sheet_to_json<unknown[]>(ws, { header: 1, defval: '', blankrows: false })
  const head = aoa[0] || []
  const body = aoa.slice(1).filter((r) => r.some((c) => cellText(c).trim() !== ''))
  return {
    header: head.map((c, i) => cellText(c).trim() || columnLabel(i)),
    rows: body.slice(0, maxRows),
  }
}

export function workbookToSheets(wb: XLSX.WorkBook, maxRows?: number): SheetTable[] {
  // SheetNames order is the workbook's tab order — preserved for the tabs-bordered switcher.
  return wb.SheetNames.map((name) => ({ name, ...sheetToTable(wb.Sheets[name], maxRows) }))
}

// diff.ts — line LCS diff + large-input collapse degradation (task 6).
// @vitest-environment jsdom
// diff.ts resolves the collapse-row copy through the i18n instance, which reads localStorage
// and touches document.documentElement at module load → needs jsdom (labels.spec precedent).
import { describe, it, expect } from 'vitest'
import { lineDiff, diffCollapsed, type DiffLine } from '../diff'

const types = (rows: DiffLine[]) => rows.map((r) => r.type[0]).join('') // c/a/d
const texts = (rows: DiffLine[]) => rows.map((r) => r.text)

describe('lineDiff — LCS alignment', () => {
  it('identical input is all context with sequential line numbers', () => {
    const rows = lineDiff('a\nb\nc', 'a\nb\nc')
    expect(types(rows)).toBe('ccc')
    expect(rows[0]).toMatchObject({ oldNo: 1, newNo: 1 })
    expect(rows[2]).toMatchObject({ oldNo: 3, newNo: 3 })
  })

  it('single deletion keeps old/new numbering correct', () => {
    const rows = lineDiff('a\nb\nc', 'a\nc')
    expect(types(rows)).toBe('cdc')
    expect(rows[1]).toMatchObject({ type: 'del', text: 'b', oldNo: 2 })
    expect(rows[2]).toMatchObject({ type: 'ctx', text: 'c', oldNo: 3, newNo: 2 })
  })

  it('single append at the end is an add row without oldNo', () => {
    const rows = lineDiff('a', 'a\nb')
    expect(types(rows)).toBe('ca')
    expect(rows[1]).toEqual({ type: 'add', text: 'b', newNo: 2 })
    expect(rows[1].oldNo).toBeUndefined()
  })

  it('pure insertion before existing content', () => {
    const rows = lineDiff('b', 'a\nb')
    expect(types(rows)).toBe('ac')
    expect(rows[0]).toEqual({ type: 'add', text: 'a', newNo: 1 })
  })

  it('completely different content is full del + full add', () => {
    const rows = lineDiff('x\ny', 'p\nq')
    expect(types(rows)).toBe('ddaa')
    expect(texts(rows)).toEqual(['x', 'y', 'p', 'q'])
  })

  it('handles identical single-line and empty-string edges', () => {
    expect(lineDiff('a', 'a')).toEqual([{ type: 'ctx', text: 'a', oldNo: 1, newNo: 1 }])
    // '' splits into one empty line: context row with empty text
    const rows = lineDiff('', '')
    expect(types(rows)).toBe('c')
    expect(rows[0].text).toBe('')
  })
})

describe('collapse degradation (>3000 total lines)', () => {
  it('diffCollapsed is exactly the >3000 boundary', () => {
    expect(diffCollapsed('a\nb', 'c\nd')).toBe(false)
    const mk = (n: number) => Array(n).fill('x').join('\n')
    expect(diffCollapsed(mk(1500), mk(1500))).toBe(false) // 3000 total
    expect(diffCollapsed(mk(1500), mk(1501))).toBe(true) // 3001 total
  })

  it('same head/tail with changed middle collapses into ctx + omission markers', () => {
    const head = Array(200).fill('h')
    const tail = Array(200).fill('t')
    const a = [...head, ...Array(1200).fill('m1'), ...tail].join('\n')
    const b = [...head, ...Array(1200).fill('m2'), ...tail].join('\n')
    const rows = lineDiff(a, b)
    // 200 ctx (head) + del-marker + add-marker + 200 ctx (tail)
    expect(rows).toHaveLength(402)
    expect(types(rows.slice(0, 200))).toBe('c'.repeat(200))
    expect(rows[200]).toMatchObject({ type: 'del', text: '⋯ 中段 1200 行已折叠（内容较长）⋯' })
    expect(rows[201]).toMatchObject({ type: 'add', text: '⋯ 中段 1200 行已折叠（内容较长）⋯' })
    expect(types(rows.slice(202))).toBe('c'.repeat(200))
  })

  it('fully different large inputs degrade to head/tail diff + markers, not 3200 rows', () => {
    const a = Array(1600).fill('x').join('\n')
    const b = Array(1600).fill('y').join('\n')
    const rows = lineDiff(a, b)
    expect(rows).toHaveLength(802) // 200+200 head + 2 markers + 200+200 tail
    expect(types(rows)).toBe('d'.repeat(200) + 'a'.repeat(200) + 'da' + 'd'.repeat(200) + 'a'.repeat(200))
  })
})

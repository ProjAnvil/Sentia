// @vitest-environment jsdom
// DataTable.spec.ts — spec §4 final review I2: the shared table's scrollable
// wrapper is one labelled region per page, but every page on a screen shared
// the SAME dictionary label (table.regionAria), so a screen with two tables
// (e.g. a master list beside a detail list) announces two identical regions.
// The regionLabel prop overrides the label per instance (unset keeps the
// dictionary value — current behavior unchanged); two instances with distinct
// labels must expose distinct aria-labels. The page-rows-change payload is
// typed work for the vue-tsc gate (see the typed handler at the bottom).
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { h } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'
import DataTable from '../DataTable.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const rowsOf = (names: string[]) => names.map((name, i) => ({ id: i + 1, name }))

function mountTable(props: Record<string, any> = {}, rows: any[] = []) {
  return mount(DataTable, {
    props: { rows, ...props },
    slots: {
      columns: () => h('th', 'Name'),
      row: ({ row }: { row: any }) => h('tr', [h('td', row.name)]),
    },
    global: { plugins: [i18n] },
  })
}

describe('DataTable regionLabel (spec §4)', () => {
  it('unset keeps the dictionary aria-label (current behavior)', () => {
    const w = mountTable({}, rowsOf(['r1']))
    expect(w.find('.overflow-x-auto').attributes('aria-label')).toBe('数据表')
  })

  it('two instances with distinct regionLabels get distinct aria-labels', () => {
    const master = mountTable({ regionLabel: '物料仓库表格' }, rowsOf(['r1']))
    const detail = mountTable({ regionLabel: '物料明细表格' }, rowsOf(['d1']))
    const masterLabel = master.find('.overflow-x-auto').attributes('aria-label')
    const detailLabel = detail.find('.overflow-x-auto').attributes('aria-label')
    expect(masterLabel).toBe('物料仓库表格')
    expect(detailLabel).toBe('物料明细表格')
    expect(masterLabel).not.toBe(detailLabel)
  })
})

describe('DataTable page-rows-change payload typing (spec §4)', () => {
  it('emits the rendered rows; the payload satisfies a typed consumer', async () => {
    const A = rowsOf(['a1', 'a2'])
    const w = mountTable({}, A)
    // The typed-consumer contract: an unknown[] payload is consumable by a
    // handler that narrows rows itself (the Repos adopt-sweep shape).
    const seen: unknown[][] = []
    const consume = (rows: unknown[]) => {
      seen.push(rows)
    }
    consume(w.emitted('page-rows-change')![0][0] as unknown[])
    expect(seen[0]).toStrictEqual(A)
    // ...and re-emits when the parent swaps the page in
    const B = rowsOf(['b1'])
    await w.setProps({ rows: B })
    expect(w.emitted('page-rows-change')!.at(-1)![0]).toStrictEqual(B)
  })
})

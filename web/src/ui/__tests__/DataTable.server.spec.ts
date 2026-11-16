// @vitest-environment jsdom
// DataTable.server.spec.ts — scale-readiness D2/D6 (Task 3): the server mode of the
// shared DataTable. In `mode="server"` the component owns NO slicing and NO keyword
// filtering (the server page is the truth): rows render as-is, PaginationBar is
// driven by the `total` prop plus the internal page state, and pager interactions
// emit `request-change {page,pageSize}` for the parent to fetch. Old rows stay
// mounted while `serverLoading` spins the pager side only (no skeleton wipe), and
// `page-rows-change` re-emits the rendered page's row array for adopt-style
// consumers. D6 a11y landings pinned for BOTH modes: the scrollable table wrapper
// is a labelled keyboard-focusable region (role=region tabindex=0 aria-label) and
// the result-count summary lives inside aria-live="polite".
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { h } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'
import DataTable from '../DataTable.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const rowsOf = (names: string[]) => names.map((name, i) => ({ id: i + 1, name }))

// Mount with the minimal #columns/#row slots a page always provides; the row slot
// echoes row.name so assertions can count rendered data rows.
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

const dataRows = (w: ReturnType<typeof mountTable>) => w.findAll('tbody tr')

describe('DataTable server mode (D2)', () => {
  it('renders rows as-is: no internal slicing and no internal keyword filtering', () => {
    // 5 rows with pageSize 2 — client mode would slice to 2; server mode must show all 5.
    // The keyword is set (searchable box) but may never filter: the server owns filtering.
    const rows = rowsOf(['alpha', 'beta', 'gamma', 'delta', 'epsilon'])
    const w = mountTable({ mode: 'server', total: 7, pageSize: 2, searchable: true, keyword: 'zzz' }, rows)
    expect(dataRows(w)).toHaveLength(5)
    // Pager is driven by total (ceil(7/2) = 4 pages), not by the local row count.
    expect(w.findAll('nav button').map((b) => b.text())).toEqual(['«', '1', '2', '3', '4', '»'])
  })

  it('page change: emits request-change {page,pageSize}, keeps old rows mounted, summary follows', async () => {
    const rows = rowsOf(Array.from({ length: 20 }, (_, i) => `r${String(i + 1).padStart(2, '0')}`))
    const w = mountTable({ mode: 'server', total: 45, pageSize: 20 }, rows)
    await w.findAll('nav button').find((b) => b.text() === '3')!.trigger('click')
    expect(w.emitted('request-change')).toEqual([[{ page: 3, pageSize: 20 }]])
    // v-model:page stays usable for URL sync (Task 4 rides this)
    expect(w.emitted('update:page')!.at(-1)).toEqual([3])
    // rows are NOT cleared while the parent fetches the new page
    expect(dataRows(w)).toHaveLength(20)
    // summary is computed from total+page+pageSize (41–45 of 45), politely announced
    expect(w.find('[aria-live="polite"]').text()).toBe('第 41–45 条 / 共 45 条')
  })

  it('page-size change: emits request-change with the page reset to 1', async () => {
    const rows = rowsOf(Array.from({ length: 20 }, (_, i) => `r${i + 1}`))
    const w = mountTable({ mode: 'server', total: 45, pageSize: 20, page: 2 }, rows)
    await w.find('select').setValue('50')
    expect(w.emitted('request-change')).toEqual([[{ page: 1, pageSize: 50 }]])
    expect(w.emitted('update:page')!.at(-1)).toEqual([1])
  })

  it('serverLoading: pager-side spinner only — the table rows stay mounted', async () => {
    const rows = rowsOf(Array.from({ length: 20 }, (_, i) => `r${i + 1}`))
    const w = mountTable({ mode: 'server', total: 45, pageSize: 20 }, rows)
    expect(w.find('[role="status"]').exists()).toBe(false)
    await w.setProps({ serverLoading: true })
    expect(dataRows(w)).toHaveLength(20) // no wipe, no skeleton
    expect(w.find('[role="status"]').exists()).toBe(true)
  })

  it('page-rows-change carries the current page rows whenever the parent swaps them', async () => {
    const A = rowsOf(['a1', 'a2', 'a3'])
    const B = rowsOf(['b1', 'b2', 'b3'])
    const w = mountTable({ mode: 'server', total: 3, pageSize: 20 }, A)
    // fires on mount (adopt consumers need the initial visible page)…
    expect(w.emitted('page-rows-change')![0][0]).toStrictEqual(A)
    // …and again when the fetched page lands (the parent swaps the rows reference)
    await w.setProps({ rows: B })
    expect(w.emitted('page-rows-change')!.at(-1)![0]).toStrictEqual(B)
  })

  it('summary is computed from total+page+pageSize inside an aria-live=polite wrapper', () => {
    const w = mountTable({ mode: 'server', total: 45, pageSize: 20 }, rowsOf(['r1']))
    expect(w.find('[aria-live="polite"]').text()).toBe('第 1–20 条 / 共 45 条')
  })

  it('total===0 hides the pager and renders the existing empty state; out-of-range page never auto-requests', async () => {
    const w = mountTable({ mode: 'server', total: 0, pageSize: 20 }, [])
    expect(w.find('nav').exists()).toBe(false)
    expect(w.find('tbody td').text()).toBe('暂无数据')
    // page beyond range (empty items with total>0): keep simple — render the empty
    // row, do NOT auto-emit request-change for the last page; the parent resets the
    // page on filter change (plan ruling, Review Focus 2)
    await w.setProps({ total: 45, page: 5 })
    expect(w.find('tbody td').text()).toBe('暂无数据')
    expect(w.emitted('request-change')).toBeUndefined()
  })

  it('wrapper is a keyboard-scrollable labelled region in BOTH modes (D6)', () => {
    const server = mountTable({ mode: 'server', total: 1 }, rowsOf(['r1']))
    const region = server.find('.overflow-x-auto')
    expect(region.attributes('role')).toBe('region')
    expect(region.attributes('tabindex')).toBe('0')
    expect(region.attributes('aria-label')).toBe('数据表')
    const client = mountTable({}, rowsOf(['r1']))
    const clientRegion = client.find('.overflow-x-auto')
    expect(clientRegion.attributes('role')).toBe('region')
    expect(clientRegion.attributes('tabindex')).toBe('0')
    expect(clientRegion.attributes('aria-label')).toBe('数据表')
  })
})

describe('DataTable client mode regression (mode prop absent = old behavior)', () => {
  it('still slices pages, filters by keyword, and pages via update:page without request-change', async () => {
    const rows = rowsOf(['alpha', 'beta', 'gamma', 'delta', 'epsilon'])
    const w = mountTable({ pageSize: 2 }, rows)
    expect(dataRows(w)).toHaveLength(2) // internal slicing intact
    expect(w.find('[aria-live="polite"]').text()).toBe('第 1–2 条 / 共 5 条') // total = local rows
    await w.findAll('nav button').find((b) => b.text() === '2')!.trigger('click')
    expect(w.emitted('update:page')!.at(-1)).toEqual([2])
    expect(w.emitted('request-change')).toBeUndefined() // client mode never emits it
    // keyword filtering stays client-side: no match → the existing empty row state
    const filtered = mountTable({ pageSize: 2, searchable: true, keyword: 'zzz' }, rows)
    expect(dataRows(filtered)).toHaveLength(1) // the empty-slot row
    expect(filtered.find('tbody td').text()).toBe('暂无数据')
  })
})

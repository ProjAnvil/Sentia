// @vitest-environment jsdom
// Defects.page.spec.ts — scale-readiness D5 (Task 7): the Defects page riding the T2
// /defects envelope through the T3 DataTable server mode. Pins the page contract:
//   - the first page fetch carries GET /defects with {page,size} always present and
//     EMPTY-STRING params OMITTED (the T2 carry ruling: q/status/severity never travel
//     as empty strings; feature_id 0 means "no filter" and is dropped too);
//   - the toolbar-row filter bar (debounced q → server q — title-only, replacing the
//     former client-side predicate that also matched feature/repo names — plus the
//     existing feature/severity/status selects promoted to server params), actions right;
//   - URL sync ?page&q&status&severity is two-way: mount seeds the fetch silently (no
//     echo-back), changes mirror via router.replace spread-merged with foreign params
//     (?project= is Layout-owned and injected server-side by the http interceptor —
//     never duplicated here); feature_id stays OUT of the URL (spec D5 param list);
//   - every filter change resets page=1 (Review Focus 2: deep pages must not survive
//     a new filter);
//   - last-page clamp after data shrink (T4 parity): a deep page landing past the last
//     valid page refetches it instead of a dead filtered-empty state;
//   - new controls carry aria labels (e2e-safe), no data-testid.
import { describe, it, expect, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))
// URL sync: route.query is read on mount (seed) and spread-merged on every mirror;
// router.replace is spied, never executed (Repos.page.spec precedent)
const routeMock = vi.hoisted(() => ({ params: {}, query: {} as Record<string, string> }))
const routerMock = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => routeMock, useRouter: () => routerMock }))

import { api } from '../../api/http'
import Defects from '../Defects.vue'
import { useAuth } from '../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPost = api.post as unknown as ReturnType<typeof vi.fn>

// jsdom shims (Repos.page.spec precedent)
beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
  Element.prototype.scrollIntoView = function () {}
})

// ---------- Fixtures: T2 envelope pages + option lists ----------
const defectRow = (id: number, over: Record<string, any> = {}) => ({
  id,
  title: `defect-${id}`,
  severity: 'major',
  status: 'open',
  source: 'manual',
  feature_id: 1,
  feature_title: 'F1',
  repo_id: 0,
  repo_name: '',
  ...over,
})

// Page queue: each GET /defects shifts one; once empty the last served page sticks
let pagesQ: { items: any[]; total: number }[] = []
let lastServed: { items: any[]; total: number } = { items: [], total: 0 }
let featuresList: any[] = [
  { id: 1, title: 'F1' },
  { id: 2, title: 'F2' },
]

function apiGetImpl(url: string) {
  if (url === '/defects') {
    if (pagesQ.length) lastServed = pagesQ.shift()!
    return Promise.resolve({ data: { items: lastServed.items, total: lastServed.total, page: 1, size: 20 } })
  }
  // Option lists (create dialog + feature filter) ride the legacy bare-array shape
  if (url === '/features') return Promise.resolve({ data: featuresList })
  if (url === '/repos') return Promise.resolve({ data: [] })
  return Promise.resolve({ data: [] })
}

function mountPage() {
  apiGet.mockImplementation(apiGetImpl as any)
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { is_admin: true }
  return mount(Defects, { global: { plugins: [i18n, pinia] } })
}

const defectsCalls = () => apiGet.mock.calls.filter(([u]: any[]) => u === '/defects')
const lastDefectsParams = () => defectsCalls().at(-1)![1].params
// Real timers: the q debounce is 300ms — settle just past it, then flush the fetch chain
const settleDebounce = () => new Promise((r) => setTimeout(r, 360)).then(() => flushPromises())

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  routeMock.query = {}
  pagesQ = [{ items: [defectRow(1), defectRow(2), defectRow(3)], total: 53 }]
  lastServed = { items: [], total: 0 }
  apiPost.mockResolvedValue({ data: {} })
})

describe('Defects — server envelope fetch (D5 / T2 carry ruling)', () => {
  it('first page: GET /defects always carries page+size and OMITS empty q/status/severity; envelope rows+total drive the table', async () => {
    const w = mountPage()
    await flushPromises()
    expect(defectsCalls()).toHaveLength(1)
    // exact-args match pins the omission ruling: no q:"", status:"", severity:""
    expect(defectsCalls().at(-1)![1]).toEqual({ params: { page: 1, size: 20 }, _silent: true })
    expect(w.findAll('tbody tr')).toHaveLength(3) // items render (not the 53 total)
    expect(w.find('nav').exists()).toBe(true) // total 53 / size 20 → pager visible
    expect(w.find('[aria-live="polite"]').text()).toContain('共 53 条')
  })

  it('mount URL read: ?page&q&status&severity seed the fetch (unknown values dropped) and never echo back', async () => {
    routeMock.query = { page: '2', q: 'pay', status: 'open', severity: 'blocker' }
    await mountPage()
    await flushPromises()
    expect(lastDefectsParams()).toEqual({ page: 2, size: 20, q: 'pay', status: 'open', severity: 'blocker' })
    expect(routerMock.replace).not.toHaveBeenCalled() // seeds never rewrite the URL
    // unknown seed values are ignored, not sent (the server filters blindly on /defects)
    routeMock.query = { page: '2', status: 'bogus', severity: 'nope' }
    await mountPage()
    await flushPromises()
    expect(lastDefectsParams()).toEqual({ page: 2, size: 20 })
  })
})

describe('Defects — filter bar (toolbar left join, actions right)', () => {
  it('renders the q input + feature/severity/status selects with aria labels; the create action stays right', async () => {
    const w = await mountPage()
    await flushPromises()
    const input = w.find('input[type="search"]')
    expect(input.exists()).toBe(true)
    expect(input.attributes('aria-label')).toBe('搜索缺陷')
    const feat = w.find('select[aria-label="业务需求筛选"]')
    expect(feat.exists()).toBe(true)
    expect(feat.findAll('option').map((o) => o.text())).toEqual(['全部业务需求', '#1 F1', '#2 F2'])
    expect(w.find('select[aria-label="严重度筛选"]').exists()).toBe(true)
    expect(w.find('select[aria-label="状态筛选"]').exists()).toBe(true)
    // actions stay right of the filters on the same toolbar row
    const toolbar = w.find('.flex.flex-wrap.items-center.gap-2.mb-3')
    expect(toolbar.exists()).toBe(true)
    expect(toolbar.find('.ml-auto').text()).toContain('新建缺陷')
    // e2e red line: no data-testid on the new controls
    expect(w.find('[data-testid]').exists()).toBe(false)
  })

  it('q debounce: typing refetches with q (page reset), mirrors ?q into the URL', async () => {
    const w = await mountPage()
    await flushPromises()
    // park on page 2 first — the incoming filter must reset it (Review Focus 2)
    await w.findAll('nav button').find((b) => b.text() === '2')!.trigger('click')
    await flushPromises()
    expect(lastDefectsParams().page).toBe(2)
    expect(routerMock.replace).toHaveBeenCalledWith({ query: { page: '2' } })
    pagesQ.push({ items: [defectRow(11)], total: 1 }) // filtered landing page
    await w.find('input[type="search"]').setValue('pay')
    await settleDebounce()
    expect(lastDefectsParams()).toEqual({ page: 1, size: 20, q: 'pay' })
    // URL mirror: page=1 drops the page param, q lands (router is mocked — query stays {})
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { q: 'pay' } })
  })

  it('severity filter: immediate refetch with severity, page reset and ?severity mirror', async () => {
    const w = await mountPage()
    await flushPromises()
    await w.findAll('nav button').find((b) => b.text() === '3')!.trigger('click')
    await flushPromises()
    expect(lastDefectsParams().page).toBe(3)
    pagesQ.push({ items: [defectRow(21, { severity: 'blocker' })], total: 1 })
    await w.find('select[aria-label="严重度筛选"]').setValue('blocker')
    await flushPromises()
    expect(lastDefectsParams()).toEqual({ page: 1, size: 20, severity: 'blocker' })
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { severity: 'blocker' } })
  })

  it('feature filter: refetch with feature_id (page reset) but stays OUT of the URL', async () => {
    const w = await mountPage()
    await flushPromises()
    await w.findAll('nav button').find((b) => b.text() === '3')!.trigger('click')
    await flushPromises()
    pagesQ.push({ items: [defectRow(31)], total: 1 })
    await w.find('select[aria-label="业务需求筛选"]').setValue('2')
    await flushPromises()
    expect(lastDefectsParams()).toEqual({ page: 1, size: 20, feature_id: 2 })
    // spec D5 URL param list is ?page&q&status&severity — feature_id is transient
    expect(JSON.stringify(routerMock.replace.mock.calls)).not.toContain('feature_id')
  })

  it('URL mirrors spread-merge foreign params (?project= is Layout-owned and survives)', async () => {
    routeMock.query = { project: '1', q: 'pay' }
    const w = await mountPage()
    await flushPromises()
    pagesQ.push({ items: [], total: 0 })
    await w.find('select[aria-label="状态筛选"]').setValue('open')
    await flushPromises()
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { project: '1', q: 'pay', status: 'open' } })
  })
})

describe('Defects — filtered empty state', () => {
  it('total 0 under an active filter shows the clear entry, which resets to ONE unfiltered fetch', async () => {
    routeMock.query = { q: 'zzz' }
    pagesQ = [{ items: [], total: 0 }]
    const w = await mountPage()
    await flushPromises()
    expect(w.text()).toContain('没有匹配的缺陷')
    pagesQ.push({ items: [defectRow(1)], total: 1 })
    await w.findAll('button').find((b) => b.text() === '清除搜索')!.trigger('click')
    await flushPromises()
    // one fetch for the clear (keyword→q promotion batches with the select resets)
    expect(defectsCalls()).toHaveLength(2)
    expect(lastDefectsParams()).toEqual({ page: 1, size: 20 })
    expect(w.findAll('tbody tr')).toHaveLength(1)
    w.unmount()
  })
})

describe('Defects — last-page clamp after data shrink (server mode, T4 parity)', () => {
  it('a deep URL page landing past the last valid page clamps and refetches it (no dead filtered-empty)', async () => {
    // total 30 / size 20 → 2 pages; ?page=3 seeded (e.g. the data shrank since the link was shared)
    routeMock.query = { page: '3' }
    pagesQ = [{ items: [], total: 30 }, { items: Array.from({ length: 10 }, (_, i) => defectRow(i + 21)), total: 30 }]
    const w = await mountPage()
    await flushPromises()
    expect(lastDefectsParams().page).toBe(2) // clamped to the last valid page
    expect(w.findAll('tbody tr')).toHaveLength(10)
    expect(w.text()).not.toContain('没有匹配的缺陷') // never the filtered-empty dead end
    expect(routerMock.replace).toHaveBeenCalledWith({ query: { page: '2' } }) // URL follows the clamp
    w.unmount()
  })
})

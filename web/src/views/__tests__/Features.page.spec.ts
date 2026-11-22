// @vitest-environment jsdom
// Features.page.spec.ts — scale-readiness D5 (Task 7): the Features page riding the T2
// /features envelope through the T3 DataTable server mode. Pins the page contract:
//   - the first page fetch carries GET /features with {page,size} always present and
//     EMPTY-STRING params OMITTED (the T2 carry ruling: q/status never travel empty);
//   - the toolbar-row filter bar: debounced q (server q matches TITLE ONLY — the former
//     client predicate also matched project_name; documented narrowing) + a NEW status
//     select whose options mirror the legal model.FeatureStates list (unknown values
//     are a backend 400, so mount seeds are validated before being sent);
//   - URL sync ?page&q&status two-way: mount seeds silently, changes mirror via
//     router.replace spread-merged with foreign params (?project= is Layout-owned);
//     every filter change resets page=1 (Review Focus 2);
//   - last-page clamp after data shrink (T4 parity);
//   - aria-labelled new controls (e2e-safe), no data-testid.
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
const routeMock = vi.hoisted(() => ({ params: {}, query: {} as Record<string, string> }))
const routerMock = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => routeMock, useRouter: () => routerMock }))

import { api } from '../../api/http'
import Features from '../Features.vue'
import { useAuth } from '../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>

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
const featureRow = (id: number, over: Record<string, any> = {}) => ({
  id,
  title: `feat-${id}`,
  project_id: 1,
  project_name: 'P1',
  state: 'draft',
  sprint_name: '',
  created_by: 'qa',
  ...over,
})

// Page queue: each GET /features shifts one; once empty the last served page sticks
let pagesQ: { items: any[]; total: number }[] = []
let lastServed: { items: any[]; total: number } = { items: [], total: 0 }
let projectsList: any[] = [{ id: 1, name: 'P1' }]

function apiGetImpl(url: string) {
  if (url === '/features') {
    if (pagesQ.length) lastServed = pagesQ.shift()!
    return Promise.resolve({ data: { items: lastServed.items, total: lastServed.total, page: 1, size: 20 } })
  }
  if (url === '/projects') return Promise.resolve({ data: projectsList })
  if (url === '/sprints') return Promise.resolve({ data: [] })
  return Promise.resolve({ data: [] })
}

function mountPage() {
  apiGet.mockImplementation(apiGetImpl as any)
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { is_admin: true }
  return mount(Features, { global: { plugins: [i18n, pinia] } })
}

const featuresCalls = () => apiGet.mock.calls.filter(([u]: any[]) => u === '/features')
const lastFeaturesParams = () => featuresCalls().at(-1)![1].params
// Real timers: the q debounce is 300ms — settle just past it, then flush the fetch chain
const settleDebounce = () => new Promise((r) => setTimeout(r, 360)).then(() => flushPromises())

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  routeMock.query = {}
  pagesQ = [{ items: [featureRow(1), featureRow(2), featureRow(3)], total: 53 }]
  lastServed = { items: [], total: 0 }
})

describe('Features — server envelope fetch (D5 / T2 carry ruling)', () => {
  it('first page: GET /features always carries page+size and OMITS empty q/status; envelope rows+total drive the table', async () => {
    const w = mountPage()
    await flushPromises()
    expect(featuresCalls()).toHaveLength(1)
    // exact-args match pins the omission ruling: no q:"", no status:""
    expect(featuresCalls().at(-1)![1]).toEqual({ params: { page: 1, size: 20 }, _silent: true })
    expect(w.findAll('tbody tr')).toHaveLength(3) // items render (not the 53 total)
    expect(w.find('nav').exists()).toBe(true) // total 53 / size 20 → pager visible
    expect(w.find('[aria-live="polite"]').text()).toContain('共 53 条')
  })

  it('mount URL read: ?page&q&status seed the fetch (unknown status dropped — backend 400s it) and never echo back', async () => {
    routeMock.query = { page: '2', q: 'pay', status: 'draft' }
    await mountPage()
    await flushPromises()
    expect(lastFeaturesParams()).toEqual({ page: 2, size: 20, q: 'pay', status: 'draft' })
    expect(routerMock.replace).not.toHaveBeenCalled() // seeds never rewrite the URL
    // unknown status seeds are ignored: sending them would be a 400, not a filter
    routeMock.query = { page: '2', status: 'bogus' }
    await mountPage()
    await flushPromises()
    expect(lastFeaturesParams()).toEqual({ page: 2, size: 20 })
  })
})

describe('Features — filter bar (toolbar left join, actions right)', () => {
  it('renders the q input + status select with the legal model.FeatureStates options and aria labels', async () => {
    const w = await mountPage()
    await flushPromises()
    const input = w.find('input[type="search"]')
    expect(input.exists()).toBe(true)
    expect(input.attributes('aria-label')).toBe('搜索业务需求')
    const st = w.find('select[aria-label="状态筛选"]')
    expect(st.exists()).toBe(true)
    // the option list mirrors model.FeatureStates verbatim (incl. the agent-layer
    // "implementing"), localized through the label.featureState vocabulary
    expect(st.findAll('option').map((o) => o.text())).toEqual([
      '全部状态', '草稿', '已出 spec', '已排期', '实现中', '测试中', '已验收', '已发布', '已归档',
    ])
    // actions stay right of the filters on the same toolbar row; 2026-11-21 ruling:
    // the merged single entry (manual + upload both live on /features/new)
    const toolbar = w.find('.flex.flex-wrap.items-center.gap-2.mb-3')
    expect(toolbar.exists()).toBe(true)
    expect(toolbar.find('.ml-auto').text()).toContain('新建业务需求')
    expect(toolbar.find('.ml-auto').text()).not.toContain('上传 PRD 开工')
    // e2e red line: no data-testid on the new controls
    expect(w.find('[data-testid]').exists()).toBe(false)
  })

  it('q debounce: typing refetches with q (page reset), mirrors ?q into the URL', async () => {
    const w = await mountPage()
    await flushPromises()
    // park on page 2 first — the incoming filter must reset it (Review Focus 2)
    await w.findAll('nav button').find((b) => b.text() === '2')!.trigger('click')
    await flushPromises()
    expect(lastFeaturesParams().page).toBe(2)
    expect(routerMock.replace).toHaveBeenCalledWith({ query: { page: '2' } })
    pagesQ.push({ items: [featureRow(11)], total: 1 }) // filtered landing page
    await w.find('input[type="search"]').setValue('pay')
    await settleDebounce()
    expect(lastFeaturesParams()).toEqual({ page: 1, size: 20, q: 'pay' })
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { q: 'pay' } })
  })

  it('status filter: immediate refetch with status, page reset and ?status mirror', async () => {
    const w = await mountPage()
    await flushPromises()
    await w.findAll('nav button').find((b) => b.text() === '3')!.trigger('click')
    await flushPromises()
    expect(lastFeaturesParams().page).toBe(3)
    pagesQ.push({ items: [featureRow(21, { state: 'released' })], total: 1 })
    await w.find('select[aria-label="状态筛选"]').setValue('released')
    await flushPromises()
    expect(lastFeaturesParams()).toEqual({ page: 1, size: 20, status: 'released' })
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { status: 'released' } })
  })

  it('URL mirrors spread-merge foreign params (?project= is Layout-owned and survives)', async () => {
    routeMock.query = { project: '1', q: 'pay' }
    const w = await mountPage()
    await flushPromises()
    pagesQ.push({ items: [], total: 0 })
    await w.find('select[aria-label="状态筛选"]').setValue('draft')
    await flushPromises()
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { project: '1', q: 'pay', status: 'draft' } })
  })
})

describe('Features — filtered empty state', () => {
  it('total 0 under an active filter shows the clear entry, which resets to ONE unfiltered fetch', async () => {
    routeMock.query = { q: 'zzz' }
    pagesQ = [{ items: [], total: 0 }]
    const w = await mountPage()
    await flushPromises()
    expect(w.text()).toContain('没有匹配的业务需求')
    pagesQ.push({ items: [featureRow(1)], total: 1 })
    await w.findAll('button').find((b) => b.text() === '清除搜索')!.trigger('click')
    await flushPromises()
    // one fetch for the clear (keyword→q promotion batches with the status reset)
    expect(featuresCalls()).toHaveLength(2)
    expect(lastFeaturesParams()).toEqual({ page: 1, size: 20 })
    expect(w.findAll('tbody tr')).toHaveLength(1)
    w.unmount()
  })
})

describe('Features — last-page clamp after data shrink (server mode, T4 parity)', () => {
  it('a deep URL page landing past the last valid page clamps and refetches it (no dead filtered-empty)', async () => {
    // total 30 / size 20 → 2 pages; ?page=3 seeded (e.g. the data shrank since the link was shared)
    routeMock.query = { page: '3' }
    pagesQ = [{ items: [], total: 30 }, { items: Array.from({ length: 10 }, (_, i) => featureRow(i + 21)), total: 30 }]
    const w = await mountPage()
    await flushPromises()
    expect(lastFeaturesParams().page).toBe(2) // clamped to the last valid page
    expect(w.findAll('tbody tr')).toHaveLength(10)
    expect(w.text()).not.toContain('没有匹配的业务需求') // never the filtered-empty dead end
    expect(routerMock.replace).toHaveBeenCalledWith({ query: { page: '2' } }) // URL follows the clamp
    w.unmount()
  })
})

// @vitest-environment jsdom
// Repos.page.spec.ts — scale-readiness D3 (Task 4): the Repos page riding the T1 server
// envelope through the T2 DataTable server mode. Pins the page-level contract:
//   - the first page fetches GET /repos with {page,size} always present and EMPTY-STRING
//     params OMITTED (the T1 ruling: q/structure_status never travel as empty strings);
//   - the filter bar (keyword debounce → q, project scope select, structure-status select)
//     renders in the toolbar row: filters left, actions right (ml-auto);
//   - URL sync ?page&q&status is two-way: mount reads seed the fetch, changes mirror via
//     router.replace (spread-merged — ?project= is Layout-owned), and every filter change
//     resets page=1 (Review Focus 2: deep pages must not survive a new filter);
//   - the ?keyword&focus one-shot jump consume keeps working: keyword seeds the q filter
//     (server-side locate) + focus highlights the row, then both are stripped WITHOUT the
//     seeded value echoing back into the URL as ?q= (q is the persistent mirror, keyword
//     is consumed-once);
//   - adopt convergence (Review Focus 4): the scan adopt sweep AND the AI-perceive resume
//     probe only the page-rows-change rows — the mount request count is asserted against
//     the visible page (3), never the total (53);
//   - the toolbar aggregate scanning-N badge appears only while a scan is in flight;
//   - the three legacy data-testids on this page are gone, replaced by aria labels
//     (ScanStatusInline's own repo-scan-* testids are out of scope here).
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
// P1-7 jump / URL sync: route.query is read on mount (seed) and again when the one-shot
// keyword/focus pair is stripped; router.replace is spied, never executed (RedisKeys.spec precedent)
const routeMock = vi.hoisted(() => ({ params: {}, query: {} as Record<string, string> }))
const routerMock = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => routeMock, useRouter: () => routerMock }))

import { api } from '../../api/http'
import { confirmDialog } from '../../ui/feedback'
import Repos from '../Repos.vue'
import { useAuth } from '../../stores/auth'
import { currentProjectId, useProject } from '../../stores/project'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPost = api.post as unknown as ReturnType<typeof vi.fn>
const apiDelete = api.delete as unknown as ReturnType<typeof vi.fn>
const confirmMock = confirmDialog as unknown as ReturnType<typeof vi.fn>

// jsdom shims (useDesignsCrud.spec / RedisKeys.spec precedents)
beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
  Element.prototype.scrollIntoView = function () {}
})

// ---------- Fixtures: T1 envelope pages + per-repo adopt answers ----------
const repoRow = (id: number, over: Record<string, any> = {}) => ({
  id,
  key: `RP${String(id).padStart(4, '0')}`,
  name: `repo-${id}`,
  project_id: 1,
  project_name: 'P1',
  url: `/tmp/r${id}`,
  file_count: 1,
  api_count: 2,
  db_count: 0,
  structure_status: 'none',
  ...over,
})

// Page queue: each GET /repos shifts one; once empty the last served page sticks (later
// refetches of the same state — terminal reloads etc. — reuse it).
let pagesQ: { items: any[]; total: number }[] = []
let lastServed: { items: any[]; total: number } = { items: [], total: 0 }
let projectsList: any[] = [
  { id: 1, key: 'P0001', name: 'P1' },
  { id: 2, key: 'P0002', name: 'P2' },
]
let progressById: Record<number, any> = {}
const scvReposFixture = [
  { name: 'scv-repo-1', path: '/home/me/.scv/repos/scv-repo-1', head: 'abc1234', added: false },
  { name: 'scv-repo-2', path: '/home/me/.scv/repos/scv-repo-2', head: 'def5678', added: true },
]
const defaultSCV = {
  home: '/home/me/.scv',
  analysis: '/home/me/.scv/analysis',
  repos_dir: '/home/me/.scv/repos',
  repos: scvReposFixture,
  // The endpoint exposes both the first source flattened at the top level and
  // the full sources[] list; the dialog reads sources[] so both homes show up.
  sources: [{
    home: '/home/me/.scv', analysis: '/home/me/.scv/analysis',
    repos_dir: '/home/me/.scv/repos', repos: scvReposFixture,
  }],
}
let scvPayload: any = defaultSCV

function apiGetImpl(url: string) {
  if (url === '/repos') {
    if (pagesQ.length) lastServed = pagesQ.shift()!
    return Promise.resolve({ data: { items: lastServed.items, total: lastServed.total, page: 1, size: 20 } })
  }
  if (url === '/projects') return Promise.resolve({ data: projectsList })
  if (url === '/knot/groups') return Promise.resolve({ data: { data: [] } })
  if (url === '/repo-groups') return Promise.resolve({ data: [] })
  if (url === '/repos/scv') return Promise.resolve({ data: scvPayload })
  const m = url.match(/^\/repos\/(\d+)\/scan\/progress$/)
  if (m) return Promise.resolve({ data: progressById[Number(m[1])] || { state: 'idle', repo_id: Number(m[1]) } })
  const pm = url.match(/^\/repos\/(\d+)\/perception\/latest$/)
  if (pm) return Promise.resolve({ data: { status: 'idle' } })
  return Promise.resolve({ data: [] })
}

function mountPage() {
  apiGet.mockImplementation(apiGetImpl)
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { is_admin: true }
  return mount(Repos, { global: { plugins: [i18n, pinia] } })
}

const reposCalls = () => apiGet.mock.calls.filter(([u]: any[]) => u === '/repos')
const lastReposParams = () => reposCalls().at(-1)![1].params
const progressCalls = () => apiGet.mock.calls.filter(([u]: any[]) => /^\/repos\/\d+\/scan\/progress$/.test(u))
const latestCalls = () => apiGet.mock.calls.filter(([u]: any[]) => /^\/repos\/\d+\/perception\/latest$/.test(u))
// Real timers: the q debounce is 300ms — settle just past it, then flush the fetch chain.
const settleDebounce = () => new Promise((r) => setTimeout(r, 360)).then(() => flushPromises())

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  currentProjectId.value = 0 // module singleton — reset between tests
  routeMock.query = {}
  pagesQ = [{ items: [repoRow(1), repoRow(2), repoRow(3)], total: 53 }]
  lastServed = { items: [], total: 0 }
  progressById = {}
  confirmMock.mockResolvedValue(false)
  apiDelete.mockResolvedValue({ data: {} })
  apiPost.mockResolvedValue({ data: {} })
  scvPayload = structuredClone(defaultSCV)
})

describe('Repos — server envelope fetch (D3 / T1 ruling)', () => {
  it('first page: GET /repos always carries page+size and OMITS empty q/structure_status; envelope rows+total drive the table', async () => {
    const w = mountPage()
    await flushPromises()
    expect(reposCalls()).toHaveLength(1)
    // exact-args match pins the omission ruling: no q:"", no structure_status:""
    expect(reposCalls().at(-1)![1]).toEqual({ params: { page: 1, size: 20 }, _silent: true })
    expect(w.findAll('tbody tr')).toHaveLength(3) // items render (not the 53 total)
    expect(w.find('nav').exists()).toBe(true) // total 53 / size 20 → pager visible
    expect(w.find('[aria-live="polite"]').text()).toContain('共 53 条')
  })

  it('mount URL read: ?page&q&status seed the fetch and are not echoed back (no router.replace on seed)', async () => {
    routeMock.query = { page: '3', q: 'pay', status: 'stale' }
    await mountPage()
    await flushPromises()
    expect(lastReposParams()).toEqual({ page: 3, size: 20, q: 'pay', structure_status: 'stale' })
    expect(routerMock.replace).not.toHaveBeenCalled() // seeds never rewrite the URL
  })
})

describe('Repos — filter bar (toolbar left, actions right)', () => {
  it('renders the keyword input + project select + structure-status select with labelled options', async () => {
    const w = await mountPage()
    await flushPromises()
    const input = w.find('input[type="search"]')
    expect(input.exists()).toBe(true)
    expect(input.attributes('aria-label')).toBeTruthy()
    const proj = w.find('select[aria-label="项目"]')
    expect(proj.exists()).toBe(true)
    expect(proj.findAll('option').map((o) => o.text())).toEqual(['全部项目', 'P1', 'P2'])
    const st = w.find('select[aria-label="结构状态"]')
    expect(st.exists()).toBe(true)
    expect(st.findAll('option').map((o) => o.text())).toEqual(['全部状态', '已同步', '已落后', '未生成', '引擎未安装'])
    // actions stay right of the filters on the same toolbar row
    const toolbar = w.find('.flex.flex-wrap.items-center.gap-2.mb-3')
    expect(toolbar.exists()).toBe(true)
    expect(toolbar.find('.ml-auto').text()).toContain('接入代码库')
  })

  it('q debounce: typing refetches with q, mirrors ?q into the URL and resets a deep page to 1', async () => {
    const w = await mountPage()
    await flushPromises()
    // park on page 2 first — the incoming filter must reset it (Review Focus 2)
    await w.findAll('nav button').find((b) => b.text() === '2')!.trigger('click')
    await flushPromises()
    expect(lastReposParams().page).toBe(2)
    expect(routerMock.replace).toHaveBeenCalledWith({ query: { page: '2' } })
    pagesQ.push({ items: [repoRow(11), repoRow(12)], total: 2 }) // filtered landing page
    await w.find('input[type="search"]').setValue('pay')
    await settleDebounce()
    expect(lastReposParams()).toEqual({ page: 1, size: 20, q: 'pay' })
    // URL mirror: page=1 drops the page param, q lands (router is mocked — query stays {})
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { q: 'pay' } })
  })

  it('status filter: immediate refetch with structure_status, page reset and ?status mirror', async () => {
    const w = await mountPage()
    await flushPromises()
    await w.findAll('nav button').find((b) => b.text() === '3')!.trigger('click')
    await flushPromises()
    expect(lastReposParams().page).toBe(3)
    pagesQ.push({ items: [repoRow(21)], total: 1 })
    await w.find('select[aria-label="结构状态"]').setValue('fresh')
    await flushPromises()
    expect(lastReposParams()).toEqual({ page: 1, size: 20, structure_status: 'fresh' })
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { status: 'fresh' } })
  })

  it('project select: switching scope strips ?page before the global remount and records the store', async () => {
    routeMock.query = { page: '2' }
    const w = await mountPage()
    await flushPromises()
    // the select handler routes through the project store; the key persistence needs the
    // option list loaded (Layout normally does this at startup — preload it here)
    await useProject().ensureLoaded()
    await flushPromises()
    await w.find('select[aria-label="项目"]').setValue('1')
    await flushPromises()
    expect(routerMock.replace).toHaveBeenCalledWith({ query: { page: undefined } })
    expect(currentProjectId.value).toBe(1)
    // human-key cutover: persistence carries the project KEY
    expect(localStorage.getItem('sentia_project')).toBe('P0001')
    w.unmount()
    currentProjectId.value = 0
  })
})

describe('Repos — ?keyword&focus one-shot jump consume (P1-7 preserved)', () => {
  it('keyword seeds the q filter (server locate), focus highlights the row, both are stripped without a q echo', async () => {
    routeMock.query = { keyword: 'core', focus: 'RP0003' }
    pagesQ = [{ items: [repoRow(3, { name: 'core' })], total: 1 }]
    const w = await mountPage()
    await flushPromises()
    expect((w.find('input[type="search"]').element as HTMLInputElement).value).toBe('core')
    expect(lastReposParams().q).toBe('core') // the seeded filter reaches the server fetch
    expect(routerMock.replace).toHaveBeenCalledTimes(1)
    expect(routerMock.replace).toHaveBeenCalledWith({ query: { keyword: undefined, focus: undefined } })
    // no debounce echo: the one-shot seed never lands in the URL as q, and never refetches
    await settleDebounce()
    expect(reposCalls()).toHaveLength(1)
    expect(JSON.stringify(routerMock.replace.mock.calls)).not.toContain('"q"')
    // DataTable retries the highlight until the page lands (200ms ladder)
    expect(w.find('tr[data-highlight]').exists()).toBe(true)
  })
})

describe('Repos — filtered empty state', () => {
  it('total 0 under an active filter shows the clear entry, which resets to ONE unfiltered fetch', async () => {
    routeMock.query = { q: 'zzz' }
    pagesQ = [{ items: [], total: 0 }]
    const w = await mountPage()
    await flushPromises()
    expect(w.text()).toContain('没有匹配的代码库')
    pagesQ.push({ items: [repoRow(1)], total: 1 })
    await w.findAll('button').find((b) => b.text() === '清除搜索')!.trigger('click')
    await flushPromises()
    // one fetch for the clear (keyword→q promotion batches with the status reset), not a
    // stale-q request followed by a correction
    expect(reposCalls()).toHaveLength(2)
    expect(lastReposParams()).toEqual({ page: 1, size: 20 })
    expect(w.findAll('tbody tr')).toHaveLength(1)
    w.unmount()
  })
})

describe('Repos — last-page clamp after data shrink (server mode)', () => {
  it('deleting the last row of the last page refetches the last valid page instead of a dead filtered-empty', async () => {
    confirmMock.mockResolvedValue(true)
    const page1 = Array.from({ length: 20 }, (_, i) => repoRow(i + 1))
    pagesQ = [{ items: page1, total: 21 }]
    const w = await mountPage()
    await flushPromises()
    pagesQ.push({ items: [repoRow(21)], total: 21 })
    await w.findAll('nav button').find((b) => b.text() === '2')!.trigger('click')
    await flushPromises()
    expect(w.findAll('tbody tr')).toHaveLength(1) // repo-21 alone on the last page
    // the delete reload lands out-of-range: page=2 with total shrunk to 20 → empty items
    pagesQ.push({ items: [], total: 20 }, { items: page1, total: 20 })
    await w.findAll('tbody tr')[0].findAll('button').find((b) => b.text() === '删除')!.trigger('click')
    await flushPromises()
    // client-mode parity: clamp to the last valid page and refetch it once
    expect(apiDelete).toHaveBeenCalledWith('/repos/21')
    expect(lastReposParams().page).toBe(1)
    expect(w.findAll('tbody tr')).toHaveLength(20)
    // no dead filtered-empty state ("no matches + clear" with no filters active)
    expect(w.text()).not.toContain('没有匹配的代码库')
    w.unmount()
  })
})

describe('Repos — adopt convergence: only the visible page is probed (Review Focus 4)', () => {
  it('mount probes scan progress + perception latest for the visible rows only, page turns probe the new page', async () => {
    const w = await mountPage()
    await flushPromises()
    expect(progressCalls()).toHaveLength(3) // items on the page, NOT total 53
    expect(latestCalls()).toHaveLength(3)
    pagesQ.push({ items: [repoRow(11), repoRow(12)], total: 53 })
    await w.findAll('nav button').find((b) => b.text() === '2')!.trigger('click')
    await flushPromises()
    expect(progressCalls()).toHaveLength(5)
    expect(latestCalls()).toHaveLength(5)
    w.unmount()
  })

  it('a list refresh (delete reload) does not re-probe already-checked rows — idle adopt memo', async () => {
    confirmMock.mockResolvedValue(true)
    const w = await mountPage()
    await flushPromises()
    expect(progressCalls()).toHaveLength(3)
    pagesQ.push({ items: [repoRow(1), repoRow(2), repoRow(3)], total: 53 }) // reload lands the same rows
    await w.findAll('tbody tr')[0].findAll('button').find((b) => b.text() === '删除')!.trigger('click')
    await flushPromises()
    // the reload re-emits the same rows via page-rows-change; the idle rows must not be
    // re-probed (perceive has perceiveChecked — the scan side needs the same memo)
    expect(progressCalls()).toHaveLength(3)
    expect(latestCalls()).toHaveLength(3)
    w.unmount()
  })
})

describe('Repos — 「扫描中 n」 aggregate badge', () => {
  it('appears only while a visible scan is in flight', async () => {
    const quiet = await mountPage()
    await flushPromises()
    expect(quiet.text()).not.toContain('扫描中')
    quiet.unmount()

    progressById = { 1: { state: 'running', stage: 'checking', repo_id: 1 } }
    const w = await mountPage()
    await flushPromises()
    expect(w.text()).toContain('扫描中 1')
    w.unmount() // stop the 2s adopt poll cadence before the suite ends
  })
})

describe('Repos — legacy data-testids removed, aria labels in place', () => {
  it('the three page-owned testids are gone; the scan/force buttons and structure badge carry aria labels', async () => {
    pagesQ = [{ items: [repoRow(1, { name: 'core', structure_status: 'fresh' })], total: 1 }]
    const w = await mountPage()
    await flushPromises()
    expect(w.find('[data-testid="repo-scan-1"]').exists()).toBe(false)
    expect(w.find('[data-testid="repo-scan-force-1"]').exists()).toBe(false)
    expect(w.find('[data-testid="repo-structure-badge-1"]').exists()).toBe(false)
    const tr = w.find('tbody tr')
    // row scan button: aria label names the action + the repo (row context for SR)
    expect(
      tr.findAll('button').some((b) => (b.attributes('aria-label') || '').includes('感知索引 core')),
    ).toBe(true)
    expect(
      w.findAll('button').some((b) => (b.attributes('aria-label') || '').includes('强制重建 core')),
    ).toBe(true)
    // D-2 badge: reuses the structure-status vocabulary as its accessible name
    expect(w.find('[aria-label="结构图已生成并与最新感知同步"]').exists()).toBe(true)
    w.unmount()
  })
})

// S4.5 — SCV tab in the add-repository dialog. The manual form and scan-import
// entry stay unchanged; SCV discovery is read-only until the user picks a repo.
describe('Repos — create affordance follows material:write OR kb:add', () => {
  function mountWithActions(actions: string[]) {
    apiGet.mockImplementation(apiGetImpl)
    const pinia = createPinia()
    setActivePinia(pinia)
    useAuth().user = { is_admin: false }
    useAuth().grantedActions = actions
    return mount(Repos, { global: { plugins: [i18n, pinia] } })
  }

  it('lets owners and maintainers create without widening edit/delete', async () => {
    const cases = [
      { actions: ['kb:add', 'feature:read'], canEdit: false },
      { actions: ['material:write', 'kb:add'], canEdit: true },
    ]
    for (const { actions, canEdit } of cases) {
      const w = mountWithActions(actions)
      await flushPromises()
      const add = w.find('.ml-auto').findAll('button').find((b: any) => b.text().includes('接入代码库'))!
      expect(add.attributes('aria-disabled'), `${actions.join()} can create`).toBeUndefined()
      const edit = w.findAll('button').find((b: any) => b.text() === '编辑')!
      const del = w.findAll('button').find((b: any) => b.text() === '删除')!
      expect(edit.attributes('disabled'), `${actions.join()} edit follows material:write`).toBe(canEdit ? undefined : '')
      expect(del.attributes('disabled'), `${actions.join()} delete follows material:write`).toBe(canEdit ? undefined : '')
      w.unmount()
    }
  })

  it('lets a project lead add an SCV repo through the create dialog', async () => {
    const w = mountWithActions(['kb:add', 'feature:read'])
    await flushPromises()
    await w.find('.ml-auto').findAll('button').find((b: any) => b.text().includes('接入代码库'))!.trigger('click')
    await flushPromises()
    await w.findAll('button').find((b: any) => b.text().trim() === 'SCV')!.trigger('click')
    await flushPromises()
    const add = w.findAll('tbody tr').find((tr: any) => tr.text().includes('scv-repo-1'))!
      .findAll('button').find((b: any) => b.text().includes('接入'))!
    expect(add.attributes('aria-disabled'), 'kb:add allows the SCV add button').toBeUndefined()
    await add.trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.some(([u]: any[]) => u === '/repos'), 'kb:add reaches POST /repos').toBe(true)
    w.unmount()
  })

  it('denies creation to a viewer while keeping edit/delete disabled', async () => {
    const w = mountWithActions(['feature:read'])
    await flushPromises()
    const add = w.find('.ml-auto').findAll('button').find((b: any) => b.text().includes('接入代码库'))!
    expect(add.attributes('aria-disabled'), 'viewer create is denied').toBe('true')
    await add.trigger('click')
    expect(apiPost.mock.calls.length, 'viewer sends no create request').toBe(0)
    const edit = w.findAll('button').find((b: any) => b.text() === '编辑')!
    expect(edit.attributes('disabled'), 'viewer cannot edit').toBe('')
    w.unmount()
  })
})

describe('Repos — SCV tab in create dialog', () => {
  async function openCreateDialog() {
    const w = mountPage()
    await flushPromises()
    await w.find('.ml-auto').find('button').trigger('click')
    await flushPromises()
    return w
  }
  const createDialog = (w: any) => w.find('dialog[aria-label="接入代码库"]')

  it('offers manual and SCV tabs and lists detected repos with HEAD and added flag', async () => {
    const w = await openCreateDialog()
    const dlg = createDialog(w)
    expect(dlg.exists(), 'create dialog opens').toBe(true)
    expect(dlg.findAll('[role="tab"]').map((b: any) => b.text()), 'both tabs are offered').toContain('SCV')
    await dlg.findAll('button').find((b: any) => b.text() === 'SCV')!.trigger('click')
    await flushPromises()
    expect(apiGet.mock.calls.some(([u]: any[]) => u === '/repos/scv'), 'SCV list is fetched').toBe(true)
    const text = dlg.text()
    expect(text, 'repo name is listed').toContain('scv-repo-1')
    expect(text, 'HEAD is listed').toContain('abc1234')
    expect(text, 'added flag is listed').toContain('已接入')
    expect(text, 'path is listed').toContain('/home/me/.scv/repos/scv-repo-1')
    w.unmount()
  })

  it('adds an unadded SCV repo through POST /repos with its directory as url', async () => {
    const w = await openCreateDialog()
    const dlg = createDialog(w)
    await dlg.findAll('button').find((b: any) => b.text() === 'SCV')!.trigger('click')
    await flushPromises()
    const rows = dlg.findAll('tbody tr')
    const target = rows.find((r: any) => r.text().includes('scv-repo-1'))!
    await target.findAll('button').find((b: any) => b.text().includes('接入'))!.trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.at(-1)?.[0], 'registration reuses POST /repos').toBe('/repos')
    expect(apiPost.mock.calls.at(-1)?.[1], 'url is the SCV repo directory').toEqual(
      expect.objectContaining({ name: 'scv-repo-1', url: '/home/me/.scv/repos/scv-repo-1' }),
    )
    w.unmount()
  })

  it('keeps the manual tab form as the default create path', async () => {
    const w = await openCreateDialog()
    const dlg = createDialog(w)
    expect(dlg.find('fieldset').exists(), 'manual fields render by default').toBe(true)
    expect(dlg.find('input[placeholder="git 地址或本地目录路径"]').exists(), 'manual url field is intact').toBe(true)
    w.unmount()
  })
})

// @vitest-environment jsdom
// Repos.page.spec.ts — pins the list contract after the unified-interaction revamp:
//   - server-envelope fetch (page+size always, empty q/status omitted) and URL two-way sync;
//   - the search box is EMPTY on every ordinary entry; legacy ?keyword&focus&select are
//     consumed once and never seed q; user-owned ?q stays mirrored and restorable;
//   - selection is current-page-only, opens the bulk bar, and clears on page/filter change;
//   - rows carry zero action buttons; the path column wraps (no truncate) with 9 columns;
//   - bulk perception index / force rebuild are serial single-flight queues;
//   - adopt sweeps probe only the rendered page; the aggregate scanning-N badge still works.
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
// Route.query is read on mount (seeds / one-shot params); router.replace is spied, never executed.
const routeMock = vi.hoisted(() => ({ params: {}, query: {} as Record<string, string> }))
const routerMock = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => routeMock, useRouter: () => routerMock }))

import { api } from '../../api/http'
import { confirmDialog, toast } from '../../ui/feedback'
import { useProject, currentProjectId } from '../../stores/project'
import { useAuth } from '../../stores/auth'
import Repos from '../Repos.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPost = api.post as unknown as ReturnType<typeof vi.fn>
const apiDelete = api.delete as unknown as ReturnType<typeof vi.fn>
const confirmMock = confirmDialog as unknown as ReturnType<typeof vi.fn>
const toastMock = toast as unknown as ReturnType<typeof vi.fn>

// vue-router is module-mocked for useRoute/useRouter; router-link is stubbed so the
// name/unlinked links render as anchors without a full router install.
const routerLinkStub = { props: ['to'], template: '<a><slot /></a>' }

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
const projectsList: any[] = [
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
  return mount(Repos, {
    global: { plugins: [i18n, pinia], stubs: { 'router-link': routerLinkStub } },
  })
}

const reposCalls = () => apiGet.mock.calls.filter(([u]: any[]) => u === '/repos')
const lastReposParams = () => reposCalls().at(-1)![1].params
const progressCalls = () => apiGet.mock.calls.filter(([u]: any[]) => /^\/repos\/\d+\/scan\/progress$/.test(u))
const latestCalls = () => apiGet.mock.calls.filter(([u]: any[]) => /^\/repos\/\d+\/perception\/latest$/.test(u))
const scanPosts = () => apiPost.mock.calls.filter(([u]: any[]) => /^\/repos\/\d+\/scan$/.test(u))
const bulkBar = (w: any) => w.find('[role="region"][aria-label="批量操作"]')
const rowBoxes = (w: any) => w.findAll('tbody input[type="checkbox"]')
const buttonByText = (w: any, text: string) => w.findAll('button').find((b: any) => b.text().trim() === text)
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
    await w.findAll('nav button').find((b) => b.text() === '2')!.trigger('click')
    await flushPromises()
    expect(lastReposParams().page).toBe(2)
    expect(routerMock.replace).toHaveBeenCalledWith({ query: { page: '2' } })
    pagesQ.push({ items: [repoRow(11), repoRow(12)], total: 2 }) // filtered landing page
    await w.find('input[type="search"]').setValue('pay')
    await settleDebounce()
    expect(lastReposParams()).toEqual({ page: 1, size: 20, q: 'pay' })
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

describe('Repos — never a default search name', () => {
  it('ordinary entry: empty box, no q in the fetch, no q mirror', async () => {
    const w = await mountPage()
    await flushPromises()
    expect((w.find('input[type="search"]').element as HTMLInputElement).value).toBe('')
    expect(lastReposParams()).toEqual({ page: 1, size: 20 })
    expect(routerMock.replace).not.toHaveBeenCalled()
    expect(w.findAll('tbody tr')).toHaveLength(3) // the full page, not a located single row
  })

  it('legacy ?keyword&focus: keyword ignored, empty box, unfiltered fetch, params consumed, row highlighted', async () => {
    routeMock.query = { keyword: 'core', focus: 'RP0003' }
    const w = await mountPage()
    await flushPromises()
    expect((w.find('input[type="search"]').element as HTMLInputElement).value).toBe('')
    expect(lastReposParams().q).toBeUndefined()
    expect(routerMock.replace).toHaveBeenCalledTimes(1)
    expect(routerMock.replace).toHaveBeenCalledWith({
      query: { keyword: undefined, focus: undefined, select: undefined },
    })
    await settleDebounce()
    // no echo: the one-shot jump never lands in the URL as q, and never refetches
    expect(reposCalls()).toHaveLength(1)
    expect(JSON.stringify(routerMock.replace.mock.calls)).not.toContain('"q"')
    expect(w.find('tr[data-highlight]').exists()).toBe(true)
  })

  it('a degraded numeric ?focus still highlights (no keyword prefill)', async () => {
    routeMock.query = { focus: '2' }
    const w = await mountPage()
    await flushPromises()
    expect((w.find('input[type="search"]').element as HTMLInputElement).value).toBe('')
    expect(lastReposParams().q).toBeUndefined()
    expect(w.find('tr[data-highlight]').exists()).toBe(true)
  })

  it('user-owned ?q=pay is preserved as a real search (not a default)', async () => {
    routeMock.query = { q: 'pay' }
    const w = await mountPage()
    await flushPromises()
    expect((w.find('input[type="search"]').element as HTMLInputElement).value).toBe('pay')
    expect(lastReposParams().q).toBe('pay')
  })

  it('?select (detail-page CTA) preselects the row and opens the bulk bar', async () => {
    routeMock.query = { select: 'RP0002' }
    const w = await mountPage()
    await flushPromises()
    expect(bulkBar(w).exists()).toBe(true)
    expect(bulkBar(w).text()).toContain('已选 1')
    expect(w.find('tr[data-selected]').exists()).toBe(true)
    expect(routerMock.replace).toHaveBeenCalledWith({
      query: { keyword: undefined, focus: undefined, select: undefined },
    })
  })
})

describe('Repos — unified interaction: rows carry no actions', () => {
  it('without a selection there is no bulk bar and each row has zero buttons', async () => {
    const w = await mountPage()
    await flushPromises()
    expect(bulkBar(w).exists()).toBe(false)
    for (const tr of w.findAll('tbody tr')) {
      expect(tr.findAll('button')).toHaveLength(0)
    }
    // the row still links to the detail page and shows a read-only status column
    expect(w.find('tbody tr').find('a').exists()).toBe(true)
    expect(w.find('[data-testid="repo-scan-retry-1"]').exists()).toBe(false)
    expect(w.find('[data-testid="repo-scan-retry-force-1"]').exists()).toBe(false)
  })

  it('selecting one row opens the bulk bar with exactly the three bulk actions', async () => {
    const w = await mountPage()
    await flushPromises()
    await rowBoxes(w)[0].trigger('click')
    await flushPromises()
    expect(bulkBar(w).exists()).toBe(true)
    expect(bulkBar(w).text()).toContain('已选 1')
    expect(buttonByText(bulkBar(w), '感知索引')).toBeTruthy()
    expect(buttonByText(bulkBar(w), '设计生成')).toBeTruthy()
    expect(buttonByText(bulkBar(w), '强制重建')).toBeTruthy()
    expect(w.find('tr[data-selected]').exists()).toBe(true)
  })

  it('select-all covers only the current page; clear selection empties it', async () => {
    const w = await mountPage()
    await flushPromises()
    const selectAll = w.find('thead input[type="checkbox"]')
    expect(selectAll.attributes('aria-label')).toBe('全选当前页代码库')
    await selectAll.trigger('click')
    await flushPromises()
    expect(bulkBar(w).text()).toContain('已选 3')
    expect(selectAll.attributes('aria-checked')).toBe('true')
    await buttonByText(bulkBar(w), '清除选择')!.trigger('click')
    await flushPromises()
    expect(bulkBar(w).exists()).toBe(false)
    expect(rowBoxes(w).every((b: any) => !(b.element as HTMLInputElement).checked)).toBe(true)
  })

  it('a partial selection marks select-all as mixed; row boxes name their repo', async () => {
    const w = await mountPage()
    await flushPromises()
    await rowBoxes(w)[1].trigger('click')
    await flushPromises()
    expect(w.find('thead input[type="checkbox"]').attributes('aria-checked')).toBe('mixed')
    expect(rowBoxes(w)[0].attributes('aria-label')).toContain('repo-1')
  })

  it('turning a page clears the selection (no hidden cross-page bulk write)', async () => {
    const w = await mountPage()
    await flushPromises()
    await w.find('thead input[type="checkbox"]').trigger('click')
    await flushPromises()
    expect(bulkBar(w).exists()).toBe(true)
    pagesQ.push({ items: [repoRow(21), repoRow(22)], total: 53 })
    await w.findAll('nav button').find((b) => b.text() === '2')!.trigger('click')
    await flushPromises()
    expect(bulkBar(w).exists()).toBe(false)
  })
})

describe('Repos — path wrapping and 9-column table', () => {
  it('long paths wrap with break-all (no truncate) and the numeric columns stay adjacent', async () => {
    const longUrl = `/tmp/${'x'.repeat(140)}`
    pagesQ = [{ items: [repoRow(1, { url: longUrl })], total: 1 }]
    const w = await mountPage()
    await flushPromises()
    const cells = w.find('tbody tr').findAll('td')
    expect(cells).toHaveLength(9)
    const urlCell = cells[3]
    expect(urlCell.html()).toContain('break-all')
    expect(urlCell.html()).toContain('whitespace-normal')
    expect(urlCell.html()).not.toContain('truncate')
    expect(urlCell.text()).toContain('x'.repeat(140))
    expect(cells[4].text()).toBe('1') // file count stays in its own column
    expect(w.findAll('thead th')).toHaveLength(9)
  })

  it('empty state colspan follows the 9 columns', async () => {
    pagesQ = [{ items: [], total: 0 }]
    const w = await mountPage()
    await flushPromises()
    expect(w.find('tbody td[colspan="9"]').exists()).toBe(true)
  })
})

describe('Repos — bulk perception index is a serial single-flight queue', () => {
  let release: (() => void) | null = null
  function holdScans() {
    release = null
    apiPost.mockImplementation((url: string) => {
      if (/^\/repos\/\d+\/scan$/.test(url)) {
        return new Promise((resolve) => {
          release = () => resolve({ data: { files: 3, head: 'abcdef1234' } })
        })
      }
      return Promise.resolve({ data: {} })
    })
  }

  it('dispatches one scan at a time in selection order and reports a summary', async () => {
    holdScans()
    const w = await mountPage()
    await flushPromises()
    await rowBoxes(w)[0].trigger('click')
    await rowBoxes(w)[1].trigger('click')
    await flushPromises()
    await buttonByText(bulkBar(w), '感知索引')!.trigger('click')
    await flushPromises()
    expect(scanPosts()).toHaveLength(1) // the queue must not fire the second POST concurrently
    expect(scanPosts()[0][0]).toBe('/repos/1/scan')
    expect(scanPosts()[0][1]).toEqual({ force: false })
    release!()
    await flushPromises()
    expect(scanPosts()).toHaveLength(2)
    expect(scanPosts()[1][0]).toBe('/repos/2/scan')
    expect(scanPosts()[1][1]).toEqual({ force: false })
    release!() // each held scan needs its own release before the queue can finish
    await flushPromises()
    expect(toastMock.mock.calls.some(([msg]: any[]) => String(msg).includes('感知索引完成'))).toBe(true)
    w.unmount()
  })

  it('force rebuild asks one danger confirmation and sends force:true to every row', async () => {
    confirmMock.mockResolvedValue(true)
    apiPost.mockImplementation((url: string) => (
      /^\/repos\/\d+\/scan$/.test(url)
        ? Promise.resolve({ data: { files: 3, head: 'abcdef1234' } })
        : Promise.resolve({ data: {} })
    ))
    const w = await mountPage()
    await flushPromises()
    await rowBoxes(w)[0].trigger('click')
    await rowBoxes(w)[2].trigger('click')
    await flushPromises()
    await buttonByText(bulkBar(w), '强制重建')!.trigger('click')
    await flushPromises()
    expect(confirmMock).toHaveBeenCalledTimes(1)
    expect(String(confirmMock.mock.calls[0][0])).toContain('2')
    expect(scanPosts()).toHaveLength(2)
    expect(scanPosts().every(([, body]: any[]) => body.force === true)).toBe(true)
    w.unmount()
  })

  it('a viewer sees the denied semantics and dispatches no scan', async () => {
    apiGet.mockImplementation(apiGetImpl)
    const pinia = createPinia()
    setActivePinia(pinia)
    useAuth().user = { is_admin: false }
    useAuth().grantedActions = ['feature:read']
    const w = mount(Repos, { global: { plugins: [i18n, pinia], stubs: { 'router-link': routerLinkStub } } })
    await flushPromises()
    await rowBoxes(w)[0].trigger('click')
    await flushPromises()
    const index = buttonByText(bulkBar(w), '感知索引')!
    expect(index.attributes('aria-disabled')).toBe('true')
    await index.trigger('click')
    expect(scanPosts()).toHaveLength(0)
    w.unmount()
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
    expect(reposCalls()).toHaveLength(2)
    expect(lastReposParams()).toEqual({ page: 1, size: 20 })
    expect(w.findAll('tbody tr')).toHaveLength(1)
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

  it('a list refresh with the same rows does not re-probe already-checked rows (idle adopt memo)', async () => {
    const w = await mountPage()
    await flushPromises()
    expect(progressCalls()).toHaveLength(3)
    pagesQ.push({ items: [repoRow(1), repoRow(2), repoRow(3)], total: 53 })
    await w.find('select[aria-label="结构状态"]').setValue('fresh')
    await flushPromises()
    expect(progressCalls()).toHaveLength(3)
    expect(latestCalls()).toHaveLength(3)
    w.unmount()
  })
})

describe('Repos: the scanning (n) aggregate badge', () => {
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

describe('Repos — create affordance follows material:write OR kb:add', () => {
  function mountWithActions(actions: string[]) {
    apiGet.mockImplementation(apiGetImpl)
    const pinia = createPinia()
    setActivePinia(pinia)
    useAuth().user = { is_admin: false }
    useAuth().grantedActions = actions
    return mount(Repos, { global: { plugins: [i18n, pinia], stubs: { 'router-link': routerLinkStub } } })
  }

  it('lets owners and maintainers create; the list still exposes no edit/delete buttons', async () => {
    for (const actions of [['kb:add', 'feature:read'], ['material:write', 'kb:add']]) {
      const w = mountWithActions(actions)
      await flushPromises()
      const add = w.find('.ml-auto').findAll('button').find((b: any) => b.text().includes('接入代码库'))!
      expect(add.attributes('aria-disabled'), `${actions.join()} can create`).toBeUndefined()
      expect(w.findAll('button').some((b: any) => b.text().trim() === '编辑')).toBe(false)
      expect(w.findAll('button').some((b: any) => b.text().trim() === '删除')).toBe(false)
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

  it('denies creation to a viewer', async () => {
    const w = mountWithActions(['feature:read'])
    await flushPromises()
    const add = w.find('.ml-auto').findAll('button').find((b: any) => b.text().includes('接入代码库'))!
    expect(add.attributes('aria-disabled'), 'viewer create is denied').toBe('true')
    await add.trigger('click')
    expect(apiPost.mock.calls.length, 'viewer sends no create request').toBe(0)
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

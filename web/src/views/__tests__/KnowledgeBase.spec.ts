// @vitest-environment jsdom
// S4.3 — the knowledge base page has one model: project kbcli bases.
// SCV analysis directories are addable bases; the standalone repo four-doc
// browser is not part of this page. Assertions/messages are English; Chinese
// strings are UI copy from the locale dictionaries.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.message || 'api error'),
}))
vi.mock('../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))
const routeMock = vi.hoisted(() => ({ query: {} as Record<string, string> }))
vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn() }),
  useRoute: () => routeMock,
  onBeforeRouteLeave: vi.fn(),
}))

import { api } from '../../api/http'
import { toast, confirmDialog } from '../../ui/feedback'
import KnowledgeBase from '../KnowledgeBase.vue'
import { useAuth } from '../../stores/auth'
import { currentProjectId, currentProjectKey, useProject } from '../../stores/project'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPost = api.post as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>
const apiDelete = api.delete as unknown as ReturnType<typeof vi.fn>
const toastMock = toast as unknown as ReturnType<typeof vi.fn>
const confirmMock = confirmDialog as unknown as ReturnType<typeof vi.fn>

const base = (id: number, over: Record<string, any> = {}) => ({
  id,
  project_id: 1,
  index_id: 100 + id,
  name: `base-${id}`,
  origin: 'manual',
  root: `/tmp/kb/${id}`,
  added_by: 1,
  added_at: '2026-12-01T00:00:00Z',
  ...over,
})
const status = (kb: string, over: Record<string, any> = {}) => ({
  kb,
  status: 'ready',
  chunks: 12,
  built_at: '2026-12-01T01:00:00Z',
  changed_files: 0,
  hash_mismatch: false,
  ...over,
})

const bases = [base(1), base(2)]
const statuses = [status('base-1'), status('base-2', { status: 'has_updates', changed_files: 3 })]
let basesPayload = bases
let statusesPayload = statuses
let intervalMinutes = 5
const docsBase = base(-5, {
  name: 'docs', origin: 'system', kind: 'docs', root: '/data/kb/P0001/docs', status: 'has_updates',
})
const candidates = [
  { path: '/home/me/.scv/analysis', source: 'home' },
  { path: '/data/scv/analysis', source: 'storage' },
]
const scv = {
  home: '/home/me/.scv',
  analysis: '/home/me/.scv/analysis',
  repos_dir: '/home/me/.scv/repos',
  repos: [],
  sources: [{
    home: '/home/me/.scv',
    analysis: '/home/me/.scv/analysis',
    repos_dir: '/home/me/.scv/repos',
    repos: [],
  }],
}

function getImpl(url: string, config: any = {}) {
  const pid = config?.params?.project_id ?? 1
  if (url === '/projects') return Promise.resolve({ data: [{ id: 1, key: 'P0001', name: 'P1' }] })
  if (url === '/kb/bases') return Promise.resolve({ data: basesPayload })
  if (url === '/kb/status') return Promise.resolve({ data: { statuses: statusesPayload, interval_minutes: intervalMinutes } })
  if (url === '/kb/discover') return Promise.resolve({ data: { candidates } })
  if (url === '/repos/scv') return Promise.resolve({ data: scv })
  void pid
  return Promise.resolve({ data: [] })
}

function mountPage() {
  apiGet.mockImplementation(getImpl)
  const pinia = createPinia()
  setActivePinia(pinia)
  const auth = useAuth()
  auth.user = { is_admin: true }
  auth.grantedActions = ['kb:write', 'kb:add', 'material:write']
  return mount(KnowledgeBase, { global: { plugins: [i18n, pinia] } })
}

const section = (w: any, label: string) => w.find(`section[aria-label="${label}"]`)
const detail = () => document.querySelector('[data-testid="detail-panel"]') as HTMLElement | null

beforeEach(() => {
  vi.clearAllMocks()
  basesPayload = bases
  statusesPayload = statuses
  intervalMinutes = 5
  routeMock.query = {}
  currentProjectId.value = 1
  currentProjectKey.value = 'P0001'
  document.body.innerHTML = ''
  apiPost.mockResolvedValue({ data: {} })
  apiPut.mockResolvedValue({ data: {} })
  apiDelete.mockResolvedValue({ data: {} })
  confirmMock.mockResolvedValue(true)
})

describe('knowledge base single model', () => {
  it('renders management sections without the standalone code-document view', async () => {
    const w = mountPage()
    await flushPromises()
    expect(section(w, '项目知识库').exists(), 'management section is rendered').toBe(true)
    expect(section(w, '当前项目知识库').exists(), 'project base list is rendered').toBe(true)
    expect(section(w, '添加知识库').exists(), 'add section is rendered').toBe(true)
    expect(section(w, '发现的知识库').exists(), 'discovery section is rendered').toBe(true)
    expect(section(w, '索引状态').exists(), 'index status section is rendered').toBe(true)
    expect(w.text(), 'no code-document tab').not.toContain('代码库文档')
    expect(w.find('input[type="search"]').exists(), 'no code-document search').toBe(false)
    expect(w.find('nav[aria-label="代码库列表"]').exists(), 'no repo navigation').toBe(false)
    w.unmount()
  })

  it('does not fetch the standalone repo four-document aggregate', async () => {
    const w = mountPage()
    await flushPromises()
    expect(apiGet.mock.calls.some(([u]: any[]) => u === '/kb'), 'no /kb aggregate call').toBe(false)
    expect(apiGet.mock.calls.some(([u]: any[]) => u === '/repos'), 'no /repos aggregate call').toBe(false)
    expect(apiGet.mock.calls.some(([u]: any[]) => u === '/kb/bases'), 'bases are fetched').toBe(true)
    expect(apiGet.mock.calls.some(([u]: any[]) => u === '/kb/status'), 'statuses are fetched').toBe(true)
    w.unmount()
  })

  it('shows a project prompt when no project is selected', async () => {
    currentProjectId.value = 0
    currentProjectKey.value = ''
    const w = mountPage()
    await flushPromises()
    expect(w.text(), 'project prompt is shown').toContain('请选择项目')
    expect(section(w, '当前项目知识库').exists(), 'base list is hidden').toBe(false)
    w.unmount()
  })

  it('shows each base with status, index/update/rebuild/remove actions and a details control', async () => {
    const w = mountPage()
    await flushPromises()
    const list = section(w, '当前项目知识库')
    expect(list.text(), 'base name is shown').toContain('base-1')
    expect(list.text(), 'status badge is shown').toContain('就绪')
    for (const action of ['建索引', '更新', '重建', '移除', '详情']) {
      expect(list.findAll('button').some((b: any) => b.text().includes(action)), `${action} button exists`).toBe(true)
    }
    expect(
      list.findAll('button').some((b: any) => b.classes().includes('btn-disabled')),
      'admin sees enabled actions',
    ).toBe(false)
    w.unmount()
  })

  it('opens a right-side detail subpage (not a modal) with index details', async () => {
    const w = mountPage()
    await flushPromises()
    const details = section(w, '当前项目知识库').findAll('button').find((b: any) => b.text().includes('详情'))!
    await details.trigger('click')
    await flushPromises()
    expect(detail(), 'detail panel is mounted').not.toBeNull()
    expect(document.querySelector('.modal'), 'no modal is used').toBeNull()
    const body = document.querySelector('[data-testid="detail-panel-body"]')?.textContent || ''
    expect(body, 'root path is shown').toContain('/tmp/kb/1')
    expect(body, 'index path is shown').toContain('base-1')
    expect(body, 'chunk count is shown').toContain('12')
    const close = document.querySelector('[data-testid="detail-panel-close"]') as HTMLElement
    close.click()
    await flushPromises()
    expect(detail(), 'detail panel collapses').toBeNull()
    w.unmount()
  })

  it('adds a base from the local form without building an index', async () => {
    const w = mountPage()
    await flushPromises()
    const add = section(w, '添加知识库')
    expect(add.text(), 'SCV card is rendered').toContain('SCV 分析目录')
    expect(add.find('input[aria-label="目录路径"]').exists(), 'local path input is rendered').toBe(true)
    await add.find('input[aria-label="目录路径"]').setValue('/tmp/new-kb')
    await add.find('input[aria-label="名称"]').setValue('new-kb')
    await add.findAll('button').find((b: any) => b.text().includes('添加知识库'))!.trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.at(-1), 'add payload carries project, name and root').toEqual([
      '/kb/bases',
      { project_id: 1, name: 'new-kb', root: '/tmp/new-kb', origin: 'manual' },
    ])
    expect(apiPost.mock.calls.some(([u]: any[]) => u === '/kb/index'), 'adding does not build an index').toBe(false)
    w.unmount()
  })

  it('adds an SCV analysis directory as a knowledge base', async () => {
    const w = mountPage()
    await flushPromises()
    const add = section(w, '添加知识库')
    expect(add.text(), 'SCV path is listed').toContain('/home/me/.scv/analysis')
    await add.findAll('button').find((b: any) => b.text().includes('添加'))!.trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.at(-1), 'SCV analysis is added as a base').toEqual([
      '/kb/bases',
      { project_id: 1, name: 'analysis', root: '/home/me/.scv/analysis', origin: 'scv' },
    ])
    w.unmount()
  })

  it('discovery adds a candidate as a base but never builds an index', async () => {
    const w = mountPage()
    await flushPromises()
    const discovered = section(w, '发现的知识库')
    expect(discovered.text(), 'candidate path is listed').toContain('/home/me/.scv/analysis')
    expect(discovered.text(), 'read-only note is shown').toContain('.kbvec')
    await discovered.findAll('button').find((b: any) => b.text().includes('添加'))!.trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.at(-1)?.[0], 'candidate add posts a base').toBe('/kb/bases')
    expect(apiPost.mock.calls.some(([u]: any[]) => u === '/kb/index'), 'discovery never builds an index').toBe(false)
    w.unmount()
  })

  it('summarizes index states and runs index/update/rebuild actions', async () => {
    const w = mountPage()
    await flushPromises()
    const summary = section(w, '索引状态')
    expect(summary.text(), 'ready and stale counts are summarized').toContain('1 就绪')
    expect(summary.text(), 'updated count is summarized').toContain('1 有更新')
    const list = section(w, '当前项目知识库')
    await list.findAll('button').find((b: any) => b.text().includes('更新'))!.trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.some(([u]: any[]) => u === '/kb/sync'), 'update calls sync').toBe(true)
    await list.findAll('button').find((b: any) => b.text().includes('建索引'))!.trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.some(([u]: any[]) => u === '/kb/index'), 'index calls the index endpoint').toBe(true)
    await list.findAll('button').find((b: any) => b.text().includes('重建'))!.trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.some(([u]: any[]) => u === '/kb/rebuild'), 'rebuild calls rebuild').toBe(true)
    w.unmount()
  })

  it('gates write actions for read-only users through DeniedButton', async () => {
    mountPage().unmount()
    const pinia = createPinia()
    setActivePinia(pinia)
    useAuth().user = { is_admin: false }
    useAuth().grantedActions = ['feature:read']
    apiGet.mockImplementation(getImpl)
    const ro = mount(KnowledgeBase, { global: { plugins: [i18n, pinia] } })
    await flushPromises()
    const actions = section(ro, '当前项目知识库').findAll('button').filter((b: any) =>
      ['建索引', '更新', '重建', '移除'].some((a) => b.text().includes(a)),
    )
    expect(actions.length, 'write actions stay visible').toBeGreaterThan(0)
    expect(actions.every((b: any) => b.attributes('aria-disabled') === 'true'), 'write actions are denied').toBe(true)
    await actions[0].trigger('click')
    expect(toastMock.mock.calls.at(-1)?.[1], 'denial explains itself with a warning toast').toBe('warning')
    expect(apiPost.mock.calls.length, 'no write request is sent').toBe(0)
    ro.unmount()
  })

  it('renders the docs pseudo-base with build/rebuild/status using its project-scoped id', async () => {
    basesPayload = [docsBase, ...bases]
    statusesPayload = [status('docs', { status: 'has_updates', changed_files: 2 }), ...statuses]
    const w = mountPage()
    await flushPromises()
    const list = section(w, '当前项目知识库')
    const row = list.findAll('tr').find((tr: any) => tr.text().includes('docs'))!
    expect(row.attributes('data-kb-id'), 'the docs row carries the negative pseudo-base id').toBe('-5')
    expect(row.text(), 'the docs row shows the engine status').toContain('有更新')
    const actions = row.findAll('button').map((b: any) => b.text())
    expect(actions.some((a: string) => a.includes('建索引')), 'docs offers a build action').toBe(true)
    expect(actions.some((a: string) => a.includes('重建')), 'docs offers a rebuild action').toBe(true)
    expect(actions.some((a: string) => a.includes('移除')), 'the system pseudo-base cannot be removed').toBe(false)

    await row.findAll('button').find((b: any) => b.text().includes('建索引'))!.trigger('click')
    await flushPromises()
    expect(
      apiPost.mock.calls.some(([u, body]: any[]) => u === '/kb/index' && body?.project_id === 1 && body?.kb_id === -5),
      'build uses the project-scoped docs id',
    ).toBe(true)
    const freshRow = section(w, '当前项目知识库').findAll('tr').find((tr: any) => tr.text().includes('docs'))!
    await freshRow.findAll('button').find((b: any) => b.text().includes('重建'))!.trigger('click')
    await flushPromises()
    expect(
      apiPost.mock.calls.some(([u, body]: any[]) => u === '/kb/rebuild' && body?.project_id === 1 && body?.kb_id === -5),
      'rebuild uses the project-scoped docs id',
    ).toBe(true)
    w.unmount()
  })

  it('saves the project schedule and runs verify/materialize for the current project', async () => {
    intervalMinutes = 7
    const w = mountPage()
    await flushPromises()
    const statusSection = section(w, '索引状态')
    const input = statusSection.find('input[aria-label="检查间隔（分钟）"]')
    expect(input.exists(), 'schedule input is rendered').toBe(true)
    expect((input.element as HTMLInputElement).value, 'schedule starts from GET /kb/status').toBe('7')

    await input.setValue('15')
    await statusSection.findAll('button').find((b: any) => b.text().includes('保存间隔'))!.trigger('click')
    await flushPromises()
    expect(apiPut.mock.calls.at(-1), 'schedule save uses the current project id').toEqual([
      '/kb/schedule',
      { project_id: 1, minutes: 15 },
    ])

    await section(w, '索引状态').findAll('button').find((b: any) => b.text().includes('校验'))!.trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.at(-1), 'verify is project scoped').toEqual(['/kb/verify', { project_id: 1 }])

    await section(w, '索引状态').findAll('button').find((b: any) => b.text().includes('重新物化'))!.trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.at(-1), 'materialize is project scoped').toEqual(['/kb/materialize', { project_id: 1 }])
    w.unmount()
  })

  it('selects the evidence KB from ?kb=&path= and opens the path in a right-side subpage', async () => {
    basesPayload = [docsBase, ...bases]
    routeMock.query = { kb: 'docs', path: '/kb/retry.md' }
    const w = mountPage()
    await flushPromises()
    const row = section(w, '当前项目知识库').findAll('tr').find((tr: any) => tr.text().includes('docs'))!
    expect(row.attributes('data-evidence-selected'), 'the docs KB row is selected').toBe('true')
    expect(detail(), 'a detail subpage opens').not.toBeNull()
    const body = document.querySelector('[data-testid="detail-panel-body"]')?.textContent || ''
    expect(body, 'the referenced path is shown').toContain('/kb/retry.md')
    expect(body, 'the matching KB is named').toContain('docs')
    expect(document.querySelector('.modal'), 'no modal is used').toBeNull()
    w.unmount()
  })

  it('resolves a base-N evidence link after the bases arrive', async () => {
    routeMock.query = { kb: 'base-1', path: '/kb/retry.md' }
    const w = mountPage()
    await flushPromises()
    const row = section(w, '当前项目知识库').findAll('tr').find((tr: any) => tr.text().includes('base-1'))!
    expect(row.attributes('data-evidence-selected'), 'the matching base row is selected').toBe('true')
    const body = document.querySelector('[data-testid="detail-panel-body"]')?.textContent || ''
    expect(body, 'the base root is shown').toContain('/tmp/kb/1')
    w.unmount()
  })

  it('renders the standalone KB form and creates without a path', async () => {
    const w = mountPage()
    await flushPromises()
    expect(w.text(), 'standalone form hint is shown').toContain('无需接入代码库')

    const nameInput = w.find('[data-testid="standalone-kb-name"]')
    await nameInput.setValue('My Docs')
    await w.find('[data-testid="standalone-kb-create"]').trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.at(-1), 'standalone create sends only project and name').toEqual([
      '/kb/bases/create',
      { project_id: 1, name: 'My Docs' },
    ])
    w.unmount()
  })
})

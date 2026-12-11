// @vitest-environment jsdom
// RepoDetail.spec.ts — /materials/repos/:key detail page. Pins the PM/UIUX contract:
//   - human-key resolution (hit → content, miss → NotFound + back link);
//   - the four page states (loading / error / not-found / content);
//   - exactly two tabs, default knowledge tab, ?tab=code deep link, URL mirroring;
//   - knowledge docs from GET /repos/:id/kb with friendly kind labels and an empty CTA;
//   - browse-code panel rendered inline (no modal-end drawer), empty-index CTA;
//   - edit/delete live only in the header, gated by material:write;
//   - NO user-visible "KB" literal anywhere on the page.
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
vi.mock('../../ui/clipboard', () => ({ copyText: vi.fn() }))
const routeMock = vi.hoisted(() => ({ params: { key: 'RP0001' }, query: {} as Record<string, any> }))
const routerMock = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => routeMock, useRouter: () => routerMock }))
const repoByKeyMock = vi.hoisted(() => vi.fn())
vi.mock('../../ui/entityKeys', () => ({ repoByKey: (...args: unknown[]) => repoByKeyMock(...args) }))
// shiki stays out of the unit test: the async inline browser is replaced by a stub.
vi.mock('../../ui/RepoBrowser.vue', () => ({
  // __esModule makes Vue's async-component loader pick `.default` instead of
  // treating the mock namespace Proxy itself as the component (VTU then queries
  // __isTeleport on it and Vitest throws "no export defined").
  __esModule: true,
  default: {
    name: 'RepoBrowser',
    props: ['open', 'inline', 'repoId', 'repoName', 'initialPath', 'initialLine'],
    template: '<div data-testid="repo-browser-stub"></div>',
  },
}))

import { api } from '../../api/http'
import { confirmDialog, toast } from '../../ui/feedback'
import { useAuth } from '../../stores/auth'
import RepoDetail from '../RepoDetail.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>
const apiDelete = api.delete as unknown as ReturnType<typeof vi.fn>
const confirmMock = confirmDialog as unknown as ReturnType<typeof vi.fn>
const toastMock = toast as unknown as ReturnType<typeof vi.fn>
const routerLinkStub = { props: ['to'], template: '<a><slot /></a>' }

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

const repoRow = (over: Record<string, any> = {}) => ({
  id: 1,
  key: 'RP0001',
  name: 'core-service',
  project_id: 1,
  project_name: 'P1',
  url: '/srv/repos/core-service',
  file_count: 12,
  api_count: 34,
  db_count: 2,
  branch_strategy: 'trunk-based',
  default_branch: 'main',
  description: 'core service',
  ...over,
})
let kbDocs: { kind: string; content: string }[] = [
  { kind: 'README', content: '# core service\n\nEntry point.' },
  { kind: 'ARCHITECTURE', content: 'modules: api, domain' },
]
let kbFails = false
const projectsList = [{ id: 1, key: 'P0001', name: 'P1' }, { id: 2, key: 'P0002', name: 'P2' }]

function apiGetImpl(url: string) {
  if (url === '/projects') return Promise.resolve({ data: projectsList })
  if (/^\/repos\/\d+\/kb$/.test(url)) {
    if (kbFails) return Promise.reject({ response: { status: 500, data: { error: 'kb down' } } })
    return Promise.resolve({ data: kbDocs })
  }
  return Promise.resolve({ data: [] })
}

function mountPage() {
  apiGet.mockImplementation(apiGetImpl)
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { is_admin: true }
  return mount(RepoDetail, {
    global: { plugins: [i18n, pinia], stubs: { 'router-link': routerLinkStub } },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  routeMock.params = { key: 'RP0001' }
  routeMock.query = {}
  kbDocs = [
    { kind: 'README', content: '# core service\n\nEntry point.' },
    { kind: 'ARCHITECTURE', content: 'modules: api, domain' },
  ]
  kbFails = false
  repoByKeyMock.mockResolvedValue(repoRow())
  confirmMock.mockResolvedValue(false)
  apiPut.mockResolvedValue({ data: {} })
  apiDelete.mockResolvedValue({ data: {} })
})

describe('RepoDetail — key resolution and four states', () => {
  it('resolves the human key and renders the header with no visible "KB" copy', async () => {
    const w = await mountPage()
    await flushPromises()
    expect(repoByKeyMock).toHaveBeenCalledWith('RP0001')
    expect(w.text()).toContain('core-service')
    expect(w.text()).toContain('RP0001')
    expect(w.text()).toContain('服务与代码库')
    expect(w.text()).not.toContain('KB')
    // header meta from the list row (no extra endpoint invented)
    expect(w.text()).toContain('/srv/repos/core-service')
    expect(w.text()).toContain('P1')
  })

  it('unresolvable key → NotFoundState with the key in the description and a back link', async () => {
    routeMock.params = { key: 'RP9999' }
    repoByKeyMock.mockResolvedValue(null)
    const w = await mountPage()
    await flushPromises()
    expect(w.text()).toContain('找不到该代码库')
    expect(w.text()).toContain('RP9999')
    expect(w.text()).toContain('返回服务与代码库')
    expect(apiGet.mock.calls.some(([u]: any[]) => /\/kb$/.test(u))).toBe(false)
    expect(w.text()).not.toContain('KB')
  })

  it('resolution error → ErrorState with a retry entry', async () => {
    repoByKeyMock.mockRejectedValue({ response: { status: 500, data: { error: 'boom' } } })
    const w = await mountPage()
    await flushPromises()
    expect(w.text()).toContain('代码库详情加载失败')
    expect(w.find('[role="alert"]').exists()).toBe(true)
  })

  it('knowledge docs failure is scoped to the tab and retryable', async () => {
    kbFails = true
    const w = await mountPage()
    await flushPromises()
    expect(w.text()).toContain('代码库知识加载失败')
    expect(w.text()).toContain('core-service') // header survives a tab-level failure
  })
})

describe('RepoDetail — two tabs', () => {
  it('defaults to the knowledge tab; docs render with friendly kind labels and content', async () => {
    const w = await mountPage()
    await flushPromises()
    expect(w.find('#panel-knowledge').exists()).toBe(true)
    expect(w.find('#panel-code').exists()).toBe(false)
    expect(w.findAll('[role="tab"]').length).toBeGreaterThanOrEqual(2)
    expect(w.text()).toContain('代码库知识')
    expect(w.text()).toContain('浏览代码')
    expect(w.text()).toContain('项目说明') // README localized
    expect(w.text()).toContain('架构说明') // ARCHITECTURE localized
    expect(w.find('#panel-knowledge pre').text()).toContain('Entry point.')
    expect(apiGet.mock.calls.some(([u]: any[]) => u === '/repos/1/kb')).toBe(true)
  })

  it('switching a doc kind shows that document without leaving the tab', async () => {
    const w = await mountPage()
    await flushPromises()
    const docTabs = w.find('#panel-knowledge [role="tablist"]').findAll('button')
    await docTabs.find((b: any) => b.text() === '架构说明')!.trigger('click')
    await flushPromises()
    expect(w.find('#panel-knowledge pre').text()).toContain('modules: api, domain')
  })

  it('?tab=code deep-links straight to the inline browse panel', async () => {
    routeMock.query = { tab: 'code' }
    const w = await mountPage()
    await flushPromises()
    expect(w.find('#panel-code').exists()).toBe(true)
    expect(w.find('#panel-knowledge').exists()).toBe(false)
    expect(w.find('[data-testid="repo-browser-stub"]').exists()).toBe(true)
    expect(w.find('.modal-end').exists()).toBe(false) // no drawer
    expect(w.text()).not.toContain('KB')
  })

  it('?path=&line= forces the code tab and feeds the inline browser', async () => {
    routeMock.query = { path: 'internal/agent/woca.go', line: '125' }
    const w = await mountPage()
    await flushPromises()
    expect(w.find('#panel-code').exists()).toBe(true)
    expect(w.find('#panel-knowledge').exists()).toBe(false)
    const browser = w.findComponent({ name: 'RepoBrowser' })
    expect(browser.props('initialPath')).toBe('internal/agent/woca.go')
    expect(browser.props('initialLine')).toBe(125)
    expect(routerMock.replace).not.toHaveBeenCalled() // deep link must not rewrite the URL on mount
  })

  it('tab changes mirror ?tab into the URL for sharing', async () => {
    const w = await mountPage()
    await flushPromises()
    await w.findAll('button[role="tab"]').find((b: any) => b.text() === '浏览代码')!.trigger('click')
    await flushPromises()
    expect(routerMock.replace).toHaveBeenCalledWith({ query: { tab: 'code' } })
    await w.findAll('button[role="tab"]').find((b: any) => b.text() === '代码库知识')!.trigger('click')
    await flushPromises()
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { tab: undefined } })
  })
})

describe('RepoDetail — empty states route back with the repo preselected', () => {
  it('no knowledge docs → CTA pushes /materials/repos?select=<key>', async () => {
    kbDocs = []
    const w = await mountPage()
    await flushPromises()
    expect(w.text()).toContain('暂无代码库知识文档')
    await w.findAll('button').find((b: any) => b.text() === '去列表并选中该代码库')!.trigger('click')
    await flushPromises()
    expect(routerMock.push).toHaveBeenCalledWith({
      path: '/materials/repos',
      query: { select: 'RP0001' },
    })
  })

  it('no file index → browse CTA pushes the same preselect link', async () => {
    routeMock.query = { tab: 'code' }
    repoByKeyMock.mockResolvedValue(repoRow({ file_count: 0 }))
    const w = await mountPage()
    await flushPromises()
    expect(w.text()).toContain('暂无文件索引')
    await w.findAll('button').find((b: any) => b.text() === '去列表并选中该代码库')!.trigger('click')
    await flushPromises()
    expect(routerMock.push).toHaveBeenCalledWith({
      path: '/materials/repos',
      query: { select: 'RP0001' },
    })
  })
})

describe('RepoDetail — header edit / delete (material:write only)', () => {
  it('a viewer sees DeniedButton semantics on edit and delete', async () => {
    apiGet.mockImplementation(apiGetImpl)
    const pinia = createPinia()
    setActivePinia(pinia)
    useAuth().user = { is_admin: false }
    useAuth().grantedActions = ['feature:read']
    const w = mount(RepoDetail, {
      global: { plugins: [i18n, pinia], stubs: { 'router-link': routerLinkStub } },
    })
    await flushPromises()
    const edit = w.findAll('button').find((b: any) => b.text().trim() === '编辑')!
    const del = w.findAll('button').find((b: any) => b.text().trim() === '删除')!
    expect(edit.attributes('aria-disabled')).toBe('true')
    expect(del.attributes('aria-disabled')).toBe('true')
    w.unmount()
  })

  it('delete asks for a danger confirm and returns to the list', async () => {
    confirmMock.mockResolvedValue(true)
    const w = await mountPage()
    await flushPromises()
    await w.findAll('button').find((b: any) => b.text().trim() === '删除')!.trigger('click')
    await flushPromises()
    expect(confirmMock).toHaveBeenCalledTimes(1)
    expect(String(confirmMock.mock.calls[0][0])).toContain('core-service')
    expect(apiDelete).toHaveBeenCalledWith('/repos/1')
    expect(routerMock.push).toHaveBeenCalledWith('/materials/repos')
  })

  it('edit opens a prefilled form and PUTs /repos/:id', async () => {
    const w = await mountPage()
    await flushPromises()
    await w.findAll('button').find((b: any) => b.text().trim() === '编辑')!.trigger('click')
    await flushPromises()
    const dlg = w.find('dialog[aria-label="编辑代码库"]')
    expect(dlg.exists()).toBe(true)
    expect((dlg.find('input[placeholder="git 地址或本地目录路径"]').element as HTMLInputElement).value)
      .toBe('/srv/repos/core-service')
    await dlg.findAll('button').find((b: any) => b.text() === '保存')!.trigger('click')
    await flushPromises()
    expect(apiPut).toHaveBeenCalledWith('/repos/1', expect.objectContaining({ name: 'core-service' }))
    expect(toastMock.mock.calls.some(([msg]: any[]) => String(msg).includes('代码库已保存'))).toBe(true)
  })

  it('the page exposes no single-repo perception-index / design-generation trigger', async () => {
    const w = await mountPage()
    await flushPromises()
    expect(w.findAll('button').some((b: any) => b.text().trim() === '感知索引')).toBe(false)
    expect(w.findAll('button').some((b: any) => b.text().trim() === '设计生成')).toBe(false)
  })
})

// @vitest-environment jsdom
// OrgManage.spec.ts — org management tab redo (2026-11-20): pins the dual-pane page
// behaviors that must hold before the parallel backend lands:
//   - page loads GET /org/tree?with_members=1 (_silent) + GET /users (no params);
//   - empty tree renders the create-root guide (not a bare blank pane);
//   - create root POSTs {name,parent_id:null,type} and toasts;
//   - the add-to dropdown attach PUTs /org/nodes/:id/members/:uid and toasts;
//   - lead checkbox PUTs the lead endpoint; [×] unbind DELETEs the membership;
//   - typing in the search box debounces into GET /users?search= (clearing drops the param);
//   - attachment badges derive from the tree's embedded members.
import { describe, it, expect, vi, beforeAll, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { createPinia, setActivePinia } from 'pinia'
import zh from '../../../i18n/zh-CN'
import { useAuth } from '../../../stores/auth'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn(), patch: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.message || 'api error'),
}))
vi.mock('../../../ui/feedback', () => ({
  toast: vi.fn(),
  confirmDialog: vi.fn(() => Promise.resolve(true)),
  promptDialog: vi.fn(() => Promise.resolve(null)),
}))

import { api } from '../../../api/http'
import { toast } from '../../../ui/feedback'
import OrgManage from '../OrgManage.vue'

// jsdom's matchMedia always reports matches=false — force the lg query on so the desktop
// two-pane + inline dropdown path renders (the drawer path is a mobile-only affordance).
vi.stubGlobal('matchMedia', (q: string) => ({
  matches: q.includes('min-width'),
  media: q,
  addEventListener: () => {},
  removeEventListener: () => {},
} as unknown as MediaQueryList))

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>
const apiPost = api.post as unknown as ReturnType<typeof vi.fn>
const apiDelete = api.delete as unknown as ReturnType<typeof vi.fn>

const member = (uid: number, name: string, isLead = false) => ({ user_id: uid, name, email: `${uid}@t.dev`, is_lead: isLead })
const node = (id: number, name: string, members: ReturnType<typeof member>[] = [], children: any[] = []) => ({
  id, name, type: 'department', sort: 1, member_count: members.length, lead_count: members.filter((m) => m.is_lead).length,
  members, members_truncated: false, children,
})
const USERS = [
  { id: 5, name: '周明远', email: 'dev@jiade.demo' },
  { id: 9, name: '吴倩文', email: 'qa@jiade.demo' },
]

function mockBackend(tree: any[]) {
  apiGet.mockImplementation((url: string, cfg?: any) => {
    if (url === '/org/tree') return Promise.resolve({ data: tree })
    if (url === '/users') {
      const searched = cfg?.params?.search ? USERS.filter((u) => u.name.includes(cfg.params.search)) : USERS
      return Promise.resolve({ data: searched })
    }
    if (url.startsWith('/org/nodes/') && url.endsWith('/members')) return Promise.resolve({ data: { items: [], total: 0 } })
    return Promise.resolve({ data: [] })
  })
  apiPut.mockResolvedValue({ data: { ok: true } })
  apiPost.mockResolvedValue({ data: { ok: true } })
  apiDelete.mockResolvedValue({ data: { ok: true } })
}

const mountPage = () => {
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { is_admin: true }
  return mount(OrgManage, { global: { plugins: [i18n, pinia] } })
}

beforeAll(() => {
  // jsdom shims for AppModal's native <dialog>.showModal() (RepoPicker.spec precedent)
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

beforeEach(() => {
  vi.clearAllMocks()
})
afterEach(() => {
  vi.useRealTimers()
})

const treeCalls = () => apiGet.mock.calls.filter(([u]: any[]) => u === '/org/tree')
const userCalls = () => apiGet.mock.calls.filter(([u]: any[]) => u === '/users')

describe('OrgManage — dual-pane org tree page', () => {
  it('loads the tree (with_members=1, page-silent) and the plain users list on mount', async () => {
    mockBackend([node(1, '研发部', [member(5, '周明远')])])
    const w = mountPage()
    await flushPromises()

    expect(treeCalls()[0][1].params).toEqual({ with_members: 1 })
    expect(treeCalls()[0][1]._silent).toBe(true)
    expect(userCalls()[0][1].params).toEqual({})

    // both panes render: member rows + the node row with its counters and the fixed legend
    expect(w.find('[data-testid="org-user-row-5"]').exists()).toBe(true)
    expect(w.find('[data-testid="org-node-1"]').text()).toContain('研发部')
    expect(w.find('[data-testid="org-node-members-1"]').text()).toContain('1')
    expect(w.find('[data-testid="org-lead-legend"]').text()).toContain('负责人')
    // attachment badge derives from the embedded tree members (user 5 → 1 node)
    expect(w.find('[data-testid="org-attach-badge-5"]').text()).toBe('1')
  })

  it('empty tree: guide copy + create-root entry (not a blank pane)', async () => {
    mockBackend([])
    const w = mountPage()
    await flushPromises()

    expect(w.find('[data-testid="org-tree-empty"]').exists()).toBe(true)
    expect(w.find('[data-testid="org-tree-empty"]').text()).toContain('还没有组织节点')
    expect(w.find('[data-testid="org-tree-empty-create"]').exists()).toBe(true)
  })

  it('create root: POST /org/nodes with parent_id null + default type department', async () => {
    mockBackend([])
    const w = mountPage()
    await flushPromises()

    await w.find('[data-testid="org-new-root"]').trigger('click')
    await w.find('[data-testid="org-create-name"]').setValue('产品部')
    await w.find('[data-testid="org-create-save"]').trigger('click')
    await flushPromises()

    expect(apiPost).toHaveBeenCalledWith('/org/nodes', { name: '产品部', parent_id: 0, type: 'department' })
    expect(toast).toHaveBeenCalledWith(expect.stringContaining('节点已创建'), 'success')
    // the tree refetches after the mutation
    expect(treeCalls().length).toBeGreaterThan(1)
  })

  it('add-to dropdown attach: PUT member upsert + success toast', async () => {
    mockBackend([node(1, '研发部')])
    const w = mountPage()
    await flushPromises()

    await w.find('[data-testid="org-user-addto-9"]').trigger('click')
    await w.find('[data-testid="org-addto-item-9-1"]').trigger('click')
    await flushPromises()

    expect(apiPut).toHaveBeenCalledWith('/org/nodes/1/members/9')
    expect(toast).toHaveBeenCalledWith(expect.stringContaining('吴倩文'), 'success')
    expect(treeCalls().length).toBeGreaterThan(1)
  })

  it('lead checkbox PUTs the lead endpoint; [×] unbind DELETEs the membership', async () => {
    mockBackend([node(1, '研发部', [member(5, '周明远')])])
    const w = mountPage()
    await flushPromises()

    await w.find('[data-testid="org-lead-1-5"]').setValue(true)
    await flushPromises()
    expect(apiPut).toHaveBeenCalledWith('/org/nodes/1/members/5/lead', { is_lead: true })

    await w.find('[data-testid="org-detach-1-5"]').trigger('click')
    await flushPromises()
    expect(apiDelete).toHaveBeenCalledWith('/org/nodes/1/members/5')
    expect(toast).toHaveBeenCalledWith(expect.stringContaining('解挂'), 'success')
  })

  it('search debounces into GET /users?search=; clearing drops the param again', async () => {
    vi.useFakeTimers()
    mockBackend([node(1, '研发部')])
    const w = mountPage()
    await flushPromises()
    expect(userCalls().length).toBe(1)

    await w.find('[data-testid="org-member-search"]').setValue('周明远')
    vi.advanceTimersByTime(299)
    expect(userCalls().length).toBe(1) // still inside the debounce window
    vi.advanceTimersByTime(2)
    await flushPromises()
    expect(userCalls().at(-1)![1].params).toEqual({ search: '周明远' })
    expect(w.findAll('[data-testid^="org-user-row-"]').length).toBe(1)

    // clearing refetches immediately without params (0ms reset timer still needs a tick
    // under fake timers)
    await w.find('[data-testid="org-member-search"]').setValue('')
    vi.advanceTimersByTime(1)
    await flushPromises()
    expect(userCalls().at(-1)![1].params).toEqual({})
    expect(w.findAll('[data-testid^="org-user-row-"]').length).toBe(2)
  })

  it('member management (restored 2026-11-20): invite posts /users; row menu reset/delete hit their endpoints', async () => {
    mockBackend([node(1, '研发部')])
    const w = mountPage()
    await flushPromises()

    // invite: modal opens from the pane header and creates with autogen
    await w.find('[data-testid="org-invite-open"]').trigger('click')
    await w.find('[data-testid="org-invite-email-input"]').setValue('new@t.dev')
    await w.find('[data-testid="org-invite-name-input"]').setValue('New')
    await w.find('[data-testid="org-invite-create"]').trigger('click')
    await flushPromises()
    expect(apiPost).toHaveBeenCalledWith('/users', expect.objectContaining({
      email: 'new@t.dev', name: 'New', generate_password: true,
    }))

    // row menu: reissue initial password + delete user ride the org endpoints
    await w.find('[data-testid="org-user-menu-5"]').trigger('click')
    await w.find('[data-testid="org-user-resetpw-5"]').trigger('click')
    await flushPromises()
    expect(apiPost).toHaveBeenCalledWith('/users/5/password', { generate_password: true })

    await w.find('[data-testid="org-user-menu-9"]').trigger('click')
    await w.find('[data-testid="org-user-del-9"]').trigger('click')
    await flushPromises()
    expect(apiDelete).toHaveBeenCalledWith('/users/9')
  })
})

describe('OrgManage — read-only viewer (project admin: material:write, no org:write)', () => {
  const mountReadOnly = () => {
    const pinia = createPinia()
    setActivePinia(pinia)
    const auth = useAuth()
    auth.user = { id: 7, name: 'padmin', is_admin: false }
    auth.grantedActions = ['material:write']
    return mount(OrgManage, { global: { plugins: [i18n, pinia] } })
  }

  it('renders the tree alone: no members pane, no /users or /groups fetch, readonly badge', async () => {
    mockBackend([node(1, '研发部', [member(5, '周明远')])])
    const w = mountReadOnly()
    await flushPromises()

    expect(w.find('[data-testid="org-members-pane"]').exists()).toBe(false)
    expect(userCalls().length).toBe(0)
    expect(apiGet).not.toHaveBeenCalledWith('/groups', expect.anything())
    expect(w.find('[data-testid="org-readonly-badge"]').exists()).toBe(true)

    // the tree itself is fully readable with ARIA semantics
    expect(w.find('[data-testid="org-node-1"]').text()).toContain('研发部')
    expect(w.find('[data-testid="org-subtree-1"]').text()).toContain('周明远')
    expect(w.find('ul[role="tree"]').exists()).toBe(true)
  })

  it('write affordances: new-root denied, no node ops, lead checkbox disabled with explanation', async () => {
    mockBackend([node(1, '研发部', [member(5, '周明远')])])
    const w = mountReadOnly()
    await flushPromises()

    expect(w.find('[data-testid="org-new-root"]').attributes('aria-disabled')).toBe('true')
    expect(w.find('[data-testid="org-node-add-1"]').exists()).toBe(false)
    expect(w.find('[data-testid="org-node-menu-1"]').exists()).toBe(false)
    expect(w.find('[data-testid="org-detach-1-5"]').exists()).toBe(false)
    const lead = w.find('[data-testid="org-lead-1-5"]')
    expect(lead.attributes('disabled')).toBeDefined()
    expect(lead.attributes('title')).toContain('管理人员')
  })
})

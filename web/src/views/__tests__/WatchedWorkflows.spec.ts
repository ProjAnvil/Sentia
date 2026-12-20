// @vitest-environment jsdom
// WatchedWorkflows.spec.ts — the follower surface: read-only feed, participant-only
// follower management, and comments on node details that allow them.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'
import { api } from '../../api/http'
import WatchedWorkflows from '../WatchedWorkflows.vue'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.message || 'error'),
}))
vi.mock('../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPost = api.post as unknown as ReturnType<typeof vi.fn>
const apiDelete = api.delete as unknown as ReturnType<typeof vi.fn>

const detail = (canManage: boolean) => ({
  run: { run_id: 7, run_key: 'WR0007', feature_name: '结算重构', status: 'running', current_node: 'B3', updated_at: '2026-12-21' },
  nodes: [
    { node_id: 'B1', title: '解析', status: 'done', can_comment: true },
    { node_id: 'B2', title: '拆分', status: 'pending', can_comment: false },
  ],
  events: [{ id: 1, action: 'workflow.start', user_name: '员工A', detail: 'feature', ts: '2026-12-21' }],
  watchers: [{ user_id: 9, user_name: '员工B', added_by: 1, added_by_name: '员工A', created_at: '' }],
  participants: [{ user_id: 1, user_name: '员工A' }],
  permissions: { participant: canManage, watcher: !canManage, can_manage_watchers: canManage },
})

function mockApi(canManage: boolean) {
  apiGet.mockImplementation(async (url: string) => {
    if (url === '/watch/runs') return { data: [{ run_id: 7, run_key: 'WR0007', feature_name: '结算重构', status: 'running', updated_at: '2026-12-21', role: 'watcher' }] }
    if (url === '/watch/runs/7') return { data: detail(canManage) }
    if (url === '/watch/runs/7/candidates') return { data: [{ user_id: 12, user_name: '员工C' }] }
    if (url === '/watch/runs/7/nodes/B1/comments') return { data: [{ id: 3, author: '员工B', body: '已了解' }] }
    return { data: [] }
  })
  apiPost.mockResolvedValue({ data: { ok: true } })
  apiDelete.mockResolvedValue({ data: { ok: true } })
}

async function render(canManage: boolean) {
  const w = mount(WatchedWorkflows, { global: { plugins: [i18n] } })
  await flushPromises()
  await flushPromises()
  return w
}

beforeEach(() => {
  vi.clearAllMocks()
  mockApi(false)
})

describe('WatchedWorkflows page', () => {
  it('shows the read-only feed and lets a follower comment on an open node detail', async () => {
    const w = await render(false)
    expect(w.text()).toContain('结算重构')
    expect(w.text()).toContain('workflow.start')
    expect(w.find('[data-testid="watched-add"]').exists()).toBe(false)
    await w.find('[data-testid="watched-node-B1"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-testid="watched-comments"]').text()).toContain('已了解')
    await w.find('input[aria-label="评论"]').setValue('关注记录')
    await w.find('[data-testid="watched-post"]').trigger('click')
    await flushPromises()
    expect(apiPost).toHaveBeenCalledWith('/watch/runs/7/nodes/B1/comments', { body: '关注记录' })
  })

  it('lets a participant add and remove followers', async () => {
    mockApi(true)
    const w = await render(true)
    expect(w.find('[data-testid="watched-add"]').exists()).toBe(true)
    await w.find('select').setValue('12')
    await w.find('[data-testid="watched-add"]').trigger('click')
    await flushPromises()
    expect(apiPost).toHaveBeenCalledWith('/watch/runs/7/watchers', { user_id: 12 })
    await w.find('[data-testid="watched-remove-9"]').trigger('click')
    await flushPromises()
    expect(apiDelete).toHaveBeenCalledWith('/watch/runs/7/watchers/9')
  })
})

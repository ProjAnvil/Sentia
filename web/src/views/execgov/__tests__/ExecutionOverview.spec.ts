// @vitest-environment jsdom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.message || 'api error'),
}))
vi.mock('../../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))

import { api } from '../../../api/http'
import router from '../../../router'
import ExecutionOverview from '../ExecutionOverview.vue'
import { useAuth } from '../../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPost = api.post as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>

const now = Date.now()
const at = (offsetMs: number) => new Date(now + offsetMs).toISOString()

function run(id: string, overrides: Record<string, any> = {}) {
  return {
    id,
    kind: 'agent.run',
    ref_id: 'ref-' + id,
    project_id: 42,
    status: 'running',
    started_at: at(-60_000),
    last_progress_at: at(-10_000),
    finished_at: null,
    deadline: at(3_600_000),
    termination_reason: '',
    policy_json: '{}',
    exit_code: null,
    error: null,
    metadata_json: '{}',
    ...overrides,
  }
}

const runs = [
  run('run-live'),
  run('run-stale', {
    kind: 'kbcli.query',
    project_id: 43,
    last_progress_at: at(-120_000),
  }),
  run('run-failed', {
    kind: 'tool.test',
    status: 'failed',
    termination_reason: 'failed',
    last_progress_at: at(-30_000),
  }),
  run('run-system', { kind: 'agent.run', project_id: 0 }),
]

const stats = {
  running: 2,
  finished: 1,
  failed: 3,
  timeout: 4,
  outcomes: [
    { date: '2026-12-05', success: 2, failed: 1 },
    { date: '2026-12-06', success: 3, failed: 2 },
  ],
  duration_trend: [
    { date: '2026-12-05', avg_seconds: 12, p95_seconds: 30 },
    { date: '2026-12-06', avg_seconds: 18, p95_seconds: 45 },
  ],
}
const events = {
  events: [{
    id: 1, run_id: 'run-live', seq: 1, type: 'log', channel: 'system',
    payload: '{"message":"started"}', created_at: at(-60_000),
  }],
  status: 'running',
  termination_reason: '',
}
const grants = [{
  id: 1, scope: 'project', project_id: 42, principal_type: 'role',
  principal_role: 'operations', action: 'execgov:read',
}]

interface MountOptions {
  grantedActions?: string[]
  isAdmin?: boolean
  runsError?: string
  runs?: any[]
}

function mountPage(options: MountOptions = {}) {
  apiGet.mockImplementation((url: string) => {
    if (url === '/execgov/runs') {
      if (options.runsError) return Promise.reject(new Error(options.runsError))
      const payloadRuns = options.runs || runs
      return Promise.resolve({ data: { runs: payloadRuns, total: payloadRuns.length, stats } })
    }
    if (url.startsWith('/execgov/runs/') && url.endsWith('/events')) {
      return Promise.resolve({ data: events })
    }
    if (url === '/execgov/grants') return Promise.resolve({ data: { grants } })
    return Promise.resolve({ data: [] })
  })
  const pinia = createPinia()
  setActivePinia(pinia)
  const auth = useAuth()
  auth.user = { is_admin: !!options.isAdmin }
  auth.grantedActions = options.grantedActions || []
  return mount(ExecutionOverview, { global: { plugins: [i18n, pinia] } })
}

beforeEach(() => {
  vi.clearAllMocks()
  apiPost.mockResolvedValue({ data: { ok: true } })
  apiPut.mockResolvedValue({ data: { ok: true } })
})

describe('execution overview', () => {
  it('is registered under /execgov/runs', () => {
    expect(router.getRoutes().some((r) => r.path === '/execgov/runs')).toBe(true)
  })

  it('renders stats and the flattened run table', async () => {
    const w = mountPage()
    await flushPromises()
    expect(w.get('[data-testid="execgov-stat-running"]').text()).toBe('2')
    expect(w.findAll('[data-testid="execgov-run-row"]').length).toBe(4)
    expect(w.text()).toContain('run-live')
    expect(w.text()).toContain('kbcli.query')
    w.unmount()
  })

  it('shows last-updated duration columns and the seven-day dashboard', async () => {
    const w = mountPage()
    await flushPromises()
    const text = w.text()
    expect(text).toContain('最后更新时间')
    expect(text).toContain('耗时')
    expect(text).toContain('1 分钟')
    expect(w.find('[data-testid="execgov-dashboard"]').exists()).toBe(true)
    expect(w.findAll('[data-testid="execgov-outcome-bar"]').length).toBeGreaterThan(0)
    expect(w.findAll('[data-testid="execgov-duration-point"]').length).toBeGreaterThan(0)
    w.unmount()
  })

  it('labels projectless system runs instead of showing a bare dash', async () => {
    const w = mountPage()
    await flushPromises()
    expect(w.text()).toContain('系统级')
    w.unmount()
  })

  it('filters by status, kind, and project', async () => {
    const w = mountPage()
    await flushPromises()
    await w.get('[data-testid="execgov-filter-status"]').setValue('failed')
    expect(w.findAll('[data-testid="execgov-run-row"]').length).toBe(1)
    expect(w.text()).toContain('run-failed')

    await w.get('[data-testid="execgov-filter-status"]').setValue('')
    await w.get('[data-testid="execgov-filter-kind"]').setValue('kbcli.query')
    expect(w.findAll('[data-testid="execgov-run-row"]').length).toBe(1)
    expect(w.text()).toContain('run-stale')

    await w.get('[data-testid="execgov-filter-kind"]').setValue('')
    await w.get('[data-testid="execgov-filter-project"]').setValue('43')
    expect(w.findAll('[data-testid="execgov-run-row"]').length).toBe(1)
    expect(w.text()).toContain('run-stale')
    w.unmount()
  })

  it('marks stale running rows', async () => {
    const w = mountPage()
    await flushPromises()
    expect(w.text()).toContain('疑似失联')
    w.unmount()
  })

  it('keeps stop disabled without execgov:stop and posts when allowed', async () => {
    const viewer = mountPage({ grantedActions: ['execgov:read'] })
    await flushPromises()
    const disabled = viewer.get('[data-testid="execgov-stop-run-live"]')
    expect(disabled.attributes('disabled')).toBeDefined()
    await disabled.trigger('click')
    expect(apiPost).not.toHaveBeenCalled()
    viewer.unmount()

    const operator = mountPage({ grantedActions: ['execgov:read', 'execgov:stop'] })
    await flushPromises()
    await operator.get('[data-testid="execgov-stop-run-live"]').trigger('click')
    await flushPromises()
    expect(apiPost).toHaveBeenCalledWith('/execgov/runs/run-live/stop')
    operator.unmount()
  })

  it('loads the event stream for a selected run', async () => {
    const w = mountPage()
    await flushPromises()
    await w.get('[data-testid="execgov-events-run-live"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-testid="execgov-events-panel"]').exists()).toBe(true)
    expect(w.findAll('[data-testid="execgov-event-row"]').length).toBe(1)
    expect(w.text()).toContain('started')
    w.unmount()
  })

  it('hides grants for viewers and submits grant/revoke for delegates', async () => {
    const viewer = mountPage({ grantedActions: ['execgov:read'] })
    await flushPromises()
    expect(viewer.find('[data-testid="execgov-grants"]').exists()).toBe(false)
    viewer.unmount()

    const admin = mountPage({ grantedActions: ['execgov:read', 'execgov:grant'] })
    await flushPromises()
    expect(admin.find('[data-testid="execgov-grants"]').exists()).toBe(true)
    expect(admin.findAll('[data-testid="execgov-grant-row"]').length).toBe(1)

    await admin.get('[data-testid="execgov-grant-scope"]').setValue('project')
    await admin.get('[data-testid="execgov-grant-project"]').setValue('42')
    await admin.get('[data-testid="execgov-grant-type"]').setValue('user')
    await admin.get('[data-testid="execgov-grant-user"]').setValue('7')
    await admin.get('[data-testid="execgov-grant-action"]').setValue('execgov:stop')
    await admin.get('form').trigger('submit')
    await flushPromises()
    expect(apiPut).toHaveBeenCalledWith('/execgov/grants', expect.objectContaining({
      scope: 'project',
      project_id: 42,
      principal_type: 'user',
      user_id: 7,
      action: 'execgov:stop',
      allowed: true,
    }))

    await admin.findAll('[data-testid="execgov-grant-row"] button')[0].trigger('click')
    await flushPromises()
    expect(apiPut).toHaveBeenLastCalledWith('/execgov/grants', expect.objectContaining({ allowed: false }))
    admin.unmount()
  })

  it('shows AI perception runs as governed executions with dispatch context', async () => {
    const perceptionRun = run('run-perceive', {
      kind: 'perception.run',
      ref_id: '91',
      status: 'success',
      metadata_json: JSON.stringify({
        repo_id: 7, repo_name: 'order-service', kinds: 'enum,database,redis_key',
        drafts: 3, batch_id: 2, model_calls: 4, tool_calls: 6,
      }),
    })
    const w = mountPage({ runs: [perceptionRun] })
    await flushPromises()
    expect(w.get('[data-testid="execgov-filter-kind"]').text()).toContain('perception.run')
    expect(w.text()).toContain('perception.run')
    const detail = w.get('[data-testid="execgov-run-detail"]').text()
    expect(detail).toContain('order-service')
    expect(detail).toContain('enum,database,redis_key')
    expect(detail).toContain('3 草稿')
    expect(detail).toContain('批次 #2')
    w.unmount()
  })

  it('shows a load error when the run list fails', async () => {
    const w = mountPage({ runsError: 'overview unavailable' })
    await flushPromises()
    expect(w.find('[data-testid="execgov-overview-error"]').exists()).toBe(true)
    expect(w.text()).toContain('overview unavailable')
    w.unmount()
  })
})

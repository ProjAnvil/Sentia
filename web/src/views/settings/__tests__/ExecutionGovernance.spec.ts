// @vitest-environment jsdom
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.message || 'api error'),
}))
vi.mock('../../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))

import { api } from '../../../api/http'
import { toast } from '../../../ui/feedback'
import router from '../../../router'
import ExecutionGovernance from '../ExecutionGovernance.vue'
import { useAuth } from '../../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>

const KINDS = [
  'agent.run', 'perception.run', 'scv.subprocess', 'scv.embed', 'kbcli.query',
  'kbcli.index', 'kbcli.rebuild', 'tool.command', 'tool.test',
]

const policy = (wall: number, idle: number, grace: number) => ({
  wall_clock_seconds: wall,
  idle_timeout_seconds: idle,
  grace_period_seconds: grace,
})

const payload = {
  config: {
    version: 1,
    policies: {
      'agent.run': policy(14400, 900, 30),
    },
  },
  defaults: {
    version: 1,
    policies: Object.fromEntries(KINDS.map((kind) => [kind, policy(600, 60, 5)])),
  },
}

function mountPage(admin = true) {
  apiGet.mockImplementation((url: string) => {
    if (url === '/execgov/policies') return Promise.resolve({ data: JSON.parse(JSON.stringify(payload)) })
    return Promise.resolve({ data: [] })
  })
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = admin ? { is_admin: true } : { is_admin: false }
  return mount(ExecutionGovernance, { global: { plugins: [i18n, pinia] } })
}

beforeEach(() => {
  vi.clearAllMocks()
  apiPut.mockResolvedValue({ data: { ok: true } })
})

describe('execution governance settings', () => {
  it('is registered under /settings/execgov', () => {
    expect(router.getRoutes().some((r) => r.path === '/settings/execgov')).toBe(true)
  })

  it('renders editable fields with defaults for all nine execution kinds', async () => {
    const w = mountPage()
    await flushPromises()
    for (const kind of KINDS) expect(w.text()).toContain(kind)
    const inputs = w.findAll('input[type="number"]')
    expect(inputs.length).toBe(KINDS.length * 3)
    expect(w.text()).toContain('600 / 60 / 5')
    w.unmount()
  })

  it('sends the full config when saving a changed value', async () => {
    const w = mountPage()
    await flushPromises()
    await w.get('input[data-kind="agent.run"][data-field="wall_clock_seconds"]').setValue(7200)
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(apiPut).toHaveBeenCalledTimes(1)
    const sent = apiPut.mock.calls[0][1]
    expect(sent.version).toBe(1)
    expect(Object.keys(sent.policies).sort()).toEqual([...KINDS].sort())
    expect(sent.policies['agent.run'].wall_clock_seconds).toBe(7200)
    expect(sent.policies['tool.test']).toEqual(policy(600, 60, 5))
    expect(toast).toHaveBeenCalledWith('执行治理设置已保存', 'success')
    w.unmount()
  })

  it('hides save for users without write permission', async () => {
    const w = mountPage(false)
    await flushPromises()
    expect(w.find('button[type="submit"]').exists()).toBe(false)
    w.unmount()
  })
})

// @vitest-environment jsdom
// Dashboard.spec.ts — supervision inbox: the dashboard renders the human decision queues
// it receives from /supervision/pending and links each row to its decision surface.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'
import { api } from '../../api/http'
import Dashboard from '../Dashboard.vue'

const push = vi.fn()
vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))
vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn() },
  errMsg: vi.fn((e: any) => e?.message || 'error'),
}))
vi.mock('../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const routerLinkStub = { props: ['to'], template: '<a><slot /></a>' }
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>

const emptyInbox = { gates: [], reviews: [], designs: [], defect_drafts: [], counts: { total: 0 } }

function mockGet(inbox: any) {
  apiGet.mockImplementation(async (url: string) => {
    if (url === '/stats/dashboard') return { data: { features_by_state: {}, process: {} } }
    if (url === '/onboarding') return { data: { done: true, steps: [] } }
    if (url === '/supervision/pending') return { data: inbox }
    if (url === '/chat/notifications') return { data: [] }
    return { data: [] }
  })
}

async function render() {
  const pinia = createPinia()
  setActivePinia(pinia)
  const w = mount(Dashboard, {
    global: { plugins: [i18n, pinia], stubs: { 'router-link': routerLinkStub } },
  })
  await flushPromises()
  await flushPromises()
  return w
}

beforeEach(() => {
  vi.clearAllMocks()
  mockGet(emptyInbox)
})

describe('Dashboard supervision inbox', () => {
  it('renders pending AI outputs and links each to its decision surface', async () => {
    mockGet({
      gates: [],
      reviews: [{ pipeline_id: 5, pipeline_key: 'PL0005', feature_title: '结算重构', waiting_seconds: 60, project_key: 'P0001', feature_key: 'F0001' }],
      designs: [{ registry_design_id: 'DS0007', kind: 'db', title: 'orders', version: 2, status: 'draft' }],
      defect_drafts: [{ id: 9, title: '并发写竞争', feature_title: '结算重构', waiting_seconds: 30 }],
      counts: { total: 3 },
    })
    const w = await render()
    expect(apiGet).toHaveBeenCalledWith('/supervision/pending', { _silent: true })
    const card = w.find('[data-testid="supervision-card"]')
    expect(card.exists()).toBe(true)
    expect(card.text()).toContain('待确认的产出（3）')
    expect(card.text()).toContain('结算重构')
    expect(card.text()).toContain('orders')
    expect(card.text()).toContain('并发写竞争')

    const buttons = card.findAll('button.btn-primary')
    await buttons[0].trigger('click')
    expect(push).toHaveBeenLastCalledWith('/projects/P0001/pipelines/PL0005')
    await buttons[1].trigger('click')
    expect(push).toHaveBeenLastCalledWith('/design/db/DS0007')
    await buttons[2].trigger('click')
    expect(push).toHaveBeenLastCalledWith('/defects/drafts')
  })

  it('hides the supervision card when nothing waits for a human', async () => {
    const w = await render()
    expect(w.find('[data-testid="supervision-card"]').exists()).toBe(false)
  })
})

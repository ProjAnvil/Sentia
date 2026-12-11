// @vitest-environment jsdom
// DefectDrafts.spec.ts — the human gate page: load drafts, resolve evidence
// deep links, and confirm/reject through the REST endpoints.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'
import { api } from '../../api/http'
import { resolveCodeJump } from '../../ui/codeJump'
import { confirmDialog } from '../../ui/feedback'
import { useAuth } from '../../stores/auth'
import DefectDrafts from '../DefectDrafts.vue'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn() },
  errMsg: vi.fn((e: any) => e?.message || 'error'),
}))
vi.mock('../../ui/codeJump', () => ({ resolveCodeJump: vi.fn() }))
vi.mock('../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const routerLinkStub = { props: ['to'], template: '<a><slot /></a>' }

const draftRow = {
  id: 3, review_run_id: 9, pipeline_id: 12, repo_id: 7, feature_id: 4,
  base_sha: 'aaa', head_sha: 'bbb', title: '并发写竞争', severity: 'blocker',
  description: '两个 goroutine 同时写同一份 map。',
  evidence: JSON.stringify([
    { file_line: 'internal/agent/woca.go:125', rule_id: 'llm:race', snippet: 'missing lock' },
  ]),
  status: 'draft', confirmed_by: '', defect_id: 0, created_at: '', updated_at: '',
}

const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPost = api.post as unknown as ReturnType<typeof vi.fn>
const jumpMock = resolveCodeJump as unknown as ReturnType<typeof vi.fn>
const confirmMock = confirmDialog as unknown as ReturnType<typeof vi.fn>

async function render() {
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { is_admin: true }
  const w = mount(DefectDrafts, {
    global: { plugins: [i18n, pinia], stubs: { 'router-link': routerLinkStub } },
  })
  await flushPromises()
  await flushPromises()
  return w
}

beforeEach(() => {
  vi.clearAllMocks()
  apiGet.mockResolvedValue({ data: [draftRow] })
  apiPost.mockResolvedValue({ data: { ok: true, defect_key: 'DF0007' } })
  jumpMock.mockResolvedValue('/materials/repos/RP0001?tab=code&path=internal%2Fagent%2Fwoca.go&line=125')
  confirmMock.mockResolvedValue(true)
})

describe('DefectDrafts page', () => {
  it('lists drafts and turns evidence into new-tab deep links', async () => {
    const w = await render()
    expect(apiGet).toHaveBeenCalledWith('/defect-drafts', expect.objectContaining({ params: {} }))
    expect(jumpMock).toHaveBeenCalledWith(7, 'internal/agent/woca.go:125')
    const link = w.find('[data-testid="evidence-link"]')
    expect(link.attributes('href')).toContain('/materials/repos/RP0001?tab=code')
    expect(link.attributes('target')).toBe('_blank')
    expect(w.text()).toContain('并发写竞争')
  })

  it('confirm creates a formal defect and reloads', async () => {
    const w = await render()
    const buttons = w.findAll('button')
    await buttons[buttons.length - 1].trigger('click') // confirm
    await flushPromises()
    expect(apiPost).toHaveBeenCalledWith('/defect-drafts/3/confirm', {})
    expect(apiGet).toHaveBeenCalledTimes(2)
  })

  it('reject asks for confirmation before calling the endpoint', async () => {
    const w = await render()
    const buttons = w.findAll('button')
    await buttons[buttons.length - 2].trigger('click') // reject
    await flushPromises()
    expect(confirmMock).toHaveBeenCalled()
    expect(apiPost).toHaveBeenCalledWith('/defect-drafts/3/reject', {})
  })

  it('does not call reject when the confirmation is declined', async () => {
    confirmMock.mockResolvedValue(false)
    const w = await render()
    const buttons = w.findAll('button')
    await buttons[buttons.length - 2].trigger('click')
    await flushPromises()
    expect(apiPost).not.toHaveBeenCalled()
  })

  it('renders the empty state without drafts', async () => {
    apiGet.mockResolvedValue({ data: [] })
    const w = await render()
    expect(w.text()).toContain('还没有审查草稿')
    expect(w.findAll('[data-testid="defect-draft-card"]')).toHaveLength(0)
  })
})

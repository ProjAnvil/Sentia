// @vitest-environment jsdom
// AgentAutoReviewCard: instant-apply org-wide switch on Settings → General.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.message || 'api error'),
}))
vi.mock('../../../ui/feedback', () => ({ toast: vi.fn() }))

import { api } from '../../../api/http'
import { toast } from '../../../ui/feedback'
import AgentAutoReviewCard from '../AgentAutoReviewCard.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>

function mountCard(view: Record<string, unknown>) {
  apiGet.mockResolvedValue({ data: view })
  apiPut.mockResolvedValue({ data: { ok: true, enabled: true } })
  return mount(AgentAutoReviewCard, { global: { plugins: [i18n] } })
}

const toggle = (w: ReturnType<typeof mountCard>) => w.find('[data-testid="agent-auto-review-toggle"]')

beforeEach(() => vi.clearAllMocks())

describe('AgentAutoReviewCard', () => {
  it('loads the switch and applies a toggle immediately', async () => {
    const w = mountCard({ enabled: false, default: false, can_edit: true })
    await flushPromises()
    expect(apiGet).toHaveBeenCalledWith('/agent/auto-review')
    expect((toggle(w).element as HTMLInputElement).checked).toBe(false)
    expect(w.text()).toContain('已关闭')

    await toggle(w).setValue(true)
    await flushPromises()
    expect(apiPut).toHaveBeenCalledWith('/agent/auto-review', { enabled: true })
    expect(toast).toHaveBeenCalledWith('已保存', 'success')
    expect(w.text()).toContain('已开启')
    w.unmount()
  })

  it('rolls the toggle back when the PUT fails', async () => {
    const w = mountCard({ enabled: false, can_edit: true })
    await flushPromises()
    apiPut.mockRejectedValue(new Error('boom'))
    await toggle(w).setValue(true)
    await flushPromises()
    expect((toggle(w).element as HTMLInputElement).checked).toBe(false)
    expect(toast).toHaveBeenCalledWith('boom', 'error')
    w.unmount()
  })

  it('is read-only when the server denies editing', async () => {
    const w = mountCard({ enabled: true, can_edit: false })
    await flushPromises()
    expect((toggle(w).element as HTMLInputElement).disabled).toBe(true)
    expect(w.find('[data-testid="agent-auto-review-readonly"]').exists()).toBe(true)
    await toggle(w).trigger('change')
    expect(apiPut).not.toHaveBeenCalled()
    w.unmount()
  })

  it('surfaces a load failure', async () => {
    apiGet.mockRejectedValue(new Error('boom'))
    const w = mount(AgentAutoReviewCard, { global: { plugins: [i18n] } })
    await flushPromises()
    expect(w.find('[data-testid="agent-auto-review-load-error"]').text()).toContain('boom')
    w.unmount()
  })
})

// @vitest-environment jsdom
// CredentialCell.spec.ts: members-table credential cell (UI spec §4.4) — badge
// per state, lazy plaintext view via the audited endpoint, 30s auto re-mask.
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn() },
  errMsg: vi.fn(() => 'api error text'),
}))
vi.mock('../feedback', () => ({ toast: vi.fn() }))

import CredentialCell from '../CredentialCell.vue'
import { api } from '../../api/http'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

beforeEach(() => {
  vi.clearAllMocks()
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('CredentialCell', () => {
  it('renders the ready badge for normal state with no view affordance', () => {
    const w = mount(CredentialCell, {
      props: { userId: 5, state: 'normal' },
      global: { plugins: [i18n] },
    })
    expect(w.find('[data-testid="org-credential-status-5"]').text()).toBe('已就绪')
    expect(w.find('[data-testid="org-credential-view-5"]').exists()).toBe(false)
  })

  it('fetches and reveals the plaintext on view for init state', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValueOnce({ data: { password: 'harbor-mango-quiet-linen' } })
    const w = mount(CredentialCell, {
      props: { userId: 7, state: 'init' },
      global: { plugins: [i18n] },
    })
    expect(w.find('[data-testid="org-credential-status-7"]').text()).toBe('待首次设置')
    await w.find('[data-testid="org-credential-view-7"]').trigger('click')
    await flushPromises()
    expect(api.get).toHaveBeenCalledWith('/users/7/initial-password')
    expect(w.find('[data-testid="org-credential-password-7"]').text()).toBe('harbor-mango-quiet-linen')
    expect(w.find('[data-testid="org-credential-copy-7"]').exists()).toBe(true)
  })

  it('re-masks the plaintext after 30 seconds', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValueOnce({ data: { password: 'a-b-c-d-e' } })
    const w = mount(CredentialCell, {
      props: { userId: 8, state: 'init' },
      global: { plugins: [i18n] },
    })
    await w.find('[data-testid="org-credential-view-8"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-testid="org-credential-password-8"]').exists()).toBe(true)

    vi.advanceTimersByTime(30_000)
    await vi.dynamicImportSettled?.()
    await w.vm.$nextTick()
    expect(w.find('[data-testid="org-credential-password-8"]').exists()).toBe(false)
    expect(w.find('[data-testid="org-credential-view-8"]').exists()).toBe(true)
  })
})

// @vitest-environment jsdom
// IndexMaintenance.spec.ts: Settings → System → Self Maintenance → Index Maintenance
// (design-auto-perception D9) — renders legend + hot-key hint + numeric input with a label[for]
// accessible name; the stored repo.senseIntervalMinutes value maps on load (unset
// renders 0); the save button PUTs the key with a normalized non-negative integer
// (empty/invalid collapses to "0" = disabled, the same guard the server-side parser
// owns) and toasts the saved copy; failures toast errMsg. The api/http module is
// mocked at the axios boundary (General.embedding.spec.ts pattern).
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', async () => {
  const { createI18n: create } = await import('vue-i18n')
  const dict = (await import('../../../i18n/zh-CN')).default
  const i18n = create({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': dict } })
  return {
    api: { get: vi.fn(), put: vi.fn() },
    errMsg: (e: any) => {
      const code = e?.response?.data?.code || e?.code
      if (code) {
        const s = i18n.global.t(`err.${code}`)
        if (s !== `err.${code}`) return s
      }
      return e?.response?.data?.error || e?.message || 'api error'
    },
  }
})

import IndexMaintenance from '../IndexMaintenance.vue'
import { api } from '../../../api/http'
import { toasts } from '../../../ui/feedback'

const i18n = createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': zh } })

function mountGeneral() {
  return mount(IndexMaintenance, { global: { plugins: [i18n] } })
}

beforeEach(() => {
  vi.clearAllMocks()
  toasts.splice(0, toasts.length)
  // Minimal GET /settings rows: the sense key unset (older payloads may lack it too).
  ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: [] })
  ;(api.put as ReturnType<typeof vi.fn>).mockResolvedValue({ data: {} })
  localStorage.clear()
})

describe('IndexMaintenance.vue card', () => {
  it('renders legend, hint, numeric input with label[for] name and 0 default when unset', async () => {
    const w = mountGeneral()
    await flushPromises()

    expect(w.text()).toContain(zh.settings.indexMaintenance.legend)
    expect(w.text()).toContain(zh.settings.indexMaintenance.hint)
    expect(w.text()).toContain(zh.settings.indexMaintenance.hotHint)

    const label = w.find('label[for="sense-interval"]')
    expect(label.text()).toBe(zh.setting.repo.senseIntervalMinutes)
    const input = w.find('input[data-testid="sense-interval"]')
    expect(input.exists()).toBe(true)
    expect(input.attributes('type')).toBe('number')
    expect(input.attributes('min')).toBe('0')
    expect((input.element as HTMLInputElement).value).toBe('0')
  })

  it('stored value maps on load: "5" fills the input', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({
      data: [{ key: 'repo.senseIntervalMinutes', value: '5' }],
    })
    const w = mountGeneral()
    await flushPromises()
    expect((w.find('input[data-testid="sense-interval"]').element as HTMLInputElement).value).toBe('5')
  })

  it('save PUTs the key with the trimmed integer and toasts the saved copy', async () => {
    const w = mountGeneral()
    await flushPromises()

    await w.find('input[data-testid="sense-interval"]').setValue('15')
    await w.find('[data-testid="sense-save"]').trigger('click')
    await flushPromises()

    expect(api.put).toHaveBeenCalledWith('/settings', { key: 'repo.senseIntervalMinutes', value: '15' })
    expect(toasts.some((x) => x.type === 'success' && x.msg === zh.settings.indexMaintenance.savedToast)).toBe(true)
  })

  it('empty or invalid input collapses to "0" (disabled) on save', async () => {
    const w = mountGeneral()
    await flushPromises()

    await w.find('input[data-testid="sense-interval"]').setValue('')
    await w.find('[data-testid="sense-save"]').trigger('click')
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith('/settings', { key: 'repo.senseIntervalMinutes', value: '0' })

    await w.find('input[data-testid="sense-interval"]').setValue('abc')
    await w.find('[data-testid="sense-save"]').trigger('click')
    await flushPromises()
    expect(api.put).toHaveBeenLastCalledWith('/settings', { key: 'repo.senseIntervalMinutes', value: '0' })
    // The write-back keeps the input consistent with the stored row.
    expect((w.find('input[data-testid="sense-interval"]').element as HTMLInputElement).value).toBe('0')
  })

  it('save failure toasts the error and the button recovers', async () => {
    const w = mountGeneral()
    await flushPromises()

    ;(api.put as ReturnType<typeof vi.fn>).mockRejectedValueOnce({
      response: { status: 400, data: { error: 'unknown setting key' } },
    })
    await w.find('[data-testid="sense-save"]').trigger('click')
    await flushPromises()

    expect(api.put).toHaveBeenCalledTimes(1)
    expect(toasts.some((x) => x.type === 'error' && x.msg === 'unknown setting key')).toBe(true)
    expect(w.find('[data-testid="sense-save"]').attributes('disabled')).toBeUndefined()
  })
})

// @vitest-environment jsdom
// General.embedding.spec.ts: Settings → General Embedding card (rembed spec §8 + merge rulings
// M2/M3) — the second card renders legend + always-on restart hint + provider select (two
// options, label[for] accessible names) + model placeholder; the rembed network alert is
// conditional on the select value; the explicit save button issues the two per-key PUTs in
// order (provider then model) and toasts the saved copy; while saving the button is
// disabled + aria-busy with a spinner (double-click guard); failures toast errMsg with the
// EMBED_PROVIDER_INVALID copy resolved through the err.* dictionary; a whitespace-only model
// still saves both keys with the empty string (= back to default). The api/http module is
// mocked at the axios boundary (T7 pattern) but errMsg mirrors the real errText data-code
// channel so the code → err.* resolution is genuinely exercised.
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', async () => {
  const { createI18n: create } = await import('vue-i18n')
  const dict = (await import('../../../i18n/zh-CN')).default
  // Same shape as the real errText: err.<CODE> dictionary hit wins, else backend error, else message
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

import General from '../General.vue'
import { api } from '../../../api/http'
import { toasts } from '../../../ui/feedback'

const i18n = createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': zh } })

// GET /api/settings rows (Integrations.vue load shape): embed keys listed with plain values,
// provider unset → empty string, model unset → empty string
const SETTINGS_ROWS = [
  { key: 'llm.embed_provider', value: '' },
  { key: 'llm.embed_model', value: '' },
]

function mountGeneral() {
  return mount(General, { global: { plugins: [i18n] } })
}

beforeEach(() => {
  vi.clearAllMocks()
  toasts.splice(0, toasts.length)
  ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({ data: SETTINGS_ROWS })
  ;(api.put as ReturnType<typeof vi.fn>).mockResolvedValue({ data: {} })
  localStorage.clear()
})

describe('General.vue Embedding card', () => {
  it('renders legend, always-on restart hint, two provider options with label[for] names, model placeholder; unset provider defaults to local', async () => {
    const w = mountGeneral()
    await flushPromises()
    expect(api.get).toHaveBeenCalledWith('/settings')

    const legend = w.find('fieldset .fieldset-legend')
    expect(legend.exists()).toBe(true)
    expect(w.text()).toContain(zh.settings.general.embeddingLegend)
    expect(w.text()).toContain(zh.settings.general.embeddingHint)

    // M3: restart hint is a permanent fixture below the fields, not a post-save badge
    const restart = w.find('[data-testid="embedding-restart-hint"]')
    expect(restart.exists()).toBe(true)
    expect(restart.text()).toBe(zh.settings.general.embeddingRestartHint)

    // Provider select: label[for] accessible name + exactly two options + local default when unset
    const providerLabel = w.find('label[for="embed-provider"]')
    expect(providerLabel.text()).toBe(zh.setting.llm.embed_provider)
    const select = w.find('select[data-testid="embed-provider"]')
    expect((select.element as HTMLSelectElement).value).toBe('local')
    const options = w.findAll('select[data-testid="embed-provider"] option')
    expect(options).toHaveLength(2)
    expect(options[0].attributes('value')).toBe('local')
    expect(options[0].text()).toBe(zh.settings.general.providerLocal)
    expect(options[1].attributes('value')).toBe('rembed')
    expect(options[1].text()).toBe(zh.settings.general.providerRembed)

    // Model input: label[for] accessible name + placeholder, empty value stays empty (no write-back)
    const modelLabel = w.find('label[for="embed-model"]')
    expect(modelLabel.text()).toBe(zh.setting.llm.embed_model)
    const model = w.find('input[data-testid="embed-model"]')
    expect(model.attributes('placeholder')).toBe(zh.settings.general.modelPlaceholder)
    expect((model.element as HTMLInputElement).value).toBe('')
  })

  it('rembed selection shows the network alert; switching back to local hides it', async () => {
    const w = mountGeneral()
    await flushPromises()

    expect(w.find('[data-testid="rembed-net-hint"]').exists()).toBe(false)
    await w.find('select[data-testid="embed-provider"]').setValue('rembed')
    const alert = w.find('[data-testid="rembed-net-hint"]')
    expect(alert.exists()).toBe(true)
    expect(alert.classes()).toContain('alert-info')
    expect(alert.text()).toContain(zh.settings.general.embeddingRembedNetHint)

    await w.find('select[data-testid="embed-provider"]').setValue('local')
    expect(w.find('[data-testid="rembed-net-hint"]').exists()).toBe(false)
  })

  it('stored values map on load: rembed provider preselects the alert and the model fills the input', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockResolvedValue({
      data: [
        { key: 'llm.embed_provider', value: 'rembed' },
        { key: 'llm.embed_model', value: 'Qwen/Qwen3-Embedding-0.6B' },
      ],
    })
    const w = mountGeneral()
    await flushPromises()

    expect((w.find('select[data-testid="embed-provider"]').element as HTMLSelectElement).value).toBe('rembed')
    expect(w.find('[data-testid="rembed-net-hint"]').exists()).toBe(true)
    expect((w.find('input[data-testid="embed-model"]').element as HTMLInputElement).value).toBe('Qwen/Qwen3-Embedding-0.6B')
  })

  it('save issues the two per-key PUTs in order (provider then model) and toasts the saved copy', async () => {
    const w = mountGeneral()
    await flushPromises()

    await w.find('select[data-testid="embed-provider"]').setValue('rembed')
    await w.find('input[data-testid="embed-model"]').setValue('BAAI/bge-m3')
    await w.find('[data-testid="embedding-save"]').trigger('click')
    await flushPromises()

    expect(api.put).toHaveBeenCalledTimes(2)
    expect(api.put).toHaveBeenNthCalledWith(1, '/settings', { key: 'llm.embed_provider', value: 'rembed' })
    expect(api.put).toHaveBeenNthCalledWith(2, '/settings', { key: 'llm.embed_model', value: 'BAAI/bge-m3' })
    expect(toasts.some((x) => x.type === 'success' && x.msg === zh.settings.general.embeddingSavedToast)).toBe(true)
  })

  it('while saving the button is disabled + aria-busy with a spinner and a second click fires no extra PUT', async () => {
    const w = mountGeneral()
    await flushPromises()

    let release!: () => void
    const gate = new Promise<void>((r) => { release = r })
    ;(api.put as ReturnType<typeof vi.fn>).mockImplementation(() => gate.then(() => ({ data: {} })))

    await w.find('[data-testid="embedding-save"]').trigger('click')
    await flushPromises()
    const btn = w.find('[data-testid="embedding-save"]')
    expect(btn.attributes('disabled')).toBeDefined()
    expect(btn.attributes('aria-busy')).toBe('true')
    expect(btn.find('.loading-spinner').exists()).toBe(true)
    expect(api.put).toHaveBeenCalledTimes(1)

    // Double-click while in flight: the guard keeps the pending save single-flight
    await btn.trigger('click')
    await flushPromises()
    expect(api.put).toHaveBeenCalledTimes(1)

    release()
    await flushPromises()
    expect(api.put).toHaveBeenCalledTimes(2)
    expect(w.find('[data-testid="embedding-save"]').attributes('disabled')).toBeUndefined()
    expect(w.find('[data-testid="embedding-save"]').attributes('aria-busy')).toBe('false')
  })

  it('failure toasts errMsg copy resolved from err.EMBED_PROVIDER_INVALID and never PUTs the model key', async () => {
    const w = mountGeneral()
    await flushPromises()

    ;(api.put as ReturnType<typeof vi.fn>).mockRejectedValueOnce({
      response: { status: 400, data: { error: 'invalid provider', code: 'EMBED_PROVIDER_INVALID' } },
    })
    await w.find('[data-testid="embedding-save"]').trigger('click')
    await flushPromises()

    expect(api.put).toHaveBeenCalledTimes(1)
    expect(toasts.some((x) => x.type === 'error' && x.msg === zh.err.EMBED_PROVIDER_INVALID)).toBe(true)
  })

  it('a whitespace-only model still saves both keys with the empty string (= back to default)', async () => {
    const w = mountGeneral()
    await flushPromises()

    await w.find('input[data-testid="embed-model"]').setValue('   ')
    await w.find('[data-testid="embedding-save"]').trigger('click')
    await flushPromises()

    expect(api.put).toHaveBeenCalledTimes(2)
    expect(api.put).toHaveBeenNthCalledWith(1, '/settings', { key: 'llm.embed_provider', value: 'local' })
    expect(api.put).toHaveBeenNthCalledWith(2, '/settings', { key: 'llm.embed_model', value: '' })
    expect(toasts.some((x) => x.type === 'success' && x.msg === zh.settings.general.embeddingSavedToast)).toBe(true)
  })

  it('language card keeps its instant-apply behavior after the root gained a second card', async () => {
    const w = mountGeneral()
    await flushPromises()

    await w.find('input[name="ui-locale"][value="en-US"]').trigger('change')
    expect(localStorage.getItem('sentia_lang')).toBe('en-US')
    expect(document.documentElement.lang).toBe('en')

    await w.find('input[name="ui-locale"][value="zh-CN"]').trigger('change')
    expect(localStorage.getItem('sentia_lang')).toBe('zh-CN')
    expect(document.documentElement.lang).toBe('zh-CN')
  })
})

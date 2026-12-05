// @vitest-environment jsdom
// Document parsing settings: per-format parser, image reading toggle and the
// provider-based vision model catalog. Updated RED for vision_provider_id.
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
import router from '../../../router'
import DocumentParsing from '../DocumentParsing.vue'
import { useAuth } from '../../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>

const providerModel = {
  id: 'p1', name: 'OpenAI / gpt-4o-mini', provider_name: 'OpenAI', model_name: 'gpt-4o-mini',
  vision: true, vision_detected: true, vision_override: false,
}
const textModel = {
  id: 'p2', name: 'Local / text-only', provider_name: 'Local', model_name: 'text-only',
  vision: false, vision_detected: false, vision_override: false,
}

const payload = {
  config: {
    version: 1,
    formats: {
      pdf: { engine: 'go-builtin', image_read: true, vision_provider_id: '' },
      docx: { engine: 'go-builtin', image_read: true, vision_provider_id: '' },
      xlsx: { engine: 'go-builtin', image_read: true, vision_provider_id: '' },
      pptx: { engine: 'go-builtin', image_read: true, vision_provider_id: '' },
      txt: { engine: 'go-builtin', image_read: false, vision_provider_id: '' },
      md: { engine: 'go-builtin', image_read: false, vision_provider_id: '' },
    },
    fallback: ['go-builtin'],
    vision_models: {},
  },
  models: [providerModel, textModel],
  engines: [
    { id: 'go-builtin', name: 'Built-in Go', formats: ['pdf', 'docx', 'xlsx', 'txt', 'md'] },
    { id: 'py-docling', name: 'Docling', formats: ['pdf', 'docx', 'pptx', 'xlsx'] },
  ],
}

function mountPage(admin = true) {
  apiGet.mockImplementation((url: string) => {
    if (url === '/parser-config') return Promise.resolve({ data: JSON.parse(JSON.stringify(payload)) })
    return Promise.resolve({ data: [] })
  })
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = admin ? { is_admin: true } : { is_admin: false }
  return mount(DocumentParsing, { global: { plugins: [i18n, pinia] } })
}

beforeEach(() => {
  vi.clearAllMocks()
  apiPut.mockResolvedValue({ data: { ok: true } })
})

describe('document parsing settings', () => {
  it('is registered under /settings/document-parsing', () => {
    expect(router.getRoutes().some((r) => r.path === '/settings/document-parsing')).toBe(true)
  })

  it('renders one row per format with parser and image reading controls', async () => {
    const w = mountPage()
    await flushPromises()
    for (const f of ['pdf', 'docx', 'xlsx', 'pptx', 'txt', 'md']) {
      expect(w.text()).toContain(f)
    }
    expect(w.findAll('input[type="checkbox"]').length).toBeGreaterThanOrEqual(6)
    w.unmount()
  })

  it('renders the builtin engine with localized label', async () => {
    const w = mountPage()
    await flushPromises()
    const options = w.findAll('option').map((o) => o.text())
    expect(options).toContain('内置引擎')
    expect(options).not.toContain('Built-in Go')
    w.unmount()
  })

  it('lists only vision-capable providers with combined labels', async () => {
    const w = mountPage()
    await flushPromises()
    const options = w.findAll('option').map((o) => o.text())
    expect(options).toContain('OpenAI / gpt-4o-mini')
    expect(options).not.toContain('Local / text-only')
    w.unmount()
  })

  it('persists image reading changes and vision overrides keyed by provider id', async () => {
    const w = mountPage()
    await flushPromises()
    await w.get('input[aria-label="pdf 的图片阅读"]').setValue(false)
    await w.get('input[aria-label="Local / text-only 的视觉能力"]').setValue(true)
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(apiPut).toHaveBeenCalledTimes(1)
    const sent = apiPut.mock.calls[0][1]
    expect(sent.formats.pdf.image_read).toBe(false)
    expect(sent.vision_models.p2).toBe(true)
    expect(sent.formats.pdf).not.toHaveProperty('vision_model')
    w.unmount()
  })

  it('saves the provider id as the selected vision model', async () => {
    const w = mountPage()
    await flushPromises()
    await w.get('select[aria-label="pdf 的视觉模型"]').setValue('p1')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(apiPut.mock.calls[0][1].formats.pdf.vision_provider_id).toBe('p1')
    w.unmount()
  })

  it('clears a selected vision provider when its capability is unchecked', async () => {
    const w = mountPage()
    await flushPromises()
    const select = w.get('select[aria-label="pdf 的视觉模型"]')
    await select.setValue('p1')
    await w.get('input[aria-label="OpenAI / gpt-4o-mini 的视觉能力"]').setValue(false)
    await flushPromises()
    expect((select.element as HTMLSelectElement).value).toBe('')
    w.unmount()
  })

  it('hides save for non-admin users', async () => {
    const w = mountPage(false)
    await flushPromises()
    expect(w.find('button[type="submit"]').exists()).toBe(false)
    w.unmount()
  })
})

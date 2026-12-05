// @vitest-environment jsdom
// Feature provider bindings: nine product functions, effective provider and
// source columns, bind and clear actions. Written RED before the component.
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

const mocks = vi.hoisted(() => ({ bind: vi.fn(), clear: vi.fn(), toast: vi.fn() }))
vi.mock('../../../api/llmProviders', () => ({
  bindLLMProvider: mocks.bind,
  clearLLMProviderBinding: mocks.clear,
  PROVIDER_FEATURES: ['requirement', 'spec', 'plan', 'testcase', 'release', 'chat', 'perception', 'kb', 'document_vision'],
}))
vi.mock('../../../ui/feedback', () => ({ toast: mocks.toast, confirmDialog: vi.fn() }))

import FeatureProviderBindings from '../FeatureProviderBindings.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const providers = [
  { id: 'p1', name: 'Primary', base_url: 'https://a.example/v1', key_set: true, model: 'gpt-4o', is_global: true },
  { id: 'p2', name: 'Backup', base_url: 'https://b.example/v1', key_set: false, model: 'claude-3', is_global: false },
]

function mountPage(bindings: Record<string, string> = { spec: 'p2' }, globalId = 'p1') {
  const pinia = createPinia()
  setActivePinia(pinia)
  return mount(FeatureProviderBindings, {
    props: { providers, globalId, bindings },
    global: { plugins: [i18n, pinia] },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  mocks.bind.mockResolvedValue(undefined)
  mocks.clear.mockResolvedValue(undefined)
})

describe('feature provider bindings', () => {
  it('renders nine feature rows with effective provider and source', async () => {
    const w = mountPage()
    await flushPromises()
    const rows = w.findAll('tbody tr')
    expect(rows.length).toBe(9)
    expect(w.text()).toContain('需求分析')
    expect(w.text()).toContain('Spec 生成')
    expect(w.text()).toContain('文档图片识别')
    const spec = rows.find((r) => r.text().includes('Spec 生成'))!
    expect(spec.text()).toContain('Backup')
    expect(spec.text()).toContain('独立绑定')
    const requirement = rows.find((r) => r.text().includes('需求分析'))!
    expect(requirement.text()).toContain('Primary')
    expect(requirement.text()).toContain('全局')
    w.unmount()
  })

  it('selecting a provider for a feature writes a binding', async () => {
    const w = mountPage()
    await flushPromises()
    const select = w.get('select[aria-label="需求分析的服务"]')
    await select.setValue('p2')
    await flushPromises()
    expect(mocks.bind).toHaveBeenCalledWith('requirement', 'p2')
    expect(w.emitted('changed')).toBeTruthy()
    w.unmount()
  })

  it('selecting inherit global clears the binding', async () => {
    const w = mountPage()
    await flushPromises()
    const select = w.get('select[aria-label="Spec 生成的服务"]')
    expect((select.element as HTMLSelectElement).value).toBe('p2')
    await select.setValue('')
    await flushPromises()
    expect(mocks.clear).toHaveBeenCalledWith('spec')
    expect(w.emitted('changed')).toBeTruthy()
    w.unmount()
  })

  it('shows a missing global provider state', async () => {
    const w = mountPage({}, '')
    await flushPromises()
    expect(w.text()).toContain('未配置全局服务')
    w.unmount()
  })
})

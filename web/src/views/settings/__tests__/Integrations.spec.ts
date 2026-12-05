// @vitest-environment jsdom
// Integrations page: provider registry replaces the old global/task LLM forms.
// Written RED before the page rewrite.
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { shallowMount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

const mocks = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn(), list: vi.fn() }))
vi.mock('../../../api/http', () => ({
  api: { get: mocks.get, put: mocks.put },
  errMsg: vi.fn((e: any) => e?.message || 'api error'),
}))
vi.mock('../../../api/llmProviders', () => ({ listLLMProviders: mocks.list }))
vi.mock('../../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))

import Integrations from '../Integrations.vue'
import ProviderManager from '../ProviderManager.vue'
import FeatureProviderBindings from '../FeatureProviderBindings.vue'
import { useAuth } from '../../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const listing = {
  providers: [{ id: 'p1', name: 'Primary', base_url: 'https://a.example/v1', key_set: true, model: 'gpt-4o', is_global: true }],
  global_id: 'p1',
  bindings: { spec: 'p1' },
}

function mountPage(admin = true) {
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = admin ? { is_admin: true } : { is_admin: false }
  return shallowMount(Integrations, { global: { plugins: [i18n, pinia] } })
}

beforeEach(() => {
  vi.clearAllMocks()
  mocks.list.mockResolvedValue(JSON.parse(JSON.stringify(listing)))
  mocks.get.mockResolvedValue({ data: [] })
  mocks.put.mockResolvedValue({ data: { ok: true } })
})

describe('integrations page', () => {
  it('mounts provider manager and feature bindings from the registry response', async () => {
    const w = mountPage()
    await flushPromises()
    expect(mocks.list).toHaveBeenCalledTimes(1)
    const manager = w.findComponent(ProviderManager)
    const bindings = w.findComponent(FeatureProviderBindings)
    expect(manager.exists()).toBe(true)
    expect(bindings.exists()).toBe(true)
    expect(bindings.props('providers')).toEqual(listing.providers)
    expect(bindings.props('globalId')).toBe('p1')
    expect(bindings.props('bindings')).toEqual({ spec: 'p1' })
    w.unmount()
  })

  it('removes the old global LLM and task-slot forms', async () => {
    const w = mountPage()
    await flushPromises()
    const text = w.text()
    expect(text).not.toContain('任务级 Agent 配置')
    expect(text).not.toContain('大模型设置')
    expect(w.find('input[placeholder="gpt-4o-mini"]').exists()).toBe(false)
    expect(w.find('[data-testid="agent-slot-spec"]').exists()).toBe(false)
    expect(text).toContain('CI 发布 Webhook')
    w.unmount()
  })

  it('reloads registry data when a child reports a change', async () => {
    const w = mountPage()
    await flushPromises()
    w.findComponent(ProviderManager).vm.$emit('changed')
    await flushPromises()
    expect(mocks.list).toHaveBeenCalledTimes(2)
    w.unmount()
  })

  it('hides provider configuration from non-admin users but keeps the webhook card', async () => {
    const w = mountPage(false)
    await flushPromises()
    expect(mocks.list).not.toHaveBeenCalled()
    expect(w.findComponent(ProviderManager).exists()).toBe(false)
    expect(w.findComponent(FeatureProviderBindings).exists()).toBe(false)
    expect(w.text()).toContain('仅管理员可配置模型服务与产品功能绑定。')
    expect(w.text()).toContain('CI 发布 Webhook')
    w.unmount()
  })

  it('keeps webhook saving through the settings API', async () => {
    const w = mountPage()
    await flushPromises()
    const input = w.find('input[aria-label="CI 发布 Webhook"]')
    await input.setValue('https://ci.example.com/hook')
    await w.find('[data-testid="webhook-save"]').trigger('click')
    await flushPromises()
    expect(mocks.put).toHaveBeenCalledWith('/settings', { key: 'ci.webhook', value: 'https://ci.example.com/hook' })
    w.unmount()
  })
})

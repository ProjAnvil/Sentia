// @vitest-environment jsdom
// Provider registry manager: list, create/edit with masked key, global switch,
// delete guard and connection test. Written RED before the component exists.
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

const mocks = vi.hoisted(() => ({
  list: vi.fn(), create: vi.fn(), update: vi.fn(), remove: vi.fn(),
  globalize: vi.fn(), test: vi.fn(), confirm: vi.fn(), toast: vi.fn(),
}))

vi.mock('../../../api/llmProviders', () => ({
  listLLMProviders: mocks.list,
  createLLMProvider: mocks.create,
  updateLLMProvider: mocks.update,
  deleteLLMProvider: mocks.remove,
  setGlobalLLMProvider: mocks.globalize,
  testLLMProvider: mocks.test,
  PROVIDER_FEATURES: ['requirement', 'spec', 'plan', 'testcase', 'release', 'chat', 'perception', 'kb', 'document_vision'],
}))
vi.mock('../../../ui/feedback', () => ({ toast: mocks.toast, confirmDialog: mocks.confirm }))

import ProviderManager from '../ProviderManager.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const p1 = { id: 'p1', name: 'Primary', base_url: 'https://a.example/v1', key_set: true, model: 'gpt-4o', is_global: true }
const p2 = { id: 'p2', name: 'Backup', base_url: 'https://b.example/v1', key_set: false, model: 'claude-3', is_global: false }
const listing = { providers: [p1, p2], global_id: 'p1', bindings: { spec: 'p2' } }

function mountPage() {
  const pinia = createPinia()
  setActivePinia(pinia)
  return mount(ProviderManager, { global: { plugins: [i18n, pinia] } })
}

beforeEach(() => {
  vi.clearAllMocks()
  mocks.list.mockResolvedValue(JSON.parse(JSON.stringify(listing)))
  mocks.create.mockResolvedValue(p1)
  mocks.update.mockResolvedValue(p1)
  mocks.remove.mockResolvedValue(undefined)
  mocks.globalize.mockResolvedValue(undefined)
  mocks.test.mockResolvedValue(undefined)
  mocks.confirm.mockResolvedValue(true)
})

describe('provider manager', () => {
  it('renders every provider with model, url, key flag and global badge, never a plaintext key', async () => {
    const w = mountPage()
    await flushPromises()
    const text = w.text()
    for (const value of ['Primary', 'Backup', 'https://a.example/v1', 'https://b.example/v1', 'gpt-4o', 'claude-3', '已配置', '未配置', '全局']) {
      expect(text, `rendered ${value}`).toContain(value)
    }
    expect(text).not.toContain('sk-')
    expect(w.find('input[type="password"]').exists()).toBe(false)
    w.unmount()
  })

  it('creates a provider from the masked form and reloads the list', async () => {
    const w = mountPage()
    await flushPromises()
    await w.get('[data-testid="provider-add"]').trigger('click')
    await w.get('input[aria-label="名称"]').setValue('Third')
    await w.get('input[aria-label="端点地址"]').setValue('https://c.example/v1')
    await w.get('input[type="password"]').setValue('sk-secret')
    await w.get('input[aria-label="模型"]').setValue('gpt-5')
    await w.get('[data-testid="provider-form"]').trigger('submit')
    await flushPromises()
    expect(mocks.create).toHaveBeenCalledWith({
      name: 'Third', base_url: 'https://c.example/v1', key: 'sk-secret', model: 'gpt-5',
    })
    expect(mocks.list).toHaveBeenCalledTimes(2)
    w.unmount()
  })

  it('edits a provider with an empty masked key input that keeps the stored key', async () => {
    const w = mountPage()
    await flushPromises()
    await w.get('[data-testid="provider-edit-p1"]').trigger('click')
    const keyInput = w.get('input[type="password"]')
    expect((keyInput.element as HTMLInputElement).value).toBe('')
    expect((w.get('input[aria-label="端点地址"]').element as HTMLInputElement).value).toBe('https://a.example/v1')
    await w.get('[data-testid="provider-form"]').trigger('submit')
    await flushPromises()
    expect(mocks.update).toHaveBeenCalledWith('p1', {
      name: 'Primary', base_url: 'https://a.example/v1', key: '', model: 'gpt-4o',
    })
    w.unmount()
  })

  it('switches the global provider through the selector without an empty option', async () => {
    const w = mountPage()
    await flushPromises()
    const select = w.get('select[aria-label="全局服务"]')
    expect(select.findAll('option').map((option) => option.attributes('value'))).toEqual(['p1', 'p2'])
    expect(select.text()).not.toContain('未设置全局服务')
    await select.setValue('p2')
    expect(mocks.globalize).toHaveBeenCalledWith('p2')
    w.unmount()
  })

  it('restores the global selector from the server when setting a provider fails', async () => {
    mocks.globalize.mockRejectedValueOnce(new Error('set global failed'))
    const w = mountPage()
    await flushPromises()
    const select = w.get('select[aria-label="全局服务"]')
    expect((select.element as HTMLSelectElement).value).toBe('p1')
    await select.setValue('p2')
    await flushPromises()
    expect(mocks.globalize).toHaveBeenCalledWith('p2')
    expect(mocks.list).toHaveBeenCalledTimes(2)
    expect((select.element as HTMLSelectElement).value).toBe('p1')
    w.unmount()
  })

  it('deletes a provider only after confirmation', async () => {
    mocks.confirm.mockResolvedValueOnce(false)
    const w = mountPage()
    await flushPromises()
    await w.get('[data-testid="provider-delete-p2"]').trigger('click')
    await flushPromises()
    expect(mocks.confirm).toHaveBeenCalled()
    expect(mocks.remove).not.toHaveBeenCalled()
    await w.get('[data-testid="provider-delete-p2"]').trigger('click')
    await flushPromises()
    expect(mocks.remove).toHaveBeenCalledWith('p2')
    w.unmount()
  })

  it('tests a stored provider without sending a key', async () => {
    const w = mountPage()
    await flushPromises()
    await w.get('[data-testid="provider-test-p2"]').trigger('click')
    await flushPromises()
    expect(mocks.test).toHaveBeenCalledWith({ provider_id: 'p2' })
    w.unmount()
  })

  it('shows an empty state when no provider is registered', async () => {
    mocks.list.mockResolvedValue({ providers: [], global_id: '', bindings: {} })
    const w = mountPage()
    await flushPromises()
    expect(w.text()).toContain('暂无模型服务')
    w.unmount()
  })
})

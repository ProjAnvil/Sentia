import { beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() }))
vi.mock('./http', () => ({ api: mocks }))

import {
  bindLLMProvider,
  clearLLMProviderBinding,
  createLLMProvider,
  deleteLLMProvider,
  listLLMProviders,
  PROVIDER_FEATURES,
  setGlobalLLMProvider,
  testLLMProvider,
  updateLLMProvider,
} from './llmProviders'

beforeEach(() => {
  vi.clearAllMocks()
  mocks.get.mockResolvedValue({ data: { providers: [], global_id: '', bindings: {} } })
  mocks.post.mockResolvedValue({ data: { ok: true } })
  mocks.put.mockResolvedValue({ data: { ok: true } })
  mocks.delete.mockResolvedValue({ data: { ok: true } })
})

describe('llm provider api client', () => {
  it('exposes the nine product functions in contract order', () => {
    expect(PROVIDER_FEATURES).toEqual([
      'requirement', 'spec', 'plan', 'testcase', 'release',
      'chat', 'perception', 'kb', 'document_vision',
    ])
  })

  it('lists providers with global id and bindings', async () => {
    const data = await listLLMProviders()
    expect(mocks.get.mock.calls[0]).toEqual(['/llm-providers'])
    expect(data).toEqual({ providers: [], global_id: '', bindings: {} })
  })

  it('creates a provider with all four fields including the key', async () => {
    const payload = { name: 'Primary', base_url: 'https://api.example.com/v1', key: 'sk-secret', model: 'gpt-4o' }
    await createLLMProvider(payload)
    expect(mocks.post.mock.calls[0]).toEqual(['/llm-providers', payload])
  })

  it('updates a provider by id with an optional key', async () => {
    const payload = { name: 'Primary', base_url: 'https://api.example.com/v1', key: '', model: 'gpt-4o' }
    await updateLLMProvider('p1', payload)
    expect(mocks.put.mock.calls[0]).toEqual(['/llm-providers/p1', payload])
  })

  it('deletes a provider by id', async () => {
    await deleteLLMProvider('p1')
    expect(mocks.delete.mock.calls[0]).toEqual(['/llm-providers/p1'])
  })

  it('sets the global provider by id', async () => {
    await setGlobalLLMProvider('p1')
    expect(mocks.put.mock.calls[0]).toEqual(['/llm-providers/p1/global'])
  })

  it('binds and clears a feature provider', async () => {
    await bindLLMProvider('spec', 'p1')
    expect(mocks.put.mock.calls[0]).toEqual(['/llm-providers/bindings/spec', { provider_id: 'p1' }])
    await clearLLMProviderBinding('spec')
    expect(mocks.delete.mock.calls[0]).toEqual(['/llm-providers/bindings/spec'])
  })

  it('tests an inline configuration or a stored provider', async () => {
    await testLLMProvider({ base_url: 'https://api.example.com/v1', key: 'sk-secret', model: 'gpt-4o' })
    expect(mocks.post.mock.calls[0]).toEqual([
      '/llm-providers/test',
      { base_url: 'https://api.example.com/v1', key: 'sk-secret', model: 'gpt-4o' },
    ])
    await testLLMProvider({ provider_id: 'p1' })
    expect(mocks.post.mock.calls[1]).toEqual(['/llm-providers/test', { provider_id: 'p1' }])
  })
})

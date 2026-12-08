// @vitest-environment jsdom
// KBRemoteModelsCard: the kbcli v0.7.0 remote model panel in
// Settings → Feature Settings → Knowledge Base → Models.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), put: vi.fn(), post: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.message || 'api error'),
}))
vi.mock('../../../ui/feedback', () => ({ toast: vi.fn() }))

import { api } from '../../../api/http'
import KBRemoteModelsCard from '../KBRemoteModelsCard.vue'
import { useAuth } from '../../../stores/auth'
import { currentProjectId } from '../../../stores/project'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>
const apiPost = api.post as unknown as ReturnType<typeof vi.fn>

const view = {
  embed: {
    enabled: false, base_url: '', model: '', dim: 1024, domain: 'v1', dialect: 'openai',
    query_prefix: '', document_prefix: '', max_tokens: 0, timeout_seconds: 30, api_key_set: false,
  },
  rerank: {
    enabled: false, base_url: '', model: '', dialect: 'cohere_v1', timeout_seconds: 15, api_key_set: false,
  },
  embed_dialects: ['openai', 'tei', 'infinity', 'ollama'],
  rerank_dialects: ['cohere_v1', 'cohere_v2', 'tei', 'infinity'],
}

function mountCard(admin = true) {
  apiGet.mockResolvedValue({ data: view })
  apiPut.mockImplementation((url: string, body: any) => {
    if (url === '/kb/remote/models') {
      return Promise.resolve({ data: {
        ...view,
        embed: { ...body.embed, api_key_set: true },
        rerank: { ...body.rerank, api_key_set: true },
      } })
    }
    return Promise.resolve({ data: { project_id: 1, keys: 3 } })
  })
  apiPost.mockImplementation((url: string, body: any) => Promise.resolve({ data: {
    ok: true, kind: body.kind, dim: body.kind === 'embed' ? 8 : 0,
    samples: body.kind === 'rerank' ? 2 : 1, latency_ms: 12,
  } }))
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { is_admin: admin }
  useAuth().grantedActions = admin ? ['kb:write'] : ['feature:read']
  currentProjectId.value = 1
  return mount(KBRemoteModelsCard, { global: { plugins: [i18n, pinia] } })
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('KB remote models card', () => {
  it('loads the secret-free view and renders both components', async () => {
    const w = mountCard()
    await flushPromises()
    expect(apiGet.mock.calls.some(([u]: any[]) => u === '/kb/remote/models')).toBe(true)
    expect(w.text()).toContain('远程 Embedding')
    expect(w.text()).toContain('远程 Rerank')
    expect(w.find('[data-testid="kb-remote-embed-dialect"]').exists()).toBe(true)
    expect(w.find('[data-testid="kb-remote-rerank-dialect"]').exists()).toBe(true)
    w.unmount()
  })

  it('saves the config with both keys and re-reads the view', async () => {
    const w = mountCard()
    await flushPromises()
    await w.find('[data-testid="kb-remote-embed-enabled"]').setValue(true)
    await w.find('[data-testid="kb-remote-embed-base-url"]').setValue('https://embed.example.com')
    await w.find('[data-testid="kb-remote-embed-model"]').setValue('remote-e5')
    await w.find('[data-testid="kb-remote-embed-dim"]').setValue(8)
    await w.find('[data-testid="kb-remote-embed-key"]').setValue('sk-embed')
    await w.find('[data-testid="kb-remote-rerank-enabled"]').setValue(true)
    await w.find('[data-testid="kb-remote-rerank-base-url"]').setValue('https://rerank.example.com')
    await w.find('[data-testid="kb-remote-rerank-model"]').setValue('bge-reranker')
    await w.find('[data-testid="kb-remote-rerank-key"]').setValue('sk-rerank')
    await w.find('[data-testid="kb-remote-save"]').trigger('click')
    await flushPromises()

    const call = apiPut.mock.calls.find(([u]: any[]) => u === '/kb/remote/models')
    expect(call, 'PUT /kb/remote/models was called').toBeTruthy()
    const body = (call as any)[1]
    expect(body.embed.enabled).toBe(true)
    expect(body.embed.model).toBe('remote-e5')
    expect(body.embed.dim).toBe(8)
    expect(body.rerank.enabled).toBe(true)
    expect(body.embed_api_key).toBe('sk-embed')
    expect(body.rerank_api_key).toBe('sk-rerank')
    expect(w.text()).not.toContain('sk-embed')
    w.unmount()
  })

  it('probes both components after the config is saved', async () => {
    const w = mountCard()
    await flushPromises()
    await w.find('[data-testid="kb-remote-embed-enabled"]').setValue(true)
    await w.find('[data-testid="kb-remote-embed-base-url"]').setValue('https://embed.example.com')
    await w.find('[data-testid="kb-remote-embed-model"]').setValue('remote-e5')
    await w.find('[data-testid="kb-remote-embed-key"]').setValue('sk-embed')
    await w.find('[data-testid="kb-remote-save"]').trigger('click')
    await flushPromises()

    await w.find('[data-testid="kb-remote-embed-probe"]').trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.some(([u, b]: any[]) => u === '/kb/remote/probe' && b.kind === 'embed')).toBe(true)
    expect(w.find('[data-testid="kb-remote-embed-probe-result"]').text()).toContain('维度 8')
    w.unmount()
  })

  it('applies the enabled components to the selected project', async () => {
    const w = mountCard()
    await flushPromises()
    await w.find('[data-testid="kb-remote-embed-enabled"]').setValue(true)
    await w.find('[data-testid="kb-remote-embed-model"]').setValue('remote-e5')
    await w.find('[data-testid="kb-remote-rerank-enabled"]').setValue(true)
    await w.find('[data-testid="kb-remote-rerank-model"]').setValue('bge-reranker')
    await w.find('[data-testid="kb-remote-apply"]').trigger('click')
    await flushPromises()

    const call = apiPut.mock.calls.find(([u]: any[]) => u === '/kb/config/overrides')
    expect(call, 'PUT /kb/config/overrides was called').toBeTruthy()
    const values = (call as any)[1].values
    expect(values.embedder).toBe('remote')
    expect(values.embed_model).toBe('remote-e5')
    expect(values.rerank_enabled).toBe('on')
    expect(values.rerank_type).toBe('cross_encoder')
    expect(values.rerank_model).toBe('bge-reranker')
    w.unmount()
  })

  it('hides the save affordance for a non-admin', async () => {
    const w = mountCard(false)
    await flushPromises()
    const save = w.find('[data-testid="kb-remote-save"]')
    expect(save.attributes('aria-disabled')).toBe('true')
    w.unmount()
  })
})

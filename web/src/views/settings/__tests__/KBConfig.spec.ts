// @vitest-environment jsdom
// S4.4 — catalog-driven KB settings page. The page renders the engine catalog
// returned by GET /api/kb/config/schema: group menu, three value columns and
// typed lock reasons. Assertions/messages are English; Chinese strings are UI copy.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.message || 'api error'),
}))
vi.mock('../../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))

import { api } from '../../../api/http'
import { toast } from '../../../ui/feedback'
import router from '../../../router'
import KBConfig from '../KBConfig.vue'
import { useAuth } from '../../../stores/auth'
import { currentProjectId, currentProjectKey } from '../../../stores/project'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>
const toastMock = toast as unknown as ReturnType<typeof vi.fn>

const setting = (key: string, group: string, over: Record<string, any> = {}) => ({
  key, group, kind: 'int', min: 1, max: 50, step: 1, options: [], index_affecting: false,
  default: '5', system_default: '5', project_override: '', effective: '5', locked_reason: '',
  ...over,
})

const schema = {
  project_id: 1,
  settings: [
    setting('top_k', 'retrieval', { system_default: '9', project_override: '11', effective: '11' }),
    setting('intent_mode', 'intent', {
      kind: 'enum', options: ['off', 'adaptive', 'deep_rag'], default: 'adaptive',
      effective: 'deep_rag', locked_reason: 'intent_deep_rag',
    }),
    setting('chunk_size', 'ingest', { index_affecting: true, default: '4000', system_default: '4000', effective: '4000' }),
    setting('profile', 'models', { kind: 'enum', options: ['balanced', 'quality'], system_default: 'balanced', effective: 'balanced' }),
    setting('embed_model', 'models', { kind: 'text', system_default: 'BAAI/bge-m3', effective: 'BAAI/bge-m3' }),
  ],
  locks: [
    { reason: 'intent_deep_rag', setting: 'intent_mode', managed_by: 'sentia' },
    { reason: 'session_memory', setting: '', managed_by: 'sentia' },
  ],
}

function mountPage(admin = false, payload = schema) {
  apiGet.mockImplementation((url: string) => {
    if (url === '/kb/config/schema') return Promise.resolve({ data: payload })
    if (url === '/kb/models') return Promise.resolve({ data: { state: 'idle', model: 'BAAI/bge-m3', bytes: 0 } })
    return Promise.resolve({ data: [] })
  })
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = admin ? { is_admin: true } : { is_admin: false }
  useAuth().grantedActions = admin ? ['kb:write'] : ['feature:read']
  return mount(KBConfig, { global: { plugins: [i18n, pinia] } })
}

beforeEach(() => {
  vi.clearAllMocks()
  apiPut.mockResolvedValue({ data: { project_id: 1, keys: 1 } })
  currentProjectId.value = 1
  currentProjectKey.value = 'P0001'
})

describe('S4.4 KB configuration page', () => {
  it('is registered under /settings/kb-config', () => {
    expect(router.getRoutes().some((r) => r.path === '/settings/kb-config'), 'route is registered').toBe(true)
  })

  it('fetches the schema with an explicit project id', async () => {
    const w = mountPage()
    await flushPromises()
    expect(apiGet.mock.calls.some(([u, c]: any[]) =>
      u === '/kb/config/schema' && c?.params?.project_id === 1), 'schema fetch is project scoped').toBe(true)
    w.unmount()
  })

  it('renders task cards and only the selected task settings', async () => {
    const w = mountPage()
    await flushPromises()
    for (const label of ['索引构建', '检索质量', '查询改写', '模型', '高级']) {
      expect(w.text(), `task label ${label} is rendered`).toContain(label)
    }
    expect(w.text(), 'default task is index build').toContain('分块与文件过滤')
    expect(w.text(), 'retrieval setting is hidden by default').not.toContain('top_k')
    const headers = w.findAll('th').map((h) => h.text())
    for (const col of ['设置项', '推荐值', '项目设置', '生效值']) {
      expect(headers, `column ${col} exists`).toContain(col)
    }
    await w.findAll('button').find((b: any) => b.text().includes('检索质量'))!.trigger('click')
    await flushPromises()
    expect(w.text(), 'human label is rendered').toContain('返回条数')
    expect(w.text(), 'recommended value is rendered').toContain('9')
    expect(w.text(), 'project value is rendered').toContain('11')
    w.unmount()
  })

  it('shows typed reasons for the locked intent and host-owned session memory rows', async () => {
    const w = mountPage()
    await flushPromises()
    await w.findAll('button').find((b: any) => b.text().includes('全部参数与锁定项'))!.trigger('click')
    await flushPromises()
    expect(w.text(), 'intent lock reason is rendered').toContain('深度 RAG 意图由引擎管理')
    expect(w.text(), 'session memory lock reason is rendered').toContain('会话记忆由 Sentia 管理')
    expect(w.text(), 'locked badge is rendered').toContain('已锁定')
    expect(w.text(), 'index-affecting marker is rendered').toContain('chunk_size')
    w.unmount()
  })

  it('shows a scope prompt when no project is selected but keeps the model group', async () => {
    currentProjectId.value = 0
    const w = mountPage()
    await flushPromises()
    expect(w.text(), 'scope prompt is rendered').toContain('请先选择项目')
    await w.findAll('button').find((b: any) => b.text().includes('嵌入与重排'))!.trigger('click')
    await flushPromises()
    expect(w.text(), 'model panel is rendered without a project').toContain('kbcli 模型下载')
    expect(apiGet.mock.calls.some(([u]: any[]) => u === '/kb/config/schema'), 'no project means no schema request').toBe(false)
    w.unmount()
  })

  it('provisions a kbcli model from the Models group', async () => {
    const apiPost = api.post as unknown as ReturnType<typeof vi.fn>
    apiPost.mockResolvedValue({ data: { accepted: true, model: 'BAAI/bge-m3' } })
    const w = mountPage(true)
    await flushPromises()
    await w.findAll('button').find((b) => b.text().includes('模型') && b.text().includes('嵌入与重排'))!.trigger('click')
    await flushPromises()
    const input = w.find('[data-testid="kb-model-ref"]')
    expect(input.exists(), 'model ref editor is rendered').toBe(true)
    await input.setValue('BAAI/bge-m3')
    await w.find('[data-testid="kb-model-download"]').trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.some(([u, body]: any[]) =>
      u === '/kb/models' && body.kind === 'embedder' && body.model === 'BAAI/bge-m3'), 'download POSTs the model ref with its kind').toBe(true)
    w.unmount()
  })

  it('provisions a reranker model for the selected project', async () => {
    const apiPost = api.post as unknown as ReturnType<typeof vi.fn>
    apiPost.mockResolvedValue({ data: { accepted: true, kind: 'reranker', model: 'ms-marco-MiniLM-L-6-v2', dir: '/tmp/rerank' } })
    const w = mountPage(true)
    await flushPromises()
    await w.findAll('button').find((b) => b.text().includes('模型') && b.text().includes('嵌入与重排'))!.trigger('click')
    await flushPromises()
    const input = w.find('[data-testid="kb-rerank-ref"]')
    expect(input.exists(), 'reranker ref editor is rendered').toBe(true)
    await input.setValue('ms-marco-MiniLM-L-6-v2')
    await w.find('[data-testid="kb-rerank-download"]').trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.some(([u, body]: any[]) =>
      u === '/kb/models' && body.kind === 'reranker' &&
      body.model === 'ms-marco-MiniLM-L-6-v2' && body.project_id === 1), 'reranker POST carries its project scope').toBe(true)
    w.unmount()
  })

  it('denies reranker download without a project scope', async () => {
    currentProjectId.value = 0
    const apiPost = api.post as unknown as ReturnType<typeof vi.fn>
    const w = mountPage(true)
    await flushPromises()
    await w.findAll('button').find((b) => b.text().includes('模型') && b.text().includes('嵌入与重排'))!.trigger('click')
    await flushPromises()
    const button = w.find('[data-testid="kb-rerank-download"]')
    expect(button.attributes('aria-disabled'), 'reranker download requires a project').toBe('true')
    await button.trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.some(([u]: any[]) => u === '/kb/models'), 'no reranker request without a project').toBe(false)
    w.unmount()
  })

  it('shows model provisioning and model parameters in the models task', async () => {
    const w = mountPage(true)
    await flushPromises()
    await w.findAll('button').find((b) => b.text().includes('模型') && b.text().includes('嵌入与重排'))!.trigger('click')
    await flushPromises()
    expect(w.find('[data-testid="kb-model-panel"]').exists(), 'model provisioning stays visible').toBe(true)
    expect(w.text(), 'model profile setting is visible').toContain('配置档位')
    expect(w.text(), 'embedding model setting is visible').toContain('嵌入模型')
    expect(w.find('[data-testid="kb-embedding-card"]').exists(), 'Sentia embedder runtime moved here from General').toBe(true)
    expect(w.find('[data-testid="embed-provider"]').exists(), 'provider control is editable in KB settings').toBe(true)
    w.unmount()
  })

  it('denies model download to viewers', async () => {
    const apiPost = api.post as unknown as ReturnType<typeof vi.fn>
    const w = mountPage(false)
    await flushPromises()
    await w.findAll('button').find((b) => b.text().includes('模型') && b.text().includes('嵌入与重排'))!.trigger('click')
    await flushPromises()
    const button = w.find('[data-testid="kb-model-download"]')
    expect(button.attributes('aria-disabled'), 'viewer download is permission-denied').toBe('true')
    await button.trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls.some(([u]: any[]) => u === '/kb/models'), 'viewer sends no model request').toBe(false)
    w.unmount()
  })

  it('explains save errors that live in another task', async () => {
    const w = mountPage(true, {
      ...schema,
      settings: [setting('top_k', 'retrieval', { project_override: '999', min: 1, max: 50 })],
    })
    await flushPromises()
    expect(w.text(), 'hidden validation error is summarized').toContain('其他任务有 1 处设置值无效')
    expect(w.findAll('button').find((b) => b.text().includes('保存'))!.attributes('disabled'), 'save stays blocked').toBe('')
    w.unmount()
  })

  it('keeps the save controls visible above the settings table', async () => {
    const w = mountPage()
    await flushPromises()
    expect(w.text(), 'saved state is shown').toContain('全部修改已保存')
    expect(w.find('.sticky button').exists(), 'sticky save bar is rendered').toBe(true)
    w.unmount()
  })

  it('edits project overrides, saves only changed keys through PUT and keeps locked rows read-only', async () => {
    const w = mountPage(true)
    await flushPromises()
    await w.findAll('button').find((b: any) => b.text().includes('检索质量'))!.trigger('click')
    await flushPromises()
    const rows = w.findAll('tbody tr')
    const topK = rows.find((r) => r.text().includes('返回条数'))!
    const input = topK.find('input')
    expect(input.exists(), 'editable rows carry an override editor').toBe(true)
    expect((input.element as HTMLInputElement).value, 'the editor starts from the project override').toBe('11')
    expect(rows.some((r) => r.text().includes('intent_mode')), 'raw locked keys are hidden outside advanced').toBe(false)
    await w.findAll('button').find((b: any) => b.text().includes('全部参数与锁定项'))!.trigger('click')
    await flushPromises()
    const locked = w.findAll('tbody tr').find((r) => r.text().includes('intent_mode'))!
    expect(locked.find('input,select').exists(), 'a host-locked row has no editor').toBe(false)
    await w.findAll('button').find((b: any) => b.text().includes('检索质量'))!.trigger('click')
    await flushPromises()

    const save = w.findAll('button').find((b) => b.text().includes('保存'))!
    expect(save.attributes('disabled'), 'save stays state-disabled while the draft is clean').toBe('')
    await input.setValue('13')
    expect(save.attributes('disabled'), 'dirty enables save for an admin').toBeUndefined()
    await save.trigger('click')
    await flushPromises()
    expect(apiPut.mock.calls.at(-1), 'save PUTs only changed overrides with the project id').toEqual([
      '/kb/config/overrides',
      { project_id: 1, values: { top_k: '13' } },
    ])
    expect(apiGet.mock.calls.some(([u]: any[]) => u === '/kb/config/schema'), 'schema reloads so effective values refresh').toBe(true)
    w.unmount()
  })

  it('renders editors for catalog rows whose options are null', async () => {
    const w = mountPage(true, {
      ...schema,
      settings: [setting('top_k', 'retrieval', { options: null, project_override: '7' })],
    })
    await flushPromises()
    await w.findAll('button').find((b: any) => b.text().includes('检索质量'))!.trigger('click')
    await flushPromises()
    const input = w.findAll('tbody input')
    expect(input.length, 'a null options list still renders an editor').toBe(1)
    expect((input[0].element as HTMLInputElement).value, 'the editor keeps the override').toBe('7')
    w.unmount()
  })

  it('denies the save control to viewers without sending a write', async () => {
    const w = mountPage(false)
    await flushPromises()
    const save = w.findAll('button').find((b) => b.text().includes('保存'))!
    expect(save.attributes('aria-disabled'), 'viewer save is permission-denied, not state-disabled').toBe('true')
    await save.trigger('click')
    await flushPromises()
    expect(apiPut.mock.calls.length, 'viewer sends no override write').toBe(0)
    expect(toastMock.mock.calls.at(-1)?.[1], 'the denial explains itself').toBe('warning')
    w.unmount()
  })
})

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
  ],
  locks: [
    { reason: 'intent_deep_rag', setting: 'intent_mode', managed_by: 'sentia' },
    { reason: 'session_memory', setting: '', managed_by: 'sentia' },
  ],
}

function mountPage(admin = false, payload = schema) {
  apiGet.mockImplementation((url: string) => {
    if (url === '/kb/config/schema') return Promise.resolve({ data: payload })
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

  it('renders a left group menu and right-side fields with three value columns', async () => {
    const w = mountPage()
    await flushPromises()
    expect(w.find('nav[aria-label="知识库设置"]').exists(), 'left group menu exists').toBe(true)
    for (const label of ['代码检索', '检索', '性能', '高级']) {
      expect(w.text(), `group label ${label} is rendered`).toContain(label)
    }
    const headers = w.findAll('th').map((h) => h.text())
    for (const col of ['设置项', '系统默认值', '项目覆盖值', '生效值']) {
      expect(headers, `column ${col} exists`).toContain(col)
    }
    expect(w.text(), 'setting key is rendered').toContain('top_k')
    expect(w.text(), 'system default is rendered').toContain('9')
    expect(w.text(), 'project override is rendered').toContain('11')
    w.unmount()
  })

  it('shows typed reasons for the locked intent and host-owned session memory rows', async () => {
    const w = mountPage()
    await flushPromises()
    expect(w.text(), 'intent lock reason is rendered').toContain('深度 RAG 意图由引擎管理')
    expect(w.text(), 'session memory lock reason is rendered').toContain('会话记忆由 Sentia 管理')
    expect(w.text(), 'locked badge is rendered').toContain('已锁定')
    expect(w.text(), 'index-affecting marker is rendered').toContain('chunk_size')
    w.unmount()
  })

  it('renders the kbcli attribution footer', async () => {
    const w = mountPage()
    await flushPromises()
    expect(w.text(), 'powered by kbcli footer is rendered').toContain('powered by kbcli')
    w.unmount()
  })

  it('edits project overrides, saves only changed keys through PUT and keeps locked rows read-only', async () => {
    const w = mountPage(true)
    await flushPromises()
    const rows = w.findAll('tbody tr')
    const topK = rows.find((r) => r.text().includes('top_k'))!
    const input = topK.find('input')
    expect(input.exists(), 'editable rows carry an override editor').toBe(true)
    expect((input.element as HTMLInputElement).value, 'the editor starts from the project override').toBe('11')
    const locked = rows.find((r) => r.text().includes('intent_mode'))!
    expect(locked.find('input,select').exists(), 'a host-locked row has no editor').toBe(false)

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

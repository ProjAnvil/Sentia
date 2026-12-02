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
import router from '../../../router'
import KBConfig from '../KBConfig.vue'
import { currentProjectId, currentProjectKey } from '../../../stores/project'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>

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

function mountPage() {
  apiGet.mockImplementation((url: string) => {
    if (url === '/kb/config/schema') return Promise.resolve({ data: schema })
    return Promise.resolve({ data: [] })
  })
  const pinia = createPinia()
  setActivePinia(pinia)
  return mount(KBConfig, { global: { plugins: [i18n, pinia] } })
}

beforeEach(() => {
  vi.clearAllMocks()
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
})

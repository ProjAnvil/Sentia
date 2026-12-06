// @vitest-environment jsdom
// Settings → Chat Settings: the admin-owned org-wide agent tool baseline.
// The page is read-only for members, never writes on selection, and persists
// explicit save/discard with a reset-to-default PUT of an empty policy.
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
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
import ChatSettings from '../ChatSettings.vue'
import { useAuth } from '../../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>
const toastMock = toast as unknown as ReturnType<typeof vi.fn>

const policies = [
  { name: 'sentia_create_feature', description: 'create a feature', risk: 'write', default: 'ask', override: '', effective: 'ask' },
  { name: 'sentia_search_entities', description: 'search entities', risk: 'readonly', default: 'allow', override: 'deny', effective: 'deny' },
]

async function mountPage(admin = true, payload = { policies }) {
  apiGet.mockImplementation((url: string) => {
    if (url === '/chat/tool-policies') return Promise.resolve({ data: payload })
    return Promise.resolve({ data: [] })
  })
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { is_admin: admin }
  const wrapper = mount(ChatSettings, { global: { plugins: [i18n, pinia] } })
  await flushPromises()
  return wrapper
}

function rowByTool(wrapper: any, tool: string) {
  return wrapper.findAll('[data-testid="chat-settings-row"]').find((r: any) => r.attributes('data-tool') === tool)
}

beforeEach(() => {
  vi.clearAllMocks()
  apiPut.mockResolvedValue({ data: { ok: true } })
})

describe('Settings → Chat Settings', () => {
  it('is registered at /settings/chat', () => {
    expect(router.getRoutes().some((r) => r.path === '/settings/chat'), 'route is registered').toBe(true)
  })

  it('renders risk-tier groups, effective policy and the persisted override badge', async () => {
    const w = await mountPage()
    expect(w.find('[data-testid="chat-settings-page"]').exists()).toBe(true)
    expect(w.text()).toContain('写操作（默认需确认）')
    expect(w.text()).toContain('只读操作（默认允许）')
    const rows = w.findAll('[data-testid="chat-settings-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0].attributes('data-tool')).toBe('sentia_create_feature')
    expect(rows[0].find('[data-testid="chat-settings-policy-ask"]').attributes('aria-pressed')).toBe('true')
    expect(rows[1].find('[data-testid="chat-settings-override"]').exists()).toBe(true)
    expect(rows[1].find('[data-testid="chat-settings-policy-deny"]').attributes('aria-pressed')).toBe('true')
    w.unmount()
  })

  it('is read-only for non-admins: controls disabled, no save button, no PUT', async () => {
    const w = await mountPage(false)
    expect(w.find('[data-testid="chat-settings-admin-only"]').exists()).toBe(true)
    expect(w.find('[data-testid="chat-settings-save"]').exists()).toBe(false)
    const allow = w.findAll('[data-testid="chat-settings-policy-allow"]')[0]
    expect((allow.element as HTMLButtonElement).disabled).toBe(true)
    await allow.trigger('click')
    expect(apiPut).not.toHaveBeenCalled()
    w.unmount()
  })

  it('does not write on selection; Save persists the changed row', async () => {
    const w = await mountPage()
    const save = w.get('[data-testid="chat-settings-save"]')
    expect((save.element as HTMLButtonElement).disabled).toBe(true)

    const row = rowByTool(w, 'sentia_create_feature')
    await row.find('[data-testid="chat-settings-policy-allow"]').trigger('click')
    expect(apiPut, 'selection alone must not write').not.toHaveBeenCalled()
    expect((save.element as HTMLButtonElement).disabled).toBe(false)

    await save.trigger('click')
    await flushPromises()
    expect(apiPut).toHaveBeenCalledWith(
      '/chat/tool-policies',
      { tool: 'sentia_create_feature', policy: 'allow' },
      { _silent: true },
    )
    expect(toastMock).toHaveBeenCalledWith('设置已保存', 'success')
    w.unmount()
  })

  it('sends an empty policy when a customized row is returned to its default', async () => {
    const w = await mountPage()
    const row = rowByTool(w, 'sentia_search_entities')
    await row.find('[data-testid="chat-settings-policy-allow"]').trigger('click')
    await w.get('[data-testid="chat-settings-save"]').trigger('click')
    await flushPromises()
    expect(apiPut).toHaveBeenCalledWith(
      '/chat/tool-policies',
      { tool: 'sentia_search_entities', policy: '' },
      { _silent: true },
    )
    w.unmount()
  })

  it('discard restores the stored baseline without any PUT', async () => {
    const w = await mountPage()
    await rowByTool(w, 'sentia_create_feature').find('[data-testid="chat-settings-policy-deny"]').trigger('click')
    expect((w.get('[data-testid="chat-settings-save"]').element as HTMLButtonElement).disabled).toBe(false)

    await w.get('[data-testid="chat-settings-discard"]').trigger('click')
    await flushPromises()
    expect(apiPut).not.toHaveBeenCalled()
    expect(rowByTool(w, 'sentia_create_feature').find('[data-testid="chat-settings-policy-ask"]').attributes('aria-pressed')).toBe('true')
    w.unmount()
  })

  it('shows a retryable load failure', async () => {
    apiGet.mockRejectedValueOnce(new Error('boom'))
    const w = await mountPage()
    const alert = w.get('[data-testid="chat-settings-error"]')
    expect(alert.text()).toContain('加载失败：boom')
    expect(alert.text()).toContain('重试')
    w.unmount()
  })
})

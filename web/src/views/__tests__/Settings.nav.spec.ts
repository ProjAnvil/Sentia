// @vitest-environment jsdom
// Settings sidebar IA (2026-12-07): four product categories (General, AI Settings,
// Feature Settings, System), flat link lists, and permission-denied affordances in the
// fallback path. The menu registry owns visibility; this page owns the display tree.
import { describe, expect, it, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import zh from '../../i18n/zh-CN'
import Settings from '../Settings.vue'
import { useAuth } from '../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': zh } })

const MENUS = [
  { key: 'general', label: 'General', group: 'settings.general' },
  { key: 'llm', label: 'Model Settings', group: 'settings.ai.model' },
  { key: 'plugins', label: 'Plugins', group: 'settings.ai.plugins' },
  { key: 'templates', label: 'Templates', group: 'settings.feature.templates' },
  { key: 'kb-config', label: 'Knowledge Base Settings', group: 'settings.feature.knowledge' },
  { key: 'document-parsing', label: 'Document Parsing', group: 'settings.feature.document' },
  { key: 'chat-settings', label: 'Chat Settings', group: 'settings.feature.chat' },
  { key: 'probes', label: 'Probes', group: 'settings.system.environment' },
  { key: 'permissions', label: 'Roles & Permissions', group: 'settings.system.access' },
  { key: 'audit', label: 'Audit Log', group: 'settings.system.audit' },
  { key: 'execgov', label: 'Execution Governance', group: 'settings.system.governance' },
  { key: 'index-maintenance', label: 'Index Maintenance', group: 'settings.system.maintenance' },
].map((m) => ({ ...m, scope: 'global' as const, required_action: 'feature:read', sort: 1 }))

async function mountSettings(configure?: (auth: ReturnType<typeof useAuth>) => void) {
  const pinia = createPinia()
  setActivePinia(pinia)
  configure?.(useAuth())
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      {
        path: '/settings',
        component: Settings,
        children: [{ path: ':section', component: { template: '<div />' } }],
      },
    ],
  })
  await router.push('/settings/general')
  await router.isReady()
  const wrapper = mount(Settings, { global: { plugins: [i18n, pinia, router] } })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  setActivePinia(createPinia())
})

describe('Settings.vue sidebar IA', () => {
  it('groups sections into four gray categories with flat links in product order', async () => {
    const w = await mountSettings((auth) => {
      auth.user = { is_admin: true }
      auth.menus = MENUS as any
    })
    for (const [key, label] of [
      ['general', '通用'],
      ['ai', 'AI 设置'],
      ['feature', '功能设置'],
      ['system', '系统'],
    ] as const) {
      const title = w.get(`[data-testid="settings-group-${key}"]`)
      expect(title.text(), `category ${key}`).toBe(label)
      expect(title.classes(), 'category title is muted').toContain('text-base-content/50')
    }

    expect(w.findAll('[data-testid^="settings-sub-"]'), 'no subgroup labels').toHaveLength(0)

    const aside = w.get('aside')
    const links = aside.findAll('[data-testid^="settings-link-"]').map((el) =>
      el.attributes('data-testid')!.replace('settings-link-', ''),
    )
    expect(links).toEqual([
      'general', 'llm', 'plugins',
      'templates', 'kb-config', 'document-parsing', 'chat-settings',
      'probes', 'permissions', 'audit', 'execgov', 'index-maintenance',
    ])

    expect(w.findAll('aside ul.pl-3.border-l'), 'no indented nested lists').toHaveLength(0)
    w.unmount()
  })

  it('places index maintenance directly under the system category', async () => {
    const w = await mountSettings((auth) => {
      auth.user = { is_admin: true }
      auth.menus = MENUS as any
    })
    const system = w.get('[data-testid="settings-group-system"]').element
    const link = w.get('[data-testid="settings-link-index-maintenance"]').element
    expect(system.compareDocumentPosition(link) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(link.textContent).toBe('索引维护')
    w.unmount()
  })

  it('grays out admin-only sections in the fallback path for non-admins', async () => {
    const w = await mountSettings((auth) => {
      auth.user = { is_admin: false }
      auth.menus = []
      auth.grantedActions = []
    })
    for (const key of ['execgov', 'index-maintenance', 'chat-settings']) {
      const link = w.get(`[data-testid="settings-link-${key}"]`)
      expect(link.attributes('aria-disabled'), `${key} is locked`).toBe('true')
      expect(link.classes(), `${key} is dimmed`).toContain('opacity-50')
    }
    expect(w.get('[data-testid="settings-link-general"]').attributes('aria-disabled')).toBeUndefined()
    w.unmount()
  })
})

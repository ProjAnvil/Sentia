// @vitest-environment jsdom
// PermissionCard is a product surface: RBAC codes stay in the payload but never
// in user-facing copy, while the attempted tool name remains visible for context.
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

const routerMock = vi.hoisted(() => ({ push: vi.fn() }))
vi.mock('vue-router', () => ({ useRouter: () => routerMock }))

import Cards from '../Cards.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

function mountCard(card: Record<string, any>) {
  return mount(Cards, { props: { card }, global: { plugins: [i18n] } })
}

describe('Cards / PermissionCard', () => {
  it('renders the product action label and strips RBAC codes from the hint', () => {
    const wrapper = mountCard({
      kind: 'permission',
      action: 'feature:write',
      granted: false,
      hint: 'sentia_create_feature requires feature:write for this project',
      holders: [{ user_id: 2, name: 'Ada', role: 'owner', via: 'project', lead: true }],
    })
    const text = wrapper.get('[data-testid="permission-card"]').text()
    expect(text, 'tool name survives').toContain('sentia_create_feature')
    expect(text, 'raw action code is gone').not.toContain('feature:write')
    expect(text, 'holder identity is preserved').toContain('Ada')
    expect(text, 'notify action is reachable').toContain('通知 TA')
  })

  it('uses the generic product label for an unknown action code', () => {
    const wrapper = mountCard({ kind: 'permission', action: 'future:action', granted: true, hint: 'matrix:write was checked' })
    const text = wrapper.get('[data-testid="permission-card"]').text()
    expect(text).toContain('相关操作权限')
    expect(text).not.toContain('future:action')
    expect(text).not.toContain('matrix:write')
  })
})

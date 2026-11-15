// @vitest-environment jsdom
// UIUX P1 (2026-11-15 review wave): the group sidebar is the APIs page's primary
// navigation, but its rows were a bare <li @click> (keyboard could not switch
// groups) and the row actions showed on hover only (unreachable on touch).
// Pins the keyboard select (Enter) and the touch-always-visible action cluster.
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

import GroupAside from '../GroupAside.vue'

function mountAside() {
  const groups = [
    { id: 1, name: '支付', apis: [{ id: 11, groupId: 1, name: 'pay-api', endpoint: '/pay', method: 'GET', type: 'HTTP' as const, note: null }] },
  ]
  return mount(GroupAside, {
    props: { groups, currentId: 1, canWrite: true, deniedText: '需要「管理物料配置」权限，可联系管理员', repos: [], repoLinks: [] },
    global: { plugins: [i18n] },
  })
}

describe('GroupAside keyboard/touch reachability (UIUX-P1)', () => {
  it('group rows are Enter-activatable and reachable via Tab (select emits)', async () => {
    const w = mountAside()
    const row = w.findAll('li').filter((r) => r.text().includes('支付'))[0]
    expect(row.attributes('tabindex')).toBe('0')
    expect(row.attributes('role')).toBe('button')
    await row.trigger('keydown', { key: 'Enter' })
    expect(w.emitted('select')?.[0]).toEqual([1])
  })

  it('Enter on an inner action button must NOT bubble into row select (final-review I1)', async () => {
    const w = mountAside()
    const del = w.findAll('button').find((b) => b.text() === '删除')
    expect(del).toBeTruthy()
    await del!.trigger('keydown', { key: 'Enter' })
    expect(w.emitted('select')).toBeUndefined()
  })

  it('row actions carry the touch fallback class (no hover required to reach them)', () => {
    const w = mountAside()
    // The action cluster is the only span wrapping buttons (attach/rename/delete).
    const cluster = w.findAll('span').find((s) => s.findAll('button').length > 0)
    expect(cluster?.attributes('class')).toContain('max-lg:opacity-100')
  })
})

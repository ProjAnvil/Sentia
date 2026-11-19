// @vitest-environment jsdom
// StatusBadge.spec.ts — the status-badge shell extracted from ~20 inline span sites:
// verifies the badge/size/cls trio renders exactly what the old inline spans did
// (badge + badge-sm/badge-xs + the labels.ts class) and that utility classes / attrs
// survive attr fallthrough (shrink-0 + :title parity with the ArchiveRecordCard sites).
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import StatusBadge from '../StatusBadge.vue'

describe('StatusBadge', () => {
  it('renders badge + default cls and md size (no size class)', () => {
    const w = mount(StatusBadge, { props: { name: '待处理' } })
    const el = w.find('span.badge')
    expect(el.classes()).toEqual(['badge', 'badge-soft'])
    expect(el.text()).toBe('待处理')
  })

  it('sm/xs sizes add the daisyUI size class; cls overrides the soft default', () => {
    const sm = mount(StatusBadge, { props: { name: '进行中', cls: 'badge-soft badge-info', size: 'sm' } })
    expect(sm.find('span.badge').classes()).toEqual(['badge', 'badge-sm', 'badge-soft', 'badge-info'])
    const xs = mount(StatusBadge, { props: { name: 'done', cls: 'badge-soft badge-success', size: 'xs' } })
    expect(xs.find('span.badge').classes()).toEqual(['badge', 'badge-xs', 'badge-soft', 'badge-success'])
  })

  it('extra classes and attrs fall through to the root span', () => {
    const w = mount(StatusBadge, {
      props: { name: '已入索引', cls: 'badge-ghost', size: 'sm' },
      attrs: { class: 'shrink-0', title: '2026-11-20 10:00:00' },
    })
    const el = w.find('span.badge')
    expect(el.classes()).toContain('shrink-0')
    expect(el.attributes('title')).toBe('2026-11-20 10:00:00')
  })
})

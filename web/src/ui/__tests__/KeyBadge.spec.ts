// @vitest-environment jsdom
// KeyBadge.spec.ts — the mono key/version chip shell extracted from ~18 inline span sites:
// verifies the badge-ghost + font-mono + size trio renders what the old inline spans did,
// slot text lands inside, and utility classes ride attr fallthrough (mr-1 / ml-2 parity
// with the Defects row / PipelinesNew summary sites).
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import KeyBadge from '../KeyBadge.vue'

describe('KeyBadge', () => {
  it('defaults to the sm shell: badge-ghost + font-mono + badge-sm', () => {
    const w = mount(KeyBadge, { slots: { default: () => 'FEA-108' } })
    const el = w.find('span.badge')
    expect(el.classes()).toEqual(['badge', 'badge-ghost', 'font-mono', 'badge-sm'])
    expect(el.text()).toBe('FEA-108')
  })

  it('xs size swaps the size class only', () => {
    const w = mount(KeyBadge, { props: { size: 'xs' }, slots: { default: () => 'v3' } })
    expect(w.find('span.badge').classes()).toEqual(['badge', 'badge-ghost', 'font-mono', 'badge-xs'])
  })

  it('extra classes fall through to the root span', () => {
    const w = mount(KeyBadge, { props: { size: 'sm' }, attrs: { class: 'align-middle mr-1' }, slots: { default: () => 'DEF-42' } })
    const el = w.find('span.badge')
    expect(el.classes()).toContain('align-middle')
    expect(el.classes()).toContain('mr-1')
  })
})

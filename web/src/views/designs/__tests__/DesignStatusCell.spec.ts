// @vitest-environment jsdom
// DesignStatusCell.spec.ts — the shared status badge renders the three-state lifecycle enum.
// Legacy source rows carry "draft"/"confirmed"; normalizeDesignStatus maps unknown/legacy
// literals to confirmed. The design origin (manual/ai) is internal and renders no badge.
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

import DesignStatusCell from '../DesignStatusCell.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const mountCell = (props: { status: string; source?: string }) =>
  mount(DesignStatusCell, { props, global: { plugins: [i18n] } })

describe('DesignStatusCell (three-state lifecycle enum)', () => {
  it('draft: renders exactly one warning badge', () => {
    const w = mountCell({ status: 'draft' })
    const badges = w.findAll('.badge')
    expect(badges).toHaveLength(1)
    expect(badges[0].attributes('class')).toBe('badge badge-sm badge-warning')
    expect(badges[0].text()).toBe('草稿')
  })

  it('legacy "confirmed" normalizes to confirmed (success badge)', () => {
    const w = mountCell({ status: 'confirmed' })
    const badges = w.findAll('.badge')
    expect(badges).toHaveLength(1)
    expect(badges[0].attributes('class')).toBe('badge badge-sm badge-success')
    expect(badges[0].text()).toBe('已确认')
  })

  it.each([
    ['in_review', 'badge-info', '待确认'],
    ['confirmed', 'badge-success', '已确认'],
    ['human_confirmed', 'badge-success', '已确认'],
    ['rejected', 'badge-success', '已确认'],
    ['deprecated', 'badge-success', '已确认'],
  ])('%s: renders the matching badge class and copy', (status, cls, text) => {
    const w = mountCell({ status })
    const badges = w.findAll('.badge')
    expect(badges).toHaveLength(1)
    expect(badges[0].attributes('class')).toBe(`badge badge-sm ${cls}`)
    expect(badges[0].text()).toBe(text)
  })

  it('ai source renders no source badge', () => {
    const w = mountCell({ status: 'draft', source: 'ai' })
    const badges = w.findAll('.badge')
    expect(badges).toHaveLength(1)
    expect(badges[0].text()).toBe('草稿')
  })

  it('manual source renders no source badge', () => {
    const w = mountCell({ status: 'confirmed', source: 'manual' })
    expect(w.findAll('.badge')).toHaveLength(1)
  })

  it('keeps the badge inside a nowrap wrapper', () => {
    const host = mount(
      { template: '<td><DesignStatusCell status="confirmed" source="ai" /></td>', components: { DesignStatusCell } },
      { global: { plugins: [i18n] } },
    )
    const td = host.find('td')
    const wrapper = td.element.firstElementChild as HTMLElement
    expect(td.element.children).toHaveLength(1)
    expect(wrapper.className).toContain('inline-flex')
    expect(wrapper.className).toContain('whitespace-nowrap')
    expect(wrapper.querySelectorAll('.badge')).toHaveLength(1)
  })
})

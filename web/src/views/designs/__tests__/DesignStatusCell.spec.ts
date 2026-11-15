// @vitest-environment jsdom
// DesignStatusCell.spec.ts — byte-parity pin for the shared status badge cell extracted
// from DatabaseDesigns/EnumDesigns (batch3 task D step 1). The class strings, span order
// and copy must survive the extraction untouched: designs.spec e2e targets .badge text
// (draft / confirmed / AI-generated badge set), so any class/order drift here is a selector regression.
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

import DesignStatusCell from '../DesignStatusCell.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const mountCell = (props: { status: string; source?: string }) =>
  mount(DesignStatusCell, { props, global: { plugins: [i18n] } })

describe('DesignStatusCell (byte-parity with the former inline template)', () => {
  it('draft: renders exactly one warning badge', () => {
    const w = mountCell({ status: 'draft' })
    const badges = w.findAll('span')
    expect(badges).toHaveLength(1)
    expect(badges[0].attributes('class')).toBe('badge badge-warning badge-sm')
    expect(badges[0].text()).toBe('草稿')
  })

  it('confirmed: renders exactly one success badge', () => {
    const w = mountCell({ status: 'confirmed' })
    const badges = w.findAll('span')
    expect(badges).toHaveLength(1)
    expect(badges[0].attributes('class')).toBe('badge badge-success badge-sm')
    expect(badges[0].text()).toBe('已确认')
  })

  it('ai source appends the outline badge (ml-1) in second position', () => {
    const w = mountCell({ status: 'draft', source: 'ai' })
    const badges = w.findAll('span')
    expect(badges).toHaveLength(2)
    expect(badges[0].attributes('class')).toBe('badge badge-warning badge-sm')
    expect(badges[1].attributes('class')).toBe('badge badge-outline badge-sm ml-1')
    expect(badges[1].text()).toBe('AI 生成')
  })

  it('manual source renders no source badge', () => {
    const w = mountCell({ status: 'confirmed', source: 'manual' })
    expect(w.findAll('span')).toHaveLength(1)
  })

  it('renders a fragment (no wrapper element) so the page td keeps the exact former children', () => {
    const host = mount(
      { template: '<td><DesignStatusCell status="draft" source="ai" /></td>', components: { DesignStatusCell } },
      { global: { plugins: [i18n] } },
    )
    const td = host.find('td')
    expect(td.element.children).toHaveLength(2)
    expect(td.element.firstElementChild!.tagName).toBe('SPAN')
  })
})

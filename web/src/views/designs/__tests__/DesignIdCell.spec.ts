// @vitest-environment jsdom
// DesignIdCell.spec.ts — the shared list cell renders the DS key as plain text.
// The row itself is the navigation target (useDesignRowNav), so there is no
// dedicated detail button or link: a button would also disturb the per-row
// action-label pins on the list pages.
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'
import DesignIdCell from '../DesignIdCell.vue'
import { isRowInteractiveClick } from '../useDesignRowNav'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const mountCell = (props: { designId?: string }) =>
  mount(DesignIdCell, { props, global: { plugins: [i18n] } })

describe('DesignIdCell', () => {
  it('degrades to a dash when the registry has no DS key for the row', () => {
    const w = mountCell({})
    expect(w.find('[data-testid="design-id-cell"]').exists()).toBe(false)
    expect(w.text()).toBe('—')
  })

  it('renders the DS key as plain text, never a link or a button', () => {
    const w = mountCell({ designId: 'DS0001' })
    expect(w.find('[data-testid="design-id-cell"]').text()).toBe('DS0001')
    expect(w.findAll('a')).toHaveLength(0)
    expect(w.findAll('button')).toHaveLength(0)
  })

  it('has no dedicated detail label anywhere in the cell', () => {
    const w = mountCell({ designId: 'DS0002' })
    expect(w.text()).not.toContain('详情')
    expect(w.find('[data-testid="design-detail-link"]').exists()).toBe(false)
    expect(w.find('[data-testid="design-id-link"]').exists()).toBe(false)
  })
})

describe('isRowInteractiveClick (shared row-navigation guard)', () => {
  const clickOn = (el: HTMLElement) => ({ target: el } as unknown as MouseEvent)

  it('blocks clicks owned by a control inside the row', () => {
    const row = document.createElement('tr')
    row.appendChild(document.createElement('input'))
    row.appendChild(document.createElement('button'))
    row.appendChild(document.createElement('a'))
    expect(isRowInteractiveClick(clickOn(row.querySelector('input')!))).toBe(true)
    expect(isRowInteractiveClick(clickOn(row.querySelector('button')!))).toBe(true)
    expect(isRowInteractiveClick(clickOn(row.querySelector('a')!))).toBe(true)
  })

  it('allows a click on a plain cell', () => {
    expect(isRowInteractiveClick(clickOn(document.createElement('td')))).toBe(false)
  })
})

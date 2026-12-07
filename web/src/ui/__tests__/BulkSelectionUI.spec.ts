// @vitest-environment jsdom
// BulkSelectionUI.spec.ts — a11y contract for the two shared selection views:
// the labelled bulk region with a polite live count, and the tri-state checkbox.
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'
import BulkActionBar from '../BulkActionBar.vue'
import SelectionCheckbox from '../SelectionCheckbox.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const mountWith = (component: any, props: Record<string, unknown>, slots: Record<string, string> = {}) =>
  mount(component, { props, slots, global: { plugins: [i18n] } })

describe('BulkActionBar', () => {
  it('is hidden with an empty selection', () => {
    const w = mountWith(BulkActionBar, { count: 0 })
    expect(w.find('[data-testid="bulk-action-bar"]').exists()).toBe(false)
  })

  it('announces the whole count in a polite atomic live region and explains the scope', () => {
    const w = mountWith(BulkActionBar, { count: 2 }, { default: '<button>删除</button>' })
    expect(w.attributes('role')).toBe('region')
    expect(w.attributes('aria-label')).toBe('批量操作')
    const live = w.find('[aria-live="polite"]')
    expect(live.attributes('aria-atomic')).toBe('true')
    expect(live.text()).toBe('已选 2')
    expect(w.text()).toContain('选择仅对当前页有效')
    expect(w.text()).toContain('按 Esc 清除选择')
    expect(w.text()).toContain('删除')
  })

  it('shows serial progress while busy and emits clear', async () => {
    const w = mountWith(BulkActionBar, { count: 3, busy: true, done: 1, total: 3 })
    expect(w.find('[role="status"]').text()).toBe('处理中 1/3')
    await w.findAll('button').find((b) => b.text() === '清除选择')!.trigger('click')
    expect(w.emitted('clear')).toHaveLength(1)
  })

  it('accepts page-specific copy overrides', () => {
    const w = mountWith(BulkActionBar, {
      count: 1,
      regionLabel: '测试用例批量操作',
      selectedText: '选中 1 条',
    })
    expect(w.attributes('aria-label')).toBe('测试用例批量操作')
    expect(w.find('[aria-live]').text()).toBe('选中 1 条')
  })
})

describe('SelectionCheckbox', () => {
  it('carries an accessible name with the row name and reports the shift intent', async () => {
    const w = mountWith(SelectionCheckbox, { checked: false, label: '选择用例 case-1' })
    expect(w.attributes('aria-label')).toBe('选择用例 case-1')
    expect(w.attributes('aria-checked')).toBe('false')
    await w.trigger('click')
    expect(w.emitted('toggle')![0]).toEqual([false])
    await w.trigger('click', { shiftKey: true })
    expect(w.emitted('toggle')![1]).toEqual([true])
  })

  it('renders the mixed state with aria-checked and the DOM indeterminate property', () => {
    const w = mountWith(SelectionCheckbox, { checked: false, indeterminate: true, label: '全选本页' })
    expect(w.attributes('aria-checked')).toBe('mixed')
    expect((w.element as HTMLInputElement).indeterminate).toBe(true)
    expect((w.element as HTMLInputElement).checked).toBe(false)
  })

  it('can be disabled for an empty page', () => {
    const w = mountWith(SelectionCheckbox, { checked: false, label: '全选本页', disabled: true })
    expect((w.element as HTMLInputElement).disabled).toBe(true)
  })
})

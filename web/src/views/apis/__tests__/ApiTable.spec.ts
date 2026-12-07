// @vitest-environment jsdom
// ApiTable.spec.ts — the APIs bulk-delete header checkbox is tri-state. Before
// 2026-12-07 a partial selection looked identical to "nothing selected", so a
// second click cleared instead of completing the page selection.
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'
import ApiTable from '../ApiTable.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const rows = [
  { id: 1, groupId: 1, name: 'api-a', endpoint: '/a', method: 'GET', type: 'HTTP' as const, note: null },
  { id: 2, groupId: 1, name: 'api-b', endpoint: '/b', method: 'POST', type: 'HTTP' as const, note: null },
]

// Real v-model host: defineModel needs a parent that writes the emitted value back,
// otherwise the local model snaps back to the unchanged prop on the next tick.
function mountTable(initial: number[] = []) {
  const model = ref<number[]>(initial)
  const Host = defineComponent({
    setup() {
      return () =>
        h(ApiTable, {
          rows,
          searchMode: false,
          keyword: '',
          total: 2,
          shown: 2,
          truncated: false,
          canWrite: true,
          deniedText: '',
          editingId: null,
          actingId: null,
          modelValue: model.value,
          'onUpdate:modelValue': (v: number[]) => {
            model.value = v
          },
        })
    },
  })
  const w = mount(Host, { global: { plugins: [i18n] } })
  return { w, model }
}

describe('ApiTable select-all header', () => {
  it('reports false → mixed → true → false with the matching aria-checked and indeterminate state', async () => {
    const { w, model } = mountTable()
    const header = w.find('thead input[type="checkbox"]')
    expect(header.attributes('aria-label')).toBe('全选')
    expect(header.attributes('aria-checked')).toBe('false')

    await w.findAll('tbody input[type="checkbox"]')[0].setValue(true)
    await nextTick()
    expect(model.value).toEqual([1])
    expect(header.attributes('aria-checked')).toBe('mixed')
    expect((header.element as HTMLInputElement).indeterminate).toBe(true)

    await header.trigger('change')
    await nextTick()
    expect(model.value).toEqual([1, 2])
    expect(header.attributes('aria-checked')).toBe('true')

    await header.trigger('change')
    await nextTick()
    expect(model.value).toEqual([])
    expect(header.attributes('aria-checked')).toBe('false')
  })

  it('keeps row checkboxes named by the API name', () => {
    const { w } = mountTable()
    expect(w.findAll('tbody input[type="checkbox"]')[0].attributes('aria-label')).toBe('api-a')
  })
})

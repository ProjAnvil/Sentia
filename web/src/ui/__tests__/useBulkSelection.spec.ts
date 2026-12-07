// @vitest-environment jsdom
// useBulkSelection.spec.ts — the shared selection contract, driven through a
// mounted harness so onMounted/onUnmounted register the real Escape listener.
import { describe, it, expect, beforeEach } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import { mount } from '@vue/test-utils'
import { useBulkSelection } from '../useBulkSelection'

type Row = { id: number; name: string }

function harness(initial: Row[] = [{ id: 1, name: 'a' }, { id: 2, name: 'b' }, { id: 3, name: 'c' }]) {
  const rows = ref<Row[]>(initial)
  const page = ref(1)
  let selection: ReturnType<typeof useBulkSelection<Row>>
  const Host = defineComponent({
    setup() {
      selection = useBulkSelection<Row>({ rows, resetOn: [page] })
      return () => h('div')
    },
  })
  const w = mount(Host, { attachTo: document.body })
  return {
    w,
    rows,
    page,
    get selection() {
      return selection
    },
  }
}

beforeEach(() => {
  document.body.innerHTML = ''
})

describe('useBulkSelection', () => {
  it('toggles a row and derives tri-state header flags', () => {
    const { selection, w } = harness()
    const [a] = selection.pageKeys.value
    expect(a).toBe(1)
    selection.toggle({ id: 1, name: 'a' })
    expect(selection.count.value).toBe(1)
    expect(selection.someSelected.value).toBe(true)
    expect(selection.allSelected.value).toBe(false)
    selection.toggleAll()
    expect(selection.count.value).toBe(3)
    expect(selection.allSelected.value).toBe(true)
    expect(selection.someSelected.value).toBe(false)
    selection.toggleAll()
    expect(selection.count.value).toBe(0)
    w.unmount()
  })

  it('Shift+click selects a contiguous range, but only within the visible page', () => {
    const { selection, w } = harness()
    selection.toggle({ id: 1, name: 'a' }) // anchor
    selection.toggle({ id: 3, name: 'c' }, true)
    expect([...selection.selectedKeys].sort()).toEqual([1, 2, 3])
    // Anchor outside the page falls back to a plain toggle (no hidden rows).
    selection.clear()
    selection.toggle({ id: 3, name: 'c' })
    selection.toggle({ id: 99, name: 'missing' }, true)
    expect(selection.count.value).toBe(1)
    w.unmount()
  })

  it('clips ids that left the visible page and clears on a reset source', async () => {
    const { selection, rows, page, w } = harness()
    selection.toggleAll()
    expect(selection.count.value).toBe(3)
    rows.value = [{ id: 1, name: 'a' }]
    await nextTick()
    expect([...selection.selectedKeys]).toEqual([1])
    page.value = 2
    await nextTick()
    expect(selection.count.value).toBe(0)
    w.unmount()
  })

  it('selectOnly replaces the selection (deep-link preselect)', () => {
    const { selection, w } = harness()
    selection.toggleAll()
    selection.selectOnly({ id: 2, name: 'b' })
    expect([...selection.selectedKeys]).toEqual([2])
    w.unmount()
  })

  it('Escape clears the selection but yields to text fields, and unmount removes the listener', async () => {
    const { selection, w } = harness()
    selection.toggleAll()
    const input = document.createElement('input')
    input.type = 'text'
    document.body.appendChild(input)
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await nextTick()
    expect(selection.count.value).toBe(3) // text field owns Escape

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()
    expect(selection.count.value).toBe(0)

    selection.toggle({ id: 1, name: 'a' })
    w.unmount()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(selection.count.value).toBe(1) // listener removed
  })

  it('a checkbox focus still allows Escape to clear (not a text entry)', async () => {
    const { selection, w } = harness()
    selection.toggleAll()
    const box = document.createElement('input')
    box.type = 'checkbox'
    document.body.appendChild(box)
    box.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await nextTick()
    expect(selection.count.value).toBe(0)
    w.unmount()
  })
})

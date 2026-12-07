// useBulkSelection — one selection model for every Sentia list page.
//
// Rules (PM + UIUX ruling 2026-12-07):
//  1. Selection covers the currently rendered page only. Server-side pagination
//     never keeps hidden ids, so a bulk write cannot target off-screen rows.
//  2. A page turn, page-size change, search, filter or scope change clears the
//     selection. `resetOn` lists those sources.
//  3. Header select-all is tri-state: true / false / mixed.
//  4. Shift+click selects a contiguous range within the visible page.
//  5. Escape clears the selection, except while a dialog or editable field owns
//     the key press.
//
// The composable never inspects row shape beyond the key. Pages pass their own
// visible-row ref, so client and server pagination share the same contract.
import { computed, onMounted, onUnmounted, reactive, ref, watch, type Ref, type WatchSource } from 'vue'

export type SelectionKey = number | string

export interface BulkSelectionOptions<T> {
  /** Rows currently rendered (one page). Selection never outlives this list. */
  rows: Ref<readonly T[]>
  /** Stable row key. Defaults to `row.id`. */
  getKey?: (row: T) => SelectionKey
  /** Any change here clears the whole selection (page / page size / q / filter / scope). */
  resetOn?: WatchSource[]
  /** Clear on Escape. Defaults to true. */
  clearOnEscape?: boolean
}

export interface BulkSelection<T> {
  selectedKeys: Set<SelectionKey>
  count: Readonly<Ref<number>>
  selectedRows: Readonly<Ref<T[]>>
  pageKeys: Readonly<Ref<SelectionKey[]>>
  allSelected: Readonly<Ref<boolean>>
  someSelected: Readonly<Ref<boolean>>
  isSelected: (row: T) => boolean
  clear: () => void
  toggle: (row: T, shift?: boolean) => void
  toggleAll: () => void
  selectOnly: (row: T) => void
  clipToVisible: () => void
}

// Escape belongs to a text entry or a dialog when one owns the key press. A
// checkbox is NOT a text entry: Escape must clear the selection even while the
// header checkbox still holds focus after a click.
function ownsEscape(target: HTMLElement | null): boolean {
  if (!target) return false
  if (target.isContentEditable) return true
  if (target.tagName === 'TEXTAREA' || target.tagName === 'SELECT') return true
  if (target.tagName === 'INPUT') {
    const type = (target as HTMLInputElement).type
    return !['checkbox', 'radio', 'button', 'submit', 'reset', 'range', 'file', 'hidden'].includes(type)
  }
  return false
}

export function useBulkSelection<T>(options: BulkSelectionOptions<T>): BulkSelection<T> {
  const getKey = options.getKey ?? ((row: T) => (row as { id: SelectionKey }).id)
  const rows = options.rows
  const selectedKeys = reactive(new Set<SelectionKey>())
  const anchorKey = ref<SelectionKey | null>(null)

  const pageKeys = computed(() => rows.value.map(getKey))
  const count = computed(() => selectedKeys.size)
  const selectedRows = computed(() => rows.value.filter((row) => selectedKeys.has(getKey(row))))
  const allSelected = computed(
    () => pageKeys.value.length > 0 && pageKeys.value.every((key) => selectedKeys.has(key)),
  )
  const someSelected = computed(
    () => !allSelected.value && pageKeys.value.some((key) => selectedKeys.has(key)),
  )

  function isSelected(row: T): boolean {
    return selectedKeys.has(getKey(row))
  }

  function clear() {
    selectedKeys.clear()
    anchorKey.value = null
  }

  function applyRange(from: number, to: number, select: boolean) {
    const lo = Math.min(from, to)
    const hi = Math.max(from, to)
    for (let i = lo; i <= hi; i++) {
      const key = pageKeys.value[i]
      if (select) selectedKeys.add(key)
      else selectedKeys.delete(key)
    }
  }

  function toggle(row: T, shift = false) {
    const key = getKey(row)
    // A stale row reference must never create a hidden selection: only rows on
    // the currently rendered page can be toggled.
    if (!pageKeys.value.includes(key)) return
    const willSelect = !selectedKeys.has(key)
    const anchor = anchorKey.value
    if (shift && anchor !== null) {
      const from = pageKeys.value.indexOf(anchor)
      const to = pageKeys.value.indexOf(key)
      if (from >= 0 && to >= 0) {
        applyRange(from, to, willSelect)
        anchorKey.value = key
        return
      }
    }
    if (willSelect) selectedKeys.add(key)
    else selectedKeys.delete(key)
    anchorKey.value = key
  }

  function toggleAll() {
    if (allSelected.value) pageKeys.value.forEach((key) => selectedKeys.delete(key))
    else pageKeys.value.forEach((key) => selectedKeys.add(key))
    anchorKey.value = null
  }

  function selectOnly(row: T) {
    clear()
    selectedKeys.add(getKey(row))
  }

  function clipToVisible() {
    const visible = new Set(pageKeys.value)
    selectedKeys.forEach((key) => {
      if (!visible.has(key)) selectedKeys.delete(key)
    })
    if (anchorKey.value !== null && !visible.has(anchorKey.value)) anchorKey.value = null
  }

  // A reload, delete or scope change swaps the row array. Drop ids that left the
  // visible page. `flush: 'post'` keeps deep-link preselects (which run on the
  // parent's list watcher) ahead of this prune.
  watch(rows, clipToVisible, { flush: 'post' })

  if (options.resetOn?.length) {
    watch(options.resetOn, clear)
  }

  function onKeydown(e: KeyboardEvent) {
    if (e.key !== 'Escape' || !selectedKeys.size) return
    const target = e.target as HTMLElement | null
    if (ownsEscape(target)) return
    if (document.querySelector('dialog[open]')) return
    clear()
  }

  if (options.clearOnEscape !== false) {
    onMounted(() => window.addEventListener('keydown', onKeydown))
    onUnmounted(() => window.removeEventListener('keydown', onKeydown))
  }

  return {
    selectedKeys,
    count,
    selectedRows,
    pageKeys,
    allSelected,
    someSelected,
    isSelected,
    clear,
    toggle,
    toggleAll,
    selectOnly,
    clipToVisible,
  }
}

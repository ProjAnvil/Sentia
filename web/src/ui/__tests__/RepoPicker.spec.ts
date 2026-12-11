// @vitest-environment jsdom
// RepoPicker.spec.ts — scale-readiness D4 (Task 5): the unified server-backed repo
// selector replacing the three full-list pickers. Pins the component contract:
//   - fetch orchestration: NOTHING fires while closed; opening fetches page 1 with
//     {page,size} always present and EMPTY/ALL filters OMITTED (T1 ruling: q and
//     project_id never travel as empty strings / 0), via a realistic mock server
//     that slices a pool so load-more math is exercised end-to-end;
//   - search: 300ms debounce gate, exact refetch params with q, immediate clear
//     refetch without q, filtered-empty copy (repopicker.noMatch);
//   - load-more: appends the next page (never resets), the load-more (n/total)
//     button disappears when loaded === total;
//   - chips (multi): selection survives load-more AND q changes (cross-page
//     persistence via the id→name map), × removes with the remove-{name} aria-label,
//     selected count is aria-live=polite;
//   - tri-state select-all over the LOADED ids (T5 ruling: server filtering means
//     "all filtered ids" are not client-side — the footer checkbox is
//     select-loaded-only, load-more extends the window): none → indeterminate (some) → all → none;
//   - single mode: radios (no checkboxes/chips/count), seeded from modelValue,
//     picking emits the plain id, save confirm passes the single id;
//   - project facet select renders only when >1 projects; a specific project sends
//     project_id, the all-projects option (0) omits it;
//   - closing mid-debounce drops the pending fetch (open guard), reopening refetches.
import { describe, it, expect, vi, beforeAll, beforeEach } from 'vitest'
import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))

import { api } from '../../api/http'
import RepoPicker from '../RepoPicker.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>

// jsdom shims for AppModal's native <dialog>.showModal() (Repos.page.spec precedent)
beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

// ---------- Mock server: a pool sliced by the request's own params ----------
// Keeps load-more / q / project_id behavior honest: total counts the filtered
// pool, items are the requested slice of it.
const row = (id: number, over: Record<string, any> = {}) => ({
  id,
  name: `repo-${id}`,
  project_id: 1,
  project_name: 'P1',
  ...over,
})
let pool: any[] = []
// Pages whose next fetch must REJECT once (load-more failure path; cleared on fire)
let failPages: Set<number> = new Set()

beforeEach(() => {
  vi.clearAllMocks()
  pool = Array.from({ length: 120 }, (_, i) => row(i + 1))
  failPages = new Set()
  apiGet.mockImplementation((url: string, cfg?: any) => {
    if (url !== '/repos') return Promise.resolve({ data: [] })
    const p = cfg?.params || {}
    let rows = pool
    if (p.q) rows = rows.filter((r) => r.name.includes(p.q))
    if (p.project_id) rows = rows.filter((r) => r.project_id === p.project_id)
    const size = p.size || 50
    const page = p.page || 1
    if (failPages.delete(page)) return Promise.reject({ response: { data: { error: 'boom' } } })
    return Promise.resolve({
      data: { items: rows.slice((page - 1) * size, page * size), total: rows.length, page, size },
    })
  })
})

function mountPicker(over: Record<string, any> = {}): VueWrapper<any> {
  return mount(RepoPicker, {
    props: { open: false, mode: 'multi', modelValue: [], ...over },
    global: { plugins: [i18n] },
  })
}

const reposCalls = () => apiGet.mock.calls.filter(([u]: any[]) => u === '/repos')
const lastCfg = () => reposCalls().at(-1)![1]
// List checkboxes = every checkbox NOT inside the footer select-all label
const listCbs = (w: VueWrapper<any>) =>
  w.findAll('input[type="checkbox"]').filter(
    (i) => !(i.element.closest('label')?.textContent || '').includes('全选已加载'),
  )
const selectAllCb = (w: VueWrapper<any>) =>
  w.findAll('input[type="checkbox"]').find(
    (i) => (i.element.closest('label')?.textContent || '').includes('全选已加载'),
  )!
// Real timers: the q debounce is 300ms — settle just past it, then flush the fetch chain
const settleDebounce = () => new Promise((r) => setTimeout(r, 360)).then(() => flushPromises())

describe('RepoPicker — fetch orchestration', () => {
  it('closed: no fetch on mount; opening fetches page 1 with {page,size} only (q/project_id omitted)', async () => {
    const w = mountPicker()
    await flushPromises()
    expect(reposCalls()).toHaveLength(0) // closed → nothing fires
    await w.setProps({ open: true })
    await flushPromises()
    expect(reposCalls()).toHaveLength(1)
    // exact-args match pins the omission ruling AND the picker's own project
    // scope (_skipProject — all-projects must not inherit the global switcher's id)
    expect(lastCfg()).toEqual({ params: { page: 1, size: 50 }, _silent: true, _skipProject: true })
    const cbs = listCbs(w)
    expect(cbs).toHaveLength(50) // page slice, not the 120 total
    // item shows name + project name, checkbox natively nested in its label (D6)
    const firstLabel = cbs[0].element.closest('label')!
    expect(firstLabel.textContent).toContain('repo-1')
    expect(firstLabel.textContent).toContain('P1')
    expect(w.find('dialog').exists()).toBe(true) // AppModal house pattern (role=dialog aria-modal)
  })

  it('closing mid-debounce drops the pending fetch; reopening refetches page 1', async () => {
    const w = mountPicker()
    await w.setProps({ open: true })
    await flushPromises()
    expect(reposCalls()).toHaveLength(1)
    await w.find('input[type="search"]').setValue('repo-100')
    await w.setProps({ open: false }) // close BEFORE the 300ms gate elapses
    await settleDebounce()
    expect(reposCalls()).toHaveLength(1) // the debounced q never fired while closed
    await w.setProps({ open: true })
    await flushPromises()
    expect(reposCalls()).toHaveLength(2)
    expect(lastCfg().params).toEqual({ page: 1, size: 50, q: 'repo-100' }) // filters persist across the session
    expect(listCbs(w)).toHaveLength(1) // substring hit: repo-100 only
  })

  it('mounting directly with open:true works (T5 review TDZ): fetches page 1, seeds chips, no throw', async () => {
    // regression: the open watch runs {immediate:true} during setup — it must not touch
    // selection state declared later in the script (ReferenceError before the fix)
    const w = mountPicker({ open: true, modelValue: [1] })
    await flushPromises()
    expect(reposCalls()).toHaveLength(1)
    expect(listCbs(w)).toHaveLength(50)
    expect(w.find('button[aria-label="移除 repo-1"]').exists()).toBe(true) // chip seeded from modelValue
    expect((listCbs(w)[0].element as HTMLInputElement).checked).toBe(true)
  })
})

describe('RepoPicker — debounced search', () => {
  it('q waits out the 300ms gate, refetches page 1 with q, clear refetches without q', async () => {
    const w = mountPicker()
    await w.setProps({ open: true })
    await flushPromises()
    await w.find('input[type="search"]').setValue('repo-11')
    await flushPromises()
    expect(reposCalls()).toHaveLength(1) // debounce still pending
    await settleDebounce()
    expect(reposCalls()).toHaveLength(2)
    expect(lastCfg().params).toEqual({ page: 1, size: 50, q: 'repo-11' })
    // substring hits: repo-11 + repo-110..repo-119 = 11 rows (page-1's 50 replaced)
    expect(listCbs(w)).toHaveLength(11)
    await w.find('input[type="search"]').setValue('')
    await flushPromises()
    expect(reposCalls()).toHaveLength(3)
    expect(listCbs(w)).toHaveLength(50) // back to the unfiltered page 1
    expect(lastCfg().params).toEqual({ page: 1, size: 50 }) // q dropped, never sent empty
  })

  it('a q with no hits shows the no-match copy', async () => {
    const w = mountPicker()
    await w.setProps({ open: true })
    await flushPromises()
    await w.find('input[type="search"]').setValue('zzz')
    await settleDebounce()
    expect(w.text()).toContain('没有匹配的代码库')
    expect(listCbs(w)).toHaveLength(0)
  })
})

describe('RepoPicker — load-more', () => {
  it('appends the next page; button math tracks loaded/total and hides at the end', async () => {
    const w = mountPicker()
    await w.setProps({ open: true })
    await flushPromises()
    expect(listCbs(w)).toHaveLength(50)
    const more = () => w.findAll('button').find((b) => b.text().includes('加载更多'))!
    expect(more().text()).toContain('加载更多 (50/120)')
    await more().trigger('click')
    await flushPromises()
    expect(reposCalls()).toHaveLength(2)
    expect(lastCfg().params).toEqual({ page: 2, size: 50 })
    expect(listCbs(w)).toHaveLength(100) // appended, not replaced
    expect(more().text()).toContain('加载更多 (100/120)')
    await more().trigger('click')
    await flushPromises()
    expect(listCbs(w)).toHaveLength(120)
    expect(w.findAll('button').some((b) => b.text().includes('加载更多'))).toBe(false)
    expect(reposCalls().map(([, c]: any[]) => c.params.page)).toEqual([1, 2, 3])
  })

  it('a failed load-more keeps the rows, shows an inline notice, and retries clean (T5 review)', async () => {
    failPages.add(2) // first page-2 fetch rejects; the retry succeeds
    const w = mountPicker({ open: true })
    await flushPromises()
    expect(listCbs(w)).toHaveLength(50)
    const more = () => w.findAll('button').find((b) => b.text().includes('加载更多'))!
    await more().trigger('click')
    await flushPromises()
    expect(listCbs(w)).toHaveLength(50) // append failed → loaded rows stay
    expect(w.text()).toContain('列表加载失败') // inline notice (fetch is _silent: no toast path)
    await more().trigger('click') // button re-enabled after the failure → retry
    await flushPromises()
    expect(reposCalls()).toHaveLength(3)
    expect(listCbs(w)).toHaveLength(100)
    expect(w.text()).not.toContain('列表加载失败') // notice cleared on the successful retry
  })
})

describe('RepoPicker — chips (multi)', () => {
  it('selection survives load-more and q changes; x removes with the remove aria-label', async () => {
    const w = mountPicker({ modelValue: [1] }) // seeded from the parent (AttachModal prefill shape)
    await w.setProps({ open: true })
    await flushPromises()
    // seeded id renders as a chip (name resolved from the loaded page)
    expect(w.text()).toContain('已选 1')
    expect(w.find('button[aria-label="移除 repo-1"]').exists()).toBe(true)
    expect((listCbs(w)[0].element as HTMLInputElement).checked).toBe(true)
    // cross-page: load two more pages — repo-1 stays checked and chipped
    await w.findAll('button').find((b) => b.text().includes('加载更多'))!.trigger('click')
    await flushPromises()
    await w.findAll('button').find((b) => b.text().includes('加载更多'))!.trigger('click')
    await flushPromises()
    expect((listCbs(w)[0].element as HTMLInputElement).checked).toBe(true)
    expect(w.find('button[aria-label="移除 repo-1"]').exists()).toBe(true)
    // cross-filter: q swaps the list away from repo-1 — the chip must survive
    // (substring hits: repo-11 + repo-110..repo-119, none of which is repo-1)
    await w.find('input[type="search"]').setValue('repo-11')
    await settleDebounce()
    expect(listCbs(w)).toHaveLength(11)
    // exact-row check via the checkbox value property (a plain name-substring check
    // would false-positive against repo-11/110..119 labels)
    expect(listCbs(w).some((c) => (c.element as HTMLInputElement).value === '1')).toBe(false)
    expect(w.find('button[aria-label="移除 repo-1"]').exists()).toBe(true)
    // × removes → update:modelValue without the id
    await w.find('button[aria-label="移除 repo-1"]').trigger('click')
    await flushPromises()
    expect(w.find('button[aria-label="移除 repo-1"]').exists()).toBe(false)
    expect(w.emitted('update:modelValue')!.at(-1)).toEqual([[]])
    expect(w.text()).toContain('已选 0')
  })

  it('a selected id never loaded in this session chips as #id (nameMap knows only loaded rows)', async () => {
    const w = mountPicker({ open: true, modelValue: [999] })
    await flushPromises()
    expect(w.find('button[aria-label="移除 #999"]').exists()).toBe(true)
    expect(w.text()).toContain('已选 1')
  })

  it('selected count is announced politely (aria-live) and checking a row emits the array', async () => {
    const w = mountPicker()
    await w.setProps({ open: true })
    await flushPromises()
    const live = w.find('[aria-live="polite"]')
    expect(live.exists()).toBe(true)
    expect(live.text()).toContain('已选 0')
    await listCbs(w)[0].setValue(true)
    expect(w.emitted('update:modelValue')!.at(-1)).toEqual([[1]])
    expect(live.text()).toContain('已选 1')
  })
})

describe('RepoPicker tri-state select-all (T5 ruling: select all loaded)', () => {
  it('none → some (indeterminate) → all → back to none, over the loaded ids', async () => {
    pool = [row(1), row(2), row(3)]
    const w = mountPicker()
    await w.setProps({ open: true })
    await flushPromises()
    const cb = selectAllCb(w)
    expect((cb.element as HTMLInputElement).checked).toBe(false)
    expect((cb.element as HTMLInputElement).indeterminate).toBe(false)
    expect(cb.element.closest('label')!.textContent).toContain('全选已加载 (3)')
    // some: one row checked → indeterminate, not checked
    await listCbs(w)[0].setValue(true)
    expect((cb.element as HTMLInputElement).indeterminate).toBe(true)
    expect((cb.element as HTMLInputElement).checked).toBe(false)
    // all: click the header box → every loaded row selected
    await cb.setValue(true)
    await flushPromises()
    expect(listCbs(w).every((c) => (c.element as HTMLInputElement).checked)).toBe(true)
    expect((cb.element as HTMLInputElement).indeterminate).toBe(false)
    expect(w.emitted('update:modelValue')!.at(-1)).toEqual([[1, 2, 3]])
    // none: click again → clears the loaded ids (off-filter selections would stay)
    await cb.setValue(false)
    await flushPromises()
    expect(listCbs(w).every((c) => !(c.element as HTMLInputElement).checked)).toBe(true)
    expect(w.emitted('update:modelValue')!.at(-1)).toEqual([[]])
  })
})

describe('RepoPicker — single mode', () => {
  it('radios only (no checkboxes/chips/count), seeded from modelValue; save confirm passes the id', async () => {
    pool = [row(1), row(2), row(3)]
    const w = mountPicker({ mode: 'single', modelValue: 2 })
    await w.setProps({ open: true })
    await flushPromises()
    expect(w.findAll('input[type="checkbox"]')).toHaveLength(0) // no row checkboxes, no select-all
    expect(w.find('[aria-live="polite"]').exists()).toBe(false) // the selected-count line is multi-only
    const radios = w.findAll('input[type="radio"]')
    expect(radios).toHaveLength(3)
    expect((radios[1].element as HTMLInputElement).checked).toBe(true) // seeded id 2
    expect(w.text()).not.toContain('已选')
    await radios[0].setValue(true)
    expect(w.emitted('update:modelValue')!.at(-1)).toEqual([1]) // plain number, not array
    await w.findAll('button').find((b) => b.text() === '保存')!.trigger('click')
    expect(w.emitted('confirm')!.at(-1)).toEqual([1]) // single-mode confirm passes the single id
  })

  it('cancel emits close (parent flips open)', async () => {
    pool = [row(1)]
    const w = mountPicker({ mode: 'single', modelValue: 0 })
    await w.setProps({ open: true })
    await flushPromises()
    await w.findAll('button').find((b) => b.text() === '取消')!.trigger('click')
    expect(w.emitted('close')).toHaveLength(1)
  })
})

describe('RepoPicker — project facet', () => {
  it('hidden with no/one project; >1 renders the all-projects option + options and drives project_id', async () => {
    const bare = mountPicker()
    await bare.setProps({ open: true })
    await flushPromises()
    expect(bare.find('select').exists()).toBe(false)
    bare.unmount()

    const one = mountPicker({ projects: [{ id: 1, name: 'P1' }] })
    await one.setProps({ open: true })
    await flushPromises()
    expect(one.find('select').exists()).toBe(false) // single project = no facet needed
    one.unmount()

    pool = [row(1), row(2, { project_id: 2, project_name: 'P2' }), row(3, { project_id: 2, project_name: 'P2' })]
    const w = mountPicker({ projects: [{ id: 1, name: 'P1' }, { id: 2, name: 'P2' }] })
    await w.setProps({ open: true })
    await flushPromises()
    const sel = w.find('select')
    expect(sel.findAll('option').map((o) => o.text())).toEqual(['全部项目', 'P1', 'P2'])
    await sel.setValue('2')
    await flushPromises()
    expect(lastCfg().params).toEqual({ page: 1, size: 50, project_id: 2 }) // specific project sent
    expect(listCbs(w)).toHaveLength(2)
    await sel.setValue('0') // all-projects = 0 → omitted (never sent as project_id=0)
    await flushPromises()
    expect(lastCfg().params).toEqual({ page: 1, size: 50 })
    expect(listCbs(w)).toHaveLength(3)
  })
})

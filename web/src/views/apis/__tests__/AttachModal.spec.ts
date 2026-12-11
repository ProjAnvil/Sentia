// @vitest-environment jsdom
// AttachModal.spec.ts — scale-readiness D4 (Task 6): the attach modal adopts RepoPicker
// (multi) in place of the bare full-list checkbox grid. Pins:
//   - picker adoption: opening the modal renders the picker dialog (server search input,
//     label-nested checkboxes, chips) — NOT the old inline checkbox list; the save-progress
//     / side-effect hint copy rides along (no user-facing copy is lost to the swap);
//   - search filters the picker list server-side (GET /repos?q= envelope mock) while
//     off-filter seeded selections survive as chips;
//   - save payload equivalence (the regression guard): save commits the FULL desired
//     state through useGroupAttach — the whole request sequence (GET /repo-groups +
//     ONE batch PUT /repos/groups-batch with the exact changes payload) is asserted
//     byte-equal to the platform-hardening-T5 shape: detach first (mapping order),
//     then attach (pick order), other groups' links never touched — the same
//     per-repo semantics the batch endpoint applies in a single transaction;
//   - cancel restores the prior selection: no writes fire, the dialog closes, and the
//     next open seeds cleanly from the parent's ids (no leak of the canceled edits);
//   - picker project facet WIRED (final review I3): the modal feeds the picker the
//     projects option list (useProject store — Layout/Repos precedent), the facet
//     renders at >1 projects, a specific project refetches with project_id, and
//     the all-projects option (0) omits it.
import { describe, it, expect, vi, beforeAll, beforeEach } from 'vitest'
import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../../i18n/zh-CN'

vi.mock('../../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn(), patch: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))

import { api } from '../../../api/http'
import { toast } from '../../../ui/feedback'
import AttachModal from '../AttachModal.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>

// jsdom shims for AppModal's native <dialog>.showModal() (RepoPicker.spec precedent)
beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

// ---------- Mock server ----------
const repoRow = (id: number, name: string) => ({ id, name, project_id: 1, project_name: 'P1' })
let pool: any[] = []
// Current repo→group mapping (GET /repo-groups bare link array), group 7 = the edited one
let repoGroups: { repo_id: number; group_id: number }[] = []
// Ordered request log across methods — the byte-equal sequence guard
let callLog: string[] = []

beforeEach(() => {
  vi.clearAllMocks()
  pool = [repoRow(1, 'alpha-core'), repoRow(2, 'beta-pay'), repoRow(3, 'gamma-risk'), repoRow(5, 'alpha-edge')]
  repoGroups = [
    { repo_id: 2, group_id: 7 }, // attached to the edited group (G7)
    { repo_id: 3, group_id: 9 }, // ANOTHER group's link — must never be touched
  ]
  callLog = []
  apiGet.mockImplementation((url: string, cfg?: any) => {
    callLog.push(`GET ${url}`)
    if (url === '/repos') {
      const p = cfg?.params || {}
      let rows = pool
      if (p.q) rows = rows.filter((r) => r.name.includes(p.q))
      if (p.project_id) rows = rows.filter((r) => r.project_id === p.project_id)
      const size = p.size || 50
      const page = p.page || 1
      return Promise.resolve({ data: { items: rows.slice((page - 1) * size, page * size), total: rows.length, page, size } })
    }
    if (url === '/projects') return Promise.resolve({ data: [{ id: 1, name: 'P1' }, { id: 2, name: 'P2' }] })
    if (url === '/repo-groups') return Promise.resolve({ data: repoGroups })
    return Promise.resolve({ data: [] })
  })
  apiPut.mockImplementation((url: string, body: any) => {
    callLog.push(`PUT ${url} ${JSON.stringify(body)}`)
    return Promise.resolve({ data: {} })
  })
})

function mountModal(): VueWrapper<any> {
  const pinia = createPinia()
  setActivePinia(pinia)
  return mount(AttachModal, { global: { plugins: [i18n, pinia] } })
}
const openModal = (w: VueWrapper<any>, ids: number[]) =>
  (w.vm as any).open({ id: 7, name: '支付', apis: [] }, ids)

// List checkboxes = every checkbox NOT inside the footer select-all label
const listCbs = (w: VueWrapper<any>) =>
  w.findAll('input[type="checkbox"]').filter(
    (i) => !(i.element.closest('label')?.textContent || '').includes('全选已加载'),
  )
const cbByName = (w: VueWrapper<any>, name: string) =>
  listCbs(w).find((i) => (i.element.closest('label')?.textContent || '').includes(name))!
const btn = (w: VueWrapper<any>, text: string) => w.findAll('button').find((b) => b.text() === text)!
const reposCalls = () => apiGet.mock.calls.filter(([u]: any[]) => u === '/repos')
// Real timers: the q debounce is 300ms — settle just past it, then flush the fetch chain
const settleDebounce = () => new Promise((r) => setTimeout(r, 360)).then(() => flushPromises())

describe('AttachModal — RepoPicker adoption (multi)', () => {
  it('opens the picker dialog with server search; q filters the list and off-filter seeds chip; site copy survives', async () => {
    const w = mountModal()
    openModal(w, [2])
    await flushPromises()
    expect(w.find('dialog[open]').exists()).toBe(true)
    expect(w.find('input[type="search"]').exists()).toBe(true) // picker search box (was: bare checkbox list)
    expect(listCbs(w)).toHaveLength(4) // page-1 rows of the pool
    expect((cbByName(w, 'beta-pay').element as HTMLInputElement).checked).toBe(true) // seeded id 2
    expect(w.text()).toContain('已选 1')
    // the site's save side-effect hint rides the picker footer (no copy lost to the swap)
    expect(w.text()).toContain('保存后将重建图谱边')

    // search narrows the list server-side (envelope mock slices by q)
    await w.find('input[type="search"]').setValue('alpha')
    await settleDebounce()
    expect(reposCalls().at(-1)![1].params).toEqual({ page: 1, size: 50, q: 'alpha' })
    expect(listCbs(w)).toHaveLength(2) // alpha-core + alpha-edge
    // the seeded beta-pay is off-filter but survives as a chip (cross-filter persistence)
    expect(w.find('button[aria-label="移除 beta-pay"]').exists()).toBe(true)
  })
})

describe('AttachModal — save semantics byte-equal (useGroupAttach symmetric difference, batch transport)', () => {
  it('save commits the desired state: exact request sequence (GET /repo-groups + ONE batch PUT; other groups untouched)', async () => {
    const w = mountModal()
    openModal(w, [2]) // current mapping: repo2 ∈ G7 (plus repo3 ∈ G9, unrelated)
    await flushPromises()
    await cbByName(w, 'beta-pay').setValue(false) // detach 2
    await cbByName(w, 'alpha-core').setValue(true) // attach 1
    await cbByName(w, 'alpha-edge').setValue(true) // attach 5
    await btn(w, '保存').trigger('click')
    await flushPromises()
    // desired state {1,5} vs current {2}: detach 2 (mapping order first), attach 1,5 (pick
    // order); repo3's group-9 link never appears in a change. ONE batch PUT applies the
    // same per-repo full write-backs server-side (platform hardening T5 equivalence).
    expect(callLog).toEqual([
      'GET /projects', // facet option list (useProject store, once per mount)
      'GET /repos', // picker page 1 on open
      'GET /repo-groups', // full mapping fetch (once)
      'PUT /repos/groups-batch {"changes":[{"repo_id":2,"group_ids":[]},{"repo_id":1,"group_ids":[7]},{"repo_id":5,"group_ids":[7]}]}',
    ])
    expect(w.find('dialog[open]').exists()).toBe(false) // closed on success
    expect(toast).toHaveBeenCalledWith('归属已保存，图谱将重建', 'success')
    expect(w.emitted('saved')).toHaveLength(1) // parent refresh signal (unchanged)
  })
})

describe('AttachModal — cancel restores prior selection', () => {
  it('cancel closes without any write; the next open seeds the parent ids (no canceled-edit leak)', async () => {
    const w = mountModal()
    openModal(w, [2])
    await flushPromises()
    await cbByName(w, 'beta-pay').setValue(false)
    await cbByName(w, 'gamma-risk').setValue(true)
    await btn(w, '取消').trigger('click')
    await flushPromises()
    expect(w.find('dialog[open]').exists()).toBe(false)
    expect(apiPut.mock.calls).toHaveLength(0) // cancel never writes
    // reopen: the parent (APIs.vue) recomputes ids from fresh repo-links — the canceled
    // edits must not leak into the seeded selection
    openModal(w, [2])
    await flushPromises()
    expect((cbByName(w, 'beta-pay').element as HTMLInputElement).checked).toBe(true)
    expect((cbByName(w, 'gamma-risk').element as HTMLInputElement).checked).toBe(false)
    expect(w.text()).toContain('已选 1')
  })
})

describe('AttachModal — picker project facet wired (final review I3)', () => {
  it('>1 projects renders the all-projects option + options; a project refetches with project_id; all-projects omits it', async () => {
    // 3 P1 rows + 2 P2 rows (repoRow hardcodes P1; P2 rows override project fields)
    pool = [
      repoRow(1, 'alpha-core'), repoRow(2, 'beta-pay'), repoRow(3, 'gamma-risk'),
      { ...repoRow(6, 'zeta-edge'), project_id: 2, project_name: 'P2' },
      { ...repoRow(7, 'eta-p2'), project_id: 2, project_name: 'P2' },
    ]
    const w = mountModal()
    openModal(w, [])
    await flushPromises()
    // the facet select renders (projects fed by the modal through the useProject store)
    const sel = w.find('select')
    expect(sel.exists()).toBe(true)
    expect(sel.findAll('option').map((o) => o.text())).toEqual(['全部项目', 'P1', 'P2'])
    await sel.setValue('2')
    await flushPromises()
    expect(reposCalls().at(-1)![1].params).toEqual({ page: 1, size: 50, project_id: 2 })
    expect(listCbs(w)).toHaveLength(2) // only P2's rows
    await sel.setValue('0') // all-projects = 0 → omitted, never sent as project_id=0
    await flushPromises()
    expect(reposCalls().at(-1)![1].params).toEqual({ page: 1, size: 50 })
    expect(listCbs(w)).toHaveLength(5)
  })
})

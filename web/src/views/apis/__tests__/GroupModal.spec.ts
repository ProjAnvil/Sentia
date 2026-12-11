// @vitest-environment jsdom
// GroupModal.spec.ts — scale-readiness D4 (Task 6): the create/rename modal's attach
// fieldset adopts RepoPicker (multi) behind a launcher — the inline full-list checkbox
// block is gone; the picker opens as a stacked dialog and its confirm COMMITS the
// selection, its cancel reverts (the committed ids are what the save posts). Pins:
//   - the raw checkbox list is replaced by launcher + committed-selection summary;
//   - search filters the picker list server-side (GET /repos?q= envelope mock);
//   - save payload equivalence (the regression guard), both flows byte-equal:
//     · create → POST /knot/groups {name} then attachNewGroup: ONE mapping fetch +
//       ONE batch PUT appending the new gid to each picked repo (platform hardening
//       T5; per-repo GET+PUT collapsed into the single-transaction endpoint);
//     · rename → PATCH /knot/groups/:id {name} then saveGroupAttach symmetric
//       difference as ONE batch PUT (detach change then attach change, mapping/pick
//       order, other groups' links untouched);
//   - picker cancel restores the committed selection (summary unchanged, later save
//     posts the committed ids, not the canceled edits);
//   - picker project facet WIRED (final review I3): opening the picker loads the
//     projects option list (useProject store — Layout/Repos precedent); the facet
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

import { api } from '../../../api/http'
import GroupModal from '../GroupModal.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>
const apiPost = api.post as unknown as ReturnType<typeof vi.fn>
const apiPatch = api.patch as unknown as ReturnType<typeof vi.fn>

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
// Current repo→group mapping (GET /repo-groups); group 7 = the edited group
let repoGroups: { repo_id: number; group_id: number }[] = []
let callLog: string[] = []

beforeEach(() => {
  vi.clearAllMocks()
  pool = [repoRow(1, 'alpha-core'), repoRow(2, 'beta-pay'), repoRow(3, 'gamma-risk'), repoRow(4, 'delta-io')]
  repoGroups = [
    { repo_id: 2, group_id: 7 },
    { repo_id: 3, group_id: 7 },
    { repo_id: 4, group_id: 8 }, // ANOTHER group's link — must never be touched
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
    if (/^\/repos\/\d+\/groups$/.test(url)) return Promise.resolve({ data: { groupIds: repoGroups.filter((l) => l.repo_id === Number(url.split('/')[2])).map((l) => l.group_id) } })
    return Promise.resolve({ data: [] })
  })
  apiPut.mockImplementation((url: string, body: any) => {
    callLog.push(`PUT ${url} ${JSON.stringify(body)}`)
    return Promise.resolve({ data: {} })
  })
  apiPost.mockImplementation((url: string, body: any) => {
    callLog.push(`POST ${url} ${JSON.stringify(body)}`)
    return Promise.resolve({ data: { data: { id: 7 } } }) // created group id (knot envelope)
  })
  apiPatch.mockImplementation((url: string, body: any) => {
    callLog.push(`PATCH ${url} ${JSON.stringify(body)}`)
    return Promise.resolve({ data: {} })
  })
})

function mountModal(): VueWrapper<any> {
  const pinia = createPinia()
  setActivePinia(pinia)
  return mount(GroupModal, {
    props: {
      repos: pool.map((r) => ({ id: r.id, name: r.name })),
      repoLinks: repoGroups.map((l) => ({ repo_id: l.repo_id, group_id: l.group_id })),
    },
    global: { plugins: [i18n, pinia] },
  })
}
const openModal = (w: VueWrapper<any>, g?: { id: number; name: string }) => (w.vm as any).open(g)

// The picker is the LAST open dialog (stacked above the group modal)
const picker = (w: VueWrapper<any>) => w.findAll('dialog[open]').at(-1)!
const pickerCbs = (w: VueWrapper<any>) =>
  picker(w).findAll('input[type="checkbox"]').filter(
    (i) => !(i.element.closest('label')?.textContent || '').includes('全选已加载'),
  )
const pickerCbByName = (w: VueWrapper<any>, name: string) =>
  pickerCbs(w).find((i) => (i.element.closest('label')?.textContent || '').includes(name))!
const pickerBtn = (w: VueWrapper<any>, text: string) => picker(w).findAll('button').find((b) => b.text() === text)!
const modalBtn = (w: VueWrapper<any>, text: string) => w.findAll('dialog[open]')[0].findAll('button').find((b) => b.text() === text)!
const settleDebounce = () => new Promise((r) => setTimeout(r, 360)).then(() => flushPromises())

async function openPicker(w: VueWrapper<any>) {
  const launch = w.findAll('button').find((b) => b.text() === '选择代码库')!
  expect(launch).toBeTruthy()
  await launch.trigger('click')
  await flushPromises()
  expect(w.findAll('dialog[open]')).toHaveLength(2) // group modal + stacked picker
}

describe('GroupModal — RepoPicker adoption (multi, launcher + committed summary)', () => {
  it('the inline checkbox list is gone; the picker opens stacked and its search filters server-side', async () => {
    const w = mountModal()
    openModal(w)
    await flushPromises()
    // raw full-list checkboxes are replaced by a launcher (empty summary initially)
    expect(w.findAll('input[type="checkbox"]')).toHaveLength(0)
    await openPicker(w)
    expect(picker(w).find('input[type="search"]').exists()).toBe(true)
    expect(pickerCbs(w)).toHaveLength(4)
    // search narrows the list server-side (envelope mock slices by q)
    await picker(w).find('input[type="search"]').setValue('alpha')
    await settleDebounce()
    expect(apiGet.mock.calls.filter(([u]: any[]) => u === '/repos').at(-1)![1].params).toEqual({ page: 1, size: 50, q: 'alpha' })
    expect(pickerCbs(w)).toHaveLength(1) // alpha-core
    await picker(w).find('input[type="search"]').setValue('') // immediate clear refetches
    await flushPromises()
    expect(pickerCbs(w)).toHaveLength(4)
  })
})

describe('GroupModal — create flow payload byte-equal (attachNewGroup batch transport)', () => {
  it('create: POST {name} then ONE mapping fetch + ONE batch PUT (append new gid); saved emits [gid, count]', async () => {
    const w = mountModal()
    openModal(w)
    await flushPromises()
    await openPicker(w)
    await pickerCbByName(w, 'alpha-core').setValue(true)
    await pickerCbByName(w, 'gamma-risk').setValue(true)
    await pickerBtn(w, '保存').trigger('click')
    await flushPromises()
    expect(w.findAll('dialog[open]')).toHaveLength(1) // picker closed, group modal stays
    expect(w.text()).toContain('已归属 2 个代码库') // committed summary
    expect(w.text()).toContain('alpha-core') // committed names visible (badge summary)
    // commit: name + create → POST then ONE mapping fetch + ONE batch PUT in pick order
    await w.find('input[placeholder="如：订单服务"]').setValue('风控组')
    await modalBtn(w, '创建').trigger('click')
    await flushPromises()
    expect(callLog).toEqual([
      'GET /projects', // facet option list (useProject store, once per mount)
      'GET /repos', // picker page 1 on open
      'POST /knot/groups {"name":"风控组"}',
      'GET /repo-groups', // attachNewGroup: one mapping fetch replaces the per-repo GETs
      'PUT /repos/groups-batch {"changes":[{"repo_id":1,"group_ids":[7]},{"repo_id":3,"group_ids":[7]}]}',
    ])
    expect(w.emitted('saved')![0]).toEqual([7, 2]) // new gid + attached count
    expect(w.findAll('dialog[open]')).toHaveLength(0) // closed after create
  })
})

describe('GroupModal — rename flow payload byte-equal (saveGroupAttach symmetric difference, batch transport)', () => {
  it('rename save: PATCH {name} then mapping fetch + ONE batch PUT (detach change before attach change); other groups untouched', async () => {
    const w = mountModal()
    openModal(w, { id: 7, name: '支付' }) // rename: prefilled name + attaches [2,3]
    await flushPromises()
    expect(w.text()).toContain('已归属 2 个代码库') // prefill from repoLinks
    await openPicker(w)
    // seeded checkboxes reflect the current attaches
    expect((pickerCbByName(w, 'beta-pay').element as HTMLInputElement).checked).toBe(true)
    expect((pickerCbByName(w, 'gamma-risk').element as HTMLInputElement).checked).toBe(true)
    await pickerCbByName(w, 'gamma-risk').setValue(false) // detach 3
    await pickerCbByName(w, 'alpha-core').setValue(true) // attach 1
    await pickerBtn(w, '保存').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('已归属 2 个代码库') // still 2: swapped 3 for 1
    await modalBtn(w, '保存').trigger('click') // rename footer button
    await flushPromises()
    // desired [2,1] vs current {2,3}: PATCH first, then detach 3 (mapping order), attach 1;
    // repo4's group-8 link never appears in a change. ONE batch PUT carries both
    // changes (per-repo semantics applied server-side in a single transaction).
    expect(callLog).toEqual([
      'GET /projects', // facet option list (useProject store, once per mount)
      'GET /repos', // picker page 1 on open
      'PATCH /knot/groups/7 {"name":"支付"}',
      'GET /repo-groups',
      'PUT /repos/groups-batch {"changes":[{"repo_id":3,"group_ids":[]},{"repo_id":1,"group_ids":[7]}]}',
    ])
    expect(w.emitted('saved')![0]).toEqual([null, null]) // rename path: refresh only
    expect(w.findAll('dialog[open]')).toHaveLength(0)
  })
})

describe('GroupModal — picker cancel restores the committed selection', () => {
  it('cancel discards in-picker edits: summary unchanged, and the later save posts the committed ids only', async () => {
    const w = mountModal()
    openModal(w)
    await flushPromises()
    await openPicker(w)
    await pickerCbByName(w, 'alpha-core').setValue(true)
    await pickerCbByName(w, 'beta-pay').setValue(true)
    await pickerBtn(w, '保存').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('已归属 2 个代码库')
    // reopen and edit: uncheck 1, check 3 — then CANCEL
    await openPicker(w)
    await pickerCbByName(w, 'alpha-core').setValue(false)
    await pickerCbByName(w, 'gamma-risk').setValue(true)
    await pickerBtn(w, '取消').trigger('click')
    await flushPromises()
    expect(w.findAll('dialog[open]')).toHaveLength(1) // picker closed
    // Scope to the group modal's dialog: a closed picker still renders its (hidden) DOM in
    // jsdom, so wrapper-wide text would false-positive on the picker's own list.
    const groupBox = w.findAll('dialog')[0]
    expect(groupBox.text()).toContain('已归属 2 个代码库') // committed count survives the cancel
    expect(groupBox.text()).toContain('alpha-core') // committed names, not the canceled edits
    expect(groupBox.text()).toContain('beta-pay')
    expect(groupBox.text()).not.toContain('gamma-risk')
    // the later create posts ONLY the committed ids (1,2) — cancel reverted the draft
    await w.find('input[placeholder="如：订单服务"]').setValue('组')
    await modalBtn(w, '创建').trigger('click')
    await flushPromises()
    expect(callLog.filter((l) => l.startsWith('PUT'))).toEqual([
      'PUT /repos/groups-batch {"changes":[{"repo_id":1,"group_ids":[7]},{"repo_id":2,"group_ids":[7]}]}',
    ])
  })
})

describe('GroupModal — picker project facet wired (final review I3)', () => {
  it('>1 projects renders the all-projects option + options; a project refetches with project_id; all-projects omits it', async () => {
    // 2 P1 rows + 2 P2 rows (repoRow hardcodes P1; P2 rows override project fields)
    pool = [
      repoRow(1, 'alpha-core'), repoRow(2, 'beta-pay'),
      { ...repoRow(6, 'zeta-edge'), project_id: 2, project_name: 'P2' },
      { ...repoRow(7, 'eta-p2'), project_id: 2, project_name: 'P2' },
    ]
    const w = mountModal()
    openModal(w)
    await flushPromises()
    await openPicker(w)
    // the facet select renders inside the picker (projects fed via the useProject store)
    const sel = picker(w).find('select')
    expect(sel.exists()).toBe(true)
    expect(sel.findAll('option').map((o) => o.text())).toEqual(['全部项目', 'P1', 'P2'])
    await sel.setValue('2')
    await flushPromises()
    expect(apiGet.mock.calls.filter(([u]: any[]) => u === '/repos').at(-1)![1].params).toEqual({ page: 1, size: 50, project_id: 2 })
    expect(pickerCbs(w)).toHaveLength(2) // only P2's rows
    await sel.setValue('0') // all-projects = 0 → omitted, never sent as project_id=0
    await flushPromises()
    expect(apiGet.mock.calls.filter(([u]: any[]) => u === '/repos').at(-1)![1].params).toEqual({ page: 1, size: 50 })
    expect(pickerCbs(w)).toHaveLength(4)
  })
})

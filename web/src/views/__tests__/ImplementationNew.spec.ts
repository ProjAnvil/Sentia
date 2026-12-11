// @vitest-environment jsdom
// ImplementationNew.spec.ts — scale-readiness D4 (Task 6): wizard step 2 adopts RepoPicker
// (single) in place of the full-list radio card grid. The wizard state/flow is unchanged:
// confirming a pick sets repoId (the id only) and defaults baseBranch from the picked
// repo's default_branch. Pins:
//   - the radio card grid is gone; step 2 shows a launcher + selected-repo summary, and
//     the stacked picker is single-mode (radios, no checkboxes/chips/count);
//   - search filters the picker list server-side (GET /repos?q= envelope mock) — the
//     page's own /repos prefetch (legacy bare array) keeps feeding name/branch metadata;
//   - dispatch payload byte-equal (the regression guard): the final POST /pipelines body
//     has exactly the pre-replacement shape {feature_id, repo_id, base_branch, executor,
//     spec_version} — no extra keys, no renamed keys;
//   - picker cancel restores the prior selection: summary/branch unchanged and the final
//     payload still carries the previously confirmed repo id;
//   - picker project facet WIRED (final review I3): the page feeds the picker the
//     projects option list (useProject store — Layout/Repos precedent); the facet
//     renders at >1 projects, a specific project refetches with project_id, and
//     the all-projects option (0) omits it.
import { describe, it, expect, vi, beforeAll, beforeEach } from 'vitest'
import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn(), patch: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn() }))
// router mocked, never executed (Repos.page.spec precedent)
const routeMock = vi.hoisted(() => ({ params: {}, query: {} as Record<string, string> }))
const routerMock = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => routeMock, useRouter: () => routerMock }))

import { api } from '../../api/http'
import ImplementationNew from '../ImplementationNew.vue'
import { useAuth } from '../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPost = api.post as unknown as ReturnType<typeof vi.fn>

// jsdom shims for AppModal's native <dialog>.showModal() (RepoPicker.spec precedent)
beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
  Element.prototype.scrollIntoView = function () {}
})

// ---------- Mock server ----------
// Full-list shape for the page's own prefetch (legacy bare array — ImplementationNew still
// fetches /repos WITHOUT pagination params); envelope shape for the picker's q requests.
const repoFull = (id: number, name: string, branch: string, over: Record<string, any> = {}) => ({
  id, name, default_branch: branch, description: '', ...over,
})
let reposPool: any[] = []

beforeEach(() => {
  vi.clearAllMocks()
  reposPool = [repoFull(1, 'alpha-core', 'develop'), repoFull(2, 'beta-pay', 'main'), repoFull(3, 'gamma-risk', 'trunk')]
  apiGet.mockImplementation((url: string, cfg?: any) => {
    if (url === '/repos') {
      if (cfg?.params) {
        // picker request: envelope sliced by q / project_id
        const p = cfg.params
        let rows = reposPool
        if (p.q) rows = rows.filter((r) => r.name.includes(p.q))
        if (p.project_id) rows = rows.filter((r) => r.project_id === p.project_id)
        const size = p.size || 50
        const page = p.page || 1
        return Promise.resolve({ data: { items: rows.slice((page - 1) * size, page * size), total: rows.length, page, size } })
      }
      return Promise.resolve({ data: reposPool }) // page prefetch: legacy bare array
    }
    if (url === '/projects') return Promise.resolve({ data: [{ id: 1, key: 'P0001', name: 'P1' }, { id: 2, key: 'P0002', name: 'P2' }] })
    if (url === '/features') return Promise.resolve({ data: [{ id: 1, key: 'F0001', project_id: 1, title: '支付重构', state: 'planned' }] })
    if (url === '/features/1') return Promise.resolve({ data: { id: 1, key: 'F0001', project_id: 1, title: '支付重构', state: 'planned' } })
    if (url === '/features/1/specs') return Promise.resolve({ data: [{ version: 2, status: 'final', content: 'spec body' }] })
    if (url === '/features/1/system-requirements') return Promise.resolve({ data: [] })
    if (url === '/features/1/artifacts') return Promise.resolve({ data: { plan: { ok: true } } })
    if (url === '/agent/executors') return Promise.resolve({ data: [{ name: 'local', available: true, reason: '' }] })
    return Promise.resolve({ data: [] })
  })
  apiPost.mockImplementation((url: string) => {
    if (url === '/pipelines') return Promise.resolve({ data: { id: 9, key: 'PL0009', feature_id: 1 } })
    return Promise.resolve({ data: {} })
  })
})

async function mountPage(): Promise<VueWrapper<any>> {
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { is_admin: true }
  const w = mount(ImplementationNew, { global: { plugins: [i18n, pinia] } })
  await flushPromises()
  return w
}

// Walk to step 2: pick feature #1 (spec v2 final auto-picks) → next
async function gotoStep2(w: VueWrapper<any>) {
  await w.findAll('select')[0].setValue('1')
  await flushPromises()
  await w.findAll('button').find((b) => b.text() === '下一步')!.trigger('click')
  await flushPromises()
}
// Step-3 executor radio, label-scoped: the CLOSED picker dialog still renders its radios
// in jsdom (no layout), so a bare findAll('input[type=radio]')[0] could grab a picker row.
async function pickExecutor(w: VueWrapper<any>) {
  const radio = w.findAll('input[type="radio"]').find((i) => (i.element.closest('label')?.textContent || '').includes('local'))!
  await radio.setValue(true)
  await flushPromises()
}
const btn = (w: VueWrapper<any>, text: string) => w.findAll('button').find((b) => b.text() === text)!
// The picker dialog is the only stacked dialog on step 2 (the confirm modal opens later)
const picker = (w: VueWrapper<any>) => w.findAll('dialog[open]').at(-1)!
const settleDebounce = () => new Promise((r) => setTimeout(r, 360)).then(() => flushPromises())

async function pickRepo(w: VueWrapper<any>, name: string) {
  await btn(w, '选择代码库').trigger('click')
  await flushPromises()
  const radio = picker(w).findAll('input[type="radio"]').find(
    (i) => (i.element.closest('label')?.textContent || '').includes(name),
  )!
  await radio.setValue(true)
  await picker(w).findAll('button').find((b) => b.text() === '保存')!.trigger('click')
  await flushPromises()
}

describe('ImplementationNew step2 — RepoPicker adoption (single)', () => {
  it('the radio card grid is gone; the stacked picker is single-mode and its search filters server-side', async () => {
    const w = await mountPage()
    await gotoStep2(w)
    // old full-list radio grid replaced by the launcher (no radios on the step itself)
    expect(w.findAll('input[type="radio"]')).toHaveLength(0)
    await btn(w, '选择代码库').trigger('click')
    await flushPromises()
    expect(w.findAll('dialog[open]')).toHaveLength(1)
    expect(picker(w).find('input[type="search"]').exists()).toBe(true)
    const radios = () => picker(w).findAll('input[type="radio"]')
    expect(radios()).toHaveLength(3)
    expect(picker(w).findAll('input[type="checkbox"]')).toHaveLength(0) // single mode: no checkboxes/chips
    // search narrows the list server-side
    await picker(w).find('input[type="search"]').setValue('alpha')
    await settleDebounce()
    expect(apiGet.mock.calls.filter(([u]: any[]) => u === '/repos').at(-1)![1].params).toEqual({ page: 1, size: 50, q: 'alpha' })
    expect(radios()).toHaveLength(1) // alpha-core only
    expect(radios()[0].element.closest('label')!.textContent).toContain('alpha-core')
  })

  it('confirm passes the id and defaults baseBranch from the picked repo; dispatch payload is byte-equal', async () => {
    const w = await mountPage()
    await gotoStep2(w)
    await pickRepo(w, 'alpha-core')
    expect(w.findAll('dialog[open]')).toHaveLength(0) // picker closed after confirm
    // step-2 summary shows the picked repo; branch defaulted from its default_branch
    expect(w.text()).toContain('alpha-core')
    const branch = w.find('input[placeholder="develop"]')
    expect((branch.element as HTMLInputElement).value).toBe('develop')
    // step 3: executor radio → step 4 → confirm modal → dispatch
    await btn(w, '下一步').trigger('click')
    await flushPromises()
    await pickExecutor(w)
    await btn(w, '下一步').trigger('click')
    await flushPromises()
    await btn(w, '确认下发').trigger('click') // opens the AppModal
    await flushPromises()
    const confirmBtn = picker(w).findAll('button').find((b) => b.text() === '确认下发')! // stacked confirm modal
    await confirmBtn.trigger('click')
    await flushPromises()
    // REGRESSION GUARD: exact pre-replacement POST body — same keys, same values, nothing
    // extra sneaks in from the picker swap
    expect(apiPost.mock.calls.filter(([u]: any[]) => u === '/pipelines')).toHaveLength(1)
    expect(apiPost.mock.calls[0][1]).toEqual({
      feature_id: 1,
      repo_id: 1,
      base_branch: 'develop',
      executor: 'local',
      spec_version: 2,
    })
    expect(routerMock.push).toHaveBeenCalledWith('/projects/P0001/pipelines/PL0009')
  })

  it('picker cancel restores the prior selection: summary/branch unchanged, payload keeps the confirmed id', async () => {
    const w = await mountPage()
    await gotoStep2(w)
    await pickRepo(w, 'alpha-core') // confirmed repo 1
    // reopen, pick another, then CANCEL — the confirmed selection must stand
    await btn(w, '更换代码库').trigger('click')
    await flushPromises()
    const beta = picker(w).findAll('input[type="radio"]').find(
      (i) => (i.element.closest('label')?.textContent || '').includes('beta-pay'),
    )!
    await beta.setValue(true)
    await picker(w).findAll('button').find((b) => b.text() === '取消')!.trigger('click')
    await flushPromises()
    expect(w.findAll('dialog[open]')).toHaveLength(0)
    expect(w.text()).toContain('alpha-core') // summary unchanged
    expect((w.find('input[placeholder="develop"]').element as HTMLInputElement).value).toBe('develop') // branch unchanged
    // walk to dispatch: the payload still carries the confirmed repo id
    await btn(w, '下一步').trigger('click')
    await flushPromises()
    await pickExecutor(w)
    await btn(w, '下一步').trigger('click')
    await flushPromises()
    await btn(w, '确认下发').trigger('click')
    await flushPromises()
    await picker(w).findAll('button').find((b) => b.text() === '确认下发')!.trigger('click')
    await flushPromises()
    expect(apiPost.mock.calls[0][1].repo_id).toBe(1)
    expect(apiPost.mock.calls[0][1].base_branch).toBe('develop')
  })
})

describe('ImplementationNew step2 — picker project facet wired (final review I3)', () => {
  it('>1 projects renders the all-projects option + options; a project refetches with project_id; all-projects omits it', async () => {
    // 1 P1 row + 2 P2 rows (repoFull defaults to P1; P2 rows override project fields)
    reposPool = [
      repoFull(1, 'alpha-core', 'develop'),
      repoFull(6, 'zeta-edge', 'main', { project_id: 2, project_name: 'P2' }),
      repoFull(7, 'eta-p2', 'trunk', { project_id: 2, project_name: 'P2' }),
    ]
    const w = await mountPage()
    await gotoStep2(w)
    await btn(w, '选择代码库').trigger('click')
    await flushPromises()
    // the facet select renders inside the picker (projects fed via the useProject store)
    const sel = picker(w).find('select')
    expect(sel.exists()).toBe(true)
    expect(sel.findAll('option').map((o) => o.text())).toEqual(['全部项目', 'P1', 'P2'])
    const radios = () => picker(w).findAll('input[type="radio"]')
    expect(radios()).toHaveLength(3) // all-projects default: every row
    await sel.setValue('2')
    await flushPromises()
    expect(apiGet.mock.calls.filter(([u]: any[]) => u === '/repos').at(-1)![1].params).toEqual({ page: 1, size: 50, project_id: 2 })
    expect(radios()).toHaveLength(2) // only P2's rows
    expect(radios()[0].element.closest('label')!.textContent).toContain('zeta-edge')
    await sel.setValue('0') // all-projects = 0 → omitted, never sent as project_id=0
    await flushPromises()
    expect(apiGet.mock.calls.filter(([u]: any[]) => u === '/repos').at(-1)![1].params).toEqual({ page: 1, size: 50 })
    expect(radios()).toHaveLength(3)
  })
})

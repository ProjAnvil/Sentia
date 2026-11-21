// @vitest-environment jsdom
// permissions.matrix.spec.ts — the per-group CRUD affordance matrix, mirroring the
// backend seed semantics (internal/store/store.go) through the REAL pages/dialogs
// with api/http mocked. The frontend contract under test (disabled-semantics matrix):
//   - a role WITHOUT the write action sees the entry as a DeniedButton: aria-disabled
//     + btn-disabled visual, click swallowed with the rbacDeniedText warning toast,
//     and ZERO mutating api calls (the handler never runs, the dialog never opens);
//   - a role WITH the action gets a plain enabled button whose write path fires the
//     real POST (proving the affordance is wired, not just styled);
//   - grantedActions=null forces can()'s groups×matrix fallback branch (the
//     pre-/auth/me-load state): an explicit false seed row (operations
//     feature:write=false) must still deny there.
// The user fixtures ride src/testing/rbac.ts (the store.go seed mirror), so the
// per-role expectations below are exactly the server's enforcement table.
import { describe, it, expect, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'
import { SEED_MATRIX, grantedFor, asUser, type MockUserOptions } from '../../testing/rbac'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
// MarkdownEditor lazily imports the real Vditor bundle — too heavy for jsdom and not
// what these specs exercise. Stub it with a v-model textarea (the model contract is
// covered by MarkdownEditor.spec.ts against the mocked Vditor constructor).
vi.mock('../../ui/MarkdownEditor.vue', () => ({
  default: {
    name: 'MarkdownEditor',
    props: ['modelValue', 'assetCtx', 'minHeight', 'testid'],
    emits: ['update:modelValue'],
    template: '<textarea class="md-editor-stub" :data-testid="testid" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)"></textarea>',
  },
}))
// vue-router: hoisted mutable route/router (Defects.page.spec precedent)
const routeMock = vi.hoisted(() => ({ params: {} as Record<string, string>, query: {} as Record<string, string> }))
const routerMock = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({
  useRoute: () => routeMock,
  useRouter: () => routerMock,
  RouterLink: { props: ['to'], template: '<a><slot /></a>' },
  RouterView: { template: '<div />' },
}))

import { api } from '../../api/http'
import { toasts } from '../../ui/feedback'
import { rbacDeniedText } from '../../ui/labels'
import { useAuth } from '../../stores/auth'
import Defects from '../Defects.vue'
import Features from '../Features.vue'
import TestCases from '../TestCases.vue'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPost = api.post as unknown as ReturnType<typeof vi.fn>

// jsdom shims (Defects.page.spec precedent)
beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
  Element.prototype.scrollIntoView = function () {}
})

// ---------- Fixtures: enough list data for every page to render its content state ----------
const defectRow = (id: number) => ({
  id, title: `defect-${id}`, key: `D-000${id}`, severity: 'major', status: 'open', source: 'manual',
  feature_id: 1, feature_title: 'F1', repo_id: 0, repo_name: '',
})
const featureRow = (id: number) => ({
  id, title: `feat-${id}`, key: `F-000${id}`, project_id: 1, project_name: 'P1', state: 'draft',
  sprint_name: '', created_by: 'qa',
})
const caseRow = (id: number) => ({
  id, key: `TC-000${id}`, title: `case-${id}`, requirement_title: '', result: '', env_runtime: '',
})

function apiGetImpl(url: string, cfg?: any) {
  const params = cfg?.params || {}
  // /defects rides both shapes: the page's paginated envelope (page present) and the
  // legacy bare array (key resolution fetches without pagination params)
  if (url === '/defects') {
    if (params.page) {
      const items = [defectRow(1), defectRow(2), defectRow(3)]
      return Promise.resolve({ data: { items, total: items.length, page: params.page, size: params.size || 20 } })
    }
    return Promise.resolve({ data: [defectRow(1), defectRow(2), defectRow(3)] })
  }
  if (url === '/features') return Promise.resolve({ data: [featureRow(1), featureRow(2)] })
  if (url.startsWith('/features/') && url.endsWith('/requirements')) return Promise.resolve({ data: [] })
  if (url === '/test-cases') return Promise.resolve({ data: [caseRow(12)] })
  if (url === '/projects') return Promise.resolve({ data: [{ id: 1, key: 'P0001', name: 'P1' }] })
  if (url === '/sprints') return Promise.resolve({ data: [] })
  if (url === '/repos') return Promise.resolve({ data: [] })
  return Promise.resolve({ data: [] })
}

// Land the mock user the way fetchMe would (seed-mirror state), then mount the real page
function mountAs(user: MockUserOptions, component: any): VueWrapper<any> {
  apiGet.mockImplementation(apiGetImpl as any)
  apiPost.mockResolvedValue({ data: {} })
  const pinia = createPinia()
  setActivePinia(pinia)
  asUser(useAuth(), user)
  return mount(component, { global: { plugins: [i18n, pinia] } })
}

const buttonByText = (w: VueWrapper<any>, text: string) =>
  w.findAll('button').find((b) => b.text() === text)!
const toastLines = () => toasts.map((x) => `${x.type}:${x.msg}`)

beforeEach(() => {
  vi.clearAllMocks()
  toasts.splice(0, toasts.length) // real feedback module (DeniedButton.spec precedent)
  localStorage.clear()
  routeMock.query = {}
  routeMock.params = {}
})

describe('seed mirror sanity (harness contract)', () => {
  it('mirrors the explicit-false and absent-row semantics the specs below rely on', () => {
    // explicit false rows must exist as false (not be missing) — can() denies either way,
    // but the mirror keeps the server's shape honest
    expect(SEED_MATRIX).toContainEqual({ role: 'operations', action: 'feature:write', allowed: false })
    expect(SEED_MATRIX).toContainEqual({ role: 'product', action: 'entity:write', allowed: false })
    // defect:write is absent for product/operations (denied by default), granted to testing/development
    expect(grantedFor('product')).not.toContain('defect:write')
    expect(grantedFor('operations')).not.toContain('defect:write')
    expect(grantedFor('testing')).toContain('defect:write')
    expect(grantedFor('development')).toContain('defect:write')
    // testcase:write reaches QA/DEV but not PM
    expect(grantedFor('testing')).toContain('testcase:write')
    expect(grantedFor('product')).not.toContain('testcase:write')
  })
})

describe('Defects page — defect:write affordance per group', () => {
  it('PM (product): create-defect denied — aria-disabled, click warns via toast, ZERO POST calls', async () => {
    const w = mountAs({ role: 'product', id: 11, name: 'PM' }, Defects)
    await flushPromises()
    const create = buttonByText(w, '新建缺陷')
    expect(create.attributes('aria-disabled')).toBe('true')
    expect(create.classes()).toContain('btn-disabled')
    expect(create.attributes('title')).toBe(rbacDeniedText(['defect:write']))

    await create.trigger('click')
    // denied click: the explaining warning toast fires and the handler never runs
    expect(toastLines()).toContain(`warning:${rbacDeniedText(['defect:write'])}`)
    expect(apiPost).not.toHaveBeenCalled() // ZERO mutating calls
    expect(w.find('dialog[open]').exists()).toBe(false) // the create dialog never opened
    w.unmount()
  })

  it('QA (testing): create enabled — filling the dialog and submitting fires POST /defects', async () => {
    const w = mountAs({ role: 'testing', id: 22, name: 'QA' }, Defects)
    await flushPromises()
    const create = buttonByText(w, '新建缺陷')
    expect(create.attributes('aria-disabled')).toBeUndefined()

    await create.trigger('click')
    await flushPromises()
    expect(w.find('dialog[open]').exists()).toBe(true)
    // fill the required trio: title + severity + feature (repo optional, defaults 0)
    const dlg = w.find('dialog')
    await dlg.find('input').setValue('payment callback lost on timeout')
    const selects = dlg.findAll('select')
    await selects[0].setValue('major') // severity
    await selects[1].setValue('1') // feature (numeric option value)
    await buttonByText(w, '创建').trigger('click')
    await flushPromises()

    expect(apiPost).toHaveBeenCalledTimes(1)
    expect(apiPost).toHaveBeenCalledWith('/defects', {
      title: 'payment callback lost on timeout',
      severity: 'major',
      feature_id: 1,
      repo_id: 0,
      description: '',
      preconditions: '',
      steps: '',
      expected: '',
    })
    w.unmount()
  })

  it('DEV (development): create enabled — the dialog opens with no denial toast', async () => {
    const w = mountAs({ role: 'development', id: 33, name: 'DEV' }, Defects)
    await flushPromises()
    const create = buttonByText(w, '新建缺陷')
    expect(create.attributes('aria-disabled')).toBeUndefined()
    expect(create.classes()).not.toContain('btn-disabled')
    await create.trigger('click')
    await flushPromises()
    expect(w.find('dialog[open]').exists()).toBe(true)
    expect(toastLines()).toEqual([]) // no denial warning
    w.unmount()
  })
})

describe('Features page — feature:write affordance per group', () => {
  it('OPS (operations, explicit feature:write=false): create + kickoff denied, zero POST', async () => {
    const w = mountAs({ role: 'operations', id: 44, name: 'OPS' }, Features)
    await flushPromises()
    const create = buttonByText(w, '新建功能')
    const kickoff = buttonByText(w, '上传 PRD 开工')
    // both write entries carry the denial expression
    for (const btn of [create, kickoff]) {
      expect(btn.attributes('aria-disabled')).toBe('true')
      expect(btn.classes()).toContain('btn-disabled')
    }
    expect(create.attributes('title')).toBe(rbacDeniedText(['feature:write']))

    await create.trigger('click')
    await kickoff.trigger('click')
    expect(toastLines()).toContain(`warning:${rbacDeniedText(['feature:write'])}`)
    expect(apiPost).not.toHaveBeenCalled() // ZERO mutating calls
    expect(w.find('dialog[open]').exists()).toBe(false)
    w.unmount()
  })

  it('PM (product): create allowed — the dialog opens with no denial toast', async () => {
    const w = mountAs({ role: 'product', id: 11, name: 'PM' }, Features)
    await flushPromises()
    const create = buttonByText(w, '新建功能')
    expect(create.attributes('aria-disabled')).toBeUndefined()
    await create.trigger('click')
    await flushPromises()
    expect(w.find('dialog[open]').exists()).toBe(true)
    expect(toastLines()).toEqual([])
    w.unmount()
  })
})

describe('TestCaseDialog — testcase:write affordance per group', () => {
  // The dialog itself is deliberately unguarded (disabled-semantics matrix: the gate is
  // the host toolbar's DeniedButton), so the PM/QA pair rides the real TestCases page
  // with the REAL TestCaseDialog child — the CasesTab.spec stub is not used here.
  it('PM (product): save path denied — create entry aria-disabled, dialog never opens, zero POST', async () => {
    const w = mountAs({ role: 'product', id: 11, name: 'PM' }, TestCases)
    await flushPromises()
    const create = buttonByText(w, '新建用例')
    expect(create.attributes('aria-disabled')).toBe('true')
    expect(create.attributes('title')).toBe(rbacDeniedText(['testcase:write']))

    await create.trigger('click')
    expect(toastLines()).toContain(`warning:${rbacDeniedText(['testcase:write'])}`)
    expect(w.find('dialog[open]').exists()).toBe(false) // TestCaseDialog never mounted open
    expect(apiPost).not.toHaveBeenCalled()
    w.unmount()
  })

  it('QA (testing): save path allowed — dialog opens, feature+title submit fires POST /test-cases', async () => {
    const w = mountAs({ role: 'testing', id: 22, name: 'QA' }, TestCases)
    await flushPromises()
    const create = buttonByText(w, '新建用例')
    expect(create.attributes('aria-disabled')).toBeUndefined()

    await create.trigger('click')
    await flushPromises()
    expect(w.find('dialog[open]').exists()).toBe(true)
    const dlg = w.find('dialog')
    // feature select (required) then title (required); requirement stays 0 = none
    await dlg.find('select').setValue('1')
    await dlg.find('input').setValue('balance query happy path')
    await buttonByText(w, '创建').trigger('click')
    await flushPromises()

    expect(apiPost).toHaveBeenCalledTimes(1)
    expect(apiPost).toHaveBeenCalledWith('/test-cases', {
      feature_id: 1,
      requirement_id: 0,
      title: 'balance query happy path',
      preconditions: '',
      steps: '',
      expected: '',
    })
    w.unmount()
  })
})

describe('can() fallback branch — grantedActions=null walks groups×matrix', () => {
  it('ops user with grantedActions=null is still denied feature:write on the write path', async () => {
    const pinia = createPinia()
    setActivePinia(pinia)
    const auth = useAuth()
    asUser(auth, { role: 'operations', id: 44, name: 'OPS' })
    auth.grantedActions = null // /matrix landed, granted_actions missing → fallback branch

    // store level: the fallback consults the seed rows (read granted, write explicitly false)
    expect(auth.can('feature:read')).toBe(true)
    expect(auth.can('feature:write')).toBe(false)

    // write path level: the Features create entry stays denied, zero POST
    apiGet.mockImplementation(apiGetImpl as any)
    apiPost.mockResolvedValue({ data: {} })
    const w = mount(Features, { global: { plugins: [i18n, pinia] } })
    await flushPromises()
    const create = buttonByText(w, '新建功能')
    expect(create.attributes('aria-disabled')).toBe('true')
    await create.trigger('click')
    expect(toastLines()).toContain(`warning:${rbacDeniedText(['feature:write'])}`)
    expect(apiPost).not.toHaveBeenCalled()
    w.unmount()
  })
})

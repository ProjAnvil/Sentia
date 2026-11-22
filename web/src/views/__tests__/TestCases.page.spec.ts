// @vitest-environment jsdom
// TestCases.page.spec.ts — 2026-11-22 ruling: clicking a case ROW opens the read-only
// detail panel (right DetailPanel) with ?case=<key> synced into the address bar, so a
// case view is shareable like ?release=. Pins the page contract:
//   - row click (and Enter) opens the panel + mirrors ?case=<key> via router.replace;
//   - interactive cells (edit/pass/fail buttons, dropdown) never trigger the panel —
//     the closest() guard, because DeniedButton's declared-emits fallthrough makes a
//     .stop modifier on the handler useless against real event bubbling;
//   - closing the panel drops ?case= (other query params preserved);
//   - a shared deep link (?case=TC0002) opens the panel once the list lands;
//   - the panel's edit entry opens the shared TestCaseDialog with that case id.
// DetailPanel teleports to <body>, so the panel assertions reach through jsdom's shared
// document via DOMWrapper (the page wrapper cannot see teleported content).
import { describe, it, expect, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises, DOMWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import zh from '../../i18n/zh-CN'

// jsdom shim (Features.page.spec precedent): AppModal's open watcher calls showModal
beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
vi.mock('../../ui/feedback', () => ({ toast: vi.fn(), confirmDialog: vi.fn(async () => true) }))
const routeMock = vi.hoisted(() => ({ params: {}, query: {} as Record<string, string> }))
const routerMock = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => routeMock, useRouter: () => routerMock }))

import { api } from '../../api/http'
import TestCases from '../TestCases.vue'
import { useAuth } from '../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>

const caseRow = (id: number, over: Record<string, any> = {}) => ({
  id,
  key: `TC000${id}`,
  title: `case-${id}`,
  feature_id: 1,
  requirement_id: 0,
  requirement_title: '',
  system_requirement_title: '',
  preconditions: '已登录柜员',
  steps: '1. 查询余额\n2. 校验币种',
  expected: '返回可用余额',
  env_runtime: 'java21',
  result: '',
  created_at: '2026-11-22T10:00:00Z',
  ...over,
})

function mountPage() {
  apiGet.mockImplementation((url: string) => {
    if (url === '/test-cases') return Promise.resolve({ data: [caseRow(1), caseRow(2, { result: 'pass' })] })
    return Promise.resolve({ data: [] })
  })
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { is_admin: true }
  return mount(TestCases, { global: { plugins: [i18n, pinia] }, attachTo: document.body })
}

const rows = (w: ReturnType<typeof mount>) => w.findAll('tbody tr')
const detailBody = () => {
  const el = document.querySelector('[data-testid="case-detail-body"]')
  return el ? new DOMWrapper(el) : undefined
}
// the case title rides the panel header (DetailPanel :title), not the body slot
const detailTitle = () => document.querySelector('[data-testid="detail-panel"] h3')?.textContent || ''

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  routeMock.query = {}
  document.body.innerHTML = ''
})

describe('TestCases — row click → detail panel + ?case= URL sync', () => {
  it('row click opens the panel with the row content and mirrors ?case=<key>', async () => {
    const w = await mountPage()
    await flushPromises()
    await rows(w)[1].trigger('click')
    await flushPromises()
    // panel visible with the clicked row's content (read-only view, no dialog needed)
    const body = detailBody()
    expect(body).toBeTruthy()
    expect(detailTitle()).toBe('case-2')
    expect(body!.text()).toContain('1. 查询余额')
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { case: 'TC0002' } })
    w.unmount()
  })

  it('clicks on action buttons never open the panel (closest() guard)', async () => {
    const w = await mountPage()
    await flushPromises()
    await rows(w)[0].find('button').trigger('click') // the row's first button is Edit
    await flushPromises()
    expect(detailBody()).toBeUndefined()
    expect(routerMock.replace).not.toHaveBeenCalled()
    w.unmount()
  })

  it('closing the panel drops ?case= while preserving foreign query params', async () => {
    routeMock.query = { case: 'TC0001' }
    const w = await mountPage()
    await flushPromises() // deep link opened the panel on list arrival
    expect(detailTitle()).toBe('case-1')
    routeMock.query = { case: 'TC0001', keyword: 'x' }
    const closeBtn = document.querySelector('[data-testid="detail-panel-close"]')!
    await new DOMWrapper(closeBtn).trigger('click')
    await flushPromises()
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { keyword: 'x' } })
    w.unmount()
  })

  it('Enter on a focused row opens the panel too (keyboard parity)', async () => {
    const w = await mountPage()
    await flushPromises()
    await rows(w)[0].trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(detailBody()).toBeTruthy()
    w.unmount()
  })

  it('panel edit entry opens the shared TestCaseDialog with that case id', async () => {
    const w = await mountPage()
    await flushPromises()
    await rows(w)[0].trigger('click')
    await flushPromises()
    const editBtn = detailBody()!.findAll('button').find((b) => b.text() === '编辑')
    expect(editBtn).toBeTruthy()
    await editBtn!.trigger('click')
    await flushPromises()
    expect(w.findComponent({ name: 'TestCaseDialog' }).props('caseId')).toBe(1)
    w.unmount()
  })
})

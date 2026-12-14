// @vitest-environment jsdom
// TestCases.page.spec.ts — pins two contracts:
//   A. row click (and Enter) opens the read-only detail panel with ?case=<key>
//      URL sync (2026-11-22 ruling);
//   B. selection-based write actions (2026-12-07 PM + UIUX ruling): rows carry
//      ZERO action buttons, selection is current-page only, the header is
//      tri-state, Shift+click / Escape work, and pass / fail / delete run as a
//      serial queue with partial-failure reporting.
// DetailPanel teleports to <body>, so panel assertions reach through jsdom's
// shared document via DOMWrapper (the page wrapper cannot see teleported content).
import { describe, it, expect, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises, DOMWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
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
import { toast, confirmDialog } from '../../ui/feedback'
import TestCases from '../TestCases.vue'
import DataTable from '../../ui/DataTable.vue'
import { useAuth } from '../../stores/auth'

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })
const apiGet = api.get as unknown as ReturnType<typeof vi.fn>
const apiPut = api.put as unknown as ReturnType<typeof vi.fn>
const apiDelete = api.delete as unknown as ReturnType<typeof vi.fn>
const toastMock = toast as unknown as ReturnType<typeof vi.fn>
const confirmMock = confirmDialog as unknown as ReturnType<typeof vi.fn>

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

function mountPage(rows: any[] = [caseRow(1), caseRow(2, { result: 'pass' })], canWrite = true) {
  apiGet.mockImplementation((url: string) => {
    if (url === '/test-cases') return Promise.resolve({ data: rows })
    return Promise.resolve({ data: [] })
  })
  apiPut.mockResolvedValue({ data: {} })
  apiDelete.mockResolvedValue({ data: {} })
  const pinia = createPinia()
  setActivePinia(pinia)
  const auth = useAuth()
  auth.user = { is_admin: canWrite }
  auth.grantedActions = canWrite ? ['testcase:write'] : []
  return mount(TestCases, { global: { plugins: [i18n, pinia], stubs: {
    RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' },
  } }, attachTo: document.body })
}

const rows = (w: ReturnType<typeof mount>) => w.findAll('tbody tr')
const rowBoxes = (w: ReturnType<typeof mount>) => w.findAll('tbody input[type="checkbox"]')
const selectAll = (w: ReturnType<typeof mount>) => w.find('thead input[type="checkbox"]')
const bulkBar = (w: ReturnType<typeof mount>) => w.find('[data-testid="bulk-action-bar"]')
const barButton = (w: ReturnType<typeof mount>, text: string) =>
  bulkBar(w).findAll('button').find((b) => b.text().trim() === text)
const detailBody = () => {
  const el = document.querySelector('[data-testid="case-detail-body"]')
  return el ? new DOMWrapper(el) : undefined
}
const detailTitle = () => document.querySelector('[data-testid="detail-panel"] h3')?.textContent || ''

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  routeMock.query = {}
  document.body.innerHTML = ''
})

describe('TestCases — row click → detail panel + ?case= URL sync', () => {
  it('links the title to the standalone case without opening the panel or toggling selection', async () => {
    const w = mountPage([caseRow(1), caseRow(2, { key: '' })])
    await flushPromises()
    const title = rows(w)[0].get('a')
    expect(title.attributes('href')).toBe('/test-cases/TC0001')
    expect(rows(w)[1].get('a').attributes('href')).toBe('/test-cases/2')
    await title.trigger('keydown', { key: 'Enter' })
    title.element.addEventListener('click', e => e.preventDefault())
    await title.trigger('click')
    expect(detailBody()).toBeUndefined()
    expect(bulkBar(w).exists()).toBe(false)
    w.unmount()
  })

  it('row click opens the panel with the row content and mirrors ?case=<key>', async () => {
    const w = await mountPage()
    await flushPromises()
    await rows(w)[1].trigger('click')
    await flushPromises()
    const body = detailBody()
    expect(body).toBeTruthy()
    expect(detailTitle()).toBe('case-2')
    expect(body!.text()).toContain('1. 查询余额')
    expect(routerMock.replace).toHaveBeenLastCalledWith({ query: { case: 'TC0002' } })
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

describe('TestCases — selection replaces per-row action buttons', () => {
  it('rows have zero buttons; the named checkbox toggles selection without opening the panel', async () => {
    const w = await mountPage()
    await flushPromises()
    expect(rows(w)[0].findAll('button')).toHaveLength(0)
    expect(bulkBar(w).exists()).toBe(false)
    const box = rowBoxes(w)[0]
    expect(box.attributes('aria-label')).toContain('case-1')
    await box.trigger('click')
    await flushPromises()
    expect(detailBody()).toBeUndefined()
    expect(routerMock.replace).not.toHaveBeenCalled()
    expect(bulkBar(w).text()).toContain('已选 1')
    expect(rows(w)[0].attributes('data-selected')).toBeDefined()
    w.unmount()
  })

  it('header select-all is tri-state and clear selection empties it', async () => {
    const w = await mountPage()
    await flushPromises()
    await rowBoxes(w)[0].trigger('click')
    expect(selectAll(w).attributes('aria-checked')).toBe('mixed')
    expect((selectAll(w).element as HTMLInputElement).indeterminate).toBe(true)
    await selectAll(w).trigger('click')
    expect(selectAll(w).attributes('aria-checked')).toBe('true')
    expect(bulkBar(w).text()).toContain('已选 2')
    await barButton(w, '清除选择')!.trigger('click')
    expect(bulkBar(w).exists()).toBe(false)
    expect(selectAll(w).attributes('aria-checked')).toBe('false')
    w.unmount()
  })

  it('Shift+click selects a contiguous range on the current page', async () => {
    const w = await mountPage([caseRow(1), caseRow(2), caseRow(3)])
    await flushPromises()
    await rowBoxes(w)[0].trigger('click')
    await rowBoxes(w)[2].trigger('click', { shiftKey: true })
    expect(bulkBar(w).text()).toContain('已选 3')
    w.unmount()
  })

  it('Escape clears the selection', async () => {
    const w = await mountPage()
    await flushPromises()
    await selectAll(w).trigger('click')
    expect(bulkBar(w).exists()).toBe(true)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()
    expect(bulkBar(w).exists()).toBe(false)
    w.unmount()
  })

  it('a page turn or a keyword change clears hidden selections', async () => {
    const w = await mountPage()
    await flushPromises()
    await selectAll(w).trigger('click')
    const table = w.findComponent(DataTable)
    table.vm.$emit('update:page', 2)
    await nextTick()
    expect(bulkBar(w).exists()).toBe(false)

    await selectAll(w).trigger('click')
    table.vm.$emit('update:keyword', 'case-2')
    await nextTick()
    expect(bulkBar(w).exists()).toBe(false)
    w.unmount()
  })

  it('edit requires exactly one selected row and opens that row dialog', async () => {
    const w = await mountPage()
    await flushPromises()
    await selectAll(w).trigger('click')
    expect(barButton(w, '编辑')!.attributes('disabled')).toBeDefined()
    expect(bulkBar(w).text()).toContain('编辑仅支持选择 1 个用例')
    await rowBoxes(w)[0].trigger('click')
    expect(barButton(w, '编辑')!.attributes('disabled')).toBeUndefined()
    await barButton(w, '编辑')!.trigger('click')
    await flushPromises()
    expect(w.findComponent({ name: 'TestCaseDialog' }).props('caseId')).toBe(2)
    w.unmount()
  })
})

describe('TestCases — serial bulk writes', () => {
  it('mark-passed issues one PUT per row and reports the summary', async () => {
    const w = await mountPage()
    await flushPromises()
    await selectAll(w).trigger('click')
    await barButton(w, '标记通过')!.trigger('click')
    await flushPromises()
    expect(apiPut).toHaveBeenCalledTimes(2)
    expect(apiPut).toHaveBeenCalledWith('/test-cases/1', expect.objectContaining({ result: 'pass' }))
    expect(apiPut).toHaveBeenCalledWith('/test-cases/2', expect.objectContaining({ result: 'pass' }))
    expect(toastMock).toHaveBeenCalledWith(expect.stringContaining('已将 2 个用例标记为通过'), 'success')
    expect(bulkBar(w).exists()).toBe(false)
    w.unmount()
  })

  it('delete confirms with a danger dialog, reports partial failure and keeps failed rows selected', async () => {
    const w = await mountPage()
    await flushPromises()
    apiDelete.mockImplementation((url: string) =>
      url.includes('/test-cases/2') ? Promise.reject(new Error('boom')) : Promise.resolve({ data: {} }),
    )
    await selectAll(w).trigger('click')
    await barButton(w, '删除')!.trigger('click')
    await flushPromises()
    expect(confirmMock).toHaveBeenCalledWith(
      expect.stringContaining('2 个测试用例'),
      '批量删除测试用例',
      expect.objectContaining({ tone: 'danger' }),
    )
    expect(apiDelete).toHaveBeenCalledTimes(2)
    expect(toastMock).toHaveBeenCalledWith(expect.stringContaining('失败 1 个'), 'warning')
    expect(bulkBar(w).text()).toContain('已选 1')
    w.unmount()
  })
})

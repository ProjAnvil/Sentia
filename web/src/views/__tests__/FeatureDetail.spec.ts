// @vitest-environment jsdom
// FeatureDetail.spec.ts (knowledge-archive T8 smoke): the records tab exists in the B1 tablist
// with fd.tabRecords resolved (delivery-archive label, not the raw key), switching renders the T7 ArchiveTab
// (self-fetching /features/:id/records), and a card click opens the T8 record modal with lazy
// full content. Heavy tab interactions stay in e2e; api/http is mocked (T7 pattern) so the real
// featureRecords module still runs. The dialog shim mirrors ArchiveRecordModal.spec.ts (jsdom
// ships no dialog.showModal).
import { describe, expect, it, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import { defineComponent, h } from 'vue'
import zh from '../../i18n/zh-CN'

vi.mock('../../api/http', () => ({
  api: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  errMsg: vi.fn((e: any) => e?.response?.data?.error || e?.message || 'api error'),
}))
// Mutable route state: the deep-link tests below plant ?run= / ?tab&sr= queries before
// mount; the component must consume them once the page data lands (§9.4 / P1-7).
const routeMock = vi.hoisted(() => ({ params: { pkey: 'P0001', fkey: 'F0007' }, query: {} as Record<string, string> }))
const routerMock = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({
  useRoute: () => routeMock,
  useRouter: () => routerMock,
  // Route-level dirty guard (UIUX-G closeout) registers through this hook in setup
  onBeforeRouteLeave: () => {},
}))

import FeatureDetail from '../FeatureDetail.vue'
import { api } from '../../api/http'
import { useAuth } from '../../stores/auth'

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh } })

const LIST_RECORD = {
  id: 2,
  source_type: 'frozen_spec',
  title: '对公账户余额查询 spec 冻结 v2',
  created_at: '2026-11-11 10:00',
  indexed_at: '2026-11-11 10:05',
}
const DETAIL = { ...LIST_RECORD, content: '# 对公账户余额查询 spec v2\n\n全文正文。' }

beforeEach(() => {
  vi.clearAllMocks()
  routeMock.query = {}
  ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((path: string) => {
    // human-key cutover: (pkey, fkey) route resolution rides the real entityKeys — the
    // projects option list and the project-filtered features list must answer
    if (path === '/projects') return Promise.resolve({ data: [{ id: 1, key: 'P0001', name: '核心系统' }] })
    if (path === '/features') return Promise.resolve({ data: [{ id: 7, key: 'F0007', project_id: 1 }] })
    if (path === '/features/7')
      return Promise.resolve({
        data: { id: 7, key: 'F0007', title: '对公账户余额查询', state: 'draft', project_id: 1, project_name: '核心系统', iteration_id: 0, description: '描述' },
      })
    if (path === '/features/7/records') return Promise.resolve({ data: { records: [LIST_RECORD] } })
    if (path === '/features/7/records/2') return Promise.resolve({ data: DETAIL })
    // runs/requirements/artifacts/specs/repos/system-requirements/sprints fallback
    return Promise.resolve({ data: [] })
  })
})

// vue-router is module-mocked, so <router-link> would stay unresolved (render-function stub,
// no template compiler needed)
const RouterLinkStub = defineComponent({
  name: 'RouterLink',
  props: { to: [String, Object] },
  setup(_, { slots }) {
    return () => h('a', {}, slots.default?.())
  },
})

function mountDetail() {
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuth().user = { id: 1, is_admin: true } // can() passes; write affordances enabled
  return mount(FeatureDetail, {
    global: { plugins: [i18n, pinia], components: { RouterLink: RouterLinkStub } },
  })
}

function recordsTab(w: ReturnType<typeof mountDetail>) {
  return w.findAll('[role="tab"]').find((b) => b.text() === '交付档案')
}

describe('FeatureDetail records tab (T8 smoke)', () => {
  it('tablist carries the records tab with fd.tabRecords resolved', async () => {
    const w = mountDetail()
    await flushPromises()
    const tab = recordsTab(w)
    expect(tab).toBeDefined()
    expect(tab!.attributes('role')).toBe('tab')
    // i18n resolution smoke: the zh dictionary value, never the raw key
    expect(tab!.text()).not.toContain('fd.tabRecords')
  })

  it('switching to records renders ArchiveTab; card click opens the record modal with content', async () => {
    const w = mountDetail()
    await flushPromises()
    await recordsTab(w)!.trigger('click')
    await flushPromises()
    expect(w.find('[data-testid="archive-tab"]').exists()).toBe(true)
    expect(api.get).toHaveBeenCalledWith('/features/7/records', { _silent: true })

    await w.find('[data-testid="archive-record-2"]').trigger('click')
    await flushPromises()
    expect(api.get).toHaveBeenCalledWith('/features/7/records/2', { _silent: true })
    expect(w.find('[data-testid="archive-record-content"]').element.textContent).toBe(DETAIL.content)
  })
})

// Deep-link contracts (batch3 task E step 2 characterization): ?run= and ?tab&sr= may
// arrive before the data is ready; consumption must live at the shell layer and fire
// once applyPage lands. These pin the behavior before the useFeatureDetail extraction.
describe('FeatureDetail deep links', () => {
  it('?tab=sysreq&sr= preselects the sysreq tab and consumes the query once data lands', async () => {
    // sr SR0099 matches no shard group: the group switch is skipped, but the tab lands and the query is still consumed
    routeMock.query = { tab: 'sysreq', sr: 'SR0099' }
    const w = mountDetail()
    await flushPromises()
    const sysreqTab = w.findAll('[role="tab"]').find((b) => b.text() === '系统需求')
    expect(sysreqTab).toBeDefined()
    expect(sysreqTab!.attributes('aria-selected')).toBe('true')
    expect(routerMock.replace).toHaveBeenCalledWith({ query: {} })
    w.unmount()
  })

  it('?sr=<existing shard> switches the spec view onto that group and lands its newest version', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((path: string) => {
      if (path === '/projects') return Promise.resolve({ data: [{ id: 1, key: 'P0001', name: '核心系统' }] })
      if (path === '/features') return Promise.resolve({ data: [{ id: 7, key: 'F0007', project_id: 1 }] })
      if (path === '/features/7/system-requirements')
        return Promise.resolve({ data: [{ id: 3, key: 'SR0003', repo_id: 1, repo_name: 'core-banking', title: '余额查询分片' }] })
      if (path === '/features/7/specs')
        return Promise.resolve({
          data: [
            { version: 2, content: 'shard-body-v2', frozen: true, system_requirement_id: 3, repo_id: 1, repo_name: 'core-banking', title: '余额查询分片' },
            { version: 1, content: 'shard-body-v1', frozen: false, system_requirement_id: 3, repo_id: 1, repo_name: 'core-banking', title: '余额查询分片' },
          ],
        })
      return Promise.resolve({ data: [] })
    })
    routeMock.query = { sr: 'SR0003' }
    const w = mountDetail()
    await flushPromises()
    // group switch → syncSpecView lands the newest version's content
    expect(w.find('pre.text-xs').text()).toContain('shard-body-v2')
    expect(routerMock.replace).toHaveBeenCalledWith({ query: {} })
    w.unmount()
  })

  it('?run= deep-links the active run and clears the query once data lands', async () => {
    ;(api.get as ReturnType<typeof vi.fn>).mockImplementation((path: string) => {
      if (path === '/projects') return Promise.resolve({ data: [{ id: 1, key: 'P0001', name: '核心系统' }] })
      if (path === '/features') return Promise.resolve({ data: [{ id: 7, key: 'F0007', project_id: 1 }] })
      if (path === '/features/7')
        return Promise.resolve({
          data: { id: 7, key: 'F0007', title: '对公账户余额查询', state: 'draft', project_id: 1, project_name: '核心系统', iteration_id: 0, description: '描述' },
        })
      if (path === '/features/7/runs') return Promise.resolve({ data: [{ id: 5, key: 'WR0005', status: 'done' }] })
      return Promise.resolve({ data: [] })
    })
    routeMock.query = { run: 'WR0005' }
    const w = mountDetail()
    await flushPromises()
    expect(routerMock.replace).toHaveBeenCalledWith({ query: {} })
    const runItem = w.findAll('ul.menu a').find((a) => a.text().includes('WR0005'))
    expect(runItem).toBeDefined()
    expect(runItem!.classes()).toContain('active')
    // Note: workflowCard.scrollIntoView fires only when the content branch is already
    // rendered (applyPage runs pre-flush, so a first-load deep link finds the ref unset).
    // That timing quirk is preserved as-is by the extraction — not pinned here.
    w.unmount()
  })
})

// KeepAlive (batch3 task E step 12): the shell caches SpecTab and PlanTab so editing
// drafts survive tab switches (the E3 v-if-unmount regression fix). Both tabs ride
// one wrapper; other tabs keep their mount/unmount lifecycle.
describe('FeatureDetail KeepAlive draft survival', () => {
  function tabButton(w: ReturnType<typeof mountDetail>, label: string) {
    return w.findAll('[role="tab"]').find((b) => b.text() === label)!
  }
  // the editors' drafts render as font-mono textareas (the e2e selector; the
  // always-mounted ReqModal also carries a plain textarea, so distinguish by class)
  const draftArea = (w: ReturnType<typeof mountDetail>) => w.find('textarea.font-mono')

  it('spec draft survives switching to the sysreq tab and back; plan draft likewise', async () => {
    const w = mountDetail()
    await flushPromises()

    // spec tab (default): enter editing, type a draft
    await w.findAll('button').find((b) => b.text() === '编辑')!.trigger('click')
    expect(draftArea(w).exists()).toBe(true)
    await draftArea(w).setValue('# spec 草稿')

    // away and back: the editing state and the draft survive (KeepAlive cache)
    await tabButton(w, '系统需求').trigger('click')
    await flushPromises()
    expect(draftArea(w).exists()).toBe(false)
    await tabButton(w, 'Spec').trigger('click')
    await flushPromises()
    expect(draftArea(w).exists()).toBe(true)
    expect((draftArea(w).element as HTMLTextAreaElement).value).toBe('# spec 草稿')

    // plan tab round trip: same survival
    await tabButton(w, 'Plan').trigger('click')
    await flushPromises()
    await w.findAll('button').find((b) => b.text() === '编辑')!.trigger('click')
    await draftArea(w).setValue('# plan 草稿')
    await tabButton(w, '系统需求').trigger('click')
    await flushPromises()
    await tabButton(w, 'Plan').trigger('click')
    await flushPromises()
    expect(draftArea(w).exists()).toBe(true)
    expect((draftArea(w).element as HTMLTextAreaElement).value).toBe('# plan 草稿')
    // the spec draft is still cached behind it (both tabs alive under the wrapper)
    await tabButton(w, 'Spec').trigger('click')
    await flushPromises()
    expect((draftArea(w).element as HTMLTextAreaElement).value).toBe('# spec 草稿')

    w.unmount()
  })

  it('beforeunload: only fires the native guard while a cached draft is dirty', async () => {
    const w = mountDetail()
    await flushPromises()
    const fired = () => {
      const ev = new Event('beforeunload', { cancelable: true }) as BeforeUnloadEvent
      window.dispatchEvent(ev)
      return ev.defaultPrevented
    }
    expect(fired()).toBe(false) // clean state: no prompt

    await w.findAll('button').find((b) => b.text() === '编辑')!.trigger('click')
    await draftArea(w).setValue('# 未保存草稿')
    expect(fired()).toBe(true) // dirty spec draft: the native prompt engages

    // deactivated but cached: switching tabs must keep guarding the draft
    // (the guard aggregates through the ctx's draftDirty registry, not the
    // deactivated tab's template ref, which goes null)
    await tabButton(w, '系统需求').trigger('click')
    await flushPromises()
    expect(fired()).toBe(true)

    w.unmount()
    expect(fired()).toBe(false) // listener removed with the page
  })
})
